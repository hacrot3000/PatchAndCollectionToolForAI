package ucm

import "testing"

func TestMonotonicHandlesStableAndNeverRebound(t *testing.T) {
	root := t.TempDir()
	scope := Scope{Workspace: root, SessionID: "s", ProjectKey: "k", ProjectID: "p"}
	file := EvidenceFile{Path: "src/a.go", SHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}
	if err := Validate(Evidence{CollectionID: "c", ReceiptID: file.SHA256, Status: "PASS", Files: []EvidenceFile{file}, Actions: []EvidenceAction{{Index: 1, Type: "file", ArchivePath: "reports/001_file.md"}, {Index: 1, Type: "command", ArchivePath: "reports/001_command.md"}}}, scope); err == nil {
		t.Fatal("duplicate action index accepted for L handles")
	}
	store, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	logAction := EvidenceAction{Index: 1, Type: "file", ArchivePath: "reports/001_file.md"}
	publish := func(id string) []Handle {
		handles, e := store.Publish(scope, Evidence{CollectionID: id, ReceiptID: file.SHA256, Status: "PASS", Files: []EvidenceFile{file}, Actions: []EvidenceAction{logAction}})
		if e != nil {
			t.Fatal(e)
		}
		return handles
	}
	first := publish("one")
	if first[0].Ref != "C1" || first[1].Ref != "D1" || first[2].Ref != "L1" {
		t.Fatalf("first handles=%+v", first)
	}
	repeat := publish("one")
	if repeat[0].Ref != "C1" || repeat[1].Ref != "D1" || repeat[2].Ref != "L1" {
		t.Fatalf("republished handle rebound: %+v", repeat)
	}
	second := publish("two")
	if second[0].Ref != "C2" || second[1].Ref != "D1" || second[2].Ref != "L2" {
		t.Fatalf("second handles=%+v", second)
	}
	restarted, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	third, err := restarted.Publish(scope, Evidence{CollectionID: "three", ReceiptID: file.SHA256, Status: "PASS", Files: []EvidenceFile{file}, Actions: []EvidenceAction{logAction}})
	if err != nil || third[0].Ref != "C3" || third[1].Ref != "D1" || third[2].Ref != "L3" {
		t.Fatalf("restart handles=%+v err=%v", third, err)
	}
}
