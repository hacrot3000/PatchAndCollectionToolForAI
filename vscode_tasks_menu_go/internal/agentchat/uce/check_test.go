package uce

import (
	"testing"

	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestCheckCommandCompilesNativePostPatch(t *testing.T) {
	src := "package main\n\nfunc f() int {\n  return 5\n}\n"
	snap, resolver := testSnapshot(Ref{Kind: RefFile, ID: "1"}, src)
	resolver.Files[snap.Ref] = snap
	p, err := Parse("@F1\ns 4 \"5\" \"10\"\ncheck X3\n")
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(p); err != nil || p.Check == nil || p.Check.Profile != "X3" {
		t.Fatalf("check parse failed: %v %+v", err, p.Check)
	}
	res, err := resolver.Resolve(p)
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := Compile(CompileOptions{
		Identity:     patchtool.ProjectIdentity{Key: "k", ID: "11111111-1111-1111-1111-111111111111"},
		PatchID:      "uce-check-test",
		Resolved:     res,
		CheckCommand: &CommandSpec{Argv: []string{"pwd"}, Timeout: 30, Fingerprint: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"},
	})
	if err != nil {
		t.Fatal(err)
	}
	manifest := pkg.Manifest
	post, ok := manifest["post_patch"].(map[string]any)
	if !ok {
		t.Fatalf("missing native post_patch: %#v", manifest["post_patch"])
	}
	commands, ok := post["commands"].([]map[string]any)
	if !ok || len(commands) != 1 || commands[0]["argv"] == nil {
		t.Fatalf("invalid post_patch commands: %#v", post["commands"])
	}
}

func TestCheckRejectsMissingProfileAndRunMix(t *testing.T) {
	if _, err := Parse("@F1\nd 1\ncheck X1\nrun X2\n"); err == nil {
		t.Fatal("run and check accepted together")
	}
	if _, err := Parse("check X1\n"); err == nil {
		t.Fatal("check without edit accepted")
	}
}
