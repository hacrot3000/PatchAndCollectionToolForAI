package server

import "testing"

func TestUCECollectMatchSnapshotBinding(t *testing.T) {
	report := "Matches: 1\n\n=== MATCH DETAILS ===\n\n## a.go:2\n```text\n>     2: needle\n```\n"
	for _, tc := range []struct {
		name, snapshot string
		want bool
	}{
		{"last row", "other\nneedle\n", true},
		{"changed last row", "other\nchanged\n", false},
		{"unreported hit", "needle\nneedle\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spans, ok := verifyUCECollectMatches(report, "needle", false, map[string][]byte{"a.go": []byte(tc.snapshot)})
			if ok != tc.want { t.Fatalf("ok = %v; want %v", ok, tc.want) }
			if ok && (len(spans["a.go"]) != 1 || spans["a.go"][0].Start != 2) { t.Fatalf("wrong spans: %v", spans) }
		})
	}
}
