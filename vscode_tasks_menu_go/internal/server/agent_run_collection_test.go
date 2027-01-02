package server

import (
	"context"
	"encoding/json"
 "errors"
 "fmt"
 "net/http/httptest"
 "os"
 "path/filepath"
	"strings"
	"sync/atomic"
	"testing"
 "time"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
 cp "bletonfc/vscode_tasks_menu/internal/agentchat/collectionprogress"
	"bletonfc/vscode_tasks_menu/internal/agentrun"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestAgentRunCollectionPendingRequiresSingleUnresolvedExactCall(t *testing.T) {
	collect := agentchat.HistoryItem{Type: "function_call", CallID: "collect-1", Name: "taskdeck_collect_workspace"}
	patch := agentchat.HistoryItem{Type: "function_call", CallID: "patch-1", Name: "taskdeck_submit_patch"}
	output := agentchat.HistoryItem{Type: "function_call_output", CallID: collect.CallID}
	for _, tc := range []struct{
		name string
		history []agentchat.HistoryItem
		want bool
	}{
		{"single", []agentchat.HistoryItem{collect}, true},
		{"inherited resolved call", []agentchat.HistoryItem{{Type: "function_call", CallID: "old", Name: "taskdeck_collect_workspace", OriginRunID: "old-run"}, {Type: "function_call_output", CallID: "old", OriginRunID: "old-run"}, collect}, true},
		{"already reconciled", []agentchat.HistoryItem{collect,output}, false},
		{"output before call", []agentchat.HistoryItem{output,collect}, false},
		{"mixed patch", []agentchat.HistoryItem{collect,patch}, false},
		{"patch only", []agentchat.HistoryItem{patch}, false},
	}{
		t.Run(tc.name,func(t *testing.T){
			got,ok:=pendingRunCollection(tc.history)
			if ok!=tc.want || ok && got.CallID!=collect.CallID {t.Fatalf("unexpected pending call: %+v %v",got,ok)}
		})
	}
}

func TestAgentRunResolveWaitingToolRejectsAmbiguousCallIDs(t *testing.T) {
 collect := agentchat.HistoryItem{Type:"function_call", CallID:"same", Name:"taskdeck_collect_workspace"}
 patch := agentchat.HistoryItem{Type:"function_call", CallID:"same", Name:"taskdeck_submit_patch"}
 empty := collect; empty.CallID = ""
 output := agentchat.HistoryItem{Type:"function_call_output", CallID:collect.CallID}
 for _, history := range [][]agentchat.HistoryItem{{collect,collect},{patch,collect},{collect,patch},{empty},{output,collect},{output,patch}} {
  results, snapshot, err := (ownerBoundAgentRunExecutor{}).ResolveWaitingTool(context.Background(), agentrun.Record{History:history})
  if err == nil || len(results) != 0 || snapshot != "" { t.Fatal("ambiguous call history reached tool resolution") }
 }
}

func enableRunAutomationFixture(t *testing.T, s *Server, spec agentchat.RunSpec, collection, continuation bool) (agentchat.RunSpec, []agentchat.HistoryItem) {
 t.Helper()
 store, err := s.agentChatStore()
 if err != nil { t.Fatal(err) }
 x, err := store.Get(spec.ConversationID,"local")
 if err != nil { t.Fatal(err) }
 x.AutoCollection = &collection
 x.AutoContinueText = continuation
 if _, err = store.Save(x,x.Revision); err != nil { t.Fatal(err) }
 snapshots,err := s.agentContextSnapshotStore("local")
 if err != nil { t.Fatal(err) }
 old,err := snapshots.Get(spec.ContextSnapshotID,spec.OwnerWorkspaceID,spec.ConversationID,x.ProjectID)
 if err != nil { t.Fatal(err) }
 policy:=*old.Policy
 policy.Automation.AutoCollection=&collection
 policy.Automation.AutoContinueText=continuation
 snap,err:=snapshots.CreateWithPolicy(spec.OwnerWorkspaceID,spec.ConversationID,x.ProjectID,old.History,old.SourceRefs,&policy)
 if err!=nil {t.Fatal(err)}
 spec.ContextSnapshotID=snap.ID
 return spec,snap.History
}

func TestAgentRunCollectionContinuesExactProviderWithNativeObservation(t *testing.T) {
 s,_,_,spec:=providerToolRunFixture(t,"run-native-collect")
 spec,history:=enableRunAutomationFixture(t,s,spec,true,false)
 var requests,reads atomic.Int32
 payloads:=make(chan string,2)
 s.AgentCollectionCall=func(workspace string, _ patchtool.ProjectIdentity, _ []byte) string {
  reads.Add(1)
  if workspace!=s.Workspace { return `{"error":"unexpected execution workspace"}` }
  return `{"source":"native_patch_tool_collect","status":"PASS","native_status":"PASS","rc":0,"evidence_verified":true,"native_session_id":"fixture-native","run_id":"fixture-read","text_excerpt":"fixture-collection-marker"}`
 }
 s.AgentChatCall=func(_ context.Context,p agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  if p.ID!=spec.ProviderID { t.Errorf("provider drift: %s",p.ID) }
  count:=requests.Add(1)
  if count<=2 { payloads<-string(payload) }
  if count==1 {return agentchat.ResponsesResult{ResponseID:"response-1",Calls:[]agentchat.FunctionCall{{CallID:"collect-exact-1",Name:"taskdeck_collect_workspace",Arguments:`{"actions":[{"type":"file","path":"main.go"}]}`}}},nil}
  return agentchat.ResponsesResult{ResponseID:"response-2",Text:"Task complete: all work done.\n\x60\x60\x60taskdeck-progress\n{\"status\":\"CLAIMED_COMPLETE\"}\n\x60\x60\x60"},nil
 }
 manager,err:=s.agentRunManager("local")
 if err!=nil {t.Fatal(err)}
 defer manager.Close()
 if _,err=manager.Submit(spec,history);err!=nil{t.Fatal(err)}
 waitForAgentRunStatus(t,manager,spec.RunID,agentrun.Completed)
 record,_:=manager.Get(spec.RunID)
 if reads.Load()!=1||requests.Load()!=2||record.Attempt!=2 {t.Fatalf("reads=%d requests=%d attempt=%d status=%s",reads.Load(),requests.Load(),record.Attempt,record.Status)}
 first,second:=<-payloads,<-payloads
 if !strings.Contains(first,"taskdeck_collect_workspace")||!strings.Contains(second,"collect-exact-1")||!strings.Contains(second,"fixture-collection-marker"){t.Fatal("native Collection tool/result missing from actual provider payload")}
 last:=record.History[len(record.History)-1]
 if last.CallID!="collect-exact-1"||last.OriginRunID!=spec.RunID||last.ProviderID!=spec.ProviderID||last.ModelID!=spec.ModelID {t.Fatalf("wrong native result lineage: %+v",last)}
}

func TestAgentRunContinuationKeepsPinnedProviderAndStopsOnClaim(t *testing.T) {
 s,_,_,spec:=providerToolRunFixture(t,"run-auto-continue")
 spec,history:=enableRunAutomationFixture(t,s,spec,false,true)
 var requests atomic.Int32
 payloads:=make(chan string,2)
 s.AgentChatCall=func(_ context.Context,p agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  if p.ID!=spec.ProviderID {t.Errorf("provider drift: %s",p.ID)}
  var request struct {Model string `json:"model"`}
  if json.Unmarshal(payload,&request)!=nil||request.Model!=spec.ModelID {t.Errorf("model drift: %s",request.Model)}
  count:=requests.Add(1)
  if count<=2 {payloads<-string(payload)}
  if count==1 {return agentchat.ResponsesResult{ResponseID:"response-1",Text:"Audit chưa hoàn tất. Bước tiếp theo: kiểm tra nguồn."},nil}
  return agentchat.ResponsesResult{ResponseID:"response-2",Text:"Task complete: all work done.\n\x60\x60\x60taskdeck-progress\n{\"status\":\"CLAIMED_COMPLETE\"}\n\x60\x60\x60"},nil
 }
 manager,err:=s.agentRunManager("local")
 if err!=nil {t.Fatal(err)}
 defer manager.Close()
 if _,err=manager.Submit(spec,history);err!=nil {t.Fatal(err)}
 waitForAgentRunStatus(t,manager,spec.RunID,agentrun.Completed)
 record,_:=manager.Get(spec.RunID)
 if requests.Load()!=2||record.Attempt!=2||record.Spec.ProviderID!=spec.ProviderID||record.Continuation==nil||record.Continuation.Disposition!=agentchat.TurnClaimedComplete {t.Fatalf("unexpected auto continuation: requests=%d record=%+v",requests.Load(),record)}
 <-payloads
 if second:=<-payloads;!strings.Contains(second,"ORIGINAL unfinished conversation"){t.Fatal("continuation did not retain original task intent")}
}

func TestAgentRunContinuationConsentAndUnknownEgressFence(t *testing.T){
 x:=agentchat.Session{Owner:"local",Status:"completed",AutoContinueText:true}
 policy:=agentrun.AutomationSnapshot{AutoContinueText:true}
 if runAutoContinueMode(x,policy)!="conversation"{t.Fatal("valid pinned and live consent rejected")}
 x.AutoContinueText=false
 if runAutoContinueMode(x,policy)!="" {t.Fatal("owner revocation ignored")}
 x.AutoContinueText=true
 x.ProviderRun=&agentchat.ProviderRun{Phase:"unknown"}
 if runAutoContinueMode(x,policy)!="" {t.Fatal("ambiguous legacy provider outcome bypassed")}
}

func TestAgentRunContinuationBeyondNoWorkThreshold(t *testing.T) {
 s,_,_,spec:=providerToolRunFixture(t,"run-no-work-brake")
 spec,history:=enableRunAutomationFixture(t,s,spec,false,true)
 var requests atomic.Int32
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,_ []byte)(agentchat.ResponsesResult,error){
  n:=requests.Add(1)
  answer:="Audit chưa hoàn tất. Bước tiếp theo: kiểm tra nguồn."
  if n>=int32(agentchat.MaxContinuationNoWorkTurns+4){answer="Task complete: all work done.\n\x60\x60\x60taskdeck-progress\n{\"status\":\"CLAIMED_COMPLETE\"}\n\x60\x60\x60"}
  return agentchat.ResponsesResult{ResponseID:"repeated",Text:answer},nil
 }
 manager,err:=s.agentRunManager("local")
 if err!=nil {t.Fatal(err)}
 defer manager.Close()
 if _,err=manager.Submit(spec,history);err!=nil{t.Fatal(err)}
 waitForAgentRunStatus(t,manager,spec.RunID,agentrun.Completed)
 record,_:=manager.Get(spec.RunID)
 if requests.Load()!=int32(agentchat.MaxContinuationNoWorkTurns+4)||record.Continuation==nil||record.Continuation.Disposition!=agentchat.TurnClaimedComplete{t.Fatalf("unfinished run stopped early or completion ignored: %d %+v",requests.Load(),record.Continuation)}
}

