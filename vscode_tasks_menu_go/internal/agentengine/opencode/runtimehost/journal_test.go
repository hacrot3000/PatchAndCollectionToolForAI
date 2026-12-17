package runtimehost

import(
 "errors"
 "os"
 "strings"
 "sync"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
)

func TestLaunchReservationCrossInstanceAndRestart(t *testing.T){
 root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)};scope:=fixtureScope(t.TempDir());a:=agentengine.RuntimeAdmission{RuntimeID:"r",Generation:1,IsolationVerified:true,EgressVerified:true};digest:=strings.Repeat("a",64)
 type result struct{i LaunchIntent; won bool; e error};results:=make(chan result,16);var wg sync.WaitGroup
 for n:=0;n<16;n++{wg.Add(1);go func(){defer wg.Done();j,e:=NewLaunchJournal(root);if e!=nil{results<-result{e:e};return};i,won,e:=j.Reserve(scope,a,"2.5.1",digest);results<-result{i,won,e}}()};wg.Wait();close(results)
 wins:=0;var first LaunchIntent;for r:=range results{if r.e!=nil{t.Fatal(r.e)};if first.LaunchID==""{first=r.i};if r.i!=first{t.Fatal("reservation changed")};if r.won{wins++}};if wins!=1{t.Fatalf("wins %d",wins)}
 j,e:=NewLaunchJournal(root);if e!=nil{t.Fatal(e)};record,e:=j.Lookup(scope);if e!=nil||record.Process!=nil||record.Intent!=first{t.Fatalf("unknown launch %+v %v",record,e)}
 if _,won,e:=j.Reserve(scope,a,"2.5.1",digest);e!=nil||won{t.Fatalf("duplicate launch %v %v",won,e)}
 p:=ProcessIdentity{PID:123,StartMarker:"boot:tick",Endpoint:"http://127.0.0.1:1234",Version:"2.5.1",BinarySHA256:digest};if e=j.RecordReady(first,p);e!=nil{t.Fatal(e)};if e=j.RecordReady(first,p);e!=nil{t.Fatal(e)}
 record,e=j.Lookup(scope);if e!=nil||record.Process==nil||*record.Process!=p{t.Fatalf("record %+v %v",record,e)};p.StartMarker="different";if e=j.RecordReady(first,p);!errors.Is(e,agentengine.ErrConflict){t.Fatalf("process replaced %v",e)}
 a.Generation=2;if _,_,e=j.Reserve(scope,a,"2.5.1",digest);!errors.Is(e,agentengine.ErrConflict){t.Fatalf("generation changed %v",e)}
 scope.OwnerID="other";if _,e=j.Lookup(scope);!errors.Is(e,os.ErrNotExist){t.Fatalf("tenant leaked %v",e)}
}
func TestLaunchReservationFailsClosed(t *testing.T){
 root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)};j,e:=NewLaunchJournal(root);if e!=nil{t.Fatal(e)};scope:=fixtureScope(t.TempDir());a:=agentengine.RuntimeAdmission{RuntimeID:"r",Generation:1,IsolationVerified:true};digest:=strings.Repeat("a",64)
 if _,_,e=j.Reserve(scope,a,"2.5.1",digest);!errors.Is(e,ErrBoundary){t.Fatal(e)};a.EgressVerified=true;i,won,e:=j.Reserve(scope,a,"2.5.1",digest);if e!=nil||!won{t.Fatal(e)}
 p:=ProcessIdentity{PID:123,StartMarker:"boot:tick",Endpoint:"http://0.0.0.0:1234",Version:"2.5.1",BinarySHA256:digest};if e=j.RecordReady(i,p);!errors.Is(e,ErrBoundary){t.Fatal(e)};p.Endpoint="http://user:secret@127.0.0.1:1234";if e=j.RecordReady(i,p);!errors.Is(e,ErrBoundary){t.Fatal(e)}
}
