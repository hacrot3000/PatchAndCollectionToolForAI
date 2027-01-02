package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"time"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/commandrequest"
	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
 "bletonfc/vscode_tasks_menu/internal/agentdb"
	"bletonfc/vscode_tasks_menu/internal/agentrun"
)

// Opt-in automatic continuation. Consent is recorded per session (not implied
// by a provider key) and is consumed exactly once per completed tool call.
// The scheduler never queues, starts, selects or retries a patch; it only
// delivers a verified native result as function_call_output with the original
// call_id, and only while its bounded grant is valid.
const (
	agentAutoFeedbackMaxAge = 30 * time.Minute
	agentAutoFeedbackPoll   = 3 * time.Second
)

// Machine denials are protocol feedback, not approval or task evidence.
// Only explicitly opted-in continuation may schedule them in the absence
// of the separate Auto-send results grant. Never extend this to user denial.
func agentRepairableToolDenial(call agentchat.ToolCallRecord) bool {
	if call.Status != "rejected" || call.Result == "" { return false }
	return agentRepairableDenialOutput(call.Result)
}

func agentRepairableDenialOutput(output string) bool {
	var receipt struct {
		Status string `json:"status"`
		Reason string `json:"reason_code"`
		Retryable bool `json:"retryable_by_ai"`
		Queued bool `json:"patch_queued"`
		Executed bool `json:"patch_executed"`
	}
	if json.Unmarshal([]byte(output), &receipt) != nil || receipt.Status != "REJECTED" ||
		!receipt.Retryable || receipt.Queued || receipt.Executed { return false }
	switch receipt.Reason {
	case "UNSUPPORTED_TOOL", "MULTIPLE_TOOL_CALLS", "INVALID_PATCH_ARGUMENTS", "PATCH_APPROVAL_STALE", "UCE_INVALID":
		return true
	default:
		return false
	}
}

// Legacy bounded repair budget and exact-repeat brake. Unlimited retry with
// live automation consent may attempt distinct, safely rejected proposals;
// even repeated verified no-execution denials remain advisory under that grant.
// Missing provenance, nonretryable receipts and bounded retry modes keep their fences.
const agentMaxConsecutiveDenials = 3

func agentConsecutiveDenialOutputs(history []agentchat.HistoryItem) int {
	names:=map[string]string{}
	for _,item:=range history{if item.Type=="function_call"{names[item.CallID]=item.Name}}
	count := 0
	for i := len(history)-1; i >= 0; i-- {
		item := history[i]
		switch item.Type {
		case "user":
			// The legacy JSON Collection fallback stores a native observation
			// as user content; it is also a legitimate new inspection round.
			return count
		case "function_call_output":
			if agentRepairableDenialOutput(item.Content) {count++;continue}
			if _,_,ok:=agentCollectionRepairError(item.Content);ok{count++;continue}
			if agentNonretryableNativeDenial(item.Content){count++;continue}
			if names[item.CallID]==agentchat.AIManifestToolName&&agentManifestSuccessfulHelp(item.Content){continue}
			return count
		}
	}
	return count
}


// Repair accounting uses canonical call/output pairs, not volatile call IDs
// or model narration. Missing legacy provenance is not a model switch.
type agentDenialWindow struct {
 Count int
 Repeats int
 Unmatched int
}
func agentDenialFingerprint(name,args,receipt string)string{
 if name==""{return ""}
 var v struct{Reason string `json:"reason_code"`;NoChange string `json:"no_change_sha256"`}
 if json.Unmarshal([]byte(receipt),&v)!=nil{return ""}
 reason:=v.Reason
 if code:=agentReliabilityReason(receipt);code!=""{reason=code}
 if reason==""{return ""}
 if validUCENoChangeSHA(v.NoChange){return agentchat.BodyDigest([]byte(name+"\n"+reason+"\n"+v.NoChange))}
 var canonical bytes.Buffer
 if json.Compact(&canonical,[]byte(args))==nil{
  // Normalize JSON key order, preserving numeric literals and e-string bytes.
  var decoded any
  dec:=json.NewDecoder(bytes.NewReader(canonical.Bytes()))
  dec.UseNumber()
  if dec.Decode(&decoded)==nil{
   if b,err:=json.Marshal(decoded);err==nil{args=string(b)}
  }
 }
 return agentchat.BodyDigest([]byte(name+"\n"+reason+"\n"+args))
}
func agentRepairScopeDiffers(item agentchat.HistoryItem,provider,model string)bool{
 return (provider!=""&&item.ProviderID!=""&&item.ProviderID!=provider)||
  (model!=""&&item.ModelID!=""&&item.ModelID!=model)
}
func agentScopedDenialWindow(history []agentchat.HistoryItem,callID,receipt,provider,model string)agentDenialWindow{
 calls:=map[string]agentchat.HistoryItem{}
 ambiguous:=map[string]bool{}
 for _,item:=range history{
  if item.Type!="function_call"||item.CallID==""{continue}
  if _,ok:=calls[item.CallID];ok{ambiguous[item.CallID]=true}
  calls[item.CallID]=item
 }
 target,ok:=calls[callID]
 key:=""
 if ok&&!ambiguous[callID]{key=agentDenialFingerprint(target.Name,target.Arguments,receipt)}
 var w agentDenialWindow
 seen:=map[string]bool{}
 for i:=len(history)-1;i>=0;i--{
  item:=history[i]
  if item.Type=="user"{break}
  if item.Type!="function_call_output"{continue}
  prior,found:=calls[item.CallID]
  if agentRepairScopeDiffers(item,provider,model)||found&&agentRepairScopeDiffers(prior,provider,model){break}
  if agentRepairableDenialOutput(item.Content){
   w.Count++
   if !found||ambiguous[item.CallID]||seen[item.CallID]||key==""||!agentReliabilityRepairable(item.Content){w.Unmatched++;continue}
   if agentDenialFingerprint(prior.Name,prior.Arguments,item.Content)==key{w.Repeats++}
   seen[item.CallID]=true
   continue
  }
  if _,_,ok:=agentCollectionRepairError(item.Content);ok{
   w.Count++
   // A distinct, exact COLLECT/Manifest preflight denial is accounted
   // evidence, not missing history. Keep its native repair budget intact;
   // do not charge it to the mutation lane's unidentified-repeat brake.
   if !found||ambiguous[item.CallID]||seen[item.CallID]||key==""||
    (prior.Name!="taskdeck_collect_workspace"&&prior.Name!=agentchat.AIManifestToolName)||
    !agentReliabilityRepairable(item.Content){w.Unmatched++
   }else if agentDenialFingerprint(prior.Name,prior.Arguments,item.Content)==key{w.Repeats++}
   seen[item.CallID]=true
   continue
  }
  if agentNonretryableNativeDenial(item.Content){w.Count++;w.Unmatched++;continue}
  if found&&!ambiguous[item.CallID]&&prior.Name==agentchat.AIManifestToolName&&(agentManifestSuccessfulHelp(item.Content)||agentReliabilityOutcome(item.Content)=="PASS"){continue}
  break
 }
 // A successful COLLECT is useful evidence, but it cannot erase an
 // identical EDIT denial if the same arguments and reason recur after
 // that read. Only exact repeats cross this boundary; distinct edits
 // keep their existing independent repair budget.
 if ok&&!ambiguous[callID]&&target.Name==uce.ToolName&&agentReliabilityRepairable(receipt)&&key!=""{
  repeats:=agentUCERepeatsAcrossReads(history,target,key,calls,ambiguous,provider,model)
  if repeats>w.Repeats{w.Repeats=repeats}
  if repeats>w.Count{w.Count=repeats}
 }
 return w
}

