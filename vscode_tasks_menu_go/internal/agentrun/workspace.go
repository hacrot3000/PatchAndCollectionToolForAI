package agentrun

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/identity"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

type WorkspaceBinding struct {
	OwnerWorkspaceID               string    `json:"owner_workspace_id"`
	ExecutionWorkspaceID           string    `json:"execution_workspace_id"`
	WorktreePath                   string    `json:"worktree_path"`
	ConversationID                 string    `json:"conversation_id"`
	RunID                          string    `json:"run_id"`
	ProviderConfigurationReference string    `json:"provider_configuration_reference"`
	PermissionScope                []string  `json:"permission_scope"`
	LifecycleStatus                string    `json:"lifecycle_status"`
	ProjectID                      string    `json:"project_id"`
	GitCommonDir                   string    `json:"git_common_dir"`
	BaseHEAD                       string    `json:"base_head"`
	CreatedAt                      time.Time `json:"created_at"`
	UpdatedAt                      time.Time `json:"updated_at"`
}

type workspaceRegistryFile struct {
	Version                int                `json:"version"`
	SchemaVersion          int                `json:"schema_version,omitempty"`
	IdentityMappingVersion int                `json:"identity_mapping_version,omitempty"`
	Revision               uint64             `json:"revision"`
	Generation             uint64             `json:"generation"`
	Entries                []WorkspaceBinding `json:"entries"`
	Projects               []ProjectRecord    `json:"projects,omitempty"`
	Repositories           []RepositoryRecord `json:"repositories,omitempty"`
	Workspaces             []WorkspaceRecord  `json:"workspaces,omitempty"`
	Operations             []OperationRecord  `json:"operations,omitempty"`
	Leases                 []LeaseRecord      `json:"leases,omitempty"`
	Intents                []IntentRecord     `json:"intents,omitempty"`
}

// WS-01.02 registry entity schema (schema version 2). Every record is keyed by
// an immutable logical id, carries its own revision and generation counters and
// is retired only through a tombstone so that history stays auditable.
const WorkspaceRegistrySchemaVersion = 2

// maxRegistryRecords bounds every entity table of the registry file.
const maxRegistryRecords = 512

