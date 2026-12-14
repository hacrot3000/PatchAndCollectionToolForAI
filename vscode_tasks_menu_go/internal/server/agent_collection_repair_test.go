package server

import (
 "context"
 "encoding/json"
 "fmt"
 "net/http"
 "strings"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentchat/ucc"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestAgentCollectionRepairBudgetChangingRequests(t *testing.T){
 s,id:=newAgentConversationFixture(t,"stateless")
 calls,reads:=0,0
 s.AgentCollectionCall=func(_ string,_ patchtool.ProjectIdentity,_ []byte)string{
  reads++
  return runCollectionDiagnostic("COLLECT_SCHEMA_INVALID","action[1].paths must be a non-empty array of project-relative paths",true)
 }
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,body []byte)(agentchat.ResponsesResult,error){
  calls++
  if calls>1{
   var wire struct{Input []struct{CallID string `json:"call_id"`;Output string `json:"output"`}}
   if json.Unmarshal(body,&wire)!=nil{t.Fatal("invalid wire")}
   found:=0
   for _,item:=range wire.Input{
    if item.CallID!=fmt.Sprintf("call-%d",calls-1)||item.Output==""{continue}
    found++
    var v struct{I int; R,E,H string; A,Q,X *bool; RepairAttempt int `json:"repair_attempt"`; Error struct{Code,Message,Action string; RetryAllowed *bool `json:"retry_allowed"`}; Validation struct{Example,Expected string}}
    if json.Unmarshal([]byte(item.Output),&v)!=nil{t.Fatal("invalid receipt")}
    if v.I>0 {
     if v.I!=calls-1||v.R!="COLLECT_SCHEMA_INVALID"||v.A==nil||!*v.A||v.Q==nil||*v.Q||v.X==nil||*v.X||(!strings.Contains(v.E,"Non-empty JSON array")&&!strings.Contains(v.E,"pack requires at least one known project-relative path"))||!strings.Contains(v.E,"Repair the original invalid field")||!strings.Contains(v.H,"known-relative-file")||strings.Contains(item.Output,"error_fingerprint"){t.Fatal("compact repair lost guidance or leaked fingerprint",item.Output)}
    }else if v.RepairAttempt!=calls-1||v.Error.Code!="COLLECT_SCHEMA_INVALID"||v.Error.RetryAllowed==nil||!*v.Error.RetryAllowed||v.Validation.Example==""||v.Error.Action==""{t.Fatal("legacy repair lost guidance",item.Output)}
   }
   if found!=1{t.Fatal("current repair receipt not delivered exactly once")}
  }
  if calls>agentCollectionRepairBudget+1{t.Fatal("unbounded repair loop")}
  return agentchat.ResponsesResult{ResponseID:fmt.Sprintf("response-%d",calls),Calls:[]agentchat.FunctionCall{{CallID:fmt.Sprintf("call-%d",calls),Name:"taskdeck_collect_workspace",Arguments:fmt.Sprintf(`{"title":"attempt-%d","actions":[{"type":"pack","paths":"bad"}]}`,calls)}}},nil
 }
 res:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/messages",map[string]any{"message":"inspect source files","confirm_external":true,"expected_revision":1})
 if res.Code==200||calls!=agentCollectionRepairBudget+1||reads!=calls{t.Fatalf("repair loop: status=%d calls=%d reads=%d body=%s",res.Code,calls,reads,res.Body)}
 store,_:=s.agentChatStore();x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if x.Status!="failed"||x.ProviderRun==nil||x.ProviderRun.Phase!="acknowledged"{t.Fatalf("local error lost acknowledged boundary: %+v",x.ProviderRun)}
 last:=x.History[len(x.History)-1]
 if last.Type!="function_call_output"||last.CallID!=fmt.Sprintf("call-%d",calls)||!strings.Contains(last.Content,`"retry_allowed":false`){t.Fatal("terminal rejection not bound to original call")}
 if !strings.Contains(last.Content,`"error_fingerprint"`)||!strings.Contains(last.Content,`"repair_attempt"`){t.Fatal("canonical repair metadata lost")}
}

func TestAgentProviderAcknowledgementCannotRegressToUnknown(t *testing.T){
 x:=agentchat.Session{ProviderRun:&agentchat.ProviderRun{Phase:"acknowledged"}}
 markAgentProviderOutcome(&x,"unknown")
 if x.ProviderRun.Phase!="acknowledged"{t.Fatal("acknowledgement regressed")}
 x.ProviderRun.Phase="sending";markAgentProviderOutcome(&x,"unknown")
 if x.ProviderRun.Phase!="unknown"{t.Fatal("ambiguous delivery was not preserved")}
}

func TestAgentRunCollectionRepairCountScopedToParentAndProgress(t *testing.T){
 bad:=agentCollectionRepairFeedback("COLLECT_SCHEMA_INVALID","action[1].paths must be a non-empty array of project-relative paths",1)
 h:=[]agentchat.HistoryItem{{Type:"user",Content:"task"},{Type:"function_call",CallID:"a",Name:"taskdeck_collect_workspace",ParentTurnID:"p"},{Type:"function_call_output",CallID:"a",Content:bad},{Type:"assistant",Content:"repairing"},{Type:"function_call",CallID:"b",Name:"taskdeck_collect_workspace",ParentTurnID:"p"}}
 if n:=agentRunCollectionRepairCount(h,"p");n!=1{t.Fatalf("count=%d",n)}
 if n:=agentRunCollectionRepairCount(h,"other");n!=0{t.Fatalf("cross-parent count=%d",n)}
 h=append(h,agentchat.HistoryItem{Type:"function_call_output",CallID:"b",Content:`{"status":"COMPLETE"}`})
 if n:=agentRunCollectionRepairCount(h,"p");n!=0{t.Fatalf("progress did not reset count=%d",n)}
}

