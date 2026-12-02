package uce

import (
	"encoding/json"
	"fmt"
	"os"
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
		targets[path] = "new"
	}
	resolved, err := resolver.Resolve(mustParseBenchmarkProgram(t, program))
	if err != nil {
		t.Fatal(err)
	}
	// Resolve models the verified registry lowering for those 13 compact guard
	// handles; only server-derived digests reach the native OPS package.
	for i := 1; i <= 13; i++ {
		path := fmt.Sprintf("deps/input%d.go", i)
		resolved.ReadSources[path] = fmt.Sprintf("%064x", i)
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
	}
}

func mustParseBenchmarkProgram(t *testing.T, program string) *Proposal {
	t.Helper()
	proposal, err := Parse(program)
	if err != nil {
		t.Fatal(err)
	}
	return proposal
}
