package uce

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

const (
	benchProjectKey = "k"
	benchProjectID  = "11111111-1111-1111-1111-111111111111"
)

type benchRow struct {
	category string
	uce      string
	legacy   string
}

// TestUCEPayloadBenchmark compares deterministic model-visible wire payloads.
// Token numbers are explicitly heuristic estimates derived from bytes; they
// are not provider tokenizer counts and are not billed tokens.
func TestUCEPayloadBenchmark(t *testing.T) {
	rows := make([]benchRow, 0, 5)

	t.Run("single-line edit", func(t *testing.T) {
		src := "package cfg\n\nconst Timeout = 5\nconst Retries = 3\n"
		ref := Ref{Kind: RefFile, ID: "1"}
		resolver := benchResolver(benchSnapshot(ref, "src/config.go", src))

		ucePayload := "@F1\ns 3 \"5\" \"10\"\n"
		p, err := Parse(ucePayload)
		if err != nil {
			t.Fatal(err)
		}
		res, err := resolver.Resolve(p)
		if err != nil {
			t.Fatal(err)
		}
		benchCompareFiles(t, res, map[string]string{
			"src/config.go": strings.Replace(src, "const Timeout = 5", "const Timeout = 10", 1),
		})

		legacy := benchLegacyPythonWrite("src/config.go", benchDigest([]byte(src)), "const Timeout = 5", "const Timeout = 10")
		rows = append(rows, benchRow{"single-line edit", ucePayload, legacy})
	})

	t.Run("bulk replace", func(t *testing.T) {
		src := "package client\n\ntype LegacyClient struct{}\n\nfunc NewLegacyClient() *LegacyClient {\n\treturn &LegacyClient{}\n}\n\nfunc (c *LegacyClient) Send() {}\n"
		path := "src/client.go"
		fileRef := Ref{Kind: RefFile, ID: "2"}
		queryRef := Ref{Kind: RefSearch, ID: "2"}

		lines := strings.Split(strings.TrimSuffix(src, "\n"), "\n")
		resolver := benchResolver(benchSnapshot(fileRef, path, src))
		resolver.Searches[queryRef] = &SearchResult{
			Ref:      queryRef,
			Files:    map[string][]Span{path: {{Start: 1, End: len(lines)}}},
			Complete: true,
			Literal:  "LegacyClient",
		}

		ucePayload := "sr Q2 \"ModernClient\"\n"
		p, err := Parse(ucePayload)
		if err != nil {
			t.Fatal(err)
		}
		res, err := resolver.Resolve(p)
		if err != nil {
			t.Fatal(err)
		}
		benchCompareFiles(t, res, map[string]string{path: strings.ReplaceAll(src, "LegacyClient", "ModernClient")})

		legacy := benchLegacyPythonBulk(path, benchDigest([]byte(src)), "LegacyClient", "ModernClient")
		rows = append(rows, benchRow{"bulk replace", ucePayload, legacy})
	})

	t.Run("reuse/copy", func(t *testing.T) {
		src := "package shared\nfunc A() {}\nfunc B() {}\nfunc C() {}\nfunc D() {}\n"
		fileRef := Ref{Kind: RefFile, ID: "3"}
		dst := "src/copy.go"
		resolver := benchResolver(benchSnapshot(fileRef, "src/shared.go", src))
		ucePayload := "cp F3:3 \"" + dst + "\"\n"
		p, err := Parse(ucePayload)
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Ops) != 1 || p.Ops[0].Path != dst || p.Ops[0].Target == nil || p.Ops[0].Target.Span.Start != 3 {
			t.Fatalf("compact copy payload did not preserve source and destination: %+v", p.Ops)
		}

		copiedPayload := "c \"" + dst + "\"\nuse F3:3\n"
		copied, err := Parse(copiedPayload)
		if err != nil {
			t.Fatal(err)
		}
		res, err := resolver.Resolve(copied)
		if err != nil {
			t.Fatal(err)
		}
		if got := string(res.Files[dst].Bytes); got == "" {
			t.Fatal("copy produced no virtual bytes")
		}

		legacy := benchLegacyPythonCopy("src/shared.go", benchDigest([]byte(src)), dst, 3, 3)
		rows = append(rows, benchRow{"reuse/copy", ucePayload, legacy})
	})

	t.Run("revision", func(t *testing.T) {
		src := "const Alpha = 0\nconst Beta = 0\n"
		path := "src/revision.go"
		fileRef := Ref{Kind: RefFile, ID: "4"}
		resolver := benchResolver(benchSnapshot(fileRef, path, src))

		original, err := Parse("@F4\ns 1 \"0\" \"1\"\ns 2 \"0\" \"2\"\n")
		if err != nil {
			t.Fatal(err)
		}
		stored, err := StoreProposal(original, "", "")
		if err != nil {
			t.Fatal(err)
		}
		ucePayload := fmt.Sprintf("rev %s\ndrop OP3\n", stored.ID)
		revision, err := Parse(ucePayload)
		if err != nil {
			t.Fatal(err)
		}
		next, err := Revise(stored, revision, stored.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(next.Ops) != 1 || next.Ops[0].ID != "OP2" || next.Ops[0].Kind != OpSubstitute {
			t.Fatalf("unexpected revised operations: %+v", next.Ops)
		}
		res, err := resolver.Resolve(next)
		if err != nil {
			t.Fatal(err)
		}
		benchCompareFiles(t, res, map[string]string{
			path: "const Alpha = 1\nconst Beta = 0\n",
		})

		legacy := benchLegacyPythonWrite(path, benchDigest([]byte(src)), "const Alpha = 0", "const Alpha = 1")
		rows = append(rows, benchRow{"revision", ucePayload, legacy})
	})

	t.Run("command profile", func(t *testing.T) {
		registry := NewCommandRegistry()
		ref := Ref{Kind: RefCommand, ID: "1"}
		if err := registry.Register(ref, CommandProfile{
			Argv:    []string{"python3", "scripts/check.py"},
			Cwd:     ".",
			Timeout: 120,
		}); err != nil {
			t.Fatal(err)
		}

		ucePayload := "run X1 --verbose\n"
		p, err := Parse(ucePayload)
		if err != nil {
			t.Fatal(err)
		}
		parsedRef, ok := parseRef(p.Command.Profile)
		if !ok || parsedRef != ref {
			t.Fatalf("command profile reference mismatch: %q", p.Command.Profile)
		}
		profile, err := registry.Get(parsedRef)
		if err != nil {
			t.Fatal(err)
		}
		expanded := append(append([]string(nil), profile.Argv...), p.Command.Argv...)

		legacyArgv := []string{"python3", "scripts/check.py", "--verbose"}
		legacy := benchLegacyCommandManifest("legacy-check", legacyArgv, profile.Timeout)
		var manifest CommandManifest
		if err := json.Unmarshal([]byte(legacy), &manifest); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(manifest.Argv, expanded) || manifest.Timeout != profile.Timeout {
			t.Fatalf("command profile expansion mismatch: UCE=%q legacy=%q", expanded, manifest.Argv)
		}
		rows = append(rows, benchRow{"command profile", ucePayload, legacy})
	})

	t.Logf("UCE payload benchmark — payload bytes vs synthetic legacy bytes; estimate = ceil(bytes/4); provider usage is NOT measured here")
	t.Logf("%-18s %10s %12s %14s %16s", "category", "UCE bytes", "legacy bytes", "UCE estimate*", "legacy estimate*")
	for _, row := range rows {
		t.Logf("%-18s %10d %12d %14d %16d", row.category, len(row.uce), len(row.legacy), benchEstimate(len(row.uce)), benchEstimate(len(row.legacy)))
	}
	t.Logf("* tokenizer-independent heuristic, not a billed token count. Real KPI requires paired provider usage (ResponsesResult.InputTokens/OutputTokens and cache usage) from owner acceptance; this harness does not claim it.")

	for _, row := range rows {
		if len(row.uce) >= len(row.legacy) {
			t.Errorf("%s: compact UCE payload (%d bytes) is not strictly smaller than legacy payload (%d bytes)", row.category, len(row.uce), len(row.legacy))
		}
	}
}