func agentUCERepeatsAcrossReads(history []agentchat.HistoryItem,target agentchat.HistoryItem,key string,calls map[string]agentchat.HistoryItem,ambiguous map[string]bool,provider,model string)int{
 // Limit work to the retained recent journal. Never cross an owner turn,
 // a provider/model/run boundary, unmatched evidence or a native mutation.
 repeats:=0
 seen:=map[string]bool{}
 for i:=len(history)-1;i>=0&&i>=len(history)-128;i--{
  item:=history[i]
  if item.Type=="user"{break}
  if item.Type!="function_call_output"{continue}
  prior,ok:=calls[item.CallID]
  if !ok||ambiguous[item.CallID]||seen[item.CallID]||
   agentRepairScopeDiffers(item,provider,model)||agentRepairScopeDiffers(prior,provider,model)||
   prior.OriginRunID!=target.OriginRunID||item.OriginRunID!=target.OriginRunID||
   prior.ParentTurnID!=target.ParentTurnID||item.ParentTurnID!=target.ParentTurnID{break}
  seen[item.CallID]=true
  if prior.Name==uce.ToolName&&agentReliabilityRepairable(item.Content){
   if agentDenialFingerprint(prior.Name,prior.Arguments,item.Content)==key{repeats++}
   continue
  }
  if prior.Name==agentchat.AIManifestToolName&&agentManifestSuccessfulHelp(item.Content){continue}
  if prior.Name=="taskdeck_collect_workspace"{
   var read struct{Source string;Status string;Verified bool `json:"evidence_verified"`}
   if json.Unmarshal([]byte(item.Content),&read)==nil&&read.Source=="native_patch_tool_collect"&&read.Status=="PASS"&&read.Verified{continue}
  }
  break
 }
 return repeats
}
func agentDenialRepairBlock(w agentDenialWindow,unlimited bool)string{
 if unlimited&&w.Unmatched==0{return ""}
 if w.Repeats>=agentMaxConsecutiveDenials{return "repair_repeated_denial"}
 if w.Repeats+w.Unmatched>=agentMaxConsecutiveDenials{return "repair_unverified_history_limit"}
 if !unlimited&&w.Count>=agentMaxConsecutiveDenials{return "repair_limit_reached"}
 return ""
}
func agentFeedbackRepairWindow(x agentchat.Session,call agentchat.ToolCallRecord)agentDenialWindow{
 provider,model:=x.ProviderID,x.ModelID
 // A durable owner selection is the next admission scope, not authority.
 if next:=x.NextSelection;next!=nil{
  if next.ProviderID!=""&&next.ModelID!=""&&(next.ProviderID!=provider||next.ModelID!=model){
   // Explicit durable owner switch, including old journals without per-call
   // display provenance. Do not treat an effort-only change as a reset.
   return agentDenialWindow{}
  }
 }
 return agentScopedDenialWindow(x.History,call.CallID,call.Result,provider,model)
}
func agentFeedbackConsent(x agentchat.Session,call agentchat.ToolCallRecord)bool{
 return x.AutoFeedback&&(x.AutoFeedbackPersistent||
  (x.AutoFeedbackUntil!=nil&&!time.Now().UTC().After(*x.AutoFeedbackUntil)))||
  call.SendAfterRetry||agentDenialAutoContinueGranted(x,call)
}
func agentFeedbackGrantReason(x agentchat.Session,call agentchat.ToolCallRecord)string{
 if !agentFeedbackConsent(x,call){return "auto_feedback_not_authorized"}
 if agentRepairableToolDenial(call){
  return agentDenialRepairBlock(agentFeedbackRepairWindow(x,call),x.RetryMode==agentchat.RetryUnlimited&&agentReliabilityRepairable(call.Result))
 }
 return ""
}

