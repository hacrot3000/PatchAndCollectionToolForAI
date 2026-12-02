package server

import (
 "context"
 "encoding/json"
 "errors"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentdb"
 "bletonfc/vscode_tasks_menu/internal/dbadapter"
 "bletonfc/vscode_tasks_menu/internal/dbmysql"
 "bletonfc/vscode_tasks_menu/internal/dbsession"
)

// Legacy local conversation only. Do not advertise to Run Manager or shared
// owner paths until their separate permission/receipt lifecycle is complete.
func(s *Server) agentDatabaseToolsAvailable(x agentchat.Session)bool{
 return agentdb.ToolsEnabled&&x.Owner=="local"&&!s.Config.SharedServerEnabled&&!x.Archived&&
  x.Workspace==s.agentOwnerWorkspace()&&s.DBAdapters!=nil&&!s.agentConversationRequiresRunContinuation(x.Owner,x.ID)
}
type agentDBReceipt struct{
 Status string `json:"status"`
 Code string `json:"code,omitempty"`
 ProfileID string `json:"profile_id,omitempty"`
 Database string `json:"database,omitempty"`
 Table string `json:"table,omitempty"`
 AffectedRows int64 `json:"affected_rows,omitempty"`
 EffectGraphDigest string `json:"effect_graph_digest,omitempty"`
 ReviewedEffects []dbadapter.AgentDeleteEffectRight `json:"reviewed_effects,omitempty"`
 Tables []string `json:"tables,omitempty"`
 Created bool `json:"created,omitempty"`
 Message string `json:"message,omitempty"`
 Diagnostic *dbadapter.AgentMutationDiagnostic `json:"diagnostic,omitempty"`
}
func(r agentDBReceipt)text()string{b,_:=json.Marshal(r);return string(b)}
func agentDBRejected(code,msg string)string{return (agentDBReceipt{Status:"REJECTED",Code:code,Message:msg}).text()}
func agentDBInterruptedReceipt()string{return (agentDBReceipt{Status:"UNKNOWN",Code:"DB_WRITE_INTERRUPTED",Message:"The native write checkpoint was interrupted. Inspect the exact database state; do not automatically repeat this mutation."}).text()}

// The caller has persisted the exact function_call and write checkpoint,
// holding the conversation turn lease. This function never sends provider
// requests, restores grants, accepts SQL text or retries a DB write.
func(s *Server) agentDBExecuteObservation(ctx context.Context,x agentchat.Session,raw string)string{
 if !s.agentDatabaseToolsAvailable(x){return agentDBRejected("DB_TOOL_UNAVAILABLE","Agent database execution unavailable in this mode. No write dispatched. Use native read-only SELECT if sufficient or report the missing capability; do not retry or bypass the guard.")}
 return s.agentDBExecuteAuthorizedObservation(ctx,x,raw)
}

