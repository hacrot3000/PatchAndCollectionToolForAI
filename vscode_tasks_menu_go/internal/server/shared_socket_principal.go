package server

import (
 "context"
 "time"

 "bletonfc/vscode_tasks_menu/internal/identity"
)

// Resolve the exact login and current RBAC without extending idle lifetime.
// A socket's captured principal or another login of the same user is not proof.
func (s *Server) sharedSocketPrincipal(ctx context.Context, binding agentBrowserSessionBinding) (identity.Principal, bool) {
 if ctx.Err() != nil || s.Identity == nil || binding.sessionID == "" || binding.userID == "" || binding.projectID == "" {
  return identity.Principal{}, false
 }
 check, cancel := context.WithTimeout(ctx, 5*time.Second)
 defer cancel()
 user, err := s.Identity.UserByID(check, binding.userID)
 if err != nil || user.ID != binding.userID {
  return identity.Principal{}, false
 }
 p, err := identity.ResolveUserPrincipal(check, s.Identity, s.Config.SharedProjectID, user)
 if err != nil || !s.agentBrowserSessionStillValid(check, binding, p, user, time.Now()) {
  return identity.Principal{}, false
 }
 return p, true
}
