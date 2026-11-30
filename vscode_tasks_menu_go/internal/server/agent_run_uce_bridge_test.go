package server

import (
 "context"
 "encoding/json"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentrun"
 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

func TestRunUCEBridgeKeepsOriginalWireCall(t *testing.T){
 s,sessionID,_,spec:=providerToolRunFixture(t,"run-uce-wire")
 t.Setenv("TASKDECK_EDIT_MODE","uce")
 providers,e:=s.agentChatProviders();if e!=nil{t.Fatal(e)}
 provider,e:=providers.Get("local",spec.ProviderID);if e!=nil{t.Fatal(e)}
 model,ok:=provider.FindModel(spec.ModelID);if !ok{t.Fatal("model unavailable")}
 opts:=serverAgentRunPromptOptions{server:s,owner:"local"}
 support,e:=opts.ToolSupport(spec,provider,model);if e!=nil||!support.EditTool||support.PatchTool{t.Fatalf("wrong UCE capabilities: %+v %v",support,e)}
 history:=[]agentchat.HistoryItem{{Type:"user",Content:"propose the reviewed patch",ParentTurnID:spec.ParentTurnID}}
 body,e:=(agentchat.CanonicalProviderPayloadBuilder{Options:opts}).Build(spec,provider,model,history);if e!=nil{t.Fatal(e)}
 var payload struct{Tools []struct{Name string `json:"name"`} `json:"tools"`}
 if e=json.Unmarshal(body,&payload);e!=nil{t.Fatal(e)}
 found:=false
 for _,tool:=range payload.Tools{if tool.Name=="taskdeck_submit_patch"{t.Fatal("legacy mutation advertised alongside UCE")};if tool.Name==uce.ToolName{found=true}}
 if !found{t.Fatal("UCE schema missing")}
 item:=agentchat.HistoryItem{Type:"function_call",Name:uce.ToolName,CallID:"wire-uce",Arguments:"{\"e\":\"c \\\"new.go\\\"\\n+package p\"}",OriginRunID:spec.RunID,ProviderID:spec.ProviderID,ModelID:spec.ModelID,ParentTurnID:spec.ParentTurnID}
 history=append(history,item)
 record:=agentrun.Record{Spec:spec,Status:agentrun.WaitingTool,History:history}
 x,e:=s.syncAgentRunConversation("local",record,s.Workspace);if e!=nil{t.Fatal(e)}
 if x.ID!=sessionID||len(x.ToolCalls)!=1||x.History[len(x.History)-1]!=item{t.Fatalf("wire history rewritten: %+v",x.History)}
 ledger:=x.ToolCalls[0]
 if ledger.Name!="taskdeck_submit_patch"||ledger.ArgumentsSHA256!=runPatchPairArgumentSHA(item){t.Fatalf("canonical approval digest mismatch: %+v",ledger)}
 if _,e=s.syncAgentRunConversation("local",record,s.Workspace);e!=nil{t.Fatalf("idempotent sync: %v",e)}
 // No execution or approval is performed by mirroring the run.
 if ledger.Status!="pending"||ledger.PackageSHA256!=""{t.Fatal("unexpected native side effect")}
 _=context.Background()
}
