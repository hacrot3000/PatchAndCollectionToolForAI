package server

import (
 "context"
 "reflect"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

func TestAgentRunPatchFeedbackAckExactInput(t *testing.T){
 spec:=agentchat.RunSpec{RunID:"run-owned",ConversationID:"conv",ProviderID:"provider",ModelID:"model",ParentTurnID:"parent"}
 for _,variant:=range []struct{name,tool,args string}{
  {"legacy","taskdeck_submit_patch",`{"name":"test"}`},
  {"UCE","taskdeck_edit",`{"e":"@F7\nd 2"}`},
 }{
  t.Run(variant.name,func(t *testing.T){
   patch:=agentchat.HistoryItem{Type:"function_call",CallID:"call-1",Name:variant.tool,Arguments:variant.args,OriginRunID:spec.RunID,ProviderID:spec.ProviderID,ModelID:spec.ModelID,ParentTurnID:spec.ParentTurnID}
   out:=agentchat.HistoryItem{Type:"function_call_output",CallID:patch.CallID,Content:`{"status":"FAIL","run_id":"native-123456","rc":1}`,OriginRunID:spec.RunID,ProviderID:spec.ProviderID,ModelID:spec.ModelID,ParentTurnID:spec.ParentTurnID}
   digest:=runPatchPairArgumentSHA(patch)
   if digest==""{t.Fatal("valid patch arguments did not produce a ledger digest")}
   if variant.name=="UCE"&&digest==agentPatchPayloadSHA256(patch.Arguments){t.Fatal("UCE wire digest was used instead of normalized ledger digest")}
   call:=agentchat.ToolCallRecord{CallID:patch.CallID,AgentRunID:spec.RunID,Name:"taskdeck_submit_patch",Status:"error",ArgumentsSHA256:digest,Result:out.Content,FeedbackSent:true,FeedbackStatus:"prepared"}
   x:=agentchat.Session{ID:spec.ConversationID,ToolCalls:[]agentchat.ToolCallRecord{call}}
   h:=[]agentchat.HistoryItem{patch,out}
   if indices,err:=runPatchFeedbackAckIndices(x,spec,h);err!=nil||!reflect.DeepEqual(indices,[]int{0}){t.Fatalf("exact prepared ACK: %v %v",indices,err)}
   if x.ToolCalls[0].FeedbackStatus!="prepared"{t.Fatal("validation mutated ledger")}
   for _,tc:=range []struct{name string;mutate func(*agentchat.Session,*[]agentchat.HistoryItem)}{
    {"duplicate output",func(_ *agentchat.Session,z *[]agentchat.HistoryItem){*z=append(*z,(*z)[1])}},
    {"duplicate proposal",func(_ *agentchat.Session,z *[]agentchat.HistoryItem){*z=append([]agentchat.HistoryItem{(*z)[0]},(*z)...)}},
    {"duplicate ledger",func(y *agentchat.Session,_ *[]agentchat.HistoryItem){y.ToolCalls=append(y.ToolCalls,y.ToolCalls[0])}},
    {"foreign parent",func(_ *agentchat.Session,z *[]agentchat.HistoryItem){(*z)[1].ParentTurnID="other"}},
    {"foreign provider",func(_ *agentchat.Session,z *[]agentchat.HistoryItem){(*z)[0].ProviderID="other"}},
    {"foreign run",func(_ *agentchat.Session,z *[]agentchat.HistoryItem){(*z)[1].OriginRunID="other"}},
    {"foreign model",func(_ *agentchat.Session,z *[]agentchat.HistoryItem){(*z)[0].ModelID="other"}},
    {"changed arguments",func(_ *agentchat.Session,z *[]agentchat.HistoryItem){(*z)[0].Arguments="{}"}},
    {"changed result",func(_ *agentchat.Session,z *[]agentchat.HistoryItem){(*z)[1].Content="other"}},
    {"missing result",func(_ *agentchat.Session,z *[]agentchat.HistoryItem){*z=(*z)[:1]}},
    {"unknown delivery",func(y *agentchat.Session,_ *[]agentchat.HistoryItem){y.ToolCalls[0].FeedbackStatus="unknown"}},
    {"unprepared delivery",func(y *agentchat.Session,_ *[]agentchat.HistoryItem){y.ToolCalls[0].FeedbackStatus="";y.ToolCalls[0].FeedbackSent=false}},
    {"not final",func(y *agentchat.Session,_ *[]agentchat.HistoryItem){y.ToolCalls[0].Status="running"}},
    {"foreign conversation",func(y *agentchat.Session,_ *[]agentchat.HistoryItem){y.ID="other"}},
   }{
    t.Run(tc.name,func(t *testing.T){
     y:=x;y.ToolCalls=append([]agentchat.ToolCallRecord(nil),x.ToolCalls...)
     z:=append([]agentchat.HistoryItem(nil),h...)
     tc.mutate(&y,&z)
     before:=append([]agentchat.ToolCallRecord(nil),y.ToolCalls...)
     if indices,err:=runPatchFeedbackAckIndices(y,spec,z);err==nil||len(indices)!=0{t.Fatalf("invalid ACK accepted: %v %v",indices,err)}
     if !reflect.DeepEqual(y.ToolCalls,before){t.Fatal("failed validation mutated ledger")}
    })
   }
   x.ToolCalls[0].FeedbackStatus="acknowledged"
   if indices,err:=runPatchFeedbackAckIndices(x,spec,h);err!=nil||len(indices)!=0{t.Fatalf("idempotent ACK: %v %v",indices,err)}
  })
 }
}

func TestAgentRunPatchFeedbackAckCancelledBeforeStore(t *testing.T){
 ctx,cancel:=context.WithCancel(context.Background());cancel()
 // A zero server is intentional: cancellation must win before binding or
 // touching the Store, independent of whether a tool result is present.
 s:=&Server{}
 if err:=s.acknowledgeRunPatchFeedback(ctx,"local",agentchat.RunSpec{},nil);err!=context.Canceled{t.Fatalf("cancelled ACK returned %v",err)}
}
