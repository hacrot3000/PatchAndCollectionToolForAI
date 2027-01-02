package server

import (
 "encoding/json"
 "net/http"
 "path/filepath"
 "sort"
 "strings"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

// One owner-scoped, read-only diagnostic bundle. No prompts, file contents,
// API keys, headers, raw payload or executable Patch code is included.
// The durable session journal is included even when the daemon's recent
// in-memory provider traces have expired or were reset by a restart.
func (s *Server) agentChatDebugReportAPI(w http.ResponseWriter, r *http.Request) {
 w.Header().Set("Cache-Control","no-store")
 if r.Method!=http.MethodGet {
  http.Error(w,"method not allowed",http.StatusMethodNotAllowed);return
 }
 if !s.requireSharedActionPermission(w,r,"settings.read","agent.debug.read","agent_debug") {return}
 if !s.agentSharedChatPrincipalAllowed(w,r){return}
 owner:=aiPlanOwner(r)
 debugOwner,scopeErr:=s.agentDebugOwnerKey(owner);if scopeErr!=nil{http.Error(w,"debug scope unavailable",503);return}
 marker,resetErr:=s.readAgentDebugClearMarker(owner)
 if resetErr!=nil {
  http.Error(w,"AI Debug reset marker unavailable",500)
  return
 }
 report:=map[string]any{
  "format":"taskdeck.agent.debug.report.v1",
  "generated_at":time.Now().UTC(),
  "capture_mode":"automatic_safe_metadata",
  "security":"No API keys, authorization headers, request/response bodies, prompts or Patch Python are copied.",
  "workspace_name":filepath.Base(s.Workspace),
  "trace_retention":"In-memory provider traces are bounded; canonical session events remain durable but old debug summaries can be hidden by Clear history.",
 }
 if !marker.At.IsZero(){
  report["cleared_at"]=marker.At
  report["debug_window"]="after_clear"
  report["diagnostic_scope"]="Only new AI Debug data since Clear history. Original conversation/patch journals are not deleted."
 }
 store:=s.debugStore()
 store.mu.Lock()
 o:=store.owner(debugOwner)
 store.pruneLocked(o,time.Now())
 traces:=make([]agentDebugTrace,0,len(o.Traces))
 for _,entry:=range o.Traces {
  if !marker.At.IsZero() && !entry.CreatedAt.After(marker.At){continue}
  trace:=*entry
  trace.payload=agentDebugPayload{}
  trace.Events=append([]agentDebugEvent(nil),entry.Events...)
  traces=append(traces,trace)
 }
 store.mu.Unlock()
 // Ordering is stable so a copied report is easy to correlate with an
 // error's trace ID and with the durable session journal.
 sort.Slice(traces,func(i,j int)bool{return traces[i].CreatedAt.Before(traces[j].CreatedAt)})
 report["provider_traces"]=traces
 report["provider_trace_count"]=len(traces)
 report["traces_truncated"]=len(traces)>=agentDebugMaxTraces
 journal,err:=s.agentChatStore()
 if err!=nil{
  report["journal_error"]="Unable to open the scoped Agent session journal"
 }else{
  sessions,listErr:=journal.List(owner)
  if listErr!=nil{
   report["journal_error"]="Unable to read the scoped Agent session journal"
  }else{
   unifiedRuns,runErr:=s.agentDebugUnifiedRuns(owner,sessions,marker.At)
   if runErr!=nil{report["unified_run_error"]="Unable to read scoped Unified run metadata"}
		// Clear hides historical diagnostics, not the current operational blocker.
		// Export bounded current state only, no pre-clear events or content.
		blocked:=make([]map[string]any,0,16)
		for _,x:=range sessions{
		 if x.Archived||len(blocked)>=16||(x.Status!="tool_unknown"&&x.Status!="waiting_tool"&&x.Status!="tool_queuing"){continue}
		 row:=map[string]any{"session_id":x.ID,"status":x.Status,"revision":x.Revision,"auto_collection":x.AutoCollection==nil||*x.AutoCollection,"auto_execute_collection":x.AutoExecuteCollection,"auto_patch":x.AutoPatch,"auto_feedback":x.AutoFeedback,"safe_status_recovery_available":agentStrandedToolStatus(x)!=""}
		 if x.ProviderRun!=nil{row["provider_phase"]=x.ProviderRun.Phase}
		 active:=make([]map[string]any,0,8)
		 for i:=len(x.ToolCalls)-1;i>=0&&len(active)<8;i--{c:=x.ToolCalls[i]
		  if c.FeedbackSent{continue}
		  active=append(active,map[string]any{"call_id":c.CallID,"status":c.Status,"feedback_status":c.FeedbackStatus,"has_queue_receipt":c.QueuePath!=""&&len(c.PackageSHA256)==64,"has_native_session":c.PatchSessionID!="","has_run_id":c.RunID!="","has_saved_result":c.Result!=""})
		 }
		 row["pending_tool_state"]=active;blocked=append(blocked,row)
		}
		if len(blocked)>0{report["current_blockers"]=blocked;report["current_blockers_scope"]="Current operational state only; not historical events after Clear."}
   visible:=make([]agentchat.Session,0,len(sessions))
   // Attempt sidecars advance independently from the session CAS. A live
   // retry after Clear must be visible even without a new journal event.
   freshAttempts:=map[string]*agentchat.ProviderAttemptAudit{}
   activity:=map[string]time.Time{}
   for _,sess:=range sessions {
    activity[sess.ID]=sess.UpdatedAt
    runs:=unifiedRuns[sess.ID]
    if len(runs)>0&&runs[0].UpdatedAt.After(activity[sess.ID]){activity[sess.ID]=runs[0].UpdatedAt}
    if !marker.At.IsZero() && !sess.UpdatedAt.After(marker.At){
     if sess.ProviderRun!=nil&&sess.ProviderRun.Phase=="sending"{
      audit,e:=journal.ProviderAttempts(sess.ID,owner)
      if e==nil&&audit!=nil&&audit.RunID==sess.ProviderRun.ID&&len(audit.Attempts)>0{
       last:=audit.Attempts[len(audit.Attempts)-1].RecordedAt
       if last.After(marker.At){
        freshAttempts[sess.ID]=audit
        if last.After(activity[sess.ID]){activity[sess.ID]=last}
       }
      }
     }
     if !activity[sess.ID].After(marker.At){continue}
    }
    visible=append(visible,sess)
   }
   sort.SliceStable(visible,func(i,j int)bool{return activity[visible[i].ID].After(activity[visible[j].ID])})
   limit:=len(visible)
   if limit>32{limit=32;report["sessions_truncated"]=true}
   out:=make([]map[string]any,0,limit)
   for _,sess:=range visible[:limit] {
    continuationDiagnostic:=agentSafeContinuationDiagnostic(sess)
    continuationDiagnostic["shared_server_mode"]=s.Config.SharedServerEnabled
    continuationDiagnostic["workspace_matches"]=sess.Workspace==s.Workspace
    continuationDiagnostic["run_history_fence"]=s.agentConversationRequiresRunContinuation(sess.Owner,sess.ID)
    continuationDiagnostic["database_unknown_fence"]=agentDBUnconfirmedSinceOwnerMessage(sess)
    feedbackDiagnostic:=agentAutoFeedbackDiagnostic(sess)
    // Current objective counters are cumulative; do not expose a pre-clear
    // aggregate as if it were fresh debug data.
    _,preClear:=marker.Sessions[sess.ID]
    var progress *agentchat.CollectionProgressView
    if !preClear{progress=agentchat.CollectionProgressViewForSession(sess)}
    var providerRun map[string]any
    var attempts []agentchat.ProviderAttempt
    if run:=sess.ProviderRun;run!=nil{
     freshRun:=marker.At.IsZero()||run.CreatedAt.After(marker.At)
     audit:=freshAttempts[sess.ID]
     var e error
     if audit==nil{audit,e=journal.ProviderAttempts(sess.ID,owner)}
     matched:=e==nil&&audit!=nil&&audit.RunID==run.ID
     if matched{
      for _,a:=range audit.Attempts{if marker.At.IsZero()||a.RecordedAt.After(marker.At){attempts=append(attempts,a)}}
     }
     if freshRun||len(attempts)>0{
      providerRun=map[string]any{"run_id":run.ID,"kind":run.Kind,"phase":run.Phase,"call_id":run.CallID,"payload_sha256":run.PayloadSHA256,"created_at":run.CreatedAt,"updated_at":run.UpdatedAt}
      if matched{
       providerRun["attempts_truncated"]=audit.Truncated
       if freshRun{providerRun["attempt_total"]=audit.Total}else{
        providerRun["attempt_scope"]="after_clear"
        providerRun["visible_attempt_count"]=len(attempts)
       }
      }else if e!=nil{providerRun["attempt_integrity_error"]=true}
     }
    }
    if cursor,seen:=marker.Sessions[sess.ID];seen && !marker.At.IsZero(){
     // Existing sessions remain operational after clear. Expose only the
     // new journal tail; earlier history/tool metadata stays in the
     // canonical file, but no longer clutters this debug report.
     sess=agentDebugAfterClearSession(sess,cursor,marker.At)
    }
    // Transcript summaries preserve ordering and tool IDs without sending
    // potentially sensitive prompts or generated source code to clipboard.
    hist:=make([]map[string]any,0,len(sess.History))
    for _,h:=range sess.History {
     if len(hist)>=256{break}
     item:=map[string]any{"type":h.Type}
     if h.CallID!=""{item["call_id"]=h.CallID}
     if h.Name!=""{item["tool_name"]=h.Name}
     if h.Content!=""{item["content_bytes"]=len(h.Content);item["content_sha256"]=agentchat.BodyDigest([]byte(h.Content))}
     if h.Arguments!=""{item["arguments_bytes"]=len(h.Arguments);item["arguments_sha256"]=agentchat.BodyDigest([]byte(h.Arguments))}
     hist=append(hist,item)
    }
    calls:=make([]map[string]any,0,len(sess.ToolCalls))
    for _,call:=range sess.ToolCalls{
     item:=map[string]any{
      "call_id":call.CallID,"name":call.Name,"status":call.Status,
      "model_turn_id":call.ModelTurnID,"text_fallback":call.TextFallback,
      "arguments_sha256":call.ArgumentsSHA256,"package_sha256":call.PackageSHA256,
      "package_size":call.PackageSize,"patch_session_id":call.PatchSessionID,
      "prompt_id":call.PromptID,"selected_index":call.SelectedIndex,
      "run_id":call.RunID,"feedback_status":call.FeedbackStatus,
      "feedback_sent":call.FeedbackSent,
      "historical_unconfirmed":agentchat.HistoricalUnconfirmedFeedback(sess,call),
     }
     if call.Result!="" {
      var parsed any
      if json.Unmarshal([]byte(call.Result),&parsed)==nil {
       // Native Patch result is already bounded and sanitized by the
       // protocol adapter, but explicitly remove stdout/free-text fields.
       if obj,ok:=parsed.(map[string]any);ok {
        item["result_metadata"]=agentSafeDebugPatchMetadata(obj)
        item["result_size"]=len(call.Result)
        item["result_sha256"]=agentchat.BodyDigest([]byte(call.Result))
       }
      }else {item["result_size"]=len(call.Result)}
     }
     calls=append(calls,item)
    }
    // Scope aggregates can include pre-clear usage; do not present them
    // as fresh observations after a Clear. Bounded journal/trace metrics
    // below use the already-filtered window.
    var usage *agentchat.ContextUsageView
    usageState:="unavailable"
    if preClear{usageState="hidden_after_clear"}else if v,e:=journal.ReadContextUsageView(sess.ID,owner,sess.Revision);e==nil&&v!=nil{usage=v;usageState="observed_scope"}
    out=append(out,map[string]any{
     "id":sess.ID,"status":sess.Status,"revision":sess.Revision,
     "provider_id":sess.ProviderID,"model_id":sess.ModelID,
     "mode":sess.Mode,"project_id":sess.ProjectID,
     "created_at":sess.CreatedAt,"updated_at":sess.UpdatedAt,
     "last_request_status":sess.LastRequestCode,
     "last_request_digest":sess.LastRequestSHA,
     "event_seq":sess.EventSeq,"events":agentSafeDebugJournalEvents(sess.Events),
     "collection_progress":progress,"provider_run":providerRun,"provider_attempts":attempts,
     "unified_runs":unifiedRuns[sess.ID],
     "history_items":hist,"history_item_count":len(sess.History),
     "tool_calls":calls,"auto_feedback_diagnostic":feedbackDiagnostic,
     "tool_reliability":agentToolReliability(sess.History),
     "context_metrics":agentContextMetrics(sess,traces,marker.At),
     "context_usage":usage,"context_usage_state":usageState,
     "unified_context_usage":agentUnifiedContextUsage(sess.ID,traces,marker.At),
     "continuation_diagnostic":continuationDiagnostic,
    })
   }
   report["sessions"]=out
   report["session_count"]=len(out)
  }
 }
 if len(traces)==0 {
  if !marker.At.IsZero(){
   report["diagnostic_note"]="No new provider traces since AI Debug was cleared. Inspect current_blockers for tool-state admission failures before provider egress."
  }else{
   report["diagnostic_note"]="No in-memory provider traces available. Durable Agent session transitions appear under sessions; reproduce the failure to capture new provider HTTP diagnostics."
  }
 }
 // Limit the scope of the report to a single user's current project; avoid
 // embedding raw HTTP payload, workstation paths or unknown provider bodies.
 b,err:=agentEncodeSafeDebugReport(report)
 if err!=nil{http.Error(w,"cannot encode safe report",500);return}
 if len(b)>agentDebugReportMaxBytes{
  http.Error(w,"debug report exceeds bounded safe export limit",413);return
 }
 // The response is safe, complete within explicitly declared retention/size
 // caps, and does not depend on any capture toggle or selected UI trace.
 w.Header().Set("Content-Type","application/json; charset=utf-8")
 _,_=w.Write(b)
}

// Compile-time marker for the server's Agent journal schema referenced by the
// report. Kept intentionally independent of a provider or Patch execution.
var _=strings.TrimSpace


// Report scheduler state without exporting model-generated next actions,
// checkpoint paths or any other prompt/response content. Evaluate before the
// debug Clear history cursor removes canonical receipt/history entries.
func agentSafeContinuationDiagnostic(x agentchat.Session)map[string]any{
 out:=map[string]any{
  "auto_continue_text":x.AutoContinueText,
  "standalone_eligible":agentchat.StandaloneAutoContinueCandidate(x),
  "unconfirmed_turn_continuation":agentchat.UnconfirmedTurnContinuation(x),
  "unknown_collection_recheck":agentchat.UnknownCollectionProgressRecheck(x),
  "native_observation_unknown_recheck":agentchat.NativeObservationUnknownRecheck(x),
  "status_check_collection_recovery":agentchat.StatusCheckCollectionRecovery(x),
  "status_check_format_recovery":agentchat.StatusCheckFormatRecoveryReason(x)=="ready",
  "status_check_format_recovery_reason":agentchat.StatusCheckFormatRecoveryReason(x),
  "rejected_message_retry_state":agentRejectedMessageResumeState(x,time.Now().UTC()),
  "unknown_patch_correction_recheck":agentchat.UnknownPatchCorrectionRecheck(x),
  "retired_patch_blocker_recheck":agentchat.RetiredPatchBlockerRecheck(x),
  "ambiguous_blocker_recheck":agentchat.AmbiguousBlockerRecheck(x),
  "acknowledged_success_ambiguous_recheck":agentchat.AcknowledgedSuccessAmbiguousRecheck(x),
  "native_observation_ambiguous_recheck":agentchat.NativeObservationAmbiguousRecheck(x),
  "provider_acknowledgement_independent_of_native_status":true,
  "task_plan_present":x.TaskPlan!=nil,
 }
 sourceChanges:=map[string]bool{}
 for _,ev:=range x.Events{
  if ev.Kind=="native_source_change_verified"&&ev.CallID!=""&&ev.Detail!=""&&ev.Status=="done"{sourceChanges[ev.CallID+":"+ev.Detail]=true}
 }
 out["retained_verified_native_source_changes"]=len(sourceChanges)
 out["verified_progress_kind"]="accepted_objective_evidence_not_native_execution"
 out["status_only_turn"]=agentchat.StandaloneStatusCheckTurn(x)
 if c:=agentchat.EffectiveTurnContinuation(x);c!=nil{
  out["disposition"]=c.Disposition
  if x.Continuation!=nil&&x.Continuation.Disposition!=c.Disposition{out["stored_disposition"]=x.Continuation.Disposition;out["metadata_reclassified"]=true}
  switch c.Reason{
  case "model_progress_metadata_unverified","model_blocker_unverified","ambiguous_blocker_report","incomplete_progress_report","next_action_in_report","model_completion_claim_unverified","unknown_model_turn","unfinished_action_announcement","stalled_without_verified_work","nonretryable_admission_failure":
   out["reason"]=c.Reason
  default:
   out["reason"]="other_or_unavailable"
  }
  out["has_next_action"]=c.NextAction!=""
  out["no_progress_turns"]=c.NoProgressTurns
  out["repeated_turns"]=c.RepeatedTurns
  out["response_digest"]=c.ResponseDigest
 }else{out["disposition"]="not_recorded"}
 return out
}


// Details in old journals may contain arbitrary native error text or
// provider-generated content. Export only exact known transition reasons,
// plus byte count/digest for everything else; preserve the canonical entry.
// History/ToolCalls use rolling archives: their current slice indices are
// not monotonic across Clear Debug. New journal events have monotonic
// sequence numbers and bind exact call IDs. Keep the existing suffix for
// non-call entries and union exact after-clear call activity; never restore
// arbitrary archived content or expose a call without fresh activity.
func agentDebugAfterClearSession(sess agentchat.Session,cursor agentDebugClearCursor,at time.Time)agentchat.Session{
 events:=make([]agentchat.SessionEvent,0,len(sess.Events))
 active:=map[string]bool{}
 for _,event:=range sess.Events{
  if event.Seq<=cursor.EventSeq||!event.At.After(at){continue}
  events=append(events,event)
  if event.CallID!=""{active[event.CallID]=true}
 }
 history:=make([]agentchat.HistoryItem,0,len(sess.History))
 for i,h:=range sess.History{
  if i>=cursor.HistoryItems||(h.CallID!=""&&active[h.CallID]){history=append(history,h)}
 }
 calls:=make([]agentchat.ToolCallRecord,0,len(sess.ToolCalls))
 for i,c:=range sess.ToolCalls{
  if i>=cursor.ToolCalls||active[c.CallID]{calls=append(calls,c)}
 }
 sess.Events=events;sess.History=history;sess.ToolCalls=calls
 return sess
}

func agentSafeDebugJournalEvents(events []agentchat.SessionEvent)[]map[string]any{
 out:=make([]map[string]any,0,len(events))
 for _,e:=range events{
  row:=map[string]any{"seq":e.Seq,"at":e.At,"kind":e.Kind,"status":e.Status,"call_id":e.CallID,"history_index":e.HistoryIndex}
  if e.Detail!=""{
   switch e.Detail{
   case "multiple_tool_calls","CATALOG_UNAVAILABLE","uce_pre_queue_denial","uce_invalid_arguments","uce_final_payload_denial","uce_final_reference_denial","status_only_response","durable_native_retirement_and_archive","native_registry_and_archive","native_sha_bound_retirement","native_retirement_refused","PASS","REJECTED","UNKNOWN","DB_WRITE_UNCONFIRMED","DB_WRITE_TIMEOUT","DB_WRITE_CANCELLED","DB_WRITE_TRANSPORT_UNCONFIRMED","DB_ADAPTER_ERROR_UNCLASSIFIED","DB_PERMISSION_REQUIRED","DB_PROFILE_UNAVAILABLE","DB_CONNECTION_FAILED","INVALID_PAYLOAD","INVALID_MUTATION","READ_ONLY","TRANSACTION_ACTIVE","AGENT_DATABASE_SCOPE","AGENT_DATABASE_TRANSACTION","AGENT_DATABASE_METADATA_VISIBILITY","AGENT_DATABASE_METADATA_LOCK","AGENT_DATABASE_BASE_TABLE_REQUIRED","AGENT_DATABASE_METADATA_UNVERIFIED","AGENT_DATABASE_INDIRECT_WRITE","AGENT_DATABASE_TRIGGER_UNSAFE","AGENT_DATABASE_FK_CASCADE","AGENT_DATABASE_ROLLED_BACK","DB_BATCH_UNSUPPORTED","AGENT_DATABASE_ROW_IDENTITY","AGENT_DATABASE_INVALID_MUTATION","AGENT_DATABASE_INTERRUPTED","AGENT_DATABASE_MUTATION_FAILED","AGENT_DATABASE_ROW_NOT_CHANGED","AGENT_DATABASE_RESULT_INVALID","AGENT_DATABASE_COMMIT_UNKNOWN","INTERNAL_ERROR","RESULT_FAILED","CANCELED","assess_readiness","bound_next_scope","repeated_verified_evidence","recovery_budget_exhausted","recovery_not_authorized","recovery_already_recorded","user_stopped","provider_egress_unresolved","canonical_call_output_pending","invalid_recovery_state","collection_context_checkpoint","local_request_not_prepared","provider_acknowledgement_unconfirmed","provider_egress_after_restart_unknown","acknowledged_response_local_processing_interrupted","provider_response_save_failed","provider_response_not_saved","orphaned_provider_run","collection_continuation","database_write_unconfirmed","collection_cancelled","queue_outcome_unconfirmed","native_patch_tool_collect","message","feedback","collection","prepared_only","recovered_pre_egress","background_reconcile":
    row["detail"]=e.Detail
   default:
    // Only exact known UCE enums on the dedicated server event.
    if e.Kind=="uce_denial_diagnostic"{
     raw,_:=json.Marshal(map[string]string{"reason_code":e.Detail})
     if code:=agentUCEDenialCode(string(raw));code!=""&&code==e.Detail{
      row["uce_code"]=code
     }else{row["detail_bytes"]=len(e.Detail);row["detail_sha256"]=agentchat.BodyDigest([]byte(e.Detail))}
    }else{row["detail_bytes"]=len(e.Detail);row["detail_sha256"]=agentchat.BodyDigest([]byte(e.Detail))}

   }
  }
  out=append(out,row)
 }
 return out
}

// Never copy unknown JSON keys or nested result structures, even if the
// native receipt was valid. This export is metadata, not an evidence reader.
func agentSafeDebugPatchMetadata(obj map[string]any)map[string]any{
 out:=map[string]any{}
 for _,k:=range []string{"rc","item_index"}{if v,ok:=obj[k].(float64);ok&&v>=-1000000&&v<=1000000{out[k]=v}}
 for _,k:=range []string{"patch_executed","patch_queued","project_unchanged","automatic_retry","manual_execution","evidence_verified","partial_evidence_available"}{if v,ok:=obj[k].(bool);ok{out[k]=v}}
 for _,k:=range []string{"status","mutation_state","source","reason_code"}{
  v,_:=obj[k].(string)
  switch v{
  case "PASS","FAIL","FAILED","INCOMPLETE","PREFLIGHT_FAIL","SKIPPED_DUPLICATE_LOCAL","REJECTED","UNKNOWN","UNCHANGED","CHANGED","native_patch_history","native_patch_history_manual","native_patch_tool_collect","PATCH_APPROVAL_STALE","INVALID_PATCH_ARGUMENTS","UNSUPPORTED_TOOL","MULTIPLE_TOOL_CALLS","UCE_INVALID":out[k]=v
  }
 }
 // UCE diagnostics are fixed server codes. Do not export ref IDs, paths,
 // source excerpts or free-form repair instructions from the receipt.
 if obj["reason_code"]=="UCE_INVALID"{
  if message,ok:=obj["message"].(string);ok{
   code:=strings.Fields(message)
   if len(code)>0{
    c:=strings.TrimSuffix(strings.TrimPrefix(code[0],"code="),":")
    switch c{case "UCE_UNSEEN","UCE_REF_EXPIRED","UCE_BAD_REF","UCE_SCOPE","UCE_DRIFT","UCE_SYNTAX","UCE_UNKNOWN_OP","UCE_LIMIT","UCE_UNSUPPORTED","UCE_CONFLICT","UCE_COMMAND_DENIED","UCE_SYNTAX_REGRESSION","UCE_NO_CHANGE","UCE_BOUNDARY_ECHO","UCE_STALE_CANDIDATE","UCE_PREDECESSOR","UCE_ENVELOPE_SIZE","UCE_ENVELOPE_OBJECT","UCE_ENVELOPE_FIELD","UCE_ENVELOPE_STRING":out["uce_code"]=c}
   }
  }
 }
 return out
}


const agentDebugReportMaxBytes=2<<20

// Prefer a readable report, then compact JSON without loss. If the combined
// bounded journal/trace sets still exceed the cap, omit oldest whole traces
// and sessions, explicitly reporting omissions. Keep at least the latest
// trace and latest session; never silently alter a canonical journal.
func agentEncodeSafeDebugReport(report map[string]any)([]byte,error){
 b,err:=json.MarshalIndent(report,"","  ")
 if err!=nil||len(b)<=agentDebugReportMaxBytes{return b,err}
 report["compact_encoding"]=true
 b,err=json.Marshal(report)
 if err!=nil||len(b)<=agentDebugReportMaxBytes{return b,err}
 traces,_:=report["provider_traces"].([]agentDebugTrace)
 sessions,_:=report["sessions"].([]map[string]any)
 omittedTraces,omittedSessions:=0,0
 for len(b)>agentDebugReportMaxBytes&&(len(traces)>1||len(sessions)>1){
  // Alternate the two domains, retaining recent evidence from both.
  if len(traces)>1&&(len(sessions)<=1||omittedTraces<=omittedSessions){
   traces=traces[1:];omittedTraces++
   report["provider_traces"]=traces
   report["provider_trace_count"]=len(traces)
   report["traces_truncated"]=true
   report["omitted_oldest_traces"]=omittedTraces
  }else{
   sessions=sessions[:len(sessions)-1];omittedSessions++
   report["sessions"]=sessions
   report["session_count"]=len(sessions)
   report["sessions_truncated"]=true
   report["omitted_oldest_sessions"]=omittedSessions
  }
  report["diagnostic_note"]="Safe report exceeded 2 MiB; older whole diagnostic traces or session summaries were omitted. The latest evidence in each available domain remains; canonical journals are unchanged."
  b,err=json.Marshal(report)
  if err!=nil{return nil,err}
 }
 return b,nil
}
