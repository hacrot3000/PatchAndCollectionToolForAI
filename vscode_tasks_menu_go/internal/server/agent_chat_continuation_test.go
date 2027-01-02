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
)

const auditProgress="Đã tiếp tục thu thập bằng chứng cho M03–M06 và lưu checkpoint bền vững. "+
 "Audit chưa hoàn tất: chưa phân loại đủ 37 trường hợp. "+
 "Bước tiếp theo: kiểm tra save/worker/runtime của M03–M06, sau đó M07–M10."

func newStandaloneAutoContinueFixture(t *testing.T)(*Server,*agentchat.Store,string){
 t.Helper()
 s,id:=newAgentConversationFixture(t,"stateless")
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 x.Status="completed"
 x.History=append(x.History,agentchat.HistoryItem{Type:"user",Content:"Audit 37 cases"})
 agentchat.RecordTurnDisposition(&x,auditProgress)
 _,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 return s,store,id
}
func TestAgentStandaloneContinuationRequiresUserConsent(t *testing.T){
 s,store,id:=newStandaloneAutoContinueFixture(t)
 calls:=0
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,_ []byte)(agentchat.ResponsesResult,error){
  calls++;return agentchat.ResponsesResult{ResponseID:"not-authorized",Text:auditProgress},nil
 }
 s.autoContinueConversationOne(context.Background(),store,id)
 if calls!=0{t.Fatal("sent provider call without owner consent")}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 path:="/api/agent/sessions/"+id+"/automation"
 unauthorized:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,path,map[string]any{
  "option":"continue","enabled":true,"expected_revision":x.Revision,
 })
 if unauthorized.Code!=403{t.Fatalf("consent gate refused wrong status: %d",unauthorized.Code)}
 x,err=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 enabled:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,path,map[string]any{
  "option":"continue","enabled":true,"expected_revision":x.Revision,"confirm_external":true,
 })
 if enabled.Code!=200{t.Fatalf("opt-in refused: %d %s",enabled.Code,enabled.Body)}
 s.autoContinueConversationOne(context.Background(),store,id)
 if calls!=1{t.Fatalf("no automatic continuation after opt-in: %d",calls)}
 x,err=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if x.Continuation==nil||x.Continuation.NoProgressTurns!=1{
  t.Fatalf("auto turn disposition was not recorded: %+v",x.Continuation)
 }
}
func TestAgentStandaloneUnfinishedAuditContinuesBeyondNoWorkThreshold(t *testing.T){
 s,store,id:=newStandaloneAutoContinueFixture(t)
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 x,err=store.UpdateAutomation(id,"local",x.Workspace,x.Revision,"continue",true,"");if err!=nil{t.Fatal(err)}
 calls:=0
 finish:=false
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  calls++
  if calls==1&&(!strings.Contains(string(payload),"M07")||!strings.Contains(string(payload),"Collection")){t.Fatal("original action lost")}
  answer:=auditProgress
  if finish{answer="Task complete: all work done.\n\x60\x60\x60taskdeck-progress\n{\"status\":\"CLAIMED_COMPLETE\"}\n\x60\x60\x60"}
  return agentchat.ResponsesResult{ResponseID:fmt.Sprintf("follow-up-%d",calls),Text:answer},nil
 }
 for i:=0;i<agentchat.MaxContinuationNoWorkTurns+3;i++{s.autoContinueConversationOne(context.Background(),store,id)}
 got,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if calls!=agentchat.MaxContinuationNoWorkTurns+3||!got.AutoContinueText||got.Continuation==nil||got.Continuation.NoProgressTurns!=calls||!agentchat.StandaloneAutoContinueCandidate(got){t.Fatalf("unfinished conversation stopped: calls=%d continuation=%+v",calls,got.Continuation)}
 // A persisted saturated counter must not eventually make the journal invalid.
 got.Continuation.NoProgressTurns=100
 got,err=store.Save(got,got.Revision);if err!=nil{t.Fatal(err)}
 s.autoContinueConversationOne(context.Background(),store,id)
 got,err=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if calls!=agentchat.MaxContinuationNoWorkTurns+4||got.Continuation.NoProgressTurns!=100||!got.AutoContinueText{t.Fatal("saturated counter stopped continuation")}
 finish=true
 s.autoContinueConversationOne(context.Background(),store,id)
 s.autoContinueConversationOne(context.Background(),store,id)
 if calls!=agentchat.MaxContinuationNoWorkTurns+5{t.Fatal("completion should stop further requests")}
 got,err=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if !got.AutoContinueText{t.Fatal("completion changed owner preference")}
}

