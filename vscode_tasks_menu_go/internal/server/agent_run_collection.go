package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
	"bletonfc/vscode_tasks_menu/internal/agentrun"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

// Unlimited denial repair only extends an already authorized run. It does
// not create a provider grant or override an unresolved legacy operation.
func agentRunUnlimitedRepairGranted(x agentchat.Session,p agentrun.AutomationSnapshot,retry agentchat.RetryMode,now time.Time)bool{
 if retry!=agentchat.RetryUnlimited||x.RetryMode!=agentchat.RetryUnlimited||
  x.Owner!="local"||x.Archived||x.Status=="cancelled"||x.PendingUserTurn!=nil||agentchat.HasUnresolvedWork(x){return false}
 if x.ProviderRun!=nil{
  switch x.ProviderRun.Phase{case "prepared","sending","unknown","blocked":return false}
 }
 for _,call:=range x.ToolCalls{
  if (call.Status=="done"||call.Status=="error"||call.Status=="rejected")&&
   (!call.FeedbackSent||call.FeedbackStatus!="acknowledged"){return false}
 }
 if runAutoContinueMode(x,p)!=""{return true}
 return p.AutoFeedback&&x.AutoFeedback&&
  (p.AutoFeedbackPersistent||p.AutoFeedbackUntil!=nil&&!now.After(*p.AutoFeedbackUntil))&&
  (x.AutoFeedbackPersistent||x.AutoFeedbackUntil!=nil&&!now.After(*x.AutoFeedbackUntil))
}

// A run's original provider binding is not the legacy Session.ProviderID.
// Fail closed when the durable run ledger is unavailable. This fence
// separates the legacy scheduler from provider-bound run continuation.
func (s *Server) agentConversationRequiresRunContinuation(owner, id string) bool {
	records, err := s.completedAgentRuns(owner, id)
	return err != nil || len(records) != 0
}

func (s *Server) agentRunCollectionAllowed(owner string, spec agentchat.RunSpec, inputs AgentRunInputs) bool {
	if s.Config.SharedServerEnabled || owner != "local" ||
		(s.Sessions == nil && s.AgentCollectionCall == nil) ||
		!scopeIncludes(inputs.Binding.PermissionScope, "files.read") || inputs.Snapshot.Policy == nil {
		return false
	}
	// Only new snapshots with explicit pinned consent may enable this bridge.
	pinned := inputs.Snapshot.Policy.Automation.AutoCollection
	if pinned == nil || !*pinned {
		return false
	}
	providers, err := s.agentChatProviders()
	if err != nil {
		return false
	}
	provider, model, err := providers.GetVersion(owner, spec.ProviderID, spec.ModelID, spec.ProviderConfigVersion)
	if err != nil || !model.ToolCalling || !s.agentToolCapabilityVerified(owner, provider, model) {
		return false
	}
	store, err := s.agentChatStore()
	if err != nil {
		return false
	}
	x, err := store.Get(spec.ConversationID, owner)
	return err == nil && !x.Archived && x.ProjectID == inputs.ProjectID &&
		(x.AutoCollection == nil || *x.AutoCollection)
}

func (s *Server) agentRunCollectScriptAllowed(owner string, spec agentchat.RunSpec, inputs AgentRunInputs, request ...[]byte) bool {
	if s.Config.SharedServerEnabled || owner != "local" || inputs.Snapshot.Policy == nil ||
		!scopeIncludes(inputs.Binding.PermissionScope, "files.read") ||
		!scopeIncludes(inputs.Binding.PermissionScope, "collection.execute.approval_required") {
		return false
	}
	if pinned := inputs.Snapshot.Policy.Automation.AutoCollection; pinned == nil || !*pinned {
		return false
	}
	store, err := s.agentChatStore()
	if err != nil {
		return false
	}
	x, err := store.Get(spec.ConversationID, owner)
	if err!=nil||x.Archived||x.ProjectID!=inputs.ProjectID||x.AutoCollection!=nil&&!*x.AutoCollection{return false}
 p:=inputs.Snapshot.Policy.Automation
 if len(request)==0{return p.AutoExecuteCollection&&x.AutoExecuteCollection}
 if len(request)!=1{return false}
 return agentchat.CollectCommandRequestAllowed(request[0],p.AutoExecuteCollection,p.CollectCommandApprovals)&&x.CollectCommandRequestAllowed(request[0])
}

