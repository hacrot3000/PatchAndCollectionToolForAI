package collectionprogress

import (
	"strings"
	"strconv"
	"testing"
)

// signedProof builds a VALID signed proof. Mutations here must keep the
// proof canonicalizable; use tamperAfterSigning for negative cases.
func signedProof(t *testing.T, mutate func(*MutationProof)) MutationProof {
	t.Helper()
	p := MutationProof{
		Version: MutationProofVersion, OwnerWorkspaceID: "w", ProjectID: "p",
		RunID: "run-1", CallID: "call-1", ReceiptDigest: strings.Repeat("a", 64),
		Complete: true, Created: []string{"new.go"}, Deleted: []string{"old.go"},
		Replaced: []string{"main.go"}, RenamedFrom: []string{"a.go"}, RenamedTo: []string{"b.go"},
	}
	if mutate != nil { mutate(&p) }
	d, err := MutationProofDigest(p)
	if err != nil { t.Fatal(err) }
	p.IntegrityDigest = d
	return p
}

func TestMutationProofCompleteProofAllowsSelective(t *testing.T) {
	p := signedProof(t, nil)
	paths, ok := SelectiveMutationPaths(p, "w", "p", "run-1", "call-1", strings.Repeat("a", 64))
	if !ok || len(paths) != 5 { t.Fatalf("complete proof rejected: ok=%t paths=%v", ok, paths) }
	// Rename source AND destination are both affected scopes.
	foundA, foundB := false, false
	for _, path := range paths { if path == "a.go" { foundA = true }; if path == "b.go" { foundB = true } }
	if !foundA || !foundB { t.Fatal("rename source/destination scope missing") }
}

// tamperAfterSigning mutates an already-signed proof without recomputing its
// integrity digest. Negative cases must be built this way: signing a proof whose
// path set is malformed fails in MutationProofDigest before any assertion.
func tamperAfterSigning(p MutationProof, mutate func(*MutationProof)) MutationProof {
	mutate(&p)
	return p
}

func TestMutationProofIncompleteOrForeignFallsBack(t *testing.T) {
	good := signedProof(t, nil)
	receipt := strings.Repeat("a", 64)
	incomplete := signedProof(t, func(p *MutationProof) { p.Complete = false })
	tamperedPaths := tamperAfterSigning(good, func(p *MutationProof) { p.Created = []string{"evil.go"} })
	renameArity := tamperAfterSigning(good, func(p *MutationProof) { p.RenamedTo = nil })
	for name, tc := range map[string]struct {
		p                                    MutationProof
		owner, project, run, call, digest string
	}{
		"incomplete":      {incomplete, "w", "p", "run-1", "call-1", receipt},
		"foreign_owner":   {good, "other", "p", "run-1", "call-1", receipt},
		"foreign_call":    {good, "w", "p", "run-1", "other-call", receipt},
		"foreign_project": {good, "w", "other", "run-1", "call-1", receipt},
		"foreign_run":     {good, "w", "p", "other-run", "call-1", receipt},
		"wrong_receipt":   {good, "w", "p", "run-1", "call-1", strings.Repeat("b", 64)},
		"tampered_paths":  {tamperedPaths, "w", "p", "run-1", "call-1", receipt},
		"rename_arity":    {renameArity, "w", "p", "run-1", "call-1", receipt},
	} {
		t.Run(name, func(t *testing.T) {
			if _, ok := SelectiveMutationPaths(tc.p, tc.owner, tc.project, tc.run, tc.call, tc.digest); ok {
				t.Fatal("incomplete/foreign/tampered proof wrongly enabled selective invalidation")
			}
		})
	}
	// Digest construction itself must reject a malformed rename set.
	if _, err := MutationProofDigest(renameArity); err == nil {
		t.Fatal("digest accepted a malformed rename set")
	}
}

// Matching empty identities are not a valid binding to a native execution.
func TestMutationProofMissingBindingsFailClosed(t *testing.T) {
 for _, field := range []string{"owner", "project", "run", "call"} {
  t.Run(field, func(t *testing.T) {
   p := signedProof(t, func(p *MutationProof) {
    switch field { case "owner": p.OwnerWorkspaceID = ""; case "project": p.ProjectID = ""; case "run": p.RunID = ""; case "call": p.CallID = "" }
   })
   if _, ok := SelectiveMutationPaths(p, p.OwnerWorkspaceID, p.ProjectID, p.RunID, p.CallID, p.ReceiptDigest); ok { t.Fatal("missing binding enabled selective invalidation") }
  })
 }
}

