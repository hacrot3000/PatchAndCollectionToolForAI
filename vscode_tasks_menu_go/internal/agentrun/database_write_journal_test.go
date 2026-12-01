package agentrun

import (
 "context"
 "errors"
 "os"
 "path/filepath"
 "runtime"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentdb"
)
func databaseJournalFixture(t *testing.T)(*Manager,Record){
 t.Helper()
 if runtime.GOOS!="linux"&&runtime.GOOS!="darwin"{t.Skip("native run fence unavailable")}
 dir:=filepath.Join(t.TempDir(),"runs")
 if e:=os.Mkdir(dir,0700);e!=nil{t.Fatal(e)}
 spec:=testSpec(t,"database-run")
 m:=&Manager{dir:dir,epoch:"epoch",ctx:context.Background(),closed:make(chan struct{}),runs:map[string]Record{},waiting:map[string]chan struct{}{spec.RunID:make(chan struct{},1)}}
 r:=Record{Spec:spec,Status:WaitingTool,WorkerEpoch:m.epoch,History:[]agentchat.HistoryItem{{Type:"function_call",CallID:"write",Name:agentdb.ExecuteTool,Arguments:"{}",OriginRunID:spec.RunID,ProviderID:spec.ProviderID,ModelID:spec.ModelID,ParentTurnID:spec.ParentTurnID}}}
 if e:=m.saveLocked(r);e!=nil{t.Fatal(e)}
 m.runs[spec.RunID]=r
 return m,r
}
func TestDatabaseWriteJournalOnceOnly(t *testing.T){
 m,r:=databaseJournalFixture(t)
 n:=0
 const receipt=`{"status":"PASS","affected_rows":1}`
 call:=func(ctx context.Context,it agentchat.HistoryItem)string{
  n++
  exists,output,e:=m.databaseSidecars(r,it)
  if !exists||output!=""||e!=nil{t.Fatal("intent not durable before execution")}
  return receipt
 }
 if _,e:=m.ExecuteDatabaseWrite(context.Background(),r.Spec.RunID,"stale",r.Spec.ContextSnapshotID,"write",call);e==nil{t.Fatal("stale attempt admitted")}
 if output,e:=m.ExecuteDatabaseWrite(context.Background(),r.Spec.RunID,r.Spec.AttemptID,r.Spec.ContextSnapshotID,"write",call);e!=nil||output!=receipt{t.Fatal(output,e)}
 if _,e:=m.ExecuteDatabaseWrite(context.Background(),r.Spec.RunID,r.Spec.AttemptID,r.Spec.ContextSnapshotID,"write",call);!errors.Is(e,ErrDatabaseWriteReview)||n!=1{t.Fatal("native write repeated",e,n)}
 result:=agentchat.HistoryItem{Type:"function_call_output",CallID:"write",Content:receipt}
 if e:=m.guardDatabaseWriteRetry(r);e==nil{t.Fatal("pending receipt allowed provider retry")}
 if e:=m.guardDatabaseWriteContinuation(r,[]agentchat.HistoryItem{{Type:"function_call_output",CallID:"write",Content:"forged"}},false);e==nil{t.Fatal("forged receipt accepted")}
 if e:=m.guardDatabaseWriteContinuation(r,[]agentchat.HistoryItem{result},false);e!=nil{t.Fatal(e)}
 r.History=append(r.History,result)
 if e:=m.guardDatabaseWriteRetry(r);e!=nil{t.Fatal(e)}
}
func TestDatabaseWriteJournalInterruptedAndUnknown(t *testing.T){
 for _,status:=range []string{"","UNKNOWN"}{
  t.Run(status,func(t *testing.T){
   m,r:=databaseJournalFixture(t)
   callback:=func(context.Context,agentchat.HistoryItem)string{if status==""{return ""};return `{"status":"UNKNOWN"}`}
   output,_:=m.ExecuteDatabaseWrite(context.Background(),r.Spec.RunID,r.Spec.AttemptID,r.Spec.ContextSnapshotID,"write",callback)
   // Reopen the same durable files using a fresh manager epoch.
   reopened:=&Manager{dir:m.dir,epoch:"new"}
   if e:=reopened.guardDatabaseWriteRetry(r);!errors.Is(e,ErrDatabaseWriteReview){t.Fatal("restart permitted retry",e)}
   if e:=reopened.guardDatabaseWriteContinuation(r,[]agentchat.HistoryItem{{Type:"function_call_output",CallID:"write",Content:output}},false);e==nil{t.Fatal("uncertain write allowed provider continuation")}
   if status=="UNKNOWN"{if e:=reopened.guardDatabaseWriteContinuation(r,[]agentchat.HistoryItem{{Type:"function_call_output",CallID:"write",Content:output}},true);e!=nil{t.Fatal("cannot persist terminal uncertainty",e)}}
  })
 }
}

