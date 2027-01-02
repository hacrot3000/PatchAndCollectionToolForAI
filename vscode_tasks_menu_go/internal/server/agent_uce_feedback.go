package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/agentchat"

	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

// agentUCECompactFeedback keeps model-visible tool output short and truthful.
// Full native logs and artifacts remain available in Patch Tool History.
func agentUCECompactFeedback(proposalID, status, mutation string, files int, failedOp, nativeRunID string) string {
	if proposalID != "" && strings.HasPrefix(proposalID, "P") && len(proposalID) > 1 {
		proposalID = proposalID[1:]
	}
	if len(proposalID) > 12 {
		proposalID = proposalID[:12]
	}
	status = strings.ToUpper(strings.TrimSpace(status))
	mutation = strings.ToUpper(strings.TrimSpace(mutation))
	if mutation == "" {
		mutation = "UNKNOWN"
	}
	parts := []string{"P=" + proposalID, "status=" + status, fmt.Sprintf("files=%d", files), "mut=" + mutation, "mutation_source=native"}
	if failedOp != "" {
		parts = append(parts, "failed="+failedOp)
	}
	if nativeRunID != "" {
		nativeRunID = strings.TrimSpace(nativeRunID)
		if len(nativeRunID) > 32 {
			nativeRunID = nativeRunID[:32]
		}
		parts = append(parts, "native="+nativeRunID)
	}
	return strings.Join(parts, " ")
}

func agentUCECompactFeedbackFromNative(proposalID, nativeResult string) string {
	status, mutation, failedOp, runID, files := agentUCEOutcomeFromNative(nativeResult)
	if status == "" {
		status = "UNKNOWN"
	}
	return agentUCECompactFeedback(proposalID, status, mutation, files, failedOp, runID)
}

func agentUCERejectionFeedback(err error) string {
	// The journal requires canonical JSON for rejected, non-executed calls.
	// Keep the existing allowlisted reason_code; typed UCE details are
	// bounded inside message, never copied from arbitrary model tokens.
	var ue *uce.UCError
	if asUCError(err, &ue) {
		if ue.Code == uce.CodeStaleCandidate {
			hint := uce.StaleCandidateRepairHint(ue.StaleMapping)
			if hint != "" {
				return agentUCEStaleLineageFeedback(ue, hint)
			}
		}
		if ue.Code == uce.CodeNoChange && validUCENoChangeSHA(ue.NoChangeSHA256) {
			return agentUCENoChangeFeedback(ue, false)
		}
		message := uce.RepairDiagnostic(ue)
		if ue.Code == uce.CodeSyntax || ue.Code == uce.CodeUnknownOp {
			message += " " + uce.ArgumentShapeGuidance
		}
		if advice := uce.UnsupportedAdvice(ue); advice != "" && !strings.Contains(message, advice) {
			message += " " + advice
		}
		return agentRejectedPatchFeedback("UCE_INVALID", message, true)
	}
	// Envelope syntax is independent of source coverage. Generic advice to
	// COLLECT again wastes tokens and can create a denial/read/denial loop.
	// Keep the reason code and no-execution receipt stable for older journals.
	var repair string
	switch {
	case errors.Is(err,agentchat.ErrUCEEnvelopeSize):
		repair="UCE_ENVELOPE_SIZE: empty, invalid UTF-8 or oversized arguments. Submit a nonempty valid UTF-8 e string; split oversized edits."
	case errors.Is(err,agentchat.ErrUCEEnvelopeObject),errors.Is(err,agentchat.ErrUCEEnvelopeTrailing):
		repair="UCE_ENVELOPE_OBJECT: arguments are not exactly one JSON object. Send only {\"e\":\"...\"}; no prose or trailing JSON."
	case errors.Is(err,agentchat.ErrUCEEnvelopeField):
		repair="UCE_ENVELOPE_FIELD: missing, extra or duplicate field. Use exactly one lowercase e key; remove all other keys."
	case errors.Is(err,agentchat.ErrUCEEnvelopeString):
		repair="UCE_ENVELOPE_STRING: e is null or not a string. Encode the compact program as one JSON string with escaped newlines."
	}
	if repair!=""{
		return agentRejectedPatchFeedback("UCE_INVALID",repair+" Example: "+uce.EditEnvelopeExample+" (substitute actual delivered ref and rows). Correct only the envelope and reuse existing verified evidence. No new COLLECT needed for this error.",true)
	}
	return agentRejectedPatchFeedback("UCE_INVALID", "UCE proposal rejected before queueing; exact validation cause unavailable. No file was changed. Inspect current UCE contract once and verify the failed operation/ref; do not blindly repeat the call or COLLECT the entire workspace. If a corrected call still fails, report the precise blocker.", true)
}

