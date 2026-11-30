package server

import (
	"bletonfc/vscode_tasks_menu/internal/agentchat/ucp"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

type ucpCollectBind struct {
	ConversationID string
	CallID         string
	RunID          string
	AttemptID      string
	OwnerWorkspace string
	ExecWorkspace  string
	Generation     uint64
}

func agentInjectUCPBinding(request []byte, identity patchtool.ProjectIdentity, bind ucpCollectBind) ([]byte, error) {
	if !agentUCPCompactCollectEnabled() || len(request) == 0 {
		return request, nil
	}
	if err := ucp.EnforceBoundProject(request, identity); err != nil {
		return nil, err
	}
	body, err := ucp.MergeAIContext(request, ucp.ToolBinding{
		Version:        ucp.BindingVersion,
		ConversationID: bind.ConversationID,
		CallID:         bind.CallID,
		RunID:          bind.RunID,
		AttemptID:      bind.AttemptID,
		Project:        identity,
		OwnerWorkspace: bind.OwnerWorkspace,
		ExecWorkspace:  bind.ExecWorkspace,
		Generation:     bind.Generation,
	})
	if err != nil {
		return nil, err
	}
	return body, ucp.EnforceBoundProject(body, identity)
}
