package server

import (
 "archive/zip"
 "bytes"
 "encoding/json"
 "fmt"
 "io"
 "net/http"
 "net/http/httptest"
 "os"
 "path/filepath"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

func postPatchPaste(t *testing.T, s *Server, kind, name, source string) *httptest.ResponseRecorder {
 t.Helper()
 body, err := json.Marshal(patchPasteRequest{Kind:kind, Name:name, Text:source})
 if err != nil { t.Fatal(err) }
 req := httptest.NewRequest(http.MethodPost,"/api/patch/paste",bytes.NewReader(body))
 req.Header.Set("Content-Type","application/json")
 res:=httptest.NewRecorder()
 s.patchPaste(res,req)
 return res
}

func openQueuedPaste(t *testing.T, root string, res *httptest.ResponseRecorder) map[string][]byte {
 t.Helper()
 if res.Code != http.StatusCreated { t.Fatalf("paste status=%d body=%s",res.Code,res.Body.String()) }
 var result patchUploadResult
 if err:=json.Unmarshal(res.Body.Bytes(),&result);err!=nil{t.Fatal(err)}
 if !strings.HasPrefix(result.QueuePath,"patchs/") || !strings.HasSuffix(result.Name,".zip") {
  t.Fatalf("unsafe queue result %+v",result)
 }
 z,err:=zip.OpenReader(filepath.Join(root,filepath.FromSlash(result.QueuePath)))
 if err!=nil{t.Fatal(err)}
 defer z.Close()
 files:=map[string][]byte{}
 for _,f:=range z.File{
  reader,err:=f.Open();if err!=nil{t.Fatal(err)}
  raw,err:=io.ReadAll(reader);reader.Close()
  if err!=nil{t.Fatal(err)}
  files[f.Name]=raw
 }
 return files
}

func TestPatchPastePythonPackagesManifestBoundToActiveProject(t *testing.T) {
 root:=t.TempDir()
 s:=&Server{Workspace:root}
 identity,err:=patchtool.EnsureProjectIdentity(root)
 if err!=nil{t.Fatal(err)}
 python:=fmt.Sprintf("# TASKDECK_PROJECT_KEY: %s\n# TASKDECK_PROJECT_ID: %s\nprint('safe')\n",identity.Key,identity.ID)
 files:=openQueuedPaste(t,root,postPatchPaste(t,s,"patch-python","demo python",python))
 if string(files["entrypoint.py"])!=python {t.Fatalf("Python source mismatch: %q",files["entrypoint.py"])}
 var manifest struct {SchemaVersion int `json:"schema_version"`;Project patchtool.ProjectIdentity `json:"project"`;Patch struct{ID string `json:"id"`} `json:"patch"`}
 if err:=json.Unmarshal(files["PATCH_TOOL_MANIFEST.json"],&manifest);err!=nil{t.Fatal(err)}
 if manifest.SchemaVersion!=1||manifest.Project!=identity||!strings.HasPrefix(manifest.Patch.ID,"cleartext-demo-python-"){
  t.Fatalf("invalid manifest: %+v",manifest)
 }
}

func TestPatchPasteCollectLiteralBecomesReadOnlyRequestZIP(t *testing.T) {
 root:=t.TempDir()
 s:=&Server{Workspace:root}
 identity,err:=patchtool.EnsureProjectIdentity(root)
 if err!=nil{t.Fatal(err)}
 request:=fmt.Sprintf(`{"id":"collect-demo","project":{"key":%q,"id":%q},"actions":[{"type":"pack","paths":["src/example.py"]}]}`,identity.Key,identity.ID)
 text:="COLLECT_REQUEST_JSON = r'''"+request+"'''\nprint('THIS IS NEVER EXECUTED')"
 files:=openQueuedPaste(t,root,postPatchPaste(t,s,"collect","demo",text))
 if len(files)!=1{t.Fatalf("COLLECT ZIP should have only the request JSON: %v",files)}
 for name,content:=range files{
  if !strings.HasPrefix(name,"CODE_COLLECTION_REQUEST_")||!strings.HasSuffix(name,".json")||string(content)!=request{
   t.Fatalf("unexpected collection member %q (%q)",name,content)
  }
 }
}

func TestPatchPasteRejectsWrongIdentityAndMalformedInput(t *testing.T) {
 root:=t.TempDir()
 s:=&Server{Workspace:root}
 identity,err:=patchtool.EnsureProjectIdentity(root)
 if err!=nil{t.Fatal(err)}
 wrong:=fmt.Sprintf(`{"project":{"key":%q,"id":"11111111-1111-4111-8111-111111111111"},"actions":[{"type":"pack","paths":["a"]}]}`,identity.Key)
 cases:=[]struct{kind, source string}{
  {"collect",wrong},
  {"collect",`{"actions":[{"type":"pack","paths":["a"]}]}`},
  {"collect","print('arbitrary script')"},
  {"collect",`{"project":{"key":"x","id":"y"},"actions":[]}`},
  {"patch-python",fmt.Sprintf("# TASKDECK_PROJECT_KEY: wrong\n# TASKDECK_PROJECT_ID: %s\nprint('bad')",identity.ID)},
  {"patch-python",""},
  {"patch-python","print('missing identity')"},
  {"unknown","hello"},
 }
 for _,tt:=range cases{
  res:=postPatchPaste(t,s,tt.kind,"bad",tt.source)
  if res.Code!=http.StatusBadRequest{t.Errorf("kind=%s source=%q status=%d body=%s",tt.kind,tt.source,res.Code,res.Body.String())}
 }
 entries,err:=os.ReadDir(filepath.Join(root,"patchs"))
 if err!=nil&&!os.IsNotExist(err){t.Fatal(err)}
 if len(entries)!=0{t.Fatalf("invalid inputs unexpectedly reached queue: %+v",entries)}
}

func TestPatchPasteIsPostOnly(t *testing.T) {
 s:=&Server{Workspace:t.TempDir()}
 res:=httptest.NewRecorder()
 s.patchPaste(res,httptest.NewRequest(http.MethodGet,"/api/patch/paste",nil))
 if res.Code!=http.StatusMethodNotAllowed{t.Fatalf("status=%d",res.Code)}
}

func TestPatchPasteCompactOPSQueuesDataOnlyWithExactGuards(t *testing.T){
 root:=t.TempDir();server:=&Server{Workspace:root}
 id,err:=patchtool.EnsureProjectIdentity(root);if err!=nil{t.Fatal(err)}
 if err=os.WriteFile(filepath.Join(root,"existing.txt"),[]byte("old\n"),0600);err!=nil{t.Fatal(err)}
 digest:=strings.Repeat("a",64)
 text:=fmt.Sprintf(`{"project":{"key":%q,"id":%q},"files":[{"path":"existing.txt","sha256":%q,"edits":[{"old":"old","new":"new"}]},{"path":"new.py","create":"print('ế')\n"}]}`,id.Key,id.ID,digest)
 files:=openQueuedPaste(t,root,postPatchPaste(t,server,"patch-ops","data",text))
 if len(files)!=2||len(files["entrypoint.py"])!=0{t.Fatal("not data-only",files)}
 var m struct{Project patchtool.ProjectIdentity;Targets []string;Preflight struct{Files []map[string]any};Recovery map[string]any}
 if json.Unmarshal(files["PATCH_TOOL_MANIFEST.json"],&m)!=nil||m.Project!=id||len(m.Targets)!=2||m.Preflight.Files[0]["sha256"]!=digest||m.Preflight.Files[1]["exists"]!=false||m.Recovery==nil{t.Fatal("guards lost",m)}
 var o struct{Ops []map[string]any}
 if json.Unmarshal(files["PATCH_TOOL_OPS.json"],&o)!=nil||len(o.Ops)!=2||o.Ops[0]["mode"]!="exact"||o.Ops[1]["kind"]!="uce_write"||o.Ops[1]["content"]!="print('ế')\n"{t.Fatal("wrong OPS lowering",o)}
 b,_:=os.ReadFile(filepath.Join(root,"existing.txt"));if string(b)!="old\n"{t.Fatal("paste mutated source")}
 if _,err=os.Stat(filepath.Join(root,"new.py"));!os.IsNotExist(err){t.Fatal("paste created source")}
 for _,bad:=range []string{strings.Replace(text,id.ID,"wrong",1),strings.Replace(text,digest,"bad",1),strings.Replace(text,"existing.txt","../outside",1),strings.Replace(text,"new.py","existing.txt",1),strings.Replace(text,`"new":"new"`,`"new":"old"`,1),strings.Replace(text,`"files":`,`"command":"sh","files":`,1)}{
  if res:=postPatchPaste(t,server,"patch-ops","bad",bad);res.Code!=400{t.Fatal("unsafe input accepted",res.Code,res.Body.String())}
 }
}

func TestPatchPasteAutoDetectQueuesOnlyRecognizedFormats(t *testing.T) {
 root:=t.TempDir()
 s:=&Server{Workspace:root}
 id,err:=patchtool.EnsureProjectIdentity(root)
 if err!=nil{t.Fatal(err)}
 collect:=fmt.Sprintf(`{"project":{"key":%q,"id":%q},"actions":[{"type":"file","path":"a.txt"}]}`,id.Key,id.ID)
 ops:=fmt.Sprintf(`{"project":{"key":%q,"id":%q},"files":[{"path":"a.txt","create":"new"}]}`,id.Key,id.ID)
 python:=fmt.Sprintf("# TASKDECK_PROJECT_KEY: %s\n# TASKDECK_PROJECT_ID: %s\nprint('manual')\n",id.Key,id.ID)
 for _,tc:=range []struct{name,source,want string}{
  {"ops",ops,"PATCH_TOOL_OPS.json"},
  {"fenced ops","\ufeff  ```json\n"+ops+"\n```","PATCH_TOOL_OPS.json"},
  {"collect",collect,"CODE_COLLECTION_REQUEST_auto.json"},
  {"literal",python+"\nCOLLECT_REQUEST_JSON = r'''"+collect+"'''","CODE_COLLECTION_REQUEST_auto.json"},
  {"python",python,"entrypoint.py"},
 }{
  t.Run(tc.name,func(t *testing.T){
   files:=openQueuedPaste(t,root,postPatchPaste(t,s,"auto","auto",tc.source))
   if len(files[tc.want])==0{t.Fatalf("expected package member %q",tc.want)}
   if tc.want!="entrypoint.py"&&len(files["entrypoint.py"])!=0{t.Fatal("data-only input became executable Python")}
  })
 }
 for _,bad:=range []string{
  "print('unrecognized')", "{}", "[]",
  `{"files":[],"actions":[]}`,
  `{"files":[}`,
  "COLLECT_REQUEST_JSON = invalid\n"+python,
  strings.Replace(ops,id.ID,"wrong-project",1),
  strings.Replace(collect,id.ID,"wrong-project",1),
 }{
  if res:=postPatchPaste(t,s,"auto","bad",bad);res.Code!=http.StatusBadRequest{t.Fatalf("invalid auto input accepted: %d",res.Code)}
 }
 entries,err:=os.ReadDir(filepath.Join(root,"patchs"))
 if err!=nil||len(entries)!=5{t.Fatalf("unexpected queue writes: %d %v",len(entries),err)}
 if _,err=os.Stat(filepath.Join(root,"a.txt"));!os.IsNotExist(err){t.Fatal("paste modified source")}
}

func TestPatchPasteManualUCCAndCommandManifest(t *testing.T){
 root:=t.TempDir()
 server:=&Server{Workspace:root}
 id,err:=patchtool.EnsureProjectIdentity(root);if err!=nil{t.Fatal(err)}
 project,_:=json.Marshal(id)
 envelope:=func(c string)string{
  b,_:=json.Marshal(map[string]any{"project":id,"c":c,"limits":map[string]any{"max_files":8}})
  return string(b)
 }
 input:=envelope("read src/main.go 1:40\ncmd execution=run timeout=300 tail=80 bash scripts/check.sh")
 files:=openQueuedPaste(t,root,postPatchPaste(t,server,"auto","ucc",input))
 var native struct{
  Project patchtool.ProjectIdentity `json:"project"`
  Actions []map[string]any `json:"actions"`
  Limits map[string]any `json:"limits"`
 }
 if len(files)!=1||json.Unmarshal(files["CODE_COLLECTION_REQUEST_ucc.json"],&native)!=nil||native.Project!=id||len(native.Actions)!=2||native.Actions[0]["type"]!="range"||native.Actions[1]["type"]!="command"||native.Actions[1]["execution"]!="run"||native.Limits["max_files"]!=float64(8){t.Fatal("UCC lowering lost native request",native)}
 manifest:=fmt.Sprintf(`{"schema_version":1,"project":%s,"patch":{"id":"check-script"},"post_patch":{"commands":[{"argv":["bash","scripts/check.sh"],"cwd":".","timeout_seconds":300}],"run_when_no_changes":true,"no_change_reason":"Run the existing project test script without source changes","safety_profile":"legacy_strict"}}`,project)
 files=openQueuedPaste(t,root,postPatchPaste(t,server,"auto","command",manifest))
 if len(files)!=1||len(files["PATCH_TOOL_MANIFEST.json"])==0{t.Fatal("command-only package must contain only manifest")}
 for _,bad:=range []string{
  "{\"c\":\"read src/a.go\"}",
  envelope("current F7"),envelope("recall F7 1:10"),envelope("read D1/a.go"),
  strings.Replace(input,id.ID,"foreign",1),
  strings.Replace(input,"\"c\":","\"c\":\"read a\",\"c\":",1),
  "{\"e\":\"@F7\\nd 1\"}",
  "{\"type\":\"taskdeck_command_request\",\"request\":{}}",
  "{\"blocks\":[]}",
  strings.Replace(manifest,"scripts/check.sh","-c",1),
  strings.Replace(manifest,id.ID,"foreign",1),
 }{
  if res:=postPatchPaste(t,server,"auto","bad",bad);res.Code!=400{t.Fatalf("unsafe or unbound manual input accepted: %d %s",res.Code,res.Body.String())}
 }
 entries,err:=os.ReadDir(filepath.Join(root,"patchs"))
 if err!=nil||len(entries)!=2{t.Fatal("unexpected queue writes",len(entries),err)}
 if _,err=os.Stat(filepath.Join(root,"src"));!os.IsNotExist(err){t.Fatal("paste modified project source")}
}


func TestPatchPasteRepairDiagnostics(t *testing.T) {
 root:=t.TempDir()
 s:=&Server{Workspace:root}
 id,err:=patchtool.EnsureProjectIdentity(root)
 if err!=nil{t.Fatal(err)}
 project,err:=json.Marshal(id)
 if err!=nil{t.Fatal(err)}
 malformed:="{\n  \"actions\": [{\"query\":\"qirihaoli|\"1801\"|signIn\"}]\n}"
 for _,tc:=range []struct{name,kind,source string; wants []string}{
  {"malformed JSON","auto",malformed,[]string{"invalid paste JSON","JSON payload near line 2","column","byte offset"}},
  {"malformed fenced JSON","auto","```json\n"+malformed+"\n```",[]string{"invalid paste JSON","JSON payload near line 2"}},
  {"malformed literal","collect","COLLECT_REQUEST_JSON = r'''"+malformed+"'''",[]string{"invalid COLLECT JSON","JSON payload near line 2"}},
  {"ambiguous format","auto",`{"actions":[],"files":[]}`,[]string{"ambiguous paste","files, actions"}},
  {"wrong field type","collect",fmt.Sprintf(`{"project":%s,"actions":"pack"}`,project),[]string{"invalid COLLECT JSON","field","actions","JSON payload near line"}},
  {"empty actions","collect",fmt.Sprintf(`{"project":%s,"actions":[]}`,project),[]string{"at least one action","actions array"}},
  {"wrong project","collect",fmt.Sprintf(`{"project":{"key":%q,"id":"foreign"},"actions":[{"type":"pack","paths":["a"]}]}`,id.Key),[]string{"mismatched project.id","current AI Pack"}},
  {"missing project key","collect",fmt.Sprintf(`{"project":{"id":%q},"actions":[{"type":"pack","paths":["a"]}]}`,id.ID),[]string{"missing project.key","current AI Pack"}},
 }{
  t.Run(tc.name,func(t *testing.T){
   res:=postPatchPaste(t,s,tc.kind,"repair",tc.source)
   if res.Code!=http.StatusBadRequest{t.Fatalf("status=%d body=%s",res.Code,res.Body.String())}
   body:=res.Body.String()
   for _,want:=range tc.wants{
    if !strings.Contains(body,want){t.Errorf("missing %q in response %q",want,body)}
   }
   if strings.Contains(body,id.ID){t.Errorf("diagnostic exposed workspace identity: %s",body)}
  })
 }
 entries,err:=os.ReadDir(filepath.Join(root,"patchs"))
 if err!=nil&&!os.IsNotExist(err){t.Fatal(err)}
 if len(entries)!=0{t.Fatalf("invalid input reached queue: %+v",entries)}
}
