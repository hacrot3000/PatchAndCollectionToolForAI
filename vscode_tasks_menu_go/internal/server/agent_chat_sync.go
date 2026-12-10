package server

import (
 "time"
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/identity"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
 "encoding/json"
	"bletonfc/vscode_tasks_menu/internal/session"
)

// Explicit POST reconciliation is intentional. It reads authoritative native
// protocol evidence and atomically updates the local durable tool ledger.
// GET session remains side-effect-free.
func (s *Server) agentChatSyncAPI(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	owner := aiPlanOwner(r)
	release, ok := s.lockAgentTurn(owner, id)
	if !ok {
		http.Error(w, "Agent session is busy", 409)
		return
	}
	defer release()
	store, err := s.agentChatStore()
	if err != nil {
		http.Error(w, "agent journal unavailable", 500)
		return
	}
	x, err := store.Get(id, owner)
	if errors.Is(err, agentchat.ErrNotFound) {
		http.Error(w, "Agent session not found", 404)
		return
	}
	if err != nil {
		http.Error(w, "agent journal unavailable", 500)
		return
	}
	if x.Workspace != s.agentOwnerWorkspace() {
		http.Error(w, "workspace mismatch", 403)
		return
	}
	if failure:=s.agentResponseRecoveryFailureFor(x);failure!=nil&&time.Now().Before(failure.NextAt){
		http.Error(w, "Local response recovery blocked ("+failure.Code+"); retry deferred", http.StatusConflict)
		return
	}
	if recovered, handled, recoveryErr := s.recoverAgentReceivedResponseLocked(store, x, true); handled {
		if recoveryErr != nil {
			http.Error(w, "Local response recovery failed ("+agentchat.ProviderResponseSaveErrorCode(recoveryErr)+")", 409)
			return
		}
		x = recovered
	}
	// The same turn lease used by approval is held. A leftover QUEUING
	// marker cannot still be owned by a live approval handler.
	changed := agentRecoverConfirmedMessageRejection(store, &x)
	if agentRecoverAcknowledgedCollection(&x){changed=true}
	if !s.agentConversationRequiresRunContinuation(owner, id) {
		if !s.Config.SharedServerEnabled && agentRestoreStrandedToolStatus(&x){changed=true}
		if agentRestoreRejectedSession(&x, "") {
			changed = true
		}
	}
	if agentParkInterruptedQueue(&x) {
		changed = true
	}
	for i, record := range x.ToolCalls {
        if s.Config.SharedServerEnabled && (record.Status=="done"||record.Status=="error"){
            if intent,final,ok:=s.boundSharedAgentFinal(owner,id,record);ok{
                s.captureSharedAgentHistory(intent,final)
            }
        }
		if (record.Status != "running" && record.Status != "unknown" && record.Status != "dispatching") || record.PatchSessionID == "" {
			continue
		}
		view := agentToolReconcileView{Record: record, Owner: owner, SessionID: id}
		s.agentReconcilePatchRecord(&view)
		if view.Changed {
			x.ToolCalls[i] = view.Record
			if view.Record.Status == "done" || view.Record.Status == "error" {
				x.Status = "waiting_tool"
			} else if view.Record.Status == "unknown" {
				x.Status = "tool_unknown"
			}
			x.AppendEvent("tool_final", view.Record.Status, record.CallID, "")
			changed = true
		}
	}
	if changed {
		x, err = store.Save(x, x.Revision)
		if err != nil {
			http.Error(w, "agent journal revision changed during sync", 409)
			return
		}
		for _, record := range x.ToolCalls {
			if record.Status == "done" || record.Status == "error" || record.Status == "unknown" {
				s.recordAgentDebugEvent(owner, id, record.CallID, "tool", "tool.final", record.Status, "Native Patch final evidence reconciled: "+record.Status)
			}
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{
		"session_id": id, "status": x.Status, "revision": x.Revision,
		"automation_revision": x.AutomationRevision,
		"tool_calls":          x.ToolCalls, "execution_enabled": false,
	})
}

// agentReconcilePendingOnStartup is a best-effort, read-only reconciliation
// pass. It never queues, starts or selects a patch. It only converts a
// running record with unambiguous final native evidence to done/error; every
// unknown or ambiguous case is left untouched for explicit manual recovery.
// Runs are bounded so a large journal cannot stall daemon start.
func (s *Server) agentReconcilePendingOnStartup(ctx context.Context) {
	if s == nil || s.Workspace == "" {
		return
	}
	store, err := s.agentChatStore()
	if err != nil {
		return
	}
	// Only the single-user local owner is scheduled on daemon start.
	sessions, err := store.List("local")
	if err != nil {
		return
	}
	for _, candidate := range sessions {
		if ctx.Err() != nil {
			return
		}
		s.agentReconcileOneStartupSession(ctx, store, candidate.ID)
	}
}

// Reconcile only after obtaining the SAME nonblocking, cross-process
// per-conversation lease used by the live provider turn. Startup of daemon B
// must not misclassify a still-running request held by daemon A as UNKNOWN.
// Store.List snapshots can be stale: reload the canonical revision *after*
// the lease has been acquired, then let Store.Save enforce CAS again.
//
// The OS lease only coordinates daemons sharing one supported local state
// filesystem; it is not a provider acknowledgement or a distributed lock.
func (s *Server) agentReconcileOneStartupSession(ctx context.Context, store *agentchat.Store, id string) {
	if ctx.Err() != nil {
		return
	}
	release, ok := s.lockAgentTurn("local", id)
	if !ok {
		return
	} // live worker owns it or lock unavailable: fail closed
	defer release()
	sess, err := store.Get(id, "local")
	if err != nil || sess.Workspace != s.Workspace || sess.Archived {
		return
	}
	if ctx.Err() != nil {
		return
	}
	if recovered, handled, _ := s.recoverAgentReceivedResponseLocked(store, sess, false); handled {
		s.agentRecoverUCEPins(store, recovered)
		return
	}
	s.agentRecoverUCEPins(store, sess)
	changed := agentRecoverConfirmedMessageRejection(store, &sess)
	if agentRecoverAcknowledgedCollection(&sess){changed=true}
	if !s.agentConversationRequiresRunContinuation("local", id) {
		if !s.Config.SharedServerEnabled && !agentDBUnconfirmedSinceOwnerMessage(sess) && agentchat.RecoverRejectedStatusCheck(&sess){
			sess.AppendEvent("status_check_format_recovered",sess.Status,"","startup_canonical_zero_call")
			changed=true
		}
		if !s.Config.SharedServerEnabled && agentRestoreStrandedToolStatus(&sess){changed=true}
		if agentRestoreRejectedSession(&sess, "") {
			changed = true
		}
	}
	if agentParkInterruptedQueue(&sess) {
		changed = true
	}
	// The per-session lease proves no other local daemon currently owns
	// this turn. A crashed worker may leave requesting_ai SENDING behind.
	// Do not leave it stuck or blindly replay an ambiguous provider request.
	if sess.Status == "requesting_ai" {
		if sess.ProviderRun != nil && sess.ProviderRun.Phase == "prepared" {
			// Exact payload was durably staged but the journal has no
			// SENDING mark. The scheduler can safely continue this run.
			// It must still verify the payload checksum and provider before
			// crossing the network boundary.
		} else {
			sess.Status = "failed"
			agentCloseInterruptedCollection(&sess)
			// A crashed worker with an acknowledged response may have
			// lost local processing, not provider delivery. In all
			// interrupted cases discard opaque continuation references;
			// future explicitly authorized turns must rebase.
			sess.PreviousResponseID = ""
			sess.ConversationID = ""
			detail := "provider_egress_after_restart_unknown"
			if sess.ProviderRun != nil && (sess.ProviderRun.Phase == "acknowledged" || sess.ProviderRun.Phase == "completed") {
				detail = "acknowledged_response_local_processing_interrupted"
			}
			// Keep the diagnostic distinction, but never restore a missing
			// feedback ACK or replay an interrupted provider request.
			markAgentProviderOutcome(&sess, "unknown")
			sess.AppendEvent("turn_interrupted", "failed", "", detail)
			for j := range sess.ToolCalls {
				if sess.ToolCalls[j].FeedbackStatus == "sending" {
					sess.ToolCalls[j].FeedbackStatus = "unknown"
				}
			}
			changed = true
		}
	}
	for j, record := range sess.ToolCalls {
		if (record.Status != "running" && record.Status != "dispatching" && record.Status != "unknown") || record.PatchSessionID == "" {
			continue
		}
		// Persisting after disconnect must not extend an expired approval
		// or bypass owner/project checks; reconciliation only reads state.
		view := agentToolReconcileView{Record: record, Owner: sess.Owner, SessionID: id}
		s.agentReconcilePatchRecord(&view)
		if view.Changed {
			sess.ToolCalls[j] = view.Record
			if view.Record.Status == "done" || view.Record.Status == "error" {
				sess.Status = "waiting_tool"
			} else if view.Record.Status == "unknown" {
				sess.Status = "tool_unknown"
			}
			changed = true
		}
	}
	if !changed {
		return
	}
	if _, err := store.Save(sess, sess.Revision); err != nil {
		// Any concurrent newer revision stays authoritative.
		return
	}
}

// agentChatExecutionAPI exposes read-only, owner-scoped execution evidence for
// a tool call: native per-item status, bounded command summary and opaque
// artifact references. It never returns raw log paths, argv or file contents,
// and never executes or mutates anything.
func (s *Server) agentChatExecutionAPI(w http.ResponseWriter, r *http.Request, id, callID string) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", 405)
		return
	}
	owner := aiPlanOwner(r)
    if s.Config.SharedServerEnabled {
        if _,ok:=r.Context().Value(agentBrowserSessionContextKey{}).(agentBrowserSessionBinding);!ok{http.Error(w,"verified login required",403);return}
        if e:=s.agentLivePermissionAdmission(r.Context(),owner,identity.PermissionSettingsRead,identity.PermissionPatchView);e!=nil{http.Error(w,"execution evidence access denied",403);return}
    }
	store, err := s.agentChatStore()
	if err != nil {
		http.Error(w, "agent journal unavailable", 500)
		return
	}
	x, err := store.Get(id, owner)
	if errors.Is(err, agentchat.ErrNotFound) {
		http.Error(w, "Agent session not found", 404)
		return
	}
	if err != nil {
		http.Error(w, "agent journal unavailable", 500)
		return
	}
	if x.Workspace != s.agentOwnerWorkspace() {
		http.Error(w, "workspace mismatch", 403)
		return
	}
	if s.Config.SharedServerEnabled {
        project,e:=patchtool.ReadProjectIdentity(s.Workspace)
        if e!=nil||project.ID!=x.ProjectID{http.Error(w,"execution evidence not found",404);return}
    }
	var record *agentchat.ToolCallRecord
	for i := range x.ToolCalls {
		if x.ToolCalls[i].CallID == callID {
			if record!=nil{http.Error(w,"ambiguous tool call",409);return}
            record = &x.ToolCalls[i]
		}
	}
	if record == nil {
		http.Error(w, "tool call not found", 404)
		return
	}
	view := map[string]any{
		"session_id": id, "call_id": record.CallID, "name": record.Name,
		"status": record.Status, "feedback_status": record.FeedbackStatus,
		"patch_session_id": record.PatchSessionID, "run_id": record.RunID,
		"queue_path": record.QueuePath, "execution_started": false,
	}
	if agentDownloadablePatchReceipt(*record){view["package_download_available"]=true}
	if (record.Status == "done" || record.Status == "error" || record.Status == "unknown") && record.Result != "" {
		// Durable, already-bounded and sanitized result. This stays readable
		// even after the native Patch PTY has exited or been removed.
		view["verified_result"] = scrubAIContext(record.Result, 4000)
	}
	if s.Config.SharedServerEnabled{
        if agentPrivatePackageStagedName(filepath.Base(record.QueuePath)){
            view["private_recovery"]=s.agentPrivateRecoveryView(owner,id,*record)
        }
        if intent,final,ok:=s.boundSharedAgentFinal(owner,id,*record);ok{
            view["durable_native_result"]=json.RawMessage(final.Result)
            view["durable_observed_at"]=final.ObservedAt
            if history,ok:=s.readSharedAgentHistory(intent,final);ok{view["private_history"]=history.Details}
            if artifacts,ok:=s.readSharedAgentArtifacts(intent,final);ok{view["private_artifacts"]=artifacts.Details}
        }
    }
	// Reuse the authoritative reconciliation read to describe item evidence.
	if s.Sessions != nil && record.PatchSessionID != "" && record.Status != "unknown" {
  meta,exists:=s.Sessions.Metadata(record.PatchSessionID)
  allowed:=!s.Config.SharedServerEnabled || (exists&&s.agentNativePatchEvidenceMetadataAllowed(owner,record.PatchSessionID,meta))
		if s.Config.SharedServerEnabled && (record.SelectedIndex<1||record.PromptID==""||!agentDownloadablePatchReceipt(*record)){allowed=false}
		if provider, ok := s.Sessions.(session.ProtocolStateProvider); ok && allowed {
			if state, stErr := provider.ProtocolState(record.PatchSessionID); stErr == nil {
				for _, item := range state.Items {
					if item.Name != filepath.Base(record.QueuePath) || strings.ToUpper(item.Kind) != "PATCH" {
						continue
					}
					if record.SelectedIndex > 0 && item.Index != record.SelectedIndex {
						continue
					}
                    if s.Config.SharedServerEnabled&&(item.RunID==""||(record.RunID!=""&&item.RunID!=record.RunID)){continue}
					view["native_status"] = strings.ToUpper(item.Status)
					view["native_run_id"] = item.RunID
					view["commands"] = agentCommandSummary(item.Commands)
					view["stdout_tail"] = scrubAIContext(item.OutputTail, 2000)
                    if s.Config.SharedServerEnabled {
                        bound:=*record;bound.RunID=item.RunID
                        view["artifacts"]=agentExactArtifactRefs(state.Artifacts,&bound)
                    }
					break
				}
				if !s.Config.SharedServerEnabled{view["artifacts"] = agentArtifactRefs(state.Artifacts, record)}
			}
		}
	}
	if s.Config.SharedServerEnabled{
        if e:=s.agentLivePermissionAdmission(r.Context(),owner,identity.PermissionSettingsRead,identity.PermissionPatchView);e!=nil{http.Error(w,"execution evidence access denied",403);return}
    }
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"execution": view, "execution_enabled": false})
}

