package server

import (
 "testing"
 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

func TestUCEJournalAcceptsBoundPendingAndSingleSafeDenial(t *testing.T){
 t.Setenv("TASKDECK_EDIT_MODE","uce")
 s,id:=newAgentConversationFixture(t,"stateless")
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 raw:="{\"e\":\"c \\\"new.go\\\"\\n+package p\"}"
 appendAgentProviderResult(&x,agentchat.ResponsesResult{ResponseID:"r",Calls:[]agentchat.FunctionCall{{CallID:"uce",Name:uce.ToolName,Arguments:raw}}},true)
 if x.Status!="waiting_tool"||len(x.ToolCalls)!=1{t.Fatal("valid UCE not staged")}
 if _,err=store.Save(x,x.Revision);err!=nil{t.Fatalf("UCE pending journal rejected: %v",err)}
 y,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 y.ToolCalls[0].ArgumentsSHA256=agentchat.ProviderPayloadDigest([]byte("other"))
 if _,err=store.Save(y,y.Revision);err==nil{t.Fatal("changed approval digest accepted")}
 s,id=newAgentConversationFixture(t,"stateless");store,err=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 appendAgentProviderResult(&x,agentchat.ResponsesResult{ResponseID:"r",Calls:[]agentchat.FunctionCall{{CallID:"bad",Name:uce.ToolName,Arguments:"{}"}}},true)
 if x.Status!="tool_rejected"||len(x.ToolCalls)!=1||x.ToolCalls[0].Result==""||x.ToolCalls[0].QueuePath!=""{t.Fatal("invalid UCE denial not singular and safe")}
 if _,err=store.Save(x,x.Revision);err!=nil{t.Fatalf("UCE rejection journal rejected: %v",err)}
}
