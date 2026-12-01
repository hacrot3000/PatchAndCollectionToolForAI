package uce

import (
	"testing"
	"time"
)

func TestOMPLegacyProposalDependencyReconciliation(t *testing.T) {
	root := t.TempDir()
	r, err := NewRegistry(root, time.Hour, 32)
	if err != nil {
		t.Fatal(err)
	}
	scope := RegistryScope{Owner: "owner", SessionID: "s", Workspace: root, Contract: ContractVersion}
	put := func(scope RegistryScope, path string) Ref {
		t.Helper()
		ref, err := r.Register(scope, RefFile, path, []byte("old\n"), Coverage{Full: true}, "native_collect", path, false)
		if err != nil {
			t.Fatal(err)
		}
		return ref
	}
	target := put(scope, "target.go")
	guard := put(scope, "guard.go")
	unrelated := put(scope, "unrelated.go")
	x, err := r.RegisterCommandProfile(scope, CommandProfile{Argv: []string{"bash", "scripts/regression.sh"}})
	if err != nil {
		t.Fatal(err)
	}
	p, err := Parse("r " + target.String() + ":1\n+new\nguard " + guard.String() + " C1\ncheck " + x.String())
	if err != nil {
		t.Fatal(err)
	}
	stored, err := StoreBoundProposal(p, DigestString("pkg"), "", "inv", DigestString("raw"), DigestString("norm"))
	if err != nil {
		t.Fatal(err)
	}
	pRef, err := r.RegisterProposal(scope, stored, true)
	if err != nil {
		t.Fatal(err)
	}
	done, err := r.begin()
	if err != nil {
		t.Fatal(err)
	}
	pKey := keyFor(scope, pRef)
	old := r.refs[pKey]
	originalDigest := old.FullSHA256
	old.DependencyVersion = 0
	old.Dependencies = []Ref{target}
	r.refs[pKey] = old
	for _, ref := range []Ref{target, guard, unrelated, x} {
		key := keyFor(scope, ref)
		entry := r.refs[key]
		entry.ExpiresAt = time.Now().Add(-time.Minute)
		r.refs[key] = entry
	}
	err = r.saveLocked()
	done()
	if err != nil {
		t.Fatal(err)
	}
	r, err = NewRegistry(root, time.Hour, 32)
	if err != nil {
		t.Fatal(err)
	}
	done, err = r.begin()
	if err != nil {
		t.Fatal(err)
	}
	reconciled := r.refs[pKey]
	protected := r.protectedLocked(nil)
	if reconciled.DependencyVersion != proposalDependencyVersion ||
		reconciled.FullSHA256 != originalDigest || !reconciled.ExpiresAt.Equal(old.ExpiresAt) ||
		!reconciled.Pinned || reconciled.TerminalReceipt != "" ||
		!protected[keyFor(scope, target)] || !protected[keyFor(scope, guard)] ||
		!protected[keyFor(scope, x)] || protected[keyFor(scope, unrelated)] ||
		len(reconciled.Dependencies) != 3 {
		done()
		t.Fatalf("incorrect legacy closure: %+v", reconciled)
	}
	// An ordinary metadata commit persists the additive index. No
	// native action or new observation is required.
	err = r.saveLocked()
	done()
	if err != nil {
		t.Fatal(err)
	}
	r, err = NewRegistry(root, time.Hour, 32)
	if err != nil {
		t.Fatal(err)
	}
	guardEntry, _, err := r.Lookup(scope, guard)
	if err != nil || guardEntry.HasHistoricalDelivery() {
		t.Fatalf("retention lost or fabricated delivery: %v", err)
	}
	other := scope
	other.SessionID = "foreign"
	if _, _, err = r.Lookup(other, guard); err == nil {
		t.Fatal("foreign scope gained access")
	}
	if _, _, err = r.Lookup(scope, unrelated); err == nil {
		t.Fatal("unrelated expired ref revived")
	}
	if err = r.Pin(scope, pRef, false); err != nil {
		t.Fatal(err)
	}
	if _, _, err = r.Lookup(scope, guard); err == nil {
		t.Fatal("dependency stayed protected after release")
	}
}