func pendingRunCollection(history []agentchat.HistoryItem) (agentchat.HistoryItem, bool) {
	pending := map[string]agentchat.HistoryItem{}
	seen := map[string]bool{}
	outputs := map[string]bool{}
	for _, item := range history {
		switch item.Type {
		case "function_call":
			if item.CallID == "" || seen[item.CallID] || outputs[item.CallID] {
				return agentchat.HistoryItem{}, false
			}
			seen[item.CallID] = true
			pending[item.CallID] = item
		case "function_call_output":
			outputs[item.CallID] = true
			delete(pending, item.CallID)
		}
	}
	if len(pending) != 1 {
		return agentchat.HistoryItem{}, false
	}
	for _, call := range pending {
		if call.Name == "taskdeck_collect_workspace" || call.Name==agentchat.AIManifestToolName {
			return call, true
		}
	}
	return agentchat.HistoryItem{}, false
}

func runCollectionDiagnostic(code, message string, retryAllowed bool) string {
	receipt:=map[string]any{"error":map[string]any{"code":code,"message":message,"retry_allowed":retryAllowed}}
	// Only fixed nonretryable denials of native execution may assert no
	// native operation ran. A failed pin can involve metadata; omit flags.
	if !retryAllowed&&agentNonretryableNativeDenialCode(code)&&code!="JOURNAL_PIN_UNAVAILABLE"{receipt["status"]="REJECTED";receipt["queued"]=false;receipt["executed"]=false}
	body,_:=json.Marshal(receipt)
	return string(body)
}

