package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestParseAIManifestRequest(t *testing.T) {
	name, part, err := parseAIManifestRequest(`{"name":"DATABASE_SELECT_ACTIVE_BUILDER.md","part":2}`)
	if err != nil || name != "DATABASE_SELECT_ACTIVE_BUILDER.md" || part != 2 {
		t.Fatalf("parse: name=%q part=%d err=%v", name, part, err)
	}
	if _, _, err := parseAIManifestRequest(`{"name":""}`); err == nil {
		t.Fatal("empty name should fail")
	}
}

func TestCompactCapabilityHelpUsesInstalledSchemaFingerprint(t *testing.T) {
	root := t.TempDir()
	help, ok := agentUCPCapabilityHelp(root, "UCC")
	if !ok || help.Status != "help" || help.Name != "UCC" || len(help.Fingerprint) != 64 || !strings.Contains(help.Content, "UCC ucc-1") || !strings.Contains(help.Content, "native_schema_sha256=") {
		t.Fatalf("UCC help unavailable/incomplete: %+v", help)
	}
	if _, ok := agentUCPCapabilityHelp(root, "filesystem"); ok {
		t.Fatal("unallowlisted help name accepted")
	}
}

func TestReadAIDocFullSyncDeliversBoundedPart(t *testing.T) {
	root := t.TempDir()
	workspace := filepath.Join(root, "workspace")
	runtimeRoot := filepath.Join(root, "patchtool")
	docsRoot := filepath.Join(runtimeRoot, "_patch_lib", "docs")
	if err := os.MkdirAll(docsRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(runtimeRoot, "python_patch_entry.py")
	if err := os.WriteFile(entry, []byte("# test\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	required, rootDocs := patchtool.AIPackAuthoritativeDocNames()
	for _, name := range required {
		if err := os.WriteFile(filepath.Join(docsRoot, name), []byte("current "+name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range rootDocs {
		if err := os.WriteFile(filepath.Join(runtimeRoot, name), []byte("current "+name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	prompts, _ := json.Marshal(map[string]any{"version": 1, "vi": "x", "en": "x", "ru": "x"})
	if err := os.WriteFile(filepath.Join(docsRoot, "AI_STANDARD_PROMPTS.json"), append(prompts, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TASKDECK_PATCH_RUNTIME", entry)
	payload, err := patchtool.ReadAIDoc(workspace, entry, "full_sync", 1)
	if err != nil || payload.Status != "delivered_part" || payload.Content == "" || payload.Parts < 1 || payload.SyncPart != 1 || payload.SyncParts < 1 || payload.ContentSHA256 == "" {
		t.Fatalf("full_sync: %+v %v", payload, err)
	}
	dbDoc, err := patchtool.ReadAIDoc(workspace, entry, "DATABASE_SELECT_ACTIVE_BUILDER.md", 1)
	if !strings.Contains(dbDoc.Content, "DATABASE_SELECT_ACTIVE_BUILDER") {
		t.Fatalf("db doc: %+v %v", dbDoc, err)
	}
	next, err := patchtool.ReadAIDoc(workspace, entry, "full_sync", 2)
	if err != nil || next.SyncPart != 2 || next.SyncParts != payload.SyncParts || len(next.Catalog) != 0 || next.ContentSHA256 == "" {
		t.Fatalf("full_sync continuation repeated catalog or lost chunk identity: %+v %v", next, err)
	}
	cat, err := patchtool.ReadAIDoc(workspace, entry, "catalog", 0)
	if err != nil || cat.Status != "catalog" || len(cat.Catalog) == 0 {
		t.Fatalf("catalog: %+v %v", cat, err)
	}
	for _, item := range cat.Catalog {
		if item.Name == "DATABASE_SELECT_ACTIVE_BUILDER.md" {
			return
		}
	}
	b, _ := json.Marshal(cat.Catalog)
	t.Fatalf("catalog missing db doc: %s", b)
}