func TestAgentRecoverLegacyCollectionAcknowledgementRequiresExactJournal(t *testing.T){
 fixture:=func()agentchat.Session{
  x:=agentchat.Session{Owner:"local",Status:"failed",EventSeq:60,ProviderRun:&agentchat.ProviderRun{ID:"r50-e61",Kind:"collection",Phase:"unknown",CallID:"call-8",PayloadSHA256:strings.Repeat("a",64),UsageRecorded:true}}
  x.AppendEvent("provider_egress","requesting_ai","call-8","collection")
  x.AppendEvent("collect_request_rejected","failed","","invalid project identity: json: cannot unmarshal string")
  x.AppendEvent("collect_failed","failed","","collection_continuation")
  return x
 }
 x:=fixture()
 if !agentRecoverAcknowledgedCollection(&x)||x.ProviderRun.Phase!="acknowledged"||x.Status!="failed"{t.Fatal("confirmed local failure not recovered")}
 if agentRecoverAcknowledgedCollection(&x){t.Fatal("recovery not idempotent")}
 for _,mutate:=range []func(*agentchat.Session){
  func(x *agentchat.Session){x.Status="cancelled"},
  func(x *agentchat.Session){x.Archived=true},
  func(x *agentchat.Session){x.Owner="foreign"},
  func(x *agentchat.Session){x.ProviderRun.UsageRecorded=false},
  func(x *agentchat.Session){x.ProviderRun.ID="r50-e60"},
  func(x *agentchat.Session){x.ProviderRun.CallID="different"},
  func(x *agentchat.Session){x.Events[1].Detail="network timeout"},
  func(x *agentchat.Session){x.AppendEvent("turn_interrupted","failed","","provider_egress_after_restart_unknown")},
 }{
  x:=fixture();mutate(&x)
  if agentRecoverAcknowledgedCollection(&x)||x.ProviderRun.Phase!="unknown"{t.Fatal("ambiguous request incorrectly reconciled")}
 }
}

func TestAgentCollectionFingerprintIgnoresDisplayMetadata(t *testing.T){
 a:=[]byte(`{"id":"1","actions":[{"type":"pack","title":"a","paths":["x"]}],"limits":{"max_files":2}}`)
 b:=[]byte(`{"limits":{"max_files":2},"actions":[{"paths":["x"],"type":"pack","id":"2"}],"title":"b"}`)
 if agentCollectionRequestFingerprint(a)!=agentCollectionRequestFingerprint(b){t.Fatal("metadata bypassed fingerprint")}
 if agentCollectionRequestFingerprint(a)==agentCollectionRequestFingerprint([]byte(strings.ReplaceAll(string(a),"\"x\"","\"y\""))){t.Fatal("different paths collapsed")}
}
func TestAgentCollectionIdentityClassification(t *testing.T){
 identity:=patchtool.ProjectIdentity{Key:"key",ID:"id"}
 for _,tc:=range []struct{raw string;required bool;kind string}{
  {"",false,""},{"",true,"missing"},{`"id"`,false,"malformed"},{`{"key":"foreign"}`,false,"foreign"},{`{"key":"key","id":"id","extra":1}`,false,"malformed"},{`{"key":"key","id":"id"}`,true,""},
 }{
  err:=agentCollectionIdentity([]byte(tc.raw),identity,tc.required)
  if agentCollectionIdentityKind(err)!=tc.kind||(tc.kind==""&&err!=nil){t.Fatalf("identity classification %q: %v",tc.raw,err)}
 }
}
func TestAgentInterruptedCollectionCheckpointClosesExactCallOnce(t *testing.T){
 x:=agentchat.Session{Status:"failed",ProviderRun:&agentchat.ProviderRun{ID:"r5-e2",Phase:"acknowledged"},History:[]agentchat.HistoryItem{{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"read-1",Arguments:`{"actions":[{"type":"overview"}]}`}}}
 x.AppendEvent("collect_response_checkpoint","requesting_ai","read-1","r5-e2")
 if !agentCloseInterruptedCollection(&x)||len(x.History)!=2||x.History[1].CallID!="read-1"||!strings.Contains(x.History[1].Content,"COLLECTION_LOCAL_INTERRUPTED"){t.Fatal("checkpoint not closed")}
 if agentCloseInterruptedCollection(&x){t.Fatal("checkpoint duplicated")}
}

