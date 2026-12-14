package server

import (
 "context"
 "errors"
 "encoding/json"
 "net/http"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentrun"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestAgentAutomationOptionsPerConversation(t *testing.T) {
 s,id:=newAgentConversationFixture(t,"stateless")
 store,err:=s.agentChatStore()
 if err!=nil {t.Fatal(err)}
 x,err:=store.Get(id,"local")
 if err!=nil {t.Fatal(err)}
 path:="/api/agent/sessions/"+id+"/automation"
 unauthorized:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,path,map[string]any{
  "option":"patch","enabled":true,"expected_revision":x.Revision,
 })
 if unauthorized.Code!=403 {t.Fatalf("Auto Patch opt-in needs explicit setting authorization: %d",unauthorized.Code)}
 activated:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,path,map[string]any{
  "option":"patch","enabled":true,"confirm_execution":true,"expected_revision":x.Revision,
 })
 if activated.Code!=200 {t.Fatalf("Auto Patch opt-in failed: %d %s",activated.Code,activated.Body)}
 x,err=store.Get(id,"local")
 if err!=nil||!x.AutoPatch {t.Fatalf("session option was not saved: %+v %v",x,err)}
 disabledCollection:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,path,map[string]any{
  "option":"collection","enabled":false,"expected_revision":x.Revision,
 })
 if disabledCollection.Code!=200 {t.Fatalf("Collection toggle failed: %d %s",disabledCollection.Code,disabledCollection.Body)}
 x,err=store.Get(id,"local")
 if err!=nil||x.AutoCollection==nil||*x.AutoCollection {t.Fatalf("Collection opt-out not persisted: %+v %v",x.AutoCollection,err)}
 noConsent:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,path,map[string]any{
  "option":"feedback","enabled":true,"expected_revision":x.Revision,
 })
 if noConsent.Code!=403 {t.Fatalf("provider egress opt-in lacked external authorization: %d",noConsent.Code)}
 enabledFeedback:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,path,map[string]any{
  "option":"feedback","enabled":true,"confirm_external":true,"expected_revision":x.Revision,
 })
 if enabledFeedback.Code!=200 {t.Fatalf("Auto feedback opt-in failed: %d %s",enabledFeedback.Code,enabledFeedback.Body)}
 x,err=store.Get(id,"local")
 if err!=nil||!x.AutoFeedback||!x.AutoFeedbackPersistent||x.AutoFeedbackUntil!=nil {t.Fatalf("Persistent Auto feedback not saved: %+v %v",x,err)}
 otherID:=createAgentSessionWithSameFixture(t,s)
 other,err:=store.Get(otherID,"local")
 if err!=nil {t.Fatal(err)}
 if other.AutoPatch||other.AutoFeedback||other.AutoCollection!=nil {t.Fatal("automation permissions leaked across conversations")}
}

func createAgentSessionWithSameFixture(t *testing.T,s *Server) string {
 t.Helper()
 p:=agentProviderFixture()
 r:=invokeAI(t,s.agentChatSessionsAPI,http.MethodPost,"/api/agent/sessions",map[string]any{
  "mode":"stateless","provider_id":p.ID,"model_id":p.Models[0].ID,
 })
 if r.Code!=201 {t.Fatalf("second session create failed: %d %s",r.Code,r.Body)}
 var data struct{ Session agentchat.Session `json:"session"` }
 if err:=json.Unmarshal(r.Body.Bytes(),&data);err!=nil {t.Fatal(err)}
 return data.Session.ID
}