// Internal shared adapter path. Callers must establish their own lane
// availability, exact durable write intent and owner-conversation lease.
func(s *Server) agentDBExecuteAuthorizedObservation(ctx context.Context,x agentchat.Session,raw string)string{
 req,err:=agentdb.ParseExecute(raw)
 if err!=nil{return agentDBRejected("DB_INVALID_ARGUMENTS",scrubAIContext(err.Error(),240)+". No write dispatched. Correct the indicated structured argument; use taskdeck_ai_manifest name=DATABASE if needed. Supply exact saved profile/database/table and exactly one create, mutations or exclusive batch; preserve valid values and current grants. No raw SQL or repeat of unchanged invalid request.")}
 receipt:=agentDBReceipt{Status:"REJECTED",ProfileID:req.ProfileID,Database:req.Database,Table:req.Table}
 agentDatabaseProfileMu.RLock()
 defer agentDatabaseProfileMu.RUnlock()
 resolved,err:=s.agentDBResolve(x,req.ProfileID,req.Database)
 if err!=nil{receipt.Code="DB_PROFILE_UNAVAILABLE";receipt.Message="Saved profile or database unavailable in the current scope. No write dispatched. Verify the exact existing profile selector and database; ask the owner if unavailable. Do not invent connection details or retry unchanged.";return receipt.text()}
 defer resolved.clear()
 if req.UseReviewedDeleteEffects{
  if !agentDBIndirectReviewEnabled{return agentDBRejected("DB_EFFECT_UNAVAILABLE","Reviewed DELETE effects are not enabled")}
  manifest:=resolved.Manifest
  if manifest.ID!=dbmysql.AdapterID||manifest.Kind!=dbmysql.AdapterKind||len(manifest.Args)!=2||manifest.Args[0]!="--db-adapter"||manifest.Args[1]!="mysql"||!manifest.Capabilities.AgentEffectMutation{return agentDBRejected("DB_EFFECT_UNSUPPORTED","Reviewed effects require the built-in MySQL adapter")}
 }
 if req.Batch!=nil{
  if resolved.Manifest.ID!=dbmysql.AdapterID||resolved.Manifest.Kind!=dbmysql.AdapterKind||len(resolved.Manifest.Args)!=2||resolved.Manifest.Args[0]!="--db-adapter"||resolved.Manifest.Args[1]!="mysql"{receipt.Code="DB_BATCH_UNSUPPORTED";receipt.Message="Atomic multi-table batch currently requires the built-in MySQL adapter; no write dispatched.";return receipt.text()}
  seen:=map[string]bool{}
  for _,g:=range req.Batch{if !seen[g.Table]{seen[g.Table]=true;receipt.Tables=append(receipt.Tables,g.Table)}}
 }
 dispatch:=func(proof *dbadapter.AgentDeleteEffectProof)error{
  // Bound the exact success receipt before write egress, not after commit.
  if proof!=nil{
   candidate:=receipt;candidate.Status="PASS";candidate.AffectedRows=int64(len(req.Mutations));candidate.EffectGraphDigest=proof.GraphDigest;candidate.ReviewedEffects=proof.Effects
   if len(candidate.text())>4096{receipt.Code="DB_EFFECT_RECEIPT_LIMIT";receipt.Message="Reviewed effect receipt exceeds durable limit; no write dispatched.";return nil}
  }
  if ctx.Err()!=nil{receipt.Code="DB_CANCELLED_BEFORE_EXECUTION";return nil}
  // Private one-use adapter manager: no session ID enters browser Workbench
  // and no interactive connection or raw SQL capability is borrowed.
  registry:=dbadapter.NewRegistry()
  if e:=registry.Register(resolved.Manifest);e!=nil{receipt.Code="DB_ADAPTER_UNAVAILABLE";return nil}
  manager,e:=dbsession.NewManager(registry,1)
  if e!=nil{receipt.Code="DB_ADAPTER_UNAVAILABLE";return nil}
  defer manager.Close()
  opCtx,cancel:=context.WithTimeout(ctx,120*time.Second)
  defer cancel()
  meta,e:=manager.Open(opCtx,resolved.Profile.ID,resolved.Manifest.ID,dbadapter.ProcessOptions{Dir:s.Workspace},resolved.Connect)
  if e!=nil{receipt.Code="DB_CONNECTION_FAILED";receipt.Message="Database connection could not be established. No write was dispatched. Check the selected saved profile, database, connection availability and owner access; retry only after the cause changes.";return nil}
  // Re-resolve credentials, adapter and file identity immediately before
  // DB write egress; changes while opening the connection revoke admission.
  fresh,e:=s.agentDBResolve(x,req.ProfileID,req.Database)
  if e!=nil{receipt.Code="DB_PROFILE_CHANGED";return nil}
  defer fresh.clear()
  if fresh.Target!=resolved.Target{receipt.Code="DB_PROFILE_CHANGED";return nil}
  if opCtx.Err()!=nil{receipt.Code="DB_CANCELLED_BEFORE_EXECUTION";return nil}
  var op dbadapter.Operation
  var payload interface{}
  if req.Create!=nil{
   sql,e:=req.CreateSQL(resolved.Manifest.Kind)
   if e!=nil{receipt.Code="DB_INVALID_CREATE";receipt.Message=e.Error();return nil}
   op=dbadapter.OpExecute
   payload=dbadapter.ExecutePayload{Catalog:req.Database,Statement:sql,MaxRows:1}
  }else{
   op=dbadapter.OpMutateRows
   payload=req.MutatePayload()
  }
  // Past this boundary a transport/adapter error is conservatively UNKNOWN,
  // including failed commit/acknowledgement. Never auto-retry it.
  receipt.Status="UNKNOWN"
  receipt.Code="DB_WRITE_UNCONFIRMED"
  receipt.Message="Inspect actual database state before another mutation; do not repeat the uncertain operation."
  var response dbadapter.Envelope
  if proof!=nil{
   op=dbadapter.OpAgentMutateDeleteEffects
   response,e=manager.MutateAgentDeleteEffects(opCtx,meta.ID,dbadapter.AgentDeleteEffectMutationPayload{Mutation:req.MutatePayload(),Proof:*proof})
  }else{response,e=manager.Request(opCtx,meta.ID,op,payload)}
  if e!=nil{
   var adapterErr *dbadapter.ResponseError
   if errors.As(e,&adapterErr){
    agentDBApplyAdapterFailure(&receipt,resolved.Manifest,op,&dbadapter.ProtocolError{Code:adapterErr.Code(),Diagnostic:adapterErr.Diagnostic()})
   }else if errors.Is(e,context.DeadlineExceeded){receipt.Code="DB_WRITE_TIMEOUT"}else if errors.Is(e,context.Canceled){receipt.Code="DB_WRITE_CANCELLED"}else{receipt.Code="DB_WRITE_TRANSPORT_UNCONFIRMED"}
   if proof!=nil&&receipt.Status=="REJECTED"&&(receipt.Code=="AGENT_DATABASE_EFFECT_DRIFT"||receipt.Code=="AGENT_DATABASE_METADATA_LOCK"){return agentdb.ErrEffectGraphDrift}
   return nil
  }
  if response.Error!=nil{
   agentDBApplyAdapterFailure(&receipt,resolved.Manifest,op,response.Error)
   if proof!=nil&&receipt.Status=="REJECTED"&&(receipt.Code=="AGENT_DATABASE_EFFECT_DRIFT"||receipt.Code=="AGENT_DATABASE_METADATA_LOCK"){return agentdb.ErrEffectGraphDrift}
   return nil
  }
  if req.Create!=nil{
   var out dbadapter.ExecuteResult
   if json.Unmarshal(response.Payload,&out)!=nil||dbadapter.ValidateExecuteResult(out)!=nil{return nil}
   receipt.Created=true
  }else{
   var out dbadapter.MutateRowsResult
   if json.Unmarshal(response.Payload,&out)!=nil||dbadapter.ValidateMutateRowsResult(out)!=nil||out.AgentBatch!=(req.Batch!=nil){return nil}
   groups:=req.Batch
   if groups==nil{groups=[]dbadapter.AgentMutationGroup{{Table:req.Table,Mutations:req.Mutations}}}
   i:=0
   for _,g:=range groups{for _,m:=range g.Mutations{
    if i>=len(out.Results){return nil}
    item:=out.Results[i]
    if item.Error!=nil||item.Index!=i||item.Action!=m.Action||item.AffectedRows!=1||(out.AgentBatch&&item.Table!=g.Table){return nil}
    i++
   }}
   if i!=len(out.Results){return nil}
   receipt.AffectedRows=int64(len(out.Results))
  }
  receipt.Status="PASS";receipt.Code="";receipt.Message=""
  if proof!=nil{receipt.EffectGraphDigest=proof.GraphDigest;receipt.ReviewedEffects=proof.Effects}
  return nil
 }
 if req.UseReviewedDeleteEffects{
  err=agentDatabaseGrants.WithDeleteEffectProof(agentDBScope(x),resolved.Target,req.Table,func(p dbadapter.AgentDeleteEffectProof)error{return dispatch(&p)})
 }else{err=agentDatabaseGrants.WithAuthorization(agentDBScope(x),resolved.Target,req.Required(),func()error{return dispatch(nil)})}
 if errors.Is(err,agentdb.ErrEffectGraphDrift){return receipt.text()}
 if errors.Is(err,agentdb.ErrDenied){
  receipt.Code="DB_PERMISSION_REQUIRED"
  receipt.Message="Request only missing exact profile/database/table/operation rights via taskdeck_database_permission; do not use scripts, PATCH, COLLECT or raw SQL as a fallback."
  if req.UseReviewedDeleteEffects{receipt.Code="DB_EFFECT_PERMISSION_REQUIRED";receipt.Message="Current direct DELETE and graph-bound indirect rights are required; request a fresh review. Do not bypass the guard."}
 }else if err!=nil{receipt.Code="DB_ADMISSION_FAILED"}
 return receipt.text()
}

