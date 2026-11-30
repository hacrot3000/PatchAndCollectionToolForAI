package server

import (
	"strings"
	"testing"
)

func TestUCECompactFeedbackShape(t *testing.T) {
	got := agentUCECompactFeedback("Pabc", "PASS", "COMPLETE", 2, "", "run-1")
	for _, want := range []string{"P=abc", "status=PASS", "files=2", "mut=COMPLETE", "native=run-1"} {
		if !strings.Contains(got, want) {
			t.Fatalf("feedback %q missing %q", got, want)
		}
	}
	if len(got) > 240 {
		t.Fatalf("compact feedback too long: %d", len(got))
	}
	fail := agentUCECompactFeedbackFromNative("Pabc", `{"status":"FAIL","run_id":"run-2","mutation_state":"PARTIAL","failure_evidence":"op"}`)
	if strings.Contains(fail, "mut=NONE") {
		t.Fatalf("FAIL with partial mutation evidence must not map to NONE: %q", fail)
	}
}