func TestAgentStandaloneContinuationRespectsNativeAndProviderFences(t *testing.T){
 s,store,id:=newStandaloneAutoContinueFixture(t)
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 x.AutoContinueText=true
 x.Status="waiting_tool"
 _,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 calls:=0
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,_ []byte)(agentchat.ResponsesResult,error){
  calls++;return agentchat.ResponsesResult{ResponseID:"never",Text:auditProgress},nil
 }
 s.autoContinueConversationOne(context.Background(),store,id)
 x,err=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 x.Status="completed"
 x.ToolCalls=[]agentchat.ToolCallRecord{{CallID:"pending-result",Name:"taskdeck_submit_patch",
  Status:"done",FeedbackStatus:"unknown"}}
 // A manufactured final receipt is not a valid canonical Store record;
 // check the scheduler's pure safety predicate, not Store.Save.
 if agentchat.StandaloneAutoContinueCandidate(x){t.Fatal("unresolved tool feedback was replayed")}
 x.ToolCalls=nil
 if calls!=0{t.Fatal("unresolved tool unexpectedly sent provider data")}
 x.ProviderRun=&agentchat.ProviderRun{Phase:"unknown"}
 if agentchat.StandaloneAutoContinueCandidate(x){t.Fatal("ambiguous provider outcome bypassed")}
}


// Reproduce the incident: existing 20 admissions from the former quota
// must not block a consented, otherwise eligible continuation.
func TestAgentStandaloneContinuationAfterLegacyHourlyQuota(t *testing.T) {
 s,store,id:=newStandaloneAutoContinueFixture(t)
 exhaustLegacyAgentQuota(t,s)
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 x.AutoContinueText=true
 if _,err=store.Save(x,x.Revision);err!=nil{t.Fatal(err)}
 calls:=0
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,_ []byte)(agentchat.ResponsesResult,error){
  calls++
  return agentchat.ResponsesResult{ResponseID:"quota-free-continuation",Text:auditProgress},nil
 }
 s.autoContinueConversationOne(context.Background(),store,id)
 x,err=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if calls!=1||x.Status!="completed"||x.Continuation==nil||x.Continuation.NextRetryAt!=nil{
  t.Fatalf("continuation blocked by obsolete quota: calls=%d state=%s continuation=%+v",calls,x.Status,x.Continuation)
 }
}


func TestAgentStandaloneContinuationAfterClippedMilestoneAnnouncement(t *testing.T){
 s,store,id:=newStandaloneAutoContinueFixture(t)
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 x.AutoContinueText=true // Existing explicit owner opt-in.
 appendAgentProviderResult(&x,agentchat.ResponsesResult{
  ResponseID:"clipped-milestone",Status:"completed",
  Text:"Tiếp tục P1.1.2.3: thu thập nguồn và contract đã xác minh, rồi triển khai một đơn vị có kiểm",
 },true)
 if x.Status!="completed"||x.Continuation==nil||x.Continuation.Disposition!=agentchat.TurnNeedsContinuation{
  t.Fatalf("transport completed but unfinished task not recognized: %+v",x.Continuation)
 }
 if _,err=store.Save(x,x.Revision);err!=nil{t.Fatal(err)}
 calls:=0
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  calls++
  if !strings.Contains(string(payload),"P1.1.2.3"){t.Fatal("original milestone context missing")}
  return agentchat.ResponsesResult{ResponseID:"follow-up-complete",Text:"Task complete: all work done.\n\x60\x60\x60taskdeck-progress\n{\"status\":\"CLAIMED_COMPLETE\"}\n\x60\x60\x60"},nil
 }
 s.autoContinueConversationOne(context.Background(),store,id)
 if calls!=1{t.Fatalf("clipped milestone failed to schedule exactly one new continuation: %d",calls)}
 s.autoContinueConversationOne(context.Background(),store,id)
 if calls!=1{t.Fatal("completion claim scheduled an extra request")}
}

func TestAgentStandaloneLegacyUnknownLongProgressContinuesDirectly(t *testing.T){
 s,store,id:=newStandaloneAutoContinueFixture(t)
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 x.AutoContinueText=true
 action:=strings.Repeat("kiểm tra dữ liệu production và backup; ",20)+"continue exact next record"
 raw:=fmt.Sprintf("{\"status\":\"NEEDS_CONTINUATION\",\"next_action\":%q,\"evidence_refs\":[\"C34\",\"C35\",\"C37\",\"C39\",\"C40\",\"C44\",\"C45\",\"C47\",\"C48\",\"C49\",\"C54\",\"receipt-12\"]}",action)
 text:="Report.\n\x60\x60\x60taskdeck-progress\n"+raw+"\n\x60\x60\x60"
 x.History=append(x.History,agentchat.HistoryItem{Type:"assistant",Content:text})
 x.Continuation=&agentchat.TurnContinuation{Disposition:agentchat.TurnUnknown,Reason:"unknown_model_turn",ResponseDigest:agentchat.ProviderPayloadDigest([]byte(text))}
 if _,err=store.Save(x,x.Revision);err!=nil{t.Fatal(err)}
 calls:=0
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  calls++
  if !strings.Contains(string(payload),"continue exact next record")||strings.Contains(string(payload),"TaskDeck user-authorized task status check"){t.Fatal("valid long progress must continue directly")}
  return agentchat.ResponsesResult{ResponseID:"done-long-progress",Text:"Task complete: all work done.\n\x60\x60\x60taskdeck-progress\n{\"status\":\"CLAIMED_COMPLETE\"}\n\x60\x60\x60"},nil
 }
 s.autoContinueConversationOne(context.Background(),store,id)
 if calls!=1{t.Fatalf("reclassified legacy continuation did not run: %d",calls)}
}

