package server

import(
 "context"
 "encoding/json"
 "fmt"
 "time"
 "strings"
 "testing"
 "bletonfc/vscode_tasks_menu/internal/agentchat"
)
func TestAgentCLP20MandatoryReceiptAcrossContextRecovery(t *testing.T){
 for _,fallback:=range []bool{false,true}{
  goal:=agentchat.HistoryItem{Type:"user",Content:"Original owner goal"}
  call:=agentchat.HistoryItem{Type:"function_call",CallID:"read",Name:"taskdeck_collect_workspace",Arguments:`{"project":{"key":"p","id":"id"},"actions":[{"type":"file","path":"a"}]}`}
  receipt:=agentchat.HistoryItem{Type:"function_call_output",CallID:"read",Content:`{"status":"PASS","text":"`+strings.Repeat("exact-receipt-",14000)+`"}`}
  if fallback{call=agentchat.HistoryItem{Type:"assistant",Content:call.Arguments};receipt=agentchat.HistoryItem{Type:"user",Content:agentchat.NativeCollectionTextObservationPrefix+receipt.Content}}
  history:=[]agentchat.HistoryItem{goal}
  for i:=0;i<5;i++{history=append(history,agentchat.HistoryItem{Type:"assistant",Content:strings.Repeat("optional-old-context-",12000)})}
  next:=[]agentchat.HistoryItem{call,receipt,{Type:"user",Content:agentCollectionResumeInstruction}}
  raw,err:=agentchat.BuildResponsesRequest(agentchat.RequestConfig{Model:"m",Instructions:"Trusted policy",Mode:agentchat.Stateless,History:history,Next:next,MaxOutputTokens:65536});if err!=nil{t.Fatal(err)}
  for i:=0;i<3;i++{
   reduced,ok:=agentRetryContextPayload(raw);if !ok{t.Fatalf("recovery %d failed",i)}
   var wire struct{Input []map[string]string `json:"input"`}
   if json.Unmarshal(reduced,&wire)!=nil{t.Fatal("invalid wire")}
   count:=0
   for _,it:=range wire.Input{if it["output"]==receipt.Content||it["content"]==receipt.Content{count++}}
   if count!=1||!strings.Contains(string(reduced),"Original owner goal"){t.Fatalf("fallback=%v round=%d lost mandatory context",fallback,i)}
   raw=reduced
  }
 }
}

