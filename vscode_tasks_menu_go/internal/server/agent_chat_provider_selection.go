package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentdb"
)

// Selection is an explicit owner action, never inferred from model output.
// It changes only future admission, not the in-flight HTTP request.
func (s *Server) agentChatProviderSelectionAPI(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	owner := aiPlanOwner(r)
	if owner != "local" || s.Config.SharedServerEnabled {
		http.Error(w, "live provider selection is local only", 403)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var req struct {
		ProviderID       string `json:"provider_id"`
		ModelID          string `json:"model_id"`
		ReasoningEffort  string `json:"reasoning_effort"`
		ExpectedRevision uint64 `json:"expected_revision"`
		ConfirmExternal  bool   `json:"confirm_external"`
	}
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(&req) != nil {
		http.Error(w, "invalid provider selection", 400)
		return
	}
	var extra any
	if !errors.Is(d.Decode(&extra), io.EOF) {
		http.Error(w, "exactly one selection required", 400)
		return
	}
	if !req.ConfirmExternal {
		http.Error(w, "external provider selection consent required", 403)
		return
	}
	store, e := s.agentChatStore()
	if e != nil {
		http.Error(w, "agent journal unavailable", 500)
		return
	}
	x, e := store.Get(id, owner)
	if e != nil || x.Workspace != s.agentOwnerWorkspace() {
		http.Error(w, "session not found", 404)
		return
	}
	p, m, key, e := s.agentLoadSelectedProvider(owner, req.ProviderID, req.ModelID, req.ReasoningEffort)
	if e != nil {
		http.Error(w, e.Error(), 409)
		return
	}
	v := agentchat.ProviderSelection{ProviderID: p.ID, ModelID: m.ID, ReasoningEffort: req.ReasoningEffort,
		ConfigVersion: agentchat.RunProviderConfigVersion(p, m), CredentialFingerprint: agentchat.RunCredentialFingerprint(key)}
	x, e = store.UpdateProviderSelection(id, owner, x.Workspace, req.ExpectedRevision, v)
	if e != nil {
		http.Error(w, "cannot persist next request selection", 409)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"session_id": id, "next_selection": x.NextSelection, "automation_revision": x.AutomationRevision})
}

func (s *Server) agentLoadSelectedProvider(owner, providerID, modelID, effort string) (agentchat.ProviderConfig, agentchat.ModelConfig, []byte, error) {
	var p agentchat.ProviderConfig
	var m agentchat.ModelConfig
	registry, e := s.agentChatProviders()
	if e != nil {
		return p, m, nil, e
	}
	p, e = registry.Get(owner, providerID)
	if e != nil {
		return p, m, nil, errors.New("selected provider unavailable")
	}
	var ok bool
	m, ok = p.FindModel(modelID)
	if !ok {
		return p, m, nil, errors.New("selected model unavailable")
	}
	if effort != "" {
		ok = false
		for _, v := range m.ReasoningEfforts {
			if v == effort {
				ok = true
				break
			}
		}
		if !ok {
			return p, m, nil, errors.New("selected effort is not advertised")
		}
	}
	if s.ConnectionSecrets == nil {
		return p, m, nil, errors.New("credential store unavailable")
	}
	key, e := s.agentProviderGetKey(owner, p.ID)
	if e != nil || len(key) == 0 {
		return p, m, nil, errors.New("selected credential unavailable")
	}
	return p, m, key, nil
}

var errAgentProviderSelectionChanged = errors.New("selected provider configuration changed; select provider/model again to confirm current settings")

// Resolve a durable preference against its explicitly consented config and
// credential version. No automatic fallback to another provider.
func (s *Server) agentResolveSavedSelection(x agentchat.Session) (agentchat.ProviderConfig, agentchat.ModelConfig, []byte, error) {
	v := x.NextSelection
	if v == nil {
		return agentchat.ProviderConfig{}, agentchat.ModelConfig{}, nil, agentchat.ErrInvalidSession
	}
	p, m, key, e := s.agentLoadSelectedProvider(x.Owner, v.ProviderID, v.ModelID, v.ReasoningEffort)
	if e != nil {
		return p, m, nil, e
	}
	if v.ConfigVersion != agentchat.RunProviderConfigVersion(p, m) || v.CredentialFingerprint != agentchat.RunCredentialFingerprint(key) {
		return p, m, nil, errAgentProviderSelectionChanged
	}
	return p, m, key, nil
}