func TestAgentRecoveredCollectionResumeRequiresGrantAndRunsOnce(t *testing.T){
 x:=agentchat.Session{Owner:"local",Status:"failed",ProviderRun:&agentchat.ProviderRun{ID:"r50-e61",Kind:"collection",Phase:"acknowledged",CallID:"read"}}
 x.AppendEvent("provider_ack_recovered","failed","read","r50-e61: verified local response")
 if agentRecoveredCollectionResumeCandidate(x){t.Fatal("automatic egress without grant")}
 x.AutoContinueText=true
 if !agentRecoveredCollectionResumeCandidate(x){t.Fatal("authorized recovery refused")}
 x.ToolCalls=[]agentchat.ToolCallRecord{{CallID:"patch",Status:"unknown"}}
 if agentRecoveredCollectionResumeCandidate(x){t.Fatal("uncertain native Patch bypassed")}
 x.ToolCalls=nil
 x.AppendEvent("collection_resume_attempted","failed","read","r50-e61")
 if agentRecoveredCollectionResumeCandidate(x){t.Fatal("same recovery repeated")}
}
func TestAgentFeedbackSelectsCurrentRejectionNotHistorical(t *testing.T){
 old:=agentchat.ToolCallRecord{CallID:"old",Status:"rejected",Name:"shell",Result:agentRejectedUnsupportedToolFeedback("shell","UNSUPPORTED_TOOL")}
 current:=agentchat.ToolCallRecord{CallID:"current",Status:"rejected",Name:"taskdeck_submit_patch",Result:agentRejectedPatchFeedback("PATCH_APPROVAL_STALE","stale",true)}
 x:=agentchat.Session{Owner:"local",Status:"tool_rejected",AutoContinueText:true,ToolCalls:[]agentchat.ToolCallRecord{old,current},History:[]agentchat.HistoryItem{{Type:"function_call",CallID:"old",Name:"shell"},{Type:"user",Content:"continue"},{Type:"function_call",CallID:"current",Name:"taskdeck_submit_patch"}}}
 if idx,ok:=agentAutoFeedbackCandidate(x);!ok||idx!=1{t.Fatalf("wrong feedback target %d/%v",idx,ok)}
 if agentFeedbackCallIsCurrent(x,"old"){t.Fatal("old denial mistaken for current")}
}
func TestAgentCollectionDiagnosticsContainOnlyFingerprints(t *testing.T){
 const digest="aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
 raw:=[]byte(`{"instructions":"Installed native COLLECT contract version test, SHA-256 `+digest+`","tools":[{"name":"taskdeck_collect_workspace","parameters":{"type":"object"}}],"input":[{"type":"function_call_output","output":"{\"repair_attempt\":1,\"secret\":\"do-not-export\"}"}]}`)
 tool,contract,repair:=agentCollectionRequestDiagnostics(raw)
 if len(tool)!=64||contract!=digest||!repair{t.Fatal("missing safe Collection diagnostics")}
}

func TestAgentUnknownCollectionRecoveryPolicy(t *testing.T){
 now:=time.Now().UTC()
 fixture:=func()agentchat.Session{
  return agentchat.Session{Owner:"local",Status:"failed",AutoContinueText:true,RetryMode:agentchat.RetryUnlimited,
   ProviderRun:&agentchat.ProviderRun{ID:"r50-e61",Kind:"collection",Phase:"unknown",CallID:"read"},
   History:[]agentchat.HistoryItem{{Type:"user",Content:"original task"},{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"read",Arguments:`{}`},{Type:"function_call_output",CallID:"read",Content:`{"status":"PASS"}`}}}
 }
 x:=fixture()
 if !agentAutoFeedbackNeedsWork(x)||agentUnknownCollectionRecoveryState(x,now)!="ready"{t.Fatal("interrupted Collection not scheduled")}
 for _,mutate:=range []func(*agentchat.Session){
  func(x *agentchat.Session){x.AutoContinueText=false},
  func(x *agentchat.Session){off:=false;x.AutoCollection=&off},
  func(x *agentchat.Session){x.Status="cancelled"},
  func(x *agentchat.Session){x.Owner="other"},
  func(x *agentchat.Session){x.ToolCalls=[]agentchat.ToolCallRecord{{CallID:"patch",Status:"unknown"}}},
  func(x *agentchat.Session){x.History=x.History[:2]},
 }{
  blocked:=fixture();mutate(&blocked)
  if agentUnknownCollectionResumeCandidate(blocked){t.Fatal("unsafe automatic recovery")}
 }
 x.Continuation=&agentchat.TurnContinuation{NoProgressTurns:100}
 if !agentUnknownCollectionResumeCandidate(x){t.Fatal("exact receipt recovery was blocked by diagnostic counter")}
 x.AppendEvent("collection_auto_resume_deferred","failed","read","r50-e61")
 if agentUnknownCollectionRecoveryState(x,now)!="retry_deferred"{t.Fatal("missing recovery backoff")}
 if agentUnknownCollectionRecoveryState(x,now.Add(time.Minute))!="ready"{t.Fatal("unlimited retry did not become eligible")}
 x.RetryMode=agentchat.RetryOff
 if agentUnknownCollectionRecoveryState(x,now.Add(time.Minute))!="retry_exhausted"{t.Fatal("retry off loop")}
 x.RetryMode=agentchat.RetryLimited
 for i:=0;i<5;i++{x.AppendEvent("collection_auto_resume_deferred","failed","read","r50-e61")}
 if agentUnknownCollectionRecoveryState(x,now.Add(time.Minute))!="retry_exhausted"{t.Fatal("limited retry loop")}
}