func TestAgentAutoPatchUsesNativeQueueOnceWithoutPerCallConfirmation(t *testing.T) {
 s,id,_:=agentPendingCallFixture(t,true)
 store,err:=s.agentChatStore()
 if err!=nil {t.Fatal(err)}
 x,err:=store.Get(id,"local")
 if err!=nil {t.Fatal(err)}
 if call,ok:=agentAutoPatchCandidate(x);ok||call!="" {t.Fatal("Auto Patch must default OFF")}
 s.runAgentAutoFeedback(context.Background())
 x,err=store.Get(id,"local")
 if err!=nil||x.ToolCalls[0].Status!="pending" {t.Fatal("Patch unexpectedly auto-approved before opt-in")}
 enabled:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/automation",map[string]any{
  "option":"patch","enabled":true,"confirm_execution":true,"expected_revision":x.Revision,
 })
 if enabled.Code!=200 {t.Fatalf("Auto Patch enable failed: %d %s",enabled.Code,enabled.Body)}
 s.runAgentAutoFeedback(context.Background())
 x,err=store.Get(id,"local")
 if err!=nil {t.Fatal(err)}
 if x.ToolCalls[0].Status!="queued" || x.ToolCalls[0].QueuePath=="" {
  t.Fatalf("Native Patch was not queued under Auto Patch: %+v",x.ToolCalls[0])
 }
 queued:=filepath.Join(s.Workspace,filepath.FromSlash(x.ToolCalls[0].QueuePath))
 if _,err:=os.Stat(queued);err!=nil {t.Fatal(err)}
 s.runAgentAutoFeedback(context.Background())
 y,err:=store.Get(id,"local")
 if err!=nil {t.Fatal(err)}
 if y.ToolCalls[0].QueuePath!=x.ToolCalls[0].QueuePath||y.Revision!=x.Revision {
  t.Fatal("Auto Patch was queued twice or changed after its idempotent handoff")
 }
 again:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/tools/"+x.ToolCalls[0].CallID+"/decision",map[string]any{
  "action":"approve","confirm_execution":true,"automatic":true,"expected_revision":y.Revision,
 })
 if again.Code!=409 {t.Fatalf("duplicate automatic Patch execution was allowed: %d",again.Code)}
}

func TestAgentDeleteConversationDoesNotRemoveRunningNativeWork(t *testing.T) {
 s,id,_:=agentPendingCallFixture(t,true)
 store,err:=s.agentChatStore()
 if err!=nil {t.Fatal(err)}
 x,err:=store.Get(id,"local")
 if err!=nil {t.Fatal(err)}
 endpoint:="/api/agent/sessions/"+id
 noDelete:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodDelete,endpoint,map[string]any{"expected_revision":x.Revision})
 if noDelete.Code!=409 {t.Fatalf("pending Patch conversation was deleted: %d",noDelete.Code)}
 if _,err:=store.Get(id,"local");err!=nil {t.Fatal("failed delete damaged the session")}
 decision:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,endpoint+"/tools/"+x.ToolCalls[0].CallID+"/decision",map[string]any{
  "action":"reject","expected_revision":x.Revision,
 })
 if decision.Code!=200 {t.Fatalf("reject failed: %d %s",decision.Code,decision.Body)}
 x,err=store.Get(id,"local")
 if err!=nil {t.Fatal(err)}
 stale:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodDelete,endpoint,map[string]any{"expected_revision":x.Revision-1})
 if stale.Code!=409 {t.Fatalf("stale delete accepted: %d",stale.Code)}
 deleted:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodDelete,endpoint,map[string]any{"expected_revision":x.Revision})
 if deleted.Code!=200||!strings.Contains(deleted.Body.String(),`"deleted":true`) {
  t.Fatalf("conversation delete failed: %d %s",deleted.Code,deleted.Body)
 }
 if _,err:=store.Get(id,"local");!errors.Is(err,agentchat.ErrNotFound) {
  t.Fatalf("deleted conversation remains available: %v",err)
 }
}