// Escalation modifies only a newly constructed denial, never acknowledged
// history or system instructions. Keep all canonical receipt fields.
func agentEscalateRepairReceipt(history []agentchat.HistoryItem,callID,raw,provider,model string)string{
 if !agentReliabilityRepairable(raw){return raw}
 w:=agentScopedDenialWindow(history,callID,raw,provider,model)
 if w.Count<2{return raw}
 var obj map[string]json.RawMessage
 if json.Unmarshal([]byte(raw),&obj)!=nil{return raw}
 var message string
 if json.Unmarshal(obj["message"],&message)!=nil{
  // Native COLLECT/Manifest uses a nested error object. Keep the original
  // reason, example, attempt and explicit no-dispatch evidence unchanged.
  var nested map[string]json.RawMessage
  if json.Unmarshal(obj["error"],&nested)!=nil||nested==nil{return raw}
  var action string
  if json.Unmarshal(nested["action"],&action)!=nil||strings.Contains(action,"Repair escalation:"){return raw}
  advice:=" Repair escalation: repair only the rejected argument using its exact current grammar. Keep valid operands and existing verified evidence; do not substitute an unrelated read. Use one distinct correction; do not repeat unchanged requests or already delivered help."
  if code:=agentReliabilityReason(raw);code=="AI_MANIFEST_INVALID"||code=="AI_MANIFEST_UNAVAILABLE"{
   advice=" Repair escalation: correct the exact document name or part; use the catalog once if missing. Do not request unrelated grammar or repeat unavailable help."
  }
  if w.Repeats>0{advice+=" The same arguments and denial were already observed; changing only the call ID or JSON formatting is not a correction."}
  nested["action"],_=json.Marshal(action+advice)
  obj["error"],_=json.Marshal(nested)
  b,err:=json.Marshal(obj);if err!=nil||len(b)>agentPatchFeedbackLimit{return raw};return string(b)
 }
 advice:=" Repair escalation: change the failed construction, not just the call ID. Follow the specific action above. Reuse verified evidence; request targeted COLLECT only if required ref/coverage is actually missing. Do not repeat manifest help or the rejected operation. If no permitted correction remains, state the precise blocker."
 switch agentReliabilityReason(raw){
 case "MULTIPLE_TOOL_CALLS":
  advice=" Repair escalation: do not return another batch. Emit exactly one function call; combine independent reads in one c program if compatible, otherwise send only the first needed operation. Wait for its receipt; do not repeat the rejected batch."
 case "UCE_SYNTAX","UCE_ENVELOPE_SIZE","UCE_ENVELOPE_OBJECT","UCE_ENVELOPE_FIELD","UCE_ENVELOPE_STRING","UCE_UNKNOWN_OP":
  advice=" Repair escalation: isolate one smallest valid operation; correct only the indicated envelope or program grammar. Syntax-only errors do not require new source reads. Do not repeat the same malformed operation or manifest help."
 case "UCE_SYNTAX_REGRESSION":
  advice=" Repair escalation: the edit parsed but its virtual edited source failed validation. Correct the resulting source, including indentation and closing delimiters. Reuse covered rows; COLLECT only missing surrounding context."
 case "UCE_BAD_REF":
  advice=" Repair escalation: distinguish a missing selection or wrong ref kind from unavailable evidence. Add the exact existing selection or use an already delivered ref of the required kind; COLLECT only if such a ref or its coverage is absent."
 case "UCE_REF_EXPIRED","UCE_UNSEEN":
  advice=" Repair escalation: use one targeted native COLLECT for missing current rows. Check its actual UCE catalog before editing. If it again supplies no usable ref, diagnose the local evidence failure; do not repeat the same read or rejected edit."
 case "UCE_DRIFT":
  advice=" Repair escalation: follow the specific mismatch above. If current rows are already verified, correct the literal or coordinates; otherwise obtain one targeted current read. Do not blindly replay."
 case "UCE_SCOPE":
  advice=" Repair escalation: verify the required ref scope and coverage. Never borrow a ref from another conversation or owner; use a current scoped ref and a smaller covered operation, or report the missing authorization."
 case "UCE_PREDECESSOR":
  advice=" Repair escalation: do not repeat rev against the refused predecessor without new authoritative evidence. Follow the exact predecessor action above; unrelated COLLECT cannot resolve native transaction or delivery uncertainty."
 }
 if w.Repeats>0{advice+=" The same operation and denial already occurred; a different call ID or repeating a read is not a correction."}
 if strings.Contains(message,"Repair escalation:"){return raw}
 obj["message"],_=json.Marshal(message+advice)
 b,err:=json.Marshal(obj)
 if err!=nil||len(b)>agentPatchFeedbackLimit{return raw}
 return string(b)
}

func agentDenialAutoContinueGranted(x agentchat.Session, call agentchat.ToolCallRecord) bool {
	if x.Owner != "local" || x.Archived || !agentRepairableToolDenial(call) { return false }
	if x.TaskPlan != nil {
		p := x.TaskPlan
		return p.State == "active" && p.AutoContinue && agentchat.TaskPlanNext(p) != nil
	}
	return agentchat.StandaloneContinuationGranted(x)
}

func agentFeedbackGrantForCall(x agentchat.Session, call agentchat.ToolCallRecord) bool {
 return agentFeedbackGrantReason(x,call)==""
}

// agentAutoFeedbackCandidate reports whether a session currently qualifies.
// It is a pure read used by both the scheduler and tests.
func agentAutoFeedbackCandidate(x agentchat.Session) (int, bool) {
 idx,reason:=agentAutoFeedbackAdmission(x)
 return idx,reason==""
}

