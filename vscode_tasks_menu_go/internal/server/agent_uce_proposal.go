package server

import (
	"fmt"

	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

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
	next, err := uce.Revise(stored, proposal, stored.ID)
	if err != nil {
		return nil, err
	}
	return next, nil
}

func (s *Server) agentPersistUCEProposal(owner, sessionID string, proposal *uce.Proposal, packageDigest string) (string, error) {
	if proposal == nil {
		return "", fmt.Errorf("missing proposal")
	}
	stored, err := uce.StoreProposal(proposal, packageDigest, "")
	if err != nil {
		return "", err
	}
	reg, scope, err := s.agentUCERegistry(owner, sessionID)
	if err != nil {
		return "", err
	}
	if _, err = reg.RegisterProposal(scope, stored, true); err != nil {
		return "", err
	}
	for _, ref := range proposalRefs(proposal) {
		if ref.Kind == uce.RefFile || ref.Kind == uce.RefSearch || ref.Kind == uce.RefHandle {
			_ = reg.Pin(scope, ref, true)
		}
	}
	return stored.ID, nil
}