func TestAgentAutoCollectionOffBlocksReadAndReturnsPermissionDiagnostic(t *testing.T) {
	s,id:=newAgentConversationFixture(t,"stateless")
	store,err:=s.agentChatStore()
	if err!=nil {t.Fatal(err)}
	x,err:=store.Get(id,"local")
	if err!=nil {t.Fatal(err)}
	disabled:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,
		"/api/agent/sessions/"+id+"/automation",
		map[string]any{"option":"collection","enabled":false,"expected_revision":x.Revision})
	if disabled.Code!=200 {t.Fatalf("disable Collection failed: %d %s",disabled.Code,disabled.Body)}
	x,err=store.Get(id,"local")
	if err!=nil {t.Fatal(err)}
	count:=0
	s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,_ []byte)(agentchat.ResponsesResult,error){
		count++
		if count==2{return agentchat.ResponsesResult{ResponseID:"read-denied",Text:"Automatic Collection is disabled"},nil};if count>2{t.Fatal("unexpected extra continuation")}
		return agentchat.ResponsesResult{ResponseID:"read-disabled",Calls:[]agentchat.FunctionCall{{
			CallID:"collect-off",Name:"taskdeck_collect_workspace",
			Arguments:`{"actions":[{"type":"ls","path":"."}]}`,
		}}},nil
	}
	resp:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,
		"/api/agent/sessions/"+id+"/messages",
		map[string]any{"message":"inspect the project files","confirm_external":true,"expected_revision":x.Revision})
	if resp.Code!=200 || count!=2 || !strings.Contains(resp.Body.String(),"Automatic Collection is disabled") {
		t.Fatalf("read-only opt-out not enforced: %d %s calls=%d",resp.Code,resp.Body,count)
	}
	y,err:=store.Get(id,"local")
	if err!=nil||y.Status!="completed"||len(y.ToolCalls)!=0 {
		t.Fatalf("disabled Collection caused tool execution: %+v %v",y,err)
	}
}

func TestAgentPersistentAutoSendDeliversOnceWithoutExpiration(t *testing.T) {
	s,id,_:=agentPendingCallFixture(t,true)
	store,err:=s.agentChatStore()
	if err!=nil {t.Fatal(err)}
	x,err:=store.Get(id,"local")
	if err!=nil {t.Fatal(err)}
	enabled:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,
		"/api/agent/sessions/"+id+"/automation",
		map[string]any{"option":"feedback","enabled":true,
			"confirm_external":true,"expected_revision":x.Revision})
	if enabled.Code!=200 {t.Fatalf("enable persistent feedback failed: %d %s",enabled.Code,enabled.Body)}
	x,err=store.Get(id,"local")
	if err!=nil {t.Fatal(err)}
	x.ToolCalls[0].Status="done"
	x.ToolCalls[0].Result=`{"status":"PASS","rc":0}`
	x,err=store.Save(x,x.Revision)
	if err!=nil {t.Fatal(err)}
	count:=0
	s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,_ []byte)(agentchat.ResponsesResult,error) {
		count++
		return agentchat.ResponsesResult{ResponseID:"feedback",Text:"Acknowledged native Patch PASS."},nil
	}
	s.runAgentAutoFeedback(context.Background())
	y,err:=store.Get(id,"local")
	if err!=nil||count!=1||!y.ToolCalls[0].FeedbackSent {
		t.Fatalf("persistent Auto-send failed: %+v %d %v",y.ToolCalls,count,err)
	}
	s.runAgentAutoFeedback(context.Background())
	if count!=1 {t.Fatal("persistent Auto-send retried acknowledged result")}
}

// A same-generation journal write must not erase explicit Auto-send consent
// or resurrect it after revocation. A legacy enable must not shorten consent.
func TestAgentFeedbackPreferenceSurvivesJournalProjectionAndLegacyEnable(t *testing.T) {
 s,id,_:=agentPendingCallFixture(t,true)
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 x,err=store.UpdateAutomation(id,"local",s.Workspace,x.Revision,"feedback",true,"");if err!=nil{t.Fatal(err)}
 x.AutoFeedback=false;x.AutoFeedbackPersistent=false;x.AutoFeedbackUntil=nil
 x.ToolCalls[0].Status="done";x.ToolCalls[0].Result=`{"status":"PASS","rc":0}`
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 if !x.AutoFeedback||!x.AutoFeedbackPersistent{t.Fatal("journal lost explicitly enabled feedback")}
 until:=time.Now().UTC().Add(time.Minute)
 x,err=store.UpdateLegacyAutoFeedback(id,"local",s.Workspace,x.Revision,true,&until);if err!=nil{t.Fatal(err)}
 if !x.AutoFeedback||!x.AutoFeedbackPersistent||x.AutoFeedbackUntil!=nil{t.Fatal("legacy enable downgraded persistent feedback")}
 calls:=0
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,_ []byte)(agentchat.ResponsesResult,error){calls++;return agentchat.ResponsesResult{ResponseID:"feedback-preserved",Text:"Acknowledged"},nil}
 s.runAgentAutoFeedback(context.Background());s.runAgentAutoFeedback(context.Background())
 x,err=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if calls!=1||!x.ToolCalls[0].FeedbackSent{t.Fatal("verified receipt was not delivered exactly once")}
 x,err=store.UpdateAutomation(id,"local",s.Workspace,x.Revision,"feedback",false,"");if err!=nil{t.Fatal(err)}
 x.AutoFeedback=true;x.AutoFeedbackPersistent=true
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 if x.AutoFeedback||x.AutoFeedbackPersistent{t.Fatal("journal resurrected revoked feedback consent")}
}

