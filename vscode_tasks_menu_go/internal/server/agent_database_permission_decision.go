package server

import (
 "encoding/json"
 "io"
 "net/http"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentdb"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

// Dedicated native permission decision. A generic taskdeck_ask_user answer,
// assistant prose, old feedback or arbitrary HTTP caller cannot grant rights.
func(s *Server) agentDatabasePermissionDecisionAPI(w http.ResponseWriter,r *http.Request,id,callID string){
 if r.Method!=http.MethodPost{http.Error(w,"method not allowed",405);return}
 owner:=aiPlanOwner(r)
 if !agentdb.ToolsEnabled||owner!="local"||s.Config.SharedServerEnabled{
  http.Error(w,"Agent database permission tool unavailable",403);return
 }
 var req struct{
  Action string `json:"action"`
  ExpectedRevision uint64 `json:"expected_revision"`
  ArgumentsSHA256 string `json:"arguments_sha256"`
  Challenge string `json:"challenge,omitempty"`
  Selected []agentdb.Choice `json:"selected,omitempty"`
  ConfirmExternal bool `json:"confirm_external,omitempty"`
  OwnerReason string `json:"owner_reason,omitempty"`
 }
 d:=json.NewDecoder(http.MaxBytesReader(w,r.Body,32<<10));d.DisallowUnknownFields()
 if d.Decode(&req)!=nil{http.Error(w,"invalid database permission decision",400);return}
 var extra interface{};if d.Decode(&extra)!=io.EOF{http.Error(w,"exactly one decision required",400);return}
 if req.Action!="prepare"&&req.Action!="decide"{http.Error(w,"invalid decision action",400);return}
 if req.Action=="prepare"&&(req.Challenge!=""||len(req.Selected)!=0||req.OwnerReason!=""){http.Error(w,"prepare cannot grant",400);return}
 if req.Action=="decide"&&!req.ConfirmExternal{http.Error(w,"explicit owner and provider consent required",403);return}
 release,ok:=lockAgentTurn(s.agentOwnerWorkspace(),owner,id);if !ok{http.Error(w,"conversation busy",409);return};defer release()
 store,err:=s.agentChatStore();if err!=nil{http.Error(w,"conversation unavailable",500);return}
 x,err:=store.Get(id,owner)
 if err!=nil||x.Archived||x.Workspace!=s.agentOwnerWorkspace()||x.Status!="waiting_tool"||
  x.ProviderRun==nil||x.ProviderRun.Phase!="completed"||x.Revision!=req.ExpectedRevision||
  !agentFeedbackCallIsCurrent(x,callID){http.Error(w,"database permission request is no longer current; refresh",409);return}
 if !s.agentDatabaseToolsAvailable(x){http.Error(w,"database permission continuation not enabled for this session",403);return}
 identity,err:=patchtool.ReadProjectIdentity(s.Workspace)
 if err!=nil||identity.ID!=x.ProjectID{http.Error(w,"project identity drift",409);return}
 idx:=-1
 for i,c:=range x.ToolCalls{if c.CallID==callID{idx=i;break}}
 if idx<0||x.ToolCalls[idx].Status!="pending"||x.ToolCalls[idx].ArgumentsSHA256!=req.ArgumentsSHA256||
  !agentchat.ValidDatabasePermissionRecord(x.ToolCalls[idx],x.History){
  http.Error(w,"database permission call binding changed",409);return
 }
 source:=x.History[len(x.History)-1]
 if source.Type!="function_call"||source.CallID!=callID{http.Error(w,"permission request source missing",409);return}
 permission,err:=agentdb.ParsePermission(source.Arguments)
 if err!=nil{http.Error(w,"invalid saved permission request",409);return}
 scope:=agentDBScope(x)
 w.Header().Set("Cache-Control","no-store")
 if req.Action=="prepare"{
  agentDatabaseProfileMu.RLock()
  resolved,err:=s.agentDBResolve(x,permission.ProfileID,permission.Database)
  if err!=nil{agentDatabaseProfileMu.RUnlock();http.Error(w,err.Error(),403);return}
  pending,err:=agentDatabaseGrants.BeginResolvedAtRevision(scope,resolved.Target,callID,permission,x.Revision,resolved.Profile.Name)
  // The canonical current request and revision were validated under the turn
  // lease. Retire any obsolete pending challenge before issuing a new one.
  if err==agentdb.ErrStale {
   if old,ok:=agentDatabaseGrants.Pending(scope);ok {
    agentDatabaseGrants.Cancel(scope,old.ID,old.CallID)
    pending,err=agentDatabaseGrants.BeginResolvedAtRevision(scope,resolved.Target,callID,permission,x.Revision,resolved.Profile.Name)
   }
  }
  resolved.clear()
  agentDatabaseProfileMu.RUnlock()
  if err!=nil{http.Error(w,err.Error(),409);return}
  writeJSON(w,200,map[string]interface{}{"challenge":pending.ID,"profile_name":resolved.Profile.Name,"review_revision":x.Revision,"request":pending.Request})
  return
 }
 result,err:=agentchat.EncodeDatabasePermissionResult(permission,req.Selected,req.OwnerReason)
 if err!=nil{http.Error(w,"invalid grant selection or owner reason (max 1500 UTF-8 bytes; bounded receipt)",400);return}
 commit:=func(_ []agentdb.Grant)error{
  candidate:=x
  candidate.ToolCalls=append([]agentchat.ToolCallRecord(nil),x.ToolCalls...)
  candidate.ToolCalls[idx].Status="done"
  candidate.ToolCalls[idx].Result=result
  candidate.AppendEvent("database_permission_decided","waiting_tool",callID,"owner selection recorded; authority is process-local")
  saved,err:=store.Save(candidate,x.Revision)
  if err==nil{x=saved}
  return err
 }
 if len(req.Selected)==0{
  // Denial cannot grant authority. Allow it even when the profile vanished
  // or the daemon restarted while the question was pending.
  if err=commit(nil);err==nil{
   if p,ok:=agentDatabaseGrants.Pending(scope);ok&&p.CallID==callID{agentDatabaseGrants.Cancel(scope,p.ID,callID)}
  }
 }else{
  agentDatabaseProfileMu.RLock()
  resolved,resolveErr:=s.agentDBResolve(x,permission.ProfileID,permission.Database)
  if resolveErr!=nil{agentDatabaseProfileMu.RUnlock();http.Error(w,resolveErr.Error(),403);return}
  _,err=agentDatabaseGrants.DecideAtRevision(scope,resolved.Target,req.Challenge,callID,req.Selected,x.Revision,commit)
  resolved.clear()
  agentDatabaseProfileMu.RUnlock()
 }
 if err!=nil{http.Error(w,"permission decision not committed; refresh and review again",409);return}
 idx=-1
 for i,c:=range x.ToolCalls{if c.CallID==callID{idx=i;break}}
 if idx<0{http.Error(w,"permission decision saved; no result delivered",409);return}
 res,err:=s.agentDeliverToolResult(s.agentServerContext(),store,x,idx,true)
 if err!=nil{writeAgentContinueError(w,err);return}
 writeJSON(w,200,map[string]interface{}{"session_id":id,"revision":res.Session.Revision,"status":res.Session.Status,"answer":res.Result.Text,"tool_calls":res.Result.Calls})
}
