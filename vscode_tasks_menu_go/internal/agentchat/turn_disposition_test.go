package agentchat

import (
 "time"
 "strings"
 "encoding/json"
 "unicode/utf8"
 "testing"
)

func TestTurnDispositionVietnameseAuditCheckpoint(t *testing.T){
 text:="Đã tiếp tục thu thập bằng chứng cho M03–M06 và lưu checkpoint bền vững. "+
  "Audit chưa hoàn tất: chưa phân loại đủ 37 trường hợp. "+
  "Bước tiếp theo: kiểm tra save/worker/runtime của M03–M06, sau đó M07–M10."
 c:=AnalyzeTurnText(text)
 if c.Disposition!=TurnNeedsContinuation || !strings.Contains(c.NextAction,"M07–M10")||
  len(c.ResponseDigest)!=64||len(c.ProgressSignature)!=64{
  t.Fatalf("unfinished audit must be resumed, got %+v",c)
 }

}
func TestTurnDispositionStrictModelMetadata(t *testing.T){
 text:="Audit progress\n"+ "~~~" // A non-fenced imitation must not be parsed as metadata.
 c:=AnalyzeTurnText(text)
 if c.Disposition!=TurnUnknown{t.Fatalf("unexpected metadata from text: %+v",c)}
 valid:="Start\n"+"\x60\x60\x60taskdeck-progress\n"+
  `{"status":"NEEDS_CONTINUATION","next_action":"Read M07-M10","checkpoint_path":"docs/audit.md","evidence_refs":["collect-real-id"]}` +
  "\n```"
 c=AnalyzeTurnText(valid)
 if c.Disposition!=TurnNeedsContinuation||c.NextAction!="Read M07-M10"||
  c.CheckpointPath!="docs/audit.md"||len(c.EvidenceRefs)!=1{
  t.Fatalf("structured progress was lost: %+v",c)
 }
 invalid:="```taskdeck-progress\n"+
  `{"status":"NEEDS_CONTINUATION","next_action":"Read","checkpoint_path":"../../outside"}` +
  "\n```"
 if got:=AnalyzeTurnText(invalid);got.CheckpointPath!=""{
  t.Fatalf("unsafe checkpoint path accepted: %+v",got)
 }
 unknownField:="```taskdeck-progress\n"+
  `{"status":"NEEDS_CONTINUATION","secret_authority":true}` +
  "\n```"
 if got:=AnalyzeTurnText(unknownField);got.Disposition!=TurnUnknown{
  t.Fatalf("unknown metadata key granted scheduling authority: %+v",got)
 }
}
func TestTurnDispositionUnknownDoesNotGrantContinuation(t *testing.T){
 x:=Session{Owner:"local",Status:"completed",AutoContinueText:true}
 RecordTurnDisposition(&x,"Here is the technical information you requested.")
 if StandaloneAutoContinueCandidate(x){t.Fatal("unconfirmed work automatically resumed")}
 RecordTurnDisposition(&x,"Task complete: all work done.")
 if StandaloneAutoContinueCandidate(x){t.Fatal("completion claim automatically resumed")}
 RecordTurnDisposition(&x,"Remaining work: verify M07. Next step: collect sources.")
 if !StandaloneAutoContinueCandidate(x){t.Fatal("unfinished task not eligible")}
 x.ProviderRun=&ProviderRun{Phase:"unknown"}
 if StandaloneAutoContinueCandidate(x){t.Fatal("unknown provider outcome replayed")}
 x.ProviderRun=nil
 x.Status="cancelled"
 if StandaloneAutoContinueCandidate(x){t.Fatal("cancelled turn resumed")}
 x.Status="completed"
 x.ToolCalls=[]ToolCallRecord{{CallID:"patch",Status:"done",FeedbackStatus:"unknown"}}
 if StandaloneAutoContinueCandidate(x){t.Fatal("ambiguous feedback bypassed")}
 x.ToolCalls=nil
 x.AutoContinueText=false
 if StandaloneAutoContinueCandidate(x){t.Fatal("no opt-in bypassed")}
}
func TestTextRephrasingDoesNotResetDurableNoProgress(t *testing.T){
 x:=Session{}
 RecordTurnDisposition(&x,"Audit chưa hoàn tất. Bước tiếp theo: đọc M07.")
 x.Continuation.NoProgressTurns=3
 RecordTurnDisposition(&x,"Audit vẫn chưa xong. Bước tiếp theo: kiểm tra M08.")
 if x.Continuation.NoProgressTurns!=3{
  t.Fatalf("rephrased text reset machine counter: %+v",x.Continuation)
 }
 if !ValidTurnContinuation(x.Continuation){t.Fatal("invalid durable continuation")}
}


func TestHistoricalUnconfirmedFeedbackRequiresNewTurnAndExactReceipt(t *testing.T){
 old:=ToolCallRecord{CallID:"old",Name:"taskdeck_submit_patch",Status:"done",Result:`{"status":"PASS"}`,FeedbackSent:true,FeedbackStatus:"unknown"}
 x:=Session{Owner:"local",Status:"completed",AutoContinueText:true,ProviderRun:&ProviderRun{Phase:"completed"},ToolCalls:[]ToolCallRecord{old},
 History:[]HistoryItem{{Type:"function_call",Name:old.Name,CallID:old.CallID},{Type:"function_call_output",CallID:old.CallID,Content:old.Result},{Type:"user",Content:"continue"},{Type:"assistant",Content:"Remaining work: inspect sources."}}}
 RecordTurnDisposition(&x,x.History[3].Content)
 if !HistoricalUnconfirmedFeedback(x,old)||!StandaloneAutoContinueCandidate(x){t.Fatal("historical ambiguity blocked new turn")}
 x.ProviderRun.Phase="unknown"
 if HistoricalUnconfirmedFeedback(x,old)||StandaloneAutoContinueCandidate(x){t.Fatal("active provider ambiguity bypassed")}
 x.ProviderRun.Phase="completed"
 x.History=x.History[:3]
 if HistoricalUnconfirmedFeedback(x,old){t.Fatal("user input without provider response treated as recovery")}
 x.History=append(x.History,HistoryItem{Type:"assistant",Content:"new response"})
 x.History[1].Content="different receipt"
 if HistoricalUnconfirmedFeedback(x,old){t.Fatal("mismatched output accepted")}
}


func TestTurnDispositionClippedMilestoneAnnouncement(t *testing.T){
 for _,text:=range []string{
  "Tiếp tục P1.1.2.3: thu thập nguồn và contract đã xác minh, rồi triển khai một đơn vị có kiểm",
  "Continue M17-02: inspect the current receipt and implement the",
  "Continuing with UAG-02: verify the source",
 }{
  x:=Session{Owner:"local",Status:"completed",AutoContinueText:true}
  RecordTurnDisposition(&x,text)
  if x.Continuation.Disposition!=TurnNeedsContinuation||x.Continuation.Reason!="unfinished_action_announcement"||x.Continuation.NextAction==""{
   t.Fatalf("unfinished milestone announcement not recognized: %+v",x.Continuation)
  }
  if !StandaloneAutoContinueCandidate(x){t.Fatal("consented unfinished milestone should be eligible")}
  x.AutoContinueText=false
  if StandaloneAutoContinueCandidate(x){t.Fatal("announcement bypassed opt-in")}
  x.AutoContinueText=true
  x.ProviderRun=&ProviderRun{Phase:"unknown"}
  if StandaloneAutoContinueCandidate(x){t.Fatal("announcement bypassed ambiguous provider fence")}
  x.ProviderRun=nil
  x.Continuation.NoProgressTurns=MaxContinuationNoWorkTurns
  if !StandaloneAutoContinueCandidate(x){t.Fatal("unfinished announcement was stopped by diagnostic counter")}
 }
 for _,text:=range []string{
  "Tiếp tục P1.1.2.3: đã hoàn thành toàn bộ.",
  "Tiếp tục P1.1.2.3: bị chặn bởi điều kiện bắt buộc.",
  "Continue reading the documentation for more information.",
  "Here is a sample: Continue M17-02: inspect the current receipt.",
 }{
  if c:=AnalyzeTurnText(text);c.Disposition==TurnNeedsContinuation||c.Disposition==TurnInProgress{
   t.Fatalf("ordinary guidance, completion or blocker unexpectedly scheduled: %q %+v",text,c)
  }
 }
}

func TestTurnDispositionClippedMilestoneActionUTF8Bound(t *testing.T){
 c:=AnalyzeTurnText("Tiếp tục P1.1.2.3: "+strings.Repeat("kiểm ",200))
 if c.Disposition!=TurnNeedsContinuation||!ValidTurnContinuation(c)||len(c.NextAction)>500{t.Fatalf("invalid bounded announcement: %+v",c)}
}

func TestUnknownCollectionProgressRecheckBounded(t *testing.T){
 text:="The log shows the following transactions."
 x:=Session{Owner:"local",Status:"completed",AutoContinueText:true,
  ProviderRun:&ProviderRun{Kind:"collection",Phase:"completed",CallID:"read"},
  History:[]HistoryItem{{Type:"user",Content:"Audit all records"},
   {Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"read",Arguments:"{}"},
   {Type:"function_call_output",CallID:"read",Content:"{}"},
   {Type:"assistant",Content:text}}}
 RecordTurnDisposition(&x,text)
 if !UnknownCollectionProgressRecheck(x)||!StandaloneAutoContinueCandidate(x){t.Fatal("confirmed collection UNKNOWN must get status check")}
 x.AutoContinueText=false
 if StandaloneAutoContinueCandidate(x){t.Fatal("opt-out bypassed")}
 x.AutoContinueText=true
 x.ProviderRun.Phase="unknown"
 if StandaloneAutoContinueCandidate(x){t.Fatal("ambiguous provider replay")}
 x.ProviderRun.Phase="completed"
 x.ProviderRun.Kind="message"
 if StandaloneAutoContinueCandidate(x){t.Fatal("UNKNOWN status check loop")}
 x.ProviderRun.Kind="collection"
 x.History[2].CallID="other"
 if StandaloneAutoContinueCandidate(x){t.Fatal("mismatched receipt")}
 x.History[2].CallID="read"
 x.Continuation.NoProgressTurns=MaxContinuationNoWorkTurns
 if !StandaloneAutoContinueCandidate(x){t.Fatal("diagnostic count stopped eligible COLLECT recheck")}
 x.Continuation.NoProgressTurns=0
 RecordTurnDisposition(&x,"Task complete: all work done.")
 if StandaloneAutoContinueCandidate(x){t.Fatal("completed task should not recheck")}
}

