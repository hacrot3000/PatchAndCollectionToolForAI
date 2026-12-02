package ucp

import (
	"encoding/json"
	"errors"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

const BindingVersion = "ucp-bind-1"

// ToolBinding is persisted only in native ai_context; it is not part of the
// model-facing compact wire format.
type ToolBinding struct {
	Version        string                    `json:"ucp_version"`
	ConversationID string                    `json:"conversation_id"`
	InvocationID   string                    `json:"invocation_id,omitempty"`
	CallID         string                    `json:"call_id,omitempty"`
	RunID          string                    `json:"run_id,omitempty"`
	AttemptID      string                    `json:"attempt_id,omitempty"`
	Project        patchtool.ProjectIdentity `json:"project"`
	Owner          string                    `json:"owner,omitempty"`
	OwnerWorkspace string                    `json:"owner_workspace_id,omitempty"`
	ExecWorkspace  string                    `json:"execution_workspace_id,omitempty"`
	Generation     uint64                    `json:"generation"`
}

func (b ToolBinding) Valid() bool {
	if b.Version != BindingVersion || b.ConversationID == "" ||
		len(b.ConversationID) > 256 || strings.ContainsAny(b.ConversationID, "\x00\r\n") {
		return false
	}
	if b.Project.Key == "" || b.Project.ID == "" {
		return false
	}
	if b.CallID != "" && (len(b.CallID) > 256 || strings.ContainsAny(b.CallID, "\x00\r\n")) {
		return false
	}
	return true
}

func ValidateBinding(b ToolBinding, identity patchtool.ProjectIdentity) error {
	if !b.Valid() {
		return errors.New("invalid UCP tool binding")
	}
	if b.Project != identity {
		return errors.New("UCP binding project identity mismatch")
	}
	return nil
}

// MergeAIContext injects ToolBinding under ai_context.ucp_binding.
func MergeAIContext(body []byte, binding ToolBinding) ([]byte, error) {
	if !binding.Valid() {
		return body, nil
	}
	var request map[string]json.RawMessage
	if json.Unmarshal(body, &request) != nil {
		return body, nil
	}
	ctx := map[string]any{"agent_id": "ucp"}
	if raw, ok := request["ai_context"]; ok && len(raw) > 0 && string(raw) != "null" {
		var existing map[string]any
		if json.Unmarshal(raw, &existing) == nil {
			for k, v := range existing {
				ctx[k] = v
			}
		}
	}
	ctx["ucp_binding"] = binding
	bound, err := json.Marshal(ctx)
	if err != nil {
		return body, err
	}
	request["ai_context"] = bound
	return json.Marshal(request)
}

// StripBinding removes server-only UCP metadata before the request is sent to
// the native Python COLLECT schema. The owning TaskDeck request retains its
// separate bound copy for receipt projection and evidence association.
func StripBinding(body []byte) ([]byte, error) {
	var request map[string]json.RawMessage
	if err := json.Unmarshal(body, &request); err != nil {
		return nil, err
	}
	if request == nil || len(request["ai_context"]) == 0 {
		return body, nil
	}
	var context map[string]json.RawMessage
	if err := json.Unmarshal(request["ai_context"], &context); err != nil {
		return nil, err
	}
	delete(context, "ucp_binding")
	if len(context) == 0 {
		delete(request, "ai_context")
	} else {
		encoded, err := json.Marshal(context)
		if err != nil {
			return nil, err
		}
		request["ai_context"] = encoded
	}
	return json.Marshal(request)
}

// RejectClientBinding prevents a model/tool payload from supplying its own
// ucp_binding. The binding is server-only metadata and is injected after this
// check; client-supplied project identity remains validated by native code.
func RejectClientBinding(body []byte) error {
	var request struct {
		AIContext json.RawMessage `json:"ai_context"`
	}
	if json.Unmarshal(body, &request) != nil || len(request.AIContext) == 0 {
		return nil
	}
	var ctx map[string]json.RawMessage
	if json.Unmarshal(request.AIContext, &ctx) != nil {
		return nil
	}
	if raw, ok := ctx["ucp_binding"]; ok && len(raw) > 0 && string(raw) != "null" {
		return errors.New("ucp_binding is server-generated and must not be supplied by the model")
	}
	return nil
}

// EnforceBoundProject rejects native packages whose binding disagrees with the
// verified workspace identity.
func EnforceBoundProject(body []byte, identity patchtool.ProjectIdentity) error {
	var request struct {
		AIContext json.RawMessage `json:"ai_context"`
	}
	if json.Unmarshal(body, &request) != nil || len(request.AIContext) == 0 {
		return nil
	}
	var ctx struct {
		Binding ToolBinding `json:"ucp_binding"`
	}
	if json.Unmarshal(request.AIContext, &ctx) != nil || ctx.Binding.Version == "" {
		return nil
	}
	return ValidateBinding(ctx.Binding, identity)
}
