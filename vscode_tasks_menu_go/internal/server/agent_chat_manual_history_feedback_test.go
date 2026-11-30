package server

import (
 "context"
 "encoding/json"
 "fmt"
 "net/http"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

// Model the reported incident: auto selection was refused after native start,
// the owner then executed the same approved ZIP in the native Patch panel.
func agentManualPatchHistoryFixture(t *testing.T) (*Server,string,string) {
 t.Helper()
 s,id,_:=agentPendingCallFixture(t,true)
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 approve:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,
  "/api/agent/sessions/"+id+"/tools/call_agent_001/decision",
  map[string]any{"action":"approve","confirm_execution":true,"expected_revision":x.Revision})
 if approve.Code!=200{t.Fatalf("cannot queue approved patch: %d %s",approve.Code,approve.Body)}
 x,err=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 call:=&x.ToolCalls[0]
 if call.QueuePath==""||call.ApprovalExpiresAt==nil||len(call.PackageSHA256)!=64{
  t.Fatalf("missing immutable approval receipt: %+v",call)
 }
 call.Status="unknown"
 call.Result="Workspace changed after the native session started; selection refused. Inspect the existing Patch session."
 call.PatchSessionID="original-native-session-before-selection"
 call.SelectedIndex=0
 call.PromptID=""
 call.RunID=""
 x.Status="tool_unknown"
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 original:=filepath.Join(s.Workspace,filepath.FromSlash(call.QueuePath))
 archive:=filepath.Join(s.Workspace,"patchs","patched")
 if err=os.MkdirAll(archive,0700);err!=nil{t.Fatal(err)}
 name:=filepath.Base(call.QueuePath)
 if err=os.Rename(original,filepath.Join(archive,name));err!=nil{t.Fatal(err)}
 identity,err:=patchtool.ReadProjectIdentity(s.Workspace);if err!=nil{t.Fatal(err)}
 history:=filepath.Join(s.Workspace,"artifacts","patch_tool","history")
 if err=os.MkdirAll(history,0700);err!=nil{t.Fatal(err)}
 report:=map[string]any{
  "format":"python-patch-tool-last-run","format_version":2,
  "project_identity":identity,"run_id":"manual-native-run-20261123",
  "finished_at":time.Now().UTC().Format(time.RFC3339Nano),
  "selected":[]string{name},"execution_order":[]string{name},
  "results":[]map[string]any{{"name":name,"kind":"PATCH","status":"PASS","rc":0}},
 }
 payload,err:=json.Marshal(report);if err!=nil{t.Fatal(err)}
 if err=os.WriteFile(filepath.Join(history,"manual-success.json"),payload,0600);err!=nil{t.Fatal(err)}
 return s,id,name
}

func TestAgentManualPatchSuccessReconcilesWithoutReExecution(t *testing.T) {
 s,id,_:=agentManualPatchHistoryFixture(t)
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 beforeSHA:=x.ToolCalls[0].PackageSHA256
 w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,
  "/api/agent/sessions/"+id+"/sync",map[string]any{})
 if w.Code!=200{t.Fatalf("sync: %d %s",w.Code,w.Body)}
 x,err=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if x.Status!="waiting_tool"||x.ToolCalls[0].Status!="done"||
   x.ToolCalls[0].RunID!="manual-native-run-20261123"||
   x.ToolCalls[0].PackageSHA256!=beforeSHA||
   !strings.Contains(x.ToolCalls[0].Result,`"source":"native_patch_history_manual"`)||
   !strings.Contains(x.ToolCalls[0].Result,`"agent_auto_selection_refused":true`){
  t.Fatalf("manual Native PASS was not reconciled with original approval: %+v",x.ToolCalls[0])
 }
 if x.ToolCalls[0].FeedbackSent{t.Fatal("sync sent provider data without consent")}
}

