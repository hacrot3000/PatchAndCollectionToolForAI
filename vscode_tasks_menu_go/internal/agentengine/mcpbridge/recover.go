package mcpbridge

import (
 "context"
 "errors"
 "os"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)

// HostSSHNoStartRecovery is an optional narrow host-only evidence port.
// Success means an exact fsynced CER receipt positively proves that SSH
// never launched. It is never an inference from a missing result.
type HostSSHNoStartRecovery interface{
 VerifySSHNotStarted(context.Context,agentengine.SessionRef,string)error
}

// RecoverDurableEffect is exclusively a trusted host-side reconciliation
// seam, not an MCP method. The exact request digest comes from the already
// persisted run effect ledger. The optional host recovery implementation may
// only observe a previously dispatched operation; it must not start work.
// Host policy projects results before storing them as private receipts.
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
  if _,e=os.Lstat(path);e!=nil&&!errors.Is(e,os.ErrNotExist){return unknown,operation.ErrStorage}
  receipt,e=b.Journal.ReconcileAccepted(ctx,ref.Scope,resourceID,record.ID,record.Kind,func()(agentengine.SubmitReceipt,error){
   if _,e:=os.Lstat(path);e==nil{
    _,hash,e:=b.Receipts.read(ref,record.ID,name,true);if e!=nil{return unknown,e}
    return agentengine.SubmitReceipt{Certainty:agentengine.Accepted,ExternalMessageID:hash,Correlation:backend},nil
   }else if !errors.Is(e,os.ErrNotExist){return unknown,operation.ErrStorage}
   // Only a host-wired, read-only backend verifier can recover absent
   // result files. No absence, running state or timeout implies rejection.
   if b.HostRecovery==nil{return unknown,operation.ErrUnknown}
   result,e:=b.HostRecovery.LookupSettled(ctx,ref,name,backend)
   if errors.Is(e,operation.ErrStorage){return unknown,e}
   if e!=nil||result.OperationID!=backend||result.Certainty!=agentengine.Accepted{return unknown,operation.ErrUnknown}
   if len(result.Result)==0||len(result.Result)>maxResult{return unknown,operation.ErrUnknown}
   safe,e:=b.HostRecovery.ProjectSettled(ctx,ref,name,result.Result)
   if errors.Is(e,operation.ErrStorage){return unknown,e}
   if e!=nil||len(safe)>maxResult||!validJSON(safe){return unknown,operation.ErrUnknown}
   hash,e:=b.Receipts.Put(ref,record.ID,name,safe);if e!=nil{return unknown,e}
   return agentengine.SubmitReceipt{Certainty:agentengine.Accepted,ExternalMessageID:hash,Correlation:backend},nil
  })
  if errors.Is(e,operation.ErrUnknown)&&name=="ssh_execute"{
   if verifier,ok:=b.HostRecovery.(HostSSHNoStartRecovery);ok{
    receipt,e=b.Journal.ReconcileMCPSSHNotStarted(ctx,ref.Scope,resourceID,record,func()error{
     // This check is under the same operation journal lock used by the
     // accepted-receipt writer. A contradictory result is never ignored.
     if _,err:=os.Lstat(path);err==nil{return operation.ErrUnknown}else if !errors.Is(err,os.ErrNotExist){return operation.ErrStorage}
     return verifier.VerifySSHNotStarted(ctx,ref,backend)
    })
   }
  }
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