func TestAgentUnknownCollectionAutoResumeAfterRestart(t *testing.T){
 s,id:=newAgentConversationFixture(t,"stateless")
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 p:=agentProviderFixture()
 receipt:=`{"status":"PASS","read_only":true}`
 x.History=[]agentchat.HistoryItem{{Type:"user",Content:"original unfinished task"},{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"read",Arguments:`{}`},{Type:"function_call_output",CallID:"read",Content:receipt}}
 x.Status="requesting_ai"
 x.AutoContinueText=true
 x.RetryMode=agentchat.RetryUnlimited
 x.ProviderRun=&agentchat.ProviderRun{ID:"r50-e61",Kind:"collection",Phase:"sending",CallID:"read",PayloadSHA256:agentchat.ProviderPayloadDigest([]byte("old payload")),ProviderFingerprint:agentchat.CapabilityFingerprint(p,p.Models[0]),CreatedAt:time.Now().UTC(),UpdatedAt:time.Now().UTC()}
 x.AppendEvent("provider_egress","requesting_ai","read","collection")
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 s.agentReconcileOneStartupSession(context.Background(),store,id)
 old,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if old.Status!="failed"||old.ProviderRun.Phase!="unknown"||!agentUnknownCollectionResumeCandidate(old){t.Fatalf("startup failed to schedule recovery: %+v",old.ProviderRun)}
 calls:=0
 s.AgentCollectionCall=func(_ string,_ patchtool.ProjectIdentity,_ []byte)string{t.Fatal("old native read replayed");return ""}
 s.AgentChatCall=func(_ context.Context,provider agentchat.ProviderConfig,key string,body []byte)(agentchat.ResponsesResult,error){
  calls++
  if provider.ID!=p.ID||modelFromAgentPayload(body)!=p.Models[0].ID||key!="TEST-KEY"{t.Fatal("wrong recovery provider binding")}
  if agentchat.ProviderPayloadDigest(body)==old.ProviderRun.PayloadSHA256||!strings.Contains(string(body),"NEW continuation"){t.Fatal("old payload replayed or recovery instruction missing")}
  return agentchat.ResponsesResult{ResponseID:"fresh-response",Text:"```taskdeck-progress\n{\"status\":\"CLAIMED_COMPLETE\",\"next_action\":\"\"}\n```"},nil
 }
 s.processAgentAutoFeedbackSession(context.Background(),store,id)
 y,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if calls!=1||y.Status!="completed"||y.ProviderRun.ID==old.ProviderRun.ID||len(y.CollectionResumeHistory)!=1||
  y.CollectionResumeHistory[0].Previous.Phase!="unknown"||y.CollectionResumeHistory[0].ReceiptSHA256!=agentchat.ProviderPayloadDigest([]byte(receipt)){
  t.Fatalf("recovery did not preserve old unknown checkpoint: calls=%d status=%s checkpoints=%+v",calls,y.Status,y.CollectionResumeHistory)
 }
 s.processAgentAutoFeedbackSession(context.Background(),store,id)
 if calls!=1{t.Fatal("recovered checkpoint dispatched twice")}
}


func TestCancelOrphanedAcknowledgedCollectionPreservesPatchAndAllowsNewMessage(t *testing.T){
 s,id:=newAgentConversationFixture(t,"stateless")
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 now:=time.Now().UTC()
 x.Status="requesting_ai"
 x.History=[]agentchat.HistoryItem{{Type:"user",Content:"original task"},{Type:"function_call",Name:"taskdeck_submit_patch",CallID:"old-patch",Arguments:"{}"},{Type:"function_call_output",CallID:"old-patch",Content:"FAIL"},{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"read-1",Arguments:"{}"}}
 x.ToolCalls=[]agentchat.ToolCallRecord{{Name:"taskdeck_submit_patch",CallID:"old-patch",Status:"error",Result:"FAIL",FeedbackSent:true,FeedbackStatus:"acknowledged"}}
 x.ProviderRun=&agentchat.ProviderRun{ID:"r5-e2",Kind:"feedback",Phase:"acknowledged",CallID:"old-patch",PayloadSHA256:agentchat.ProviderPayloadDigest([]byte("old payload")),CreatedAt:now,UpdatedAt:now}
 x.AppendEvent("collect_response_checkpoint","requesting_ai","read-1",x.ProviderRun.ID)
 x.AppendEvent("collect_started","requesting_ai","read-1","native_patch_tool_collect")
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/cancel",map[string]any{})
 if w.Code!=200||!strings.Contains(w.Body.String(),`"recovered_local_collection":true`){t.Fatalf("Cancel did not reconcile orphan: %d %s",w.Code,w.Body)}
 x,err=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if x.Status!="cancelled"||x.ProviderRun.Phase!="acknowledged"||x.ToolCalls[0].Result!="FAIL"||!x.ToolCalls[0].FeedbackSent{t.Fatalf("wrong cancellation state: %+v",x)}
 last:=x.History[len(x.History)-1]
 if last.Type!="function_call_output"||last.CallID!="read-1"||!strings.Contains(last.Content,"COLLECTION_LOCAL_INTERRUPTED"){t.Fatal("missing exact interrupted receipt")}
 rev:=x.Revision
 w=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/cancel",map[string]any{})
 if w.Code!=200{t.Fatal(w.Body.String())}
 x,err=store.Get(id,"local");if err!=nil||x.Revision!=rev{t.Fatal("second Cancel rewrote closed checkpoint")}
 calls:=0
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,_ []byte)(agentchat.ResponsesResult,error){calls++;return agentchat.ResponsesResult{ResponseID:"new",Text:"Resumed original task."},nil}
 w=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/messages",map[string]any{"message":"continue","confirm_external":true,"expected_revision":x.Revision,"request_id":"resume-after-orphan"})
 if w.Code!=200||calls!=1{t.Fatalf("new message failed: %d %s calls=%d",w.Code,w.Body,calls)}
}

