package agentchat

import (
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"
)

func TestHandoffRegeneratedEverySessionRevision(t *testing.T){
 store,err:=NewStore(filepath.Join(t.TempDir(),"private","agent"))
 if err!=nil{t.Fatal(err)}
 x,err:=NewSession("local","/workspace/test","project-uuid","provider","model",Stateless)
 if err!=nil{t.Fatal(err)}
 x.History=append(x.History,HistoryItem{Type:"user",Content:"Build all required modules and verify the results"})
 x,err=store.Save(x,0)
 if err!=nil{t.Fatal(err)}
 x.History=append(x.History,HistoryItem{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"collect-1",
  Arguments:"{\"actions\":[{\"type\":\"read\",\"path\":\"source/main.go\"}]}"})
 x.History=append(x.History,HistoryItem{Type:"function_call_output",CallID:"collect-1",
  Content:"{\"results\":[{\"files\":[{\"path\":\"source/main.go\",\"content\":\"secret source text\"}]}]}"})
 x.Status="requesting_ai"
 x.AppendEvent("collect_observed","requesting_ai","collect-1","")
 x,err=store.Save(x,x.Revision)
 if err!=nil{t.Fatal(err)}
 handoff,rev,err:=store.Handoff(x.ID,"local")
 if err!=nil{t.Fatal(err)}
 if rev!=x.Revision||!strings.Contains(handoff,"Build all required modules")||
  !strings.Contains(handoff,"source/main.go")||!strings.Contains(handoff,"collect-1")||
  !strings.Contains(handoff,"requesting_ai"){
  t.Fatalf("handoff omitted verified task state:\n%s",handoff)
 }
 if strings.Contains(handoff,"secret source text"){t.Fatal("handoff includes unbounded file contents")}
 recorded,err:=os.ReadFile(store.handoffFile(x.ID))
 if err!=nil||string(recorded)!=handoff{t.Fatalf("materialized checkpoint is stale: %v",err)}
 x.Status="completed"
 x.AppendEvent("turn_finished","completed","","")
 x,err=store.Save(x,x.Revision)
 if err!=nil{t.Fatal(err)}
 updated,rev,err:=store.Handoff(x.ID,"local")
 if err!=nil||rev!=x.Revision||!strings.Contains(updated,"turn_finished")||
  !strings.Contains(updated,"does NOT prove the user's whole plan") {
  t.Fatalf("completed turn should not assert task completion: %v\n%s",err,updated)
 }
 if _,_,err:=store.Handoff(x.ID,"different-owner");err!=ErrNotFound{t.Fatal("handoff leaked to another owner")}
 if err:=store.Delete(x.ID,"local",x.Revision);err!=nil{t.Fatal(err)}
 if _,err:=os.Stat(store.handoffFile(x.ID));!os.IsNotExist(err){t.Fatal("deleted session left handoff on disk")}
}
func TestHandoffInterruptDoesNotAuthorizeDuplicatePatch(t *testing.T){
 x:=Session{ID:"id",ProjectID:"project",Status:"failed",
  History:[]HistoryItem{{Type:"user",Content:"Fix failing code"}},
  ToolCalls:[]ToolCallRecord{{CallID:"patch-1",Status:"done",FeedbackStatus:"unknown",FeedbackSent:true,RunID:"run-1",Result:"PASS"}},
 }
 out:=HandoffMarkdown(x)
 if !strings.Contains(out,"Needs manual/provider reconciliation")||
  !strings.Contains(out,"Never automatically resend ambiguous Patch feedback")||
  !strings.Contains(out,"run-1"){t.Fatalf("unsafe or incomplete recovery instructions: %s",out)}
}

func TestHandoffShowsUntrustedModelSuggestionWithoutGrantingCompletion(t *testing.T){
 p,err:=NewTaskPlan("Fix source",[]TaskPlanStep{
  {ID:"verify",Title:"Verify",Acceptance:"Check full source read"},
 })
 if err!=nil{t.Fatal(err)}
 x:=Session{ID:"s1",ProjectID:"project",Status:"completed",TaskPlan:p}
 CaptureTaskEvidenceSuggestion(&x,"resp-1",suggestionText("verify","full_file_read","collect-42","src/main.go"))
 handoff:=HandoffMarkdown(x)
 for _,needle:=range []string{"Model-suggested evidence pointers","UNTRUSTED",
  "collect-42","resp-1","Requires separate owner review"}{
  if !strings.Contains(handoff,needle){t.Fatalf("handoff omitted %q:\n%s",needle,handoff)}
 }
 if TaskPlanAllDone(x.TaskPlan)||x.TaskPlan.Steps[0].Status=="done"||
  x.TaskPlan.Steps[0].AutoCheck!=nil{
  t.Fatal("handoff suggestion became accepted milestone")
 }
}

