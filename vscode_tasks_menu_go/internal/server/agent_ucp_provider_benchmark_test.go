package server

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/agentchat/ucc"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
	"bletonfc/vscode_tasks_menu/internal/secretstore"
)

// TestUCPProviderPairedBenchmark sends only its synthetic fixture to the
// explicitly selected saved provider. It never dispatches a model action.
func TestUCPProviderPairedBenchmark(t *testing.T) {
	if os.Getenv("TASKDECK_UCP_SEND_SYNTHETIC") != "1" {
		t.Skip("owner opt-in required; no provider contacted")
	}
	workspace, providerID, modelID := os.Getenv("TASKDECK_UCP_CONFIG_WORKSPACE"), os.Getenv("TASKDECK_UCP_PROVIDER"), os.Getenv("TASKDECK_UCP_MODEL")
	if !filepath.IsAbs(workspace) || providerID == "" || modelID == "" {
		t.Fatal("set TASKDECK_UCP_CONFIG_WORKSPACE (absolute), TASKDECK_UCP_PROVIDER and TASKDECK_UCP_MODEL")
	}
	secrets, err := secretstore.NewDefaultFileStore()
	if err != nil {
		t.Fatal("saved secret store unavailable")
	}
	s := &Server{Workspace: workspace, ConnectionSecrets: secrets}
	store, err := s.agentChatProviders()
	if err != nil {
		t.Fatal("saved provider configuration unavailable")
	}
	provider, err := store.Get("local", providerID)
	if err != nil {
		t.Fatal("saved provider not found")
	}
	model, ok := provider.FindModel(modelID)
	if !ok || !model.ToolCalling {
		t.Fatal("select a saved tool-capable model")
	}
	key, err := secrets.Get(agentProviderSecretID(workspace, "local", providerID))
	if err != nil || len(key) == 0 {
		t.Fatal("saved provider credential unavailable")
	}
	schema, err := os.ReadFile("../../../_patch_lib/docs/COLLECT_ACTION_SCHEMA.json")
	if err != nil {
		t.Fatal(err)
	}
	const answer = "violet-624"
	const filename = "sample.txt"
	fixture := filepath.Join(t.TempDir(), filename)
	if err := os.WriteFile(fixture, []byte(answer+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	limit := 2048
	if model.MaxOutputTokens > 0 && model.MaxOutputTokens < limit {
		limit = model.MaxOutputTokens
	}
	identity := patchtool.ProjectIdentity{Key: "benchmark", ID: "4fb18d97-cbc2-433b-8234-538b32ed0189"}
	t.Logf("saved model=%s api=%s effort=%q max_output=%d; one synthetic read and exact final answer", model.ID, provider.APIType, model.DefaultReasoningEffort, limit)
	for _, arm := range []struct {
		name    string
		compact bool
	}{{"typed", false}, {"compact", true}, {"compact_replay", true}, {"typed_replay", false}} {
		t.Run(arm.name, func(t *testing.T) {
			mode := "legacy"
			if arm.compact {
				mode = "uce"
			}
			t.Setenv("TASKDECK_EDIT_MODE", mode)
			started := time.Now()
			usage := &ucpBenchmarkUsage{api: provider.APIType}
			ctx, cancel := context.WithTimeout(agentchat.WithDiagnosticSink(context.Background(), usage), 3*time.Minute)
			defer cancel()
			cfg := agentchat.RequestConfig{Model: model.ID, ReasoningEffort: model.DefaultReasoningEffort, Mode: agentchat.Stateless, EnableCollectionTool: true, EnableCompactCollectionTool: arm.compact, NativeCollectionContract: string(schema), MaxOutputTokens: limit,
				Instructions: "Read the requested synthetic fixture using taskdeck_collect_workspace. After the result, reply with the exact value only. No other tools or commands."}
			cfg.Next = []agentchat.HistoryItem{{Type: "user", Content: "Read sample.txt. Return its value only."}}
			calls, repairs, argumentBytes := 0, 0, 0
			read := false
			correct := false
			defer func() {
				t.Logf("calls=%d repairs=%d generated_arg_bytes=%d elapsed_ms=%d correct=%t", calls, repairs, argumentBytes, time.Since(started).Milliseconds(), correct)
				totals := map[string]*int{}
				for _, name := range []string{"input", "cached_input", "output", "reasoning_in_output", "total_reported"} {
					totals[name] = nil
					sum, known := 0, len(usage.rows) == calls && calls > 0
					for _, row := range usage.rows {
						if row[name] == nil {
							known = false
							break
						}
						sum += *row[name]
					}
					if known {
						totals[name] = &sum
					}
				}
				if in, out := totals["input"], totals["output"]; in != nil && out != nil {
					total := *in + *out
					totals["input_plus_output"] = &total
				}
				b, _ := json.Marshal(totals)
				t.Logf("task usage=%s", b)
				for i, row := range usage.rows {
					b, _ := json.Marshal(row)
					t.Logf("call=%d usage=%s", i+1, b)
				}
			}()
			for calls < 4 {
				wire, err := agentchat.BuildResponsesRequest(cfg)
				if err != nil {
					t.Fatal("fixture wire build rejected")
				}
				calls++
				result, err := s.agentChatCall(ctx, provider, string(key), wire)
				if err != nil {
					t.Fatal("provider call failed; no response body or credential logged, no automatic retry")
				}
				if len(result.Calls) == 0 {
					final, err := os.ReadFile(fixture)
					correct = read && strings.TrimSpace(result.Text) == answer && err == nil && string(final) == answer+"\n"
					if !correct {
						t.Fatal("exact answer or unchanged fixture check failed")
					}
					return
				}
				if len(result.Calls) != 1 || result.Calls[0].Name != ucc.ToolName || read {
					t.Fatal("unexpected tool call; not executed")
				}
				call := result.Calls[0]
				argumentBytes += len(call.Arguments)
				request, validationErr := agentNativeCollectionRequest(call.Arguments, identity, false)
				var body struct{ Actions []map[string]any }
				valid := validationErr == nil && json.Unmarshal(request, &body) == nil && len(body.Actions) == 1 && len(body.Actions[0]) == 2 && body.Actions[0]["type"] == "file" && body.Actions[0]["path"] == filename
				var envelope map[string]json.RawMessage
				valid = valid && json.Unmarshal([]byte(call.Arguments), &envelope) == nil && len(envelope) == 1 && (arm.compact && len(envelope["c"]) != 0 || !arm.compact && len(envelope["actions"]) != 0)
				observation := runCollectionDiagnostic("INVALID_COLLECTION_REQUEST", "Read exactly sample.txt with one file action, no other keys.", true)
				if valid {
					read = true
					output := map[string]any{"source": "native_patch_tool_collect", "status": "PASS", "native_status": "PASS", "evidence_verified": true, "text_excerpt": answer, "text_excerpt_truncated": false, "project": identity, "run_id": "synthetic-fixed-receipt"}
					b, _ := json.Marshal(output)
					observation = string(b)
				} else {
					repairs++
				}
				cfg.History = append(cfg.History, cfg.Next...)
				cfg.History = append(cfg.History, agentchat.HistoryItem{Type: "function_call", CallID: call.CallID, Name: call.Name, Arguments: call.Arguments})
				cfg.Next = []agentchat.HistoryItem{{Type: "function_call_output", CallID: call.CallID, Content: observation}}
			}
			t.Fatal("synthetic benchmark exhausted its four-call limit")
		})
	}
}

type ucpBenchmarkUsage struct {
	api  string
	rows []map[string]*int
}

func (u *ucpBenchmarkUsage) RecordProviderDiagnostic(event agentchat.DiagnosticEvent) {
	if event.Event != "http.response" {
		return
	}
	var body struct {
		Usage struct {
			Input        *int `json:"input_tokens"`
			Output       *int `json:"output_tokens"`
			Prompt       *int `json:"prompt_tokens"`
			Completion   *int `json:"completion_tokens"`
			InputDetails struct {
				Cached *int `json:"cached_tokens"`
			} `json:"input_tokens_details"`
			PromptDetails struct {
				Cached *int `json:"cached_tokens"`
			} `json:"prompt_tokens_details"`
			OutputDetails struct {
				Reasoning *int `json:"reasoning_tokens"`
			} `json:"output_tokens_details"`
			CompletionDetails struct {
				Reasoning *int `json:"reasoning_tokens"`
			} `json:"completion_tokens_details"`
			Total *int `json:"total_tokens"`
		} `json:"usage"`
	}
	if event.Truncated || json.Unmarshal(event.ResponseBody, &body) != nil {
		u.rows = append(u.rows, nil)
		return
	}
	v := body.Usage
	row := map[string]*int{"input": v.Input, "cached_input": v.InputDetails.Cached, "output": v.Output, "reasoning_in_output": v.OutputDetails.Reasoning, "total_reported": v.Total}
	if u.api == "chat_completions" {
		row["input"], row["cached_input"], row["output"], row["reasoning_in_output"] = v.Prompt, v.PromptDetails.Cached, v.Completion, v.CompletionDetails.Reasoning
	}
	u.rows = append(u.rows, row)
}
