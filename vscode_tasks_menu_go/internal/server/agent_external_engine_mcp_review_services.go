package server

import (
 "context"
 "errors"
 "os"
 "fmt"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
 "bletonfc/vscode_tasks_menu/internal/commandrequest"
 "bletonfc/vscode_tasks_menu/internal/dbmysql"
)

// ExternalServiceReviewResolver uses actual saved profiles and existing
// service validators. It resolves targets, not permission to execute.
// Only the implemented reviewed tools are admitted; all others fail closed.
type ExternalServiceReviewResolver struct{Reads *ExternalMCPReadBackend;TaskService ExternalContainedTaskService; Files *ExternalMCPFileExecutor; DatabaseWrites *ExternalMCPDatabaseExecutor;Collector *ExternalMCPCollector}
var _ ExternalMCPReviewResolver=(*ExternalServiceReviewResolver)(nil)
func sshReviewTargetPin(binding ExternalSSHReviewBinding)(string,error){return operation.Digest(binding)}
func dbReviewTargetPin(binding ExternalDatabaseReadBinding)(string,error){return operation.Digest(binding)}
func(r *ExternalServiceReviewResolver)ResolveMCPReview(ctx context.Context,ref agentengine.SessionRef,req agentengine.MCPRequest)(ExternalMCPReviewTarget,error){
 var none ExternalMCPReviewTarget
 if r==nil||r.Reads==nil||ctx==nil||ctx.Err()!=nil{return none,agentengine.ErrDisabled}
 switch req.Tool{
 case "collect_specialized":
  if r.Collector==nil{return none,agentengine.ErrUnsupported}
  return r.Collector.ReviewTarget(ctx,ref,req)
 case "database_execute":
  if r.DatabaseWrites==nil{return none,agentengine.ErrUnsupported}
  return r.DatabaseWrites.ReviewTarget(ctx,ref,req)
 case "ssh_read_file","ssh_transfer":
  if r.Files==nil{return none,agentengine.ErrUnsupported}
  return r.Files.ReviewTarget(ctx,ref,req)
 case "run_task":
  if r.TaskService==nil{return none,agentengine.ErrUnsupported}
  plan,e:=r.Reads.prepareTaskLaunch(ctx,ref,req);if e!=nil{return none,e}
  if e=r.TaskService.VerifyTaskAdmission(ctx,plan);e!=nil{return none,e}
  label:=fmt.Sprintf("Task %d: %s | read-only workspace, isolated network, minimal environment | cwd: %s | command: %s",plan.Spec.TaskID,plan.Spec.Label,plan.Spec.Cwd,plan.Spec.Preview)
  if len(label)>1024{return none,agentengine.ErrUnsupported}
  return ExternalMCPReviewTarget{Label:label,Fingerprint:plan.ExecutionPin},nil
 case "ssh_execute":
  id,script,e:=externalMCPSSHArguments(req.Arguments);if e!=nil{return none,e}
  block,e:=externalSSHBlock(req.OperationID,id,script);if e!=nil{return none,e}
  backend:=ExternalMCPExecutionBackend{Reads:r.Reads}
  binding,e:=backend.resolveSSH(ctx,ref,req.OperationID,block);if e!=nil{return none,e}
  pin,e:=sshReviewTargetPin(binding);if e!=nil{return none,e}
  return ExternalMCPReviewTarget{Label:fmt.Sprintf("%s | sh, stop on error, 30s, last 100 lines",binding.Scope.TargetLabel),Fingerprint:pin},nil
 case "database_query":
  if e:=r.Reads.validate(ctx,ref,req.Tool);e!=nil{return none,e}
  id,query,e:=externalMCPDatabaseArguments(req.Arguments);if e!=nil{return none,e}
  if e=r.Reads.Policy.AuthorizeCatalog(ctx,ref,req.Tool,id);e!=nil{return none,e}
  if e=dbmysql.ValidateExternalReadOnlyStatement(query);e!=nil{return none,agentengine.ErrScope}
  agentDatabaseProfileMu.RLock();defer agentDatabaseProfileMu.RUnlock()
  profile,_,connect,binding,e:=r.Reads.resolveExternalDBRead(req.OperationID,id,query);connect.Secret=""
  if e!=nil{return none,e}
  pin,e:=dbReviewTargetPin(binding);if e!=nil{return none,e}
  return ExternalMCPReviewTarget{Label:fmt.Sprintf("Database: %s (%s@%s:%d / %s) | read-only, at most %d rows",profile.Name,profile.Username,profile.Host,profile.Port,binding.Catalog,externalDatabaseRows),Fingerprint:pin},nil
 default:return none,agentengine.ErrUnsupported
 }
}

