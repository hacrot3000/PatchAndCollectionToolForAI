package server

import (
 "context"
 "errors"
 "reflect"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
 "bletonfc/vscode_tasks_menu/internal/agentrun"
)

// Validate the entire set before changing any ledger entry. A map keyed
// only by provider call ID would silently overwrite duplicate output and
// lose parent-turn provenance. Historical archived receipts are read-only;
// a successful request cannot manufacture a new active ledger record.
func runPatchFeedbackAckIndices(session agentchat.Session,spec agentchat.RunSpec,history []agentchat.HistoryItem)([]int,error){
 if spec.RunID==""||session.ID!=spec.ConversationID{return nil,errors.New("run feedback conversation mismatch")}
 var indices []int
 seen:=map[string]bool{}
 for i,call:=range session.ToolCalls{
  if call.AgentRunID!=spec.RunID{continue}
  if call.Name!="taskdeck_submit_patch"{continue}
  // Pending approval has no feedback intent; an unprepared output
  // in the request is nevertheless a contradiction, not an ACK.
  hasOutput:=false
  for _,item:=range history{
   if item.Type=="function_call_output"&&item.CallID==call.CallID{hasOutput=true;break}
  }
  if !hasOutput&&!call.FeedbackSent&&call.FeedbackStatus==""{continue}
  if !hasOutput&&call.FeedbackStatus=="acknowledged"{continue}
  if seen[call.CallID]{return nil,errors.New("ambiguous run feedback ledger")}
  seen[call.CallID]=true
  bound,err:=canonicalRunToolCall(session.ToolCalls,call.CallID,spec.RunID)
  if err!=nil{return nil,err}
  pair,err:=runPatchEvidencePair(history,spec,call.CallID)
  if err!=nil{return nil,err}
  if digest:=runPatchPairArgumentSHA(pair[0]);digest==""||bound.ArgumentsSHA256!=digest||bound.Result==""||bound.Result!=pair[1].Content||!bound.FeedbackSent{
   return nil,errors.New("run feedback receipt does not match the acknowledged provider input")
  }
  if bound.Status!="done"&&bound.Status!="error"&&bound.Status!="rejected"{return nil,errors.New("run feedback receipt is not final")}
  switch bound.FeedbackStatus{
  case "acknowledged": // Idempotent observation, no new event.
  case "prepared":indices=append(indices,i)
  default:return nil,errors.New("run feedback delivery requires review")
  }
 }
 return indices,nil
}

// Only invoked after successful provider completion for this exact immutable
// history. It cannot create a native receipt or accept a task milestone.
func (s *Server) acknowledgeRunPatchFeedback(ctx context.Context, owner string, spec agentchat.RunSpec, history []agentchat.HistoryItem) error {
 if err:=ctx.Err();err!=nil{return err}
 // Collection-only requests do not need to acquire the Patch ledger lock.
 // A present Patch call with missing or foreign output still reaches exact validation.
 hasPatch:=false
 for _,item:=range history{
  if item.Type=="function_call"&&item.OriginRunID==spec.RunID&&(item.Name=="taskdeck_submit_patch"||item.Name==uce.ToolName){hasPatch=true;break}
 }
 if !hasPatch{return nil}
 inputs,err:=s.ResolveAgentRunInputs(agentrun.WithPrincipalOwner(ctx,owner),spec)
 if err!=nil{return err}
	if s.Config.SharedServerEnabled {
		registry, registryErr := s.agentWorkspaceRegistryForOwner(owner)
		if registryErr != nil {
			return registryErr
		}
		if _, liveErr := s.agentRequireLiveWorkspaceBinding(ctx, spec, owner, registry); liveErr != nil {
			return liveErr
		}
	}
 if err=verifyAgentRunSnapshotBinding(spec,inputs.Snapshot);err!=nil{return err}
 if !reflect.DeepEqual(history,inputs.Snapshot.History){return errors.New("run feedback input differs from immutable snapshot")}
 release,ok:=s.lockAgentTurn(owner,spec.ConversationID)
 if !ok{return errors.New("run feedback acknowledgement requires conversation review")}
 defer release()
 if err=ctx.Err();err!=nil{return err}
 store,err:=s.agentChatStore()
 if err!=nil{return err}
 session,err:=store.Get(spec.ConversationID,owner)
 if err!=nil{return err}
 if session.Owner!=owner||session.Archived||session.ProjectID!=inputs.ProjectID||session.Workspace!=inputs.OwnerWorkspacePath{return errors.New("run feedback acknowledgement scope mismatch")}
 indices,err:=runPatchFeedbackAckIndices(session,spec,history)
 if err!=nil{return err}
 if len(indices)==0{return nil}
 for _,i:=range indices{
  call:=&session.ToolCalls[i]
  call.FeedbackStatus="acknowledged"
  session.AppendEvent("feedback_acknowledged",session.Status,call.CallID,"agent_run")
 }
 if session.Status=="requesting_ai"{session.Status="completed"}
 // A cancelled stream must not promote a prepared/unknown delivery.
 // The journal CAS remains the commit boundary; do not retry it blindly.
 if err=ctx.Err();err!=nil{return err}
 // Copy the exact acknowledged rows before Save: archive compaction may
 // reuse the underlying ToolCalls slice. Release only after a successful CAS.
 acknowledged:=make([]agentchat.ToolCallRecord,0,len(indices))
 for _,i:=range indices{acknowledged=append(acknowledged,session.ToolCalls[i])}
 _,err=store.Save(session,session.Revision)
 if err!=nil{return err}
 child:=s.agentExecutionServer(inputs.ExecutionWorkspacePath)
 for _,call:=range acknowledged{child.agentReleaseAcknowledgedUCE(owner,session.ID,call)}
 return nil
}