func TestTurnProgressLongVietnameseActionAndLegacyRecovery(t *testing.T){
 action:="Chỉ báo cáo dòng khác nhau theo bảng sáu cột UID, Type, buyInfo production, rewardInfo production, buyInfo backup, rewardInfo backup; JSON đầy đủ, không lặp. Danh sách UID: 272000007, 255000039, 243000474, 260000039, 219000202, 276000091, 231000071 (server 237). Chưa xác nhận UID nào hoàn tất toàn bộ. UID 231000071 đã báo cáo type 201, 301, 801; tiếp tục type 701 và kiểm tra các UID/type còn lại, kể cả dòng chỉ có một phía. Không coi grep với mẫu giới hạn là bằng chứng đầy đủ."
 if len(action)!=559||utf8.RuneCountInString(action)!=481{t.Fatal("incident fixture changed")}
 raw,err:=json.Marshal(declaredTurnProgress{Status:TurnNeedsContinuation,NextAction:action});if err!=nil{t.Fatal(err)}
 text:="Report.\n\n"+"\x60\x60\x60taskdeck-progress\n"+string(raw)+"\n\x60\x60\x60"
 got:=AnalyzeTurnText(text)
 if got.Disposition!=TurnNeedsContinuation||got.NextAction!=action||!ValidTurnContinuation(got){t.Fatalf("lost exact metadata: %+v",got)}
 x:=Session{Owner:"local",Status:"completed",AutoContinueText:true,
  History:[]HistoryItem{{Type:"assistant",Content:text}},
  Continuation:&TurnContinuation{Disposition:TurnUnknown,Reason:"unknown_model_turn",ResponseDigest:turnHash(text),NoProgressTurns:2,RepeatedTurns:2}}
 effective:=EffectiveTurnContinuation(x)
 if effective.Disposition!=TurnNeedsContinuation||effective.NextAction!=action||effective.NoProgressTurns!=2||effective.RepeatedTurns!=2||!StandaloneAutoContinueCandidate(x){t.Fatalf("legacy recovery failed: %+v",effective)}
 if x.Continuation.Disposition!=TurnUnknown{t.Fatal("read-only classifier mutated stored record")}
 x.AutoContinueText=false
 if StandaloneAutoContinueCandidate(x){t.Fatal("legacy reclassification bypassed opt-out")}
 x.AutoContinueText=true
 x.History[0].Content+=" stale"
 if StandaloneAutoContinueCandidate(x){t.Fatal("stale digest authorized continuation")}
}
func TestTurnProgressOversizeActionKeepsDisposition(t *testing.T){
 action:=strings.Repeat("kiểm tra 🚲 ",600)
 raw,err:=json.Marshal(declaredTurnProgress{Status:TurnNeedsContinuation,NextAction:action});if err!=nil{t.Fatal(err)}
 got:=AnalyzeTurnText("\x60\x60\x60taskdeck-progress\n"+string(raw)+"\n\x60\x60\x60")
 if got.Disposition!=TurnNeedsContinuation||!ValidTurnContinuation(got)||!utf8.ValidString(got.NextAction)||!strings.Contains(got.NextAction,"truncated; consult the original"){t.Fatalf("oversize advisory discarded status: %+v",got)}
}

func TestUnknownPatchCorrectionRequiresExactAcknowledgedFailure(t *testing.T){
 text:="I reviewed the previous result."
 output:=`{"status":"FAIL","rc":2,"run_id":"native-run","diagnosis_kind":"patch_payload_failed","mutation_state":"UNKNOWN"}`
 x:=Session{Owner:"local",Status:"completed",AutoContinueText:true,
  ProviderRun:&ProviderRun{Kind:"feedback",Phase:"completed",CallID:"patch"},
  History:[]HistoryItem{{Type:"user",Content:"Fix the document"},{Type:"function_call",Name:"taskdeck_submit_patch",CallID:"patch",Arguments:"{}"},{Type:"function_call_output",CallID:"patch",Content:output},{Type:"assistant",Content:text}},
  ToolCalls:[]ToolCallRecord{{Name:"taskdeck_submit_patch",CallID:"patch",Status:"error",Result:output,RunID:"native-run",ArgumentsSHA256:turnHash("{}"),FeedbackSent:true,FeedbackStatus:"acknowledged"}}}
 RecordTurnDisposition(&x,text)
 if !UnknownPatchCorrectionRecheck(x)||!StandaloneAutoContinueCandidate(x){t.Fatal("valid failure must request correction")}
 for _,mutate:=range []func(*Session){
  func(y *Session){y.AutoContinueText=false},
  func(y *Session){y.ProviderRun.Kind="message"},
  func(y *Session){y.ProviderRun.Phase="unknown"},
  func(y *Session){y.ToolCalls[0].FeedbackStatus="unknown"},
  func(y *Session){y.ToolCalls[0].RunID="other"},
  func(y *Session){y.ToolCalls[0].Status="done"},
  func(y *Session){y.History[2].Content="different"},
  func(y *Session){y.History[1].Arguments="different"},
  func(y *Session){y.Continuation.Disposition=TurnBlocked},
 }{
  y:=x;r:=*x.ProviderRun;y.ProviderRun=&r;d:=*x.Continuation;y.Continuation=&d
  y.History=append([]HistoryItem(nil),x.History...);y.ToolCalls=append([]ToolCallRecord(nil),x.ToolCalls...)
  mutate(&y)
  if y.AutoContinueText&&UnknownPatchCorrectionRecheck(y){t.Fatal("unsafe or repeated exact correction admitted")}
  // A correctly bound delivered failure with a different terminal
  // wrapper status can still prompt independent work, not exact repair.
  if y.ToolCalls[0].Status=="done"{
   if !UnconfirmedTurnContinuation(y)||!StandaloneAutoContinueCandidate(y){t.Fatal("ordinary independent work incorrectly fenced")}
  }else if StandaloneAutoContinueCandidate(y){t.Fatal("inconsistent receipt or authorization admitted")}
 }
}
func TestPatchCorrectionClassification(t *testing.T){
 for _,tc:=range []struct{status,result string;want bool}{
  {"error",`{"status":"FAIL","rc":2,"run_id":"r","diagnosis_kind":"patch_payload_failed"}`,true},
  {"error",`{"status":"FAIL","rc":1,"run_id":"r","diagnosis_kind":"anchor_mismatch"}`,true},
  {"error",`{"status":"FAIL","rc":2,"run_id":"r","diagnosis_kind":"patch_payload_timeout"}`,false},
  {"error",`{"status":"PREFLIGHT_FAIL","rc":2,"run_id":"r","diagnosis_kind":"insufficient_disk_space"}`,false},
  {"done",`{"status":"PASS","rc":0,"run_id":"r"}`,false},
  {"rejected",`{"status":"REJECTED","reason_code":"INVALID_PATCH_ARGUMENTS","retryable_by_ai":true,"patch_queued":false,"patch_executed":false}`,true},
  {"rejected",`{"status":"REJECTED","reason_code":"USER_REJECTED","retryable_by_ai":true}`,false},
 }{
  call:=ToolCallRecord{Name:"taskdeck_submit_patch",Status:tc.status,RunID:"r",Result:tc.result}
  if PatchCorrectionRequired(call)!=tc.want{t.Fatalf("wrong correction classification: %s",tc.result)}
 }
}

