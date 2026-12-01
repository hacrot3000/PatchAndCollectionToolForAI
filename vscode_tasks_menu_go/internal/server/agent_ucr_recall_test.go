package server

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"bletonfc/vscode_tasks_menu/internal/agentchat/ucm"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestParseCompactRecall(t *testing.T) {
	req, isRecall, err := agentParseCompactRecall(`{"c":"recall C1 src/a.go 2:4"}`)
	if err != nil || !isRecall || req.Collection != "C1" || req.Path != "src/a.go" || req.Start != 2 || req.End != 4 {
		t.Fatalf("request=%+v recall=%v err=%v", req, isRecall, err)
	}
	if _, isRecall, err := agentParseCompactRecall(`{"c":"recall C1 src/a.go 1:900"}`); !isRecall || err == nil {
		t.Fatal("oversized recall interval accepted")
	}
}

func TestAgentUCRRecallByScopedCollectionHandle(t *testing.T) {
	root := t.TempDir()
	identity := patchtool.ProjectIdentity{Key: "K", ID: "4fb18d97-cbc2-433b-8234-538b32ed0189"}
	scope := ucm.Scope{Owner: "local", Workspace: root, SessionID: "session", ProjectKey: identity.Key, ProjectID: identity.ID}
	content := []byte("first\nsecond\nthird\n")
	digest := sha256.Sum256(content)
	collectionID := "native-collect-17"
	evidence := ucm.Evidence{
		CollectionID: collectionID, ReceiptID: hex.EncodeToString(digest[:]), Status: "PASS",
		ProjectKey: identity.Key, ProjectID: identity.ID,
		Files: []ucm.EvidenceFile{{Path: "src/a.go", SHA256: hex.EncodeToString(digest[:]), Size: int64(len(content)), SourceAction: 1}},
	}
	store, err := ucm.OpenStore(root)
	if err != nil {
		t.Fatal(err)
	}
	handles, err := store.Publish(scope, evidence)
	if err != nil {
		t.Fatal(err)
	}
	var collection string
	for _, handle := range handles {
		if handle.Kind == ucm.RefCollection {
			collection = handle.Ref
		}
	}
	archive := filepath.Join(root, "artifacts", "patch_tool_code_collections", "CODE_COLLECTION_RESULT_fixture.zip")
	if err := os.MkdirAll(filepath.Dir(archive), 0700); err != nil {
		t.Fatal(err)
	}
	buf := new(bytes.Buffer)
	zw := zip.NewWriter(buf)
	manifest, _ := json.Marshal(map[string]any{
		"request_id": collectionID, "collection_status": "PASS", "project_identity": identity,
		"files": []map[string]any{{"path": "src/a.go", "archive_path": "sources/a.go", "sha256": hex.EncodeToString(digest[:])}},
	})
	mf, _ := zw.Create("COLLECTION_MANIFEST.json")
	_, _ = mf.Write(manifest)
	file, _ := zw.Create("sources/a.go")
	_, _ = file.Write(content)
	_ = zw.Close()
	if err := os.WriteFile(archive, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	got, partial, err := agentUCRRecallByHandle(root, identity, scope, agentUCRRecallRequest{Collection: collection, Path: "src/a.go", Start: 2, End: 2})
	if err != nil || partial || got != "second" {
		t.Fatalf("recall=%q partial=%v err=%v", got, partial, err)
	}
	otherScope := scope
	otherScope.SessionID = "other-session"
	if _, _, err := agentUCRRecallByHandle(root, identity, otherScope, agentUCRRecallRequest{Collection: collection, Path: "src/a.go", Start: 1, End: 1}); err == nil {
		t.Fatal("cross-session collection recall accepted")
	}
}
