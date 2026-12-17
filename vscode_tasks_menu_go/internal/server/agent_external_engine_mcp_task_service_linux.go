//go:build linux && (amd64 || arm64)

package server

import (
 "context"
 "encoding/json"
 "reflect"
 "strings"
 "unicode/utf8"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/runtimehost"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)

// ExternalTaskHostPlanSource is an administrator-owned mapping, not
// workspace data. Resolve must pin toolchain/executable/UID policy to the
// exact reviewed execution and remain stable until dispatch. The underlying
// host independently checks current authority at spawn. No arbitrary
// host executable resolution via PATH or inherited environment.
type ExternalTaskHostPlanSource interface{
 ResolveContainedTask(context.Context,ExternalTaskLaunchPlan)(runtimehost.ContainedTaskPlan,error)
}
type LinuxContainedTaskService struct{
 Host *runtimehost.ContainedTaskHost
 Plans ExternalTaskHostPlanSource
}
var _ ExternalContainedTaskService=(*LinuxContainedTaskService)(nil)
func containedTaskKey(b ExternalTaskBinding)(string,error){
 if b.Ref.Validate(b.Ref.Scope,agentengine.OpenCodeEngine)!=nil||b.Ref.ConversationID==""||!validExternalEffectID(b.OperationID)||
 !validAttemptHex(b.ExecutionPin,32)||!validAttemptHex(b.CatalogSHA256,32)||b.TaskID<=0{return "",agentengine.ErrScope}
 return operation.Digest(b)
}
func containedPlanMatches(plan ExternalTaskLaunchPlan,p runtimehost.ContainedTaskPlan)bool{
 b:=taskBinding(plan);key,e:=containedTaskKey(b)
 return e==nil&&p.Key==key&&p.ExecutionPin==b.ExecutionPin&&p.RuntimeID==b.Ref.RuntimeID&&p.Generation==b.Ref.RuntimeGeneration&&
 p.Workspace==b.Ref.Scope.WorkspaceRoot&&p.Cwd==plan.Spec.Cwd&&p.Binary==plan.Spec.Command&&reflect.DeepEqual(p.Args,plan.Spec.Args)&&
 len(plan.Spec.Env)==0
}
func(s *LinuxContainedTaskService)resolve(ctx context.Context,p ExternalTaskLaunchPlan)(runtimehost.ContainedTaskPlan,error){
 if s==nil||s.Host==nil||s.Plans==nil||ctx==nil||ctx.Err()!=nil{return runtimehost.ContainedTaskPlan{},agentengine.ErrDisabled}
 plan,e:=s.Plans.ResolveContainedTask(ctx,p)
 if e!=nil||!containedPlanMatches(p,plan){return runtimehost.ContainedTaskPlan{},agentengine.ErrScope}
 if e=s.Host.VerifyPlan(ctx,plan);e!=nil{return runtimehost.ContainedTaskPlan{},e};return plan,nil
}
func(s *LinuxContainedTaskService)VerifyTaskAdmission(ctx context.Context,p ExternalTaskLaunchPlan)error{_,e:=s.resolve(ctx,p);return e}
func taskHostReceiptMatches(b ExternalTaskBinding,r runtimehost.ContainedTaskReceipt)bool{
 key,e:=containedTaskKey(b)
 return e==nil&&r.Intent.Key==key&&r.Intent.RuntimeID==b.Ref.RuntimeID&&r.Intent.Generation==b.Ref.RuntimeGeneration&&r.ExecutionPin==b.ExecutionPin&&len(r.Intent.LaunchID)==32
}
func taskHostEvidence(ctx context.Context,b ExternalTaskBinding,out runtimehost.ContainedTaskOutcome)(ExternalTaskEvidence,error){
 var none ExternalTaskEvidence
 if !taskHostReceiptMatches(b,out.Receipt){return none,operation.ErrUnknown}
 pin,e:=operation.Digest(out);if e!=nil{return none,e}
 result:=ExternalTaskEvidence{Binding:b,RunID:"task_"+out.Receipt.Intent.LaunchID,State:"settled",SettlementProof:pin}
 if out.Cancelled{result.State="cancelled"}else{code:=out.ExitCode;result.ExitCode=&code}
 if c:=out.Console;c!=nil&&utf8.Valid(c.Tail)&&!strings.ContainsRune(string(c.Tail),0){
  view:=&ExternalTaskConsole{Text:string(c.Tail),Total:c.Total,Truncated:c.Total>uint64(len(c.Tail))}
  raw,e:=json.Marshal(view)
  // Secret-bearing or invalid UTF-8 output is withheld rather than
  // changing the durable kernel settlement result or leaking raw bytes.
  if e==nil&&inspectExternalJSON(ctx,raw)==nil{result.Console=view}
 }
 if !validExternalTaskEvidence(b,result){return none,operation.ErrUnknown}
 return result,nil
}
func(s *LinuxContainedTaskService)StartTask(ctx context.Context,p ExternalTaskLaunchPlan,b ExternalTaskBinding)(ExternalTaskEvidence,error){
 var none ExternalTaskEvidence
 if b!=taskBinding(p){return none,agentengine.ErrScope}
 plan,e:=s.resolve(ctx,p);if e!=nil{return none,e}
 r,e:=s.Host.Start(ctx,plan);if e!=nil||!taskHostReceiptMatches(b,r){return none,operation.ErrUnknown}
 // Spawn acceptance is not evidence the task is still running.
 return s.ObserveTask(ctx,b)
}
func(s *LinuxContainedTaskService)ObserveTask(ctx context.Context,b ExternalTaskBinding)(ExternalTaskEvidence,error){
 var none ExternalTaskEvidence
 if s==nil||s.Host==nil||ctx==nil||ctx.Err()!=nil{return none,agentengine.ErrDisabled}
 key,e:=containedTaskKey(b);if e!=nil{return none,e}
 out,e:=s.Host.Observe(ctx,key,b.ExecutionPin)
 if e==nil{return taskHostEvidence(ctx,b,out)}
 r,e:=s.Host.TaskStatus(ctx,key,b.ExecutionPin)
 if e!=nil||!taskHostReceiptMatches(b,r){return none,operation.ErrUnknown}
 return ExternalTaskEvidence{Binding:b,RunID:"task_"+r.Intent.LaunchID,State:"running"},nil
}
// CancelTask is a trusted host maintenance method only. It is not exposed
// as an MCP tool or browser endpoint. Caller must authorize owner and exact
// original reservation before invoking it; observation remains read-only.
func(s *LinuxContainedTaskService)CancelTask(ctx context.Context,b ExternalTaskBinding)(ExternalTaskEvidence,error){
 var none ExternalTaskEvidence
 if s==nil||s.Host==nil||ctx==nil||ctx.Err()!=nil{return none,agentengine.ErrDisabled}
 key,e:=containedTaskKey(b);if e!=nil{return none,e}
 out,e:=s.Host.Cancel(ctx,key,b.ExecutionPin);if e!=nil{return none,e}
 return taskHostEvidence(ctx,b,out)
}
