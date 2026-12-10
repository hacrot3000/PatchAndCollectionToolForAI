package server

import (
 "bytes"
 "context"
 "encoding/json"
 "fmt"
 "net/http"
 "net/http/httptest"
 "strings"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

// Shared by initial failed-PATCH feedback and the exact UNKNOWN recovery.
// The receipt is authoritative evidence; these instructions do not grant
// native execution or waive predecessor and mutation-state checks.
// Conditional interpretation is identical on ordinary and failed-feedback
// turns. Do not advertise a legacy mutation format in UCE or disabled mode.
// Actual recovery eligibility and native approval remain server decisions.
const agentPatchCorrectionPolicy = " PATCH CORRECTION POLICY: Only when an exact current native receipt confirms a repairable invalid-arguments rejection or source/payload failure and the original owner task still requires correction, inspect the failure and continue that task. Never infer approval from failure, override an owner denial, or treat FAIL as completion. If mutation state is UNKNOWN or PARTIAL, inspect affected files and predecessor evidence with authorized targeted COLLECT first. Never assume unchanged source or replay the failed operation. Narrow a recurring error and change the defective construction. Propose one fresh correction using only the currently authorized mutation contract; otherwise inspect or report the precise blocker. Do not invent tools, bypass approval or demand a separate planning confirmation."

// The fresh recovery user message has its own explicit admission predicate.
// Keep it mode-neutral because provider/tool selection can change before Send.
const agentPatchCorrectionInstruction = "PATCH CORRECTION REQUIRED: Continue the ORIGINAL unfinished user task using the exact acknowledged failure and current trusted correction policy. Inspect affected source first when the mutation outcome is uncertain. Use only the current authorized tool/schema, never replay the failed operation or bypass approval. If genuinely blocked, return taskdeck-progress BLOCKED with the precise missing prerequisite."

func agentPatchCorrectionModePolicy(toolsEnabled bool)string{
 switch agentMutationMode(){
 case "uce":
  if toolsEnabled{return " For a fresh eligible correction, use taskdeck_edit with the advertised UCE grammar, verified current references and native planning; do not emit a legacy Python PATCH."}
  return " Without an authorized UCE mutation tool, perform only permitted inspection and report the missing capability; do not substitute legacy Python or text mutations."
 case "legacy":
  if toolsEnabled{return " For a fresh eligible correction, use taskdeck_submit_patch: nonempty name and exactly one nonempty patch_python or patch_manifest, the other empty. Python must be complete, correctly JSON-escaped, UTF-8 and use current verified anchors; no Markdown in arguments."}
  return " For a fresh eligible correction, use the exact project-bound text proposal only when the current legacy contract permits it; otherwise report the missing capability. Do not invent a function call."
 default:
  return " Mutation is disabled. Do not propose a mutation or use a different lane to bypass that restriction."
 }
}

// This is the no-plan companion to the user-owned Task plan coordinator.
// The user must separately opt in from the conversation Automation menu.
// Provider narration is scheduling advice only: the existing message API
// remains the authority for network consent and native tool restrictions.
func (s *Server) autoContinueConversationOne(ctx context.Context,store *agentchat.Store,id string){
 if ctx.Err()!=nil||s==nil||s.Config.SharedServerEnabled{return}
 if s.agentConversationRequiresRunContinuation("local",id){return}
 original,err:=store.Get(id,"local")
 if err!=nil||original.Workspace!=s.Workspace||agentDBUnconfirmedSinceOwnerMessage(original)||
  !agentchat.StandaloneAutoContinueCandidate(original){return}
 if original.Status=="failed"{
  release,ok:=s.lockAgentTurn("local",id)
  if !ok{return}
  fresh,getErr:=store.Get(id,"local")
  if getErr!=nil||fresh.Workspace!=s.Workspace||agentDBUnconfirmedSinceOwnerMessage(fresh)||
   !agentchat.RecoverRejectedStatusCheck(&fresh){
   release();return
  }
  fresh.AppendEvent("status_check_format_recovered",fresh.Status,"","canonical_zero_call_response")
  original,err=store.Save(fresh,fresh.Revision)
  release()
  if err!=nil{
   s.recordAgentDebugEvent("local",id,"","continuation","continuation.status_recovery_save_failed","STATUS_RECOVERY_SAVE_FAILED","Local status recovery journal save failed; no provider request sent")
   return
  }
  if !agentchat.StandaloneAutoContinueCandidate(original){return}
 }
 original.Continuation=agentchat.EffectiveTurnContinuation(original)
 c:=original.Continuation
 requestID:=fmt.Sprintf("conversation-%s-r%d",id,original.Revision)
 action:=strings.TrimSpace(c.NextAction)
 if action==""{
  action="Inspect the next missing requirement using read-only Collection or state a precise blocker."
 }
 message:=fmt.Sprintf(
  "TaskDeck user-authorized continuation of the ORIGINAL unfinished conversation, "+
   "NOT a new task. The previous provider turn is %s (advisory only). "+
   "Its proposed next step is %q. Verify this against the ORIGINAL user goal "+
   "and actual native receipts; inspect the claimed checkpoint with read-only "+
   "Collection before relying on it. Do not repeat a generic progress report. "+
   "Do the next feasible concrete action and report actual evidence. "+
   "Never claim success without independent proof; never bypass native "+
   "Patch approval or reissue an ambiguous tool request.",
   c.Disposition,action)
 if agentchat.UnknownCollectionProgressRecheck(original){
  message=agentchat.UnknownCollectionStatusCheckMessage
 }
 if agentchat.UnknownPatchCorrectionRecheck(original){
  message="TaskDeck user-authorized NEW continuation after acknowledged failed PATCH feedback. "+agentPatchCorrectionInstruction
 }
 if agentchat.RetiredPatchBlockerRecheck(original){
  message="TaskDeck user-authorized fresh recovery after a model-reported blocker and exact acknowledged native failure retirement. The old package is retired in the journal, not rolled back; use current verified predecessor evidence and inspect source before a corrective proposal. Do not require separate human planning confirmation; native planning decides. Do not replay the failed operation. If an actual owner decision is necessary, use the advertised questionnaire or report the specific verified constraint. "+agentPatchCorrectionInstruction
 }
 if agentchat.AmbiguousBlockerRecheck(original){
  message=agentchat.AmbiguousTurnStatusCheckMessage
 }
 if agentchat.StatusCheckCollectionRecovery(original){
  message="TaskDeck user-authorized fresh continuation of the ORIGINAL task after a temporary tool-free status check. COLLECT was intentionally omitted from that question, not revoked. Use the CURRENT advertised taskdeck_collect_workspace tool for the next necessary targeted read under existing permissions. Do not repeat a prior completed or UNKNOWN operation, infer approval, or substitute PATCH. If the CURRENT normal turn actually lacks the tool or has a verified permission denial, report that precise blocker."
 }
 if agentchat.UnconfirmedTurnContinuation(original)&&!agentchat.UnknownCollectionProgressRecheck(original)&&!agentchat.AmbiguousBlockerRecheck(original)&&!agentchat.UnknownPatchCorrectionRecheck(original)&&!agentchat.RetiredPatchBlockerRecheck(original)&&!agentchat.StatusCheckCollectionRecovery(original){
  message+=" The last reply did not establish an explicit completion directive or a real outstanding tool wait. UNKNOWN is unfinished. A blocker of one component does not block independent work. Continue other feasible work with currently advertised tools; never repeat an executed/uncertain native operation. Stop for a genuine missing owner prerequisite only if no permitted work remains. When the ORIGINAL goal is fully satisfied, end with one terminal taskdeck-progress JSON block with status CLAIMED_COMPLETE."
 }
 if c.NoProgressTurns>=2&&!agentchat.StatusCheckCollectionRecovery(original)&&!agentchat.AmbiguousBlockerRecheck(original)&&!agentchat.UnknownCollectionProgressRecheck(original)&&!agentchat.UnknownPatchCorrectionRecheck(original)&&!agentchat.RetiredPatchBlockerRecheck(original){
  message+=" No independently verified work has been recorded in the last "+
   "two automatic turns. Prioritize a specific read-only Collection now; "+
   "if one is impossible, report the precise blocker. Do not recycle "+
   "the same advice or a newly worded status update."
 }
 body,err:=json.Marshal(map[string]any{
  "message":message,"confirm_external":true,
  "expected_revision":original.Revision,"request_id":requestID,
 })
 if err!=nil{return}
 req:=httptest.NewRequest(http.MethodPost,
  "/api/agent/sessions/"+id+"/messages",bytes.NewReader(body)).WithContext(context.WithValue(collectionContinuationContext(ctx),standaloneContinuationContextKey{},c.ResponseDigest))
 req.Header.Set("Content-Type","application/json")
 w:=httptest.NewRecorder()
 s.agentChatMessageAPI(w,req,id)
 if w.Code!=http.StatusOK{
  if ctx.Err()==nil{s.deferStandaloneAdmission(store,id,w.Code)}
  return
 }
 release,ok:=s.lockAgentTurn("local",id)
 if !ok{return}
 defer release()
 current,err:=store.Get(id,"local")
 if err!=nil||!current.AutoContinueText||current.Continuation==nil||
  current.Status!="completed"{return}
 c=current.Continuation
 after:=agentchat.VerifiedWorkSignature(current)
 prior:=c.LastWorkSignature
 if c.LastContinuationKey==""{prior=""}
 reference:=agentchat.ContinuationWorkReference(original,current,prior,c.LastWorkSignatureVersion)
 if after==reference {if c.NoProgressTurns<100{c.NoProgressTurns++}}else{c.NoProgressTurns=0}
 c.LastWorkSignature=after
 c.LastWorkSignatureVersion=agentchat.WorkSignatureVersion(current)
 c.LastContinuationKey=requestID
 c.RetryStreak=0
 c.NextRetryAt=nil
 if c.Disposition==agentchat.TurnBlocked&&!agentchat.RetiredPatchBlockerRecheck(current)&&!agentchat.StatusCheckCollectionRecovery(current){
  current.AppendEvent("continuation_blocked",current.Status,"","model_reported_blocker_requires_review")
 }else{
  // The no-work count is diagnostic only for every eligible turn.
  // Never stop or rewrite consent merely because the count reached five.
  if c.NoProgressTurns==agentchat.MaxContinuationNoWorkTurns&&original.Continuation.NoProgressTurns<c.NoProgressTurns{
   current.AppendEvent("continuation_no_progress",current.Status,"","continuing_under_owner_grant")
  }
  current.AppendEvent("continuation_advanced",current.Status,"",c.Disposition)
 }
 _,_=store.Save(current,current.Revision)
}

// Check the serialized request too, so a stale PREPARED payload or a
// provider selection cannot re-enable function tools for a status check.
func agentStatusCheckWireHasNoTools(payload []byte)bool{
 var wire struct{ Tools []json.RawMessage `json:"tools"` }
 return json.Unmarshal(payload,&wire)==nil&&len(wire.Tools)==0
}

// This path is deliberately separate from all Collection and Patch
// dispatchers. Unexpected function calls are recorded as bounded digests
// (never executable history or a pending proposal); retain the actual text.
// Do not fake a function output or provider ACK for a denied call.
func agentFinishStandaloneStatusCheck(x *agentchat.Session,result agentchat.ResponsesResult)agentchat.ResponsesResult{
 if result.Text!=""{
  x.History=append(x.History,result.RequestDisplay.WithHistoryItem(agentchat.HistoryItem{Type:"assistant",Content:result.Text}))
 }
 if len(result.Calls)==0&&agentchat.RecordStandaloneStatusCheckDisposition(x,result.Text){
  x.Status="completed"
  x.AppendEvent("status_check_completed",x.Status,"","status_only_response")
 }else if len(result.Calls)==0&&strings.TrimSpace(result.Text)!=""{
  agentchat.RecordUnconfirmedStatusCheck(x,result.Text)
  x.Status="completed"
  x.AppendEvent("status_check_unconfirmed",x.Status,"","zero_call_response_without_valid_directive")
 }else{
  // No status-only response may create an approval or start a feedback
  // loop, including providers that ignore the absent tool schema.
  raw,_:=json.Marshal(result.Calls)
  x.Status="failed"
  x.AppendEvent("status_check_rejected",x.Status,"",fmt.Sprintf("calls=%d;sha256=%s",len(result.Calls),agentchat.ProviderPayloadDigest(raw)))
  result.Text="Status-only verification returned a tool request or an invalid progress block. No tool was executed or queued. Resume the original task with a new explicit message."
  result.Calls=nil
 }
 // No opaque reference to a response containing unclosed provider calls.
 // Also keep the subsequent ordinary turn based on canonical history.
 x.PreviousResponseID=""
 x.ConversationID=""
 markAgentProviderOutcome(x,"completed")
 agentClearActiveTurnBinding(x)
 return result
}

// Called only with independently verified native History + approved archive
// proof. Source mutation is not milestone acceptance or a new permission.
func agentRecordNativeSourceChange(x *agentchat.Session,call agentchat.ToolCallRecord,proof *ucePostState){
 if x==nil||x.Owner!="local"||x.Archived||call.AgentRunID!=""||call.TextFallback||call.Status!="done"||
  call.Name!="taskdeck_submit_patch"||call.CallID==""||call.RunID==""||!ucePostDigest(call.PackageSHA256)||
  proof==nil||proof.PackageSHA256!=call.PackageSHA256||proof.Scope!="declared_uce_targets"{return}
 changed:=false
 for _,row:=range proof.Files{
  if row.Before.Kind!=row.After.Kind||row.Before.SHA256!=row.After.SHA256{changed=true;break}
 }
 if !changed{return}
 digest:=agentchat.NativeSourceChangeBinding(call)
 for _,event:=range x.Events{
  if event.Kind=="native_source_change_verified"&&event.CallID==call.CallID&&event.Detail==digest{return}
 }
 x.AppendEvent("native_source_change_verified","done",call.CallID,digest)
}

type standaloneContinuationContextKey struct{}

// A scheduler admission failure may be retried only while the prior request
// was rejected before provider egress. SENDING/UNKNOWN are never replayed.
func (s *Server) deferStandaloneAdmission(store *agentchat.Store,id string,httpCode int){
 release,ok:=s.lockAgentTurn("local",id)
 if !ok{return}
 defer release()
 x,err:=store.Get(id,"local")
 if err!=nil||!x.AutoContinueText||x.Continuation==nil||x.Status!="completed"{return}
 c:=x.Continuation
 // A rejected pre-egress admission is retried indefinitely with capped
 // backoff. No request is replayed: the scheduler rechecks all live grants,
 // pending tools and provider fences on every fresh admission.
 if httpCode==http.StatusConflict{return}
 if c.RetryStreak<8{c.RetryStreak++}
 shift:=c.RetryStreak-1
 if shift>6{shift=6}
 delay:=10*time.Second*time.Duration(1<<shift)
 if delay>10*time.Minute{delay=10*time.Minute}
 until:=time.Now().UTC().Add(delay)
 c.NextRetryAt=&until
 // Preserve advisory classification for a status-only recovery. Backoff
 // lives in NextRetryAt/RetryStreak; changing this reason strands UNKNOWN.
 if !agentchat.AmbiguousBlockerRecheck(x)&&!agentchat.UnknownCollectionProgressRecheck(x)&&!agentchat.UnknownPatchCorrectionRecheck(x)&&!agentchat.RetiredPatchBlockerRecheck(x){c.Reason="admission_retry_scheduled"}
 x.AppendEvent("continuation_deferred",x.Status,"",fmt.Sprintf("http_%d_retry_after_%ds",httpCode,int(delay.Seconds())))
 _,_=store.Save(x,x.Revision)
}
