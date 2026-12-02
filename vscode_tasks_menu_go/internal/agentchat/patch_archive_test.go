package agentchat

import (
 "errors"
 "encoding/json"
 "fmt"
 "os"
 "path/filepath"
 "strings"
 "testing"
)

func TestPatchReceiptsOverThirtyTwoRemainDurableWithoutReexecution(t *testing.T){
 dir:=filepath.Join(t.TempDir(),"private","agent")
 store,err:=NewStore(dir);if err!=nil{t.Fatal(err)}
 x,err:=NewSession("local","/workspace/test","project-uuid","provider","model",Stateless)
 if err!=nil{t.Fatal(err)}
 x.History=[]HistoryItem{{Type:"user",Content:"Original task: implement many independent patches"}}
 x,err=store.Save(x,0);if err!=nil{t.Fatal(err)}
 for i:=0;i<125;i++{
  id:=fmt.Sprintf("patch-%03d",i)
  src:=fmt.Sprintf(`{"name":"Step-%03d","patch_python":"print('ok')"}`,i)
  x.History=append(x.History,
   HistoryItem{Type:"function_call",CallID:id,Name:"taskdeck_submit_patch",Arguments:src},
   HistoryItem{Type:"function_call_output",CallID:id,Content:`{"status":"PASS","rc":0}`})
  x.ToolCalls=append(x.ToolCalls,ToolCallRecord{
   CallID:id,Name:"taskdeck_submit_patch",Status:"done",
   Result:`{"status":"PASS","rc":0}`,FeedbackSent:true,FeedbackStatus:"acknowledged",
  })
  x,err=store.Save(x,x.Revision)
  if err!=nil{t.Fatalf("Patch #%d failed to save: %v",i,err)}
 }
 if len(x.ToolCalls)>32||x.ArchivedPatchCalls<90||x.PatchArchiveParts==0{
  t.Fatalf("completed Patch receipts are not segmented: live=%d archived=%d parts=%d",len(x.ToolCalls),x.ArchivedPatchCalls,x.PatchArchiveParts)
 }
 if x.History[0].Content!="Original task: implement many independent patches"{t.Fatal("original goal lost")}
 fresh,err:=NewStore(dir);if err!=nil{t.Fatal(err)}
 y,err:=fresh.Get(x.ID,"local");if err!=nil{t.Fatal(err)}
 if y.ArchivedPatchCalls!=x.ArchivedPatchCalls{t.Fatal("Patch archival pointer not durable after restart")}
 count:=0
 for part:=uint64(1);part<=y.PatchArchiveParts;part++{
  entries,e:=fresh.ArchivedPatchHistory(y.ID,"local",part)
  if e!=nil{t.Fatalf("archive part %d unavailable: %v",part,e)}
  for _,entry:=range entries{
   if entry.Call.Status!="done"||entry.Call.FeedbackStatus!="acknowledged"||len(entry.History)!=2{
    t.Fatalf("lost final Patch evidence: %+v",entry)
   }
  }
  count+=len(entries)
 }
 if uint64(count)!=y.ArchivedPatchCalls{t.Fatal("archive receipts not accounted for")}
 if _,err:=fresh.ArchivedPatchHistory(y.ID,"other-user",1);!errors.Is(err,ErrNotFound){
  t.Fatal("cross-owner patch archive access")
 }
 if _,err:=fresh.Save(x,x.Revision-1);!errors.Is(err,ErrStaleRevision){t.Fatal("stale CAS allowed")}
 if err:=fresh.Delete(y.ID,"local",y.Revision);err!=nil{t.Fatal(err)}
 for part:=uint64(1);part<=y.PatchArchiveParts;part++{
  if _,err:=os.Stat(fresh.patchArchivePath(y.ID,part));!os.IsNotExist(err){
   t.Fatalf("deleted conversation retained Patch archive part %d: %v",part,err)
  }
 }
}
func TestUnresolvedPatchIntentIsNotArchived(t *testing.T){
 store,err:=NewStore(filepath.Join(t.TempDir(),"private","agent"));if err!=nil{t.Fatal(err)}
 x,err:=NewSession("local","/workspace/test","project-uuid","provider","model",Stateless)
 if err!=nil{t.Fatal(err)}
 x.History=append(x.History,HistoryItem{Type:"user",Content:"Original plan"})
 x,err=store.Save(x,0);if err!=nil{t.Fatal(err)}
 for i:=0;i<28;i++{
  id:=fmt.Sprintf("call-%02d",i)
  x.History=append(x.History,HistoryItem{Type:"function_call",CallID:id,Name:"taskdeck_submit_patch",Arguments:`{"name":"test"}`})
  x.ToolCalls=append(x.ToolCalls,ToolCallRecord{CallID:id,Name:"taskdeck_submit_patch",Status:"unknown"})
 }
 x,err=store.Save(x,x.Revision)
 if err!=nil{t.Fatal(err)}
 if x.ArchivedPatchCalls!=0||len(x.ToolCalls)!=28 {t.Fatal("unconfirmed Patch intent was discarded")}
 if !strings.Contains(x.History[0].Content,"Original plan"){t.Fatal("goal removed")}
}