func TestAgentDeleteAfterFinalPatchWithoutSendingAIResult(t *testing.T){
	s,id,_:=agentPendingCallFixture(t,true)
	store,err:=s.agentChatStore()
	if err!=nil {t.Fatal(err)}
	x,err:=store.Get(id,"local")
	if err!=nil {t.Fatal(err)}
	x.ToolCalls[0].Status="done"
	x.ToolCalls[0].Result=`{"status":"PASS","rc":0}`
	if x.Status!="waiting_tool" {t.Fatalf("fixture status unexpected: %s",x.Status)}
	x,err=store.Save(x,x.Revision)
	if err!=nil {t.Fatal(err)}
	if agentchat.HasUnresolvedWork(x){t.Fatal("verified final native work is not unresolved")}
	list:=invokeAI(t,s.agentChatSessionsAPI,http.MethodGet,"/api/agent/sessions",nil)
	if list.Code!=200||!strings.Contains(list.Body.String(),`"unresolved":false`){
		t.Fatalf("conversation list did not expose final-state deletability: %d %s",list.Code,list.Body)
	}
	r:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodDelete,"/api/agent/sessions/"+id,
		map[string]any{"expected_revision":x.Revision})
	if r.Code!=200 {t.Fatalf("finished Patch conversation should be removable: %d %s",r.Code,r.Body)}
}


func TestAgentAutomationAndRetryCanChangeWhileTurnLocked(t *testing.T){
 s,id:=newAgentConversationFixture(t,"stateless")
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 stale,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 stale.Status="requesting_ai"
 stale,err=store.Save(stale,stale.Revision);if err!=nil{t.Fatal(err)}
 release,ok:=lockAgentTurn(s.Workspace,"local",id)
 if !ok{t.Fatal("failed to hold active turn")}
 defer release()
 for _,option:=range []string{"patch","collection","feedback","continue"}{
  w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/automation",map[string]any{
   "option":option,"enabled":option!="collection","expected_revision":stale.Revision,"confirm_external":true,"confirm_execution":true})
  if w.Code!=200{t.Fatalf("%s rejected during active turn: %d %s",option,w.Code,w.Body)}
 }
 w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/retry",map[string]any{"mode":"unlimited","expected_revision":stale.Revision,"confirm_external":true})
 if w.Code!=200{t.Fatalf("retry rejected during active turn: %d %s",w.Code,w.Body)}
 current,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if current.Revision!=stale.Revision||current.AutomationRevision!=stale.AutomationRevision+5{t.Fatal("metadata invalidated turn CAS")}
 stale.Status="completed"
 stale.History=append(stale.History,agentchat.HistoryItem{Type:"assistant",Content:"completed response"})
 saved,err:=store.Save(stale,stale.Revision);if err!=nil{t.Fatal(err)}
 if !saved.AutoPatch||saved.AutoCollection==nil||*saved.AutoCollection||!saved.AutoFeedback||!saved.AutoFeedbackPersistent||!saved.AutoContinueText||saved.RetryMode!=agentchat.RetryUnlimited||saved.AutomationRevision!=current.AutomationRevision{
  t.Fatal("active turn overwrote newer Automation settings")
 }
 if saved.Status!="completed"||saved.History[len(saved.History)-1].Content!="completed response"{t.Fatal("metadata update lost response")}
}


