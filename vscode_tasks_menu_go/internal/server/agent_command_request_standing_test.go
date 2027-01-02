package server

import (
 "context"
 "encoding/json"
 "net/http"
 "runtime"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/commandrequest"
)

func TestCERStandingGrantScopeAndRevocation(t *testing.T){
 s:=&Server{Workspace:t.TempDir()}
 base:=commandrequest.Scope{Owner:"local",ProjectID:"project",Workspace:s.Workspace,Generation:"g",SessionID:"session",CallID:"one",TargetRevision:"profile-v1",TargetLabel:"SSH: dev"}
 e:=commandrequest.Entry{Scope:base,Block:commandrequest.Block{Target:commandrequest.Target{Type:"ssh",ProfileID:"dev"}}}
 defer s.cerStandingClear("local","session")
 if err:=s.cerStandingSet(e,true);err!=nil{t.Fatal(err)}
 later:=e;later.Scope.CallID="two"
 if !s.cerStandingAllowed(later){t.Fatal("same target in same conversation not granted")}
 for _,other:=range []commandrequest.Entry{
  func()commandrequest.Entry{x:=later;x.Scope.SessionID="other";return x}(),
  func()commandrequest.Entry{x:=later;x.Scope.ProjectID="other";return x}(),
  func()commandrequest.Entry{x:=later;x.Scope.Generation="g2";return x}(),
  func()commandrequest.Entry{x:=later;x.Scope.TargetRevision="profile-v2";return x}(),
  func()commandrequest.Entry{x:=later;x.Block.Target.ProfileID="prod";return x}(),
  func()commandrequest.Entry{x:=later;x.Block.Target=commandrequest.Target{Type:"local"};return x}(),
 }{if s.cerStandingAllowed(other){t.Fatal("grant escaped scope")}}
 ctx:=context.WithValue(context.Background(),cerStandingContextKey{},true)
 started:=false
 if err:=s.cerStandingBegin(ctx,later,func()error{started=true;return nil});err!=nil||!started{t.Fatal("valid grant refused")}
 s.cerStandingClear("local","session")
 started=false
 if err:=s.cerStandingBegin(ctx,later,func()error{started=true;return nil});err==nil||started{t.Fatal("revoked grant executed")}
}
func TestCERStandingClaimMixedTargetAndNoReplay(t *testing.T){
 s:=&Server{Workspace:t.TempDir()}
 base:=commandrequest.Scope{Owner:"local",ProjectID:"project",Workspace:s.Workspace,Generation:"g",SessionID:"session",CallID:"mixed",TargetRevision:"local-v1",TargetLabel:"LOCAL"}
 a:=commandrequest.Entry{Scope:base,Status:commandrequest.Pending,Block:commandrequest.Block{Target:commandrequest.Target{Type:"local"}}}
 b:=a;b.Block.Target=commandrequest.Target{Type:"ssh",ProfileID:"prod"};b.Scope.TargetRevision="ssh-v1";b.Scope.TargetLabel="SSH: prod"
 defer s.cerStandingClear("local","session")
 if err:=s.cerStandingSet(a,true);err!=nil{t.Fatal(err)}
 j:=agentchat.CommandRequestJournal{Ledger:commandrequest.Ledger{Entries:[]commandrequest.Entry{a,b}}}
 if s.cerStandingClaim(base,j){t.Fatal("ungranted mixed target admitted")}
 if err:=s.cerStandingSet(b,true);err!=nil{t.Fatal(err)}
 if !s.cerStandingClaim(base,j)||s.cerStandingClaim(base,j){t.Fatal("standing batch replay or initial refusal")}
}


func TestCERStandingLocalFirstAndFutureRequests(t *testing.T){
 if runtime.GOOS!="linux"&&runtime.GOOS!="darwin"{t.Skip("local shell")}
 s,id:=newAgentConversationFixture(t,"stateless")
 enableCERFixture(t,s,id)
 defer s.cerStandingClear("local",id)
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 req,err:=commandrequest.Parse(cerFixture);if err!=nil{t.Fatal(err)}
 req.Blocks=req.Blocks[:1];req.Blocks[0].Script="printf 'standing-execution-fixture\\n'"
 raw,_:=json.Marshal(req)
 calls:=0
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  calls++
  switch calls{
  case 1:return agentchat.ResponsesResult{ResponseID:"standing-first",Calls:[]agentchat.FunctionCall{{Name:commandrequest.ToolName,CallID:"standing-first-call",Arguments:string(raw)}}},nil
  case 2:
   if !strings.Contains(string(payload),"standing-execution-fixture")||!strings.Contains(string(payload),"first note"){t.Fatal("first receipt or note missing")}
   return agentchat.ResponsesResult{ResponseID:"standing-second",Calls:[]agentchat.FunctionCall{{Name:commandrequest.ToolName,CallID:composerMultilineCallID,Arguments:string(raw)}}},nil
  case 3:
   if !strings.Contains(string(payload),"standing-execution-fixture"){t.Fatal("future receipt missing")}
   return agentchat.ResponsesResult{ResponseID:"standing-done",Text:"Done"},nil
  default:t.Fatal("unexpected repeated request");return agentchat.ResponsesResult{},nil
  }
 }
 w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/messages",map[string]any{"message":"propose scripts","expected_revision":1,"confirm_external":true})
 if w.Code!=200{t.Fatalf("proposal %d %s",w.Code,w.Body)}
 endpoint:="/api/agent/sessions/"+id+"/tools/standing-first-call/command-request"
 w=invokeAI(t,s.agentChatSessionItemAPI,http.MethodGet,endpoint,nil)
 var view struct{Revision uint64 `json:"revision"`;Digest string `json:"arguments_sha256"`;Blocks []commandRequestBlockView `json:"blocks"`}
 if w.Code!=200||json.Unmarshal(w.Body.Bytes(),&view)!=nil||len(view.Blocks)!=1||!view.Blocks[0].CanAllowAutoExecute||view.Blocks[0].AutoExecuteAllowed||view.Blocks[0].AutoExecuteTarget!="LOCAL"{t.Fatalf("initial view %d %s",w.Code,w.Body)}
 w=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,endpoint,map[string]any{"action":"allow_auto_execute","revision":view.Revision,"arguments_sha256":view.Digest,"block_id":"one","review_digest":view.Blocks[0].ReviewDigest,"batch_id":"standing-fixture-batch","confirm_execution":true,"confirm_external":true,"note":"first note"})
 if w.Code!=200||calls!=2{t.Fatalf("first approval %d %s calls=%d",w.Code,w.Body,calls)}
 if !s.cerStandingWorker(context.Background(),store,id)||calls!=3{t.Fatalf("future worker did not execute/send exactly once, calls=%d",calls)}
 if s.cerStandingWorker(context.Background(),store,id)||calls!=3{t.Fatal("completed batch replayed")}
}