func TestAgentLegacyEmptyPatchFeedbackRecoveryKeepsExactReceipt(t *testing.T){
 call:=agentchat.HistoryItem{Type:"function_call",Name:"taskdeck_submit_patch",CallID:"patch",Arguments:"{}"}
 out:=agentchat.HistoryItem{Type:"function_call_output",CallID:"patch",Content:`{"status":"PASS","rc":0}`}
 x:=agentchat.Session{Owner:"local",Status:"failed",AutoContinueText:true,AutoFeedback:true,AutoFeedbackPersistent:true,RetryMode:agentchat.RetryUnlimited,
  ProviderRun:&agentchat.ProviderRun{ID:"r11-e20",Kind:"feedback",Phase:"unknown",CallID:"patch",PayloadSHA256:strings.Repeat("a",64),ProviderFingerprint:"p"},
  History:[]agentchat.HistoryItem{{Type:"user",Content:"Original review"},call,out},
  ToolCalls:[]agentchat.ToolCallRecord{{CallID:"patch",Name:call.Name,Status:"done",FeedbackSent:true,FeedbackStatus:"unknown",
   Result:out.Content,RunID:"native-run",PatchSessionID:"native-session",PromptID:"prompt",SelectedIndex:1,PackageSHA256:strings.Repeat("b",64),PackageSize:100,ArgumentsSHA256:agentPatchPayloadSHA256(call.Arguments)}},
  Events:[]agentchat.SessionEvent{{Seq:20,Kind:"provider_egress",CallID:"patch",Detail:"feedback"},{Seq:21,Kind:"feedback_unknown",CallID:"patch",Status:"failed",Detail:"provider_acknowledgement_unconfirmed: JSON_PARSE_FAILED"}}}
 if !agentPatchFeedbackAutoResumeReady(x){t.Fatal("exact historical receipt not recoverable")}
 next:=agentchat.HistoryItem{Type:"user",Content:agentPatchFeedbackResumeInstruction}
 h,n,ok:=agentPatchFeedbackResumeProjection(x,x.History,next)
 if !ok||len(h)!=1||len(n)!=3||n[0]!=call||n[1]!=out||n[2]!=next{t.Fatal("exact receipt not projected as mandatory")}
 if agentMandatoryRetrySuffix(append(h,n...))!=1{t.Fatal("context retry could lose receipt")}
 if x.ToolCalls[0].FeedbackStatus!="unknown"||len(x.History)!=3{t.Fatal("recovery invented ACK or changed canonical history")}
 raw,err:=agentchat.BuildResponsesRequest(agentchat.RequestConfig{Model:"m",Instructions:"policy",Mode:agentchat.Stateless,History:h,Next:n})
 if err!=nil{t.Fatal(err)}
 if !strings.Contains(string(raw),`"call_id":"patch"`){t.Fatal("wire missing exact call")}
 for _,mutate:=range []func(*agentchat.Session){
  func(y *agentchat.Session){y.AutoContinueText=false},
  func(y *agentchat.Session){y.AutoFeedback=false},
  func(y *agentchat.Session){y.AutoFeedbackPersistent=false},
  func(y *agentchat.Session){y.RetryMode=agentchat.RetryOff},
  func(y *agentchat.Session){y.RetryMode=agentchat.RetryLimited},
  func(y *agentchat.Session){y.Status="cancelled"},
  func(y *agentchat.Session){y.ProviderRun.Phase="sending"},
  func(y *agentchat.Session){y.History[2].Content=`{"status":"PASS","rc":1}`},
  func(y *agentchat.Session){y.ToolCalls[0].Status="running"},
 }{
  y:=x;r:=*x.ProviderRun;y.ProviderRun=&r
  y.History=append([]agentchat.HistoryItem(nil),x.History...)
  y.ToolCalls=append([]agentchat.ToolCallRecord(nil),x.ToolCalls...)
  y.Events=append([]agentchat.SessionEvent(nil),x.Events...)
  mutate(&y)
  if agentPatchFeedbackAutoResumeReady(y){t.Fatal("unsafe legacy recovery admitted")}
 }
}

