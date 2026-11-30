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
	if err != nil || payload.Status != "delivered_part" || payload.Content == "" || payload.Parts < 1 {
		t.Fatalf("full_sync: %+v %v", payload, err)
	}
	dbDoc, err := patchtool.ReadAIDoc(workspace, entry, "DATABASE_SELECT_ACTIVE_BUILDER.md", 1)
	if err != nil || dbDoc.Status != "delivered_part" || !strings.Contains(dbDoc.Content, "DATABASE_SELECT_ACTIVE_BUILDER") {
		t.Fatalf("db doc: %+v %v", dbDoc, err)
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
