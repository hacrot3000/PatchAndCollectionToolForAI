package ucc

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestCompactCatalogNonEmpty(t *testing.T) {
	out := CompactCatalog()
	if !strings.Contains(out, "UCC ucc-1") || !strings.Contains(out, "pack=") {
		t.Fatalf("catalog: %q", out)
	}
}

func TestDatabaseSelectAdvertisedExampleCompiles(t *testing.T) {
 if !strings.Contains(CompactCatalog(),DatabaseSelectExample){t.Fatal("UCC Manifest omitted the SELECT example")}
 p,err:=Parse(DatabaseSelectExample);if err!=nil{t.Fatal(err)}
 if len(p.Actions)!=1||p.Actions[0]["type"]!="database_select"{t.Fatalf("wrong lowered action: %+v",p.Actions)}
 if _,err=CompileRequest(DatabaseSelectExample);err!=nil{t.Fatalf("advertised SELECT example rejected: %v",err)}
 for _,bad:=range []string{`db SELECT id FROM t`,`db {"profile":"p","select":[],"from":{"table":"t"},"raw_sql":"SELECT 1"}`, "db\n"+strings.TrimPrefix(DatabaseSelectExample,"db ")}{if _,err:=CompileRequest(bad);err==nil{t.Fatalf("invalid SELECT accepted: %s",bad)}}
}

func TestSSHReadAdvertisedExampleAndRouting(t *testing.T) {
 if !strings.Contains(CompactCatalog(),SSHReadExample){t.Fatal("SSH example missing from Manifest")}
 for _,raw:=range []string{SSHReadExample,"cmd transport=ssh profile_name=KnownProfile execution=read grep -nF -- needle logs/app.log","dir R localdir\ncmd transport=ssh profile_name=KnownProfile cat R/app.log"}{
  p,err:=Parse(raw);if err!=nil{t.Fatal(err)}
  if len(p.Actions)!=1||p.Actions[0]["transport"]!="ssh"{t.Fatalf("SSH transport lost: %+v",p.Actions)}
  if strings.Contains(raw,"dir R")&&p.Actions[0]["argv"].([]string)[1]!="R/app.log"{t.Fatal("remote argv rewritten using local alias")}
  if _,err=CompileRequest(raw);err!=nil{t.Fatal(err)}
 }
 for _,bad:=range []string{
  "cmd grep -nF -- needle logs/app.log transport=ssh profile_name=KnownProfile",
  "cmd profile_name=KnownProfile pwd",
  "cmd transport=ssh pwd",
  "cmd transport=ssh profile_name=KnownProfile execution=run pwd",
  `ext {"type":"command","profile_name":"KnownProfile","argv":["pwd"]}`,
 }{if _,err:=CompileRequest(bad);err==nil{t.Fatalf("ambiguous route accepted: %s",bad)}}
 if _,err:=CompileRequest(`cmd grep -F -- "transport=ssh" local.log`);err!=nil{t.Fatalf("quoted literal rejected: %v",err)}
}

func TestRangeReadAdvertisedExampleCompiles(t *testing.T){
 if !strings.Contains(CompactCatalog(),RangeReadExample){t.Fatal("missing exact read example")}
 for _,raw:=range []string{RangeReadExample,`read "src/a b.go" 1:40`,"read src/a.go 1 40"}{
  p,err:=Parse(raw);if err!=nil{t.Fatal(raw,err)}
  if len(p.Actions)!=1||p.Actions[0]["type"]!="range"||p.Actions[0]["start_line"]!=1||p.Actions[0]["end_line"]!=40{t.Fatal("wrong range lowering",p.Actions)}
  if _,err=CompileRequest(raw);err!=nil{t.Fatal(raw,err)}
 }
 for _,raw:=range []string{"read src/a.go [1:40]","read src/a.go 40:1","read src/a.go 0:40"}{
  if _,err:=CompileRequest(raw);err==nil||!strings.Contains(err.Error(),RangeReadExample){t.Fatal("missing exact correction",raw,err)}
 }
}

func TestSearchAdvertisedExampleCompiles(t *testing.T) {
 if !strings.Contains(CompactCatalog(), "next nonempty line") { t.Fatal("missing search query placement") }
 p, err := Parse(SearchExample)
 if err != nil { t.Fatal(err) }
 if len(p.Actions) != 1 || p.Actions[0]["type"] != "search" || p.Actions[0]["query"] != "TaskDeck" { t.Fatalf("wrong search lowering: %+v", p.Actions) }
 if _, err = CompileRequest(SearchExample); err != nil { t.Fatal(err) }
}