// Single source of truth for scheduler eligibility and the UI/Debug reason.
func agentAutoFeedbackAdmission(x agentchat.Session)(int,string){
 if x.Archived{return 0,"conversation_archived"}
 if x.ProviderRun!=nil&&x.ProviderRun.Phase!="completed"&&x.ProviderRun.Phase!="acknowledged"{
  return 0,"provider_delivery_unresolved"
 }
 if x.Status!="waiting_tool"&&x.Status!="tool_rejected"{return 0,"not_awaiting_tool_result"}
 for _,call:=range x.ToolCalls{
  switch call.Status{case "queuing","running","dispatching","queued","unknown":return 0,"native_work_unresolved"}
  if call.FeedbackStatus=="prepared"||call.FeedbackStatus=="sending"||
   (call.FeedbackStatus=="unknown"&&!agentchat.HistoricalUnconfirmedFeedback(x,call)){return 0,"current_feedback_unconfirmed"}
 }
 recorded:=map[string]bool{}
 for _,item:=range x.History{if item.Type=="function_call_output"&&item.CallID!=""{recorded[item.CallID]=true}}
 for i,call:=range x.ToolCalls{
  if call.FeedbackSent||recorded[call.CallID]||!agentFeedbackCallIsCurrent(x,call.CallID){continue}
  if call.Name==commandrequest.ToolName&&call.Status!="rejected"{return i,"explicit_command_review_and_send_required"}
  switch call.Status{
  case "done","error","rejected":
   if call.FeedbackStatus!=""{return 0,"feedback_already_attempted"}
   // Some providers require a whole batch of sibling denials together.
   // Check every sibling, not just the first one, before any automatic send.
   for _,j:=range agentRejectedToolCallGroup(x,i,false){
    sibling:=x.ToolCalls[j]
    if sibling.Status=="rejected"&&!agentFeedbackCallIsCurrent(x,sibling.CallID){return j,"historical_feedback_not_current"}
    if sibling.FeedbackSent||sibling.FeedbackStatus!=""||recorded[sibling.CallID]{return j,"feedback_already_attempted"}
    if reason:=agentFeedbackGrantReason(x,sibling);reason!=""{return j,reason}
   }
   return i,""
  default:
   if (call.Name==agentchat.AskUserToolName||call.Name==agentdb.PermissionTool||call.Name==agentchat.AutomationPermissionToolName)&&call.Status=="pending"{return 0,"waiting_user_answers"}
   return 0,"native_work_unresolved"
  }
 }
 return 0,"no_current_pending_result"
}

func agentAutoFeedbackDiagnostic(x agentchat.Session)map[string]any{
 idx,reason:=agentAutoFeedbackAdmission(x)
 if reason==""&&x.Owner!="local"{reason="explicit_owner_action_required"}
 out:=map[string]any{"eligible":reason=="","reason":reason,"auto_feedback":x.AutoFeedback,"persistent":x.AutoFeedbackPersistent,"automation_revision":x.AutomationRevision,"feedback_preference_revision":x.FeedbackPreferenceRevision}
 grantState:="disabled"
 if x.AutoFeedbackPersistent&&x.AutoFeedback{grantState="persistent"}else if x.AutoFeedback&&x.AutoFeedbackUntil!=nil{grantState="expired";if !time.Now().UTC().After(*x.AutoFeedbackUntil){grantState="bounded"}}
 if (grantState=="disabled"||grantState=="expired")&&idx>=0&&idx<len(x.ToolCalls)&&agentDenialAutoContinueGranted(x,x.ToolCalls[idx]){grantState="auto_continue"}
 out["grant_state"]=grantState
 if idx>=0&&idx<len(x.ToolCalls)&&agentRepairableToolDenial(x.ToolCalls[idx])&&(reason==""||reason=="auto_feedback_not_authorized"||strings.HasPrefix(reason,"repair_")){
  w:=agentFeedbackRepairWindow(x,x.ToolCalls[idx])
  out["repair_count"]=w.Count
  out["repair_exact_repeats"]=w.Repeats
  out["repair_unmatched"]=w.Unmatched
  out["repair_unlimited"]=x.RetryMode==agentchat.RetryUnlimited&&agentReliabilityRepairable(x.ToolCalls[idx].Result)
  out["repair_escalated"]=w.Count>=2
 }
 if x.AutoFeedbackUntil!=nil{out["grant_until"]=x.AutoFeedbackUntil}
 if x.ProviderRun!=nil{out["provider_phase"]=x.ProviderRun.Phase}
 if reason==""{out["call_id"]=x.ToolCalls[idx].CallID}
 if _,ok:=agentPatchFeedbackResumeReceipt(x);ok{out["patch_feedback_recovery_ready"]=agentPatchFeedbackAutoResumeReady(x)}
 return out
}

// runAgentAutoFeedback performs one bounded pass. Each session is processed
// under its turn lock with a fresh owner/project/provider authorization.
func (s *Server) runAgentAutoFeedback(ctx context.Context) {
	if s == nil || s.Workspace == "" {
		return
	}
	store, err := s.agentChatStore()
	if err != nil {
		return
	}
	// The scheduler only runs for the single-user local owner. Shared-server
	// owners must opt in and continue explicitly; an implicit background pass
	// must never egress on behalf of a principal it cannot re-authenticate.
	sessions, err := store.List("local")
	if err != nil {
		return
	}
	for _, sess := range sessions {
		if ctx.Err() != nil { return }
		if sess.Owner != "local" || sess.Archived || (!agentAutoFeedbackNeedsWork(sess)&&!agentMessageQueueNeedsWork(store,sess)&&!s.cerStandingHasSession(sess)) { continue }
		s.processAgentAutoFeedbackSession(ctx, store, sess.ID)
	}
}

// processAgentAutoFeedbackSession remains synchronous for the single-pass
// reconciler and tests. The live scheduler runs this behind a bounded,
// per-session worker guard so one multi-day AI continuation cannot starve
// all other conversations.
func (s *Server) processAgentAutoFeedbackSession(ctx context.Context, store *agentchat.Store, id string) {
	if ctx.Err() != nil { return }
	if s.recoverAgentReceivedResponseOne(ctx,store,id){return}
	// Resume an exact legacy PREPARED request using its durable provider
	// attempt record. Never replay SENDING/UNKNOWN.
	if s.resumePreparedAgentProviderRun(ctx,store,id){return}
	if s.cerStandingWorker(ctx,store,id){return}
	// Preserve the provider-bound run fence, but a historical completed or
	// failed run must not strand a later, independently admitted legacy Patch.
	if s.agentConversationRequiresRunContinuation("local", id) {
		x, err := store.Get(id, "local")
		if err == nil && len(x.History) != 0 {
			last := x.History[len(x.History)-1]
			if s.agentLegacyPatchSchedulerAllowed(x, last.CallID) {
				s.autoPatchOne(ctx, store, id)
				s.reconcileAgentSession(ctx, store, id)
				s.autoFeedbackOne(ctx, store, id)
			}
		}
		s.autoCheckTaskPlanOne(ctx, store, id)
		return
	}
	// Auto Patch uses exactly the existing revision-fenced native approval
	// gateway; it must not reexecute an ambiguous native Patch.
	s.recoverLegacyStalePatch(ctx, store, id)
	// Restore safe stale labels before evaluating independent Patch consent.
	s.reconcileAgentSession(ctx, store, id)
	s.autoPatchOne(ctx, store, id)
	// Adopt verified native final results without requiring a browser poll.
	s.reconcileAgentSession(ctx, store, id)
	if s.autoResumeRecoveredCollectionOne(ctx,store,id){return}
	if s.autoResumePatchFeedbackOne(ctx,store,id){return}
	if s.autoResumeRejectedMessageOne(ctx,store,id){return}
	fresh, err := store.Get(id, "local")
	if err != nil { return }
	if _, ok := agentAutoFeedbackCandidate(fresh); ok {
		s.autoFeedbackOne(ctx, store, id)
	}
	// Explicit queued user messages take precedence over automatic checks
	// and automatic continuation. Native result reconciliation remains first.
	if s.agentMessageQueueWorker(ctx,store,id){return}
	// Check exact user-authorized Native Patch/Collection receipt rules
	// before advancing to the next unfinished milestone.
	s.autoCheckTaskPlanOne(ctx,store,id)
	// A finished model turn is not an accepted whole plan. Continue only
	// when the LOCAL user explicitly enabled automatic plan continuation.
	s.autoContinueTaskPlanOne(ctx,store,id)
	// Explicit owner opt-in also supports unfinished conversations without plans.
	s.autoContinueConversationOne(ctx,store,id)
}

