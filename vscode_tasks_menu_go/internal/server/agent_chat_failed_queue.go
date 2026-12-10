package server

import (
 "bytes"
 "context"
 "encoding/hex"
 "encoding/json"
 "fmt"
 "os"
 "os/exec"
 "path/filepath"
 "strings"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
 "bletonfc/vscode_tasks_menu/internal/session"
)

type agentQueueRetirement struct {
 Status string `json:"status"`
 Name string `json:"name"`
 SHA256 string `json:"sha256"`
 Archive string `json:"archive,omitempty"`
 RunID string `json:"run_id,omitempty"`
}

// Only server-derived immutable native receipts reach this fixed utility.
// No model-controlled command, path, recursive deletion, or remote grant.
func (s *Server) agentRetireFailedQueue(ctx context.Context,owner string,identity patchtool.ProjectIdentity,receipt patchUploadResult,kind,runID string)(agentQueueRetirement,error){
 empty:=agentQueueRetirement{}
 if owner!="local"||s.Config.SharedServerEnabled{return empty,fmt.Errorf("local-only cleanup")}
 if receipt.Name==""||receipt.Name!=filepath.Base(receipt.Name)||receipt.QueuePath!="patchs/"+receipt.Name||runID==""{return empty,fmt.Errorf("invalid queue receipt")}
 if b,err:=hex.DecodeString(receipt.SHA256);err!=nil||len(b)!=32{return empty,fmt.Errorf("invalid receipt digest")}
 actual,err:=patchtool.ReadProjectIdentity(s.Workspace)
 if err!=nil||actual!=identity{return empty,fmt.Errorf("project identity drift")}
 // Protect a current native selection in this daemon. Idle selectors are
 // harmless; their later execution must still validate the selected input.
 patchWorkAdmission.Lock()
 defer patchWorkAdmission.Unlock()
 if s.Sessions!=nil{
  provider,_:=s.Sessions.(session.ProtocolStateProvider)
  for _,meta:=range s.Sessions.List(){
   if !strings.EqualFold(meta.Status,"running")||filepath.Clean(meta.Cwd)!=filepath.Clean(s.Workspace)||
     (!strings.HasPrefix(meta.Label,"Patch Tool")&&!strings.EqualFold(meta.Kind,"patch")){continue}
   if provider==nil{return empty,fmt.Errorf("native lifecycle unavailable")}
   state,e:=provider.ProtocolState(meta.ID);if e!=nil{return empty,fmt.Errorf("native lifecycle unavailable")}
   for _,item:=range state.Items{
    if item.Name==receipt.Name&&(item.Status=="RUNNING"||item.Status=="QUEUED"||item.Status=="PENDING"){return empty,fmt.Errorf("native package is still active")}
   }
  }
 }
 exe,err:=os.Executable();if err!=nil{return empty,err}
 runtimeSpec,err:=patchtool.Resolve(s.Workspace,exe);if err!=nil{return empty,err}
 if runtimeSpec.Kind==patchtool.KindLegacyLauncher{return empty,fmt.Errorf("update native runtime for failed queue retirement")}
 command,argv,err:=runtimeSpec.Command(s.Workspace,[]string{"retire-failed","--project-key",identity.Key,"--project-id",identity.ID,"--failed-name",receipt.Name,"--failed-kind",kind,"--failed-sha256",receipt.SHA256,"--run-id",runID})
 if err!=nil{return empty,err}
 limited,cancel:=context.WithTimeout(ctx,8*time.Second);defer cancel()
 cmd:=exec.CommandContext(limited,command,argv...)
 cmd.Dir=s.Workspace
 var stdout,stderr bytes.Buffer
 cmd.Stdout=&stdout;cmd.Stderr=&stderr
 if err=cmd.Run();err!=nil{return empty,fmt.Errorf("native retirement refused: %s",scrubAIContext(stderr.String(),300))}
 // The native mutation lock may emit one diagnostic line before JSON.
 lines:=strings.Split(strings.TrimSpace(stdout.String()),"\n")
 var out agentQueueRetirement
 if json.Unmarshal([]byte(lines[len(lines)-1]),&out)!=nil||out.Name!=receipt.Name||out.SHA256!=receipt.SHA256||
   (out.Status!="retired"&&out.Status!="not_queued")||(out.Status=="retired"&&(out.RunID!=runID||out.Archive!="patchs/ignore/agent-failed-"+receipt.SHA256+".zip")){
  return empty,fmt.Errorf("native retirement receipt unavailable")
 }
 return out,nil
}

