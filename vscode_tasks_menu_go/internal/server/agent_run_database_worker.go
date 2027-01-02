package server

import (
 "context"
 "errors"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentdb"
 "bletonfc/vscode_tasks_menu/internal/agentrun"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

func agentRunDBInputBinding(run agentrun.Record,inputs AgentRunInputs,callID string)error{
 if err:=verifyAgentRunSnapshotBinding(run.Spec,inputs.Snapshot);err!=nil{return err}
 if len(inputs.Snapshot.History)>len(run.History){return errors.New("run history differs from immutable input")}
 for i,item:=range inputs.Snapshot.History{
  if item!=run.History[i]||item.Type=="function_call"&&item.CallID==callID{
   return errors.New("run history differs from immutable input or already contains database call")
  }
 }
 return nil
}

func agentRunDBOwnerTurn(run agentrun.Record,inputs AgentRunInputs)bool{
 for _,item:=range inputs.Snapshot.History{
  if item.Type=="user"&&item.ParentTurnID==run.Spec.ParentTurnID&&item.OriginRunID==""{return true}
 }
 return false
}

func(s *Server) agentRunDatabaseAvailable(owner string,spec agentchat.RunSpec,inputs AgentRunInputs,x agentchat.Session,enabled bool)bool{
 return enabled&&agentdb.ToolsEnabled&&owner=="local"&&x.Owner==owner&&!s.Config.SharedServerEnabled&&
  !x.Archived&&x.ID==spec.ConversationID&&x.Workspace==s.agentOwnerWorkspace()&&x.ProjectID==inputs.ProjectID&&
  s.DBAdapters!=nil&&s.agentRunCollectionAllowed(owner,spec,inputs)
}

// Worker-only bridge. No HTTP route can call the executor. The manager's
// durable intent/receipt fence owns the exact active attempt, while the
// canonical owner turn lease and process grants own database authority.
func(e ownerBoundAgentRunExecutor) resolveRunDatabaseTool(ctx context.Context,run agentrun.Record,enabled bool)(bool,[]agentchat.HistoryItem,string,error){
 if !enabled{return false,nil,"",nil}
 call,permission:=agentrun.PendingDatabasePermission(run)
 if !permission{
  var ok bool
  call,ok=agentrun.PendingDatabaseWrite(run)
  if !ok{return false,nil,"",nil}
 }
 fail:=func(err error)(bool,[]agentchat.HistoryItem,string,error){return true,nil,"",err}
 if e.server==nil||run.Status!=agentrun.WaitingTool{return fail(errors.New("native database run unavailable"))}
 s:=e.server
  if s.Config.SharedServerEnabled{
   registry,registryErr:=s.agentWorkspaceRegistryForOwner(e.owner)
   if registryErr!=nil{return fail(registryErr)}
   if _,liveErr:=s.agentRequireLiveWorkspaceBinding(ctx,run.Spec,e.owner,registry);liveErr!=nil{return fail(liveErr)}
  }
 inputs,err:=s.ResolveAgentRunInputs(agentrun.WithPrincipalOwner(ctx,e.owner),run.Spec)
 if err!=nil{return fail(err)}
 if err=agentRunDBInputBinding(run,inputs,call.CallID);err!=nil{return fail(err)}
 identity,err:=patchtool.ReadProjectIdentity(inputs.ExecutionWorkspacePath)
 if err!=nil||identity.ID!=inputs.ProjectID{return fail(errors.New("native database execution workspace identity mismatch"))}
 // WaitingTool becomes visible just before this resolver runs. A fast
 // explicit owner review can briefly hold the conversation lease. Wait
 // boundedly before native admission instead of failing a valid run.
 leaseDeadline:=time.NewTimer(3*time.Second);defer leaseDeadline.Stop()
 tick:=time.NewTicker(10*time.Millisecond);defer tick.Stop()
 var release func()
 for{
  var ok bool
  release,ok=s.lockAgentTurn(e.owner,run.Spec.ConversationID)
  if ok{break}
  select{case <-ctx.Done():return fail(ctx.Err());case <-leaseDeadline.C:return fail(errors.New("conversation busy; native database tool not started"));case <-tick.C:}
 }
 defer release()
 if ctx.Err()!=nil{return fail(ctx.Err())}
 store,err:=s.agentChatStore()
 if err!=nil{return fail(err)}
 x,err:=store.Get(run.Spec.ConversationID,e.owner)
 if err!=nil{return fail(err)}
 if !s.agentRunDatabaseAvailable(e.owner,run.Spec,inputs,x,enabled){return false,nil,"",nil}
 manager,err:=s.agentRunManager(e.owner)
 if err!=nil{return fail(err)}
 // Approval/stop may have won while the worker was waiting for the lease.
 // A stale resolver must not retire grants or dispatch any write.
 current,ok:=manager.Get(run.Spec.RunID)
 if !ok||current.Status!=agentrun.WaitingTool||current.Spec.AttemptID!=run.Spec.AttemptID||current.Spec.ContextSnapshotID!=run.Spec.ContextSnapshotID{return true,nil,"",nil}
 scope:=agentDBScope(x)
 if manager.DatabaseWriteReviewRequired(run,agentRunDBOwnerTurn(run,inputs)){
  agentDatabaseGrants.Clear(scope)
  return fail(agentrun.ErrDatabaseWriteReview)
 }
 var output string
 if permission{
  if _,err:=agentdb.ParsePermission(call.Arguments);err==nil{
   // Only the dedicated owner approval route may resolve this call.
   return true,nil,"",nil
  }else{output=agentDBRejected("DB_INVALID_ARGUMENTS",scrubAIContext(err.Error(),240)+". No permission request or write was dispatched. Correct exact profile/database, tables and operations; include a nonempty reason. Use DATABASE Manifest if needed. Do not resend unchanged or bypass owner approval.")}
 }else{
  output,err=manager.ExecuteDatabaseWrite(ctx,run.Spec.RunID,run.Spec.AttemptID,run.Spec.ContextSnapshotID,call.CallID,func(active context.Context,canonical agentchat.HistoryItem)string{
   return s.agentDBExecuteAuthorizedObservation(active,x,canonical.Arguments)
  })
  if err!=nil{
   agentDatabaseGrants.Clear(scope)
   return fail(agentrun.ErrDatabaseWriteReview)
  }
 }
 unknown:=!permission&&agentDBReceiptStatus(output)=="UNKNOWN"
 if unknown{agentDatabaseGrants.Clear(scope)}
 result:=agentchat.HistoryItem{Type:"function_call_output",CallID:call.CallID,Content:output,OriginRunID:run.Spec.RunID,ProviderID:run.Spec.ProviderID,ModelID:run.Spec.ModelID,ParentTurnID:run.Spec.ParentTurnID}
 history:=append(append([]agentchat.HistoryItem(nil),run.History...),result)
 snapshots,err:=s.agentContextSnapshotStore(e.owner)
 if err!=nil{return fail(err)}
 sources:=append(append([]string(nil),inputs.Snapshot.SourceRefs...),agentNativeToolResultSourceRef(call.CallID))
 snapshot,err:=snapshots.CreateWithPolicy(run.Spec.OwnerWorkspaceID,run.Spec.ConversationID,inputs.ProjectID,history,sources,inputs.Snapshot.Policy)
 if err!=nil{return fail(err)}
 if unknown{return true,[]agentchat.HistoryItem{result},snapshot.ID,agentrun.ErrDatabaseWriteReview}
 return true,[]agentchat.HistoryItem{result},snapshot.ID,nil
}
