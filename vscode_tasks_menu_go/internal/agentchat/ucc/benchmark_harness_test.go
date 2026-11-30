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