func TestAgentRunUnsupportedToolDenialContinuesPinnedProvider(t *testing.T){
 s,_,_,spec:=providerToolRunFixture(t,"run-denied-shell")
 spec,history:=enableRunAutomationFixture(t,s,spec,false,false)
 var requests,reads atomic.Int32
 payloads:=make(chan string,2)
 s.AgentCollectionCall=func(_ string,_ patchtool.ProjectIdentity,_ []byte)string{
  reads.Add(1);return `{"error":"unexpected read"}`
 }
 s.AgentChatCall=func(_ context.Context,p agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  if p.ID!=spec.ProviderID{t.Errorf("wrong provider %s",p.ID)}
  count:=requests.Add(1)
  if count<=2{payloads<-string(payload)}
  if count==1{return agentchat.ResponsesResult{ResponseID:"denied-response",Calls:[]agentchat.FunctionCall{
   {CallID:"denied-shell",Name:"shell",Arguments:`{"command":"whoami"}`},
  }},nil}
  return agentchat.ResponsesResult{ResponseID:"corrected-response",Text:"No command executed; continuing safely."},nil
 }
 manager,err:=s.agentRunManager("local");if err!=nil{t.Fatal(err)}
 defer manager.Close()
 if _,err:=manager.Submit(spec,history);err!=nil{t.Fatal(err)}
 waitForAgentRunStatus(t,manager,spec.RunID,agentrun.Completed)
 record,_:=manager.Get(spec.RunID)
 if requests.Load()!=2||reads.Load()!=0||record.Attempt!=2{t.Fatalf("requests=%d reads=%d attempt=%d",requests.Load(),reads.Load(),record.Attempt)}
 <-payloads
 second:=<-payloads
 if !strings.Contains(second,"UNSUPPORTED_TOOL")||!strings.Contains(second,`"call_id":"denied-shell"`){t.Fatal("denial absent from actual continuation payload")}
 last:=record.History[len(record.History)-1]
 if last.Type!="function_call_output"||last.CallID!="denied-shell"||last.OriginRunID!=spec.RunID||!agentRepairableDenialOutput(last.Content){
  t.Fatalf("wrong run denial evidence: %+v",last)
 }
}


