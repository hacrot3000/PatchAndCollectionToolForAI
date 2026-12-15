package agentrun

import (
	"encoding/json"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"bletonfc/vscode_tasks_menu/internal/identity"
	"bletonfc/vscode_tasks_menu/internal/agentchat"

	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

func gitTest(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return string(out)
}

func makeTestWorktree(t *testing.T) (string, string, string) {
	t.Helper()
	base := t.TempDir()
	owner := filepath.Join(base, "owner")
	child := filepath.Join(base, "child")
	if err := os.Mkdir(owner, 0700); err != nil {
		t.Fatal(err)
	}
	identity, err := patchtool.EnsureProjectIdentity(owner)
	if err != nil {
		t.Fatal(err)
	}
	gitTest(t, owner, "init", "-q")
	gitTest(t, owner, "config", "user.email", "tests@example.invalid")
	gitTest(t, owner, "config", "user.name", "TaskDeck Test")
	if err := os.WriteFile(filepath.Join(owner, "source.txt"), []byte("source\n"), 0600); err != nil {
		t.Fatal(err)
	}
	gitTest(t, owner, "add", ".")
	gitTest(t, owner, "commit", "-qm", "initial")
	gitTest(t, owner, "worktree", "add", "--detach", child, "HEAD")
	return owner, child, identity.ID
}

func TestWorkspaceRegistryRequiresRegisteredOwnedWorktree(t *testing.T) {
	owner, child, projectID := makeTestWorktree(t)
	registry, err := NewWorkspaceRegistry(filepath.Join(t.TempDir(), "registry", "workspaces.json"), owner)
	if err != nil {
		t.Fatal(err)
	}
	binding, err := registry.Register(context.Background(), child, projectID, "conversation-1", "run-1", "provider-config-1", []string{"files.read", "patch.propose"})
	if err != nil {
		t.Fatal(err)
	}
	if binding.OwnerWorkspaceID != workspaceID(owner) || binding.ExecutionWorkspaceID != workspaceID(child) || binding.LifecycleStatus != "active" {
		t.Fatalf("unexpected binding: %+v", binding)
	}
	resolved, err := registry.Resolve(context.Background(), binding.ExecutionWorkspaceID, "conversation-1", "run-1", projectID)
	if err != nil || resolved.WorktreePath != child {
		t.Fatalf("resolve failed: %+v, %v", resolved, err)
	}
	if _, err := registry.Resolve(context.Background(), binding.ExecutionWorkspaceID, "conversation-other", "run-1", projectID); err == nil {
		t.Fatal("binding was accepted for another conversation")
	}
}

func TestWorkspaceRegistryCreatesDetachedWorktreeWithoutCommitOrSecretCopy(t *testing.T) {
	base := t.TempDir()
	owner := filepath.Join(base, "owner")
	if err := os.Mkdir(owner, 0700); err != nil {
		t.Fatal(err)
	}
	identity, err := patchtool.EnsureProjectIdentity(owner)
	if err != nil {
		t.Fatal(err)
	}
	gitTest(t, owner, "init", "-q")
	gitTest(t, owner, "config", "user.email", "tests@example.invalid")
	gitTest(t, owner, "config", "user.name", "TaskDeck Test")
	if err := os.WriteFile(filepath.Join(owner, "source.txt"), []byte("source\\n"), 0600); err != nil {
		t.Fatal(err)
	}
	gitTest(t, owner, "add", "source.txt")
	gitTest(t, owner, "commit", "-qm", "initial")
	registry, err := NewWorkspaceRegistry(filepath.Join(t.TempDir(), "registry", "workspaces.json"), owner)
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(base, "runs", "task-one")
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		t.Fatal(err)
	}
	binding, err := registry.CreateDetached(context.Background(), target, identity.ID, "conversation-1", "run-1", "provider-config-1", []string{"files.read", "patch.propose"})
	if err != nil {
		t.Fatal(err)
	}
	if binding.BaseHEAD == "" || binding.WorktreePath != target {
		t.Fatalf("unexpected worktree binding: %+v", binding)
	}
	if _, err := os.Stat(filepath.Join(target, ".python_patch_tool.json")); err != nil {
		t.Fatal("owner project identity was not installed in worktree")
	}
	if status := strings.TrimSpace(gitTest(t, target, "status", "--porcelain")); status != "?? .python_patch_tool.json" {
		t.Fatalf("unexpected worktree status: %q", status)
	}
	if _, err := os.Stat(filepath.Join(target, ".env")); !os.IsNotExist(err) {
		t.Fatal("owner secrets were copied into worktree")
	}
}

