package server

import (
 "context"
 "encoding/json"
 "path/filepath"
 "reflect"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentrun"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

// A run-owned failure must have its own exact native call and output in
// the immutable run input. Legacy calls, sibling runs and prior attempts
// never supply its execution or delivery identity.
func runBoundFailureCall(x agentchat.Session,spec agentchat.RunSpec,history []agentchat.HistoryItem,callID string)(agentchat.ToolCallRecord,bool){
 var empty agentchat.ToolCallRecord
 if spec.RunID==""||x.ID!=spec.ConversationID||callID==""{return empty,false}
 pair,err:=runPatchEvidencePair(history,spec,callID)
 if err!=nil{return empty,false}
 call,err:=canonicalRunToolCall(x.ToolCalls,callID,spec.RunID)
 if err!=nil||call.AgentRunID!=spec.RunID||!agentFailureTerminalCandidate(call)||call.TextFallback||
  call.ArgumentsSHA256!=agentPatchPayloadSHA256(pair[0].Arguments)||call.Result!=pair[1].Content{return empty,false}
 var receipt struct{Status string `json:"status"`;RunID string `json:"run_id"`}
 if json.Unmarshal([]byte(call.Result),&receipt)!=nil||!agentFailureStatus(receipt.Status)||receipt.RunID!=call.RunID{return empty,false}
 return call,true
}

// Called only for a fresh canonical payload, after immutable history
// verification. The derived notes are not written to the snapshot or
// conversation, and no mutation/retirement is performed by the builder.
func(o serverAgentRunPromptOptions) HistoryAdvisory(spec agentchat.RunSpec,history []agentchat.HistoryItem)[]agentchat.HistoryItem{
 s:=o.server
 if s==nil||o.owner!="local"||s.Config.SharedServerEnabled{return nil}
 inputs,err:=o.inputs(spec)
 if err!=nil||verifyAgentRunSnapshotBinding(spec,inputs.Snapshot)!=nil||!reflect.DeepEqual(inputs.Snapshot.History,history){return nil}
 store,err:=s.agentChatStore();if err!=nil{return nil}
 x,err:=store.Get(spec.ConversationID,o.owner)
 if err!=nil||x.ProjectID!=inputs.ProjectID||x.Workspace!=inputs.OwnerWorkspacePath{return nil}
 child:=s.agentExecutionServer(inputs.ExecutionWorkspacePath)
 if child==nil{return nil}
 var notes []agentchat.HistoryItem
 seen:=map[string]bool{}
 for i:=len(history)-1;i>=0&&len(notes)<3;i--{
  item:=history[i]
  if item.Type!="function_call_output"||item.OriginRunID!=spec.RunID||seen[item.CallID]{continue}
  seen[item.CallID]=true
  call,ok:=runBoundFailureCall(x,spec,history,item.CallID)
  if !ok||!call.FeedbackSent||(call.FeedbackStatus!="prepared"&&call.FeedbackStatus!="acknowledged"){continue}
  e:=child.agentObserveBoundNativeFailure(call,inputs.ProjectID)
  e.Lifecycle=agentFailureLifecycleFor(e)
  if note,ok:=agentFailureEvidenceNote(e);ok{notes=append(notes,note)}
 }
 // Oldest first, latest observation last, before the mandatory suffix.
 for i,j:=0,len(notes)-1;i<j;i,j=i+1,j-1{notes[i],notes[j]=notes[j],notes[i]}
 return notes
}

// Retirement is allowed only for an already final, exact run-owned receipt
// during existing native feedback reconciliation, never during prompt build.
// Failure to retire is diagnostic; the genuine failed test still reaches AI.
func(s *Server) reconcileRunFailedPredecessors(ctx context.Context,x *agentchat.Session,spec agentchat.RunSpec,inputs AgentRunInputs,history,results []agentchat.HistoryItem){
 if ctx.Err()!=nil||x.Owner!="local"||x.Archived||s.Config.SharedServerEnabled||
  x.ProjectID!=inputs.ProjectID||x.Workspace!=inputs.OwnerWorkspacePath||s.Workspace!=inputs.ExecutionWorkspacePath||
  !scopeIncludes(inputs.Binding.PermissionScope,"patch.propose")||
  !scopeIncludes(inputs.Binding.PermissionScope,"patch.execute.approval_required"){return}
 identity,err:=patchtool.ReadProjectIdentity(s.Workspace)
 if err!=nil||identity.ID!=inputs.ProjectID{return}
 attempts:=0
 for _,result:=range results{
  if ctx.Err()!=nil||attempts>=3{break}
  call,ok:=runBoundFailureCall(*x,spec,history,result.CallID)
  if !ok||call.FeedbackSent||call.FeedbackStatus!=""{continue}
  evidence:=s.agentObserveBoundNativeFailure(call,inputs.ProjectID)
  if evidence.Integrity!="native_history_sha_bound"&&evidence.Integrity!="native_history_and_handoff_sha_bound"{continue}
  if evidence.PredecessorSource=="native_transaction_recovery_required"{continue}
  name:=filepath.Base(call.QueuePath)
  if call.QueuePath!="patchs/"+name||s.agentNativePatchActive(call){continue}
  for i:=range x.ToolCalls{
   c:=&x.ToolCalls[i]
   if c.CallID!=call.CallID||c.AgentRunID!=spec.RunID{continue}
   if evidence.Predecessor=="retired"{
    agentRecordFailedRetirement(c,"retired","patchs/ignore/agent-failed-"+call.PackageSHA256+".zip")
    break
   }
   attempts++
   out,err:=s.agentRetireFailedQueue(ctx,x.Owner,identity,patchUploadResult{Name:name,QueuePath:call.QueuePath,SHA256:call.PackageSHA256,Size:call.PackageSize},"PATCH",call.RunID)
   if err!=nil{
    agentRecordFailedRetirement(c,"retirement_refused","")
    x.AppendEvent("failed_queue_retained",x.Status,c.CallID,"run_native_retirement_refused")
   }else{
    agentRecordFailedRetirement(c,out.Status,out.Archive)
    if out.Status=="retired"{x.AppendEvent("failed_queue_retired",x.Status,c.CallID,"run_native_sha_bound_retirement")}
   }
   break
  }
 }
}

// A status-only recovery is deliberately one fresh turn after the current
// failure feedback. Once a new user message is in the pinned suffix this
// predicate cannot rearm, even if the model repeats its old blocker.
// An actual owner decision or unrelated blocker must remain visible.
func runRetiredBlockerReceipt(x agentchat.Session,spec agentchat.RunSpec,history []agentchat.HistoryItem,text string)(agentchat.ToolCallRecord,bool){
 var empty agentchat.ToolCallRecord
 if len(history)==0{return empty,false}
 last:=history[len(history)-1]
 if last.Type!="function_call_output"{return empty,false}
 call,ok:=runBoundFailureCall(x,spec,history,last.CallID)
 if !ok||!call.FeedbackSent||call.FeedbackStatus!="acknowledged"{return empty,false}
 lower:=strings.ToLower(text)
 if !agentFailureReferenceSet(text)[call.RunID]||
  !(strings.Contains(lower,"predecessor")||strings.Contains(lower,"retirement")||strings.Contains(lower,"disposition")){return empty,false}
 return call,true
}

func(s *Server) runRetiredFailureRecheck(x agentchat.Session,run agentrun.Record,inputs AgentRunInputs,text string)bool{
 if s.Config.SharedServerEnabled||x.Owner!="local"||x.Archived||x.ProjectID!=inputs.ProjectID||
  x.Workspace!=inputs.OwnerWorkspacePath||verifyAgentRunSnapshotBinding(run.Spec,inputs.Snapshot)!=nil{return false}
 call,ok:=runRetiredBlockerReceipt(x,run.Spec,inputs.Snapshot.History,text)
 if !ok{return false}
 pair,err:=runPatchEvidencePair(run.History,run.Spec,call.CallID)
 pinned,pinnedErr:=runPatchEvidencePair(inputs.Snapshot.History,run.Spec,call.CallID)
 if err!=nil||pinnedErr!=nil||!reflect.DeepEqual(pair,pinned){return false}
 child:=s.agentExecutionServer(inputs.ExecutionWorkspacePath)
 if child==nil{return false}
 evidence:=child.agentObserveBoundNativeFailure(call,inputs.ProjectID)
 return evidence.Predecessor=="retired"&&
  (evidence.Integrity=="native_history_sha_bound"||evidence.Integrity=="native_history_and_handoff_sha_bound")
}
