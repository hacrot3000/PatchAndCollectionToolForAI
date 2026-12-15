package agentrun

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"io"
)

const ownerLinkedWorktreesDirName = "worktrees"

var ownerWorkspaceTreeIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,128}$`)

// OwnerWorkspaceMode classifies how a provisioned workspace is used (WS-03.03/05).
type OwnerWorkspaceMode string

const (
	OwnerWorkspaceModePersistent  OwnerWorkspaceMode = "persistent"
	OwnerWorkspaceModeIntegration OwnerWorkspaceMode = "integration"
	OwnerWorkspaceModeEphemeralBuild OwnerWorkspaceMode = "ephemeral_build"
	OwnerWorkspaceModeRunChild    OwnerWorkspaceMode = "run_child"
)

func (m OwnerWorkspaceMode) Validate() error {
	switch m {
	case OwnerWorkspaceModePersistent, OwnerWorkspaceModeIntegration, OwnerWorkspaceModeEphemeralBuild, OwnerWorkspaceModeRunChild:
		return nil
	default:
		return fmt.Errorf("unknown owner workspace mode: %q", m)
	}
}

// ValidateOwnerWorkspaceTreeID rejects path segments unsafe for host-provisioned trees.
func ValidateOwnerWorkspaceTreeID(id string) error {
	id = strings.TrimSpace(id)
	if id == "" || strings.Contains(id, string(filepath.Separator)) || strings.Contains(id, "..") {
		return errors.New("invalid owner workspace tree id")
	}
	if !ownerWorkspaceTreeIDPattern.MatchString(id) {
		return errors.New("invalid owner workspace tree id")
	}
	return nil
}

// UniqueWorktreeDir returns a dedicated linked-worktree directory for workspaceID.
func (l OwnerGitLayout) UniqueWorktreeDir(workspaceID string) (string, error) {
	if err := ValidateOwnerWorkspaceTreeID(workspaceID); err != nil {
		return "", err
	}
	base := filepath.Join(l.repoRoot(), ownerLinkedWorktreesDirName)
	candidate := filepath.Join(base, workspaceID)
	clean := filepath.Clean(candidate)
	rel, err := filepath.Rel(filepath.Clean(base), clean)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") || strings.Contains(rel, string(filepath.Separator)+"..") {
		return "", errors.New("worktree path escapes owner repository root")
	}
	return clean, nil
}

// OwnerWorkspaceIdentityAdapter binds native project identity to registry inventory.
type OwnerWorkspaceIdentityAdapter struct {
	Inventory WorkspaceIdentityInventory
}

// NewOwnerWorkspaceIdentityAdapter records the native identity adapter for an owner root.
func NewOwnerWorkspaceIdentityAdapter(ownerRoot string) (OwnerWorkspaceIdentityAdapter, error) {
	inv, err := InventoryOwnerWorkspace(ownerRoot)
	if err != nil {
		return OwnerWorkspaceIdentityAdapter{}, err
	}
	return OwnerWorkspaceIdentityAdapter{Inventory: inv}, nil
}

// OwnerRuntimeNamespace scopes ephemeral runtime state for one workspace binding.
func OwnerRuntimeNamespace(runtimeScope, workspaceID string) (string, error) {
	runtimeScope = strings.TrimSpace(runtimeScope)
	workspaceID = strings.TrimSpace(workspaceID)
	if runtimeScope == "" || workspaceID == "" {
		return "", errors.New("runtime namespace scope is incomplete")
	}
	if strings.ContainsAny(runtimeScope, "\r\n\x00") || strings.ContainsAny(workspaceID, "\r\n\x00/\\") {
		return "", errors.New("runtime namespace scope is invalid")
	}
	return "taskdeck-workspace-runtime:" + runtimeScope + ":" + workspaceID, nil
}

// OwnerWorkspaceProvisionPlan is the typed host layout for a provisioned workspace tree.
type OwnerWorkspaceProvisionPlan struct {
	Layout           OwnerGitLayout
	WorkspaceID      string
	Mode             OwnerWorkspaceMode
	TreePath         string
	GitCommonDir     string
	GitWorkTreeRoot  string
	RuntimeNamespace string
	Identity         OwnerWorkspaceIdentityAdapter
}

// PlanOwnerWorkspaceProvision resolves paths and namespace without mutating disk.
func PlanOwnerWorkspaceProvision(layout OwnerGitLayout, workspaceID string, mode OwnerWorkspaceMode, runtimeScope, ownerRoot string) (OwnerWorkspaceProvisionPlan, error) {
	var plan OwnerWorkspaceProvisionPlan
	if err := mode.Validate(); err != nil {
		return plan, err
	}
	treePath, err := layout.UniqueWorktreeDir(workspaceID)
	if err != nil {
		return plan, err
	}
	adapter, err := NewOwnerWorkspaceIdentityAdapter(ownerRoot)
	if err != nil {
		return plan, err
	}
	ns, err := OwnerRuntimeNamespace(runtimeScope, workspaceID)
	if err != nil {
		return plan, err
	}
	plan = OwnerWorkspaceProvisionPlan{
		Layout:           layout,
		WorkspaceID:      workspaceID,
		Mode:             mode,
		TreePath:         treePath,
		GitCommonDir:     layout.GitStateDir(),
		GitWorkTreeRoot:  layout.WorktreeDir(),
		RuntimeNamespace: ns,
		Identity:         adapter,
	}
	return plan, nil
}

func readGitdirBacklink(gitFile string) (string, error) {
	info, err := os.Lstat(gitFile)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("worktree .git must be a regular gitdir file")
	}
	f, err := os.Open(gitFile)
	if err != nil {
		return "", err
	}
	defer f.Close()
	buf, err := io.ReadAll(io.LimitReader(f, 4096))
	if err != nil {
		return "", err
	}
	line := strings.TrimSpace(string(buf))
	const prefix = "gitdir: "
	if !strings.HasPrefix(line, prefix) {
		return "", errors.New("worktree .git is not a gitdir pointer")
	}
	path := strings.TrimSpace(strings.TrimPrefix(line, prefix))
	if path == "" {
		return "", errors.New("worktree gitdir is empty")
	}
	if !filepath.IsAbs(path) {
		return "", errors.New("worktree gitdir must be absolute")
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", errors.New("worktree gitdir is unavailable")
	}
	return filepath.Clean(resolved), nil
}

// VerifyOwnerGitWorktreeBacklink checks .git metadata belongs to the owner layout.
func VerifyOwnerGitWorktreeBacklink(treePath string, layout OwnerGitLayout) error {
	canonical, err := canonicalDirectory(treePath)
	if err != nil {
		return err
	}
	gitPath := filepath.Join(canonical, ".git")
	info, err := os.Lstat(gitPath)
	if err != nil {
		return fmt.Errorf("worktree git backlink: %w", err)
	}
	if info.IsDir() {
		if !samePath(canonical, layout.WorktreeDir()) {
			return errors.New("primary worktree path does not match owner layout")
		}
		return nil
	}
	gitdir, err := readGitdirBacklink(gitPath)
	if err != nil {
		return err
	}
	expected := filepath.Clean(layout.GitStateDir())
	if !samePath(gitdir, expected) && !strings.HasPrefix(gitdir, expected+string(filepath.Separator)) {
		return errors.New("worktree gitdir does not belong to owner repository metadata")
	}
	return nil
}

// VerifyOwnerGitCommonDir confirms the tree shares the owner git common directory.
func VerifyOwnerGitCommonDir(ctx context.Context, treePath, expectedCommon string) error {
	common, err := gitCommonDir(ctx, treePath)
	if err != nil {
		return err
	}
	if !samePath(common, expectedCommon) {
		return errors.New("worktree git common-dir does not match owner repository")
	}
	return nil
}

// HostManagedWorktreesRoot returns the parent directory for provisioned linked trees (WS-03.04).
func (l OwnerGitLayout) HostManagedWorktreesRoot() string {
	return filepath.Join(l.repoRoot(), ownerLinkedWorktreesDirName)
}

// ContainsHostManagedTreePath reports whether canonicalPath is under owner layout control.
func (l OwnerGitLayout) ContainsHostManagedTreePath(canonicalPath string) (bool, error) {
	if strings.TrimSpace(canonicalPath) == "" {
		return false, errors.New("tree path is required")
	}
	if samePath(canonicalPath, l.WorktreeDir()) {
		return true, nil
	}
	base := filepath.Clean(l.HostManagedWorktreesRoot())
	target := filepath.Clean(canonicalPath)
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return false, nil
	}
	if rel == "." || strings.HasPrefix(rel, "..") || strings.Contains(rel, string(filepath.Separator)+"..") {
		return false, nil
	}
	return true, nil
}

// OwnerWorkspaceTeardownRequest describes a requested workspace teardown (WS-03.05).
type OwnerWorkspaceTeardownRequest struct {
	Mode              OwnerWorkspaceMode
	WorkspaceID       string
	ParentWorkspaceID string
	DeleteBranchRef   bool
	PruneWorktreeList bool
}

// OwnerWorkspaceTeardownPlan lists allowed git-side effects for one teardown.
type OwnerWorkspaceTeardownPlan struct {
	RemoveLinkedWorktree bool
	DeleteBranchRef      bool
	PruneStaleWorktrees  bool
}

// OwnerWorkspaceLifecycleTraits classifies durable vs ephemeral workspace modes.
type OwnerWorkspaceLifecycleTraits struct {
	Durable                 bool
	Ephemeral               bool
	DetachedRunChild          bool
	ProtectParentOnTeardown bool
}

// LifecycleTraitsForOwnerWorkspaceMode maps registry modes to lifecycle behavior.
func LifecycleTraitsForOwnerWorkspaceMode(mode OwnerWorkspaceMode) (OwnerWorkspaceLifecycleTraits, error) {
	if err := mode.Validate(); err != nil {
		return OwnerWorkspaceLifecycleTraits{}, err
	}
	switch mode {
	case OwnerWorkspaceModePersistent:
		return OwnerWorkspaceLifecycleTraits{Durable: true}, nil
	case OwnerWorkspaceModeIntegration:
		return OwnerWorkspaceLifecycleTraits{Durable: true}, nil
	case OwnerWorkspaceModeEphemeralBuild:
		return OwnerWorkspaceLifecycleTraits{Ephemeral: true}, nil
	case OwnerWorkspaceModeRunChild:
		return OwnerWorkspaceLifecycleTraits{
			Ephemeral: true, DetachedRunChild: true, ProtectParentOnTeardown: true,
		}, nil
	default:
		return OwnerWorkspaceLifecycleTraits{}, fmt.Errorf("unknown owner workspace mode: %q", mode)
	}
}

// DecideOwnerWorkspaceTeardown enforces mode-specific teardown policy.
func DecideOwnerWorkspaceTeardown(req OwnerWorkspaceTeardownRequest) (OwnerWorkspaceTeardownPlan, error) {
	traits, err := LifecycleTraitsForOwnerWorkspaceMode(req.Mode)
	if err != nil {
		return OwnerWorkspaceTeardownPlan{}, err
	}
	if strings.TrimSpace(req.WorkspaceID) == "" {
		return OwnerWorkspaceTeardownPlan{}, errors.New("workspace id is required for teardown")
	}
	parent := strings.TrimSpace(req.ParentWorkspaceID)
	if traits.ProtectParentOnTeardown {
		if parent == "" {
			return OwnerWorkspaceTeardownPlan{}, errors.New("run-child teardown requires parent workspace id")
		}
		if parent == req.WorkspaceID {
			return OwnerWorkspaceTeardownPlan{}, errors.New("run-child teardown cannot target the parent workspace")
		}
		if req.DeleteBranchRef {
			return OwnerWorkspaceTeardownPlan{}, errors.New("run-child lifecycle must not delete branch refs")
		}
	}
	if req.DeleteBranchRef && (req.Mode == OwnerWorkspaceModePersistent || req.Mode == OwnerWorkspaceModeIntegration) {
		return OwnerWorkspaceTeardownPlan{}, errors.New("durable workspace teardown cannot delete branch refs through this policy")
	}
	plan := OwnerWorkspaceTeardownPlan{RemoveLinkedWorktree: traits.Ephemeral}
	if req.PruneWorktreeList && !traits.ProtectParentOnTeardown {
		plan.PruneStaleWorktrees = true
	}
	if req.DeleteBranchRef && traits.Ephemeral && !traits.ProtectParentOnTeardown {
		plan.DeleteBranchRef = true
	}
	return plan, nil
}

// BuildOwnerWorktreeRemoveArgv returns git argv after -C for removing one linked worktree.
func BuildOwnerWorktreeRemoveArgv(worktreePath string, force bool) ([]string, error) {
	if err := ValidateOwnerWorktreePath(worktreePath); err != nil {
		return nil, err
	}
	path := filepath.Clean(strings.TrimSpace(worktreePath))
	argv := []string{"worktree", "remove", "--"}
	if force {
		argv = append(argv, "--force")
	}
	argv = append(argv, path)
	return argv, nil
}

// OwnerWorkspaceRemovalIntent classifies lifecycle mutations (WS-03.06).
type OwnerWorkspaceRemovalIntent string

const (
	OwnerWorkspaceRemovalIntentArchive     OwnerWorkspaceRemovalIntent = "archive"
	OwnerWorkspaceRemovalIntentRemoveTree OwnerWorkspaceRemovalIntent = "remove_tree"
)

// OwnerWorkspaceHygieneReview captures pre-archive/remove Git and scheduler signals.
type OwnerWorkspaceHygieneReview struct {
	DirtyWorktree        bool
	IgnoredDataToKeep    bool
	UntrackedPresent     bool
	UnpushedCommits      bool
	StashPresent         bool
	ActiveRefs           bool
	ScheduledWork        bool
	Unknown              bool
	OperatorApproved     bool
}

// OwnerWorkspaceArchiveRemovePlan is the typed outcome of archive/remove review.
type OwnerWorkspaceArchiveRemovePlan struct {
	AllowRegistryArchive bool
	AllowWorktreeRemove  bool
	RequiresReview       bool
}

// OwnerWorkspaceDisplayRenameRequest updates UI label only; IDs and paths stay fixed.
type OwnerWorkspaceDisplayRenameRequest struct {
	WorkspaceID              string
	OwnerWorkspaceID         string
	WorktreePath             string
	NewDisplayName           string
	AttemptPathChange        string
	AttemptRebindWorkspaceID string
}

// OwnerWorkspaceDisplayRenamePlan records the sole mutable display field.
type OwnerWorkspaceDisplayRenamePlan struct {
	WorkspaceID   string
	DisplayName   string
}

// DecideOwnerWorkspaceDisplayRename rejects path, id or rebind changes (WS-03.06).
func DecideOwnerWorkspaceDisplayRename(req OwnerWorkspaceDisplayRenameRequest) (OwnerWorkspaceDisplayRenamePlan, error) {
	if strings.TrimSpace(req.WorkspaceID) == "" {
		return OwnerWorkspaceDisplayRenamePlan{}, errors.New("workspace id is required for display rename")
	}
	if strings.TrimSpace(req.NewDisplayName) == "" {
		return OwnerWorkspaceDisplayRenamePlan{}, errors.New("display name is required")
	}
	if p := strings.TrimSpace(req.AttemptPathChange); p != "" && p != req.WorktreePath {
		return OwnerWorkspaceDisplayRenamePlan{}, errors.New("display rename cannot change worktree path")
	}
	if rb := strings.TrimSpace(req.AttemptRebindWorkspaceID); rb != "" && rb != req.WorkspaceID && rb != req.OwnerWorkspaceID {
		return OwnerWorkspaceDisplayRenamePlan{}, errors.New("display rename cannot rebind workspace id")
	}
	return OwnerWorkspaceDisplayRenamePlan{WorkspaceID: req.WorkspaceID, DisplayName: strings.TrimSpace(req.NewDisplayName)}, nil
}

// DecideOwnerWorkspaceArchiveRemove gates archive and tree removal; never mandates deletion.
func DecideOwnerWorkspaceArchiveRemove(intent OwnerWorkspaceRemovalIntent, review OwnerWorkspaceHygieneReview) (OwnerWorkspaceArchiveRemovePlan, error) {
	switch intent {
	case OwnerWorkspaceRemovalIntentArchive, OwnerWorkspaceRemovalIntentRemoveTree:
	default:
		return OwnerWorkspaceArchiveRemovePlan{}, fmt.Errorf("unknown workspace removal intent: %q", intent)
	}
	if review.Unknown && !review.OperatorApproved {
		return OwnerWorkspaceArchiveRemovePlan{}, errors.New("workspace hygiene is unknown; operator review required")
	}
	needsReview := review.DirtyWorktree || review.IgnoredDataToKeep || review.UntrackedPresent ||
		review.UnpushedCommits || review.StashPresent || review.ActiveRefs || review.ScheduledWork
	if needsReview && !review.OperatorApproved {
		return OwnerWorkspaceArchiveRemovePlan{}, errors.New("workspace archive/remove requires operator review")
	}
	plan := OwnerWorkspaceArchiveRemovePlan{RequiresReview: needsReview}
	switch intent {
	case OwnerWorkspaceRemovalIntentArchive:
		plan.AllowRegistryArchive = true
	case OwnerWorkspaceRemovalIntentRemoveTree:
		plan.AllowWorktreeRemove = !review.Unknown && (!needsReview || review.OperatorApproved)
	}
	return plan, nil
}

// RefuseMandatoryOwnerWorktreeForceRemove blocks non-consensual force removal.
func RefuseMandatoryOwnerWorktreeForceRemove(force bool, approved bool) error {
	if force && !approved {
		return errors.New("mandatory force worktree remove is not allowed")
	}
	return nil
}
// OwnerWorktreeIntegrityState classifies registry/Git drift signals (WS-03.07).
type OwnerWorktreeIntegrityState string

const (
	OwnerWorktreeIntegrityHealthy            OwnerWorktreeIntegrityState = "healthy"
	OwnerWorktreeIntegrityMissingGitMetadata OwnerWorktreeIntegrityState = "missing_git_metadata"
	OwnerWorktreeIntegrityMissingTreePath    OwnerWorktreeIntegrityState = "missing_tree_path"
	OwnerWorktreeIntegrityInterruptedAdd     OwnerWorktreeIntegrityState = "interrupted_add"
	OwnerWorktreeIntegrityInterruptedPrune   OwnerWorktreeIntegrityState = "interrupted_prune"
	OwnerWorktreeIntegrityLocked             OwnerWorktreeIntegrityState = "locked"
	OwnerWorktreeIntegrityOwnershipUnknown   OwnerWorktreeIntegrityState = "ownership_unknown"
)

// OwnerWorktreeReconcileAction names allowed admin outcomes without deleting user data.
type OwnerWorktreeReconcileAction string

const (
	OwnerWorktreeReconcileRefreshRegistry OwnerWorktreeReconcileAction = "refresh_registry"
	OwnerWorktreeReconcileAdminRestore    OwnerWorktreeReconcileAction = "admin_restore"
	OwnerWorktreeReconcilePruneStaleAdmin OwnerWorktreeReconcileAction = "prune_stale_admin"
	OwnerWorktreeReconcileUnlockReview    OwnerWorktreeReconcileAction = "unlock_review"
	OwnerWorktreeReconcileQuarantine      OwnerWorktreeReconcileAction = "quarantine"
)

// OwnerWorktreeReconcileRequest bundles evidence for reconcile policy.
type OwnerWorktreeReconcileRequest struct {
	State             OwnerWorktreeIntegrityState
	RegistryBound     bool
	OwnershipVerified bool
	AdminRestoreOK    bool
	OperatorApproved  bool
}

// OwnerWorktreeReconcilePlan is the typed reconcile outcome.
type OwnerWorktreeReconcilePlan struct {
	Action           OwnerWorktreeReconcileAction
	RunWorktreePrune bool
	PreserveTreeData bool
}

// ParseOwnerWorktreeIntegrityState normalizes integrity labels from inventory APIs.
func ParseOwnerWorktreeIntegrityState(raw string) (OwnerWorktreeIntegrityState, error) {
	raw = strings.TrimSpace(strings.ToLower(raw))
	switch OwnerWorktreeIntegrityState(raw) {
	case OwnerWorktreeIntegrityHealthy, OwnerWorktreeIntegrityMissingGitMetadata,
		OwnerWorktreeIntegrityMissingTreePath, OwnerWorktreeIntegrityInterruptedAdd,
		OwnerWorktreeIntegrityInterruptedPrune, OwnerWorktreeIntegrityLocked,
		OwnerWorktreeIntegrityOwnershipUnknown:
		return OwnerWorktreeIntegrityState(raw), nil
	default:
		return "", fmt.Errorf("unknown worktree integrity state: %q", raw)
	}
}

// DecideOwnerWorktreeReconcile chooses refresh, admin restore, quarantine, or prune without mandating deletion.
func DecideOwnerWorktreeReconcile(req OwnerWorktreeReconcileRequest) (OwnerWorktreeReconcilePlan, error) {
	switch req.State {
	case OwnerWorktreeIntegrityHealthy:
		return OwnerWorktreeReconcilePlan{Action: OwnerWorktreeReconcileRefreshRegistry, PreserveTreeData: true}, nil
	case OwnerWorktreeIntegrityOwnershipUnknown:
		return OwnerWorktreeReconcilePlan{Action: OwnerWorktreeReconcileQuarantine, PreserveTreeData: true}, nil
	case OwnerWorktreeIntegrityMissingGitMetadata, OwnerWorktreeIntegrityMissingTreePath:
		if !req.OwnershipVerified {
			return OwnerWorktreeReconcilePlan{Action: OwnerWorktreeReconcileQuarantine, PreserveTreeData: true}, nil
		}
		if req.AdminRestoreOK && req.OperatorApproved {
			return OwnerWorktreeReconcilePlan{Action: OwnerWorktreeReconcileAdminRestore, PreserveTreeData: true}, nil
		}
		return OwnerWorktreeReconcilePlan{}, errors.New("missing git metadata or tree path requires admin restore with verified ownership")
	case OwnerWorktreeIntegrityInterruptedAdd:
		if !req.RegistryBound && !req.OwnershipVerified {
			return OwnerWorktreeReconcilePlan{Action: OwnerWorktreeReconcileQuarantine, PreserveTreeData: true}, nil
		}
		if req.OperatorApproved {
			return OwnerWorktreeReconcilePlan{Action: OwnerWorktreeReconcileAdminRestore, PreserveTreeData: true}, nil
		}
		return OwnerWorktreeReconcilePlan{}, errors.New("interrupted worktree add requires operator review")
	case OwnerWorktreeIntegrityInterruptedPrune:
		if !req.OperatorApproved {
			return OwnerWorktreeReconcilePlan{}, errors.New("interrupted worktree prune requires operator approval")
		}
		return OwnerWorktreeReconcilePlan{
			Action:           OwnerWorktreeReconcilePruneStaleAdmin,
			RunWorktreePrune: true,
			PreserveTreeData: true,
		}, nil
	case OwnerWorktreeIntegrityLocked:
		return OwnerWorktreeReconcilePlan{Action: OwnerWorktreeReconcileUnlockReview, PreserveTreeData: true}, nil
	default:
		return OwnerWorktreeReconcilePlan{}, fmt.Errorf("unknown worktree integrity state: %q", req.State)
	}
}

// RefuseOwnerWorktreeReconcileDelete blocks destructive repair that would drop tree data.
func RefuseOwnerWorktreeReconcileDelete(deleteTree bool, approved bool) error {
	if deleteTree && !approved {
		return errors.New("worktree reconcile cannot delete tree data without operator approval")
	}
	return nil
}

// BuildOwnerWorktreePruneArgv returns git argv after -C for metadata-only prune.
func BuildOwnerWorktreePruneArgv() []string {
	return []string{"worktree", "prune"}
}

// OwnerWorkspaceExecutionHostKind classifies where a workspace tree executes (WS-03.08).
type OwnerWorkspaceExecutionHostKind string

const (
	OwnerWorkspaceExecutionHostKindHost      OwnerWorkspaceExecutionHostKind = "host"
	OwnerWorkspaceExecutionHostKindContainer OwnerWorkspaceExecutionHostKind = "container"
)

// OwnerWorkspaceExecutionMetadata records host/container scope for registry inventory.
type OwnerWorkspaceExecutionMetadata struct {
	HostKind          OwnerWorkspaceExecutionHostKind
	ContainerID       string
	RuntimeNamespace  string
	WorktreePath      string
}

// BuildOwnerWorkspaceExecutionMetadata binds runtime namespace and tree path for host or container.
func BuildOwnerWorkspaceExecutionMetadata(kind OwnerWorkspaceExecutionHostKind, containerID, runtimeNamespace, worktreePath string) (OwnerWorkspaceExecutionMetadata, error) {
	switch kind {
	case OwnerWorkspaceExecutionHostKindHost, OwnerWorkspaceExecutionHostKindContainer:
	default:
		return OwnerWorkspaceExecutionMetadata{}, fmt.Errorf("unknown execution host kind: %q", kind)
	}
	containerID = strings.TrimSpace(containerID)
	if kind == OwnerWorkspaceExecutionHostKindContainer && containerID == "" {
		return OwnerWorkspaceExecutionMetadata{}, errors.New("container id is required for container execution metadata")
	}
	if kind == OwnerWorkspaceExecutionHostKindHost && containerID != "" {
		return OwnerWorkspaceExecutionMetadata{}, errors.New("container id must be empty for host execution metadata")
	}
	if strings.TrimSpace(runtimeNamespace) == "" {
		return OwnerWorkspaceExecutionMetadata{}, errors.New("runtime namespace is required")
	}
	if err := ValidateOwnerWorktreePath(worktreePath); err != nil {
		return OwnerWorkspaceExecutionMetadata{}, err
	}
	return OwnerWorkspaceExecutionMetadata{
		HostKind:         kind,
		ContainerID:      containerID,
		RuntimeNamespace: strings.TrimSpace(runtimeNamespace),
		WorktreePath:     filepath.Clean(strings.TrimSpace(worktreePath)),
	}, nil
}
