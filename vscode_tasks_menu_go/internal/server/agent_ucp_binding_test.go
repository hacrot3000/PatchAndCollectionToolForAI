package server

import (
	"encoding/json"
	"strings"
	"testing"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/agentchat/ucp"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestUCPBindingAcceptsOpaqueComposerCallID(t *testing.T) {
	t.Setenv("TASKDECK_EDIT_MODE", "uce")
	identity := patchtool.ProjectIdentity{Key: "test", ID: "4fb18d97-cbc2-433b-8234-538b32ed0189"}
	providerReply := `{"id":"chatcmpl-fixture","choices":[{"finish_reason":"tool_calls","message":{"tool_calls":[{"id":"call_composer_fixture\nfc_fixture_0","type":"function","function":{"name":"taskdeck_collect_workspace","arguments":"{\"c\":\"overview .\"}"}}]}}]}`
	parsed, err := agentchat.ParseChatCompletionsResult([]byte(providerReply))
	if err != nil || len(parsed.Calls) != 1 {
		t.Fatalf("provider accepted fixture did not parse: %v", err)
	}
	callID, args := parsed.Calls[0].CallID, parsed.Calls[0].Arguments
	if callID != "call_composer_fixture\nfc_fixture_0" {
		t.Fatal("provider call ID was not preserved")
	}
	native, err := agentNativeCollectionRequest(args, identity, false)
	if err != nil {
		t.Fatal(err)
	}
	bound, err := agentInjectUCPBinding(native, identity, ucpCollectBind{
		ConversationID: "conversation", CallID: callID, Owner: "local",
		OwnerWorkspace: "/fixture", ExecWorkspace: "/fixture", RunID: "run", AttemptID: "attempt",
	})
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		ID        string `json:"id"`
		AIContext struct {
			Binding ucp.ToolBinding `json:"ucp_binding"`
		} `json:"ai_context"`
	}
	if err := json.Unmarshal(bound, &decoded); err != nil {
		t.Fatal(err)
	}
	b := decoded.AIContext.Binding
	if err := ucp.ValidateBinding(b, identity); err != nil {
		t.Fatal(err)
	}
	if b.CallID == callID || b.CallID != agentUCPBindingCallID(callID) ||
		b.CallID == agentUCPBindingCallID(strings.ReplaceAll(callID, "\n", "")) ||
		b.CallID == agentUCPBindingCallID(b.CallID) ||
		b.InvocationID == "" || b.InvocationID != decoded.ID ||
		b.Owner != "local" || b.OwnerWorkspace != "/fixture" ||
		b.ExecWorkspace != "/fixture" || b.RunID != "run" || b.AttemptID != "attempt" {
		t.Fatalf("invalid internal invocation binding: %+v", b)
	}
	stripped, err := ucp.StripBinding(bound)
	if err != nil || strings.Contains(string(stripped), "ucp_binding") || !strings.Contains(string(stripped), "overview") {
		t.Fatalf("native action or binding separation lost: %s %v", stripped, err)
	}
	// The original provider ID must still pair exactly on the wire.
	canonical, err := agentchat.BuildResponsesRequest(agentchat.RequestConfig{
		Model: "fixture", Mode: agentchat.Stateless, Instructions: "fixture",
		History:              []agentchat.HistoryItem{{Type: "user", Content: "inspect"}, {Type: "function_call", CallID: callID, Name: "taskdeck_collect_workspace", Arguments: args}},
		Next:                 []agentchat.HistoryItem{{Type: "function_call_output", CallID: callID, Content: `{"status":"PASS"}`}},
		EnableCollectionTool: true, EnableCompactCollectionTool: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	wire, err := agentchat.BuildChatCompletionsRequest(canonical)
	if err != nil || strings.Count(string(wire), `call_composer_fixture\nfc_fixture_0`) != 2 {
		t.Fatalf("provider ID pairing was changed: %s %v", wire, err)
	}
	if _, err := agentInjectUCPBinding(bound, patchtool.ProjectIdentity{Key: "foreign", ID: "different"}, ucpCollectBind{
		ConversationID: "conversation", CallID: callID, Owner: "local", OwnerWorkspace: "/fixture", ExecWorkspace: "/fixture",
	}); err == nil {
		t.Fatal("foreign bound project was admitted")
	}
}

func TestUCPBindingFailureIsNotModelRepair(t *testing.T) {
	if agentUCPBindingCallID("call-valid") != "call-valid" {
		t.Fatal("ordinary call IDs changed")
	}
	for _, invalid := range []string{"call\x00id", strings.Repeat("x", 257)} {
		if agentUCPBindingCallID(invalid) != invalid {
			t.Fatal("existing hard validation was weakened")
		}
	}
	raw := agentUCPBindingFailureDiagnostic()
	if !agentNonretryableNativeDenial(raw) {
		t.Fatal("local failure must not be a model grammar retry")
	}
	if _, _, repair := agentCollectionRepairError(raw); repair {
		t.Fatal("local binding failure misclassified as model repair")
	}
	projected, ok := agentchat.CompactCollectionDiagnostic(raw)
	for _, required := range []string{`"r":"COLLECTION_BINDING_FAILED"`, `"a":false`, `"q":false`, `"x":false`, "No native action ran"} {
		if !ok || !strings.Contains(projected, required) {
			t.Fatalf("missing binding failure evidence %s: %s", required, projected)
		}
	}
}