func TestAgentStandaloneBlockerPausesWithoutRevokingPreference(t *testing.T){
 s,store,id:=newStandaloneAutoContinueFixture(t)
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 x.AutoContinueText=true
 if _,err=store.Save(x,x.Revision);err!=nil{t.Fatal(err)}
 calls:=0
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,_ []byte)(agentchat.ResponsesResult,error){
  calls++
  return agentchat.ResponsesResult{ResponseID:"actual-blocker",Text:"Blocked by missing owner decision."},nil
 }
 s.autoContinueConversationOne(context.Background(),store,id)
 x,err=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if calls!=1||!x.AutoContinueText||x.Continuation==nil||x.Continuation.Disposition!=agentchat.TurnBlocked||agentchat.StandaloneAutoContinueCandidate(x){
  t.Fatalf("genuine blocker should pause without silently revoking consent: calls=%d continuation=%+v",calls,x.Continuation)
 }
 s.autoContinueConversationOne(context.Background(),store,id)
 if calls!=1{t.Fatal("ordinary blocker repeatedly sent provider requests")}
}


func TestAgentStandaloneAdmissionFailureRetriesAutomaticallyWithoutRevokingPreference(t *testing.T){
 s,store,id:=newStandaloneAutoContinueFixture(t)
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if _,err=store.UpdateAutomation(id,"local",x.Workspace,x.Revision,"continue",true,"");err!=nil{t.Fatal(err)}
 for i:=0;i<12;i++{s.deferStandaloneAdmission(store,id,http.StatusForbidden)}
 got,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if !got.AutoContinueText||got.Continuation==nil||got.Continuation.Reason!="admission_retry_scheduled"||got.Continuation.NextRetryAt==nil||got.Continuation.RetryStreak!=8||!agentchat.StandaloneContinuationGranted(got)||agentchat.StandaloneAutoContinueCandidate(got){t.Fatalf("admission did not schedule bounded backoff: %+v",got.Continuation)}
 calls:=0
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,_ []byte)(agentchat.ResponsesResult,error){
  calls++;return agentchat.ResponsesResult{ResponseID:"after-backoff",Text:auditProgress},nil
 }
 s.autoContinueConversationOne(context.Background(),store,id)
 if calls!=0{t.Fatal("backoff ignored")}
 got.Continuation.NextRetryAt=nil // Simulate expiry of persisted retry delay without sleeping.
 got,err=store.Save(got,got.Revision);if err!=nil{t.Fatal(err)}
 s.autoContinueConversationOne(context.Background(),store,id)
 if calls!=1{t.Fatalf("automatic retry did not resume: %d",calls)}
 got,err=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if _,err=store.UpdateAutomation(id,"local",got.Workspace,got.Revision,"continue",false,"");err!=nil{t.Fatal(err)}
 s.autoContinueConversationOne(context.Background(),store,id)
 if calls!=1{t.Fatal("explicit OFF did not stop")}
}

func TestAgentStandalonePreferenceSurvivesSameGenerationJournalWrites(t *testing.T){
 s,store,id:=newStandaloneAutoContinueFixture(t)
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 for _,enabled:=range []bool{true,false,true}{
  x,err=store.UpdateAutomation(id,"local",x.Workspace,x.Revision,"continue",enabled,"");if err!=nil{t.Fatal(err)}
  stale:=x
  stale.AutoContinueText=!enabled
  stale.ContinuePreferenceRevision=0
  x,err=store.Save(stale,stale.Revision);if err!=nil{t.Fatal(err)}
  if x.AutoContinueText!=enabled||x.ContinuePreferenceRevision==0{t.Fatalf("same-generation journal write overwrote owner choice %v",enabled)}
  // Re-open via the actual session endpoint, not just the in-memory candidate.
  w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodGet,"/api/agent/sessions/"+id,nil)
  if w.Code!=200{t.Fatalf("session reload failed: %d %s",w.Code,w.Body)}
  fresh,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
  if fresh.AutoContinueText!=enabled{t.Fatal("preference not durable")}
 }
}

