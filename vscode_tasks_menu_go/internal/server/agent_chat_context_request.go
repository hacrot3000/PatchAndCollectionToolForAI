package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentdb"
	"bletonfc/vscode_tasks_menu/internal/agentchat/contextcompact"
)

// Validate the final serialized target format before PREPARED. On local
// build/format failure only, retry a minimal optional-history projection.
// Do not turn a token estimate into a new hard read quota.
func agentBuildContextRequest(x agentchat.Session, model agentchat.ModelConfig, p agentchat.ProviderConfig, c agentchat.RequestConfig) ([]byte, error) {
	body, _, _, err := agentBuildContextEpoch(x, model, p, c, nil, false)
	return body, err
}

// Checkpoints are optional derived projections, never a provider receipt,
// PREPARED payload or execution authority. Failure falls back to rebuilding.
func (s *Server) agentBuildCachedContextRequest(store *agentchat.Store, x agentchat.Session, model agentchat.ModelConfig, p agentchat.ProviderConfig, credential string, c agentchat.RequestConfig) ([]byte, error) {
	if s.Config.SharedServerEnabled {
		c.Mode=agentchat.Stateless
		c.PreviousResponseID=""
		c.ConversationID=""
		x.PreviousResponseID=""
		x.ConversationID=""
	}
	if s.Config.SharedServerEnabled && agentchat.ProviderUsesPromptCacheKey(p) {
		key,err:=s.agentScopedProviderAffinity(x,p,c.Model,credential)
		if err!=nil{return nil,err}
		c.PromptCacheKey=key
	}
	// Full stateless replay must first compare ledger digests to canonical
	// receipts and classify complete tool pairs. The final serializer already
	// projects History+Next together. Early separate projection can change a
	// receipt before the ledger check or give it a different representation
	// once it moves from Next to History. Retain the legacy stateful path.
	if c.EnableCompactCollectionTool && c.Mode != agentchat.Stateless {
		x = agentCompactProviderSession(x)
		c.History = agentCompactProviderHistory(c.History)
		c.Next = agentCompactProviderHistory(c.Next)
	}
	// Explicit experimental layout only for the legacy stateless builder.
	c.TrustedCurrentSuffix = c.Mode == agentchat.Stateless && s.agentTrustedSuffixVerified(x.Owner,p,model,credential)
	// Ask User is an interactive local legacy tool, not a Run Manager worker.
	c.EnableAskUserTool = (c.EnablePatchTool || c.EnableEditTool) && x.Owner == "local" && !s.Config.SharedServerEnabled
	c.EnableDatabaseTools=c.EnableCollectionTool&&s.agentDatabaseToolsAvailable(x)
	cerNative:=c.EnableAskUserTool||c.EnableCollectionTool
	if s.Config.SharedServerEnabled{cerNative=model.ToolCalling&&s.agentToolCapabilityVerified(x.Owner,p,model)}
	s.commandRequestConfigure(x,&c,cerNative)
	if c.EnableDatabaseTools{c.Instructions+=" "+agentdb.Instructions}
	if x.Owner == "local" {
		c.Instructions += s.agentNimGatewayInstructions(x.ProjectID)
	}
	if c.EnableAskUserTool {
		c.Instructions += " " + agentchat.AskUserInstructions + " " + agentchat.AutomationPermissionInstructions
	}
	if store == nil {
		return agentBuildContextRequest(x, model, p, c)
	}
	if c.Mode != agentchat.Stateless {
		body, err := agentBuildContextRequest(x, model, p, c)
		if err == nil {
			if e := store.WriteCacheEpoch(x.ID, x.Owner, x.Revision, nil); e != nil {
				s.recordAgentDebugEvent(x.Owner, x.ID, "", "provider_cache", "cache.epoch.invalidate_failed", "", "Stateful request: derived stateless checkpoint could not be removed.")
			}
		}
		return body, err
	}
	old, readErr := store.ReadCacheEpoch(x.ID, x.Owner, x.Revision)
	// Pins are a recovery selection hint only. A damaged sidecar cannot
	// authorize dropping evidence; ordinary full input is unaffected.
	c.PinnedJournalDigests,_=store.ReadEvidencePinDigests(x.ID,x.Owner,x.Revision)
	// Restore verified ordered Collection and Patch archive history in a
	// private projection. Historical ledger records classify synthetic and
	// failed receipts only; do not reintroduce them into the active ledger.
	archiveReason := ""
	if x.HistoryArchiveParts>0||x.PatchArchiveParts>0 {
		projected, historical, restored, why, restoreErr := store.RestoreOrderedHistory(x)
		archiveReason = fmt.Sprintf("; archive_restore=%s; restored_items=%d",why,restored)
		if restoreErr==nil&&restored>0 {
			x=projected
			c.HistoricalProjectionCalls=historical
			c.AllowArchiveProjection=true
		}
	}
	// Token learning remains diagnostic only under full-history policy.
	body, next, reason, err := agentBuildContextEpoch(x, model, p, c, old, true)
	if err == nil {
		// Reuse only a previously accepted forced recovery of this exact
		// append-only source prefix. No new compact decision is made here.
		if strings.HasPrefix(reason,"full_history")||reason=="append_only"||reason=="identical" {
			if retained,ok:=store.ApplyContextRecoveryWindow(x.ID,x.Owner,x.Revision,p,credential,body);ok{
				body=retained
				next=nil // full-input epoch is not the actual transmitted prefix
				reason="accepted_context_window_append"
			}
		}
		// Build observations only, before PREPARED/egress. Keep distinct
		// from confirmed provider rejection/retry attempt counters.
		if strings.HasPrefix(reason,"compact_local_limit"){
			s.recordAgentDebugEvent(x.Owner,x.ID,"","provider_cache","context.local_limit_projection","","Successful local-limit recovery build; not egress.")
		}else if reason=="accepted_context_window_append"{
			s.recordAgentDebugEvent(x.Owner,x.ID,"","provider_cache","context.accepted_window_projection","","Reused accepted window; no new compaction.")
		}
		if readErr != nil {
			reason += "; prior_checkpoint_unavailable"
		}
		if e := store.WriteCacheEpoch(x.ID, x.Owner, x.Revision, next); e != nil {
			reason += "; checkpoint_unavailable"
		}
		if next != nil {
			reason += "; epoch=" + next.ID
		}
		s.recordAgentDebugEvent(x.Owner, x.ID, "", "provider_cache", "cache.epoch", "", reason+archiveReason)
	}
	return body, err
}