func TestAgentManualPatchGetLastResultSendsOnceToAI(t *testing.T) {
 s,id,_:=agentManualPatchHistoryFixture(t)
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 requests:=0
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  requests++
  if !strings.Contains(string(payload),`"call_id":"call_agent_001"`)||
     !strings.Contains(string(payload),"native_patch_history_manual")||
     !strings.Contains(string(payload),"manual-native-run-20261123"){
   t.Fatalf("wrong manual receipt sent to provider: %s",payload)
  }
  return agentchat.ResponsesResult{ResponseID:"manual-ack",Text:"Manual Patch completion received."},nil
 }
 url:="/api/agent/sessions/"+id+"/tools/call_agent_001/recover"
 sent:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,url,
  map[string]any{"action":"send_existing","confirm_external":true,"expected_revision":x.Revision})
 if sent.Code!=200{t.Fatalf("Get last result failed: %d %s",sent.Code,sent.Body)}
 x,err=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if requests!=1||x.ToolCalls[0].Status!="done"||
    x.ToolCalls[0].FeedbackStatus!="acknowledged"{
  t.Fatalf("manual PASS was not delivered exactly once: requests=%d state=%+v",requests,x)
 }
 duplicate:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,url,
  map[string]any{"action":"send_existing","confirm_external":true,"expected_revision":x.Revision})
 if duplicate.Code!=409{t.Fatalf("manual success delivered twice: %d",duplicate.Code)}
 if requests!=1{t.Fatal("manual Native run was duplicated or feedback replayed")}
}

func TestAgentManualPatchAutoFeedbackWhenEnabled(t *testing.T){
 s,id,_:=agentManualPatchHistoryFixture(t)
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 x.AutoFeedback=true
 x.AutoFeedbackPersistent=true
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 calls:=0
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  calls++
  if !strings.Contains(string(payload),"native_patch_history_manual"){t.Fatal("missing verified manual outcome")}
  return agentchat.ResponsesResult{ResponseID:"manual-auto-ack",Text:"OK"},nil
 }
 s.runAgentAutoFeedback(context.Background())
 x,err=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if calls!=1||x.ToolCalls[0].Status!="done"||x.ToolCalls[0].FeedbackStatus!="acknowledged"{
  t.Fatalf("automatic manual-result reconciliation failed: calls=%d state=%+v",calls,x.ToolCalls)
 }
 s.runAgentAutoFeedback(context.Background())
 if calls!=1{t.Fatal("automatically resent manual result")}
}

func TestAgentManualPatchHistoryMustBeUniqueAndBounded(t *testing.T){
 for _,tc:=range []string{"ambiguous_second_run","missing_finished_timestamp","wrong_archived_zip"}{
  t.Run(tc,func(t *testing.T){
   s,id,_:=agentManualPatchHistoryFixture(t)
   history:=filepath.Join(s.Workspace,"artifacts","patch_tool","history","manual-success.json")
   raw,err:=os.ReadFile(history);if err!=nil{t.Fatal(err)}
   var report map[string]any
   if err=json.Unmarshal(raw,&report);err!=nil{t.Fatal(err)}
   switch tc {
   case "ambiguous_second_run":
    report["run_id"]="manual-duplicate-run"
    b,_:=json.Marshal(report)
    if err=os.WriteFile(filepath.Join(filepath.Dir(history),"second-run.json"),b,0600);err!=nil{t.Fatal(err)}
   case "missing_finished_timestamp":
    delete(report,"finished_at")
    b,_:=json.Marshal(report)
    if err=os.WriteFile(history,b,0600);err!=nil{t.Fatal(err)}
   case "wrong_archived_zip":
    store,_:=s.agentChatStore()
    x,_:=store.Get(id,"local")
    archive:=filepath.Join(s.Workspace,"patchs","patched",filepath.Base(x.ToolCalls[0].QueuePath))
    if err=os.WriteFile(archive,[]byte("wrong zip"),0600);err!=nil{t.Fatal(err)}
   }
   w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/sync",map[string]any{})
   if w.Code!=200{t.Fatalf("sync: %d %s",w.Code,w.Body)}
   store,_:=s.agentChatStore()
   x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
   if x.ToolCalls[0].Status!="unknown"||x.ToolCalls[0].FeedbackSent{
    t.Fatalf("unverifiable manual result was adopted: %+v",x.ToolCalls[0])
   }
  })
 }
}


