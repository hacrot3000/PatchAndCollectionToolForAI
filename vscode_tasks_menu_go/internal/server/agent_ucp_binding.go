package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"

	"bletonfc/vscode_tasks_menu/internal/agentchat/ucp"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

type ucpCollectBind struct {
	ConversationID string
	CallID         string
	RunID          string
	AttemptID      string
	Owner          string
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
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil, err
	}
	invocation := "agent-" + hex.EncodeToString(nonce[:])
	binding := ucp.ToolBinding{
		Version:        ucp.BindingVersion,
		ConversationID: bind.ConversationID,
		InvocationID:   invocation,
		CallID:         bind.CallID,
		RunID:          bind.RunID,
		AttemptID:      bind.AttemptID,
		Project:        identity,
		Owner:          bind.Owner,
		OwnerWorkspace: bind.OwnerWorkspace,
		ExecWorkspace:  bind.ExecWorkspace,
		Generation:     bind.Generation,
	}
	if err := ucp.ValidateBinding(binding, identity); err != nil {
		return nil, err
	}
	if binding.Owner == "" || binding.OwnerWorkspace == "" || binding.ExecWorkspace == "" {
		return nil, errors.New("missing UCP invocation scope")
	}
	var native map[string]json.RawMessage
	if err := json.Unmarshal(request, &native); err != nil {
		return nil, err
	}
	if native == nil {
		return nil, errors.New("missing native COLLECT request")
	}
	native["id"], _ = json.Marshal(invocation)
	request, err := json.Marshal(native)
	if err != nil {
		return nil, err
	}
	return ucp.MergeAIContext(request, binding)
}
