package server

import (
 "context"
 "encoding/json"
 "path/filepath"
 "reflect"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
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
 digest:=runPatchPairArgumentSHA(pair[0])
 if err!=nil||digest==""||call.AgentRunID!=spec.RunID||!agentFailureTerminalCandidate(call)||call.TextFallback||
  call.ArgumentsSHA256!=digest||call.Result!=pair[1].Content{return empty,false}
 var receipt struct{Status string `json:"status"`;RunID string `json:"run_id"`}
 if json.Unmarshal([]byte(call.Result),&receipt)!=nil||!agentFailureStatus(receipt.Status)||receipt.RunID!=call.RunID{return empty,false}
 return call,true
}

// UCE sync historically stored the normalized approval shape in the
// conversation while the independently pinned run kept its original wire
// call. Accept only that deterministic projection and the byte-exact output.
// The ledger digest and native receipt are checked separately below.
func runArchivedPatchPairMatches(archived,pinned []agentchat.HistoryItem)bool{
 if len(archived)!=2||len(pinned)!=2{return false}
 if reflect.DeepEqual(archived,pinned){return true}
 raw:=pinned[0]
 if raw.Name!=uce.ToolName||!reflect.DeepEqual(archived[1],pinned[1]){return false}
 normalized,_,isUCE,err:=normalizeAgentCall(agentchat.FunctionCall{CallID:raw.CallID,Name:raw.Name,Arguments:raw.Arguments},true)
 if err!=nil||!isUCE||normalized.Name!="taskdeck_submit_patch"{return false}
 expected:=agentchat.HistoryItem{Type:raw.Type,CallID:normalized.CallID,Name:normalized.Name,Arguments:normalized.Arguments,
  OriginRunID:raw.OriginRunID,ProviderID:raw.ProviderID,ModelID:raw.ModelID,ParentTurnID:raw.ParentTurnID}
 return reflect.DeepEqual(archived[0],expected)
}

// Archived entries are observations only. Match the complete archived
// call/output pair to the independently pinned run input. Do not import
// archived records into the canonical active ledger or grant retirement.
func runArchivedFailureMatch(x agentchat.Session,spec agentchat.RunSpec,history []agentchat.HistoryItem,callID string,entries []agentchat.PatchArchiveEntry)(agentchat.ToolCallRecord,bool){
 var empty agentchat.ToolCallRecord
 for _,call:=range x.ToolCalls{
  if call.CallID==callID{return empty,false}
 }
 pinned,err:=runPatchEvidencePair(history,spec,callID)
 if err!=nil{return empty,false}
 var candidate agentchat.ToolCallRecord
 found:=false
 for _,entry:=range entries{
  if entry.Call.CallID!=callID{continue}
  if found||entry.Call.AgentRunID!=spec.RunID{return empty,false}
  found=true
  pair,err:=runPatchEvidencePair(entry.History,spec,callID)
  if err!=nil||!runArchivedPatchPairMatches(pair,pinned){return empty,false}
  if !entry.Call.FeedbackSent||entry.Call.FeedbackStatus!="acknowledged"{return empty,false}
  view:=x
  view.ToolCalls=[]agentchat.ToolCallRecord{entry.Call}
  call,ok:=runBoundFailureCall(view,spec,history,callID)
  if !ok{return empty,false}
  candidate=call
 }
 return candidate,found
}

