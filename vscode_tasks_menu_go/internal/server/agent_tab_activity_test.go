package server

import (
 "testing"
 "time"
 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentrun"
)

func TestAgentTabActivityProjection(t *testing.T){
 x:=agentchat.Session{ID:"a",Status:"waiting_tool",ToolCalls:[]agentchat.ToolCallRecord{{Name:agentchat.AskUserToolName,Status:"pending"}}}
 if got:=agentTabLegacyState(x,"",false);got!="input"{t.Fatal(got)}
 x.ToolCalls[0].Name="taskdeck_database_permission"
 if got:=agentTabLegacyState(x,"",false);got!="input"{t.Fatal(got)}
 x.ToolCalls[0].Name="taskdeck_submit_patch";x.AutoPatch=true
 if got:=agentTabLegacyState(x,"",false);got!="waiting"{t.Fatal(got)}
 x.ToolCalls[0].ManualRetryOnly=true
 if got:=agentTabLegacyState(x,"",false);got!="input"{t.Fatal(got)}
 x.Status="completed"
 if got:=agentTabLegacyState(x,"",true);got!="queued"{t.Fatal(got)}
 x.Continuation=&agentchat.TurnContinuation{Disposition:agentchat.TurnNeedsContinuation}
 if got:=agentTabLegacyState(x,"",false);got!="waiting"{t.Fatal(got)}
 x.Continuation=nil;x.UpdatedAt=time.Now()
 old:=agentrun.Record{Spec:agentchat.RunSpec{RunID:"old",ConversationID:"a"},Status:agentrun.Failed,UpdatedAt:x.UpdatedAt.Add(-time.Hour)}
 if got:=agentTabMerge(x,"completed",[]agentrun.Record{old});got!="completed"{t.Fatal(got)}
 r:=agentrun.Record{Spec:agentchat.RunSpec{RunID:"r",ConversationID:"a"},Status:agentrun.WaitingTool,History:[]agentchat.HistoryItem{{Type:"function_call",CallID:"q",Name:agentchat.AskUserToolName,OriginRunID:"r"}}}
 if got:=agentTabMerge(x,"completed",[]agentrun.Record{old,r});got!="input"{t.Fatal(got)}
 r.History=append(r.History,agentchat.HistoryItem{Type:"function_call_output",CallID:"q"})
 if got:=agentTabRunState(r);got!="waiting"{t.Fatal(got)}
 r.Spec.ConversationID="other"
 if got:=agentTabMerge(x,"completed",[]agentrun.Record{r});got!="completed"{t.Fatal(got)}
}
