package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	cp "bletonfc/vscode_tasks_menu/internal/agentchat/collectionprogress"
	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
	"bletonfc/vscode_tasks_menu/internal/agentrun"
	sessionpkg "bletonfc/vscode_tasks_menu/internal/session"
)

// Real native runtime and real Unified provider/approval/receipt pipeline.
// Only provider responses are scripted. No synthetic registry authority,
// native observation, post-state or ACK is injected.
func TestAgentRunUCESavedRegisterNativeRoundTrip(t *testing.T) {
	s, id, _, spec := providerToolRunFixture(t, "run-uce-native-register")
	t.Setenv("TASKDECK_EDIT_MODE", "uce")
	_, testFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("locate native runtime")
	}
	entry := filepath.Clean(filepath.Join(filepath.Dir(testFile), "..", "..", "..", "python_patch_entry.py"))
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TASKDECK_PATCH_RUNTIME", entry)
	t.Setenv("TASKDECK_PATCH_PYTHON", python)
	s.AgentCollectionCall = nil
	native := sessionpkg.NewManager(1 << 20)
	s.Sessions = native
	t.Cleanup(func() { native.Shutdown(2 * time.Second) })
	if err = os.WriteFile(filepath.Join(s.Workspace, "reuse-source.txt"), []byte("keep\nmove-me\nend\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(s.Workspace, "guard-sentinel.txt"), []byte("unchanged sentinel\n"), 0600); err != nil {
		t.Fatal(err)
	}
	spec, history := enableRunAutomationFixture(t, s, spec, true, false)
	var requests atomic.Int32
	var published atomic.Value
	registryForRun := func() (*uce.Registry, uce.RegistryScope, error) {
		inputs, e := s.ResolveAgentRunInputs(agentrun.WithPrincipalOwner(context.Background(), "local"), spec)
		if e != nil {
			return nil, uce.RegistryScope{}, e
		}
		return s.agentExecutionServer(inputs.ExecutionWorkspacePath).agentUCERegistry("local", id)
	}
	outputFor := func(payload []byte, id string) (map[string]json.RawMessage, error) {
		var wire struct {
			Input []struct {
				Type   string
				CallID string `json:"call_id"`
				Output string
			}
		}
		if err := json.Unmarshal(payload, &wire); err != nil {
			return nil, err
		}
		var out map[string]json.RawMessage
		count := 0
		for _, item := range wire.Input {
			if item.Type == "function_call_output" && item.CallID == id {
				count++
				if err := json.Unmarshal([]byte(item.Output), &out); err != nil {
					return nil, err
				}
			}
		}
		if count != 1 {
			return nil, fmt.Errorf("receipt %s count %d", id, count)
		}
		return out, nil
	}
	proposal := func(id, program string) (agentchat.ResponsesResult, error) {
		args, e := json.Marshal(map[string]string{"e": program})
		return agentchat.ResponsesResult{ResponseID: "response-" + id, Calls: []agentchat.FunctionCall{{CallID: id, Name: uce.ToolName, Arguments: string(args)}}}, e
	}
	s.AgentChatCall = func(_ context.Context, _ agentchat.ProviderConfig, _ string, payload []byte) (agentchat.ResponsesResult, error) {
		switch n := requests.Add(1); n {
		case 1:
			return agentchat.ResponsesResult{ResponseID: "sentinel-before", Calls: []agentchat.FunctionCall{{CallID: "sentinel-before", Name: "taskdeck_collect_workspace", Arguments: `{"c":"read guard-sentinel.txt 1:1"}`}}}, nil
		case 2:
			out, e := outputFor(payload, "sentinel-before")
			if e != nil {
				return agentchat.ResponsesResult{}, e
			}
			var status, text string
			_ = json.Unmarshal(out["s"], &status)
			_ = json.Unmarshal(out["t"], &text)
			if status != "PASS" || !strings.Contains(text, "unchanged sentinel") {
				return agentchat.ResponsesResult{}, fmt.Errorf("missing sentinel evidence before UCE")
			}
			return agentchat.ResponsesResult{ResponseID: "collect", Calls: []agentchat.FunctionCall{{CallID: "collect-source", Name: "taskdeck_collect_workspace", Arguments: `{"c":"file reuse-source.txt"}`}}}, nil
		case 3:
			out, e := outputFor(payload, "collect-source")
			if e != nil {
				return agentchat.ResponsesResult{}, e
			}
			var catalog string
			_ = json.Unmarshal(out["u"], &catalog)
			for _, line := range strings.Split(catalog, "\n") {
				fields := strings.Fields(line)
				if len(fields) >= 3 && fields[1] == "reuse-source.txt" && fields[2] == "full" {
					ref, ok := uce.ParseRef(fields[0])
					if !ok || ref.Kind != uce.RefFile {
						continue
					}
					return proposal("cut-keep", "cut "+ref.String()+":2 @h\npaste @h \"first-copy.txt\"\nkeep @h")
				}
			}
			return agentchat.ResponsesResult{}, fmt.Errorf("native source catalog missing full F: %q", catalog)
		case 4:
			out, e := outputFor(payload, "cut-keep")
			if e != nil {
				return agentchat.ResponsesResult{}, e
			}
			var status, p string
			_ = json.Unmarshal(out["s"], &status)
			_ = json.Unmarshal(out["p"], &p)
			ref, ok := uce.ParseRef(p)
			if status != "PASS" || !ok || ref.Kind != uce.RefProposal {
				return agentchat.ResponsesResult{}, fmt.Errorf("verified first P missing")
			}
			reg, scope, e := registryForRun()
			if e != nil {
				return agentchat.ResponsesResult{}, e
			}
			if _, e = reg.LoadPublishedRegisters(scope, ref); e == nil {
				return agentchat.ResponsesResult{}, fmt.Errorf("register published before ACK")
			}
			published.Store(p)
			// A subsequent proposal can be emitted in this response, but only the
			// actual committed ACK may make its saved source available to approval.
			return proposal("paste-saved", "paste "+p+" @h \"second-copy.txt\"")
		case 5:
			out, e := outputFor(payload, "paste-saved")
			if e != nil {
				return agentchat.ResponsesResult{}, e
			}
			var status string
			_ = json.Unmarshal(out["s"], &status)
			if status != "PASS" {
				return agentchat.ResponsesResult{}, fmt.Errorf("second native proof missing")
			}
			return agentchat.ResponsesResult{ResponseID: "sentinel-after", Calls: []agentchat.FunctionCall{{CallID: "sentinel-after", Name: "taskdeck_collect_workspace", Arguments: `{"c":"read guard-sentinel.txt 1:1"}`}}}, nil
		case 6:
			out, e := outputFor(payload, "sentinel-after")
			if e != nil {
				return agentchat.ResponsesResult{}, e
			}
			var status, text string
			_ = json.Unmarshal(out["s"], &status)
			_ = json.Unmarshal(out["t"], &text)
			if status != "PASS" || !strings.Contains(text, "unchanged sentinel") {
				return agentchat.ResponsesResult{}, fmt.Errorf("missing sentinel evidence after UCE")
			}
			return agentchat.ResponsesResult{ResponseID: "complete", Text: "Saved register reused and readback verified."}, nil
		default:
			return agentchat.ResponsesResult{}, fmt.Errorf("unexpected provider request %d", n)
		}
	}
	manager, err := s.agentRunManager("local")
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	if _, err = manager.Submit(spec, history); err != nil {
		t.Fatal(err)
	}
	store, err := s.agentChatStore()
	if err != nil {
		t.Fatal(err)
	}
	find := func(callID string) agentchat.ToolCallRecord {
		t.Helper()
		x, e := store.Get(id, "local")
		if e != nil {
			t.Fatal(e)
		}
		for _, c := range x.ToolCalls {
			if c.CallID == callID {
				return c
			}
		}
		t.Fatalf("missing native ledger %s", callID)
		return agentchat.ToolCallRecord{}
	}
	for _, callID := range []string{"cut-keep", "paste-saved"} {
		deadline := time.Now().Add(90 * time.Second)
		for time.Now().Before(deadline) {
			rec, _ := manager.Get(spec.RunID)
			if rec.Status == agentrun.WaitingTool && len(rec.History) > 0 && rec.History[len(rec.History)-1].CallID == callID {
				break
			}
			if rec.Status == agentrun.Failed {
				lastCall := ""
				if len(rec.History) > 0 {
					lastCall = rec.History[len(rec.History)-1].CallID
				}
				t.Fatalf("run failed: %s requests=%d last_call=%s history=%d", rec.LastError, requests.Load(), lastCall, len(rec.History))
			}
			time.Sleep(50 * time.Millisecond)
		}
		rec, _ := manager.Get(spec.RunID)
		if rec.Status != agentrun.WaitingTool || len(rec.History) == 0 || rec.History[len(rec.History)-1].CallID != callID {
			t.Fatalf("missing %s: %s %s", callID, rec.Status, rec.LastError)
		}
		if callID == "paste-saved" {
			ref, _ := uce.ParseRef(published.Load().(string))
			reg, scope, e := registryForRun()
			if e != nil {
				t.Fatal(e)
			}
			saved, e := reg.LoadPublishedRegisters(scope, ref)
			if e != nil || string(saved["@h"].Data) != "move-me\n" {
				t.Fatalf("register not published after ACK: %v", e)
			}
		}
		approve := func(confirm bool) int {
			w := invokeAI(t, func(w http.ResponseWriter, r *http.Request) {
				s.agentRunToolDecisionAPI(w, r, "local", spec.RunID, callID)
			}, http.MethodPost, "/api/agent/runs/"+spec.RunID+"/tools/"+callID+"/decision", map[string]any{"action": "approve", "confirm_execution": confirm})
			if confirm && w.Code != 200 {
				t.Fatalf("native UCE approval %s: %d %s", callID, w.Code, w.Body)
			}
			return w.Code
		}
		if approve(false) != 403 {
			t.Fatal("approval bypass")
		}
		approve(true)
		call := find(callID)
		deadline = time.Now().Add(90 * time.Second)
		var final sessionpkg.ProtocolItemState
		for time.Now().Before(deadline) {
			state, e := native.ProtocolState(call.PatchSessionID)
			if e == nil {
				for _, item := range state.Items {
					if item.Index == call.SelectedIndex && item.Name == filepath.Base(call.QueuePath) && (item.Status == "PASS" || item.Status == "FAIL" || item.Status == "PREFLIGHT_FAIL" || item.Status == "INCOMPLETE") {
						final = item
						break
					}
				}
			}
			if final.RunID != "" {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if final.Status != "PASS" || final.RC == nil || *final.RC != 0 || final.RunID == "" {
			t.Fatalf("native UCE failed %s: %+v", callID, final)
		}
		deadline = time.Now().Add(15 * time.Second)
		for s.agentNativePatchActive(call) && time.Now().Before(deadline) {
			time.Sleep(50 * time.Millisecond)
		}
		w := invokeAI(t, func(w http.ResponseWriter, r *http.Request) { s.agentRunToolContinueAPI(w, r, "local", spec.RunID) }, http.MethodPost, "/api/agent/runs/"+spec.RunID+"/tools/"+callID+"/continue", map[string]any{})
		if w.Code != 202 {
			t.Fatalf("reconcile %s: %d %s", callID, w.Code, w.Body)
		}
	}
	waitForAgentRunStatus(t, manager, spec.RunID, agentrun.Completed)
	if requests.Load() != 6 {
		t.Fatalf("unexpected provider requests: %d", requests.Load())
	}
	rec, found := manager.Get(spec.RunID)
	if !found {
		t.Fatal("completed run missing")
	}
	inputs, err := s.ResolveAgentRunInputs(agentrun.WithPrincipalOwner(context.Background(), "local"), rec.Spec)
	if err != nil {
		t.Fatal(err)
	}
	g, ok := readRunCollectionProgress("local", rec.Spec, inputs)
	if !ok || g.Counters.NativeReads != 3 || g.Counters.NewEvidence != 2 || g.Counters.UnknownEvidence != 1 || g.Counters.DuplicateEvidence != 0 || g.Coverage == nil || !g.Coverage.Evicted || len(g.Coverage.Entries) != 1 {
		t.Fatalf("UCE mutation retained historical coverage: %+v", g)
	}
	key, ok := cp.NewCoverageKey(g.Counters.Objective, "guard-sentinel.txt", uce.DigestString("unchanged sentinel\n"))
	if !ok || g.Coverage.Entries[0].Key != key {
		t.Fatal("post-UCE guard retained stale source coverage")
	}
	if g.Counters.VerifiedProgressEvents != 0 {
		t.Fatal("native execution fabricated task acceptance")
	}
	for path, want := range map[string]string{"reuse-source.txt": "keep\nend\n", "first-copy.txt": "move-me\n", "second-copy.txt": "move-me\n"} {
		data, e := os.ReadFile(filepath.Join(s.Workspace, path))
		if e != nil || string(data) != want {
			t.Fatalf("native result %s=%q %v", path, data, e)
		}
	}
	one, two := find("cut-keep"), find("paste-saved")
	if one.FeedbackStatus != "acknowledged" || two.FeedbackStatus != "acknowledged" || one.RunID == two.RunID {
		t.Fatalf("missing exact ACK or duplicate execution")
	}
}
