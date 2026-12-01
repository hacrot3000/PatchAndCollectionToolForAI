package server

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCompactUCEFeedbackPreservesLifecycleAndLineage(t *testing.T) {
	raw := `{"status":"FAIL","run_id":"verbose-run","project":{"key":"long-key","id":"long-id"},"mutation_state":"UNKNOWN","patch_queued":true,"patch_executed":true,"failure_reason":"post-patch test failed","uce_catalog":"F1 src/a.go full","uce_delta":"1 changed","package_sha256":"long-digest"}`
	got := agentCompactUCEProviderFeedback(raw)
	if len(got) >= len(raw) || strings.Contains(got, "verbose-run") || strings.Contains(got, "long-digest") {
		t.Fatalf("metadata not replaced: %s", got)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(got), &fields); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"s", "m", "q", "x", "e", "c", "v"} {
		if len(fields[key]) == 0 {
			t.Fatalf("missing %q: %s", key, got)
		}
	}
}