type agentBoundProviderRequest struct {
	session       *agentchat.Session
	provider      *agentchat.ProviderConfig
	model         *agentchat.ModelConfig
	key           *string
	toolAvailable *bool
	switched      bool
}

// agentBuildSelectionPayload reuses the canonical Responses wire input for
// stateless attempts (including exact current receipt/attachments). Stateful
// attempts rebase from the canonical local transcript. Opaque provider
// references and cache affinity must never cross providers.
func (s *Server) agentBuildSelectionPayload(x agentchat.Session, p agentchat.ProviderConfig, m agentchat.ModelConfig, key string, original []byte, tools bool) ([]byte, error) {
	// Provider switches must not carry an experimental developer message
	// to a new endpoint that has not opted in. Preserve its full guidance
	// inline, and preserve all ordinary input items byte-exact.
	current,inlineErr:=agentchat.TrustedCurrentSuffix(original)
	if inlineErr!=nil{return nil,inlineErr}
	original,inlineErr=agentchat.InlineTrustedCurrentSuffix(original)
	if inlineErr!=nil{return nil,inlineErr}
	var old map[string]json.RawMessage
	if json.Unmarshal(original, &old) != nil || len(x.History) == 0 {
		return nil, agentchat.ErrInvalidSession
	}
	var instructions string
	if json.Unmarshal(old["instructions"], &instructions) != nil || strings.TrimSpace(instructions) == "" {
		return nil, agentchat.ErrInvalidSession
	}
	_, prev := old["previous_response_id"]
	_, conv := old["conversation"]
	var stored bool
	_ = json.Unmarshal(old["store"], &stored)
	cut := agentMandatoryRetrySuffix(x.History)
	if cut < 0 || cut >= len(x.History) {
		return nil, agentchat.ErrInvalidSession
	}
	next := x.History[cut:]
	projection := x
	projection.History = x.History[:cut]
	effort := agentProviderReasoningEffort(p, x.ReasoningEffort, m)
	// The UCE builder may intentionally replace an incompatible legacy base
	// policy. Keep the old trusted suffix and the new selection guidance in
	// CurrentInstructions, appended AFTER that normalization. Do not copy a
	// developer wire item to the new endpoint or discard recovery guidance.
	if current!=""{
		instructions=strings.TrimSuffix(instructions,current)
	}
	current += "\nOwner explicitly selected a new provider/model for this request. Continue the same original task using the existing verified receipts. Do not repeat native execution. Use only currently advertised tools."
	if agentchat.StandaloneStatusCheckTurn(x) {
		tools=false
		current += " STATUS-ONLY CHECK: no function tool or text fallback, no native action; return only the requested status block."
	} else if !tools {
		current += " Function tools are unavailable for this model; use only the currently permitted project-bound text fallback."
	}
	// The refreshed session, not previously serialized guidance, governs
	// current automation. Explicitly override any stale permission hints.
	current += "\nCURRENT OWNER CONSENT (overrides earlier automation guidance):"
	if x.AutoCollection==nil||*x.AutoCollection{current+=" read-only COLLECT is enabled subject to native admission."}else{current+=" COLLECT is disabled for this conversation; wait for owner authorization."}
	if x.AutoPatch{current+=" Auto apply Patch is enabled subject to native validation."}else{current+=" Auto apply Patch is OFF; native execution requires separate approval."}
	current+=agentCollectCommandConsentInstructions(x)
	if plan:=agentChatTaskPlanInstructions(x);plan!=""&&!strings.Contains(current,plan){current+="\nLatest owner task plan takes precedence over prior plan text: "+plan}
	c := agentchat.RequestConfig{Model: m.ID, Instructions: instructions, CurrentInstructions:current, Mode: agentchat.Stateless, Next: next,
		ReasoningEffort: effort, MaxOutputTokens: agentInitialOutputBudget(m, effort, tools), EnablePatchTool: agentLegacyPatchToolEnabled() && tools, EnableEditTool: agentUCEToolEnabled() && tools, EnableCollectionTool: tools, EnableCompactCollectionTool: agentUCPCompactCollectEnabled() && tools,
		EnableAskUserTool:        tools && x.Owner == "local" && !s.Config.SharedServerEnabled,
		EnableDatabaseTools:      tools && s.agentDatabaseToolsAvailable(x),
		NativeCollectionContract: agentInstalledCollectionContract(s.Workspace)}
	cerNative:=tools
	if s.Config.SharedServerEnabled{cerNative=m.ToolCalling&&s.agentToolCapabilityVerified(x.Owner,p,m)}
	s.commandRequestConfigure(x,&c,cerNative)
	if c.EnableAskUserTool&&!strings.Contains(c.Instructions,agentchat.AutomationPermissionInstructions){c.Instructions+=" "+agentchat.AutomationPermissionInstructions}
	if c.EnableDatabaseTools&&!strings.Contains(c.Instructions,agentdb.Instructions){c.Instructions+=" "+agentdb.Instructions}
	body, e := agentBuildContextRequest(projection, m, p, c)
	if e != nil {
		return nil, e
	}
	if !prev && !conv && !stored {
		// Preserve the exact already validated wire history including special
		// mandatory receipt resend projection, not a newly summarized substitute.
		var rebuilt map[string]json.RawMessage
		if json.Unmarshal(body, &rebuilt) != nil || len(old["input"]) == 0 {
			return nil, agentchat.ErrInvalidSession
		}
		rebuilt["input"] = old["input"]
		body, e = json.Marshal(rebuilt)
		if e != nil {
			return nil, e
		}
	}
	if agentchat.StandaloneStatusCheckTurn(x)&&!agentStatusCheckWireHasNoTools(body){
		return nil,errors.New("status-only request unexpectedly contains tools")
	}
	if _, e = agentchat.MeasureProviderPayload(p.APIType, body); e != nil {
		return nil, e
	}
	return body, nil
}

