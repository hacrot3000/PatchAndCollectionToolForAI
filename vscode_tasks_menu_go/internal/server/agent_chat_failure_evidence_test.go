package server

import (
 "archive/zip"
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

// Native failure fixture deliberately models an old acknowledged result
// whose model-visible receipt was reduced to the destructive size fallback.
type clp10FailureFixture struct {
 s *Server
 store *agentchat.Store
 x agentchat.Session
 call agentchat.ToolCallRecord
 report,row,summary,patch map[string]any
 reportPath,handoffPath,registryPath,archivePath string
 code string
}

func writeCLP10JSON(t *testing.T,file string,v any) {
 t.Helper()
 b,err:=json.Marshal(v);if err!=nil{t.Fatal(err)}
 if err=os.MkdirAll(filepath.Dir(file),0700);err!=nil{t.Fatal(err)}
 if err=os.WriteFile(file,b,0600);err!=nil{t.Fatal(err)}
}
func writeCLP10Handoff(t *testing.T,file string,summary map[string]any,extraName string) {
 t.Helper()
 if err:=os.MkdirAll(filepath.Dir(file),0700);err!=nil{t.Fatal(err)}
 f,err:=os.Create(file);if err!=nil{t.Fatal(err)}
 zw:=zip.NewWriter(f)
 w,err:=zw.Create("FAIL_SUMMARY.json");if err!=nil{t.Fatal(err)}
 b,err:=json.Marshal(summary);if err!=nil{t.Fatal(err)}
 if _,err=w.Write(b);err!=nil{t.Fatal(err)}
 if extraName!=""{w,err=zw.Create(extraName);if err!=nil{t.Fatal(err)};if _,err=w.Write([]byte("must not be exposed"));err!=nil{t.Fatal(err)}}
 if err=zw.Close();err!=nil{t.Fatal(err)}
 if err=f.Close();err!=nil{t.Fatal(err)}
}
func newCLP10FailureFixture(t *testing.T) clp10FailureFixture {
 t.Helper()
 s,id,code:=agentPendingCallFixture(t,true)
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 identity,err:=patchtool.ReadProjectIdentity(s.Workspace);if err!=nil{t.Fatal(err)}
 call:=&x.ToolCalls[0]
 pkg:=[]byte("approved immutable PATCH bytes")
 call.Status="error";call.RunID="1795598230725789_1225262"
 call.QueuePath="patchs/PATCH_CLEAR_TEXT_tracker.zip"
 call.PackageSHA256=agentFailureSHA(pkg);call.PackageSize=int64(len(pkg))
 call.SelectedIndex=1
 call.Result=`{"status":"INCOMPLETE","reason":"result exceeded data limit"}`
 call.FeedbackSent=true;call.FeedbackStatus="acknowledged"
 x.History=append(x.History,agentchat.HistoryItem{Type:"function_call_output",CallID:call.CallID,Content:call.Result},
  agentchat.HistoryItem{Type:"assistant",Content:"BLOCKED: inspect FAIL_HANDOFF for run "+call.RunID})
 x.Status="failed"
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 final:=x.ToolCalls[0]
 name:=filepath.Base(final.QueuePath)
 dir:=filepath.Join(s.Workspace,"artifacts","patch_tool")
 archivePath:=filepath.Join(s.Workspace,"patchs","ignore","agent-failed-"+final.PackageSHA256+".zip")
 if err=os.MkdirAll(filepath.Dir(archivePath),0700);err!=nil{t.Fatal(err)}
 if err=os.WriteFile(archivePath,pkg,0600);err!=nil{t.Fatal(err)}
 relativeHandoff:="artifacts/patch_tool/fail_handoffs/FAIL_HANDOFF_tracker.zip"
 handoffPath:=filepath.Join(s.Workspace,filepath.FromSlash(relativeHandoff))
 patch:=map[string]any{
  "patch_sha256":final.PackageSHA256,"stage":"apply",
  "diagnosis":map[string]any{"kind":"source_drift","message":"tracker anchor mismatch"},
  "partial_modification":map[string]any{"detected":true},
 }
 row:=map[string]any{"name":name,"kind":"PATCH","status":"FAIL","rc":5,
  "patch_result":patch,"fail_handoff":relativeHandoff,"output_tail":"Traceback: tracker anchor mismatch"}
 report:=map[string]any{"format":"python-patch-tool-last-run","format_version":2,
  "project_identity":identity,"run_id":final.RunID,"finished_at":time.Now().UTC().Format(time.RFC3339Nano),
  "selected":[]string{name},"execution_order":[]string{name},"results":[]any{row}}
 summary:=map[string]any{"format":"python-patch-tool-fail-handoff","format_version":2,
  "project_identity":identity,"patch":name,"rc":5,"patch_result":patch}
 reportPath:=filepath.Join(dir,"history","20261125_"+final.RunID+".json")
 registryPath:=filepath.Join(dir,"UNRESOLVED_FAILURES.json")
 writeCLP10JSON(t,reportPath,report)
 writeCLP10Handoff(t,handoffPath,summary,"")
 writeCLP10JSON(t,registryPath,map[string]any{"format":"python-patch-tool-unresolved-failures","format_version":1,
  "entries":[]any{map[string]any{"last_run_id":final.RunID,"resolved":true,"resolution":"agent_retired_failed_queue_item","row":row}}})
 return clp10FailureFixture{s:s,store:store,x:x,call:final,report:report,row:row,summary:summary,patch:patch,
  reportPath:reportPath,handoffPath:handoffPath,registryPath:registryPath,archivePath:archivePath,code:code}
}

func TestAgentCLP10HistoricalFailureRecoversExactRunAndPartialMutation(t *testing.T) {
 f:=newCLP10FailureFixture(t)
 evidence:=f.s.agentResolveFailedPatchEvidence(f.store,f.x,f.call)
 if evidence.NativeStatus!="FAIL"||evidence.RunID!=f.call.RunID||evidence.CallID!=f.call.CallID||
  evidence.Integrity!="native_history_and_handoff_sha_bound"||evidence.Availability!="verified_handoff_summary"||
  evidence.Reason!="tracker anchor mismatch"||evidence.MutationState!="PARTIAL_MODIFICATION_DETECTED"||
  evidence.Predecessor!="retired"||evidence.RC==nil||*evidence.RC!=5 {
  t.Fatalf("unexpected recovered evidence: %+v",evidence)
 }
 projected:=f.s.agentFailureContextProjection(f.store,f.x,"","continue")
 visible:=agentContextForRequest(projected,agentchat.ModelConfig{MaxInputTokens:32768},"",nil)
 rendered:=fmt.Sprint(visible)
 for _,want:=range []string{f.call.RunID,"tracker anchor mismatch","PARTIAL_MODIFICATION_DETECTED","native_registry_and_archive"}{
  if !strings.Contains(rendered,want){t.Fatalf("missing %s in projected context",want)}
 }
 for _,item:=range visible{if item.Type=="function_call_output"&&item.CallID==f.call.CallID{t.Fatal("old receipt replayed")}}
 fresh,err:=f.store.Get(f.x.ID,"local");if err!=nil{t.Fatal(err)}
 if fresh.Revision!=f.x.Revision||fresh.ToolCalls[0].Result!=f.call.Result||len(fresh.History)!=len(f.x.History){t.Fatal("read-only projection mutated journal")}
}

func TestAgentCLP10HistoricalFailureRejectsUnsafeEvidence(t *testing.T) {
 for _,tc:=range []string{"missing","wrong_project","wrong_run","wrong_sha","duplicate_history","wrong_summary","path_traversal","zip_traversal","symlink","oversize"}{
  t.Run(tc,func(t *testing.T){
   f:=newCLP10FailureFixture(t)
   switch tc {
   case "missing":if err:=os.Remove(f.handoffPath);err!=nil{t.Fatal(err)}
   case "wrong_project":f.report["project_identity"]=map[string]string{"id":"other-project","key":"other"};writeCLP10JSON(t,f.reportPath,f.report)
   case "wrong_run":f.report["run_id"]="other-run";writeCLP10JSON(t,f.reportPath,f.report)
   case "wrong_sha":f.patch["patch_sha256"]=strings.Repeat("a",64);writeCLP10JSON(t,f.reportPath,f.report)
   case "duplicate_history":writeCLP10JSON(t,filepath.Join(filepath.Dir(f.reportPath),"second_"+f.call.RunID+".json"),f.report)
   case "wrong_summary":f.summary["project_identity"]=map[string]string{"id":"other-project","key":"other"};writeCLP10Handoff(t,f.handoffPath,f.summary,"")
   case "path_traversal":f.row["fail_handoff"]="artifacts/patch_tool/fail_handoffs/../../secret.zip";writeCLP10JSON(t,f.reportPath,f.report)
   case "zip_traversal":writeCLP10Handoff(t,f.handoffPath,f.summary,"../secret")
   case "symlink":
    target:=f.handoffPath+".original"
    if err:=os.Rename(f.handoffPath,target);err!=nil{t.Fatal(err)}
    if err:=os.Symlink(target,f.handoffPath);err!=nil{t.Skipf("symlink unavailable: %v",err)}
   case "oversize":if err:=os.Truncate(f.handoffPath,agentFailureZIPLimit+1);err!=nil{t.Fatal(err)}
   }
   e:=f.s.agentResolveFailedPatchEvidence(f.store,f.x,f.call)
   if e.Availability=="verified_handoff_summary"||e.Integrity=="native_history_and_handoff_sha_bound"{t.Fatalf("unverified archive accepted: %+v",e)}
   switch tc {
   case "wrong_project","wrong_run","wrong_sha","duplicate_history":
    if e.Integrity!="receipt_only"||e.Reason!=""||e.Predecessor!="unknown"{t.Fatalf("invalid native History exposed: %+v",e)}
   case "missing":
    if e.Availability!="native_history_verified_handoff_unavailable"||e.Reason!="tracker anchor mismatch"{t.Fatalf("missing artifact not distinguished: %+v",e)}
   default:
    if e.Availability!="handoff_integrity_or_limit_refused"||e.Integrity!="native_history_sha_bound"{t.Fatalf("invalid ZIP not distinguished: %+v",e)}
   }
  })
 }
}

func TestAgentCLP10HistoricalFailureAfterArchiveRestartAndOwnerIsolation(t *testing.T){
 f:=newCLP10FailureFixture(t)
 x:=f.x
 // Preserve a confirmed receipt in the same archived ToolCallRecord.
 agentRecordFailedRetirement(&x.ToolCalls[0],"retired","patchs/ignore/agent-failed-"+f.call.PackageSHA256+".zip")
 for i:=0;i<25;i++{
  id:=fmt.Sprintf("later-patch-%d",i)
  result:=`{"status":"PASS","rc":0}`
  x.ToolCalls=append(x.ToolCalls,agentchat.ToolCallRecord{CallID:id,Name:"taskdeck_submit_patch",Status:"done",Result:result,FeedbackSent:true,FeedbackStatus:"acknowledged"})
  x.History=append(x.History,agentchat.HistoryItem{Type:"function_call",CallID:id,Name:"taskdeck_submit_patch",Arguments:`{"name":"later"}`},
   agentchat.HistoryItem{Type:"function_call_output",CallID:id,Content:result})
 }
 x.History=append(x.History,agentchat.HistoryItem{Type:"assistant",Content:"Blocked on historical failure "+f.call.RunID})
 x,err:=f.store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 if x.PatchArchiveParts==0{t.Fatal("fixture did not archive failure")}
 if err=os.Remove(f.registryPath);err!=nil{t.Fatal(err)}
 restarted:=&Server{Workspace:f.s.Workspace,Config:f.s.Config,ConnectionSecrets:f.s.ConnectionSecrets}
 store,err:=restarted.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err=store.Get(x.ID,"local");if err!=nil{t.Fatal(err)}
 evidence:=restarted.agentResolveFailedPatchEvidence(store,x,f.call)
 if evidence.Predecessor!="retired"||evidence.PredecessorSource!="durable_native_retirement_and_archive"||evidence.Reason!="tracker anchor mismatch"{t.Fatalf("durable retirement lost: %+v",evidence)}
 p:=restarted.agentFailureContextProjection(store,x,"","continue")
 if !strings.Contains(fmt.Sprint(p.History),"durable_native_retirement_and_archive"){t.Fatal("archived failure not projected on continuation")}
 other,err:=agentchat.NewSession("local",x.Workspace,x.ProjectID,x.ProviderID,x.ModelID,x.Mode);if err!=nil{t.Fatal(err)}
 other,err=store.Save(other,0);if err!=nil{t.Fatal(err)}
 foreign:=restarted.agentResolveFailedPatchEvidence(store,other,f.call)
 if foreign.CallID!=""||foreign.Reason!=""||foreign.Integrity!="unavailable"{t.Fatalf("cross-conversation failure disclosure: %+v",foreign)}
 x.Owner="other-owner"
 foreign=restarted.agentResolveFailedPatchEvidence(store,x,f.call)
 if foreign.CallID!=""||foreign.Reason!=""{t.Fatalf("cross-owner failure disclosure: %+v",foreign)}
}

func TestAgentCLP10ContinueOldBlockedConversationProposesSuccessorWithoutReplay(t *testing.T){
 f:=newCLP10FailureFixture(t)
 requests:=0
 args,err:=json.Marshal(map[string]string{"name":"corrected tracker","patch_python":f.code});if err!=nil{t.Fatal(err)}
 f.s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  requests++
  var req struct{Input []map[string]any `json:"input"`}
  if err:=json.Unmarshal(payload,&req);err!=nil{t.Fatal(err)}
  if !strings.Contains(string(payload),"tracker anchor mismatch")||!strings.Contains(string(payload),f.call.RunID){t.Fatal("provider did not receive recovered failure diagnostics")}
  for _,item:=range req.Input{
   if (item["type"]=="function_call_output"||item["type"]=="function_call")&&item["call_id"]==f.call.CallID{t.Fatal("acknowledged failed exchange replayed")}
  }
  return agentchat.ResponsesResult{ResponseID:"corrected-proposal",Calls:[]agentchat.FunctionCall{{CallID:"corrected-tracker",Name:"taskdeck_submit_patch",Arguments:string(args)}}},nil
 }
 w:=invokeAI(t,f.s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+f.x.ID+"/messages",
  map[string]any{"message":"continue","confirm_external":true,"expected_revision":f.x.Revision,"request_id":"clp10-continue"})
 if w.Code!=200{t.Fatalf("continuation failed: %d %s",w.Code,w.Body)}
 x,err:=f.store.Get(f.x.ID,"local");if err!=nil{t.Fatal(err)}
 if requests!=1||len(x.ToolCalls)!=2||x.ToolCalls[0].Result!=f.call.Result||x.ToolCalls[0].FeedbackStatus!="acknowledged"||
  x.ToolCalls[1].CallID!="corrected-tracker"||x.ToolCalls[1].Status!="pending"{t.Fatalf("old receipt changed or successor unavailable: requests=%d calls=%+v",requests,x.ToolCalls)}
}


