package server

import (
 "context"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
 "bletonfc/vscode_tasks_menu/internal/agentrun"
)

func TestDefaultMutationPromptUsesUCEAndLegacyRequiresOptIn(t *testing.T) {
	x := agentchat.Session{Owner: "local", ProjectID: "project"}
	t.Setenv("TASKDECK_EDIT_MODE", "")
	defaultPrompt, _ := agentChatInstructionsWithAutomationParts(x, true, "project-key")
	if !strings.Contains(defaultPrompt, "taskdeck_edit") || strings.Contains(defaultPrompt, "taskdeck_submit_patch") || strings.Contains(defaultPrompt, "patch_python") {
		t.Fatalf("default mutation prompt is not UCE-only: %q", defaultPrompt)
	}
	t.Setenv("TASKDECK_EDIT_MODE", "legacy")
	legacyPrompt, _ := agentChatInstructionsWithAutomationParts(x, true, "project-key")
	if !strings.Contains(legacyPrompt, "taskdeck_submit_patch") || !strings.Contains(legacyPrompt, "Python patch") || strings.Contains(legacyPrompt, "patch_python") {
		t.Fatalf("legacy prompt must identify the tool without duplicating its field schema: %q", legacyPrompt)
	}
	wire, err := agentchat.BuildResponsesRequest(agentchat.RequestConfig{Model: "m", Instructions: legacyPrompt, Mode: agentchat.Stateless, Next: []agentchat.HistoryItem{{Type: "user", Content: "test"}}, EnablePatchTool: true})
	if err != nil || !strings.Contains(string(wire), `"patch_python"`) {
		t.Fatalf("legacy tool schema missing patch_python: err=%v", err)
	}
}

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