func agentUCEDenialCode(raw string)string{
 code:=agentReliabilityReason(raw)
 if strings.HasPrefix(code,"UCE_"){return code}
 return ""
}
func agentRecordUCEDenialDiagnostic(x *agentchat.Session,callID,raw string){
 if x==nil||callID==""{return}
 if code:=agentUCEDenialCode(raw);code!=""{
  x.AppendEvent("uce_denial_diagnostic","tool_rejected",callID,code)
 }
}

func asUCError(err error, target **uce.UCError) bool {
	for err != nil {
		if typed, ok := err.(*uce.UCError); ok {
			*target = typed
			return true
		}
		type unwrapper interface{ Unwrap() error }
		u, ok := err.(unwrapper)
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}

// No-change receipts are server-produced, source-free, and keep the existing
// denial reason and zero-side-effect fields. Repetition is advisory; never
// suppress the outstanding call output or invent a native success receipt.
type agentUCENoChangeReceipt struct {
	Status         string `json:"status"`
	ReasonCode     string `json:"reason_code"`
	Message        string `json:"message"`
	PatchQueued    bool   `json:"patch_queued"`
	PatchExecuted  bool   `json:"patch_executed"`
	RetryableByAI  bool   `json:"retryable_by_ai"`
	NoChangeSHA256 string `json:"no_change_sha256"`
	Repeated       bool   `json:"repeated_no_change,omitempty"`
}

func validUCENoChangeSHA(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func agentUCENoChangeFeedback(e *uce.UCError, repeated bool) string {
	msg := uce.RepairDiagnostic(e)
	if repeated {
		msg += "; repeated identical virtual outcome in current repair window; choose a different corrective edit or verify remaining work with native COLLECT"
	}
	raw, _ := json.Marshal(agentUCENoChangeReceipt{Status: "REJECTED", ReasonCode: "UCE_INVALID", Message: msg, RetryableByAI: true, NoChangeSHA256: e.NoChangeSHA256, Repeated: repeated})
	return string(raw)
}

func agentUCERejectionFeedbackForHistory(err error, history []agentchat.HistoryItem) string {
	var e *uce.UCError
	if !asUCError(err, &e) || e.Code != uce.CodeNoChange || !validUCENoChangeSHA(e.NoChangeSHA256) {
		return agentUCERejectionFeedback(err)
	}
	// Same repair-window boundaries as the existing consecutive-denial
	// guard. Only canonical function outputs count, not assistant text.
	for i := len(history) - 1; i >= 0; i-- {
		item := history[i]
		if item.Type == "user" {
			break
		}
		if item.Type != "function_call_output" {
			continue
		}
		if !agentRepairableDenialOutput(item.Content) {
			break
		}
		var prev agentUCENoChangeReceipt
		if item.CallID != "" && json.Unmarshal([]byte(item.Content), &prev) == nil && prev.ReasonCode == "UCE_INVALID" && prev.NoChangeSHA256 == e.NoChangeSHA256 {
			return agentUCENoChangeFeedback(e, true)
		}
	}
	return agentUCENoChangeFeedback(e, false)
}

// The ordinary durable rejected ToolCallRecord stores this bounded advisory
// lineage in Result with the original call ID/argument hash. No separate
// registry pin or executable candidate is stored, and no consumer may use
// this historical JSON as approval. Keep full source and package out.
func agentUCEStaleLineageFeedback(e *uce.UCError, hint string) string {
	message := uce.RepairDiagnostic(e) + "; advisory only: " + hint
	basic := agentRejectedPatchFeedback("UCE_INVALID", message, true)
	c := e.StaleMapping
	if c == nil || c.ParentID == "" || !ucePostDigest(c.ParentSHA256) || !ucePostDigest(c.RevisionSHA256) || !ucePostDigest(c.NativeReceiptSHA256) {
		return basic
	}
	var receipt map[string]json.RawMessage
	if json.Unmarshal([]byte(basic), &receipt) != nil {
		return basic
	}
	raw, err := json.Marshal(c)
	if err != nil || len(raw) > 8192 {
		return basic
	}
	receipt["stale_candidate"] = raw
	b, err := json.Marshal(receipt)
	if err != nil || len(b) > agentPatchFeedbackLimit {
		return basic
	}
	return string(b)
}