func TestRetiredPatchBlockerRecheckIsOneFreshTurn(t *testing.T){
 digest:=strings.Repeat("a",64)
 output:=`{"status":"FAIL","rc":1,"run_id":"native-run","diagnosis_kind":"post_patch_command_failed"}`
 text:="Blocked by missing predecessor disposition."
 fixture:=func()Session{
  x:=Session{Owner:"local",Status:"completed",AutoContinueText:true,
   ProviderRun:&ProviderRun{Kind:"feedback",Phase:"completed",CallID:"patch"},
   History:[]HistoryItem{{Type:"user",Content:"Fix test"},{Type:"function_call",Name:"taskdeck_submit_patch",CallID:"patch",Arguments:"{}"},{Type:"function_call_output",CallID:"patch",Content:output},{Type:"assistant",Content:text}},
   ToolCalls:[]ToolCallRecord{{Name:"taskdeck_submit_patch",CallID:"patch",Status:"error",Result:output,RunID:"native-run",ArgumentsSHA256:turnHash("{}"),PackageSHA256:digest,FeedbackSent:true,FeedbackStatus:"acknowledged",
    FailedQueueRetirement:&FailedQueueRetirement{Status:"retired",RunID:"native-run",PackageSHA256:digest,Archive:"patchs/ignore/agent-failed-"+digest+".zip"}}}}
  RecordTurnDisposition(&x,text)
  return x
 }
 x:=fixture()
 if !RetiredPatchBlockerRecheck(x)||!StandaloneAutoContinueCandidate(x){t.Fatal("verified retired failure should get one fresh recovery turn")}
 // Legacy TaskPlan uses the same exact receipt predicate but independent
 // owner consent and no-progress policy. It cannot accept the milestone.
 plan,err:=NewTaskPlan("Repair failed test",[]TaskPlanStep{{ID:"repair",Title:"Repair",Acceptance:"Verified retest"}})
 if err!=nil{t.Fatal(err)}
 plan.AutoContinue=true
 p:=fixture();p.AutoContinueText=false;p.TaskPlan=plan
 if !TaskPlanAutoContinueCandidate(p)||TaskPlanAllDone(p.TaskPlan){t.Fatal("plan recovery missing or invented acceptance")}
 p.ProviderRun.Kind="message"
 if TaskPlanAutoContinueCandidate(p){t.Fatal("repeated blocker after recovery rearmed plan")}
 p=fixture();p.TaskPlan=plan
 p.History[len(p.History)-1].Content="Blocked by missing owner credentials."
 RecordTurnDisposition(&p,p.History[len(p.History)-1].Content)
 if TaskPlanAutoContinueCandidate(p)||StandaloneAutoContinueCandidate(p){t.Fatal("unrelated blocker triggered continuation")}
 if !p.TaskPlan.AutoContinue{t.Fatal("blocker revoked owner setting")}
 p=fixture();p.TaskPlan=plan;p.TaskPlan.NoProgressTurns=MaxContinuationNoWorkTurns
 if !TaskPlanAutoContinueCandidate(p){t.Fatal("diagnostic count stopped eligible plan recovery")}
 p.TaskPlan.NoProgressTurns=0;p.TaskPlan.AutoContinue=false
 if TaskPlanAutoContinueCandidate(p){t.Fatal("revoked plan consent bypassed")}

 // Follow-up COLLECT must not erase the exact acknowledged failure.
 y:=fixture()
 y.ProviderRun=&ProviderRun{Kind:"collection",Phase:"completed",CallID:"read"}
 report:="Blocked by missing predecessor disposition for run native-run."
 y.History=append(y.History,HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"read",Arguments:"{}"},HistoryItem{Type:"function_call_output",CallID:"read",Content:"verified collection"},HistoryItem{Type:"assistant",Content:report})
 RecordTurnDisposition(&y,report)
 if !RetiredPatchBlockerRecheck(y)||!StandaloneAutoContinueCandidate(y){t.Fatal("COLLECT hid exact retired predecessor")}
 y.History[len(y.History)-1].Content="Blocked by missing predecessor disposition for native-run9."
 RecordTurnDisposition(&y,y.History[len(y.History)-1].Content)
 if RetiredPatchBlockerRecheck(y){t.Fatal("run prefix was mistaken for exact reference")}

 y.History[len(y.History)-1].Content="Blocked by missing owner credentials."
 RecordTurnDisposition(&y,y.History[len(y.History)-1].Content)
 if StandaloneAutoContinueCandidate(y){t.Fatal("unrelated blocker must not trigger recovery")}

 for _,tc:=range []struct{name string;mutate func(*Session)}{
  {"revoked",func(y *Session){y.AutoContinueText=false}},
  {"new message",func(y *Session){y.ProviderRun.Kind="message"}},
  {"unknown egress",func(y *Session){y.ProviderRun.Phase="unknown"}},
  {"unacknowledged",func(y *Session){y.ToolCalls[0].FeedbackStatus="unknown"}},
  {"wrong archive",func(y *Session){y.ToolCalls[0].FailedQueueRetirement.Archive="other"}},
  {"wrong digest",func(y *Session){y.ToolCalls[0].FailedQueueRetirement.PackageSHA256=strings.Repeat("b",64)}},
  {"wrong run",func(y *Session){y.ToolCalls[0].FailedQueueRetirement.RunID="other"}},
  {"no retirement",func(y *Session){y.ToolCalls[0].FailedQueueRetirement=nil}},
  {"stale response",func(y *Session){y.History[3].Content+=" stale"}},
  {"different output",func(y *Session){y.History[2].Content="other"}},
  {"different proposal",func(y *Session){y.History[1].Arguments="other"}},
  {"pending user question",func(y *Session){y.Status="waiting_tool"}},
 }{
  t.Run(tc.name,func(t *testing.T){y:=fixture();tc.mutate(&y);if StandaloneAutoContinueCandidate(y){t.Fatal("unsafe recovery admitted")}})
 }
}


func TestRetiredBlockerTextAndRunReference(t *testing.T){
 for _,tc:=range []struct{text string;want bool}{
  {"Missing predecessor disposition",true},{"Chưa rõ trạng thái xử lý PATCH trước",true},{"Blocked by missing credentials",false},{"",false},
 }{if retiredBlockerText(tc.text)!=tc.want{t.Fatalf("lifecycle text mismatch: %q",tc.text)}}
 for _,tc:=range []struct{text string;want bool}{
  {"run native-run.",true},{"run native-run9",false},{"run xnative-run",false},{"run native-run.other",false},{"run `native-run`",true},
 }{if retiredBlockerRunReference(tc.text,"native-run")!=tc.want{t.Fatalf("run reference mismatch: %q",tc.text)}}
}

func TestTurnProgressManyEvidenceRefsPreservesDisposition(t *testing.T){
 refs:=[]string{"C34","C35","C37","C39","C40","C44","C45","C47","C48","C49","C54","7429b93cfdca42729b550b9eee3567e5"}
 for _,status:=range []string{TurnNeedsContinuation,TurnInProgress,TurnBlocked,TurnClaimedComplete,TurnWaitingTool,TurnUnknown}{
  raw,err:=json.Marshal(declaredTurnProgress{Status:status,NextAction:"Recover COLLECT to UCE reference linkage before a fresh edit.",CheckpointPath:"docs/hp64/checklist.md",EvidenceRefs:refs});if err!=nil{t.Fatal(err)}
  text:="Report.\n\x60\x60\x60taskdeck-progress\n"+string(raw)+"\n\x60\x60\x60"
  c:=AnalyzeTurnText(text)
  if c.Disposition!=status||c.Reason!="model_progress_metadata_unverified"||c.NextAction==""||len(c.EvidenceRefs)!=maxTurnEvidenceRefs||c.EvidenceRefs[7]!="C47"||!ValidTurnContinuation(c){t.Fatalf("lost valid progress: %+v",c)}
  x:=Session{Owner:"local",Status:"completed",AutoContinueText:true,History:[]HistoryItem{{Type:"assistant",Content:text}},Continuation:&TurnContinuation{Disposition:TurnUnknown,Reason:"unknown_model_turn",ResponseDigest:turnHash(text),NoProgressTurns:9}}
  effective:=EffectiveTurnContinuation(x)
  if effective.Disposition!=status||effective.NoProgressTurns!=9||x.History[0].Content!=text||x.Continuation.Disposition!=TurnUnknown{t.Fatalf("legacy recovery: %+v",effective)}
  want:=status==TurnNeedsContinuation||status==TurnInProgress
  if StandaloneAutoContinueCandidate(x)!=want{t.Fatalf("unexpected scheduling for %s",status)}
  x.AutoContinueText=false
  if StandaloneAutoContinueCandidate(x){t.Fatal("opt-out bypassed")}
  x.AutoContinueText=true;x.ProviderRun=&ProviderRun{Phase:"unknown"}
  if StandaloneAutoContinueCandidate(x){t.Fatal("unknown provider fence bypassed")}
 }
 refs[11]="invalid\nref"
 raw,_:=json.Marshal(declaredTurnProgress{Status:TurnNeedsContinuation,EvidenceRefs:refs})
 if _,ok:=parseDeclaredTurnProgress("\x60\x60\x60taskdeck-progress\n"+string(raw)+"\n\x60\x60\x60");ok{t.Fatal("invalid overflow reference accepted")}
}

func TestTurnProgressLegacyEvidenceNotesContinue(t *testing.T){
 text:="\x60\x60\x60taskdeck-progress\n"+`{"status":"NEEDS_CONTINUATION","next_action":"Kiểm tra chỉ đọc trạng thái job export hiện tại và readiness EP00.","evidence":["Handoff ghi nhận 7 case PASS; evidence sau handoff xác nhận thêm 10 case PASS, gồm up100 ở history 438 và các case tận lực thường/clone đến history 447.","ShieldHero: NOT RUN."]}`+"\n\x60\x60\x60"
 got:=AnalyzeTurnText(text)
 if got.Disposition!=TurnNeedsContinuation||got.Reason!="model_progress_metadata_unverified"||got.NextAction==""||len(got.EvidenceRefs)!=0||!ValidTurnContinuation(got){t.Fatalf("legacy evidence lost disposition or granted evidence: %+v",got)}
 x:=Session{Owner:"local",Status:"completed",AutoContinueText:true,ProviderRun:&ProviderRun{Kind:"message",Phase:"completed"},History:[]HistoryItem{{Type:"assistant",Content:text}},Continuation:&TurnContinuation{Disposition:TurnUnknown,Reason:"unknown_model_turn",ResponseDigest:turnHash(text),RepeatedTurns:3}}
 if !StandaloneAutoContinueCandidate(x)||EffectiveTurnContinuation(x).RepeatedTurns!=3{t.Fatal("exact stored UNKNOWN should recover")}
 x.ProviderRun.Phase="unknown"
 if StandaloneAutoContinueCandidate(x){t.Fatal("ambiguous provider outcome must remain fenced")}
 x.ProviderRun.Phase="completed"
 x.AutoContinueText=false
 if StandaloneAutoContinueCandidate(x){t.Fatal("owner opt-out must remain fenced")}
 for _,raw:=range []string{`{"status":"NEEDS_CONTINUATION","evidence":[{"verified":true}]}`,`{"status":"NEEDS_CONTINUATION","evidence":[""]}`,`{"status":"NEEDS_CONTINUATION","evidence":["note"],"secret_authority":true}`}{
  if _,ok:=parseDeclaredTurnProgress("\x60\x60\x60taskdeck-progress\n"+raw+"\n\x60\x60\x60");ok{t.Fatalf("accepted invalid metadata: %s",raw)}
 }
}