func TestAgentRunCollectionRepeatedShapeReadsChangedSource(t *testing.T){
 s,_,_,spec:=providerToolRunFixture(t,"run-native-repeated")
 spec,history:=enableRunAutomationFixture(t,s,spec,true,false)
 // Pin a deliberately different advisory threshold to the actual Run
 // snapshot. The existing default requires 3 duplicates, this requires 1.
 journal,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 session,err:=journal.Get(spec.ConversationID,"local");if err!=nil{t.Fatal(err)}
 snapshots,err:=s.agentContextSnapshotStore("local");if err!=nil{t.Fatal(err)}
 initial,err:=snapshots.Get(spec.ContextSnapshotID,spec.OwnerWorkspaceID,spec.ConversationID,session.ProjectID);if err!=nil{t.Fatal(err)}
 policy:=*initial.Policy
 policy.CollectionGuardPolicy=agentrun.NewCollectionGuardPolicySnapshot()
 policy.CollectionGuardPolicy.Thresholds.DuplicateStreak=1
 pinned,err:=snapshots.CreateWithPolicy(spec.OwnerWorkspaceID,spec.ConversationID,session.ProjectID,history,initial.SourceRefs,&policy);if err!=nil{t.Fatal(err)}
 spec.ContextSnapshotID=pinned.ID
 policy.CollectionGuardPolicy.Thresholds.DuplicateStreak=9 // caller mutation must not alter active run
 var requests,reads atomic.Int32
 s.AgentCollectionCall=func(_ string,identity patchtool.ProjectIdentity,_ []byte)string{
  n:=reads.Add(1);digest:=strings.Repeat("a",64);if n>=3{digest=strings.Repeat("b",64)}
  raw,_:=json.Marshal(map[string]any{"source":"native_patch_tool_collect","project":identity,"status":"PASS","native_status":"PASS","rc":0,"evidence_verified":true,"native_session_id":"native","run_id":"read-"+string(rune('0'+n)),"text_excerpt":"read-marker-"+string(rune('0'+n)),"text_excerpt_truncated":false,"native_full_file_reads":[]any{map[string]any{"path":"main.go","action_index":1,"total_lines":1,"report_sha256":digest}}})
  return string(raw)
 }
 s.AgentChatCall=func(_ context.Context,p agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  n:=requests.Add(1)
  if p.ID!=spec.ProviderID{t.Errorf("provider drift")}
  if n>1&&!strings.Contains(string(payload),"read-marker-"+string(rune('0'+n-1))){t.Errorf("current native receipt missing at request %d",n)}
  if n==3&&!strings.Contains(string(payload),"repeated_verified_evidence"){t.Errorf("pinned duplicate threshold was not used")}
  if n!=3&&strings.Contains(string(payload),"Collection advisory metadata (not new evidence or authorization):"){t.Errorf("unexpected duplicate advisory at request %d",n)}
  if n<=4{return agentchat.ResponsesResult{ResponseID:"read-response",Calls:[]agentchat.FunctionCall{{CallID:"collect-"+string(rune('0'+n)),Name:"taskdeck_collect_workspace",Arguments:`{"actions":[{"type":"file","path":"main.go"}]}`}}},nil}
  return agentchat.ResponsesResult{ResponseID:"complete",Text:"Read completed."},nil
 }
 manager,err:=s.agentRunManager("local");if err!=nil{t.Fatal(err)}
 defer manager.Close()
 if _,err=manager.Submit(spec,history);err!=nil{t.Fatal(err)}
 waitForAgentRunStatus(t,manager,spec.RunID,agentrun.Completed)
 if reads.Load()!=4||requests.Load()!=5{t.Fatalf("reads=%d requests=%d",reads.Load(),requests.Load())}
 rec,_:=manager.Get(spec.RunID)
 n:=0
 for _,it:=range rec.History{
  if it.Type=="function_call_output"&&strings.HasPrefix(it.CallID,"collect-"){
   n++;if !strings.Contains(it.Content,"read-marker-"+string(rune('0'+n))){t.Fatal("receipt replaced")}
  }
 }
 if n!=4{t.Fatalf("receipt count %d",n)}
 inputs,err:=s.ResolveAgentRunInputs(agentrun.WithPrincipalOwner(context.Background(),"local"),rec.Spec);if err!=nil{t.Fatal(err)}
 if threshold,ok:=inputs.Snapshot.Policy.CollectionPolicy();!ok||threshold.DuplicateStreak!=1{t.Fatal("derived Run snapshot lost immutable threshold")}
 g,ok:=readRunCollectionProgress("local",rec.Spec,inputs)
 if !ok||g.Counters.Requested!=4||g.Counters.NativeReads!=4||g.Counters.NewEvidence!=2||g.Counters.DuplicateEvidence!=2{t.Fatalf("guard not retained: %+v",g)}
 if _,ok:=readRunCollectionProgress("foreign",rec.Spec,inputs);ok{t.Fatal("cross-owner progress accepted")}
 foreign:=rec.Spec;foreign.ExecutionWorkspaceID="foreign-worktree"
 if _,ok:=readRunCollectionProgress("local",foreign,inputs);ok{t.Fatal("cross-worktree progress accepted")}
 // Read-only diagnostic report sees the actual committed snapshot, not the
 // in-flight tool result or private request/receipt bytes.
 w:=httptest.NewRecorder()
 s.agentChatDebugReportAPI(w,httptest.NewRequest("GET","/api/agent/debug/report",nil))
 if w.Code!=200||!strings.Contains(w.Body.String(),`"verified_duplicate": 2`)||!strings.Contains(w.Body.String(),`"verified_new": 2`)||!strings.Contains(w.Body.String(),spec.RunID)||strings.Contains(w.Body.String(),"read-marker-"){t.Fatalf("Unified debug projection not safe or incomplete: %d %s",w.Code,w.Body)}

 // A fresh Server reads only the persisted Unified record and snapshot.
 // It must not instantiate workers or re-send a provider request.
 reopened:=&Server{Workspace:s.Workspace,Config:s.Config,ConnectionSecrets:s.ConnectionSecrets}
 report:=func(server *Server)string{
  t.Helper()
  w:=httptest.NewRecorder()
  server.agentChatDebugReportAPI(w,httptest.NewRequest("GET","/api/agent/debug/report",nil))
  if w.Code!=200{t.Fatalf("reopened report HTTP %d: %s",w.Code,w.Body)}
  return w.Body.String()
 }
 body:=report(reopened)
 if !strings.Contains(body,spec.RunID)||!strings.Contains(body,`"verified_duplicate": 2`)||strings.Contains(body,"read-marker-"){t.Fatal("restart lost or disclosed native evidence")}
 // Resolve the already committed snapshot without starting a new run.
 reopenedInputs,e:=reopened.ResolveAgentRunInputs(agentrun.WithPrincipalOwner(context.Background(),"local"),rec.Spec);if e!=nil{t.Fatal(e)}
 reopenedProgress,valid:=readRunCollectionProgress("local",rec.Spec,reopenedInputs)
 if !valid||reopenedProgress.Counters!=g.Counters||reopenedProgress.Recovery!=g.Recovery{t.Fatal("reopened snapshot changed Collection counters or recovery")}
 if len(reopenedInputs.Snapshot.History)!=len(inputs.Snapshot.History){t.Fatal("reopened snapshot changed history length")}
 for i,item:=range reopenedInputs.Snapshot.History{if item!=inputs.Snapshot.History[i]{t.Fatal("reopened snapshot changed receipt history")}}
 // Seed an isolated stale WaitingTool journal with the exact existing run
 // and snapshot; read-only recovery must not start a manager or send work.
 staleDir:=t.TempDir()
 if e:=os.Chmod(staleDir,0700);e!=nil{t.Fatal(e)}
 staleRecord:=rec;staleRecord.Status=agentrun.WaitingTool;staleRecord.FinishedAt=nil
 encoded,e:=json.Marshal(staleRecord);if e!=nil{t.Fatal(e)}
 if e=os.WriteFile(filepath.Join(staleDir,rec.Spec.RunID+".json"),encoded,0600);e!=nil{t.Fatal(e)}
 recovered,e:=agentrun.ReadRecords(staleDir);if e!=nil{t.Fatal(e)}
 if len(recovered)!=1||recovered[0].Status!=agentrun.Interrupted||recovered[0].RetrySafe||recovered[0].Spec.ContextSnapshotID!=rec.Spec.ContextSnapshotID{t.Fatal("interrupted journal binding lost")}
 interruptedInputs,e:=reopened.ResolveAgentRunInputs(agentrun.WithPrincipalOwner(context.Background(),"local"),recovered[0].Spec);if e!=nil{t.Fatal(e)}
 interruptedProgress,valid:=readRunCollectionProgress("local",recovered[0].Spec,interruptedInputs)
 if !valid||interruptedProgress.Counters!=g.Counters||interruptedProgress.Recovery!=g.Recovery{t.Fatal("interrupted snapshot counters changed")}
 if len(recovered[0].History)!=len(rec.History){t.Fatal("interrupted receipt history length changed")}
 for i,item:=range recovered[0].History{if item!=rec.History[i]{t.Fatal("interrupted receipt history changed")}}
 if len(reopened.agentRunManagers)!=0||reads.Load()!=4||requests.Load()!=5{t.Fatal("read-only interrupted recovery scheduled work")}
 journal,err=reopened.agentChatStore();if err!=nil{t.Fatal(err)}
 sessions,err:=journal.List("local");if err!=nil{t.Fatal(err)}
 foreignRows,err:=reopened.agentDebugUnifiedRuns("foreign",sessions,time.Time{})
 if err!=nil||len(foreignRows)!=0{t.Fatal("foreign owner can read Unified run metadata")}
 clear:=httptest.NewRecorder()
 reopened.agentChatDebugClearAPI(clear,httptest.NewRequest("POST","/api/agent/debug/clear",strings.NewReader("{}")))
 if clear.Code!=200{t.Fatalf("clear HTTP %d: %s",clear.Code,clear.Body)}
 afterClear:=&Server{Workspace:s.Workspace,Config:s.Config,ConnectionSecrets:s.ConnectionSecrets}
 if body=report(afterClear);strings.Contains(body,spec.RunID)||strings.Contains(body,"read-marker-"){t.Fatal("old Unified run resurfaced after clear/restart")}
 records,err:=afterClear.agentRunRecords("local");if err!=nil{t.Fatal(err)}
 retained:=false
 for _,r:=range records{if r.Spec.RunID==spec.RunID{
  retained=r.Status==agentrun.Completed&&len(r.History)==len(rec.History)
  for i,item:=range r.History{if i>=len(rec.History)||item!=rec.History[i]{t.Fatal("clear changed durable Unified receipt")}}
 }}
 if !retained||reads.Load()!=4||requests.Load()!=5||len(reopened.agentRunManagers)!=0||len(afterClear.agentRunManagers)!=0{t.Fatal("diagnostic read/clear scheduled work or lost journal")}
}




 // Invalid advisory configuration is a compatibility condition, not a new
 // authorization or execution gate. Keep the actual native receipt pipeline.
