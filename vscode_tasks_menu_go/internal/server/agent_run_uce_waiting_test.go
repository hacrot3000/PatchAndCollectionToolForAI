package server

import (
 "context"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
 "bletonfc/vscode_tasks_menu/internal/agentrun"
)

func TestRunUCEMutationWaitsForApprovalRatherThanDenial(t *testing.T){
 s,_,_,spec:=providerToolRunFixture(t,"run-uce-wait")
 t.Setenv("TASKDECK_EDIT_MODE","uce")
 e:=ownerBoundAgentRunExecutor{server:s,owner:"local"}
 call:=agentchat.HistoryItem{Type:"function_call",CallID:"uce-wait",Name:uce.ToolName,Arguments:"{\"e\":\"c \\\"new.go\\\"\\n+package p\"}",OriginRunID:spec.RunID,ProviderID:spec.ProviderID,ModelID:spec.ModelID,ParentTurnID:spec.ParentTurnID}
 history:=[]agentchat.HistoryItem{{Type:"user",Content:"propose the reviewed patch",ParentTurnID:spec.ParentTurnID},call}
 rec:=agentrun.Record{Spec:spec,History:history,Status:agentrun.WaitingTool}
 results,snapshot,err:=e.ResolveWaitingTool(context.Background(),rec)
 if err!=nil||len(results)!=0||snapshot!=""{t.Fatalf("valid UCE call did not wait for manual approval: %+v %s %v",results,snapshot,err)}
 t.Setenv("TASKDECK_EDIT_MODE","off")
 results,snapshot,err=e.ResolveWaitingTool(context.Background(),rec)
 if err!=nil||len(results)!=1||results[0].CallID!=call.CallID||snapshot==""{t.Fatalf("disabled UCE was not denied: %+v %s %v",results,snapshot,err)}
}
