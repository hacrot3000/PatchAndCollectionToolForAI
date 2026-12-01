package ucp

import (
	"encoding/json"
	"testing"

	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestMergeAndEnforceBinding(t *testing.T) {
	id := patchtool.ProjectIdentity{Key: "K1", ID: "4fb18d97-cbc2-433b-8234-538b32ed0189"}
	body := []byte(`{"actions":[{"type":"ls","path":"."}]}`)
	bound, err := MergeAIContext(body, ToolBinding{
		Version: BindingVersion, ConversationID: "conv-1", CallID: "call-9", Project: id, Generation: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := EnforceBoundProject(bound, id); err != nil {
		t.Fatal(err)
	}
	other := patchtool.ProjectIdentity{Key: "K2", ID: id.ID}
	if err := EnforceBoundProject(bound, other); err == nil {
		t.Fatal("expected mismatch")
	}
	var probe map[string]any
	if err := json.Unmarshal(bound, &probe); err != nil || probe["ai_context"] == nil {
		t.Fatalf("missing ai_context: %s", bound)
	}
}

func TestStripBindingKeepsNativeRequestAndAIContext(t *testing.T) {
	input := []byte(`{"actions":[{"type":"file","path":"a.go"}],"ai_context":{"agent_id":"agent_chat:conv","sync_token":"ptv-ai-sync-v1:abc","ucp_binding":{"ucp_version":"ucp-bind-1"}}}`)
	stripped, err := StripBinding(input)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal(stripped, &got); err != nil {
		t.Fatal(err)
	}
	if _, ok := got["actions"]; !ok {
		t.Fatal("native actions were removed")
	}
	var context map[string]json.RawMessage
	if err := json.Unmarshal(got["ai_context"], &context); err != nil {
		t.Fatal(err)
	}
	if _, ok := context["ucp_binding"]; ok {
		t.Fatal("server-only binding reached native schema")
	}
	if _, ok := context["sync_token"]; !ok {
		t.Fatal("native AI sync metadata was removed")
	}
}

func TestRejectClientBinding(t *testing.T) {
	if err := RejectClientBinding([]byte(`{"ai_context":{"sync_token":"abc"}}`)); err != nil {
		t.Fatal(err)
	}
	if err := RejectClientBinding([]byte(`{"ai_context":{"ucp_binding":{"version":"ucp-bind-1"}}}`)); err == nil {
		t.Fatal("client-supplied binding accepted")
	}
}
