package server

import (
	"encoding/json"
	"fmt"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/patchtool"

	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

// agentSyncUCEProposalLifecycle projects a verified native result onto a P
// record. Pending/unknown evidence fails closed and leaves the record intact.
func (s *Server) agentSyncUCEProposalLifecycle(owner, sessionID, ref string, nativeResult string) error {
	parsed, ok := uce.ParseRef(ref)
	if !ok || parsed.Kind != uce.RefProposal {
		return fmt.Errorf("invalid UCE proposal reference")
	}
	reg, scope, err := s.agentUCERegistry(owner, sessionID)
	if err != nil {
		return err
	}
	done, err := reg.Begin()
	if err != nil {
		return err
	}
	defer done()
	stored, err := reg.LoadProposal(scope, parsed)
	if err != nil {
		return err
	}
	updated, err := uce.SyncProposalOutcome(stored, agentUCENativeResult(nativeResult))
	if err != nil {
		return err
	}
	return reg.ReplaceProposalLocked(scope, parsed, stored, updated)
}

func (s *Server) agentExpandUCEProposal(owner, sessionID string, proposal *uce.Proposal) (*uce.Proposal, error) {
	if proposal == nil || proposal.Revision == nil {
		return proposal, nil
	}
	reg, scope, err := s.agentUCERegistry(owner, sessionID)
	if err != nil {
		return nil, err
	}
	stored, err := reg.LoadProposal(scope, *proposal.Revision)
	if err != nil {
		return nil, err
	}
	next, err := uce.ReviseWithOutcome(stored, proposal, stored.ID, stored.Outcome())
	if err != nil {
		return nil, err
	}
	return next, nil
}

func (s *Server) agentPersistUCEProposal(owner, sessionID string, proposal *uce.Proposal, packageDigest string) (string, error) {
	return s.agentPersistBoundUCEProposal(owner, sessionID, proposal, packageDigest, "", "", "")
}

// agentPersistBoundUCEProposal stores a new immutable P handle only when the
// exact provider call, raw argument bytes and compiled package are bound.
func (s *Server) agentPersistBoundUCEProposal(owner, sessionID string, proposal *uce.Proposal, packageDigest, invocationID, rawArgsSHA, normalizedArgsSHA string) (string, error) {
	if proposal == nil {
		return "", fmt.Errorf("missing proposal")
	}
	stored, err := uce.StoreProposal(proposal, packageDigest, "")
	if err != nil {
		return "", err
	}
	if invocationID != "" {
		bound, bindErr := uce.StoreBoundProposal(proposal, packageDigest, "", invocationID, rawArgsSHA, normalizedArgsSHA)
		if bindErr != nil {
			return "", bindErr
		}
		stored = bound
	}
	reg, scope, err := s.agentUCERegistry(owner, sessionID)
	if err != nil {
		return "", err
	}
	if _, err = reg.RegisterProposal(scope, stored, true); err != nil {
		return "", err
	}
	// Registry protects the full dependency closure through the P pin.
	// Independent F/Q/H pins would leak after terminal receipt.
	return stored.ID, nil
}

// Best-effort registry maintenance after a durable acknowledgement. Failure
// here must not turn a completed provider response into a retry or re-open
// the native execution. Only a native proof bound to the exact archive is
// eligible; generic PASS, unknown result or a model statement is not.
func (s *Server) agentReleaseAcknowledgedUCE(owner, sessionID string, call agentchat.ToolCallRecord) {
	if !agentUCEToolEnabled() || call.Status != "done" || !call.FeedbackSent || call.FeedbackStatus != "acknowledged" || call.RunID == "" {
		return
	}
	var result struct {
		Status   string        `json:"status"`
		RunID    string        `json:"run_id"`
		Name     string        `json:"name"`
		RC       *int          `json:"rc"`
		Verified bool          `json:"uce_post_state_verified"`
		Proof    *ucePostState `json:"uce_post_state"`
	}
	if json.Unmarshal([]byte(call.Result), &result) != nil || result.Status != "PASS" || result.RunID != call.RunID || result.RC == nil || *result.RC != 0 || !result.Verified || result.Proof == nil {
		return
	}
	identity, err := patchtool.ReadProjectIdentity(s.Workspace)
	if err != nil {
		return
	}
	pkg, ok := s.readUCEPostPackage(call, identity)
	if !ok {
		return
	}
	// The committed result already passed native History verification. Recheck
	// every declared target against the package before releasing retention.
	proof := uceNativeResult{Format: "python-patch-tool-patch-result", Version: 1, PatchFile: result.Name, SHA256: call.PackageSHA256, Status: result.Status, Stage: "complete", RC: result.RC, PostState: result.Proof}
	if _, ok = verifyUCEPostState(proof, call, pkg); !ok {
		return
	}
	reg, scope, err := s.agentUCERegistry(owner, sessionID)
	if err != nil {
		return
	}
	_ = reg.ReleaseSuccessfulProposal(scope, call.PackageSHA256, call.RunID, agentchat.ProviderPayloadDigest([]byte(call.Result)))
}

// Bounded repair from an already committed ledger, including recently
// archived receipts. No provider/native replay or status mutation. Reuse
// the exact project/worktree scope of this execution server; never guess
// a foreign run's workspace. Older archives remain available for review.
func (s *Server) agentRecoverUCEPins(store *agentchat.Store, x agentchat.Session) {
	if !agentUCEToolEnabled() || store == nil {
		return
	}
	reg, scope, err := s.agentUCERegistry(x.Owner, x.ID)
	if err != nil || scope.ProjectID != x.ProjectID {
		return
	}
	pending, err := reg.PendingProposalPackages(scope)
	if err != nil || len(pending) == 0 {
		return
	}
	checked := 0
	visit := func(call agentchat.ToolCallRecord) {
		if checked >= 16 || !pending[call.PackageSHA256] || call.Status != "done" || !call.FeedbackSent || call.FeedbackStatus != "acknowledged" {
			return
		}
		checked++
		s.agentReleaseAcknowledgedUCE(x.Owner, x.ID, call)
	}
	for i := len(x.ToolCalls) - 1; i >= 0 && checked < 16; i-- {
		visit(x.ToolCalls[i])
	}
	for part, n := x.PatchArchiveParts, 0; part > 0 && n < 4 && checked < 16; part, n = part-1, n+1 {
		entries, e := store.ArchivedPatchHistory(x.ID, x.Owner, part)
		if e != nil {
			break
		}
		for i := len(entries) - 1; i >= 0 && checked < 16; i-- {
			visit(entries[i].Call)
		}
	}
}

func (s *Server) agentUCEProposalRefForPackage(owner, sessionID, packageDigest string) (string, bool) {
	if packageDigest == "" {
		return "", false
	}
	reg, scope, err := s.agentUCERegistry(owner, sessionID)
	if err != nil {
		return "", false
	}
	for _, entry := range reg.Catalog(scope, 256) {
		if entry.Kind == "proposal" && entry.PackageDigest == packageDigest {
			return entry.Ref.String(), true
		}
	}
	return "", false
}

func (s *Server) agentSyncUCELifecycleFromPatchRecord(owner, sessionID string, call agentchat.ToolCallRecord) {
	if !agentUCEToolEnabled() || call.PackageSHA256 == "" {
		return
	}
	if call.Status != "done" && call.Status != "error" {
		return
	}
	ref, ok := s.agentUCEProposalRefForPackage(owner, sessionID, call.PackageSHA256)
	if !ok {
		return
	}
	_ = s.agentSyncUCEProposalLifecycle(owner, sessionID, ref, call.Result)
}

func agentHistoryCallIsUCE(history []agentchat.HistoryItem, callID string) bool {
	for _, item := range history {
		if item.Type == "function_call" && item.CallID == callID && item.Name == uce.ToolName {
			return true
		}
	}
	return false
}

func (s *Server) agentUCEProviderFeedback(owner, sessionID string, call agentchat.ToolCallRecord, history []agentchat.HistoryItem) string {
	if call.Name != uce.ToolName && !agentHistoryCallIsUCE(history, call.CallID) {
		return ""
	}
	proposalID := ""
	if ref, ok := s.agentUCEProposalRefForPackage(owner, sessionID, call.PackageSHA256); ok {
		proposalID = ref
	}
	return agentUCECompactFeedbackFromNative(proposalID, call.Result)
}
