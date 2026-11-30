package server

import "testing"

func TestParseAIManifestRequest(t *testing.T) {
	name, part, err := parseAIManifestRequest(`{"name":"DATABASE_SELECT_ACTIVE_BUILDER.md","part":2}`)
	if err != nil || name != "DATABASE_SELECT_ACTIVE_BUILDER.md" || part != 2 {
		t.Fatalf("parse: name=%q part=%d err=%v", name, part, err)
	}
	if _, _, err := parseAIManifestRequest(`{"name":""}`); err == nil {
		t.Fatal("empty name should fail")
	}
}
