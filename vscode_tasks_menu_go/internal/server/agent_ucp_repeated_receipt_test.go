package server

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/agentchat/ucm"
	"bletonfc/vscode_tasks_menu/internal/agentrun"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
	sessionpkg "bletonfc/vscode_tasks_menu/internal/session"
)

func TestUCPRepeatedNativeReceipt(t *testing.T) {
	for _, unified := range []bool{false, true} {
		name := "legacy"
		if unified {
			name = "unified"
		}
		t.Run(name, func(t *testing.T) { testUCPRepeatedNativeReceipt(t, unified) })
	}
}

func testUCPRepeatedNativeReceipt(t *testing.T, unified bool) {
	var s *Server
	var id string
	var spec agentchat.RunSpec
	var history []agentchat.HistoryItem
	if unified {
		s, id, _, spec = providerToolRunFixture(t, "repeated-native")
		spec, history = enableRunAutomationFixture(t, s, spec, true, false)
	} else {
		s, id = newAgentConversationFixture(t, "stateless")
	}
	t.Setenv("TASKDECK_EDIT_MODE", "uce")
	entry, err := filepath.Abs("../../../python_patch_entry.py")
	if err != nil {
		t.Fatal(err)
	}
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
	writeRevision := func(revision string) error {
		return os.WriteFile(filepath.Join(s.Workspace, "sample.txt"), []byte(revision+"\n"), 0600)
	}
	if err := writeRevision("revision alpha"); err != nil {
		t.Fatal(err)
	}
	var round int
	var f1, f2 string
	fileRef := regexp.MustCompile(`\b(Fn[0-9a-z]+) sample\.txt\b`)
	findFileRef := func(raw string) string {
		var receipt struct{ U string }
		_ = json.Unmarshal([]byte(raw), &receipt)
		match := fileRef.FindStringSubmatch(receipt.U)
		if len(match) != 2 {
			t.Errorf("missing immutable file ref: %s", raw)
			return "F0"
		}
		return match[1]
	}
	s.AgentChatCall = func(_ context.Context, _ agentchat.ProviderConfig, _ string, payload []byte) (agentchat.ResponsesResult, error) {
		round++
		var req struct {
			Input []struct{ Type, Output string }
		}
		if err := json.Unmarshal(payload, &req); err != nil {
			return agentchat.ResponsesResult{}, err
		}
		latest := ""
		for _, item := range req.Input {
			if item.Type == "function_call_output" {
				latest = item.Output
			}
		}
		args := `{"c":"pack\n sample.txt\nend\nread sample.txt"}`
		switch round {
		case 1:
		case 2:
			f1 = findFileRef(latest)
			if !strings.Contains(latest, "revision alpha") {
				t.Errorf("first read: %s", latest)
			}
			if err := writeRevision("revision beta"); err != nil {
				return agentchat.ResponsesResult{}, err
			}
		case 3:
			f2 = findFileRef(latest)
			if f1 == f2 {
				t.Error("source revisions shared an immutable F ref")
			}
			if !strings.Contains(latest, "revision beta") || strings.Contains(latest, "revision alpha") {
				t.Errorf("second read: %s", latest)
			}
			args = `{"c":"recall C1 sample.txt 1:1"}`
		case 4:
			if !strings.Contains(latest, "revision alpha") || strings.Contains(latest, "revision beta") {
				t.Errorf("C1 did not retain alpha: %s", latest)
			}
			args = `{"c":"recall C2 sample.txt 1:1"}`
		case 5:
			if !strings.Contains(latest, "revision beta") || strings.Contains(latest, "revision alpha") {
				t.Errorf("C2 did not retain beta: %s", latest)
			}
			args = `{"c":"recall L2 1:20"}`
		case 6:
			if !strings.Contains(latest, "revision alpha") || strings.Contains(latest, "revision beta") {
				t.Errorf("L2 did not retain alpha: %s", latest)
			}
			args = `{"c":"recall L4 1:20"}`
		case 7:
			if !strings.Contains(latest, "revision beta") || strings.Contains(latest, "revision alpha") {
				t.Errorf("L4 did not retain beta: %s", latest)
			}
			args = fmt.Sprintf(`{"c":"recall %s 1:1"}`, f1)
		case 8:
			if !strings.Contains(latest, "revision alpha") || strings.Contains(latest, "revision beta") {
				t.Errorf("F1 did not retain alpha: %s", latest)
			}
			args = fmt.Sprintf(`{"c":"recall %s 1:1"}`, f2)
		case 9:
			if !strings.Contains(latest, "revision beta") || strings.Contains(latest, "revision alpha") {
				t.Errorf("F2 did not retain beta: %s", latest)
			}
			args = `{"c":"pack D1/sample.txt\nread D1/sample.txt","limits":{"max_files":2}}`
		case 10:
			if !strings.Contains(latest, "revision beta") || !strings.Contains(latest, "C3 ") {
				t.Errorf("alias/limit variant did not publish a new receipt: %s", latest)
			}
			return agentchat.ResponsesResult{ResponseID: "done", Text: "Two receipts recalled."}, nil
		default:
			return agentchat.ResponsesResult{}, fmt.Errorf("unexpected provider call %d", round)
		}
		return agentchat.ResponsesResult{ResponseID: fmt.Sprintf("response-%d", round), Calls: []agentchat.FunctionCall{{Name: "taskdeck_collect_workspace", CallID: fmt.Sprintf("call-%d", round), Arguments: args}}}, nil
	}
	if unified {
		manager, err := s.agentRunManager("local")
		if err != nil {
			t.Fatal(err)
		}
		defer manager.Close()
		if _, err := manager.Submit(spec, history); err != nil {
			t.Fatal(err)
		}
		for deadline := time.Now().Add(15 * time.Second); ; {
			record, _ := manager.Get(spec.RunID)
			if record.Status == agentrun.Completed {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("Unified native/provider loop did not complete: %s", record.Status)
			}
			time.Sleep(10 * time.Millisecond)
		}
	} else {
		endpoint := "/api/agent/sessions/" + id + "/messages"
		payload := map[string]any{"message": "Read twice and recall both revisions", "confirm_external": true, "expected_revision": 1, "request_id": "repeated-collect-fixture"}
		w := invokeAI(t, s.agentChatSessionItemAPI, "POST", endpoint, payload)
		if w.Code != 200 || !strings.Contains(w.Body.String(), "Two receipts recalled.") {
			t.Fatalf("provider loop HTTP %d: %s", w.Code, w.Body)
		}
		w = invokeAI(t, s.agentChatSessionItemAPI, "POST", endpoint, payload)
		if w.Code != 200 || round != 10 {
			t.Fatalf("same admitted send replayed provider/native work: HTTP %d, %d calls", w.Code, round)
		}
	}
	identity, err := patchtool.ReadProjectIdentity(s.Workspace)
	if err != nil {
		t.Fatal(err)
	}
	scope := agentUCMScope(s.Workspace, identity, "local", id, spec.RunID)
	reopened, err := ucm.NewStore(s.Workspace)
	if err != nil {
		t.Fatal(err)
	}
	first, err := reopened.LookupHandle(scope, "C1")
	if err != nil {
		t.Fatal(err)
	}
	second, err := reopened.LookupHandle(scope, "C2")
	if err != nil || first.ArtifactPath == "" || second.ArtifactPath == "" || first.ArtifactPath == second.ArtifactPath || first.CollectionID == second.CollectionID || first.SHA256 == second.SHA256 {
		t.Fatalf("reopened bindings are not exact and distinct: %v", err)
	}
	foreign := scope
	foreign.SessionID = "other-conversation"
	for _, ref := range []string{"C1", "C2", "L2", "L4"} {
		if _, err := reopened.LookupHandle(foreign, ref); err == nil {
			t.Fatalf("foreign conversation resolved %s", ref)
		}
	}
	if _, _, err := s.agentUCRRecallUCE("local", foreign.SessionID, agentUCRRecallRequest{Ref: f1, Start: 1, End: 1}); err == nil {
		t.Fatal("foreign conversation recalled F evidence")
	}
	archive := filepath.Join(s.Workspace, first.ArtifactPath)
	bytes, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(archive, append(bytes, []byte("replacement")...), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := agentUCRRecallByHandle(s.Workspace, identity, scope, agentUCRRecallRequest{Collection: "C1", Path: "sample.txt", Start: 1, End: 1}); err == nil || !strings.Contains(err.Error(), "digest mismatch") {
		t.Fatalf("recall accepted an altered archive with the original invocation: %v", err)
	}
}
