package agentchat

import (
 "context"
 "testing"
 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

func TestOMPUCEFinalStreamFence(t *testing.T){
 args:=`{"e":"d F1:1"}`
 call:=FunctionCall{CallID:"c",Name:uce.ToolName,Arguments:args}
 for _,tc:=range []struct{name string;calls []FunctionCall;ok bool}{
  {"missing",nil,false},
  {"mismatch",[]FunctionCall{{CallID:"c",Name:uce.ToolName,Arguments:`{"e":"d F1:2"}`}},false},
  {"duplicate",[]FunctionCall{call,call},false},
  {"exact",[]FunctionCall{call},true},
 }{
  t.Run(tc.name,func(t *testing.T){
   provider:=ProviderConfig{ID:"gpt",APIType:"responses",Stream:true,Models:[]ModelConfig{{ID:"gpt-model",ToolCalling:true}}}
   resolver:=&fakeProviderResolver{resolved:ResolvedProvider{Config:provider,ConfigVersion:"cfg-1",Credential:"key",StreamingVerified:true}}
   invoker:=scriptedStreamInvoker{events:[]StreamEvent{
    {Type:"response.output_item.added",CallID:"c",CallName:uce.ToolName},
    {Type:"response.function_call_arguments.delta",CallID:"c",Arguments:args[:8]},
    {Type:"response.output_item.done",CallID:"c",CallName:uce.ToolName,Arguments:args[8:]},
   },result:ResponsesResult{Text:"done",Calls:tc.calls}}
   adapter:=ConfiguredProviderAdapter{ProviderID:"gpt",Resolver:resolver,Builder:&fakePayloadBuilder{},Invoker:invoker}
   sink:=&fixedProviderSink{}
   spec:=runSpecFor("gpt","gpt-model","run-uce-fence")
   spec.ProviderConfigVersion="cfg-1";spec.RetryMode=RetryOff
   err:=adapter.Execute(context.Background(),spec,nil,sink)
   if (err==nil)!=tc.ok{t.Fatalf("unexpected outcome %v",err)}
   n:=0
   for _,event:=range sink.events{if event.Type==RunEventToolCall{n++}}
   if (!tc.ok&&n!=0)||(tc.ok&&n!=1){t.Fatalf("canonical calls=%d",n)}
  })
 }
}
func TestOMPUCEApprovalExactEnvelope(t *testing.T){
 for _,raw:=range []string{
  `{"e":"d F1:1","e":"d F1:2"}`,
  `{"E":"d F1:1"}`,
  `{"e":null}`,
  `{"e":"d F1:1","extra":true}`,
  `{"e":"d F1:1"}{}`,
 }{
  if _,_,err:=NormalizeUCEApprovalArguments(raw);err==nil{t.Fatalf("ambiguous envelope accepted: %s",raw)}
 }
 if _,_,err:=NormalizeUCEApprovalArguments(`{"e":"d F1:1"}`);err!=nil{t.Fatal(err)}
}
