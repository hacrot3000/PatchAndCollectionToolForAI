package agentchat

import (
 "encoding/json"
 "errors"
 "fmt"
 "os"
 "path/filepath"
 "strings"
 "testing"
)

func TestUnlimitedCollectionStoreArchivesOlderEvidenceAndKeepsOriginalGoal(t *testing.T){
 dir:=filepath.Join(t.TempDir(),"private","sessions")
 store,err:=NewStore(dir);if err!=nil{t.Fatal(err)}
 x,err:=NewSession("local","/example/project","project-uuid","provider","model",Stateless)
 if err!=nil{t.Fatal(err)}
 x.History=append(x.History,HistoryItem{Type:"user",Content:"Original user goal: inspect the code and complete the task"})
 x,err=store.Save(x,0);if err!=nil{t.Fatal(err)}
 for n:=0;n<220;n++{
  id:=fmt.Sprintf("collect-%04d",n)
  x.History=append(x.History,
   HistoryItem{Type:"function_call",CallID:id,Name:"taskdeck_collect_workspace",Arguments:`{"actions":[{"type":"ls","path":"."}]}`},
   HistoryItem{Type:"function_call_output",CallID:id,Content:strings.Repeat("Verified read-only source observation Xin chào\n",160)})
  x,err=store.Save(x,x.Revision)
  if err!=nil{t.Fatalf("Collection #%d failed before completion: %v",n,err)}
 }
 if x.HistoryArchiveParts<2 || x.ArchivedHistoryItems<200 {
  t.Fatalf("unbounded read history was not checkpointed: parts=%d archived=%d",x.HistoryArchiveParts,x.ArchivedHistoryItems)
 }
 if len(x.History)>=archiveHistoryThreshold {t.Fatalf("live session grew without bound: %d",len(x.History))}
 if x.History[0].Type!="user" || !strings.Contains(x.History[0].Content,"Original user goal"){
  t.Fatal("initial task instructions were lost during archival")
 }
 latest:=x.History[len(x.History)-1]
 if latest.Type!="function_call_output" || latest.CallID!="collect-0219" {t.Fatal("latest verified evidence was lost")}
 opened,err:=NewStore(dir);if err!=nil{t.Fatal(err)}
 got,err:=opened.Get(x.ID,"local");if err!=nil{t.Fatal(err)}
 if got.ArchivedHistoryItems!=x.ArchivedHistoryItems || got.HistoryArchiveParts!=x.HistoryArchiveParts{
  t.Fatal("archive checkpoint metadata was not durable after reopening")
 }
 total:=0
 for part:=uint64(1);part<=got.HistoryArchiveParts;part++{
  items,e:=opened.ArchivedCollectionHistory(x.ID,"local",part)
  if e!=nil{t.Fatalf("cannot load verified historical part %d: %v",part,e)}
  total+=len(items)
  if _,e:=opened.ArchivedCollectionHistory(x.ID,"another-owner",part);!errors.Is(e,ErrNotFound){
   t.Fatal("historical source leaked across owners")
  }
 }
 if uint64(total)!=got.ArchivedHistoryItems {t.Fatalf("evidence count mismatch: %d vs %d",total,got.ArchivedHistoryItems)}
 if err:=opened.Delete(x.ID,"local",got.Revision);err!=nil{t.Fatal(err)}
 for part:=uint64(1);part<=got.HistoryArchiveParts;part++{
  if _,err:=os.Stat(opened.historyArchivePath(x.ID,part));!os.IsNotExist(err){
   t.Fatalf("deleting session retained private archive %d: %v",part,err)
  }
 }
}

