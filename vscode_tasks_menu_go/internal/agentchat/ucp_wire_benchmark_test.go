package agentchat

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"bletonfc/vscode_tasks_menu/internal/agentchat/ucc"
)

func TestUCPBenchmarkFinalWire(t *testing.T) {
	schema, err := os.ReadFile("../../../_patch_lib/docs/COLLECT_ACTION_SCHEMA.json")
	if err != nil {
		t.Fatal(err)
	}
	const user = "Read sample.txt and report its value."
	const typed = `{"actions":[{"type":"file","path":"sample.txt"}]}`
	const compact = `{"c":"read sample.txt"}`
	const zip = "artifacts/patch_tool_code_collections/CODE_COLLECTION_RESULT_fixture.zip"
	native := func(status, text string, clipped bool) string {
		return benchmarkJSON(t, map[string]any{
			"source": "native_patch_tool_collect", "status": status, "native_status": status, "text_excerpt": text, "text_excerpt_truncated": clipped,
			"project":           map[string]string{"key": "benchmark-only", "id": "4fb18d97-cbc2-433b-8234-538b32ed0189"},
			"native_session_id": "example-local-native-session", "run_id": "example-native-worker-run", "result_zip": zip,
			"evidence_verified": true, "partial_evidence_available": status != "PASS", "ucr_bound": "C1 1:L1",
		})
	}
	result := native("PASS", "sample value is blue", false)
	// Local-only compact publication does not exist in the pre-UCP baseline.
	legacy := func(raw string) string {
		var body map[string]json.RawMessage
		if err := json.Unmarshal([]byte(raw), &body); err != nil {
			t.Fatal(err)
		}
		delete(body, "ucr_bound")
		return benchmarkJSON(t, body)
	}
	pair := func(name, before, after string) {
		if before == "" || after == "" {
			t.Fatalf("missing matched fixture: %s", name)
		}
		if os.Getenv("TASKDECK_UCP_TOKEN_CORPUS") == "1" {
			t.Logf("UCP_PAIR %s", benchmarkJSON(t, []string{name, before, after}))
		}
	}
	build := func(compactMode bool, scenario string) []byte {
		cfg := RequestConfig{Model: "fixture", Instructions: CollectFirstInstructions, Mode: Stateless, EnableCollectionTool: true, EnableCompactCollectionTool: compactMode, NativeCollectionContract: string(schema), MaxOutputTokens: 2048}
		cfg.Next = []HistoryItem{{Type: "user", Content: user}}
		if scenario != "cold" {
			args, receipt := typed, legacy(result)
			if compactMode {
				args, receipt = compact, result
			}
			pairCount := 1
			if scenario == "long_replay" {
				pairCount = 24
			}
			cfg.History = []HistoryItem{{Type: "user", Content: user}}
			for i := 0; i < pairCount; i++ {
				id := fmt.Sprintf("local-fixture-%d", i)
				cfg.History = append(cfg.History, HistoryItem{Type: "function_call", CallID: id, Name: ucc.ToolName, Arguments: args}, HistoryItem{Type: "function_call_output", CallID: id, Content: receipt})
			}
			cfg.Next = []HistoryItem{{Type: "user", Content: "Summarize the verified value."}}
		}
		wire, err := BuildResponsesRequest(cfg)
		if err != nil {
			t.Fatal(err)
		}
		return wire
	}
	for _, scenario := range []string{"cold", "warm_replay", "long_replay"} {
		a, b := build(false, scenario), build(true, scenario)
		for _, api := range []string{"responses", "chat_completions"} {
			if api == "chat_completions" {
				a, err = BuildChatCompletionsRequest(a)
				if err != nil {
					t.Fatal(err)
				}
				b, err = BuildChatCompletionsRequest(b)
				if err != nil {
					t.Fatal(err)
				}
			}
			pair("input."+api+"."+scenario, decodedBenchmarkWire(t, a), decodedBenchmarkWire(t, b))
		}
		if scenario == "cold" {
			var old, new struct{ Tools json.RawMessage }
			if json.Unmarshal(a, &old) != nil || json.Unmarshal(b, &new) != nil {
				t.Fatal("malformed tool schema wire")
			}
			pair("input.schema.tools", string(old.Tools), string(new.Tools))
		}
	}
	for _, tc := range []struct{ name, canonical, marker string }{
		{"pass", result, "sample value is blue"},
		{"partial", native("INCOMPLETE", "partial lines: red", true), "partial lines: red"},
		{"db", native("PASS", "rows: [{\"name\":\"Harmless\"}]", false), "Harmless"},
		{"cmd_failure", native("INCOMPLETE", "exit=2; invalid operand", false), "exit=2; invalid operand"},
		{"repair", `{"status":"REJECTED","error":{"code":"COLLECT_SCHEMA_INVALID","message":"missing path","action":"repair only path","retry_allowed":true},"validation":{"example":"read sample.txt"},"queued":false,"executed":false}`, "repair only path"},
		{"recall", `{"source":"native_collection_recall","status":"PASS","path":"sample.txt","range":"2:4","partial":true,"text":"exact lines"}`, "exact lines"},
	} {
		h := []HistoryItem{{Type: "function_call", CallID: "tool", Name: ucc.ToolName, Arguments: compact}, {Type: "function_call_output", CallID: "tool", Content: tc.canonical}}
		projected := CompactProviderHistory(h)[1].Content
		if projected == tc.canonical || !strings.Contains(projected, tc.marker) || h[1].Content != tc.canonical {
			t.Fatalf("wrong wire projection: %s", tc.name)
		}
		pair("input.result."+tc.name, legacy(tc.canonical), projected)
	}
	const longPath = "vscode_tasks_menu_go/internal/agentchat/collectionprogress/native_coverage.go"
	data, err := ucc.CompileRequest("read current:F1")
	if err != nil {
		t.Fatal(err)
	}
	data, err = ucc.ResolveActionPathsWithOptions(data, ucc.ResolveOptions{Current: func(ref string) (string, error) {
		if ref != "F1" {
			return "", fmt.Errorf("unexpected benchmark ref")
		}
		return longPath, nil
	}})
	if err != nil || !strings.Contains(string(data), longPath) {
		t.Fatal("known path did not resolve", err)
	}
	pair("output.known_path.operand", longPath, "current:F1")
}

func benchmarkJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func decodedBenchmarkWire(t *testing.T, body []byte) string {
	t.Helper()
	var wire struct {
		Instructions string
		Tools        json.RawMessage
		Input        []map[string]any
		Messages     []map[string]any
	}
	if err := json.Unmarshal(body, &wire); err != nil {
		t.Fatal(err)
	}
	parts := []string{wire.Instructions, string(wire.Tools)}
	add := func(v any) {
		if text, ok := v.(string); ok && text != "" {
			parts = append(parts, text)
		}
	}
	for _, item := range append(wire.Input, wire.Messages...) {
		for _, key := range []string{"content", "name", "arguments", "output"} {
			add(item[key])
		}
		if calls, ok := item["tool_calls"].([]any); ok {
			for _, call := range calls {
				if entry, ok := call.(map[string]any); ok {
					if f, ok := entry["function"].(map[string]any); ok {
						add(f["name"])
						add(f["arguments"])
					}
				}
			}
		}
	}
	return strings.Join(parts, "\n")
}


// Real serialized envelopes with matched multi-action synthetic report.
// Include requested source lines and repeated paths; no synthetic registry
// label is presented as a verified native receipt.
func TestUCPBenchmarkMultiActionReportWire(t *testing.T){
 schema,e:=os.ReadFile("../../../_patch_lib/docs/COLLECT_ACTION_SCHEMA.json");if e!=nil{t.Fatal(e)}
 const typed=`{"actions":[{"type":"file","path":"src/alpha.txt"},{"type":"file","path":"src/beta.txt"},{"type":"file","path":"src/gamma.txt"}]}`
 const program="dir S src\nread S/alpha.txt\nread S/beta.txt\nread S/gamma.txt"
 raw,e:=ucc.CompileRequest(program);if e!=nil{t.Fatal(e)}
 var a,b map[string]any
 if json.Unmarshal([]byte(typed),&a)!=nil||json.Unmarshal(raw,&b)!=nil||!reflect.DeepEqual(a["actions"],b["actions"]){t.Fatal("multi-action lowering changed intent",string(raw))}
 compact:=benchmarkJSON(t,map[string]string{"c":program})
 report:=strings.Join([]string{"src/alpha.txt\n1: alpha=blue\n2: dependency=common","src/beta.txt\n1: beta=red\n2: dependency=common","src/gamma.txt\n1: gamma=green\n2: dependency=common"},"\n\n")
 canonical:=benchmarkJSON(t,map[string]any{"source":"native_patch_tool_collect","status":"PASS","native_status":"PASS","evidence_verified":true,"text_excerpt":report,"text_excerpt_truncated":false,"project":map[string]string{"key":"benchmark","id":"4fb18d97-cbc2-433b-8234-538b32ed0189"},"run_id":"synthetic-fixture","result_zip":"artifacts/patch_tool_code_collections/CODE_COLLECTION_RESULT_fixture.zip"})
 build:=func(on bool,n int)[]byte{
  cfg:=RequestConfig{Model:"fixture",Instructions:CollectFirstInstructions,Mode:Stateless,EnableCollectionTool:true,EnableCompactCollectionTool:on,NativeCollectionContract:string(schema),MaxOutputTokens:2048}
  cfg.History=[]HistoryItem{{Type:"user",Content:"Inspect alpha, beta and gamma; preserve every source line."}}
  args:=typed;if on{args=compact}
  for i:=0;i<n;i++{
   id:=fmt.Sprintf("multi-%d",i)
   cfg.History=append(cfg.History,HistoryItem{Type:"function_call",CallID:id,Name:ucc.ToolName,Arguments:args},HistoryItem{Type:"function_call_output",CallID:id,Content:canonical})
  }
  cfg.Next=[]HistoryItem{{Type:"user",Content:"Report the exact three values."}}
  payload,e:=BuildResponsesRequest(cfg);if e!=nil{t.Fatal(e)}
  return payload
 }
 for _,n:=range []int{1,24}{
  for _,api:=range []string{"responses","chat_completions"}{
   old,new:=build(false,n),build(true,n)
   if api=="chat_completions"{old,e=BuildChatCompletionsRequest(old);if e!=nil{t.Fatal(e)};new,e=BuildChatCompletionsRequest(new);if e!=nil{t.Fatal(e)}}
   before,after:=decodedBenchmarkWire(t,old),decodedBenchmarkWire(t,new)
   for _,line:=range strings.Split(report,"\n"){if line!=""&&(strings.Count(before,line)<n||strings.Count(after,line)<n){t.Fatal("requested evidence lost",api,n,line)}}
   if os.Getenv("TASKDECK_UCP_TOKEN_CORPUS")=="1"{t.Logf("UCP_PAIR %s",benchmarkJSON(t,[]string{fmt.Sprintf("input.multi_action.%s.%d",api,n),before,after}))}
  }
 }
 if os.Getenv("TASKDECK_UCP_TOKEN_CORPUS")=="1"{t.Logf("UCP_PAIR %s",benchmarkJSON(t,[]string{"collect.args.multi_action",typed,compact}))}
}
