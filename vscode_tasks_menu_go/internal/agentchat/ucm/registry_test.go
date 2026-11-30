package ucm

import "testing"

func TestPublishEmitsOnlyVerifiedHandles(t *testing.T) {
	scope := Scope{Workspace: "ws", SessionID: "s", ProjectKey: "p", ProjectID: "id"}
	e := Evidence{
		CollectionID: "collect-1",
		ReceiptID:    "receipt-1",
		Status:       "COMPLETE",
		Files: []EvidenceFile{
			{Path: "src/a.go", SHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"},
			{Path: "src/b.go", SHA256: "1123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"},
			{Path: "docs/c.md", SHA256: "2123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"},
		},
	}
	r := NewRegistry(scope)
	handles, err := r.Publish(e)
	if err != nil {
		t.Fatal(err)
	}
	if len(handles) != 3 {
		t.Fatalf("handles=%d want 3 collection+2 dirs", len(handles))
	}
	if handles[0].Kind != RefCollection {
		t.Fatalf("first handle=%q", handles[0].Ref)
	}
	var src Handle
	for _, h := range handles {
		if h.Kind == RefDirectory && h.Path == "src" {
			src = h
		}
	}
	if src.Ref == "" {
		t.Fatalf("no src directory handle: %+v", handles)
	}
	got, err := r.Project(src.Ref+"/a.go", ScopeID(scope))
	if err != nil || len(got) != 1 || got[0] != "src/a.go" {
		t.Fatalf("project=%v err=%v", got, err)
	}
	if _, err := r.Project(src.Ref, ScopeID(scope)); err == nil {
		t.Fatal("bare directory handle must not expand a subtree")
	}
	if _, err := r.Project(src.Ref, "other"); err == nil {
		t.Fatal("cross-scope lookup must fail")
	}
	if _, err := r.Publish(Evidence{CollectionID: "bad", ReceiptID: "r"}); err == nil {
		t.Fatal("unscoped/unidentified evidence must fail")
	}
}