func TestDatabaseWriteContinuationCannotFabricateUnexecutedReceipt(t *testing.T){
 m,r:=databaseJournalFixture(t)
 for _,status:=range []string{"PASS","UNKNOWN"}{
  result:=agentchat.HistoryItem{Type:"function_call_output",CallID:"write",Content:`{"status":"`+status+`"}`}
  if e:=m.guardDatabaseWriteContinuation(r,[]agentchat.HistoryItem{result},true);e==nil{t.Fatal("unexecuted write receipt accepted",status)}
 }
 if e:=m.guardDatabaseWriteContinuation(r,[]agentchat.HistoryItem{{Type:"function_call_output",CallID:"write",Content:`{"status":"REJECTED"}`}},false);e!=nil{t.Fatal("machine denial blocked",e)}
}
func TestDatabaseWriteReviewFencesSiblingConversationRuns(t *testing.T){
 m,r:=databaseJournalFixture(t)
 if _,e:=m.ExecuteDatabaseWrite(context.Background(),r.Spec.RunID,r.Spec.AttemptID,r.Spec.ContextSnapshotID,"write",func(context.Context,agentchat.HistoryItem)string{return `{"status":"UNKNOWN"}`});e!=nil{t.Fatal(e)}
 sibling:=r;sibling.Spec.RunID="sibling"
 if !m.DatabaseWriteReviewRequired(sibling,true){t.Fatal("sibling bypassed uncertain write")}
 sibling.Spec.ConversationID="different"
 if m.DatabaseWriteReviewRequired(sibling,true){t.Fatal("different conversation inherited fence")}
}

func TestDatabaseWriteRecoveryUsesKnownReceiptOnly(t *testing.T){
 for _,status:=range []string{"PASS","REJECTED","UNKNOWN",""}{
  t.Run(status,func(t *testing.T){
   m,r:=databaseJournalFixture(t)
   n:=0
   _,_=m.ExecuteDatabaseWrite(context.Background(),r.Spec.RunID,r.Spec.AttemptID,r.Spec.ContextSnapshotID,"write",func(context.Context,agentchat.HistoryItem)string{n++;if status==""{return ""};return `{"status":"`+status+`"}`})
   r.Status=Interrupted;m.epoch="new";m.waiting=map[string]chan struct{}{};m.scheduled=map[string]bool{};m.queue=make(chan string,1);m.runs[r.Spec.RunID]=r
   if e:=m.saveLocked(r);e!=nil{t.Fatal(e)}
   digest:=agentchat.BodyDigest([]byte(r.History[0].Arguments))
   if _,e:=m.retry(r.Spec.RunID,true);e==nil{t.Fatal("blind retry accepted")}
   if _,e:=m.DatabaseWriteRecoveryResult(r.Spec.RunID,"stale",r.Spec.ContextSnapshotID,"write",digest);e==nil{t.Fatal("stale attempt accepted")}
   updated,e:=m.ContinueWithDatabaseWriteReceipt(r.Spec.RunID,r.Spec.AttemptID,r.Spec.ContextSnapshotID,"write",digest,"next")
   if status=="PASS"||status=="REJECTED"{
    if e!=nil||updated.Status!=Queued||n!=1{t.Fatal(updated.Status,e,n)}
    if _,e=m.ContinueWithDatabaseWriteReceipt(r.Spec.RunID,r.Spec.AttemptID,r.Spec.ContextSnapshotID,"write",digest,"next");e==nil{t.Fatal("recovery replay accepted")}
   }else if e==nil{t.Fatal("uncertain receipt recovered")}
  })
 }
}

func TestDatabaseWriteReceiptPersistenceFailureNeverRepeats(t *testing.T){
 m,r:=databaseJournalFixture(t)
 n:=0
 fn:=func(context.Context,agentchat.HistoryItem)string{
  n++
  // An incomplete or colliding receipt must never be removed to retry.
  path:=databaseWritePath(m.dir,r.Spec.RunID,"write","receipt")
  if e:=os.WriteFile(path,[]byte("{"),0600);e!=nil{t.Fatal(e)}
  return `{"status":"PASS"}`
 }
 if _,e:=m.ExecuteDatabaseWrite(context.Background(),r.Spec.RunID,r.Spec.AttemptID,r.Spec.ContextSnapshotID,"write",fn);e==nil{t.Fatal("unpersisted receipt accepted")}
 if _,e:=m.ExecuteDatabaseWrite(context.Background(),r.Spec.RunID,r.Spec.AttemptID,r.Spec.ContextSnapshotID,"write",fn);e==nil||n!=1{t.Fatal("write repeated",n,e)}
 if e:=m.guardDatabaseWriteContinuation(r,[]agentchat.HistoryItem{{Type:"function_call_output",CallID:"write",Content:`{"status":"PASS"}`}},false);e==nil{t.Fatal("fabricated continuation accepted")}
}
