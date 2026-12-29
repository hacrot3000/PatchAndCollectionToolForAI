package server

import (
 "context"
 "encoding/json"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/mcpbridge"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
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

func(h *externalSSHHostRecovery) LookupSettled(ctx context.Context,ref agentengine.SessionRef,tool,id string)(agentengine.MCPReceipt,error){
 unknown:=agentengine.MCPReceipt{OperationID:id,Certainty:agentengine.Unknown}
 if h==nil||ctx==nil||ctx.Err()!=nil{return unknown,operation.ErrUnknown}
 if _,present:=mcpbridge.VerifiedCallerFromContext(ctx);present{return unknown,agentengine.ErrScope}
 if tool!="ssh_execute"{
  if h.other!=nil{return h.other.LookupSettled(ctx,ref,tool,id)}
  return unknown,operation.ErrUnknown
 }
 if h.backend==nil||h.reviews==nil||h.policy==nil||h.reviews.SSHSettlement==nil||!validExternalEffectID(id){return unknown,operation.ErrUnknown}
 // read validates the exact reviewed request, CER approval digest, target
 // fingerprint and private record shape. The profile and workspace are
 // resolved again below; this does not open an SSH connection.
 r,e:=h.reviews.read(id)
 if e!=nil||r.Ref!=ref||r.Request.Tool!=tool||r.State!="consumed"||!r.SSHSettled||r.CER==nil||len(r.CER.Entries)!=1{return unknown,operation.ErrUnknown}
 entry:=r.CER.Entries[0]
 if entry.StartedAt.IsZero()||entry.EndedAt.IsZero()||entry.EndedAt.Before(entry.StartedAt)||
  entry.ResultOmitted||entry.ResultRedacted||entry.ReviewedCapture!=nil||len(entry.Redactions)!=0{return unknown,operation.ErrUnknown}
 profile,script,e:=externalMCPSSHArguments(r.Request.Arguments);if e!=nil{return unknown,operation.ErrUnknown}
 block,e:=externalSSHBlock(id,profile,script);if e!=nil{return unknown,operation.ErrUnknown}
 binding,e:=h.backend.resolveSSH(ctx,ref,id,block)
 if e!=nil||binding.Scope!=entry.Scope||binding.Block!=entry.Block||binding.ApprovalDigest!=entry.ApprovalDigest{return unknown,operation.ErrUnknown}
 // Live authoritative grant and exact current unknown primary effect;
 // also retains the existing result-review expiry. No result egress after
 // grant or review expiry, profile changes or a different reservation.
 if e=h.policy.AuthorizeCatalog(ctx,ref,tool,profile);e!=nil{return unknown,e}
 if e=h.reviews.AuthorizeSSHResult(ctx,ref,binding);e!=nil{return unknown,operation.ErrUnknown}
 return externalSSHResult(ctx,id,block,entry.Status,entry.ExitCode,entry.Archive,entry.Console)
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