// Called only by the active run worker after a complete provider turn has
// persisted its canonical call. The manager persists the returned result
// and new snapshot before issuing another provider request. Interrupted
// reads are not automatically replayed. No synthetic success receipt is made.
func (e ownerBoundAgentRunExecutor) ResolveWaitingTool(ctx context.Context, run agentrun.Record) ([]agentchat.HistoryItem, string, error) {
	// Map-based pending resolution would otherwise collapse duplicate calls,
	// possibly dispatching the later call or attributing a denial to the wrong one.
	seen := make(map[string]bool)
	outputs := make(map[string]bool)
	for _, item := range run.History {
		if item.Type == "function_call_output" {
			outputs[item.CallID] = true
			continue
		}
		if item.Type != "function_call" {
			continue
		}
		if item.CallID == "" || seen[item.CallID] || outputs[item.CallID] {
			return nil, "", errors.New("ambiguous tool call history; manual review required")
		}
		seen[item.CallID] = true
	}
	if agentrun.RunCommandRequestAdvertised(run){
		// A final advertised CER call waits for explicit owner review. No
		// resolver path executes or fabricates the owner decision.
		return nil,"",nil
	}
	if e.databaseEnabled {
		if handled, results, snapshot, err := e.resolveRunDatabaseTool(ctx, run, e.databaseEnabled); handled {
			return results, snapshot, err
		}
	}
	call, ok := pendingRunCollection(run.History)
	if !ok {
		return e.resolveRunDeniedTools(ctx, run) // Native Patch approval remains manual.
	}
	if call.OriginRunID != run.Spec.RunID || call.ProviderID != run.Spec.ProviderID || call.ModelID != run.Spec.ModelID || call.ParentTurnID != run.Spec.ParentTurnID {
		return nil, "", errors.New("native read call provenance mismatch")
	}
	s := e.server
	inputs, err := s.ResolveAgentRunInputs(agentrun.WithPrincipalOwner(ctx, e.owner), run.Spec)
	if err != nil {
		return nil, "", err
	}
	identity, err := patchtool.ReadProjectIdentity(inputs.ExecutionWorkspacePath)
	if err != nil || identity.ID != inputs.ProjectID {
		return nil, "", errors.New("native Collection workspace identity mismatch")
	}
	release, acquired := s.lockAgentTurn(e.owner, run.Spec.ConversationID)
	if !acquired {
		return nil, "", errors.New("conversation is busy; native Collection was not started")
	}
	defer release()
	unlimitedRepair:=false
	if inputs.Snapshot.Policy!=nil&&!s.Config.SharedServerEnabled&&e.owner=="local"{
		if journal,storeErr:=s.agentChatStore();storeErr==nil{
			if x,getErr:=journal.Get(run.Spec.ConversationID,e.owner);getErr==nil&&x.ProjectID==inputs.ProjectID&&agentchat.CollectionReplanAllowed(x){
				unlimitedRepair=runAutoContinueMode(x,inputs.Snapshot.Policy.Automation)!=""
			}
		}
	}
	if call.Name==agentchat.AIManifestToolName {
		if ctx.Err()!=nil{return nil,"",ctx.Err()}
		var observed string
		var repair bool
		repairCount:=agentRunCollectionRepairCount(run.History,run.Spec.ParentTurnID)
		if !s.agentRunCollectionAllowed(e.owner,run.Spec,inputs){
			observed=runCollectionDiagnostic("AI_MANIFEST_NOT_AUTHORIZED","Manifest is outside the current approved run scope. No document was read.",false)
		}else{
			databaseAvailable:=false
			if e.databaseEnabled {
				if sessions,sessionErr:=s.agentChatStore();sessionErr==nil{
					if x,sessionErr:=sessions.Get(run.Spec.ConversationID,e.owner);sessionErr==nil{
						databaseAvailable=s.agentRunDatabaseAvailable(e.owner,run.Spec,inputs,x,e.databaseEnabled)
					}
				}
			}
			observed,_,_,repair,err=agentManifestObservation(inputs.ExecutionWorkspacePath,call.Arguments,databaseAvailable)
			if err!=nil{return nil,"",err}
			if repair{code,message,ok:=agentCollectionRepairError(observed);if !ok{return nil,"",errors.New("invalid manifest repair diagnostic")};observed=agentCollectionRepairFeedback(code,message,repairCount+1,unlimitedRepair)}
		}
		observed=agentEscalateRepairReceipt(run.History,call.CallID,observed,run.Spec.ProviderID,run.Spec.ModelID)
		result:=agentchat.HistoryItem{Type:"function_call_output",CallID:call.CallID,Content:observed,OriginRunID:run.Spec.RunID,ProviderID:run.Spec.ProviderID,ModelID:run.Spec.ModelID,ParentTurnID:run.Spec.ParentTurnID}
		history:=append(append([]agentchat.HistoryItem(nil),run.History...),result)
		store,err:=s.agentContextSnapshotStore(e.owner);if err!=nil{return nil,"",err}
		snapshot,err:=store.CreateWithPolicy(run.Spec.OwnerWorkspaceID,run.Spec.ConversationID,inputs.ProjectID,history,inputs.Snapshot.SourceRefs,inputs.Snapshot.Policy);if err!=nil{return nil,"",err}
		if ((repair&&!unlimitedRepair)||agentNonretryableNativeDenial(observed))&&repairCount>=agentCollectionRepairBudget{return []agentchat.HistoryItem{result},snapshot.ID,errors.New("manifest repair budget exhausted")}
		return []agentchat.HistoryItem{result},snapshot.ID,nil
	}
	repairCount := agentRunCollectionRepairCount(run.History, run.Spec.ParentTurnID)
	observed := ""
	nativeRead := false
	var journalPins []agentchat.EvidencePinRef
	journalPinsChanged:=false
	ucmScope := agentUCMScope(inputs.ExecutionWorkspacePath, identity, e.owner, run.Spec.ConversationID, run.Spec.RunID)
	compactRecall, isRecall, recallParseErr := agentParseCompactRecall(call.Arguments)
	request, validationErr := agentNativeCollectionRequest(call.Arguments, identity, false, agentUCMPathResolver(inputs.ExecutionWorkspacePath, ucmScope), s.agentUCCurrentResolver(e.owner, run.Spec.ConversationID))
	if isRecall {
		request = []byte(call.Arguments)
		validationErr = recallParseErr
	}
	var bindErr error
	if !isRecall && validationErr == nil {
		var boundRequest []byte
		boundRequest, bindErr = agentInjectUCPBinding(request, identity, ucpCollectBind{ConversationID: run.Spec.ConversationID, CallID: call.CallID, RunID: run.Spec.RunID, AttemptID: run.Spec.AttemptID, Owner: e.owner, OwnerWorkspace: run.Spec.OwnerWorkspaceID, ExecWorkspace: inputs.ExecutionWorkspacePath, Generation: 1})
		request = boundRequest
	}
	if !s.agentRunCollectionAllowed(e.owner, run.Spec, inputs) {
		observed = runCollectionDiagnostic("COLLECTION_NOT_AUTHORIZED", "Native Collection is disabled or outside the approved run scope; no files were read.", false)
	} else if validationErr != nil {
		reason := scrubAIContext(validationErr.Error(), 512)
		code := "INVALID_COLLECTION_REQUEST"
		if agentCollectionIdentityKind(validationErr) == "foreign" {
			code = "COLLECTION_IDENTITY_REJECTED"
		}
		observed = runCollectionDiagnostic(code, reason, true)
	} else if bindErr != nil {
		observed = agentUCPBindingFailureDiagnostic()
	} else if agentCollectHasScript(request) && !s.agentRunCollectScriptAllowed(e.owner, run.Spec, inputs, request) {
		observed = runCollectionDiagnostic("COLLECT_EXECUTION_NOT_AUTHORIZED", "COLLECT command execution requires independent pinned and current all-command or exact argv/cwd consent and collection.execute.approval_required scope. No command ran. Ask the owner to enable that setting and start a fresh authorized run if the snapshot or scope is missing. Manual COLLECT approval remains available. Do not enable Auto apply Patch or bypass policy.", false)
	} else if isRecall && compactRecall.RefKind==agentJournalRecallKind {
		if compactRecall.Operation!=""{
			observed,journalPins,journalPinsChanged=agentRunJournalPins(run,inputs,call,compactRecall)
		}else{
			observed=agentRunJournalRecall(run,inputs,call,compactRecall)
		}
	} else if isRecall {
		var text string
		var partial bool
		var recallErr error
		if compactRecall.RefKind == byte(uce.RefFile) || compactRecall.RefKind == byte(uce.RefHandle) {
			text, partial, recallErr = s.agentExecutionServer(inputs.ExecutionWorkspacePath).agentUCRRecallUCE(e.owner, run.Spec.ConversationID, compactRecall)
		} else {
			text, partial, recallErr = agentUCRRecallByHandle(inputs.ExecutionWorkspacePath, identity, ucmScope, compactRecall)
		}
		if recallErr != nil {
			observed = agentUCRRecallFailure(compactRecall,recallErr)
		} else {
			encoded, _ := json.Marshal(map[string]any{
				"source": "native_collection_recall", "status": "PASS", "path": compactRecall.Path,
				"range":   fmt.Sprintf("%d:%d", compactRecall.Start, compactRecall.End),
				"partial": partial, "text": text,
			})
			observed = string(encoded)
			// Immutable historical artifact, not a fresh native read.
		}
	} else {
		// A repeated request shape is not proof that the source is unchanged.
		// Every authorized valid read must reach the existing native backend.
		if s.AgentCollectionCall != nil {
			// Same test-only seam as the legacy native Collection flow.
			observed = s.AgentCollectionCall(inputs.ExecutionWorkspacePath, identity, request)
			nativeRead = true
		} else {
			child := s.agentExecutionServer(inputs.ExecutionWorkspacePath)
			observed, err = child.agentRunNativeCollection(agentCollectScriptContext(ctx, !agentCollectHasScript(request) || s.agentRunCollectScriptAllowed(e.owner, run.Spec, inputs,request)), e.owner, request, identity, run.Spec.ConversationID)
			nativeRead = err == nil
			if err != nil {
				var schemaErr *agentNativeCollectValidationError
				repairable := errors.As(err, &schemaErr)
				code := "NATIVE_COLLECTION_FAILED"
				if repairable {
					code = "COLLECT_SCHEMA_INVALID"
				}
				message := scrubAIContext(err.Error(), 700)
				if !repairable {
					message += "; no verified native evidence. Do not retry or substitute another tool until the native outcome is reconciled."
				}
				observed = runCollectionDiagnostic(code, message, repairable)
			}
		}
		if nativeRead && agentUCPCompactCollectEnabled() {
			observed = agentUCRAugmentObservation(inputs.ExecutionWorkspacePath, identity, observed, string(request))
		}
	}
	exhausted := false
	if code, message, repair := agentCollectionRepairError(observed); repair {
		nativeRead = false
		observed = agentCollectionRepairFeedback(code, message, repairCount+1,unlimitedRepair)
		exhausted = (!unlimitedRepair||!agentReliabilityRepairable(observed))&&repairCount >= agentCollectionRepairBudget
	}else if agentNonretryableNativeDenial(observed){
		exhausted=repairCount>=agentCollectionRepairBudget
	}
	if ctx.Err() != nil {
		return nil, "", ctx.Err()
	}
	if len(observed) == 0 || len(observed) > 512<<10 || !json.Valid([]byte(observed)) {
		nativeRead = false
		observed = runCollectionDiagnostic("COLLECTION_RESULT_UNAVAILABLE", "No bounded verified native observation was returned. Inspect native history; do not claim success or replay an ambiguous operation.", false)
	}
	observed=agentEscalateRepairReceipt(run.History,call.CallID,observed,run.Spec.ProviderID,run.Spec.ModelID)
	result := agentchat.HistoryItem{Type: "function_call_output", CallID: call.CallID, Content: observed,
		OriginRunID: run.Spec.RunID, ProviderID: run.Spec.ProviderID, ModelID: run.Spec.ModelID, ParentTurnID: run.Spec.ParentTurnID}
	history := append(append([]agentchat.HistoryItem(nil), run.History...), result)
	if agentUCEToolEnabled() && nativeRead && strings.EqualFold(observedStatus(observed), "PASS") {
		var probe struct {
			ResultZip string `json:"result_zip"`
		}
		if json.Unmarshal([]byte(observed), &probe) == nil && probe.ResultZip != "" {
			if catalog, refErr := s.agentExecutionServer(inputs.ExecutionWorkspacePath).agentProjectUCECollectRefs(e.owner, run.Spec.ConversationID, identity, probe.ResultZip, observed); refErr == nil && catalog != "" {
				result.Content = withUCECatalog(result.Content, catalog)
				history[len(history)-1] = result
			} else {
				result.Content=agentUCECollectWithoutCatalog(result.Content,refErr)
				history[len(history)-1]=result
				if diagnostic,ok:=refErr.(*agentUCEProofRejection);ok{
					s.recordAgentDebugEvent(e.owner,run.Spec.ConversationID,call.CallID,"uce_coverage","catalog.unavailable","SOURCE_PROOF_UNAVAILABLE",diagnostic.Error())
				}
			}
		}
	}
	store, err := s.agentContextSnapshotStore(e.owner)
	if err != nil {
		return nil, "", err
	}
	// Preserve the original pinned prompt and workspace binding. Do not
	// silently rebase onto a changed AI Pack after a tool operation.
	policy := inputs.Snapshot.Policy
	if policy != nil {
		updated := *policy
		updated.CollectionProgress = runCollectionProgressUpdate(e.owner, run, inputs, identity, call, request, observed, nativeRead)
		if journalPinsChanged{updated.JournalPins=journalPins}
		policy = &updated
	}
	snapshot, err := store.CreateWithPolicy(run.Spec.OwnerWorkspaceID, run.Spec.ConversationID, inputs.ProjectID, history, inputs.Snapshot.SourceRefs, policy)
	if err != nil {
		return nil, "", err
	}
	if exhausted {
		return []agentchat.HistoryItem{result}, snapshot.ID, errors.New("Collection repair budget exhausted; resume from verified conversation evidence; rejected request provided no evidence")
	}
	return []agentchat.HistoryItem{result}, snapshot.ID, nil
}