func TestAgentCommandOnlyPassDoesNotHideEarlierAtomicFailure(t *testing.T){
 f:=newCLP10FailureFixture(t)
 identity,err:=patchtool.ReadProjectIdentity(f.s.Workspace);if err!=nil{t.Fatal(err)}
 manifest:=testAgentCommandManifest(identity,[]string{"bash","scripts/regression.sh"})
 args,err:=json.Marshal(agentPatchArguments{Name:"regression",PatchManifest:manifest});if err!=nil{t.Fatal(err)}
 x:=f.x
 x.History=append(x.History,agentchat.HistoryItem{Type:"function_call",Name:"taskdeck_submit_patch",CallID:"regression-pass",Arguments:string(args)})
 x.ToolCalls=append(x.ToolCalls,agentchat.ToolCallRecord{CallID:"regression-pass",Name:"taskdeck_submit_patch",Status:"done",Result:`{"status":"PASS","rc":0}`})
 // The current success is about to be delivered; the projection must
 // still include the exact prior failed run, without duplicating receipts.
 x,err=f.store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 p:=f.s.agentFailureContextProjection(f.store,x,"regression-pass","")
 visible:=fmt.Sprint(p.History)
 if !strings.Contains(visible,f.call.RunID)||!strings.Contains(visible,"PARTIAL_MODIFICATION_DETECTED")||!strings.Contains(visible,"predecessor_disposition"){t.Fatal("regression hid prior failure evidence")}
 if len(p.History)!=len(x.History)+1{t.Fatal("expected one read-only diagnostic projection")}
 fresh,err:=f.store.Get(x.ID,x.Owner);if err!=nil{t.Fatal(err)}
 if len(fresh.History)!=len(x.History)||fresh.ToolCalls[0].Result!=f.call.Result{t.Fatal("projection changed canonical receipt")}
}

