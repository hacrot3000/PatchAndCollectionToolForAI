package uce

import (
	"encoding/json"
	"errors"
	"fmt"
)

// StoredProposal is an immutable accepted proposal plus its binding digests.
// Revision never mutates the stored bytes.
type StoredProposal struct {
	ID            string   `json:"id"`
	Proposal      Proposal `json:"proposal"`
	Canonical     string   `json:"canonical"`
	Digest        string   `json:"digest"`
	PackageDigest string   `json:"package_digest,omitempty"`
	Predecessor   string   `json:"predecessor,omitempty"`
	Terminal      bool     `json:"terminal"`
	MutationState string   `json:"mutation_state,omitempty"`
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
	return &StoredProposal{ID: "P" + digest[:12], Proposal: *p, Canonical: canonical, Digest: digest, PackageDigest: packageDigest, Predecessor: predecessor}, nil
}

// Revise applies rev/drop/set/add framing to an immutable predecessor.
// A successor is always revalidated as a whole; no partial replay is emitted.
func Revise(stored *StoredProposal, revision *Proposal, parentID string) (*Proposal, error) {
	if stored == nil || stored.Terminal {
		return nil, errors.New("proposal is terminal or unavailable")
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
	b, err := json.Marshal(&next)
	if err != nil {
		return nil, err
	}
	_ = b
	return &next, nil
}

// RevisionFeedback is compact and does not include unchanged operations.
func RevisionFeedback(parent *StoredProposal, next *Proposal, dropped []string) string {
	digest, _ := Digest(next)
	return fmt.Sprintf("P=%s rev=%s changed=%d dropped=%d", parent.ID, digest[:12], len(next.Ops), len(dropped))
}
