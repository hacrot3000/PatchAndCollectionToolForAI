package uce

import (
	"strings"
	"testing"
	"time"
)

func TestRegistryIndependentInstancesAndScopedProposal(t *testing.T) {
	dir := t.TempDir()
	a, err := NewRegistry(dir, time.Hour, 16)
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewRegistry(dir, time.Hour, 16)
	if err != nil {
		t.Fatal(err)
	}
	scope := RegistryScope{Owner: "owner", SessionID: "s1", Workspace: dir, Contract: ContractVersion}
	other := scope
	other.SessionID = "s2"
	f, err := a.Register(scope, RefFile, "a.go", []byte("a\n"), Coverage{Full: true}, "native_collect", "r1", false)
	if err != nil {
		t.Fatal(err)
	}
	g, err := b.Register(scope, RefFile, "b.go", []byte("b\n"), Coverage{Full: true}, "native_collect", "r2", false)
	if err != nil {
		t.Fatal(err)
	}
	if f == g {
		t.Fatal("allocator reused an ID")
	}
	if _, _, err = a.Lookup(scope, g); err != nil {
		t.Fatal(err)
	}
	if _, _, err = b.Lookup(scope, f); err != nil {
		t.Fatal(err)
	}
	p, err := Parse("@" + f.String() + "\nr 1\n+x")
	if err != nil {
		t.Fatal(err)
	}
	s1, err := StoreBoundProposal(p, "package1", "", "inv-1", strings.Repeat("a", 64), strings.Repeat("b", 64))
	if err != nil {
		t.Fatal(err)
	}
	s2, err := StoreBoundProposal(p, "package2", "", "inv-2", strings.Repeat("c", 64), strings.Repeat("d", 64))
	if err != nil {
		t.Fatal(err)
	}
	ref, err := a.RegisterProposal(scope, s1, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.RegisterProposal(other, s2, true); err != nil {
		t.Fatal(err)
	}
	x, err := a.LoadProposal(scope, ref)
	if err != nil || x.PackageDigest != "package1" {
		t.Fatalf("first scope changed: %v %v", x, err)
	}
	otherRef, err := b.RegisterProposal(other, s2, true)
	if err != nil {
		t.Fatal(err)
	}
	y, err := b.LoadProposal(other, otherRef)
	if err != nil || y.PackageDigest != "package2" {
		t.Fatalf("second scope changed: %v %v", y, err)
	}
	if _, err = a.RegisterProposal(scope, s1, true); err != nil {
		t.Fatalf("idempotent immutable registration failed: %v", err)
	}
}

func TestRegistryRetainedDependencyAndEviction(t *testing.T) {
	dir := t.TempDir()
	r, err := NewRegistry(dir, time.Hour, 3)
	if err != nil {
		t.Fatal(err)
	}
	scope := RegistryScope{Owner: "o", SessionID: "s", Workspace: dir, Contract: ContractVersion}
	put := func(path string) (Ref, error) {
		return r.Register(scope, RefFile, path, []byte(path+"\n"), Coverage{Full: true}, "native_collect", path, false)
	}
	f, err := put("a.go")
	if err != nil {
		t.Fatal(err)
	}
	g, err := put("b.go")
	if err != nil {
		t.Fatal(err)
	}
	p, err := Parse("@" + f.String() + "\nr 1\n+x")
	if err != nil {
		t.Fatal(err)
	}
	stored, err := StoreBoundProposal(p, "pkg", "", "inv-3", strings.Repeat("e", 64), strings.Repeat("f", 64))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.RegisterProposal(scope, stored, true); err != nil {
		t.Fatal(err)
	}
	h, err := put("c.go")
	if err != nil {
		t.Fatal(err)
	}
	if h == g {
		t.Fatal("expired identity reused")
	}
	if _, _, err = r.Lookup(scope, f); err != nil {
		t.Fatalf("pinned dependency evicted: %v", err)
	}
	if _, _, err = r.Lookup(scope, g); err == nil {
		t.Fatal("unprotected ref was retained over dependency")
	}
}
