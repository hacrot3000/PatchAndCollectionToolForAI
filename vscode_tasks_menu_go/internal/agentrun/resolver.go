package agentrun

import (
	"context"
	"errors"

	"bletonfc/vscode_tasks_menu/internal/identity"
)

// BindingResolver resolves an immutable workspace binding plus a backend-only executor descriptor.
type BindingResolver interface {
	Resolve(ctx context.Context, principal identity.Principal, projectID identity.ID, workspaceID string, capability string, expectedGeneration uint64) (ResolveOutcome, error)
}

// ResolvedBinding is the opaque client-safe view of a successful resolve.
type ResolvedBinding struct {
	WorkspaceID      string `json:"workspace_id"`
	OwnerWorkspaceID string `json:"owner_workspace_id"`
	ProjectID        string `json:"project_id"`
	RepositoryID     string `json:"repository_id"`
	Capability       string `json:"capability"`
	Generation       uint64 `json:"generation"`
	Revision         uint64 `json:"revision"`
	LifecycleStatus  string `json:"lifecycle_status"`
}

type ExecutorKind string

const (
	ExecutorKindLocalOwner    ExecutorKind = "local_owner"
	ExecutorKindLocalWorktree ExecutorKind = "local_worktree"
)

// ExecutorDescriptor is backend-only routing evidence and must not be exposed to unauthorized clients.
type ExecutorDescriptor struct {
	Kind               ExecutorKind
	OwnerRoot          string
	ExecutionRoot      string
	RegistryGeneration uint64
}

type ResolveOutcome struct {
	Binding  ResolvedBinding
	Executor ExecutorDescriptor
}

func (o ResolveOutcome) ClientBinding() ResolvedBinding { return o.Binding }

func KnownWorkspaceCapability(capability string) bool {
	if capability == "" {
		return false
	}
	if identity.KnownPermission(capability) {
		return true
	}
	switch capability {
	case "patch.propose", "patch.execute.approval_required", "collection.execute.approval_required":
		return true
	default:
		return false
	}
}

func capabilityAllowed(principal identity.Principal, capability string) bool {
	if !KnownWorkspaceCapability(capability) {
		return false
	}
	if identity.KnownPermission(capability) {
		return principal.Allowed(capability)
	}
	switch capability {
	case "patch.propose":
		return principal.Allowed(identity.PermissionPatchView)
	case "patch.execute.approval_required":
		return principal.Allowed(identity.PermissionPatchRun)
	case "collection.execute.approval_required":
		return principal.Allowed(identity.PermissionPatchCollect)
	default:
		return false
	}
}

type RegistryBindingResolver struct{ Registry *WorkspaceRegistry }

func (r *RegistryBindingResolver) Resolve(ctx context.Context, principal identity.Principal, projectID identity.ID, workspaceID string, capability string, expectedGeneration uint64) (ResolveOutcome, error) {
	_ = ctx
	var empty ResolveOutcome
	if workspaceID == "" || capability == "" || principal.ProjectID != projectID || string(projectID) == "" {
		return empty, errors.New("workspace resolve denied")
	}
	if !capabilityAllowed(principal, capability) {
		return empty, errors.New("workspace resolve denied")
	}
	if r == nil || r.Registry == nil {
		return empty, errors.New("workspace resolver is unavailable")
	}
	state, err := r.Registry.State()
	if err != nil {
		return empty, errors.New("workspace resolve denied")
	}
	record, repoID, ok := lookupActiveWorkspace(state, workspaceID)
	if !ok || !registryProjectActive(state, string(projectID)) {
		return empty, errors.New("workspace resolve denied")
	}
	if expectedGeneration != 0 && record.Generation != expectedGeneration {
		return empty, errors.New("workspace generation mismatch")
	}
	ownerWorkspaceID, ownerErr := WorkspaceID(r.Registry.root)
	if ownerErr != nil {
		return empty, errors.New("workspace resolve denied")
	}
	kind, executionRoot := ExecutorKindLocalOwner, r.Registry.root
	if record.WorkspaceID != ownerWorkspaceID {
		if record.Path == "" {
			return empty, errors.New("workspace resolve denied")
		}
		kind, executionRoot = ExecutorKindLocalWorktree, record.Path
	}
	if repoID == "" {
		repoID = record.RepositoryID
	}
	return ResolveOutcome{
		Binding: ResolvedBinding{
			WorkspaceID: record.WorkspaceID, OwnerWorkspaceID: record.OwnerWorkspaceID, ProjectID: string(projectID),
			RepositoryID: repoID, Capability: capability, Generation: record.Generation, Revision: record.Revision, LifecycleStatus: record.LifecycleStatus,
		},
		Executor: ExecutorDescriptor{Kind: kind, OwnerRoot: r.Registry.root, ExecutionRoot: executionRoot, RegistryGeneration: state.Generation},
	}, nil
}

func registryProjectActive(state RegistryState, projectID string) bool {
	for _, project := range state.Projects {
		if project.ProjectID == projectID && !project.Tombstoned {
			return true
		}
	}
	return false
}

func lookupActiveWorkspace(state RegistryState, workspaceID string) (WorkspaceRecord, string, bool) {
	var record WorkspaceRecord
	var found bool
	for _, candidate := range state.Workspaces {
		if candidate.WorkspaceID == workspaceID {
			record, found = candidate, true
			break
		}
	}
	if !found || record.Tombstoned || record.LifecycleStatus != "active" {
		return WorkspaceRecord{}, "", false
	}
	for _, repository := range state.Repositories {
		if repository.RepositoryID == record.RepositoryID && !repository.Tombstoned {
			return record, repository.RepositoryID, true
		}
	}
	if record.RepositoryID == "" {
		return record, "", true
	}
	return WorkspaceRecord{}, "", false
}