func TestOrderedMixedArchiveRestoresWithoutRevivingLedger(t *testing.T){
 dir:=filepath.Join(t.TempDir(),"private")
 store,e:=NewStore(dir);if e!=nil{t.Fatal(e)}
 x,e:=NewSession("local","/project","id","provider","model",Stateless);if e!=nil{t.Fatal(e)}
 x.History=[]HistoryItem{{Type:"user",Content:"Original goal"}}
 expected:=append([]HistoryItem(nil),x.History...)
 add:=func(name,id,body string){
  rows:=[]HistoryItem{{Type:"function_call",Name:name,CallID:id,Arguments:"{}"},{Type:"function_call_output",CallID:id,Content:body}}
  x.History=append(x.History,rows...);expected=append(expected,rows...)
  if name=="taskdeck_submit_patch"{x.ToolCalls=append(x.ToolCalls,ToolCallRecord{Name:name,CallID:id,Status:"done",Result:body,FeedbackSent:true,FeedbackStatus:"acknowledged"})}
 }
 save:=func(){var err error;x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}}
 for i:=0;i<12;i++{add("taskdeck_submit_patch",fmt.Sprintf("p%d",i),`{"status":"PASS"}`)}
 for i:=0;i<130;i++{add("taskdeck_collect_workspace",fmt.Sprintf("c%d",i),"source evidence")}
 save()
 if x.HistoryArchiveParts==0||x.PatchArchiveParts!=0{t.Fatal("first collection archive missing")}
 for i:=12;i<24;i++{add("taskdeck_submit_patch",fmt.Sprintf("p%d",i),`{"status":"PASS"}`)}
 save()
 if x.PatchArchiveParts==0{t.Fatal("patch archive missing")}
 for i:=130;i<260;i++{add("taskdeck_collect_workspace",fmt.Sprintf("c%d",i),"more source evidence")}
 save()
 if x.HistoryArchiveParts<2{t.Fatal("second collection archive missing")}
 store,e=NewStore(dir);if e!=nil{t.Fatal(e)}
 x,e=store.Get(x.ID,x.Owner);if e!=nil{t.Fatal(e)}
 before,_:=json.Marshal(x)
 projected,ledger,n,why,e:=store.RestoreOrderedHistory(x)
 got,_:=json.Marshal(projected.History);want,_:=json.Marshal(expected)
 if e!=nil||why!="complete"||n==0||string(got)!=string(want)||projected.ArchivedPatchCalls!=0||projected.ArchivedHistoryItems!=0||len(ledger)!=int(x.ArchivedPatchCalls){t.Fatal("mixed ordered restore failed",n,why,e)}
 live,_:=json.Marshal(x.ToolCalls);restoredLive,_:=json.Marshal(projected.ToolCalls)
 if string(live)!=string(restoredLive){t.Fatal("archived ledger revived")}
 fresh,e:=store.Get(x.ID,x.Owner);if e!=nil{t.Fatal(e)}
 after,_:=json.Marshal(fresh)
 if string(before)!=string(after){t.Fatal("canonical journal modified")}
 // Tamper only with order metadata; old audit decoder still verifies the
 // original ledger checksum, but projection cannot reconstruct that part.
 path:=store.patchArchivePath(x.ID,x.PatchArchiveParts)
 raw,e:=os.ReadFile(path);if e!=nil{t.Fatal(e)}
 var rec patchArchiveSegment
 if json.Unmarshal(raw,&rec)!=nil||rec.Order==nil{t.Fatal("missing patch order")}
 rec.Order.Positions[0]++
 raw,_=json.Marshal(rec);if e=os.WriteFile(path,raw,0600);e!=nil{t.Fatal(e)}
 p,records,_,why,e:=store.RestoreOrderedHistory(x)
 if e!=nil||why=="complete"||len(records)!=0||p.ArchivedPatchCalls!=x.ArchivedPatchCalls{t.Fatal("tampered patch order accepted",why,e)}
}