func TestCollectionHistoryArchiveNeverSeparatesOrDropsPatchEvidence(t *testing.T){
 dir:=filepath.Join(t.TempDir(),"private")
 store,err:=NewStore(dir);if err!=nil{t.Fatal(err)}
 x,err:=NewSession("local","/example","project-uuid","provider","model",Stateless);if err!=nil{t.Fatal(err)}
 x.History=append(x.History,HistoryItem{Type:"user",Content:"Keep my original task"})
 x,err=store.Save(x,0);if err!=nil{t.Fatal(err)}
 for n:=0;n<145;n++{
  id:=fmt.Sprintf("read-%d",n)
  x.History=append(x.History,
    HistoryItem{Type:"function_call",CallID:id,Name:"taskdeck_collect_workspace",Arguments:"{}"},
    HistoryItem{Type:"function_call_output",CallID:id,Content:"read result"})
  if n==65{
   x.History=append(x.History,HistoryItem{Type:"function_call",CallID:"patch-1",Name:"taskdeck_submit_patch",Arguments:"{}"},
    HistoryItem{Type:"function_call_output",CallID:"patch-1",Content:`{"status":"PASS","rc":0}`})
   x.ToolCalls=append(x.ToolCalls,ToolCallRecord{CallID:"patch-1",Name:"taskdeck_submit_patch",
    Status:"done",Result:`{"status":"PASS","rc":0}`,FeedbackSent:true,FeedbackStatus:"acknowledged"})
  }
  x,err=store.Save(x,x.Revision)
  if err!=nil{t.Fatalf("failed at n=%d: %v",n,err)}
 }
 var call,output bool
 for _,it:=range x.History{
  if it.CallID=="patch-1"{
   if it.Type=="function_call"{call=true}
   if it.Type=="function_call_output"{output=true}
  }
 }
 if !call||!output||len(x.ToolCalls)!=1{t.Fatal("archiving altered a native Patch approval/result pair")}
}


func TestCurrentTextCollectionFallbackArchivesWithoutLosingHumanMessages(t *testing.T){
 store,err:=NewStore(filepath.Join(t.TempDir(),"private"));if err!=nil{t.Fatal(err)}
 x,err:=NewSession("local","/project","id","provider","model",Stateless);if err!=nil{t.Fatal(err)}
 x.History=[]HistoryItem{{Type:"user",Content:"Original task"}}
 x,err=store.Save(x,0);if err!=nil{t.Fatal(err)}
 for i:=0;i<140;i++{
  x.History=append(x.History,HistoryItem{Type:"assistant",Content:`{"project":{"key":"p","id":"id"},"actions":[{"type":"file","path":"a"}]}`},HistoryItem{Type:"user",Content:NativeCollectionTextObservationPrefix+`{"status":"INCOMPLETE","sequence":`+fmt.Sprint(i)+`}`})
  if i==5{x.History=append(x.History,HistoryItem{Type:"user",Content:"A real owner instruction: preserve this"})}
  x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 }
 if x.HistoryArchiveParts==0{t.Fatal("text observations were not archived")}
 total:=0
 for _,it:=range x.History{if strings.HasPrefix(it.Content,NativeCollectionTextObservationPrefix){total++}}
 for i:=uint64(1);i<=x.HistoryArchiveParts;i++{
  items,err:=store.ArchivedCollectionHistory(x.ID,x.Owner,i);if err!=nil{t.Fatal(err)}
  for _,it:=range items{if strings.HasPrefix(it.Content,NativeCollectionTextObservationPrefix){total++}}
 }
 if total!=140||!strings.Contains(fmt.Sprint(x.History),"A real owner instruction: preserve this"){t.Fatal("fallback receipt or owner goal lost")}
}