func TestAgentStandaloneLegacyUnknownEvidenceNotesContinueDirectly(t *testing.T){
 s,store,id:=newStandaloneAutoContinueFixture(t)
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 x.AutoContinueText=true
 action:=strings.Repeat("kiểm tra dữ liệu production và backup; ",20)+"continue exact next record"
 raw:=fmt.Sprintf("{\"status\":\"NEEDS_CONTINUATION\",\"next_action\":%q,\"evidence\":[\"ShieldHero: NOT RUN.\",\"Handoff and post-handoff cases remain verified only by their native evidence.\"]}",action)
 text:="Report.\n\x60\x60\x60taskdeck-progress\n"+raw+"\n\x60\x60\x60"
 x.History=append(x.History,agentchat.HistoryItem{Type:"assistant",Content:text})
 x.Continuation=&agentchat.TurnContinuation{Disposition:agentchat.TurnUnknown,Reason:"unknown_model_turn",ResponseDigest:agentchat.ProviderPayloadDigest([]byte(text))}
 if _,err=store.Save(x,x.Revision);err!=nil{t.Fatal(err)}
 calls:=0
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  calls++
  if !strings.Contains(string(payload),"continue exact next record")||strings.Contains(string(payload),"TaskDeck user-authorized task status check"){t.Fatal("valid long progress must continue directly")}
  return agentchat.ResponsesResult{ResponseID:"done-long-progress",Text:"Task complete: all work done.\n\x60\x60\x60taskdeck-progress\n{\"status\":\"CLAIMED_COMPLETE\"}\n\x60\x60\x60"},nil
 }
 s.autoContinueConversationOne(context.Background(),store,id)
 if calls!=1{t.Fatalf("reclassified legacy continuation did not run: %d",calls)}
}

func TestAgentStandaloneAmbiguousAfterAcknowledgedSuccessAtNoWorkLimit(t *testing.T){
 s,id:=autoFeedbackReadySession(t)
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 x.AutoContinueText=true
 x.ToolCalls[0].RunID="run-auto"
 x.ToolCalls[0].PatchSessionID="native-session"
 x.ToolCalls[0].PackageSHA256=strings.Repeat("a",64)
 x.ToolCalls[0].PackageSize=1
 agentchat.RecordTurnDisposition(&x,"Previous unfinished work.")
 x.Continuation.NoProgressTurns=agentchat.MaxContinuationNoWorkTurns
 if _,err=store.Save(x,x.Revision);err!=nil{t.Fatal(err)}
 calls:=0
 report:="Đã ghi checkpoint. CLI thao tác thật vẫn bị chặn với mã 3.\nBước tiếp theo là hoàn thiện contract revision."
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  calls++
  switch calls{
  case 1:return agentchat.ResponsesResult{ResponseID:"native-ack",Text:report},nil
  case 2:
   if !strings.Contains(string(payload),agentchat.AmbiguousTurnStatusCheckPrefix){t.Fatal("wrong recovery prompt")}
   return agentchat.ResponsesResult{ResponseID:"resolved",Text:"\x60\x60\x60taskdeck-progress\n{\"status\":\"NEEDS_CONTINUATION\",\"next_action\":\"Inspect revision contract\"}\n\x60\x60\x60"},nil
  case 3:
   if !strings.Contains(string(payload),"Inspect revision contract"){t.Fatal("resolved action missing")}
   return agentchat.ResponsesResult{ResponseID:"done",Text:"Task complete: all work done.\n\x60\x60\x60taskdeck-progress\n{\"status\":\"CLAIMED_COMPLETE\"}\n\x60\x60\x60"},nil
  default:t.Fatal("unexpected repeated egress");return agentchat.ResponsesResult{},nil
  }
 }
 s.autoFeedbackOne(context.Background(),store,id)
 x,err=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if calls!=1||!agentchat.AcknowledgedSuccessAmbiguousRecheck(x)||!agentchat.StandaloneAutoContinueCandidate(x){
  t.Fatalf("acknowledged native result stranded: calls=%d status=%s continuation=%+v",calls,x.Status,x.Continuation)
 }
 // A pre-egress rejection must defer this exact status check, not erase
 // the classification needed for re-admission.
 s.deferStandaloneAdmission(store,id,http.StatusServiceUnavailable)
 x,err=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if x.Continuation.Reason!="ambiguous_blocker_report"||x.Continuation.NextRetryAt==nil||agentchat.StandaloneAutoContinueCandidate(x){t.Fatal("status-check backoff lost its reason")}
 x.Continuation.NextRetryAt=nil
 if _,err=store.Save(x,x.Revision);err!=nil{t.Fatal(err)}
 s.autoContinueConversationOne(context.Background(),store,id)
 s.autoContinueConversationOne(context.Background(),store,id)
 s.autoContinueConversationOne(context.Background(),store,id)
 x,err=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 outputs:=0
 for _,item:=range x.History{if item.Type=="function_call_output"&&item.CallID=="call_agent_001"{outputs++}}
 if calls!=3||outputs!=1||!x.AutoContinueText||x.Continuation.Disposition!=agentchat.TurnClaimedComplete{t.Fatalf("wrong recovery: calls=%d outputs=%d progress=%+v",calls,outputs,x.Continuation)}
}


