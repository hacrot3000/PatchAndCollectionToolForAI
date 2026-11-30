package server

import (
 "bytes"
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "reflect"
 "strings"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/identity"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

func receiptResendFixture()agentchat.Session{
 now:=time.Now().UTC()
 return agentchat.Session{Owner:"local",Status:"failed",ProviderRun:&agentchat.ProviderRun{
  ID:"r9-e8",Kind:"collection",Phase:"unknown",CallID:"read",PayloadSHA256:strings.Repeat("a",64),CreatedAt:now,UpdatedAt:now,
 },History:[]agentchat.HistoryItem{
  {Type:"user",Content:"original task"},
  {Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"read",Arguments:`{}`},
  {Type:"function_call_output",CallID:"read",Content:`{"status":"INCOMPLETE","excerpt":"tiếng Việt"}`},
 }}
}

func TestReceiptResendCandidateCollectionAndLaterFailedMessage(t *testing.T){
 x:=receiptResendFixture()
 target:=agentReceiptResendCandidate(x)
 if target==nil||target.Kind!="collection"||target.Index!=2||target.CallID!="read"{t.Fatal("current COLLECT missing")}
 old:=*x.ProviderRun
 x.ProviderRun=&agentchat.ProviderRun{ID:"r10-e10",Kind:"message",Phase:"unknown"}
 x.History=append(x.History,agentchat.HistoryItem{Type:"user",Content:"continue original task"})
 x.CollectionResumeHistory=[]agentchat.CollectionResumeCheckpoint{{Previous:old,NewRunID:x.ProviderRun.ID,ReceiptSHA256:target.SHA256}}
 later:=agentReceiptResendCandidate(x)
 if later==nil||later.SHA256!=target.SHA256||later.Index!=2||later.RunID!=x.ProviderRun.ID{t.Fatal("exact previous receipt missing after failed continuation")}
 x.ProviderRun.ID="unrelated-run"
 if agentReceiptResendCandidate(x)!=nil{t.Fatal("unrelated later failure offered old receipt")}
 x.ProviderRun.ID="r11-e13"
 x.Events=[]agentchat.SessionEvent{
  {Seq:11,Kind:"tool_receipt_resend",CallID:"read",Detail:target.SHA256},
  {Seq:12,Kind:"turn_started"},{Seq:13,Kind:"provider_egress",Detail:"message"},
 }
 if again:=agentReceiptResendCandidate(x);again==nil||again.SHA256!=target.SHA256{t.Fatal("failed resend cannot retry")}
 x.Status="completed"
 if agentReceiptResendCandidate(x)!=nil{t.Fatal("completed turn offered resend")}
}

// A receipt from another call or a Unified-origin item must not be offered
// as the ambiguous Legacy run's historical receipt.
func TestReceiptResendCandidateRejectsForeignCollectionBinding(t *testing.T) {
 for _, tc := range []struct{name string; mutate func(*agentchat.Session)}{
  {"run-call", func(x *agentchat.Session){x.ProviderRun.CallID="other"}},
  {"output-call", func(x *agentchat.Session){x.History[2].CallID="other"}},
  {"source-origin", func(x *agentchat.Session){x.History[1].OriginRunID="unified-run"}},
  {"output-origin", func(x *agentchat.Session){x.History[2].OriginRunID="unified-run"}},
 } {
  t.Run(tc.name, func(t *testing.T){
   x:=receiptResendFixture()
   tc.mutate(&x)
   before:=append([]agentchat.HistoryItem(nil),x.History...)
   if agentReceiptResendCandidate(x)!=nil {t.Fatal("foreign receipt offered for resend")}
   if !reflect.DeepEqual(x.History,before)||x.ProviderRun.Phase!="unknown" {t.Fatal("candidate changed historical receipt or UNKNOWN")}
  })
 }
}

// The receipt and wrapper are measured in bytes; oversize is never truncated.
func TestReceiptResendCandidateRejectsOversizeWrapper(t *testing.T) {
 const limit = 512 << 10
 for _, extra := range []int{0, 1} {
  x := receiptResendFixture()
  overhead := len(agentReceiptResendText("collection", ""))
  x.History[2].Content = strings.Repeat("x", limit-overhead+extra)
  before := x.History[2].Content
  target := agentReceiptResendCandidate(x)
  if extra == 0 {
   if target == nil || target.SHA256 != agentchat.ProviderPayloadDigest([]byte(before)) { t.Fatal("exact-limit receipt not retained") }
  } else if target != nil { t.Fatal("oversize receipt offered for resend") }
  if x.History[2].Content != before || x.ProviderRun.Phase != "unknown" { t.Fatal("candidate mutated receipt or UNKNOWN delivery") }
 }
}

func TestReceiptResendCandidatePatchRequiresExactUnknownFeedback(t *testing.T){
 x:=receiptResendFixture()
 x.ProviderRun.Kind="feedback";x.ProviderRun.CallID="patch"
 x.History[1].Name="taskdeck_submit_patch";x.History[1].CallID="patch";x.History[2].CallID="patch"
 x.ToolCalls=[]agentchat.ToolCallRecord{{CallID:"patch",Name:"taskdeck_submit_patch",Status:"error",
  Result:x.History[2].Content,FeedbackSent:true,FeedbackStatus:"unknown"}}
 if target:=agentReceiptResendCandidate(x);target==nil||target.Kind!="patch"{t.Fatal("verified failed PATCH result not available")}
 x.ToolCalls[0].FeedbackStatus="acknowledged"
 if agentReceiptResendCandidate(x)!=nil{t.Fatal("acknowledged feedback offered resend")}
 x.ToolCalls[0].FeedbackStatus="unknown"
 x.ToolCalls[0].Result="different"
 if agentReceiptResendCandidate(x)!=nil{t.Fatal("mismatched receipt offered resend")}
 x.ToolCalls[0].Result=x.History[2].Content
 x.ToolCalls[0].Status="running"
 if agentReceiptResendCandidate(x)!=nil{t.Fatal("live native mutation offered resend")}
}

func TestReceiptResendAPIUsesExactSavedCollectionWithoutNativeReplay(t *testing.T){
 s,id:=newAgentConversationFixture(t,"stateless")
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 fixture:=receiptResendFixture()
 x.Status=fixture.Status;x.ProviderRun=fixture.ProviderRun;x.History=fixture.History
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 target:=agentReceiptResendCandidate(x);if target==nil{t.Fatal("missing target")}
 calls:=0
 s.AgentCollectionCall=func(_ string,_ patchtool.ProjectIdentity,_ []byte)string{t.Fatal("old COLLECT rerun");return ""}
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  calls++
  var wire struct{ Input []struct{Type string `json:"type"`; Content string `json:"content"`} `json:"input"` }
  if err:=json.Unmarshal(payload,&wire);err!=nil{t.Fatal(err)}
  count:=0
  for _,item:=range wire.Input { if item.Content==agentReceiptResendText(target.Kind,fixture.History[2].Content) { count++ } }
  if count!=1{t.Fatalf("exact historical receipt wrapper count on wire: %d",count)}
  return agentchat.ResponsesResult{ResponseID:"resend-completed",Text:"Task complete: all work done."},nil
 }
 path:="/api/agent/sessions/"+id+"/messages"
 request:=map[string]any{"message":"Resend saved native result and continue the original task.","confirm_external":true,
  "expected_revision":x.Revision,"request_id":"receipt-resend-test","resend_receipt":target}
 raw,err:=json.Marshal(request);if err!=nil{t.Fatal(err)}
 foreign:=httptest.NewRequest(http.MethodPost,path,bytes.NewReader(raw))
 foreign=foreign.WithContext(context.WithValue(foreign.Context(),sharedPrincipalContextKey{},identity.Principal{UserID:identity.ID("other-user")}))
 foreignResult:=httptest.NewRecorder();s.agentChatSessionItemAPI(foreignResult,foreign)
 if foreignResult.Code!=http.StatusNotFound||calls!=0{t.Fatalf("foreign owner resend: status=%d calls=%d",foreignResult.Code,calls)}
 afterForeign,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if afterForeign.Revision!=x.Revision||afterForeign.Status!=x.Status||!reflect.DeepEqual(afterForeign.ProviderRun,x.ProviderRun)||!reflect.DeepEqual(afterForeign.History,x.History)||!reflect.DeepEqual(afterForeign.ToolCalls,x.ToolCalls){t.Fatal("foreign resend changed canonical journal")}
 // Advance the durable revision while retaining the exact eligible receipt.
 previousRevision:=x.Revision
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 if x.Revision==previousRevision || agentReceiptResendCandidate(x)==nil{t.Fatal("failed to stage stale revision fixture")}
 stale:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,path,request)
 if stale.Code!=http.StatusConflict||calls!=0{t.Fatalf("stale receipt request: status=%d calls=%d",stale.Code,calls)}
 afterStale,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if afterStale.Revision!=x.Revision||afterStale.Status!=x.Status||!reflect.DeepEqual(afterStale.ProviderRun,x.ProviderRun)||!reflect.DeepEqual(afterStale.History,x.History)||!reflect.DeepEqual(afterStale.ToolCalls,x.ToolCalls){t.Fatal("stale resend changed canonical journal")}
 request["expected_revision"]=x.Revision
 for _, field := range []string{"run", "call"} {
  foreignTarget := *target
  if field == "run" { foreignTarget.RunID = "other-run" } else { foreignTarget.CallID = "other-call" }
  request["resend_receipt"] = &foreignTarget
  denied := invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,path,request)
  if denied.Code != http.StatusConflict || calls != 0 { t.Fatalf("foreign %s target accepted: HTTP=%d calls=%d",field,denied.Code,calls) }
  current,e := store.Get(id,"local"); if e != nil { t.Fatal(e) }
  if current.Revision != x.Revision || current.Status != x.Status || !reflect.DeepEqual(current.ProviderRun,x.ProviderRun) || !reflect.DeepEqual(current.History,x.History) || !reflect.DeepEqual(current.ToolCalls,x.ToolCalls) { t.Fatalf("foreign %s target changed journal",field) }
 }
 wrong:=*target;wrong.SHA256=strings.Repeat("b",64);request["resend_receipt"]=&wrong
 w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,path,request)
 if w.Code!=409||calls!=0{t.Fatalf("mismatched receipt accepted: %d calls=%d",w.Code,calls)}
 rejected,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if rejected.Revision!=x.Revision || rejected.Status!=x.Status || !reflect.DeepEqual(rejected.ProviderRun,x.ProviderRun) || !reflect.DeepEqual(rejected.History,x.History) || !reflect.DeepEqual(rejected.ToolCalls,x.ToolCalls) {t.Fatal("mismatched receipt changed canonical journal")}
 request["resend_receipt"]=target
 w=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,path,request)
 if w.Code!=200||calls!=1{t.Fatalf("resend failed: %d calls=%d %s",w.Code,calls,w.Body)}
 done,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if done.Status!="completed"||done.ProviderRun.ID==target.RunID||agentReceiptResendCandidate(done)!=nil{t.Fatal("resend not completed as a new turn")}
 count:=0
 for _,it:=range done.History{
  if it.Type=="function_call_output"&&it.CallID=="read"{count++}
  if it.Type=="user"&&strings.Contains(it.Content,"--- SAVED NATIVE RECEIPT ---"){t.Fatal("large receipt was duplicated in canonical user history")}
 }
 if count!=1{t.Fatal("duplicate canonical tool result")}
 w=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,path,request)
 if w.Code!=200||calls!=1{t.Fatal("same explicit request replayed provider")}
 // A changed run or digest changes the idempotency digest and must conflict.
 // Other target fields are not in that digest; replay is still a no-egress response.
 for _, field := range []string{"run", "digest", "call", "index", "kind"} {
  altered := *target
  switch field {
  case "run": altered.RunID = "other-run"
  case "digest": altered.SHA256 = strings.Repeat("b",64)
  case "call": altered.CallID = "other-call"
  case "index": altered.Index++
  case "kind": altered.Kind = "patch"
  }
  request["resend_receipt"] = &altered
  replay := invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,path,request)
  expected := http.StatusOK
  if field == "run" || field == "digest" { expected = http.StatusConflict }
  if replay.Code != expected || calls != 1 { t.Fatalf("changed %s target: HTTP=%d calls=%d",field,replay.Code,calls) }
  after,e := store.Get(id,"local"); if e != nil { t.Fatal(e) }
  if after.Revision != done.Revision || !reflect.DeepEqual(after.History,done.History) || !reflect.DeepEqual(after.ProviderRun,done.ProviderRun) || !reflect.DeepEqual(after.ToolCalls,done.ToolCalls) { t.Fatalf("changed %s replay mutated journal",field) }
 }
}