func TestOrphanedCollectionCancelRejectsUncertainWork(t *testing.T){
 base:=agentchat.Session{Owner:"local",Status:"requesting_ai",ProviderRun:&agentchat.ProviderRun{ID:"r5-e2",Phase:"acknowledged"},History:[]agentchat.HistoryItem{{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"read",Arguments:"{}"}}}
 base.AppendEvent("collect_response_checkpoint","requesting_ai","read","r5-e2")
 for _,mutate:=range []func(*agentchat.Session){
  func(x *agentchat.Session){x.ProviderRun=&agentchat.ProviderRun{ID:"r5-e2",Phase:"unknown"}},
  func(x *agentchat.Session){x.ToolCalls=[]agentchat.ToolCallRecord{{Name:"taskdeck_submit_patch",Status:"running"}}},
  func(x *agentchat.Session){x.ToolCalls=[]agentchat.ToolCallRecord{{Name:"taskdeck_submit_patch",Status:"error",FeedbackStatus:"unknown"}}},
  func(x *agentchat.Session){x.Owner="other"},
  func(x *agentchat.Session){x.Events=nil},
 }{
  x:=base;mutate(&x)
  if agentCancelOrphanedCollection(&x)||x.Status!="requesting_ai"{t.Fatal("unsafe orphan cancellation")}
 }
}


// A long valid full-history request must not be rejected by the older
// two-MiB PREPARED limit. The old UNKNOWN read stays evidence, not replay.
func TestAgentUnknownCollectionAutoResumeLargeFullHistory(t *testing.T){
 s,id:=newAgentConversationFixture(t,"stateless")
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 p:=agentProviderFixture()
 x.History=[]agentchat.HistoryItem{{Type:"user",Content:"original unfinished task"}}
 for i:=0;i<24;i++{
  call:=fmt.Sprintf("historical-read-%d",i)
  x.History=append(x.History,agentchat.HistoryItem{Type:"function_call",CallID:call,Name:"taskdeck_collect_workspace",Arguments:"{}"},agentchat.HistoryItem{Type:"function_call_output",CallID:call,Content:strings.Repeat("source evidence ",6000)})
 }
 receipt:=`{"status":"PASS","read_only":true}`
 x.History=append(x.History,agentchat.HistoryItem{Type:"function_call",CallID:"read",Name:"taskdeck_collect_workspace",Arguments:"{}"},agentchat.HistoryItem{Type:"function_call_output",CallID:"read",Content:receipt})
 x.Status="requesting_ai";x.AutoContinueText=true;x.RetryMode=agentchat.RetryUnlimited
 x.ProviderRun=&agentchat.ProviderRun{ID:"r50-e61",Kind:"collection",Phase:"sending",CallID:"read",PayloadSHA256:agentchat.ProviderPayloadDigest([]byte("old payload")),ProviderFingerprint:agentchat.CapabilityFingerprint(p,p.Models[0]),CreatedAt:time.Now().UTC(),UpdatedAt:time.Now().UTC()}
 x.AppendEvent("provider_egress","requesting_ai","read","collection")
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 s.agentReconcileOneStartupSession(context.Background(),store,id)
 old,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if !agentUnknownCollectionResumeCandidate(old){t.Fatal("not eligible for fresh continuation")}
 calls:=0
 s.AgentCollectionCall=func(_ string,_ patchtool.ProjectIdentity,_ []byte)string{t.Fatal("old native read replayed");return ""}
 s.AgentChatCall=func(_ context.Context,provider agentchat.ProviderConfig,key string,body []byte)(agentchat.ResponsesResult,error){
  calls++
  if len(body)<=2<<20||len(body)>4<<20{t.Fatalf("expected full payload in previously rejected range: %d",len(body))}
  if provider.ID!=p.ID||key!="TEST-KEY"||agentchat.ProviderPayloadDigest(body)==old.ProviderRun.PayloadSHA256||!strings.Contains(string(body),"NEW continuation"){t.Fatal("wrong recovery binding")}
  return agentchat.ResponsesResult{ResponseID:"fresh-response",Text:"```taskdeck-progress\n{\"status\":\"CLAIMED_COMPLETE\",\"next_action\":\"\"}\n```"},nil
 }
 s.processAgentAutoFeedbackSession(context.Background(),store,id)
 y,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if calls!=1||y.Status!="completed"||len(y.CollectionResumeHistory)!=1||y.CollectionResumeHistory[0].ReceiptSHA256!=agentchat.ProviderPayloadDigest([]byte(receipt)){t.Fatalf("resume did not complete: calls=%d status=%s",calls,y.Status)}
 s.processAgentAutoFeedbackSession(context.Background(),store,id)
 if calls!=1{t.Fatal("recovery repeated")}
}

func TestAgentPreparedFailureClassificationDoesNotExposeRawError(t *testing.T){
 if got:=agentPreparedFailureCode(agentchat.ErrStaleRevision);got!="STALE_REVISION"{t.Fatal(got)}
 if got:=agentPreparedFailureCode(agentchat.ErrInvalidSession);got!="INVALID_PREPARED_STATE"{t.Fatal(got)}
 if got:=agentPreparedFailureCode(fmt.Errorf("private source path and credential"));got!="STORAGE_OR_DURABILITY_FAILURE"{t.Fatal(got)}
}