// The old prefix contained 137 scheduler messages and Patch pairs, but
// no archivable Collection pairs. Adding the 257th item must not fail.
func TestArchiveStandaloneContinuationsAtLegacyHistoryLimit(t *testing.T){
 store,err:=NewStore(filepath.Join(t.TempDir(),"private"));if err!=nil{t.Fatal(err)}
 x,err:=NewSession("local","/project","id","provider","model",Stateless);if err!=nil{t.Fatal(err)}
 x.History=[]HistoryItem{{Type:"user",Content:"Original owner goal"}}
 template:=func(i int)string{return fmt.Sprintf("TaskDeck user-authorized continuation of the ORIGINAL unfinished conversation, NOT a new task. The previous provider turn is NEEDS_CONTINUATION (advisory only). Its proposed next step is %q. Verify this against the ORIGINAL user goal and actual native receipts; inspect the claimed checkpoint with read-only Collection before relying on it. Do not repeat a generic progress report. Do the next feasible concrete action and report actual evidence. Never claim success without independent proof; never bypass native Patch approval or reissue an ambiguous tool request.",fmt.Sprintf("step %d",i))}
 generated:=map[string]int{}
 for i:=0;i<137;i++{msg:=template(i);generated[msg]++;x.History=append(x.History,HistoryItem{Type:"user",Content:msg})}
 x.History=append(x.History,HistoryItem{Type:"user",Content:"Owner instruction: do not enable pending dispatch"})
 for i:=0;i<11;i++{
  id:=fmt.Sprintf("patch-%d",i)
  x.History=append(x.History,HistoryItem{Type:"function_call",Name:"taskdeck_submit_patch",CallID:id,Arguments:"{}"},HistoryItem{Type:"function_call_output",CallID:id,Content:"PASS"})
  x.ToolCalls=append(x.ToolCalls,ToolCallRecord{Name:"taskdeck_submit_patch",CallID:id,Status:"done",Result:"PASS",FeedbackSent:true,FeedbackStatus:"acknowledged"})
 }
 for len(x.History)<255{x.History=append(x.History,HistoryItem{Type:"assistant",Content:"recent update"})}
 x.History=append(x.History,HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"pending-read",Arguments:"{}"})
 x.Status="requesting_ai"
 x.Revision=1
 if err:=validateSession(x);err!=nil{t.Fatal(err)}
 raw,err:=json.Marshal(x);if err!=nil{t.Fatal(err)}
 // Seed an old valid session directly, before new archival takes effect.
 if err=store.withLock(func() error { return os.WriteFile(store.file(x.ID),raw,0600) });err!=nil{t.Fatal(err)}
 x,err=store.Get(x.ID,"local");if err!=nil{t.Fatal(err)}
 if len(x.History)!=256{t.Fatal("old saturation fixture not reproduced")}
 x.History=append(x.History,HistoryItem{Type:"function_call_output",CallID:"pending-read",Content:"verified native receipt"})
 x.AppendEvent("collect_observed","requesting_ai","pending-read","")
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatalf("257th item failed: %v",err)}
 if len(x.History)>=256||x.HistoryArchiveParts==0||len(x.ToolCalls)!=11{t.Fatal("history capacity or Patch commitments lost")}
 if x.History[0].Content!="Original owner goal"||!strings.Contains(fmt.Sprint(x.History),"Owner instruction: do not enable pending dispatch"){t.Fatal("owner goal lost")}
 if x.History[len(x.History)-1].Content!="verified native receipt"{t.Fatal("current receipt lost")}
 for _,it:=range x.History{if _,ok:=generated[it.Content];ok{generated[it.Content]--}}
 for part:=uint64(1);part<=x.HistoryArchiveParts;part++{
  rows,e:=store.ArchivedCollectionHistory(x.ID,"local",part);if e!=nil{t.Fatal(e)}
  for _,it:=range rows{if _,ok:=generated[it.Content];ok{generated[it.Content]--}}
 }
 for msg,n:=range generated{if n!=0{t.Fatalf("generated message not preserved exactly once: %d %s",n,msg)}}
 for i:=137;i<450;i++{
  x.History=append(x.History,HistoryItem{Type:"user",Content:template(i)})
  x,err=store.Save(x,x.Revision);if err!=nil{t.Fatalf("continuation %d: %v",i,err)}
 }
}

func TestHistoryArchiveRetainsFullHistoryBelowActualLimits(t *testing.T){
 store,err:=NewStore(filepath.Join(t.TempDir(),"private"));if err!=nil{t.Fatal(err)}
 x,err:=NewSession("local","/project","id","provider","model",Stateless);if err!=nil{t.Fatal(err)}
 x.History=[]HistoryItem{{Type:"user",Content:"Original goal"}}
 for i:=0;i<85;i++{
  id:=fmt.Sprintf("read-%d",i)
  x.History=append(x.History,HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:id,Arguments:"{}"},HistoryItem{Type:"function_call_output",CallID:id,Content:strings.Repeat("verified source ",1400)})
 }
 expected:=len(x.History)
 x,err=store.Save(x,0);if err!=nil{t.Fatal(err)}
 if len(x.History)!=expected||x.HistoryArchiveParts!=0{t.Fatalf("premature archive: %d/%d parts=%d",len(x.History),expected,x.HistoryArchiveParts)}
}

