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
	"testing"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/agentchat/ucm"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestAgentChatCompactRecallProviderRoundTrip(t *testing.T) {
	t.Setenv("TASKDECK_EDIT_MODE", "uce")
	s, id := newAgentConversationFixture(t, "stateless")
	identity, err := patchtool.ReadProjectIdentity(s.Workspace)
	if err != nil {
		t.Fatal(err)
	}
	content := []byte("first line\nrecalled line\nthird line\n")
	digest := sha256.Sum256(content)
	collectionID := "roundtrip-collection"
	scope := agentUCMScope(s.Workspace, identity, "local", id, "")
	ucmStore, err := ucm.OpenStore(s.Workspace)
	if err != nil {
		t.Fatal(err)
	}
	handles, err := ucmStore.Publish(scope, ucm.Evidence{CollectionID: collectionID, ReceiptID: hex.EncodeToString(digest[:]), Status: "PASS", ProjectKey: identity.Key, ProjectID: identity.ID, Files: []ucm.EvidenceFile{{Path: "src/a.go", SHA256: hex.EncodeToString(digest[:]), Size: int64(len(content)), SourceAction: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	var collectionRef string
	for _, handle := range handles {
		if handle.Kind == ucm.RefCollection {
			collectionRef = handle.Ref
		}
	}
	archiveDir := filepath.Join(s.Workspace, "artifacts", "patch_tool_code_collections")
	if err := os.MkdirAll(archiveDir, 0700); err != nil {
		t.Fatal(err)
	}
	buf := new(bytes.Buffer)
	zw := zip.NewWriter(buf)
	manifest, _ := json.Marshal(map[string]any{"request_id": collectionID, "collection_status": "PASS", "project_identity": identity, "files": []map[string]any{{"path": "src/a.go", "archive_path": "sources/a.go", "sha256": hex.EncodeToString(digest[:])}}})
	mw, _ := zw.Create("COLLECTION_MANIFEST.json")
	_, _ = mw.Write(manifest)
	sw, _ := zw.Create("sources/a.go")
	_, _ = sw.Write(content)
	_ = zw.Close()
	if err := os.WriteFile(filepath.Join(archiveDir, "CODE_COLLECTION_RESULT_roundtrip.zip"), buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	calls, nativeRuns := 0, 0
	s.AgentCollectionCall = func(string, patchtool.ProjectIdentity, []byte) string { nativeRuns++; return "{}" }
	s.AgentChatCall = func(_ context.Context, _ agentchat.ProviderConfig, _ string, payload []byte) (agentchat.ResponsesResult, error) {
		calls++
		if calls == 1 {
			return agentchat.ResponsesResult{ResponseID: "recall-request", Calls: []agentchat.FunctionCall{{CallID: "recall-1", Name: "taskdeck_collect_workspace", Arguments: `{"c":"recall ` + collectionRef + ` src/a.go 2:2"}`}}}, nil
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
			if item.Type == "function_call_output" && strings.Contains(item.Output, "recalled line") {
				return agentchat.ResponsesResult{ResponseID: "recall-answer", Text: "Recalled the requested line."}, nil
			}
		}
		t.Fatalf("scoped recall output missing: %+v", request.Input)
		return agentchat.ResponsesResult{}, nil
	}
	w := invokeAI(t, s.agentChatSessionItemAPI, "POST", "/api/agent/sessions/"+id+"/messages", map[string]any{"message": "Read the requested earlier source line", "confirm_external": true, "expected_revision": 1})
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Recalled the requested line.") || calls != 2 || nativeRuns != 0 {
		t.Fatalf("recall round-trip failed: code=%d calls=%d native=%d body=%s", w.Code, calls, nativeRuns, w.Body)
	}
}