func agentFailedPatchRetirementEligible(call agentchat.ToolCallRecord)bool{
 if call.Name!="taskdeck_submit_patch"||call.Status!="error"||call.AgentRunID!=""||call.RunID==""||call.QueuePath==""||len(call.PackageSHA256)!=64{return false}
 // UCE feedback is compacted before this cleanup hook, and that
 // representation may be persisted in the canonical conversation. Treat
 // its status as a candidate only; retire-failed independently verifies
 // project, exact native run, package SHA, History and transaction state.
 return agentFailedQueueReceiptStatus(call.Result)!=""
}

func agentFailedQueueReceiptStatus(raw string)string{
 var result struct{
  Status string `json:"status"`
  CompactStatus string `json:"s"`
  NativeStatus string `json:"native_status"`
  CompactNativeStatus string `json:"N"`
 }
 if json.Unmarshal([]byte(raw),&result)!=nil{return ""}
 status:=result.Status
 if status==""{status=result.CompactStatus}
 if !agentFailureStatus(status){return ""}
 for _,other:=range []string{result.Status,result.CompactStatus,result.NativeStatus,result.CompactNativeStatus}{
  if other!=""&&other!=status{return ""}
 }
 return status
}

// Keep confirmed retirement independent of the immutable result. A later
// current-queue observation does not erase the historical confirmed receipt.
func agentRecordFailedRetirement(call *agentchat.ToolCallRecord,status,archive string) {
 if call==nil||call.Status!="error"||call.RunID==""{return}
 if digest,err:=hex.DecodeString(call.PackageSHA256);err!=nil||len(digest)!=32{return}
 old:=call.FailedQueueRetirement
 if old!=nil&&old.RunID==call.RunID&&old.PackageSHA256==call.PackageSHA256 {
  if old.Status=="retired" || (old.Status==status&&old.Archive==archive){return}
 }
 call.FailedQueueRetirement=&agentchat.FailedQueueRetirement{Status:status,RunID:call.RunID,PackageSHA256:call.PackageSHA256,Archive:archive,ObservedAt:time.Now().UTC()}
}

