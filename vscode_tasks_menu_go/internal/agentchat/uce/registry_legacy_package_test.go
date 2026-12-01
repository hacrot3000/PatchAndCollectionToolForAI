package uce

import (
	"bytes"
	"os"
	"testing"
	"time"
)

func TestOMPLegacyPackageIndexRecovery(t *testing.T) {
	root := t.TempDir()
	reg, err := NewRegistry(root, time.Hour, 32)
	if err != nil {
		t.Fatal(err)
	}
	scope := RegistryScope{Owner: "owner", SessionID: "s", Workspace: root, Contract: ContractVersion}
	p, err := Parse("r F1:1\n+new")
	if err != nil {
		t.Fatal(err)
	}
	pkg := DigestString("package")
	add := func(scope RegistryScope, packageDigest, invocation string) Ref {
		t.Helper()
		stored, err := StoreBoundProposal(p, packageDigest, "", invocation, DigestString(invocation), DigestString(invocation+"normalized"))
		if err != nil {
			t.Fatal(err)
		}
		ref, err := reg.RegisterProposal(scope, stored, true)
		if err != nil {
			t.Fatal(err)
		}
		return ref
	}
	metadata := func(scope RegistryScope, ref Ref, edit func(*RegisteredRef)) {
		t.Helper()
		done, err := reg.begin()
		if err != nil {
			t.Fatal(err)
		}
		defer done()
		key := keyFor(scope, ref)
		entry := reg.refs[key]
		edit(&entry)
		reg.refs[key] = entry
		if err = reg.saveLocked(); err != nil {
			t.Fatal(err)
		}
	}
	ref := add(scope, pkg, "original")
	metadata(scope, ref, func(e *RegisteredRef) { e.PackageDigest = "" })
	other := scope
	other.SessionID = "other"
	otherRef := add(other, pkg, "other")
	metadata(other, otherRef, func(e *RegisteredRef) { e.PackageDigest = "" })
	reg, err = NewRegistry(root, time.Hour, 32)
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(reg.metadataPath())
	if err != nil {
		t.Fatal(err)
	}
	switched := scope
	switched.ProviderID = "next-provider"
	switched.RunID = "next-run"
	if got, err := reg.ProposalForPackage(switched, pkg); err != nil || got != ref {
		t.Fatalf("legacy package not recovered: %v %v", got, err)
	}
	if pending, err := reg.PendingProposalPackages(scope); err != nil || !pending[pkg] {
		t.Fatalf("legacy pending index unavailable: %v %v", pending, err)
	}
	if got, err := reg.ProposalForPackage(other, pkg); err != nil || got != otherRef {
		t.Fatalf("wrong scope: %v %v", got, err)
	}
	after, err := os.ReadFile(reg.metadataPath())
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("lookup modified durable metadata")
	}
	foreign := scope
	foreign.Owner = "foreign"
	if _, err = reg.ProposalForPackage(foreign, pkg); err == nil {
		t.Fatal("foreign package recovered")
	}
	duplicate := add(scope, pkg, "duplicate")
	if _, err = reg.ProposalForPackage(scope, pkg); err == nil {
		t.Fatal("indexed/unindexed ambiguity accepted")
	}
	metadata(scope, duplicate, func(e *RegisteredRef) {
		e.Pinned = false
		e.ExpiresAt = time.Now().Add(-time.Minute)
	})
	if got, err := reg.ProposalForPackage(scope, pkg); err != nil || got != ref {
		t.Fatalf("expired duplicate blocked exact lookup: %v %v", got, err)
	}
	// Incorrect declared size must not permit release of a damaged legacy P.
	metadata(scope, ref, func(e *RegisteredRef) { e.Bytes = 1 })
	if err = reg.ReleaseSuccessfulProposal(scope, pkg, "native-run", DigestString("receipt")); err == nil {
		t.Fatal("corrupt unindexed candidate accepted by release")
	}
	if _, err = reg.ProposalForPackage(scope, pkg); err == nil {
		t.Fatal("undersized metadata accepted")
	}
	metadata(scope, ref, func(e *RegisteredRef) { e.Bytes++ })
	if _, err = reg.ProposalForPackage(scope, pkg); err == nil {
		t.Fatal("corrupt legacy artifact size accepted")
	}
	if pending, err := reg.PendingProposalPackages(scope); err != nil || pending[pkg] {
		t.Fatalf("corrupt legacy pending binding accepted: %v %v", pending, err)
	}
	// Exact healthy legacy ownership still releases; foreign damaged
	// metadata and expired unprotected records cannot change that scope.
	if err = reg.ReleaseSuccessfulProposal(other, pkg, "native-run", DigestString("receipt")); err != nil {
		t.Fatal(err)
	}
	done, err := reg.begin()
	if err != nil { t.Fatal(err) }
	entry := reg.refs[keyFor(other, otherRef)]
	done()
	if entry.Pinned || entry.TerminalRunID != "native-run" || entry.PackageDigest != pkg {
		t.Fatal("valid legacy publication did not commit")
	}
}
