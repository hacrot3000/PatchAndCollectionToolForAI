package server

import (
 "context"
 "encoding/json"
 "net/http"
 "strings"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

func TestAgentProviderRetryRecordsEveryAttemptBeforeProviderIOAndShowsReadOnlyAudit(t *testing.T){
 s,id:=newAgentConversationFixture(t,"stateless")
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 payload:=[]byte(`{"model":"m","input":"immutable provider bytes"}`)
 now:=time.Now().UTC()
 x.Status="requesting_ai"
 x.RetryMode=agentchat.RetryLimited
 x.ProviderRun=&agentchat.ProviderRun{
  ID:"r-session-unique",Kind:"message",Phase:"sending",
  PayloadSHA256:agentchat.ProviderPayloadDigest(payload),
  ProviderFingerprint:"real-provider-config",CreatedAt:now,UpdatedAt:now,
 }
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 delay:=agentRetryDelay;agentRetryDelay=time.Millisecond
 defer func(){agentRetryDelay=delay}()
 calls:=0
 s.AgentChatCall=func(ctx context.Context,p agentchat.ProviderConfig,key string,body []byte)(
  agentchat.ResponsesResult,error,
 ){
  calls++
  if key!="test-key"||string(body)!=string(payload){t.Fatal("provider payload changed across retry")}
  // The private sidecar MUST be durably committed before the mock gets
  // control, and the attempt IDs must be unique for all three calls.
  audit,e:=store.ProviderAttempts(id,"local")
  if e!=nil||audit==nil||audit.Total!=uint64(calls)||
   len(audit.Attempts)!=calls||audit.Attempts[calls-1].Attempt!=uint64(calls)||
   !audit.Attempts[calls-1].HeaderConfigured{
   t.Fatalf("attempt %d crossed network without private ledger: %v %+v",calls,e,audit)
  }
  if calls<3{
   return agentchat.ResponsesResult{},&agentchat.ProviderError{
    Code:"HTTP_503",HTTPStatus:503,Retryable:true,
   }
  }
  return agentchat.ResponsesResult{Text:"One verified provider response"},nil
 }
 provider:=agentchat.ProviderConfig{
  ID:"openai",Name:"OpenAI API",APIType:"responses",BaseURL:"https://api.openai.com/v1",
  Models:[]agentchat.ModelConfig{{ID:"m",Name:"Test model"}},
 }
 result,err,_:=s.agentChatCallForOwner(context.Background(),"local",id,provider,"test-key",payload)
 if err!=nil||calls!=3||result.Text!="One verified provider response"{
  t.Fatalf("provider retry result unexpected: calls=%d %v",calls,err)
 }
 w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodGet,
  "/api/agent/sessions/"+id,nil)
 if w.Code!=http.StatusOK{t.Fatalf("GET conversation failed: %d %s",w.Code,w.Body)}
 var info struct{
  ProviderAttempts *agentchat.ProviderAttemptAudit `json:"provider_attempts"`
  ProviderAttemptsIntegrityError bool `json:"provider_attempts_integrity_error"`
 }
 if err=json.Unmarshal(w.Body.Bytes(),&info);err!=nil{t.Fatal(err)}
 if info.ProviderAttemptsIntegrityError||info.ProviderAttempts==nil||
  info.ProviderAttempts.Total!=3||len(info.ProviderAttempts.Attempts)!=3||
  info.ProviderAttempts.RunID!=x.ProviderRun.ID{
  t.Fatalf("session GET dropped owner correlation evidence: %+v",info)
 }
 seen:=map[string]bool{}
 for _,attempt:=range info.ProviderAttempts.Attempts{
  if seen[attempt.ClientRequestID]||len(attempt.ClientRequestID)!=67||
   strings.Contains(attempt.ClientRequestID,"test-key")||
   attempt.PayloadSHA256!=agentchat.ProviderPayloadDigest(payload){
   t.Fatalf("duplicate, secret-bearing or incorrect attempt ID: %+v",attempt)
  }
  seen[attempt.ClientRequestID]=true
 }
 // After UNKNOWN on restart, provider attempts remain read-only audit
 // evidence, not an authorization to re-send the last model request.
 current,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 current.Status="failed"
 current.ProviderRun.Phase="unknown"
 current,err=store.Save(current,current.Revision);if err!=nil{t.Fatal(err)}
 s.agentReconcilePendingOnStartup(context.Background())
 if calls!=3{t.Fatal("ambiguous provider attempt was replayed after restart")}
 after,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 beforeHistory,err:=json.Marshal(current.History);if err!=nil{t.Fatal(err)}
 afterHistory,err:=json.Marshal(after.History);if err!=nil{t.Fatal(err)}
 if string(beforeHistory)!=string(afterHistory)||after.Revision!=current.Revision||after.ProviderRun==nil||after.ProviderRun.Phase!="unknown"{t.Fatal("restart changed UNKNOWN journal or history")}
 audit,err:=store.ProviderAttempts(id,"local")
 if err!=nil||audit.Total!=3{t.Fatalf("provider support audit lost on restart: %v",err)}
 if r:=agentchat.ProviderEgressReviewForSession(current);r==nil||
  r.AutomaticReplayAllowed||!r.RequiresReconciliation{
  t.Fatal("correlation ledger incorrectly changed provider replay policy")
 }
}

