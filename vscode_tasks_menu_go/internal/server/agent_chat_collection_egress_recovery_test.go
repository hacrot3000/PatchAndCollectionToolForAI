package server

import (
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

func TestAgentLegacyCollectionEgressHistoricalFeedbackFence(t *testing.T) {
 c:=agentchat.ToolCallRecord{CallID:"old-patch",Name:"taskdeck_submit_patch",Status:"done",Result:`{"status":"PASS"}`,FeedbackSent:true,FeedbackStatus:"unknown"}
 h:=[]agentchat.HistoryItem{
  {Type:"function_call",Name:c.Name,CallID:c.CallID,Arguments:`{"name":"old"}`},
  {Type:"function_call_output",CallID:c.CallID,Content:c.Result},
  {Type:"user",Content:"Resume the original task"},
  {Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"new-read",Arguments:"{}"},
 }
 x:=agentchat.Session{ProviderRun:&agentchat.ProviderRun{ID:"new-run",Phase:"acknowledged",CallID:"new-read"},History:h,ToolCalls:[]agentchat.ToolCallRecord{c}}
 if !legacyCollectionSafeEgress(x){t.Fatal("historical confirmed continuation cannot proceed")}
 if x.ToolCalls[0].FeedbackStatus!="unknown"{t.Fatal("historical delivery was falsely acknowledged")}
 for _,status:=range []string{"unknown","pending","running","dispatching","queued","queuing"}{
  x.ToolCalls[0].Status=status
  if legacyCollectionSafeEgress(x){t.Fatal("unsafe native state allowed",status)}
 }
 x.ToolCalls[0]=c
 for _,status:=range []string{"prepared","sending","","failed"}{
  x.ToolCalls[0].FeedbackStatus=status
  if legacyCollectionSafeEgress(x){t.Fatal("unresolved active delivery allowed",status)}
 }
 x.ToolCalls[0]=c
 x.History=h[:2]
 if legacyCollectionSafeEgress(x){t.Fatal("no subsequent response; cannot waive fence")}
 x.History=h
 x.ProviderRun.CallID=c.CallID
 if legacyCollectionSafeEgress(x){t.Fatal("current feedback treated as historical")}
 x.ProviderRun.CallID="new-read"
 x.ProviderRun.Phase="unknown"
 if legacyCollectionSafeEgress(x){t.Fatal("unknown provider egress allowed")}
}