func TestAgentRunInvalidCollectionPolicyDoesNotBlockNativeRead(t *testing.T){
 for _,version:=range []int{1,999}{
  t.Run(map[int]string{1:"invalid_thresholds",999:"future_version"}[version],func(t *testing.T){
   s,_,_,spec:=providerToolRunFixture(t,"run-invalid-clp-policy")
   spec,history:=enableRunAutomationFixture(t,s,spec,true,false)
   journal,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
   x,err:=journal.Get(spec.ConversationID,"local");if err!=nil{t.Fatal(err)}
   snapshots,err:=s.agentContextSnapshotStore("local");if err!=nil{t.Fatal(err)}
   initial,err:=snapshots.Get(spec.ContextSnapshotID,spec.OwnerWorkspaceID,spec.ConversationID,x.ProjectID);if err!=nil{t.Fatal(err)}
   policy:=*initial.Policy
   policy.CollectionGuardPolicy=agentrun.NewCollectionGuardPolicySnapshot()
   policy.CollectionGuardPolicy.Version=version
   if version==1{policy.CollectionGuardPolicy.Thresholds.DuplicateStreak=0}
   pinned,err:=snapshots.CreateWithPolicy(spec.OwnerWorkspaceID,spec.ConversationID,x.ProjectID,history,initial.SourceRefs,&policy);if err!=nil{t.Fatal(err)}
   spec.ContextSnapshotID=pinned.ID
   var reads,calls atomic.Int32
   receipts:=make(chan string,2)
   s.AgentCollectionCall=func(_ string,identity patchtool.ProjectIdentity,_ []byte)string{
    n:=reads.Add(1)
    raw,_:=json.Marshal(map[string]any{"source":"native_patch_tool_collect","project":identity,"native_session_id":"fixture","run_id":"invalid-policy-"+string(rune('0'+n)),"status":"PASS","native_status":"PASS","rc":0,"evidence_verified":true,"text_excerpt_truncated":false,"native_full_file_reads":[]map[string]any{{"path":"main.go","action_index":1,"total_lines":1,"report_sha256":strings.Repeat("a",64)}}})
    receipts<-string(raw);return string(raw)
   }
   s.AgentChatCall=func(_ context.Context,p agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
    n:=calls.Add(1)
    if p.ID!=spec.ProviderID{t.Errorf("provider drift")}
    if strings.Contains(string(payload),"Collection advisory metadata (not new evidence or authorization):"){t.Errorf("invalid policy emitted advisory")}
    if n>1{
     want:=<-receipts
     var wire struct{Input []map[string]any}
     if json.Unmarshal(payload,&wire)!=nil{t.Errorf("bad payload")}
     count:=0;for _,item:=range wire.Input{if item["output"]==want{count++}}
     if count!=1{t.Errorf("receipt missing or duplicated: %d",count)}
    }
    if n<=2{return agentchat.ResponsesResult{ResponseID:"read",Calls:[]agentchat.FunctionCall{{CallID:"invalid-policy-read-"+string(rune('0'+n)),Name:"taskdeck_collect_workspace",Arguments:`{"actions":[{"type":"file","path":"main.go"}]}`}}},nil}
    return agentchat.ResponsesResult{ResponseID:"done",Text:"Inspected source."},nil
   }
   manager,err:=s.agentRunManager("local");if err!=nil{t.Fatal(err)}
   defer manager.Close()
   if _,err=manager.Submit(spec,history);err!=nil{t.Fatal(err)}
   waitForAgentRunStatus(t,manager,spec.RunID,agentrun.Completed)
   rec,_:=manager.Get(spec.RunID)
   if reads.Load()!=2||calls.Load()!=3{t.Fatalf("invalid policy blocked read or caused replay: %d/%d",reads.Load(),calls.Load())}
   inputs,err:=s.ResolveAgentRunInputs(agentrun.WithPrincipalOwner(context.Background(),"local"),rec.Spec);if err!=nil{t.Fatal(err)}
   if _,ok:=readRunCollectionProgress("local",rec.Spec,inputs);ok||len(inputs.Snapshot.Policy.CollectionProgress)!=0{t.Fatal("invalid policy enabled guard")}
   if inputs.Snapshot.Policy.CollectionGuardPolicy==nil||*inputs.Snapshot.Policy.CollectionGuardPolicy!=*pinned.Policy.CollectionGuardPolicy{t.Fatal("invalid/future policy was rewritten")}
  })
 }
}