// Called only inside the live worker's lease, immediately before an attempt.
// A changed selection creates a distinct PREPARED/SENDING run rather than
// altering the old immutable binding. It does not re-execute any native tool.
func (s *Server) agentRefreshBoundProvider(ctx context.Context, store *agentchat.Store, b *agentBoundProviderRequest, payload []byte) ([]byte, bool, error) {
	if b == nil || store == nil || b.session == nil {
		return payload, false, nil
	}
	if e := ctx.Err(); e != nil {
		return nil, false, e
	}
	x := b.session
	if x.Owner != "local" || s.Config.SharedServerEnabled {
		return payload, false, nil
	}
	for {
		if e := ctx.Err(); e != nil {
			return nil, false, e
		}
		latest, e := store.Get(x.ID, x.Owner)
		if e != nil {
			return nil, false, e
		}
		if latest.Revision != x.Revision || latest.ProviderRun == nil || x.ProviderRun == nil ||
			latest.ProviderRun.ID != x.ProviderRun.ID || latest.ProviderRun.Phase != "sending" {
			return nil, false, agentchat.ErrStaleRevision
		}
		x.RefreshAutomation(latest)
		v := latest.NextSelection
		if v == nil {
			return payload, false, nil
		}
		if v.ProviderID == b.provider.ID && v.ModelID == b.model.ID && v.ReasoningEffort == x.ReasoningEffort &&
			v.ConfigVersion == agentchat.RunProviderConfigVersion(*b.provider, *b.model) &&
			v.CredentialFingerprint == agentchat.RunCredentialFingerprint([]byte(*b.key)) {
			return payload, false, nil
		}
		p, m, key, e := s.agentResolveSavedSelection(latest)
		if e != nil {
			return nil, false, e
		}
		candidate := *x
		candidate.ProviderID = p.ID
		candidate.ModelID = m.ID
		candidate.ReasoningEffort = v.ReasoningEffort
		candidate.PreviousResponseID = ""
		candidate.ConversationID = ""
		tools := !agentchat.StandaloneStatusCheckTurn(candidate) && m.ToolCalling && s.agentToolCapabilityVerified(x.Owner, p, m)
		next, e := s.agentBuildSelectionPayload(candidate, p, m, string(key), payload, tools)
		if e != nil {
			return nil, false, e
		}
		old := *x.ProviderRun
		candidate.Events = append([]agentchat.SessionEvent(nil), x.Events...)
		candidate.AppendEvent("provider_selection_changed", candidate.Status, old.CallID, old.ID)
		if e = setAgentPreparedProviderRun(&candidate, old.Kind, old.CallID, p, m, next); e != nil {
			return nil, false, e
		}
		candidate.ProviderRun.CollectionReplan = old.CollectionReplan
		candidate.ProviderRun.FeedbackAutoResume = old.FeedbackAutoResume
		candidate.ProviderRun.CollectionAutoResume = old.CollectionAutoResume
		requestID := ""
		if x.TurnBinding != nil {
			requestID = x.TurnBinding.RequestID
		}
		if e = agentPinActiveTurnBinding(&candidate, agentchat.Stateless, p, m, agentProviderReasoningEffort(p, v.ReasoningEffort, m), key, next, requestID); e != nil {
			return nil, false, e
		}
		if e = store.StageProviderPayload(candidate, next); e != nil {
			return nil, false, e
		}
		saved, e := store.AdmitSelectedProviderRequest(candidate, x.Revision, v.Revision)
		if errors.Is(e, agentchat.ErrStaleRevision) {
			newest, readErr := store.Get(x.ID, x.Owner)
			if readErr == nil && newest.Revision == x.Revision && newest.NextSelection != nil && newest.NextSelection.Revision > v.Revision {
				// A newer explicit selection won while this request was being built.
				// No new PREPARED/SENDING run committed; rebuild for the latest choice.
				continue
			}
		}
		if e != nil {
			return nil, false, e
		}
		*x = saved
		if e = ctx.Err(); e != nil {
			return nil, false, e
		}
		if e = markAgentProviderSending(store, x); e != nil {
			return nil, false, e
		}
		*b.provider = p
		*b.model = m
		*b.key = string(key)
		*b.toolAvailable = tools
		b.switched = true
		return next, true, nil
	}
}

