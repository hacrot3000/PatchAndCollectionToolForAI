package server

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/agentchat/ucm"
	"bletonfc/vscode_tasks_menu/internal/agentrun"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestAgentRunCompactRecallProviderRoundTrip(t *testing.T) {
	t.Setenv("TASKDECK_EDIT_MODE", "uce")
	s, _, _, spec := providerToolRunFixture(t, "run-compact-recall")
	spec, history := enableRunAutomationFixture(t, s, spec, true, false)
	identity, err := patchtool.ReadProjectIdentity(s.Workspace)
	if err != nil {
		t.Fatal(err)
	}
	content := []byte("before\nrun recalled line\nafter\n")
	digest := sha256.Sum256(content)
	collectionID := "run-recall-collection"
	scope := agentUCMScope(s.Workspace, identity, "local", spec.ConversationID, spec.RunID)
	registry, err := ucm.OpenStore(s.Workspace)
	if err != nil {
		t.Fatal(err)
	}
	handles, err := registry.Publish(scope, ucm.Evidence{CollectionID: collectionID, ReceiptID: hex.EncodeToString(digest[:]), Status: "PASS", ProjectKey: identity.Key, ProjectID: identity.ID,
		Files: []ucm.EvidenceFile{{Path: "src/run.go", SHA256: hex.EncodeToString(digest[:]), Size: int64(len(content)), SourceAction: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	var cRef string
	for _, h := range handles {
		if h.Kind == ucm.RefCollection {
			cRef = h.Ref
		}
	}
	archiveDir := filepath.Join(s.Workspace, "artifacts", "patch_tool_code_collections")
	if err := os.MkdirAll(archiveDir, 0700); err != nil {
		t.Fatal(err)
	}
	buf := new(bytes.Buffer)
	zw := zip.NewWriter(buf)
	manifest, _ := json.Marshal(map[string]any{"request_id": collectionID, "collection_status": "PASS", "project_identity": identity,
		"files": []map[string]any{{"path": "src/run.go", "archive_path": "sources/run.go", "sha256": hex.EncodeToString(digest[:])}}})
	mw, _ := zw.Create("COLLECTION_MANIFEST.json")
	_, _ = mw.Write(manifest)
	sw, _ := zw.Create("sources/run.go")
	_, _ = sw.Write(content)
	_ = zw.Close()
	if err := os.WriteFile(filepath.Join(archiveDir, "CODE_COLLECTION_RESULT_run_recall.zip"), buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	var calls, nativeReads atomic.Int32
	s.AgentCollectionCall = func(string, patchtool.ProjectIdentity, []byte) string { nativeReads.Add(1); return `{}` }
	s.AgentChatCall = func(_ context.Context, provider agentchat.ProviderConfig, _ string, payload []byte) (agentchat.ResponsesResult, error) {
		if provider.ID != spec.ProviderID {
			t.Errorf("provider changed during recall: %s", provider.ID)
		}
		if calls.Add(1) == 1 {
			return agentchat.ResponsesResult{ResponseID: "run-recall-request", Calls: []agentchat.FunctionCall{{CallID: "run-recall-1", Name: "taskdeck_collect_workspace", Arguments: `{"c":"recall ` + cRef + ` src/run.go 2:2"}`}}}, nil
		}
		var request struct {
			Input []struct {
				Type   string `json:"type"`
				Output string `json:"output"`
			} `json:"input"`
		}
		if err := json.Unmarshal(payload, &request); err != nil {
			t.Fatal(err)
		}
		for _, item := range request.Input {
			if item.Type == "function_call_output" && strings.Contains(item.Output, "run recalled line") {
				return agentchat.ResponsesResult{ResponseID: "run-recall-answer", Text: "Unified recall complete."}, nil
			}
		}
		t.Fatalf("unified provider payload omitted recalled bytes: %+v", request.Input)
		return agentchat.ResponsesResult{}, nil
	}
	manager, err := s.agentRunManager("local")
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	if _, err := manager.Submit(spec, history); err != nil {
		t.Fatal(err)
	}
	waitForAgentRunStatus(t, manager, spec.RunID, agentrun.Completed)
	record, found := manager.Get(spec.RunID)
	if !found {
		t.Fatal("run record unavailable")
	}
	if calls.Load() != 2 || nativeReads.Load() != 0 || record.Attempt != 2 {
		t.Fatalf("unified recall did not continue without rereading workspace: calls=%d native=%d attempt=%d", calls.Load(), nativeReads.Load(), record.Attempt)
	}
}