func TestArchiveCompletedManifestPairsAtHistoryLimit(t *testing.T){
 store,err:=NewStore(filepath.Join(t.TempDir(),"private"));if err!=nil{t.Fatal(err)}
 x,err:=NewSession("local","/project","id","provider","model",Stateless);if err!=nil{t.Fatal(err)}
 x.History=[]HistoryItem{{Type:"user",Content:"Original owner goal"}}
 for i:=0;i<127;i++{
  id:=fmt.Sprintf("manifest-%d",i)
  x.History=append(x.History,HistoryItem{Type:"function_call",CallID:id,Name:AIManifestToolName,Arguments:"{}"},HistoryItem{Type:"function_call_output",CallID:id,Content:"manifest observation"})
 }
 x.History=append(x.History,HistoryItem{Type:"function_call",CallID:"pending-read",Name:"taskdeck_collect_workspace",Arguments:"{}"})
 x.Status="requesting_ai"
 x,err=store.Save(x,0);if err!=nil{t.Fatal(err)}
 if len(x.History)!=256{t.Fatalf("expected exact limit, got %d",len(x.History))}
 x.History=append(x.History,HistoryItem{Type:"function_call_output",CallID:"pending-read",Content:"exact native receipt"})
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 if len(x.History)>=256||x.HistoryArchiveParts==0||x.History[0].Content!="Original owner goal"||x.History[len(x.History)-1].Content!="exact native receipt"{t.Fatal("archive did not preserve active evidence")}
 seen:=map[string]int{}
 for _,it:=range x.History{if it.Type=="function_call"&&it.Name==AIManifestToolName{seen[it.CallID]++}}
 for part:=uint64(1);part<=x.HistoryArchiveParts;part++{
  rows,e:=store.ArchivedCollectionHistory(x.ID,x.Owner,part);if e!=nil{t.Fatal(e)}
  for i:=0;i<len(rows);i+=2{
   if i+1>=len(rows)||rows[i].Name!=AIManifestToolName||rows[i+1].Type!="function_call_output"||rows[i].CallID!=rows[i+1].CallID{t.Fatal("broken archived pair")}
   seen[rows[i].CallID]++
  }
 }
 if len(seen)!=127{t.Fatalf("lost manifest evidence: %d",len(seen))}
 for _,n:=range seen{if n!=1{t.Fatal("duplicate archived evidence")}}
}

func TestHistoryArchiveNotesDoNotReduceJournalCapacity(t *testing.T){
 store,err:=NewStore(filepath.Join(t.TempDir(),"private"));if err!=nil{t.Fatal(err)}
 x,err:=NewSession("local","/project","id","provider","model",Stateless);if err!=nil{t.Fatal(err)}
 x.History=[]HistoryItem{{Type:"user",Content:"Original goal"}}
 for i:=0;i<129;i++{
  id:=fmt.Sprintf("read-%d",i)
  x.History=append(x.History,HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:id,Arguments:"{}"},HistoryItem{Type:"function_call_output",CallID:id,Content:"source evidence"})
 }
 x,err=store.Save(x,0);if err!=nil{t.Fatal(err)}
 parts:=x.HistoryArchiveParts
 if parts==0{t.Fatal("fixture did not archive")}
 for len(x.History)<maxItems{x.History=append(x.History,HistoryItem{Type:"assistant",Content:fmt.Sprintf("Decision %d",len(x.History))})}
 before,_:=json.Marshal(x.History)
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 after,_:=json.Marshal(x.History)
 if parts!=x.HistoryArchiveParts||string(before)!=string(after){t.Fatal("premature archival due to provider-only metadata")}
 x.History=append(x.History,HistoryItem{Type:"assistant",Content:"New decision"})
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 if x.HistoryArchiveParts!=parts+1||x.History[len(x.History)-1].Content!="New decision"{t.Fatal("real storage boundary not handled")}
}