func TestAgentFailureEvidenceSurvivesCollectionAndQuestions(t *testing.T){
 f:=newCLP10FailureFixture(t)
 for _,id:=range []string{"native-collection-call","questionnaire-call",""}{
  p:=f.s.agentFailureContextProjection(f.store,f.x,id,"")
  if len(p.History)!=len(f.x.History)+1||!strings.Contains(p.History[len(p.History)-1].Content,"\"predecessor_disposition\":\"retired\""){
   t.Fatalf("predecessor absent after non-PATCH feedback %q: %+v",id,p.History)
  }
 }
 fresh,err:=f.store.Get(f.x.ID,f.x.Owner)
 if err!=nil||len(fresh.History)!=len(f.x.History)||fresh.ToolCalls[0].Result!=f.call.Result{t.Fatal("canonical history or receipt changed")}
}

func TestAgentFailurePackageKindRequiresExactManifestBytes(t *testing.T){
 f:=newCLP10FailureFixture(t)
 identity,err:=patchtool.ReadProjectIdentity(f.s.Workspace);if err!=nil{t.Fatal(err)}
 if got:=f.s.agentFailurePackageKind(f.call,identity);got!="unknown"{t.Fatal("non-ZIP bytes misclassified",got)}
 body,err:=pastedCommandOnlyPackage(testAgentCommandManifest(identity,[]string{"bash","scripts/regression.sh"}),identity)
 if err!=nil{t.Fatal(err)}
 c:=f.call
 c.PackageSize=int64(len(body));c.PackageSHA256=agentFailureSHA(body)
 archive:=filepath.Join(f.s.Workspace,"patchs","ignore","agent-failed-"+c.PackageSHA256+".zip")
 if err=os.WriteFile(archive,body,0600);err!=nil{t.Fatal(err)}
 if got:=f.s.agentFailurePackageKind(c,identity);got!="verified_command_only"{t.Fatal("command manifest not recognized",got)}
 if err=os.WriteFile(archive,[]byte("changed"),0600);err!=nil{t.Fatal(err)}
 if got:=f.s.agentFailurePackageKind(c,identity);got!="unknown"{t.Fatal("changed bytes misclassified",got)}
}

