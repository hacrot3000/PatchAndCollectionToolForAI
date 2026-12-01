package server

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	cp "bletonfc/vscode_tasks_menu/internal/agentchat/collectionprogress"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
	sessionpkg "bletonfc/vscode_tasks_menu/internal/session"
)

// No replacement reader: exercise the production Agent queue and direct
// native Python COLLECT worker with a real large source file. The provider
// boundary below is inspected locally, not sent to an external endpoint.
func TestAgentCLP20NativeTargeted150MiBSourceReceipt(t *testing.T){
 testAgentCLP20NativeTargeted150MiBSourceReceipt(t,false)
}

// Exercise the actual UCC compiler, native worker, compact provider wire,
// durable UNKNOWN checkpoint and explicit continuation in the same fixture.
func TestAgentCLP20NativeCompactTargeted150MiBSourceReceipt(t *testing.T){
 testAgentCLP20NativeTargeted150MiBSourceReceipt(t,true)
}

func testAgentCLP20NativeTargeted150MiBSourceReceipt(t *testing.T,compact bool){
 mode:="legacy";if compact{mode="uce"}
 t.Setenv("TASKDECK_EDIT_MODE",mode)
 s,id:=newAgentConversationFixture(t,"stateless")
 s.AgentCollectionCall=nil // real native worker, not protocol fixture
 _,testFile,_,ok:=runtime.Caller(0);if !ok{t.Fatal("cannot locate runtime")}
 entry:=filepath.Clean(filepath.Join(filepath.Dir(testFile),"..","..","..","python_patch_entry.py"))
 if _,err:=os.Stat(entry);err!=nil{t.Fatal(err)}
 python,err:=exec.LookPath("python3");if err!=nil{t.Fatal(err)}
 t.Setenv("TASKDECK_PATCH_RUNTIME",entry);t.Setenv("TASKDECK_PATCH_PYTHON",python)
 native:=sessionpkg.NewManager(1<<20)
 s.Sessions=native
 t.Cleanup(func(){native.Shutdown(2*time.Second)})
 identity,err:=patchtool.ReadProjectIdentity(s.Workspace);if err!=nil{t.Fatal(err)}
 const marker="CLP20_TARGET_NEAR_END_91cf"
 const size=150<<20
 path:=filepath.Join(s.Workspace,"large_source.c")
 f,err:=os.Create(path);if err!=nil{t.Fatal(err)}
 hash:=sha256.New();sourceWriter:=io.MultiWriter(f,hash)
 // Fixed 128-byte lines, not NUL-filled sparse bytes: the search backend
 // must actually inspect text beyond its default 64 MiB search limit.
 row:=strings.Repeat(" ",124)+"//x\n"
 block:=strings.Repeat(row,(1<<20)/len(row))
 for n:=0;n<149;n++{if _,err=io.WriteString(sourceWriter,block);err!=nil{f.Close();t.Fatal(err)}}
 tail:=fmt.Sprintf("int %s(void) { return 17; }\n",marker)
 remaining:=size-149*len(block)-len(tail)
 if _,err=io.WriteString(sourceWriter,strings.Repeat(row,remaining/len(row))+strings.Repeat(" ",remaining%len(row))+tail);err!=nil{f.Close();t.Fatal(err)}
 if err=f.Close();err!=nil{t.Fatal(err)}
 before:=fmt.Sprintf("%x",hash.Sum(nil))
 req,err:=agentNativeCollectionRequest(fmt.Sprintf(`{"id":"clp20-target","actions":[{"type":"search","paths":["large_source.c"],"query":%q,"context_lines":0,"max_matches":2,"report_coverage":true,"must_find":true}],"limits":{"max_search_file_bytes":200000000}}`,marker),identity,false)
 if err!=nil{t.Fatal(err)}
 callArgs:=string(req)
 if compact{
  raw,e:=json.Marshal(map[string]any{"c":"search large_source.c ctx=0 max=2 coverage must\n"+marker,"limits":map[string]int{"max_search_file_bytes":200000000}})
  if e!=nil{t.Fatal(e)}
  callArgs=string(raw)
  if _,e=agentNativeCollectionRequest(callArgs,identity,false);e!=nil{t.Fatal(e)}
 }
 // Exercise the whole real native read -> provider UNKNOWN -> restart path.
 // The provider alone is simulated; no second local collector is installed.
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 initial,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 initial.RetryMode=agentchat.RetryOff
 initial.AutoContinueText=false
 initial,err=store.Save(initial,initial.Revision);if err!=nil{t.Fatal(err)}
 calls:=0
 receipt:=""
 readReceipt:=func(payload []byte)string{
  t.Helper()
  var wire struct{Input []map[string]any}
  if json.Unmarshal(payload,&wire)!=nil{t.Fatal("invalid provider payload")}
  got:="";n:=0
  for _,it:=range wire.Input{if it["type"]=="function_call_output"&&it["call_id"]=="large-read"{n++;got,_=it["output"].(string)}}
  if n!=1||got==""{t.Fatal("native receipt missing or duplicated")}
  return got
 }
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  calls++
  switch calls{
  case 1:return agentchat.ResponsesResult{ResponseID:"before-read",Calls:[]agentchat.FunctionCall{{CallID:"large-read",Name:"taskdeck_collect_workspace",Arguments:callArgs}}},nil
  case 2:receipt=readReceipt(payload);return agentchat.ResponsesResult{},&agentchat.ProviderError{Code:"RESPONSE_HEADER_TIMEOUT",Retryable:true,Ambiguous:true}
  default:t.Fatal("unexpected provider replay");return agentchat.ResponsesResult{},nil
  }
 }
 endpoint:="/api/agent/sessions/"+id+"/messages"
 w:=invokeAI(t,s.agentChatSessionItemAPI,"POST",endpoint,map[string]any{"message":"Inspect the exact target without collecting the whole source","confirm_external":true,"expected_revision":initial.Revision})
 if w.Code<400||calls!=2||receipt==""{t.Fatalf("expected failed continuation after actual native read: HTTP %d calls %d %s",w.Code,calls,w.Body)}
 saved,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if saved.Status!="failed"||saved.ProviderRun==nil||saved.ProviderRun.Kind!="collection"||saved.ProviderRun.Phase!="unknown"||saved.ProviderRun.CallID!="large-read"{t.Fatal("actual native receipt not durable at UNKNOWN checkpoint")}
 canonical:=saved.History[len(saved.History)-1]
 if canonical.Type!="function_call_output"||canonical.CallID!="large-read"{t.Fatal("wrong durable receipt binding")}
 wireReceipt:=receipt
 if compact{
  projected,ok:=agentchat.CompactNativeCollectionObservation(canonical.Content)
  if !ok||projected!=wireReceipt||canonical.Content==wireReceipt||!strings.Contains(wireReceipt,marker){t.Fatal("compact wire lost native source or canonical binding")}
  receipt=canonical.Content
 }else if canonical.Content!=receipt{t.Fatal("legacy receipt not byte exact")}
 var obs struct{Status string;EvidenceVerified bool `json:"evidence_verified"`;Text string `json:"text_excerpt"`;Zip string `json:"result_zip"`;TXT string `json:"result_text"`;RunID string `json:"run_id"`}
 if err=json.Unmarshal([]byte(receipt),&obs);err!=nil{t.Fatal(err)}
 if obs.Status!="PASS"||!obs.EvidenceVerified||obs.RunID==""||obs.Zip==""||obs.TXT==""||!strings.Contains(obs.Text,marker)||len(receipt)>256<<10{t.Fatalf("native targeted receipt not verified/bounded: status=%s verified=%t bytes=%d run=%s excerpt=%s",obs.Status,obs.EvidenceVerified,len(receipt),obs.RunID,obs.Text)}
 if _,err=agentNativeCollectionArtifactPath(s.Workspace,obs.Zip,".zip");err!=nil{t.Fatal(err)}
 if _,err=agentNativeCollectionArtifactPath(s.Workspace,obs.TXT,".txt");err!=nil{t.Fatal(err)}
 source,err:=os.Open(path);if err!=nil{t.Fatal(err)}
 hash.Reset();n,err:=io.Copy(hash,source);source.Close()
 if err!=nil||n!=size||fmt.Sprintf("%x",hash.Sum(nil))!=before{t.Fatal("native COLLECT modified source")}
 x:=agentchat.Session{History:[]agentchat.HistoryItem{{Type:"user",Content:"Inspect the exact target without collecting the whole source"},{Type:"function_call",CallID:"large-read",Name:"taskdeck_collect_workspace",Arguments:callArgs}}}
 result:=agentchat.HistoryItem{Type:"function_call_output",CallID:"large-read",Content:receipt}
 for _,api:=range []string{"responses","chat_completions"}{
  cfg:=agentchat.RequestConfig{Model:"m",Mode:agentchat.Stateless,Instructions:"Current native policy",Next:[]agentchat.HistoryItem{result},EnableCollectionTool:true,EnableCompactCollectionTool:compact,MaxOutputTokens:8192}
  provider:=agentchat.ProviderConfig{APIType:api}
  model:=agentchat.ModelConfig{MaxInputTokens:65536}
  body,e:=agentBuildContextRequest(x,model,provider,cfg);if e!=nil{t.Fatal(e)}
  var wire struct{Input []map[string]any}
  if json.Unmarshal(body,&wire)!=nil{t.Fatal("bad canonical payload")}
  count:=0
  for _,it:=range wire.Input{if it["type"]=="function_call_output"&&it["call_id"]=="large-read"{count++;if it["output"]!=wireReceipt{t.Fatal("native receipt projection changed")}}}
  if count!=1{t.Fatal("native receipt omitted/duplicated")}
  if api=="chat_completions"{
   converted,e:=agentchat.BuildChatCompletionsRequest(body);if e!=nil{t.Fatal(e)}
   var target struct{Messages []map[string]any}
   if json.Unmarshal(converted,&target)!=nil{t.Fatal("bad target format")}
   count=0;for _,it:=range target.Messages{if it["tool_call_id"]=="large-read"{count++;if it["content"]!=wireReceipt{t.Fatal("target wire changed native receipt projection")}}}
   if count!=1{t.Fatal("target wire lost receipt")}
  }
  cfg.Next[0].Content=strings.Repeat("x",(512<<10)+1)
  if bad,e:=agentBuildContextRequest(x,model,provider,cfg);e==nil||len(bad)!=0{t.Fatal("mandatory overflow silently accepted")}
 }
 artifactsBefore,err:=filepath.Glob(filepath.Join(s.Workspace,"artifacts","patch_tool_code_collections","CODE_COLLECTION_RESULT_*.zip"));if err!=nil||len(artifactsBefore)!=1{t.Fatalf("expected one native artifact, got %v %v",artifactsBefore,err)}
 restarted:=&Server{Workspace:s.Workspace,Config:s.Config,ConnectionSecrets:s.ConnectionSecrets,AgentChatPack:s.AgentChatPack,Sessions:native}
 restarted.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  calls++
  if calls!=3||readReceipt(payload)!=wireReceipt||!strings.Contains(string(payload),"NEW continuation"){t.Fatal("restart did not use exact saved native receipt as a new continuation")}
  return agentchat.ResponsesResult{Text:"Targeted observation verified; no further read required.",ResponseID:"after-resume"},nil
 }
 reopened,err:=restarted.agentChatStore();if err!=nil{t.Fatal(err)}
 restarted.agentReconcilePendingOnStartup(context.Background())
 restarted.processAgentAutoFeedbackSession(context.Background(),reopened,id)
 if calls!=2{t.Fatal("startup replayed UNKNOWN provider request")}
 resume:=map[string]any{"message":"Resume original task","confirm_external":true,"expected_revision":saved.Revision,"request_id":"native-large-resume","resume_collection_run_id":saved.ProviderRun.ID}
 w=invokeAI(t,restarted.agentChatSessionItemAPI,"POST",endpoint,resume)
 if w.Code!=200||calls!=3{t.Fatalf("resume: HTTP %d calls=%d %s",w.Code,calls,w.Body)}
 final,err:=reopened.Get(id,"local");if err!=nil{t.Fatal(err)}
 if len(final.History)<len(saved.History)||!reflect.DeepEqual(final.History[:len(saved.History)],saved.History)||len(final.CollectionResumeHistory)!=1||final.CollectionResumeHistory[0].ReceiptSHA256!=agentchat.ProviderPayloadDigest([]byte(receipt)){t.Fatal("resume changed canonical receipt or lost UNKNOWN audit")}
 artifactsAfter,err:=filepath.Glob(filepath.Join(s.Workspace,"artifacts","patch_tool_code_collections","CODE_COLLECTION_RESULT_*.zip"));if err!=nil||!reflect.DeepEqual(artifactsAfter,artifactsBefore){t.Fatal("native read rerun on resume")}
 w=invokeAI(t,restarted.agentChatSessionItemAPI,"POST",endpoint,resume)
 if w.Code!=200||calls!=3{t.Fatal("duplicate resume egress")}
 t.Logf("real native source=%d bytes, run=%s, receipt=%d bytes, original SHA256 unchanged; UNKNOWN restart/resume exactly once",n,obs.RunID,len(receipt))
}