func TestSearchQuotedPathsAndNoDiscardedFlags(t *testing.T) {
 p,err:=Parse("search \"src/a b.go\" ctx=2 respect_gitignore coverage\nneedle")
 if err!=nil{t.Fatal(err)}
 a:=p.Actions[0]; paths:=a["paths"].([]string)
 if len(paths)!=1||paths[0]!="src/a b.go"||a["respect_gitignore"]!=true||a["report_coverage"]!=true{t.Fatal(a)}
 if _,err=CompileRequest("search \"src/a b.go\" ctx=2 respect_gitignore coverage\nneedle");err!=nil{t.Fatal(err)}
 for _,raw:=range []string{"search . ctx=2 extra\nneedle","research . ctx=2 extra\nneedle","overview . extra","sym a.go main extra","dec a.bin name extra","search . collect\nneedle"} {
  if _,err:=CompileRequest(raw);err==nil{t.Fatal("silently discarded operand",raw)}
 }
}

func TestUCCFlagsAreNeverSilentlyDropped(t *testing.T) {
 for _,tc:=range []struct{program,field string}{
  {"refs needle coverage .","report_coverage"},
  {"dec a.bin include_references name","include_references"},
  {"research . coverage must\nneedle","report_coverage"},
  {"find . collect *.go","collect"},
 }{
  p,err:=Parse(tc.program);if err!=nil{t.Fatal(tc.program,err)}
  if p.Actions[0][tc.field]!=true{t.Fatal(tc.program,p.Actions)}
  if _,err:=CompileRequest(tc.program);err!=nil{t.Fatal(tc.program,err)}
 }
 for _,raw:=range []string{"cmd collect pwd","cg name regex .","find . regex *.go","refs name collect .","refs name regex .","search . regex=false regex\nneedle","search . coverage report_coverage=false\nneedle","overview . depth=1 tree_depth=2","find . max=1 max_results=2 *.go"}{
  if _,err:=CompileRequest(raw);err==nil{t.Fatal("invalid or duplicate option accepted",raw)}
 }
}

func TestUCCQuotedOperandsAndInlineJSON(t *testing.T) {
 for _, tc := range []struct{raw,field,want string}{
  {`read "src/a \"b\".go"`,"path",`src/a "b".go`},
  {`cmd execution=run grep="test failed" go test ./...`,"grep","test failed"},
  {`EXT {"type":"command","argv":["grep","a \"b\"","local.log"]}`,"type","command"},
  {"read a/file.go","path","a/file.go"},
  {"read ./A/file.go","path","./A/file.go"},
  {"dir A src\nread A/file.go","path","src/file.go"},
 } {
  p,err:=Parse(tc.raw);if err!=nil{t.Fatal(tc.raw,err)}
  if p.Actions[0][tc.field]!=tc.want{t.Fatal(tc.raw,p.Actions)}
  if _,err:=CompileRequest(tc.raw);err!=nil{t.Fatal(tc.raw,err)}
 }
 p,err:=Parse(`cmd grep -F -- "a \"b\"" local.log`);if err!=nil{t.Fatal(err)}
 if got:=p.Actions[0]["argv"].([]string)[3];got!=`a "b"`{t.Fatal(got)}
 for _,raw:=range []string{`read "a.go"tail`,`read "a\q.go"`,"read A/file.go"}{
  if _,err:=CompileRequest(raw);err==nil{t.Fatal("ambiguous syntax accepted",raw)}
 }
}
func TestUCCDirectoryHandlesDoNotCaptureOrdinaryPaths(t *testing.T) {
 for _,tc:=range []struct{path,want string;calls int}{
  {"Docs/a.go","Docs/a.go",0},{"D1/a.go","src/a.go",1},
  {"D0123456789abcdef/a.go","src/a.go",1},{"./D1/a.go","./D1/a.go",0},
 }{
  raw,err:=CompileRequest("read "+tc.path);if err!=nil{t.Fatal(err)}
  calls:=0
  got,err:=ResolveActionPaths(raw,func(expr string)(string,error){calls++;return "src/a.go",nil})
  if err!=nil||calls!=tc.calls||!strings.Contains(string(got),`"path":"`+tc.want+`"`){t.Fatal(tc, string(got),calls,err)}
 }
}

func TestUCCPackBlockQuotesAndDuplicateJSON(t *testing.T){
 p,err:=Parse("pack\nsrc/a b.go\n\"src/a \\\"b\\\".go\"\n\"end\"\nend")
 if err!=nil{t.Fatal(err)}
 got:=p.Actions[0]["paths"].([]string)
 if len(got)!=3||got[0]!="src/a b.go"||got[1]!="src/a \"b\".go"||got[2]!="end"{t.Fatal(got)}
 for _,raw:=range []string{
  "pack\n\"a.go\" \"b.go\"\nend",
  `ext {"type":"file","path":"a.go","path":"b.go"}`,
  `db {"profile":"p","select":[{"expr":{"value":1,"value":2}}],"from":{"table":"t"}}`,
  `graph {"symbols":[{"name":"x","name":"y"}]}`,
  "cmd execution=run go test ./... transport=ssh",
 }{if _,err:=CompileRequest(raw);err==nil{t.Fatal("ambiguous request accepted",raw)}}
 if err:=ValidateUniqueJSON(`{"a":{"v":1},"b":{"v":2}}`);err!=nil{t.Fatal(err)}
 if _,err:=CompileRequest(`cmd execution=run echo "transport=ssh"`);err!=nil{t.Fatal(err)}
}