// Regression for the RDR incident: the native schema refusal must tell the
// model how to repair the actual mode, not suggest an unrelated overview.
func TestAgentCollectionReadWhitelistRepairGuidance(t *testing.T) {
 for _,attempt:=range []int{1,agentCollectionRepairBudget,agentCollectionRepairBudget+1}{
  raw:=agentCollectionRepairFeedback("COLLECT_SCHEMA_INVALID","action[1]: executable outside read-only whitelist",attempt)
  for _,want:=range []string{`"executed":false`,`"queued":false`,"execution=run","omitted execution defaults to read","cmd execution=run before argv"}{
   if !strings.Contains(raw,want){t.Fatalf("missing command repair guidance %q: %s",want,raw)}
  }
  if attempt<=agentCollectionRepairBudget{
   for _,want:=range []string{`"retry_allowed":true`,"not a test FAIL","same case","do not resend equivalent calls","contract/runtime mismatch","No PATCH/UCE/shell bypass","explicit owner stop-on-tool-error"}{
    if !strings.Contains(raw,want){t.Fatalf("missing bounded repair guidance %q: %s",want,raw)}
   }
   if strings.Contains(raw,"overview/find"){t.Fatal("unrelated read substituted for blocked execution")}
  }else if !strings.Contains(raw,`"retry_allowed":false`)||!strings.Contains(raw,"budget exhausted"){t.Fatal("repair budget changed")}
 }
}

// The compact provider receipt must include the same executable grammar example
// as Manifest, rather than the generic read HANDOFF.md suggestion.
func TestAgentDatabaseSelectRepairGuidance(t *testing.T) {
 t.Setenv("TASKDECK_EDIT_MODE","uce")
 for _,code:=range []string{"INVALID_COLLECTION_REQUEST","COLLECT_SCHEMA_INVALID"}{
  raw:=agentCollectionRepairFeedback(code,"ucc: UCC_SYNTAX line=1 invalid database_select AST",1)
  for _,want:=range []string{`"queued":false`,`"executed":false`,`"retry_allowed":true`,"DATABASE_SELECT_ACTIVE_BUILDER.md","single-line native JSON AST","db ","known_db.known_table","Do not rerun a completed command"}{if !strings.Contains(raw,want){t.Fatalf("missing %q: %s",want,raw)}}
  compact,ok:=agentchat.CompactCollectionDiagnostic(raw);if !ok||!strings.Contains(compact,`"h":`)||!strings.Contains(compact,"db ")||!strings.Contains(compact,`"a":true`)||!strings.Contains(compact,`"x":false`)||!strings.Contains(compact,`"q":false`)||strings.Contains(compact,"read HANDOFF.md"){t.Fatalf("compact repair lost SELECT guidance: %s",compact)}
  exhausted:=agentCollectionRepairFeedback(code,"invalid database_select AST",agentCollectionRepairBudget+1)
  if !strings.Contains(exhausted,`"retry_allowed":false`){t.Fatal("SELECT repair reset budget")}
 }
}

func TestAgentSSHRouteRepairGuidance(t *testing.T){
 t.Setenv("TASKDECK_EDIT_MODE","uce")
 raw:=agentCollectionRepairFeedback("INVALID_COLLECTION_REQUEST","ucc: UCC_SYNTAX line=1 SSH transport requires exact saved profile_name",1)
 for _,want:=range []string{`"queued":false`,`"executed":false`,`"retry_allowed":true`,"ext JSON","transport=ssh","remote pwd","no local aliases"}{if !strings.Contains(raw,want){t.Fatalf("missing SSH repair %q: %s",want,raw)}}
}

func TestAgentWireCollectionRepairCompactDiagnostic(t *testing.T){
 for _,tc:=range []struct{raw string;want bool}{
  {`{"i":2,"r":"COLLECT_SCHEMA_INVALID","a":true}`,true},
  {`{"i":2,"r":"COLLECT_SCHEMA_INVALID","a":false}`,true},
  {`{"i":2,"r":"COLLECT_SCHEMA_INVALID"}`,false},
  {`{"i":2,"s":"PASS"}`,false},
 }{if agentWireCollectionRepair(tc.raw)!=tc.want{t.Fatal(tc.raw)}}
}

func TestAgentCompactRepairExamplesCompile(t *testing.T){
 t.Setenv("TASKDECK_EDIT_MODE","uce")
 for _,msg:=range []string{
  "invalid collection request",
  "action[1].paths must be a non-empty array of project-relative paths",
  "action[1]: git.operations must be an array",
  "action[1]: executable outside read-only whitelist",
  "ucc: UCC_UNKNOWN line=1 unknown verb",
  "invalid compact collection field c",
  "ucc: UCC_SYNTAX line=1 invalid read range",
 }{
  raw:=agentCollectionRepairFeedback("COLLECT_SCHEMA_INVALID",msg,1)
  var receipt struct{Validation struct{Example string;Expected string}}
  if err:=json.Unmarshal([]byte(raw),&receipt);err!=nil{t.Fatal(err)}
  if msg=="invalid collection request"||msg=="ucc: UCC_UNKNOWN line=1 unknown verb"||msg=="invalid compact collection field c"{
   if receipt.Validation.Example!=""||strings.Contains(receipt.Validation.Expected,"HANDOFF.md"){t.Fatal("unrelated example",raw)}
   continue
  }
  c,_,err:=ucc.ParseWireArguments(receipt.Validation.Example);if err!=nil{t.Fatalf("%s: %s: %v",msg,receipt.Validation.Example,err)}
  if _,err=ucc.CompileRequest(c);err!=nil{t.Fatalf("%s: %s: %v",msg,c,err)}
 }
 raw:=agentCollectionRepairFeedback("INVALID_COLLECTION_REQUEST","recall range must be bounded and 1-based (lines for C/L/F/H, bytes for J)",1)
 var receipt struct{Validation struct{Example string}}
 if json.Unmarshal([]byte(raw),&receipt)!=nil{t.Fatal(raw)}
 if _,ok,err:=agentParseCompactRecall(receipt.Validation.Example);!ok||err!=nil{t.Fatal("invalid advertised recall example",err)}
}

