package uce

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const (
	ProposalPending = "PENDING"
	ProposalFinal   = "FINAL"
	OutcomeNative   = "native_final"
	OutcomeRetired  = "retired"
	OutcomeResolved = "resolved"
)

// StoredProposal is an immutable accepted proposal plus its binding digests.
// Lifecycle fields are a projection of authoritative native evidence; they are
// never inferred from a model claim. Revision never mutates stored bytes.
type StoredProposal struct {
	ID                     string   `json:"id"`
	Proposal               Proposal `json:"proposal"`
	Canonical              string   `json:"canonical"`
	Digest                 string   `json:"digest"`
	PackageDigest          string   `json:"package_digest,omitempty"`
	Predecessor            string   `json:"predecessor,omitempty"`
	InvocationID           string   `json:"invocation_id,omitempty"`
	ArgumentsSHA256        string   `json:"arguments_sha256,omitempty"`
	NormalizedArgumentsSHA string   `json:"normalized_arguments_sha256,omitempty"`
	NativeRunID            string   `json:"native_run_id,omitempty"`
	Status                 string   `json:"status,omitempty"`
	Terminal               bool     `json:"terminal"`
	MutationState          string   `json:"mutation_state,omitempty"`
	EvidenceVerified       bool     `json:"evidence_verified,omitempty"`
	Registers map[string]SavedRegister `json:"registers,omitempty"`
}

// ProposalOutcome is the authoritative lifecycle projection used before a
// revision is allowed. It is never inferred from a model claim or tool status
// alone.
type ProposalOutcome struct {
	Status           string
	NativeStatus     string
	MutationState    string
	Predecessor      string
	PackageDigest    string
	InvocationID     string
	ArgumentsSHA256  string
	NativeRunID      string
	EvidenceVerified bool
}

func StoreProposal(p *Proposal, packageDigest, predecessor string) (*StoredProposal, error) {
	if p == nil {
		return nil, errors.New("missing proposal")
	}
	canonical, err := Serialize(p)
	if err != nil {
		return nil, err
	}
	digest, err := Digest(p)
	if err != nil {
		return nil, err
	}
	return &StoredProposal{
		ID: "P" + digest[:12], Proposal: *p, Canonical: canonical, Digest: digest,
		PackageDigest: packageDigest, Predecessor: predecessor, Status: ProposalPending,
	}, nil
}

// StoreBoundProposal binds the immutable proposal to the exact provider call,
// argument bytes and compiled native package. The P-ID is derived from all of
// them so a repeated compact program in another invocation cannot overwrite
// an earlier proposal.
func StoreBoundProposal(p *Proposal, packageDigest, predecessor, invocationID, argumentsSHA256, normalizedSHA256 string) (*StoredProposal, error) {
	stored, err := StoreProposal(p, packageDigest, predecessor)
	if err != nil {
		return nil, err
	}
	if invocationID == "" || argumentsSHA256 == "" {
		return nil, errors.New("UCE proposal requires invocation and argument binding")
	}
	identity := stored.Digest + "|" + invocationID + "|" + argumentsSHA256 + "|" + packageDigest
	stored.ID = "P" + DigestString(identity)[:12]
	stored.InvocationID = invocationID
	stored.ArgumentsSHA256 = argumentsSHA256
	stored.NormalizedArgumentsSHA = normalizedSHA256
	return stored, nil
}

func (p *StoredProposal) ValidateIdentity() error {
	if p == nil || p.InvocationID == "" || len(p.ArgumentsSHA256) != 64 {
		return errors.New("UCE proposal requires immutable invocation and argument binding")
	}
	identity := p.Digest + "|" + p.InvocationID + "|" + p.ArgumentsSHA256 + "|" + p.PackageDigest
	if p.ID != "P"+DigestString(identity)[:12] {
		return errors.New("UCE proposal ID does not match its immutable bindings")
	}
	return nil
}