func TestUCCNativeSchemaFieldParity(t *testing.T) {
 // Source-checkout contract; release-only package builds need no external doc.
 data,err:=os.ReadFile("../../../../_patch_lib/docs/COLLECT_ACTION_SCHEMA.json")
 if os.IsNotExist(err){t.Skip("native schema not present in standalone package")}
 if err!=nil{t.Fatal(err)}
 var schema struct{Actions map[string]struct{Allowed []string `json:"allowed_fields"`}}
 if err=json.Unmarshal(data,&schema);err!=nil{t.Fatal(err)}
 for name,act:=range schema.Actions{
  got,ok:=NativeActionFields[name];if !ok{t.Fatal("missing action",name)}
  set:=map[string]bool{"id":true,"title":true,"type":true}
  for _,field:=range got{set[field]=true}
  if len(set)!=len(act.Allowed){t.Fatalf("field count mismatch %s: compact=%v native=%v",name,got,act.Allowed)}
  for _,field:=range act.Allowed{if !set[field]{t.Fatal(name,field)}}
 }
 if len(schema.Actions)!=len(NativeActionFields){t.Fatal("action count mismatch")}
}
func TestUCCNativeOptionTypes(t *testing.T){
 p,err:=Parse("search . filesystem=false\nneedle")
 if err!=nil||p.Actions[0]["filesystem"]!=false{t.Fatal(p,err)}
 p,err=Parse("directory . include=*.go exclude=vendor/**")
 if err!=nil{t.Fatal(err)}
 if p.Actions[0]["include"].([]string)[0]!="*.go"||p.Actions[0]["exclude"].([]string)[0]!="vendor/**"{t.Fatal(p.Actions)}
 if _,err:=CompileRequest("search . filesystem=maybe\nneedle");err==nil{t.Fatal("invalid boolean accepted")}
 if _,err:=CompileRequest("refs name regex .");err==nil{t.Fatal("native REFERENCES does not accept regex")}
}

func TestUCCRequiredShapesAndGitOperands(t *testing.T){
 for _,raw:=range []string{
  `ext {"type":"pack","paths":[]}`,
  `ext {"type":"file","path":123}`,
  `ext {"type":"command","argv":[12]}`,
  `ext {"type":"search","query":"x","paths":"src"}`,
  `graph {"symbols":[]}`,
  `db {"profile":"p","select":[],"from":{"table":"t"}}`,
  `db {"profile":"p","select":[{"expr":{"column":"id"}}],"from":"t"}`,
  `ext {"type":"range","path":"a.go","start_line":4,"end_line":2}`,
  "git show","git diff_refs","git switch",
  `ext {"type":"git","operations":[]}`,
  `ext {"type":"git","operations":[{"op":"status","ref":"HEAD"}]}`,
  `ext {"type":"git","operations":[{"op":"log","max_entries":true}]}`,
 }{if _,err:=CompileRequest(raw);err==nil{t.Fatal("invalid native shape",raw)}}
 for _,raw:=range []string{"git status log diff_worktree",GitReadExample,"deps",`ext {"type":"git","sections":["status"]}`,`ext {"type":"range","path":"a.go","start_line":1,"end_line":2}`}{
  if _,err:=CompileRequest(raw);err!=nil{t.Fatal(raw,err)}
 }
}

func TestUCCArgvQuoteBoundary(t *testing.T){
 for _,tc:=range []struct{raw,want string}{
  {`cmd grep -F -- "grep=hello world" file.log`,"grep=hello world"},
  {`cmd grep -F -- "grep=\"hello world\"" file.log`,`grep="hello world"`},
  {`cmd grep -F -- "a\\b" file.log`,`a\b`},
 }{p,err:=Parse(tc.raw);if err!=nil{t.Fatal(err)};if got:=p.Actions[0]["argv"].([]string)[3];got!=tc.want{t.Fatal(got,tc.want)}}
 for _,raw:=range []string{`cmd grep -F -- grep="hello world" file.log`,`cmd grep -F -- grep="literal" file.log`}{if _,err:=CompileRequest(raw);err==nil{t.Fatal("ambiguous argv accepted",raw)}}
 if _,err:=CompileRequest(`cmd execution=run grep="test failed" go test ./...`);err!=nil{t.Fatal(err)}
}

func TestAdvertisedCommandExamplesCompile(t *testing.T) {
	for _, example := range []string{CommandReadExample, CommandRunExample} {
		if !strings.Contains(CompactCatalog(), example) {
			t.Fatal("command example missing from manifest")
		}
		p, err := Parse(example)
		if err != nil || len(p.Actions) != 1 || p.Actions[0]["type"] != "command" {
			t.Fatalf("invalid advertised command: %s: %v", example, err)
		}
		if _, err := CompileRequest(example); err != nil {
			t.Fatalf("advertised command rejected: %s: %v", example, err)
		}
	}
}
