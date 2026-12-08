package server

import (
	"context"
	"strings"
	"time"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentrun"
	"bletonfc/vscode_tasks_menu/internal/identity"
)

// A queued or retrying Agent turn must not rely on a captured HTTP principal.
// Re-resolve current membership and the permissions required for Agent message
// and run creation. Do not hold a DB lock across the provider call.
func (s *Server) agentLiveProviderAdmission(ctx context.Context, owner string) error {
	return s.agentLivePermissionAdmission(ctx, owner, identity.PermissionSettingsRead, identity.PermissionFilesRead)
}

func (s *Server) agentLivePermissionAdmission(ctx context.Context, owner string, permissions ...string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !s.Config.SharedServerEnabled {
		return nil
	}
	denied := &agentchat.ProviderError{
		Code: "SHARED_AGENT_ACCESS_REVOKED", Stage: "provider_admission",
		Message: "Current project membership or Agent access cannot be verified; no new provider attempt was sent.",
	}
	userID, ok := strings.CutPrefix(owner, "user:")
	if !ok || userID == "" || s.Identity == nil {
		return denied
	}
	check, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	user, err := s.Identity.UserByID(check, identity.ID(userID))
	if err != nil || user.ID != identity.ID(userID) {
		return denied
	}
	p, err := identity.ResolveUserPrincipal(check, s.Identity, s.Config.SharedProjectID, user)
	if err != nil || p.UserID != user.ID {
		return denied
	}
	binding,bound:=ctx.Value(agentBrowserSessionContextKey{}).(agentBrowserSessionBinding)
 if !bound{binding,bound=agentrun.ExecutionAdmission(ctx).(agentBrowserSessionBinding)}
 if bound {
		if !s.agentBrowserSessionStillValid(check,binding,p,user,time.Now()){return denied}
	}
	for _, permission := range permissions {
		if !p.Allowed(permission) { return denied }
	}
	return ctx.Err()
}
