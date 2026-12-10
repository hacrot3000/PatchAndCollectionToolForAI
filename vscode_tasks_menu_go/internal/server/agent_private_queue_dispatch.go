package server

import (
 "encoding/json"
 "errors"
 "net/http"
 "net/http/httptest"
 "os"
 "path/filepath"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
 "bletonfc/vscode_tasks_menu/internal/session"
)

// Only the live approval handler invokes this method, after its QUEUED
// record has been saved under the conversation turn lease. No startup,
// reconciliation, download or retry endpoint calls it. A new approval
// must generate a new opaque package identity.
func(s *Server) agentPrepareNativeQueue(r *http.Request,store *agentchat.Store,x agentchat.Session,callID string,receipt *patchUploadResult,own *agentOwnUCEArtifact)error{
 if receipt==nil{return errors.New("missing package receipt")}
 if !s.Config.SharedServerEnabled||!agentPrivatePackageStagedName(receipt.Name){return s.agentVerifyQueuedPackage(*receipt)}
 if store==nil||x.Owner!=aiPlanOwner(r)||x.Workspace!=s.agentOwnerWorkspace(){return errors.New("private staging owner mismatch")}
 ctx:=r.Context()
 if e:=s.agentNativeQueueAdmission(ctx,x.Owner);e!=nil{return e}
 fresh,e:=store.Get(x.ID,x.Owner)
 if e!=nil||fresh.Revision!=x.Revision||fresh.Workspace!=x.Workspace||fresh.ProjectID!=x.ProjectID{return errors.New("private staged receipt revision changed")}
 project,e:=patchtool.ReadProjectIdentity(s.Workspace)
 if e!=nil||project.ID!=fresh.ProjectID{return errors.New("private staged project mismatch")}
 var call *agentchat.ToolCallRecord
 for n:=range fresh.ToolCalls{
  if fresh.ToolCalls[n].CallID==callID{
   if call!=nil{return errors.New("ambiguous private staged receipt")}
   call=&fresh.ToolCalls[n]
  }
 }
 if call==nil||call.Status!="queued"||call.PatchSessionID!=""||call.RunID!=""||call.PromptID!=""||call.SelectedIndex!=0||
 call.QueuePath!=receipt.QueuePath||filepath.Base(call.QueuePath)!=receipt.Name||
 call.PackageSHA256!=receipt.SHA256||call.PackageSize!=receipt.Size{return errors.New("private staged receipt mismatch")}
 if e=s.agentVerifyApprovalAfterOwnQueue(ctx,call,receipt.QueuePath,own);e!=nil{return e}
 origin:=agentPrivateQueueOrigin{x.Owner,x.ID}
 data,name,e:=s.readAgentPrivatePackage(origin,*call)
 if e!=nil||name!=receipt.Name{return errors.New("private staged bytes unavailable")}
 // Preserve existing shared mutation serialization and old-worker guard
 // at the actual workspace publication boundary, not merely at staging.
 rec:=httptest.NewRecorder()
 lease,ok:=s.acquireSharedMutation(rec,r,"patch.upload",receipt.QueuePath)
 if !ok{return errors.New("private native queue mutation unavailable")}
 defer s.releaseSharedMutation(lease)
 if e=s.agentNativeQueueAdmission(ctx,x.Owner);e!=nil{return e}
 if !s.agentPrivateQueuePublicationReady(){return errors.New("old native worker may observe private queue")}
 if e=s.agentVerifyApprovalAfterOwnQueue(ctx,call,receipt.QueuePath,own);e!=nil{return e}
 // Unsupported broker/runtime is not an ambiguous publication. Reject
 // before consuming the one-shot dispatch marker.
 if agentPrivatePackageRuntimeName(name){
  if e=s.requirePrivateNativeRuntimeAdmission();e!=nil{return e}
 }
 vault,e:=s.agentPrivatePackagePath(origin,name,false);if e!=nil{return e}
 // Claim BEFORE publishing any runnable copy. Even an ambiguous I/O
 // failure consumes the one-shot claim: never republish from the vault.
 claim:=vault+".dispatch"
 marker,e:=json.Marshal(struct{
  Version int
  CallID,PackageSHA256 string
  Revision uint64
  At time.Time
 }{1,callID,receipt.SHA256,fresh.Revision,time.Now().UTC()})
 if e!=nil{return e}
 file,e:=os.OpenFile(claim,os.O_WRONLY|os.O_CREATE|os.O_EXCL,0600)
 if e!=nil{return errors.New("private staged dispatch already claimed or unavailable")}
 if _,e=file.Write(marker);e!=nil{file.Close();return e}
 if e=file.Sync();e!=nil{file.Close();return e}
 if e=file.Close();e!=nil{return e}
 parent,e:=os.Open(filepath.Dir(claim));if e!=nil{return e}
 e=parent.Sync();parent.Close();if e!=nil{return e}
 if e=s.agentNativeQueueAdmission(ctx,x.Owner);e!=nil{return e}
 var dir string
 if agentPrivatePackageRuntimeName(name){
  b,ok:=ctx.Value(agentBrowserSessionContextKey{}).(agentBrowserSessionBinding)
  if !ok||x.Owner!="user:"+string(b.userID){return errors.New("private runtime principal mismatch")}
  if e=s.requirePrivateNativeRuntimeAdmission();e!=nil{return e}
  dir,e=session.PrivateNativeRuntimeDir(s.Workspace,string(b.projectID),string(b.userID),name,true)
  if e!=nil{return e}
  receipt.runtimeProject=string(b.projectID)
  receipt.runtimeOwner=string(b.userID)
  if e=s.preparePrivateSuccessorBinding(fresh,*call,data,dir,string(b.projectID),string(b.userID));e!=nil{return e}
 }else{dir,e=s.patchUploadDir();if e!=nil{return e}}
 tmp,e:=os.CreateTemp(dir,".taskdeck-private-dispatch-");if e!=nil{return e}
 defer os.Remove(tmp.Name())
 if _,e=tmp.Write(data);e!=nil{tmp.Close();return e}
 if e=tmp.Sync();e!=nil{tmp.Close();return e}
 if e=tmp.Close();e!=nil{return e}
 if e=s.agentNativeQueueAdmission(ctx,x.Owner);e!=nil{return e}
 if e=os.Link(tmp.Name(),filepath.Join(dir,name));e!=nil{return e}
 parent,e=os.Open(dir);if e!=nil{return e}
 e=parent.Sync();parent.Close();if e!=nil{return e}
 if e=s.agentVerifyQueuedPackage(*receipt);e!=nil{return e}
 s.auditSharedSuccess(r,"patch.upload","patch_package",receipt.QueuePath,map[string]any{"input_mode":"private_dispatch","size":receipt.Size})
 return nil
}
