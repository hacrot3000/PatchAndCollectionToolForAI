package ucm

import (
	"path/filepath"
	"testing"
)

func TestActiveContextLedgerDeltaHint(t *testing.T) {
	root := t.TempDir()
	scope := Scope{Workspace: filepath.Clean(root), ProjectKey: "k", ProjectID: "p"}
	l, err := OpenLedger(root)
	if err != nil {
		t.Fatal(err)
	}
	if l.DeltaAllowed(scope, "a.go", "abc") {
		t.Fatal("unexpected delta before delivery")
	}
	if err := l.NoteDelivered(scope, "a.go", "abc"); err != nil {
		t.Fatal(err)
	}
	if !l.DeltaAllowed(scope, "a.go", "abc") {
		t.Fatal("expected delta after identical digest recorded")
	}
	l2, err := OpenLedger(root)
	if err != nil {
		t.Fatal(err)
	}
	if !l2.DeltaAllowed(scope, "a.go", "abc") {
		t.Fatal("ledger not persisted")
	}
}