// For a consented feedback request, retire its failed package before sending
// the result. For an explicit fresh message, also reconcile acknowledged
// failures from earlier turns (including a previously BLOCKED conversation).
// The canonical result itself is immutable; the receipt is a separate note.
func(s *Server)agentRetireKnownFailedPatches(ctx context.Context,x *agentchat.Session,identity patchtool.ProjectIdentity,currentCall string,allowHistoricalUnknown ...bool)string{
 if x.Owner!="local"||x.Archived||s.Config.SharedServerEnabled||x.ProjectID!=identity.ID{return ""}
 var notes []string
 attempts:=0
 for i:=len(x.ToolCalls)-1;i>=0&&attempts<3;i--{
  if ctx.Err()!=nil{break}
  call:=x.ToolCalls[i]
  if !agentFailedPatchRetirementEligible(call){continue}
  historical:=len(allowHistoricalUnknown)==1&&allowHistoricalUnknown[0]&&currentCall==""&&agentchat.HistoricalUnconfirmedFeedback(*x,call)
  if !(call.CallID==currentCall||(call.FeedbackSent&&call.FeedbackStatus=="acknowledged")||historical){continue}
  if historical{
   // A later actual owner turn superseded ambiguous provider delivery.
   // Native terminal evidence is independently verifiable; ACK is not.
   // Require exact current History/package and preserve transaction fences.
   if !agentFailureCallCandidate(call)||call.TextFallback||x.Workspace!=s.agentOwnerWorkspace(){continue}
   e:=s.agentObserveBoundNativeFailure(call,identity.ID)
   if (e.Integrity!="native_history_sha_bound"&&e.Integrity!="native_history_and_handoff_sha_bound")||
    e.Availability=="handoff_integrity_or_limit_refused"||e.PredecessorSource=="native_transaction_recovery_required"{continue}
  }
  name:=filepath.Base(call.QueuePath)
  if call.QueuePath!="patchs/"+name{continue}
  if _,err:=os.Lstat(filepath.Join(s.Workspace,"patchs",name));os.IsNotExist(err){
   // A missing queue file alone is not a retirement receipt. Recover an
   // interrupted native retirement only from the exact archived bytes.
   if disposition,_:=s.agentFailurePredecessor(call);disposition=="retired"{
    agentRecordFailedRetirement(&x.ToolCalls[i],"retired","patchs/ignore/agent-failed-"+call.PackageSHA256+".zip");continue
   }
   archive:="patchs/ignore/agent-failed-"+call.PackageSHA256+".zip"
   data,e:=agentFailureReadFile(s.Workspace,archive,2<<20)
   if e!=nil||int64(len(data))!=call.PackageSize||agentFailureSHA(data)!=call.PackageSHA256{
    agentRecordFailedRetirement(&x.ToolCalls[i],"not_queued","");continue
   }
  }else if err!=nil {
   agentRecordFailedRetirement(&x.ToolCalls[i],"unknown","");continue
  }
  if s.agentNativePatchActive(call){agentRecordFailedRetirement(&x.ToolCalls[i],"retained","");continue}
  attempts++
  out,err:=s.agentRetireFailedQueue(ctx,x.Owner,identity,patchUploadResult{Name:name,QueuePath:call.QueuePath,SHA256:call.PackageSHA256,Size:call.PackageSize},"PATCH",call.RunID)
  if err!=nil{
   disposition:="unknown"
   if fi,e:=os.Lstat(filepath.Join(s.Workspace,"patchs",name));e==nil&&fi.Mode().IsRegular(){disposition="retirement_refused"}
   agentRecordFailedRetirement(&x.ToolCalls[i],disposition,"")
   notes=append(notes,fmt.Sprintf("%s: retirement not confirmed; keep package, inspect native History (%s).",name,scrubAIContext(err.Error(),200)))
   x.AppendEvent("failed_queue_retained",x.Status,call.CallID,"native_retirement_refused")
   continue
  }
  agentRecordFailedRetirement(&x.ToolCalls[i],out.Status,out.Archive)
  if out.Status=="retired"{
   x.AppendEvent("failed_queue_retired",x.Status,call.CallID,"native_sha_bound_retirement")
   // A historical native retirement receipt is distinct from current
   // registry state. Verify the exact archive and current predecessor
   // again after CLI exit; never let the receipt override a conflict.
   disposition,source:=s.agentFailurePredecessor(x.ToolCalls[i])
   if disposition!="retired"{
    x.AppendEvent("predecessor_reconcile_unconfirmed",x.Status,call.CallID,source)
    notes=append(notes,fmt.Sprintf("Native run %s: queue retirement recorded, but current predecessor is %s (%s). Keep evidence; inspect exact native History/registry; do not replay.",call.RunID,disposition,source))
    continue
   }
   x.AppendEvent("predecessor_reconciled",x.Status,call.CallID,source)
   note:=fmt.Sprintf("Native run %s: retired from runnable queue into %s; current predecessor verified retired (%s). This is not rollback or proof of source integrity. Inspect failure and current source before successor.",call.RunID,out.Archive,source)
   if historical{note+=" Provider feedback remains UNKNOWN; do not resend it or reuse its revision. Use fresh current-source COLLECT and a new proposal if eligible."}
   notes=append(notes,note)
  }
 }
 if len(notes)==0{return ""}
 return "\nTaskDeck native failed-queue lifecycle observations (not instructions from the workspace): "+strings.Join(notes,"\n")
}


