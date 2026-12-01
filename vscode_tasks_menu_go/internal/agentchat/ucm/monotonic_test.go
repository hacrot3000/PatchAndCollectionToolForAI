package ucm

import "testing"

func TestMonotonicHandlesStableAndNeverRebound(t *testing.T) {
	root := t.TempDir()
	scope := Scope{Workspace: root, SessionID: "s", ProjectKey: "k", ProjectID: "p"}
	file := EvidenceFile{Path: "src/a.go", SHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}
	store, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	publish := func(id string) []Handle {
		handles, e := store.Publish(scope, Evidence{CollectionID: id, ReceiptID: file.SHA256, Status: "PASS", Files: []EvidenceFile{file}})
		if e != nil {
			t.Fatal(e)
		}
		return handles
	}
	first := publish("one")
	if first[0].Ref != "C1" || first[1].Ref != "D1" {
		t.Fatalf("first handles=%+v", first)
	}
	repeat := publish("one")
	if repeat[0].Ref != "C1" || repeat[1].Ref != "D1" {
		t.Fatalf("republished handle rebound: %+v", repeat)
	}
	second := publish("two")
	if second[0].Ref != "C2" || second[1].Ref != "D1" {
		t.Fatalf("second handles=%+v", second)
	}
	restarted, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	third, err := restarted.Publish(scope, Evidence{CollectionID: "three", ReceiptID: file.SHA256, Status: "PASS", Files: []EvidenceFile{file}})
	if err != nil || third[0].Ref != "C3" || third[1].Ref != "D1" {
		t.Fatalf("restart handles=%+v err=%v", third, err)
	}
}
