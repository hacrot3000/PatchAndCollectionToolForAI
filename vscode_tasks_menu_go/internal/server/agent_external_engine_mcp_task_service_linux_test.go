//go:build linux && (amd64 || arm64)

package server

import(
 "context"
 "strings"
 "testing"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/runtimehost"
 "bletonfc/vscode_tasks_menu/internal/tasks"
)
func TestLinuxContainedTaskServiceExactPlanAndCancellation(t *testing.T){
 ref:=gateRef(t.TempDir(),"one");pin:=strings.Repeat("a",64)
 p:=ExternalTaskLaunchPlan{Ref:ref,OperationID:"tdmcp_"+pin,ExecutionPin:pin,CatalogSHA256:pin,Spec:tasks.Execution{TaskID:1,Cwd:ref.Scope.WorkspaceRoot,Command:"/tool/echo",Args:[]string{"ok"}}}
 b:=taskBinding(p);key,e:=containedTaskKey(b);if e!=nil{t.Fatal(e)}
 plan:=runtimehost.ContainedTaskPlan{Key:key,ExecutionPin:pin,RuntimeID:ref.RuntimeID,Generation:ref.RuntimeGeneration,Workspace:ref.Scope.WorkspaceRoot,Cwd:p.Spec.Cwd,Binary:p.Spec.Command,Args:[]string{"ok"}}
 if !containedPlanMatches(p,plan){t.Fatal("exact plan")}
 plan.Args=[]string{"changed"};if containedPlanMatches(p,plan){t.Fatal("changed args")}
 receipt:=runtimehost.ContainedTaskReceipt{Intent:runtimehost.LaunchIntent{Key:key,RuntimeID:ref.RuntimeID,Generation:ref.RuntimeGeneration,LaunchID:strings.Repeat("c",32)},ExecutionPin:pin}
 out:=runtimehost.ContainedTaskOutcome{Receipt:receipt,ExitCode:-1,Cancelled:true}
 evidence,e:=taskHostEvidence(context.Background(),b,out);if e!=nil||evidence.State!="cancelled"||evidence.ExitCode!=nil{t.Fatal(evidence,e)}
 out.Cancelled=false;out.ExitCode=0;out.Console=&runtimehost.TaskConsole{Tail:[]byte("ok"),Total:2}
 evidence,e=taskHostEvidence(context.Background(),b,out);if e!=nil||evidence.Console==nil||evidence.Console.Text!="ok"{t.Fatal(evidence,e)}
 out.Receipt.ExecutionPin=strings.Repeat("d",64);if _,e=taskHostEvidence(context.Background(),b,out);e==nil{t.Fatal("foreign receipt")}
}