func TestAgentRunCollectionProjectionRequiresExactPendingCallAcrossSnapshots(t *testing.T){
 s,_,_,spec:=providerToolRunFixture(t,"run-clp-exact-projection")
 spec,history:=enableRunAutomationFixture(t,s,spec,true,false)
 ctx:=agentrun.WithPrincipalOwner(context.Background(),"local")
 inputs,err:=s.ResolveAgentRunInputs(ctx,spec);if err!=nil{t.Fatal(err)}
 identity,err:=patchtool.ReadProjectIdentity(inputs.ExecutionWorkspacePath);if err!=nil{t.Fatal(err)}
 call:=agentchat.HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"logical-read",Arguments:`{"actions":[{"type":"file","path":"main.go"}]}`,OriginRunID:spec.RunID,ProviderID:spec.ProviderID,ModelID:spec.ModelID,ParentTurnID:spec.ParentTurnID}
 request,err:=agentNativeCollectionRequest(call.Arguments,identity,false);if err!=nil{t.Fatal(err)}
 raw,err:=json.Marshal(map[string]any{"source":"native_patch_tool_collect","project":identity,"status":"PASS","native_status":"PASS","rc":0,"evidence_verified":true,"native_session_id":"native","run_id":"logical-receipt","text_excerpt_truncated":false,"native_full_file_reads":[]any{map[string]any{"path":"main.go","action_index":1,"total_lines":1,"report_sha256":strings.Repeat("a",64)}}});if err!=nil{t.Fatal(err)}
 run:=agentrun.Record{Spec:spec,History:append(append([]agentchat.HistoryItem(nil),history...),call)}
 // Different call/owner/worktree/provenance cannot mint a progress event.
 wrong:=call;wrong.CallID="another-call"
 if got:=runCollectionProgressUpdate("local",run,inputs,identity,wrong,request,string(raw),true);len(got)!=0{t.Fatal("foreign call counted")}
 wrong=call;wrong.ProviderID="other-provider"
 foreign:=run;foreign.History=append(append([]agentchat.HistoryItem(nil),history...),wrong)
 if got:=runCollectionProgressUpdate("local",foreign,inputs,identity,wrong,request,string(raw),true);len(got)!=0{t.Fatal("foreign provider counted")}
 duplicate:=run
 duplicate.History=append(append([]agentchat.HistoryItem(nil),run.History...),call)
 if got:=runCollectionProgressUpdate("local",duplicate,inputs,identity,call,request,string(raw),true);len(got)!=0{t.Fatal("duplicate call ID counted as a native observation")}
 // First projection is deterministic even if an uncommitted snapshot is
 // staged twice. It is not a second native execution or observation.
 projected:=runCollectionProgressUpdate("local",run,inputs,identity,call,request,string(raw),true)
 again:=runCollectionProgressUpdate("local",run,inputs,identity,call,request,string(raw),true)
 if len(projected)==0||string(again)!=string(projected){t.Fatal("projection not deterministic")}
 var g runCollectionProgress
 if json.Unmarshal(projected,&g)!=nil||g.Counters.Requested!=1||g.Counters.Observed!=1||g.Counters.NativeReads!=1||g.Counters.NewEvidence!=1||g.Decision.Kind!=cp.Continue{t.Fatalf("unexpected counters: %+v",g)}
 result:=agentchat.HistoryItem{Type:"function_call_output",CallID:call.CallID,Content:string(raw),OriginRunID:spec.RunID,ProviderID:spec.ProviderID,ModelID:spec.ModelID,ParentTurnID:spec.ParentTurnID}
 committed:=append(append([]agentchat.HistoryItem(nil),run.History...),result)
 snapshots,err:=s.agentContextSnapshotStore("local");if err!=nil{t.Fatal(err)}
 policy:=*inputs.Snapshot.Policy;policy.CollectionProgress=projected
 snap,err:=snapshots.CreateWithPolicy(spec.OwnerWorkspaceID,spec.ConversationID,inputs.ProjectID,committed,inputs.Snapshot.SourceRefs,&policy);if err!=nil{t.Fatal(err)}
 reopened,err:=snapshots.Get(snap.ID,spec.OwnerWorkspaceID,spec.ConversationID,inputs.ProjectID);if err!=nil{t.Fatal(err)}
 derived:=inputs;derived.Snapshot=reopened
 run.Spec.ContextSnapshotID=snap.ID
 run.History=committed
 if got:=runCollectionProgressUpdate("local",run,derived,identity,call,request,string(raw),true);string(got)!=string(projected){t.Fatal("resolved observation changed counters")}
 // Old snapshot prefix cannot be used to attribute a second count to a
 // completed call even if history has subsequently grown.
 run.History=append(run.History,agentchat.HistoryItem{Type:"assistant",Content:"Read complete."})
 if got:=runCollectionProgressUpdate("local",run,derived,identity,call,request,string(raw),true);string(got)!=string(projected){t.Fatal("stale observation counted again")}
 got,ok:=readRunCollectionProgress("local",run.Spec,derived)
 if !ok||got.Counters!=g.Counters{t.Fatal("committed counters changed on reopen")}
 // An intervening Patch without authoritative scope must invalidate old
 // evidence even if the following Collection requests the identical file.
 for _,tool:=range []string{"taskdeck_submit_patch","taskdeck_edit"}{
  mutationRun:=run
  mutationRun.History=append([]agentchat.HistoryItem(nil),committed...)
  mutationRun.History=append(mutationRun.History,agentchat.HistoryItem{Type:"function_call",Name:tool,CallID:"mutation"},agentchat.HistoryItem{Type:"function_call_output",CallID:"mutation",Content:"unverified"})
  afterPatch:=call;afterPatch.CallID="after-mutation"
  mutationRun.History=append(mutationRun.History,afterPatch)
  mutationProjection:=runCollectionProgressUpdate("local",mutationRun,derived,identity,afterPatch,request,string(raw),true)
  var mutationState runCollectionProgress
  if json.Unmarshal(mutationProjection,&mutationState)!=nil||!mutationState.Evidence.Evicted{t.Fatal("unproven mutation retained old Unified evidence",tool)}
  if mutationState.Coverage!=nil&&!mutationState.Coverage.Evicted{t.Fatal("unproven mutation retained old Unified coverage",tool)}
  if mutationState.Counters.NativeReads!=g.Counters.NativeReads+1||mutationState.Counters.Observed!=g.Counters.Observed+1||mutationState.Counters.DuplicateEvidence!=g.Counters.DuplicateEvidence{t.Fatal("post-mutation observation not counted conservatively",tool)}
 }
 // Advance two actual immutable projections for the same request, first
 // an exact duplicate with new receipt ID, then a changed source revision.
 session:=agentchat.Session{}
 firstSignature:=runContinuationWorkSignature("local",run,derived,session)
 run.History=committed
 for i:=0;i<2;i++{
  nextCall:=call
  nextCall.CallID=fmt.Sprintf("followup-%d",i)
  nextRaw:=strings.ReplaceAll(string(raw),"logical-receipt",fmt.Sprintf("native-followup-%d",i))
  if i==1{nextRaw=strings.ReplaceAll(nextRaw,strings.Repeat("a",64),strings.Repeat("b",64))}
  run.History=append(append([]agentchat.HistoryItem(nil),run.History...),nextCall)
  nextProgress:=runCollectionProgressUpdate("local",run,derived,identity,nextCall,request,nextRaw,true)
  var state runCollectionProgress
  if json.Unmarshal(nextProgress,&state)!=nil||state.Counters.NativeReads!=uint64(i+2)||state.Counters.DuplicateEvidence!=1||state.Counters.NewEvidence!=uint64(i+1){t.Fatalf("bad continuation novelty: %+v",state.Counters)}
  nextResult:=result;nextResult.CallID=nextCall.CallID;nextResult.Content=nextRaw
  run.History=append(run.History,nextResult)
  nextPolicy:=*derived.Snapshot.Policy;nextPolicy.CollectionProgress=nextProgress
  nextSnap,err:=snapshots.CreateWithPolicy(spec.OwnerWorkspaceID,spec.ConversationID,inputs.ProjectID,run.History,inputs.Snapshot.SourceRefs,&nextPolicy);if err!=nil{t.Fatal(err)}
  derived.Snapshot=nextSnap;run.Spec.ContextSnapshotID=nextSnap.ID
  baseline,valid:=readRunCollectionProgress("local",run.Spec,derived)
  if !valid||baseline.Recovery!=state.Recovery||baseline.Counters!=state.Counters{t.Fatal("committed recovery baseline rejected or altered")}
  // A committed owner-bound projection must not validate under another owner.
  if _,valid:=readRunCollectionProgress("foreign",run.Spec,derived);valid{t.Fatal("foreign owner accepted committed collection progress")}
  // Existing Unified snapshots can expose recovery guidance without creating
  // a new run or rewriting the committed snapshot policy.
  reserved:=state
  reserved.Recovery=cp.RecoveryState{Attempts:1,LastSequence:state.Counters.LastSequence,LastAttemptReads:state.Counters.NativeReads}
  reservedRaw,e:=json.Marshal(reserved);if e!=nil{t.Fatal(e)}
  advisoryInputs:=derived;advisoryPolicy:=*derived.Snapshot.Policy
  advisoryPolicy.CollectionProgress=reservedRaw;advisoryInputs.Snapshot.Policy=&advisoryPolicy
  recovered,ok:=readRunCollectionProgress("local",run.Spec,advisoryInputs)
  if !ok||recovered.Recovery!=reserved.Recovery{t.Fatal("valid recovery reservation lost")}
  if advice:=runCollectionProgressAdvice("local",run.Spec,advisoryInputs);!strings.Contains(advice,strings.TrimSpace(collectionReplanAdvice)){t.Fatal("reserved recovery guidance missing")}
  if advice:=runCollectionProgressAdvice("foreign",run.Spec,advisoryInputs);advice!=""{t.Fatal("foreign owner received recovery guidance")}
  // Persist and resolve the reserved snapshot through the production prompt
  // builder; this is a direct Options call, not a new run or provider egress.
  reservedSnapshot,e:=snapshots.CreateWithPolicy(spec.OwnerWorkspaceID,spec.ConversationID,inputs.ProjectID,run.History,inputs.Snapshot.SourceRefs,&advisoryPolicy);if e!=nil{t.Fatal(e)}
  reservedSpec:=run.Spec;reservedSpec.ContextSnapshotID=reservedSnapshot.ID
  providers,e:=s.agentChatProviders();if e!=nil{t.Fatal(e)}
  provider,e:=providers.Get("local",spec.ProviderID);if e!=nil{t.Fatal(e)}
  model,ok:=provider.FindModel(spec.ModelID);if !ok{t.Fatal("model missing")}
  opts,e:=(serverAgentRunPromptOptions{server:s,owner:"local"}).Options(reservedSpec,provider,model);if e!=nil{t.Fatal(e)}
  if !strings.Contains(opts.Instructions,strings.TrimSpace(collectionReplanAdvice)){t.Fatal("reopened recovery guidance absent from provider options")}
  // Reconstruct the server without a manager and resolve the same durable
  // snapshot. Reading prompt options must not schedule an additional run.
  restarted:=&Server{Workspace:s.Workspace,Config:s.Config,ConnectionSecrets:s.ConnectionSecrets,AgentChatPack:s.AgentChatPack}
  restartedOpts,e:=(serverAgentRunPromptOptions{server:restarted,owner:"local"}).Options(reservedSpec,provider,model);if e!=nil{t.Fatal(e)}
  if !strings.Contains(restartedOpts.Instructions,strings.TrimSpace(collectionReplanAdvice)){t.Fatal("restart lost recovery guidance")}
  if len(restarted.agentRunManagers)!=0{t.Fatal("reading recovery guidance started a run manager")}
  // A history suffix after the recorded checkpoint suppresses guidance; the
  // original committed history must remain unchanged.
  stale:=advisoryInputs
  stale.Snapshot.History=append(append([]agentchat.HistoryItem(nil),advisoryInputs.Snapshot.History...),agentchat.HistoryItem{Type:"assistant",Content:"later"})
  if _,ok:=readRunCollectionProgress("local",run.Spec,stale);!ok{t.Fatal("stale fixture invalid before checkpoint check")}
  if advice:=runCollectionProgressAdvice("local",run.Spec,stale);advice!=""{t.Fatal("stale checkpoint produced recovery guidance")}
  if string(derived.Snapshot.Policy.CollectionProgress)!=string(nextProgress){t.Fatal("advisory mutated committed policy")}
  // Validate recovery metadata through the real projection reader without
  // modifying the committed snapshot or enabling Unified run creation.
  for _,bad:=range []cp.RecoveryState{
   {Attempts:cp.MaxRecoveryAttempts+1},
   {LastSequence:1},
   {Attempts:1},
   {Attempts:1,LastSequence:state.Counters.LastSequence+1,LastAttemptReads:1},
   {Attempts:1,LastSequence:1,LastAttemptReads:state.Counters.NativeReads+1},
  }{
   candidate:=state;candidate.Recovery=bad
   encoded,e:=json.Marshal(candidate);if e!=nil{t.Fatal(e)}
   invalid:=derived;policyCopy:=*derived.Snapshot.Policy;policyCopy.CollectionProgress=encoded;invalid.Snapshot.Policy=&policyCopy
   if _,ok:=readRunCollectionProgress("local",run.Spec,invalid);ok{t.Fatalf("invalid recovery accepted: %+v",bad)}
   if advice:=runCollectionProgressAdvice("local",run.Spec,invalid);advice!=""{t.Fatalf("invalid recovery generated advice: %+v",bad)}
  }
  signature:=runContinuationWorkSignature("local",run,derived,session)
  if (signature==firstSignature)!=(i==0){t.Fatalf("outer progress signature changed incorrectly for observation %d",i)}
 }
}


type clpRunAdmissionBuilder struct{
 inner agentchat.CanonicalProviderPayloadBuilder
 afterBuild func()
}
func(b clpRunAdmissionBuilder) Build(spec agentchat.RunSpec,p agentchat.ProviderConfig,m agentchat.ModelConfig,history []agentchat.HistoryItem)([]byte,error){
 payload,err:=b.inner.Build(spec,p,m,history)
 if err==nil&&b.afterBuild!=nil{b.afterBuild()}
 return payload,err
}