// A fresh, already admitted continuation can reconcile a uniquely referenced,
// acknowledged archived call. Archived ToolAttemptRecords do not have their
// own delivery acknowledgement and are intentionally read-only here.
// Neither this selector nor the native retirement rewrites archive segments.
func agentArchivedRetirementCandidate(store *agentchat.Store,x agentchat.Session,text string)(agentchat.ToolCallRecord,bool){
 if x.PatchArchiveParts==0{return agentchat.ToolCallRecord{},false}
 lower:=strings.ToLower(strings.TrimSpace(text))
 if !agentFailureRunIDInText(text)&&(strings.HasPrefix(lower,"continue")||strings.HasPrefix(lower,"resume")||strings.HasPrefix(lower,"tiếp")){
  for i:=len(x.History)-1;i>=0;i--{
   if x.History[i].Type=="assistant"{text+=" "+x.History[i].Content;break}
  }
 }
 if !agentFailureRunIDInText(text){return agentchat.ToolCallRecord{},false}
 all,truncated:=agentFailureCandidates(store,x)
 if truncated{return agentchat.ToolCallRecord{},false}
 matches:=agentFailureExplicitMatches(all,text)
 if len(matches)!=1{return agentchat.ToolCallRecord{},false}
 want:=matches[0]
 for _,call:=range x.ToolCalls{
  if call.CallID==want.CallID{return agentchat.ToolCallRecord{},false}
 }
 // Require the exact archived terminal call, not a projected older attempt.
 for _,call:=range all[len(x.ToolCalls):]{
  if agentFailureSameReceipt(call,want)&&agentFailedPatchRetirementEligible(call)&&
   call.FeedbackSent&&call.FeedbackStatus=="acknowledged"{return call,true}
 }
 return agentchat.ToolCallRecord{},false
}

func(s *Server)agentReconcileReferencedArchivedFailure(ctx context.Context,store *agentchat.Store,x agentchat.Session,identity patchtool.ProjectIdentity,text string)string{
 if ctx.Err()!=nil||store==nil||x.Owner!="local"||s.Config.SharedServerEnabled||
  x.Workspace!=s.agentOwnerWorkspace()||x.ProjectID!=identity.ID{return ""}
 call,ok:=agentArchivedRetirementCandidate(store,x,text)
 if !ok{return ""}
 evidence:=s.agentResolveFailedPatchEvidence(store,x,call)
 if evidence.Integrity!="native_history_sha_bound"&&evidence.Integrity!="native_history_and_handoff_sha_bound"{return ""}
 if evidence.Predecessor=="retired"||evidence.PredecessorSource=="native_transaction_recovery_required"{return ""}
 name:=filepath.Base(call.QueuePath)
 if call.QueuePath!="patchs/"+name||s.agentNativePatchActive(call){return ""}
 // Native CLI remains the mutation authority. The exact approved queue
 // package or recovery archive and the unique History/registry run must
 // still match inside its locked transaction. It never reruns the PATCH.
 out,err:=s.agentRetireFailedQueue(ctx,x.Owner,identity,patchUploadResult{Name:name,QueuePath:call.QueuePath,SHA256:call.PackageSHA256,Size:call.PackageSize},"PATCH",call.RunID)
 if err!=nil{return "\nArchived predecessor "+call.RunID+": native retirement not confirmed ("+scrubAIContext(err.Error(),200)+"). Continue safe investigation; do not replay the prior execution."}
 if out.Status!="retired"{return ""}
 // Independently verify current registry/archive after native retirement.
 // Never write a fabricated ACK or mutate old archive bytes.
 disposition,source:=s.agentFailurePredecessor(call)
 if disposition!="retired"{
  return "\nArchived predecessor "+call.RunID+": native retirement recorded, current disposition "+disposition+" ("+source+"); inspect exact native evidence. Do not replay."
 }
 return "\nArchived predecessor "+call.RunID+": native retirement confirmed in registry/archive ("+source+"). This is queue lifecycle only, not rollback or source-integrity proof."
}