var _ ExternalDatabaseReadPolicy=(*ExternalMCPReviewStore)(nil)
var _ ExternalSSHReviewPolicy=(*ExternalMCPReviewStore)(nil)

// ExternalSSHSettlementVerifier must provide independent remote proof that
// no outstanding effects remain. It is not the owner approval and cannot
// be inferred from a zero exit code or an acknowledged timeout.
type ExternalSSHSettlementVerifier interface{
 VerifySSHSettlement(context.Context,agentengine.SessionRef,ExternalSSHReviewBinding,commandrequest.ExecutionReceipt)error
}

// Optional host-only verifier for restart recovery. Implementations must
// only observe authoritative evidence for the exact completed execution;
// repeated calls cannot execute commands or mutate the remote system.
type ExternalSSHReadOnlySettlementVerifier interface{
 VerifySSHSettlementReadOnly(context.Context,agentengine.SessionRef,ExternalSSHReviewBinding,commandrequest.ExecutionReceipt)error
}

// Caller holds the gate mutex; consume was possible only after the
// operation journal and run-effect intent were durably written.
func(s *ExternalMCPReviewStore) consumedLocked(ctx context.Context,ref agentengine.SessionRef,id,tool,pin string)(externalMCPReviewRecord,error){
 var none externalMCPReviewRecord
 key,e:=s.activeLocked(ctx,ref);if e!=nil{return none,e}
 r,e:=s.read(id)
 if errors.Is(e,os.ErrNotExist){return none,agentengine.ErrScope}
 if e!=nil{return none,operation.ErrStorage}
 if r.Ref!=ref||r.RunKey!=key||r.Request.Tool!=tool||
  r.Target.Fingerprint!=pin||r.State!="consumed"{return none,agentengine.ErrScope}
 effect,ok:=s.gate.effects[id];digest,e:=operation.Digest(r.Request)
 if e!=nil||!ok||effect.RunKey!=key||effect.Tool!=tool||effect.Digest!=digest||effect.Receipt.Certainty!=agentengine.Unknown{return none,operation.ErrUnknown}
 return r,nil
}
func(s *ExternalMCPReviewStore) AuthorizeDatabaseRead(ctx context.Context,ref agentengine.SessionRef,binding ExternalDatabaseReadBinding)error{
 // The native DB executor already holds the profile read lock and resolves
 // the current credential fingerprint. Do not reacquire that lock here.
 if s==nil||s.gate.authorizeEffect(ctx,ref)!=nil{return agentengine.ErrScope}
 pin,e:=dbReviewTargetPin(binding);if e!=nil{return e}
 g:=s.gate;g.mu.Lock();defer g.mu.Unlock()
 r,e:=s.consumedLocked(ctx,ref,binding.OperationID,"database_query",pin);if e!=nil{return e}
 if r.ExpiresAt<=time.Now().Unix(){return agentengine.ErrScope};return nil
}
func(s *ExternalMCPReviewStore) BeginApprovedSSH(ctx context.Context,ref agentengine.SessionRef,binding ExternalSSHReviewBinding)(commandrequest.Entry,error){
 var none commandrequest.Entry
 if s==nil||s.gate.authorizeEffect(ctx,ref)!=nil{return none,agentengine.ErrScope}
 pin,e:=sshReviewTargetPin(binding);if e!=nil{return none,e}
 g:=s.gate;g.mu.Lock();defer g.mu.Unlock()
 r,e:=s.consumedLocked(ctx,ref,binding.OperationID,"ssh_execute",pin);if e!=nil{return none,e}
 if r.CER!=nil||r.ExpiresAt<=time.Now().Unix(){return none,operation.ErrUnknown}
 ledger,e:=commandrequest.NewLedger(commandrequest.Request{Title:"OpenCode SSH",Reason:"Exact owner-approved MCP operation",Blocks:[]commandrequest.Block{binding.Block}},[]commandrequest.Scope{binding.Scope})
 if e!=nil{return none,e}
 if _,e=ledger.Begin(binding.Block.ID,binding.Scope,ledger.Revision,binding.ApprovalDigest,time.Now());e!=nil{return none,e}
 r.CER=ledger
 if e=s.write(r);e!=nil{g.poisoned=true;return none,operation.ErrStorage}
 return ledger.Entries[0],nil
}
func(s *ExternalMCPReviewStore) CheckApprovedSSH(ctx context.Context,ref agentengine.SessionRef,binding ExternalSSHReviewBinding,entry commandrequest.Entry)error{
 if s==nil||s.gate.authorizeEffect(ctx,ref)!=nil||validateExternalSSHEntry(binding,entry)!=nil{return agentengine.ErrScope}
 pin,e:=sshReviewTargetPin(binding);if e!=nil{return e}
 g:=s.gate;g.mu.Lock();defer g.mu.Unlock()
 r,e:=s.consumedLocked(ctx,ref,binding.OperationID,"ssh_execute",pin)
 if e!=nil{return e}
 if r.ExpiresAt<=time.Now().Unix()||r.CER==nil||len(r.CER.Entries)!=1{return agentengine.ErrScope}
 saved:=r.CER.Entries[0]
 if validateExternalSSHEntry(binding,saved)!=nil||!saved.StartedAt.Equal(entry.StartedAt){return agentengine.ErrScope}
 return nil
}
func(s *ExternalMCPReviewStore) FinishApprovedSSH(ctx context.Context,ref agentengine.SessionRef,binding ExternalSSHReviewBinding,entry commandrequest.Entry,receipt commandrequest.ExecutionReceipt)(bool,error){
 if s==nil||ctx==nil||validateExternalSSHEntry(binding,entry)!=nil{return false,agentengine.ErrScope}
 pin,e:=sshReviewTargetPin(binding);if e!=nil{return false,e}
 // Preserve actual executor evidence even after request cancellation.
 // No execution authority is acquired here. Match the durable active
 // reservation and exact consumed entry before any private state update.
 persist:=func(settled bool,finish bool)error{
  g:=s.gate;g.mu.Lock();defer g.mu.Unlock()
  r,e:=s.consumedLocked(ctx,ref,binding.OperationID,"ssh_execute",pin);if e!=nil{return e}
  if r.CER==nil||len(r.CER.Entries)!=1{return operation.ErrUnknown}
  saved:=r.CER.Entries[0]
  if !saved.StartedAt.Equal(entry.StartedAt){return operation.ErrUnknown}
  if finish{
   if validateExternalSSHEntry(binding,saved)!=nil{return operation.ErrUnknown}
   if e=r.CER.FinishReceipt(binding.Block.ID,binding.Scope,r.CER.Revision,receipt);e!=nil{return e}
   if receipt.Status==commandrequest.Success||receipt.Status==commandrequest.Failed{started:=receipt.StartedAt;r.SSHReceiptStartedAt=&started}
  }else if saved.Status!=receipt.Status||saved.EndedAt.IsZero()||!saved.EndedAt.Equal(receipt.EndedAt){return operation.ErrUnknown}
  r.SSHSettled=settled
  if e=s.write(r);e!=nil{g.poisoned=true;return operation.ErrStorage};return nil
 }
 noStart:=receipt.Status==commandrequest.NotStarted&&receipt.ExitCode==nil
 if e=persist(noStart,true);e!=nil{return false,e}
 if noStart{return true,nil}
 if receipt.Status!=commandrequest.Success&&receipt.Status!=commandrequest.Failed||s.SSHSettlement==nil{return false,operation.ErrUnknown}
 if ctx.Err()!=nil||s.SSHSettlement.VerifySSHSettlement(ctx,ref,binding,receipt)!=nil{return false,operation.ErrUnknown}
 if e=persist(true,false);e!=nil{return false,e};return true,nil
}
func(s *ExternalMCPReviewStore) AuthorizeSSHResult(ctx context.Context,ref agentengine.SessionRef,binding ExternalSSHReviewBinding)error{
 if s==nil||s.gate.authorizeEffect(ctx,ref)!=nil{return agentengine.ErrScope}
 pin,e:=sshReviewTargetPin(binding);if e!=nil{return e}
 g:=s.gate;g.mu.Lock();defer g.mu.Unlock()
 r,e:=s.consumedLocked(ctx,ref,binding.OperationID,"ssh_execute",pin);if e!=nil{return e}
 if !r.SSHSettled||r.CER==nil||r.ExpiresAt<=time.Now().Unix(){return operation.ErrUnknown};return nil
}
