package uce

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestUCPBenchmarkThirteenGuardsThreeEdits(t *testing.T) {
	resolver := &Resolver{Files: map[Ref]*Snapshot{}, Searches: map[Ref]*SearchResult{}, Handles: map[Ref]Target{}, PublishedRegisters: map[Ref]map[string]SavedRegister{}}
	var program string
	program = "guard F4 F5 F6 F7 F8 F9 F10 F11 F12 F13 F14 F15 F16\n"
	targets := map[string]string{}
	for i := 1; i <= 3; i++ {
		ref := Ref{Kind: RefFile, ID: fmt.Sprint(i)}
		path := fmt.Sprintf("src/target%d.go", i)
		snapshot, _ := testSnapshot(ref, "old\n")
		snapshot.Path = path
		resolver.Files[ref] = snapshot
		program += fmt.Sprintf("@F%d\nr F%d:1\n+new%d\n", i, i, i)
		targets[path] = fmt.Sprintf("new%d\n", i)
	}
	resolved, err := resolver.Resolve(mustParseBenchmarkProgram(t, program))
	if err != nil {
		t.Fatal(err)
	}
	benchCompareFiles(t, resolved, targets)
	// Resolve models the verified registry lowering for those 13 compact guard
	// handles; only server-derived digests reach the native OPS package.
	deps := map[string]string{}
	for i := 1; i <= 13; i++ {
		path := fmt.Sprintf("deps/input%d.go", i)
		deps[path] = fmt.Sprintf("dependency %d\n", i)
		resolved.ReadSources[path] = benchDigest([]byte(deps[path]))
	}
	identity := patchtool.ProjectIdentity{Key: "project", ID: "4fb18d97-cbc2-433b-8234-538b32ed0189"}
	pkg, err := Compile(CompileOptions{Identity: identity, PatchID: "p1", ProposalID: "proposal", CallID: "call", Resolved: resolved})
	if err != nil {
		t.Fatal(err)
	}
	preflightObj, _ := pkg.Manifest["preflight"].(map[string]any)
	preflight, _ := preflightObj["files"].([]map[string]any)
	if len(pkg.Targets) != len(targets) || len(preflight) < 16 {
		t.Fatalf("guard/target lowering lost coverage: targets=%v preflight=%v", pkg.Targets, preflight)
	}
	compactWire, _ := json.Marshal(map[string]string{"e": program})
	guards := make([]map[string]string, 13)
	for i := range guards {
		guards[i] = map[string]string{"path": fmt.Sprintf("deps/input%d.go", i+1), "sha256": fmt.Sprintf("%064x", i+1)}
	}
	legacyWire, _ := json.Marshal(map[string]any{
		"name": "Apply three source edits", "project": identity,
		"patch_python":   "# write target1.go\n# write target2.go\n# write target3.go",
		"patch_manifest": map[string]any{"id": "long-unique-patch-id", "targets": []string{"src/target1.go", "src/target2.go", "src/target3.go"}, "preflight": guards},
	})
	reduction := 100 * float64(len(legacyWire)-len(compactWire)) / float64(len(legacyWire))
	t.Logf("synthetic legacy metadata/control fixture (not executable baseline): compact=%d legacy=%d bytes reduction=%.1f%%", len(compactWire), len(legacyWire), reduction)
	if os.Getenv("TASKDECK_UCP_TOKEN_CORPUS") == "1" {
		pair, _ := json.Marshal([]string{"edit.args.synthetic_metadata_only", string(legacyWire), string(compactWire)})
		t.Logf("UCP_PAIR %s", pair)
		benchmarkExecutableLegacyEdit(t, identity, deps, resolved, string(compactWire))
	}
}

func benchmarkExecutableLegacyEdit(t *testing.T, identity patchtool.ProjectIdentity, deps map[string]string, resolved *Resolution, compact string) {
	t.Helper()
	python := os.Getenv("TASKDECK_UCP_BENCHMARK_PYTHON")
	if !filepath.IsAbs(python) {
		t.Fatal("executable edit benchmark requires the configured absolute interpreter")
	}
	root := t.TempDir()
	write := func(path, text string) {
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var patch strings.Builder
	fmt.Fprintf(&patch, "# TASKDECK_PROJECT_KEY: %s\n# TASKDECK_PROJECT_ID: %s\nfrom pathlib import Path\nfrom hashlib import sha256\n", identity.Key, identity.ID)
	patch.WriteString("for path, expected in [\n")
	for i := 1; i <= len(deps); i++ {
		path := fmt.Sprintf("deps/input%d.go", i)
		write(path, deps[path])
		fmt.Fprintf(&patch, "    (%q, %q),\n", path, benchDigest([]byte(deps[path])))
	}
	patch.WriteString("]:\n    assert sha256(Path(path).read_bytes()).hexdigest() == expected, path\n")
	patch.WriteString("targets = [Path(f'src/target{i}.go') for i in range(1, 4)]\nfor p in targets:\n    assert p.read_bytes() == b'old\\n', p\nfor i, p in enumerate(targets, 1):\n    p.write_bytes(f'new{i}\\n'.encode())\n")
	for path := range resolved.Files {
		write(path, "old\n")
	}
	cmd := exec.Command(python, "-I", "-c", patch.String())
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("isolated legacy baseline failed: %v %s", err, out)
	}
	for path, want := range resolved.Files {
		got, err := os.ReadFile(filepath.Join(root, path))
		if err != nil || string(got) != string(want.Bytes) {
			t.Fatalf("legacy edit differs from resolved UCE: %s", path)
		}
	}
	for path, want := range deps {
		got, err := os.ReadFile(filepath.Join(root, path))
		if err != nil || string(got) != want {
			t.Fatalf("read-only dependency changed: %s", path)
		}
	}
	legacy, _ := json.Marshal(map[string]string{"name": "Edit three targets", "patch_python": patch.String(), "patch_manifest": ""})
	pair, _ := json.Marshal([]string{"edit.args.executable_legacy", string(legacy), compact})
	t.Logf("UCP_PAIR %s", pair)
}

func mustParseBenchmarkProgram(t *testing.T, program string) *Proposal {
	t.Helper()
	proposal, err := Parse(program)
	if err != nil {
		t.Fatal(err)
	}
	return proposal
}