func agentAutoFeedbackNeedsWork(x agentchat.Session) bool {
	if x.Owner != "local" || x.Archived { return false }
	if agentResponseRecoveryCandidate(x){return true}
	if x.Status=="requesting_ai" && x.ProviderRun!=nil && x.ProviderRun.Phase=="prepared"{return true}
	if agentRecoveredCollectionResumeCandidate(x)||agentUnknownCollectionResumeCandidate(x)||agentPatchFeedbackAutoResumeReady(x)||agentRejectedMessageResumeCandidate(x){return true}
	if agentchat.TaskPlanAutoContinueCandidate(x){return true}
	if agentchat.StandaloneAutoContinueCandidate(x){return true}
	if agentchat.TaskAutoCheckReady(x){return true}
	if _, ok := agentAutoPatchCandidate(x); ok { return true }
	if _, ok := agentAutoFeedbackCandidate(x); ok { return true }
	if _, ok := agentRecoverableRejection(x, ""); ok { return true }
	if agentStrandedToolStatus(x)!=""{return true}
 // A copy prevents the readiness predicate from mutating the journal.
 if x.ProviderRun!=nil{run:=*x.ProviderRun;x.ProviderRun=&run;x.Events=append([]agentchat.SessionEvent(nil),x.Events...);if agentRecoverAcknowledgedCollection(&x){return true}}
	// A native operation can finish while the GUI is closed; it still
	// requires reconciliation, even when auto-feedback was not selected.
	for _, call := range x.ToolCalls {
		switch call.Status {
		case "queuing", "running", "unknown", "dispatching", "queued":
			return true
		}
	}
	return false
}

// Historical Run Manager records are not ownership of a NEW legacy call.
// Only permit the exception for a unique current legacy Patch/UCE with
// matching canonical arguments, no unresolved run work, and no run-owned
// call identity. A raw UCE denial must also prove no native attempt.
// An unavailable ledger must still fail closed. Do not use this exception for
// arbitrary text continuation or replay of a provider-bound run.
func agentLegacyPatchWithRunHistory(x agentchat.Session, records []agentrun.Record, callID string) bool {
	if x.Owner != "local" || x.Archived || callID == "" || len(x.History) == 0 {
		return false
	}
	last := x.History[len(x.History)-1]
	if last.Type != "function_call" || (last.Name != "taskdeck_submit_patch" && last.Name != uce.ToolName) ||
		last.CallID != callID || last.OriginRunID != "" {
		return false
	}
	matches := 0
	for _, call := range x.ToolCalls {
		if call.CallID != callID { continue }
		if call.AgentRunID != "" || call.TextFallback || !agentRejectedCallMatchesWire(call,last) {
			return false
		}
		if last.Name==uce.ToolName && call.Name==uce.ToolName {
			// Invalid raw UCE never becomes a native proposal. Only the exact
			// unsent machine denial may pass this historical-run exception.
			if !agentRepairableToolDenial(call)||!agentReliabilityRepairable(call.Result)||!agentPatchHasNoNativeAttempt(call){return false}
		} else if call.Name!="taskdeck_submit_patch" {
			return false
		}
		matches++
	}
	if matches != 1 { return false }
	for _, item := range x.History[:len(x.History)-1] {
		if item.CallID == callID && (item.Type == "function_call" || item.Type == "function_call_output") {
			return false
		}
	}
	for _, run := range records {
		switch run.Status {
		case agentrun.Completed, agentrun.Failed, agentrun.Stopped, agentrun.Interrupted:
		default:
			return false
		}
		if hasUnresolvedRunToolCalls(run) { return false }
		for _, item := range run.History {
			if item.CallID == callID { return false }
		}
	}
	return true
}

func (s *Server) agentLegacyPatchSchedulerAllowed(x agentchat.Session, callID string) bool {
	for _, call := range x.ToolCalls {
		if call.CallID == callID && call.AgentRunID != "" { return false }
	}
	records, err := s.completedAgentRuns(x.Owner, x.ID)
	if err != nil { return false }
	return len(records) == 0 || agentLegacyPatchWithRunHistory(x, records, callID)
}

// Auto Patch performs a single exact-call approval under the existing native
// workspace lease, identity validation, revision fence and idempotency marker.
// No automatic retry is attempted after an ambiguous queue/dispatch result.
// A one-shot user-approved reapply is independent from persistent Auto Patch.
func agentAutoApprovalAuthorized(x agentchat.Session,callID string) bool {
 if x.AutoPatch {return true}
 for _,call:=range x.ToolCalls {
  if call.CallID==callID {return call.Status=="pending" && call.AutoRunOnce && !call.ManualRetryOnly}
 }
 return false
}

