package ucp

import (
	"strings"
	"testing"

	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
	"bletonfc/vscode_tasks_menu/internal/agentchat/ucm"
)

const testDigest = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestApplyGuardsCollectionDeterministicAndPartialReject(t *testing.T) {
	root := t.TempDir()
	scope := ucm.Scope{Workspace: root, SessionID: "s", ProjectKey: "k", ProjectID: "p"}
	store, err := ucm.NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	handles, err := store.Publish(scope, ucm.Evidence{
		CollectionID: "c1", ReceiptID: "r1", Status: "INCOMPLETE", ResourceIncomplete: true,
		Files: []ucm.EvidenceFile{{Path: "z.go", SHA256: testDigest}, {Path: "a.go", SHA256: testDigest}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var cRef string
	for _, h := range handles {
		if h.Kind == ucm.RefCollection {
			cRef = h.Ref
		}
	}
	res := &uce.Resolution{Files: map[string]*uce.VirtualFile{}, ReadSources: map[string]string{}}
	err = ApplyGuards(res, nil, uce.RegistryScope{}, store, scope, []string{cRef})
	if err == nil || !strings.Contains(err.Error(), "partial") {
		t.Fatalf("partial collection guard accepted: %v", err)
	}
	validScope := ucm.Scope{Workspace: root, SessionID: "s", ProjectKey: "k", ProjectID: "p"}
	store2, _ := ucm.NewStore(root)
	handles, err = store2.Publish(validScope, ucm.Evidence{CollectionID: "c2", ReceiptID: "r2", Status: "PASS", Files: []ucm.EvidenceFile{{Path: "z.go", SHA256: testDigest}, {Path: "a.go", SHA256: testDigest}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range handles {
		if h.Kind == ucm.RefCollection {
			cRef = h.Ref
		}
	}
	if err := ApplyGuards(res, nil, uce.RegistryScope{}, store2, validScope, []string{cRef}); err != nil {
		t.Fatal(err)
	}
	if len(res.ReadSources) != 2 || res.ReadSources["a.go"] != testDigest || res.ReadSources["z.go"] != testDigest {
		t.Fatalf("guard sources=%v", res.ReadSources)
	}
	res.Files["a.go"] = &uce.VirtualFile{SHA256: "conflict"}
	conflict := &uce.Resolution{Files: map[string]*uce.VirtualFile{}, ReadSources: map[string]string{"a.go": "different"}}
	if err := ApplyGuards(conflict, nil, uce.RegistryScope{}, store2, validScope, []string{cRef}); err == nil {
		t.Fatal("conflicting guard digest accepted")
	}
}
