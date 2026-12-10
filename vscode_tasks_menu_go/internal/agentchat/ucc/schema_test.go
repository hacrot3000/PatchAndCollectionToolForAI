package ucc

import (
	"strings"
	"testing"
)

func TestValidateAllNativeActionTypes(t *testing.T) {
	actions := []map[string]any{
		{"type": "pack", "paths": []string{"a"}}, {"type": "zip", "paths": []string{"a"}},
		{"type": "overview", "path": "."}, {"type": "ls", "path": "."}, {"type": "tree", "path": "."},
		{"type": "find", "patterns": []string{"*.go"}}, {"type": "search", "query": "x"},
		{"type": "search_files", "query": "x"}, {"type": "content", "query": "x"}, {"type": "research", "query": "x"},
		{"type": "file", "path": "a"}, {"type": "range", "path": "a", "start_line": 1, "end_line": 2},
		{"type": "head", "path": "a"}, {"type": "tail", "path": "a"}, {"type": "symbol", "path": "a", "symbol": "S"},
		{"type": "references", "symbol": "S"}, {"type": "callgraph", "symbol": "S"},
		{"type": "dependencies", "paths": []string{"a"}}, {"type": "directory", "path": "."},
		{"type": "symbol_graph", "symbols": []string{"S"}}, {"type": "decompile", "path": "a", "name": "S"},
		{"type": "ida", "path": "a", "name": "S"}, {"type": "ghidra", "path": "a", "name": "S"},
		{"type": "database_select", "profile": "p", "select": []any{map[string]any{"expr": map[string]any{"column": "id"}}}, "from": map[string]any{"table": "t"}},
		{"type": "git", "operations": []map[string]any{{"op": "status"}}}, {"type": "command", "argv": []string{"pwd"}},
	}
	if len(actions) != len(NativeActionFields) {
		t.Fatalf("fixture %d actions, schema %d types", len(actions), len(NativeActionFields))
	}
	if err := ValidateNativeActions(actions); err != nil {
		t.Fatal(err)
	}
	bad := append([]map[string]any(nil), actions...)
	bad[0] = map[string]any{"type": "pack", "paths": []string{"a"}, "query": "unknown"}
	if err := ValidateNativeActions(bad); err == nil {
		t.Fatal("unknown native field accepted")
	}
	bad[0] = map[string]any{"type": "database_select", "profile": "p", "select": []string{"id"}, "from": "t", "raw_sql": "SELECT 1"}
	if err := ValidateNativeActions(bad); err == nil {
		t.Fatal("raw SQL accepted")
	}
}

func TestUCCStrictOptionsAndNativeFidelity(t *testing.T) {
	if _, err := Parse("find . max=1 max=2 collect \"*.go\"\n"); err == nil {
		t.Fatal("duplicate option accepted")
	}
	if _, err := Parse("ls . unsafe=yes\n"); err == nil {
		t.Fatal("unknown option accepted")
	}
	if _, err := Parse("git push\n"); err == nil {
		t.Fatal("mutating git operation accepted")
	}
	if _, err := CompileRequest("find . max=40 collect \"*.go\"\n"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateNativeLimits(map[string]any{"max_files": 20001}); err == nil {
		t.Fatal("native hard maximum accepted")
	}
	if err := ValidateNativeLimits(map[string]any{"unknown": 1}); err == nil {
		t.Fatal("unknown limit accepted")
	}
}

func TestUCCCurrentAndRecallSemantics(t *testing.T) {
	compiled, err := CompileRequest("current F7\n")
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := ResolveActionPathsWithOptions(compiled, ResolveOptions{Current: func(ref string) (string, error) {
		if ref != "F7" {
			t.Fatalf("unexpected ref %q", ref)
		}
		return "src/a.go", nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(resolved), "src/a.go") || strings.Contains(string(resolved), "current:") {
		t.Fatalf("current F not resolved: %s", resolved)
	}
	if _, err := CompileRequest("recall F7\n"); err == nil {
		t.Fatal("recall lowered to a current native read")
	}
}

// Console filters are native fields, not shell pipes or argv rewriting.
func TestCompactCommandExecutionFilters(t *testing.T) {
	p, err := Parse("cmd execution=run tail=30 grep=FAIL go test ./...")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Actions) != 1 {
		t.Fatalf("expected one command action: %#v", p.Actions)
	}
	a := p.Actions[0]
	if a["execution"] != "run" || a["tail_lines"] != int64(30) || a["grep"] != "FAIL" {
		t.Fatalf("unexpected console selection: %#v", a)
	}
	if err := ValidateNativeActions(p.Actions); err != nil {
		t.Fatal(err)
	}
}

func TestUCCOptionalNativeShapes(t *testing.T){
 for _,raw:=range []string{
  `ext {"type":"search","query":"x","filesystem":false,"source_scope":"filesystem"}`,
  `ext {"type":"search","query":"x","regex":"false"}`,
  `ext {"type":"search","query":"x","backend":"unknown"}`,
  `ext {"type":"file","path":"a","start_line":0}`,
  `ext {"type":"directory","path":".","include":"*.go"}`,
  "cmd execution=read timeout=121 pwd",
  "cmd execution=run timeout=1801 go test ./...",
  "cmd bytes=1 pwd",
  "cmd tail=0 pwd",
 }{if _,err:=CompileRequest(raw);err==nil{t.Fatal("bad optional shape",raw)}}
 for _,raw:=range []string{
  `ext {"type":"search","query":"x","filesystem":null,"source_scope":null,"anchor_paths":[]}`,
  `ext {"type":"directory","path":".","exclude":[]}`,
  "cmd execution=run timeout=1800 go test ./...",
  "cmd timeout=120 bytes=65536 pwd",
 }{if _,err:=CompileRequest(raw);err!=nil{t.Fatal(raw,err)}}
}

func TestUCCDecompileAndSelectShapes(t *testing.T){
 for _,raw:=range []string{
  "dec a.bin", "dec a.bin match=unknown name",
  `ext {"type":"ida","name":"S"}`,
  `ext {"type":"ghidra","source":"a.bin","address":[]}`,
  `db {"profile":"p","select":[{"expr":{"column":"id"}}],"from":{"table":"t"},"offset":1}`,
  `db {"profile":"p","select":[{"expr":{"column":"id"}}],"from":{"table":"t"},"where":[]}`,
  `db {"profile":"p","select":[{"expr":{"column":"id"}}],"from":{"table":"t"},"joins":{}}`,
  `db {"profile":"p","select":[{"expr":{"column":"id"}}],"from":{"table":"t"},"having":{"compare":{}}}`,
 }{if _,err:=CompileRequest(raw);err==nil{t.Fatal("invalid shape accepted",raw)}}
 for _,raw:=range []string{"dec a.bin name=S","dec a.bin addr=0x1234","dec a.bin references S",DatabaseSelectExample,`ext {"type":"ida","source":"a.bin","symbol":"S"}`}{if _,err:=CompileRequest(raw);err!=nil{t.Fatal(raw,err)}}
}

func TestUCCDecompileAddressPreservesUnsignedInteger(t *testing.T){
 raw:=`ext {"type":"decompile","path":"firmware.bin","address":18446744073709551615}`
 compiled,err:=CompileRequest(raw);if err!=nil{t.Fatal(err)}
 if !strings.Contains(string(compiled),`"address":18446744073709551615`){t.Fatal(string(compiled))}
 if _,err:=CompileRequest(`ext {"type":"decompile","path":"firmware.bin","address":1.5}`);err==nil{t.Fatal("fractional address accepted")}
}
