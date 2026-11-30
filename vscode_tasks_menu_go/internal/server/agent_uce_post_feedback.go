package server

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

// Add a new snapshot reference only from the approved archive and verified
// native History, before the ordinary feedback intent is committed. No live
// source reader. Only historical unchanged lines can carry; unseen, shifted,
// duplicate, new or deleted lines must be collected again. A catalog is not
// delivery authority until its exact provider response has been observed.
func (s *Server) agentPrepareUCEPostState(owner, sessionID string, call agentchat.ToolCallRecord) string {
	original := call.Result
	if !agentUCEToolEnabled() || call.Status != "done" || call.FeedbackSent || call.FeedbackStatus != "" || call.RunID == "" || call.TextFallback {
		return original
	}
	identity, err := patchtool.ReadProjectIdentity(s.Workspace)
	if err != nil {
		return original
	}
	pkg, ok := s.readUCEPostPackage(call, identity)
	if !ok {
		return original
	}
	// Re-read the exact trusted History when protocol finalization did not yet
	// see it. A different run or an ambiguous receipt cannot promote coverage.
	var info struct {
		Status   string        `json:"status"`
		RunID    string        `json:"run_id"`
		Name     string        `json:"name"`
		RC       *int          `json:"rc"`
		Verified bool          `json:"uce_post_state_verified"`
		Proof    *ucePostState `json:"uce_post_state"`
	}
	candidate := call
	candidate.Status = "running"
	status, raw, runID, found := s.agentFinalResultFromHistory(candidate)
	if !found || status != "done" || runID != call.RunID || json.Unmarshal([]byte(raw), &info) != nil || !info.Verified || info.Proof == nil || info.RunID != call.RunID {
		return original
	}
	native := uceNativeResult{Format: "python-patch-tool-patch-result", Version: 1, PatchFile: info.Name, SHA256: call.PackageSHA256, Status: info.Status, Stage: "complete", RC: info.RC, PostState: info.Proof}
	proof, ok := verifyUCEPostState(native, call, pkg)
	if !ok {
		return original
	}
	reg, scope, err := s.agentUCERegistry(owner, sessionID)
	if err != nil {
		return original
	}
	ops := map[string]ucePostOp{}
	for _, op := range pkg.Ops.Ops {
		ops[op.File] = op
	}
	rows := append([]ucePostFile(nil), proof.Files...)
	sort.Slice(rows, func(i, j int) bool { return rows[i].Path < rows[j].Path })
	receipt := "post:" + call.RunID + ":" + call.PackageSHA256
	var catalog strings.Builder
	var refs []uce.Ref
	for _, row := range rows {
		if row.Action != "modify" || row.Before.Size == nil || strings.ContainsAny(row.Path, "\r\n") {
			continue
		}
		op := ops[row.Path]
		if op.Content == nil {
			continue
		}
		child := []byte(*op.Content)
		cov, e := reg.CarryHistoricalCoverage(scope, row.Path, row.Before.SHA256, *row.Before.Size, child)
		if e != nil || (!cov.Full && len(cov.Ranges) == 0) {
			continue
		}
		// The verified native post-state and exact parent coverage are the proof
		// producer. Historical delivery of the NEW reference is still pending.
		cov.ProofVersion = 1
		ref, e := reg.Register(scope, uce.RefFile, row.Path, child, cov, "native_post_state", receipt, false, row.Before.SHA256)
		if e != nil {
			continue
		}
		if len(refs) == 0 {
			catalog.WriteString("UCE post-state refs (historical carry only):\n")
		}
		refs = append(refs, ref)
		fmt.Fprintf(&catalog, "%s %s ", ref.String(), row.Path)
		if cov.Full {
			catalog.WriteString("full\n")
		} else {
			catalog.WriteString("seen=")
			for i, span := range cov.Ranges {
				if i > 0 {
					catalog.WriteByte(',')
				}
				fmt.Fprintf(&catalog, "%d:%d", span.Start, span.End)
			}
			catalog.WriteByte('\n')
		}
	}
	if len(refs) == 0 {
		return original
	}
	text := strings.TrimSpace(catalog.String())
	var result map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &result) != nil || result == nil {
		return original
	}
	result["uce_catalog"], _ = json.Marshal(text)
	result["uce_project_id"], _ = json.Marshal(identity.ID)
	result["uce_post_state_note"], _ = json.Marshal("Carried historical coverage only. New, changed or shifted lines require targeted native COLLECT. This does not certify active context or unchanged workspace outside declared targets.")
	final, e := json.Marshal(result)
	// The full exact native proof remains in History. Do not truncate the
	// catalog or turn an ordinary valid result into a delivery failure.
	if e != nil || len(final) > agentPatchFeedbackLimit {
		return original
	}
	if e = reg.BindNativeObservation(scope, receipt, refs, uce.ObservationBinding{ObservationSHA256: uce.DigestString(string(final)), CatalogSHA256: uce.DigestString(text)}); e != nil {
		return original
	}
	return string(final)
}