func TestAgentNonretryableNativeDenialsShareRepairBudget(t *testing.T){
 var h []agentchat.HistoryItem
 for i,code:=range []string{"COLLECT_EXECUTION_NOT_AUTHORIZED","DB_TOOL_UNAVAILABLE","UCR_RECALL_UNAVAILABLE","UCR_JOURNAL_MODE_UNAVAILABLE"}{
  id:=fmt.Sprint(i)
  name:="taskdeck_collect_workspace";if code=="DB_TOOL_UNAVAILABLE"{name=agentchat.AIManifestToolName}
  raw:=runCollectionDiagnostic(code,"specific correction",false)
  if !agentNonretryableNativeDenial(raw)||!strings.Contains(raw,`"executed":false`){t.Fatal(raw)}
  if _,_,repair:=agentCollectionRepairError(raw);repair{t.Fatal("nonretryable became repairable")}
  compact,ok:=agentchat.CompactCollectionDiagnostic(raw);if !ok||!strings.Contains(compact,`"a":false`)||!strings.Contains(compact,`"x":false`){t.Fatal(compact)}
  h=append(h,agentchat.HistoryItem{Type:"function_call",Name:name,CallID:id,ParentTurnID:"p"},agentchat.HistoryItem{Type:"function_call_output",CallID:id,Content:raw})
 }
 if agentRunCollectionRepairCount(h,"p")!=4||agentConsecutiveNativeRepairOutputs(h)!=4||agentConsecutiveDenialOutputs(h)!=4{t.Fatal("denial reset repair budget")}
 if agentRunCollectionRepairCount(h,"other")!=0{t.Fatal("cross-parent budget")}
 unknown:=runCollectionDiagnostic("NATIVE_COLLECTION_FAILED","unknown",false)
 if agentNonretryableNativeDenial(unknown)||strings.Contains(unknown,`"executed":false`){t.Fatal("unknown incorrectly classified")}
 h=append(h,agentchat.HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"good",ParentTurnID:"p"},agentchat.HistoryItem{Type:"function_call_output",CallID:"good",Content:`{"status":"PASS"}`})
 if agentRunCollectionRepairCount(h,"p")!=0||agentConsecutiveNativeRepairOutputs(h)!=0{t.Fatal("valid evidence failed to reset budget")}
}

func TestAgentNativeRepairExamplesUseCorrectEnvelope(t *testing.T){
 historicalAgentModeFixture(t,"legacy")
 if agentUCPCompactCollectEnabled(){t.Fatal("legacy fixture must disable compact mode")}
 for _,msg:=range []string{"invalid database_select AST","SSH transport requires exact saved profile_name"}{
  raw:=agentCollectionRepairFeedback("INVALID_COLLECTION_REQUEST",msg,1)
  var receipt struct{Validation struct{Example string;Expected string};Error struct{Action string;Message string}}
  if json.Unmarshal([]byte(raw),&receipt)!=nil{t.Fatal(raw)}
  var env struct{Actions []map[string]any;C string}
  if json.Unmarshal([]byte(receipt.Validation.Example),&env)!=nil||env.C!=""||len(env.Actions)!=1{t.Fatal("wrong legacy envelope",raw)}
  if err:=ucc.ValidateNativeActions(env.Actions);err!=nil{t.Fatal(err)}
  if strings.Contains(receipt.Error.Action,"after db in c"){t.Fatal("compact-only instruction in legacy receipt")}
 }
}

func TestAgentSearchRepairKeepsOriginalActionFamily(t *testing.T) {
 t.Setenv("TASKDECK_EDIT_MODE","uce")
 raw:=agentCollectionRepairFeedback("INVALID_COLLECTION_REQUEST","ucc: UCC_SYNTAX line=1 search missing query line",1)
 var receipt struct{Validation struct{Example string;Expected string}}
 if err:=json.Unmarshal([]byte(raw),&receipt);err!=nil{t.Fatal(err)}
 c,_,err:=ucc.ParseWireArguments(receipt.Validation.Example);if err!=nil{t.Fatal(err)}
 if c!=ucc.SearchExample||!strings.Contains(receipt.Validation.Expected,"next nonempty line"){t.Fatal(raw)}
 if _,err=ucc.CompileRequest(c);err!=nil{t.Fatal(err)}
 compact,ok:=agentchat.CompactCollectionDiagnostic(raw);if !ok||!strings.Contains(compact,"next nonempty line")||strings.Contains(compact,"read HANDOFF.md"){t.Fatal(compact)}
}

