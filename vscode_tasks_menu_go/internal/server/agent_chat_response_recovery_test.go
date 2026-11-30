package server

import (
 "context"
 "reflect"
 "strings"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

func receivedResponseRecoveryFixture(t *testing.T)(*Server,*agentchat.Store,agentchat.Session,agentchat.Session){
 t.Helper()
 s,id:=newAgentConversationFixture(t,"stateless")
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 now:=time.Now().UTC().Add(-time.Minute)
 x.Status="requesting_ai"
 x.RetryMode=agentchat.RetryUnlimited
 x.ProviderRun=&agentchat.ProviderRun{ID:"r-response-test",Kind:"message",Phase:"sending",
  PayloadSHA256:agentchat.ProviderPayloadDigest([]byte("original exact request")),CreatedAt:now,UpdatedAt:now}
 x.History=append(x.History,agentchat.HistoryItem{Type:"user",Content:"original task"},
  agentchat.HistoryItem{Type:"function_call",CallID:"checkpoint-read",Name:"taskdeck_collect_workspace",Arguments:`{"actions":[{"type":"file","path":"src/a.go"}]}`},
  agentchat.HistoryItem{Type:"function_call_output",CallID:"checkpoint-read",Content:`{"status":"INCOMPLETE","excerpt":"bằng chứng giả lập"}`})
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 candidate:=x
 run:=*x.ProviderRun
 candidate.ProviderRun=&run
 candidate.History=append(append([]agentchat.HistoryItem(nil),x.History...),agentchat.HistoryItem{Type:"assistant",Content:"Exact received response: tiếng Việt 🔍"})
 candidate.Events=append([]agentchat.SessionEvent(nil),x.Events...)
 candidate.Status="completed"
 markAgentProviderOutcome(&candidate,"completed")
 candidate.AppendEvent("turn_finished","completed","","")
 return s,store,x,candidate
}

func TestReceivedProviderResponseCheckpointRecoversWithoutReplay(t *testing.T){
 s,store,base,candidate:=receivedResponseRecoveryFixture(t)
 calls:=0
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,_ []byte)(agentchat.ResponsesResult,error){
  calls++;t.Fatal("response recovery attempted provider egress");return agentchat.ResponsesResult{},nil
 }
 s.AgentCollectionCall=func(_ string,_ patchtool.ProjectIdentity,_ []byte)string{t.Fatal("response recovery replayed native Collection");return ""}
 if err:=store.StageProviderResponse(candidate);err!=nil{t.Fatal(err)}
 // An unrelated owner must not consume or commit the staged response.
 if _,found,err:=store.RecoverProviderResponse(base.ID,"other-owner");err==nil||found{t.Fatal("foreign owner recovered response checkpoint")}
 unchanged,err:=store.Get(base.ID,"local");if err!=nil||unchanged.Revision!=base.Revision||!reflect.DeepEqual(unchanged.History,base.History){t.Fatal("foreign recovery changed journal")}
 // Simulate a crash after checkpoint fsync and before primary journal Save.
 // An active lease must still prevent another worker from taking ownership.
 release,ok:=lockAgentTurn(s.Workspace,"local",base.ID);if !ok{t.Fatal("turn lease")}
 s.agentReconcileOneStartupSession(context.Background(),store,base.ID)
 got,err:=store.Get(base.ID,"local")
 release()
 if err!=nil||got.Revision!=base.Revision||got.Status!="requesting_ai"{t.Fatalf("live lease was overwritten: %v",err)}
 // Reopen the same private store to emulate restart.
 reopened,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 s.agentReconcileOneStartupSession(context.Background(),reopened,base.ID)
 got,err=reopened.Get(base.ID,"local");if err!=nil{t.Fatal(err)}
 if got.Revision!=base.Revision+1||got.Status!="completed"||got.ProviderRun==nil||got.ProviderRun.Phase!="completed"||
  !reflect.DeepEqual(got.History,candidate.History){
  t.Fatal("exact local response was not committed once")
 }
 s.agentReconcileOneStartupSession(context.Background(),reopened,base.ID)
 again,err:=reopened.Get(base.ID,"local");if err!=nil||again.Revision!=got.Revision||calls!=0{t.Fatal("recovery was not idempotent")}
}

// Simulate a persisted cancellation after staging, without invoking the Stop API.
func TestReceivedProviderResponseCheckpointDoesNotOverrideCancelledJournal(t *testing.T) {
 s,store,base,candidate:=receivedResponseRecoveryFixture(t)
 if err:=store.StageProviderResponse(candidate);err!=nil{t.Fatal(err)}
 base.Status="cancelled"
 cancelled,err:=store.Save(base,base.Revision);if err!=nil{t.Fatal(err)}
 if _,found,err:=store.RecoverProviderResponse(base.ID,"local");err!=nil||found{t.Fatalf("cancelled response recovered: found=%v err=%v",found,err)}
 s.agentReconcileOneStartupSession(context.Background(),store,base.ID)
 got,err:=store.Get(base.ID,"local");if err!=nil{t.Fatal(err)}
 if got.Revision!=cancelled.Revision||got.Status!="cancelled"||!reflect.DeepEqual(got.History,cancelled.History){t.Fatal("recovery changed cancelled journal")}
}

