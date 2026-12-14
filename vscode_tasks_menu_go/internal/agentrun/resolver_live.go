package agentrun

import (
	"context"
	"errors"

	"bletonfc/vscode_tasks_menu/internal/identity"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

// OwnerScopeForPrincipal derives the artifact owner scope key from the live
// authenticated principal. A request body, header or model value never
// supplies the owner scope.
func OwnerScopeForPrincipal(principal identity.Principal) string {
	if principal.UserID == "" {
		return ""
	}
	return "user:" + string(principal.UserID)
}

// LiveBindingResolver resolves a workspace binding for a live authenticated
// principal. Membership, project scope and capability are re-read from the
// identity store on every call, so a revoked member or a revoked permission
// never keeps an old binding alive.
type LiveBindingResolver struct {
	Registry *WorkspaceRegistry
	Identity identity.Reader
	// OwnerScope is the trusted owner scope of the registry file. The server
	// derives it from the authenticated owner; it is never read from a request
	// payload, a header or a browser selection.
	OwnerScope string
}

func (r *LiveBindingResolver) Resolve(ctx context.Context, principal identity.Principal, projectID identity.ID, workspaceID string, capability string, expectedGeneration uint64) (ResolveOutcome, error) {
	var empty ResolveOutcome
	if r == nil || r.Registry == nil || r.Identity == nil {
		return empty, errors.New("workspace resolver is unavailable")
	}
	if workspaceID == "" || capability == "" || projectID == "" || principal.UserID == "" {
		return empty, errors.New("workspace resolve denied")
	}
	// The live principal decides the project scope; a caller cannot widen it.
	if principal.ProjectID != projectID {
		return empty, errors.New("workspace resolve denied")
	}
	if r.OwnerScope == "" || r.OwnerScope != OwnerScopeForPrincipal(principal) {
		return empty, errors.New("workspace resolve denied")
	}
	member, err := r.Identity.ProjectMember(ctx, projectID, principal.UserID)
	if err != nil || !member.Enabled {
		return empty, errors.New("workspace resolve denied")
	}
	permissions, err := r.Identity.EffectivePermissions(ctx, projectID, principal.UserID)
	if err != nil {
		return empty, errors.New("workspace resolve denied")
	}
	live := identity.Principal{
		UserID: principal.UserID, Username: principal.Username, ProjectID: projectID,
		RoleID: member.RoleID, Restricted: member.RoleID == identity.RestrictedDeveloperRoleID,
		Permissions: permissions,
	}
	if !capabilityAllowed(live, capability) {
		return empty, errors.New("workspace resolve denied")
	}
	state, err := r.Registry.State()
	if err != nil {
		return empty, errors.New("workspace resolve denied")
	}
	inventory, err := InventoryOwnerWorkspace(r.Registry.root)
	if err != nil || inventory.NativeProjectID == "" {
		return empty, errors.New("workspace resolve denied")
	}
	nativeProjectID := inventory.NativeProjectID
	record, repoID, ok := lookupActiveWorkspace(state, workspaceID)
	if !ok || !registryProjectActive(state, nativeProjectID) {
		return empty, errors.New("workspace resolve denied")
	}
	projectFound := false
	for _, project := range state.Projects {
		if project.ProjectID != nativeProjectID {
			continue
		}
		if project.Tombstoned || project.OwnerScopeKey != r.OwnerScope || project.IdentityProjectID != string(projectID) {
			return empty, errors.New("workspace resolve denied")
		}
		projectFound = true
	}
	if !projectFound {
		return empty, errors.New("workspace resolve denied")
	}
	if expectedGeneration != 0 && record.Generation != expectedGeneration {
		return empty, errors.New("workspace generation mismatch")
	}
	ownerWorkspaceID := inventory.OwnerWorkspacePathID
	if record.OwnerWorkspaceID != ownerWorkspaceID {
		return empty, errors.New("workspace resolve denied")
	}
	ownerGit, err := gitCommonDir(ctx, r.Registry.root)
	if err != nil {
		return empty, errors.New("workspace resolve denied")
	}
	for _, repository := range state.Repositories {
		if repository.RepositoryID != repoID || repository.Tombstoned {
			continue
		}
		if !samePath(ownerGit, repository.GitCommonDir) {
			return empty, errors.New("workspace resolve denied")
		}
	}
	kind, executionRoot := ExecutorKindLocalOwner, r.Registry.root
	if record.WorkspaceID != ownerWorkspaceID {
		executionRoot = record.Path
		if executionRoot == "" {
			return empty, errors.New("workspace resolve denied")
		}
		canonical, err := canonicalDirectory(executionRoot)
		if err != nil || canonical != executionRoot {
			return empty, errors.New("workspace resolve denied")
		}
		childIdentity, err := patchtool.ReadProjectIdentity(canonical)
		if err != nil || childIdentity.ID != nativeProjectID {
			return empty, errors.New("workspace resolve denied")
		}
		childGit, err := gitCommonDir(ctx, canonical)
		if err != nil || !samePath(childGit, ownerGit) {
			return empty, errors.New("workspace resolve denied")
		}
		if _, err := isListedWorktree(ctx, r.Registry.root, canonical); err != nil {
			return empty, errors.New("workspace resolve denied")
		}
		kind = ExecutorKindLocalWorktree
	}
	return ResolveOutcome{
		Binding: ResolvedBinding{
			WorkspaceID: record.WorkspaceID, OwnerWorkspaceID: record.OwnerWorkspaceID, ProjectID: string(projectID),
			RepositoryID: repoID, Capability: capability, Generation: record.Generation, Revision: record.Revision, LifecycleStatus: record.LifecycleStatus,
		},
		Executor: ExecutorDescriptor{Kind: kind, OwnerRoot: r.Registry.root, ExecutionRoot: executionRoot, RegistryGeneration: state.Generation},
	}, nil
}