func TestAgentStandaloneStatusOnlyMessageToolFence(t *testing.T){
 for _,unexpected:=range []bool{false,true}{
  name:="valid_report";if unexpected{name="unexpected_call"}
  t.Run(name,func(t *testing.T){
   s,store,id:=newStandaloneAutoContinueFixture(t)
   x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
   calls:=0
   s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
    calls++
    if !agentStatusCheckWireHasNoTools(payload){t.Fatal("status check advertised tools")}
    if unexpected{return agentchat.ResponsesResult{ResponseID:"bad-status",Calls:[]agentchat.FunctionCall{{CallID:"unexpected",Name:"taskdeck_edit",Arguments:"{\"e\":\"r F1:1\\n+new\"}"}}},nil}
    return agentchat.ResponsesResult{ResponseID:"good-status",Text:"\x60\x60\x60taskdeck-progress\n{\"status\":\"NEEDS_CONTINUATION\",\"next_action\":\"Inspect writer\"}\n\x60\x60\x60"},nil
   }
   w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/messages",map[string]any{"message":agentchat.AmbiguousTurnStatusCheckMessage,"confirm_external":true,"expected_revision":x.Revision})
   if w.Code!=200{t.Fatalf("status request: %d %s",w.Code,w.Body)}
   got,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
   want:="completed";if unexpected{want="failed"}
   if calls!=1||got.Status!=want||len(got.ToolCalls)!=len(x.ToolCalls)||got.ProviderRun.Phase!="completed"{t.Fatalf("wrong status-only result: calls=%d status=%s",calls,got.Status)}
   if !unexpected&&got.Continuation.Disposition!=agentchat.TurnNeedsContinuation{t.Fatal("verified next action lost")}
  })
 }
}

func TestAgentRestoresCollectAfterToolFreeStatusBlocker(t *testing.T){
 s,id:=newAgentConversationFixture(t,"stateless")
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 calls:=0
 const report="\x60\x60\x60taskdeck-progress\n{\"status\":\"BLOCKED\",\"next_action\":\"taskdeck_collect_workspace unavailable; restore COLLECT to inspect source\"}\n\x60\x60\x60"
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  calls++
  switch calls{
  case 1:
   return agentchat.ResponsesResult{ResponseID:"native-read",Calls:[]agentchat.FunctionCall{{CallID:"restore-read",Name:"taskdeck_collect_workspace",Arguments:`{"actions":[{"type":"ls","path":"."}]}`}}},nil
  case 2:
   return agentchat.ResponsesResult{ResponseID:"native-answer",Text:"Source inspected; further inspection remains."},nil
  case 3:
   if !agentStatusCheckWireHasNoTools(payload){t.Fatal("advisory status question must remain tool-free")}
   if !strings.Contains(string(payload),"Tools are deliberately omitted ONLY"){t.Fatal("missing temporary tool suppression explanation")}
   return agentchat.ResponsesResult{ResponseID:"status-blocked",Text:report},nil
  case 4:
   var wire struct{Tools []struct{Name string `json:"name"`} `json:"tools"`}
   if err:=json.Unmarshal(payload,&wire);err!=nil{t.Fatal(err)}
   found:=false;for _,tool:=range wire.Tools{if tool.Name=="taskdeck_collect_workspace"{found=true}}
   if !found||!strings.Contains(string(payload),"temporary tool-free status check"){t.Fatal("ordinary recovery did not restore COLLECT schema")}
   return agentchat.ResponsesResult{ResponseID:"real-blocker",Text:"\x60\x60\x60taskdeck-progress\n{\"status\":\"BLOCKED\",\"next_action\":\"Need owner approval for missing prerequisite\"}\n\x60\x60\x60"},nil
  default:t.Fatal("unexpected extra provider call")
  }
  return agentchat.ResponsesResult{},nil
 }
 endpoint:="/api/agent/sessions/"+id+"/messages"
 w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,endpoint,map[string]any{"message":"Inspect project root","confirm_external":true,"expected_revision":1})
 if w.Code!=200||calls!=2{t.Fatalf("initial native read: %d calls=%d %s",w.Code,calls,w.Body)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 x,err=store.UpdateAutomation(id,"local",x.Workspace,x.Revision,"continue",true,"");if err!=nil{t.Fatal(err)}
 w=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,endpoint,map[string]any{"message":agentchat.UnknownCollectionStatusCheckMessage,"confirm_external":true,"expected_revision":x.Revision})
 if w.Code!=200||calls!=3{t.Fatalf("status check: %d calls=%d %s",w.Code,calls,w.Body)}
 x,err=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if !agentchat.StatusCheckCollectionRecovery(x){t.Fatalf("recovery not eligible: %+v",x.Continuation)}
 s.autoContinueConversationOne(context.Background(),store,id)
 s.autoContinueConversationOne(context.Background(),store,id)
 if calls!=4{t.Fatalf("expected one normal recovery, got %d provider calls",calls)}
 x,err=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if agentchat.StatusCheckCollectionRecovery(x)||agentchat.StandaloneAutoContinueCandidate(x){t.Fatal("genuine blocker was rearmed")}
 observed:=0;for _,event:=range x.Events{if event.Kind=="native_collect_observed"{observed++}}
 if observed!=1{t.Fatalf("prior native read replayed: %d observations",observed)}
}

