package uce

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

func testSnapshot(ref Ref, content string) (*Snapshot, *Resolver) {
	return &Snapshot{Ref: ref, Path: "src/a.go", Bytes: []byte(content), SHA256: digestBytes([]byte(content)), Coverage: Coverage{Full: true}, EOL: "\n", Trailing: strings.HasSuffix(content, "\n")},
		&Resolver{Files: map[Ref]*Snapshot{}, Searches: map[Ref]*SearchResult{}, Handles: map[Ref]Target{}}
}

func findRepoFile(start, relative string) (string, error) {
	dir := start
	for i := 0; i < 8; i++ {
		candidate := dir + "/" + relative
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
		parent := dir + "/.."
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", os.ErrNotExist
}

func TestParseAndResolveLocalEdit(t *testing.T) {
	src := "package main\n\nfunc f() int {\n  return 5\n}\n"
	snap, resolver := testSnapshot(Ref{Kind: RefFile, ID: "7"}, src)
	resolver.Files[snap.Ref] = snap
	p, err := Parse("@F7\ns 4 \"5\" \"10\"\nd 2")
	if err != nil {
		t.Fatal(err)
	}
	if err = Validate(p); err != nil {
		t.Fatal(err)
	}
	res, err := resolver.Resolve(p)
	if err != nil {
		t.Fatal(err)
	}
	want := "package main\nfunc f() int {\n  return 10\n}\n"
	if got := string(res.Files["src/a.go"].Bytes); got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestOverlappingRangesRejected(t *testing.T) {
	snap, resolver := testSnapshot(Ref{Kind: RefFile, ID: "1"}, "a\nb\nc\nd\n")
	resolver.Files[snap.Ref] = snap
	p, err := Parse("@F1\nd 1:3\nd 3:4")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = resolver.Resolve(p); err == nil {
		t.Fatal("overlap was accepted")
	}
}

func TestMalformedAndLimits(t *testing.T) {
	cases := []string{
		"@F1\nq 2",
		"@F1\ns 1 \"unterminated",
		"@F1\ns 1 \"a\" \"b\" trailing",
		"@F1\n+orphan",
	}
	for _, raw := range cases {
		if _, err := Parse(raw); err == nil {
			t.Fatalf("accepted malformed program %q", raw)
		}
	}
}

func TestCompileDataOnlyPackage(t *testing.T) {
	src := "alpha\n"
	snap, resolver := testSnapshot(Ref{Kind: RefFile, ID: "2"}, src)
	resolver.Files[snap.Ref] = snap
	p, err := Parse("@F2\nr 1\n+beta")
	if err != nil {
		t.Fatal(err)
	}
	res, err := resolver.Resolve(p)
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := Compile(CompileOptions{Identity: patchtool.ProjectIdentity{Key: "k", ID: "id"}, PatchID: "uce-test", Resolved: res})
	if err != nil {
		t.Fatal(err)
	}
	if err = ValidateNativePackageCompatibility(pkg, patchtool.ProjectIdentity{Key: "k", ID: "id"}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(pkg.Bytes), "apply.py") {
		t.Fatal("generated Python found in UCE package")
	}
}

func TestBulkReplaceRequiresCompleteQ(t *testing.T) {
	snap, resolver := testSnapshot(Ref{Kind: RefFile, ID: "3"}, "Old x\nOld y\n")
	resolver.Files[snap.Ref] = snap
	q := Ref{Kind: RefSearch, ID: "12"}
	resolver.Searches[q] = &SearchResult{Ref: q, Files: map[string][]Span{"src/a.go": {{1, 2}}}, Complete: false, Literal: "Old"}
	p, err := Parse("sr Q12 \"New\"")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = resolver.Resolve(p); err == nil {
		t.Fatal("incomplete Q was accepted")
	}
	resolver.Searches[q].Complete = true
	res, err := resolver.Resolve(p)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(res.Files["src/a.go"].Bytes); got != "New x\nNew y\n" {
		t.Fatalf("unexpected bulk result %q", got)
	}
}

func TestRegistryProposalRoundtrip(t *testing.T) {
	dir := t.TempDir()
	reg, err := NewRegistry(dir, time.Hour, 32)
	if err != nil {
		t.Fatal(err)
	}
	scope := RegistryScope{Owner: "owner", SessionID: "sess", Workspace: dir, Contract: ContractVersion}
	p, err := Parse("@F1\nr 1\n+x")
	if err != nil {
		t.Fatal(err)
	}
	stored, err := StoreBoundProposal(p, "pkg", "", "inv-1", strings.Repeat("a", 64), strings.Repeat("b", 64))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = reg.RegisterProposal(scope, stored, true); err != nil {
		t.Fatal(err)
	}
	loaded, err := reg.LoadProposal(scope, Ref{Kind: RefProposal, ID: stored.ID[1:]})
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Digest != stored.Digest {
		t.Fatalf("proposal digest mismatch: %s vs %s", loaded.Digest, stored.Digest)
	}
}

func TestRevisionDropsOperation(t *testing.T) {
	p, err := Parse("@F1\nd 1\nd 2")
	if err != nil {
		t.Fatal(err)
	}
	stored, err := StoreProposal(p, "pkg", "")
	if err != nil {
		t.Fatal(err)
	}
	rev, err := Parse("rev " + stored.ID + "\ndrop OP2")
	if err != nil {
		t.Fatal(err)
	}
	next, err := Revise(stored, rev, stored.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Ops) != 1 || next.Ops[0].ID != "OP3" {
		t.Fatalf("unexpected revision: %+v", next.Ops)
	}
}

func TestNativeValidateCompiledPackage(t *testing.T) {
	src := "alpha\n"
	snap, resolver := testSnapshot(Ref{Kind: RefFile, ID: "4"}, src)
	resolver.Files[snap.Ref] = snap
	p, err := Parse("@F4\nr 1\n+beta")
	if err != nil {
		t.Fatal(err)
	}
	res, err := resolver.Resolve(p)
	if err != nil {
		t.Fatal(err)
	}
	identity := patchtool.ProjectIdentity{Key: "k", ID: "11111111-1111-1111-1111-111111111111"}
	pkg, err := Compile(CompileOptions{Identity: identity, PatchID: "uce-native-test", Resolved: res})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	root := dir + "/workspace"
	if err := os.MkdirAll(root+"/patchs", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(root+"/src", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root+"/src/a.go", []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root+"/.python_patch_tool.json", []byte(`{"project":{"key":"k","id":"11111111-1111-1111-1111-111111111111"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	pkgPath := dir + "/uce.zip"
	if err := os.WriteFile(pkgPath, pkg.Bytes, 0o644); err != nil {
		t.Fatal(err)
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	runner, err := findRepoFile(wd, "_patch_lib/python_patch_runner.py")
	if err != nil {
		t.Skipf("native runner unavailable: %v", err)
	}
	cmd := exec.Command("python3", runner, "validate", "--patch", pkgPath, "--transaction", "off")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("native validate failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "READY_TO_APPLY") {
		t.Fatalf("unexpected native validate result: %s", out)
	}
}

// srx uses the immutable Q pattern; the operand is replacement text, not RE2.
func TestBulkRegexReplacementIsNotPattern(t *testing.T) {
 for _, tc := range []struct{operand,want string}{
  {`"("`, "( x\n"},
  {`""`, " x\n"},
  {`"new$1"`, "newld x\n"},
 } {
  snap, resolver := testSnapshot(Ref{Kind:RefFile,ID:"3"}, "old x\n")
  resolver.Files[snap.Ref] = snap
  q := Ref{Kind:RefSearch,ID:"12"}
  resolver.Searches[q] = &SearchResult{Ref:q, Files:map[string][]Span{"src/a.go":{{1,1}}},Complete:true,Regex:true,Pattern:"o(ld)"}
  p, err := Parse("srx Q12 "+tc.operand)
  if err != nil { t.Fatal(tc.operand,err) }
  res, err := resolver.Resolve(p)
  if err != nil { t.Fatal(tc.operand,err) }
  if got:=string(res.Files["src/a.go"].Bytes);got!=tc.want{t.Fatalf("operand %s: got %q want %q",tc.operand,got,tc.want)}
  resolver.Searches[q].Pattern="("
  if _,err=resolver.Resolve(p);err==nil{t.Fatal("invalid Q regex was accepted")}
 }
}
func TestBasicEditGuidanceExamplesParse(t *testing.T) {
 for _,raw:=range []string{"@F7\ns 124 \"old\" \"new\"","r F7:124:125\n+new line\n+  indented line"} {
  p,err:=Parse(raw);if err!=nil{t.Fatal(err)}
  if err=Validate(p);err!=nil{t.Fatal(err)}
 }
 if !strings.Contains(CompactCatalog(DefaultCapabilities()),BasicEditGuidance){t.Fatal("missing UCE grammar help")}
}
