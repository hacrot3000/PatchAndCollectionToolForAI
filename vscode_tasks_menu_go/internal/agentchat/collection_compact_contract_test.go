package agentchat

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCompactCollectionToolSchemaRequiresC(t *testing.T) {
	schema, _ := compactCollectionToolContract(nil)
	req := schema["required"].([]string)
	if len(req) != 1 || req[0] != "c" {
		t.Fatalf("unexpected required: %#v", req)
	}
	props:=schema["properties"].(map[string]any)
	if _, ok := props["id"]; ok {
		t.Fatal("compact schema must not include id")
	}
	if props["limits"]==nil||props["ai_context"]==nil{t.Fatal("supported optional limits/sync not advertised")}
	syncProps:=props["ai_context"].(map[string]any)["properties"].(map[string]any)
	if len(syncProps)!=1||syncProps["request_full_sync"]==nil{t.Fatal("sync envelope exposed server-owned metadata")}
	args := map[string]string{"c": "ls .\n"}
	body, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	var probe map[string]any
	if err := json.Unmarshal(body, &probe); err != nil || probe["c"] == nil {
		t.Fatalf("invalid wire args: %s", body)
	}
}

func TestCurrentNativeFunctionPolicyReflectsAdvertisedTools(t *testing.T) {
	for _, compact := range []bool{true, false} {
		c := RequestConfig{
			Model: "fixture", Mode: Stateless, Instructions: "fixture",
			EnableCollectionTool: true, EnableCompactCollectionTool: compact,
			EnableCommandRequestTool: true,
			Next: []HistoryItem{{Type: "user", Content: "inspect"}},
		}
		var previous string
		for _, enabled := range []bool{true, false, true} {
			c.EnableCommandRequestTool = enabled
			body, err := BuildResponsesRequest(c)
			if err != nil {
				t.Fatal(err)
			}
			var canonical struct {
				Instructions string
				Tools []struct{ Name string }
				Parallel bool `json:"parallel_tool_calls"`
			}
			if err := json.Unmarshal(body, &canonical); err != nil {
				t.Fatal(err)
			}
			found := false
			for _, tool := range canonical.Tools {
				if tool.Name == "taskdeck_request_command_execution" {
					found = true
				}
			}
			policy := canonical.Instructions
			if found != enabled || canonical.Parallel ||
				strings.Count(policy, "CURRENT TASKDECK FUNCTION POLICY:") != 1 ||
				!strings.Contains(policy, "at most ONE advertised function per response") ||
				strings.Contains(policy, "CER) is NOT advertised") == enabled {
				t.Fatalf("policy does not match actual tool availability: %s", policy)
			}
			if compact && (!strings.Contains(policy, "cmd execution=run timeout=300 tail=80 go test ./...") || !strings.Contains(policy, "A bare filename")) {
				t.Fatal("compact caller missing executable guidance")
			}
			chat, err := BuildChatCompletionsRequest(body)
			if err != nil || !strings.Contains(string(chat), "at most ONE advertised function per response") {
				t.Fatalf("Chat Completions lost function policy: %v", err)
			}
			// Model/provider switches rebuild from the previous serialized prompt.
			previous = policy
			c.Instructions = previous
		}
	}
}

func TestCurrentEditPolicyIncludesExactEnvelopeAndReadBatchExamples(t *testing.T) {
 c := RequestConfig{Model:"fixture", Mode:Stateless, Instructions:UCEModeInstructions()+" scoped owner policy",
  EnableCollectionTool:true, EnableCompactCollectionTool:true, EnableEditTool:true,
  Next:[]HistoryItem{{Type:"user", Content:"edit"}}}
 body,err:=BuildResponsesRequest(c)
 if err!=nil {t.Fatal(err)}
 var req struct{ Instructions string; Parallel bool `json:"parallel_tool_calls"` }
 if json.Unmarshal(body,&req)!=nil||req.Parallel||!strings.Contains(req.Instructions,"scoped owner policy")||
  !strings.Contains(req.Instructions,`{"e":"@F7\ns 124 \"old\" \"new\""}`)||
  !strings.Contains(req.Instructions,`{"c":"read src/a.go 1:40\nread src/b.go 1:40"}`)||
  !strings.Contains(req.Instructions,"do not recollect already verified rows"){
  t.Fatal(req.Instructions)
 }
}