func agentAutoPatchCandidate(x agentchat.Session) (string, bool) {
	if x.Owner != "local" || x.Archived || x.Status != "waiting_tool" {
		return "",false
	}
	if x.ProviderRun != nil {
		switch x.ProviderRun.Phase {
		case "prepared", "sending", "unknown":
			return "", false
		}
	}
	for _, call := range x.ToolCalls {
		switch call.Status {
		case "queuing", "queued", "dispatching", "running", "unknown":
			return "", false
		}
	}
	for _, call := range x.ToolCalls {
		if call.Name == "taskdeck_submit_patch" && call.AgentRunID == "" &&
			call.Status == "pending" && !call.FeedbackSent && call.FeedbackStatus == "" &&
			!call.ManualRetryOnly && (x.AutoPatch || call.AutoRunOnce) &&
			agentFeedbackCallIsCurrent(x, call.CallID) {
			return call.CallID, true
		}
	}
	return "", false
}
func (s *Server) autoPatchOne(ctx context.Context, store *agentchat.Store, id string) {
	if s.Config.SharedServerEnabled || ctx.Err()!=nil {return}
	// Do not hold the turn lock: the existing approval handler acquires it,
	// then records the QUEUING marker before the native file-side effect.
	x,err:=store.Get(id,"local")
	if err!=nil || x.Workspace!=s.Workspace {return}
	callID,ok:=agentAutoPatchCandidate(x)
	if !ok {return}
	if !s.agentLegacyPatchSchedulerAllowed(x, callID) {
		s.notePendingAutoPatchBlock(store,id,callID,"run_ownership_unresolved")
		return
	}
	body,err:=json.Marshal(map[string]any{
		"action":"approve","automatic":true,
		"confirm_execution":true,"expected_revision":x.Revision,
	})
	if err!=nil {return}
	req,err:=newAgentInternalToolRequest(ctx,http.MethodPost,"sessions",id,callID,"decision",bytes.NewReader(body))
	if err!=nil{
		s.notePendingAutoPatchBlock(store,id,callID,"invalid_internal_tool_request")
		return
	}
	req.Header.Set("Content-Type","application/json")
	w:=httptest.NewRecorder()
	s.agentChatToolDecisionAPI(w,req,id,callID)
	if w.Code!=http.StatusOK {
        // Do not repeat a refused one-shot approval every scheduler tick.
        release,locked:=s.lockAgentTurn("local",id)
        if locked {
          current,e:=store.Get(id,"local")
          if e==nil {
           for i:=range current.ToolCalls {
            if current.ToolCalls[i].CallID==callID && current.ToolCalls[i].Status=="pending" && current.ToolCalls[i].AutoRunOnce {
             current.ToolCalls[i].AutoRunOnce=false
             current.ToolCalls[i].SendAfterRetry=false
             current.ToolCalls[i].ManualRetryOnly=true
             _,_=store.Save(current,current.Revision)
            }
           }
          }
          release()
        }
		s.notePendingAutoPatchBlock(store,id,callID,"http_"+strconv.Itoa(w.Code))
		s.recordAgentDebugEvent("local",id,callID,"tool","tool.auto_patch_blocked",
			"AUTO_PATCH_FAILED","Auto Patch approval was refused; inspect pending state or exact native receipt")
	}
}

// Record only a stable, bounded reason while the same call is still pending.
// A refusal must not turn a QUEUING/UNKNOWN call back into a retryable proposal.
func (s *Server) notePendingAutoPatchBlock(store *agentchat.Store,id,callID,reason string) {
	release,ok:=s.lockAgentTurn("local",id)
	if !ok{return}
	defer release()
	x,err:=store.Get(id,"local")
	if err!=nil||x.Archived||x.Workspace!=s.agentOwnerWorkspace()||x.Status!="waiting_tool"{return}
	pending:=false
	for _,call:=range x.ToolCalls{
		if call.CallID==callID&&call.Status=="pending"&&!call.FeedbackSent&&call.FeedbackStatus==""{
			pending=true;break
		}
	}
	if !pending{return}
	for i:=len(x.Events)-1;i>=0;i--{
		e:=x.Events[i]
		if e.CallID==callID&&e.Kind=="tool_auto_patch_blocked"{
			if e.Detail==reason{return}
			break
		}
	}
	x.AppendEvent("tool_auto_patch_blocked",x.Status,callID,reason)
	_,_=store.Save(x,x.Revision)
}

// reconcileAgentSession adopts final evidence directly from the native
// Session Service while holding the same per-session lock used by approval,
// sync and feedback. It never starts, selects, cancels or repeats a patch.
func (s *Server) reconcileAgentSession(ctx context.Context, store *agentchat.Store, id string) {
	release, ok := s.lockAgentTurn("local", id)
	if !ok {
		return
	}
	defer release()
	x, err := store.Get(id, "local")
	if err != nil || x.Owner != "local" || x.Workspace != s.Workspace {
		return
	}
	changed := agentRecoverAcknowledgedCollection(&x)
	if !s.Config.SharedServerEnabled && !s.agentConversationRequiresRunContinuation(x.Owner,id) && agentRestoreStrandedToolStatus(&x){changed=true}
	if agentRestoreRejectedSession(&x, "") {changed=true}
	if agentParkInterruptedQueue(&x) { changed = true }
	for i, record := range x.ToolCalls {
		if ctx.Err() != nil {
			return
		}
		if record.Status != "running" && record.Status != "unknown" && record.Status != "dispatching" {
			continue
		}
		view := agentToolReconcileView{Record: record}
		s.agentReconcilePatchRecord(&view)
		if view.Changed {
			x.ToolCalls[i] = view.Record
			if view.Record.Status=="done" || view.Record.Status=="error" {x.Status="waiting_tool"}else if view.Record.Status=="unknown"{x.Status="tool_unknown"}
			x.AppendEvent("tool_final", view.Record.Status, record.CallID, "background_reconcile")
			changed = true
		}
	}
	if changed {
		_, _ = store.Save(x, x.Revision)
	}
}

