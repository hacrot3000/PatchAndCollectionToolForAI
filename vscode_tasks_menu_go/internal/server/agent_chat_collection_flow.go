package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentdb"
	cp "bletonfc/vscode_tasks_menu/internal/agentchat/collectionprogress"
	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

// Collection has no arbitrary round limit. Native reads remain individually
// bounded; identical request fingerprints alone never prove stale or repeated
// content. Successful observations are durably journaled before continuation.

// Every Collection request is read-only; local formatting/persistence
// failures can be diagnosed safely without claiming ambiguous Patch execution.
type agentCollectionLocalError struct {
	Stage   string
	Round   int
	Cause   error
	TraceID string
}

func (e *agentCollectionLocalError) Error() string {
	return fmt.Sprintf("Collection round %d %s: %v", e.Round, e.Stage, e.Cause)
}
func (e *agentCollectionLocalError) Unwrap() error { return e.Cause }

type agentCollectionProviderError struct {
	Round   int
	TraceID string
	Cause   error
}

func (e *agentCollectionProviderError) Error() string {
	return fmt.Sprintf("Collection round %d provider continuation: %v", e.Round, e.Cause)
}
func (e *agentCollectionProviderError) Unwrap() error { return e.Cause }

// Requests that need workspace access may establish the harmless tool
// capability probe on first use. Ordinary conversation should not silently
// consume an extra provider request or promote an unverified tool declaration.
func agentNeedsWorkspaceTools(message string) bool {
	text := strings.ToLower(strings.TrimSpace(message))
	for _, hint := range []string{
		"file", "folder", "directory", "project", "workspace", "repository", "repo",
		"source", "code", "php", "patch", "collection", "root",
		"create", "write", "edit", "modify", "change", "inspect", "search", "find",
		"implement", "update", "fix", "debug", "delete", "remove", "list files",
		"tạo", "sửa", "thay đổi", "bổ sung", "kiểm tra", "tra soát", "tìm", "đọc",
		"mã nguồn", "dự án", "thư mục", "xoá", "xóa", "liệt kê", "chỉnh",
	} {
		if strings.Contains(text, hint) {
			return true
		}
	}
	return false
}

// A configured model can establish native tool compatibility on its first
// consented turn. This harmless schema probe carries NO project data and
// preserves the existing per-endpoint/model capability evidence requirement.
func (s *Server) agentChatEnsureTools(ctx context.Context, owner string, provider agentchat.ProviderConfig, model agentchat.ModelConfig, key string) bool {
	if !model.ToolCalling {
		return false
	}
	if s.agentToolCapabilityVerified(owner, provider, model) {
		return true
	}
	// Prevent a broken provider from delaying the first user message indefinitely.
	probeCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req := httptest.NewRequest(http.MethodPost, "/api/agent/providers/probe", nil).WithContext(probeCtx)
	status, detail := s.agentProbeCapability(req, owner, provider, model, key, agentchat.ProbeToolCalling)
	if status != agentchat.CapabilityVerified {
		return false
	}
	store, err := s.agentChatCapabilities()
	if err != nil {
		return false
	}
	record, found, err := store.Get(owner, provider.ID, model.ID, agentchat.CapabilityFingerprint(provider, model))
	if err != nil {
		return false
	}
	if !found {
		record = agentchat.CapabilityRecord{
			ProviderID: provider.ID, ModelID: model.ID,
			Fingerprint:  agentchat.CapabilityFingerprint(provider, model),
			Version:      agentchat.CapabilityProbeVersion,
			Capabilities: map[string]string{}, Detail: map[string]string{},
		}
	}
	if record.Capabilities == nil {
		record.Capabilities = map[string]string{}
	}
	if record.Detail == nil {
		record.Detail = map[string]string{}
	}
	record.Capabilities[agentchat.ProbeToolCalling] = agentchat.CapabilityVerified
	record.Detail[agentchat.ProbeToolCalling] = "auto_verified: " + detail
	record.ProbedAt = time.Now().UTC()
	return store.Put(owner, record) == nil
}