func TestTurnDispositionScopedCommandGuardDoesNotStopSourceWork(t *testing.T){
 // Reproduce the owner-reported shape: read-only host adapter complete,
 // runtime mutation remains intentionally disabled, source work remains.
 report:="Đã nối adapter Docker chỉ đọc. Chưa mở runner áp dụng thay đổi.\n"+
  "status và plan mặc định vẫn offline. up, down, reload, restart, stop, rollback và logs vẫn bị chặn, trả mã 3.\n"+
  "Test vẫn NOTRUN: không gọi Docker daemon, không build.\n"+
  "Bước tiếp theo ở mức source là chuẩn hóa các trường runtime cần đối chiếu và lưu cấu hình rollback đầy đủ theo revision. Chưa mở apply khi thiếu kiểm tra."
 fixture:=func(text string)Session{
  x:=Session{Owner:"local",Status:"completed",AutoContinueText:true,
   ProviderRun:&ProviderRun{Kind:"collection",Phase:"completed"},
   History:[]HistoryItem{{Type:"assistant",Content:text}}}
  RecordTurnDisposition(&x,text)
  return x
 }
 x:=fixture(report)
 if x.Continuation.Disposition!=TurnNeedsContinuation||!strings.Contains(x.Continuation.NextAction,"chuẩn hóa")||!StandaloneAutoContinueCandidate(x){
  t.Fatalf("independent source action lost: %+v",x.Continuation)
 }
 // Previously persisted false positive must recover without a new user
 // message, changing canonical text, or resetting scheduling counters.
 x.Continuation.Disposition=TurnBlocked
 x.Continuation.Reason="model_blocker_unverified"
 x.Continuation.NoProgressTurns=2
 x.Continuation.RepeatedTurns=1
 effective:=EffectiveTurnContinuation(x)
 if effective.Disposition!=TurnNeedsContinuation||effective.NoProgressTurns!=2||effective.RepeatedTurns!=1||
  x.Continuation.Disposition!=TurnBlocked||x.History[0].Content!=report||!StandaloneAutoContinueCandidate(x){
  t.Fatalf("stored blocker recovery failed: %+v",effective)
 }
 for _,tc:=range []struct{name string;mutate func(*Session)}{
  {"opt out",func(y *Session){y.AutoContinueText=false}},
  {"unknown egress",func(y *Session){y.ProviderRun.Phase="unknown"}},
  {"cancelled",func(y *Session){y.Status="cancelled"}},
  {"stale digest",func(y *Session){y.History[0].Content+=" changed"}},
 }{
  t.Run(tc.name,func(t *testing.T){
   y:=x;r:=*x.ProviderRun;y.ProviderRun=&r
   y.History=append([]HistoryItem(nil),x.History...)
   tc.mutate(&y)
   if StandaloneAutoContinueCandidate(y){t.Fatal("unsafe continuation admitted")}
  })
 }
 for _,text:=range []string{
  report+"\nToàn bộ công việc bị chặn vì thiếu quyền.",
  report+"\nKhông thể tiếp tục do thiếu phê duyệt.",
  report+"\nĐang chờ phê duyệt từ người dùng.",
  "Bị chặn do thiếu thông tin.\nBước tiếp theo ở mức source là sửa file.",
  report+"\n"+ "\x60\x60\x60taskdeck-progress\n"+`{"status":"BLOCKED","next_action":"Wait for approval"}`+"\n\x60\x60\x60",
 }{
  y:=fixture(text)
  if y.Continuation.Disposition!=TurnBlocked||StandaloneAutoContinueCandidate(y){
   t.Fatalf("genuine/explicit blocker admitted: %q %+v",text,y.Continuation)
  }
 }
}

func TestTurnDispositionReportedTestsAndAmbiguousBlockers(t *testing.T){
 report:="Đã thêm bộ điều phối P03 cho STOP và RESTART trên từng ID Logic đã có trong snapshot.\n\n"+
  "PASS: 7/7 ca mock. Native COLLECT ghi nhận exit code 0. Các ca kiểm xác nhận lệnh bị chặn khi thiếu phê duyệt, lệch D03 hoặc drain thuộc phiên cũ; RESTART chỉ được ghi nhận thành công khi hồ sơ readiness khớp với phiên quan sát cuối cùng. Đã cập nhật tài liệu tiến độ và đọc lại.\n\n"+
  "P03 vận hành vẫn chưa hoàn tất. Chưa có backend Docker thật nối với bộ điều phối; CLI thao tác thật vẫn trả mã 3. Không gọi daemon, chạy JVM, build hay deploy trong lượt này. Bước tiếp theo là xây dựng backend xác minh độc lập nguồn bằng chứng D03, JVM legacy, drain và readiness, đồng thời kiểm lại đúng socket và phiên container ngay trước khi gửi lệnh."
 fixture:=func(report string)Session{
  x:=Session{Owner:"local",Status:"completed",AutoContinueText:true,
   ProviderRun:&ProviderRun{Kind:"collection",Phase:"completed"},
   History:[]HistoryItem{{Type:"user",Content:"Finish the original task."},{Type:"assistant",Content:report}}}
  RecordTurnDisposition(&x,report)
  return x
 }
 for _,tc:=range []struct{name,text,status string}{
  {"actual Vietnamese test report",report,TurnNeedsContinuation},
  {"English observation","Regression tests confirm requests are blocked by the permission guard. Remaining work: add the backend. Next step: inspect the adapter.",TurnNeedsContinuation},
  {"conditional capability","Commands remain blocked when approval is absent. Next step: implement the independent source adapter.",TurnNeedsContinuation},
  {"genuine blocker",report+"\nI cannot proceed without your approval.",TurnBlocked},
  {"owner wait",report+"\nCần người dùng phê duyệt.",TurnBlocked},
  {"explicit blocker",report+"\n\x60\x60\x60taskdeck-progress\n{\"status\":\"BLOCKED\",\"next_action\":\"Wait for owner permission\"}\n\x60\x60\x60",TurnBlocked},
  {"unclassified report","One path is blocked; the next step is to review the original goal.",TurnUnknown},
  {"reported limit only","Các lệnh up, down vẫn bị chặn, trả mã 3.",TurnUnknown},
 }{
  t.Run(tc.name,func(t *testing.T){
   x:=fixture(tc.text)
   if x.Continuation.Disposition!=tc.status{t.Fatalf("want %s got %+v",tc.status,x.Continuation)}
   want:=tc.status!=TurnBlocked
   if StandaloneAutoContinueCandidate(x)!=want{t.Fatalf("wrong eligibility %+v",x.Continuation)}
   if tc.status==TurnUnknown&&!AmbiguousBlockerRecheck(x){t.Fatal("missing bounded clarification")}
  })
 }
 x:=fixture(report)
 x.Continuation.Disposition=TurnBlocked;x.Continuation.Reason="model_blocker_unverified"
 x.Continuation.NoProgressTurns=2;x.Continuation.RepeatedTurns=1
 got:=EffectiveTurnContinuation(x)
 if got.Disposition!=TurnNeedsContinuation||got.NoProgressTurns!=2||got.RepeatedTurns!=1||!StandaloneAutoContinueCandidate(x)||x.Continuation.Disposition!=TurnBlocked{t.Fatalf("stored incident not recovered: %+v",got)}
 ambiguous:="One path is blocked; next step: review the source."
 y:=fixture(ambiguous)
 y.Continuation.Disposition=TurnBlocked;y.Continuation.Reason="model_blocker_unverified"
 if !AmbiguousBlockerRecheck(y)||!StandaloneAutoContinueCandidate(y){t.Fatal("old ambiguous blocker not recovered")}
 plan,err:=NewTaskPlan("Finish original task",[]TaskPlanStep{{ID:"backend",Title:"Backend",Acceptance:"Verified source"}})
 if err!=nil{t.Fatal(err)}
 plan.AutoContinue=true
 p:=y;p.TaskPlan=plan;p.AutoContinueText=false
 if !TaskPlanAutoContinueCandidate(p){t.Fatal("plan did not admit bounded clarification")}
 for _,mutate:=range []func(*Session){
  func(z *Session){z.AutoContinueText=false},
  func(z *Session){z.Status="cancelled"},
  func(z *Session){z.ProviderRun.Phase="unknown"},
  func(z *Session){z.ProviderRun.Phase="blocked"},
  func(z *Session){z.History[len(z.History)-1].Content+=" stale"},
  func(z *Session){z.ToolCalls=[]ToolCallRecord{{CallID:"pending-feedback",Status:"done",FeedbackStatus:"unknown"}}},
 }{
  z:=y;r:=*y.ProviderRun;z.ProviderRun=&r;d:=*y.Continuation;z.Continuation=&d;z.History=append([]HistoryItem(nil),y.History...)
  mutate(&z)
  if StandaloneAutoContinueCandidate(z){t.Fatal("unsafe clarification admitted")}
 }
 y.History=append(y.History,HistoryItem{Type:"user",Content:AmbiguousTurnStatusCheckMessage},HistoryItem{Type:"assistant",Content:ambiguous})
 RecordTurnDisposition(&y,ambiguous)
 if AmbiguousBlockerRecheck(y){t.Fatal("clarification rearmed without another task turn")}
 y.ProviderRun=&ProviderRun{Kind:"message",Phase:"completed"}
 if !StandaloneAutoContinueCandidate(y){t.Fatal("UNKNOWN clarification failed to resume normal turn")}
 p.History=y.History;p.Continuation=y.Continuation;p.ProviderRun=y.ProviderRun
 if !TaskPlanAutoContinueCandidate(p){t.Fatal("plan stopped after UNKNOWN clarification")}
 answer:="\x60\x60\x60taskdeck-progress\n{\"status\":\"NEEDS_CONTINUATION\",\"next_action\":\"Inspect the adapter\"}\n\x60\x60\x60"
 y.History=append(y.History,HistoryItem{Type:"assistant",Content:answer});RecordTurnDisposition(&y,answer)
 if !StandaloneAutoContinueCandidate(y){t.Fatal("concrete next action lost after clarification")}
}
 
