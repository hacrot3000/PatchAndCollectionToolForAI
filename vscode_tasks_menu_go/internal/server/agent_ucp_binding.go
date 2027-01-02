package server

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"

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
		CallID:         agentUCPBindingCallID(bind.CallID),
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

// Provider call IDs are opaque protocol identifiers and must stay byte-exact
// in the canonical conversation and provider tool-output pairing. Composer
// can return IDs containing CR/LF; only the internal UCP binding needs a safe
// single-line identifier. Hash such IDs, including the reserved prefix itself,
// rather than stripping whitespace (which could alias distinct calls).
func agentUCPBindingCallID(id string) string {
	const prefix = "provider-call-sha256:"
	if len(id) > 256 || strings.ContainsRune(id, 0) {
		return id // retain existing binding validation for invalid length/NUL
	}
	if strings.ContainsAny(id, "\r\n") || strings.HasPrefix(id, prefix) {
		sum := sha256.Sum256([]byte(id))
		return prefix + hex.EncodeToString(sum[:])
	}
	return id
}

// Binding failures are local pre-dispatch failures, not model schema errors.
func agentUCPBindingFailureDiagnostic() string {
	return runCollectionDiagnostic("COLLECTION_BINDING_FAILED", "TaskDeck could not bind the validated COLLECT request to its local invocation. No native action ran. This is a local runtime/binding failure, not UCC grammar or an approval problem. Do not change verbs, retry, request grammar, or switch tools to work around it; report the error to the owner and continue only unrelated feasible work.", false)
}
