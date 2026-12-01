package server

import (
	"encoding/json"
	"strings"
	"testing"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
)

func expectedAgentProviderToolOutput(toolName, canonical string) string {
	switch toolName {
	case "taskdeck_collect_workspace":
		if projected, ok := agentchat.CompactNativeCollectionObservation(canonical); ok {
			return projected
		}
	case "taskdeck_edit":
		if projected, ok := agentchat.CompactUCEFeedback(canonical); ok {
			return projected
		}
	}
	return canonical
}

func TestCompactNativeCollectionObservationReplacesMetadata(t *testing.T) {
	raw := `{"source":"native_patch_tool_collect","status":"INCOMPLETE","native_status":"PASS","evidence_verified":true,"partial_evidence_available":true,"project":{"key":"long-project","id":"long-uuid"},"run_id":"long-run-id","result_zip":"artifacts/private.zip","text_excerpt":"requested source line","text_excerpt_truncated":true,"continuation":"narrow the next read","ai_tool_sync":{"documents":{"DATABASE_SELECT_ACTIVE_BUILDER.md":{"content":"long doc"}}},"ucr_compact":"C C1 PARTIAL","uce_catalog":"F1=src/a.go"}`
	got, ok := agentCompactNativeCollectionObservation(raw)
	if !ok {
		t.Fatal("expected native observation projection")
	}
	if len(got) >= len(raw) || strings.Contains(got, "long-project") || strings.Contains(got, "private.zip") || strings.Contains(got, "long doc") {
		t.Fatalf("verbose metadata was not replaced: %s", got)
	}
	var projection map[string]json.RawMessage
	if err := json.Unmarshal([]byte(got), &projection); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"s", "v", "p", "t", "x", "w", "c", "u"} {
		if len(projection[key]) == 0 {
			t.Fatalf("projection lost %q: %s", key, got)
		}
	}
	if _, ok := agentCompactNativeCollectionObservation(`{"status":"PASS"}`); ok {
		t.Fatal("non-native output should not be treated as a native receipt")
	}
}

func TestCompactProviderHistoryDoesNotMutateCanonicalHistory(t *testing.T) {
	content := `{"source":"native_patch_tool_collect","status":"PASS","evidence_verified":true,"text_excerpt":"source"}`
	canonical := []agentchat.HistoryItem{{Type: "function_call_output", CallID: "call", Content: content}}
	projected := agentCompactProviderHistory(canonical)
	if canonical[0].Content != content {
		t.Fatal("canonical receipt was mutated")
	}
	if projected[0].Content == content || !strings.Contains(projected[0].Content, `"t":"source"`) {
		t.Fatalf("unexpected provider history: %s", projected[0].Content)
	}
}
