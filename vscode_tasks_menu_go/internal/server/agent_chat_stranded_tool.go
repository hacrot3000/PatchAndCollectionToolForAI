package server

import (
 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/commandrequest"
)

// A stale session label is not itself proof of ambiguous execution. Restore
// only a fully acknowledged current provider response with exactly one
// unresolved, never-dispatched proposal/decision or a saved user decision.
// Require all earlier tool ledgers to be acknowledged and preserve all
// history, approvals and owner settings. Genuine UNKNOWN remains fenced.
func agentStrandedToolStatus(x agentchat.Session) string {
 if x.Owner!="local"||x.Archived||x.Status!="tool_unknown"||x.ProviderRun==nil||
  x.ProviderRun.Phase!="completed"||len(x.History)==0{return ""}
 tail:=x.History[len(x.History)-1]
 if tail.Type!="function_call"||tail.CallID==""||tail.OriginRunID!=""{return ""}
 for _,h:=range x.History[:len(x.History)-1]{if h.CallID==tail.CallID{return ""}}
 idx:=-1
 for i,c:=range x.ToolCalls{
  if c.CallID==tail.CallID{
   if idx>=0{return ""};idx=i;continue
  }
  switch c.Status{case "done","error","rejected":default:return ""}
  if !c.FeedbackSent||c.FeedbackStatus!="acknowledged"{return ""}
 }
 if idx<0{return ""}
 c:=x.ToolCalls[idx]
 if c.AgentRunID!=""||c.FeedbackSent||c.FeedbackStatus!=""{return ""}
 if c.Name==commandrequest.ToolName&&agentchat.ValidCommandRequestRecord(c,x.History){return "waiting_tool"}
 if (c.Status=="pending"||c.Status=="done")&&agentchat.ValidUserDecisionRecord(c,x.History){return "waiting_tool"}
 if c.Status!="pending"||c.Name!="taskdeck_submit_patch"||!agentPatchHasNoNativeAttempt(c)||!agentRejectedCallMatchesWire(c,tail){return ""}
 if x.EventSeq==0||uint64(len(x.Events))!=x.EventSeq{return ""}
 for i,e:=range x.Events{
  if e.Seq!=uint64(i+1){return ""}
  if e.CallID==c.CallID{
   switch e.Kind{case "tool_queuing","tool_queued","tool_running","tool_final","tool_recovered","tool_queue_interrupted","feedback_prepared","feedback_acknowledged","feedback_unknown":return ""}
  }
 }
 return "waiting_tool"
}

// Caller holds the canonical session lease. No provider or native egress.
func agentRestoreStrandedToolStatus(x *agentchat.Session) bool {
 if status:=agentStrandedToolStatus(*x);status!=""{
  x.Status=status
  x.AppendEvent("tool_status_recovered",status,x.History[len(x.History)-1].CallID,"verified_pending_tool_state")
  return true
 }
 for i:=range x.ToolCalls{
  if agentLegacyStalePatchCanRecover(*x,i){agentRecordStalePatchDenial(x,i);return true}
 }
 return false
}

func agentBlockedMessageNotice(x agentchat.Session) string {
 switch x.Status{
 case "tool_unknown":
  return "Conversation requires tool recovery: prior tool outcome is UNKNOWN, not an active AI request. Use Check native Patch status or Get the last result and send to AI on the affected tool card. Changing COLLECT/PATCH permissions cannot resolve an unknown native result. Your new message was not sent."
 case "waiting_tool":
  for i:=len(x.ToolCalls)-1;i>=0;i--{
   c:=x.ToolCalls[i]
   if !agentFeedbackCallIsCurrent(x,c.CallID)||c.FeedbackSent||c.FeedbackStatus!=""{continue}
   if c.Name==commandrequest.ToolName&&c.Status=="pending"{return "Command Execution Request requires explicit review: execute or reject each block, then review and Send results. Auto Continue cannot resolve this request. Your new message was not sent."}
   if c.Status=="pending"&&agentchat.ValidUserDecisionRecord(c,x.History){
    return "Conversation requires tool recovery: answer the pending question or permission card in chat. Changing the menu alone does not answer a pending permission request. Your new message was not sent."
   }
   if c.Status=="pending"{
    return "Conversation requires tool recovery: a Patch proposal is awaiting approval or native dispatch. Approve or reject the proposal, or enable Auto apply Patch if desired. Your new message was not sent."
   }
   if c.Status=="done"||c.Status=="error"||c.Status=="rejected"{
    return "Conversation requires tool recovery: a saved tool result awaits delivery. Send the existing result to AI; do not rerun the tool. Your new message was not sent."
   }
  }
  return "Conversation requires tool recovery: inspect the current tool card and its native status. Your new message was not sent."
 }
 return ""
}