func TestLegacySingleHTTPRejectionReconcilesWithoutReplay(t *testing.T) {
 for _,tc:=range []struct{name,code string;want bool}{
  {"explicit_400","PROVIDER_HTTP_400:invalid_request_error",true},
  {"explicit_429","PROVIDER_HTTP_429",true},
  {"ambiguous_503","PROVIDER_HTTP_503",false},
  {"no_http_evidence","TRANSIENT_TRANSPORT_FAILURE",false},
 }{
  t.Run(tc.name,func(t *testing.T){
   s,id:=newAgentConversationFixture(t,"stateless")
   store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
   x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
   payload:=[]byte(`{"model":"m","input":"original request"}`)
   now:=time.Now().UTC().Add(-time.Second)
   x.Status="requesting_ai"
   x.ProviderRun=&agentchat.ProviderRun{ID:"legacy-rejection-run",Kind:"message",Phase:"sending",
    PayloadSHA256:agentchat.ProviderPayloadDigest(payload),ProviderFingerprint:"p",CreatedAt:now,UpdatedAt:now}
   x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
   if _,err=store.RecordProviderAttempt(id,"local",x.ProviderRun.ID,1,payload,false);err!=nil{t.Fatal(err)}
   if err=store.RecordProviderAttemptOutcome(id,"local",x.ProviderRun.ID,1,x.ProviderRun.PayloadSHA256,agentchat.AttemptHTTPRejected);err!=nil{t.Fatal(err)}
   x.Status="failed";x.ProviderRun.Phase="unknown"
   x.AppendEvent("turn_failed","failed","",tc.code)
   x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
   s.AgentChatCall=func(context.Context,agentchat.ProviderConfig,string,[]byte)(agentchat.ResponsesResult,error){
    t.Fatal("reconciliation must not call provider");return agentchat.ResponsesResult{},nil
   }
   s.agentReconcilePendingOnStartup(context.Background())
   after,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
   if (after.ProviderRun.Phase=="rejected")!=tc.want||after.Status!="failed"||after.ProviderRun.ID!=x.ProviderRun.ID{
    t.Fatalf("unexpected recovery: %+v",after.ProviderRun)
   }
   a:=agentchat.ProviderEgressReviewForSession(after)
   if a==nil||a.RequiresReconciliation==tc.want||a.AutomaticReplayAllowed{t.Fatalf("bad review: %+v",a)}
   beforeHistory,_:=json.Marshal(x.History);afterHistory,_:=json.Marshal(after.History)
   if string(beforeHistory)!=string(afterHistory){t.Fatal("recovery changed transcript")}
  })
 }
}