func TestAgentConfirmedRetirementSurvivesHistoryCleanup(t *testing.T){
 f:=newCLP10FailureFixture(t)
 x:=f.x
 agentRecordFailedRetirement(&x.ToolCalls[0],"retired","patchs/ignore/agent-failed-"+f.call.PackageSHA256+".zip")
 x,err:=f.store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 if err=os.Remove(f.reportPath);err!=nil{t.Fatal(err)}
 if err=os.Remove(f.registryPath);err!=nil{t.Fatal(err)}
 e:=f.s.agentResolveFailedPatchEvidence(f.store,x,x.ToolCalls[0])
 if e.Predecessor!="retired"||e.Availability!="verified_retirement_history_unavailable"||e.MutationState!="UNKNOWN"||e.Integrity!="receipt_only"{
  t.Fatalf("lost independently verified retirement or invented mutation evidence: %+v",e)
 }
 if err=os.WriteFile(f.archivePath,[]byte("wrong bytes"),0600);err!=nil{t.Fatal(err)}
 e=f.s.agentResolveFailedPatchEvidence(f.store,x,x.ToolCalls[0])
 if e.Predecessor=="retired"{t.Fatal("accepted changed archive")}
}


func TestAgentHistoricalRetirementCannotOverrideCurrentRegistry(t *testing.T){
 for _,tc:=range []string{"newer_run","unresolved","requeued","rolled_back","ambiguous","invalid","queue_replaced","archive_replaced","missing_row","history_requeued","pruned","earlier_retired","other_unresolved"}{
  t.Run(tc,func(t *testing.T){
   f:=newCLP10FailureFixture(t)
   x:=f.x
   agentRecordFailedRetirement(&x.ToolCalls[0],"retired","patchs/ignore/agent-failed-"+f.call.PackageSHA256+".zip")
   x,err:=f.store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
   row:=map[string]any{}
   for k,v:=range f.row{row[k]=v}
   entry:=map[string]any{"last_run_id":f.call.RunID,"resolved":true,"resolution":"agent_retired_failed_queue_item","row":row}
   entries:=[]any{entry}
   switch tc{
   case "newer_run":entry["last_run_id"]="newer-native-run"
   case "unresolved":entry["resolved"]=false
   case "requeued":row["requeued_as"]="RETRY-original.zip"
   case "rolled_back":row["batch_rolled_back"]=true
   case "ambiguous":entries=append(entries,entry)
   case "queue_replaced":
    if err=os.WriteFile(filepath.Join(f.s.Workspace,f.call.QueuePath),[]byte("different package"),0600);err!=nil{t.Fatal(err)}
   case "archive_replaced":
    if err=os.WriteFile(f.archivePath,[]byte("different archive"),0600);err!=nil{t.Fatal(err)}
   case "missing_row":f.report["results"]=[]any{};writeCLP10JSON(t,f.reportPath,f.report)
   case "history_requeued":f.row["requeued_as"]="RETRY-original.zip";writeCLP10JSON(t,f.reportPath,f.report)
   case "pruned":entries=[]any{}
   case "earlier_retired":
    entries=append(entries,map[string]any{"last_run_id":"earlier-run","resolved":true,"resolution":"agent_retired_failed_queue_item","row":row})
   case "other_unresolved":
    entries=append(entries,map[string]any{"last_run_id":"other-run","resolved":false,"row":row})
   }
   writeCLP10JSON(t,f.registryPath,map[string]any{"format":"python-patch-tool-unresolved-failures","format_version":1,"entries":entries})
   if tc=="invalid"{if err=os.WriteFile(f.registryPath,[]byte("invalid registry"),0600);err!=nil{t.Fatal(err)}}
   e:=f.s.agentResolveFailedPatchEvidence(f.store,x,x.ToolCalls[0])
   if tc=="pruned"||tc=="earlier_retired"{
    if e.Predecessor!="retired"||e.PredecessorSource!="durable_native_retirement_and_archive"{t.Fatalf("pruned registry should retain confirmed receipt: %+v",e)}
   }else if e.Predecessor=="retired"{t.Fatalf("historical receipt overrode live contradiction: %+v",e)}
   if tc=="missing_row"&&e.Availability!="native_history_integrity_or_limit_refused"{t.Fatalf("contradictory report treated as pruned: %+v",e)}
  })
 }
}