func (s *Server) agentChatBoundCall(ctx context.Context, x *agentchat.Session, p *agentchat.ProviderConfig, m *agentchat.ModelConfig, key *string, tools *bool, payload []byte) (agentchat.ResponsesResult, error, string, bool) {
	b := &agentBoundProviderRequest{session: x, provider: p, model: m, key: key, toolAvailable: tools}
	result, e, trace := s.agentChatProviderWithRetryUsingWait(ctx, x.Owner, x.ID, *p, *key, payload, waitLegacyProviderRetry, b)
	return result, e, trace, b.switched
}

// Collection can change provider between two requests in the same turn.
// The final response's local display identifies the actual emitting model.
func (s *Server) agentResponseToolAvailability(x agentchat.Session, p agentchat.ProviderConfig, m agentchat.ModelConfig, previous bool, result agentchat.ResponsesResult) bool {
	d := result.RequestDisplay
	if d.ProviderID == "" || (d.ProviderID == p.ID && d.ModelID == m.ID) {
		return previous
	}
	registry, e := s.agentChatProviders()
	if e != nil {
		return false
	}
	actual, e := registry.Get(x.Owner, d.ProviderID)
	if e != nil {
		return false
	}
	model, ok := actual.FindModel(d.ModelID)
	return ok && model.ToolCalling && s.agentToolCapabilityVerified(x.Owner, actual, model)
}
