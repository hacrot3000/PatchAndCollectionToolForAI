package ucm

import (
	"path/filepath"
	"testing"
)

func TestDocSyncLedgerPersistsDelivery(t *testing.T) {
	root := t.TempDir()
	scope := Scope{Workspace: filepath.Clean(root), ProjectKey: "k", ProjectID: "p"}
	l, err := OpenDocSync(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Note(scope, DocSyncState{Name: "DATABASE_SELECT_ACTIVE_BUILDER.md", Status: "delivered_part", Part: 1, Parts: 2, Fingerprint: "fp"}); err != nil {
		t.Fatal(err)
	}
	l2, err := OpenDocSync(root)
	if err != nil {
		t.Fatal(err)
	}
	st, ok := l2.Last(scope, "DATABASE_SELECT_ACTIVE_BUILDER.md")
	if !ok || st.Status != "delivered_part" || st.Part != 1 {
		t.Fatalf("state=%+v ok=%v", st, ok)
	}
	otherProvider := scope
	otherProvider.ProviderID = "other:model"
	if _, ok := l2.Last(otherProvider, "DATABASE_SELECT_ACTIVE_BUILDER.md"); ok {
		t.Fatal("document state leaked across provider context")
	}
}
