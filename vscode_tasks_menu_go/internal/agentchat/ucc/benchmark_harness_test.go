package ucc

import (
	"crypto/sha256"
	"encoding/json"
	"testing"
)

func TestUCPBenchmarkCorpusBytes(t *testing.T) {
	const prog = "dir C server/classes\npack\n C/a.nim\nend\nread README.md\nsearch-r . max=50\nfoo\n"
	compiled, err := CompileRequest(prog)
	if err != nil {
		t.Fatal(err)
	}
	verbose, _ := json.Marshal(map[string]any{
		"id": "inspect", "title": "inspect",
		"actions": []map[string]any{{"type": "pack", "paths": []string{"server/classes/a.nim"}}},
	})
	compactWire, _ := json.Marshal(map[string]string{"c": prog})
	if len(compactWire) >= len(verbose) {
		t.Fatalf("compact wire should be smaller: compact=%d verbose=%d", len(compactWire), len(verbose))
	}
	_ = sha256.Sum256(compiled)
}

func TestUCPBenchmarkFiveActionCorpus(t *testing.T) {
	const prog = "pack\n a.nim\nend\nsearch-r . max=120\nfoo\nfind . max=40 collect \"*.nim\"\nsearch-r . max=400\nbar\ncmd timeout=30 wc -c a.nim\n"
	compiled, err := CompileRequest(prog)
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if json.Unmarshal(compiled, &root) != nil {
		t.Fatal("invalid compile output")
	}
	actions, _ := root["actions"].([]any)
	if len(actions) != 5 {
		t.Fatalf("expected 5 actions, got %d", len(actions))
	}
	wire, _ := json.Marshal(map[string]string{"c": prog})
	verbose, _ := json.Marshal(map[string]any{"id": "x", "title": "x", "actions": actions})
	if len(wire) >= len(verbose) {
		t.Fatalf("wire should be smaller: %d vs %d", len(wire), len(verbose))
	}
	_ = sha256.Sum256(compiled)
}