func TestCERStandingPermissionsListAndRevoke(t *testing.T){
 s,id:=newAgentConversationFixture(t,"stateless")
 enableCERFixture(t,s,id)
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 base:=commandrequest.Scope{Owner:x.Owner,ProjectID:x.ProjectID,Workspace:x.Workspace,Generation:"g",SessionID:x.ID,CallID:"one",TargetRevision:"v",TargetLabel:"LOCAL"}
 a:=commandrequest.Entry{Scope:base,Block:commandrequest.Block{Target:commandrequest.Target{Type:"local"}}}
 b:=a;b.Block.Target=commandrequest.Target{Type:"ssh",ProfileID:"dev"};b.Scope.TargetLabel="SSH: dev"
 other:=b;other.Scope.SessionID="other-session"
 defer s.cerStandingClear(x.Owner,x.ID);defer s.cerStandingClear(x.Owner,other.Scope.SessionID)
 for _,e:=range []commandrequest.Entry{a,b,other}{if err=s.cerStandingSet(e,true);err!=nil{t.Fatal(err)}}
 endpoint:="/api/agent/sessions/"+id+"/command-execution-permissions"
 get:=func(method string,body any)[]cerStandingGrantView{
  t.Helper()
  w:=invokeAI(t,s.agentChatSessionItemAPI,method,endpoint,body)
  var v struct{Grants []cerStandingGrantView `json:"grants"`}
  if w.Code!=200||json.Unmarshal(w.Body.Bytes(),&v)!=nil{t.Fatalf("permissions %d %s",w.Code,w.Body)}
  return v.Grants
 }
 grants:=get(http.MethodGet,nil)
 if len(grants)!=2||grants[0].TargetType!="local"||grants[1].ProfileID!="dev"{t.Fatalf("unexpected grants: %+v",grants)}
 if remaining:=get(http.MethodDelete,map[string]any{"grant_id":cerStandingGrantID(s.cerStandingKey(other))});len(remaining)!=2||!s.cerStandingAllowed(other){t.Fatal("cross-session revocation")}
 // Revocation must not need the conversation turn lock.
 release,ok:=s.lockAgentTurn("local",id);if !ok{t.Fatal("lock")}
 defer release()
 if remaining:=get(http.MethodDelete,map[string]any{"grant_id":grants[0].ID});len(remaining)!=1||s.cerStandingAllowed(a)||!s.cerStandingAllowed(b){t.Fatal("selective revocation failed")}
 if remaining:=get(http.MethodDelete,map[string]any{"all":true});len(remaining)!=0||s.cerStandingAllowed(b)||!s.cerStandingAllowed(other){t.Fatal("all revocation leaked scope")}
 w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,endpoint,map[string]any{"all":true})
 if w.Code!=405{t.Fatal("grant endpoint exposed")}
}

func TestCERStandingEarlyCancelCannotRestoreGrant(t *testing.T){
 s:=&Server{Workspace:t.TempDir()}
 base:=commandrequest.Scope{Owner:"local",ProjectID:"p",Workspace:s.Workspace,Generation:"g",SessionID:"session",CallID:"call",TargetRevision:"v",TargetLabel:"LOCAL"}
 e:=commandrequest.Entry{Scope:base,Block:commandrequest.Block{Target:commandrequest.Target{Type:"local"}}}
 defer s.cerStandingClear("local","session")
 const batch="early-cancel-fixture"
 digest:=strings.Repeat("a",64)
 key:=s.cerAutoScopeKey(base)
 phase,revoked:=s.cerStandingCancelBatch("local","session",key,batch,digest)
 if phase!="not_active"||!revoked{t.Fatal("early revoke refused")}
 if err:=s.cerStandingGrantForBatch(e,batch,digest);err==nil||s.cerStandingAllowed(e){t.Fatal("late allow restored revoked grant")}
 if err:=s.cerStandingGrantForBatch(e,"new-explicit-grant-fixture",digest);err!=nil||!s.cerStandingAllowed(e){t.Fatal("new explicit consent refused")}
}