// An unsupported/mixed batch never reaches the native Patch gateway. Return
// exact call-ID denials through the already authorized active run, using
// the same snapshot and provider binding as Collection. No command runs.
func (e ownerBoundAgentRunExecutor) resolveRunDeniedTools(ctx context.Context, run agentrun.Record) ([]agentchat.HistoryItem, string, error) {
	pending := make(map[string]agentchat.HistoryItem)
	for _, item := range run.History {
		if item.Type == "function_call" {
			pending[item.CallID] = item
		}
		if item.Type == "function_call_output" {
			delete(pending, item.CallID)
		}
	}
	if len(pending) == 0 {
		return nil, "", nil
	}
	invalidUCEFeedback := ""
	if len(pending) == 1 {
		for _, call := range pending {
			if call.Name == "taskdeck_submit_patch" || call.Name == uce.ToolName {
				// A single supported mutation must stay waiting for the existing
				// approval bridge, never be classified as an unsupported tool.
				// Recheck exact run binding and the live authorized schema.
				if call.OriginRunID != run.Spec.RunID || call.ProviderID != run.Spec.ProviderID || call.ModelID != run.Spec.ModelID || call.ParentTurnID != run.Spec.ParentTurnID {
					return nil, "", errors.New("mutation call provenance mismatch")
				}
				if e.server == nil {
					return nil, "", errors.New("run mutation bridge unavailable")
				}
				inputs, err := e.server.ResolveAgentRunInputs(agentrun.WithPrincipalOwner(ctx, e.owner), run.Spec)
				if err != nil {
					return nil, "", err
				}
				if scopeIncludes(inputs.Binding.PermissionScope, "patch.propose") && scopeIncludes(inputs.Binding.PermissionScope, "patch.execute.approval_required") {
					if call.Name == uce.ToolName && agentUCEToolEnabled() {
						// Invalid complete UCE arguments cannot become an
						// executable pending ledger. Close the original call
						// with a denial under the existing run binding.
						_, _, _, parseErr := normalizeAgentCall(agentchat.FunctionCall{CallID: call.CallID, Name: call.Name, Arguments: call.Arguments}, true)
						if parseErr == nil {
							return nil, "", nil
						}
						invalidUCEFeedback = agentUCERejectionFeedback(parseErr)
					}
					if call.Name == "taskdeck_submit_patch" && agentLegacyPatchToolEnabled() {
						return nil, "", nil
					}
				}
			}
		}
	}
	if ctx.Err() != nil {
		return nil, "", ctx.Err()
	}
	s := e.server
	inputs, err := s.ResolveAgentRunInputs(agentrun.WithPrincipalOwner(ctx, e.owner), run.Spec)
	if err != nil {
		return nil, "", err
	}
	if inputs.Snapshot.Policy == nil {
		return nil, "", errors.New("run policy unavailable")
	}
	// A run's unlimited repair window requires both pinned and live owner
	// consent. Do not use the legacy session's selected model as run scope.
	unlimited := false
	if run.Spec.RetryMode==agentchat.RetryUnlimited && !s.Config.SharedServerEnabled && e.owner=="local" {
		if journal,storeErr:=s.agentChatStore();storeErr==nil{
			if x,getErr:=journal.Get(run.Spec.ConversationID,e.owner);getErr==nil&&x.ProjectID==inputs.ProjectID{
				unlimited=agentRunUnlimitedRepairGranted(x,inputs.Snapshot.Policy.Automation,run.Spec.RetryMode,time.Now().UTC())
			}
		}
	}
	code := "UNSUPPORTED_TOOL"
	if len(pending) > 1 {
		code = "MULTIPLE_TOOL_CALLS"
	}
	batchCorrection := ""
	if len(pending) > 1 && agentUCPCompactCollectEnabled() && scopeIncludes(inputs.Binding.PermissionScope, "files.read") {
		var calls []agentchat.FunctionCall
		for _, call := range run.History {
			if call.Type != "function_call" { continue }
			if _, ok := pending[call.CallID]; !ok { continue }
			if call.OriginRunID != run.Spec.RunID || call.ProviderID != run.Spec.ProviderID ||
				call.ModelID != run.Spec.ModelID || call.ParentTurnID != run.Spec.ParentTurnID {
				return nil, "", errors.New("unsupported tool call is not bound to the active run")
			}
			calls = append(calls, agentchat.FunctionCall{CallID: call.CallID, Name: call.Name, Arguments: call.Arguments})
		}
		batchCorrection = agentReadBatchCorrection(calls)
	}
	results := make([]agentchat.HistoryItem, 0, len(pending))
	for _, call := range run.History {
		if call.Type != "function_call" {
			continue
		}
		if _, ok := pending[call.CallID]; !ok {
			continue
		}
		if call.OriginRunID != run.Spec.RunID || call.ProviderID != run.Spec.ProviderID ||
			call.ModelID != run.Spec.ModelID || call.ParentTurnID != run.Spec.ParentTurnID || call.CallID == "" {
			return nil, "", errors.New("unsupported tool call is not bound to the active run")
		}
		feedback := agentRejectedUnsupportedToolFeedback(call.Name, code)
		if batchCorrection != "" {
			feedback = batchCorrection
			batchCorrection = ""
		}
		if len(pending)==1 && call.Name=="taskdeck_submit_patch" && !agentLegacyPatchToolEnabled(){
			feedback=agentLegacyPatchDisabledFeedback(scopeIncludes(inputs.Binding.PermissionScope,"patch.propose")&&scopeIncludes(inputs.Binding.PermissionScope,"patch.execute.approval_required"))
		}
		if invalidUCEFeedback != "" && len(pending) == 1 && call.Name == uce.ToolName {
			feedback = invalidUCEFeedback
		}
		w:=agentScopedDenialWindow(run.History,call.CallID,feedback,run.Spec.ProviderID,run.Spec.ModelID)
		if reason:=agentDenialRepairBlock(w,unlimited&&agentReliabilityRepairable(feedback));reason!=""{
			return nil,"",fmt.Errorf("%s: repeated rejected tool requests; no tool was executed; review required",reason)
		}
		feedback=agentEscalateRepairReceipt(run.History,call.CallID,feedback,run.Spec.ProviderID,run.Spec.ModelID)
		results = append(results, agentchat.HistoryItem{Type: "function_call_output",
			CallID: call.CallID, Content: feedback,
			OriginRunID: run.Spec.RunID, ProviderID: run.Spec.ProviderID, ModelID: run.Spec.ModelID,
			ParentTurnID: run.Spec.ParentTurnID})
		delete(pending, call.CallID)
	}
	history := append(append([]agentchat.HistoryItem(nil), run.History...), results...)
	store, err := s.agentContextSnapshotStore(e.owner)
	if err != nil {
		return nil, "", err
	}
	snapshot, err := store.CreateWithPolicy(run.Spec.OwnerWorkspaceID, run.Spec.ConversationID, inputs.ProjectID, history, inputs.Snapshot.SourceRefs, inputs.Snapshot.Policy)
	if err != nil {
		return nil, "", err
	}
	return results, snapshot.ID, nil
}

 // The input snapshot was the exact provider history; the pending call is
 // the only new request to resolve. Never search another run's live history
 // or an unbound local session archive for a J digest.