func TestAgentRunAutomaticContinuationRevokedAtTransportAdmission(t *testing.T){
 for _,tc:=range []struct{name string;automatic,retry bool;want int}{
  {"after_build",true,false,0},
  {"before_retry",true,true,1},
  {"explicit_owner_turn",false,false,1},
 }{t.Run(tc.name,func(t *testing.T){
  s,id,_,spec:=providerToolRunFixture(t,"run-clp-live-admission")
  spec,history:=enableRunAutomationFixture(t,s,spec,false,true)
  journal,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
  x,err:=journal.Get(id,"local");if err!=nil{t.Fatal(err)}
  snapshots,err:=s.agentContextSnapshotStore("local");if err!=nil{t.Fatal(err)}
  initial,err:=snapshots.Get(spec.ContextSnapshotID,spec.OwnerWorkspaceID,id,x.ProjectID);if err!=nil{t.Fatal(err)}
  policy:=*initial.Policy
  if tc.automatic{policy.Automation.ContinuationMode="conversation"}
  if tc.retry{
   spec.RetryMode=agentchat.RetryLimited
   policy.RetryMode=spec.RetryMode
   binding:=*policy.RunBinding;binding.RetryMode=spec.RetryMode;policy.RunBinding=&binding
  }
  pinned,err:=snapshots.CreateWithPolicy(spec.OwnerWorkspaceID,id,x.ProjectID,history,initial.SourceRefs,&policy);if err!=nil{t.Fatal(err)}
  spec.ContextSnapshotID=pinned.ID
  revoke:=func(){
   updated,e:=journal.UpdateAutomation(id,"local",x.Workspace,x.Revision,"continue",false,"")
   if e!=nil{t.Fatal(e)}
   if updated.Revision!=x.Revision||updated.AutoContinueText{t.Fatal("did not reproduce same-revision revocation")}
  }
  calls:=0
  s.AgentChatCall=func(_ context.Context,p agentchat.ProviderConfig,key string,payload []byte)(agentchat.ResponsesResult,error){
   calls++
   if p.ID!=spec.ProviderID||key!="TEST-KEY"||len(payload)==0{t.Fatal("provider binding drift")}
   if tc.retry{return agentchat.ResponsesResult{},context.DeadlineExceeded}
   return agentchat.ResponsesResult{Text:"Owner request completed."},nil
  }
  builder:=clpRunAdmissionBuilder{inner:agentchat.CanonicalProviderPayloadBuilder{Options:serverAgentRunPromptOptions{server:s,owner:"local"}}}
  if !tc.retry{builder.afterBuild=revoke}
  adapter:=agentchat.ConfiguredProviderAdapter{
   ProviderID:spec.ProviderID,Resolver:ownerAgentRunProviderResolver{server:s,owner:"local"},
   Builder:builder,Invoker:serverAgentRunProviderInvoker{server:s},
   Wait:func(context.Context,time.Duration)error{revoke();return nil},
  }
  err=adapter.Execute(agentrun.WithPrincipalOwner(context.Background(),"local"),spec,history,nil)
  if tc.automatic{
   var pe *agentchat.ProviderError
   if !errors.As(err,&pe)||pe.Code!="AUTOMATIC_CONTINUATION_REVOKED"||pe.Retryable{t.Fatalf("wrong revocation outcome: %v",err)}
  }else if err!=nil{t.Fatal(err)}
  if calls!=tc.want{t.Fatalf("provider attempts=%d want=%d",calls,tc.want)}
  got,e:=journal.Get(id,"local");if e!=nil||got.AutoContinueText{t.Fatal("revocation lost")}
  if len(got.History)!=len(x.History)||len(got.ToolCalls)!=len(x.ToolCalls){t.Fatal("admission mutated canonical legacy history or tools")}
 })}
}


// A real manager continuation, with only provider and native COLLECT
// transport stubbed. No mutation can run without the existing approval.
func TestPriorityManifestRunMixedContinuation(t *testing.T){
 s,_,_,spec:=providerToolRunFixture(t,"run-priority-manifest")
 t.Setenv("TASKDECK_EDIT_MODE","uce")
 spec,history:=enableRunAutomationFixture(t,s,spec,true,false)
 steps:=[]agentchat.FunctionCall{
  {CallID:"m1",Name:agentchat.AIManifestToolName,Arguments:"{\"name\":\"UCC\"}"},
  {CallID:"bad-read",Name:"taskdeck_collect_workspace",Arguments:"{\"c\":\"read\"}"},
  {CallID:"m2",Name:agentchat.AIManifestToolName,Arguments:"{\"part\":1}"},
  {CallID:"m3",Name:agentchat.AIManifestToolName,Arguments:"{\"name\":\"UCC\"}"},
  {CallID:"read",Name:"taskdeck_collect_workspace",Arguments:"{\"c\":\"HANDOFF.md\"}"},
  {CallID:"bad-edit",Name:"taskdeck_edit",Arguments:"{\"e\":\"not-a-verb\"}"},
  {CallID:"edit",Name:"taskdeck_edit",Arguments:"{\"e\":\"c \\\"new.go\\\"\\n+package p\"}"},
 }
 var requests,reads atomic.Int32
 s.AgentCollectionCall=func(_ string,_ patchtool.ProjectIdentity,_ []byte)string{
  reads.Add(1);return "{\"source\":\"native_patch_tool_collect\",\"status\":\"PASS\",\"native_status\":\"PASS\",\"rc\":0,\"evidence_verified\":true,\"native_session_id\":\"fixture-native\",\"run_id\":\"fixture-read\",\"text_excerpt\":\"verified-handoff\"}"
 }
 s.AgentChatCall=func(_ context.Context,p agentchat.ProviderConfig,_ string,wire []byte)(agentchat.ResponsesResult,error){
  n:=int(requests.Add(1))
  if p.ID!=spec.ProviderID||n>len(steps){return agentchat.ResponsesResult{},errors.New("unexpected provider continuation")}
  var body struct{Tools []struct{Name string};Input []struct{Type string;CallID string `json:"call_id"`;Output string}}
  if err:=json.Unmarshal(wire,&body);err!=nil{return agentchat.ResponsesResult{},err}
  allowed:=map[string]bool{}
  for _,tool:=range body.Tools{allowed[tool.Name]=true}
  for _,name:=range []string{agentchat.AIManifestToolName,"taskdeck_collect_workspace","taskdeck_edit"}{if !allowed[name]{return agentchat.ResponsesResult{},fmt.Errorf("advertised tool missing: %s",name)}}
  if allowed["taskdeck_submit_patch"]{return agentchat.ResponsesResult{},errors.New("legacy PATCH advertised in UCE mode")}
  if n>1{
   count:=0
   for _,item:=range body.Input{if item.Type=="function_call_output"&&item.CallID==steps[n-2].CallID{
    count++
    if item.Output==""||strings.Contains(item.Output,"UNSUPPORTED_TOOL"){return agentchat.ResponsesResult{},errors.New("wrong continuation output")}
   }}
   if count!=1{return agentchat.ResponsesResult{},fmt.Errorf("current output count=%d",count)}
  }
  return agentchat.ResponsesResult{ResponseID:fmt.Sprintf("response-%d",n),Calls:[]agentchat.FunctionCall{steps[n-1]}},nil
 }
 manager,err:=s.agentRunManager("local");if err!=nil{t.Fatal(err)}
 defer manager.Close()
 if _,err=manager.Submit(spec,history);err!=nil{t.Fatal(err)}
 deadline:=time.Now().Add(5*time.Second)
 for time.Now().Before(deadline){
  rec,ok:=manager.Get(spec.RunID)
  if ok&&rec.Status==agentrun.WaitingTool&&requests.Load()==int32(len(steps)){
   last:=rec.History[len(rec.History)-1]
   if last.Type=="function_call"&&last.CallID=="edit"{
    if reads.Load()!=1{t.Fatal("native read count",reads.Load())}
    for _,step:=range steps[:len(steps)-1]{
     count:=0
     for _,item:=range rec.History{if item.Type=="function_call_output"&&item.CallID==step.CallID{count++}}
     if count!=1{t.Fatal("missing or duplicate canonical output",step.CallID,count)}
    }
    if _,err:=os.Stat(filepath.Join(s.Workspace,"new.go"));!os.IsNotExist(err){t.Fatal("unapproved mutation reached workspace")}
    return
   }
  }
  time.Sleep(10*time.Millisecond)
 }
 rec,_:=manager.Get(spec.RunID)
 t.Fatalf("mixed run did not reach approval: status=%s requests=%d reads=%d error=%s",rec.Status,requests.Load(),reads.Load(),rec.LastError)
}


// Dedicated command consent is pinned and live, independent of both Patch
// consent and Patch workspace scopes. Legacy snapshots fail closed.
func TestAgentRunCollectCommandGrantMatrix(t *testing.T) {
 s,id:=newAgentConversationFixture(t,"stateless")
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 on,off:=true,false
 spec:=agentchat.RunSpec{ConversationID:id}
 for _,tc:=range []struct{
  name string
  patch,live,pinned,scope,shared bool
  read *bool
  want bool
 }{
  {"patch alone",true,false,false,false,false,&on,false},
  {"new grant without patch",false,true,true,true,false,&on,true},
  {"grant not pinned",false,true,false,true,false,&on,false},
  {"grant revoked",true,false,true,true,false,&on,false},
  {"old binding",true,true,true,false,false,&on,false},
  {"read disabled",true,true,true,true,false,&off,false},
  {"read not pinned",false,true,true,true,false,nil,false},
  {"shared",false,true,true,true,true,&on,false},
 }{
  t.Run(tc.name,func(t *testing.T){
   var e error
   x.AutoPatch=tc.patch;x.AutoExecuteCollection=tc.live;x.AutoCollection=tc.read
   x,e=store.Save(x,x.Revision);if e!=nil{t.Fatal(e)}
   scope:=[]string{"files.read"}
   if tc.patch{scope=append(scope,"patch.propose","patch.execute.approval_required")}
   if tc.scope{scope=append(scope,"collection.execute.approval_required")}
   inputs:=AgentRunInputs{ProjectID:x.ProjectID,Binding:agentrun.WorkspaceBinding{PermissionScope:scope},
    Snapshot:agentrun.ContextSnapshot{Policy:&agentrun.ContextSnapshotPolicy{Automation:agentrun.AutomationSnapshot{AutoPatch:tc.patch,AutoExecuteCollection:tc.pinned,AutoCollection:tc.read}}}}
   s.Config.SharedServerEnabled=tc.shared
   if got:=s.agentRunCollectScriptAllowed("local",spec,inputs);got!=tc.want{t.Fatalf("grant got %v want %v",got,tc.want)}
   if s.agentRunCollectScriptAllowed("foreign",spec,inputs){t.Fatal("foreign owner authorized")}
  })
 }
}