// Exercise real native line proofs after external writes between provider turns.
// No replacement collector, no external provider, no implicit Patch approval.
func TestAgentCLP20NativeRangeExternalMutationInvalidatesCoverage(t *testing.T) {
 testAgentCLP20NativeRangeExternalMutation(t,false)
}

// Selected by the existing early PriorityManifest gate.
func TestPriorityManifestNativeCompactRangeCoverage(t *testing.T) {
 testAgentCLP20NativeRangeExternalMutation(t,true)
}

func testAgentCLP20NativeRangeExternalMutation(t *testing.T,compact bool) {
 mode:="legacy";if compact{mode="uce"}
 t.Setenv("TASKDECK_EDIT_MODE", mode)
 s, id := newAgentConversationFixture(t, "stateless")
 s.AgentCollectionCall = nil
 _, testFile, _, ok := runtime.Caller(0)
 if !ok { t.Fatal("cannot locate runtime") }
 entry := filepath.Clean(filepath.Join(filepath.Dir(testFile), "..", "..", "..", "python_patch_entry.py"))
 if _, err := os.Stat(entry); err != nil { t.Fatal(err) }
 python, err := exec.LookPath("python3")
 if err != nil { t.Fatal(err) }
 t.Setenv("TASKDECK_PATCH_RUNTIME", entry)
 t.Setenv("TASKDECK_PATCH_PYTHON", python)
 native := sessionpkg.NewManager(1 << 20)
 s.Sessions = native
 t.Cleanup(func() { native.Shutdown(2*time.Second) })
 path := filepath.Join(s.Workspace, "clp20_mutation.go")
 const a = "package fixture\n// CLP20_REVISION_A\n"
 const b = "package fixture\n// CLP20_REVISION_B\n"
 if err := os.WriteFile(path, []byte(a), 0600); err != nil { t.Fatal(err) }
 expected := []string{a,a,b,b,a}
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 revisions := []string{}
 receipts := map[string]string{}
 runs := map[string]bool{}
 calls := 0
 s.AgentChatCall = func(_ context.Context, _ agentchat.ProviderConfig, _ string, payload []byte) (agentchat.ResponsesResult,error) {
  calls++
  if calls > 1 {
   var wire struct { Input []map[string]any }
   if err := json.Unmarshal(payload, &wire); err != nil { t.Fatal(err) }
   key := fmt.Sprintf("mutation-read-%d", calls-1)
   receipt := ""
   n := 0
   for _, item := range wire.Input {
    if item["type"] == "function_call_output" && item["call_id"] == key {
     n++
     receipt, _ = item["output"].(string)
    }
   }
   if n != 1 || receipt == "" { t.Fatal("missing or duplicate current receipt") }
   wireReceipt:=receipt
   if compact {
    saved,e:=store.Get(id,"local");if e!=nil{t.Fatal(e)}
    canonical:="";count:=0
    for _,item:=range saved.History{if item.Type=="function_call_output"&&item.CallID==key{canonical=item.Content;count++}}
    projected,ok:=agentchat.CompactNativeCollectionObservation(canonical)
    if count!=1||!ok||receipt!=projected||receipt==canonical{t.Fatal("compact wire does not match durable native receipt")}
    receipt=canonical
   }
   receipts[key] = receipt
   var o struct {
    Status string
    EvidenceVerified bool `json:"evidence_verified"`
    RunID string `json:"run_id"`
    Text string `json:"text_excerpt"`
    Lines []struct {
     Path string `json:"path"`
     Revision string `json:"source_revision_sha256"`
     First uint64 `json:"start_line"`
     Last uint64 `json:"end_line"`
    } `json:"native_line_reads"`
   }
   if err := json.Unmarshal([]byte(receipt), &o); err != nil { t.Fatal(err) }
   if o.Status != "PASS" || !o.EvidenceVerified || o.RunID == "" || runs[o.RunID] ||
    len(o.Lines) != 1 || o.Lines[0].Path != "clp20_mutation.go" || o.Lines[0].First != 1 ||
    o.Lines[0].Last != 2 || len(o.Lines[0].Revision) != 64 {
    t.Fatalf("expected verified native line proof: %+v", o)
   }
   runs[o.RunID] = true
   revisions = append(revisions, o.Lines[0].Revision)
   current, err := os.ReadFile(path)
   if err != nil || string(current) != expected[calls-2] { t.Fatal("native collection modified source") }
   marker := "CLP20_REVISION_A"
   if expected[calls-2] == b { marker = "CLP20_REVISION_B" }
   if !strings.Contains(o.Text, marker)||!strings.Contains(wireReceipt,marker) { t.Fatal("native observation stale after external edit") }
  }
  if calls == 6 { return agentchat.ResponsesResult{ResponseID:"done", Text:"Verified the changing source."},nil }
  if calls > 6 { t.Fatalf("unexpected provider call %d", calls) }
  // Explicit fixture mutation between real native reads; this is NOT Patch.
  if calls == 3 || calls == 5 {
   if err := os.WriteFile(path, []byte(expected[calls-1]), 0600); err != nil { t.Fatal(err) }
  }
  args := fmt.Sprintf(`{"id":"mutation-%d","actions":[{"type":"range","path":"clp20_mutation.go","start_line":1,"end_line":2}]}`,calls)
  if compact {raw,e:=json.Marshal(map[string]string{"c":"read clp20_mutation.go 1:2"});if e!=nil{t.Fatal(e)};args=string(raw)}
  return agentchat.ResponsesResult{ResponseID:fmt.Sprintf("reply-%d",calls),Calls:[]agentchat.FunctionCall{{CallID:fmt.Sprintf("mutation-read-%d",calls),Name:"taskdeck_collect_workspace",Arguments:args}}},nil
 }
 w := invokeAI(t,s.agentChatSessionItemAPI,"POST","/api/agent/sessions/"+id+"/messages",map[string]any{"message":"Audit the file read-only","confirm_external":true,"expected_revision":1})
 if w.Code != 200 || calls != 6 || len(runs) != 5 { t.Fatalf("HTTP=%d calls=%d native runs=%d body=%s",w.Code,calls,len(runs),w.Body) }
 if revisions[0] != revisions[1] || revisions[2] != revisions[3] || revisions[0] == revisions[2] || revisions[0] != revisions[4] {
  t.Fatalf("source revision mismatch: %v",revisions)
 }
 saved, err := store.Get(id,"local")
 if err != nil { t.Fatal(err) }
 g, ok := saved.ReadCollectionGuard()
 if !ok || g.Counters.NativeReads != 5 || g.Counters.NewEvidence != 3 || g.Counters.DuplicateEvidence != 2 || g.Counters.UnknownEvidence != 0 || len(saved.ToolCalls) != 0 {
  t.Fatalf("external mutation incorrectly classified: %+v",g)
 }
 n := 0
 for _, item := range saved.History {
  if item.Type == "function_call_output" {
   n++
   if item.Content != receipts[item.CallID] { t.Fatal("native receipt changed in journal") }
  }
 }
 if n != 5 { t.Fatalf("canonical receipt count %d",n) }
 artifacts, err := filepath.Glob(filepath.Join(s.Workspace,"artifacts","patch_tool_code_collections","CODE_COLLECTION_RESULT_*.zip"))
 if err != nil || len(artifacts) != 5 { t.Fatalf("native artifact count %d: %v",len(artifacts),err) }
}