func TestHandoffPlanIncludesRetirementWithoutClaimingRollback(t *testing.T){
 p,err:=NewTaskPlan("Repair and retest",[]TaskPlanStep{{ID:"fix",Title:"Fix source",Acceptance:"Verified corrective PATCH and retest"}})
 if err!=nil{t.Fatal(err)}
 digest:=strings.Repeat("a",64)
 x:=Session{ID:"s1",ProjectID:"project",Status:"completed",TaskPlan:p,ToolCalls:[]ToolCallRecord{
  {Name:"taskdeck_submit_patch",CallID:"failed-test",Status:"error",RunID:"native-failure",PackageSHA256:digest,FeedbackStatus:"acknowledged",
   FailedQueueRetirement:&FailedQueueRetirement{Status:"retired",RunID:"native-failure",PackageSHA256:digest,Archive:"patchs/ignore/agent-failed-"+digest+".zip",ObservedAt:time.Now().UTC()}},
 }}
 RecordTurnDisposition(&x,"Blocked by missing predecessor disposition.")
 text:=HandoffMarkdown(x)
 for _,want:=range []string{"Durable task plan","Repair and retest","Native queue lifecycle (journal observation): retired","native-failure",digest,"Not rollback, not source-integrity proof","not proof of a native planning refusal"}{
  if !strings.Contains(text,want){t.Fatalf("handoff omitted %q: %s",want,text)}
 }
 if TaskPlanAllDone(x.TaskPlan){t.Fatal("retirement incorrectly accepted the plan")}
}


func TestHandoffRepairsMissingStaleAndUnwritableDerivativeAfterReopen(t *testing.T){
 dir:=filepath.Join(t.TempDir(),"private","agent")
 store,err:=NewStore(dir);if err!=nil{t.Fatal(err)}
 x,err:=NewSession("local","/workspace/test","project-uuid","provider","model",Stateless);if err!=nil{t.Fatal(err)}
 x.History=append(x.History,HistoryItem{Type:"user",Content:"Repair then verify"})
 x.TaskPlan,err=NewTaskPlan("Repair and retest",[]TaskPlanStep{{ID:"repair",Title:"Repair source",Acceptance:"Verified native result"}})
 if err!=nil{t.Fatal(err)}
 x,err=store.Save(x,0);if err!=nil{t.Fatal(err)}
 file:=store.handoffFile(x.ID)
 stale,err:=os.ReadFile(file);if err!=nil{t.Fatal(err)}
 x.TaskPlan.AutoContinue=true
 x.AppendEvent("plan_continued",x.Status,"","repair")
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 expected:=HandoffMarkdown(x)
 if string(stale)==expected{t.Fatal("fixture must contain an older revision")}
 for _,kind:=range []string{"stale","missing","unwritable"}{
  t.Run(kind,func(t *testing.T){
   if err:=os.Remove(file);err!=nil&&!os.IsNotExist(err){t.Fatal(err)}
   switch kind{
   case "stale":if err:=os.WriteFile(file,stale,0600);err!=nil{t.Fatal(err)}
   case "unwritable":if err:=os.Mkdir(file,0700);err!=nil{t.Fatal(err)}
   }
   reopened,err:=NewStore(dir);if err!=nil{t.Fatal(err)}
   // Unauthorized reads must not repair or materialize another owner's file.
   if _,_,err=reopened.Handoff(x.ID,"different-owner");err!=ErrNotFound{t.Fatal("owner check lost",err)}
   if kind=="missing"{if _,err=os.Stat(file);!os.IsNotExist(err){t.Fatal("denied read created handoff")}}
   got,revision,err:=reopened.Handoff(x.ID,"local")
   if err!=nil||got!=expected||revision!=x.Revision{t.Fatal("canonical handoff not available after reopening",err)}
   canonical,err:=reopened.Get(x.ID,"local")
   if err!=nil||canonical.Revision!=x.Revision||!canonical.TaskPlan.AutoContinue||TaskPlanAllDone(canonical.TaskPlan){t.Fatal("derivative repair modified canonical plan",err)}
   if kind=="unwritable"{
    if err:=os.Remove(file);err!=nil{t.Fatal(err)}
    return
   }
   materialized,err:=os.ReadFile(file)
   if err!=nil||string(materialized)!=expected{t.Fatal("derivative was not repaired",err)}
   info,err:=os.Stat(file);if err!=nil||info.Mode().Perm()!=0600{t.Fatal("handoff permission not private",err)}
  })
 }
 // Rebuild from the committed journal, then remove it with the session.
 if _,_,err:=store.Handoff(x.ID,"local");err!=nil{t.Fatal(err)}
 if err:=store.Delete(x.ID,"local",x.Revision);err!=nil{t.Fatal(err)}
 if _,_,err:=store.Handoff(x.ID,"local");err!=ErrNotFound{t.Fatal("deleted session resurrected",err)}
 if _,err:=os.Stat(file);!os.IsNotExist(err){t.Fatal("deleted handoff resurrected")}
}
