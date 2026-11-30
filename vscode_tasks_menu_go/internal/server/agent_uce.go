package server

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
	"bletonfc/vscode_tasks_menu/internal/agentchat/ucm"
	"bletonfc/vscode_tasks_menu/internal/agentchat/ucp"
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

// agentValidateUCEAdmission compiles the exact native OPS package before any
// approval side effect. The returned hash is the only package this approval
// may queue; command-only profiles use the equivalent native manifest path.
func (s *Server) agentValidateUCEAdmission(owner, sessionID, callID string, proposal *uce.Proposal, identity patchtool.ProjectIdentity) (string, error) {
	if proposal == nil {
		return "", errors.New("missing UCE proposal")
	}
	if uceCommandOnly(proposal) {
		cr, _, err := s.agentUCECommandRegistry(owner, sessionID)
		if err != nil {
			return "", err
		}
		argv, timeout, err := uce.ExpandCommand(cr, proposal)
		if err != nil {
			return "", err
		}
		digest, err := uce.Digest(proposal)
		if err != nil {
			return "", err
		}
		manifest, err := uce.CommandManifestJSON(identity.Key, identity.ID, "uce-cmd-"+shortUCE(digest), argv, timeout, "UCE compact command profile submitted for native command-only execution.")
		if err != nil {
			return "", err
		}
		if err = s.validateAgentNimGatewayProposal(agentPatchArguments{PatchManifest: manifest}, identity.ID); err != nil {
			return "", err
		}
		return uce.DigestString(manifest), nil
	}
	res, err := s.agentResolveUCEProposal(owner, sessionID, proposal)
	if err != nil {
		return "", err
	}
	digest, err := uce.Digest(proposal)
	if err != nil {
		return "", err
	}
	checkSpec, err := s.agentResolveUCECheck(owner, sessionID, proposal, identity)
	if err != nil {
		return "", err
	}
	pkg, err := uce.Compile(uce.CompileOptions{Identity: identity, PatchID: "uce-" + shortUCE(digest), ProposalID: digest, CallID: callID, Resolved: res, CheckCommand: checkSpec})
	if err != nil {
		return "", err
	}
	if err = uce.ValidateNativePackageCompatibility(pkg, identity); err != nil {
		return "", err
	}
	return pkg.SHA256, nil
}

// agentVerifyUCENativePackage repeats the same compiler binding after the
// workspace lease is held. A changed reference or proposal fails closed.
func (s *Server) agentVerifyUCENativePackage(owner, sessionID, callID string, proposal *uce.Proposal, approvedSHA string, identity patchtool.ProjectIdentity) error {
	current, err := s.agentValidateUCEAdmission(owner, sessionID, callID, proposal, identity)
	if err != nil {
		return err
	}
	if current != approvedSHA {
		return errors.New("compiled UCE package changed after approval")
	}
	return nil
}

var sharedUCERegistries sync.Map // canonical workspace root -> *uce.Registry
var sharedUCERegistryInit sync.Mutex

func (s *Server) agentUCERegistry(owner, sessionID string) (*uce.Registry, uce.RegistryScope, error) {
	root := s.agentOwnerWorkspace()
	scope, err := s.agentUCERegistryLookupScope(owner, sessionID)
	if err != nil {
		return nil, uce.RegistryScope{}, err
	}
	if cached, ok := sharedUCERegistries.Load(root); ok {
		return cached.(*uce.Registry), scope, nil
	}
	sharedUCERegistryInit.Lock()
	defer sharedUCERegistryInit.Unlock()
	if cached, ok := sharedUCERegistries.Load(root); ok {
		return cached.(*uce.Registry), scope, nil
	}
	reg, err := uce.NewRegistry(root, 24*time.Hour, 1024)
	if err == nil {
		sharedUCERegistries.Store(root, reg)
	}
	return reg, scope, err
}

