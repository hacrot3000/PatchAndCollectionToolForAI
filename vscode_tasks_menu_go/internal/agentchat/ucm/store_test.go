package ucm

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStorePersistsAcrossRestart(t *testing.T) {
	root := t.TempDir()
	scope := Scope{Workspace: root, SessionID: "s1", ProjectKey: "k", ProjectID: "11111111-1111-1111-1111-111111111111"}
	e := Evidence{
		CollectionID: "collect-1",
		ReceiptID:    "collect-1",
		Status:       "COMPLETE",
		Files: []EvidenceFile{
			{Path: "src/a.go", SHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"},
		},
	}
	first, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	handles, err := first.Publish(scope, e)
	if err != nil || len(handles) == 0 {
		t.Fatalf("publish=%v err=%v", handles, err)
	}
	var cRef string
	for _, h := range handles {
		if h.Kind == RefCollection {
			cRef = h.Ref
		}
	}
	if cRef != "C1" {
		t.Fatalf("expected shortest monotonic handle C1, got %q", cRef)
	}
	second, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	files, complete, err := second.CollectionFiles(scope, cRef)
	if err != nil || !complete || len(files) != 1 || files[0].Path != "src/a.go" {
		t.Fatalf("reload files=%v complete=%v err=%v", files, complete, err)
	}
	if _, err := os.Stat(filepath.Join(root, "ucm", "registry.json")); err != nil {
		t.Fatalf("registry not persisted: %v", err)
	}
}