// Local pre-egress storage failures are not provider retries. A persistent
// failure must not rebuild/stage the same payload and flood Debug every 3s.
// Keep owner grants untouched, retry automatically with bounded backoff,
// and let explicit/manual continuation bypass this process-local throttle.
type agentFeedbackPersistBackoffEntry struct {
 revision uint64
 callID string
 failures int
 next time.Time
}
type agentFeedbackPersistBackoff struct {
 mu sync.Mutex
 entries map[string]agentFeedbackPersistBackoffEntry
}
var agentFeedbackPersistFailures agentFeedbackPersistBackoff

func (b *agentFeedbackPersistBackoff) allowed(key string,revision uint64,callID string,now time.Time)bool{
 b.mu.Lock();defer b.mu.Unlock()
 e,ok:=b.entries[key]
 if !ok{return true}
 if e.revision!=revision||e.callID!=callID{delete(b.entries,key);return true}
 return !now.Before(e.next)
}
func (b *agentFeedbackPersistBackoff) failed(key string,revision uint64,callID string,now time.Time){
 b.mu.Lock();defer b.mu.Unlock()
 if b.entries==nil{b.entries=map[string]agentFeedbackPersistBackoffEntry{}}
 e,ok:=b.entries[key]
 if !ok&&len(b.entries)>=256{
  oldest:=""
  for k,v:=range b.entries{if oldest==""||v.next.Before(b.entries[oldest].next){oldest=k}}
  delete(b.entries,oldest)
 }
 if e.revision!=revision||e.callID!=callID{e=agentFeedbackPersistBackoffEntry{revision:revision,callID:callID}}
 if e.failures<4{e.failures++}
 e.next=now.Add(10*time.Second*time.Duration(1<<(e.failures-1)))
 b.entries[key]=e
}
func (b *agentFeedbackPersistBackoff) clear(key string){
 b.mu.Lock();defer b.mu.Unlock()
 delete(b.entries,key)
}

func (s *Server) autoFeedbackOne(ctx context.Context, store *agentchat.Store, id string) {
	release, ok := s.lockAgentTurn("local", id)
	if !ok {
		return
	}
	defer release()
	x, err := store.Get(id, "local")
	if err != nil || x.Archived || x.Owner != "local" {
		return
	}
	// Re-validate the candidate under the lock: another turn may have run.
	idx, still := agentAutoFeedbackCandidate(x)
	if !still || !s.agentLegacyPatchSchedulerAllowed(x, x.ToolCalls[idx].CallID) {
		return
	}
	// Consent must still be valid at the moment of egress.
	if s.Config.SharedServerEnabled || !agentFeedbackGrantForCall(x, x.ToolCalls[idx]) {
		return
	}
	backoffKey:=agentRequestKey(s.agentOwnerJournalRuntimeNamespace(),x.Owner,id)
	callID:=x.ToolCalls[idx].CallID
	if !agentFeedbackPersistFailures.allowed(backoffKey,x.Revision,callID,time.Now()){return}
	if _, err = s.agentDeliverToolResult(ctx, store, x, idx, true); err != nil {
		var sc agentContinueError
		if errors.As(err, &sc) && sc.status == 429 {
			return // transient admission pressure; a later pass retries safely
		}
		// Pre-egress failures need a visible reason; never claim delivery or
		// retry native execution. Post-egress failed/unknown is already durable.
		if errors.As(err,&sc){
			if strings.HasPrefix(sc.message,agentFeedbackPersistFailurePrefix){
				agentFeedbackPersistFailures.failed(backoffKey,x.Revision,callID,time.Now())
			}
			s.recordAgentDebugEvent("local",id,callID,"feedback","feedback.admission_blocked","AUTO_FEEDBACK_BLOCKED",sc.message)
		}
	}else{
		agentFeedbackPersistFailures.clear(backoffKey)
	}
}

// An AutoFeedback turn may run hundreds of Collections or await an unlimited
// provider retry for hours or days. Never hold the sole scheduler goroutine
// inside that turn: other conversations must still be reconciled and resumed.

const agentAutoFeedbackWorkerLimit = 4

// Keep process-local fairness cursors bounded even if TaskDeck opens many
// workspaces over multiple days. This is not a distributed scheduler lease.
const maxAgentAutoFeedbackCursorScopes = 128

// Pending scopes are refreshed by their existing three-second scheduler
// polls. A scope that stops polling must not block all other work indefinitely.
const agentAutoFeedbackPendingScopeTTL = 6 * agentAutoFeedbackPoll

type agentAutoFeedbackWorkerPool struct {
 mu sync.Mutex
 active map[string]struct{}
 lastAdmitted map[string]string
 cursorOrder []string
 // Global, process-local workspace round robin. A scope appears here only
 // while it has eligible sessions not already occupying a worker.
 pendingScopes map[string]time.Time
 lastAdmittedScope string
}

var agentAutoFeedbackWorkers = agentAutoFeedbackWorkerPool{active: map[string]struct{}{}}

// Native-only workers must not compete with long provider retry loops.
// They never deliver feedback or issue a provider request.
var agentAutoPatchWorkers = agentAutoFeedbackWorkerPool{active: map[string]struct{}{}}

func (p *agentAutoFeedbackWorkerPool) acquire(key string) bool {
 p.mu.Lock()
 defer p.mu.Unlock()
 if p.active==nil{p.active=map[string]struct{}{}}
 if _,exists:=p.active[key];exists||len(p.active)>=agentAutoFeedbackWorkerLimit{return false}
 p.active[key]=struct{}{}
 return true
}

func (p *agentAutoFeedbackWorkerPool) release(key string) {
 p.mu.Lock()
 delete(p.active,key)
 p.mu.Unlock()
}

