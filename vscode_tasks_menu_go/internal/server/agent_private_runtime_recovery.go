package server

import (
 "net/http"
 "os"
 "path/filepath"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/identity"
 "bletonfc/vscode_tasks_menu/internal/session"
)

// The dispatch marker is an exclusion, never proof that execution started.
func(s *Server) agentPrivateRecoveryView(owner,id string,c agentchat.ToolCallRecord)map[string]any{
 out:=map[string]any{"state":"unknown","replay_allowed":false}
 name:=filepath.Base(c.QueuePath)
 if !agentDownloadablePatchReceipt(c)||!agentPrivatePackageStagedName(name){return out}
 vault,e:=s.agentPrivatePackagePath(agentPrivateQueueOrigin{owner,id},name,false);if e!=nil{return out}
 if _,_,e=s.readAgentPrivatePackage(agentPrivateQueueOrigin{owner,id},c);e==nil{out["vault_available"]=true}
 if st,e:=os.Lstat(vault+".dispatch");e==nil&&st.Mode().IsRegular()&&st.Mode().Perm()&0077==0{
  out["state"]="dispatch_claimed_outcome_unconfirmed"
 }else if os.IsNotExist(e)&&c.PatchSessionID==""&&c.RunID==""&&out["vault_available"]==true{
  out["state"]="staged_without_dispatch_claim"
 }
 if i,f,ok:=s.boundSharedAgentFinal(owner,id,c);ok{
  out["state"]="verified_"+f.Status
  if agentPrivatePackageRuntimeName(name)&&f.Status=="error"{
   out["state"]=session.PrivateNativeRetirementState(i.Workspace,string(i.ProjectID),string(i.UserID),name,i.SHA256,i.Size)
   out["verified_failure"]=true
  }
 }
 return out
}

func(s *Server) agentRetirePrivateRuntimeAPI(w http.ResponseWriter,r *http.Request,x agentchat.Session,c agentchat.ToolCallRecord){
 name:=filepath.Base(c.QueuePath)
 if x.Archived||c.Status!="error"||!agentPrivatePackageRuntimeName(name)||s.Sessions==nil{
  http.Error(w,"retirement requires a verified failed private runtime",409);return
 }
 i,f,ok:=s.boundSharedAgentFinal(x.Owner,x.ID,c)
 if !ok||f.Status!="error"||c.RunID!=f.RunID{http.Error(w,"private final evidence unavailable",409);return}
 b,ok:=r.Context().Value(agentBrowserSessionContextKey{}).(agentBrowserSessionBinding)
 if !ok||b.projectID!=i.ProjectID||b.userID!=i.UserID{http.Error(w,"private retirement denied",403);return}
 check:=func()bool{return s.agentLivePermissionAdmission(r.Context(),x.Owner,identity.PermissionSettingsRead,identity.PermissionPatchView,identity.PermissionPatchRun)==nil}
 if !check(){http.Error(w,"private retirement denied",403);return}
 state:=session.PrivateNativeRetirementState(i.Workspace,string(i.ProjectID),string(i.UserID),name,i.SHA256,i.Size)
 if state!="retired"{
  terminal:=func()bool{
   meta,exists:=s.Sessions.Metadata(i.NativeID)
   return exists&&s.sharedAgentPatchFinalMetadataMatches(meta,i)&&(meta.Status=="exited"||meta.Status=="stopped")
  }
  if !terminal(){http.Error(w,"native worker termination not confirmed; retain execution input",409);return}
  lease,ok:=s.acquireSharedMutation(w,r,"patch.upload",c.QueuePath)
  if !ok{return};defer s.releaseSharedMutation(lease)
  if !check()||!terminal(){http.Error(w,"private retirement authority or worker state changed",409);return}
  if _,_,e:=s.readAgentPrivatePackage(agentPrivateQueueOrigin{x.Owner,x.ID},c);e!=nil{http.Error(w,"immutable original package unavailable",409);return}
  if e:=session.RetirePrivateNativeRuntimePackage(i.Workspace,string(i.ProjectID),string(i.UserID),name,i.SHA256,i.Size);e!=nil{
   http.Error(w,"private input retirement unconfirmed; retain evidence and inspect",409);return
  }
  s.auditSharedSuccess(r,"agent.retire_private","patch_package",c.QueuePath,map[string]any{"run_id":f.RunID,"source_unchanged":true})
 }
 if !check(){http.Error(w,"private retirement access revoked",403);return}
 // No journal rewrite, provider send, source rollback, dependency release,
 // or removal of a digest/dispatch claim.
 w.Header().Set("Cache-Control","no-store")
 writeJSON(w,200,map[string]any{"recovery":"private_input_retired","old_run_id":f.RunID,"patch_reexecuted":false})
}