// SyncProposalOutcome projects an authoritative native result JSON onto the
// stored proposal. It rejects pending/unknown lifecycle states and never maps
// FAIL to "no mutation": mutation_state must be present in native evidence.
func SyncProposalOutcome(stored *StoredProposal, nativeResult string) (*StoredProposal, error) {
	if stored == nil {
		return nil, errors.New("missing stored proposal")
	}
	var result struct {
		Status           string `json:"status"`
		RunID            string `json:"run_id"`
		MutationState    string `json:"mutation_state"`
		FailureEvidence  string `json:"failure_evidence"`
		TestVerification string `json:"test_verification"`
		Disposition      string `json:"predecessor_disposition"`
	}
	if json.Unmarshal([]byte(nativeResult), &result) != nil {
		return nil, errors.New("native lifecycle evidence is not valid JSON")
	}
	status := strings.ToUpper(strings.TrimSpace(result.Status))
	switch status {
	case "PASS", "FAIL", "PARTIAL", "PREFLIGHT_FAIL":
	default:
		return nil, errors.New("native lifecycle has no final status")
	}
	if strings.TrimSpace(result.RunID) == "" {
		return nil, errors.New("native lifecycle has no run ID")
	}
	mutation := strings.ToUpper(strings.TrimSpace(result.MutationState))
	if mutation == "" {
		return nil, errors.New("native lifecycle has no source mutation evidence")
	}
	if status != "PASS" && strings.TrimSpace(result.FailureEvidence) == "" && strings.TrimSpace(result.TestVerification) == "" {
		return nil, errors.New("native lifecycle failure evidence is unavailable")
	}
	disposition := strings.ToLower(strings.TrimSpace(result.Disposition))
	if disposition == "" {
		disposition = OutcomeNative
	}
	if disposition != OutcomeNative && disposition != OutcomeRetired && disposition != OutcomeResolved {
		return nil, errors.New("predecessor disposition is unresolved")
	}
	next := *stored
	next.Status = status
	next.Terminal = true
	next.NativeRunID = result.RunID
	next.MutationState = mutation
	next.Predecessor = disposition
	next.EvidenceVerified = true
	return &next, nil
}

func (p *StoredProposal) Outcome() ProposalOutcome {
	if p == nil {
		return ProposalOutcome{}
	}
	return ProposalOutcome{
		Status: p.Status, NativeStatus: p.Status, MutationState: p.MutationState,
		Predecessor: p.Predecessor, PackageDigest: p.PackageDigest,
		InvocationID: p.InvocationID, ArgumentsSHA256: p.ArgumentsSHA256,
		NativeRunID: p.NativeRunID, EvidenceVerified: p.EvidenceVerified,
	}
}

// Revise is a pure structural transform used by fixtures and the benchmark.
// Server admission MUST use ReviseWithOutcome so lifecycle state is checked.
func Revise(stored *StoredProposal, revision *Proposal, parentID string) (*Proposal, error) {
	return reviseProgram(stored, revision, parentID)
}