func agentRunJournalRecall(run agentrun.Record,inputs AgentRunInputs,call agentchat.HistoryItem,request agentUCRRecallRequest)string{
 deny:=func(msg string)string{return runCollectionDiagnostic("UCR_RECALL_UNAVAILABLE",msg+" No native command ran. Use an exact J digest in the bound input, existing C/L/F/H evidence, or targeted current COLLECT only for missing source; never replay completed/UNKNOWN work.",false)}
 if request.Operation!=""||request.RefKind!=agentJournalRecallKind{return deny("Invalid journal recall operation.")}
 if err:=agentRunJournalInputBinding(run,inputs,call);err!=nil{return deny(err.Error())}
 recall,err:=agentchat.RecallJournalHistory(inputs.Snapshot.History,request.Ref,request.Start,request.End)
 if err!=nil{
  switch err.Error(){
  case "receipt byte range starts outside a UTF-8 character boundary","receipt range too short for UTF-8 character":return deny("Correct the 1-based UTF-8 byte range for this historical receipt.")
  default:return deny("Historical receipt is unavailable in the bound snapshot or requested range.")
  }
 }
 raw,_:=json.Marshal(map[string]any{"source":"journal_recall","status":"PASS","historical":true,"receipt_sha256":request.Ref,"start_byte":recall.Start,"end_byte":recall.End,"total_bytes":recall.Total,"partial":recall.Partial,"text":recall.Text})
 return string(raw)
}

