package server

import (
	"fmt"
	"strings"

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
		return agentRejectedPatchFeedback("UCE_INVALID", uce.RepairDiagnostic(ue), true)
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
