package agentchat

import (
 "context"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentdb"
)

func TestDatabasePermissionFinalStreamFence(t *testing.T){
 for _,name:=range []string{agentdb.PermissionTool,agentdb.ExecuteTool}{
  args:=`{"profile_id":"fixture"}`
  call:=FunctionCall{CallID:"db",Name:name,Arguments:args}
  for _,tc:=range []struct{name string;calls []FunctionCall;ok bool}{
   {"missing",nil,false},
   {"mismatch",[]FunctionCall{{CallID:"db",Name:name,Arguments:`{"profile_id":"changed"}`}},false},
   {"renamed",[]FunctionCall{{CallID:"db",Name:"other",Arguments:args}},false},
   {"duplicate",[]FunctionCall{call,call},false},
   {"exact",[]FunctionCall{call},true},
  }{
   t.Run(name+"/"+tc.name,func(t *testing.T){
    provider:=ProviderConfig{ID:"gpt",APIType:"responses",Stream:true,Models:[]ModelConfig{{ID:"gpt-model",ToolCalling:true}}}
    resolver:=&fakeProviderResolver{resolved:ResolvedProvider{Config:provider,ConfigVersion:"cfg-1",Credential:"key",StreamingVerified:true}}
    invoker:=scriptedStreamInvoker{events:[]StreamEvent{
     {Type:"response.output_item.added",CallID:"db",CallName:name},
     {Type:"response.function_call_arguments.delta",CallID:"db",Arguments:args[:8]},
     {Type:"response.output_item.done",CallID:"db",CallName:name,Arguments:args[8:]},
    },result:ResponsesResult{Text:"done",Calls:tc.calls}}
    adapter:=ConfiguredProviderAdapter{ProviderID:"gpt",Resolver:resolver,Builder:&fakePayloadBuilder{},Invoker:invoker}
    sink:=&fixedProviderSink{}
    spec:=runSpecFor("gpt","gpt-model","run-db-fence");spec.ProviderConfigVersion="cfg-1";spec.RetryMode=RetryOff
    err:=adapter.Execute(context.Background(),spec,nil,sink)
    if (err==nil)!=tc.ok{t.Fatalf("unexpected outcome %v",err)}
    n:=0;for _,event:=range sink.events{if event.Type==RunEventToolCall{n++}}
    if (!tc.ok&&n!=0)||(tc.ok&&n!=1){t.Fatalf("canonical calls=%d",n)}
   })
  }
 }
}