// Shared context, provider hot-switch and Legacy/Unified runs must reuse the
// same verified snapshot. RunID/ProviderID are provenance, not permission
// boundaries for an already owner/session/workspace-bound F handle.
func (s *Server) agentUCERegistryLookupScope(owner, sessionID string) (uce.RegistryScope, error) {
	identity, err := patchtool.ReadProjectIdentity(s.Workspace)
	if err != nil {
		return uce.RegistryScope{}, err
	}
	abs, err := filepath.Abs(s.Workspace)
	if err != nil {
		return uce.RegistryScope{}, err
	}
	root, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return uce.RegistryScope{}, err
	}
	return uce.RegistryScope{Owner: owner, SessionID: sessionID, Workspace: root, ProjectKey: identity.Key, ProjectID: identity.ID, Contract: uce.ContractVersion}, nil
}

func (s *Server) agentResolveUCEProposal(owner, sessionID string, proposal *uce.Proposal) (*uce.Resolution, error) {
	if proposal == nil {
		return nil, errors.New("missing UCE proposal")
	}
	reg, lookupScope, err := s.agentUCERegistry(owner, sessionID)
	if err != nil {
		return nil, err
	}
	resolver := &uce.Resolver{Files: map[uce.Ref]*uce.Snapshot{}, Searches: map[uce.Ref]*uce.SearchResult{}, Handles: map[uce.Ref]uce.Target{}, PublishedRegisters: map[uce.Ref]map[string]uce.SavedRegister{}}
	for _, ref := range proposalRefs(proposal) {
		entry, data, err := reg.Lookup(lookupScope, ref)
		if err != nil {
			return nil, err
		}
		switch ref.Kind {
		case uce.RefProposal:
			// A revision parent can be pending/failed; only explicit paste P
			// requires published register access.
			if uceUsesSavedRegister(proposal, ref) {
				published, e := reg.LoadPublishedRegisters(lookupScope, ref)
				if e != nil {
					return nil, e
				}
				resolver.PublishedRegisters[ref] = published
			}
		case uce.RefFile:
			if entry.Coverage.ProofVersion != 1 || !entry.HasHistoricalDelivery() {
				return nil, fmt.Errorf("UCE_UNSEEN: F reference %s lacks confirmed historical delivery; targeted native COLLECT required", ref.String())
			}
			resolver.Files[ref] = &uce.Snapshot{
				Ref: ref, Path: entry.Path, Bytes: data, SHA256: entry.FullSHA256,
				Coverage: entry.Coverage, EOL: "\n", Trailing: strings.HasSuffix(string(data), "\n"),
			}
		case uce.RefSearch:
			resolver.Searches[ref] = &uce.SearchResult{
				Ref: ref, Files: entry.Matches, Complete: entry.Complete,
				Literal: entry.SearchLiteral, Pattern: entry.SearchPattern, Regex: entry.SearchRegex, SourceRefs: entry.SourceRefs,
			}
			if len(entry.SourceRefs) == 0 {
				return nil, fmt.Errorf("Q reference lacks pinned source snapshots; targeted COLLECT required")
			}
			if !entry.HasHistoricalDelivery() || len(entry.SourceRefs) == 0 {
				return nil, fmt.Errorf("UCE_UNSEEN: Q reference lacks delivered pinned source snapshots; targeted COLLECT required")
			}
			for path, sourceRef := range entry.SourceRefs {
				backing, raw, lookupErr := reg.Lookup(lookupScope, sourceRef)
				if lookupErr != nil {
					return nil, lookupErr
				}
				if sourceRef.Kind != uce.RefFile || backing.Coverage.ProofVersion != 1 || !backing.HasHistoricalDelivery() || backing.Path != path || backing.Receipt != entry.Receipt {
					return nil, fmt.Errorf("Q snapshot provenance mismatch")
				}
				resolver.Files[sourceRef] = &uce.Snapshot{Ref: sourceRef, Path: path, Bytes: raw, SHA256: backing.FullSHA256, Coverage: backing.Coverage}
			}
		case uce.RefCommand:
			entry, _, err = reg.Lookup(lookupScope, ref)
			if err != nil || entry.Kind != "command" || len(entry.Argv) == 0 {
				return nil, fmt.Errorf("invalid X command profile for %s", ref.String())
			}
		case uce.RefHandle:
			targetRef, ok := uce.ParseRef(entry.ProfileID)
			if !ok || targetRef.Kind != uce.RefFile {
				return nil, fmt.Errorf("invalid H target for %s", ref.String())
			}
			targetEntry, targetData, lookupErr := reg.Lookup(lookupScope, targetRef)
			if lookupErr != nil {
				return nil, lookupErr
			}
			spans := entry.Matches[entry.Path]
			if len(entry.Matches) != 1 || len(spans) != 1 {
				return nil, fmt.Errorf("invalid H span for %s", ref.String())
			}
			span := spans[0]
			if targetEntry.Coverage.ProofVersion != 1 || !targetEntry.HasHistoricalDelivery() || !entry.HasHistoricalDelivery() || targetEntry.Path != entry.Path || targetEntry.FullSHA256 != entry.FullSHA256 || targetEntry.Receipt != entry.Receipt || span.Start < 1 || span.End < span.Start {
				return nil, fmt.Errorf("H reference provenance mismatch for %s", ref.String())
			}
			resolver.Files[targetRef] = &uce.Snapshot{Ref: targetRef, Path: targetEntry.Path, Bytes: targetData, SHA256: targetEntry.FullSHA256, Coverage: targetEntry.Coverage, EOL: "\n", Trailing: strings.HasSuffix(string(targetData), "\n")}
			resolver.Handles[ref] = uce.Target{Ref: targetRef, Span: span}
		}
	}
	res, err := resolver.Resolve(proposal)
	if err != nil {
		return nil, err
	}
	if len(proposal.Guards) > 0 {
		store, storeErr := ucm.OpenStore(lookupScope.Workspace)
		if storeErr != nil {
			return nil, storeErr
		}
		ucmScope := ucm.Scope{
			Owner: lookupScope.Owner, Workspace: lookupScope.Workspace, SessionID: lookupScope.SessionID,
			ProjectKey: lookupScope.ProjectKey, ProjectID: lookupScope.ProjectID, RunID: lookupScope.RunID,
		}
		if err := ucp.ApplyGuards(res, reg, lookupScope, store, ucmScope, proposal.Guards); err != nil {
			return nil, err
		}
	}
	return res, nil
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
	for _, command := range []*uce.Operation{p.Command, p.Check} {
		if command == nil {
			continue
		}
		for _, ref := range command.Refs {
			add(ref)
		}
		if ref, ok := uce.ParseRef(command.Profile); ok {
			add(ref)
		}
	}
	var walk func([]uce.Operation)
	walk = func(ops []uce.Operation) {
		for _, op := range ops {
			for _, ref := range op.Refs {
				add(ref)
			}
			if op.Target != nil {
				add(op.Target.Ref)
			}
			if op.Source != nil {
				add(op.Source.Ref)
			}
			walk(op.Ops)
		}
	}
	walk(p.Ops)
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
	checkSpec, err := s.agentResolveUCECheck(owner, sessionID, proposal, identity)
	if err != nil {
		return agentUCEResult{}, err
	}
	pkg, err := uce.Compile(uce.CompileOptions{
		Identity: identity, PatchID: patchID, ProposalID: digest, CallID: callID, Resolved: res, CheckCommand: checkSpec,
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

func shortUCE(s string) string {
	if len(s) < 16 {
		return "short"
	}
	return s[:16]
}

// agentUCEAllowed follows the same migration switch used for tool advertisement.
func agentUCEAllowed(owner string) bool {
	_ = owner
	return agentUCEToolEnabled()
}

func uceUsesSavedRegister(p *uce.Proposal, ref uce.Ref) bool {
	if p == nil {
		return false
	}
	var walk func([]uce.Operation) bool
	walk = func(ops []uce.Operation) bool {
		for _, op := range ops {
			if op.Kind == uce.OpPaste {
				for _, r := range op.Refs {
					if r == ref {
						return true
					}
				}
			}
			if walk(op.Ops) {
				return true
			}
		}
		return false
	}
	return walk(p.Ops)
}