// A provider callback represents a Thinking request whose turn lease is held.
// Turning Collection OFF must prevent a newly proposed native read without
// cancelling the already completed provider response or corrupting its CAS.
func TestAgentAutomationCollectionRevokedDuringProviderRequest(t *testing.T){
 s,id:=newAgentConversationFixture(t,"stateless")
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 calls,reads:=0,0
 s.AgentCollectionCall=func(_ string,_ patchtool.ProjectIdentity,_ []byte)string{
  reads++
  return `{"results":[{"type":"ls","entries":[]}]}`
 }
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,_ []byte)(agentchat.ResponsesResult,error){
  calls++
  if calls==2{return agentchat.ResponsesResult{ResponseID:"read-denied",Text:"Automatic Collection is disabled"},nil}
  if calls>2{t.Fatalf("unexpected provider call %d",calls)}
  current,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
  w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/automation",map[string]any{
   "option":"collection","enabled":false,"expected_revision":current.Revision})
  if w.Code!=200{t.Fatalf("toggle while thinking failed: %d %s",w.Code,w.Body)}
  return agentchat.ResponsesResult{ResponseID:"read-after-toggle",Calls:[]agentchat.FunctionCall{{
   CallID:"disabled-read",Name:"taskdeck_collect_workspace",Arguments:`{"actions":[{"type":"ls","path":"."}]}`,
  }}},nil
 }
 w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/messages",map[string]any{
  "message":"Inspect project files","confirm_external":true,"expected_revision":x.Revision})
 if w.Code!=200||calls!=2||reads!=0||!strings.Contains(w.Body.String(),"Automatic Collection is disabled"){t.Fatalf("revoked read executed or denial feedback was lost: HTTP=%d calls=%d reads=%d body=%s",w.Code,calls,reads,w.Body)}
 done,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if done.AutoCollection==nil||*done.AutoCollection||done.Status!="completed"{t.Fatal("live preference or final response lost")}
}

func TestAgentHistoricalRunDoesNotOwnNewLegacyPatch(t *testing.T) {
 s,id,_:=agentPendingCallFixture(t,true)
 store,err:=s.agentChatStore()
 if err!=nil {t.Fatal(err)}
 x,err:=store.Get(id,"local")
 if err!=nil {t.Fatal(err)}
 call:=x.ToolCalls[0]
 // Earlier failed Run Manager response (e.g. after switching models).
 old:=agentrun.Record{Status:agentrun.Failed}
 if !agentLegacyPatchWithRunHistory(x,[]agentrun.Record{old},call.CallID) {
  t.Fatal("historical terminal run incorrectly owns the new legacy proposal")
 }
 old.Status=agentrun.Running
 if agentLegacyPatchWithRunHistory(x,[]agentrun.Record{old},call.CallID) {
  t.Fatal("active provider-bound run must prevent legacy dispatch")
 }
 old.Status=agentrun.Failed
 old.History=[]agentchat.HistoryItem{{Type:"function_call",CallID:"old-unresolved",Name:"taskdeck_submit_patch"}}
 if agentLegacyPatchWithRunHistory(x,[]agentrun.Record{old},call.CallID) {
  t.Fatal("unresolved old run must prevent legacy dispatch")
 }
 old.History=nil
 x.ToolCalls[0].AgentRunID="run-bound"
 if agentLegacyPatchWithRunHistory(x,[]agentrun.Record{old},call.CallID) {
  t.Fatal("run-owned call cannot use the legacy scheduler")
 }
 x.ToolCalls[0].AgentRunID=""
 x.ToolCalls[0].ArgumentsSHA256="wrong"
 if agentLegacyPatchWithRunHistory(x,[]agentrun.Record{old},call.CallID) {
  t.Fatal("mismatched arguments must not be dispatched")
 }
}

func TestAgentAutoPatchAdmissionBlocksActiveProviderOrNativeWork(t *testing.T) {
 s,id,_:=agentPendingCallFixture(t,true)
 store,err:=s.agentChatStore()
 if err!=nil {t.Fatal(err)}
 x,err:=store.Get(id,"local")
 if err!=nil {t.Fatal(err)}
 x.AutoPatch=true
 if _,ok:=agentAutoPatchCandidate(x);!ok {t.Fatal("fresh pending Patch must be eligible")}
 x.ProviderRun=&agentchat.ProviderRun{Phase:"unknown"}
 if _,ok:=agentAutoPatchCandidate(x);ok {t.Fatal("ambiguous provider work cannot be bypassed")}
 x.ProviderRun=nil
 x.ToolCalls=append(x.ToolCalls,agentchat.ToolCallRecord{CallID:"other",Status:"running"})
 if _,ok:=agentAutoPatchCandidate(x);ok {t.Fatal("later in-flight native record must prevent dispatch")}
}

