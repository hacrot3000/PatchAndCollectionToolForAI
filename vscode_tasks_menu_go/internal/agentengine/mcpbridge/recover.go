package mcpbridge

import (
 "context"
 "errors"
 "os"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)

// RecoverDurableEffect is exclusively a trusted host-side reconciliation
// seam, not an MCP method. The exact request digest comes from the already
// persisted run effect ledger. No service, native API, policy projection,
// prompt, or externally supplied receipt is invoked. Only private exact
// operation journal/result evidence can classify an existing effect.
// Callers must verify current binding and reservation before using its result.
func(b *Bridge) RecoverDurableEffect(ctx context.Context,ref agentengine.SessionRef,backend,name,digest string)(agentengine.SubmitReceipt,error){
 unknown:=agentengine.SubmitReceipt{Certainty:agentengine.Unknown}
 if b==nil||b.Journal==nil||b.Receipts==nil||ctx==nil||ctx.Err()!=nil||!validRef(ref)||!proofHex(digest){return unknown,agentengine.ErrScope}
 if _,present:=VerifiedCallerFromContext(ctx);present{return unknown,agentengine.ErrScope}
 if _,ok:=findTool(name);!ok{return unknown,agentengine.ErrScope}
 resourceID,e:=resource(ref);if e!=nil{return unknown,e}
 record,e:=b.Journal.LookupDigest(ref.Scope,resourceID,"mcp:"+name,digest)
 if errors.Is(e,os.ErrNotExist){return unknown,operation.ErrUnknown};if e!=nil{return unknown,e}
 actual,e:=backendID(ref,record.ID);if e!=nil||actual!=backend{return unknown,agentengine.ErrConflict}
 receipt:=record.Receipt
 if receipt.Certainty==agentengine.Unknown{
  // Put is called only after a classified accepted, projected result.
  // A crash after its immutable file was linked but before journal commit
  // can be recovered from that exact file. Re-sync the file and directory
  // first. Missing/corrupt files remain unknown; never infer a rejection.
  path,e:=b.Receipts.path(ref,record.ID);if e!=nil{return unknown,e}
  if _,e=os.Lstat(path);errors.Is(e,os.ErrNotExist){return unknown,operation.ErrUnknown}else if e!=nil{return unknown,operation.ErrStorage}
  receipt,e=b.Journal.ReconcileAccepted(ctx,ref.Scope,resourceID,record.ID,record.Kind,func()(agentengine.SubmitReceipt,error){
   _,hash,e:=b.Receipts.read(ref,record.ID,name,true);if e!=nil{return unknown,e}
   return agentengine.SubmitReceipt{Certainty:agentengine.Accepted,ExternalMessageID:hash,Correlation:backend},nil
  })
  if e!=nil{return unknown,e}
 }
 switch receipt.Certainty{
 case agentengine.Accepted:
  if receipt.Correlation!=backend||!proofHex(receipt.ExternalMessageID){return unknown,operation.ErrStorage}
  if _,e=b.Receipts.Get(ref,record.ID,name,receipt.ExternalMessageID);e!=nil{return unknown,e}
 case agentengine.NotAccepted:
  if receipt.ExternalMessageID!=""||receipt.Correlation!=""{return unknown,operation.ErrStorage}
  path,e:=b.Receipts.path(ref,record.ID);if e!=nil{return unknown,e};if _,e=os.Lstat(path);!errors.Is(e,os.ErrNotExist){return unknown,operation.ErrStorage}
 default:return unknown,operation.ErrUnknown
 }
 if ctx.Err()!=nil{return unknown,ctx.Err()};return receipt,nil
}