func benchEstimate(bytes int) int { return (bytes + 3) / 4 }

func benchDigest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func benchSnapshot(ref Ref, path, content string) *Snapshot {
	return &Snapshot{
		Ref:      ref,
		Path:     path,
		Bytes:    []byte(content),
		SHA256:   benchDigest([]byte(content)),
		Coverage: Coverage{Full: true},
		EOL:      "\n",
		Trailing: strings.HasSuffix(content, "\n"),
	}
}

func benchResolver(snapshots ...*Snapshot) *Resolver {
	r := &Resolver{
		Files:    map[Ref]*Snapshot{},
		Searches: map[Ref]*SearchResult{},
		Handles:  map[Ref]Target{},
	}
	for _, snapshot := range snapshots {
		r.Files[snapshot.Ref] = snapshot
	}
	return r
}

func benchCompareFiles(t *testing.T, res *Resolution, want map[string]string) {
	t.Helper()
	if len(res.Files) != len(want) {
		t.Fatalf("virtual file count mismatch: got %d want %d", len(res.Files), len(want))
	}
	for path, expected := range want {
		actual := res.Files[path]
		if actual == nil {
			t.Fatalf("missing virtual file %q", path)
		}
		if string(actual.Bytes) != expected {
			t.Fatalf("virtual result mismatch for %q:\n got: %q\nwant: %q", path, string(actual.Bytes), expected)
		}
	}
}