func TestAcknowledgedSuccessAmbiguousRecheckAtNoProgressLimit(t *testing.T){
 report:="Đã rà soát tiếp phần labels/revision và mount common:\n\n"+
 "    Inventory vận hành yêu cầu các nhãn manager, project, ID, schema và revision. Model review chưa có contract revision phù hợp; bản tính thử đã được loại bỏ vì chưa xử lý rõ nguy cơ đưa path hoặc cấu hình nhạy cảm vào dữ liệu hash. Không gắn nhãn manager thật cho model giả.\n"+
 "    Mount common/static/JKS vẫn cần thiết kế: validator hiện từ chối source chồng lấn trong cùng ID, nên cần xác minh cách chia sẻ RO mà không chồng lấn vùng RW và kiểm tra symlink/quyền trên host.\n\n"+
 "Đã ghi phần còn thiếu trong docker/logic/IMPLEMENTATION_PROGRESS.md. Các fixture restart/grace/GID mới vẫn NOT_RUN; không chạy Docker, JVM, build hay deploy. CLI thao tác thật vẫn bị chặn với mã 3.\n\n"+
 "Bước tiếp theo là hoàn thiện contract revision dùng dữ liệu non-secret và fixture, đồng thời tiếp tục thiết kế mount common độc lập."
 result:=`{"status":"PASS","run_id":"native-run","rc":0}`
 x:=Session{Owner:"local",Status:"completed",AutoContinueText:true,
  ProviderRun:&ProviderRun{Kind:"feedback",Phase:"completed",CallID:"edit"},
  History:[]HistoryItem{{Type:"user",Content:"Finish the original task"},{Type:"function_call",Name:"taskdeck_edit",CallID:"edit",Arguments:`{"e":"fixture"}`},{Type:"function_call_output",CallID:"edit",Content:result},{Type:"assistant",Content:report}},
  ToolCalls:[]ToolCallRecord{{Name:"taskdeck_submit_patch",CallID:"edit",Status:"done",FeedbackSent:true,FeedbackStatus:"acknowledged",RunID:"native-run",PatchSessionID:"native-session",PackageSHA256:strings.Repeat("a",64),Result:result}}}
 RecordTurnDisposition(&x,report)
 x.Continuation.NoProgressTurns=MaxContinuationNoWorkTurns
 if x.Continuation.Disposition!=TurnUnknown||x.Continuation.NextAction==""||x.Continuation.Reason!="ambiguous_blocker_report"{t.Fatalf("incident classification changed: %+v",x.Continuation)}
 if !AcknowledgedSuccessAmbiguousRecheck(x)||!AmbiguousBlockerRecheck(x)||!StandaloneAutoContinueCandidate(x){t.Fatal("latest acknowledged success stranded at historical no-work limit")}
 if x.Continuation.NoProgressTurns!=MaxContinuationNoWorkTurns{t.Fatal("status check reset trusted counters")}
 // Production UCE may persist compact s/m feedback instead of verbose JSON.
 compact:=x;compact.ToolCalls=append([]ToolCallRecord(nil),x.ToolCalls...)
 compact.History=append([]HistoryItem(nil),x.History...)
 compact.ToolCalls[0].Result=`{"s":"PASS","m":"UNKNOWN","c":"bound post-state"}`
 compact.History[2].Content=compact.ToolCalls[0].Result
 if !StandaloneAutoContinueCandidate(compact){t.Fatal("compact UCE receipt stranded")}
 for _,bad:=range []string{`{"s":"FAIL"}`,`{"s":"PASS","x":false}`,`{"s":"PASS","status":"FAIL"}`,`{"s":"PASS","j":"FAIL"}`,`{"s":"PASS","f":"failed operation"}`}{
  compact.ToolCalls[0].Result=bad;compact.History[2].Content=bad
  if AcknowledgedSuccessAmbiguousRecheck(compact){t.Fatalf("failed compact receipt counted as verified success: %s",bad)}
 }
 for _,tc:=range []struct{name string;mutate func(*Session)}{
  {"missing success",func(y *Session){y.ToolCalls[0].Result=`{"status":"FAIL"}`}},
  {"mismatched receipt",func(y *Session){y.History[2].Content+=" changed"}},
  {"unknown feedback",func(y *Session){y.ToolCalls[0].FeedbackStatus="unknown"}},
  {"unknown provider",func(y *Session){y.ProviderRun.Phase="unknown"}},
  {"duplicate source",func(y *Session){y.History=append([]HistoryItem{y.History[1]},y.History...)}},
  {"run ownership",func(y *Session){y.ToolCalls[0].AgentRunID="other-run"}},
  {"stale response",func(y *Session){y.History[3].Content+=" changed"}},
  {"missing next action",func(y *Session){y.Continuation.NextAction=""}},
  {"opt out",func(y *Session){y.AutoContinueText=false}},
  {"cancel",func(y *Session){y.Status="cancelled"}},
 }{
  t.Run(tc.name,func(t *testing.T){
   y:=x;run:=*x.ProviderRun;y.ProviderRun=&run;cont:=*x.Continuation;y.Continuation=&cont
   y.History=append([]HistoryItem(nil),x.History...);y.ToolCalls=append([]ToolCallRecord(nil),x.ToolCalls...)
   tc.mutate(&y)
   if tc.name=="opt out"||tc.name=="cancel"||tc.name=="unknown provider"||tc.name=="unknown feedback"||tc.name=="stale response"{if StandaloneAutoContinueCandidate(y){t.Fatal("unsafe status check admitted")}}else if AcknowledgedSuccessAmbiguousRecheck(y){t.Fatal("invalid exact native success proof admitted")}
  })
 }
 y:=x;y.History=append(append([]HistoryItem(nil),x.History...),HistoryItem{Type:"user",Content:AmbiguousTurnStatusCheckMessage},HistoryItem{Type:"assistant",Content:report})
 y.ProviderRun=&ProviderRun{Kind:"message",Phase:"completed"}
 RecordTurnDisposition(&y,report)
 if AmbiguousBlockerRecheck(y)||!StandaloneAutoContinueCandidate(y){t.Fatal("UNKNOWN status answer must resume ordinary work, not repeat check")}
 // A structured feasible next action resumes without lowering the counter.
 answer:="\x60\x60\x60taskdeck-progress\n{\"status\":\"NEEDS_CONTINUATION\",\"next_action\":\"Inspect revision contract\"}\n\x60\x60\x60"
 y.History=append(y.History,HistoryItem{Type:"assistant",Content:answer});RecordTurnDisposition(&y,answer)
 if !StandaloneAutoContinueCandidate(y)||y.Continuation.NoProgressTurns!=MaxContinuationNoWorkTurns{t.Fatal("explicit unfinished action did not resume")}
}


// Regression: Composer returned a successful checkpoint but omitted the
// progress fence and used a standalone Markdown NEXT label.
func TestTurnDispositionTerminalNextCheckpoint(t *testing.T){
 report:="## Verified checkpoint (COLLECT C201)\n\n"+
  "| Field | Value |\n|---|---|\n"+
  "| CURRENT_CARD / NEXT_CARD | **AUD-11** |\n"+
  "| AUDIT_DONE | **10/27** |\n"+
  "| LOCAL_COMMIT_PENDING | **YES** |\n\n"+
  "## AUD-10 evidence\nHandbook: AUD-10 = INVENTORIED. Native UCE: s=PASS.\n\n"+
  "**NEXT:** AUD-11 — COLLECT "+ "\x60schedule_model.go\x60, \x60schedule_runtime.go\x60 (per card). Owner still needs **git commit** for handbook deltas."
 x:=Session{Owner:"local",Status:"completed",AutoContinueText:true,
  ProviderRun:&ProviderRun{Kind:"feedback",Phase:"completed"},
  History:[]HistoryItem{{Type:"user",Content:"Finish the audit."},{Type:"assistant",Content:report}}}
 RecordTurnDisposition(&x,report)
 if x.Continuation.Disposition!=TurnNeedsContinuation||
  x.Continuation.Reason!="next_action_in_report"||
  !strings.HasPrefix(x.Continuation.NextAction,"AUD-11 — COLLECT")||
  !StandaloneAutoContinueCandidate(x){
  t.Fatalf("unfinished checkpoint stranded: %+v",x.Continuation)
 }
 // A previously persisted UNKNOWN turn must recover without resending its
 // acknowledged tool receipt or resetting independent scheduler counters.
 x.Continuation=&TurnContinuation{Disposition:TurnUnknown,Reason:"unknown_model_turn",
  ResponseDigest:turnHash(report),NoProgressTurns:2,RepeatedTurns:2}
 got:=EffectiveTurnContinuation(x)
 if got.Disposition!=TurnNeedsContinuation||got.NoProgressTurns!=2||got.RepeatedTurns!=2||
  !StandaloneAutoContinueCandidate(x)||x.Continuation.Disposition!=TurnUnknown{
  t.Fatalf("legacy checkpoint not recovered: %+v",got)
 }
 for _,mutate:=range []func(*Session){
  func(z *Session){z.AutoContinueText=false},
  func(z *Session){z.Status="cancelled"},
  func(z *Session){z.ProviderRun.Phase="unknown"},
  func(z *Session){z.History[len(z.History)-1].Content+=" changed"},
  func(z *Session){z.ToolCalls=[]ToolCallRecord{{CallID:"unacknowledged",Status:"done",FeedbackStatus:"unknown"}}},
 }{
  z:=x;r:=*x.ProviderRun;z.ProviderRun=&r;z.History=append([]HistoryItem(nil),x.History...)
  mutate(&z)
  if StandaloneAutoContinueCandidate(z){t.Fatal("checkpoint recovery bypassed a safety fence")}
 }
}

func TestTerminalNextReportActionBoundaries(t *testing.T){
 for _,report:=range []string{
  "Checkpoint saved.\nNEXT: COLLECT schedule_model.go",
  "Checkpoint saved.\n**NEXT**: AUD-11: inspect schedule_runtime.go",
  "Checkpoint saved.\n- **NEXT:** AUD-11 — COLLECT schedule_runtime.go",
  "Checkpoint saved.\n__NEXT:__ đọc schedule_runtime.go",
 }{
  c:=AnalyzeTurnText(report)
  if c.Disposition!=TurnNeedsContinuation||c.NextAction==""{t.Fatalf("lost next action: %q %+v",report,c)}
 }
 for _,report:=range []string{
  "NEXT: none",
  "NEXT: AUD-11 — wait for approval",
  "NEXT:",
  "Here is a sample: NEXT: COLLECT source.go",
  "Example:\n> NEXT: COLLECT source.go",
  "Example:\n\x60\x60\x60\nNEXT: COLLECT source.go\n\x60\x60\x60",
  "Example:\n\x60\x60\x60\nNEXT: COLLECT source.go",
  "Task complete. All work done.\nNEXT: COLLECT optional.go",
  "I cannot proceed without your approval.\nNEXT: COLLECT source.go",
 }{
  c:=AnalyzeTurnText(report)
  if c.Disposition==TurnNeedsContinuation||c.Disposition==TurnInProgress{
   t.Fatalf("non-action or terminal report unexpectedly resumed: %q %+v",report,c)
  }
 }
}