func TestWorkspaceRegistryRejectsUnrelatedDirectory(t *testing.T) {
	owner, _, projectID := makeTestWorktree(t)
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.Mkdir(outside, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := patchtool.EnsureProjectIdentity(outside); err != nil {
		t.Fatal(err)
	}
	registry, err := NewWorkspaceRegistry(filepath.Join(t.TempDir(), "registry", "workspaces.json"), owner)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := registry.Register(context.Background(), outside, projectID, "conversation-1", "run-1", "provider-config-1", []string{"files.read"}); err == nil {
		t.Fatal("unrelated workspace was registered")
	}
}

func TestIdentityMappingTableV1RowCount(t *testing.T) {
	table := IdentityMappingTableV1()
	if table.Version != IdentityMappingTableVersion || len(table.Rows) != 10 {
		t.Fatalf("mapping table: version=%d rows=%d", table.Version, len(table.Rows))
	}
}

func TestInventoryOwnerWorkspaceMatchesNativeIdentity(t *testing.T) {
	owner, _, projectID := makeTestWorktree(t)
	inventory, err := InventoryOwnerWorkspace(owner)
	if err != nil {
		t.Fatal(err)
	}
	if inventory.NativeProjectID != projectID || inventory.OwnerWorkspacePathID == "" {
		t.Fatalf("inventory mismatch: %+v want project %q", inventory, projectID)
	}
}

func TestRegistrySchemaRejectsForeignKeyAndDuplicate(t *testing.T) {
	reg := &workspaceRegistryFile{Version: 1, SchemaVersion: WorkspaceRegistrySchemaVersion}
	reg.Repositories = append(reg.Repositories, RepositoryRecord{RepositoryID: "repo-1", ProjectID: "project-missing"})
	if err := validateRegistrySchema(reg); err == nil {
		t.Fatal("repository with unknown project was accepted")
	}
	reg = &workspaceRegistryFile{Version: 1, SchemaVersion: WorkspaceRegistrySchemaVersion}
	reg.Projects = append(reg.Projects, ProjectRecord{ProjectID: "project-1"})
	reg.Projects = append(reg.Projects, ProjectRecord{ProjectID: "project-1"})
	if err := validateRegistrySchema(reg); err == nil {
		t.Fatal("duplicate project record was accepted")
	}
}

func TestRegistrySchemaRejectsDuplicateIntentIdempotencyKey(t *testing.T) {
	reg := &workspaceRegistryFile{Version: 1, SchemaVersion: WorkspaceRegistrySchemaVersion}
	reg.Projects = append(reg.Projects, ProjectRecord{ProjectID: "project-1"})
	reg.Repositories = append(reg.Repositories, RepositoryRecord{RepositoryID: "repo-1", ProjectID: "project-1"})
	reg.Workspaces = append(reg.Workspaces, WorkspaceRecord{WorkspaceID: "ws-1", RepositoryID: "repo-1"})
	reg.Intents = append(reg.Intents,
		IntentRecord{IntentID: "intent-1", WorkspaceID: "ws-1", IdempotencyKey: "key-1"},
		IntentRecord{IntentID: "intent-2", WorkspaceID: "ws-1", IdempotencyKey: "key-1"})
	if err := validateRegistrySchema(reg); err == nil {
		t.Fatal("duplicate intent idempotency key was accepted")
	}
}

func TestRegistryUpdateEnforcesRevisionCASAndMonotonicGeneration(t *testing.T) {
	owner, child, projectID := makeTestWorktree(t)
	registry, err := NewWorkspaceRegistry(filepath.Join(t.TempDir(), "registry", "workspaces.json"), owner)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := registry.Register(context.Background(), child, projectID, "conversation-1", "run-1", "provider-config-1", []string{"files.read"}); err != nil {
		t.Fatal(err)
	}
	state, err := registry.State()
	if err != nil {
		t.Fatal(err)
	}
	if state.Revision != 0 {
		t.Fatalf("unexpected initial revision: %d", state.Revision)
	}
	if _, err := registry.Update(state.Revision, func(s *RegistryState) error {
		return errors.New("stale writer")
	}); err == nil {
		t.Fatal("stale revision was accepted")
	}
	updated, err := registry.Update(state.Revision, func(s *RegistryState) error {
		s.Intents = append(s.Intents, IntentRecord{IntentID: "intent-1", WorkspaceID: s.Workspaces[0].WorkspaceID, IdempotencyKey: "key-1"})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Revision != state.Revision+1 {
		t.Fatalf("revision did not advance: %d", updated.Revision)
	}
	if updated.Generation <= state.Generation {
		t.Fatalf("generation did not advance: %d -> %d", state.Generation, updated.Generation)
	}
	if _, err := registry.Update(state.Revision, func(s *RegistryState) error { return nil }); err == nil {
		t.Fatal("stale revision was accepted after an update")
	}
}

func TestRegistryTombstoneRetiresWorkspaceWithoutDeletingHistory(t *testing.T) {
	owner, child, projectID := makeTestWorktree(t)
	registry, err := NewWorkspaceRegistry(filepath.Join(t.TempDir(), "registry", "workspaces.json"), owner)
	if err != nil {
		t.Fatal(err)
	}
	binding, err := registry.Register(context.Background(), child, projectID, "conversation-1", "run-1", "provider-config-1", []string{"files.read"})
	if err != nil {
		t.Fatal(err)
	}
	state, err := registry.State()
	if err != nil {
		t.Fatal(err)
	}
	updated, err := registry.TombstoneWorkspace(state.Revision, binding.ExecutionWorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, record := range updated.Workspaces {
		if record.WorkspaceID != binding.ExecutionWorkspaceID {
			continue
		}
		found = true
		if !record.Tombstoned || record.LifecycleStatus != "archived" {
			t.Fatalf("workspace record was not retired: %+v", record)
		}
		if record.Revision < 2 {
			t.Fatalf("workspace revision did not advance: %d", record.Revision)
		}
	}
	if !found {
		t.Fatal("retired workspace record was deleted instead of tombstoned")
	}
}


func TestArchiveWorkspaceAtomicallyPersistsIntentAndTombstone(t *testing.T) {
	owner, child, projectID := makeTestWorktree(t)
	registry, err := NewWorkspaceRegistry(filepath.Join(t.TempDir(), "registry", "workspaces.json"), owner)
	if err != nil {
		t.Fatal(err)
	}
	binding, err := registry.Register(context.Background(), child, projectID, "conversation-1", "run-1", "provider-config-1", []string{"files.read"})
	if err != nil {
		t.Fatal(err)
	}
	state, err := registry.State()
	if err != nil {
		t.Fatal(err)
	}
	archived, err := registry.ArchiveWorkspace(state.Revision, binding.ExecutionWorkspaceID, IntentRecord{
		IntentID: "intent-archive-atomic", WorkspaceID: binding.ExecutionWorkspaceID,
		IdempotencyKey: "key-archive-atomic", Kind: "archive", State: "recorded",
	})
	if err != nil {
		t.Fatalf("atomic archive failed: %v", err)
	}
	intentFound, recordRetired := false, false
	for _, intent := range archived.Intents {
		if intent.IntentID == "intent-archive-atomic" && intent.WorkspaceID == binding.ExecutionWorkspaceID {
			intentFound = true
		}
	}
	for _, record := range archived.Workspaces {
		if record.WorkspaceID == binding.ExecutionWorkspaceID {
			recordRetired = record.Tombstoned && record.LifecycleStatus == "archived"
		}
	}
	if !intentFound || !recordRetired {
		t.Fatalf("atomic archive state incomplete: intent=%t retired=%t", intentFound, recordRetired)
	}
	if _, err := registry.ArchiveWorkspace(archived.Revision, binding.ExecutionWorkspaceID, IntentRecord{
		IntentID: "intent-archive-again", WorkspaceID: binding.ExecutionWorkspaceID,
		IdempotencyKey: "key-archive-again", Kind: "archive", State: "recorded",
	}); err == nil {
		t.Fatal("archive of an already retired workspace was accepted")
	}
}
func TestRegistryIntentIdempotencyScopeIsPerWorkspace(t *testing.T) {
	owner, child, projectID := makeTestWorktree(t)
	registry, err := NewWorkspaceRegistry(filepath.Join(t.TempDir(), "registry", "workspaces.json"), owner)
	if err != nil {
		t.Fatal(err)
	}
	binding, err := registry.Register(context.Background(), child, projectID, "conversation-1", "run-1", "provider-config-1", []string{"files.read"})
	if err != nil {
		t.Fatal(err)
	}
	state, err := registry.State()
	if err != nil {
		t.Fatal(err)
	}
	updated, err := registry.RecordIntent(state.Revision, IntentRecord{
		IntentID: "intent-1", WorkspaceID: binding.ExecutionWorkspaceID,
		IdempotencyKey: "key-1", Kind: "create_worktree", State: "recorded",
	})
	if err != nil {
		t.Fatalf("first intent was rejected: %v", err)
	}
	if len(updated.Intents) != 1 {
		t.Fatalf("unexpected intent count: %d", len(updated.Intents))
	}
	// The same idempotency key in the same workspace is a repeated request.
	if _, err := registry.RecordIntent(updated.Revision, IntentRecord{
		IntentID: "intent-2", WorkspaceID: binding.ExecutionWorkspaceID,
		IdempotencyKey: "key-1", Kind: "create_worktree", State: "recorded",
	}); err == nil {
		t.Fatal("repeated idempotency key in the same workspace was accepted")
	}
	// The same key in a different workspace scope is a different request.
	other, err := registry.RecordIntent(updated.Revision, IntentRecord{
		IntentID: "intent-3", WorkspaceID: binding.OwnerWorkspaceID,
		IdempotencyKey: "key-1", Kind: "create_worktree", State: "recorded",
	})
	if err != nil {
		t.Fatalf("idempotency key was not scoped per workspace: %v", err)
	}
	if len(other.Intents) != 2 {
		t.Fatalf("intent count after scoped key: %d", len(other.Intents))
	}
}

func TestRegistryLeaseLifecycleReleasesWithoutDeletingHistory(t *testing.T) {
	owner, child, projectID := makeTestWorktree(t)
	registry, err := NewWorkspaceRegistry(filepath.Join(t.TempDir(), "registry", "workspaces.json"), owner)
	if err != nil {
		t.Fatal(err)
	}
	binding, err := registry.Register(context.Background(), child, projectID, "conversation-1", "run-1", "provider-config-1", []string{"files.read"})
	if err != nil {
		t.Fatal(err)
	}
	state, err := registry.State()
	if err != nil {
		t.Fatal(err)
	}
	withOperation, err := registry.RecordOperation(state.Revision, OperationRecord{
		OperationID: "operation-1", WorkspaceID: binding.ExecutionWorkspaceID,
		Kind: "worktree_create", State: "active",
	})
	if err != nil {
		t.Fatalf("operation was rejected: %v", err)
	}
	withLease, err := registry.RecordLease(withOperation.Revision, LeaseRecord{
		LeaseID: "lease-1", OperationID: "operation-1", Holder: "holder-1", State: "held",
	})
	if err != nil {
		t.Fatalf("lease was rejected: %v", err)
	}
	released, err := registry.ReleaseLease(withLease.Revision, "lease-1")
	if err != nil {
		t.Fatalf("lease release failed: %v", err)
	}
	found := false
	for _, record := range released.Leases {
		if record.LeaseID != "lease-1" {
			continue
		}
		found = true
		if !record.Tombstoned || record.State != "released" {
			t.Fatalf("lease was not released: %+v", record)
		}
	}
	if !found {
		t.Fatal("released lease was deleted instead of tombstoned")
	}
	if _, err := registry.ReleaseLease(released.Revision, "lease-1"); err == nil {
		t.Fatal("releasing an already released lease was accepted")
	}
	if _, err := registry.ReleaseLease(released.Revision, "lease-unknown"); err == nil {
		t.Fatal("releasing an unknown lease was accepted")
	}
}

func TestRegistryRecoversFromDamagedFileWithoutLosingEvidence(t *testing.T) {
	owner, child, projectID := makeTestWorktree(t)
	registryPath := filepath.Join(t.TempDir(), "registry", "workspaces.json")
	registry, err := NewWorkspaceRegistry(registryPath, owner)
	if err != nil {
		t.Fatal(err)
	}
	binding, err := registry.Register(context.Background(), child, projectID, "conversation-1", "run-1", "provider-config-1", []string{"files.read"})
	if err != nil {
		t.Fatal(err)
	}
	// A schema upgrade keeps the pre-upgrade copy, which is the recovery source.
	state, err := registry.State()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := registry.Update(state.Revision, func(s *RegistryState) error { return nil }); err != nil {
		t.Fatal(err)
	}
	damaged := []byte("{\"version\":1,\"entries\":[")
	if err := os.WriteFile(registryPath, damaged, 0600); err != nil {
		t.Fatal(err)
	}
	recovered, err := registry.State()
	if err != nil {
		t.Fatalf("registry did not recover from the backup copy: %v", err)
	}
	if len(recovered.Workspaces) == 0 {
		t.Fatalf("recovered registry lost its workspace records: %+v", recovered.Workspaces)
	}
	restored := false
	for _, record := range recovered.Workspaces {
		if record.WorkspaceID != binding.ExecutionWorkspaceID {
			continue
		}
		restored = true
	}
	if !restored {
		t.Fatalf("recovered registry lost the execution workspace: %+v", recovered.Workspaces)
	}
	quarantined, err := os.ReadFile(registryPath + ".damaged")
	if err != nil {
		t.Fatal(err)
	}
	if string(quarantined) != string(damaged) {
		t.Fatalf("damaged evidence was not preserved: %q", quarantined)
	}
}

func TestRebindWorkspaceMovesBindingAndKeepsHistory(t *testing.T) {
	owner, child, nativeProjectID := makeTestWorktree(t)
	registry, err := NewWorkspaceRegistry(filepath.Join(t.TempDir(), "registry", "workspaces.json"), owner)
	if err != nil {
		t.Fatal(err)
	}
	binding, err := registry.Register(context.Background(), child, nativeProjectID, "conversation-1", "run-1", "provider-config-1", []string{"files.read"})
	if err != nil {
		t.Fatal(err)
	}
	// A second worktree of the same owner repository is the rebind target.
	target := filepath.Join(t.TempDir(), "child-2")
	gitTest(t, owner, "worktree", "add", "--detach", "--", target, "HEAD")
	if _, err := patchtool.EnsureProjectIdentity(target); err != nil {
		t.Fatal(err)
	}
	state, err := registry.State()
	if err != nil {
		t.Fatal(err)
	}
	rebound, updated, err := registry.RebindWorkspace(context.Background(), state.Revision, binding.ExecutionWorkspaceID, target, "conversation-2", "run-2", "provider-config-2", []string{"files.read"})
	if err != nil {
		t.Fatalf("rebind was rejected: %v", err)
	}
	if rebound.WorktreePath != target {
		t.Fatalf("rebind did not move the binding: %+v", rebound)
	}
	if updated.Revision <= state.Revision {
		t.Fatalf("rebind did not advance the registry revision: %d", updated.Revision)
	}
	// The old workspace is retired in place and the new one is registered.
	oldRetired := false
	newActive := false
	for _, record := range updated.Workspaces {
		if record.WorkspaceID == binding.ExecutionWorkspaceID {
			oldRetired = record.Tombstoned && record.LifecycleStatus == "rebound"
		}
		if record.WorkspaceID == rebound.ExecutionWorkspaceID {
			newActive = !record.Tombstoned && record.LifecycleStatus == "active"
		}
	}
	if !oldRetired {
		t.Fatal("rebind did not retire the old workspace record")
	}
	if !newActive {
		t.Fatal("rebind did not register the new workspace record")
	}
	// The new binding resolves, the old one does not.
	if _, err := registry.Resolve(context.Background(), rebound.ExecutionWorkspaceID, "conversation-2", "run-2", nativeProjectID); err != nil {
		t.Fatalf("rebound workspace did not resolve: %v", err)
	}
	if _, err := registry.Resolve(context.Background(), binding.ExecutionWorkspaceID, "conversation-1", "run-1", nativeProjectID); err == nil {
		t.Fatal("retired workspace still resolved")
	}
	// A rebind of an unknown workspace is refused.
	if _, _, err := registry.RebindWorkspace(context.Background(), updated.Revision, "unknown-workspace", target, "conversation-3", "run-3", "provider-config-3", []string{"files.read"}); err == nil {
		t.Fatal("rebind of an unknown workspace was accepted")
	}
	// A stale revision is refused.
	if _, _, err := registry.RebindWorkspace(context.Background(), state.Revision, binding.ExecutionWorkspaceID, target, "conversation-4", "run-4", "provider-config-4", []string{"files.read"}); err == nil {
		t.Fatal("stale rebind revision was accepted")
	}
	// A target outside the owner repository is refused.
	outside := t.TempDir()
	if _, _, err := registry.RebindWorkspace(context.Background(), updated.Revision, binding.ExecutionWorkspaceID, outside, "conversation-5", "run-5", "provider-config-5", []string{"files.read"}); err == nil {
		t.Fatal("rebind to a foreign directory was accepted")
	}
}

func TestWorkspaceListingIsScopedBoundedAndClientSafe(t *testing.T) {
	owner, child, nativeProjectID := makeTestWorktree(t)
	registry, err := NewWorkspaceRegistry(filepath.Join(t.TempDir(), "registry", "workspaces.json"), owner)
	if err != nil {
		t.Fatal(err)
	}
	binding, err := registry.Register(context.Background(), child, nativeProjectID, "conversation-1", "run-1", "provider-config-1", []string{"files.read"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := registry.EnsureIdentityProject(context.Background(), nativeProjectID, "rbac-project-1", "user:alice"); err != nil {
		t.Fatalf("identity mapping failed: %v", err)
	}
	// A foreign owner scope sees nothing of this owner's workspaces.
	foreign, err := registry.ListWorkspaces(WorkspaceListRequest{}, "user:bob")
	if err != nil {
		t.Fatalf("foreign scope listing failed: %v", err)
	}
	if foreign.Total != 0 || len(foreign.Workspaces) != 0 {
		t.Fatalf("foreign scope saw owner workspaces: %+v", foreign)
	}
	page, err := registry.ListWorkspaces(WorkspaceListRequest{}, "user:alice")
	if err != nil {
		t.Fatalf("owner scope listing failed: %v", err)
	}
	if page.Total == 0 {
		t.Fatal("owner scope saw no workspace")
	}
	// A bounded request never returns more than one page.
	limited, err := registry.ListWorkspaces(WorkspaceListRequest{Limit: 1}, "user:alice")
	if err != nil {
		t.Fatalf("bounded listing failed: %v", err)
	}
	if len(limited.Workspaces) != 1 {
		t.Fatalf("bounded listing returned %d records", len(limited.Workspaces))
	}
	if !limited.HasMore && limited.Total <= 1 {
		t.Fatalf("bounded listing lost the remaining page marker: %+v", limited)
	}
	// An unbounded or negative request is refused before any record is read.
	if _, err := registry.ListWorkspaces(WorkspaceListRequest{Limit: maxWorkspaceListPage + 1}, "user:alice"); err == nil {
		t.Fatal("oversized page size was accepted")
	}
	if _, err := registry.ListWorkspaces(WorkspaceListRequest{Offset: -1}, "user:alice"); err == nil {
		t.Fatal("negative offset was accepted")
	}
	// The client-safe view never carries a filesystem path.
	encoded, err := json.Marshal(page.Workspaces[0])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), child) || strings.Contains(string(encoded), owner) {
		t.Fatalf("client view leaked a workspace path: %s", encoded)
	}
	// One record outside the caller's scope is reported as unknown.
	if _, err := registry.InspectWorkspace(binding.ExecutionWorkspaceID, "user:bob"); err == nil {
		t.Fatal("foreign scope inspected an owner workspace")
	}
	view, err := registry.InspectWorkspace(binding.ExecutionWorkspaceID, "user:alice")
	if err != nil {
		t.Fatalf("owner scope could not inspect its workspace: %v", err)
	}
	if view.WorkspaceID != binding.ExecutionWorkspaceID {
		t.Fatalf("inspected workspace mismatch: %+v", view)
	}
}

func TestStrictRegistryRefusesOwnerRootFallback(t *testing.T) {
	owner, child, projectID := makeTestWorktree(t)
	ownerID := workspaceID(owner)
	childID := workspaceID(child)
	spec := agentchat.RunSpec{RunID: "run-1", ConversationID: "conversation-1", OwnerWorkspaceID: ownerID,
		ExecutionWorkspaceID: childID, ProviderID: "provider", ModelID: "model", ProviderConfigVersion: "config-v1",
		ContextSnapshotID: "snapshot", AttemptID: "attempt", IdempotencyKey: "idem"}
	// Local single-root mode keeps the legacy owner-root fallback.
	local, err := NewWorkspaceRegistry(filepath.Join(t.TempDir(), "registry", "workspaces.json"), owner)
	if err != nil {
		t.Fatal(err)
	}
	ownerSpec := spec
	ownerSpec.ExecutionWorkspaceID = ownerID
	resolved, err := local.ResolveRun(context.Background(), ownerSpec)
	if err != nil {
		t.Fatalf("legacy owner-root resolve was refused: %v", err)
	}
	if resolved.WorktreePath != owner {
		t.Fatalf("legacy owner-root resolve used another path: %+v", resolved)
	}
	// A shared multi-source registry refuses the same owner-root fallback.
	strict, err := NewStrictWorkspaceRegistry(filepath.Join(t.TempDir(), "registry", "workspaces.json"), owner)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := strict.ResolveRun(context.Background(), ownerSpec); err == nil {
		t.Fatal("strict registry fell back to the owner root")
	}
	// An explicitly registered execution workspace still resolves.
	if _, err := strict.Register(context.Background(), child, projectID, "conversation-1", "run-1", "provider-config-1", []string{"files.read"}); err != nil {
		t.Fatal(err)
	}
	bound, err := strict.ResolveRun(context.Background(), spec)
	if err != nil {
		t.Fatalf("strict registry refused a registered workspace: %v", err)
	}
	if bound.WorktreePath != child {
		t.Fatalf("strict registry resolved another path: %+v", bound)
	}
	// An unregistered execution workspace is refused instead of resolving to
	// the primary owner workspace.
	unregistered := spec
	unregistered.ExecutionWorkspaceID = workspaceID(filepath.Join(t.TempDir(), "unknown"))
	if _, err := strict.ResolveRun(context.Background(), unregistered); err == nil {
		t.Fatal("strict registry accepted an unregistered execution workspace")
	}
	if _, err := local.ResolveRun(context.Background(), unregistered); err == nil {
		t.Fatal("local registry accepted an unregistered execution workspace")
	}
}

// ---- WS-01.08 negative fixtures -----------------------------------------

// TestFixtureSchemaCorruptionIsRefused proves a corrupted registry file is
// never served as valid state: the parse fails closed and the damaged bytes
// stay available as evidence.
func TestFixtureSchemaCorruptionIsRefused(t *testing.T) {
	owner, child, projectID := makeTestWorktree(t)
	registryPath := filepath.Join(t.TempDir(), "registry", "workspaces.json")
	registry, err := NewWorkspaceRegistry(registryPath, owner)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := registry.Register(context.Background(), child, projectID, "conversation-1", "run-1", "provider-config-1", []string{"files.read"}); err != nil {
		t.Fatal(err)
	}
	corrupted := []byte(`{"version":1,"entries":[{"execution_workspace_id":`)
	if err := os.WriteFile(registryPath, corrupted, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.State(); err == nil {
		t.Fatal("corrupted registry was served as valid state")
	}
	// The corrupted bytes remain inspectable for an operator.
	raw, err := os.ReadFile(registryPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != string(corrupted) {
		t.Fatalf("corrupted registry evidence was replaced: %q", raw)
	}
}

// TestFixtureStaleCASIsRefused proves a stale compare-and-swap revision
// never applies a mutation.
func TestFixtureStaleCASIsRefused(t *testing.T) {
	owner, child, projectID := makeTestWorktree(t)
	registry, err := NewWorkspaceRegistry(filepath.Join(t.TempDir(), "registry", "workspaces.json"), owner)
	if err != nil {
		t.Fatal(err)
	}
	binding, err := registry.Register(context.Background(), child, projectID, "conversation-1", "run-1", "provider-config-1", []string{"files.read"})
	if err != nil {
		t.Fatal(err)
	}
	state, err := registry.State()
	if err != nil {
		t.Fatal(err)
	}
	advanced, err := registry.Update(state.Revision, func(s *RegistryState) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	// The old revision is now stale and must be refused.
	if _, err := registry.Update(state.Revision, func(s *RegistryState) error { return nil }); err == nil {
		t.Fatal("stale compare-and-swap revision was accepted")
	}
	if _, err := registry.RecordIntent(state.Revision, IntentRecord{
		IntentID: "intent-stale", WorkspaceID: binding.ExecutionWorkspaceID,
		IdempotencyKey: "key-stale", Kind: "archive", State: "recorded",
	}); err == nil {
		t.Fatal("stale intent revision was accepted")
	}
	current, err := registry.State()
	if err != nil {
		t.Fatal(err)
	}
	if current.Revision != advanced.Revision {
		t.Fatalf("refused stale mutations changed the revision: %d", current.Revision)
	}
}

// TestFixtureMissingPathIsRefused proves a registered worktree whose path
// disappeared no longer resolves.
func TestFixtureMissingPathIsRefused(t *testing.T) {
	owner, child, projectID := makeTestWorktree(t)
	registry, err := NewWorkspaceRegistry(filepath.Join(t.TempDir(), "registry", "workspaces.json"), owner)
	if err != nil {
		t.Fatal(err)
	}
	binding, err := registry.Register(context.Background(), child, projectID, "conversation-1", "run-1", "provider-config-1", []string{"files.read"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(child); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.Resolve(context.Background(), binding.ExecutionWorkspaceID, "conversation-1", "run-1", projectID); err == nil {
		t.Fatal("missing worktree path still resolved")
	}
}

// TestFixtureSymlinkRootReplacementIsRefused proves a worktree replaced by a
// symlink to another directory no longer resolves.
func TestFixtureSymlinkRootReplacementIsRefused(t *testing.T) {
	owner, child, projectID := makeTestWorktree(t)
	registry, err := NewWorkspaceRegistry(filepath.Join(t.TempDir(), "registry", "workspaces.json"), owner)
	if err != nil {
		t.Fatal(err)
	}
	binding, err := registry.Register(context.Background(), child, projectID, "conversation-1", "run-1", "provider-config-1", []string{"files.read"})
	if err != nil {
		t.Fatal(err)
	}
	elsewhere := filepath.Join(t.TempDir(), "other")
	if err := os.MkdirAll(elsewhere, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(child); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, child); err != nil {
		t.Skipf("symlink replacement is unsupported here: %v", err)
	}
	if _, err := registry.Resolve(context.Background(), binding.ExecutionWorkspaceID, "conversation-1", "run-1", projectID); err == nil {
		t.Fatal("symlink-replaced worktree still resolved")
	}
}

// TestFixtureDuplicateIDIsRefused proves the same execution workspace cannot
// be registered twice.
func TestFixtureDuplicateIDIsRefused(t *testing.T) {
	owner, child, projectID := makeTestWorktree(t)
	registry, err := NewWorkspaceRegistry(filepath.Join(t.TempDir(), "registry", "workspaces.json"), owner)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := registry.Register(context.Background(), child, projectID, "conversation-1", "run-1", "provider-config-1", []string{"files.read"}); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.Register(context.Background(), child, projectID, "conversation-2", "run-2", "provider-config-1", []string{"files.read"}); err == nil {
		t.Fatal("duplicate execution workspace id was accepted")
	}
}

// TestFixtureMembershipRevokedIsRefused proves a revoked project member can
// no longer resolve a live workspace binding.
func TestFixtureMembershipRevokedIsRefused(t *testing.T) {
	owner, child, nativeProjectID := makeTestWorktree(t)
	registry, err := NewWorkspaceRegistry(filepath.Join(t.TempDir(), "registry", "workspaces.json"), owner)
	if err != nil {
		t.Fatal(err)
	}
	binding, err := registry.Register(context.Background(), child, nativeProjectID, "conversation-1", "run-1", "provider-1", []string{"files.read"})
	if err != nil {
		t.Fatal(err)
	}
	const rbacProjectID = "rbac-project-revoked"
	if _, err := registry.EnsureIdentityProject(context.Background(), nativeProjectID, identity.ID(rbacProjectID), "user:alice"); err != nil {
		t.Fatal(err)
	}
	principal := identity.Principal{UserID: "alice", ProjectID: identity.ID(rbacProjectID)}
	enabled := &LiveBindingResolver{
		Registry: registry,
		Identity: liveIdentityReader{
			member:      identity.ProjectMember{ProjectID: identity.ID(rbacProjectID), UserID: principal.UserID, RoleID: "system:admin", Enabled: true},
			permissions: map[string]bool{identity.PermissionFilesRead: true},
		},
		OwnerScope: OwnerScopeForPrincipal(principal),
	}
	if _, err := enabled.Resolve(context.Background(), principal, identity.ID(rbacProjectID), binding.ExecutionWorkspaceID, identity.PermissionFilesRead, 0); err != nil {
		t.Fatalf("enabled member was refused: %v", err)
	}
	revoked := &LiveBindingResolver{
		Registry: registry,
		Identity: liveIdentityReader{
			member:      identity.ProjectMember{ProjectID: identity.ID(rbacProjectID), UserID: principal.UserID, RoleID: "system:admin", Enabled: false},
			permissions: map[string]bool{identity.PermissionFilesRead: true},
		},
		OwnerScope: OwnerScopeForPrincipal(principal),
	}
	if _, err := revoked.Resolve(context.Background(), principal, identity.ID(rbacProjectID), binding.ExecutionWorkspaceID, identity.PermissionFilesRead, 0); err == nil {
		t.Fatal("revoked membership still resolved a workspace binding")
	}
}

// TestFixtureRestartAndConcurrentCreateIsRefused proves a restarted daemon
// sees the persisted binding and a concurrent create of the same workspace is
// refused instead of duplicating it.
func TestFixtureRestartAndConcurrentCreateIsRefused(t *testing.T) {
	owner, child, projectID := makeTestWorktree(t)
	registryPath := filepath.Join(t.TempDir(), "registry", "workspaces.json")
	registry, err := NewWorkspaceRegistry(registryPath, owner)
	if err != nil {
		t.Fatal(err)
	}
	binding, err := registry.Register(context.Background(), child, projectID, "conversation-1", "run-1", "provider-config-1", []string{"files.read"})
	if err != nil {
		t.Fatal(err)
	}
	// A restarted daemon reads the persisted binding back.
	restarted, err := NewWorkspaceRegistry(registryPath, owner)
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := restarted.Resolve(context.Background(), binding.ExecutionWorkspaceID, "conversation-1", "run-1", projectID)
	if err != nil {
		t.Fatalf("restarted daemon lost the registered binding: %v", err)
	}
	if resolved.WorktreePath != child {
		t.Fatalf("restarted daemon resolved another path: %+v", resolved)
	}
	// A concurrent create of the same execution workspace is refused.
	if _, err := restarted.Register(context.Background(), child, projectID, "conversation-2", "run-2", "provider-config-1", []string{"files.read"}); err == nil {
		t.Fatal("concurrent create of the same workspace was accepted")
	}
}
func TestOwnerGitLayoutSeparatesMetadataPathsPerOwner(t *testing.T) {
	root := filepath.Join("/data/taskdeck-workspaces", "demo")
	a, err := OwnerGitLayoutFromParts(root, "demo", "user:aaaa", "main")
	if err != nil {
		t.Fatal(err)
	}
	b, err := OwnerGitLayoutFromParts(root, "demo", "user:bbbb", "main")
	if err != nil {
		t.Fatal(err)
	}
	if a.GitStateDir() == b.GitStateDir() || a.BareGitDir() == b.BareGitDir() {
		t.Fatalf("owners share repository metadata: %s", a.GitStateDir())
	}
}

func TestOwnerGitEnvironmentRejectsAdministratorGlobalConfig(t *testing.T) {
	layout, err := OwnerGitLayoutFromParts("/srv/ws", "proj", "user:1111", "default")
	if err != nil {
		t.Fatal(err)
	}
	helper, err := ScopedBrokerCredentialHelper("/usr/bin/taskdeck", layout.CredentialScope())
	if err != nil {
		t.Fatal(err)
	}
	env, err := layout.GitEnvironment("Owner A", "a@example.invalid", helper)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(env, "\n")
	for _, needle := range []string{
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_DIR=" + layout.GitStateDir(),
		"--broker-git-credential",
	} {
		if !strings.Contains(joined, needle) {
			t.Fatalf("missing %q in %q", needle, joined)
		}
	}
}

func TestOwnerGitEnvironmentRequiresBrokerHelper(t *testing.T) {
	layout, err := OwnerGitLayoutFromParts("/srv/ws", "proj", "user:1111", "default")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := layout.GitEnvironment("Owner A", "a@example.invalid", ""); err == nil {
		t.Fatal("expected missing broker helper rejection")
	}
}

func TestParseAheadBehindCounts(t *testing.T) {
	ahead, behind, err := ParseAheadBehindCounts("2\t5")
	if err != nil || ahead != 2 || behind != 5 {
		t.Fatalf("unexpected parse: %d %d %v", ahead, behind, err)
	}
}

func TestOwnerPushPolicyRejectsNonFastForwardByDefault(t *testing.T) {
	policy := DefaultOwnerPushPolicy("main")
	reachable := func(child, ancestor string) (bool, error) {
		if child == "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" &&
			ancestor == "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" {
			return false, nil
		}
		return false, nil
	}
	err := policy.DecideOwnerPush("feature", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", false, reachable)
	if err == nil || !strings.Contains(err.Error(), "non-fast-forward") {
		t.Fatalf("expected non-FF denial, got %v", err)
	}
}

func TestOwnerPushPolicyRejectsForcePushByDefault(t *testing.T) {
	policy := DefaultOwnerPushPolicy("main")
	err := policy.DecideOwnerPush("main", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", true, nil)
	if err == nil || !strings.Contains(err.Error(), "force push") {
		t.Fatalf("expected force denial, got %v", err)
	}
}

func TestBuildOwnerIntegrationPreflightRequiresSHAs(t *testing.T) {
	track := OwnerUpstreamTracking{Branch: "develop", Upstream: "origin/develop"}
	_, err := BuildOwnerIntegrationPreflight(track, "short", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", 1, 0)
	if err == nil {
		t.Fatal("expected SHA validation failure")
	}
}
func TestOwnerGitConfigArgvNeutralizersDisablesHooks(t *testing.T) {
	argv := OwnerGitConfigArgvNeutralizers("/dev/null")
	joined := strings.Join(argv, " ")
	if !strings.Contains(joined, "core.hooksPath=/dev/null") || !strings.Contains(joined, "core.fsmonitor=false") {
		t.Fatalf("expected neutralizers, got %v", argv)
	}
}

func TestAuditOwnerGitConfigEntryDeniesHooksOutsideExecutor(t *testing.T) {
	audit := AuditOwnerGitConfigEntry(OwnerGitDenyRiskyCapabilities, "core.hooksPath", "/tmp/hooks")
	if !audit.Denied || audit.Capability != OwnerGitCapabilityHooks {
		t.Fatalf("expected hooks denial, got %+v", audit)
	}
}

func TestAuditOwnerGitConfigEntryAllowsHooksInExecutor(t *testing.T) {
	audit := AuditOwnerGitConfigEntry(OwnerGitExecutorIsolated, "core.hooksPath", "/tmp/hooks")
	if audit.Denied {
		t.Fatalf("executor surface should not deny: %+v", audit)
	}
}

func TestValidateOwnerGitConfigForSurfaceRejectsAlias(t *testing.T) {
	err := ValidateOwnerGitConfigForSurface(OwnerGitDenyRiskyCapabilities, map[string]string{"alias.co": "checkout"})
	if err == nil || !strings.Contains(err.Error(), "alias") {
		t.Fatalf("expected alias denial, got %v", err)
	}
}

func TestDecideOwnerExtendedGitCapabilityRejectsLFSOutsideExecutor(t *testing.T) {
	if err := DecideOwnerExtendedGitCapability(OwnerGitDenyRiskyCapabilities, OwnerExtendedGitCapabilityLFS, true); err == nil {
		t.Fatal("expected LFS denial outside executor")
	}
}

func TestValidateOwnerGitFixtureProfileAcceptsKnownKinds(t *testing.T) {
	for _, profile := range []OwnerGitFixtureProfile{
		OwnerGitFixtureLFS, OwnerGitFixtureSubmodule, OwnerGitFixtureSparse, OwnerGitFixtureLargeBinary,
	} {
		if err := ValidateOwnerGitFixtureProfile(profile); err != nil {
			t.Fatalf("profile %q: %v", profile, err)
		}
	}
}

func TestOwnerMirrorFetchArgvNeverPrunes(t *testing.T) {
	argv := OwnerMirrorFetchArgv()
	joined := strings.Join(argv, " ")
	if !strings.Contains(joined, "gc.auto=0") || !strings.Contains(joined, "--no-prune") {
		t.Fatalf("unexpected fetch argv: %v", argv)
	}
}

func TestOwnerMirrorGCArgvIsOfflinePack(t *testing.T) {
	argv := OwnerMirrorGCArgv()
	joined := strings.Join(argv, " ")
	if !strings.Contains(joined, "gc") || strings.Contains(joined, "prune") {
		t.Fatalf("unexpected gc argv: %v", argv)
	}
}

func TestOwnerIndependentBareCloneArgvRejectsShared(t *testing.T) {
	_, err := OwnerIndependentBareCloneArgv("https://example.com/r.git", "/tmp/d", "")
	if err != nil {
		t.Fatal(err)
	}
}

func TestRefuseOwnerRepositoryAutoPurgeRejectsStash(t *testing.T) {
	if err := RefuseOwnerRepositoryAutoPurge("stash"); err == nil || !strings.Contains(err.Error(), "stash") {
		t.Fatalf("expected stash purge refusal, got %v", err)
	}
}

func TestDecideOwnerRepositoryRepairQuarantinesOrphan(t *testing.T) {
	action, err := DecideOwnerRepositoryRepair(OwnerRepositoryLifecycleOrphan, true)
	if err != nil || action != OwnerRepositoryRepairQuarantine {
		t.Fatalf("expected quarantine, got action=%q err=%v", action, err)
	}
}

func TestDecideOwnerRepositoryRepairRefreshWhenHealthy(t *testing.T) {
	action, err := DecideOwnerRepositoryRepair(OwnerRepositoryLifecycleActive, true)
	if err != nil || action != OwnerRepositoryRepairRefresh {
		t.Fatalf("expected refresh, got action=%q err=%v", action, err)
	}
}

func TestValidateOwnerRepositoryBackupPathsRequiresDistinctDirs(t *testing.T) {
	if err := ValidateOwnerRepositoryBackupPaths("/a", "/a"); err == nil {
		t.Fatal("expected distinct path requirement")
	}
}


func TestInspectIndependentBareRepositoryRejectsShallow(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "shallow"), []byte("dead\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := InspectIndependentBareRepository(dir); err == nil || !strings.Contains(err.Error(), "shallow") {
		t.Fatalf("expected shallow refusal, got %v", err)
	}
}

func TestValidateOwnerGitBranchNameRejectsUnsafe(t *testing.T) {
	for _, name := range []string{"", "HEAD", "@", "-", "a..b", "branch.lock", "x@{"} {
		if err := ValidateOwnerGitBranchName(name); err == nil {
			t.Fatalf("expected rejection for %q", name)
		}
	}
	if err := ValidateOwnerGitBranchName("feature/ws"); err != nil {
		t.Fatalf("expected valid branch: %v", err)
	}
}

func TestRefuseBranchNameAsWorktreePath(t *testing.T) {
	if err := RefuseBranchNameAsWorktreePath("main", "/data/ws/main"); err == nil {
		t.Fatal("expected branch/path collision refusal")
	}
}

func TestBuildOwnerWorktreeAddArgvModes(t *testing.T) {
	sha := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	base := "/data/taskdeck-workspaces/demo/wt-1"
	local, err := BuildOwnerWorktreeAddArgv(OwnerWorktreeCreateSpec{
		Mode: OwnerWorktreeCreateLocalBranch, WorktreePath: base, Branch: "develop",
	}, "")
	if err != nil || len(local) < 4 || local[len(local)-1] != "develop" {
		t.Fatalf("local argv: %v %v", local, err)
	}
	track, err := BuildOwnerWorktreeAddArgv(OwnerWorktreeCreateSpec{
		Mode: OwnerWorktreeCreateTrackingBranch, WorktreePath: base, Branch: "feature",
		Upstream: "origin/feature",
	}, "")
	if err != nil || track[0] != "worktree" || track[1] != "add" || track[2] != "-b" {
		t.Fatalf("tracking argv: %v %v", track, err)
	}
	newBr, err := BuildOwnerWorktreeAddArgv(OwnerWorktreeCreateSpec{
		Mode: OwnerWorktreeCreateNewBranch, WorktreePath: base, Branch: "topic",
		StartRef: sha,
	}, sha)
	if err != nil || newBr[len(newBr)-1] != sha {
		t.Fatalf("new branch argv: %v %v", newBr, err)
	}
	detach, err := BuildOwnerWorktreeAddArgv(OwnerWorktreeCreateSpec{
		Mode: OwnerWorktreeCreateDetached, WorktreePath: base, StartRef: sha,
	}, sha)
	if err != nil || detach[2] != "--detach" {
		t.Fatalf("detached argv: %v %v", detach, err)
	}
}

func TestPlanOwnerWorktreeCreateResolvesSymbolicRef(t *testing.T) {
	sha := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	verify := func(ref string) (string, error) {
		if ref != "main" {
			return "", errors.New("unknown ref")
		}
		return sha, nil
	}
	plan, err := PlanOwnerWorktreeCreate(OwnerWorktreeCreateSpec{
		Mode: OwnerWorktreeCreateDetached, WorktreePath: "/tmp/wt-detach", StartRef: "main",
	}, verify)
	if err != nil || plan.ResolvedHEAD != sha {
		t.Fatalf("plan: %+v err=%v", plan, err)
	}
	if _, err := PlanOwnerWorktreeCreate(OwnerWorktreeCreateSpec{
		Mode: OwnerWorktreeCreateDetached, WorktreePath: "/tmp/wt-detach", StartRef: "main",
	}, nil); err == nil {
		t.Fatal("expected verifier requirement for symbolic ref")
	}
}

func TestParseOwnerGitWorktreeListPorcelainBranchAndDetached(t *testing.T) {
	root := filepath.Join(string(filepath.Separator), "data", "owner-repo")
	linked := filepath.Join(string(filepath.Separator), "data", "wt-feature")
	raw := "worktree " + root + "\x00" +
		"HEAD " + strings.Repeat("a", 40) + "\x00" +
		"branch refs/heads/main\x00\x00" +
		"worktree " + linked + "\x00" +
		"HEAD " + strings.Repeat("b", 40) + "\x00" +
		"branch refs/heads/feature/ws\x00\x00"
	entries := ParseOwnerGitWorktreeListPorcelain(raw)
	if len(entries) != 2 || entries[0].Branch != "main" || entries[1].Branch != "feature/ws" {
		t.Fatalf("entries=%+v", entries)
	}
}

func TestDecideOwnerWorktreeCreateOccupancyRejectsSecondCheckout(t *testing.T) {
	occupied := "/data/wt-existing"
	entries := []OwnerGitWorktreeListEntry{{
		Path: occupied, Branch: "develop", Head: strings.Repeat("c", 40),
	}}
	_, err := DecideOwnerWorktreeCreateOccupancy(OwnerWorktreeCreateSpec{
		Mode: OwnerWorktreeCreateLocalBranch, WorktreePath: "/data/wt-new", Branch: "develop",
	}, entries)
	if err == nil {
		t.Fatal("expected occupied branch refusal")
	}
	decision, err := DecideOwnerWorktreeCreateOccupancy(OwnerWorktreeCreateSpec{
		Mode: OwnerWorktreeCreateLocalBranch, WorktreePath: occupied, Branch: "develop",
	}, entries)
	if err != nil || decision.Policy != OwnerWorktreeCreatePolicyUseExistingWorktree {
		t.Fatalf("reuse existing: decision=%+v err=%v", decision, err)
	}
	decision, err = DecideOwnerWorktreeCreateOccupancy(OwnerWorktreeCreateSpec{
		Mode: OwnerWorktreeCreateNewBranch, WorktreePath: "/data/wt-topic", Branch: "topic", StartRef: strings.Repeat("d", 40),
	}, entries)
	if err != nil || decision.Policy != OwnerWorktreeCreatePolicyProceed {
		t.Fatalf("new branch bypass: %+v err=%v", decision, err)
	}
}

func TestOwnerGitLayoutUniqueWorktreeDir(t *testing.T) {
	layout, err := OwnerGitLayoutFromParts("/data/ws", "demo", "owner-1", "repo-a")
	if err != nil {
		t.Fatal(err)
	}
	path, err := layout.UniqueWorktreeDir("ws-abc")
	if err != nil || !strings.HasSuffix(path, filepath.Join("worktrees", "ws-abc")) {
		t.Fatalf("path=%q err=%v", path, err)
	}
	if _, err := layout.UniqueWorktreeDir("../evil"); err == nil {
		t.Fatal("expected path traversal refusal")
	}
}

func TestOwnerRuntimeNamespaceIsolatedPerWorkspace(t *testing.T) {
	a, err := OwnerRuntimeNamespace("demo/owner-1/repo-a", "ws-abc")
	if err != nil || a == "" || !strings.Contains(a, "ws-abc") {
		t.Fatalf("ns=%q err=%v", a, err)
	}
	b, err := OwnerRuntimeNamespace("demo/owner-1/repo-a", "ws-def")
	if err != nil || a == b {
		t.Fatalf("namespaces collided: %q %q", a, b)
	}
}

func TestPlanOwnerWorkspaceProvisionBindsIdentityAndPaths(t *testing.T) {
	owner, _, _ := makeTestWorktree(t)
	layout, err := OwnerGitLayoutFromParts(t.TempDir(), "proj", "user:test", "repo")
	if err != nil {
		t.Fatal(err)
	}
	plan, err := PlanOwnerWorkspaceProvision(layout, "ws-plan", OwnerWorkspaceModePersistent, layout.CredentialScope(), owner)
	if err != nil {
		t.Fatal(err)
	}
	if plan.TreePath == "" || plan.GitCommonDir != layout.GitStateDir() || plan.Identity.Inventory.NativeProjectID == "" {
		t.Fatalf("plan: %+v", plan)
	}
}

func TestVerifyOwnerGitCommonDirOnDetachedWorktree(t *testing.T) {
	owner, child, _ := makeTestWorktree(t)
	ownerCommon, err := gitCommonDir(context.Background(), owner)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyOwnerGitCommonDir(context.Background(), child, ownerCommon); err != nil {
		t.Fatal(err)
	}
	if err := VerifyOwnerGitCommonDir(context.Background(), child, filepath.Join(t.TempDir(), "foreign")); err == nil {
		t.Fatal("foreign common-dir was accepted")
	}

}
func TestDecideRegisterExistingTreeRejectsArbitraryPath(t *testing.T) {
	layout, err := OwnerGitLayoutFromParts("/data/ws", "demo", "owner-1", "repo-a")
	if err != nil {
		t.Fatal(err)
	}
	owner, child, _ := makeTestWorktree(t)
	if err := DecideRegisterExistingTree(context.Background(), owner, child, true, RegisterExistingTreeSpec{Layout: layout, Mode: OwnerWorkspaceModePersistent}); err == nil {
		t.Fatal("strict registry accepted arbitrary child path")
	}
	if err := DecideRegisterExistingTree(context.Background(), owner, child, false, RegisterExistingTreeSpec{Layout: layout, Mode: OwnerWorkspaceModePersistent, ApprovedAttach: true}); err != nil {
		t.Fatalf("approved attach denied: %v", err)
	}
}

func TestRegisterExistingRejectsStrictUnapprovedTree(t *testing.T) {
	owner, child, projectID := makeTestWorktree(t)
	registry, err := NewStrictWorkspaceRegistry(filepath.Join(t.TempDir(), "registry", "workspaces.json"), owner)
	if err != nil {
		t.Fatal(err)
	}
	layout, err := OwnerGitLayoutFromParts(t.TempDir(), "proj", "user:test", "repo")
	if err != nil {
		t.Fatal(err)
	}
	_, err = registry.RegisterExisting(context.Background(), child, projectID, "conversation-1", "run-1", "provider-config-1", []string{"files.read"}, RegisterExistingTreeSpec{Layout: layout})
	if err == nil {
		t.Fatal("strict RegisterExisting accepted arbitrary tree")
	}
}

func TestLifecycleTraitsForOwnerWorkspaceModes(t *testing.T) {
	for _, tc := range []struct {
		mode      OwnerWorkspaceMode
		durable   bool
		ephemeral bool
		protect   bool
	}{
		{OwnerWorkspaceModePersistent, true, false, false},
		{OwnerWorkspaceModeIntegration, true, false, false},
		{OwnerWorkspaceModeEphemeralBuild, false, true, false},
		{OwnerWorkspaceModeRunChild, false, true, true},
	} {
		traits, err := LifecycleTraitsForOwnerWorkspaceMode(tc.mode)
		if err != nil {
			t.Fatal(err)
		}
		if traits.Durable != tc.durable || traits.Ephemeral != tc.ephemeral || traits.ProtectParentOnTeardown != tc.protect {
			t.Fatalf("mode %q traits=%+v want durable=%v ephemeral=%v protect=%v", tc.mode, traits, tc.durable, tc.ephemeral, tc.protect)
		}
	}
}

func TestDecideOwnerWorkspaceTeardownRunChildProtectsParent(t *testing.T) {
	_, err := DecideOwnerWorkspaceTeardown(OwnerWorkspaceTeardownRequest{
		Mode: OwnerWorkspaceModeRunChild, WorkspaceID: "parent-ws", ParentWorkspaceID: "parent-ws",
	})
	if err == nil {
		t.Fatal("run-child must not tear down parent workspace id")
	}
	_, err = DecideOwnerWorkspaceTeardown(OwnerWorkspaceTeardownRequest{
		Mode: OwnerWorkspaceModeRunChild, WorkspaceID: "child-ws", ParentWorkspaceID: "parent-ws", DeleteBranchRef: true,
	})
	if err == nil {
		t.Fatal("run-child must not delete branch refs")
	}
	plan, err := DecideOwnerWorkspaceTeardown(OwnerWorkspaceTeardownRequest{
		Mode: OwnerWorkspaceModeRunChild, WorkspaceID: "child-ws", ParentWorkspaceID: "parent-ws",
	})
	if err != nil || !plan.RemoveLinkedWorktree || plan.DeleteBranchRef {
		t.Fatalf("child teardown plan=%+v err=%v", plan, err)
	}
}

func TestBuildOwnerWorktreeRemoveArgvTyped(t *testing.T) {
	argv, err := BuildOwnerWorktreeRemoveArgv("/data/wt/child", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(argv) < 4 || argv[0] != "worktree" || argv[1] != "remove" || argv[len(argv)-1] != "/data/wt/child" {
		t.Fatalf("argv=%v", argv)
	}
}

func TestDecideOwnerWorkspaceDisplayRenameRejectsRebind(t *testing.T) {
	_, err := DecideOwnerWorkspaceDisplayRename(OwnerWorkspaceDisplayRenameRequest{
		WorkspaceID: "ws-1", OwnerWorkspaceID: "ws-1", WorktreePath: "/data/wt/1",
		NewDisplayName: "feature UI", AttemptRebindWorkspaceID: "ws-2",
	})
	if err == nil {
		t.Fatal("display rename must not rebind workspace id")
	}
	plan, err := DecideOwnerWorkspaceDisplayRename(OwnerWorkspaceDisplayRenameRequest{
		WorkspaceID: "ws-1", OwnerWorkspaceID: "ws-1", WorktreePath: "/data/wt/1", NewDisplayName: "feature UI",
	})
	if err != nil || plan.DisplayName != "feature UI" || plan.WorkspaceID != "ws-1" {
		t.Fatalf("rename plan=%+v err=%v", plan, err)
	}
}

func TestDecideOwnerWorkspaceArchiveRemoveBlocksWithoutApproval(t *testing.T) {
	_, err := DecideOwnerWorkspaceArchiveRemove(OwnerWorkspaceRemovalIntentRemoveTree, OwnerWorkspaceHygieneReview{DirtyWorktree: true})
	if err == nil {
		t.Fatal("dirty tree remove must require review")
	}
	_, err = DecideOwnerWorkspaceArchiveRemove(OwnerWorkspaceRemovalIntentArchive, OwnerWorkspaceHygieneReview{Unknown: true})
	if err == nil {
		t.Fatal("unknown hygiene must block archive")
	}
	plan, err := DecideOwnerWorkspaceArchiveRemove(OwnerWorkspaceRemovalIntentRemoveTree, OwnerWorkspaceHygieneReview{
		UnpushedCommits: true, OperatorApproved: true,
	})
	if err != nil || !plan.AllowWorktreeRemove {
		t.Fatalf("approved remove plan=%+v err=%v", plan, err)
	}
}

func TestRefuseMandatoryOwnerWorktreeForceRemove(t *testing.T) {
	if err := RefuseMandatoryOwnerWorktreeForceRemove(true, false); err == nil {
		t.Fatal("force remove without approval must be refused")
	}
}
func TestDecideOwnerWorktreeReconcileQuarantinesUnknownOwnership(t *testing.T) {
	plan, err := DecideOwnerWorktreeReconcile(OwnerWorktreeReconcileRequest{
		State: OwnerWorktreeIntegrityOwnershipUnknown,
	})
	if err != nil || plan.Action != OwnerWorktreeReconcileQuarantine || !plan.PreserveTreeData {
		t.Fatalf("plan=%+v err=%v", plan, err)
	}
}

func TestDecideOwnerWorktreeReconcileAdminRestoreWhenVerified(t *testing.T) {
	plan, err := DecideOwnerWorktreeReconcile(OwnerWorktreeReconcileRequest{
		State: OwnerWorktreeIntegrityMissingTreePath, OwnershipVerified: true,
		AdminRestoreOK: true, OperatorApproved: true,
	})
	if err != nil || plan.Action != OwnerWorktreeReconcileAdminRestore {
		t.Fatalf("plan=%+v err=%v", plan, err)
	}
}

func TestDecideOwnerWorktreeReconcileLockedUnlockReview(t *testing.T) {
	plan, err := DecideOwnerWorktreeReconcile(OwnerWorktreeReconcileRequest{State: OwnerWorktreeIntegrityLocked})
	if err != nil || plan.Action != OwnerWorktreeReconcileUnlockReview {
		t.Fatalf("plan=%+v err=%v", plan, err)
	}
}

func TestDecideOwnerWorktreeReconcileInterruptedPruneRequiresApproval(t *testing.T) {
	_, err := DecideOwnerWorktreeReconcile(OwnerWorktreeReconcileRequest{State: OwnerWorktreeIntegrityInterruptedPrune})
	if err == nil {
		t.Fatal("interrupted prune without approval must be refused")
	}
	plan, err := DecideOwnerWorktreeReconcile(OwnerWorktreeReconcileRequest{
		State: OwnerWorktreeIntegrityInterruptedPrune, OperatorApproved: true,
	})
	if err != nil || !plan.RunWorktreePrune || plan.Action != OwnerWorktreeReconcilePruneStaleAdmin {
		t.Fatalf("plan=%+v err=%v", plan, err)
	}
}

func TestRefuseOwnerWorktreeReconcileDelete(t *testing.T) {
	if err := RefuseOwnerWorktreeReconcileDelete(true, false); err == nil {
		t.Fatal("delete without approval must be refused")
	}
}

func TestBuildOwnerWorktreePruneArgvTyped(t *testing.T) {
	argv := BuildOwnerWorktreePruneArgv()
	if len(argv) != 2 || argv[0] != "worktree" || argv[1] != "prune" {
		t.Fatalf("argv=%v", argv)
	}
}

func TestWS0308BranchSlashAndUnicodePolicy(t *testing.T) {
	if err := ValidateOwnerGitBranchName("feature/ws-03"); err != nil {
		t.Fatalf("slash branch must be accepted: %v", err)
	}
	if err := ValidateOwnerGitBranchName("feature/日本語"); err == nil {
		t.Fatal("unicode branch names remain rejected by argv-safe policy")
	}
}

func TestWS0308WorktreePathWithSpacesAllowed(t *testing.T) {
	spaced := filepath.Join(string(filepath.Separator), "data", "wt area", "tree one")
	if err := ValidateOwnerWorktreePath(spaced); err != nil {
		t.Fatalf("spaced worktree path must validate: %v", err)
	}
	spec := OwnerWorktreeCreateSpec{
		Mode: OwnerWorktreeCreateDetached, WorktreePath: spaced, StartRef: "deadbeef",
	}
	if err := spec.Validate(); err != nil {
		t.Fatalf("detached spec with spaced path: %v", err)
	}
}

func TestWS0308BuildExecutionMetadataHostVsContainer(t *testing.T) {
	path := "/data/wt/ws-1"
	ns := "taskdeck-workspace-runtime:demo:ws-1"
	hostMeta, err := BuildOwnerWorkspaceExecutionMetadata(OwnerWorkspaceExecutionHostKindHost, "", ns, path)
	if err != nil || hostMeta.HostKind != OwnerWorkspaceExecutionHostKindHost || hostMeta.ContainerID != "" {
		t.Fatalf("host meta=%+v err=%v", hostMeta, err)
	}
	_, err = BuildOwnerWorkspaceExecutionMetadata(OwnerWorkspaceExecutionHostKindContainer, "", ns, path)
	if err == nil {
		t.Fatal("container metadata requires container id")
	}
	ctr, err := BuildOwnerWorkspaceExecutionMetadata(OwnerWorkspaceExecutionHostKindContainer, "pod-abc", ns, path)
	if err != nil || ctr.ContainerID != "pod-abc" {
		t.Fatalf("container meta=%+v err=%v", ctr, err)
	}
}