// Real Legacy approval, native Python PATCH, sync, feedback and native
// COLLECT on both sides. Wrapper success or a partial write is not acceptance.
func TestAgentCLP20NativePatchMutationGuardMatrix(t *testing.T) {
	// This fixture asserts the exact verbose legacy wire contract, not UCP.
	t.Setenv("TASKDECK_EDIT_MODE", "legacy")
 for _, tc := range []struct {
  name, body, decision, nativeStatus, finalSource string
  executed bool
  finalPath string
 }{
  {"rejected", "print('must not execute')\n", "reject", "", "package fixture\n// BEFORE\n", false, "clp20_patch.go"},
  {"noop", "print('no source change')\n", "approve", "PASS", "package fixture\n// BEFORE\n", true, "clp20_patch.go"},
  {"changed", "from pathlib import Path\nPath('clp20_patch.go').write_text('package fixture\\n// AFTER\\n')\n", "approve", "PASS", "package fixture\n// AFTER\n", true, "clp20_patch.go"},
  {"partial_failure", "from pathlib import Path\nPath('clp20_patch.go').write_text('package fixture\\n// PARTIAL\\n')\nraise RuntimeError('fixture failure after write')\n", "approve", "FAIL", "package fixture\n// PARTIAL\n", true, "clp20_patch.go"},
  {"rename", "from pathlib import Path\nPath('clp20_patch.go').rename('clp20_renamed.go')\n", "approve", "PASS", "package fixture\n// BEFORE\n", true, "clp20_renamed.go"},
  {"delete_replace", "from pathlib import Path\nPath('clp20_patch.go').unlink()\nPath('clp20_replacement.go').write_text('package fixture\\n// AFTER\\n')\n", "approve", "PASS", "package fixture\n// AFTER\n", true, "clp20_replacement.go"},
 } {
  t.Run(tc.name, func(t *testing.T) {
   s, id := newAgentConversationFixture(t, "stateless")
   s.AgentCollectionCall = nil
   _, testFile, _, ok := runtime.Caller(0)
   if !ok { t.Fatal("cannot locate runtime") }
   entry := filepath.Clean(filepath.Join(filepath.Dir(testFile), "..", "..", "..", "python_patch_entry.py"))
   if _, err := os.Stat(entry); err != nil { t.Fatal(err) }
   python, err := exec.LookPath("python3")
   if err != nil { t.Fatal(err) }
   t.Setenv("TASKDECK_PATCH_RUNTIME", entry)
   t.Setenv("TASKDECK_PATCH_PYTHON", python)
   native := sessionpkg.NewManager(1 << 20)
   s.Sessions = native
   t.Cleanup(func(){ native.Shutdown(2*time.Second) })
   identity, err := patchtool.ReadProjectIdentity(s.Workspace)
   if err != nil { t.Fatal(err) }
   const before = "package fixture\n// BEFORE\n"
   path := filepath.Join(s.Workspace,"clp20_patch.go")
   if err := os.WriteFile(path, []byte(before), 0600); err != nil { t.Fatal(err) }
   patchCode := fmt.Sprintf("# TASKDECK_PROJECT_KEY: %s\n# TASKDECK_PROJECT_ID: %s\n%s",identity.Key,identity.ID,tc.body)
   args,err := json.Marshal(map[string]string{"name":"CLP20 fixture "+tc.name,"patch_python":patchCode})
   if err != nil { t.Fatal(err) }
   endpoint := "/api/agent/sessions/"+id
   store,err := s.agentChatStore()
   if err != nil { t.Fatal(err) }
   calls := 0
   readReceipts := map[string]string{}
   nativeReads := map[string]bool{}
   revisions := []string{}
   patchReceipt := ""
   s.AgentChatCall = func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
    calls++
    var wire struct { Input []map[string]any }
    if json.Unmarshal(payload,&wire)!=nil { t.Fatal("invalid provider payload") }
    receiptFor := func(key string) string {
     t.Helper()
     n:=0; out:=""
     for _,item:=range wire.Input {
      if item["type"]=="function_call_output"&&item["call_id"]==key { n++;out,_=item["output"].(string) }
     }
     if n!=1||out=="" { t.Fatalf("receipt %s count=%d",key,n) }
     return out
    }
    if calls==2||calls==3||calls==5||calls==6 {
     key:=fmt.Sprintf("read-%d",calls-1)
     raw:=receiptFor(key)
     readReceipts[key]=raw
     var obs struct {
      Status string
      Verified bool `json:"evidence_verified"`
      RunID string `json:"run_id"`
      Lines []struct{ Path string `json:"path"`; Revision string `json:"source_revision_sha256"` } `json:"native_line_reads"`
     }
     if json.Unmarshal([]byte(raw),&obs)!=nil||obs.Status!="PASS"||!obs.Verified||obs.RunID==""||nativeReads[obs.RunID]||len(obs.Lines)!=1 { t.Fatalf("bad native read: %s",raw) }
     expected:=before
     expectedPath:="clp20_patch.go"
     if calls>=5 { expected=tc.finalSource;expectedPath=tc.finalPath }
     if obs.Lines[0].Path!=expectedPath{t.Fatalf("native proof path=%q want=%q",obs.Lines[0].Path,expectedPath)}
     digest:=fmt.Sprintf("%x",sha256.Sum256([]byte(expected)))
     if obs.Lines[0].Revision!=digest { t.Fatalf("unexpected native revision %s want %s",obs.Lines[0].Revision,digest) }
     revisions=append(revisions,obs.Lines[0].Revision)
     nativeReads[obs.RunID]=true
    }
    if calls==4 {
     if receiptFor("matrix-patch")!=patchReceipt { t.Fatal("Patch feedback mutated the exact receipt") }
    }
    if calls==3 { return agentchat.ResponsesResult{ResponseID:"proposal",Calls:[]agentchat.FunctionCall{{CallID:"matrix-patch",Name:"taskdeck_submit_patch",Arguments:string(args)}}},nil }
    if calls==6 { return agentchat.ResponsesResult{ResponseID:"done",Text:"Native observations inspected; no acceptance claim."},nil }
    if calls>6 { t.Fatalf("unexpected provider call %d",calls) }
    readPath:="clp20_patch.go";if calls>=4{readPath=tc.finalPath}
    return agentchat.ResponsesResult{ResponseID:fmt.Sprintf("reply-%d",calls),Calls:[]agentchat.FunctionCall{{CallID:fmt.Sprintf("read-%d",calls),Name:"taskdeck_collect_workspace",Arguments:fmt.Sprintf(`{"actions":[{"type":"range","path":%q,"start_line":1,"end_line":2}]}`,readPath)}}},nil
   }
   w:=invokeAI(t,s.agentChatSessionItemAPI,"POST",endpoint+"/messages",map[string]any{"message":"Fix the fixture defect","confirm_external":true,"expected_revision":1})
   if w.Code!=200||calls!=3 { t.Fatalf("proposal HTTP=%d calls=%d %s",w.Code,calls,w.Body) }
   x,err:=store.Get(id,"local")
   if err!=nil { t.Fatal(err) }
   g,ok:=x.ReadCollectionGuard()
   if !ok||g.Counters.NativeReads!=2||g.Counters.NewEvidence!=1||g.Counters.DuplicateEvidence!=1||g.Counters.PatchProposals!=1||g.Counters.Progress.ReadsSinceProgress!=2||len(x.ToolCalls)!=1||x.ToolCalls[0].Status!="pending" { t.Fatal("proposal changed source evidence or progress") }
   w=invokeAI(t,s.agentChatSessionItemAPI,"POST",endpoint+"/tools/matrix-patch/decision",map[string]any{"action":tc.decision,"confirm_execution":tc.executed,"expected_revision":x.Revision})
   if w.Code!=200 { t.Fatalf("decision HTTP=%d %s",w.Code,w.Body) }
   x,err=store.Get(id,"local")
   if err!=nil { t.Fatal(err) }
   if tc.executed {
    call:=x.ToolCalls[0]
    if call.Status!="running"||call.PatchSessionID=="" { t.Fatalf("native Patch not dispatched: %+v",call) }
    deadline:=time.Now().Add(90*time.Second)
    var final sessionpkg.ProtocolItemState
    for time.Now().Before(deadline) {
     state,e:=native.ProtocolState(call.PatchSessionID)
     if e==nil {
      for _,item:=range state.Items {
       if item.Index==call.SelectedIndex&&item.Name==filepath.Base(call.QueuePath)&&(item.Status=="PASS"||item.Status=="FAIL"||item.Status=="PREFLIGHT_FAIL"||item.Status=="INCOMPLETE") { final=item;break }
      }
     }
     if final.RunID!="" { break }
     time.Sleep(100*time.Millisecond)
    }
    if final.RunID==""||final.Status!=tc.nativeStatus { t.Fatalf("unexpected actual native result: %+v",final) }
    w=invokeAI(t,s.agentChatSessionItemAPI,"POST",endpoint+"/sync",map[string]any{})
    if w.Code!=200 { t.Fatalf("sync HTTP=%d %s",w.Code,w.Body) }
    x,err=store.Get(id,"local")
    if err!=nil { t.Fatal(err) }
    wantStatus:="done";if tc.nativeStatus=="FAIL"{wantStatus="error"}
    if x.ToolCalls[0].Status!=wantStatus||x.ToolCalls[0].RunID!=final.RunID { t.Fatalf("native result not adopted: %+v",x.ToolCalls[0]) }
   } else {
    if x.ToolCalls[0].Status!="rejected"||x.ToolCalls[0].PatchSessionID!=""||x.ToolCalls[0].QueuePath!="" { t.Fatal("rejected Patch executed") }
   }
   if tc.finalPath!="clp20_patch.go"{if _,e:=os.Stat(path);!os.IsNotExist(e){t.Fatalf("original source should be absent after mutation: %v",e)}}
   contents,err:=os.ReadFile(filepath.Join(s.Workspace,tc.finalPath))
   if err!=nil||string(contents)!=tc.finalSource { t.Fatalf("actual fixture source=%q err=%v",contents,err) }
   g,ok=x.ReadCollectionGuard()
   if !ok||g.Counters.Progress.ReadsSinceProgress!=2||g.Counters.VerifiedProgressEvents!=0 { t.Fatal("native result falsely reset progress") }
   if tc.executed {
    if g.Counters.PatchExecutions!=1||g.Coverage==nil||!g.Coverage.Evicted||len(g.Coverage.Entries)!=0 { t.Fatalf("possible mutation did not invalidate coverage: %+v",g) }
   } else if g.Counters.PatchExecutions!=0||g.Coverage==nil||len(g.Coverage.Entries)!=1 { t.Fatal("rejection discarded valid coverage") }
   patchReceipt=strings.TrimSpace(x.ToolCalls[0].Result)
   if patchReceipt=="" { t.Fatal("missing exact Patch result") }
   w=invokeAI(t,s.agentChatSessionItemAPI,"POST",endpoint+"/tools/matrix-patch/continue",map[string]any{"confirm_external":true,"expected_revision":x.Revision})
   if w.Code!=200||calls!=6||len(nativeReads)!=4 { t.Fatalf("feedback HTTP=%d calls=%d native reads=%d %s",w.Code,calls,len(nativeReads),w.Body) }
   x,err=store.Get(id,"local")
   if err!=nil { t.Fatal(err) }
   g,ok=x.ReadCollectionGuard()
   if !ok||g.Counters.NativeReads!=4||g.Counters.Progress.ReadsSinceProgress!=4||g.Counters.VerifiedProgressEvents!=0||!x.ToolCalls[0].FeedbackSent||x.ToolCalls[0].FeedbackStatus!="acknowledged" { t.Fatalf("bad final guard or ACK: %+v",g) }
   if tc.executed {
    if g.Counters.PatchExecutions!=1||g.Counters.NewEvidence!=1||g.Counters.UnknownEvidence!=1||g.Counters.DuplicateEvidence!=2 { t.Fatalf("post-mutation proof was not conservative: %+v",g.Counters) }
   } else if g.Counters.PatchExecutions!=0||g.Counters.DuplicateEvidence!=3||g.Counters.NewEvidence!=1 { t.Fatalf("rejected Patch changed evidence: %+v",g.Counters) }
   if g.Coverage==nil||len(g.Coverage.Entries)!=1{t.Fatal("expected only current path proof")}
   key,ok:=cp.NewCoverageKey(g.Counters.Objective,tc.finalPath,fmt.Sprintf("%x",sha256.Sum256([]byte(tc.finalSource))))
   if !ok||g.Coverage.Entries[0].Key!=key{t.Fatal("stale deleted or renamed path coverage retained")}
   n:=0
   for _,item:=range x.History {
    if item.Type=="function_call_output" {
     n++
     want:=readReceipts[item.CallID]
     if item.CallID=="matrix-patch" { want=patchReceipt }
     if want==""||item.Content!=want { t.Fatal("canonical receipt mutated") }
    }
   }
   if n!=5||len(revisions)!=4 { t.Fatalf("wrong receipt count %d",n) }
   w=invokeAI(t,s.agentChatSessionItemAPI,"POST",endpoint+"/tools/matrix-patch/continue",map[string]any{"confirm_external":true,"expected_revision":x.Revision})
   if w.Code<400||calls!=6 { t.Fatal("acknowledged Patch result replayed") }
  })
 }
}
