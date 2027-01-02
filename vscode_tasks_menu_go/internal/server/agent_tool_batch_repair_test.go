package server

import (
	"encoding/json"
	"strings"
	"testing"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/agentchat/ucc"
)

func TestAgentReadBatchCorrectionPreservesActionsAndDeniesEveryCall(t *testing.T) {
	calls := []agentchat.FunctionCall{
		{CallID: "call-a", Name: "taskdeck_collect_workspace", Arguments: `{"c":"read src/a.go 1:40"}`},
		{CallID: "call-b", Name: "taskdeck_collect_workspace", Arguments: `{"c":"read \"src/b file.go\" 10:20"}`},
	}
	feedback := agentReadBatchCorrection(calls)
	var receipt struct {
		Message  string
		Reason   string `json:"reason_code"`
		Queued   *bool  `json:"patch_queued"`
		Executed *bool  `json:"patch_executed"`
	}
	if json.Unmarshal([]byte(feedback), &receipt) != nil || receipt.Reason != "MULTIPLE_TOOL_CALLS" ||
		receipt.Queued == nil || *receipt.Queued || receipt.Executed == nil || *receipt.Executed {
		t.Fatalf("expected denial: %s", feedback)
	}
	start, end := strings.Index(receipt.Message, "{"), strings.LastIndex(receipt.Message, "}")
	if start < 0 || end < start {
		t.Fatalf("missing exact corrected arguments: %s", receipt.Message)
	}
	var args struct{ C string }
	if json.Unmarshal([]byte(receipt.Message[start:end+1]), &args) != nil ||
		args.C != "read src/a.go 1:40\nread \"src/b file.go\" 10:20" {
		t.Fatalf("incorrect corrected arguments: %s", receipt.Message)
	}
	if _, err := ucc.CompileRequest(args.C); err != nil {
		t.Fatal(err)
	}
	if agentReliabilityReason(feedback) != "MULTIPLE_TOOL_CALLS" {
		t.Fatal("missing reliability reason")
	}
	x := agentchat.Session{Mode: agentchat.Stateless}
	appendAgentProviderResult(&x, agentchat.ResponsesResult{ResponseID: "r", Calls: calls}, true)
	if x.Status != "tool_rejected" || len(x.ToolCalls) != 2 {
		t.Fatalf("not all calls denied: %s %d", x.Status, len(x.ToolCalls))
	}
	for _, c := range x.ToolCalls {
		if c.Status != "rejected" || c.QueuePath != "" || c.RunID != "" || agentReliabilityReason(c.Result) != "MULTIPLE_TOOL_CALLS" {
			t.Fatalf("unexpected executable call: %+v", c)
		}
	}
	if agentUCPCompactCollectEnabled() && !strings.Contains(x.ToolCalls[0].Result, "parser-checked combined arguments") {
		t.Fatal("missing correction in actual legacy-session provider result")
	}
}

func TestAgentReadBatchCorrectionRejectsUnsafeOrAmbiguousConsolidation(t *testing.T) {
	first := agentchat.FunctionCall{CallID: "a", Name: "taskdeck_collect_workspace", Arguments: `{"c":"read src/a.go 1:5"}`}
	for _, bad := range []agentchat.FunctionCall{
		{CallID: "a", Name: first.Name, Arguments: first.Arguments},
		{CallID: "b", Name: "taskdeck_edit", Arguments: `{"e":"d F1:1"}`},
		{CallID: "b", Name: first.Name, Arguments: `{"c":"cmd execution=run go version"}`},
		{CallID: "b", Name: first.Name, Arguments: `{"c":"search .\nprivate-query"}`},
		{CallID: "b", Name: first.Name, Arguments: `{"c":"read src/b.go","limits":{}}`},
		{CallID: "b", Name: first.Name, Arguments: `{"c":"read src/b.go","c":"read src/c.go"}`},
		{CallID: "b", Name: first.Name, Arguments: `{"c":"ext {\"type\":\"file\",\"path\":\"src/b.go\"}"}`},
		{CallID: "b", Name: first.Name, Arguments: `{"c":"not-an-action"}`},
	} {
		if got := agentReadBatchCorrection([]agentchat.FunctionCall{first, bad}); got != "" {
			t.Fatalf("consolidated unsupported batch: %s", got)
		}
	}
}
