package server

import (
 "encoding/json"
 "io"
 "net/http"
 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
 "bletonfc/vscode_tasks_menu/internal/identity"
)

// Only an explicit local owner decision can enable the requested settings.
func(s *Server) agentAutomationPermissionDecisionAPI(w http.ResponseWriter,r *http.Request,id,callID string){
 if r.Method!=http.MethodPost{http.Error(w,"method not allowed",405);return}
 owner:=aiPlanOwner(r)
 if owner!="local"||s.Config.SharedServerEnabled{http.Error(w,"automation permission requires local owner",403);return}
 var req struct{
  ExpectedRevision uint64 `json:"expected_revision"`
  AutomationRevision uint64 `json:"automation_revision"`
  ArgumentsSHA256 string `json:"arguments_sha256"`
  Selected []string `json:"selected"`
  OwnerReason string `json:"owner_reason"`
  ConfirmExternal bool `json:"confirm_external"`
  ConfirmExecution bool `json:"confirm_execution"`
 }
 d:=json.NewDecoder(http.MaxBytesReader(w,r.Body,8192));d.DisallowUnknownFields()
 if d.Decode(&req)!=nil{http.Error(w,"invalid automation decision",400);return}
 var extra any;if d.Decode(&extra)!=io.EOF{http.Error(w,"exactly one decision required",400);return}
 if !req.ConfirmExternal||len(req.Selected)>0&&!req.ConfirmExecution{http.Error(w,"explicit owner authorization and provider sharing consent required",403);return}
 for _,p:=range req.Selected{if p=="patch"&&!s.requireSharedActionPermission(w,r,identity.PermissionPatchRun,"agent.auto_patch_setting",id){return}}
 release,ok:=lockAgentTurn(s.agentOwnerWorkspace(),owner,id);if !ok{http.Error(w,"conversation busy",409);return};defer release()
 store,err:=s.agentChatStore();if err!=nil{http.Error(w,"session storage unavailable",500);return}
 x,err:=store.Get(id,owner)
 if err!=nil||!agentFeedbackCallIsCurrent(x,callID){http.Error(w,"permission request is no longer current",409);return}
 project,err:=patchtool.ReadProjectIdentity(s.Workspace)
 if err!=nil||project.ID!=x.ProjectID{http.Error(w,"project identity drift",409);return}
 x,err=store.CommitAutomationPermission(id,owner,s.agentOwnerWorkspace(),project.ID,callID,req.ArgumentsSHA256,req.ExpectedRevision,req.AutomationRevision,req.Selected,req.OwnerReason)
 if err!=nil{http.Error(w,"decision not committed: invalid selection or stale request; refresh conversation",409);return}
 idx:=-1;for i,c:=range x.ToolCalls{if c.CallID==callID{idx=i;break}}
 if idx<0{http.Error(w,"decision saved; no result delivered",409);return}
 res,err:=s.agentDeliverToolResult(s.agentServerContext(),store,x,idx,true)
 if err!=nil{writeAgentContinueError(w,err);return}
 w.Header().Set("Cache-Control","no-store")
 writeJSON(w,200,map[string]any{"session_id":id,"revision":res.Session.Revision,"status":res.Session.Status,"answer":res.Result.Text,"tool_calls":res.Result.Calls})
}
