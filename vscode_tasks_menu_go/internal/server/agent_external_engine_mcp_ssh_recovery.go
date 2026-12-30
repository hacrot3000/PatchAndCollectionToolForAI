package server

import (
 "context"
 "encoding/json"
 "errors"
 "os"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/mcpbridge"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
 "bletonfc/vscode_tasks_menu/internal/commandrequest"
)

// externalSSHHostRecovery closes the crash window between the already
// independently verified, fsynced CER settlement and MCP receipt publication.
// It never starts SSH, attempts to infer a missing remote receipt, or treats
// an exit code alone as proof that background remote work has stopped.
type externalSSHHostRecovery struct{
 backend *ExternalMCPExecutionBackend
 reviews *ExternalMCPReviewStore
 policy *ExternalMCPPolicy
 other mcpbridge.HostRecovery
}
var _ mcpbridge.HostRecovery=(*externalSSHHostRecovery)(nil)
var _ mcpbridge.HostSSHNoStartRecovery=(*externalSSHHostRecovery)(nil)

func(h *externalSSHHostRecovery) LookupSettled(ctx context.Context,ref agentengine.SessionRef,tool,id string)(agentengine.MCPReceipt,error){
 unknown:=agentengine.MCPReceipt{OperationID:id,Certainty:agentengine.Unknown}
 if h==nil||ctx==nil||ctx.Err()!=nil{return unknown,operation.ErrUnknown}
 if _,present:=mcpbridge.VerifiedCallerFromContext(ctx);present{return unknown,agentengine.ErrScope}
 if tool!="ssh_execute"{
  if h.other!=nil{return h.other.LookupSettled(ctx,ref,tool,id)}
  return unknown,operation.ErrUnknown
 }
 entry,e:=h.lookupCER(ctx,ref,id);if e!=nil{return unknown,e}
 return externalSSHResult(ctx,id,entry.Block,entry.Status,entry.ExitCode,entry.Archive,entry.Console)
}
// lookupCER only reads the exact durable settled CER under current scope
// and policy. It does not derive a settlement from the executor exit code.
// sshSettlementReceipt reconstructs the executor receipt from the private
// CER and its saved start timestamp. The CER already owns the bounded archive,
// console, exit status, end time and diagnostic. Legacy batch-120 records
// retain their original full receipt; older records cannot be reconstructed.
func sshSettlementReceipt(r externalMCPReviewRecord)(*commandrequest.ExecutionReceipt,error){
 if r.SSHReceipt!=nil{return r.SSHReceipt,nil}
 if r.SSHReceiptStartedAt==nil||r.CER==nil||len(r.CER.Entries)!=1{return nil,operation.ErrUnknown}
 e:=r.CER.Entries[0]
 if e.Archive==nil||e.Console==nil||e.ExitCode==nil{return nil,operation.ErrUnknown}
 out:=&commandrequest.ExecutionReceipt{Status:e.Status,ExitCode:e.ExitCode,Console:*e.Console,Archive:*e.Archive,StartedAt:*r.SSHReceiptStartedAt,EndedAt:e.EndedAt,Diagnostic:e.Diagnostic}
 return out,nil
}