// Model a detached registered request: Stop persists cancellation before recovery.
func TestReceivedProviderResponseCheckpointAfterStopAPI(t *testing.T) {
 s,store,base,candidate:=receivedResponseRecoveryFixture(t)
 if err:=store.StageProviderResponse(candidate);err!=nil{t.Fatal(err)}
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 release:=registerAgentRequest(agentRequestKey(s.Workspace,"local",base.ID),cancel);defer release()
 w:=invokeAI(t,s.agentChatSessionItemAPI,"POST","/api/agent/sessions/"+base.ID+"/cancel",map[string]any{})
 if w.Code!=200||ctx.Err()!=context.Canceled{t.Fatalf("Stop did not cancel registered request: %d",w.Code)}
 stopped,err:=store.Get(base.ID,"local");if err!=nil{t.Fatal(err)}
 if stopped.Status!="cancelled"||!reflect.DeepEqual(stopped.History,base.History){t.Fatal("Stop failed to preserve history")}
 if _,found,err:=store.RecoverProviderResponse(base.ID,"local");err!=nil||found{t.Fatalf("stopped checkpoint recovered: found=%v err=%v",found,err)}
 s.agentReconcileOneStartupSession(context.Background(),store,base.ID)
 after,err:=store.Get(base.ID,"local");if err!=nil||after.Revision!=stopped.Revision||after.Status!="cancelled"||!reflect.DeepEqual(after.History,stopped.History){t.Fatal("startup changed stopped journal")}
}

// A live turn retains its lease when Stop cancels its registered context.
// The worker's eventual cancellation save is modeled, not run concurrently.
func TestReceivedProviderResponseStopWhileTurnLeaseHeld(t *testing.T) {
 s,store,base,candidate:=receivedResponseRecoveryFixture(t)
 if err:=store.StageProviderResponse(candidate);err!=nil{t.Fatal(err)}
 unlock,ok:=lockAgentTurn(s.Workspace,"local",base.ID);if !ok{t.Fatal("turn lease unavailable")}
 defer unlock()
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 release:=registerAgentRequest(agentRequestKey(s.Workspace,"local",base.ID),cancel);defer release()
 w:=invokeAI(t,s.agentChatSessionItemAPI,"POST","/api/agent/sessions/"+base.ID+"/cancel",map[string]any{})
 if w.Code!=200||ctx.Err()!=context.Canceled{t.Fatalf("Stop failed: HTTP=%d",w.Code)}
 s.agentReconcileOneStartupSession(context.Background(),store,base.ID)
 current,err:=store.Get(base.ID,"local");if err!=nil{t.Fatal(err)}
 if current.Revision!=base.Revision||current.Status!="requesting_ai"||!reflect.DeepEqual(current.History,base.History){t.Fatal("Stop or startup overwrote leased worker journal")}
 current.Status="cancelled"
 stopped,err:=store.Save(current,current.Revision);if err!=nil{t.Fatal(err)}
 if _,found,err:=store.RecoverProviderResponse(base.ID,"local");err!=nil||found{t.Fatalf("cancelled checkpoint recovered: found=%v err=%v",found,err)}
 after,err:=store.Get(base.ID,"local");if err!=nil||after.Revision!=stopped.Revision||after.Status!="cancelled"||!reflect.DeepEqual(after.History,base.History){t.Fatal("staged response replaced cancelled journal")}
}

func TestReceivedProviderResponseNormalSavePreservesAutomation(t *testing.T){
 s,store,base,candidate:=receivedResponseRecoveryFixture(t)
 if _,err:=store.UpdateAutomation(base.ID,"local",base.Workspace,base.Revision,"continue",true,"");err!=nil{t.Fatal(err)}
 saved,err:=s.saveAgentReceivedResponse(store,candidate)
 if err!=nil{t.Fatal(err)}
 if !saved.AutoContinueText||saved.Status!="completed"||saved.Revision!=base.Revision+1{t.Fatal("response save lost owner preference")}
 if _,found,err:=store.RecoverProviderResponse(base.ID,"local");err!=nil||found{t.Fatal("completed response eligible for duplicate recovery")}
}

func TestReceivedProviderResponseInvalidProjectionClosesWithoutThinkingForever(t *testing.T){
 s,store,base,candidate:=receivedResponseRecoveryFixture(t)
 // A response that cannot pass canonical validation must never become an
 // executable tool proposal, even when it has a valid checkpoint checksum.
 candidate.History=append(candidate.History,agentchat.HistoryItem{Type:"function_call_output",CallID:"orphan",Content:"unverified"})
 if _,err:=s.saveAgentReceivedResponse(store,candidate);err==nil{t.Fatal("invalid response was committed")}
 if !s.recoverAgentReceivedResponseOne(context.Background(),store,base.ID){t.Fatal("abandoned response was not handled")}
 got,err:=store.Get(base.ID,"local");if err!=nil{t.Fatal(err)}
 if got.Status!="failed"||got.ProviderRun==nil||got.ProviderRun.Phase!="unknown"||!reflect.DeepEqual(got.History,base.History){t.Fatal("invalid response was exposed or left Thinking or saved history changed")}
 if got.Events[len(got.Events)-1].Detail!="provider_response_save_failed"{t.Fatal("missing precise local save failure marker")}
}

func TestReceivedProviderResponseLegacyOrphanWithNoBodyCloses(t *testing.T){
 s,store,base,_:=receivedResponseRecoveryFixture(t)
 // An old installation may have received HTTP 200 but not saved the body.
 // No checkpoint means no recovery of text and no permission to replay.
 if !agentAutoFeedbackNeedsWork(base){t.Fatal("stale sending marker not scheduled")}
 if !s.recoverAgentReceivedResponseOne(context.Background(),store,base.ID){t.Fatal("orphan not handled")}
 got,err:=store.Get(base.ID,"local");if err!=nil{t.Fatal(err)}
 if got.Status!="failed"||got.ProviderRun==nil||got.ProviderRun.Phase!="unknown"||!reflect.DeepEqual(got.History,base.History){t.Fatal("orphan was not safely closed or saved history changed")}
 if !strings.Contains(got.Events[len(got.Events)-1].Detail,"orphaned_provider_run"){t.Fatal("missing recovery event")}
}