func TestMutationProofTraversalRejected(t *testing.T) {
	good := signedProof(t, nil)
	traversal := tamperAfterSigning(good, func(p *MutationProof) { p.Created = []string{"../escape"} })
	if _, ok := SelectiveMutationPaths(traversal, "w", "p", "run-1", "call-1", strings.Repeat("a", 64)); ok {
		t.Fatal("path traversal proof accepted")
	}
	if _, err := MutationProofDigest(traversal); err == nil {
		t.Fatal("digest accepted a traversal path")
	}
}

func TestMutationProofCanonicalPathPolicy(t *testing.T) {
	for _, tc := range []struct {
		path  string
		valid bool
	}{
		{"src/main.go", true},
		{"/absolute.go", false},
		{"C:/absolute.go", false},
		{"c:relative.go", false},
		{"src//alias.go", false},
		{"src/./alias.go", false},
		{"../escape", false},
		{"./relative.go", false},
		{".", false},
		{"..", false},
		{"a\\b.go", false},
		{"a/../../b", false},
		{"bad\x00.go", false},
		{"bad\x01.go", false},
		{"bad\xff.go", false},
	} {
		p := signedProof(t, nil)
		p.Created = []string{tc.path}
		_, err := MutationProofDigest(p)
		if tc.valid && err != nil {
			t.Fatalf("valid path %q rejected: %v", tc.path, err)
		}
		if !tc.valid && err == nil {
			t.Fatalf("unsafe path %q accepted", tc.path)
		}
	}
}

// Oversized metadata must fail closed before hashing or selective invalidation.
func TestMutationProofMetadataByteLimit(t *testing.T) {
    p := signedProof(t, nil)
    p.OwnerWorkspaceID = strings.Repeat("w", maxMutationProofMetadataBytes+1)
    if _, err := MutationProofDigest(p); err == nil { t.Fatal("oversized binding accepted") }
    if _, ok := SelectiveMutationPaths(p, p.OwnerWorkspaceID, p.ProjectID, p.RunID, p.CallID, p.ReceiptDigest); ok { t.Fatal("oversized proof authorized selective invalidation") }
    p = signedProof(t, nil)
    p.Created = nil
    for i := 0; i < 300; i++ { p.Created = append(p.Created, strings.Repeat("a", 4000)+strconv.Itoa(i)) }
    if _, err := MutationProofDigest(p); err == nil { t.Fatal("oversized path metadata accepted") }
    if _, ok := SelectiveMutationPaths(p, p.OwnerWorkspaceID, p.ProjectID, p.RunID, p.CallID, p.ReceiptDigest); ok { t.Fatal("oversized paths authorized selective invalidation") }
}

// Signing and validating must agree on the exact byte budget boundary.
func TestMutationProofMetadataBoundaryStableAfterSigning(t *testing.T) {
    p := signedProof(t, nil)
    p.IntegrityDigest = ""
    used := 64 + len(p.ProjectID) + len(p.RunID) + len(p.CallID) + len(p.ReceiptDigest)
    for _, set := range [][]string{p.Created, p.Deleted, p.Replaced, p.RenamedFrom, p.RenamedTo} {
        for _, path := range set { used += len(path) }
    }
    p.OwnerWorkspaceID = strings.Repeat("w", maxMutationProofMetadataBytes-used)
    digest, err := MutationProofDigest(p)
    if err != nil { t.Fatalf("boundary digest rejected: %v", err) }
    p.IntegrityDigest = digest
    if err := ValidateMutationProof(p, p.OwnerWorkspaceID, p.ProjectID, p.RunID, p.CallID, p.ReceiptDigest); err != nil { t.Fatalf("signed boundary proof rejected: %v", err) }
    p.OwnerWorkspaceID += "w"
    if _, err := MutationProofDigest(p); err == nil { t.Fatal("over-budget proof accepted") }
}