func agentBuildContextEpoch(x agentchat.Session, model agentchat.ModelConfig, p agentchat.ProviderConfig, c agentchat.RequestConfig, old *agentchat.CacheEpoch, enabled bool, hints ...*agentchat.CacheTokenHint) ([]byte, *agentchat.CacheEpoch, string, error) {
	var hint *agentchat.CacheTokenHint
	if len(hints) == 1 {
		hint = hints[0]
	}
	body, next, reason, err := agentBuildContextEpochAttempt(x, model, p, c, old, enabled, true, false, hint)
	if err == nil {return body,next,reason,nil}
	limitErr:=agentLocalContextLimit(err)
	hasAdvice:=c.Mode==agentchat.Stateless&&(c.EnableCollectionTool||c.NativeCollectionContract!="")
	if hasAdvice {
		// Exhaust both full-history layouts BEFORE permitting lossy recovery.
		// Optional static advice is not a reason to remove source or decisions.
		fallback,checkpoint,why,e:=agentBuildContextEpochAttempt(x,model,p,c,old,enabled,false,false,hint)
		if e==nil{return fallback,checkpoint,why+"; optional_advice_omitted",nil}
		limitErr=agentLocalContextLimit(e)
		body,next,reason,err=fallback,checkpoint,why,e
	}
	if !limitErr{return body,next,reason,err}
	// Prefer the smaller guidance envelope once the actual local limit is
	// confirmed. Never compact because of an estimated model budget.
	body,next,reason,err=agentBuildContextEpochAttempt(x,model,p,c,old,enabled,!hasAdvice,true,hint)
	if err==nil&&hasAdvice{reason+="; optional_advice_omitted"}
	return body,next,reason,err
}
func agentBuildContextEpochAttempt(x agentchat.Session, model agentchat.ModelConfig, p agentchat.ProviderConfig, c agentchat.RequestConfig, old *agentchat.CacheEpoch, enabled, advice, allowLimitRecovery bool, hint *agentchat.CacheTokenHint) ([]byte, *agentchat.CacheEpoch, string, error) {
	if agentchat.ProviderUsesPromptCacheKey(p) && c.PromptCacheKey=="" {
		c.PromptCacheKey = agentchat.ProviderAffinityKey(x, p, c.Model)
	}
	c.PromptCacheRetention = p.PromptCacheRetention
	c.PromptCacheTTL = p.PromptCacheTTL
	if c.Mode == agentchat.Stateless {
		x = agentProjectHistoricalCollectionPack(x, c.NativeCollectionContract)
		// The same guidance is useful before and after the advisory threshold.
		// Do not mutate the system prefix merely because an estimate crosses it.
		if advice && (c.EnableCollectionTool || c.NativeCollectionContract != "") {
			c.Instructions += agentCollectionBudgetAdvice
		}
	}
	budgetInstructions := c.Instructions
	if c.NativeCollectionContract != "" {
		budgetInstructions += "\n" + c.NativeCollectionContract
	}
	budgetInstructions += c.CurrentInstructions
	policy := agentContextPolicy(x, model, budgetInstructions, c.Next, false)
	policy.PinnedJournalDigests=c.PinnedJournalDigests
	// Reproduce the same historical receipt projection that existed before
	// archival, without making old ToolCalls visible to any execution path.
	for _,call:=range c.HistoricalProjectionCalls {
		if call.TextFallback{policy.SyntheticPatchIDs[call.CallID]=true}
		if call.Name=="taskdeck_submit_patch"&&call.Status=="error"&&call.FeedbackSent&&call.FeedbackStatus=="acknowledged"&&call.Result!=""{
			policy.AcknowledgedFailedPatchReceipts[call.CallID]=agentchat.BodyDigest([]byte(call.Result))
		}
	}
	scoped := policy
	scoped.Next = nil
	scoped.PinnedJournalDigests=nil
	// The final serialized epoch hashes the actual instruction envelope and
	// tools. Do not bind it a second time to the pre-serialization budget
	// text (which includes a mutable trusted suffix even when not inline).
	// Keep the full instructions in policy for every budget calculation.
	scoped.Instructions = ""
	scopeBytes, _ := json.Marshal([]any{"cache-epoch-full-v4", agentchat.RunProviderConfigVersion(p, model), c.Model, c.Mode, c.ReasoningEffort, c.EnablePatchTool, c.EnableEditTool, c.EnableCollectionTool, c.EnableAskUserTool, c.EnableDatabaseTools, c.NativeCollectionContract, c.PromptCacheKey, scoped})
	scope := agentchat.BodyDigest(scopeBytes)
	// Always try the full valid history first. Token estimates, cache misses,
	// changed instructions and low cache headroom are not compaction triggers.
	// Explicit provider context rejection is handled by bounded context retry.
	c.History = contextcompact.FullHistory(x.History, policy)
	// FullHistory may add archive/lifecycle notes, and the current receipt
	// is not yet included in the persisted journal. Allow a tiny wire-only
	// margin rather than compacting the whole prefix immediately before Save.
	// Generic builders, canonical journal validation and stateful delta stay unchanged.
	c.AllowProjectionHeadroom = c.Mode == agentchat.Stateless && len(c.Next)<=4 && len(x.History)<=agentchat.MaxProviderProjectionItems
	body, err := agentchat.BuildResponsesRequest(c)
	if err == nil {
		_, err = agentchat.MeasureProviderPayload(p.APIType, body)
	}
	reason := "full_history"
	if err == nil {
		var checkpoint *agentchat.CacheEpoch
		if enabled && c.Mode == agentchat.Stateless {
			checkpoint, reason = contextcompact.FullHistorySerializedEpoch(x.History, policy, scope, p.APIType, body, old)
		}
		return body, checkpoint, reason, nil
	}
	// Invalid configuration or format is not permission to discard context.
	// Only actual local size/item errors activate this recovery path.
	if !allowLimitRecovery || !agentLocalContextLimit(err) {
		return nil, nil, reason, fmt.Errorf("mandatory context or provider format cannot fit; exact current receipt and owner instructions retained: %w", err)
	}
	reason = "compact_local_limit"
	last := err
	// Classify canonical pairs; estimate compact wire independently.
	// The final serializer projects retained pairs, not the compactor.
	fallbackHistory := x.History
	policy.CompactCollection = c.Mode == agentchat.Stateless && c.EnableCompactCollectionTool
	for _, minimal := range []bool{false, true} {
		policy.Minimal = minimal
		c.History, _ = contextcompact.Build(fallbackHistory, policy)
		body, e := agentchat.BuildResponsesRequest(c)
		if e == nil {
			_, e = agentchat.MeasureProviderPayload(p.APIType, body)
		}
		if e == nil {
			return body, nil, reason, nil
		}
		last = e
	}
	return nil, nil, reason, fmt.Errorf("mandatory context or provider format cannot fit; exact current receipt and owner instructions retained: %w", last)
}