func(h *externalSSHHostRecovery) lookupCER(ctx context.Context,ref agentengine.SessionRef,id string)(commandrequest.Entry,error){
 if ctx==nil||ctx.Err()!=nil{return commandrequest.Entry{},operation.ErrUnknown}
 if _,present:=mcpbridge.VerifiedCallerFromContext(ctx);present{return commandrequest.Entry{},agentengine.ErrScope}
 if h==nil||h.backend==nil||h.reviews==nil||h.policy==nil||h.reviews.SSHSettlement==nil||!validExternalEffectID(id){return commandrequest.Entry{},operation.ErrUnknown}
 // read validates the exact reviewed request, CER approval digest, target
 // fingerprint and private record shape. The profile and workspace are
 // resolved again below; this does not open an SSH connection.
 r,e:=h.reviews.read(id)
 if e!=nil&&!errors.Is(e,os.ErrNotExist){return commandrequest.Entry{},operation.ErrStorage}
 if e!=nil||r.Ref!=ref||r.Request.Tool!="ssh_execute"||r.State!="consumed"||r.CER==nil||len(r.CER.Entries)!=1{return commandrequest.Entry{},operation.ErrUnknown}
 entry:=r.CER.Entries[0]
 if entry.StartedAt.IsZero()||entry.EndedAt.IsZero()||entry.EndedAt.Before(entry.StartedAt)||
  entry.ResultOmitted||entry.ResultRedacted||entry.ReviewedCapture!=nil||len(entry.Redactions)!=0{return commandrequest.Entry{},operation.ErrUnknown}
 profile,script,e:=externalMCPSSHArguments(r.Request.Arguments);if e!=nil{return commandrequest.Entry{},operation.ErrUnknown}
 block,e:=externalSSHBlock(id,profile,script);if e!=nil{return commandrequest.Entry{},operation.ErrUnknown}
 binding,e:=h.backend.resolveSSH(ctx,ref,id,block)
 if e!=nil||binding.Scope!=entry.Scope||binding.Block!=entry.Block||binding.ApprovalDigest!=entry.ApprovalDigest{return commandrequest.Entry{},operation.ErrUnknown}
 // Live authoritative grant and exact current unknown primary effect;
 // also retains the existing result-review expiry. No result egress after
 // grant or review expiry, profile changes or a different reservation.
 if e=h.policy.AuthorizeCatalog(ctx,ref,"ssh_execute",profile);e!=nil{return commandrequest.Entry{},e}
 if !r.SSHSettled{
  // The independent observer may access remote settlement evidence. Check
  // the exact still-active effect and unexpired reviewed decision before
  // invoking it, then repeat the checks when committing the observation.
  pin,e:=sshReviewTargetPin(binding);if e!=nil{return commandrequest.Entry{},operation.ErrUnknown}
  g:=h.reviews.gate;g.mu.Lock()
  current,e:=h.reviews.consumedLocked(ctx,ref,id,"ssh_execute",pin)
  if e==nil&&(current.Fingerprint!=r.Fingerprint||current.ExpiresAt<=time.Now().Unix()){e=operation.ErrUnknown}
  g.mu.Unlock()
  if errors.Is(e,operation.ErrStorage){return commandrequest.Entry{},e}
  if e!=nil{return commandrequest.Entry{},operation.ErrUnknown}
  receipt,e:=sshSettlementReceipt(r);if e!=nil{return commandrequest.Entry{},operation.ErrUnknown}
  // Observe remote settlement using the exact saved executor receipt.
  // Verification is independent of exit status and must be read-only.
  observer,ok:=h.reviews.SSHSettlement.(ExternalSSHReadOnlySettlementVerifier);if !ok{return commandrequest.Entry{},operation.ErrUnknown}
  if e=observer.VerifySSHSettlementReadOnly(ctx,ref,binding,*receipt);e!=nil||ctx.Err()!=nil{return commandrequest.Entry{},operation.ErrUnknown}
  fresh,e:=h.backend.resolveSSH(ctx,ref,id,block);if e!=nil||fresh!=binding{return commandrequest.Entry{},operation.ErrUnknown}
  if e=h.policy.AuthorizeCatalog(ctx,ref,"ssh_execute",profile);e!=nil{return commandrequest.Entry{},operation.ErrUnknown}
  g.mu.Lock()
  current,e=h.reviews.consumedLocked(ctx,ref,id,"ssh_execute",pin)
  if e==nil&&current.ExpiresAt<=time.Now().Unix(){e=operation.ErrUnknown}
  if e==nil{
   latest,err:=sshSettlementReceipt(current)
   if err!=nil{e=operation.ErrUnknown}else{
    before,err:=operation.Digest(receipt);after,err2:=operation.Digest(latest)
    if err!=nil||err2!=nil||before!=after||current.Fingerprint!=r.Fingerprint{e=operation.ErrUnknown}
   }
  }
  if e==nil&&!current.SSHSettled{current.SSHSettled=true;if err:=h.reviews.write(current);err!=nil{g.poisoned=true;e=operation.ErrStorage}}
  g.mu.Unlock()
  if e!=nil{return commandrequest.Entry{},e}
 }
 if e=h.reviews.AuthorizeSSHResult(ctx,ref,binding);e!=nil{if errors.Is(e,operation.ErrStorage){return commandrequest.Entry{},e};return commandrequest.Entry{},operation.ErrUnknown}
 return entry,nil
}
// VerifySSHNotStarted proves the narrow positive no-launch classification
// already persisted by FinishApprovedSSH. Missing/expired/mismatched or
// genuinely ambiguous execution can never be treated as not accepted.
func(h *externalSSHHostRecovery) VerifySSHNotStarted(ctx context.Context,ref agentengine.SessionRef,id string)error{
 entry,e:=h.lookupCER(ctx,ref,id);if e!=nil{return e}
 if entry.Status!=commandrequest.NotStarted||entry.ExitCode!=nil||entry.Archive==nil||entry.Console==nil{return operation.ErrUnknown}
 if e=entry.Archive.Validate();e!=nil{return operation.ErrUnknown}
 projection,e:=entry.Archive.Project(entry.Block.Capture)
 if e!=nil||projection!=*entry.Console{return operation.ErrUnknown}
 return nil
}
func(h *externalSSHHostRecovery) ProjectSettled(ctx context.Context,ref agentengine.SessionRef,tool string,raw []byte)([]byte,error){
 if h==nil||ctx==nil||ctx.Err()!=nil{return nil,agentengine.ErrScope}
 if _,present:=mcpbridge.VerifiedCallerFromContext(ctx);present{return nil,agentengine.ErrScope}
 if tool!="ssh_execute"{
  if h.other!=nil{return h.other.ProjectSettled(ctx,ref,tool,raw)}
  return nil,agentengine.ErrScope
 }
 if h.policy==nil{return nil,agentengine.ErrScope}
 if e:=h.policy.AuthorizeCatalog(ctx,ref,tool,"");e!=nil{return nil,e}
 if len(raw)==0||len(raw)>256<<10||!json.Valid(raw)||inspectExternalJSON(ctx,raw)!=nil{return nil,agentengine.ErrScope}
 return append([]byte(nil),raw...),nil
}
