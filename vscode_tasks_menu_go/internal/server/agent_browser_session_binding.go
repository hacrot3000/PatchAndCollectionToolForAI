package server

import (
 "context"
 "time"

 "bletonfc/vscode_tasks_menu/internal/identity"
)

// Only sharedAuth attaches this server-verified non-bearer binding. It is
// never read from JSON, browser headers, run specs or a model response.
type agentBrowserSessionContextKey struct{}
type agentBrowserSessionBinding struct { sessionID,projectID,userID identity.ID }

func(s *Server) agentBrowserSessionStillValid(ctx context.Context,b agentBrowserSessionBinding,p identity.Principal,user identity.User,now time.Time)bool{
 if b.sessionID==""||b.projectID!=p.ProjectID||b.userID!=p.UserID||b.userID!=user.ID||s.Identity==nil{return false}
 session,err:=s.Identity.AuthSessionForProject(ctx,b.projectID,b.sessionID)
 if err!=nil||session.ID!=b.sessionID||session.ProjectID!=b.projectID||session.UserID!=b.userID{return false}
 if session.RevokedAt!=nil||!session.ExpiresAt.After(now)||session.CreatedAt.After(now)||
 !session.CreatedAt.Add(identity.SessionLifetime).After(now)||!session.LastSeenAt.Add(identity.SessionIdleTimeout).After(now){return false}
 if user.PasswordChangedAt!=nil&&!user.PasswordChangedAt.Before(session.CreatedAt){return false}
 // A background provider poll must never extend browser idle lifetime.
 return ctx.Err()==nil
}
