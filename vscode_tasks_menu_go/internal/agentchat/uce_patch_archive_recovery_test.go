package agentchat

import (
 "encoding/json"
 "fmt"
 "os"
 "path/filepath"
 "reflect"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

func TestUCEArchiveRecoversLegacyOverflowResponseCheckpoint(t *testing.T) {
 for _,scenario:=range []string{"active","parked","superseded","cancelled","changed_history","changed_receipt"}{
  t.Run(scenario,func(t *testing.T){testUCEArchiveOverflowResponseCheckpoint(t,scenario)})
 }
}

func testUCEArchiveOverflowResponseCheckpoint(t *testing.T,scenario string) {
 t.Helper()
 dir:=filepath.Join(t.TempDir(),"private","agent")
 store,err:=NewStore(dir);if err!=nil{t.Fatal(err)}
 base,err:=NewSession("local","/workspace/test","project-uuid","provider","model",Stateless);if err!=nil{t.Fatal(err)}
 base.History=[]HistoryItem{{Type:"user",Content:"Original long-running task"}}
 base,err=store.Save(base,0);if err!=nil{t.Fatal(err)}
 const wire=`{"e":"@F1\nd 1"}`
 _,normalized,err:=NormalizeUCEApprovalArguments(wire);if err!=nil{t.Fatal(err)}
 now:=time.Now().UTC()
 base.Status="requesting_ai"
 base.ProviderRun=&ProviderRun{ID:"received-33rd",Kind:"message",Phase:"sending",PayloadSHA256:ProviderPayloadDigest([]byte("exact original request")),CreatedAt:now,UpdatedAt:now}
 original:=map[string]ToolCallRecord{}
 for i:=0;i<32;i++{
  id:=fmt.Sprintf("uce-%02d",i)
  result:=`{"status":"PASS","rc":0}`
  status:="done"
  if i%2==1{status="rejected";result=`{"status":"REJECTED","reason_code":"UCE_INVALID","patch_queued":false,"patch_executed":false}`}
  call:=ToolCallRecord{CallID:id,Name:"taskdeck_submit_patch",Status:status,ArgumentsSHA256:ProviderPayloadDigest(normalized),Result:result,FeedbackSent:true,FeedbackStatus:"acknowledged"}
  base.ToolCalls=append(base.ToolCalls,call)
  base.History=append(base.History,HistoryItem{Type:"function_call",CallID:id,Name:uce.ToolName,Arguments:wire},HistoryItem{Type:"function_call_output",CallID:id,Content:result})
  original[id]=call
 }
 // Simulate a valid legacy on-disk session written before the UCE-aware
 // archive predicate. Save on a fixed binary would already compact it.
 if err=validateSession(base);err!=nil{t.Fatal(err)}
 raw,err:=json.Marshal(base);if err!=nil{t.Fatal(err)}
 if err=os.WriteFile(store.file(base.ID),raw,0600);err!=nil{t.Fatal(err)}
 candidate:=base
 candidate.History=append(append([]HistoryItem(nil),base.History...),HistoryItem{Type:"function_call",CallID:"new-patch",Name:"taskdeck_submit_patch",Arguments:`{"name":"next","patch_python":"print(1)"}`})
 candidate.ToolCalls=append(append([]ToolCallRecord(nil),base.ToolCalls...),ToolCallRecord{CallID:"new-patch",Name:"taskdeck_submit_patch",Status:"pending"})
 run:=*base.ProviderRun;run.Phase="completed";candidate.ProviderRun=&run
 candidate.Status="waiting_tool"
 if err=store.StageProviderResponse(candidate);err!=nil{t.Fatal(err)}
 if scenario!="active"{
  // Reproduce the OLD parking write without invoking the new archiver.
  base.Status="failed";base.ProviderRun.Phase="unknown"
  base.AppendEvent("turn_interrupted","failed","","provider_response_save_failed")
  base.Revision++
  switch scenario{
  case "superseded":base.Revision++
  case "cancelled":base.Status="cancelled"
  case "changed_history":base.History[0].Content="Different user goal"
  case "changed_receipt":base.ToolCalls[0].Result="Different receipt"
  }
  raw,err=json.Marshal(base);if err!=nil{t.Fatal(err)}
  if err=os.WriteFile(store.file(base.ID),raw,0600);err!=nil{t.Fatal(err)}
 }
 reopened,err:=NewStore(dir);if err!=nil{t.Fatal(err)}
 if scenario!="active"&&scenario!="parked"{
  if _,found,err:=reopened.RecoverClosedOverflowResponse(base.ID,"local");found||err!=nil{t.Fatalf("unsafe checkpoint recovered: %v %v",found,err)}
  after,e:=reopened.Get(base.ID,"local")
  if e!=nil||after.Revision!=base.Revision||after.Status!=base.Status{t.Fatal("unsafe recovery modified journal",e)}
  return
 }
 var got Session
 var found bool
 if scenario=="parked"{got,found,err=reopened.RecoverClosedOverflowResponse(base.ID,"local")}else{got,found,err=reopened.RecoverProviderResponse(base.ID,"local")}
 if err!=nil||!found{t.Fatalf("33rd exact response could not be recovered: %v %v",found,err)}
 if got.Revision!=base.Revision+1||got.Status!="waiting_tool"||len(got.ToolCalls)>activePatchRecordsTarget||got.History[0].Content!=base.History[0].Content{t.Fatal("wrong recovered projection")}
 if got.ToolCalls[len(got.ToolCalls)-1].CallID!="new-patch"||got.ToolCalls[len(got.ToolCalls)-1].Status!="pending"{t.Fatal("new approval was removed or executed")}
 seen:=map[string]bool{}
 check:=func(c ToolCallRecord){
  t.Helper()
  if c.CallID=="new-patch"{return}
  if seen[c.CallID]||!reflect.DeepEqual(original[c.CallID],c){t.Fatal("lost or changed prior UCE receipt",c.CallID)}
  seen[c.CallID]=true
 }
 for _,c:=range got.ToolCalls{check(c)}
 for part:=uint64(1);part<=got.PatchArchiveParts;part++{
  entries,e:=reopened.ArchivedPatchHistory(got.ID,"local",part);if e!=nil{t.Fatal(e)}
  for _,entry:=range entries{
   check(entry.Call)
   if len(entry.History)!=2||entry.History[0].Name!=uce.ToolName||entry.History[0].Arguments!=wire||entry.History[1].Content!=entry.Call.Result{t.Fatal("canonical UCE history changed")}
  }
 }
 if len(seen)!=32||got.ArchivedPatchCalls+uint64(len(got.ToolCalls))!=33{t.Fatal("archive accounting mismatch")}
 if _,found,err:=reopened.RecoverProviderResponse(base.ID,"local");found||err!=nil{t.Fatal("committed checkpoint was recovered twice")}
 if _,found,err:=reopened.RecoverClosedOverflowResponse(base.ID,"local");found||err!=nil{t.Fatal("parked checkpoint recovered twice")}
}

func TestUCEArchiveAndHistoricalFeedbackRequireCanonicalBinding(t *testing.T) {
 const wire=`{"e":"@F1\nd 1"}`
 _,canonical,err:=NormalizeUCEApprovalArguments(wire);if err!=nil{t.Fatal(err)}
 c:=ToolCallRecord{CallID:"old",Name:"taskdeck_submit_patch",Status:"done",Result:"exact receipt",FeedbackSent:true,FeedbackStatus:"acknowledged",ArgumentsSHA256:ProviderPayloadDigest(canonical)}
 h:=[]HistoryItem{{Type:"function_call",Name:uce.ToolName,CallID:c.CallID,Arguments:wire},{Type:"function_call_output",CallID:c.CallID,Content:c.Result}}
 if !patchArchiveEligible(c,h){t.Fatal("bound UCE not archivable")}
 bad:=c;bad.ArgumentsSHA256=ProviderPayloadDigest([]byte(wire))
 if patchArchiveEligible(bad,h){t.Fatal("raw rather than normalized binding accepted")}
 unknown:=c;unknown.Status="unknown"
 if patchArchiveEligible(unknown,h){t.Fatal("unknown native execution archived")}
 c.FeedbackStatus="unknown"
 if patchArchiveEligible(c,h){t.Fatal("unconfirmed delivery archived")}
 x:=Session{ProviderRun:&ProviderRun{ID:"fresh",Phase:"acknowledged",CallID:"new-read"},History:append(h,HistoryItem{Type:"user",Content:"Resume original task"},HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"new-read",Arguments:"{}"})}
 if !HistoricalUnconfirmedFeedback(x,c){t.Fatal("exact superseded UCE delivery not recognized")}
 bad.FeedbackStatus="unknown"
 if HistoricalUnconfirmedFeedback(x,bad){t.Fatal("mismatched canonical binding recognized")}
 x.History=append(x.History,h[1])
 if HistoricalUnconfirmedFeedback(x,c){t.Fatal("duplicate old receipt accepted")}
}