func TestNativeObservationAmbiguousRecheckWithoutNextAction(t *testing.T){
 report:="Đã cập nhật checkpoint. Blocker cụ thể: sửa writer vẫn bị native Patch chặn do predecessor chưa được reconcile; Publish CLI và các lệnh mutation live vẫn bị chặn."
 fixture:=func()Session{
  x:=Session{Owner:"local",Status:"completed",AutoContinueText:true,
   ProviderRun:&ProviderRun{Kind:"collection",Phase:"completed",CallID:"read"},
   History:[]HistoryItem{{Type:"user",Content:"Finish the original source work"},
    {Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"read",Arguments:"{}"},
    {Type:"function_call_output",CallID:"read",Content: "{\"s\":\"INCOMPLETE\"}"},
    {Type:"assistant",Content:report}},
   Events:[]SessionEvent{{Seq:10,Kind:"native_collect_observed",CallID:"read"},{Seq:11,Kind:"collect_observed",CallID:"read"}}}
  RecordTurnDisposition(&x,report)
  x.Continuation.NoProgressTurns=MaxContinuationNoWorkTurns
  return x
 }
 x:=fixture()
 if x.Continuation.Disposition!=TurnUnknown||x.Continuation.Reason!="ambiguous_blocker_report"||x.Continuation.NextAction!=""{
  t.Fatalf("incident shape changed: %+v",x.Continuation)
 }
 if !NativeObservationAmbiguousRecheck(x)||!AmbiguousBlockerRecheck(x)||!StandaloneAutoContinueCandidate(x){t.Fatal("completed native observation stranded at no-work limit")}
 if x.Continuation.NoProgressTurns!=MaxContinuationNoWorkTurns{t.Fatal("status check reset progress")}
 for _,tc:=range []struct{name string;mutate func(*Session)}{
  {"no native event",func(y *Session){y.Events=y.Events[1:]}},
  {"wrong call",func(y *Session){y.Events[0].CallID="other"}},
  {"duplicate event",func(y *Session){y.Events=append(y.Events,y.Events[0])}},
  {"wrong order",func(y *Session){y.Events[0].Seq=12}},
  {"duplicate source",func(y *Session){y.History=append([]HistoryItem{y.History[1]},y.History...)}},
  {"stale response",func(y *Session){y.History[3].Content+=" changed"}},
  {"unknown egress",func(y *Session){y.ProviderRun.Phase="unknown"}},
  {"foreign owner",func(y *Session){y.Owner="other"}},
  {"opt out",func(y *Session){y.AutoContinueText=false}},
  {"pending native work",func(y *Session){y.ToolCalls=[]ToolCallRecord{{CallID:"pending",Name:"taskdeck_submit_patch",Status:"running"}}}},
  {"already checked",func(y *Session){y.History[0].Content=AmbiguousTurnStatusCheckMessage}},
 }{t.Run(tc.name,func(t *testing.T){y:=fixture();tc.mutate(&y);switch tc.name{case "opt out","pending native work":if StandaloneAutoContinueCandidate(y){t.Fatal("unsafe recovery admitted")};default:if NativeObservationAmbiguousRecheck(y){t.Fatal("invalid native observation proof admitted")}}})}
 y:=fixture()
 y.History=append(y.History,HistoryItem{Type:"user",Content:AmbiguousTurnStatusCheckMessage},HistoryItem{Type:"assistant",Content:report})
 y.ProviderRun=&ProviderRun{Kind:"message",Phase:"completed"}
 RecordTurnDisposition(&y,report)
 if AmbiguousBlockerRecheck(y)||!StandaloneAutoContinueCandidate(y){t.Fatal("UNKNOWN status answer stranded or rearmed check")}
}

func TestCompactRetiredUCEFeedbackAdvisory(t *testing.T){
 digest:=strings.Repeat("a",64)
 result:="{"+"\"s\":\"FAIL\",\"N\":\"FAIL\",\"m\":\"UNKNOWN\"}"
 report:="Blocked by missing predecessor disposition."
 x:=Session{Owner:"local",Status:"completed",AutoContinueText:true,
  ProviderRun:&ProviderRun{Kind:"feedback",Phase:"completed",CallID:"patch"},
  History:[]HistoryItem{{Type:"user",Content:"Repair"},{Type:"function_call",Name:"taskdeck_edit",CallID:"patch",Arguments:"{\"e\":\"r F1:1\\n+new\"}"},{Type:"function_call_output",CallID:"patch",Content:result},{Type:"assistant",Content:report}},
  ToolCalls:[]ToolCallRecord{{Name:"taskdeck_submit_patch",CallID:"patch",Status:"error",Result:result,RunID:"native-run",ArgumentsSHA256:strings.Repeat("b",64),PackageSHA256:digest,FeedbackSent:true,FeedbackStatus:"acknowledged",
   FailedQueueRetirement:&FailedQueueRetirement{Status:"retired",RunID:"native-run",PackageSHA256:digest,Archive:"patchs/ignore/agent-failed-"+digest+".zip"}}}}
 _,normalized,err:=NormalizeUCEApprovalArguments(x.History[1].Arguments)
 if err!=nil{t.Fatal(err)}
 x.ToolCalls[0].ArgumentsSHA256=ProviderPayloadDigest(normalized)
 RecordTurnDisposition(&x,report)
 if !RetiredPatchBlockerRecheck(x)||!StandaloneAutoContinueCandidate(x){t.Fatal("compact retired UCE feedback stranded")}
 original:=x.History[1].Arguments
 x.History[1].Arguments="{\"e\":\"r F1:1\\n+other\"}"
 if RetiredPatchBlockerRecheck(x){t.Fatal("different normalized UCE accepted")}
 x.History[1].Arguments=original
 for _,bad:=range []string{"{\"s\":\"FAIL\",\"N\":\"PASS\"}","{\"s\":\"PASS\"}","{\"s\":\"FAIL\",\"run_id\":\"other\"}","{\"status\":\"FAIL\"}"}{
  x.ToolCalls[0].Result=bad;x.History[2].Content=bad
  if RetiredPatchBlockerRecheck(x){t.Fatalf("invalid failure admitted: %s",bad)}
 }
}


func TestStandaloneStatusCheckResponseContract(t *testing.T){
 block:=func(raw string)string{return "\x60\x60\x60taskdeck-progress\n"+raw+"\n\x60\x60\x60"}
 for _,raw:=range []string{
  "{\"status\":\"NEEDS_CONTINUATION\",\"next_action\":\"Inspect source\"}",
  "{\"status\":\"BLOCKED\",\"next_action\":\"Exact native evidence unavailable\"}",
  "{\"status\":\"CLAIMED_COMPLETE\",\"next_action\":\"\"}",
 }{if !ValidStandaloneStatusCheckResponse(block(raw)){t.Fatalf("valid status denied: %s",raw)}}
 for _,raw:=range []string{
  "{\"status\":\"NEEDS_CONTINUATION\",\"next_action\":\"\"}",
  "{\"status\":\"WAITING_TOOL\",\"next_action\":\"Run\"}",
  "{\"status\":\"NEEDS_CONTINUATION\",\"next_action\":\"Inspect\",\"evidence\":[]}",
  "{\"status\":\"BLOCKED\",\"status\":\"NEEDS_CONTINUATION\",\"next_action\":\"Inspect\"}",
  "{\"status\":\"BLOCKED\",\"next_action\":null}",
 }{if ValidStandaloneStatusCheckResponse(block(raw)){t.Fatalf("invalid status accepted: %s",raw)}}
 if ValidStandaloneStatusCheckResponse("Example:\n"+block("{\"status\":\"BLOCKED\",\"next_action\":\"Wait\"}")){t.Fatal("surrounding prose accepted")}
}

func TestVerifiedNativeSourceChangeAmbiguousRecovery(t *testing.T){
 report:="Writer vẫn bị chặn do predecessor chưa được reconcile."
 result:="{\"s\":\"PASS\",\"m\":\"COMPLETE\"}"
 x:=Session{Owner:"local",Status:"completed",AutoContinueText:true,
  ProviderRun:&ProviderRun{Kind:"feedback",Phase:"completed",CallID:"edit"},
  History:[]HistoryItem{{Type:"user",Content:"Finish the task"},{Type:"function_call",Name:"taskdeck_edit",CallID:"edit",Arguments:"{\"e\":\"r F1:1\\n+new\"}"},{Type:"function_call_output",CallID:"edit",Content:result},{Type:"assistant",Content:report}},
  ToolCalls:[]ToolCallRecord{{Name:"taskdeck_submit_patch",CallID:"edit",Status:"done",FeedbackSent:true,FeedbackStatus:"acknowledged",RunID:"native-run",PatchSessionID:"native-session",PackageSHA256:strings.Repeat("a",64),Result:result}}}
 RecordTurnDisposition(&x,report)
 x.Continuation.NoProgressTurns=MaxContinuationNoWorkTurns
 if AcknowledgedSuccessAmbiguousRecheck(x){t.Fatal("wrapper PASS alone admitted missing next action")}
 x.AppendEvent("native_source_change_verified","done","edit",NativeSourceChangeBinding(x.ToolCalls[0]))
 if !AcknowledgedSuccessAmbiguousRecheck(x)||!StandaloneAutoContinueCandidate(x){t.Fatalf("verified native change did not enable one clarification: %+v",x.Continuation)}
 if x.Continuation.NoProgressTurns!=MaxContinuationNoWorkTurns{t.Fatal("source change fabricated objective acceptance")}
 x.ToolCalls[0].RunID="different"
 if AcknowledgedSuccessAmbiguousRecheck(x){t.Fatal("different native run reused source proof")}
}

