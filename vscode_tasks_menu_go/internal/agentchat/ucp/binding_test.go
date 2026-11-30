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

func TestRejectClientBinding(t *testing.T) {
	if err := RejectClientBinding([]byte(`{"ai_context":{"sync_token":"abc"}}`)); err != nil {
		t.Fatal(err)
	}
	if err := RejectClientBinding([]byte(`{"ai_context":{"ucp_binding":{"version":"ucp-bind-1"}}}`)); err == nil {
		t.Fatal("client-supplied binding accepted")
	}
}
