package server

import (
 "net/http"
 "time"
 "crypto/sha256"
 "encoding/hex"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/commandrequest"
 "bletonfc/vscode_tasks_menu/internal/agentrun"
 "bletonfc/vscode_tasks_menu/internal/agentdb"
)

// Presentation-only projection. Never used to admit execution or infer PASS.
type agentTabActivity struct {
 ID string `json:"id"`
 State string `json:"state"`
 InputKind string `json:"input_kind,omitempty"`
 EventKey string `json:"event_key,omitempty"`
}
func agentTabLegacyState(x agentchat.Session,nativeWait string,automatic bool)string{
 switch x.Status{
 case "requesting_ai","tool_queuing":return "running"
 case "tool_unknown":return "attention"
 }
 if nativeWait!=""{return "queued"}
 if x.Status=="waiting_tool"||x.Status=="tool_rejected"{
  // Only the latest outstanding tool may determine owner attention.
  for i:=len(x.ToolCalls)-1;i>=0;i--{
   c:=x.ToolCalls[i]
   if c.FeedbackSent{continue}
   switch c.Status{
   case "queuing","queued","dispatching","running":return "running"
   case "unknown":return "attention"
   case "pending":
    switch c.Name{
    case agentchat.AskUserToolName,agentdb.PermissionTool,agentchat.AutomationPermissionToolName,commandrequest.ToolName:return "input"
    case "taskdeck_submit_patch":
     if c.ManualRetryOnly||!(x.AutoPatch||c.AutoRunOnce){return "input"}
     return "waiting"
    default:return "waiting"
    }
   case "done","error","rejected":
    if c.FeedbackStatus=="unknown"||c.FeedbackStatus=="failed"{return "attention"}
    if c.Name==commandrequest.ToolName{return "input"}
    if c.Name==agentchat.AskUserToolName||c.Name==agentdb.PermissionTool||c.Name==agentchat.AutomationPermissionToolName{return "waiting"}
    if automatic{return "waiting"}
    return "attention"
   }
   break
  }
  return "waiting"
 }
 switch x.Status{
 case "failed":return "failed"
 case "cancelled":return "stopped"
 case "completed":
  if automatic{return "queued"}
  if x.Continuation!=nil{
   switch x.Continuation.Disposition{
   case agentchat.TurnBlocked:return "attention"
   case agentchat.TurnNeedsContinuation,agentchat.TurnInProgress,agentchat.TurnWaitingTool:return "waiting"
   }
  }
  return "completed" // terminal turn, not independently verified task acceptance
 }
 return "idle"
}