func TestAgentStatusOnlyJSONResumesOrdinaryTools(t *testing.T){
 s,store,id:=newStandaloneAutoContinueFixture(t)
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 x.AutoContinueText=true
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 calls:=0
 const report="\x60\x60\x60json\n{\"status\":\"IN_PROGRESS\",\"next_action\":\"Tiếp tục WS-01.04: COLLECT đúng card, checkpoint và các symbol/source/test liên quan\"}\n\x60\x60\x60"
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  calls++
  if calls==1{if !agentStatusCheckWireHasNoTools(payload){t.Fatal("status tools enabled")};return agentchat.ResponsesResult{ResponseID:"json-status",Text:report},nil}
  if calls!=2||agentStatusCheckWireHasNoTools(payload)||!strings.Contains(string(payload),"taskdeck_collect_workspace"){t.Fatal("ordinary continuation did not restore tools",calls)}
  return agentchat.ResponsesResult{ResponseID:"done",Text:"Task complete: all work done.\n\x60\x60\x60taskdeck-progress\n{\"status\":\"CLAIMED_COMPLETE\"}\n\x60\x60\x60"},nil
 }
 w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/messages",map[string]any{"message":agentchat.UnknownCollectionStatusCheckMessage,"confirm_external":true,"expected_revision":x.Revision})
 if w.Code!=200{t.Fatal(w.Code,w.Body)}
 got,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if got.Status!="completed"||got.Continuation.Disposition!=agentchat.TurnInProgress||!agentchat.StandaloneAutoContinueCandidate(got)||got.History[len(got.History)-1].Content!=report{t.Fatalf("status rejected: %+v",got.Continuation)}
 s.autoContinueConversationOne(context.Background(),store,id)
 s.autoContinueConversationOne(context.Background(),store,id)
 if calls!=2{t.Fatal("wrong continuation count",calls)}
}

func TestAgentStartupRestoresOldFailedStatusAndSchedulerContinues(t *testing.T){
 s,store,id:=newStandaloneAutoContinueFixture(t)
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 x.AutoContinueText=true
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 const report="\x60\x60\x60json\n{\"status\":\"IN_PROGRESS\",\"next_action\":\"Tiếp tục WS-01.04: COLLECT đúng card\"}\n\x60\x60\x60"
 calls:=0
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  calls++
  if calls==1{if !agentStatusCheckWireHasNoTools(payload){t.Fatal("status tools enabled")};return agentchat.ResponsesResult{ResponseID:"status",Text:report},nil}
  if calls!=2||agentStatusCheckWireHasNoTools(payload)||!strings.Contains(string(payload),"taskdeck_collect_workspace"){t.Fatal("bad recovery egress",calls)}
  return agentchat.ResponsesResult{ResponseID:"done",Text:"Task complete: all work done.\n\x60\x60\x60taskdeck-progress\n{\"status\":\"CLAIMED_COMPLETE\"}\n\x60\x60\x60"},nil
 }
 w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/messages",map[string]any{"message":agentchat.UnknownCollectionStatusCheckMessage,"confirm_external":true,"expected_revision":x.Revision})
 if w.Code!=200{t.Fatal(w.Code,w.Body)}
 x,err=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 // Simulate the exact persisted legacy failure, including later telemetry.
 x.Status="failed"
 agentchat.RecordTurnDisposition(&x,"Earlier report without a recognized next action")
 x.AppendEvent("status_check_rejected","failed","","calls=0;sha256="+agentchat.ProviderPayloadDigest([]byte("null")))
 markAgentProviderOutcome(&x,"completed")
 x.AppendEvent("clp_http_attempt","failed","","telemetry")
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 reopened,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 before,err:=reopened.Get(id,"local");if err!=nil{t.Fatal(err)}
 if !agentAutoFeedbackNeedsWork(before)||agentchat.StatusCheckFormatRecoveryReason(before)!="ready"{t.Fatal("persisted journal not scheduled",agentchat.StatusCheckFormatRecoveryReason(before))}
 s.agentReconcileOneStartupSession(context.Background(),reopened,id)
 got,err:=reopened.Get(id,"local");if err!=nil{t.Fatal(err)}
 if calls!=1||got.Status!="completed"||got.Continuation.Disposition!=agentchat.TurnInProgress||!agentchat.StandaloneAutoContinueCandidate(got){t.Fatalf("startup recovery missing: calls=%d status=%s continuation=%+v",calls,got.Status,got.Continuation)}
 s.processAgentAutoFeedbackSession(context.Background(),reopened,id)
 s.processAgentAutoFeedbackSession(context.Background(),reopened,id)
 got,err=reopened.Get(id,"local");if err!=nil{t.Fatal(err)}
 if calls!=2||got.Continuation.Disposition!=agentchat.TurnClaimedComplete{t.Fatal("scheduler did not continue exactly once",calls,got.Continuation)}
}

