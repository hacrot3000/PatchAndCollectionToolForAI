package agentrun

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"bletonfc/vscode_tasks_menu/internal/identity"
)

func testPrincipal(projectID string, perms ...string) identity.Principal {
	m := map[string]bool{}
	for _, perm := range perms {
		m[perm] = true
	}
	return identity.Principal{ProjectID: identity.ID(projectID), Permissions: m}
}

func TestKnownWorkspaceCapabilityAcceptsIdentityAndAgentScope(t *testing.T) {
	if !KnownWorkspaceCapability(identity.PermissionFilesRead) || !KnownWorkspaceCapability("patch.propose") {
		t.Fatal("expected capabilities to be known")
	}
	if KnownWorkspaceCapability("unknown.capability") {
		t.Fatal("unknown capability was accepted")
	}
}

func TestResolveOutcomeClientBindingOmitsExecutorFields(t *testing.T) {
	outcome := ResolveOutcome{
		Binding: ResolvedBinding{WorkspaceID: "ws-1", ProjectID: "proj-1", Capability: identity.PermissionFilesRead},
		Executor: ExecutorDescriptor{ExecutionRoot: "/secret/worktree", OwnerRoot: "/secret/owner"},
	}
	body, err := json.Marshal(outcome.ClientBinding())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "secret") || strings.Contains(string(body), "ExecutionRoot") {
		t.Fatalf("client binding leaked privileged data: %s", body)
	}
}

func TestRegistryBindingResolverResolvesRegisteredWorktree(t *testing.T) {
	owner, child, projectID := makeTestWorktree(t)
	registry, err := NewWorkspaceRegistry(filepath.Join(t.TempDir(), "registry", "workspaces.json"), owner)
	if err != nil {
		t.Fatal(err)
	}
	binding, err := registry.Register(context.Background(), child, projectID, "conversation-1", "run-1", "provider-1", []string{"files.read"})
	if err != nil {
		t.Fatal(err)
	}
	resolver := &RegistryBindingResolver{Registry: registry}
	principal := testPrincipal(projectID, identity.PermissionFilesRead)
	outcome, err := resolver.Resolve(context.Background(), principal, identity.ID(projectID), binding.ExecutionWorkspaceID, identity.PermissionFilesRead, 0)
	if err != nil {
		t.Fatal(err)
	}
	if outcome.Binding.WorkspaceID != binding.ExecutionWorkspaceID || outcome.Binding.ProjectID != projectID {
		t.Fatalf("unexpected binding: %+v", outcome.Binding)
	}
	if outcome.Executor.ExecutionRoot != child || outcome.Executor.Kind != ExecutorKindLocalWorktree {
		t.Fatalf("unexpected executor: %+v", outcome.Executor)
	}
}

func TestRegistryBindingResolverRejectsForeignProjectAndStaleGeneration(t *testing.T) {
	owner, child, projectID := makeTestWorktree(t)
	registry, err := NewWorkspaceRegistry(filepath.Join(t.TempDir(), "registry", "workspaces.json"), owner)
	if err != nil {
		t.Fatal(err)
	}
	binding, err := registry.Register(context.Background(), child, projectID, "conversation-1", "run-1", "provider-1", []string{"files.read"})
	if err != nil {
		t.Fatal(err)
	}
	resolver := &RegistryBindingResolver{Registry: registry}
	principal := testPrincipal(projectID, identity.PermissionFilesRead)
	if _, err := resolver.Resolve(context.Background(), principal, identity.ID("other-project"), binding.ExecutionWorkspaceID, identity.PermissionFilesRead, 0); err == nil {
		t.Fatal("foreign project was accepted")
	}
	state, err := registry.State()
	if err != nil {
		t.Fatal(err)
	}
	var generation uint64
	for _, ws := range state.Workspaces {
		if ws.WorkspaceID == binding.ExecutionWorkspaceID {
			generation = ws.Generation
		}
	}
	if generation == 0 {
		t.Fatal("workspace generation not found")
	}
	if _, err := resolver.Resolve(context.Background(), principal, identity.ID(projectID), binding.ExecutionWorkspaceID, identity.PermissionFilesRead, generation+1); !errors.Is(err, errors.New("workspace generation mismatch")) {
		if err == nil || err.Error() != "workspace generation mismatch" {
			t.Fatalf("expected stale generation, got %v", err)
		}
	}
}

type liveIdentityReader struct {
	identity.Reader
	member identity.ProjectMember
	permissions map[string]bool
}

func (r liveIdentityReader) ProjectMember(context.Context, identity.ID, identity.ID) (identity.ProjectMember, error) {
	return r.member, nil
}

func (r liveIdentityReader) EffectivePermissions(context.Context, identity.ID, identity.ID) (map[string]bool, error) {
	return r.permissions, nil
}

