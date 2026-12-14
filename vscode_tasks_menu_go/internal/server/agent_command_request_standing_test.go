package server

import (
 "context"
 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "testing"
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