type ProjectRecord struct {
	ProjectID         string    `json:"project_id"`
	NativeProjectKey  string    `json:"native_project_key"`
	IdentityProjectID string    `json:"identity_project_id,omitempty"`
	OwnerScopeKey     string    `json:"owner_scope_key"`
	Revision          uint64    `json:"revision"`
	Generation        uint64    `json:"generation"`
	Tombstoned        bool      `json:"tombstoned"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type RepositoryRecord struct {
	RepositoryID string    `json:"repository_id"`
	ProjectID    string    `json:"project_id"`
	GitCommonDir string    `json:"git_common_dir"`
	Revision     uint64    `json:"revision"`
	Generation   uint64    `json:"generation"`
	Tombstoned   bool      `json:"tombstoned"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type WorkspaceRecord struct {
	WorkspaceID      string    `json:"workspace_id"`
	RepositoryID     string    `json:"repository_id"`
	OwnerWorkspaceID string    `json:"owner_workspace_id"`
	Path             string    `json:"path"`
	LifecycleStatus  string    `json:"lifecycle_status"`
	Revision         uint64    `json:"revision"`
	Generation       uint64    `json:"generation"`
	Tombstoned       bool      `json:"tombstoned"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type OperationRecord struct {
	OperationID string    `json:"operation_id"`
	WorkspaceID string    `json:"workspace_id"`
	Kind        string    `json:"kind"`
	State       string    `json:"state"`
	Revision    uint64    `json:"revision"`
	Generation  uint64    `json:"generation"`
	Tombstoned  bool      `json:"tombstoned"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type LeaseRecord struct {
	LeaseID     string    `json:"lease_id"`
	OperationID string    `json:"operation_id"`
	Holder      string    `json:"holder"`
	State       string    `json:"state"`
	Revision    uint64    `json:"revision"`
	Generation  uint64    `json:"generation"`
	Tombstoned  bool      `json:"tombstoned"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type IntentRecord struct {
	IntentID       string    `json:"intent_id"`
	WorkspaceID    string    `json:"workspace_id"`
	IdempotencyKey string    `json:"idempotency_key"`
	Kind           string    `json:"kind"`
	State          string    `json:"state"`
	Revision       uint64    `json:"revision"`
	Generation     uint64    `json:"generation"`
	Tombstoned     bool      `json:"tombstoned"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

var workspaceRegistryLocks sync.Map

type WorkspaceResolver interface {
	Resolve(context.Context, agentchat.RunSpec) (WorkspaceBinding, error)
}

type WorkspaceRegistry struct {
	lock *sync.Mutex
	path string
	root string
	// strictBinding refuses the legacy owner-root fallback. A shared
	// multi-source registry must resolve an explicitly registered execution
	// workspace so a missing binding never becomes the primary workspace.
	strictBinding bool
}

func NewWorkspaceRegistry(path, ownerRoot string) (*WorkspaceRegistry, error) {
	return newWorkspaceRegistry(path, ownerRoot, false)
}

// NewStrictWorkspaceRegistry returns a registry that never falls back to the
// owner root. Shared multi-source execution uses it so an unregistered
// execution workspace is refused instead of resolving to the primary.
func NewStrictWorkspaceRegistry(path, ownerRoot string) (*WorkspaceRegistry, error) {
	return newWorkspaceRegistry(path, ownerRoot, true)
}

func newWorkspaceRegistry(path, ownerRoot string, strict bool) (*WorkspaceRegistry, error) {
	if path == "" || !filepath.IsAbs(path) || ownerRoot == "" || !filepath.IsAbs(ownerRoot) {
		return nil, errors.New("absolute registry and owner workspace paths are required")
	}
	root, err := canonicalDirectory(ownerRoot)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	cleanPath := filepath.Clean(path)
	lockValue, _ := workspaceRegistryLocks.LoadOrStore(cleanPath, &sync.Mutex{})
	return &WorkspaceRegistry{lock: lockValue.(*sync.Mutex), path: cleanPath, root: root, strictBinding: strict}, nil
}

// OwnerRoot returns the canonical root this registry was constructed for.
func (r *WorkspaceRegistry) OwnerRoot() string {
	if r == nil {
		return ""
	}
	return r.root
}

func canonicalDirectory(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	resolved, err = filepath.Abs(resolved)
	if err != nil {
		return "", err
	}
	info, err := os.Lstat(resolved)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("workspace must be a real directory")
	}
	return filepath.Clean(resolved), nil
}

func WorkspacePath(path string) (string, error) { return canonicalDirectory(path) }

func workspaceID(path string) string {
	sum := sha256.Sum256([]byte(filepath.Clean(path)))
	return hex.EncodeToString(sum[:])
}

func WorkspaceID(path string) (string, error) {
	canonical, err := canonicalDirectory(path)
	if err != nil {
		return "", err
	}
	return workspaceID(canonical), nil
}

func gitOutput(ctx context.Context, dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.Output()
	if err != nil {
		return "", errors.New("Git workspace validation failed")
	}
	return strings.TrimSpace(string(out)), nil
}

func gitCommonDir(ctx context.Context, path string) (string, error) {
	out, err := gitOutput(ctx, path, "rev-parse", "--git-common-dir")
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(out) {
		out = filepath.Join(path, out)
	}
	resolved, err := filepath.EvalSymlinks(out)
	if err != nil {
		return "", errors.New("Git common directory is unavailable")
	}
	return filepath.Clean(resolved), nil
}

func isListedWorktree(ctx context.Context, owner, execution string) (string, error) {
	out, err := gitOutput(ctx, owner, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		out, err = gitOutput(ctx, owner, "worktree", "list", "--porcelain")
	}
	if err != nil {
		return "", err
	}
	fields := strings.Split(out, "\x00")
	if len(fields) == 1 {
		fields = strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n")
	}
	for _, field := range fields {
		if strings.HasPrefix(field, "worktree ") {
			candidate := strings.TrimPrefix(field, "worktree ")
			path, pathErr := canonicalDirectory(candidate)
			if pathErr == nil && path == execution {
				head, headErr := gitOutput(ctx, execution, "rev-parse", "--verify", "HEAD^{commit}")
				if headErr != nil {
					return "", headErr
				}
				return head, nil
			}
		}
	}
	return "", errors.New("execution directory is not a registered worktree of owner repository")
}

func (r *WorkspaceRegistry) CreateDetached(ctx context.Context, targetPath, projectID, conversationID, runID, providerRef string, permissionScope []string, intents ...IntentRecord) (WorkspaceBinding, error) {
	prepared, err := r.prepareDetachedWorktree(ctx, targetPath, projectID)
	if err != nil {
		return WorkspaceBinding{}, err
	}
	return r.Register(ctx, prepared, projectID, conversationID, runID, providerRef, permissionScope, intents...)
}

// prepareDetachedWorktree creates and identity-binds a detached worktree but
// does not publish a registry binding. Callers that coordinate a rebind use
// it before the single registry CAS mutation.
func (r *WorkspaceRegistry) prepareDetachedWorktree(ctx context.Context, targetPath, projectID string) (string, error) {
	ownerIdentity, err := patchtool.ReadProjectIdentity(r.root)
	if err != nil || ownerIdentity.ID != projectID {
		return "", errors.New("owner project identity mismatch")
	}
	parent, err := canonicalDirectory(filepath.Dir(targetPath))
	if err != nil {
		return "", errors.New("worktree parent directory is unavailable")
	}
	targetPath = filepath.Join(parent, filepath.Base(targetPath))
	relative, relErr := filepath.Rel(r.root, targetPath)
	if targetPath == r.root || !filepath.IsAbs(targetPath) || relErr != nil || (!filepath.IsAbs(relative) && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))) {
		return "", errors.New("worktree target must be outside the owner worktree")
	}
	if _, err := os.Lstat(targetPath); err == nil {
		return "", errors.New("worktree target already exists")
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", errors.New("cannot inspect worktree target")
	}
	if _, err := gitOutput(ctx, r.root, "worktree", "add", "--detach", "--", targetPath, "HEAD"); err != nil {
		return "", err
	}
	configPath := filepath.Join(targetPath, ".python_patch_tool.json")
	if _, err := os.Lstat(configPath); errors.Is(err, os.ErrNotExist) {
		data, _ := json.Marshal(map[string]any{"project": ownerIdentity})
		file, createErr := os.OpenFile(configPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if createErr != nil {
			return "", errors.New("cannot bind owner project identity to worktree")
		}
		_, writeErr := file.Write(append(data, '\n'))
		if writeErr == nil {
			writeErr = file.Sync()
		}
		closeErr := file.Close()
		if writeErr == nil {
			writeErr = closeErr
		}
		if writeErr != nil {
			return "", errors.New("cannot persist worktree project identity")
		}
	} else if err != nil {
		return "", errors.New("unsafe worktree project identity file")
	}
	return targetPath, nil
}

func (r *WorkspaceRegistry) Register(ctx context.Context, executionPath, projectID, conversationID, runID, providerRef string, permissionScope []string, intents ...IntentRecord) (WorkspaceBinding, error) {
	r.lock.Lock()
	defer r.lock.Unlock()
	execution, err := canonicalDirectory(executionPath)
	if err != nil {
		return WorkspaceBinding{}, err
	}
	if execution == r.root || projectID == "" || conversationID == "" || runID == "" || providerRef == "" || len(permissionScope) == 0 {
		return WorkspaceBinding{}, errors.New("worktree binding fields are incomplete")
	}
	ownerIdentity, err := patchtool.ReadProjectIdentity(r.root)
	if err != nil || ownerIdentity.ID != projectID {
		return WorkspaceBinding{}, errors.New("owner project identity mismatch")
	}
	childIdentity, err := patchtool.ReadProjectIdentity(execution)
	if err != nil || childIdentity.ID != projectID || childIdentity.Key != ownerIdentity.Key {
		return WorkspaceBinding{}, errors.New("worktree project identity mismatch")
	}
	ownerGit, err := gitCommonDir(ctx, r.root)
	if err != nil {
		return WorkspaceBinding{}, err
	}
	childGit, err := gitCommonDir(ctx, execution)
	if err != nil || !samePath(ownerGit, childGit) {
		return WorkspaceBinding{}, errors.New("worktree belongs to a different repository")
	}
	head, err := isListedWorktree(ctx, r.root, execution)
	if err != nil {
		return WorkspaceBinding{}, err
	}
	now := time.Now().UTC()
	binding := WorkspaceBinding{
		OwnerWorkspaceID: workspaceID(r.root), ExecutionWorkspaceID: workspaceID(execution),
		WorktreePath: execution, ConversationID: conversationID, RunID: runID,
		ProviderConfigurationReference: providerRef, PermissionScope: append([]string(nil), permissionScope...),
		LifecycleStatus: "active", ProjectID: projectID, GitCommonDir: ownerGit, BaseHEAD: head,
		CreatedAt: now, UpdatedAt: now,
	}
	registry, err := r.readLocked()
	if err != nil {
		return WorkspaceBinding{}, err
	}
	for _, current := range registry.Entries {
		if current.ExecutionWorkspaceID == binding.ExecutionWorkspaceID {
			return WorkspaceBinding{}, errors.New("worktree is already registered")
		}
	}
	ensureRegistryIdentityMapping(&registry)
	registry.Entries = append(registry.Entries, binding)
	if len(intents) > 1 {
		return WorkspaceBinding{}, errors.New("at most one register intent is allowed")
	}
	if len(intents) == 1 {
		intent := intents[0]
		if intent.Kind != "create" {
			return WorkspaceBinding{}, errors.New("register intent scope mismatch")
		}
		// The caller may not know the new workspace id yet; the registry binds
		// the intent to the binding it creates.
		if intent.WorkspaceID != "" && intent.WorkspaceID != binding.ExecutionWorkspaceID {
			return WorkspaceBinding{}, errors.New("register intent scope mismatch")
		}
		intent.WorkspaceID = binding.ExecutionWorkspaceID
		state := registryStateFromFile(&registry)
		if err := recordIntent(&state, intent, now); err != nil {
			return WorkspaceBinding{}, err
		}
		registry.Intents = state.Intents
	}
	if err := r.writeLocked(registry); err != nil {
		return WorkspaceBinding{}, err
	}
	return binding, nil
}

func (r *WorkspaceRegistry) ResolveRun(ctx context.Context, spec agentchat.RunSpec) (WorkspaceBinding, error) {
	if err := spec.Validate(); err != nil {
		return WorkspaceBinding{}, err
	}
	ownerID := workspaceID(r.root)
	if spec.OwnerWorkspaceID != ownerID {
		return WorkspaceBinding{}, errors.New("run owner workspace mismatch")
	}
	identity, err := patchtool.ReadProjectIdentity(r.root)
	if err != nil {
		return WorkspaceBinding{}, errors.New("owner project identity unavailable")
	}
	if spec.ExecutionWorkspaceID == ownerID {
		if r.strictBinding {
			// A shared multi-source run must name an explicitly registered
			// execution workspace; the owner root is never the fallback.
			return WorkspaceBinding{}, errors.New("shared run requires an explicit registered execution workspace")
		}
		commonDir, commonErr := gitCommonDir(ctx, r.root)
		if commonErr != nil {
			commonDir = ""
		}
		return WorkspaceBinding{
			OwnerWorkspaceID: ownerID, ExecutionWorkspaceID: ownerID, WorktreePath: r.root,
			ConversationID: spec.ConversationID, RunID: spec.RunID,
			ProviderConfigurationReference: spec.ProviderID + "@" + spec.ProviderConfigVersion,
			PermissionScope:                []string{"files.read", "patch.propose", "patch.execute.approval_required", "collection.execute.approval_required", "command.execute.review_required"},
			LifecycleStatus:                "active", ProjectID: identity.ID, GitCommonDir: commonDir,
		}, nil
	}
	return r.Resolve(ctx, spec.ExecutionWorkspaceID, spec.ConversationID, spec.RunID, identity.ID)
}
func (r *WorkspaceRegistry) Resolve(ctx context.Context, executionID, conversationID, runID, projectID string) (WorkspaceBinding, error) {
	r.lock.Lock()
	defer r.lock.Unlock()
	registry, err := r.readLocked()
	if err != nil {
		return WorkspaceBinding{}, err
	}
	for _, binding := range registry.Entries {
		if binding.ExecutionWorkspaceID != executionID {
			continue
		}
		if binding.OwnerWorkspaceID != workspaceID(r.root) || binding.ConversationID != conversationID || binding.RunID != runID || binding.ProjectID != projectID || binding.LifecycleStatus != "active" {
			return WorkspaceBinding{}, errors.New("worktree binding scope mismatch")
		}
		path, err := canonicalDirectory(binding.WorktreePath)
		if err != nil || path != binding.WorktreePath {
			return WorkspaceBinding{}, errors.New("registered worktree path changed")
		}
		identity, err := patchtool.ReadProjectIdentity(path)
		if err != nil || identity.ID != projectID {
			return WorkspaceBinding{}, errors.New("registered worktree identity changed")
		}
		ownerGit, err := gitCommonDir(ctx, r.root)
		if err != nil || !samePath(ownerGit, binding.GitCommonDir) {
			return WorkspaceBinding{}, errors.New("owner Git repository changed")
		}
		childGit, err := gitCommonDir(ctx, path)
		if err != nil || !samePath(childGit, ownerGit) {
			return WorkspaceBinding{}, errors.New("worktree repository changed")
		}
		if _, err := isListedWorktree(ctx, r.root, path); err != nil {
			return WorkspaceBinding{}, err
		}
		return binding, nil
	}
	return WorkspaceBinding{}, errors.New("worktree is not registered for this owner")
}

func samePath(a, b string) bool {
	a, _ = filepath.Abs(a)
	b, _ = filepath.Abs(b)
	if os.PathSeparator == '\\' {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

func (r *WorkspaceRegistry) readLocked() (workspaceRegistryFile, error) {
	info, err := os.Lstat(r.path)
	if errors.Is(err, os.ErrNotExist) {
		return workspaceRegistryFile{Version: 1, SchemaVersion: WorkspaceRegistrySchemaVersion, Entries: []WorkspaceBinding{}}, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm()&0077 != 0 || info.Size() > 1<<20 {
		return workspaceRegistryFile{}, errors.New("unsafe workspace registry")
	}
	body, err := os.ReadFile(r.path)
	if err != nil {
		return workspaceRegistryFile{}, err
	}
	registry, parseErr := parseWorkspaceRegistry(body)
	if parseErr != nil {
		// A crash between the filesystem write and the registry write can
		// leave a truncated file. Recover from the last known-good copy
		// instead of silently dropping the registry; the damaged file is
		// preserved so an operator can inspect it.
		recovered, recoverErr := r.readBackupLocked()
		if recoverErr != nil {
			return workspaceRegistryFile{}, parseErr
		}
		if err := r.quarantineDamagedRegistryLocked(body); err != nil {
			return workspaceRegistryFile{}, parseErr
		}
		return recovered, nil
	}
	return registry, nil
}

// parseWorkspaceRegistry decodes and validates one registry file body.
func parseWorkspaceRegistry(body []byte) (workspaceRegistryFile, error) {
	var registry workspaceRegistryFile
	if err := json.Unmarshal(body, &registry); err != nil || registry.Version != 1 || len(registry.Entries) > maxRegistryRecords {
		return workspaceRegistryFile{}, errors.New("invalid workspace registry")
	}
	ensureRegistryIdentityMapping(&registry)
	if _, err := upgradeRegistrySchema(&registry); err != nil {
		return workspaceRegistryFile{}, err
	}
	if err := validateRegistrySchema(&registry); err != nil {
		return workspaceRegistryFile{}, err
	}
	return registry, nil
}

// readBackupLocked returns the last known-good registry copy.
func (r *WorkspaceRegistry) readBackupLocked() (workspaceRegistryFile, error) {
	body, err := os.ReadFile(r.path + ".backup")
	if err != nil {
		return workspaceRegistryFile{}, err
	}
	return parseWorkspaceRegistry(body)
}

// quarantineDamagedRegistryLocked keeps the damaged bytes next to the
// registry so a crash is auditable and the recovery never loses evidence.
func (r *WorkspaceRegistry) quarantineDamagedRegistryLocked(body []byte) error {
	quarantine := r.path + ".damaged"
	if err := os.WriteFile(quarantine, body, 0600); err != nil {
		return err
	}
	return syncDirectory(filepath.Dir(r.path))
}

func (r *WorkspaceRegistry) writeLocked(registry workspaceRegistryFile) error {
	body, err := json.Marshal(registry)
	if err != nil {
		return err
	}
	dir := filepath.Dir(r.path)
	// Keep the last known-good file next to the registry so a crash between
	// the filesystem write and the registry write can be recovered from.
	if err := r.backupCurrentRegistryLocked(); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".workspaces-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err = tmp.Chmod(0600); err == nil {
		_, err = tmp.Write(append(body, '\n'))
	}
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Rename(name, r.path); err != nil {
		return err
	}
	// The rename is only durable once the directory entry itself is synced.
	// Without this a crash right after the rename can lose the new registry.
	return syncDirectory(dir)
}

// syncDirectory flushes the directory entry so a rename that replaced the
// registry file survives a crash. A registry that loses its rename is
// exactly the inconsistent state the intent ledger exists to prevent.
func syncDirectory(dir string) error {
	handle, err := os.Open(dir)
	if err != nil {
		return err
	}
	syncErr := handle.Sync()
	closeErr := handle.Close()
	if syncErr != nil {
		return syncErr
	}
	return closeErr
}

const IdentityMappingTableVersion = 1

type LogicalIDKind string

const (
	LogicalNativeProjectKey    LogicalIDKind = "native_project_key"
	LogicalNativeProjectID     LogicalIDKind = "native_project_id"
	LogicalIdentityUserID      LogicalIDKind = "identity_user_id"
	LogicalIdentityProjectID   LogicalIDKind = "identity_project_id"
	LogicalIdentityAuthSession LogicalIDKind = "identity_auth_session_id"
	LogicalWorkspacePathID     LogicalIDKind = "workspace_path_id"
	LogicalWorkspaceRootID     LogicalIDKind = "workspace_root_id"
	LogicalAgentConversationID LogicalIDKind = "agent_conversation_id"
	LogicalAgentRunID          LogicalIDKind = "agent_run_id"
	LogicalOwnerScopeKey       LogicalIDKind = "owner_scope_key"
)

type IdentityMappingRow struct {
	Kind       LogicalIDKind `json:"kind"`
	Logical    string        `json:"logical"`
	Physical   string        `json:"physical"`
	Stable     bool          `json:"stable"`
	Derivation string        `json:"derivation,omitempty"`
}

type VersionedIdentityMapping struct {
	Version int                  `json:"version"`
	Rows    []IdentityMappingRow `json:"rows"`
}

func IdentityMappingTableV1() VersionedIdentityMapping {
	return VersionedIdentityMapping{
		Version: IdentityMappingTableVersion,
		Rows: []IdentityMappingRow{
			{Kind: LogicalNativeProjectKey, Logical: "human directory label", Physical: ".python_patch_tool.json project.key", Stable: true, Derivation: "dirname at ensure; immutable"},
			{Kind: LogicalNativeProjectID, Logical: "workspace-native repository id", Physical: ".python_patch_tool.json project.id", Stable: true, Derivation: "UUID v4 at ensure"},
			{Kind: LogicalIdentityProjectID, Logical: "shared-server membership", Physical: "identity.sqlite projects.id", Stable: true, Derivation: "identity.ID"},
			{Kind: LogicalIdentityUserID, Logical: "authenticated principal", Physical: "identity.sqlite users.id", Stable: true, Derivation: "identity.NewID"},
			{Kind: LogicalIdentityAuthSession, Logical: "browser session", Physical: "identity.sqlite auth_sessions.id", Stable: true, Derivation: "project_id+user_id (v3)"},
			{Kind: LogicalWorkspacePathID, Logical: "workspace binding id", Physical: "registry hash id", Stable: true, Derivation: "sha256(canonical path)"},
			{Kind: LogicalWorkspaceRootID, Logical: "tasks.json root selector", Physical: "vscode_tasks_menu.roots.json", Stable: true, Derivation: "primary|root-<rand12>"},
			{Kind: LogicalAgentConversationID, Logical: "agent chat session", Physical: "agent private store", Stable: true, Derivation: "16-byte hex id"},
			{Kind: LogicalAgentRunID, Logical: "agent run attempt", Physical: "run store", Stable: true, Derivation: "opaque caller id"},
			{Kind: LogicalOwnerScopeKey, Logical: "artifact scope", Physical: "private path prefix", Stable: true, Derivation: "user:<id>|local"},
		},
	}
}

type WorkspaceIdentityInventory struct {
	MappingVersion        int    `json:"mapping_version"`
	IdentitySchemaVersion int    `json:"identity_schema_version"`
	NativeProjectKey      string `json:"native_project_key"`
	NativeProjectID       string `json:"native_project_id"`
	OwnerWorkspacePathID  string `json:"owner_workspace_path_id"`
	OwnerRootPath         string `json:"owner_root_path"`
	PrimaryWorkspaceRoot  string `json:"primary_workspace_root_id"`
}

const inventoryPrimaryWorkspaceRootID = "primary"

func InventoryOwnerWorkspace(ownerRoot string) (WorkspaceIdentityInventory, error) {
	canonical, err := canonicalDirectory(ownerRoot)
	if err != nil {
		return WorkspaceIdentityInventory{}, err
	}
	native, err := patchtool.ReadProjectIdentity(canonical)
	if err != nil {
		return WorkspaceIdentityInventory{}, fmt.Errorf("native project identity: %w", err)
	}
	if native.ID == "" || native.Key == "" {
		return WorkspaceIdentityInventory{}, errors.New("native project identity is incomplete")
	}
	pathID, err := WorkspaceID(canonical)
	if err != nil {
		return WorkspaceIdentityInventory{}, err
	}
	return WorkspaceIdentityInventory{
		MappingVersion:        IdentityMappingTableVersion,
		IdentitySchemaVersion: identity.SchemaVersion(),
		NativeProjectKey:      native.Key,
		NativeProjectID:       native.ID,
		OwnerWorkspacePathID:  pathID,
		OwnerRootPath:         canonical,
		PrimaryWorkspaceRoot:  inventoryPrimaryWorkspaceRootID,
	}, nil
}

func ensureRegistryIdentityMapping(registry *workspaceRegistryFile) {
	if registry == nil {
		return
	}
	if registry.IdentityMappingVersion < IdentityMappingTableVersion {
		registry.IdentityMappingVersion = IdentityMappingTableVersion
	}
}

// ---- WS-01.02 registry schema (version 2) ------------------------------

// RegistryState is the exported view of the registry entity tables used by
// the compare-and-swap update path.
type RegistryState struct {
	Revision     uint64
	Generation   uint64
	Projects     []ProjectRecord
	Repositories []RepositoryRecord
	Workspaces   []WorkspaceRecord
	Operations   []OperationRecord
	Leases       []LeaseRecord
	Intents      []IntentRecord
}

func registryStateFromFile(reg *workspaceRegistryFile) RegistryState {
	return RegistryState{
		Revision: reg.Revision, Generation: reg.Generation,
		Projects:     append([]ProjectRecord(nil), reg.Projects...),
		Repositories: append([]RepositoryRecord(nil), reg.Repositories...),
		Workspaces:   append([]WorkspaceRecord(nil), reg.Workspaces...),
		Operations:   append([]OperationRecord(nil), reg.Operations...),
		Leases:       append([]LeaseRecord(nil), reg.Leases...),
		Intents:      append([]IntentRecord(nil), reg.Intents...),
	}
}

func registryFileFromState(reg *workspaceRegistryFile, state RegistryState) {
	reg.Revision = state.Revision
	reg.Generation = state.Generation
	reg.Projects = state.Projects
	reg.Repositories = state.Repositories
	reg.Workspaces = state.Workspaces
	reg.Operations = state.Operations
	reg.Leases = state.Leases
	reg.Intents = state.Intents
}

func repositoryID(gitCommonDir string) string {
	sum := sha256.Sum256([]byte(filepath.Clean(gitCommonDir)))
	return hex.EncodeToString(sum[:])
}

func registryHasProject(reg *workspaceRegistryFile, projectID string) bool {
	for _, record := range reg.Projects {
		if record.ProjectID == projectID {
			return true
		}
	}
	return false
}

func registryHasRepository(reg *workspaceRegistryFile, id string) bool {
	for _, record := range reg.Repositories {
		if record.RepositoryID == id {
			return true
		}
	}
	return false
}

func registryHasWorkspace(reg *workspaceRegistryFile, id string) bool {
	for _, record := range reg.Workspaces {
		if record.WorkspaceID == id {
			return true
		}
	}
	return false
}

// validateRegistrySchema enforces the versioned invariants: bounded records,
// unique identifiers, unique intent idempotency keys and foreign keys that
// never point at a tombstoned parent.
func validateRegistrySchema(reg *workspaceRegistryFile) error {
	if reg == nil {
		return errors.New("workspace registry schema is nil")
	}
	if reg.Version != 1 {
		return errors.New("workspace registry version is unsupported")
	}
	if len(reg.Entries) > maxRegistryRecords {
		return errors.New("workspace registry binding table exceeds record bound")
	}
	if len(reg.Projects) > maxRegistryRecords || len(reg.Repositories) > maxRegistryRecords ||
		len(reg.Workspaces) > maxRegistryRecords || len(reg.Operations) > maxRegistryRecords ||
		len(reg.Leases) > maxRegistryRecords || len(reg.Intents) > maxRegistryRecords {
		return errors.New("workspace registry entity table exceeds record bound")
	}
	projects := map[string]bool{}
	for _, record := range reg.Projects {
		if record.ProjectID == "" {
			return errors.New("project record id is empty")
		}
		if projects[record.ProjectID] {
			return errors.New("duplicate project record")
		}
		projects[record.ProjectID] = true
	}
	repositories := map[string]bool{}
	for _, record := range reg.Repositories {
		if record.RepositoryID == "" {
			return errors.New("repository record id is empty")
		}
		if repositories[record.RepositoryID] {
			return errors.New("duplicate repository record")
		}
		repositories[record.RepositoryID] = true
		if !projects[record.ProjectID] {
			return errors.New("repository record references an unknown project")
		}
	}
	workspaces := map[string]bool{}
	for _, record := range reg.Workspaces {
		if record.WorkspaceID == "" {
			return errors.New("workspace record id is empty")
		}
		if workspaces[record.WorkspaceID] {
			return errors.New("duplicate workspace record")
		}
		workspaces[record.WorkspaceID] = true
		if !repositories[record.RepositoryID] {
			return errors.New("workspace record references an unknown repository")
		}
	}
	operations := map[string]bool{}
	for _, record := range reg.Operations {
		if record.OperationID == "" {
			return errors.New("operation record id is empty")
		}
		if operations[record.OperationID] {
			return errors.New("duplicate operation record")
		}
		operations[record.OperationID] = true
		if !workspaces[record.WorkspaceID] {
			return errors.New("operation record references an unknown workspace")
		}
	}
	leases := map[string]bool{}
	for _, record := range reg.Leases {
		if record.LeaseID == "" {
			return errors.New("lease record id is empty")
		}
		if leases[record.LeaseID] {
			return errors.New("duplicate lease record")
		}
		leases[record.LeaseID] = true
		if !operations[record.OperationID] {
			return errors.New("lease record references an unknown operation")
		}
	}
	intents := map[string]bool{}
	idempotency := map[string]bool{}
	for _, record := range reg.Intents {
		if record.IntentID == "" {
			return errors.New("intent record id is empty")
		}
		if intents[record.IntentID] {
			return errors.New("duplicate intent record")
		}
		intents[record.IntentID] = true
		if !workspaces[record.WorkspaceID] {
			return errors.New("intent record references an unknown workspace")
		}
		if record.IdempotencyKey != "" {
			key := record.WorkspaceID + "\x00" + record.IdempotencyKey
			if idempotency[key] {
				return errors.New("duplicate intent idempotency key")
			}
			idempotency[key] = true
		}
	}
	return nil
}

// syncRegistryEntriesToEntities mirrors legacy binding rows into versioned entity tables.
func syncRegistryEntriesToEntities(reg *workspaceRegistryFile) {
	if reg == nil || len(reg.Entries) == 0 {
		return
	}
	now := time.Now().UTC()
	for _, entry := range reg.Entries {
		repoID := repositoryID(entry.GitCommonDir)
		if !registryHasProject(reg, entry.ProjectID) {
			reg.Projects = append(reg.Projects, ProjectRecord{
				ProjectID: entry.ProjectID, OwnerScopeKey: "local",
				Revision: 1, Generation: reg.Generation + 1,
				CreatedAt: entry.CreatedAt, UpdatedAt: now,
			})
		}
		if !registryHasRepository(reg, repoID) {
			reg.Repositories = append(reg.Repositories, RepositoryRecord{
				RepositoryID: repoID, ProjectID: entry.ProjectID, GitCommonDir: entry.GitCommonDir,
				Revision: 1, Generation: reg.Generation + 1,
				CreatedAt: entry.CreatedAt, UpdatedAt: now,
			})
		}
		if !registryHasWorkspace(reg, entry.OwnerWorkspaceID) {
			reg.Workspaces = append(reg.Workspaces, WorkspaceRecord{
				WorkspaceID: entry.OwnerWorkspaceID, RepositoryID: repoID,
				OwnerWorkspaceID: entry.OwnerWorkspaceID, LifecycleStatus: "active",
				Revision: 1, Generation: reg.Generation + 1,
				CreatedAt: entry.CreatedAt, UpdatedAt: now,
			})
		}
		if !registryHasWorkspace(reg, entry.ExecutionWorkspaceID) {
			reg.Workspaces = append(reg.Workspaces, WorkspaceRecord{
				WorkspaceID: entry.ExecutionWorkspaceID, RepositoryID: repoID,
				OwnerWorkspaceID: entry.OwnerWorkspaceID, Path: entry.WorktreePath,
				LifecycleStatus: entry.LifecycleStatus,
				Revision: 1, Generation: reg.Generation + 1,
				CreatedAt: entry.CreatedAt, UpdatedAt: now,
			})
		}
	}
}

// upgradeRegistrySchema migrates a version 1 registry file to the versioned
// entity schema. It only rewrites the in-memory copy; persistence happens
// through writeLocked which keeps a backup of the pre-upgrade file.
func upgradeRegistrySchema(reg *workspaceRegistryFile) (bool, error) {
	if reg == nil {
		return false, errors.New("workspace registry schema is nil")
	}
	if reg.SchemaVersion >= WorkspaceRegistrySchemaVersion {
		syncRegistryEntriesToEntities(reg)
		return false, nil
	}
	syncRegistryEntriesToEntities(reg)
	reg.SchemaVersion = WorkspaceRegistrySchemaVersion
	return true, nil
}

// backupRegistryLocked keeps one pre-upgrade copy of the registry file so a
// schema migration can be rolled back by an operator.
func (r *WorkspaceRegistry) backupRegistryLocked() error {
	info, err := os.Lstat(r.path)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	body, err := os.ReadFile(r.path)
	if err != nil {
		return err
	}
	backup := r.path + ".backup"
	tmp, err := os.CreateTemp(filepath.Dir(r.path), ".workspaces-backup-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err = tmp.Chmod(0600); err == nil {
		_, err = tmp.Write(body)
	}
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(name, backup)
}

// backupCurrentRegistryLocked keeps the last known-good registry file next
// to the live file. It is written before every replacement so a crash between
// the filesystem write and the registry write can still be recovered.
func (r *WorkspaceRegistry) backupCurrentRegistryLocked() error {
	info, err := os.Lstat(r.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	body, err := os.ReadFile(r.path)
	if err != nil {
		return err
	}
	if _, err := parseWorkspaceRegistry(body); err != nil {
		// Never overwrite a known-good backup with unreadable bytes.
		return nil
	}
	return writeRegistryFileAtomic(r.path+".backup", body)
}

// writeRegistryFileAtomic replaces one file with the given bytes through a
// temporary file and a rename, so a reader never observes a partial file.
func writeRegistryFileAtomic(path string, body []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".workspaces-backup-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err = tmp.Chmod(0600); err == nil {
		_, err = tmp.Write(body)
	}
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Rename(name, path); err != nil {
		return err
	}
	return syncDirectory(dir)
}

// State returns the current registry entity tables.
func (r *WorkspaceRegistry) State() (RegistryState, error) {
	r.lock.Lock()
	defer r.lock.Unlock()
	reg, err := r.readLocked()
	if err != nil {
		return RegistryState{}, err
	}
	return registryStateFromFile(&reg), nil
}

// Update applies a compare-and-swap mutation on the registry file. The
// expected revision must match the persisted revision; on success the
// revision and the monotonic generation counter are advanced and the new
// state is validated before it is written.
func (r *WorkspaceRegistry) Update(expectedRevision uint64, mutate func(*RegistryState) error) (RegistryState, error) {
	if mutate == nil {
		return RegistryState{}, errors.New("registry mutation is required")
	}
	r.lock.Lock()
	defer r.lock.Unlock()
	// The in-process mutex only excludes this process. The advisory file lock
	// excludes a second daemon that shares the same registry file, so the
	// compare-and-swap revision check below cannot race. The lease is
	// retried briefly because a concurrent writer only holds it for the
	// length of one read-modify-write cycle.
	var release func()
	var err error
	for attempt := 0; attempt < 20; attempt++ {
		release, err = lockWorkspaceRegistry(r.path)
		if err == nil {
			break
		}
		if !errors.Is(err, ErrWorkspaceRegistryBusy) {
			return RegistryState{}, err
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err != nil {
		return RegistryState{}, err
	}
	defer release()
	reg, err := r.readLocked()
	if err != nil {
		return RegistryState{}, err
	}
	if reg.Revision != expectedRevision {
		return RegistryState{}, errors.New("workspace registry revision mismatch")
	}
	upgraded, err := upgradeRegistrySchema(&reg)
	if err != nil {
		return RegistryState{}, err
	}
	if upgraded {
		if err := r.backupRegistryLocked(); err != nil {
			return RegistryState{}, err
		}
	}
	state := registryStateFromFile(&reg)
	if err := mutate(&state); err != nil {
		return RegistryState{}, err
	}
	state.Revision = reg.Revision + 1
	if state.Generation < reg.Generation {
		state.Generation = reg.Generation
	}
	state.Generation = reg.Generation + 1
	registryFileFromState(&reg, state)
	if err := validateRegistrySchema(&reg); err != nil {
		return RegistryState{}, err
	}
	if err := r.writeLocked(reg); err != nil {
		return RegistryState{}, err
	}
	return registryStateFromFile(&reg), nil
}

// ---- WS-01.02 registry operations -------------------------------------

// tombstoneWorkspace retires a workspace record without deleting history.
// The record keeps its id and revision so an audit can still resolve it.
func tombstoneWorkspace(state *RegistryState, workspaceID string) error {
	if state == nil {
		return errors.New("registry state is required")
	}
	for i := range state.Workspaces {
		if state.Workspaces[i].WorkspaceID != workspaceID {
			continue
		}
		if state.Workspaces[i].Tombstoned {
			return errors.New("workspace record is already retired")
		}
		state.Workspaces[i].Tombstoned = true
		state.Workspaces[i].LifecycleStatus = "archived"
		state.Workspaces[i].Revision++
		state.Workspaces[i].Generation++
		state.Workspaces[i].UpdatedAt = time.Now().UTC()
		return nil
	}
	return errors.New("workspace record is unknown")
}

// recordIntent persists an operation intent. The idempotency key is unique
// per workspace so a repeated request never creates a second intent.
func recordIntent(state *RegistryState, intent IntentRecord, now time.Time) error {
	if state == nil {
		return errors.New("registry state is required")
	}
	if intent.IntentID == "" || intent.WorkspaceID == "" {
		return errors.New("intent record fields are incomplete")
	}
	for _, existing := range state.Intents {
		if existing.IntentID == intent.IntentID {
			return errors.New("intent record already exists")
		}
		if intent.IdempotencyKey != "" && existing.WorkspaceID == intent.WorkspaceID &&
			existing.IdempotencyKey == intent.IdempotencyKey {
			return errors.New("intent idempotency key already exists")
		}
	}
	if intent.CreatedAt.IsZero() {
		intent.CreatedAt = now
	}
	intent.UpdatedAt = now
	if intent.Revision == 0 {
		intent.Revision = 1
	}
	if intent.Generation == 0 {
		intent.Generation = 1
	}
	state.Intents = append(state.Intents, intent)
	return nil
}

// recordLease binds a lease to an existing operation and keeps the lease
// state explicit so a stale holder can be detected by the caller.
func recordLease(state *RegistryState, lease LeaseRecord, now time.Time) error {
	if state == nil {
		return errors.New("registry state is required")
	}
	if lease.LeaseID == "" || lease.OperationID == "" || lease.Holder == "" {
		return errors.New("lease record fields are incomplete")
	}
	for _, existing := range state.Leases {
		if existing.LeaseID == lease.LeaseID {
			return errors.New("lease record already exists")
		}
	}
	known := false
	for _, operation := range state.Operations {
		if operation.OperationID == lease.OperationID {
			known = true
			break
		}
	}
	if !known {
		return errors.New("lease record references an unknown operation")
	}
	if lease.CreatedAt.IsZero() {
		lease.CreatedAt = now
	}
	lease.UpdatedAt = now
	if lease.Revision == 0 {
		lease.Revision = 1
	}
	if lease.Generation == 0 {
		lease.Generation = 1
	}
	state.Leases = append(state.Leases, lease)
	return nil
}

// recordOperation registers an operation for a known workspace.
func recordOperation(state *RegistryState, operation OperationRecord, now time.Time) error {
	if state == nil {
		return errors.New("registry state is required")
	}
	if operation.OperationID == "" || operation.WorkspaceID == "" {
		return errors.New("operation record fields are incomplete")
	}
	for _, existing := range state.Operations {
		if existing.OperationID == operation.OperationID {
			return errors.New("operation record already exists")
		}
	}
	known := false
	for _, workspace := range state.Workspaces {
		if workspace.WorkspaceID == operation.WorkspaceID {
			known = true
			break
		}
	}
	if !known {
		return errors.New("operation record references an unknown workspace")
	}
	if operation.CreatedAt.IsZero() {
		operation.CreatedAt = now
	}
	operation.UpdatedAt = now
	if operation.Revision == 0 {
		operation.Revision = 1
	}
	if operation.Generation == 0 {
		operation.Generation = 1
	}
	state.Operations = append(state.Operations, operation)
	return nil
}

// TombstoneWorkspace retires a workspace record through the versioned CAS path.
func (r *WorkspaceRegistry) TombstoneWorkspace(expectedRevision uint64, workspaceID string) (RegistryState, error) {
	return r.Update(expectedRevision, func(state *RegistryState) error {
		return tombstoneWorkspace(state, workspaceID)
	})
}

// RecordIntent persists one operation intent for a workspace. The idempotency
// key is scoped to the workspace, so a repeated request for the same workspace
// is refused instead of creating a second intent. The intent is only written
// when the workspace is registered and not retired.
func (r *WorkspaceRegistry) RecordIntent(expectedRevision uint64, intent IntentRecord) (RegistryState, error) {
	if r == nil {
		return RegistryState{}, errors.New("workspace registry is unavailable")
	}
	if intent.IntentID == "" || intent.WorkspaceID == "" || intent.Kind == "" {
		return RegistryState{}, errors.New("intent record fields are incomplete")
	}
	return r.Update(expectedRevision, func(state *RegistryState) error {
		now := time.Now().UTC()
		for _, existing := range state.Intents {
			if existing.IntentID == intent.IntentID {
				return errors.New("intent record already exists")
			}
		}
		if intent.IdempotencyKey != "" {
			for _, existing := range state.Intents {
				if existing.WorkspaceID == intent.WorkspaceID && existing.IdempotencyKey == intent.IdempotencyKey {
					return errors.New("intent idempotency key already exists")
				}
			}
		}
		return recordIntent(state, intent, now)
	})
}

// ArchiveWorkspace atomically records the archive intent and tombstones the
// workspace in one versioned CAS transaction. A failed archive cannot leave
// a recorded intent without the corresponding lifecycle change.
func (r *WorkspaceRegistry) ArchiveWorkspace(expectedRevision uint64, workspaceID string, intent IntentRecord) (RegistryState, error) {
	if r == nil || workspaceID == "" || intent.IntentID == "" || intent.IdempotencyKey == "" {
		return RegistryState{}, errors.New("workspace archive request is incomplete")
	}
	if intent.WorkspaceID != workspaceID || intent.Kind != "archive" {
		return RegistryState{}, errors.New("workspace archive intent scope mismatch")
	}
	return r.Update(expectedRevision, func(state *RegistryState) error {
		now := time.Now().UTC()
		if err := recordIntent(state, intent, now); err != nil {
			return err
		}
		return tombstoneWorkspace(state, workspaceID)
	})
}

// RecordOperation registers one operation for a registered workspace.
func (r *WorkspaceRegistry) RecordOperation(expectedRevision uint64, operation OperationRecord) (RegistryState, error) {
	if r == nil {
		return RegistryState{}, errors.New("workspace registry is unavailable")
	}
	if operation.OperationID == "" || operation.WorkspaceID == "" || operation.Kind == "" {
		return RegistryState{}, errors.New("operation record fields are incomplete")
	}
	return r.Update(expectedRevision, func(state *RegistryState) error {
		return recordOperation(state, operation, time.Now().UTC())
	})
}

// RecordLease binds one lease to an existing operation. The lease keeps an
// explicit holder so a stale holder can be detected by the caller.
func (r *WorkspaceRegistry) RecordLease(expectedRevision uint64, lease LeaseRecord) (RegistryState, error) {
	if r == nil {
		return RegistryState{}, errors.New("workspace registry is unavailable")
	}
	if lease.LeaseID == "" || lease.OperationID == "" || lease.Holder == "" {
		return RegistryState{}, errors.New("lease record fields are incomplete")
	}
	return r.Update(expectedRevision, func(state *RegistryState) error {
		return recordLease(state, lease, time.Now().UTC())
	})
}

// ReleaseLease retires a lease through the versioned CAS path so a crashed
// holder can be released without deleting the lease history.
func (r *WorkspaceRegistry) ReleaseLease(expectedRevision uint64, leaseID string) (RegistryState, error) {
	if r == nil {
		return RegistryState{}, errors.New("workspace registry is unavailable")
	}
	if leaseID == "" {
		return RegistryState{}, errors.New("lease id is required")
	}
	return r.Update(expectedRevision, func(state *RegistryState) error {
		for i := range state.Leases {
			if state.Leases[i].LeaseID != leaseID {
				continue
			}
			if state.Leases[i].Tombstoned {
				return errors.New("lease record is already retired")
			}
			state.Leases[i].Tombstoned = true
			state.Leases[i].State = "released"
			state.Leases[i].Revision++
			state.Leases[i].Generation++
			state.Leases[i].UpdatedAt = time.Now().UTC()
			return nil
		}
		return errors.New("lease record is unknown")
	})
}
// BindIdentityProject persists an authenticated mapping from a native project
// identity to an RBAC project and owner scope.
func (r *WorkspaceRegistry) BindIdentityProject(nativeProjectID string, identityProjectID identity.ID, ownerScope string) (RegistryState, error) {
	if r == nil || nativeProjectID == "" || identityProjectID == "" || ownerScope == "" {
		return RegistryState{}, errors.New("workspace identity mapping is incomplete")
	}
	state, err := r.State()
	if err != nil {
		return RegistryState{}, err
	}
	return r.Update(state.Revision, func(state *RegistryState) error {
		found := false
		for i := range state.Projects {
			project := &state.Projects[i]
			if project.ProjectID != nativeProjectID {
				continue
			}
			if project.Tombstoned || (project.OwnerScopeKey != "local" && project.OwnerScopeKey != ownerScope) || (project.IdentityProjectID != "" && project.IdentityProjectID != string(identityProjectID)) {
				return errors.New("workspace identity mapping conflicts with existing authority")
			}
			project.IdentityProjectID = string(identityProjectID)
			project.OwnerScopeKey = ownerScope
			project.Revision++
			project.Generation++
			project.UpdatedAt = time.Now().UTC()
			found = true
		}
		if !found {
			return errors.New("workspace native project is not registered")
		}
		return nil
	})
}

// EnsureIdentityProject records the authenticated mapping between a native
// owner project and an RBAC project/owner scope. It creates the project,
// repository and owner workspace records when the registry has no entry yet
// so a shared run that executes in the owner root resolves like a detached
// worktree. An existing mapping that disagrees is never overwritten.
func (r *WorkspaceRegistry) EnsureIdentityProject(ctx context.Context, nativeProjectID string, identityProjectID identity.ID, ownerScope string) (RegistryState, error) {
	if r == nil || nativeProjectID == "" || identityProjectID == "" || ownerScope == "" {
		return RegistryState{}, errors.New("workspace identity mapping is incomplete")
	}
	inventory, err := InventoryOwnerWorkspace(r.root)
	if err != nil || inventory.NativeProjectID != nativeProjectID {
		return RegistryState{}, errors.New("owner project identity mismatch")
	}
	ownerGit, err := gitCommonDir(ctx, r.root)
	if err != nil {
		return RegistryState{}, err
	}
	repoID := repositoryID(ownerGit)
	ownerWorkspaceID := inventory.OwnerWorkspacePathID
	state, err := r.State()
	if err != nil {
		return RegistryState{}, err
	}
	return r.Update(state.Revision, func(state *RegistryState) error {
		now := time.Now().UTC()
		projectFound := false
		for i := range state.Projects {
			project := &state.Projects[i]
			if project.ProjectID != nativeProjectID {
				continue
			}
			if project.Tombstoned || (project.OwnerScopeKey != "local" && project.OwnerScopeKey != ownerScope) || (project.IdentityProjectID != "" && project.IdentityProjectID != string(identityProjectID)) {
				return errors.New("workspace identity mapping conflicts with existing authority")
			}
			project.IdentityProjectID = string(identityProjectID)
			project.OwnerScopeKey = ownerScope
			if project.NativeProjectKey == "" {
				project.NativeProjectKey = inventory.NativeProjectKey
			}
			project.Revision++
			project.Generation++
			project.UpdatedAt = now
			projectFound = true
		}
		if !projectFound {
			state.Projects = append(state.Projects, ProjectRecord{
				ProjectID: nativeProjectID, NativeProjectKey: inventory.NativeProjectKey,
				IdentityProjectID: string(identityProjectID), OwnerScopeKey: ownerScope,
				Revision: 1, Generation: state.Generation + 1, CreatedAt: now, UpdatedAt: now,
			})
		}
		repositoryFound := false
		for _, repository := range state.Repositories {
			if repository.RepositoryID == repoID && !repository.Tombstoned {
				repositoryFound = true
				break
			}
		}
		if !repositoryFound {
			state.Repositories = append(state.Repositories, RepositoryRecord{
				RepositoryID: repoID, ProjectID: nativeProjectID, GitCommonDir: ownerGit,
				Revision: 1, Generation: state.Generation + 1, CreatedAt: now, UpdatedAt: now,
			})
		}
		workspaceFound := false
		for _, workspace := range state.Workspaces {
			if workspace.WorkspaceID == ownerWorkspaceID {
				workspaceFound = true
				break
			}
		}
		if !workspaceFound {
			state.Workspaces = append(state.Workspaces, WorkspaceRecord{
				WorkspaceID: ownerWorkspaceID, RepositoryID: repoID,
				OwnerWorkspaceID: ownerWorkspaceID, LifecycleStatus: "active",
				Revision: 1, Generation: state.Generation + 1, CreatedAt: now, UpdatedAt: now,
			})
		}
		return nil
	})
}

// ---- WS-01.06 registry inspection API -------------------------------------

// maxWorkspaceListPage bounds one page of the workspace listing API so a
// client can never ask for an unbounded response.
const maxWorkspaceListPage = 100

// WorkspaceView is the client-safe view of one workspace record. It carries
// only opaque identifiers and lifecycle state; a filesystem path, a Git
// common directory or any secret is never part of this view.
type WorkspaceView struct {
	WorkspaceID      string `json:"workspace_id"`
	OwnerWorkspaceID string `json:"owner_workspace_id"`
	RepositoryID     string `json:"repository_id"`
	LifecycleStatus  string `json:"lifecycle_status"`
	Revision         uint64 `json:"revision"`
	Generation       uint64 `json:"generation"`
	Tombstoned       bool   `json:"tombstoned"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// WorkspacePage is one bounded page of the workspace listing API.
type WorkspacePage struct {
	Workspaces []WorkspaceView `json:"workspaces"`
	Offset     int              `json:"offset"`
	Limit      int              `json:"limit"`
	Total      int              `json:"total"`
	HasMore    bool             `json:"has_more"`
	Revision   uint64           `json:"revision"`
}

// WorkspaceListRequest is a bounded, validated listing request.
type WorkspaceListRequest struct {
	Offset int
	Limit  int
}

// Validate rejects an unbounded or negative listing request before any
// registry file is read.
func (r WorkspaceListRequest) Validate() (WorkspaceListRequest, error) {
	if r.Offset < 0 {
		return r, errors.New("workspace list offset must not be negative")
	}
	if r.Limit < 0 {
		return r, errors.New("workspace list limit must not be negative")
	}
	if r.Limit == 0 {
	r.Limit = maxWorkspaceListPage
	}
	if r.Limit > maxWorkspaceListPage {
		return r, errors.New("workspace list limit exceeds the maximum page size")
	}
	return r, nil
}

// ListWorkspaces returns one bounded page of the workspace records that the
// given owner scope may see. A record whose owning project carries a
// different owner scope is never returned, so the listing cannot leak
// another owner's workspaces.
func (r *WorkspaceRegistry) ListWorkspaces(request WorkspaceListRequest, ownerScope string) (WorkspacePage, error) {
	var page WorkspacePage
	if r == nil {
		return page, errors.New("workspace registry is unavailable")
	}
	request, err := request.Validate()
	if err != nil {
		return page, err
	}
	state, err := r.State()
	if err != nil {
		return page, err
	}
	visible := make([]WorkspaceView, 0, len(state.Workspaces))
	for _, record := range state.Workspaces {
		if !workspaceVisibleToScope(state, record, ownerScope) {
			continue
		}
		visible = append(visible, workspaceViewOf(record))
	}
	page.Total = len(visible)
	page.Revision = state.Revision
	page.Offset = request.Offset
	page.Limit = request.Limit
	if request.Offset >= len(visible) {
		page.Workspaces = []WorkspaceView{}
		return page, nil
	}
	end := request.Offset + request.Limit
	if end > len(visible) {
		end = len(visible)
	}
	page.Workspaces = visible[request.Offset:end]
	page.HasMore = end < len(visible)
	return page, nil
}

// InspectWorkspace returns one workspace record in the client-safe view.
// A record outside the requested owner scope is reported as unknown so the
// caller cannot probe for another owner's workspace identifiers.
func (r *WorkspaceRegistry) InspectWorkspace(workspaceID, ownerScope string) (WorkspaceView, error) {
	var view WorkspaceView
	if r == nil {
		return view, errors.New("workspace registry is unavailable")
	}
	if workspaceID == "" {
		return view, errors.New("workspace id is required")
	}
	state, err := r.State()
	if err != nil {
		return view, err
	}
	for _, record := range state.Workspaces {
		if record.WorkspaceID != workspaceID {
			continue
		}
		if !workspaceVisibleToScope(state, record, ownerScope) {
			return view, errors.New("workspace record is unknown")
		}
		return workspaceViewOf(record), nil
	}
	return view, errors.New("workspace record is unknown")
}

// workspaceViewOf projects one record into the client-safe view. No path,
// Git common directory or secret is copied into the result.
func workspaceViewOf(record WorkspaceRecord) WorkspaceView {
	return WorkspaceView{
		WorkspaceID: record.WorkspaceID, OwnerWorkspaceID: record.OwnerWorkspaceID,
		RepositoryID: record.RepositoryID, LifecycleStatus: record.LifecycleStatus,
		Revision: record.Revision, Generation: record.Generation,
		Tombstoned: record.Tombstoned, CreatedAt: record.CreatedAt, UpdatedAt: record.UpdatedAt,
	}
}

// workspaceVisibleToScope reports whether one workspace record belongs to
// the requested owner scope. The owning project record carries the owner
// scope key, so a user scope only sees the workspaces of its own project.
func workspaceVisibleToScope(state RegistryState, record WorkspaceRecord, ownerScope string) bool {
	if ownerScope == "" {
		return false
	}
	projectID := ""
	for _, repository := range state.Repositories {
		if repository.RepositoryID == record.RepositoryID {
			projectID = repository.ProjectID
			break
		}
	}
	if projectID == "" {
		return false
	}
	for _, project := range state.Projects {
		if project.ProjectID != projectID {
			continue
		}
		return project.OwnerScopeKey == ownerScope
	}
	return false
}

// RebindWorkspace re-points one registered workspace at a new execution
// worktree through the versioned compare-and-swap path. The new worktree
// must belong to the same owner repository and carry the same native project
// identity, so a rebind can never move a workspace to a foreign repository.
// The old binding row is tombstoned in place and the new one is appended, so
// the history of both stays auditable.
func (r *WorkspaceRegistry) RebindWorkspace(ctx context.Context, expectedRevision uint64, executionWorkspaceID, executionPath, conversationID, runID, providerRef string, permissionScope []string, intents ...IntentRecord) (WorkspaceBinding, RegistryState, error) {
	var empty WorkspaceBinding
	if r == nil {
		return empty, RegistryState{}, errors.New("workspace registry is unavailable")
	}
	if executionWorkspaceID == "" || executionPath == "" || conversationID == "" || runID == "" || providerRef == "" || len(permissionScope) == 0 {
		return empty, RegistryState{}, errors.New("worktree rebind fields are incomplete")
	}
	execution, err := canonicalDirectory(executionPath)
	if err != nil {
		return empty, RegistryState{}, err
	}
	if execution == r.root {
		return empty, RegistryState{}, errors.New("rebind target must be outside the owner worktree")
	}
	ownerIdentity, err := patchtool.ReadProjectIdentity(r.root)
	if err != nil {
		return empty, RegistryState{}, errors.New("owner project identity unavailable")
	}
	childIdentity, err := patchtool.ReadProjectIdentity(execution)
	if err != nil || childIdentity.ID != ownerIdentity.ID || childIdentity.Key != ownerIdentity.Key {
		return empty, RegistryState{}, errors.New("rebind target project identity mismatch")
	}
	ownerGit, err := gitCommonDir(ctx, r.root)
	if err != nil {
		return empty, RegistryState{}, err
	}
	childGit, err := gitCommonDir(ctx, execution)
	if err != nil || !samePath(ownerGit, childGit) {
		return empty, RegistryState{}, errors.New("rebind target belongs to a different repository")
	}
	head, err := isListedWorktree(ctx, r.root, execution)
	if err != nil {
		return empty, RegistryState{}, err
	}
	now := time.Now().UTC()
	newBinding := WorkspaceBinding{
		OwnerWorkspaceID: workspaceID(r.root), ExecutionWorkspaceID: workspaceID(execution),
		WorktreePath: execution, ConversationID: conversationID, RunID: runID,
		ProviderConfigurationReference: providerRef, PermissionScope: append([]string(nil), permissionScope...),
		LifecycleStatus: "active", ProjectID: ownerIdentity.ID, GitCommonDir: ownerGit, BaseHEAD: head,
		CreatedAt: now, UpdatedAt: now,
	}
	// The rebind is one locked read-modify-write so the binding row and the
	// entity records never disagree, even across a crash.
	r.lock.Lock()
	defer r.lock.Unlock()
	release, err := lockWorkspaceRegistry(r.path)
	if err != nil {
		return empty, RegistryState{}, err
	}
	defer release()
	reg, err := r.readLocked()
	if err != nil {
		return empty, RegistryState{}, err
	}
	if reg.Revision != expectedRevision {
		return empty, RegistryState{}, errors.New("workspace registry revision mismatch")
	}
	if _, err := upgradeRegistrySchema(&reg); err != nil {
		return empty, RegistryState{}, err
	}
	oldIndex := -1
	for i := range reg.Entries {
		if reg.Entries[i].ExecutionWorkspaceID == executionWorkspaceID && reg.Entries[i].LifecycleStatus == "active" {
			oldIndex = i
			break
		}
	}
	if oldIndex < 0 {
		return empty, RegistryState{}, errors.New("active workspace binding is unknown")
	}
	for _, current := range reg.Entries {
		if current.ExecutionWorkspaceID == newBinding.ExecutionWorkspaceID {
			return empty, RegistryState{}, errors.New("rebind target is already registered")
		}
	}
	reg.Entries[oldIndex].LifecycleStatus = "rebound"
	reg.Entries[oldIndex].UpdatedAt = now
	reg.Entries = append(reg.Entries, newBinding)
	oldFound := false
	for i := range reg.Workspaces {
		if reg.Workspaces[i].WorkspaceID != executionWorkspaceID {
			continue
		}
		if reg.Workspaces[i].Tombstoned || reg.Workspaces[i].LifecycleStatus != "active" {
			return empty, RegistryState{}, errors.New("workspace record is not active")
		}
		reg.Workspaces[i].Tombstoned = true
		reg.Workspaces[i].LifecycleStatus = "rebound"
		reg.Workspaces[i].Revision++
		reg.Workspaces[i].Generation++
		reg.Workspaces[i].UpdatedAt = now
		oldFound = true
		break
	}
	if !oldFound {
		return empty, RegistryState{}, errors.New("workspace record is unknown")
	}
	if !registryHasWorkspace(&reg, newBinding.ExecutionWorkspaceID) {
		reg.Workspaces = append(reg.Workspaces, WorkspaceRecord{
			WorkspaceID: newBinding.ExecutionWorkspaceID, RepositoryID: repositoryID(ownerGit),
			OwnerWorkspaceID: newBinding.OwnerWorkspaceID, Path: newBinding.WorktreePath,
			LifecycleStatus: "active", Revision: 1, Generation: reg.Generation + 1,
			CreatedAt: now, UpdatedAt: now,
		})
}
	if len(intents) > 1 {
		return empty, RegistryState{}, errors.New("at most one rebind intent is allowed")
	}
	if len(intents) == 1 {
		intent := intents[0]
		if intent.WorkspaceID != executionWorkspaceID || intent.Kind != "rebind" {
			return empty, RegistryState{}, errors.New("rebind intent scope mismatch")
		}
		state := registryStateFromFile(&reg)
		if err := recordIntent(&state, intent, now); err != nil {
			return empty, RegistryState{}, err
		}
		reg.Intents = state.Intents
	}
	reg.Revision++
	if reg.Generation < 1 {
		reg.Generation = 1
	}
	reg.Generation++
	ensureRegistryIdentityMapping(&reg)
	if err := validateRegistrySchema(&reg); err != nil {
		return empty, RegistryState{}, err
	}
	if err := r.writeLocked(reg); err != nil {
		return empty, RegistryState{}, err
	}
	return newBinding, registryStateFromFile(&reg), nil
}

// RebindDetached creates a new detached worktree for the owner repository and
// atomically rebinds one registered workspace to it. The filesystem worktree
// and the registry binding are prepared in that order so a failed registry
// mutation never leaves a binding pointing at a missing worktree.
func (r *WorkspaceRegistry) RebindDetached(ctx context.Context, expectedRevision uint64, executionWorkspaceID, targetPath, projectID, conversationID, runID, providerRef string, permissionScope []string, intents ...IntentRecord) (WorkspaceBinding, RegistryState, error) {
	var empty WorkspaceBinding
	if r == nil {
		return empty, RegistryState{}, errors.New("workspace registry is unavailable")
	}
	prepared, err := r.prepareDetachedWorktree(ctx, targetPath, projectID)
	if err != nil {
		return empty, RegistryState{}, err
	}
	return r.RebindWorkspace(ctx, expectedRevision, executionWorkspaceID, prepared, conversationID, runID, providerRef, permissionScope, intents...)
}

// RebindTarget returns the active internal binding for a workspace when it is
// owned by the requested scope. It is for trusted server-side adapters only;
// callers must never serialize the returned filesystem path to clients.
func (r *WorkspaceRegistry) RebindTarget(workspaceID, ownerScope string) (WorkspaceBinding, error) {
	var empty WorkspaceBinding
	if r == nil || workspaceID == "" || ownerScope == "" {
		return empty, errors.New("workspace binding is unavailable")
	}
	state, err := r.State()
	if err != nil {
		return empty, err
	}
	visible := false
	for _, record := range state.Workspaces {
		if record.WorkspaceID != workspaceID || record.Tombstoned || record.LifecycleStatus != "active" {
			continue
		}
		if !workspaceVisibleToScope(state, record, ownerScope) {
			return empty, errors.New("workspace binding is unknown")
		}
		visible = true
		break
	}
	if !visible {
		return empty, errors.New("workspace binding is unknown")
	}
	r.lock.Lock()
	defer r.lock.Unlock()
	registry, err := r.readLocked()
	if err != nil {
		return empty, err
	}
	for _, binding := range registry.Entries {
		if binding.ExecutionWorkspaceID == workspaceID && binding.LifecycleStatus == "active" {
			return binding, nil
		}
	}
	return empty, errors.New("workspace binding is unknown")
}