func TestAgentPinAndManifestRepairKeepToolFamily(t *testing.T){
 t.Setenv("TASKDECK_EDIT_MODE","uce")
 raw:=agentCollectionRepairFeedback("INVALID_COLLECTION_REQUEST","pins takes no arguments",1)
 var receipt struct{Validation struct{Example string;Expected string}}
 if json.Unmarshal([]byte(raw),&receipt)!=nil{t.Fatal(raw)}
 got,ok,err:=agentParseCompactRecall(receipt.Validation.Example)
 if !ok||err!=nil||got.Operation!="pins"{t.Fatal(raw,err)}
 raw=agentCollectionRepairFeedback("AI_MANIFEST_INVALID","invalid part",4)
 if strings.Contains(raw,"overview/find")||strings.Contains(raw,"one small native action")||strings.Contains(raw,"name=UCC"){t.Fatal(raw)}
}

func TestAgentGitRepairRetainsOperationOperands(t *testing.T){
 t.Setenv("TASKDECK_EDIT_MODE","uce")
 raw:=agentCollectionRepairFeedback("INVALID_COLLECTION_REQUEST","ucc: UCC_SYNTAX action=1 git.operations[1].from required for diff_refs",1)
 var receipt struct{Validation struct{Expected,Example string}}
 if err:=json.Unmarshal([]byte(raw),&receipt);err!=nil{t.Fatal(err)}
 c,_,err:=ucc.ParseWireArguments(receipt.Validation.Example);if err!=nil{t.Fatal(err)}
 if c!=ucc.GitReadExample||!strings.Contains(receipt.Validation.Expected,"diff_refs requires from and to"){t.Fatal(raw)}
 if _,err=ucc.CompileRequest(c);err!=nil{t.Fatal(err)}
}

func TestAgentDecompileRepairUsesNativeSelector(t *testing.T){
 t.Setenv("TASKDECK_EDIT_MODE","uce")
 raw:=agentCollectionRepairFeedback("INVALID_COLLECTION_REQUEST","ucc: UCC_SYNTAX action=1 ghidra requires address or name/symbol",1)
 var receipt struct{Validation struct{Expected,Example string}}
 if err:=json.Unmarshal([]byte(raw),&receipt);err!=nil{t.Fatal(err)}
 c,_,err:=ucc.ParseWireArguments(receipt.Validation.Example);if err!=nil{t.Fatal(err)}
 if c!=ucc.DecompileExample||!strings.Contains(receipt.Validation.Expected,"Preserve original action type"){t.Fatal(raw)}
 if _,err=ucc.CompileRequest(c);err!=nil{t.Fatal(err)}
}

func TestAgentArgvQuoteRepairRetainsCommand(t *testing.T){
 t.Setenv("TASKDECK_EDIT_MODE","uce")
 raw:=agentCollectionRepairFeedback("INVALID_COLLECTION_REQUEST","ucc: UCC_SYNTAX line=1 quote the entire argv token as a JSON string",1)
 var receipt struct{Validation struct{Expected,Example string}}
 if err:=json.Unmarshal([]byte(raw),&receipt);err!=nil{t.Fatal(err)}
 c,_,err:=ucc.ParseWireArguments(receipt.Validation.Example);if err!=nil{t.Fatal(err)}
 if !strings.Contains(receipt.Validation.Expected,"do not change execution mode or routing")||!strings.HasPrefix(c,"cmd "){t.Fatal(raw)}
 if _,err=ucc.CompileRequest(c);err!=nil{t.Fatal(err)}
}

func TestAgentAmbiguousRouteRepairDoesNotChangeTarget(t *testing.T){
 t.Setenv("TASKDECK_EDIT_MODE","uce")
 raw:=agentCollectionRepairFeedback("INVALID_COLLECTION_REQUEST","ucc: UCC_SYNTAX line=1 SSH transport/profile_name options must precede command argv",1)
 var receipt struct{Validation struct{Expected,Example string};Error struct{Action string}}
 if err:=json.Unmarshal([]byte(raw),&receipt);err!=nil{t.Fatal(err)}
 if receipt.Validation.Example!=""||!strings.Contains(receipt.Validation.Expected,"literal argv token")||!strings.Contains(receipt.Error.Action,"preserve local mode")||!strings.Contains(receipt.Error.Action,"No new authorization"){t.Fatal(raw)}
}

// A live owner-authorized continuation may exceed the old schema repair
// budget, while every rejected native operation remains unexecuted.
func TestAgentUnlimitedCollectionRepairFeedback(t *testing.T){
 for _,attempt:=range []int{1,5,33,1000}{
  for _,code:=range []string{"COLLECT_SCHEMA_INVALID","AI_MANIFEST_INVALID"}{
   raw:=agentCollectionRepairFeedback(code,"action[1].paths must be a non-empty array",attempt,true)
   if !agentReliabilityRepairable(raw)||strings.Contains(raw,"Last automatic repair opportunity")||strings.Contains(raw,"budget exhausted"){t.Fatalf("count capped safe repair %s/%d: %s",code,attempt,raw)}
  }
 }
 raw:=agentCollectionRepairFeedback("COLLECTION_NO_PROGRESS","already inspected",1000,true)
 if agentReliabilityRepairable(raw){t.Fatal("previous execution misrepresented as a safe rejection")}
}