func TestOrderedCollectionArchiveRestoresExactInterleaving(t *testing.T){
 store,e:=NewStore(filepath.Join(t.TempDir(),"private"));if e!=nil{t.Fatal(e)}
 x,e:=NewSession("local","/project","id","provider","model",Stateless);if e!=nil{t.Fatal(e)}
 x.History=[]HistoryItem{{Type:"user",Content:"Original goal"}}
 for i:=0;i<230;i++{
  id:=fmt.Sprintf("read-%d",i)
  x.History=append(x.History,HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:id,Arguments:`{"c":"read a"}`},HistoryItem{Type:"function_call_output",CallID:id,Content:"source "+id})
  if i%25==0{x.History=append(x.History,HistoryItem{Type:"user",Content:"Owner decision "+id},HistoryItem{Type:"assistant",Content:"Finding "+id})}
  if i==0 {x,e=store.Save(x,0);if e!=nil{t.Fatal(e)}}
  if i==140{
   x,e=store.Save(x,x.Revision);if e!=nil{t.Fatal(e)}
   p,n,why,e:=store.RestoreOrderedCollectionHistory(x)
   if e!=nil||n==0||why!="complete"{t.Fatal("first restore",n,why,e)}
   // Check the second archive against the original full prefix below.
   _=p
  }
 }
 // Reconstruct the original transcript independently of archived metadata.
 expected:=[]HistoryItem{{Type:"user",Content:"Original goal"}}
 for i:=0;i<230;i++{
  id:=fmt.Sprintf("read-%d",i)
  expected=append(expected,HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:id,Arguments:`{"c":"read a"}`},HistoryItem{Type:"function_call_output",CallID:id,Content:"source "+id})
  if i%25==0{expected=append(expected,HistoryItem{Type:"user",Content:"Owner decision "+id},HistoryItem{Type:"assistant",Content:"Finding "+id})}
 }
 x,e=store.Save(x,x.Revision);if e!=nil{t.Fatal(e)}
 before,_:=json.Marshal(x.History)
 p,n,why,e:=store.RestoreOrderedCollectionHistory(x)
 want,_:=json.Marshal(expected);got,_:=json.Marshal(p.History)
 if e!=nil||why!="complete"||x.HistoryArchiveParts<2||n==0||p.ArchivedHistoryItems!=0||p.HistoryArchiveParts!=0||string(want)!=string(got){t.Fatal("ordered archive reconstruction failed",n,why,e)}
 saved,e:=store.Get(x.ID,x.Owner);if e!=nil{t.Fatal(e)}
 after,_:=json.Marshal(saved.History)
 if string(before)!=string(after)||saved.HistoryArchiveParts!=x.HistoryArchiveParts{t.Fatal("projection mutated journal")}
 other:=x;other.Owner="other"
 if _,_,_,e=store.RestoreOrderedCollectionHistory(other);!errors.Is(e,ErrNotFound){t.Fatal("cross-owner restore admitted",e)}
 stale:=x;stale.Revision++
 if _,_,_,e=store.RestoreOrderedCollectionHistory(stale);!errors.Is(e,ErrStaleRevision){t.Fatal("stale projection admitted",e)}
 altered:=x;altered.History=append([]HistoryItem(nil),x.History...);altered.History[0].Content="changed anchor"
 if _,n,why,e=store.RestoreOrderedCollectionHistory(altered);e!=nil||n!=0||why!="retained_prefix_changed"{t.Fatal("unverified prefix restored",n,why,e)}
 // Legacy readers retain the exact Items checksum; missing order is not
 // an invitation to prepend old observations in a guessed sequence.
 path:=store.historyArchivePath(x.ID,x.HistoryArchiveParts)
 raw,e:=os.ReadFile(path);if e!=nil{t.Fatal(e)}
 var rec historyArchiveSegment
 if json.Unmarshal(raw,&rec)!=nil{t.Fatal("invalid archive fixture")}
 rec.Order=nil;rec.OrderSHA256=""
 raw,_=json.Marshal(rec);if e=os.WriteFile(path,raw,0600);e!=nil{t.Fatal(e)}
 if _,n,why,e=store.RestoreOrderedCollectionHistory(x);e!=nil||n!=0||why!="legacy_order_unavailable"{t.Fatal("legacy order guessed",n,why,e)}
 if _,e=store.ArchivedCollectionHistory(x.ID,x.Owner,x.HistoryArchiveParts);e!=nil{t.Fatal("legacy audit unavailable",e)}
}