func agentRunJournalInputBinding(run agentrun.Record,inputs AgentRunInputs,call agentchat.HistoryItem)error{
 if err:=verifyAgentRunSnapshotBinding(run.Spec,inputs.Snapshot);err!=nil{return errors.New("Immutable run input binding is unavailable.")}
 if len(inputs.Snapshot.History)>=len(run.History){return errors.New("Pending call does not follow the bound input.")}
 for i,item:=range inputs.Snapshot.History{if item!=run.History[i]||item.CallID==call.CallID{return errors.New("Run history differs from the immutable input.")}}
 pending,ok:=pendingRunCollection(run.History)
 if !ok||pending!=call||call.OriginRunID!=run.Spec.RunID||call.ProviderID!=run.Spec.ProviderID||call.ModelID!=run.Spec.ModelID||call.ParentTurnID!=run.Spec.ParentTurnID{return errors.New("Pending call provenance is invalid.")}
 return nil
}

// Pure transformation. Commit pins and tool output together in the new
// immutable snapshot; no sidecar mutation or legacy session CAS is needed.
// A later independent run is a new pin scope.
func agentRunJournalPins(run agentrun.Record,inputs AgentRunInputs,call agentchat.HistoryItem,request agentUCRRecallRequest)(string,[]agentchat.EvidencePinRef,bool){
 deny:=func(msg string)(string,[]agentchat.EvidencePinRef,bool){return runCollectionDiagnostic("JOURNAL_PIN_UNAVAILABLE",msg+" No native command ran. Use pins to inspect this run; correct only the exact historical reference or capacity. Never replay completed/UNKNOWN work.",false),nil,false}
 if err:=agentRunJournalInputBinding(run,inputs,call);err!=nil{return deny(err.Error())}
 if inputs.Snapshot.Policy==nil||inputs.Snapshot.Policy.RunBinding==nil||request.RefKind!=agentJournalRecallKind{return deny("Run pin scope unavailable.")}
 pins:=append([]agentchat.EvidencePinRef{},inputs.Snapshot.Policy.JournalPins...)
 at:=-1
 for i,p:=range pins{if p.Digest=="J"+request.Ref{at=i;break}}
 switch request.Operation{
 case "pin":
  if at<0{
   if len(pins)>=agentchat.MaxEvidencePins{return deny("Pin capacity reached; unpin an unused reference first.")}
   p,err:=agentchat.JournalPinReference(inputs.Snapshot.History,request.Ref)
   if err!=nil{return deny(err.Error())}
   pins=append(pins,p)
  }
 case "unpin":if at>=0{pins=append(pins[:at],pins[at+1:]...)}
 case "pins":
 default:return deny("Invalid pin operation.")
 }
 raw,_:=json.Marshal(map[string]any{"s":"PASS","pins":pins,"historical":true,"scope":"run"})
 return string(raw),pins,true
}

func(s *Server) agentRunStandingCommandRules(owner string,spec agentchat.RunSpec,inputs AgentRunInputs)[]agentchat.CollectCommandRule{
 if inputs.Snapshot.Policy==nil||s.Config.SharedServerEnabled||owner!="local"{return nil}
 store,err:=s.agentChatStore();if err!=nil{return nil}
 x,err:=store.Get(spec.ConversationID,owner);if err!=nil{return nil}
 p:=inputs.Snapshot.Policy.Automation
 candidates:=p.CollectCommandApprovals
 if p.AutoExecuteCollection{candidates=x.CollectCommandApprovals}
 out:=[]agentchat.CollectCommandRule{}
 for _,r:=range candidates{
  raw,_:=json.Marshal(map[string]any{"actions":[]any{map[string]any{"type":"command","execution":"run","argv":r.Argv,"cwd":r.Cwd}}})
  if s.agentRunCollectScriptAllowed(owner,spec,inputs,raw){out=append(out,r)}
 }
 return out
}