// The limits are explicit serializer/transport errors, not estimated tokens.
func agentLocalContextLimit(err error) bool {
	if err == nil {
		return false
	}
	for errors.Unwrap(err)!=nil{err=errors.Unwrap(err)}
	switch err.Error() {
	case "too many history items", "AI request exceeds 4 MiB context limit", "Chat Completions request exceeds size limit", "canonical payload exceeds technical size limit":
		return true
	}
	return strings.Contains(err.Error(), "history item exceeds limit")
}

const agentCollectionBudgetAdvice = "\nCONTEXT PRESSURE GUIDANCE (advisory, not an execution restriction): If another authorized native COLLECT is needed, request only the exact missing path, symbol, search or line range. Prefer small bounded excerpts using the installed schema's supported actions and limits. Reuse verified earlier observations and native artifact references; do not fetch an entire large source file to repeat evidence. If the task is read-only, continue useful inspection; do not invent a Patch to end the read loop. Preserve the exact current receipt and original user objective."

func agentCollectionBudgetPressure(model agentchat.ModelConfig, m agentchat.ProviderPayloadMeasurement) bool {
	limit := model.MaxInputTokens
	if limit <= 0 {
		limit = contextcompact.DefaultInputTokens
	}
	// Same soft planning ceiling used by context compaction. Do not add the
	// reserved output to this input-only model limit or infer provider quota.
	return m.EstimatedInputTokens > 0 && m.EstimatedInputTokens >= limit*contextcompact.SafeInputPercent/100
}

// The learned estimate is only a second opinion for the optional epoch
// wire gate. History compaction, adaptive provider limits and hard wire
// validation are unchanged. Require extra headroom (60% instead of 70%).
func agentCacheEpochWireFits(model agentchat.ModelConfig, m agentchat.ProviderPayloadMeasurement, hint *agentchat.CacheTokenHint, api string, body []byte) (bool, bool) {
	if !agentCollectionBudgetPressure(model, m) {
		return true, false
	}
	if hint == nil || m.Stateful {
		return false, false
	}
	estimate, ok := hint.Estimate(api, body)
	limit := model.MaxInputTokens
	if limit <= 0 {
		limit = contextcompact.DefaultInputTokens
	}
	return ok && estimate < limit*60/100, ok && estimate < limit*60/100
}