func TestAgentRunJournalRecallFromVerifiedInput(t *testing.T){
 s,_,_,spec:=providerToolRunFixture(t,"run-journal-recall")
 spec,history:=enableRunAutomationFixture(t,s,spec,true,false)
 var requests,reads atomic.Int32
 body:="historical fixture marker"
 s.AgentCollectionCall=func(_ string,_ patchtool.ProjectIdentity,_ []byte)string{reads.Add(1);return `{"status":"PASS","source":"native_patch_tool_collect","text_excerpt":"historical fixture marker"}`}
 receipt:=`{"status":"PASS","source":"native_patch_tool_collect","text_excerpt":"historical fixture marker"}`
 digest:=agentchat.BodyDigest([]byte(receipt))
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  switch requests.Add(1){
  case 1:return agentchat.ResponsesResult{ResponseID:"r1",Calls:[]agentchat.FunctionCall{{CallID:"collect-before-recall",Name:"taskdeck_collect_workspace",Arguments:`{"actions":[{"type":"file","path":"main.go"}]}`}}},nil
  case 2:args,_:=json.Marshal(map[string]string{"c":"recall J"+digest+" 1:512"});return agentchat.ResponsesResult{ResponseID:"r2",Calls:[]agentchat.FunctionCall{{CallID:"journal-recall",Name:"taskdeck_collect_workspace",Arguments:string(args)}}},nil
  default:
   if !strings.Contains(string(payload),"journal-recall")||!strings.Contains(string(payload),body){t.Error("historical receipt missing from continuation")}
   return agentchat.ResponsesResult{ResponseID:"r3",Text:"Task complete."},nil
  }
 }
 manager,err:=s.agentRunManager("local");if err!=nil{t.Fatal(err)};defer manager.Close()
 if _,err=manager.Submit(spec,history);err!=nil{t.Fatal(err)}
 waitForAgentRunStatus(t,manager,spec.RunID,agentrun.Completed)
 record,_:=manager.Get(spec.RunID)
 if reads.Load()!=1||requests.Load()!=3{t.Fatal("recall dispatched fresh read or stopped",reads.Load(),requests.Load())}
 found:=false
 for _,item:=range record.History{if item.Type=="function_call_output"&&item.CallID=="journal-recall"{
  var v struct{Source string;Status string;Historical bool;Text string}
  if json.Unmarshal([]byte(item.Content),&v)!=nil||v.Source!="journal_recall"||v.Status!="PASS"||!v.Historical||v.Text!=receipt{t.Fatal("invalid historical output",item.Content)}
  found=true
 }}
 if !found{t.Fatal("journal receipt missing")}
}

func TestAgentRunJournalPinsPersistInDerivedSnapshot(t *testing.T){
 s,_,_,spec:=providerToolRunFixture(t,"run-journal-pin")
 spec,history:=enableRunAutomationFixture(t,s,spec,true,false)
 var requests,reads atomic.Int32
 receipt:=`{"status":"PASS","source":"native_patch_tool_collect","text_excerpt":"pin fixture"}`
 digest:=agentchat.BodyDigest([]byte(receipt))
 s.AgentCollectionCall=func(_ string,_ patchtool.ProjectIdentity,_ []byte)string{reads.Add(1);return receipt}
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  n:=requests.Add(1)
  if n==1{return agentchat.ResponsesResult{ResponseID:"p1",Calls:[]agentchat.FunctionCall{{CallID:"pin-source",Name:"taskdeck_collect_workspace",Arguments:`{"actions":[{"type":"file","path":"main.go"}]}`}}},nil}
  var c string
  switch n{case 2:c="pin J"+digest;case 3:c="pins";case 4:c="unpin J"+digest;case 5:c="pins";default:return agentchat.ResponsesResult{ResponseID:"p-end",Text:"Task complete."},nil}
  args,_:=json.Marshal(map[string]string{"c":c})
  return agentchat.ResponsesResult{ResponseID:fmt.Sprint(n),Calls:[]agentchat.FunctionCall{{CallID:fmt.Sprintf("pin-%d",n),Name:"taskdeck_collect_workspace",Arguments:string(args)}}},nil
 }
 manager,err:=s.agentRunManager("local");if err!=nil{t.Fatal(err)};defer manager.Close()
 if _,err=manager.Submit(spec,history);err!=nil{t.Fatal(err)}
 waitForAgentRunStatus(t,manager,spec.RunID,agentrun.Completed)
 record,_:=manager.Get(spec.RunID)
 if reads.Load()!=1||requests.Load()!=6{t.Fatal("pin unexpectedly dispatched native read",reads.Load(),requests.Load())}
 found:=0
 for _,it:=range record.History{
  if it.Type!="function_call_output"||!strings.HasPrefix(it.CallID,"pin-")||it.CallID=="pin-source"{continue}
  var v struct{S string;Pins []agentchat.EvidencePinRef;Scope string}
  if json.Unmarshal([]byte(it.Content),&v)!=nil||v.S!="PASS"||v.Scope!="run"{t.Fatal("invalid pin output",it.Content)}
  want:=0;if it.CallID=="pin-2"||it.CallID=="pin-3"{want=1}
  if len(v.Pins)!=want||want==1&&v.Pins[0].Digest!="J"+digest{t.Fatal("pin state lost",it.Content)}
  found++
 }
 if found!=4{t.Fatal("missing pin receipts",found)}
}

func TestAgentRunAmbiguousBlockerClarification(t *testing.T){
 for _,tc:=range []struct{name,first,second string;want int32}{
  {"reported guard","Tests confirm requests are blocked by the guard. Next step: implement the adapter.","Task complete: all work done.\n\x60\x60\x60taskdeck-progress\n{\"status\":\"CLAIMED_COMPLETE\"}\n\x60\x60\x60",2},
  {"ambiguous resolved","One path is blocked; next step: inspect the adapter.","\x60\x60\x60taskdeck-progress\n{\"status\":\"CLAIMED_COMPLETE\",\"next_action\":\"\"}\n\x60\x60\x60",2},
  {"ambiguous repeated","One path is blocked; next step: inspect the adapter.","One path is blocked; next step: inspect the adapter.",3},
  {"actual blocker","The task is blocked. I cannot proceed without your approval.","",1},
 }{
  t.Run(tc.name,func(t *testing.T){
   s,_,_,spec:=providerToolRunFixture(t,"run-ambiguous-blocker")
   spec,history:=enableRunAutomationFixture(t,s,spec,false,true)
   var requests atomic.Int32
   s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
    n:=requests.Add(1)
    if n==1{return agentchat.ResponsesResult{ResponseID:"blocker-first",Text:tc.first},nil}
    if n==2{
     if strings.HasPrefix(tc.name,"ambiguous")&&!strings.Contains(string(payload),agentchat.AmbiguousTurnStatusCheckPrefix){t.Error("missing status-only clarification in provider payload")}
     return agentchat.ResponsesResult{ResponseID:"blocker-second",Text:tc.second},nil
    }
    if tc.name!="ambiguous repeated" {t.Error("unexpected repeated continuation")} else {
     var wire struct{Input []struct{Role string `json:"role"`; Content string `json:"content"`} `json:"input"`}
     if err:=json.Unmarshal(payload,&wire);err!=nil {t.Errorf("invalid provider payload: %v",err)} else {
      latest:=""; for _,item:=range wire.Input {if item.Role=="user" {latest=item.Content}}
      if !strings.HasPrefix(latest,"TaskDeck owner-authorized continuation of the ORIGINAL unfinished conversation") {t.Errorf("expected ordinary continuation as latest user message, got %q",latest)}
     }
    }
    return agentchat.ResponsesResult{ResponseID:"blocker-stop",Text:"Task complete: all work done.\n\x60\x60\x60taskdeck-progress\n{\"status\":\"CLAIMED_COMPLETE\"}\n\x60\x60\x60"},nil
   }
   manager,err:=s.agentRunManager("local");if err!=nil{t.Fatal(err)}
   defer manager.Close()
   if _,err=manager.Submit(spec,history);err!=nil{t.Fatal(err)}
   waitForAgentRunStatus(t,manager,spec.RunID,agentrun.Completed)
   if requests.Load()!=tc.want{t.Fatalf("want %d requests, got %d",tc.want,requests.Load())}
  })
 }
}

