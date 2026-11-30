package server

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

// UCE is admitted through the same /api/patch/paste queue and native runtime
// as legacy/manual packages. This adapter never reads or writes source files
// directly; it only resolves registered immutable references and builds a
// data-only OPS package.
type agentUCEResult struct {
	Proposal   *uce.Proposal
	Resolution *uce.Resolution
	Package    *uce.NativePackage
	Receipt    patchUploadResult
	CallID     string
	RunID      string
	Owner      string
	SessionID  string
}

func (s *Server) agentUCERegistry(owner, sessionID string) (*uce.Registry, uce.RegistryScope, error) {
	reg, err := uce.NewRegistry(s.agentOwnerWorkspace(), 24*time.Hour, 1024)
	return reg, s.agentUCERegistryLookupScope(owner, sessionID), err
}

// Shared context, provider hot-switch and Legacy/Unified runs must reuse the
// same verified snapshot. RunID/ProviderID are provenance, not permission
// boundaries for an already owner/session/workspace-bound F handle.
func (s *Server) agentUCERegistryLookupScope(owner, sessionID string) uce.RegistryScope {
	return uce.RegistryScope{Owner: owner, SessionID: sessionID, Workspace: s.Workspace, Contract: uce.ContractVersion}
}

func (s *Server) agentResolveUCEProposal(owner, sessionID string, proposal *uce.Proposal) (*uce.Resolution, error) {
	if proposal == nil {
		return nil, errors.New("missing UCE proposal")
	}
	reg, _, err := s.agentUCERegistry(owner, sessionID)
	if err != nil {
		return nil, err
	}
	lookupScope := s.agentUCERegistryLookupScope(owner, sessionID)
	resolver := &uce.Resolver{Files: map[uce.Ref]*uce.Snapshot{}, Searches: map[uce.Ref]*uce.SearchResult{}, Handles: map[uce.Ref]uce.Target{}}
	for _, ref := range proposalRefs(proposal) {
		entry, data, err := reg.Lookup(lookupScope, ref)
		if err != nil {
			return nil, err
		}
		switch ref.Kind {
		case uce.RefFile:
			resolver.Files[ref] = &uce.Snapshot{
				Ref: ref, Path: entry.Path, Bytes: data, SHA256: entry.FullSHA256,
				Coverage: entry.Coverage, EOL: "\n", Trailing: strings.HasSuffix(string(data), "\n"),
			}
		case uce.RefSearch:
			resolver.Searches[ref] = &uce.SearchResult{
				Ref: ref, Files: entry.Matches, Complete: entry.Complete,
				Literal: entry.SearchLiteral, Pattern: entry.SearchPattern, Regex: entry.SearchRegex,
			}
		case uce.RefHandle:
			targetRef, ok := parseUCERef(entry.ProfileID)
			if !ok || targetRef.Kind != uce.RefFile {
				return nil, fmt.Errorf("invalid H target for %s", ref.String())
			}
			resolver.Handles[ref] = uce.Target{Ref: targetRef, Span: spanFromFirst(entry.Matches)}
		}
	}
	return resolver.Resolve(proposal)
}

func spanFromFirst(matches map[string][]uce.Span) uce.Span {
	for _, spans := range matches {
		if len(spans) > 0 {
			return spans[0]
		}
	}
	return uce.Span{}
}

func proposalRefs(p *uce.Proposal) []uce.Ref {
	seen := map[uce.Ref]bool{}
	var refs []uce.Ref
	add := func(ref uce.Ref) {
		if ref.ID != "" && !seen[ref] {
			seen[ref] = true
			refs = append(refs, ref)
		}
	}
	if p.Revision != nil {
		add(*p.Revision)
	}
	var walk func([]uce.Operation)
	walk = func(ops []uce.Operation) {
		for _, op := range ops {
			for _, ref := range op.Refs {
				add(ref)
			}
			walk(op.Ops)
		}
	}
	walk(p.Ops)
	if p.Command != nil {
		for _, ref := range p.Command.Refs {
			add(ref)
		}
	}
	return refs
}

// agentQueueUCE pushes the compiler's data-only package through the existing
// native Paste handler, preserving queue identity, leases, audit and receipts.
func (s *Server) agentQueueUCE(owner, sessionID, callID, name string, proposal *uce.Proposal, res *uce.Resolution, identity patchtool.ProjectIdentity) (agentUCEResult, error) {
	if !agentUCEAllowed(owner) {
		return agentUCEResult{}, errors.New("UCE is not enabled for this owner")
	}
	digest, err := uce.Digest(proposal)
	if err != nil {
		return agentUCEResult{}, err
	}
	patchID := "uce-" + shortUCE(digest)
	pkg, err := uce.Compile(uce.CompileOptions{
		Identity: identity, PatchID: patchID, ProposalID: digest, CallID: callID, Resolved: res,
	})
	if err != nil {
		return agentUCEResult{}, err
	}
	if err = uce.ValidateNativePackageCompatibility(pkg, identity); err != nil {
		return agentUCEResult{}, err
	}
	// The native paste handler receives the exact compiled ZIP bytes as text;
	// patchPastePackageUCE validates hex framing and hashes before queueing.
	request, err := json.Marshal(patchPasteRequest{Kind: "patch-uce", Name: name, Text: ucePackageEnvelope(pkg.Bytes)})
	if err != nil {
		return agentUCEResult{}, err
	}
	req, err := http.NewRequest(http.MethodPost, "/api/patch/paste", bytes.NewReader(request))
	if err != nil {
		return agentUCEResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.patchPaste(rec, req)
	if rec.Code != http.StatusCreated {
		return agentUCEResult{}, fmt.Errorf("native Patch queue refused UCE package: HTTP %d (%s)", rec.Code, strings.TrimSpace(rec.Body.String()))
	}
	var result patchUploadResult
	if err = json.Unmarshal(rec.Body.Bytes(), &result); err != nil || result.QueuePath == "" || len(result.SHA256) != 64 {
		return agentUCEResult{}, errors.New("native Patch queue returned incomplete UCE receipt")
	}
	return agentUCEResult{Proposal: proposal, Resolution: res, Package: pkg, Receipt: result, CallID: callID, Owner: owner, SessionID: sessionID}, nil
}

func ucePackageEnvelope(data []byte) string {
	return "UCE1:" + hex.EncodeToString(data)
}

func parseUCERef(raw string) (uce.Ref, bool) {
	if len(raw) < 2 || (raw[0] != 'F' && raw[0] != 'H' && raw[0] != 'Q' && raw[0] != 'P' && raw[0] != 'X' && raw[0] != 'O') {
		return uce.Ref{}, false
	}
	for _, c := range raw[1:] {
		if c < '0' || c > '9' {
			return uce.Ref{}, false
		}
	}
	return uce.Ref{Kind: uce.RefKind(raw[0]), ID: raw[1:]}, true
}

func shortUCE(s string) string {
	if len(s) < 16 {
		return "short"
	}
	return s[:16]
}

// agentUCEAllowed reads the owner-controlled migration switch. Safe default
// before technical acceptance is legacy/manual; UCE is enabled explicitly or
// by the final accepted default configuration.
func agentUCEAllowed(owner string) bool {
	if owner == "local" || owner == "" {
		return true
	}
	return false
}
