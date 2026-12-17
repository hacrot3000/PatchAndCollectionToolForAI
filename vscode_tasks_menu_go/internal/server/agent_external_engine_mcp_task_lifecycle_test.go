package server
import(
 "context"
 "os"
 "strings"
 "testing"
 "time"
 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/tasks"
)
func TestExternalMCPTaskDurableLaunchEvidence(t *testing.T){
 ctx:=context.Background();root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 g,e:=OpenExternalRunGate(ctx,root,&externalCatalogAuth{},&gateProof{terminal:true});if e!=nil{t.Fatal(e)};defer g.Close()
 ref:=gateRef(t.TempDir(),"one")
 if _,e=g.Submit(ctx,&externalGateEngine{},ref,agentengine.SubmitRequest{MessageID:"m",Text:"fresh"});e!=nil{t.Fatal(e)}
 id:="tdmcp_"+strings.Repeat("a",64);pin:=strings.Repeat("b",64)
 dir:=t.TempDir();if e=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 reviews,e:=OpenExternalMCPReviews(dir,g,&mcpReviewFixtureResolver{pin});if e!=nil{t.Fatal(e)}
 req:=agentengine.MCPRequest{OperationID:id,Tool:"run_task",Arguments:[]byte(`{"task_id":"1"}`)}
 _=reviews.prepare(ctx,ref,req)
 views,e:=reviews.ListReviews(ctx,ref);if e!=nil||len(views)!=1{t.Fatal(views,e)}
 yes:=true;if e=reviews.DecideReview(ctx,ref,agentengine.MCPReviewDecision{ID:id,Fingerprint:views[0].Fingerprint,Allow:&yes,ConfirmResult:true});e!=nil{t.Fatal(e)}
 if e=g.BeginEffect(ctx,ref,req);e!=nil{t.Fatal(e)}
 if e=reviews.ConsumeReview(ctx,ref,req);e!=nil{t.Fatal(e)}
 defer func(){_ = g.FinishEffect(ctx,ref,id,req.Tool,agentengine.SubmitReceipt{Certainty:agentengine.Accepted,ExternalMessageID:strings.Repeat("e",64),Correlation:id});_ = g.Settle(ctx,ref,"m")}()
 executor:=&ExternalMCPTaskExecutor{Reviews:reviews}
 plan:=ExternalTaskLaunchPlan{Ref:ref,OperationID:id,CatalogSHA256:strings.Repeat("c",64),ExecutionPin:pin,Spec:tasks.Execution{TaskID:1}}
 binding,e:=executor.begin(ctx,plan);if e!=nil{t.Fatal(e)}
 if _,e=executor.begin(ctx,plan);e==nil{t.Fatal("duplicate launch intent")}
 running:=ExternalTaskEvidence{Binding:binding,RunID:"task-run",State:"running"}
 if e=executor.record(ctx,binding,running);e!=nil{t.Fatal(e)}
 if e=g.Settle(ctx,ref,"m");e==nil{t.Fatal("running task released lease")}
 exit:=0;done:=running;done.State="settled";done.ExitCode=&exit
 if e=executor.record(ctx,binding,done);e==nil{t.Fatal("exit-only evidence")}
 done.SettlementProof=strings.Repeat("d",64)
 if e=executor.record(ctx,binding,done);e!=nil{t.Fatal(e)}
 if e=executor.record(ctx,binding,running);e==nil{t.Fatal("settlement regressed")}
 saved,e:=reviews.read(id);if e!=nil||saved.Task==nil||saved.Task.Evidence==nil||saved.Task.Evidence.State!="settled"||saved.Task.StartedAt>time.Now().Unix(){t.Fatal(saved,e)}
}
