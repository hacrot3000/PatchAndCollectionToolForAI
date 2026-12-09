package server

import (
 "context"
 "path/filepath"
 "strings"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/identity"
 "bletonfc/vscode_tasks_menu/internal/session"
)

// Never infer the RBAC project from the native project UUID. Require the
// exact broker ownership metadata and a session launched for AI Agent.
func agentSharedPatchMetadataMatches(meta session.Metadata,b agentBrowserSessionBinding,workspace,id string)bool{
 return id!=""&&meta.ID==id&&meta.Status=="running"&&
 b.userID!=""&&b.projectID!=""&&meta.OwnerUserID==string(b.userID)&&meta.ProjectID==string(b.projectID)&&
 strings.EqualFold(meta.Kind,"patch")&&strings.HasSuffix(meta.Label,agentNativeRunLabelSuffix)&&
 meta.Cwd!=""&&filepath.Clean(meta.Cwd)==filepath.Clean(workspace)
}

func(s *Server) watchSharedAgentNativePatch(request context.Context,owner,conversation string,call agentchat.ToolCallRecord){
 if !s.Config.SharedServerEnabled||s.Sessions==nil{return}
 b,ok:=request.Value(agentBrowserSessionContextKey{}).(agentBrowserSessionBinding)
 if !ok||owner!="user:"+string(b.userID)||call.PatchSessionID==""||call.PromptID==""||call.SelectedIndex<1{return}
 ctx:=s.agentServerContextForRequest(request)
 go func(){
  // A login's absolute lifetime bounds authority. The additional minute
  // allows a delayed exact protocol observation, not further permission.
  bounded,cancel:=context.WithTimeout(ctx,identity.SessionLifetime+time.Minute)
  defer cancel()
  s.monitorSharedAgentNativePatch(bounded,b,owner,conversation,call,agentLivePermissionPoll)
 }()
}

// Revocation is latched. A permission restored later must not reauthorize the
// already dispatched item. Stop only after observing the exact active item;
// never stop a different item or a multi-item native session.
func(s *Server) monitorSharedAgentNativePatch(ctx context.Context,b agentBrowserSessionBinding,owner,conversation string,call agentchat.ToolCallRecord,interval time.Duration){
 ticker:=time.NewTicker(interval)
 defer ticker.Stop()
 revoked:=false
 for {
  if ctx.Err()!=nil{return}
  meta,ok:=s.Sessions.Metadata(call.PatchSessionID)
  if !ok{return}
  if intent,exists:=s.readSharedAgentPatchIntent(call.PatchSessionID);exists&&intent.matches(owner,conversation,call)&&s.sharedAgentPatchFinalMetadataMatches(meta,intent){
   if s.captureSharedAgentPatchFinal(intent){return}
  }
  if !agentSharedPatchMetadataMatches(meta,b,s.Workspace,call.PatchSessionID){return}
  if !revoked {
   revoked=s.agentLivePatchAdmission(ctx,owner)!=nil
   if ctx.Err()!=nil{return}
  }
  if revoked&&s.agentNativeStopMatches(call){
   // Recheck identity immediately before the broker side effect.
   fresh,exists:=s.Sessions.Metadata(call.PatchSessionID)
   if !exists||!agentSharedPatchMetadataMatches(fresh,b,s.Workspace,call.PatchSessionID)||!s.agentNativeStopMatches(call){return}
   if err:=s.Sessions.Stop(call.PatchSessionID);err!=nil{
    s.recordAgentDebugEvent(owner,conversation,call.CallID,"tool","tool.revocation_stop_unconfirmed","NATIVE_STOP_UNCONFIRMED","Native Stop request failed; inspect exact native History.")
   }else{
    s.recordAgentDebugEvent(owner,conversation,call.CallID,"tool","tool.revocation_stop_requested","SHARED_AGENT_ACCESS_REVOKED","Stop requested for exact native item; final outcome requires native evidence.")
   }
   return
  }
  select{case <-ctx.Done():return;case <-ticker.C:}
 }
}