// ReviseWithOutcome requires verified native lifecycle evidence. PENDING,
// UNKNOWN, PARTIAL and UNVERIFIED predecessors are never replayed blindly.
func ReviseWithOutcome(stored *StoredProposal, revision *Proposal, parentID string, outcome ProposalOutcome) (*Proposal, error) {
	if stored == nil {
		return nil, errors.New("proposal is unavailable")
	}
	if !outcome.EvidenceVerified {
		return nil, errors.New("revision requires verified native lifecycle evidence")
	}
	if parentID != "" && parentID != stored.ID {
		return nil, fmt.Errorf("revision parent mismatch: %s", parentID)
	}
	if outcome.InvocationID != "" && stored.InvocationID != "" && outcome.InvocationID != stored.InvocationID {
		return nil, errors.New("revision invocation mismatch")
	}
	if outcome.ArgumentsSHA256 != "" && stored.ArgumentsSHA256 != "" && outcome.ArgumentsSHA256 != stored.ArgumentsSHA256 {
		return nil, errors.New("revision arguments mismatch")
	}
	if outcome.PackageDigest != "" && stored.PackageDigest != "" && outcome.PackageDigest != stored.PackageDigest {
		return nil, errors.New("revision package mismatch")
	}
	if outcome.NativeRunID != "" && stored.NativeRunID != "" && outcome.NativeRunID != stored.NativeRunID {
		return nil, errors.New("revision native run mismatch")
	}
	status := strings.ToUpper(strings.TrimSpace(outcome.NativeStatus))
	if status == "" {
		status = strings.ToUpper(strings.TrimSpace(outcome.Status))
	}
	switch status {
	case "PASS", "FAIL", "PARTIAL", "PREFLIGHT_FAIL":
	default:
		return nil, errors.New("predecessor has no verified final native status")
	}
	mutation := strings.ToUpper(strings.TrimSpace(outcome.MutationState))
	switch mutation {
	case "UNCHANGED", "NO_PARTIAL_MODIFICATION_REPORTED", "COMPLETE":
	default:
		return nil, errors.New("predecessor mutation state is unavailable or unreconciled")
	}
	disposition := strings.ToLower(strings.TrimSpace(outcome.Predecessor))
	switch disposition {
	case OutcomeNative, OutcomeRetired, OutcomeResolved:
	default:
		return nil, errors.New("predecessor disposition is unresolved")
	}
	return reviseProgram(stored, revision, parentID)
}

func reviseProgram(stored *StoredProposal, revision *Proposal, parentID string) (*Proposal, error) {
	if stored == nil {
		return nil, errors.New("proposal is unavailable")
	}
	if parentID != "" && parentID != stored.ID {
		return nil, fmt.Errorf("revision parent mismatch: %s", parentID)
	}
	if revision == nil || revision.Revision == nil || revision.Revision.String() != stored.ID {
		return nil, errors.New("rev must name the stored proposal")
	}
	base := stored.Proposal
	drop := map[string]bool{}
	replacements := map[string][]Operation{}
	added := []Operation{}
	var collect func([]Operation)
	collect = func(ops []Operation) {
		for _, op := range ops {
			switch op.Kind {
			case OpDrop:
				if len(op.Strings) > 0 {
					drop[op.Strings[0]] = true
				}
			case OpSet:
				if len(op.Strings) > 0 {
					replacements[op.Strings[0]] = append([]Operation(nil), op.Ops...)
				}
			case OpAdd:
				added = append(added, op.Ops...)
			}
			collect(op.Ops)
		}
	}
	collect(revision.Ops)
	next := Proposal{Version: ContractVersion}
	var nextOps func([]Operation, string) []Operation
	nextOps = func(ops []Operation, prefix string) []Operation {
		out := []Operation{}
		for _, op := range ops {
			id := prefix + op.ID
			if drop[id] {
				continue
			}
			if replacement, ok := replacements[id]; ok {
				out = append(out, replacement...)
				continue
			}
			if len(op.Ops) > 0 {
				op.Ops = nextOps(op.Ops, id+".")
			}
			out = append(out, op)
		}
		return out
	}
	next.Ops = nextOps(base.Ops, "")
	next.Ops = append(next.Ops, added...)
	next.Command = revision.Command
	next.Revision = revision.Revision
	for i := range next.Ops {
		next.Ops[i].Line = base.Ops[min(i, len(base.Ops)-1)].Line
	}
	if err := Validate(&next); err != nil {
		return nil, err
	}
	return &next, nil
}

// RevisionFeedback is compact and does not include unchanged operations.
func RevisionFeedback(parent *StoredProposal, next *Proposal, dropped []string) string {
	digest, _ := Digest(next)
	return fmt.Sprintf("P=%s rev=%s changed=%d dropped=%d", parent.ID, digest[:12], len(next.Ops), len(dropped))
}