func TestAgentRunUnlimitedRepairGrantIsPinnedAndLive(t *testing.T){
 x:=agentchat.Session{Owner:"local",Status:"completed",AutoContinueText:true,RetryMode:agentchat.RetryUnlimited}
 p:=agentrun.AutomationSnapshot{AutoContinueText:true}
 now:=time.Now().UTC()
 if !agentRunUnlimitedRepairGranted(x,p,agentchat.RetryUnlimited,now){t.Fatal("live pinned grant lost")}
 if agentRunUnlimitedRepairGranted(x,p,agentchat.RetryOff,now){t.Fatal("unlimited granted for bounded run")}
 x.AutoContinueText=false
 if agentRunUnlimitedRepairGranted(x,p,agentchat.RetryUnlimited,now){t.Fatal("revoked continuation admitted")}
 x.AutoFeedback=true;x.AutoFeedbackPersistent=true;p.AutoFeedback=true;p.AutoFeedbackPersistent=true
 if !agentRunUnlimitedRepairGranted(x,p,agentchat.RetryUnlimited,now){t.Fatal("explicit feedback grant lost")}
 x.ProviderRun=&agentchat.ProviderRun{Phase:"unknown"}
 if agentRunUnlimitedRepairGranted(x,p,agentchat.RetryUnlimited,now){t.Fatal("unknown legacy egress bypassed")}
 x.ProviderRun=nil;x.Status="cancelled"
 if agentRunUnlimitedRepairGranted(x,p,agentchat.RetryUnlimited,now){t.Fatal("cancelled conversation admitted")}
}
func TestAgentRunUnlimitedRepairContinuesDistinctDeniedCalls(t *testing.T){
 s,id,_,spec:=providerToolRunFixture(t,"run-unlimited-denial")
 spec,history:=enableRunAutomationFixture(t,s,spec,false,true)
 sessions,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=sessions.Get(id,"local");if err!=nil{t.Fatal(err)}
 x.RetryMode=agentchat.RetryUnlimited
 if _,err=sessions.Save(x,x.Revision);err!=nil{t.Fatal(err)}
 snapshots,err:=s.agentContextSnapshotStore("local");if err!=nil{t.Fatal(err)}
 old,err:=snapshots.Get(spec.ContextSnapshotID,spec.OwnerWorkspaceID,spec.ConversationID,x.ProjectID);if err!=nil{t.Fatal(err)}
 policy:=*old.Policy
 binding:=*policy.RunBinding
 binding.RetryMode=agentchat.RetryUnlimited
 policy.RunBinding=&binding;policy.RetryMode=agentchat.RetryUnlimited
 snap,err:=snapshots.CreateWithPolicy(spec.OwnerWorkspaceID,spec.ConversationID,x.ProjectID,old.History,old.SourceRefs,&policy);if err!=nil{t.Fatal(err)}
 spec.ContextSnapshotID=snap.ID;spec.RetryMode=agentchat.RetryUnlimited
 history=snap.History
 var requests atomic.Int32
 s.AgentChatCall=func(_ context.Context,p agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  n:=requests.Add(1)
  if p.ID!=spec.ProviderID{t.Error("provider binding changed")}
  if n==4&&!strings.Contains(string(payload),"Repair escalation:"){t.Error("missing repair escalation")}
  if n>5{return agentchat.ResponsesResult{ResponseID:"finished",Text:"Task complete: all work done.\n\x60\x60\x60taskdeck-progress\n{\"status\":\"CLAIMED_COMPLETE\"}\n\x60\x60\x60"},nil}
  callID:=fmt.Sprintf("denied-%d",n)
  return agentchat.ResponsesResult{ResponseID:"response-"+callID,Calls:[]agentchat.FunctionCall{{CallID:callID,Name:"shell",Arguments:fmt.Sprintf(`{"command":"invalid-%d"}`,n)}}},nil
 }
 manager,err:=s.agentRunManager("local");if err!=nil{t.Fatal(err)}
 defer manager.Close()
 if _,err=manager.Submit(spec,history);err!=nil{t.Fatal(err)}
 waitForAgentRunStatus(t,manager,spec.RunID,agentrun.Completed)
 record,_:=manager.Get(spec.RunID)
 if requests.Load()!=6{t.Fatalf("distinct run repairs stopped: %d",requests.Load())}
 for n:=1;n<=5;n++{
  id:=fmt.Sprintf("denied-%d",n);count:=0
  for _,item:=range record.History{if item.Type=="function_call_output"&&item.CallID==id{count++;if !agentReliabilityRepairable(item.Content){t.Fatal("not a no-execution denial")}}}
  if count!=1{t.Fatalf("wrong canonical output count for %s: %d",id,count)}
 }
}

func TestAgentRunExactCommandConsentPinnedAndLive(t *testing.T){
 s,id:=newAgentConversationFixture(t,"stateless")
 store,e:=s.agentChatStore();if e!=nil{t.Fatal(e)}
 x,e:=store.Get(id,"local");if e!=nil{t.Fatal(e)}
 rule:=agentchat.CollectCommandRule{Argv:[]string{"python3","tests/test.py"},Cwd:"."}
 x.CollectCommandApprovals=[]agentchat.CollectCommandRule{rule}
 x,e=store.Save(x,x.Revision);if e!=nil{t.Fatal(e)}
 on:=true
 inputs:=AgentRunInputs{ProjectID:x.ProjectID,Binding:agentrun.WorkspaceBinding{PermissionScope:[]string{"files.read","collection.execute.approval_required"}},Snapshot:agentrun.ContextSnapshot{Policy:&agentrun.ContextSnapshotPolicy{Automation:agentrun.AutomationSnapshot{AutoCollection:&on,CollectCommandApprovals:[]agentchat.CollectCommandRule{rule}}}}}
 spec:=agentchat.RunSpec{ConversationID:id}
 exact:=[]byte(`{"actions":[{"type":"command","execution":"run","argv":["python3","tests/test.py"]}]}`)
 other:=[]byte(`{"actions":[{"type":"command","execution":"run","argv":["python3","other.py"]}]}`)
 if !s.agentRunCollectScriptAllowed("local",spec,inputs,exact)||s.agentRunCollectScriptAllowed("local",spec,inputs,other)||s.agentRunCollectScriptAllowed("local",spec,inputs){t.Fatal("incorrect scoped run grant")}
 if len(s.agentRunStandingCommandRules("local",spec,inputs))!=1{t.Fatal("scope missing from run guidance")}
 inputs.Snapshot.Policy.Automation.CollectCommandApprovals=nil
 if s.agentRunCollectScriptAllowed("local",spec,inputs,exact){t.Fatal("new live grant widened old snapshot")}
 inputs.Snapshot.Policy.Automation.AutoExecuteCollection=true
 if !s.agentRunCollectScriptAllowed("local",spec,inputs,exact)||s.agentRunCollectScriptAllowed("local",spec,inputs,other){t.Fatal("pinned all bypassed live exact grant")}
 if _,e=store.UpdateAutomation(id,"local",x.Workspace,x.Revision,"collect_execute",false,"");e!=nil{t.Fatal(e)}
 if s.agentRunCollectScriptAllowed("local",spec,inputs,exact){t.Fatal("live revocation ignored")}
}

func TestAgentRunContinuationStopsOnComposerJSONBlocker(t *testing.T){
 s,_,_,spec:=providerToolRunFixture(t,"run-composer-blocker")
 spec,history:=enableRunAutomationFixture(t,s,spec,false,true)
 var requests atomic.Int32
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,_ []byte)(agentchat.ResponsesResult,error){
  requests.Add(1)
  return agentchat.ResponsesResult{ResponseID:"composer-blocked",Text:composerBindingBlockedReport},nil
 }
 manager,err:=s.agentRunManager("local")
 if err!=nil{t.Fatal(err)}
 defer manager.Close()
 if _,err=manager.Submit(spec,history);err!=nil{t.Fatal(err)}
 waitForAgentRunStatus(t,manager,spec.RunID,agentrun.Completed)
 record,_:=manager.Get(spec.RunID)
 if requests.Load()!=1||record.Attempt!=1||record.Continuation==nil||record.Continuation.Disposition!=agentchat.TurnBlocked{t.Fatalf("managed run continued despite BLOCKED: calls=%d continuation=%+v",requests.Load(),record.Continuation)}
}