func TestAgentExactFailureHistoryBeyondLegacyFileCount(t *testing.T){
 f:=newCLP10FailureFixture(t)
 // Unrelated retained History files must not suppress an exact known run.
 // Their contents are never read by the exact-run resolver.
 for i:=0;i<1001;i++{
  if err:=os.WriteFile(filepath.Join(filepath.Dir(f.reportPath),fmt.Sprintf("unrelated-%04d.json",i)),[]byte("{}"),0600);err!=nil{t.Fatal(err)}
 }
 e:=f.s.agentResolveFailedPatchEvidence(f.store,f.x,f.call)
 if e.Integrity!="native_history_and_handoff_sha_bound"||e.Predecessor!="retired"{t.Fatalf("exact run lost in large History: %+v",e)}
}


func TestAgentFailureExactRunSelectionAcrossAttempts(t *testing.T){
 old:=agentchat.ToolAttemptRecord{Status:"error",RunID:"1795598230725789_1225262",Result:`{"status":"FAIL"}`,QueuePath:"patchs/PATCH_CLEAR_TEXT_old.zip",PackageSHA256:strings.Repeat("a",64),PackageSize:20}
 current:=agentchat.ToolCallRecord{Name:"taskdeck_submit_patch",CallID:"call-1",Status:"error",RunID:"1795598230725789_12252620",Result:`{"status":"FAIL"}`,QueuePath:"patchs/PATCH_CLEAR_TEXT_new.zip",PackageSHA256:strings.Repeat("b",64),PackageSize:20,FeedbackSent:true,FeedbackStatus:"acknowledged",Attempts:[]agentchat.ToolAttemptRecord{old}}
 for _,tc:=range []struct{text,want string}{
  {"run "+old.RunID+".",old.RunID},
  {"run "+current.RunID,current.RunID},
  {"run "+old.RunID+" and "+current.RunID,""},
  {"run "+old.RunID+"999",""},
  {"run "+old.RunID+" twice "+old.RunID,old.RunID},
 }{
  got,ok:=agentSelectFailureCall([]agentchat.ToolCallRecord{current},"",tc.text)
  if ok!=(tc.want!="")||ok&&got.RunID!=tc.want{t.Fatalf("%q: selected %q (%v), want %q",tc.text,got.RunID,ok,tc.want)}
  if ok&&got.RunID==old.RunID&&(got.FeedbackSent||got.FeedbackStatus!=""){t.Fatal("old attempt inherited newer provider ACK")}
 }
 // Explicit references may select the older failure even when the newer
 // attempt passed. The latest passing attempt is not a prior-failure ACK.
 current.Status="done"
 got,ok:=agentSelectFailureCall([]agentchat.ToolCallRecord{current},"",old.RunID)
 if !ok||got.RunID!=old.RunID{t.Fatal("successful current attempt hid referenced old failure")}
 duplicate:=current
 duplicate.CallID="call-2"
 if _,ok:=agentSelectFailureCall([]agentchat.ToolCallRecord{current,duplicate},"",old.RunID);ok{t.Fatal("ambiguous run selected arbitrarily")}
}

