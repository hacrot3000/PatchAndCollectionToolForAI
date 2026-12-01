package server

import (
 "context"
 "encoding/json"
 "errors"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentdb"
 "bletonfc/vscode_tasks_menu/internal/dbadapter"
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
 Created bool `json:"created,omitempty"`
 Message string `json:"message,omitempty"`
}
func(r agentDBReceipt)text()string{b,_:=json.Marshal(r);return string(b)}
func agentDBRejected(code,msg string)string{return (agentDBReceipt{Status:"REJECTED",Code:code,Message:msg}).text()}
func agentDBInterruptedReceipt()string{return (agentDBReceipt{Status:"UNKNOWN",Code:"DB_WRITE_INTERRUPTED",Message:"The native write checkpoint was interrupted. Inspect the exact database state; do not automatically repeat this mutation."}).text()}

// The caller has persisted the exact function_call and write checkpoint,
// holding the conversation turn lease. This function never sends provider
// requests, restores grants, accepts SQL text or retries a DB write.
func(s *Server) agentDBExecuteObservation(ctx context.Context,x agentchat.Session,raw string)string{
 if !s.agentDatabaseToolsAvailable(x){return agentDBRejected("DB_TOOL_UNAVAILABLE","Agent database execution unavailable in this mode")}
 return s.agentDBExecuteAuthorizedObservation(ctx,x,raw)
}

// Internal shared adapter path. Callers must establish their own lane
// availability, exact durable write intent and owner-conversation lease.
func(s *Server) agentDBExecuteAuthorizedObservation(ctx context.Context,x agentchat.Session,raw string)string{
 req,err:=agentdb.ParseExecute(raw)
 if err!=nil{return agentDBRejected("DB_INVALID_ARGUMENTS",err.Error())}
 receipt:=agentDBReceipt{Status:"REJECTED",ProfileID:req.ProfileID,Database:req.Database,Table:req.Table}
 agentDatabaseProfileMu.RLock()
 defer agentDatabaseProfileMu.RUnlock()
 resolved,err:=s.agentDBResolve(x,req.ProfileID,req.Database)
 if err!=nil{receipt.Code="DB_PROFILE_UNAVAILABLE";receipt.Message=err.Error();return receipt.text()}
 defer resolved.clear()
 err=agentDatabaseGrants.WithAuthorization(agentDBScope(x),resolved.Target,req.Required(),func()error{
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
  if e!=nil{receipt.Code="DB_CONNECTION_FAILED";receipt.Message="No write was dispatched";return nil}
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
  response,e:=manager.Request(opCtx,meta.ID,op,payload)
  if e!=nil||response.Error!=nil{return nil}
  if req.Create!=nil{
   var out dbadapter.ExecuteResult
   if json.Unmarshal(response.Payload,&out)!=nil||dbadapter.ValidateExecuteResult(out)!=nil{return nil}
   receipt.Created=true
  }else{
   var out dbadapter.MutateRowsResult
   if json.Unmarshal(response.Payload,&out)!=nil||dbadapter.ValidateMutateRowsResult(out)!=nil||len(out.Results)!=len(req.Mutations){return nil}
   for i,item:=range out.Results{
    if item.Error!=nil||item.Index!=i||item.Action!=req.Mutations[i].Action||item.AffectedRows!=1{return nil}
   }
   receipt.AffectedRows=int64(len(out.Results))
  }
  receipt.Status="PASS";receipt.Code="";receipt.Message=""
  return nil
 })
 if errors.Is(err,agentdb.ErrDenied){
  receipt.Code="DB_PERMISSION_REQUIRED"
  receipt.Message="Request only missing exact profile/database/table/operation rights via taskdeck_database_permission; do not use scripts, PATCH, COLLECT or raw SQL as a fallback."
 }else if err!=nil{receipt.Code="DB_ADMISSION_FAILED"}
 return receipt.text()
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