// agentChatRunCollection executes only bounded read-only actions. Every result
// is saved before its next provider request, and the subsequent model response
// is never retried after an ambiguous provider failure. Patch proposals are
// handled by the existing appendAgentProviderResult + approval gateway.
func (s *Server) agentChatRunCollection(
	ctx context.Context, store *agentchat.Store, x *agentchat.Session,
	first agentchat.ResponsesResult, provider agentchat.ProviderConfig,
	model agentchat.ModelConfig, key string, identity patchtool.ProjectIdentity,
	toolAvailable bool,
) (out agentchat.ResponsesResult, clear bool, finalErr error) {
	lastTraceID := ""
	defer func() {
		var local *agentCollectionLocalError
		if errors.As(finalErr, &local) && lastTraceID != "" {
			local.TraceID = lastTraceID
		}
	}()
	result := first
	ownerJournal := s.agentOwnerWorkspace()
	// A text-JSON fallback is a full-history stateless exchange. Never reuse
	// its response ID as a previous_response_id on a later Collection round:
	// the fallback request was not stored by the provider.
	forceStateless := s.Config.SharedServerEnabled || provider.APIType == "chat_completions" ||
		(x.Mode == agentchat.Conversation && !s.agentConversationCapabilityVerified(x.Owner, provider, model))
	// A stateless fallback caused by missing conversation capability may still
	// yield a usable conversation ID that the existing session records for
	// later verified adoption. Only the text-JSON fallback guarantees the
	// response was not stored and requires discarding provider references.
	clearProviderRefs := s.Config.SharedServerEnabled || provider.APIType == "chat_completions"
	recentReads := newCollectionRequestAdvisories()
	consecutiveRepairs := agentConsecutiveNativeRepairOutputs(x.History)
	manifestRounds := 0
	databaseRounds := 0
	for round := 0; ; round++ {
		if err := ctx.Err(); err != nil {
			return result, clearProviderRefs, &agentCollectionLocalError{Stage: "cancelled_before_collection", Round: round + 1, Cause: err}
		}
		var nativeRequest []byte
		var compactRecall *agentUCRRecallRequest
		typed, fallback := false, false
		manifest := len(result.Calls)==1 && result.Calls[0].Name==agentchat.AIManifestToolName && toolAvailable
		dbWrite:=len(result.Calls)==1&&result.Calls[0].Name==agentdb.ExecuteTool&&toolAvailable&&s.agentDatabaseToolsAvailable(*x)
		if manifest||dbWrite {typed=true}
		var manifestName string
		var manifestRepair bool
		var validationErr error
		if manifest {
			// Same durable continuation as COLLECT; no separate provider loop.
			manifestRounds++
		} else if dbWrite {
			databaseRounds++
			if x.ProviderRun==nil||x.ProviderRun.Phase!="acknowledged" {
				return result,clearProviderRefs,&agentCollectionLocalError{Stage:"database_write_checkpoint",Round:round+1,Cause:errors.New("database write requires an acknowledged provider response")}
			}
		} else if len(result.Calls) == 1 && result.Calls[0].Name == "taskdeck_collect_workspace" && toolAvailable {
			typed = true
			if request, isRecall, recallErr := agentParseCompactRecall(result.Calls[0].Arguments); isRecall {
				compactRecall = &request
				validationErr = recallErr
				nativeRequest = []byte(result.Calls[0].Arguments)
			} else {
				artifactOwner,scopeErr:=s.agentArtifactOwnerScope(x.Owner)
    if scopeErr!=nil{return result,clearProviderRefs,&agentCollectionLocalError{Stage:"artifact_scope_unavailable",Round:round+1,Cause:scopeErr}}
    scope := agentUCMScope(ownerJournal, identity, artifactOwner, x.ID, "")
				nativeRequest, validationErr = agentNativeCollectionRequest(result.Calls[0].Arguments, identity, false, agentUCMPathResolver(ownerJournal, scope), s.agentUCCurrentResolver(x.Owner, x.ID))
			}
		} else if len(result.Calls) == 0 {
			// Models sometimes emit native COLLECT as standalone assistant JSON
			// even when the tool schema was advertised. Do not silently treat
			// malformed JSON or an unsupported action as a completed task.
			nativeRequest, fallback, validationErr = agentNativeCollectionTextRequest(result.Text, identity)
		}
		if !typed && !fallback {
			return result, clearProviderRefs, nil
		}
  if err:=s.agentLiveProviderAdmission(ctx,x.Owner);err!=nil{return result,clearProviderRefs,&agentCollectionLocalError{Stage:"live_tool_authority_revoked",Round:round+1,Cause:err}}
		latest, settingsErr := store.Get(x.ID, x.Owner)
		if settingsErr != nil || latest.Revision != x.Revision {
			if settingsErr == nil {
				settingsErr = agentchat.ErrStaleRevision
			}
			return result, clearProviderRefs, &agentCollectionLocalError{Stage: "refresh_automation", Round: round + 1, Cause: settingsErr}
		}
		x.RefreshAutomation(latest)
		// Only a live local continuation grant removes the repair-round cap.
		// It cannot authorize a native operation or bypass the per-tool guards.
		unlimitedRepair := !s.Config.SharedServerEnabled && toolAvailable && agentchat.CollectionReplanAllowed(*x)
		if !manifest && !dbWrite && x.AutoCollection != nil && !*x.AutoCollection && (!typed || x.Owner!="local" || s.Config.SharedServerEnabled) {
			// Explicit opt-out: do not access workspace contents, even for a
			// read-only model request. Finish with an actionable message.
			return agentchat.ResponsesResult{ResponseID: result.ResponseID,
				ConversationID: result.ConversationID,
				RequestDisplay: result.RequestDisplay,
				Text:           "Automatic Collection is disabled for this conversation. Enable Auto Collection in the Automation menu and send the request again. No Collection or Patch was executed."}, clearProviderRefs, nil
		}

		// Persist the actual model response before any native operation. On
		// restart a pending Collection can be closed as unverified, not replayed.
		if result.Text != "" {
			x.History = append(x.History, result.RequestDisplay.WithHistoryItem(agentchat.HistoryItem{Type: "assistant", Content: result.Text}))
		}
		callID := ""
		if typed {
			call := result.Calls[0]
			callID = call.CallID
			x.History = append(x.History, result.RequestDisplay.WithHistoryItem(agentchat.HistoryItem{Type: "function_call", CallID: call.CallID, Name: call.Name, Arguments: call.Arguments}))
		}
		if !manifest && !dbWrite {legacyCollectionRequested(x, callID, toolAvailable)}
		if x.ProviderRun != nil && x.ProviderRun.Phase == "acknowledged" {
			checkpoint:="collect_response_checkpoint"
			if manifest{checkpoint="manifest_response_checkpoint"}
			if dbWrite{checkpoint="database_write_checkpoint"}
			x.AppendEvent(checkpoint, x.Status, callID, x.ProviderRun.ID)
			saved, err := s.saveAgentCollectionCheckpoint(ctx,store,*x)
			if err != nil {
				return result, clearProviderRefs, &agentCollectionLocalError{Stage: "persist_acknowledgement", Round: round + 1, Cause: err}
			}
			*x = saved
		}
		observed := ""
		nativeRead := false
		if manifest {
			var err error
			observed,_,manifestName,manifestRepair,err=agentManifestObservation(ownerJournal,result.Calls[0].Arguments,s.agentDatabaseToolsAvailable(*x))
			if err!=nil{return result,clearProviderRefs,&agentCollectionLocalError{Stage:"manifest_observation",Round:round+1,Cause:err}}
			if manifestRepair {x.AppendEvent("ai_manifest_rejected",x.Status,callID,"repairable manifest request")} else if agentNonretryableNativeDenial(observed){x.AppendEvent("ai_manifest_rejected",x.Status,callID,"nonretryable manifest capability denial")} else {x.AppendEvent("ai_manifest_prepared",x.Status,callID,manifestName)}
		} else if dbWrite {
			if databaseRounds>32 {observed=agentDBRejected("DB_ROUND_LIMIT","Database execution round limit reached; no write dispatched")} else {observed=s.agentDBExecuteObservation(ctx,*x,result.Calls[0].Arguments)}
		} else if x.AutoCollection!=nil && !*x.AutoCollection {
			observed=runCollectionDiagnostic("COLLECTION_NOT_AUTHORIZED","Automatic Collection is disabled. No read or command ran. If advertised, request collection via taskdeck_automation_permission with a reason; include collect_execute only if needed. Wait for owner decision; do not retry unchanged denial.",false)
		} else if validationErr != nil {
			kind := agentCollectionIdentityKind(validationErr)
			reason := scrubAIContext(validationErr.Error(), 256)
			if kind != "" {
				reason = "Collection rejected before any file read or execution: " + reason + ". project must be an object, not a string. Typed calls must omit project; standalone text must use the exact active AI Pack identity."
			}
			if !typed && (kind == "foreign" || kind == "missing") {
				// Preserve the standalone-text authorization boundary.
				x.AppendEvent("collect_request_rejected", "failed", callID, reason)
				x.History = append(x.History, agentchat.HistoryItem{Type: "user", Content: "TaskDeck rejected the preceding standalone Collection before execution: " + reason})
				return result, clearProviderRefs, &agentCollectionLocalError{Stage: "invalid_project_identity", Round: round + 1, Cause: validationErr}
			}
			code := "INVALID_COLLECTION_REQUEST"
			if kind == "foreign" {
				code = "COLLECTION_IDENTITY_REJECTED"
			}
			observed = runCollectionDiagnostic(code, reason, true)
			x.AppendEvent("collect_request_rejected", "requesting_ai", callID, reason)
		} else if agentCollectHasScript(nativeRequest) && !x.CollectCommandRequestAllowed(nativeRequest) {
			observed = runCollectionDiagnostic("COLLECT_EXECUTION_NOT_AUTHORIZED", "COLLECT command execution requires independent live all-command consent or an exact approved argv/cwd rule for every executable action. No command ran. Call taskdeck_automation_permission for collect_execute if advertised, otherwise ask the owner to enable it or use explicitly approved manual COLLECT. Do not enable Auto apply Patch, retry before authorization changes, or bypass policy.", false)
		} else if compactRecall!=nil&&compactRecall.Operation!="" {
			refs,e:=store.ChangeEvidencePin(x.ID,x.Owner,x.Workspace,x.ProjectID,x.Revision,compactRecall.Operation,compactRecall.Ref)
			if e!=nil{
				observed=runCollectionDiagnostic("JOURNAL_PIN_UNAVAILABLE","Historical pin request was refused or unavailable. Use pins to inspect existing state; verify the exact J digest and current conversation. Do not repeat unchanged or rerun native work.",false)
			}else{
				raw,_:=json.Marshal(map[string]any{"s":"PASS","pins":refs,"historical":true})
				observed=string(raw)
				x.AppendEvent("journal_pin_changed","requesting_ai",callID,compactRecall.Operation+"; historical metadata only")
			}
		} else if compactRecall != nil && compactRecall.RefKind==agentJournalRecallKind {
			// Local journal recall is historical data, not a fresh native
			// read, new coverage proof, UCE handle, or mutation receipt.
			recall,e:=store.RecallJournalReceipt(x.ID,x.Owner,x.Workspace,x.ProjectID,x.Revision,compactRecall.Ref,compactRecall.Start,compactRecall.End)
			if e!=nil{
				x.AppendEvent("journal_recall_failed","requesting_ai",callID,"unavailable")
				observed=runCollectionDiagnostic("UCR_RECALL_UNAVAILABLE","Historical journal receipt unavailable in bound scope/range. Use existing artifact recall or targeted fresh COLLECT only if necessary.",false)
			}else{
				raw,_:=json.Marshal(map[string]any{"source":"journal_recall","status":"PASS","historical":true,"receipt_sha256":compactRecall.Ref,"start_byte":recall.Start,"end_byte":recall.End,"total_bytes":recall.Total,"partial":recall.Partial,"text":recall.Text})
				observed=string(raw)
				x.AppendEvent("journal_recall_observed","requesting_ai",callID,"historical journal excerpt; no native execution")
			}
		} else if compactRecall != nil {
			var text string
			var partial bool
			var recallErr error
			if compactRecall.RefKind == byte(uce.RefFile) || compactRecall.RefKind == byte(uce.RefHandle) {
				text, partial, recallErr = s.agentUCRRecallUCE(x.Owner, x.ID, *compactRecall)
			} else {
				artifactOwner,scopeErr:=s.agentArtifactOwnerScope(x.Owner)
    if scopeErr!=nil{return result,clearProviderRefs,&agentCollectionLocalError{Stage:"artifact_scope_unavailable",Round:round+1,Cause:scopeErr}}
    scope := agentUCMScope(ownerJournal, identity, artifactOwner, x.ID, "")
				text, partial, recallErr = agentUCRRecallByHandle(ownerJournal, identity, scope, *compactRecall)
			}
			if recallErr != nil {
				x.AppendEvent("artifact_recall_failed","requesting_ai",callID,"unavailable")
				observed = agentUCRRecallFailure(*compactRecall,recallErr)
			} else {
				x.AppendEvent("artifact_recall_observed","requesting_ai",callID,"historical artifact")
				encoded, _ := json.Marshal(map[string]any{
					"source": "native_collection_recall", "status": "PASS", "path": compactRecall.Path,
					"range":   fmt.Sprintf("%d:%d", compactRecall.Start, compactRecall.End),
					"partial": partial, "text": text,
				})
				observed = string(encoded)
				nativeRead = true
			}
		} else if s.AgentCollectionCall != nil {
			// Only tests install this mock. Production has exactly one Collection
			// backend: the existing native Python Patch Tool runner/queue.
			observed = s.AgentCollectionCall(ownerJournal, identity, nativeRequest)
			nativeRead = true
			if code, _, _ := agentCollectionRepairError(observed); code == "COLLECT_SCHEMA_INVALID" {
				nativeRead = false
			}
		} else {
			// A native large-file COLLECT may run for minutes. Persist its phase
			// BEFORE the local process starts so browser polling shows a truthful
			// "Running native Collection" status instead of a frozen "Thinking".
			x.AppendEvent("collect_started", "requesting_ai", callID, "native_patch_tool_collect")
			var saveErr error
			saved, saveErr := store.Save(*x, x.Revision)
			if saveErr != nil {
				return result, clearProviderRefs, &agentCollectionLocalError{
					Stage: "persist_native_collect_start", Round: round + 1, Cause: saveErr}
			}
			*x = saved
			var bindErr, nativeErr error
			nativeRequest, bindErr = agentInjectUCPBinding(nativeRequest, identity, ucpCollectBind{ConversationID: x.ID, CallID: callID, Owner: x.Owner, OwnerWorkspace: ownerJournal, ExecWorkspace: ownerJournal})
			if bindErr == nil {
				fresh, grantErr := store.Get(x.ID, x.Owner)
				granted := grantErr == nil && fresh.ProjectID == identity.ID && fresh.CollectCommandRequestAllowed(nativeRequest)
				observed, nativeErr = s.agentRunNativeCollection(agentCollectScriptContext(agentNativeWaitContext(ctx, s.agentOwnerJournalRuntimeNamespace(), x.Owner, x.ID), granted), x.Owner, nativeRequest, identity, x.ID)
			}
			nativeRead = bindErr == nil && nativeErr == nil
			if bindErr != nil {
				x.AppendEvent("collect_native_failed", "requesting_ai", callID, scrubAIContext(bindErr.Error(), 450))
				observed = agentUCPBindingFailureDiagnostic()
			} else if nativeErr != nil {
				code := "NATIVE_COLLECTION_FAILED"
				message := "A native COLLECT did not provide verified evidence. Do not claim inspection succeeded. Inspect the existing native session if available; do not retry or substitute another tool until the native outcome is reconciled."
				retryAllowed := false
				var schemaErr *agentNativeCollectValidationError
				if errors.As(nativeErr, &schemaErr) {
					code = "COLLECT_SCHEMA_INVALID"
					message = "Schema-only preflight rejected the unexecuted request. Repair the ORIGINAL JSON arguments against the bundled COLLECT_ACTION_SCHEMA.json, preserve project identity and valid actions, then submit a distinct valid request. A new ZIP was NOT queued."
					retryAllowed = true
				}
				x.AppendEvent("collect_native_failed", "requesting_ai", callID,
					scrubAIContext(nativeErr.Error(), 450))
				data, _ := json.Marshal(map[string]any{"project": identity,
					"error": map[string]any{"code": code,
						"message":       scrubAIContext(nativeErr.Error(), 700),
						"retry_allowed": retryAllowed,
						"action":        message}})
				observed = string(data)
			}
		}
		if nativeRead && agentUCPCompactCollectEnabled() {
			observed = agentUCRAugmentObservation(ownerJournal, identity, observed, string(nativeRequest))
		}
		if nativeRead && agentUCEToolEnabled() {
			var probe struct {
				ResultZip string `json:"result_zip"`
				Status    string `json:"status"`
			}
			if json.Unmarshal([]byte(observed), &probe) == nil && strings.EqualFold(probe.Status, "PASS") && probe.ResultZip != "" {
				if catalog, refErr := s.agentProjectUCECollectRefs(x.Owner, x.ID, identity, probe.ResultZip, observed); refErr == nil && catalog != "" {
					observed = withUCECatalog(observed, catalog)
				} else {
					observed=agentUCECollectWithoutCatalog(observed,refErr)
					if refErr!=nil{
						x.AppendEvent("uce_catalog_failed","requesting_ai",callID,"CATALOG_UNAVAILABLE")
						code,detail:="CATALOG_UNAVAILABLE","Native read succeeded; UCE catalog registration or binding failed"
						if diagnostic,ok:=refErr.(*agentUCEProofRejection);ok{
							code="SOURCE_PROOF_UNAVAILABLE";detail=diagnostic.Error()
						}
						s.recordAgentDebugEvent(x.Owner,x.ID,callID,"uce_coverage","catalog.unavailable",code,detail)
					}
				}
			}
		}
		requestAdvice := ""
		if !manifest && !dbWrite && validationErr == nil && nativeRead && compactRecall==nil {
			// Count native observations, not parser denials, pin operations
			// or local recall. This is not a claim of verified source coverage.
			x.AppendEvent("native_collect_observed","requesting_ai",callID,"native receipt")
			var repeated bool
			requestAdvice,repeated = recentReads.ObserveRepeat(nativeRequest)
			if repeated{x.AppendEvent("collect_repeated_shape","requesting_ai",callID,"same request shape within loop")}
		}else if !manifest&&!dbWrite&&validationErr==nil&&nativeRead{
			requestAdvice=recentReads.Observe(nativeRequest)
		}
		// Keep the guard's event last: the verified-stall fence depends on
		// the exact last event and must not be displaced by telemetry.
		guardDecision := cp.Decision{Kind:cp.Continue}
		if !manifest && !dbWrite {guardDecision=legacyCollectionObserved(x, callID, identity, nativeRequest, observed, nativeRead, toolAvailable)}
		repairExhausted := false
		if manifest {
			if manifestRepair {
				consecutiveRepairs++
				code,message,ok:=agentCollectionRepairError(observed)
				if !ok{return result,clearProviderRefs,&agentCollectionLocalError{Stage:"manifest_diagnostic",Round:round+1,Cause:errors.New("invalid manifest repair diagnostic")}}
				observed=agentCollectionRepairFeedback(code,message,consecutiveRepairs,unlimitedRepair)
			}else if agentNonretryableNativeDenial(observed){consecutiveRepairs++}
			repairExhausted=(!unlimitedRepair||agentNonretryableNativeDenial(observed))&&(consecutiveRepairs>agentCollectionRepairBudget || manifestRounds>32)
		} else if dbWrite {
			if agentDBReceiptStatus(observed)!="PASS"{consecutiveRepairs++}else{consecutiveRepairs=0}
			repairExhausted=consecutiveRepairs>agentCollectionRepairBudget||databaseRounds>32
		} else if code, message, repair := agentCollectionRepairError(observed); repair {
			consecutiveRepairs++
			observed = agentCollectionRepairFeedback(code, message, consecutiveRepairs, unlimitedRepair)
			repairExhausted = (!unlimitedRepair||!agentReliabilityRepairable(observed))&&consecutiveRepairs > agentCollectionRepairBudget
			x.AppendEvent("collect_schema_repair", "requesting_ai", callID, fmt.Sprintf("attempt=%d code=%s", consecutiveRepairs, code))
		} else if agentNonretryableNativeDenial(observed){
			consecutiveRepairs++
			repairExhausted=consecutiveRepairs>agentCollectionRepairBudget
		} else {
			consecutiveRepairs = 0
			manifestRounds=0
		}
		// Only the new pre-execution denial is annotated; canonical history and
		// existing authority and no-execution receipt checks remain unchanged.
		if typed && !dbWrite { observed = agentEscalateRepairReceipt(x.History,callID,observed,x.ProviderID,x.ModelID) }
		var next agentchat.HistoryItem
		if typed {
			next = agentchat.HistoryItem{Type: "function_call_output", CallID: callID, Content: observed}
		} else {
			// Stateless fallback for providers that emitted legacy Collection
			// JSON as text, not as a real function call. Never fabricate a
			// function_call ID that the provider did not actually return.
			next = agentchat.HistoryItem{Type: "user", Content: agentchat.NativeCollectionTextObservationPrefix + observed}
		}
		// Every DB receipt must be committed before constructing provider
		// continuation. A crash after DB egress never re-enters execution.
		nextCommitted := false
		if dbWrite {
			x.History=append(x.History,next)
			var dbReceipt agentDBReceipt
			_ = json.Unmarshal([]byte(observed),&dbReceipt)
			x.AppendEvent("database_write_observed",x.Status,next.CallID,agentDBReceiptStatus(observed))
			if dbReceipt.Code!=""{x.AppendEvent("database_write_diagnostic",x.Status,next.CallID,dbReceipt.Code)}
			saved,saveErr:=store.Save(*x,x.Revision)
			if saveErr!=nil{
				// The DB may have committed even though the receipt could not
				// be saved. Retire the scope before another write can enter.
				agentDatabaseGrants.Clear(agentDBScope(*x))
				return result,true,&agentCollectionLocalError{Stage:"persist_database_receipt",Round:round+1,Cause:saveErr}
			}
			*x=saved
			nextCommitted=true
			if dbReceipt.Status!=""{
				// The receipt codes/messages are server-defined; never export
				// the adapter's raw SQL, data or error text into AI Debug.
				message:="status="+agentDBReceiptStatus(observed)
				if summary:=dbReceipt.Diagnostic.Summary(false);summary!=""{message+="; "+summary}
				s.recordAgentDebugEvent(x.Owner,x.ID,next.CallID,"database","database.write_observed",dbReceipt.Code,message)
			}
			// An unknown commit must be reconciled by the owner, not continued
			// into another potentially duplicate model write.
			if agentDBReceiptStatus(observed)=="UNKNOWN" {
				agentDatabaseGrants.Clear(agentDBScope(*x))
				x.PreviousResponseID="";x.ConversationID=""
				return result,true,&agentCollectionLocalError{Stage:"database_write_unconfirmed",Round:round+1,Cause:errors.New("Database write outcome unconfirmed; inspect actual database state before any retry")}
			}
		}
		if ctx.Err() != nil {
			if !nextCommitted{x.History = append(x.History, next)}
			x.PreviousResponseID = ""
			x.ConversationID = ""
			x.AppendEvent("collect_observed", x.Status, next.CallID, "cancelled_before_egress")
			return result, true, &agentCollectionLocalError{Stage: "cancelled_after_native_collection", Round: round + 1, Cause: ctx.Err()}
		}
		if repairExhausted {
			if !nextCommitted{x.History = append(x.History, next)}
			x.PreviousResponseID = ""
			x.ConversationID = ""
			x.AppendEvent("collect_repair_checkpoint", "failed", next.CallID, "native tool repair budget exhausted; no new verified evidence")
			return result, clearProviderRefs, &agentCollectionLocalError{Stage: "repair_budget_exhausted", Round: round + 1, Cause: errors.New("Collection repair budget exhausted; resume this conversation with a narrower native action")}
		}
		// A priority owner message can steer a long COLLECT loop at this
		// exact read/observation boundary. Preserve the provider's real call
		// and its paired receipt; do not synthesize an assistant response,
		// replay native work, or abandon a database write.
		if !dbWrite&&x.ProviderRun!=nil&&x.ProviderRun.Phase=="acknowledged" {
			if q,e:=store.GetMessageQueue(x.ID,x.Owner);e==nil {
				if queued,ok:=q.Next();ok&&queued.Priority {
					if !nextCommitted{x.History=append(x.History,next)}
					x.PreviousResponseID="";x.ConversationID=""
					x.AppendEvent("collect_observed",x.Status,next.CallID,"")
					x.AppendEvent("message_queue_yield",x.Status,next.CallID,"priority owner message")
					// The existing outer finalization commits history and the
					// acknowledged provider run before releasing the turn lease.
					return agentchat.ResponsesResult{},true,nil
				}
			}
		}
		// A verified stall requires the real receipt to be durably committed
		// before considering recovery. Ordinary reads still use the existing
		// single observation+PREPARED CAS, with no extra journal transaction.
		recoveryAdvice := ""
		if !manifest && !dbWrite && legacyCollectionStallCandidate(*x, callID) {
			x.History = append(x.History, next)
			x.AppendEvent("collect_observed", x.Status, next.CallID, "")
			saved, saveErr := store.Save(*x, x.Revision)
			if saveErr != nil {
				return result, clearProviderRefs, &agentCollectionLocalError{Stage: "persist_stall_receipt", Round: round + 1, Cause: saveErr}
			}
			*x = saved
			nextCommitted = true
			decision, err := assessLegacyCollectionStall(ctx, x, next)
			if err != nil {
				return result, clearProviderRefs, &agentCollectionLocalError{Stage: "persist_stall_recovery", Round: round + 1, Cause: err}
			}
			if string(decision.Kind) == "checkpoint" {
				x.PreviousResponseID = ""
				x.ConversationID = ""
				return result, true, &agentCollectionLocalError{Stage: "collection_progress_checkpoint", Round: round + 1, Cause: fmt.Errorf("Collection paused at a verified receipt: %s; resume the same conversation with a distinct missing scope", decision.Reason)}
			}
			if string(decision.Kind) == "replan" {
				forceStateless = true
				clearProviderRefs = true
				recoveryAdvice = collectionReplanAdvice
			} else if decision.Kind == cp.Continue && decision.Reason == cp.RecoveryBudgetExhausted {
				// Preserve the exact new receipt; use the existing live grant
				// and PREPARED/SENDING consent checks for this continuation.
				forceStateless = true
				clearProviderRefs = true
				recoveryAdvice = " Collection progress advisory: repeated verified evidence. The bounded replan reservation is spent. The owner allows continued work. Use the exact current receipt, change strategy or finish when appropriate; no replay or new permission."
			}
		}
		if fallback {
			forceStateless = true
			clearProviderRefs = true
		}
		currentContract := agentInstalledCollectionContract(ownerJournal)
		mode := x.Mode
		if agentContextNeedsRebase(*x) || agentHistoricalCollectionPackStale(*x, currentContract) || (mode == agentchat.Conversation && !s.agentConversationCapabilityVerified(x.Owner, provider, model)) {
			forceStateless = true
			clearProviderRefs = true
		}
		if forceStateless {
			mode = agentchat.Stateless
			// Retain canonical local history, but don't manufacture provider
			// state references for requests sent with store:false.
			x.PreviousResponseID = ""
			x.ConversationID = ""
		} else if mode == agentchat.PreviousResponse {
			x.PreviousResponseID = result.ResponseID
		} else if mode == agentchat.Conversation {
			x.ConversationID = result.ConversationID
		}
		conversationID := x.ConversationID
		reasoning := agentProviderReasoningEffort(provider, x.ReasoningEffort, model)
		latest, settingsErr = store.Get(x.ID, x.Owner)
		if settingsErr != nil || latest.Revision != x.Revision {
			if settingsErr == nil {
				settingsErr = agentchat.ErrStaleRevision
			}
			if !nextCommitted {
				x.History = append(x.History, next)
			}
			return result, clearProviderRefs, &agentCollectionLocalError{Stage: "refresh_automation", Round: round + 1, Cause: settingsErr}
		}
		x.RefreshAutomation(latest)
		if recoveryAdvice != "" && !legacyCollectionReplanAllowed(*x) {
			// The current receipt is already canonical. The replan has not
			// been admitted as PREPARED; leave its original budget intact.
			x.CollectionGuard = latest.CollectionGuard
			x.AppendEvent("clp_checkpoint", x.Status, next.CallID, "recovery_not_authorized")
			return result, true, &agentCollectionLocalError{Stage: "collection_progress_checkpoint", Round: round + 1, Cause: errors.New("Automatic Collection replan no longer authorized; resume with a new owner message")}
		}
		// At the item boundary, commit the exact read receipt before building
		// its provider payload. Save may archive older completed evidence.
		// Otherwise the pre-save builder compacts a soon-obsolete projection,
		// then the next turn rebuilds from the archived journal: two cache
		// resets for one necessary archive. Ordinary rounds still use one CAS.
		// Database mutations already have their separate receipt checkpoint.
		if mode == agentchat.Stateless && !nextCommitted && !dbWrite &&
			len(x.History)+1 > agentchat.CollectionHistoryArchiveBoundary(*x) {
			x.History = append(x.History, next)
			x.AppendEvent("collect_observed", x.Status, next.CallID, "")
			saved, saveErr := store.Save(*x, x.Revision)
			if saveErr != nil {
				return result, clearProviderRefs, &agentCollectionLocalError{Stage: "persist_archive_boundary_receipt", Round: round + 1, Cause: saveErr}
			}
			*x = saved
			nextCommitted = true
		}
		limit := agentInitialOutputBudget(model, reasoning, toolAvailable)
		contextModel := model
		if mode == agentchat.Stateless {
			contextModel, limit = agentAdaptiveRequestBudget(store, *x, provider, model, key, limit)
		}
		instructions, currentInstructions := agentChatInstructionsWithAutomationParts(*x, toolAvailable, identity.Key)
		currentInstructions += legacyCollectionProgressAdvisory(*x, guardDecision, toolAvailable) + requestAdvice + recoveryAdvice
		// Retry only previously acknowledged local failures; item-finished can
		// arrive before native History is durable. A COLLECT continuation is
		// another chance to reconcile, without rerunning the failed command.
		currentInstructions += s.agentRetireKnownFailedPatches(ctx, x, identity, "")
		projection := *x
		if nextCommitted {
			// Next must retain the exact just-saved output once, paired with
			// its actual pending call in the provider-visible projection.
			if len(x.History) == 0 || x.History[len(x.History)-1] != next {
				return result, clearProviderRefs, &agentCollectionLocalError{Stage: "committed_receipt_projection", Round: round + 1, Cause: errors.New("committed Collection output missing from latest history")}
			}
			projection.History = x.History[:len(x.History)-1]
		}
		// Carry the verified predecessor disposition through every fresh
		// native Collection turn, including reads of Nim receipts. Never
		// append the diagnostic to canonical history or replay a tool output.
		beforeFailureProjection := len(projection.History)
		projection = s.agentFailureContextProjection(store, projection, "", "")
		if len(projection.History) > beforeFailureProjection && mode != agentchat.Stateless {
			forceStateless = true
			clearProviderRefs = true
			mode = agentchat.Stateless
			x.PreviousResponseID = ""
			x.ConversationID = ""
			conversationID = ""
			contextModel, limit = agentAdaptiveRequestBudget(store, *x, provider, model, key, limit)
		}
		payload, err := s.agentBuildCachedContextRequest(store, projection, contextModel, provider, key, agentchat.RequestConfig{
			Model: x.ModelID, Instructions: instructions, CurrentInstructions: currentInstructions,
			Mode: mode, PreviousResponseID: x.PreviousResponseID, ConversationID: conversationID,
			Next:            []agentchat.HistoryItem{next},
			MaxOutputTokens: limit,
			ReasoningEffort: reasoning,
			EnablePatchTool: agentLegacyPatchToolEnabled() && toolAvailable, EnableEditTool: agentUCEToolEnabled() && toolAvailable, EnableCollectionTool: toolAvailable, EnableCompactCollectionTool: agentUCPCompactCollectEnabled() && toolAvailable,
			NativeCollectionContract: currentContract,
		})
		if err != nil {
			if !nextCommitted {
				x.History = append(x.History, next)
				x.AppendEvent("collect_observed", x.Status, next.CallID, "local_context_build_failed")
			}
			// No new provider run has been prepared or sent. Keep the previous
			// acknowledged run unchanged and preserve the actual observation.
			x.PreviousResponseID = ""
			x.ConversationID = ""
			x.AppendEvent("collect_context_checkpoint", "failed", next.CallID, "local_request_not_prepared")
			return result, true, &agentCollectionLocalError{Stage: "collection_context_checkpoint", Round: round + 1, Cause: err}
		}
		x.Status = "requesting_ai"
		if !nextCommitted {
			x.History = append(x.History, next)
			x.AppendEvent("collect_observed", "requesting_ai", next.CallID, "")
		}
		kind := "collection"
		if manifest {kind="ai_manifest"}
		if dbWrite {kind="database_write"}
		if err = prepareAgentProviderRun(store, x, kind, next.CallID, provider, model, payload); err != nil {
			s.agentPreparedFailure(*x, kind, payload, err)
			return result, clearProviderRefs, &agentCollectionLocalError{Stage: "persist_prepared", Round: round + 1, Cause: err}
		}
		x.ProviderRun.CollectionReplan = recoveryAdvice != ""
		saved, err := store.Save(*x, x.Revision)
		if err != nil {
			return result, clearProviderRefs, &agentCollectionLocalError{Stage: "journal_write", Round: round + 1, Cause: err}
		}
		*x = saved
		if ctx.Err() != nil {
			return result, clearProviderRefs, &agentCollectionLocalError{Stage: "cancelled_before_provider_request", Round: round + 1, Cause: ctx.Err()}
		}
		if err = markAgentProviderSending(store, x); err != nil {
			if errors.Is(err, agentchat.ErrCollectionReplanRevoked) {
				return result, true, &agentCollectionLocalError{Stage: "collection_progress_checkpoint", Round: round + 1, Cause: err}
			}
			return result, clearProviderRefs, &agentCollectionLocalError{Stage: "persist_sending", Round: round + 1, Cause: err}
		}
		// A slow inspection round must not exhaust the next provider request.
		// The parent is the cancelable, multi-round turn context; each call
		// receives an independent timeout (and keeps the same cancel handle).
		var callErr error
		var traceID string
		var switched bool
		result, callErr, traceID, switched = s.agentChatBoundCall(ctx, x, &provider, &model, &key, &toolAvailable, payload)
		if switched {
			forceStateless = true
			clearProviderRefs = true
		}
		lastTraceID = traceID
		if manifest&&callErr==nil{x.AppendEvent("ai_manifest_acknowledged",x.Status,next.CallID,manifestName)}
		if callErr != nil {
			markAgentProviderOutcome(x, "unknown")
			s.recordAgentDebugEvent(x.Owner, x.ID, next.CallID, "collection", "collection.continuation_failed",
				"COLLECTION_PROVIDER_FAILED", fmt.Sprintf("Collection round %d provider continuation failed; see trace %s", round+1, traceID))
			return result, clearProviderRefs, &agentCollectionProviderError{Round: round + 1, TraceID: traceID, Cause: callErr}
		}
		markAgentProviderOutcome(x, "acknowledged")
		recordAgentTokenUsage(x, result)
	}
}

const agentCollectionContextCheckpointMessage = "Collection observation saved in the conversation. The next provider request could not be built locally (mandatory context or provider format); it was NOT prepared or sent. Resume the same conversation with a narrower missing scope or review the selected model limits. Existing native evidence remains available; do not rerun an old Patch."
