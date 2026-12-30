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
 "bletonfc/vscode_tasks_menu/internal/dbadapter"
)

// externalDatabaseCommitEvidence is private evidence from the built-in
// guarded transaction's successful response and closed one-use session.
// Store only its binding, validated row count and response digest, never
// row contents, SQL results, credentials or a synthetic commit receipt.
type externalDatabaseCommitEvidence struct{
 Binding ExternalDatabaseReadBinding
 AffectedRows int64
 ResponseSHA256 string
}
func validExternalDatabaseCommit(r externalMCPReviewRecord)bool{
 x:=r.DatabaseCommit
 if x==nil||r.State!="consumed"||r.Request.Tool!="database_execute"||r.CER!=nil||r.Task!=nil||
  x.AffectedRows<=0||!validAttemptHex(x.ResponseSHA256,32)||!validAttemptHex(x.Binding.ProfileFingerprint,32){return false}
 write,e:=parseExternalDBMutation(r.Request.Arguments)
 if e!=nil||x.Binding.OperationID!=r.Request.OperationID||x.Binding.ProfileID!=write.ProfileID||x.Binding.Catalog!=write.Database{return false}
 hash:=sha256.Sum256(r.Request.Arguments)
 if x.Binding.QuerySHA256!=hex.EncodeToString(hash[:]){return false}
 pin,e:=dbReviewTargetPin(x.Binding);if e!=nil||pin!=r.Target.Fingerprint{return false}
 count:=int64(len(write.Mutations))
 if write.Batch!=nil{
  count=0;for _,group:=range write.Batch{count+=int64(len(group.Mutations))}
 }
 return x.AffectedRows==count
}

// recordCommit runs only inside the existing dispatcher after receipt
// validation and successful session close, while the operation journal
// lock is held. It binds evidence to the exact still-unknown run effect.
// Storing evidence is not authority to execute or to release a result;
// live result authorization remains separate.
func(x *ExternalMCPDatabaseExecutor) recordCommit(ctx context.Context,ref agentengine.SessionRef,req agentengine.MCPRequest,b ExternalDatabaseReadBinding,out dbadapter.MutateRowsResult)error{
 if x==nil||x.Reviews==nil||ctx==nil||req.Tool!="database_execute"||req.OperationID!=b.OperationID{return operation.ErrUnknown}
 write,e:=parseExternalDBMutation(req.Arguments);if e!=nil{return operation.ErrUnknown}
 count,e:=externalMutationReceipt(write,out);if e!=nil{return e}
 receiptHash,e:=operation.Digest(out);if e!=nil{return operation.ErrUnknown}
 digest,e:=operation.Digest(req);if e!=nil{return operation.ErrUnknown}
 pin,e:=dbReviewTargetPin(b);if e!=nil{return operation.ErrUnknown}
 g:=x.Reviews.gate;g.mu.Lock();defer g.mu.Unlock()
 r,e:=x.Reviews.consumedLocked(ctx,ref,req.OperationID,req.Tool,pin)
 if e!=nil{return e}
 actual,e:=operation.Digest(r.Request);if e!=nil||actual!=digest{return operation.ErrUnknown}
 evidence:=externalDatabaseCommitEvidence{Binding:b,AffectedRows:count,ResponseSHA256:receiptHash}
 if r.DatabaseCommit!=nil{
  if *r.DatabaseCommit==evidence{return nil}
  return operation.ErrUnknown
 }
 r.DatabaseCommit=&evidence
 if !validExternalDatabaseCommit(r){return operation.ErrUnknown}
 if e=x.Reviews.write(r);e!=nil{g.poisoned=true;return operation.ErrStorage}
 return nil
}
func externalDBCommittedResult(ctx context.Context,id,catalog string,count int64)(agentengine.MCPReceipt,error){
 unknown:=agentengine.MCPReceipt{OperationID:id,Certainty:agentengine.Unknown}
 if ctx==nil||ctx.Err()!=nil||catalog==""||count<=0{return unknown,operation.ErrUnknown}
 raw,e:=json.Marshal(map[string]any{"status":"committed","database":catalog,"affected_rows":count})
 if e!=nil||len(raw)>256<<10||inspectExternalJSON(ctx,raw)!=nil{return unknown,operation.ErrUnknown}
 return agentengine.MCPReceipt{OperationID:id,Certainty:agentengine.Accepted,Result:raw},nil
}

// This observer does not connect to a database and cannot execute a
// transaction. A missing COMMIT response remains genuinely unknown.
type externalDatabaseHostRecovery struct{
 executor *ExternalMCPDatabaseExecutor
 policy *ExternalMCPPolicy
 other mcpbridge.HostRecovery
}
var _ mcpbridge.HostRecovery=(*externalDatabaseHostRecovery)(nil)

func(h *externalDatabaseHostRecovery) LookupSettled(ctx context.Context,ref agentengine.SessionRef,tool,id string)(agentengine.MCPReceipt,error){
 unknown:=agentengine.MCPReceipt{OperationID:id,Certainty:agentengine.Unknown}
 if h==nil||ctx==nil||ctx.Err()!=nil{return unknown,operation.ErrUnknown}
 if _,present:=mcpbridge.VerifiedCallerFromContext(ctx);present{return unknown,agentengine.ErrScope}
 if tool!="database_execute"{
  if h.other!=nil{return h.other.LookupSettled(ctx,ref,tool,id)}
  return unknown,operation.ErrUnknown
 }
 if h.executor==nil||h.executor.Reviews==nil||h.policy==nil||!validExternalEffectID(id){return unknown,operation.ErrUnknown}
 r,e:=h.executor.Reviews.read(id)
 if e!=nil&&!errors.Is(e,os.ErrNotExist){return unknown,operation.ErrStorage}
 if e!=nil||r.Ref!=ref||!validExternalDatabaseCommit(r){return unknown,operation.ErrUnknown}
 // Same lock/order as the reviewed database executor. Resolving a saved
 // profile here only reads local config/credential fingerprint metadata.
 agentDatabaseProfileMu.RLock();defer agentDatabaseProfileMu.RUnlock()
 write,_,_,c,b,e:=h.executor.resolve(ctx,ref,r.Request);c.Secret=""
 if e!=nil||b!=r.DatabaseCommit.Binding{return unknown,operation.ErrUnknown}
 if e=h.executor.authorize(ctx,ref,b);e!=nil{if errors.Is(e,operation.ErrStorage){return unknown,e};return unknown,operation.ErrUnknown}
 return externalDBCommittedResult(ctx,id,write.Database,r.DatabaseCommit.AffectedRows)
}
func(h *externalDatabaseHostRecovery) ProjectSettled(ctx context.Context,ref agentengine.SessionRef,tool string,raw []byte)([]byte,error){
 if h==nil||ctx==nil||ctx.Err()!=nil{return nil,agentengine.ErrScope}
 if _,present:=mcpbridge.VerifiedCallerFromContext(ctx);present{return nil,agentengine.ErrScope}
 if tool!="database_execute"{
  if h.other!=nil{return h.other.ProjectSettled(ctx,ref,tool,raw)}
  return nil,agentengine.ErrScope
 }
 if h.policy==nil{return nil,agentengine.ErrScope}
 if e:=h.policy.AuthorizeCatalog(ctx,ref,tool,"");e!=nil{return nil,e}
 if len(raw)==0||len(raw)>256<<10||!json.Valid(raw)||inspectExternalJSON(ctx,raw)!=nil{return nil,agentengine.ErrScope}
 return append([]byte(nil),raw...),nil
}
