package server

import (
	"encoding/json"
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
				return agentRejectedPatchFeedback("UCE_INVALID", uce.RepairDiagnostic(ue)+"; advisory only: "+hint, true)
			}
		}
		if ue.Code == uce.CodeNoChange && validUCENoChangeSHA(ue.NoChangeSHA256) {
			return agentUCENoChangeFeedback(ue, false)
		}
		message := uce.RepairDiagnostic(ue)
		if advice := uce.UnsupportedAdvice(ue); advice != "" && !strings.Contains(message, advice) {
			message += " " + advice
		}
		return agentRejectedPatchFeedback("UCE_INVALID", message, true)
	}
	return agentRejectedPatchFeedback("UCE_INVALID", "UCE proposal rejected before queueing; no file was changed. Use a verified short reference or a fresh targeted COLLECT.", true)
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
 Status string `json:"status"`
 ReasonCode string `json:"reason_code"`
 Message string `json:"message"`
 PatchQueued bool `json:"patch_queued"`
 PatchExecuted bool `json:"patch_executed"`
 RetryableByAI bool `json:"retryable_by_ai"`
 NoChangeSHA256 string `json:"no_change_sha256"`
 Repeated bool `json:"repeated_no_change,omitempty"`
}

func validUCENoChangeSHA(s string) bool {
 if len(s)!=64{return false}
 for _,c:=range s {if !(c>='0'&&c<='9'||c>='a'&&c<='f'){return false}}
 return true
}

func agentUCENoChangeFeedback(e *uce.UCError, repeated bool) string {
 msg:=uce.RepairDiagnostic(e)
 if repeated {msg+="; repeated identical virtual outcome in current repair window; choose a different corrective edit or verify remaining work with native COLLECT"}
 raw,_:=json.Marshal(agentUCENoChangeReceipt{Status:"REJECTED",ReasonCode:"UCE_INVALID",Message:msg,RetryableByAI:true,NoChangeSHA256:e.NoChangeSHA256,Repeated:repeated})
 return string(raw)
}

func agentUCERejectionFeedbackForHistory(err error, history []agentchat.HistoryItem) string {
 var e *uce.UCError
 if !asUCError(err,&e)||e.Code!=uce.CodeNoChange||!validUCENoChangeSHA(e.NoChangeSHA256){return agentUCERejectionFeedback(err)}
 // Same repair-window boundaries as the existing consecutive-denial
 // guard. Only canonical function outputs count, not assistant text.
 for i:=len(history)-1;i>=0;i-- {
  item:=history[i]
  if item.Type=="user"{break}
  if item.Type!="function_call_output"{continue}
  if !agentRepairableDenialOutput(item.Content){break}
  var prev agentUCENoChangeReceipt
  if item.CallID!=""&&json.Unmarshal([]byte(item.Content),&prev)==nil&&prev.ReasonCode=="UCE_INVALID"&&prev.NoChangeSHA256==e.NoChangeSHA256{
   return agentUCENoChangeFeedback(e,true)
  }
 }
 return agentUCENoChangeFeedback(e,false)
}
