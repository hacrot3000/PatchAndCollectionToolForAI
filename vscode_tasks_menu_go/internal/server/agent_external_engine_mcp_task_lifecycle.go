package server

import (
 "context"
 "encoding/json"
 "errors"
 "strings"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/mcpbridge"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)

// ExternalContainedTaskService is a trusted host service, not a model tool.
// It MUST use TaskDeck task execution semantics with a verified isolated
// launcher (never ordinary root Sessions.Start), durable operation-keyed
// launch identity and independent process-tree settlement. ObserveTask
// is read-only and can recover by binding even after Start lost its reply.
// An implementation must not start a task from ObserveTask.
type ExternalContainedTaskService interface{
 VerifyTaskAdmission(context.Context,ExternalTaskLaunchPlan)error
 StartTask(context.Context,ExternalTaskLaunchPlan,ExternalTaskBinding)(ExternalTaskEvidence,error)
 ObserveTask(context.Context,ExternalTaskBinding)(ExternalTaskEvidence,error)
}
type ExternalTaskBinding struct{
 Ref agentengine.SessionRef
 OperationID,ExecutionPin,CatalogSHA256 string
 TaskID int
}
type ExternalTaskEvidence struct{
 Binding ExternalTaskBinding
 RunID,State,SettlementProof string
 ExitCode *int
 Console *ExternalTaskConsole `json:",omitempty"`
}
type ExternalTaskConsole struct{
 Text string `json:"text"`
 Total uint64 `json:"total_bytes"`
 Truncated bool `json:"truncated"`
}
type externalTaskExecution struct{
 Binding ExternalTaskBinding
 StartedAt int64
 Evidence *ExternalTaskEvidence
 // True only when this exact terminal evidence came from ObserveTask.
 TerminalObserved bool `json:",omitempty"`
}
func taskBinding(p ExternalTaskLaunchPlan)ExternalTaskBinding{
 return ExternalTaskBinding{p.Ref,p.OperationID,p.ExecutionPin,p.CatalogSHA256,p.Spec.TaskID}
}
func validExternalTaskEvidence(binding ExternalTaskBinding,e ExternalTaskEvidence)bool{
 if e.Binding!=binding||e.RunID==""||len(e.RunID)>256||strings.TrimSpace(e.RunID)!=e.RunID||strings.ContainsAny(e.RunID,"/\\\x00\r\n"){return false}
 if e.Console!=nil&&(len(e.Console.Text)>8192||uint64(len(e.Console.Text))>e.Console.Total||e.Console.Truncated!=(uint64(len(e.Console.Text))<e.Console.Total)){return false}
 switch e.State{
 case "running":return e.ExitCode==nil&&e.SettlementProof==""&&e.Console==nil
 case "settled":return e.ExitCode!=nil&&*e.ExitCode>=0&&validAttemptHex(e.SettlementProof,32)
 case "cancelled":return e.ExitCode==nil&&validAttemptHex(e.SettlementProof,32)
 default:return false
 }
}
func validExternalTaskExecution(r externalMCPReviewRecord)bool{
 x:=r.Task;if x==nil||r.State!="consumed"||r.Request.Tool!="run_task"||x.StartedAt<=0||r.CER!=nil{return false}
 id,e:=externalMCPTaskID(r.Request.Arguments)
 b:=x.Binding
 return e==nil&&b.Ref==r.Ref&&b.OperationID==r.Request.OperationID&&b.TaskID==id&&b.ExecutionPin==r.Target.Fingerprint&&
  validAttemptHex(b.ExecutionPin,32)&&validAttemptHex(b.CatalogSHA256,32)&&(x.Evidence==nil||validExternalTaskEvidence(b,*x.Evidence))&&
  (!x.TerminalObserved||x.Evidence!=nil&&x.Evidence.State!="running")
}
type ExternalMCPTaskExecutor struct{
 Reads *ExternalMCPReadBackend
 Reviews *ExternalMCPReviewStore
 Service ExternalContainedTaskService
}
func(x *ExternalMCPTaskExecutor) begin(ctx context.Context,p ExternalTaskLaunchPlan)(ExternalTaskBinding,error){
 b:=taskBinding(p)
 if x==nil||x.Reviews==nil||x.Reviews.gate.authorizeEffect(ctx,p.Ref)!=nil{return b,agentengine.ErrScope}
 g:=x.Reviews.gate;g.mu.Lock();defer g.mu.Unlock()
 r,e:=x.Reviews.consumedLocked(ctx,p.Ref,p.OperationID,"run_task",p.ExecutionPin);if e!=nil{return b,e}
 if r.Task!=nil||r.ExpiresAt<=time.Now().Unix(){return b,operation.ErrUnknown}
 r.Task=&externalTaskExecution{Binding:b,StartedAt:time.Now().Unix()}
 if e=x.Reviews.write(r);e!=nil{g.poisoned=true;return b,operation.ErrStorage};return b,nil
}
// record retains the original initial-receipt API; it never claims an independent observation.
func(x *ExternalMCPTaskExecutor) record(ctx context.Context,b ExternalTaskBinding,evidence ExternalTaskEvidence)error{
 return x.recordObserved(ctx,b,evidence,false)
}
func(x *ExternalMCPTaskExecutor) recordObserved(ctx context.Context,b ExternalTaskBinding,evidence ExternalTaskEvidence,observed bool)error{
 if !validExternalTaskEvidence(b,evidence){return operation.ErrUnknown}
 g:=x.Reviews.gate;g.mu.Lock();defer g.mu.Unlock()
 r,e:=x.Reviews.consumedLocked(ctx,b.Ref,b.OperationID,"run_task",b.ExecutionPin);if e!=nil{return e}
 if r.Task==nil||r.Task.Binding!=b{return operation.ErrUnknown}
 if old:=r.Task.Evidence;old!=nil{
  if old.RunID!=evidence.RunID{return operation.ErrUnknown}
  if old.State!="running"{
   previous,err:=operation.Digest(old);next,nextErr:=operation.Digest(evidence)
   if err!=nil||nextErr!=nil||previous!=next{return operation.ErrUnknown}
   if observed&&!r.Task.TerminalObserved{
    r.Task.TerminalObserved=true
    if e=x.Reviews.write(r);e!=nil{g.poisoned=true;return operation.ErrStorage}
   }
   return nil
  }
 }
 r.Task.Evidence=&evidence
 r.Task.TerminalObserved=observed&&evidence.State!="running"
 if e=x.Reviews.write(r);e!=nil{g.poisoned=true;return operation.ErrStorage};return nil
}
func(x *ExternalMCPTaskExecutor) result(ctx context.Context,b ExternalTaskBinding,e ExternalTaskEvidence)(agentengine.MCPReceipt,error){
 unknown:=agentengine.MCPReceipt{OperationID:b.OperationID,Certainty:agentengine.Unknown}
 if !validExternalTaskEvidence(b,e)||e.State=="running"{return unknown,operation.ErrUnknown}
 if x.Reads.validate(ctx,b.Ref,"run_task")!=nil{return unknown,operation.ErrUnknown}
 status:="exited";if e.State=="cancelled"{status="cancelled"}
 result:=struct{RunID string `json:"run_id"`;TaskID int `json:"task_id"`;Status string `json:"status"`;ExitCode *int `json:"exit_code,omitempty"`;Console *ExternalTaskConsole `json:"console,omitempty"`}{e.RunID,b.TaskID,status,e.ExitCode,e.Console}
 raw,err:=json.Marshal(result);if err!=nil||inspectExternalJSON(ctx,raw)!=nil{return unknown,operation.ErrUnknown}
 return agentengine.MCPReceipt{OperationID:b.OperationID,Certainty:agentengine.Accepted,Result:raw},nil
}
func(x *ExternalMCPTaskExecutor)Execute(ctx context.Context,ref agentengine.SessionRef,req agentengine.MCPRequest)(agentengine.MCPReceipt,error){
 rejected:=agentengine.MCPReceipt{OperationID:req.OperationID,Certainty:agentengine.NotAccepted}
 unknown:=agentengine.MCPReceipt{OperationID:req.OperationID,Certainty:agentengine.Unknown}
 if x==nil||x.Reads==nil||x.Reviews==nil||x.Service==nil{return rejected,agentengine.ErrUnsupported}
 plan,e:=x.Reads.prepareTaskLaunch(ctx,ref,req);if e!=nil{return rejected,e}
 if e=x.Service.VerifyTaskAdmission(ctx,plan);e!=nil{return rejected,e}
 binding,e:=x.begin(ctx,plan);if e!=nil{return unknown,operation.ErrUnknown}
 // The durable intent exists. Never call StartTask a second time, even
 // if the service returns an error, timeout, or loses its launch reply.
 fresh,e:=x.Reads.prepareTaskLaunch(ctx,ref,req)
 if e!=nil||matchExternalTaskPlan(plan,fresh)!=nil||x.Service.VerifyTaskAdmission(ctx,fresh)!=nil{return unknown,operation.ErrUnknown}
 observed,e:=x.Service.StartTask(ctx,fresh,binding)
 if e!=nil{return unknown,operation.ErrUnknown}
 if e=x.record(ctx,binding,observed);e!=nil{if errors.Is(e,operation.ErrStorage){return unknown,e};return unknown,operation.ErrUnknown}
 // Start receipt is not completion evidence. Observe independently.
 return x.lookup(ctx,ref,req.OperationID)
}
func(x *ExternalMCPTaskExecutor) lookup(ctx context.Context,ref agentengine.SessionRef,id string)(agentengine.MCPReceipt,error){
 unknown:=agentengine.MCPReceipt{OperationID:id,Certainty:agentengine.Unknown}
 if x==nil||x.Service==nil||x.Reviews==nil||x.Reads==nil||x.Reads.validate(ctx,ref,"run_task")!=nil{return unknown,operation.ErrUnknown}
 g:=x.Reviews.gate;g.mu.Lock()
 r,e:=x.Reviews.read(id)
 if e!=nil||r.Ref!=ref||r.Task==nil{g.mu.Unlock();if errors.Is(e,operation.ErrStorage){return unknown,e};return unknown,operation.ErrUnknown}
 binding:=r.Task.Binding
 _,e=x.Reviews.consumedLocked(ctx,ref,id,"run_task",binding.ExecutionPin)
 // A previously independently observed terminal result is already durable.
 // StartTask receipts alone and old records are never sufficient.
 var saved *ExternalTaskEvidence
 if e==nil&&r.Task.TerminalObserved&&r.Task.Evidence!=nil{copy:=*r.Task.Evidence;saved=&copy}
 g.mu.Unlock()
 if errors.Is(e,operation.ErrStorage){return unknown,e}
 if e!=nil{return unknown,operation.ErrUnknown}
 if saved!=nil{return x.result(ctx,binding,*saved)}
 // Catalog edits after dispatch must not cause a second launch. Recover
 // the original bound operation from authoritative service evidence.
 observed,e:=x.Service.ObserveTask(ctx,binding)
 if e!=nil{return unknown,operation.ErrUnknown}
 if e=x.recordObserved(ctx,binding,observed,true);e!=nil{if errors.Is(e,operation.ErrStorage){return unknown,e};return unknown,operation.ErrUnknown}
 return x.result(ctx,binding,observed)
}
type externalTaskReconciler struct{tasks *ExternalMCPTaskExecutor;other mcpbridge.Reconciler}
func(x *externalTaskReconciler)LookupOperation(ctx context.Context,ref agentengine.SessionRef,id string)(agentengine.MCPReceipt,error){
 r,e:=x.tasks.Reviews.read(id)
 if e==nil&&r.Request.Tool=="run_task"{return x.tasks.lookup(ctx,ref,id)}
 if x.other!=nil{return x.other.LookupOperation(ctx,ref,id)}
 return agentengine.MCPReceipt{OperationID:id,Certainty:agentengine.Unknown},operation.ErrUnknown
}

// externalTaskHostRecovery only observes the already bound contained task.
// It cannot create a launch or act on a request supplied by the model.
type externalTaskHostRecovery struct{
 tasks *ExternalMCPTaskExecutor
 policy *ExternalMCPPolicy
}
func(x *externalTaskHostRecovery)LookupSettled(ctx context.Context,ref agentengine.SessionRef,tool,id string)(agentengine.MCPReceipt,error){
 unknown:=agentengine.MCPReceipt{OperationID:id,Certainty:agentengine.Unknown}
 if x==nil||x.tasks==nil||x.policy==nil||tool!="run_task"||!validExternalEffectID(id){return unknown,operation.ErrUnknown}
 if _,present:=mcpbridge.VerifiedCallerFromContext(ctx);present{return unknown,agentengine.ErrScope}
 if e:=x.policy.AuthorizeCatalog(ctx,ref,tool,"");e!=nil{return unknown,e}
 return x.tasks.lookup(ctx,ref,id)
}
func(x *externalTaskHostRecovery)ProjectSettled(ctx context.Context,ref agentengine.SessionRef,tool string,raw []byte)([]byte,error){
 if x==nil||x.policy==nil||tool!="run_task"{return nil,agentengine.ErrScope}
 if _,present:=mcpbridge.VerifiedCallerFromContext(ctx);present{return nil,agentengine.ErrScope}
 if e:=x.policy.AuthorizeCatalog(ctx,ref,tool,"");e!=nil{return nil,e}
 if len(raw)==0||len(raw)>256<<10||!json.Valid(raw)||inspectExternalJSON(ctx,raw)!=nil{return nil,agentengine.ErrScope}
 return append([]byte(nil),raw...),nil
}