// acquireFairBatch provides two-level process-local fairness: workspaces
// alternate for free slots, and sessions alternate within each workspace.
// Calls may arrive from independent workspace scheduler goroutines. A waiting
// scope gets a turn on its next poll; an aggressively polling scope cannot
// repeatedly take its reserved turn. This is not a durable cross-daemon queue.
func (p *agentAutoFeedbackWorkerPool) acquireFairBatch(scope string,candidates []string)[]string{
 if scope==""{return nil}
 ids:=append([]string(nil),candidates...)
 sort.Strings(ids)
 p.mu.Lock()
 defer p.mu.Unlock()
 if p.active==nil{p.active=map[string]struct{}{}}
 if p.lastAdmitted==nil{p.lastAdmitted=map[string]string{}}
 if p.pendingScopes==nil{p.pendingScopes=map[string]time.Time{}}
 now:=time.Now()
 for name,seen:=range p.pendingScopes{
  if now.Sub(seen)>agentAutoFeedbackPendingScopeTTL{delete(p.pendingScopes,name)}
 }
 // Never register a scope whose only eligible conversations already have
 // in-flight workers. An empty poll explicitly clears a stale waiter.
 ready:=false
 for _,id:=range ids{
  if _,busy:=p.active[scope+":"+id];!busy{ready=true;break}
 }
 if !ready{
  delete(p.pendingScopes,scope)
  return nil
 }
 if _,exists:=p.pendingScopes[scope];!exists&&len(p.pendingScopes)>=maxAgentAutoFeedbackCursorScopes{
  // Bound memory. Prefer dropping the stalest waiting scope; it can
  // re-register on its next normal scheduler tick.
  oldest:=""
  var oldestAt time.Time
  for name,seen:=range p.pendingScopes{
   if oldest==""||seen.Before(oldestAt)||(seen.Equal(oldestAt)&&name<oldest){
    oldest=name;oldestAt=seen
   }
  }
  delete(p.pendingScopes,oldest)
 }
 p.pendingScopes[scope]=now
 if len(p.active)>=agentAutoFeedbackWorkerLimit{return nil}

 // Admit the lexicographically next waiting workspace after the last
 // successful allocation. Busy/updated-first Store.List order is irrelevant.
 scopes:=make([]string,0,len(p.pendingScopes))
 for name:=range p.pendingScopes{scopes=append(scopes,name)}
 sort.Strings(scopes)
 next:=sort.Search(len(scopes),func(i int)bool{return scopes[i]>p.lastAdmittedScope})
 if next==len(scopes){next=0}
 if scopes[next]!=scope{return nil}

 last:=p.lastAdmitted[scope]
 first:=sort.Search(len(ids),func(i int)bool{return ids[i]>last})
 capacity:=agentAutoFeedbackWorkerLimit-len(p.active)
 // When other workspaces are waiting, reserve at most one worker this
 // turn. Another workspace receives the next available slot on its poll.
 if len(scopes)>1&&capacity>1{capacity=1}
 reserved:=make([]string,0,capacity)
 for i:=0;i<len(ids)&&len(reserved)<capacity;i++{
  id:=ids[(first+i)%len(ids)]
  key:=scope+":"+id
  if _,running:=p.active[key];running{continue}
  p.active[key]=struct{}{}
  reserved=append(reserved,id)
  if _,known:=p.lastAdmitted[scope];!known{
   if len(p.cursorOrder)>=maxAgentAutoFeedbackCursorScopes{
    oldest:=p.cursorOrder[0]
    delete(p.lastAdmitted,oldest)
    p.cursorOrder=p.cursorOrder[1:]
   }
   p.cursorOrder=append(p.cursorOrder,scope)
  }
  p.lastAdmitted[scope]=id
  p.lastAdmittedScope=scope
 }
 // Do not let an exhausted scope monopolize the global turn. The next
 // poll will register it again if a worker completes and work remains.
 stillWaiting:=false
 for _,id:=range ids{
  if _,busy:=p.active[scope+":"+id];!busy{stillWaiting=true;break}
 }
 if !stillWaiting{delete(p.pendingScopes,scope)}
 return reserved
}

func (s *Server) scheduleAgentAutoFeedback(ctx context.Context) {
 if s==nil||s.Workspace==""||ctx.Err()!=nil{return}
 store,err:=s.agentChatStore()
 if err!=nil{return}
 sessions,err:=store.List("local")
 if err!=nil{return}
 eligible:=make([]string,0,len(sessions))
 patchEligible:=make([]string,0,len(sessions))
 for _,sess:=range sessions{
  if ctx.Err()!=nil{return}
  if _,ok:=agentAutoPatchCandidate(sess);ok && !s.Config.SharedServerEnabled {
   // Ownership is revalidated in the native lane; persist a bounded
   // refusal reason there if the ledger is unavailable or ambiguous.
   patchEligible=append(patchEligible,sess.ID)
   // No provider worker is needed while this proposal is pending.
   continue
  }
  if agentAutoFeedbackNeedsWork(sess)||agentMessageQueueNeedsWork(store,sess)||s.cerStandingHasSession(sess){eligible=append(eligible,sess.ID)}
 }
 scope:=aiWorkspaceHash(s.Workspace)+":local"
 for _,id:=range agentAutoPatchWorkers.acquireFairBatch(scope,patchEligible){
  key:=scope+":"+id
  if ctx.Err()!=nil{agentAutoPatchWorkers.release(key);continue}
  go func(id,key string){
   defer agentAutoPatchWorkers.release(key)
   s.autoPatchOne(ctx,store,id)
  }(id,key)
 }
 reserved:=agentAutoFeedbackWorkers.acquireFairBatch(scope,eligible)
 for _,id:=range reserved{
  key:=scope+":"+id
  if ctx.Err()!=nil{
   agentAutoFeedbackWorkers.release(key)
   continue
  }
  go func(id,key string){
   defer agentAutoFeedbackWorkers.release(key)
   s.processAgentAutoFeedbackSession(ctx,store,id)
  }(id,key)
 }
}

// startAgentAutoFeedback keeps polling even if another session's verified
// Patch feedback is awaiting hours of read-only Collection work. Worker
// concurrency is bounded and duplicate scheduling is forbidden.
func (s *Server) startAgentAutoFeedback(ctx context.Context) {
	ticker := time.NewTicker(agentAutoFeedbackPoll)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.scheduleAgentAutoFeedback(ctx)
		}
	}
}