func TestAgentAutoPatchExpiredApprovalBecomesDefiniteRejection(t *testing.T) {
 s,id,_:=agentPendingCallFixture(t,true)
 store,err:=s.agentChatStore()
 if err!=nil {t.Fatal(err)}
 x,err:=store.Get(id,"local")
 if err!=nil {t.Fatal(err)}
 x.AutoPatch=true
 expired:=time.Now().UTC().Add(-time.Minute)
 x.ToolCalls[0].ApprovalExpiresAt=&expired
 if _,err=store.Save(x,x.Revision);err!=nil {t.Fatal(err)}
 s.runAgentAutoFeedback(context.Background())
 y,err:=store.Get(id,"local")
 if err!=nil {t.Fatal(err)}
 if y.Status!="tool_rejected"||y.ToolCalls[0].Status!="rejected"||
  !agentPatchHasNoNativeAttempt(y.ToolCalls[0])||!strings.Contains(y.ToolCalls[0].Result,"PATCH_APPROVAL_STALE"){
  t.Fatalf("expired proposal did not produce a definite rejection: %+v",y.ToolCalls[0])
 }
}

func TestAgentAutoPatchInvalidContractBecomesDefiniteRejection(t *testing.T) {
 s,id,_:=agentPendingCallFixture(t,false)
 store,err:=s.agentChatStore()
 if err!=nil {t.Fatal(err)}
 x,err:=store.Get(id,"local")
 if err!=nil {t.Fatal(err)}
 x.AutoPatch=true
 if _,err=store.Save(x,x.Revision);err!=nil {t.Fatal(err)}
 s.runAgentAutoFeedback(context.Background())
 y,err:=store.Get(id,"local")
 if err!=nil {t.Fatal(err)}
 if y.Status!="tool_rejected"||y.ToolCalls[0].Status!="rejected"||
  !agentPatchHasNoNativeAttempt(y.ToolCalls[0])||!strings.Contains(y.ToolCalls[0].Result,"INVALID_PATCH_ARGUMENTS"){
  t.Fatalf("invalid contract did not produce a definite rejection: %+v",y.ToolCalls[0])
 }
}

func TestAgentPendingAutoPatchBlockIsDurableAndIdempotent(t *testing.T) {
 s,id,_:=agentPendingCallFixture(t,true)
 store,err:=s.agentChatStore()
 if err!=nil {t.Fatal(err)}
 x,err:=store.Get(id,"local")
 if err!=nil {t.Fatal(err)}
 callID:=x.ToolCalls[0].CallID
 s.notePendingAutoPatchBlock(store,id,callID,"http_409")
 y,err:=store.Get(id,"local")
 if err!=nil {t.Fatal(err)}
 if y.ToolCalls[0].Status!="pending"||y.Events[len(y.Events)-1].Detail!="http_409" {
  t.Fatal("pending refusal not durably recorded")
 }
 s.notePendingAutoPatchBlock(store,id,callID,"http_409")
 z,err:=store.Get(id,"local")
 if err!=nil||z.Revision!=y.Revision {t.Fatal("same refusal must not churn the journal")}
}