// An ambiguous continuation followed by consent revocation must not replay the
// native Patch or upgrade the old feedback to ACK. Exercise the real caller.
func TestAgentAutoFeedbackResumeRevokedDuringTransportRetry(t *testing.T) {
 s,id:=newAgentConversationFixture(t,"stateless")
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 for _,option:=range []string{"continue","feedback"}{
  x,err=store.UpdateAutomation(id,"local",x.Workspace,x.Revision,option,true,"");if err!=nil{t.Fatal(err)}
 }
 x,err=store.UpdateAutomation(id,"local",x.Workspace,x.Revision,"retry",false,agentchat.RetryUnlimited);if err!=nil{t.Fatal(err)}
 call:=agentchat.HistoryItem{Type:"function_call",Name:"taskdeck_submit_patch",CallID:"patch",Arguments:"{}"}
 receipt:=`{"status":"PASS","rc":0}`
 x.History=[]agentchat.HistoryItem{{Type:"user",Content:"Original review"},call,{Type:"function_call_output",CallID:"patch",Content:receipt}}
 x.ToolCalls=[]agentchat.ToolCallRecord{{CallID:"patch",Name:call.Name,Status:"done",FeedbackSent:true,FeedbackStatus:"unknown",Result:receipt,RunID:"native-run",PatchSessionID:"native-session",PromptID:"prompt",SelectedIndex:1,PackageSHA256:strings.Repeat("b",64),PackageSize:100,ArgumentsSHA256:agentPatchPayloadSHA256(call.Arguments)}}
 x.Status="failed"
 x.AppendEvent("provider_egress","requesting_ai","patch","feedback")
 seq:=x.EventSeq
 x.AppendEvent("feedback_unknown","failed","patch","provider_acknowledgement_unconfirmed: JSON_PARSE_FAILED")
 now:=time.Now().UTC()
 registry,err:=s.agentChatProviders();if err!=nil{t.Fatal(err)}
 provider,err:=registry.Get("local",x.ProviderID);if err!=nil{t.Fatal(err)}
 model,ok:=provider.FindModel(x.ModelID);if !ok{t.Fatal("fixture model missing")}
 x.ProviderRun=&agentchat.ProviderRun{ID:fmt.Sprintf("r11-e%d",seq),Kind:"feedback",Phase:"unknown",CallID:"patch",PayloadSHA256:strings.Repeat("a",64),ProviderFingerprint:agentchat.CapabilityFingerprint(provider,model),CreatedAt:now,UpdatedAt:now}
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 if !agentPatchFeedbackAutoResumeReady(x){t.Fatal("fixture not eligible for automatic recovery")}
 calls:=0
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,_ []byte)(agentchat.ResponsesResult,error){
  calls++
  if calls>1{t.Fatal("revoked automatic feedback sent another provider request")}
  current,e:=store.Get(id,"local");if e!=nil{t.Fatal(e)}
  if _,e=store.UpdateAutomation(id,"local",current.Workspace,current.Revision,"feedback",false,"");e!=nil{t.Fatal(e)}
  return agentchat.ResponsesResult{},&agentchat.ProviderError{Code:"RESPONSE_HEADER_TIMEOUT",Retryable:true,Ambiguous:true}
 }
 if !s.autoResumePatchFeedbackOne(context.Background(),store,id){t.Fatal("automatic recovery not admitted")}
 got,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if calls!=1{t.Fatalf("unexpected provider attempts: %d",calls)}
 if got.ProviderRun==nil||got.ProviderRun.Phase!="unknown"||got.Status!="failed"{t.Fatalf("ambiguous continuation not persisted: %+v",got.ProviderRun)}
 if got.ProviderRun.ID==x.ProviderRun.ID||got.ProviderRun.Kind!="message"||!got.ProviderRun.FeedbackAutoResume{t.Fatalf("new automatic continuation not durably recorded: %+v",got.ProviderRun)}
 audit,err:=store.ProviderAttempts(id,"local");if err!=nil{t.Fatal(err)}
 if audit==nil||audit.RunID!=got.ProviderRun.ID||audit.Total!=1{t.Fatalf("unexpected continuation attempt audit: %+v",audit)}
 if len(audit.Attempts)!=1||audit.Attempts[0].Outcome!=agentchat.AttemptHeaderTimeout{t.Fatalf("missing ambiguous first-attempt outcome: %+v",audit.Attempts)}
 if audit.Attempts[0].PayloadSHA256!=got.ProviderRun.PayloadSHA256{t.Fatal("attempt audit did not bind the new continuation payload")}
 if got.AutoFeedback||got.AutoFeedbackPersistent{t.Fatal("revoked consent was not retained in journal")}
 if len(got.ToolCalls)!=1||got.ToolCalls[0].FeedbackStatus!="unknown"||got.ToolCalls[0].Result!=receipt{t.Fatal("original receipt or UNKNOWN acknowledgement changed")}
 if len(got.History)<3||got.History[2].Content!=receipt{t.Fatal("canonical receipt changed")}
 // A subsequent automatic sweep must not create another continuation after
 // the grant was revoked and the previous continuation became UNKNOWN.
 if s.autoResumePatchFeedbackOne(context.Background(),store,id){t.Fatal("revoked feedback recovery admitted again")}
 again,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if calls!=1||again.ProviderRun==nil||again.ProviderRun.ID!=got.ProviderRun.ID||again.ProviderRun.Phase!="unknown"{t.Fatal("later automatic recovery changed UNKNOWN or sent another request")}
 if len(again.ToolCalls)!=1||again.ToolCalls[0].Result!=receipt||again.ToolCalls[0].FeedbackStatus!="unknown"{t.Fatal("later recovery altered original feedback receipt")}
 afterAudit,err:=store.ProviderAttempts(id,"local");if err!=nil{t.Fatal(err)}
 if afterAudit==nil||afterAudit.RunID!=audit.RunID||afterAudit.Total!=audit.Total||len(afterAudit.Attempts)!=1||afterAudit.Attempts[0].Outcome!=agentchat.AttemptHeaderTimeout||afterAudit.Attempts[0].PayloadSHA256!=got.ProviderRun.PayloadSHA256{t.Fatal("revoked sweep changed provider attempt audit")}
}

