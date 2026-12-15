package server

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/agentrun"
	"bletonfc/vscode_tasks_menu/internal/identity"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

// agentLiveWorkspaceResolver resolves a workspace binding for the live
// authenticated principal. The principal comes from the request context or
// from the server-verified browser session binding, never from a request body,
// a header or a model response.
func (s *Server) agentLiveWorkspaceResolver(ctx context.Context, owner string, registry *agentrun.WorkspaceRegistry) (*agentrun.LiveBindingResolver, identity.Principal, error) {
	var empty identity.Principal
	if s == nil || registry == nil || s.Identity == nil {
		return nil, empty, errors.New("workspace resolver is unavailable")
	}
	principal, ok := PrincipalFromContext(ctx)
	if !ok {
		binding, bound := ctx.Value(agentBrowserSessionContextKey{}).(agentBrowserSessionBinding)
		if !bound {
			binding, bound = agentrun.ExecutionAdmission(ctx).(agentBrowserSessionBinding)
		}
		if !bound {
			return nil, empty, errors.New("authenticated principal required for workspace resolve")
		}
		resolved, resolvedOK := s.sharedSocketPrincipal(ctx, binding)
		if !resolvedOK {
			return nil, empty, errors.New("authenticated principal required for workspace resolve")
		}
		principal = resolved
	}
	if principal.UserID == "" || principal.ProjectID == "" {
		return nil, empty, errors.New("authenticated principal required for workspace resolve")
	}
	if owner != "" && owner != agentrun.OwnerScopeForPrincipal(principal) {
		return nil, empty, errors.New("workspace owner does not match the authenticated principal")
	}
	return &agentrun.LiveBindingResolver{
		Registry:  registry,
		Identity:  s.Identity,
		OwnerScope: agentrun.OwnerScopeForPrincipal(principal),
	}, principal, nil
}

// agentEnsureLiveIdentityMapping records the authenticated native/RBAC/owner
// mapping for the run's execution workspace. The native project identity comes
// from the registry owner root, never from the request body or model output.
func (s *Server) agentEnsureLiveIdentityMapping(ctx context.Context, owner string, registry *agentrun.WorkspaceRegistry, principal identity.Principal) error {
	if s == nil || registry == nil {
		return errors.New("workspace registry is unavailable")
	}
	inventory, err := agentrun.InventoryOwnerWorkspace(registry.OwnerRoot())
	if err != nil || inventory.NativeProjectID == "" {
		return errors.New("owner project identity unavailable")
	}
	scope := agentrun.OwnerScopeForPrincipal(principal)
	if owner != "" && owner != scope {
		return errors.New("workspace owner does not match the authenticated principal")
	}
	if _, err := registry.EnsureIdentityProject(ctx, inventory.NativeProjectID, principal.ProjectID, scope); err != nil {
		return err
	}
	return nil
}

// agentResolveLiveWorkspaceBinding resolves the run binding for the live
// principal and returns the verified executor root. The authenticated
// native/RBAC/owner mapping is ensured first so a shared run that executes in
// the owner root resolves exactly like a detached worktree.
func (s *Server) agentResolveLiveWorkspaceBinding(ctx context.Context, spec agentchat.RunSpec, owner string, registry *agentrun.WorkspaceRegistry) (agentrun.ResolveOutcome, error) {
	var empty agentrun.ResolveOutcome
	resolver, principal, err := s.agentLiveWorkspaceResolver(ctx, owner, registry)
	if err != nil {
		return empty, err
	}
	if err := s.agentEnsureLiveIdentityMapping(ctx, owner, registry, principal); err != nil {
		return empty, err
	}
	return resolver.Resolve(ctx, principal, principal.ProjectID, spec.ExecutionWorkspaceID, identity.PermissionFilesRead, 0)
}

// agentRequireLiveWorkspaceBinding revalidates a shared run binding against the
// live project membership and returns the verified executor root. Local mode
// keeps the legacy single-root behaviour unchanged.
func (s *Server) agentRequireLiveWorkspaceBinding(ctx context.Context, spec agentchat.RunSpec, owner string, registry *agentrun.WorkspaceRegistry) (string, error) {
	if !s.Config.SharedServerEnabled {
		return "", nil
	}
	outcome, err := s.agentResolveLiveWorkspaceBinding(ctx, spec, owner, registry)
	if err != nil {
		return "", err
	}
	if outcome.Executor.ExecutionRoot == "" {
		return "", errors.New("workspace executor root is unavailable")
	}
	return outcome.Executor.ExecutionRoot, nil
}

// WS-05.02 — shared execution workspace resolver (Legacy / Unified / TaskPlan / Coordination).

type agentExecutionScopeMode string

const (
	agentExecutionLegacy       agentExecutionScopeMode = "legacy"
	agentExecutionUnifiedRun   agentExecutionScopeMode = "unified_run"
	agentExecutionTaskPlan     agentExecutionScopeMode = "task_plan"
	agentExecutionCoordination agentExecutionScopeMode = "coordination"
)

type agentExecutionScope struct {
	Mode          agentExecutionScopeMode
	OwnerJournal  string
	ExecutionRoot string
}

func (s *Server) agentOwnerJournalProjectIdentity() (patchtool.ProjectIdentity, error) {
	return patchtool.ReadProjectIdentity(s.agentOwnerWorkspace())
}

func (s *Server) agentExecutionProjectIdentity(executionRoot string) (patchtool.ProjectIdentity, error) {
	if strings.TrimSpace(executionRoot) == "" {
		return patchtool.ProjectIdentity{}, errors.New("execution workspace required")
	}
	return patchtool.ReadProjectIdentity(executionRoot)
}

func (s *Server) agentLegacyExecutionScope(session agentchat.Session) agentExecutionScope {
	owner := s.agentOwnerWorkspace()
	root := owner
	if session.Workspace != "" && filepath.Clean(session.Workspace) == filepath.Clean(owner) {
		root = session.Workspace
	}
	return agentExecutionScope{Mode: agentExecutionLegacy, OwnerJournal: owner, ExecutionRoot: root}
}

func (s *Server) agentUnifiedExecutionScope(ctx context.Context, owner string, spec agentchat.RunSpec) (agentExecutionScope, error) {
	inputs, err := s.ResolveAgentRunInputs(agentrun.WithPrincipalOwner(ctx, owner), spec)
	if err != nil {
		return agentExecutionScope{}, err
	}
	return agentExecutionScope{
		Mode: agentExecutionUnifiedRun, OwnerJournal: inputs.OwnerWorkspacePath,
		ExecutionRoot: inputs.ExecutionWorkspacePath,
	}, nil
}

func (s *Server) agentTaskPlanExecutionScope(session agentchat.Session) agentExecutionScope {
	scope := s.agentLegacyExecutionScope(session)
	scope.Mode = agentExecutionTaskPlan
	return scope
}

func (s *Server) agentCoordinationExecutionScope() agentExecutionScope {
	owner := s.agentOwnerWorkspace()
	return agentExecutionScope{Mode: agentExecutionCoordination, OwnerJournal: owner, ExecutionRoot: owner}
}

func agentExecutionAdmissionRejectsUIFallback(s *Server, session agentchat.Session) bool {
	if s == nil {
		return true
	}
	owner := filepath.Clean(s.agentOwnerWorkspace())
	journal := filepath.Clean(session.Workspace)
	if owner == "" {
		return false
	}
	return journal != owner
}
