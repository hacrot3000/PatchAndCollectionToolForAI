package agentchat

import (
 "errors"
 "fmt"
 "path/filepath"
 "reflect"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

// Real disk journal and archive regression; all native receipts are fixtures.
// No provider/native calls or sleeps.
func TestMixed1024ToolTurnsKeepExactReceiptsAcrossRecovery(t *testing.T){
 const total=1024
 dir:=filepath.Join(t.TempDir(),"private")
 store,err:=NewStore(dir);if err!=nil{t.Fatal(err)}
 x,err:=NewSession("local","/workspace/test","project-uuid","provider","model",Stateless);if err!=nil{t.Fatal(err)}
 const goal="Original objective: complete independently verified steps"
 x.History=[]HistoryItem{{Type:"user",Content:goal}}
 x,err=store.Save(x,0);if err!=nil{t.Fatal(err)}
 const wire=`{"e":"@F1\nd 1"}`
 _,canonical,err:=NormalizeUCEApprovalArguments(wire);if err!=nil{t.Fatal(err)}
 pairs:=map[string][2]HistoryItem{}
 records:=map[string]ToolCallRecord{}
 recovered,denials:=0,0
 now:=time.Now().UTC()
 for i:=0;i<total;i++{
  id:=fmt.Sprintf("mixed-%04d",i)
  run:=ProviderRun{ID:"run-"+id,Kind:"message",Phase:"completed",PayloadSHA256:ProviderPayloadDigest([]byte(id)),CreatedAt:now,UpdatedAt:now}
  name,args,out:="taskdeck_collect_workspace",`{"actions":[{"type":"ls","path":"."}]}`,fmt.Sprintf(`{"status":"PASS","evidence":"%s"}`,id)
  var c ToolCallRecord
  switch i%4{
  case 0:
   name,args=uce.ToolName,wire
   c=ToolCallRecord{CallID:id,Name:"taskdeck_submit_patch",Status:"done",ArgumentsSHA256:ProviderPayloadDigest(canonical),Result:out,FeedbackSent:true,FeedbackStatus:"acknowledged"}
  case 1:name,args=AIManifestToolName,`{"name":"HANDOFF.md"}`
  case 2:
   name,args="taskdeck_submit_patch",`{"name":"fixture","patch_python":"print(1)"}`
   c=ToolCallRecord{CallID:id,Name:name,Status:"done",ArgumentsSHA256:ProviderPayloadDigest([]byte(args)),Result:out,FeedbackSent:true,FeedbackStatus:"acknowledged"}
  }
  if i%64==1{
   r,h:=historicalDenialFixture(id);c=r;name,args,out=h[0].Name,h[0].Arguments,r.Result;denials++
  }
  source:=HistoryItem{Type:"function_call",CallID:id,Name:name,Arguments:args}
  receipt:=HistoryItem{Type:"function_call_output",CallID:id,Content:out}
  pairs[id]=[2]HistoryItem{source,receipt}
  if c.CallID!=""{records[id]=c}
  if i%128==0{
   run.Phase="sending";x.ProviderRun=&run;x.Status="requesting_ai"
   x,err=store.Save(x,x.Revision);if err!=nil{t.Fatalf("base %d: %v",i,err)}
   candidate:=x
   finished:=*x.ProviderRun;finished.Phase="completed";candidate.ProviderRun=&finished;candidate.Status="waiting_tool"
   candidate.History=append(append([]HistoryItem(nil),x.History...),source)
   pending:=c;pending.Status="pending";pending.Result="";pending.FeedbackSent=false;pending.FeedbackStatus=""
   candidate.ToolCalls=append(append([]ToolCallRecord(nil),x.ToolCalls...),pending)
   if err=store.StageProviderResponse(candidate);err!=nil{t.Fatal("stage",i,err)}
   store,err=NewStore(dir);if err!=nil{t.Fatal(err)}
   var found bool
   x,found,err=store.RecoverProviderResponse(x.ID,"local")
   if err!=nil||!found||x.Status!="waiting_tool"{t.Fatal("recover",i,found,err)}
   if _,found,err=store.RecoverProviderResponse(x.ID,"local");found||err!=nil{t.Fatal("replayed checkpoint",i,err)}
   if !reflect.DeepEqual(x.ToolCalls[len(x.ToolCalls)-1],pending){t.Fatal("pending approval changed",i)}
   x.ToolCalls[len(x.ToolCalls)-1]=c;x.History=append(x.History,receipt);recovered++
  }else{
   x.History=append(x.History,source,receipt)
   if c.CallID!=""{x.ToolCalls=append(x.ToolCalls,c)}
  }
  if i%64==1{
   x.History=append(x.History,HistoryItem{Type:"user",Content:fmt.Sprintf("Resume original task at step %d",i)},HistoryItem{Type:"assistant",Content:"Continue with corrected proposal."})
  }
  run.Phase="completed";x.ProviderRun=&run;x.Status="completed"
  x.AppendEvent("turn_finished",x.Status,id,"fixture")
  x,err=store.Save(x,x.Revision);if err!=nil{t.Fatalf("save %d: %v",i,err)}
  if len(x.History)>maxItems||len(x.ToolCalls)>32||x.History[0].Content!=goal||x.EventSeq!=uint64(i+1){t.Fatal("journal bound/goal/event sequence",i)}
  if i%64!=1&&x.History[len(x.History)-1].CallID!=id{t.Fatal("latest receipt lost",i)}
 }
 if recovered!=8||denials!=16||x.ArchivedPatchCalls==0||x.ArchivedHistoryItems==0{t.Fatal("incomplete fixture coverage")}
 const unresolved="unresolved-native"
 x.History=append(x.History,HistoryItem{Type:"function_call",CallID:unresolved,Name:"taskdeck_submit_patch",Arguments:"{}"})
 x.ToolCalls=append(x.ToolCalls,ToolCallRecord{CallID:unresolved,Name:"taskdeck_submit_patch",Status:"unknown"})
 x.Status="tool_unknown";x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 fresh,err:=NewStore(dir);if err!=nil{t.Fatal(err)}
 got,err:=fresh.Get(x.ID,"local");if err!=nil{t.Fatal(err)}
 seen:=map[string][2]bool{}
 seenRecords:=map[string]bool{}
 unresolvedLive:=false
 checkItem:=func(it HistoryItem){
  t.Helper()
  if it.CallID==""||it.CallID==unresolved{return}
  want,ok:=pairs[it.CallID];if !ok{t.Fatal("unexpected item",it.CallID)}
  n:=0;if it.Type=="function_call_output"{n=1}
  count:=seen[it.CallID];if count[n]||it!=want[n]{t.Fatal("changed/duplicate item",it.CallID,it.Type)}
  count[n]=true;seen[it.CallID]=count
 }
 checkRecord:=func(c ToolCallRecord,archived bool){
  t.Helper()
  if c.CallID==unresolved{
   if archived||unresolvedLive||c.Status!="unknown"||c.FeedbackSent{t.Fatal("unresolved intent changed")}
   unresolvedLive=true;return
  }
  want,ok:=records[c.CallID];if !ok||seenRecords[c.CallID]||!reflect.DeepEqual(want,c){t.Fatal("changed/duplicate record",c.CallID)}
  seenRecords[c.CallID]=true
 }
 for _,it:=range got.History{checkItem(it)}
 for _,c:=range got.ToolCalls{checkRecord(c,false)}
 var patchCount,historyCount uint64
 for n:=uint64(1);n<=got.PatchArchiveParts;n++{
  rows,e:=fresh.ArchivedPatchHistory(got.ID,"local",n);if e!=nil{t.Fatal(e)}
  patchCount+=uint64(len(rows))
  for _,row:=range rows{checkRecord(row.Call,true);if len(row.History)!=2{t.Fatal("split pair")};for _,it:=range row.History{checkItem(it)}}
 }
 for n:=uint64(1);n<=got.HistoryArchiveParts;n++{
  rows,e:=fresh.ArchivedCollectionHistory(got.ID,"local",n);if e!=nil{t.Fatal(e)}
  historyCount+=uint64(len(rows));for _,it:=range rows{checkItem(it)}
 }
 for id:=range pairs{if seen[id]!=[2]bool{true,true}{t.Fatal("missing pair",id)}}
 if !unresolvedLive||len(seenRecords)!=len(records)||patchCount!=got.ArchivedPatchCalls||historyCount!=got.ArchivedHistoryItems||got.History[0].Content!=goal{t.Fatal("archive accounting")}
 if _,err=fresh.ArchivedPatchHistory(got.ID,"other-owner",1);!errors.Is(err,ErrNotFound){t.Fatal("patch owner fence")}
 if _,err=fresh.ArchivedCollectionHistory(got.ID,"other-owner",1);!errors.Is(err,ErrNotFound){t.Fatal("read owner fence")}
 if _,err=fresh.Save(got,got.Revision-1);!errors.Is(err,ErrStaleRevision){t.Fatal("stale CAS")}
 t.Logf("turns=%d pairs=%d records=%d recovered=%d historical_unknown=%d archive_parts=%d/%d",total,len(seen),len(seenRecords),recovered,denials,got.PatchArchiveParts,got.HistoryArchiveParts)
}
