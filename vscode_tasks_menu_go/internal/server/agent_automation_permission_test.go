package server

import (
 "context"
 "encoding/json"
 "strings"
 "testing"
 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestAgentAutomationPermissionOwnerDecision(t *testing.T){
 for _,grant:=range []bool{false,true}{
  name:="deny";if grant{name="partial grant"}
  t.Run(name,func(t *testing.T){
   s,id:=newAgentConversationFixture(t,"stateless")
   store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
   calls:=0
   s.AgentCollectionCall=func(_ string,_ patchtool.ProjectIdentity,_ []byte)string{t.Fatal("permission request executed COLLECT");return ""}
   s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
    calls++
    if calls==1{
     if !strings.Contains(string(payload),agentchat.AutomationPermissionToolName){t.Fatal("permission tool missing")}
     return agentchat.ResponsesResult{ResponseID:"permission",Calls:[]agentchat.FunctionCall{{CallID:"auto-1",Name:agentchat.AutomationPermissionToolName,Arguments:`{"permissions":["collect_execute","patch"],"reason":"Decode offline evidence"}`}}},nil
    }
    if calls!=2{t.Fatal("duplicate decision egress")}
    var wire struct{Input []struct{Type string;CallID string `json:"call_id"`;Output string}}
    if json.Unmarshal(payload,&wire)!=nil{t.Fatal("invalid wire")}
    count:=0
    for _,it:=range wire.Input{if it.Type=="function_call_output"&&it.CallID=="auto-1"{
     count++;var out agentchat.AutomationPermissionResult
     if json.Unmarshal([]byte(it.Output),&out)!=nil||out.OwnerReason!="Only decoder"{t.Fatalf("wrong decision %s",it.Output)}
     if grant&&(out.Status!="GRANTED"||len(out.Granted)!=1||out.Granted[0]!="collect_execute"){t.Fatal("wrong selected grant")}
     if !grant&&(out.Status!="DENIED"||len(out.Granted)!=0){t.Fatal("wrong denial")}
    }}
    if count!=1{t.Fatalf("decision count=%d",count)}
    return agentchat.ResponsesResult{ResponseID:"continued",Text:"Continuing under owner decision."},nil
   }
   path:="/api/agent/sessions/"+id
   first:=invokeAI(t,s.agentChatSessionItemAPI,"POST",path+"/messages",map[string]any{"message":"Request command access","confirm_external":true,"expected_revision":1})
   if first.Code!=200{t.Fatalf("request: %d %s",first.Code,first.Body)}
   x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
   if x.Status!="waiting_tool"||len(x.ToolCalls)!=1||x.ToolCalls[0].Status!="pending"||x.AutoExecuteCollection||x.AutoPatch{t.Fatal("request granted access before owner")}
   if _,ok:=agentAutoPatchCandidate(x);ok{t.Fatal("permission became Patch")}
   endpoint:=path+"/tools/auto-1/automation-permission"
   payload:=map[string]any{"expected_revision":x.Revision,"automation_revision":x.AutomationRevision,"arguments_sha256":x.ToolCalls[0].ArgumentsSHA256,"selected":[]string{"collection"},"owner_reason":"Only decoder","confirm_execution":true,"confirm_external":true}
   if res:=invokeAI(t,s.agentChatSessionItemAPI,"POST",endpoint,payload);res.Code!=409||calls!=1{t.Fatalf("unrequested permission accepted: %d %s",res.Code,res.Body)}
   payload["selected"]=[]string{"collect_execute"};payload["confirm_execution"]=false
   if res:=invokeAI(t,s.agentChatSessionItemAPI,"POST",endpoint,payload);res.Code!=403||calls!=1{t.Fatal("missing explicit confirmation accepted")}
   // A concurrent menu change must invalidate the old decision card.
   if _,err=store.UpdateAutomation(id,"local",s.Workspace,x.Revision,"collection",false,"");err!=nil{t.Fatal(err)}
   payload["confirm_execution"]=true
   if res:=invokeAI(t,s.agentChatSessionItemAPI,"POST",endpoint,payload);res.Code!=409||calls!=1{t.Fatal("stale automation grant accepted")}
   x,err=store.Get(id,"local");if err!=nil{t.Fatal(err)}
   payload["expected_revision"]=x.Revision;payload["automation_revision"]=x.AutomationRevision
   if !grant{payload["selected"]=[]string{};payload["confirm_execution"]=false}
   sent:=invokeAI(t,s.agentChatSessionItemAPI,"POST",endpoint,payload)
   if sent.Code!=200{t.Fatalf("decision: %d %s",sent.Code,sent.Body)}
   x,err=store.Get(id,"local");if err!=nil{t.Fatal(err)}
   if x.AutoExecuteCollection!=grant||x.AutoPatch||x.AutoCollection==nil||*x.AutoCollection||x.ToolCalls[0].FeedbackStatus!="acknowledged"||calls!=2{t.Fatalf("independent settings/receipt lost: %+v",x.ToolCalls)}
   if res:=invokeAI(t,s.agentChatSessionItemAPI,"POST",endpoint,payload);res.Code!=409||calls!=2{t.Fatal("decision replay accepted")}
  })
 }
}
