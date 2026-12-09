package server

import (
	"bytes"
 "context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

func (s *Server) agentUCECommandRegistry(owner, sessionID string) (*uce.CommandRegistry, uce.RegistryScope, error) {
	reg, scope, err := s.agentUCERegistry(owner, sessionID)
	if err != nil {
		return nil, uce.RegistryScope{}, err
	}
	cr, err := uce.CommandRegistryFromCatalog(reg.Catalog(scope, 256))
	if err != nil {
		return nil, scope, err
	}
	if err := s.agentSeedUCECommandProfiles(reg, scope, cr); err != nil {
		return nil, scope, err
	}
	return cr, scope, nil
}

func (s *Server) agentSeedUCECommandProfiles(reg *uce.Registry, scope uce.RegistryScope, cr *uce.CommandRegistry) error {
	if len(cr.Catalog()) > 0 {
		return nil
	}
	path := filepath.Join(s.agentOwnerWorkspace(), "uce", "command_profiles.json")
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var profiles []struct {
		Argv    []string `json:"argv"`
		Timeout int      `json:"timeout_seconds"`
	}
	if json.Unmarshal(b, &profiles) != nil {
		return fmt.Errorf("invalid UCE command profile file")
	}
	for _, item := range profiles {
		if len(item.Argv) == 0 {
			continue
		}
		profile := uce.CommandProfile{Argv: item.Argv, Cwd: ".", Timeout: item.Timeout}
		if profile.Timeout < 1 {
			profile.Timeout = 120
		}
		ref, err := reg.RegisterCommandProfile(scope, profile)
		if err != nil {
			return err
		}
		if err := cr.Register(ref, profile); err != nil {
			return err
		}
	}
	return nil
}

func uceCommandOnly(proposal *uce.Proposal) bool {
	return proposal != nil && proposal.Command != nil && len(proposal.Ops) == 0 && proposal.Revision == nil
}

func (s *Server) agentQueueUCECommand(ctx context.Context, owner, sessionID, callID, name string, proposal *uce.Proposal, identity patchtool.ProjectIdentity, approvedSHA string) (agentUCEResult, error) {
	if !agentUCEAllowed(owner) {
		return agentUCEResult{}, errors.New("UCE is not enabled for this owner")
	}
	cr, _, err := s.agentUCECommandRegistry(owner, sessionID)
	if err != nil {
		return agentUCEResult{}, err
	}
	argv, timeout, err := uce.ExpandCommand(cr, proposal)
	if err != nil {
		return agentUCEResult{}, err
	}
	digest, err := uce.Digest(proposal)
	if err != nil {
		return agentUCEResult{}, err
	}
	patchID := "uce-cmd-" + shortUCE(digest)
	manifest, err := uce.CommandManifestJSON(identity.Key, identity.ID, patchID, argv, timeout, "UCE compact command profile submitted for native command-only execution.")
	if err != nil {
		return agentUCEResult{}, err
	}
	if err = s.validateAgentNimGatewayProposal(agentPatchArguments{PatchManifest: manifest}, identity.ID); err != nil {
		return agentUCEResult{}, err
	}
	if err = verifyUCEApprovalPayload(approvedSHA, uce.DigestString(manifest)); err != nil {
		return agentUCEResult{}, err
	}
	request, err := json.Marshal(patchPasteRequest{Kind: "patch-manifest", Name: name, Text: manifest})
	if err != nil {
		return agentUCEResult{}, err
	}
	if err:=s.agentNativeQueueAdmission(ctx,owner);err!=nil{return agentUCEResult{},err}
 req, err := http.NewRequestWithContext(context.WithValue(ctx,agentPrivateQueueOriginKey{},agentPrivateQueueOrigin{owner,sessionID}),http.MethodPost, "/api/patch/paste", bytes.NewReader(request))
	if err != nil {
		return agentUCEResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.patchPaste(rec, req)
	if rec.Code != http.StatusCreated {
		return agentUCEResult{}, fmt.Errorf("native Patch queue refused UCE command package: HTTP %d (%s)", rec.Code, strings.TrimSpace(rec.Body.String()))
	}
	var result patchUploadResult
	if err = json.Unmarshal(rec.Body.Bytes(), &result); err != nil || result.QueuePath == "" || len(result.SHA256) != 64 {
		return agentUCEResult{}, errors.New("native Patch queue returned incomplete UCE command receipt")
	}
	return agentUCEResult{
		Proposal:  proposal,
		Receipt:   result,
		CallID:    callID,
		Owner:     owner,
		SessionID: sessionID,
	}, nil
}

// agentResolveUCECheck binds a compact check X to the exact owner-approved
// profile and typed arguments. It never accepts raw shell text and never
// creates a script in the same call. The native executor owns execution and
// rollback semantics.
func (s *Server) agentResolveUCECheck(owner, sessionID string, proposal *uce.Proposal, identity patchtool.ProjectIdentity) (*uce.CommandSpec, error) {
	if proposal == nil || proposal.Check == nil {
		return nil, nil
	}
	ref, ok := uce.ParseRef(proposal.Check.Profile)
	if !ok || ref.Kind != uce.RefCommand {
		return nil, fmt.Errorf("check requires an X profile reference")
	}
	cr, _, err := s.agentUCECommandRegistry(owner, sessionID)
	if err != nil {
		return nil, err
	}
	profile, err := cr.Get(ref)
	if err != nil {
		return nil, err
	}
	reg, regScope, err := s.agentUCERegistry(owner, sessionID)
	if err != nil {
		return nil, err
	}
	entry, _, err := reg.Lookup(regScope, ref)
	if err != nil || entry.Kind != "command" {
		return nil, fmt.Errorf("invalid X command profile for %s", ref.String())
	}
	argv := append(append([]string(nil), profile.Argv...), proposal.Check.Argv...)
	if err := uce.ValidateCommandArgv(argv); err != nil {
		return nil, err
	}
	if err := s.validateAgentNimGatewayProposal(agentPatchArguments{PatchManifest: mustCommandManifest(profile, argv, identity)}, identity.ID); err != nil {
		return nil, err
	}
	return &uce.CommandSpec{Argv: argv, Cwd: ".", Timeout: profile.Timeout, Fingerprint: entry.FullSHA256}, nil
}

func mustCommandManifest(profile uce.CommandProfile, argv []string, identity patchtool.ProjectIdentity) string {
	manifest, err := uce.CommandManifestJSON(identity.Key, identity.ID, "uce-check", argv, profile.Timeout, "TaskDeck UCE check profile fingerprint binding.")
	if err != nil {
		return ""
	}
	return manifest
}