func agentCommandSummary(commands []session.ProtocolCommandEvidenceState) []map[string]any {
	out := make([]map[string]any, 0, len(commands))
	for _, c := range commands {
		row := map[string]any{"index": c.Index, "stage": c.Stage, "status": c.Status, "timed_out": c.TimedOut}
		if c.RC != nil {
			row["rc"] = *c.RC
		}
		out = append(out, row)
		if len(out) >= 24 {
			break
		}
	}
	return out
}

// agentArtifactRefs exposes only identity/timing metadata, not local paths.
func agentArtifactRefs(artifacts []session.ProtocolArtifactState, record *agentchat.ToolCallRecord) []map[string]any {
	out := make([]map[string]any, 0, 4)
	for _, a := range artifacts {
		if record.RunID != "" && a.RunID != "" && a.RunID != record.RunID {
			continue
		}
		if a.ItemName != "" && a.ItemName != filepath.Base(record.QueuePath) {
			continue
		}
		out = append(out, map[string]any{
			"kind": a.ArtifactKind, "run_id": a.RunID, "item_name": a.ItemName,
			"primary": a.Primary,
		})
		if len(out) >= 8 {
			break
		}
	}
	return out
}

// agentChatEventsAPI returns the durable transition journal after a client
// cursor so a reconnected browser can resync without replaying whole
// transcripts. It is read-only and contains no prompt/result content.
func (s *Server) agentChatEventsAPI(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", 405)
		return
	}
	owner := aiPlanOwner(r)
	since := uint64(0)
	if raw := strings.TrimSpace(r.URL.Query().Get("since")); raw != "" {
		parsed, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			http.Error(w, "invalid since cursor", 400)
			return
		}
		since = parsed
	}
	store, err := s.agentChatStore()
	if err != nil {
		http.Error(w, "agent journal unavailable", 500)
		return
	}
	x, err := store.Get(id, owner)
	if errors.Is(err, agentchat.ErrNotFound) {
		http.Error(w, "Agent session not found", 404)
		return
	}
	if err != nil {
		http.Error(w, "agent journal unavailable", 500)
		return
	}
	if x.Workspace != s.agentOwnerWorkspace() {
		http.Error(w, "workspace mismatch", 403)
		return
	}
	events := make([]agentchat.SessionEvent, 0, len(x.Events))
	for _, ev := range x.Events {
		if ev.Seq > since {
			events = append(events, ev)
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{
		"session_id": id, "status": x.Status, "revision": x.Revision,
		"event_seq": x.EventSeq, "events": events, "cursor": x.EventSeq,
		"execution_enabled": false,
	})
}

// Only call under the exact conversation turn lease, after a fresh store.Get.
// QUEUING was persisted before native I/O. An abandoned marker does not prove
// that no package was created. Never resubmit or send a fabricated result.
func agentParkInterruptedQueue(x *agentchat.Session) bool {
	if x.Archived || x.Status != "tool_queuing" {
		return false
	}
	if x.ProviderRun != nil && (x.ProviderRun.Phase == "prepared" || x.ProviderRun.Phase == "sending" || x.ProviderRun.Phase == "unknown") {
		return false
	}
	changed := false
	for i := range x.ToolCalls {
		call := &x.ToolCalls[i]
		if call.Status != "queuing" || call.Name != "taskdeck_submit_patch" || call.AgentRunID != "" || call.FeedbackSent {
			continue
		}
		call.Status = "unknown"
		call.Result = "Native Patch queue handoff interrupted; inspect the exact queue package and Patch History. Execution is not confirmed. No automatic requeue or feedback was sent."
		call.AutoRunOnce = false
		call.SendAfterRetry = false
		x.AppendEvent("tool_queue_interrupted", "tool_unknown", call.CallID, "queue_outcome_unconfirmed")
		changed = true
	}
	if changed {
		x.Status = "tool_unknown"
	}
	return changed
}