// A browser reload only lists/reads sessions. Both values must survive
// independent Store instances and repeated GETs without a new owner grant.
func TestAgentStandalonePreferenceSurvivesReload(t *testing.T) {
 s,id:=newAgentConversationFixture(t,"stateless")
 path:="/api/agent/sessions/"+id
 for _,enabled:=range []bool{true,false,true} {
  store,err:=s.agentChatStore()
  if err!=nil{t.Fatal(err)}
  x,err:=store.Get(id,"local")
  if err!=nil{t.Fatal(err)}
  w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,path+"/automation",map[string]any{
   "option":"continue","enabled":enabled,"expected_revision":x.Revision,"confirm_external":enabled,
  })
  if w.Code!=200{t.Fatalf("save preference: %d %s",w.Code,w.Body)}
  for i:=0;i<3;i++{
   list:=invokeAI(t,s.agentChatSessionsAPI,http.MethodGet,"/api/agent/sessions",nil)
   if list.Code!=200{t.Fatalf("reload list: %d %s",list.Code,list.Body)}
   got:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodGet,path,nil)
   if got.Code!=200{t.Fatalf("reload session: %d %s",got.Code,got.Body)}
   var response struct{Session agentchat.Session `json:"session"`}
   if err=json.Unmarshal(got.Body.Bytes(),&response);err!=nil{t.Fatal(err)}
   if response.Session.ID!=id||response.Session.AutoContinueText!=enabled||response.Session.Revision!=x.Revision{
    t.Fatalf("reload lost saved preference: want %v got %v",enabled,response.Session.AutoContinueText)
   }
   reopened,e:=s.agentChatStore()
   if e!=nil{t.Fatal(e)}
   persisted,e:=reopened.Get(id,"local")
   if e!=nil{t.Fatal(e)}
   if persisted.AutoContinueText!=enabled||persisted.AutomationRevision!=response.Session.AutomationRevision{
    t.Fatal("stored preference differs from reload API")
   }
  }
 }
}

 // No implicit migration, no cross-conversation grant, and no Patch authority.
func TestAgentCollectCommandAutomationIndependent(t *testing.T) {
 s,id:=newAgentConversationFixture(t,"stateless")
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 path:="/api/agent/sessions/"+id+"/automation"
 set:=func(option string,enabled,confirm bool,want int){
  t.Helper()
  res:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,path,map[string]any{"option":option,"enabled":enabled,"confirm_execution":confirm,"expected_revision":x.Revision})
  if res.Code!=want{t.Fatalf("%s %d: %s",option,res.Code,res.Body)}
  x,err=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 }
 set("patch",true,true,200)
 if x.AutoExecuteCollection{t.Fatal("Patch granted COLLECT commands")}
 set("collect_execute",true,false,403)
 set("patch",false,false,200)
 stale:=x
 set("collect_execute",true,true,200)
 if !x.AutoExecuteCollection||x.AutoPatch{t.Fatal("COLLECT grant affected Patch")}
 stale.RefreshAutomation(x)
 if !stale.AutoExecuteCollection||stale.AutoPatch{t.Fatal("stale active turn lost independent command consent")}
 other,err:=store.Get(createAgentSessionWithSameFixture(t,s),"local")
 if err!=nil||other.AutoExecuteCollection{t.Fatal("command grant leaked")}
 set("collect_execute",false,false,200)
 if x.AutoExecuteCollection||x.AutoPatch{t.Fatal("revoke failed")}
}

