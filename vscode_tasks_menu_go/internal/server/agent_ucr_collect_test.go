package server

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"

	"bletonfc/vscode_tasks_menu/internal/agentchat/ucr"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestAgentUCRAugmentObservation(t *testing.T) {
	t.Setenv("TASKDECK_EDIT_MODE", "uce")
	root := t.TempDir()
	id := patchtool.ProjectIdentity{Key: "K", ID: "4fb18d97-cbc2-433b-8234-538b32ed0189"}
	zipRel, _ := writeAgentNativeCollectionArtifacts(t, root, "CODE_COLLECTION_RESULT_ucr", "PASS", id)
	body, _ := json.Marshal(map[string]any{"status": "PASS", "evidence_verified": true, "result_zip": zipRel})
	out := agentUCRAugmentObservation(root, id, string(body), "")
	var probe map[string]any
	if err := json.Unmarshal([]byte(out), &probe); err != nil || probe["ucr_compact"] != nil || probe["ucr_reference_error"] == nil {
		t.Fatalf("unbound receipt must not publish references: %s", out)
	}
	if probe["result_zip"] != zipRel {
		t.Fatal("unbound receipt lost the native locator")
	}
}

func TestAgentUCRRecallFromZip(t *testing.T) {
	root := t.TempDir()
	id := patchtool.ProjectIdentity{Key: "K", ID: "4fb18d97-cbc2-433b-8234-538b32ed0189"}
	content := []byte("alpha\nbeta\n")
	sum := sha256.Sum256(content)
	buf := new(bytes.Buffer)
	zw := zip.NewWriter(buf)
	mf, _ := json.Marshal(map[string]any{
		"collection_status": "PASS",
		"project_identity":  id,
		"files":             []map[string]any{{"path": "a.txt", "archive_path": "sources/a.txt", "sha256": hex.EncodeToString(sum[:])}},
	})
	w, _ := zw.Create("COLLECTION_MANIFEST.json")
	_, _ = w.Write(mf)
	fw, _ := zw.Create("sources/a.txt")
	_, _ = fw.Write(content)
	_ = zw.Close()
	zipRel, _ := writeAgentNativeCollectionArtifactsFromZip(t, root, "CODE_COLLECTION_RESULT_recall", buf.Bytes())
	out, partial, err := agentUCRRecallFromZip(root, zipRel, id, ucr.RecallRequest{Path: "a.txt", Start: 2, End: 2, MaxBytes: 4096})
	if err != nil || partial || out != "beta" {
		t.Fatalf("recall=%q partial=%v err=%v", out, partial, err)
	}
}

func writeAgentNativeCollectionArtifactsFromZip(t *testing.T, root, stem string, zipBytes []byte) (string, error) {
	t.Helper()
	dir := root + "/artifacts/patch_tool_code_collections"
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/"+stem+".zip", zipBytes, 0600); err != nil {
		t.Fatal(err)
	}
	return "artifacts/patch_tool_code_collections/" + stem + ".zip", nil
}