func TestAgentRejectedMessageRetryUnlimitedRestartsOldHTTP400(t *testing.T){
 s,store,id:=newStandaloneAutoContinueFixture(t)
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 x.AutoContinueText=true;x.RetryMode=agentchat.RetryOff
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 calls:=0
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  calls++
  if calls==1{return agentchat.ResponsesResult{},&agentchat.ProviderError{Code:"PROVIDER_HTTP_400",Stage:"provider_http",HTTPStatus:400}}
  if calls!=2||!strings.Contains(string(payload),"ORIGINAL unfinished task"){t.Fatal("unexpected recovery request",calls)}
  return agentchat.ResponsesResult{ResponseID:"done",Text:"Task complete: all work done.\n\x60\x60\x60taskdeck-progress\n{\"status\":\"CLAIMED_COMPLETE\"}\n\x60\x60\x60"},nil
 }
 w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/messages",map[string]any{"message":"Continue original task","confirm_external":true,"expected_revision":x.Revision})
 if w.Code!=502{t.Fatal(w.Code,w.Body)}
 x,err=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if x.ProviderRun==nil||x.ProviderRun.Phase!="rejected"||agentRejectedMessageResumeCandidate(x){t.Fatal("expected definite rejected run without retry grant")}
 x,err=store.UpdateAutomation(id,"local",x.Workspace,x.Revision,"retry",false,agentchat.RetryUnlimited);if err!=nil{t.Fatal(err)}
 x.ProviderRun.UpdatedAt=time.Now().UTC().Add(-time.Minute)
 // Keep run timestamps ordered in this synthetic persisted legacy case.
 x.ProviderRun.CreatedAt=x.ProviderRun.UpdatedAt.Add(-time.Second)
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 if !agentAutoFeedbackNeedsWork(x){t.Fatal(agentRejectedMessageResumeState(x,time.Now().UTC()))}
 s.processAgentAutoFeedbackSession(context.Background(),store,id)
 s.processAgentAutoFeedbackSession(context.Background(),store,id)
 got,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if calls!=2||got.Status!="completed"||got.ProviderRun.ID==x.ProviderRun.ID{t.Fatalf("old rejected request did not resume: %d %s",calls,got.Status)}
}

func TestAgentManifestUnknownContinuesUntilExplicitCompletion(t *testing.T){
 s,store,id:=newStandaloneAutoContinueFixture(t)
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 x.AutoContinueText=true
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 calls:=0
 report:="Đã đọc lại checkpoint và kiểm tra contract native về queue. Blocker riêng của writer: cần receipt gốc hoặc trạng thái queue hiện hành. Công việc offline độc lập khác vẫn có thể tiếp tục."
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  calls++
  switch calls{
  case 1:return agentchat.ResponsesResult{ResponseID:"manifest",Calls:[]agentchat.FunctionCall{{CallID:"manifest-last",Name:agentchat.AIManifestToolName,Arguments:`{"name":"UCC"}`}}},nil
  case 2:return agentchat.ResponsesResult{ResponseID:"unknown",Text:report},nil
  case 3,4:
   if agentStatusCheckWireHasNoTools(payload)||!strings.Contains(string(payload),"taskdeck_collect_workspace"){t.Fatal("UNKNOWN did not restore normal tools")}
   if calls==3{return agentchat.ResponsesResult{ResponseID:"unknown-again",Text:"I have inspected the checkpoint."},nil}
   return agentchat.ResponsesResult{ResponseID:"prose-complete",Text:"Task complete: all work done."},nil
  case 5:return agentchat.ResponsesResult{ResponseID:"complete",Text:"\x60\x60\x60taskdeck-progress\n{\"status\":\"CLAIMED_COMPLETE\"}\n\x60\x60\x60"},nil
  default:t.Fatal("continued after explicit completion")
  }
  return agentchat.ResponsesResult{},nil
 }
 w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/messages",map[string]any{"message":"Finish the original task","confirm_external":true,"expected_revision":x.Revision})
 if w.Code!=200{t.Fatal(w.Code,w.Body)}
 got,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if calls!=2||got.ProviderRun.Kind!="ai_manifest"||got.Continuation.Disposition!=agentchat.TurnUnknown||!agentchat.UnconfirmedTurnContinuation(got){t.Fatalf("manifest incident not reproduced: %d %+v %+v",calls,got.ProviderRun,got.Continuation)}
 for i:=0;i<4;i++{s.processAgentAutoFeedbackSession(context.Background(),store,id)}
 if calls!=5{t.Fatal("continuation stopped early",calls)}
}