// Only the built-in guarded MySQL DML implementation has this exact
// phase contract. Its preflight codes are emitted before any mutation
// statement, while the remaining codes can follow a dispatched write.
// Never classify a transport error, CREATE, third-party adapter error,
// unknown code or raw error message as definite non-execution.
func agentDBApplyAdapterFailure(r *agentDBReceipt,manifest dbadapter.Manifest,op dbadapter.Operation,pe *dbadapter.ProtocolError){
 if pe==nil||manifest.ID!=dbmysql.AdapterID||manifest.Kind!=dbmysql.AdapterKind||len(manifest.Args)!=2||manifest.Args[0]!="--db-adapter"||manifest.Args[1]!="mysql"||(op!=dbadapter.OpMutateRows&&op!=dbadapter.OpAgentMutateDeleteEffects){return}
 // Diagnostics refine the reason, never the transaction outcome.
 if d:=pe.Diagnostic;d.Valid()&&(d.Cause==pe.Code||pe.Code=="AGENT_DATABASE_ROLLED_BACK"){
  r.Diagnostic=d
  defer func(){r.Message+=" "+d.Summary(true)+"."}()
 }
 if pe.Code=="AGENT_DATABASE_ROLLED_BACK"{
  r.Status="REJECTED";r.Code=pe.Code
  r.Message="The private InnoDB DML transaction failed and rollback was confirmed. No mutations from this request were committed. Inspect the exact schema/rows and correct the request; do not repeat unchanged failures."
  return
 }
 var message string
 switch pe.Code{
 case "INVALID_PAYLOAD","INVALID_MUTATION":message="Adapter rejected the structured mutation payload before execution."
 case "READ_ONLY":message="Adapter connection is read-only."
 case "TRANSACTION_ACTIVE":message="Adapter rejected the mutation because a transaction is already active."
 case "AGENT_DATABASE_EFFECT_SCOPE":message="Reviewed effect mutation is outside the supported single-table DELETE scope."
 case "AGENT_DATABASE_EFFECT_DRIFT":message="The complete locked effect graph does not match the live approved rights. Indirect rights are retired; request a fresh review."
 case "AGENT_DATABASE_SCOPE":message="Target catalog or table does not match the connected database."
 case "AGENT_DATABASE_TRANSACTION":message="Could not start the dedicated transaction."
 case "AGENT_DATABASE_METADATA_VISIBILITY":message="Cannot prove complete trigger and foreign-key metadata visibility with this connection."
 case "AGENT_DATABASE_METADATA_LOCK":message="Could not acquire the target table metadata lock."
 case "AGENT_DATABASE_BASE_TABLE_REQUIRED":message="Target could not be verified as an InnoDB base table."
 case "AGENT_DATABASE_METADATA_UNVERIFIED":message="Could not verify required table, constraint or column metadata."
 case "AGENT_DATABASE_INDIRECT_WRITE":message="Target participates in a trigger or foreign key; indirect writes are not enabled."
 case "AGENT_DATABASE_TRIGGER_UNSAFE":message="A trigger matching the requested operation is not a verified single-row timestamp assignment; indirect writes are not enabled."
 case "AGENT_DATABASE_FK_CASCADE":message="The requested update/delete may change other rows through a foreign-key action. Only a supported single-table MySQL DELETE can request separately reviewed effects; other cascades remain refused."
 case "AGENT_DATABASE_ROW_IDENTITY":message="Complete non-null row identity is required."
 case "AGENT_DATABASE_INVALID_MUTATION":message="Mutation does not match the verified table schema or row identity."
 case "AGENT_DATABASE_INTERRUPTED","AGENT_DATABASE_MUTATION_FAILED","AGENT_DATABASE_ROW_NOT_CHANGED","AGENT_DATABASE_RESULT_INVALID","AGENT_DATABASE_COMMIT_UNKNOWN":
  r.Code=pe.Code
  return
 case "INTERNAL_ERROR","RESULT_FAILED","CANCELED":r.Code=pe.Code;return
 default:r.Code="DB_ADAPTER_ERROR_UNCLASSIFIED";return
 }
 r.Status="REJECTED"
 r.Code=pe.Code
 r.Message=message+" No mutation statement was dispatched. Inspect metadata/read-only evidence, correct the request if possible, or report the exact blocker. Do not retry an unchanged denial or bypass the native write guard."
}

func agentDBReceiptStatus(raw string)string{
 var r agentDBReceipt
 if json.Unmarshal([]byte(raw),&r)!=nil{return "UNKNOWN"}
 switch r.Status{case "PASS","REJECTED","UNKNOWN":return r.Status}
 return "UNKNOWN"
}

// An uncertain write stops automatic task scheduling. A new explicit owner
// message can ask the AI to reconcile the actual database state, but it cannot
// recreate the retired grants; subsequent writes need fresh checkbox approval.
// Do not infer safety from a later assistant narrative or unrelated receipt.
func agentDBUnconfirmedSinceOwnerMessage(x agentchat.Session)bool{
 outputs:=map[string]string{}
 for i:=len(x.History)-1;i>=0;i--{
  it:=x.History[i]
  if it.Type=="user"{return false}
  if it.Type=="function_call_output"{outputs[it.CallID]=it.Content}
  if it.Type=="function_call"&&it.Name==agentdb.ExecuteTool{
   if out,ok:=outputs[it.CallID];!ok||agentDBReceiptStatus(out)=="UNKNOWN"{return true}
  }
 }
 return false
}
