package ucm

import "testing"

func TestLegacyHashedHandlesRemainResolvable(t *testing.T) {
	root := t.TempDir()
	scope := Scope{Workspace: root, SessionID: "legacy", ProjectKey: "k", ProjectID: "p"}
	file := EvidenceFile{Path: "src/a.go", SHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}
	store, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	c := Handle{Ref: "C0123456789abcdef", Kind: RefCollection, CollectionID: "old-collection", Status: "PASS", Scope: scope, SHA256: file.SHA256, Verified: true, Complete: true}
	d := Handle{Ref: "D0123456789abcdef", Kind: RefDirectory, Path: "src", Scope: scope, SHA256: file.SHA256, Verified: true}
	store.records[ScopeID(scope)] = StoredScope{Scope: scope, Handles: []Handle{c, d}, Files: map[string][]EvidenceFile{c.Ref: {file}, d.Ref: {file}}, Actions: map[string][]EvidenceAction{}}
	if err := store.saveLocked(); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := reloaded.LookupHandle(scope, c.Ref); err != nil || got.CollectionID != c.CollectionID {
		t.Fatalf("legacy C handle=%+v err=%v", got, err)
	}
	if got, err := reloaded.LookupHandle(scope, d.Ref); err != nil || got.Path != "src" {
		t.Fatalf("legacy D handle=%+v err=%v", got, err)
	}
	published, err := reloaded.Publish(scope, Evidence{CollectionID: c.CollectionID, ReceiptID: file.SHA256, Status: "PASS", Files: []EvidenceFile{file}})
	if err != nil || published[0].Ref != c.Ref || published[1].Ref != d.Ref {
		t.Fatalf("legacy handles rebound: %+v err=%v", published, err)
	}
}