func TestAgentFailedInferenceFreshResumeIgnoresErrorClass(t *testing.T){
 for _,kind:=range []string{"message","ai_manifest"}{
  for _,phase:=range []string{"rejected","unknown","acknowledged"}{
   now:=time.Now().UTC()
   x:=agentchat.Session{Owner:"local",Status:"failed",AutoContinueText:true,RetryMode:agentchat.RetryUnlimited,
    ProviderRun:&agentchat.ProviderRun{Kind:kind,Phase:phase,ProviderFingerprint:"p",UpdatedAt:now.Add(-time.Minute)},
    History:[]agentchat.HistoryItem{{Type:"user",Content:"Original goal"}}}
   if kind=="ai_manifest"{
    x.ProviderRun.CallID="manifest"
    x.History=append(x.History,agentchat.HistoryItem{Type:"function_call",Name:agentchat.AIManifestToolName,CallID:"manifest",Arguments:`{"name":"UCC"}`},agentchat.HistoryItem{Type:"function_call_output",CallID:"manifest",Content:"exact manifest"})
   }
   if !agentRejectedMessageResumeCandidate(x){t.Fatal("failed inference stranded",kind,phase,agentRejectedMessageResumeState(x,now))}
   if kind=="ai_manifest"{
    h,n,ok:=agentFailedManifestResumeProjection(x,x.History,agentchat.HistoryItem{Type:"user",Content:rejectedMessageResumeInstruction})
    if !ok||len(n)!=3||agentMandatoryRetrySuffix(append(h,n...))!=1{t.Fatal("manifest receipt not mandatory")}
   }
   x.RetryMode=agentchat.RetryOff
   if agentRejectedMessageResumeCandidate(x){t.Fatal("opt out ignored")}
  }
 }
}

const composerBindingBlockedReport="Receipt: SSH và DB SELECT đều NATIVE_COLLECTION_FAILED.\nBlocker duy nhất: invalid UCP tool binding.\nBước độc lập duy nhất còn phía owner: sửa COLLECT binding.\n\n"+
 "\x60\x60\x60json\n{\"status\":\"BLOCKED\",\"next_action\":\"taskdeck_collect_workspace SSH và db đều NATIVE_COLLECTION_FAILED invalid UCP tool binding; owner cần sửa COLLECT binding.\"}\n\x60\x60\x60"

func TestAgentStandaloneComposerJSONBlockerStops(t *testing.T){
 for _,statusOnly:=range []bool{false,true}{
  t.Run(fmt.Sprintf("statusOnly=%t",statusOnly),func(t *testing.T){
   s,store,id:=newStandaloneAutoContinueFixture(t)
   x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
   x.AutoContinueText=true
   x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
   calls:=0
   s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,_ []byte)(agentchat.ResponsesResult,error){
    calls++
    return agentchat.ResponsesResult{ResponseID:"composer-blocked",Text:composerBindingBlockedReport},nil
   }
   if statusOnly{
    w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/messages",map[string]any{"message":agentchat.UnknownCollectionStatusCheckMessage,"confirm_external":true,"expected_revision":x.Revision})
    if w.Code!=200{t.Fatalf("status check: %d %s",w.Code,w.Body)}
   }else{s.autoContinueConversationOne(context.Background(),store,id)}
   for i:=0;i<3;i++{s.autoContinueConversationOne(context.Background(),store,id)}
   x,err=store.Get(id,"local");if err!=nil{t.Fatal(err)}
   if calls!=1||!x.AutoContinueText||x.Continuation==nil||x.Continuation.Disposition!=agentchat.TurnBlocked||agentchat.StandaloneAutoContinueCandidate(x){t.Fatalf("blocker repeated: calls=%d continuation=%+v",calls,x.Continuation)}
   // A previously persisted misclassification must not send a new request.
   x.Continuation.Disposition=agentchat.TurnUnknown
   x.Continuation.Reason="ambiguous_blocker_report"
   if _,err=store.Save(x,x.Revision);err!=nil{t.Fatal(err)}
   s.autoContinueConversationOne(context.Background(),store,id)
   if calls!=1{t.Fatalf("legacy blocker repeated: calls=%d",calls)}
   w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodGet,"/api/agent/sessions/"+id,nil)
   var response struct{Session agentchat.Session `json:"session"`;AutoContinueMonitor bool `json:"auto_continue_monitor"`}
   if w.Code!=200||json.Unmarshal(w.Body.Bytes(),&response)!=nil||response.Session.Continuation==nil||response.Session.Continuation.Disposition!=agentchat.TurnBlocked||response.AutoContinueMonitor{t.Fatalf("legacy blocker UI projection: %d %+v",w.Code,response.Session.Continuation)}
  })
 }
}
