package ucr

import "testing"

func TestCompactManifest(t *testing.T) {
	out := Compact(Manifest{
		RequestID: "ucc-deadbeef0123",
		CollectionStatus: "PASS",
		FileCount: 23,
		Reports: []ReportSummary{{Action: 1, Type: "pack"}, {Action: 2, Type: "search"}},
	})
	if out == "" || !containsAll(out, "C ucc-deadbeef", "1 pack", "2 search", "files=23") {
		t.Fatalf("unexpected compact: %q", out)
	}
}

func containsAll(s string, parts ...string) bool {
	for _, p := range parts {
		if !contains(s, p) {
			return false
		}
	}
	return true
}

func contains(s, sub string) bool { return len(sub) == 0 || (len(s) >= len(sub) && index(s, sub) >= 0) }

func index(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
