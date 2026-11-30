package server

import (
	"fmt"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

// agentUCECompactFeedback keeps model-visible tool output short and truthful.
// Full native logs and artifacts remain available in Patch Tool History.
func agentUCECompactFeedback(proposalID, status string, files int, failedOp, nativeRunID string) string {
	if proposalID != "" && strings.HasPrefix(proposalID, "P") && len(proposalID) > 1 {
		proposalID = proposalID[1:]
	}
	if len(proposalID) > 12 {
		proposalID = proposalID[:12]
	}
	status = strings.ToUpper(strings.TrimSpace(status))
	mutation := "UNKNOWN"
	switch status {
	case "PASS":
		mutation = "COMPLETE"
	case "FAIL", "PREFLIGHT_FAIL":
		mutation = "NONE"
	case "PARTIAL":
		mutation = "PARTIAL"
	}
	parts := []string{"P=" + proposalID, "status=" + status, fmt.Sprintf("files=%d", files), "mut=" + mutation}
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

func agentUCERejectionFeedback(err error) string {
	if err == nil {
		return agentUCECompactFeedback("", "FAIL", 0, "", "")
	}
	var ue *uce.UCError
	if ok := asUCError(err, &ue); ok {
		op := ue.Op
		if len(op) > 16 {
			op = op[:16]
		}
		feedback:=agentUCECompactFeedback("", "FAIL", 0, op, "") + " code=" + string(ue.Code)
		if ue.Code==uce.CodeRefExpired||ue.Code==uce.CodeScope{
			feedback+=" next=targeted_native_COLLECT (required path/lines); use newly delivered F/H/Q, not stale or unseen ranges"
		}
		return feedback
	}
	return agentRejectedPatchFeedback("UCE_INVALID", "UCE proposal rejected before queueing; no file was changed. "+scrubAIContext(err.Error(), 180)+" Use a verified short reference or a fresh targeted COLLECT.", true)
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