func TestAgentHistoricalRunDoesNotOwnNewLegacyUCE(t *testing.T) {
 t.Setenv("TASKDECK_EDIT_MODE","uce")
 for _,tc:=range []struct{name,args,status string}{
  {"normalized proposal",`{"e":"c \"new.go\"\n+package p"}`,"pending"},
  {"raw syntax denial",`{"e":"?"}`,"rejected"},
 }{
  t.Run(tc.name,func(t *testing.T){
   x:=agentchat.Session{Owner:"local",AutoPatch:true,AutoFeedback:true,AutoFeedbackPersistent:true,RetryMode:agentchat.RetryUnlimited}
   appendAgentProviderResult(&x,agentchat.ResponsesResult{ResponseID:"new-turn",Calls:[]agentchat.FunctionCall{{CallID:"new-uce",Name:"taskdeck_edit",Arguments:tc.args}}},true)
   x.ProviderRun=&agentchat.ProviderRun{Phase:"completed"}
   if len(x.ToolCalls)!=1||x.ToolCalls[0].Status!=tc.status{t.Fatalf("wrong UCE fixture: %+v",x.ToolCalls)}
   old:=agentrun.Record{Status:agentrun.Completed}
   allow:=func(y agentchat.Session,r agentrun.Record)bool{return agentLegacyPatchWithRunHistory(y,[]agentrun.Record{r},"new-uce")}
   if !allow(x,old){t.Fatal("terminal historical run incorrectly owns independent UCE")}
   if tc.status=="pending"{
    if _,ok:=agentAutoPatchCandidate(x);!ok{t.Fatal("normalized UCE not eligible for approval")}
   }else{
    if _,ok:=agentAutoFeedbackCandidate(x);!ok{t.Fatal("raw UCE denial not eligible for feedback")}
   }
   active:=old;active.Status=agentrun.Running
   if allow(x,active){t.Fatal("active run ownership bypassed")}
   unresolved:=old;unresolved.History=[]agentchat.HistoryItem{{Type:"function_call",CallID:"old",Name:"taskdeck_edit"}}
   if allow(x,unresolved){t.Fatal("unresolved old run bypassed")}
   collision:=old;collision.History=[]agentchat.HistoryItem{{Type:"function_call",CallID:"new-uce",Name:"taskdeck_edit"},{Type:"function_call_output",CallID:"new-uce",Content:"{}"}}
   if allow(x,collision){t.Fatal("run-owned call identity reused")}
   original:=x.ToolCalls[0]
   x.ToolCalls[0].AgentRunID="old-run"
   if allow(x,old){t.Fatal("run-bound record admitted")}
   x.ToolCalls[0]=original;x.ToolCalls[0].ArgumentsSHA256=strings.Repeat("a",64)
   if allow(x,old){t.Fatal("mismatched wire hash admitted")}
   x.ToolCalls[0]=original
   if tc.status=="rejected"{
    x.ToolCalls[0].Result=agentRejectedPatchFeedback("USER_REJECTED","owner refused",false)
    if allow(x,old){t.Fatal("owner refusal admitted as machine repair")}
    x.ToolCalls[0]=original;x.ToolCalls[0].QueuePath="unexpected-native-queue"
    if allow(x,old){t.Fatal("native attempt admitted as raw denial")}
    x.ToolCalls[0]=original;x.ToolCalls[0].FeedbackStatus="unknown"
    if allow(x,old){t.Fatal("uncertain delivery admitted")}
   }
   x.ToolCalls[0]=original
   x.History[len(x.History)-1].OriginRunID="old-run"
   if allow(x,old){t.Fatal("run-owned history admitted")}
  })
 }
}

func TestAgentSourceMaskingManualPreferenceAndAdmission(t *testing.T){
 s,id:=newAgentConversationFixture(t,"stateless")
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 if s.agentSourceMaskDisabled("local",id){t.Fatal("source masking must default ON")}
 path:="/api/agent/sessions/"+id+"/automation"
 toggle:=func(enabled,consent bool)int{
  return invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,path,map[string]any{"option":"mask_sensitive_data","enabled":enabled,"confirm_external":consent,"expected_revision":x.Revision}).Code
 }
 if toggle(false,false)!=403||s.agentSourceMaskDisabled("local",id){t.Fatal("unconfirmed opt-out admitted")}
 if toggle(false,true)!=200||!s.agentSourceMaskDisabled("local",id){t.Fatal("owner opt-out not active")}
 if s.agentSourceMaskDisabled("other",id)||s.agentSourceMaskDisabled("local",createAgentSessionWithSameFixture(t,s)){t.Fatal("opt-out escaped conversation or owner")}
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 if !s.agentSourceMaskDisabled("local",id){t.Fatal("stale journal save lost owner opt-out")}
 if !agentSourceOnlyCollection([]byte(`{"actions":[{"type":"range","path":"test_example.py","start_line":1,"end_line":2}]}`))||agentSourceOnlyCollection([]byte(`{"actions":[{"type":"range"},{"type":"command"}]}`)){t.Fatal("incorrect source-only classification")}
 if _,err=agentchat.ParseAutomationPermission(`{"permissions":["mask_sensitive_data"],"reason":"fixture"}`);err==nil{t.Fatal("model can request masking permission")}
 if toggle(true,false)!=200||s.agentSourceMaskDisabled("local",id){t.Fatal("owner could not restore protection")}
}