// Regression: a real native COLLECT was delivered, then the advisory
// status turn omitted tools and the model incorrectly declared BLOCKED.
func TestStatusCheckCollectionRecoveryOneShot(t *testing.T){
 report:="\x60\x60\x60taskdeck-progress\n{\"status\":\"BLOCKED\",\"next_action\":\"Cần khôi phục COLLECT; taskdeck_collect_workspace không khả dụng\"}\n\x60\x60\x60"
 fixture:=func()Session{
  x:=Session{Owner:"local",Status:"completed",AutoContinueText:true,
   ProviderRun:&ProviderRun{Kind:"message",Phase:"completed"},
   History:[]HistoryItem{{Type:"user",Content:"Check Ladder source"},
    {Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"read",Arguments:"{}"},
    {Type:"function_call_output",CallID:"read",Content:"{\"s\":\"PASS\"}"},
    {Type:"assistant",Content:"More work remains"},
    {Type:"user",Content:UnknownCollectionStatusCheckMessage},
    {Type:"assistant",Content:report}},
   Events:[]SessionEvent{{Seq:1,Kind:"native_collect_observed",CallID:"read"},{Seq:2,Kind:"collect_observed",CallID:"read"},{Seq:3,Kind:"status_check_completed"}}}
  RecordTurnDisposition(&x,report)
  x.Continuation.NoProgressTurns=5
  return x
 }
 x:=fixture()
 if !StatusCheckCollectionRecovery(x)||!StandaloneAutoContinueCandidate(x){t.Fatal("tool-free status falsely stranded native COLLECT")}
 if x.Continuation.NoProgressTurns!=5{t.Fatal("progress counter reset")}
 for _,tc:=range []struct{name string;mutate func(*Session)}{
  {"opt out",func(y *Session){y.AutoContinueText=false}},
  {"collection disabled",func(y *Session){off:=false;y.AutoCollection=&off}},
  {"not status check",func(y *Session){y.History[4].Content="ordinary message"}},
  {"missing native evidence",func(y *Session){y.Events=y.Events[1:]}},
  {"latest binding failure after success",func(y *Session){
   items:=[]HistoryItem{{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"failed"},{Type:"function_call_output",CallID:"failed",Content:`{"error":{"code":"NATIVE_COLLECTION_FAILED","message":"invalid UCP tool binding","retry_allowed":false}}`}}
   y.History=append(append(append([]HistoryItem{},y.History[:3]...),items...),y.History[3:]...)
  }},
  {"compact nonretryable receipt",func(y *Session){y.History[2].Content=`{"s":"REJECTED","r":"COLLECTION_BINDING_FAILED","a":false}`}},

  {"unresolved egress",func(y *Session){y.ProviderRun.Phase="unknown"}},
  {"other blocker",func(y *Session){y.History[5].Content="\x60\x60\x60taskdeck-progress\n{\"status\":\"BLOCKED\",\"next_action\":\"Need owner approval\"}\n\x60\x60\x60";RecordTurnDisposition(y,y.History[5].Content)}},
  {"new normal turn",func(y *Session){y.History=append(y.History,HistoryItem{Type:"user",Content:"Fresh continuation"},HistoryItem{Type:"assistant",Content:report});RecordTurnDisposition(y,report)}},
  {"foreign owner",func(y *Session){y.Owner="other"}},
 }{t.Run(tc.name,func(t *testing.T){y:=fixture();tc.mutate(&y);if StatusCheckCollectionRecovery(y)||StandaloneAutoContinueCandidate(y){t.Fatal("unsafe recovery admitted")}})}
}

func TestNativeObservationUnknownRecheckAtNoProgressLimit(t *testing.T){
 // Incident M3: UNKNOWN without next_action; completed native COLLECT,
 // repeated advisory signature=1 and historical no-progress counter=5.
 report:="Đã tiếp tục phần REMOVE theo hướng fail-closed.\nFixture này chỉ mô phỏng một event REMOVE, chưa kiểm executor STOP/RM hai bước, journal bền, authority hay Docker host. CLI mutation vẫn chặn mã 3; không chạy Docker/JVM, build hoặc deploy."
 fixture:=func()Session{
  x:=Session{Owner:"local",Status:"completed",AutoContinueText:true,
   ProviderRun:&ProviderRun{Kind:"collection",Phase:"completed",CallID:"read"},
   History:[]HistoryItem{{Type:"user",Content:"Complete original implementation"},
    {Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"read",Arguments:"{}"},
    {Type:"function_call_output",CallID:"read",Content:"{\"s\":\"PASS\"}"},
    {Type:"assistant",Content:report}},
   Events:[]SessionEvent{{Seq:15315,Kind:"native_collect_observed",CallID:"read"},{Seq:15317,Kind:"collect_observed",CallID:"read"}}}
  RecordTurnDisposition(&x,report)
  x.Continuation.NoProgressTurns=MaxContinuationNoWorkTurns
  x.Continuation.RepeatedTurns=1
  return x
 }
 x:=fixture()
 if x.Continuation.Disposition!=TurnUnknown||!UnknownCollectionProgressRecheck(x){t.Fatalf("incident classification changed: %+v",x.Continuation)}
 if !NativeObservationUnknownRecheck(x)||!StandaloneAutoContinueCandidate(x){t.Fatal("fresh native observation stranded by advisory no-work limit")}
 if x.Continuation.NoProgressTurns!=MaxContinuationNoWorkTurns||x.Continuation.RepeatedTurns!=1{t.Fatal("recovery changed advisory counters")}
 for _,tc:=range []struct{name string;mutate func(*Session)}{
  {"no native event",func(y *Session){y.Events=y.Events[1:]}},
  {"wrong event call",func(y *Session){y.Events[0].CallID="other"}},
  {"duplicate native event",func(y *Session){y.Events=append(y.Events,y.Events[0])}},
  {"wrong order",func(y *Session){y.Events[0].Seq=15318}},
  {"duplicate call",func(y *Session){y.History=append([]HistoryItem{y.History[1]},y.History...)}},
  {"foreign output",func(y *Session){y.History[2].OriginRunID="foreign"}},
  {"stale assistant",func(y *Session){y.History[3].Content+=" changed"}},
  {"already checked",func(y *Session){y.History[0].Content=UnknownCollectionStatusCheckMessage}},
  {"unknown provider",func(y *Session){y.ProviderRun.Phase="unknown"}},
  {"pending patch",func(y *Session){y.ToolCalls=[]ToolCallRecord{{CallID:"pending",Name:"taskdeck_submit_patch",Status:"running"}}}},
  {"unacknowledged patch",func(y *Session){y.ToolCalls=[]ToolCallRecord{{CallID:"old",Name:"taskdeck_submit_patch",Status:"done"}}}},
  {"opt out",func(y *Session){y.AutoContinueText=false}},
  {"foreign owner",func(y *Session){y.Owner="foreign"}},
  {"archived",func(y *Session){y.Archived=true}},
 }{t.Run(tc.name,func(t *testing.T){y:=fixture();tc.mutate(&y);switch tc.name{case "no native event","wrong event call","duplicate native event","wrong order":if NativeObservationUnknownRecheck(y){t.Fatal("invalid observation proof admitted")};default:if StandaloneAutoContinueCandidate(y){t.Fatal("unsafe recovery admitted")}}})}
 x.History=append(x.History,HistoryItem{Type:"user",Content:UnknownCollectionStatusCheckMessage},HistoryItem{Type:"assistant",Content:report})
 x.ProviderRun=&ProviderRun{Kind:"message",Phase:"completed"}
 RecordTurnDisposition(&x,report)
 if UnknownCollectionProgressRecheck(x)||!StandaloneAutoContinueCandidate(x){t.Fatal("UNKNOWN status answer must continue normally")}
}

func TestStatusOnlyJSONPresentationVariants(t *testing.T){
 raw:=`{"status":"IN_PROGRESS","next_action":"Tiếp tục WS-01.04: COLLECT đúng card, checkpoint và các symbol/source/test liên quan"}`
 for _,text:=range []string{raw,"\x60\x60\x60json\n"+raw+"\n\x60\x60\x60","\x60\x60\x60\n"+raw+"\n\x60\x60\x60","\x60\x60\x60taskdeck-progress\n"+raw+"\n\x60\x60\x60"}{
  x:=Session{Owner:"local",Status:"completed",AutoContinueText:true,Continuation:&TurnContinuation{NoProgressTurns:100,RepeatedTurns:9}}
  if !RecordStandaloneStatusCheckDisposition(&x,text)||!ValidStandaloneStatusCheckResponse(text)||x.Continuation.Disposition!=TurnInProgress||x.Continuation.ResponseDigest!=turnHash(text)||x.Continuation.NoProgressTurns!=100||!StandaloneAutoContinueCandidate(x){t.Fatal("valid status lost",text,x.Continuation)}
 }
 for _,bad:=range []string{raw+raw,"Example:\n"+raw,`{"status":"IN_PROGRESS","status":"CLAIMED_COMPLETE","next_action":"x"}`,`{"status":"IN_PROGRESS","next_action":null}`,`{"status":"IN_PROGRESS","next_action":" "}`,`{"status":"IN_PROGRESS","next_action":"x","tools":[]}`,`{"status":"NOT_A_STATUS","next_action":"x"}`} {if ValidStandaloneStatusCheckResponse(bad){t.Fatal("invalid status admitted",bad)}}
 if AnalyzeTurnText(raw).Reason=="model_progress_metadata_unverified"{t.Fatal("ordinary JSON sample promoted to task status")}
}

