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
	// Rebuild the program, not the staged register state. All cut/keep/paste
	// relationships are revalidated by the ordinary original-byte resolver.
	// The immutable parent is never changed, and its staged exports are not
	// implicitly imported into the child.
	base:=stored.Proposal
	if base.Command!=nil||revision.Command!=nil{return nil,errors.New("command-only proposals require a fresh command")}
	if len(base.Ops)==0||len(revision.Ops)==0{return nil,errors.New("empty revision")}
	ids:=map[string]bool{}
	for _,op:=range base.Ops{if op.ID==""||ids[op.ID]{return nil,errors.New("ambiguous parent operation ID")};ids[op.ID]=true}
	drop:=map[string]bool{}
	replacements:=map[string][]Operation{}
	after:=map[string][]Operation{}
	var appended []Operation
	// New op IDs must never collide with any parent ID, even when the
	// original operation was dropped. Retained operations keep their IDs.
	parentIDs:=map[string]bool{}
	for id:=range ids{parentIDs[id]=true}
	seq:=0
	allocate:=func(op Operation)Operation{
		for{seq++;id:=fmt.Sprintf("OPR%d",seq);if !ids[id]{ids[id]=true;op.ID=id;break}}
		return op
	}
	for _,edit:=range revision.Ops{
		id:=""
		if len(edit.Strings)==1{id=edit.Strings[0]}else if len(edit.Strings)>1{return nil,errors.New("invalid revision arguments")}
		if id!=""&&!parentIDs[id]{return nil,newError(CodeBadReference,edit.Line,edit.ID,"revision target is not a parent operation")}
		switch edit.Kind{
		case OpDrop,OpSet:
			if id==""||drop[id]||replacements[id]!=nil{return nil,newError(CodeConflict,edit.Line,edit.ID,"missing or repeated revision target")}
			if edit.Kind==OpDrop{drop[id]=true;continue}
			if len(edit.Ops)==0{return nil,newError(CodeSyntax,edit.Line,edit.ID,"empty set block")}
			for _,op:=range edit.Ops{replacements[id]=append(replacements[id],allocate(op))}
		case OpAdd:
			if len(edit.Ops)==0{return nil,newError(CodeSyntax,edit.Line,edit.ID,"empty add block")}
			for _,op:=range edit.Ops{
				op=allocate(op)
				if id==""{appended=append(appended,op)}else{after[id]=append(after[id],op)}
			}
		default:return nil,newError(CodeSyntax,edit.Line,edit.ID,"invalid revision operation")
		}
	}
	next:=Proposal{Version:ContractVersion,Original:revision.Original,Revision:revision.Revision,Check:base.Check}
	// A revision may add guards, never silently remove a parent's guard
	// or post-edit check. A changed check needs a fresh explicit proposal.
	if revision.Check!=nil{
		if base.Check!=nil&&(base.Check.Profile!=revision.Check.Profile||!sameStrings(base.Check.Argv,revision.Check.Argv)||digestMustJSON(base.Check.Refs)!=digestMustJSON(revision.Check.Refs)){
			return nil,newError(CodeConflict,revision.Check.Line,revision.Check.ID,"changing predecessor check requires a fresh proposal")
		}
		next.Check=revision.Check
	}
	guards:=map[string]bool{}
	for _,set:=range [][]string{base.Guards,revision.Guards}{
		for _,g:=range set{if !guards[g]{guards[g]=true;next.Guards=append(next.Guards,g)}}
	}
	if len(next.Guards)>MaxOperations{return nil,newError(CodeLimit,0,"rev","revision guard budget exceeded")}
	for _,op:=range base.Ops{
		if !drop[op.ID]{
			if replacement,ok:=replacements[op.ID];ok{next.Ops=append(next.Ops,replacement...)}else{next.Ops=append(next.Ops,op)}
		}
		next.Ops=append(next.Ops,after[op.ID]...)
	}
	next.Ops=append(next.Ops,appended...)
	if len(next.Ops)==0||len(next.Ops)>MaxOperations{return nil,newError(CodeLimit,0,"rev","empty or oversized revised program")}

	if err := Validate(&next); err != nil {
		return nil, err
	}
	if err:=validateRevisedRegisterSequence(next.Ops);err!=nil{return nil,err}
	// Detach slices and target pointers from both predecessor and revision.
	// Neither a later resolver nor a caller can modify the parent IR.
	raw,err:=json.Marshal(&next);if err!=nil{return nil,err}
	if len(raw)>8<<20{return nil,newError(CodeLimit,0,"rev","expanded revision exceeds artifact budget")}
	var detached Proposal
	if err=json.Unmarshal(raw,&detached);err!=nil{return nil,err}
	return &detached,nil
}

// RevisionFeedback is compact and does not include unchanged operations.
func RevisionFeedback(parent *StoredProposal, next *Proposal, dropped []string) string {
	digest, _ := Digest(next)
	return fmt.Sprintf("P=%s rev=%s changed=%d dropped=%d", parent.ID, digest[:12], len(next.Ops), len(dropped))
}
