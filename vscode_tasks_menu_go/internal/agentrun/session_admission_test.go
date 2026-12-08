package agentrun

import (
 "context"
 "encoding/json"
 "path/filepath"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

type admissionTestExecutor struct{ seen chan any }
func(e admissionTestExecutor) Execute(ctx context.Context,_ agentchat.RunSpec,_ []agentchat.HistoryItem,_ agentchat.EventSink)error{
 e.seen<-ExecutionAdmission(ctx)
 return nil
}
func(e admissionTestExecutor) Cancel(context.Context,agentchat.RunSpec)error{return nil}

func TestRequiredRunAdmissionNotPersistedOrRebound(t *testing.T){
 dir:=filepath.Join(t.TempDir(),"runs")
 e:=admissionTestExecutor{seen:make(chan any,4)}
 m,err:=NewManagerWithRequiredAdmission(dir,1,e);if err!=nil{t.Fatal(err)}
 if _,err=m.Submit(testSpec(t,"no-auth"),nil);err==nil{t.Fatal("unbound submit accepted")}
 if _,err=m.SubmitWithAdmission(testSpec(t,"valid"),nil,"session-a");err!=nil{t.Fatal(err)}
 select{case got:=<-e.seen:if got!="session-a"{t.Fatalf("wrong admission %v",got)};case <-time.After(5*time.Second):t.Fatal("worker not started")}
 awaitStatus(t,[]*Manager{m},[]string{"valid"},Completed)
 // Simulate a journaled queue item restored after daemon restart; no
 // process-local authorization evidence can be reconstructed from disk.
 now:=time.Now().UTC()
 pending:=Record{Spec:testSpec(t,"pending"),Status:Queued,Attempt:1,CreatedAt:now,UpdatedAt:now}
 m.mu.Lock();err=m.saveLocked(pending);m.mu.Unlock()
 if err!=nil{t.Fatal(err)}
 m.Close()
 reopened,err:=NewManagerWithRequiredAdmission(dir,1,e);if err!=nil{t.Fatal(err)};defer reopened.Close()
 reopened.mu.RLock();scheduled:=reopened.scheduled["pending"];reopened.mu.RUnlock()
 if scheduled{t.Fatal("restart automatically scheduled an unbound run")}
 if _,err=reopened.ResumeQueued("pending");err==nil{t.Fatal("unbound resume accepted")}
 if _,err=reopened.ResumeQueuedWithAdmission("pending","session-b");err!=nil{t.Fatal(err)}
 select{case got:=<-e.seen:if got!="session-b"{t.Fatalf("wrong resumed admission %v",got)};case <-time.After(5*time.Second):t.Fatal("resumed worker not started")}
 awaitStatus(t,[]*Manager{reopened},[]string{"pending"},Completed)
 record,_:=reopened.Get("pending");raw,_:=json.Marshal(record)
 if string(raw)==""{t.Fatal("record unavailable")}
 var fields map[string]json.RawMessage
 if json.Unmarshal(raw,&fields)!=nil||fields["admission"]!=nil||fields["execution_admission"]!=nil{t.Fatal("admission serialized")}
}