func TestRecoverRejectedStatusCheckFromOldJournal(t *testing.T){
 now:=time.Now().UTC()
 const report="\x60\x60\x60json\n{\"status\":\"IN_PROGRESS\",\"next_action\":\"Tiếp tục WS-01.04: COLLECT đúng card\"}\n\x60\x60\x60"
 fixture:=func()Session{return Session{Owner:"local",Status:"failed",AutoContinueText:true,
  ProviderRun:&ProviderRun{Kind:"message",Phase:"completed",CreatedAt:now.Add(-time.Second),UpdatedAt:now},
  Continuation:&TurnContinuation{Disposition:TurnUnknown,Reason:"unknown_model_turn",NoProgressTurns:100,RepeatedTurns:9},
  History:[]HistoryItem{{Type:"user",Content:UnknownCollectionStatusCheckMessage},{Type:"assistant",Content:report}},
  Events:[]SessionEvent{{Seq:9655,At:now,Kind:"status_check_rejected",Status:"failed",Detail:"calls=0;sha256="+turnHash("null")},{Seq:9656,At:now,Kind:"clp_http_attempt",Status:"failed"}}}}
 x:=fixture()
 if !StandaloneAutoContinueCandidate(x)||x.Status!="failed"||x.Continuation.Disposition!=TurnUnknown{t.Fatal("read-only recovery candidate changed or failed")}
 if !RecoverRejectedStatusCheck(&x)||x.Status!="completed"||x.Continuation.Disposition!=TurnInProgress||x.Continuation.NoProgressTurns!=100||x.Continuation.RepeatedTurns!=9||x.History[1].Content!=report||RecoverRejectedStatusCheck(&x){t.Fatal("recovery not exact/one-shot",x.Continuation)}
 for _,tc:=range []struct{name string;mutate func(*Session)}{
 {"opt out",func(y *Session){y.AutoContinueText=false}},{"cancelled",func(y *Session){y.Status="cancelled"}},
 {"unexpected calls",func(y *Session){y.Events[0].Detail="calls=1;sha256="+turnHash("null")}},{"unknown provider",func(y *Session){y.ProviderRun.Phase="unknown"}},
 {"stale event",func(y *Session){y.Events[0].At=now.Add(-time.Hour)}},{"later failure",func(y *Session){y.Events=append(y.Events,SessionEvent{Kind:"tool_failed"})}},
 {"ordinary prompt",func(y *Session){y.History[0].Content="ordinary prompt"}},{"foreign",func(y *Session){y.Owner="other"}},
 {"pending",func(y *Session){y.ToolCalls=[]ToolCallRecord{{CallID:"pending",Status:"running"}}}},
 }{t.Run(tc.name,func(t *testing.T){y:=fixture();tc.mutate(&y);if RecoverRejectedStatusCheck(&y)||StandaloneAutoContinueCandidate(y){t.Fatal("unsafe recovery")}})}
}

func TestUnconfirmedTurnContinuationAllCanonicalKinds(t *testing.T){
 report:="Đã đọc lại checkpoint và kiểm tra contract native về queue. Blocker riêng của writer: cần receipt gốc hoặc trạng thái queue hiện hành. Không có thay đổi file hoặc test mới trong lượt này. Công việc offline độc lập khác vẫn có thể tiếp tục."
 for _,kind:=range []string{"message","collection","ai_manifest","feedback","database_write"}{
  t.Run(kind,func(t *testing.T){
   x:=Session{Owner:"local",Status:"completed",AutoContinueText:true,ProviderRun:&ProviderRun{Kind:kind,Phase:"completed"},History:[]HistoryItem{{Type:"user",Content:"Finish the original task"}}}
   if kind!="message"{
    name:="taskdeck_collect_workspace";if kind=="ai_manifest"{name=AIManifestToolName};if kind=="feedback"{name="taskdeck_edit"};if kind=="database_write"{name="taskdeck_database_update"}
    x.ProviderRun.CallID="last"
    x.History=append(x.History,HistoryItem{Type:"function_call",Name:name,CallID:"last"},HistoryItem{Type:"function_call_output",CallID:"last",Content:"{}"})
    if kind=="feedback"{x.ToolCalls=[]ToolCallRecord{{Name:"taskdeck_submit_patch",CallID:"last",Status:"done",Result:"{}",FeedbackSent:true,FeedbackStatus:"acknowledged"}}}
   }
   x.History=append(x.History,HistoryItem{Type:"assistant",Content:report})
   RecordTurnDisposition(&x,report);x.Continuation.NoProgressTurns=100
   if x.Continuation.Disposition!=TurnUnknown||!UnconfirmedTurnContinuation(x)||!StandaloneAutoContinueCandidate(x){t.Fatal("unconfirmed report stranded",kind,x.Continuation)}
   for _,tc:=range []struct{name string;change func(*Session)}{
    {"off",func(y *Session){y.AutoContinueText=false}},{"foreign",func(y *Session){y.Owner="foreign"}},{"unknown delivery",func(y *Session){y.ProviderRun.Phase="unknown"}},
    {"stale",func(y *Session){y.History[len(y.History)-1].Content+=" stale"}},{"pending",func(y *Session){y.ToolCalls=append(y.ToolCalls,ToolCallRecord{CallID:"pending",Status:"running"})}},
   }{t.Run(tc.name,func(t *testing.T){y:=x;run:=*x.ProviderRun;y.ProviderRun=&run;y.History=append([]HistoryItem(nil),x.History...);y.ToolCalls=append([]ToolCallRecord(nil),x.ToolCalls...);tc.change(&y);if StandaloneAutoContinueCandidate(y){t.Fatal("fence bypassed")}})}
   prose:="Task complete: all work done."
   x.History[len(x.History)-1].Content=prose;RecordTurnDisposition(&x,prose)
   if !StandaloneAutoContinueCandidate(x){t.Fatal("prose completion prematurely stopped task")}
   complete:=prose+"\n\x60\x60\x60taskdeck-progress\n{\"status\":\"CLAIMED_COMPLETE\"}\n\x60\x60\x60"
   x.History[len(x.History)-1].Content=complete;RecordTurnDisposition(&x,complete)
   if StandaloneAutoContinueCandidate(x)||!ExplicitTurnCompletion(complete,false){t.Fatal("explicit completion not honored")}
  })
 }
 if ExplicitTurnCompletion("\x60\x60\x60taskdeck-progress\n{\"status\":\"UNKNOWN\",\"status\":\"CLAIMED_COMPLETE\"}\n\x60\x60\x60",false){t.Fatal("duplicate status accepted as completion")}
}

func TestTerminalJSONBlockedStopsContinuation(t *testing.T){
 const action="taskdeck_collect_workspace (SSH và db) đều NATIVE_COLLECTION_FAILED invalid UCP tool binding; owner cần sửa COLLECT binding."
 block:="\x60\x60\x60json\n"+`{"status":"BLOCKED","next_action":"`+action+`"}`+"\n\x60\x60\x60"
 report:="Receipt: SSH và DB SELECT đều NATIVE_COLLECTION_FAILED.\nChưa có kết quả native.\nBước độc lập duy nhất còn phía owner: sửa binding.\n\n"+block
 for _,text:=range []string{report,block,`{"status":"BLOCKED","next_action":"`+action+`"}`,strings.ReplaceAll(report,"\n","\r\n")}{
  x:=Session{Owner:"local",Status:"completed",AutoContinueText:true,
   ProviderRun:&ProviderRun{Kind:"message",Phase:"completed"},
   History:[]HistoryItem{{Type:"user",Content:"Investigate order"},{Type:"assistant",Content:text}}}
  RecordTurnDisposition(&x,text)
  if x.Continuation.Disposition!=TurnBlocked||x.Continuation.NextAction!=action||x.Continuation.ResponseDigest!=turnHash(text)||StandaloneAutoContinueCandidate(x)||!x.AutoContinueText{t.Fatalf("terminal blocker did not pause: %+v",x.Continuation)}
  x.TaskPlan=&TaskPlan{State:"active",AutoContinue:true,Steps:[]TaskPlanStep{{ID:"verify",Status:"active"}}}
  if TaskPlanAutoContinueCandidate(x){t.Fatal("plan continued after explicit blocker")}
  x.TaskPlan=nil
  for _,oldStatus:=range []string{TurnUnknown,TurnInProgress,TurnNeedsContinuation}{
   x.Continuation.Disposition=oldStatus
   x.Continuation.Reason="ambiguous_blocker_report"
   x.Continuation.NoProgressTurns=9
   x.Continuation.RepeatedTurns=4
   corrected:=EffectiveTurnContinuation(x)
   if corrected.Disposition!=TurnBlocked||corrected.NoProgressTurns!=9||corrected.RepeatedTurns!=4||StandaloneAutoContinueCandidate(x){t.Fatalf("legacy session not paused: %+v",corrected)}
  }
  x.ProviderRun.Phase="unknown"
  if EffectiveTurnContinuation(x).Disposition==TurnBlocked{t.Fatal("reclassified unknown provider outcome")}
  x.ProviderRun.Phase="completed"
  x.Continuation.ResponseDigest=turnHash("older response")
  if EffectiveTurnContinuation(x).Disposition==TurnBlocked{t.Fatal("reclassified stale response")}
 }
 var advisory Session
 if !RecordStandaloneStatusCheckDisposition(&advisory,report)||advisory.Continuation.Disposition!=TurnBlocked{t.Fatal("mixed status-only blocker not recognized")}
 if ValidStandaloneStatusCheckResponse(report){t.Fatal("strict status-only contract unexpectedly broadened")}
 for _,bad:=range []string{
  "Example:\n"+block,
  "Ví dụ:\n"+block,
  block+"\nContinue independent work.",
  "\x60\x60\x60\x60markdown\n"+block+"\n\x60\x60\x60\x60",
  strings.Replace(block,action,"",1),
  strings.Replace(block,`"status":"BLOCKED"`,`"status":"BLOCKED","status":"BLOCKED"`,1),
  strings.Replace(block,`"status":"BLOCKED"`,`"status":"BLOCKED","evidence":[]`,1),
  strings.Replace(block,"BLOCKED","CLAIMED_COMPLETE",1),
  strings.Replace(block,"BLOCKED","IN_PROGRESS",1),
 }{
  if _,ok:=parseTerminalBlockedProgress(bad);ok{t.Fatalf("nonterminal or malformed JSON became blocker: %q",bad)}
  if got:=AnalyzeTurnText(bad);got.Reason=="model_terminal_blocker_unverified"{t.Fatalf("ordinary JSON sample promoted: %+v",got)}
 }
}