func TestLiveBindingResolverMapsRBACAndNativeProjectIDs(t *testing.T) {
	owner, child, nativeProjectID := makeTestWorktree(t)
	const rbacProjectID = "rbac-project-1"
	registry, err := NewWorkspaceRegistry(filepath.Join(t.TempDir(), "registry", "workspaces.json"), owner)
	if err != nil { t.Fatal(err) }
	binding, err := registry.Register(context.Background(), child, nativeProjectID, "conversation-1", "run-1", "provider-1", []string{"files.read"})
	if err != nil { t.Fatal(err) }
	state, err := registry.State()
	if err != nil { t.Fatal(err) }
	if _, err := registry.Update(state.Revision, func(state *RegistryState) error {
		for i := range state.Projects {
			if state.Projects[i].ProjectID == nativeProjectID {
				state.Projects[i].OwnerScopeKey = "user:alice"
				state.Projects[i].IdentityProjectID = rbacProjectID
			}
		}
		return nil
	}); err != nil { t.Fatal(err) }
	principal := identity.Principal{UserID: "alice", ProjectID: identity.ID(rbacProjectID)}
	resolver := &LiveBindingResolver{
		Registry: registry,
		Identity: liveIdentityReader{
			member: identity.ProjectMember{ProjectID: identity.ID(rbacProjectID), UserID: principal.UserID, RoleID: "system:admin", Enabled: true},
			permissions: map[string]bool{identity.PermissionFilesRead: true},
		},
		OwnerScope: OwnerScopeForPrincipal(principal),
	}
	result, err := resolver.Resolve(context.Background(), principal, identity.ID(rbacProjectID), binding.ExecutionWorkspaceID, identity.PermissionFilesRead, 0)
	if err != nil { t.Fatalf("distinct RBAC/native IDs were rejected: %v", err) }
	if result.Binding.ProjectID != rbacProjectID || result.Binding.WorkspaceID != binding.ExecutionWorkspaceID || result.Executor.ExecutionRoot != child {
		t.Fatalf("resolved binding lost native identity or executor: %+v", result)
	}
}

func TestBindIdentityProjectRejectsConflictingAuthority(t *testing.T) {
	owner, child, nativeProjectID := makeTestWorktree(t)
	registry, err := NewWorkspaceRegistry(filepath.Join(t.TempDir(), "registry", "workspaces.json"), owner)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := registry.Register(context.Background(), child, nativeProjectID, "conversation-1", "run-1", "provider-1", []string{"files.read"}); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.BindIdentityProject(nativeProjectID, "rbac-project-1", "user:alice"); err != nil {
		t.Fatalf("first identity binding was rejected: %v", err)
	}
	state, err := registry.State()
	if err != nil {
		t.Fatal(err)
	}
	bound := false
	for _, project := range state.Projects {
		if project.ProjectID != nativeProjectID {
			continue
		}
		bound = project.IdentityProjectID == "rbac-project-1" && project.OwnerScopeKey == "user:alice"
	}
	if !bound {
		t.Fatalf("identity binding was not persisted: %+v", state.Projects)
	}
	if _, err := registry.BindIdentityProject(nativeProjectID, "rbac-project-2", "user:alice"); err == nil {
		t.Fatal("conflicting RBAC project was accepted")
	}
	if _, err := registry.BindIdentityProject(nativeProjectID, "rbac-project-1", "user:bob"); err == nil {
		t.Fatal("conflicting owner scope was accepted")
	}
	if _, err := registry.BindIdentityProject("unknown-native-project", "rbac-project-1", "user:alice"); err == nil {
		t.Fatal("unregistered native project was accepted")
	}
	if _, err := registry.BindIdentityProject(nativeProjectID, "", "user:alice"); err == nil {
		t.Fatal("incomplete identity mapping was accepted")
	}
}

func TestEnsureIdentityProjectRegistersOwnerRootForLiveResolution(t *testing.T) {
	owner, _, nativeProjectID := makeTestWorktree(t)
	registry, err := NewWorkspaceRegistry(filepath.Join(t.TempDir(), "registry", "workspaces.json"), owner)
	if err != nil { t.Fatal(err) }
	const rbacProjectID = "rbac-owner-root"
	if _, err := registry.EnsureIdentityProject(context.Background(), nativeProjectID, identity.ID(rbacProjectID), "user:alice"); err != nil {
		t.Fatalf("owner-root identity mapping failed: %v", err)
	}
	state, err := registry.State()
	if err != nil { t.Fatal(err) }
	ownerWorkspaceID, err := WorkspaceID(owner)
	if err != nil { t.Fatal(err) }
	resolver := &LiveBindingResolver{
		Registry: registry,
		Identity: liveIdentityReader{
			member: identity.ProjectMember{ProjectID: identity.ID(rbacProjectID), UserID: "alice", RoleID: "system:admin", Enabled: true},
			permissions: map[string]bool{identity.PermissionFilesRead: true},
		},
		OwnerScope: "user:alice",
	}
	principal := identity.Principal{UserID: "alice", ProjectID: identity.ID(rbacProjectID)}
	outcome, err := resolver.Resolve(context.Background(), principal, identity.ID(rbacProjectID), ownerWorkspaceID, identity.PermissionFilesRead, 0)
	if err != nil { t.Fatalf("live owner-root binding failed: %v", err) }
	if outcome.Executor.ExecutionRoot != owner || outcome.Binding.WorkspaceID != ownerWorkspaceID {
		t.Fatalf("owner-root mapping resolved incorrectly: %+v", outcome)
	}
	if len(state.Projects) != 1 || len(state.Repositories) != 1 || len(state.Workspaces) != 1 {
		t.Fatalf("owner-root records are incomplete: projects=%d repositories=%d workspaces=%d", len(state.Projects), len(state.Repositories), len(state.Workspaces))
	}
}
