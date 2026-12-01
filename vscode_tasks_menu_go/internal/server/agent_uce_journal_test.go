package server

import (
	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
	"encoding/json"
	"strings"
	"testing"
)

func TestUCEJournalAcceptsBoundPendingAndSingleSafeDenial(t *testing.T) {
	t.Setenv("TASKDECK_EDIT_MODE", "uce")
	s, id := newAgentConversationFixture(t, "stateless")
	store, err := s.agentChatStore()
	if err != nil {
		t.Fatal(err)
	}
	x, err := store.Get(id, "local")
	if err != nil {
		t.Fatal(err)
	}
	raw := "{\"e\":\"c \\\"new.go\\\"\\n+package p\"}"
	appendAgentProviderResult(&x, agentchat.ResponsesResult{ResponseID: "r", Calls: []agentchat.FunctionCall{{CallID: "uce", Name: uce.ToolName, Arguments: raw}}}, true)
	if x.Status != "waiting_tool" || len(x.ToolCalls) != 1 {
		t.Fatal("valid UCE not staged")
	}
	if _, err = store.Save(x, x.Revision); err != nil {
		t.Fatalf("UCE pending journal rejected: %v", err)
	}
	y, err := store.Get(id, "local")
	if err != nil {
		t.Fatal(err)
	}
	y.ToolCalls[0].ArgumentsSHA256 = agentchat.ProviderPayloadDigest([]byte("other"))
	if _, err = store.Save(y, y.Revision); err == nil {
		t.Fatal("changed approval digest accepted")
	}
	s, id = newAgentConversationFixture(t, "stateless")
	store, err = s.agentChatStore()
	if err != nil {
		t.Fatal(err)
	}
	x, err = store.Get(id, "local")
	if err != nil {
		t.Fatal(err)
	}
	appendAgentProviderResult(&x, agentchat.ResponsesResult{ResponseID: "r", Calls: []agentchat.FunctionCall{{CallID: "bad", Name: uce.ToolName, Arguments: "{}"}}}, true)
	if x.Status != "tool_rejected" || len(x.ToolCalls) != 1 || x.ToolCalls[0].Result == "" || x.ToolCalls[0].QueuePath != "" {
		t.Fatal("invalid UCE denial not singular and safe")
	}
	if _, err = store.Save(x, x.Revision); err != nil {
		t.Fatalf("UCE rejection journal rejected: %v", err)
	}
	rejected, _ := store.Get(id, "local")
	canonicalReceipt := rejected.ToolCalls[0].Result
	if !strings.Contains(canonicalReceipt, "\"reason_code\":\"UCE_INVALID\"") {
		t.Fatalf("canonical local UCE rejection receipt was compacted or lost: %+v", rejected.History)
	}
	compact, err := agentchat.BuildResponsesRequest(agentchat.RequestConfig{
		Model: "model", Instructions: agentchat.UCEModeInstructions(), Mode: agentchat.Stateless,
		Next: []agentchat.HistoryItem{
			{Type: "function_call", CallID: "bad", Name: uce.ToolName, Arguments: "{}"},
			{Type: "function_call_output", CallID: "bad", Content: canonicalReceipt},
		},
		EnableEditTool: true, EnableCollectionTool: true,
		MaxOutputTokens: 1024,
	})
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		Input []struct {
			Output string `json:"output"`
		} `json:"input"`
	}
	if err = json.Unmarshal(compact, &wire); err != nil || len(wire.Input) != 2 {
		t.Fatalf("invalid provider request: %v", err)
	}
	if strings.Contains(wire.Input[1].Output, "reason_code") || !strings.Contains(wire.Input[1].Output, `"r":"UCE_INVALID"`) {
		t.Fatalf("provider-bound rejection was not compactly projected: %s", wire.Input[1].Output)
	}
}