// Reproduce the lost selection receipt incident: a durable DISPATCHING call
// has a native session but no prompt/index/run ID; a later native UI execution
// archives its exact package. No execution API is invoked by reconciliation.
func agentUnconfirmedSelectionHistoryFixture(t *testing.T) (*Server,string,string) {
 t.Helper()
 s,id,name:=agentManualPatchHistoryFixture(t)
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 call:=&x.ToolCalls[0]
 started:=time.Now().UTC().Add(-time.Minute)
 call.NativeStartedAt=&started
 call.Status="dispatching";call.Result=""
 x.Status="waiting_tool"
 if _,err=store.Save(x,x.Revision);err!=nil{t.Fatal(err)}
 return s,id,name
}

func TestAgentUnconfirmedSelectionHistoryAutoFeedbackLongConversation(t *testing.T){
 s,id,name:=agentUnconfirmedSelectionHistoryFixture(t)
 history:=filepath.Join(s.Workspace,"artifacts","patch_tool","history")
 // Older unrelated History must not disable all recovery at 500 entries.
 for i:=0;i<510;i++{
  if err:=os.WriteFile(filepath.Join(history,fmt.Sprintf("unrelated-%04d.json",i)),[]byte("{}"),0600);err!=nil{t.Fatal(err)}
 }
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 x.AutoFeedback=true;x.AutoFeedbackPersistent=true
 if _,err=store.Save(x,x.Revision);err!=nil{t.Fatal(err)}
 requests:=0
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  requests++
  for _,expected:=range []string{"native_patch_history_unconfirmed_selection","manual-native-run-20261123","call_agent_001",name}{
   if !strings.Contains(string(payload),expected){t.Fatalf("missing exact receipt field %s",expected)}
  }
  return agentchat.ResponsesResult{ResponseID:"lost-selection-ack",Text:"Native result received."},nil
 }
 s.runAgentAutoFeedback(context.Background())
 x,err=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 call:=x.ToolCalls[0]
 if requests!=1||call.Status!="done"||call.FeedbackStatus!="acknowledged"||call.RunID!="manual-native-run-20261123"||call.PromptID!=""||call.SelectedIndex!=0{
  t.Fatalf("lost selection receipt not reconciled safely: %d %+v",requests,call)
 }
 s.runAgentAutoFeedback(context.Background())
 if requests!=1{t.Fatal("native feedback was sent twice")}
}

func TestAgentUnconfirmedSelectionHistoryRejectsAmbiguousOrInvalidEvidence(t *testing.T){
 for _,kind:=range []string{"duplicate_run","stale","wrong_digest","wrong_project","not_executed","missing_rc","no_started_at","no_approval"}{
  t.Run(kind,func(t *testing.T){
   s,id,name:=agentUnconfirmedSelectionHistoryFixture(t)
   store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
   x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
   call:=x.ToolCalls[0]
   file:=filepath.Join(s.Workspace,"artifacts","patch_tool","history","manual-success.json")
   raw,err:=os.ReadFile(file);if err!=nil{t.Fatal(err)}
   var report map[string]any
   if err=json.Unmarshal(raw,&report);err!=nil{t.Fatal(err)}
   row:=report["results"].([]any)[0].(map[string]any)
   switch kind{
   case "duplicate_run":report["run_id"]="other-run";file=filepath.Join(filepath.Dir(file),"other.json")
   case "stale":report["finished_at"]=call.NativeStartedAt.Add(-time.Hour).Format(time.RFC3339Nano)
   case "wrong_digest":row["patch_result"]=map[string]any{"patch_sha256":strings.Repeat("b",64)}
   case "wrong_project":report["project_identity"]=map[string]any{"id":"different"}
   case "not_executed":report["execution_order"]=[]string{}
   case "missing_rc":delete(row,"rc")
   case "no_started_at":call.NativeStartedAt=nil
   case "no_approval":call.ApprovalExpiresAt=nil
   }
   row["name"]=name
   raw,err=json.Marshal(report);if err!=nil{t.Fatal(err)}
   if err=os.WriteFile(file,raw,0600);err!=nil{t.Fatal(err)}
   for _,latest:=range []bool{false,true}{
    if _,_,_,ok:=s.agentHistoryResultFromHistory(call,latest);ok{t.Fatalf("unverified result accepted (%s, latest=%t)",kind,latest)}
   }
  })
 }
}