func benchLegacyPythonWrite(path, digest, old, replacement string) string {
	return fmt.Sprintf(`# TASKDECK_PROJECT_KEY: %s
# TASKDECK_PROJECT_ID: %s
from pathlib import Path
import hashlib

root = Path(".")
target = root / %q
if target.is_symlink() or not target.is_file():
    raise SystemExit("unsafe target")
data = target.read_bytes()
if hashlib.sha256(data).hexdigest() != %q:
    raise SystemExit("source drift; collect the file again")
text = data.decode("utf-8")
if %q not in text:
    raise SystemExit("expected literal not found")
target.write_text(text.replace(%q, %q, 1), encoding="utf-8")
print("patched", %q)
`, benchProjectKey, benchProjectID, path, digest, old, old, replacement, path)
}

func benchLegacyPythonBulk(path, digest, old, replacement string) string {
	return fmt.Sprintf(`# TASKDECK_PROJECT_KEY: %s
# TASKDECK_PROJECT_ID: %s
from pathlib import Path
import hashlib

root = Path(".")
targets = [%q]
expected = %q
for rel in targets:
    target = root / rel
    if target.is_symlink() or not target.is_file():
        raise SystemExit("unsafe target: " + rel)
    data = target.read_bytes()
    if hashlib.sha256(data).hexdigest() != expected:
        raise SystemExit("source drift; collect " + rel + " again")
    text = data.decode("utf-8")
    if %q not in text:
        raise SystemExit("expected literal missing in " + rel)
    target.write_text(text.replace(%q, %q), encoding="utf-8")
    print("patched", rel)
`, benchProjectKey, benchProjectID, path, digest, old, old, replacement)
}

func benchLegacyPythonCopy(src, digest, dst string, start, end int) string {
	return fmt.Sprintf(`# TASKDECK_PROJECT_KEY: %s
# TASKDECK_PROJECT_ID: %s
from pathlib import Path
import hashlib

root = Path(".")
source = root / %q
target = root / %q
if source.is_symlink() or not source.is_file() or target.is_symlink():
    raise SystemExit("unsafe copy target")
data = source.read_bytes()
if hashlib.sha256(data).hexdigest() != %q:
    raise SystemExit("source drift; collect the file again")
lines = data.decode("utf-8").split("\n")
if len(lines) < %d:
    raise SystemExit("source range outside verified snapshot")
target.write_text("\n".join(lines[%d-1:%d]), encoding="utf-8")
print("copied", %q, "->", %q)
`, benchProjectKey, benchProjectID, src, dst, digest, end, start, end, src, dst)
}

func benchLegacyCommandManifest(id string, argv []string, timeout int) string {
	b, err := json.Marshal(CommandManifest{
		SchemaVersion: 1,
		PatchID:       id,
		Name:          "check-config",
		Argv:          argv,
		Timeout:       timeout,
	})
	if err != nil {
		panic(err)
	}
	return string(b)
}
