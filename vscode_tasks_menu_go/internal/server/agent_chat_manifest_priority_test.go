package server

import (
 "context"
 "encoding/json"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestPriorityManifestCollectionDispatch(t *testing.T){
 s,id:=newAgentConversationFixture(t,"stateless")
 reads,calls:=0,0
 s.AgentCollectionCall=func(_ string,_ patchtool.ProjectIdentity,_ []byte)string{reads++;return `{"status":"PASS","results":[]}`}
 steps:=[]agentchat.FunctionCall{
  {CallID:"manifest-help",Name:agentchat.AIManifestToolName,Arguments:`{"name":"UCC"}`},
  {CallID:"bad-read",Name:"taskdeck_collect_workspace",Arguments:`{"c":"read"}`},
  {CallID:"bad-manifest",Name:agentchat.AIManifestToolName,Arguments:`{"part":1}`},
  {CallID:"manifest-repair",Name:agentchat.AIManifestToolName,Arguments:`{"name":"UCC"}`},
  {CallID:"valid-read",Name:"taskdeck_collect_workspace",Arguments:`{"c":"HANDOFF.md"}`},
 }
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,body []byte)(agentchat.ResponsesResult,error){
  if calls>0{
   var wire struct{Input []struct{Type string;CallID string `json:"call_id"`;Output string}}
   if json.Unmarshal(body,&wire)!=nil{t.Fatal("invalid request")}
   count:=0
   for _,it:=range wire.Input{if it.Type=="function_call_output"&&it.CallID==steps[calls-1].CallID{count++;if it.Output==""||strings.Contains(it.Output,"UNSUPPORTED_TOOL"){t.Fatal("invalid continuation",it.Output)}}}
   if count!=1{t.Fatal("missing or duplicated current tool output",count)}
  }
  calls++
  if calls<=len(steps){return agentchat.ResponsesResult{ResponseID:"step-"+steps[calls-1].CallID,Calls:[]agentchat.FunctionCall{steps[calls-1]}},nil}
  return agentchat.ResponsesResult{ResponseID:"final",Text:"Done"},nil
 }
 w:=invokeAI(t,s.agentChatSessionItemAPI,"POST","/api/agent/sessions/"+id+"/messages",map[string]any{"message":"Inspect HANDOFF.md","confirm_external":true,"expected_revision":1})
 if w.Code!=200||calls!=len(steps)+1||reads!=1{t.Fatalf("mixed dispatch failed: HTTP=%d calls=%d reads=%d %s",w.Code,calls,reads,w.Body)}
 store,e:=s.agentChatStore();if e!=nil{t.Fatal(e)}
 saved,e:=store.Get(id,"local");if e!=nil{t.Fatal(e)}
 if len(saved.ToolCalls)!=0{t.Fatal("manifest became mutation proposal")}
 for _,step:=range steps{n:=0;for _,it:=range saved.History{if it.Type=="function_call_output"&&it.CallID==step.CallID{n++}};if n!=1{t.Fatal("canonical tool output missing/duplicate",step.CallID,n)}}
}
