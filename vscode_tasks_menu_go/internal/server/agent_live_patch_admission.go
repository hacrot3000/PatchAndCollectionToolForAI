package server

import (
 "context"
 "errors"

 "bletonfc/vscode_tasks_menu/internal/identity"
)

// Approval of a model proposal is not an indefinite project permission.
// In shared mode every native dispatch requires a live browser binding.
func(s *Server) agentLivePatchAdmission(ctx context.Context,owner string)error{
 if !s.Config.SharedServerEnabled{return ctx.Err()}
 if _,ok:=ctx.Value(agentBrowserSessionContextKey{}).(agentBrowserSessionBinding);!ok{return errors.New("verified browser login required for native Patch")}
 return s.agentLivePermissionAdmission(ctx,owner,identity.PermissionSettingsRead,identity.PermissionPatchRun)
}
