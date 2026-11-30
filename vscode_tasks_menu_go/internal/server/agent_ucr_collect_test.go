package server

import (
	"encoding/json"
	"strings"
	"testing"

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
	if err := json.Unmarshal([]byte(out), &probe); err != nil || probe["ucr_compact"] == nil {
		t.Fatalf("missing ucr_compact: %s", out)
	}
	if !strings.Contains(probe["ucr_compact"].(string), "C ") {
		t.Fatalf("unexpected compact: %+v", probe["ucr_compact"])
	}
}