func TestAgentLostCompactUCEFeedbackResponseResume(t *testing.T){
 args:=`{"e":"@F7\ns 124 \"old\" \"new\""}`
 _,normalized,err:=agentchat.NormalizeUCEApprovalArguments(args)
 if err!=nil{t.Fatal(err)}
 call:=agentchat.HistoryItem{Type:"function_call",Name:"taskdeck_edit",CallID:"patch",Arguments:args}
 out:=agentchat.HistoryItem{Type:"function_call_output",CallID:"patch",Content:`{"s":"PASS","m":"APPLIED","x":true}`}
 x:=agentchat.Session{Owner:"local",Status:"failed",AutoContinueText:true,AutoFeedback:true,AutoFeedbackPersistent:true,RetryMode:agentchat.RetryUnlimited,
  ProviderRun:&agentchat.ProviderRun{ID:"r11-e20",Kind:"feedback",Phase:"unknown",CallID:"patch",PayloadSHA256:strings.Repeat("a",64),ProviderFingerprint:"p"},
  History:[]agentchat.HistoryItem{{Type:"user",Content:"Original review"},call,out},
  ToolCalls:[]agentchat.ToolCallRecord{{CallID:"patch",Name:"taskdeck_submit_patch",Status:"done",FeedbackSent:true,FeedbackStatus:"unknown",Result:out.Content,RunID:"native-run",PatchSessionID:"native-session",PromptID:"prompt",SelectedIndex:1,PackageSHA256:strings.Repeat("b",64),PackageSize:100,ArgumentsSHA256:agentchat.ProviderPayloadDigest(normalized)}},
  Events:[]agentchat.SessionEvent{{Seq:20,Kind:"provider_egress",CallID:"patch",Detail:"feedback"},{Seq:21,Kind:"turn_interrupted",Status:"failed",Detail:"provider_response_not_saved"}}}
 for _,detail:=range []string{"provider_response_not_saved","provider_response_save_failed","orphaned_provider_run"}{
  x.Events[1].Detail=detail
  if !agentPatchFeedbackAutoResumeReady(x){t.Fatal("lost response stranded",detail)}
  h,n,ok:=agentPatchFeedbackResumeProjection(x,x.History,agentchat.HistoryItem{Type:"user",Content:agentPatchFeedbackResumeInstruction})
  if !ok||len(n)!=3||n[0]!=call||n[1]!=out||agentMandatoryRetrySuffix(append(h,n...))!=1{t.Fatal("exact compact receipt lost")}
 }
 x.Events[1]=agentchat.SessionEvent{Seq:21,Kind:"feedback_unknown",Status:"failed",CallID:"patch",Detail:"provider_acknowledgement_unconfirmed: REQUEST_TIMEOUT"}
 if !agentPatchFeedbackAutoResumeReady(x){t.Fatal("timeout stranded")}
 // Failure of the recovery message must not strand the same receipt.
 x.ProviderRun.Kind="message";x.ProviderRun.CallID="";x.ProviderRun.FeedbackAutoResume=true
 x.History=append(x.History,agentchat.HistoryItem{Type:"user",Content:agentPatchFeedbackResumeInstruction})
 for _,phase:=range []string{"unknown","rejected","acknowledged"}{
  x.ProviderRun.Phase=phase
  if !agentPatchFeedbackAutoResumeReady(x){t.Fatal("recovery failed again and stopped",phase)}
  h,n,ok:=agentPatchFeedbackResumeProjection(x,x.History,agentchat.HistoryItem{Type:"user",Content:agentPatchFeedbackResumeInstruction})
  if !ok||len(h)!=1||len(n)!=3||n[0]!=call||n[1]!=out{t.Fatal("retry lost receipt or duplicated synthetic prompts")}
 }
 x.ToolCalls[0].ArgumentsSHA256=strings.Repeat("c",64)
 if agentPatchFeedbackAutoResumeReady(x){t.Fatal("wrong native binding admitted")}
}
