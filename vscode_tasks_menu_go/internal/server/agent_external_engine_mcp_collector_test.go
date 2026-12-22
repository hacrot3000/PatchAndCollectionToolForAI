package server

import (
 "context"
 "errors"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/mcpbridge"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
 "bletonfc/vscode_tasks_menu/internal/session"
 "bletonfc/vscode_tasks_menu/internal/tasks"
)

func TestExternalMCPCollectorSignedReceipt(t *testing.T){
 ctx:=context.Background()
 s,_:=newAgentConversationFixture(t,"stateless")
 root,err:=filepath.EvalSymlinks(s.Workspace);if err!=nil{t.Fatal(err)}
 ident,err:=patchtool.ReadProjectIdentity(root);if err!=nil{t.Fatal(err)}
 project,err:=s.agentProviderProjectScope();if err!=nil{t.Fatal(err)}
 ref:=gateRef(root,"ext_1234567890123456");ref.Scope.NativeUUID=ident.ID;ref.Scope.ProjectID=project
 private:=func()string{p:=t.TempDir();if e:=os.Chmod(p,0700);e!=nil{t.Fatal(e)};return p}
 bindings,err:=agentengine.NewBindingStore(private());if err!=nil{t.Fatal(err)}
 if err=bindings.Create(ref.Scope,agentengine.Binding{SchemaVersion:1,ConversationID:ref.ConversationID,Ref:ref});err!=nil{t.Fatal(err)}
 auth:=&externalCatalogAuth{};policy:=&externalCatalogFixturePolicy{}
 reads:=&ExternalMCPReadBackend{Server:s,Authz:auth,Policy:policy,Bindings:bindings}
 collector:=&ExternalMCPCollector{Reads:reads}
 zero:=0
 stamp:=time.Now().UTC().Format(time.RFC3339)
 meta:=session.Metadata{ID:"signed-task-7",TaskID:7,Kind:tasks.SessionKindTask,Cwd:root,OwnerUserID:"local",
 ProjectID:ident.ID,Status:"exited",ExitCode:&zero,CommandPreview:"PRIVATE_COMMAND",CommandSHA256:strings.Repeat("a",64),StartedAt:stamp,EndedAt:stamp}
 if err=s.recordNativeTaskRunReceipt(meta);err!=nil{t.Fatal(err)}
 req:=agentengine.MCPRequest{OperationID:"tdmcp_"+strings.Repeat("b",64),Tool:"collect_specialized",Arguments:[]byte(`{"collector_id":"native_task_receipt","input_ref":"signed-task-7"}`)}
 target,err:=collector.ReviewTarget(ctx,ref,req);if err!=nil||!strings.Contains(target.Label,"signed-task-7")||strings.Contains(target.Label,"PRIVATE_COMMAND"){t.Fatal(target,err)}
 if r,e:=collector.Execute(ctx,ref,req);e==nil||r.Certainty!=agentengine.NotAccepted{t.Fatal("unreviewed collector",r,e)}
 for _,raw:=range []string{`{"collector_id":"native_task_receipt","input_ref":"../outside"}`,`{"collector_id":"native_task_receipt","input_ref":"one","input_ref":"two"}`,`{"collector_id":"native_task_receipt"}`,`{"collector_id":"other","input_ref":"one"}`,`{"collector_id":"native_task_receipt","input_ref":"one","command":"whoami"}`}{
  if _,_,e:=externalCollectorArguments([]byte(raw));e==nil{t.Fatal("invalid arguments accepted",raw)}
 }
 resource,err:=externalMCPPolicyResource(req);if err!=nil||resource!="native_task_receipt:signed-task-7"{t.Fatal(resource,err)}
 grant:=ExternalMCPCapabilityGrant{Scope:ref.Scope,RuntimeID:ref.RuntimeID,RuntimeGeneration:ref.RuntimeGeneration,Tools:map[string][]string{"collect_specialized":{resource}}}
 if _,err=externalMCPGrantPin(grant,false);err!=nil{t.Fatal(err)}
 if externalMCPResourceAllowed(grant,req.Tool,"native_task_receipt:other"){t.Fatal("grant crossed receipt")}
 grant.Tools[req.Tool]=[]string{"native_task_receipt"};if _,e:=externalMCPGrantPin(grant,false);e==nil{t.Fatal("broad grant")}
 policy.deniedResource=resource;if _,e:=collector.ReviewTarget(ctx,ref,req);e==nil{t.Fatal("denied resource")}
 policy.deniedResource=""
 wrong:=ref;wrong.ExternalID="wrong"
 if _,e:=collector.ReviewTarget(ctx,wrong,req);e==nil{t.Fatal("foreign session")}
 // A valid signature is insufficient if its own metadata is not valid.
 outside:=meta;outside.Cwd=t.TempDir()
 if _,e:=projectExternalTaskReceipt(ref,meta.ID,outside);e==nil{t.Fatal("outside workspace")}
 foreign:=meta;foreign.OwnerUserID="another"
 if _,e:=projectExternalTaskReceipt(ref,meta.ID,foreign);e==nil{t.Fatal("foreign owner")}
 broken:=meta;bad:=1;broken.ExitCode=&bad
 if _,e:=projectExternalTaskReceipt(ref,meta.ID,broken);e==nil{t.Fatal("failed task")}
 proof:=&gateProof{terminal:true}
 gate,err:=OpenExternalRunGate(ctx,private(),auth,proof);if err!=nil{t.Fatal(err)}
 defer gate.Close()
 if _,err=gate.Submit(ctx,&externalGateEngine{},ref,agentengine.SubmitRequest{MessageID:"m",Text:"fresh"});err!=nil{t.Fatal(err)}
 // Test-only cleanup so a failed assertion cannot retain global slots.
 defer func(){_ = gate.FinishEffect(ctx,ref,req.OperationID,req.Tool,agentengine.SubmitReceipt{Certainty:agentengine.NotAccepted});_ = gate.Settle(ctx,ref,"m")}()
 reviews,err:=OpenExternalMCPReviews(private(),gate,&ExternalServiceReviewResolver{Reads:reads,Collector:collector});if err!=nil{t.Fatal(err)}
 collector.Reviews=reviews
 if err=reviews.prepare(ctx,ref,req);!errors.Is(err,mcpbridge.ErrReviewRequired){t.Fatal(err)}
 views,err:=reviews.ListReviews(ctx,ref);if err!=nil||len(views)!=1{t.Fatal(views,err)}
 yes:=true
 if err=reviews.DecideReview(ctx,ref,agentengine.MCPReviewDecision{ID:req.OperationID,Fingerprint:views[0].Fingerprint,Allow:&yes,ConfirmResult:true});err!=nil{t.Fatal(err)}
 if err=gate.BeginEffect(ctx,ref,req);err!=nil{t.Fatal(err)}
 if err=reviews.ConsumeReview(ctx,ref,req);err!=nil{t.Fatal(err)}
 result,err:=collector.Execute(ctx,ref,req)
 if err!=nil||result.Certainty!=agentengine.Accepted||!strings.Contains(string(result.Result),"authenticated_native_task_receipt")||strings.Contains(string(result.Result),"PRIVATE_COMMAND")||strings.Contains(string(result.Result),root){t.Fatal(result,err)}
 // Corrupt the private receipt after owner approval. No fallback to history,
 // live metadata or a fresh command is permitted.
 dir,err:=s.taskRunReceiptDirectory(false);if err!=nil{t.Fatal(err)}
 path,err:=nativeTaskRunReceiptFile(dir,meta.ID);if err!=nil{t.Fatal(err)}
 if err=os.WriteFile(path,[]byte("{}"),0600);err!=nil{t.Fatal(err)}
 if r,e:=collector.Execute(ctx,ref,req);e==nil||r.Certainty!=agentengine.NotAccepted{t.Fatal("corrupt receipt",r,e)}
 if err=gate.FinishEffect(ctx,ref,req.OperationID,req.Tool,agentengine.SubmitReceipt{Certainty:agentengine.Accepted,ExternalMessageID:strings.Repeat("e",64),Correlation:req.OperationID});err!=nil{t.Fatal(err)}
 if err=gate.Settle(ctx,ref,"m");err!=nil{t.Fatal(err)}
}