func TestArchiveInterleavedReadBatchesAndRestoreExactOrder(t *testing.T){
 dir:=filepath.Join(t.TempDir(),"private")
 store,e:=NewStore(dir);if e!=nil{t.Fatal(e)}
 x,e:=NewSession("local","/project","id","provider","model",Stateless);if e!=nil{t.Fatal(e)}
 x.History=[]HistoryItem{{Type:"user",Content:"Original goal"}}
 for i:=0;i<70;i++{
  a,b:=fmt.Sprintf("collect-%d",i),fmt.Sprintf("manifest-%d",i)
  x.History=append(x.History,HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:a,Arguments:"{}"},HistoryItem{Type:"function_call",Name:AIManifestToolName,CallID:b,Arguments:"{}"})
  if i==5{x.History=append(x.History,HistoryItem{Type:"user",Content:"Preserve the existing schema"})}
  x.History=append(x.History,HistoryItem{Type:"function_call_output",CallID:a,Content:"exact result "+a},HistoryItem{Type:"function_call_output",CallID:b,Content:"exact result "+b})
 }
 expected,_:=json.Marshal(x.History)
 x,e=store.Save(x,0);if e!=nil||x.HistoryArchiveParts==0||len(x.History)>maxItems{t.Fatal("interleaved history saturated journal",e)}
 if !strings.Contains(fmt.Sprint(x.History),"Preserve the existing schema"){t.Fatal("owner instruction archived")}
 store,e=NewStore(dir);if e!=nil{t.Fatal(e)}
 projected,_,n,why,e:=store.RestoreOrderedHistory(x)
 if e!=nil||n==0||why!="complete"{t.Fatal("restore failed",n,why,e)}
 actual,_:=json.Marshal(projected.History)
 if string(expected)!=string(actual){t.Fatal("interleaved restore altered source order")}
 recall,e:=store.RecallJournalReceipt(x.ID,x.Owner,x.Workspace,x.ProjectID,x.Revision,BodyDigest([]byte("exact result collect-0")),1,512)
 if e!=nil||recall.Text!="exact result collect-0"||recall.Partial{t.Fatal("archived batch receipt recall",e)}
}

func TestArchiveReadPairSelectionRejectsAmbiguousAndProtectedEndpoints(t *testing.T){
 call:=func(id,name string)HistoryItem{return HistoryItem{Type:"function_call",CallID:id,Name:name,Arguments:"{}"}}
 output:=func(id string)HistoryItem{return HistoryItem{Type:"function_call_output",CallID:id,Content:"receipt"}}
 h:=[]HistoryItem{{Type:"user",Content:"goal"},
 call("a","taskdeck_collect_workspace"),call("b",AIManifestToolName),output("a"),output("b"),
 call("protected","taskdeck_collect_workspace"),output("protected"),
 call("mutation","taskdeck_submit_patch"),output("mutation"),
 call("duplicate","taskdeck_collect_workspace"),output("duplicate"),
 call("pending","taskdeck_collect_workspace"),call("boundary","taskdeck_collect_workspace"),
 output("duplicate"),output("boundary")}
 removed:=make([]bool,len(h))
 markCompletedArchiveReads(h,13,map[string]bool{"protected":true},removed)
 for i,got:=range removed{if got!=(i>=1&&i<=4){t.Fatal("unsafe archival endpoint",i,got)}}
}