func runArchivedFailureAdvisory(store *agentchat.Store,x agentchat.Session,spec agentchat.RunSpec,history []agentchat.HistoryItem,callID string)(agentchat.ToolCallRecord,bool){
 var empty agentchat.ToolCallRecord
 if store==nil||x.Archived||x.Owner!="local"||x.PatchArchiveParts==0||x.PatchArchiveParts>agentFailureArchivePartsLimit{return empty,false}
 // Complete bounded scan is required for uniqueness; a missing or
 // corrupt segment never becomes an inferred receipt.
 var entries []agentchat.PatchArchiveEntry
 for part:=x.PatchArchiveParts;part>0;part--{
  archived,err:=store.ArchivedPatchHistory(x.ID,x.Owner,part)
  if err!=nil{return empty,false}
  for _,entry:=range archived{
   if entry.Call.CallID==callID{entries=append(entries,entry)}
  }
  if len(entries)>1{return empty,false}
 }
 return runArchivedFailureMatch(x,spec,history,callID,entries)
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
  if !ok{call,ok=runArchivedFailureAdvisory(store,x,spec,history,item.CallID)}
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

// A successful, native Collection result can carry an exact failed PATCH
// into the next provider turn. A denial, partial read, or model narration
// cannot establish this bridge. Provider completion acknowledges the
// pinned input; Collection does not create a second PATCH ledger ACK.
func runVerifiedCollectionBridge(history []agentchat.HistoryItem, spec agentchat.RunSpec) (int, bool) {
 if len(history)<2{return 0,false}
 last:=history[len(history)-1]
 if last.Type!="function_call_output"||last.CallID==""{return 0,false}
 pair,err:=runCollectionEvidencePair(history,spec,last.CallID)
 if err!=nil{return 0,false}
 var receipt struct{
  Status string `json:"status"`
  NativeStatus string `json:"native_status"`
  NativeSessionID string `json:"native_session_id"`
  RunID string `json:"run_id"`
  Verified bool `json:"evidence_verified"`
  RC *int `json:"rc"`
 }
 if json.Unmarshal([]byte(pair[1].Content),&receipt)!=nil||
  receipt.Status!="PASS"||receipt.NativeStatus!="PASS"||!receipt.Verified||
  receipt.NativeSessionID==""||receipt.RunID==""||receipt.RC==nil||*receipt.RC!=0{return 0,false}
 // The final read must be one adjacent call/output, with no intervening
 // user turn, parallel tool, or ambiguous result.
 if !reflect.DeepEqual(history[len(history)-2],pair[0])||!reflect.DeepEqual(last,pair[1]){return 0,false}
 return len(history)-2,true
}

// A status-only recovery is one fresh turn after exact acknowledged
// PATCH feedback, optionally followed by one or more verified native
// Collections in the same uninterrupted tool chain. Never cross a user
// message (including a previous automatic recovery) or another tool.
func runRetiredBlockerReceipt(x agentchat.Session,spec agentchat.RunSpec,history []agentchat.HistoryItem,text string)(agentchat.ToolCallRecord,bool){
 var empty agentchat.ToolCallRecord
 if len(history)==0{return empty,false}
 lower:=strings.ToLower(text)
 lifecycle:=false
 for _,term:=range []string{"predecessor","retirement","retired","disposition","patch trước","gói trước","trạng thái xử lý"}{
  if strings.Contains(lower,term){lifecycle=true;break}
 }
 if !lifecycle{return empty,false}
 end:=len(history)
 for end>0{
  last:=history[end-1]
  if last.Type!="function_call_output"{return empty,false}
  call,ok:=runBoundFailureCall(x,spec,history,last.CallID)
  if ok{
   if !call.FeedbackSent||call.FeedbackStatus!="acknowledged"||!agentFailureReferenceSet(text)[call.RunID]{return empty,false}
   return call,true
  }
  before,ok:=runVerifiedCollectionBridge(history[:end],spec)
  if !ok{return empty,false}
  end=before
  // Model-only narration may precede a read, but never cross a user
  // message, a different run, or a tool call.
  for end>0&&history[end-1].Type=="assistant"{
   item:=history[end-1]
   if item.OriginRunID!=spec.RunID||item.ProviderID!=spec.ProviderID||item.ModelID!=spec.ModelID||item.ParentTurnID!=spec.ParentTurnID{return empty,false}
   end--
  }
 }
 return empty,false
}

func(s *Server) runRetiredFailureRecheck(x agentchat.Session,run agentrun.Record,inputs AgentRunInputs,text string)bool{
 if s.Config.SharedServerEnabled||x.Owner!="local"||x.Archived||x.ProjectID!=inputs.ProjectID||
  x.Workspace!=inputs.OwnerWorkspacePath||verifyAgentRunSnapshotBinding(run.Spec,inputs.Snapshot)!=nil{return false}
 call,ok:=runRetiredBlockerReceipt(x,run.Spec,inputs.Snapshot.History,text)
 if !ok{return false}
 // The journal and pinned input must agree on the entire tool chain,
 // including the absence of a user turn after the failed PATCH. No live
 // Legacy history or archived foreign receipt can fill a missing pair.
 if !reflect.DeepEqual(run.History,inputs.Snapshot.History){return false}
 pair,err:=runPatchEvidencePair(run.History,run.Spec,call.CallID)
 pinned,pinnedErr:=runPatchEvidencePair(inputs.Snapshot.History,run.Spec,call.CallID)
 if err!=nil||pinnedErr!=nil||!reflect.DeepEqual(pair,pinned){return false}
 child:=s.agentExecutionServer(inputs.ExecutionWorkspacePath)
 if child==nil{return false}
 evidence:=child.agentObserveBoundNativeFailure(call,inputs.ProjectID)
 return evidence.Predecessor=="retired"&&
  (evidence.Integrity=="native_history_sha_bound"||evidence.Integrity=="native_history_and_handoff_sha_bound")
}
