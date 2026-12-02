package server

import (
	"encoding/json"
	"fmt"

	"bletonfc/vscode_tasks_menu/internal/agentchat"

	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

// agentSyncUCEProposalLifecycle projects a verified native result onto a P
// record. Pending/unknown evidence fails closed and leaves the record intact.
func (s *Server) agentSyncUCEProposalLifecycle(owner, sessionID, ref string, call agentchat.ToolCallRecord) error {
	parsed, ok := uce.ParseRef(ref)
	if !ok || parsed.Kind != uce.RefProposal {
		return fmt.Errorf("invalid UCE proposal reference")
	}
	reg, scope, err := s.agentUCERegistry(owner, sessionID)
	if err != nil {
		return err
	}
	// Load releases its own transaction before the conditional replacement.
	stored, err := reg.LoadProposal(scope, parsed)
	if err != nil {
		return err
	}
	updated, err := agentBoundUCELifecycleOutcome(stored, call)
	if err != nil {
		return err
	}
	done, err := reg.Begin()
	if err != nil {
		return err
	}
	defer done()
	return reg.ReplaceProposalLocked(scope, parsed, stored, updated)
}

// The terminal projection is a cache, not native authorization. Bind the
// exact reconciled call before updating it; an unrelated result with the
// same package digest must not poison the predecessor cache.
func agentBoundUCELifecycleOutcome(stored *uce.StoredProposal, call agentchat.ToolCallRecord) (*uce.StoredProposal, error) {
	if stored == nil || stored.ValidateIdentity() != nil || call.TextFallback ||
		call.CallID == "" || call.CallID != stored.InvocationID ||
		!ucePostDigest(call.PackageSHA256) || call.PackageSHA256 != stored.PackageDigest ||
		!ucePostDigest(call.ArgumentsSHA256) || (call.ArgumentsSHA256 != stored.ArgumentsSHA256 && call.ArgumentsSHA256 != stored.NormalizedArgumentsSHA) ||
		call.RunID == "" || (stored.NativeRunID != "" && stored.NativeRunID != call.RunID) ||
		(call.Status != "done" && call.Status != "error") {
		return nil, fmt.Errorf("UCE lifecycle invocation/package/run binding mismatch")
	}
	updated, err := uce.SyncProposalOutcome(stored, agentUCENativeResult(call.Result))
	if err != nil { return nil, err }
	if updated.NativeRunID != call.RunID || (updated.Status == "PASS") != (call.Status == "done") {
		return nil, fmt.Errorf("UCE lifecycle native status/run mismatch")
	}
	// A terminal cache may acquire stronger retirement evidence, but never
	// silently contradict a previously verified outcome or known mutation.
	if stored.Terminal && stored.EvidenceVerified && (stored.Status != updated.Status ||
		(stored.MutationState != "" && stored.MutationState != "UNKNOWN" && stored.MutationState != updated.MutationState)) {
		return nil, fmt.Errorf("UCE lifecycle terminal outcome conflict")
	}
	return updated, nil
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
	verified,receiptSHA,err:=s.agentVerifiedUCEPredecessor(owner,sessionID,scope.ProjectID,stored)
	if err!=nil{return nil,err}
	// Recheck the exact P after external History I/O; a concurrent lifecycle
	// replacement cannot be silently admitted. The approval lease repeats
	// this validation before any queue marker.
	fresh,err:=reg.LoadProposal(scope,*proposal.Revision)
	if err!=nil{return nil,err}
	parentBytes,marshalErr:=json.Marshal(stored)
	freshBytes,freshErr:=json.Marshal(fresh)
	if marshalErr!=nil||freshErr!=nil||string(parentBytes)!=string(freshBytes){return nil,ucePredecessorDenied(stored)}
	next, err := uce.ReviseWithOutcome(verified, proposal, verified.ID, verified.Outcome())
	if err != nil {
		return nil, err
	}
	// Advisory only: a mixed old/new version cannot be compiled by the
	// existing original-coordinate resolver. Preserve explicit revision
	// semantics and require a fresh proposal rather than rewriting it.
	// First compute the pure candidate; only then spend I/O on independent
	// History evidence. The registry binds the exact parent artifact seen
	// by this revision expansion, not a concurrent replacement.
	if marshalErr == nil {
		parentSHA := agentchat.ProviderPayloadDigest(parentBytes)
		if candidate, candidateErr := reg.ScopedStaleRevisionCandidate(scope, *proposal.Revision, next, parentSHA); candidateErr == nil && candidate != nil {
			if receiptSHA!="" {
				// Recheck the parent and F artifacts after external History I/O.
				// No approval or future authority is derived from this receipt.
				if fresh, e := reg.ScopedStaleRevisionCandidate(scope, *proposal.Revision, next, parentSHA); e == nil && fresh != nil {
					fresh.ParentID = stored.ID
					fresh.ParentSHA256 = parentSHA
					fresh.RevisionSHA256, _ = uce.Digest(proposal)
					fresh.NativeReceiptSHA256 = receiptSHA
					return nil, &uce.UCError{Code: uce.CodeStaleCandidate, Msg: "mixed snapshot versions; explicit revision required", StaleMapping: fresh}
				}
			}
		}
	}
	return next, nil
}

// agentPersistBoundUCEProposal stores a new immutable P handle only when the
// exact provider call, raw argument bytes and compiled package are bound.
func (s *Server) agentPersistBoundUCEProposal(owner, sessionID string, proposal *uce.Proposal, packageDigest, invocationID, rawArgsSHA, normalizedArgsSHA string, resolution ...*uce.Resolution) (string, *agentOwnUCEArtifact, error) {
	if proposal == nil {
		return "", nil, fmt.Errorf("missing proposal")
	}
	stored, err := uce.StoreBoundProposal(proposal, packageDigest, "", invocationID, rawArgsSHA, normalizedArgsSHA)
	if err != nil{return "", nil,err}
	if len(resolution) > 1 {
		return "", nil, fmt.Errorf("ambiguous UCE register staging")
	}
	if len(resolution) == 1 && resolution[0] != nil {
		stored.Registers = resolution[0].RegisterExports
	}
	reg, scope, err := s.agentUCERegistry(owner, sessionID)
	if err != nil {
		return "", nil, err
	}
	data,err:=json.Marshal(stored)
	if err!=nil{return "",nil,err}
	own:=agentNewOwnUCEArtifact(s.Workspace,s.agentOwnerWorkspace(),data)
	if _, err = reg.RegisterProposal(scope, stored, true); err != nil {
		return "", nil, err
	}
	// Registry protects the full dependency closure through the P pin.
	// Independent F/Q/H pins would leak after terminal receipt.
	if own!=nil&&!own.verified(s.Workspace){own=nil}
	return stored.ID, own, nil
}

// Best-effort registry maintenance after a durable acknowledgement. Failure
// here must not turn a completed provider response into a retry or re-open
// the native execution. Only a native proof bound to the exact archive is
// eligible; generic PASS, unknown result or a model statement is not.
func (s *Server) agentReleaseAcknowledgedUCE(owner, sessionID string, call agentchat.ToolCallRecord) {
	if !agentUCEToolEnabled() || call.Status != "done" || !call.FeedbackSent || call.FeedbackStatus != "acknowledged" || call.RunID == "" {
		return
	}
	// Authoritative proof is independently selected from local native
	// History. Never depend on the compact provider-facing representation.
	_, proof, ok := s.agentReadUCEPostState(call)
	if !ok {return}
	proofBytes,err:=json.Marshal(proof)
	if err!=nil{return}
	nativeProofSHA:=agentchat.ProviderPayloadDigest(proofBytes)

	reg, scope, err := s.agentUCERegistry(owner, sessionID)
	if err != nil {
		return
	}
	_ = reg.ReleaseSuccessfulProposal(scope, call.PackageSHA256, call.RunID, agentchat.ProviderPayloadDigest([]byte(call.Result)), uce.ProposalInvocationBinding{InvocationID: call.CallID, ArgumentsSHA256: call.ArgumentsSHA256, NativeProofSHA256:nativeProofSHA})
}

// Bounded repair from an already committed ledger, including recently
// archived receipts. No provider/native replay or status mutation. Reuse
// the exact project/worktree scope of this execution server; never guess
// a foreign run's workspace. Older archives remain available for review.
func (s *Server) agentRecoverUCEPins(store *agentchat.Store, x agentchat.Session) {
	if !agentUCEToolEnabled() || store == nil {
		return
	}
	// Recover missing registry delivery metadata from the exact current
	// committed Legacy attempt before any terminal pin maintenance.
	s.agentRecoverUCECommittedDelivery(store,x)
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
	ref, e := reg.ProposalForPackage(scope, packageDigest)
	if e != nil {
		return "", false
	}
	return ref.String(), true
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
	_ = s.agentSyncUCEProposalLifecycle(owner, sessionID, ref, call)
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
	if agentUCPCompactCollectEnabled() {
		final:=s.agentBindCompactUCEPostState(owner,sessionID,call,agentCompactUCEProviderFeedback(call.Result))
		if final!=call.Result{s.agentRecordUCEProjectionSize(owner,sessionID,call.CallID,"compact_feedback",call.Result,final)}
		return final
	}
	proposalID := ""
	if ref, ok := s.agentUCEProposalRefForPackage(owner, sessionID, call.PackageSHA256); ok {
		proposalID = ref
	}
	// Preserve the native receipt JSON, especially its pre-bound catalog.
	// A compact projection is not the authoritative ledger or wire proof.
	var fields map[string]json.RawMessage
	if json.Unmarshal([]byte(call.Result), &fields) != nil || fields == nil {
		return call.Result
	}
	if len(fields["uce_catalog"]) > 0 || len(fields["uce_delta"]) > 0 {
		return call.Result
	}
	if proposalID != "" {
		fields["uce_proposal"], _ = json.Marshal(proposalID)
	}
	fields["uce_summary"], _ = json.Marshal(agentUCECompactFeedbackFromNative(proposalID, call.Result))
	if raw, e := json.Marshal(fields); e == nil && len(raw) <= agentPatchFeedbackLimit {
		return string(raw)
	}
	return call.Result
}
