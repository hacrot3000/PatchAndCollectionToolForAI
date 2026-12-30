package server

import (
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "os"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/mcpbridge"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)

// A positive upload receipt is issued only when the trusted file service
// has independently proved remote settlement. Retain that exact proof,
// not file contents, for recovery of a lost outer MCP result. An absent
// receipt, acknowledgement of put, or matching readback alone is not proof.
type externalTransferSettlementEvidence struct{
 Binding ExternalMCPFileBinding
 Size int
 Proof string
}
func validExternalTransferSettlement(r externalMCPReviewRecord)bool{
 x:=r.TransferSettlement
 if x==nil||r.State!="consumed"||r.Request.Tool!="ssh_transfer"||r.CER!=nil||r.Task!=nil||r.DatabaseCommit!=nil||
  x.Size<0||x.Size>agentMaxAttachmentBytes||!validAttemptHex(x.Proof,32){return false}
 args,e:=parseExternalMCPFileArgs(r.Request.Tool,r.Request.Arguments)
 b:=x.Binding
 if e!=nil||b.OperationID!=r.Request.OperationID||b.Tool!=r.Request.Tool||b.ProfileID!=args.ProfileID||
  b.RemotePath!=args.Path||b.SourceRef!=args.SourceRef||!validAttemptHex(b.TargetPin,32)||!validAttemptHex(b.SourceSHA256,32){return false}
 pin,e:=operation.Digest(b);return e==nil&&pin==r.Target.Fingerprint
}
func(x *ExternalMCPFileExecutor) recordTransferSettlement(ctx context.Context,ref agentengine.SessionRef,req agentengine.MCPRequest,b ExternalMCPFileBinding,raw []byte,proof string)error{
 if x==nil||x.Reviews==nil||ctx==nil||req.Tool!="ssh_transfer"||req.OperationID!=b.OperationID||
  !validAttemptHex(proof,32)||len(raw)>agentMaxAttachmentBytes{return operation.ErrUnknown}
 sum:=sha256.Sum256(raw);if hex.EncodeToString(sum[:])!=b.SourceSHA256{return operation.ErrUnknown}
 pin,e:=operation.Digest(b);if e!=nil{return operation.ErrUnknown}
 digest,e:=operation.Digest(req);if e!=nil{return operation.ErrUnknown}
 g:=x.Reviews.gate;g.mu.Lock();defer g.mu.Unlock()
 r,e:=x.Reviews.consumedLocked(ctx,ref,b.OperationID,b.Tool,pin);if e!=nil{return e}
 actual,e:=operation.Digest(r.Request);if e!=nil||actual!=digest{return operation.ErrUnknown}
 evidence:=externalTransferSettlementEvidence{Binding:b,Size:len(raw),Proof:proof}
 if r.TransferSettlement!=nil{
  if *r.TransferSettlement==evidence{return nil}
  return operation.ErrUnknown
 }
 r.TransferSettlement=&evidence
 if !validExternalTransferSettlement(r){return operation.ErrUnknown}
 if e=x.Reviews.write(r);e!=nil{g.poisoned=true;return operation.ErrStorage}
 return nil
}
func externalTransferProjection(b ExternalMCPFileBinding,size int)map[string]any{
 return map[string]any{"destination":b.RemotePath,"size":size,"sha256":b.SourceSHA256,"status":"verified"}
}

// This observer only revalidates the saved target policy and immutable
// local attachment. It does not transfer, read back remote data, or try to
// infer settlement when the original upload proof was never received.
type externalTransferHostRecovery struct{
 executor *ExternalMCPFileExecutor
 policy *ExternalMCPPolicy
 other mcpbridge.HostRecovery
}
var _ mcpbridge.HostRecovery=(*externalTransferHostRecovery)(nil)
func(h *externalTransferHostRecovery) LookupSettled(ctx context.Context,ref agentengine.SessionRef,tool,id string)(agentengine.MCPReceipt,error){
 unknown:=agentengine.MCPReceipt{OperationID:id,Certainty:agentengine.Unknown}
 if h==nil||ctx==nil||ctx.Err()!=nil{return unknown,operation.ErrUnknown}
 if _,present:=mcpbridge.VerifiedCallerFromContext(ctx);present{return unknown,agentengine.ErrScope}
 if tool!="ssh_transfer"{
  if h.other!=nil{return h.other.LookupSettled(ctx,ref,tool,id)}
  return unknown,operation.ErrUnknown
 }
 if h.executor==nil||h.executor.Reviews==nil||h.policy==nil||!validExternalEffectID(id){return unknown,operation.ErrUnknown}
 r,e:=h.executor.Reviews.read(id)
 if e!=nil&&!errors.Is(e,os.ErrNotExist){return unknown,operation.ErrStorage}
 if e!=nil||r.Ref!=ref||!validExternalTransferSettlement(r){return unknown,operation.ErrUnknown}
 b,_,raw,e:=h.executor.resolve(ctx,ref,r.Request)
 if e!=nil||b!=r.TransferSettlement.Binding||len(raw)!=r.TransferSettlement.Size{return unknown,operation.ErrUnknown}
 if e=h.executor.authorize(ctx,ref,b);e!=nil{if errors.Is(e,operation.ErrStorage){return unknown,e};return unknown,operation.ErrUnknown}
 return externalMCPFileResult(ctx,id,externalTransferProjection(b,r.TransferSettlement.Size))
}
func(h *externalTransferHostRecovery) ProjectSettled(ctx context.Context,ref agentengine.SessionRef,tool string,raw []byte)([]byte,error){
 if h==nil||ctx==nil||ctx.Err()!=nil{return nil,agentengine.ErrScope}
 if _,present:=mcpbridge.VerifiedCallerFromContext(ctx);present{return nil,agentengine.ErrScope}
 if tool!="ssh_transfer"{
  if h.other!=nil{return h.other.ProjectSettled(ctx,ref,tool,raw)}
  return nil,agentengine.ErrScope
 }
 if h.policy==nil{return nil,agentengine.ErrScope}
 if e:=h.policy.AuthorizeCatalog(ctx,ref,tool,"");e!=nil{return nil,e}
 if len(raw)==0||len(raw)>256<<10||!json.Valid(raw)||inspectExternalJSON(ctx,raw)!=nil{return nil,agentengine.ErrScope}
 return append([]byte(nil),raw...),nil
}