func agentTabRunState(r agentrun.Record)string{
 switch r.Status{
 case agentrun.Running:return "running"
 case agentrun.Queued:return "queued"
 case agentrun.WaitingTool:
  // Check unresolved canonical calls, not historical questions.
  outputs:=map[string]bool{}
  for i:=len(r.History)-1;i>=0;i--{
   item:=r.History[i]
   if item.Type=="function_call_output"{outputs[item.CallID]=true}
   if item.Type!="function_call"||outputs[item.CallID]||item.OriginRunID!=r.Spec.RunID{continue}
   switch item.Name{
   case agentchat.AskUserToolName,agentdb.PermissionTool,agentchat.AutomationPermissionToolName,commandrequest.ToolName:return "input"
   }
  }
  return "waiting"
 case agentrun.Failed:return "failed"
 case agentrun.Stopped:return "stopped"
 case agentrun.Interrupted:return "attention"
 case agentrun.Completed:
  if r.Continuation!=nil{
   switch r.Continuation.Disposition{
   case agentchat.TurnBlocked:return "attention"
   case agentchat.TurnNeedsContinuation,agentchat.TurnInProgress,agentchat.TurnWaitingTool:return "waiting"
   }
  }
  return "completed"
 }
 return "idle"
}
func agentTabPriority(state string)int{
 switch state{
 case "input":return 5
 case "attention":return 4
 case "running":return 3
 case "queued":return 2
 case "waiting":return 1
 }
 return 0
}
func agentTabMerge(x agentchat.Session,state string,runs []agentrun.Record)string{
 var latest *agentrun.Record
 active:=""
 for i:=range runs{
  r:=&runs[i]
  if r.Spec.ConversationID!=x.ID{continue}
  if latest==nil||r.CreatedAt.After(latest.CreatedAt)||r.CreatedAt.Equal(latest.CreatedAt)&&r.Spec.RunID>latest.Spec.RunID{latest=r}
  if r.Status==agentrun.Running||r.Status==agentrun.Queued||r.Status==agentrun.WaitingTool{
   next:=agentTabRunState(*r);if active==""||agentTabPriority(next)>agentTabPriority(active){active=next}
  }
 }
 if active!=""{
  // An old Legacy waiting marker must not mask a live unified attempt.
  if state=="running"&&agentTabPriority(state)>agentTabPriority(active){return state}
  return active
 }
 if latest!=nil&&!latest.UpdatedAt.Before(x.UpdatedAt)&&agentTabPriority(state)==0{return agentTabRunState(*latest)}
 return state
}
// Stable opaque identity for a pending owner action, independent of
// unrelated journal revisions and conversation renames.
func agentTabOwnerInput(x agentchat.Session,runs []agentrun.Record)(string,string){
 kind:=func(name string)string{
  switch name{
  case agentchat.AskUserToolName:return "question"
  case agentdb.PermissionTool,agentchat.AutomationPermissionToolName,"taskdeck_submit_patch",commandrequest.ToolName:return "approval"
  }
  return ""
 }
 hash:=func(v string)string{h:=sha256.Sum256([]byte(v));return hex.EncodeToString(h[:16])}
 for _,r:=range runs{
  if r.Spec.ConversationID!=x.ID||r.Status!=agentrun.WaitingTool{continue}
  outputs:=map[string]bool{}
  for i:=len(r.History)-1;i>=0;i--{
   c:=r.History[i]
   if c.Type=="function_call_output"{outputs[c.CallID]=true}
   if c.Type!="function_call"||c.OriginRunID!=r.Spec.RunID||outputs[c.CallID]{continue}
   if k:=kind(c.Name);k!=""{return k,hash(r.Spec.RunID+"\\x00"+c.CallID)}
  }
 }
 for i:=len(x.ToolCalls)-1;i>=0;i--{
  c:=x.ToolCalls[i]
  if c.FeedbackSent{continue}
  if c.Status=="pending"{if k:=kind(c.Name);k!=""{return k,hash(x.ID+"\\x00"+c.CallID)}}
  break
 }
 return "approval",""
}
// Shared read-only projection for browser and local host notifications.
func(s *Server) agentTabActivitySnapshot(owner string,sessions []agentchat.Session)([]agentTabActivity,error){
 records,err:=s.agentRunRecords(owner)
 if err!=nil{return nil,err}
 // A read-only snapshot, not a start/recover request. Only IDs/states cross
 // the wire; no history, arguments, provider credentials or question text.
 out:=make([]agentTabActivity,0,len(sessions))
 for _,x:=range sessions{
  if x.Archived{continue}
  automatic:=false
  if !s.Config.SharedServerEnabled&&owner=="local"{
   candidate:=x
   if x.Continuation!=nil{c:=*x.Continuation;c.NextRetryAt=nil;candidate.Continuation=&c}
   if x.TaskPlan!=nil{p:=*x.TaskPlan;p.NextRetryAt=nil;candidate.TaskPlan=&p}
   automatic=agentchat.StandaloneAutoContinueCandidate(candidate)||agentchat.TaskPlanAutoContinueCandidate(candidate)
   if !automatic{_,automatic=agentAutoFeedbackCandidate(x)}
  }
  state:=agentTabLegacyState(x,agentNativeWaitSnapshot(s.agentOwnerJournalRuntimeNamespace(),owner,x.ID),automatic)
  row:=agentTabActivity{ID:x.ID,State:agentTabMerge(x,state,records)}
  if row.State=="input"{row.InputKind,row.EventKey=agentTabOwnerInput(x,records)}
  out=append(out,row)
 }
 return out,nil
}
func(s *Server) writeAgentTabActivity(w http.ResponseWriter,owner string,sessions []agentchat.Session,observedAt time.Time){
 out,err:=s.agentTabActivitySnapshot(owner,sessions)
 if err!=nil{http.Error(w,"agent activity unavailable",http.StatusServiceUnavailable);return}
 w.Header().Set("Cache-Control","no-store")
 scope:=sha256.Sum256([]byte(s.agentOwnerWorkspace()+"\x00"+owner))
 writeJSON(w,http.StatusOK,map[string]any{"activity":out,"scope":hex.EncodeToString(scope[:16]),"observed_at":observedAt.Format(time.RFC3339Nano)})
}