func TestAgentFailureSelectionMultipleRunsDoesNotReplay(t *testing.T){
 f:=newCLP10FailureFixture(t)
 // Duplicate the requested reference in model narration. It must yield
 // one diagnostic, not two new deliveries or a mutated canonical journal.
 p:=f.s.agentFailureContextProjection(f.store,f.x,"",f.call.RunID+" and "+f.call.RunID)
 if len(p.History)!=len(f.x.History)+1||!strings.Contains(p.History[len(p.History)-1].Content,f.call.RunID){t.Fatal("repeated reference was not deduplicated")}
 p=f.s.agentFailureContextProjection(f.store,f.x,"",f.call.RunID+"9")
 if len(p.History)!=len(f.x.History){t.Fatal("prefix reference recovered the wrong run")}
 fresh,err:=f.store.Get(f.x.ID,f.x.Owner)
 if err!=nil||fresh.Revision!=f.x.Revision||fresh.ToolCalls[0].Result!=f.call.Result{t.Fatal("reference selection modified canonical receipt")}
}


func TestAgentArchivedRetirementCandidateRequiresExactAcknowledgedCall(t *testing.T){
 f:=newCLP10FailureFixture(t)
 x:=f.x
 // Add a prior failed attempt without its own delivery ACK. It remains
 // visible for investigation but is not an automatic retirement candidate.
 prior:=agentchat.ToolAttemptRecord{Status:"error",RunID:"1795598230725789_1111111",
  QueuePath:f.call.QueuePath,PackageSHA256:f.call.PackageSHA256,PackageSize:f.call.PackageSize,
  Result:`{"status":"FAIL","run_id":"1795598230725789_1111111"}`,SelectedIndex:1}
 x.ToolCalls[0].Attempts=[]agentchat.ToolAttemptRecord{prior}
 for i:=0;i<25;i++{
  id:=fmt.Sprintf("archived-recovery-later-%d",i)
  result:=`{"status":"PASS","rc":0}`
  x.ToolCalls=append(x.ToolCalls,agentchat.ToolCallRecord{CallID:id,Name:"taskdeck_submit_patch",Status:"done",Result:result,FeedbackSent:true,FeedbackStatus:"acknowledged"})
  x.History=append(x.History,agentchat.HistoryItem{Type:"function_call",CallID:id,Name:"taskdeck_submit_patch",Arguments:`{"name":"later"}`},
   agentchat.HistoryItem{Type:"function_call_output",CallID:id,Content:result})
 }
 x.History=append(x.History,agentchat.HistoryItem{Type:"assistant",Content:"Inspect predecessor "+f.call.RunID})
 x,err:=f.store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 if x.PatchArchiveParts==0{t.Fatal("fixture did not archive terminal call")}
 for _,text:=range []string{f.call.RunID,"tiếp"}{
  got,ok:=agentArchivedRetirementCandidate(f.store,x,text)
  if !ok||got.RunID!=f.call.RunID||got.CallID!=f.call.CallID{t.Fatalf("missing bound archived candidate for %q",text)}
 }
 for _,text:=range []string{prior.RunID,f.call.RunID+"9",f.call.RunID+" and "+prior.RunID,"unrelated request"}{
  if _,ok:=agentArchivedRetirementCandidate(f.store,x,text);ok{t.Fatalf("unsafe archive candidate for %q",text)}
 }
 // Selection and catalog are read-only. Two distinct requested runs can
 // be projected independently; neither becomes a new function output.
 p:=f.s.agentFailureContextProjection(f.store,x,"",f.call.RunID+" and "+prior.RunID)
 if len(p.History)!=len(x.History)+2{t.Fatalf("expected two independent diagnostics: %d vs %d",len(p.History),len(x.History))}
 for _,it:=range p.History[len(x.History):]{
  if it.Type!="assistant"||it.CallID!=""{t.Fatal("old receipt replayed")}
 }
 fresh,err:=f.store.Get(x.ID,x.Owner)
 if err!=nil||fresh.Revision!=x.Revision||fresh.PatchArchiveParts!=x.PatchArchiveParts||len(fresh.History)!=len(x.History){t.Fatal("archive selection mutated canonical state")}
}


func TestAgentCompactFailureReceiptForPredecessor(t *testing.T){
 call:=agentchat.ToolCallRecord{CallID:"c",RunID:"1796872771374418_2339842",QueuePath:"patchs/PATCH_CLEAR_TEXT_test.zip",PackageSHA256:strings.Repeat("a",64),Status:"error",Result:"{\"s\":\"FAIL\",\"N\":\"FAIL\",\"m\":\"UNKNOWN\"}"}
 e:=agentFailureReceipt(call)
 if e.NativeStatus!="FAIL"||e.Integrity!="receipt_only"||e.MutationState!="UNKNOWN"||e.Predecessor!="unknown"{t.Fatalf("invalid compact receipt projection: %+v",e)}
 for _,raw:=range []string{"{\"s\":\"FAIL\",\"N\":\"PASS\"}","{\"s\":\"FAIL\",\"run_id\":\"other\"}","{\"status\":\"FAIL\",\"name\":\"other.zip\"}"}{
  call.Result=raw;e=agentFailureReceipt(call)
  if e.NativeStatus!="UNKNOWN"||e.Availability!="receipt_status_or_identity_unverified"{t.Fatalf("contradictory receipt accepted: %+v",e)}
 }
}
