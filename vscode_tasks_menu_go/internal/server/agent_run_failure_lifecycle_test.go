package server

import (
 "strings"
 "testing"
 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

func TestRunFailureBindingAndOneShotRecheck(t *testing.T){
 spec:=agentchat.RunSpec{RunID:"run-owned",ConversationID:"conv",ProviderID:"provider",ModelID:"model",ParentTurnID:"parent"}
 source:=agentchat.HistoryItem{Type:"function_call",CallID:"failed",Name:"taskdeck_submit_patch",Arguments:`{"name":"test"}`,OriginRunID:spec.RunID,ProviderID:spec.ProviderID,ModelID:spec.ModelID,ParentTurnID:spec.ParentTurnID}
 out:=agentchat.HistoryItem{Type:"function_call_output",CallID:source.CallID,Content:`{"status":"FAIL","run_id":"native-123456","rc":1}`,OriginRunID:spec.RunID,ProviderID:spec.ProviderID,ModelID:spec.ModelID,ParentTurnID:spec.ParentTurnID}
 call:=agentchat.ToolCallRecord{AgentRunID:spec.RunID,CallID:source.CallID,Name:source.Name,Status:"error",RunID:"native-123456",QueuePath:"patchs/PATCH_CLEAR_TEXT_test.zip",PackageSHA256:strings.Repeat("a",64),PackageSize:30,ArgumentsSHA256:agentPatchPayloadSHA256(source.Arguments),Result:out.Content,FeedbackSent:true,FeedbackStatus:"acknowledged"}
 x:=agentchat.Session{ID:spec.ConversationID,ToolCalls:[]agentchat.ToolCallRecord{call}}
 h:=[]agentchat.HistoryItem{source,out}
 msg:="BLOCKED: missing predecessor disposition for "+call.RunID
 if got,ok:=runBoundFailureCall(x,spec,h,call.CallID);!ok||got.RunID!=call.RunID{t.Fatal("exact failure unavailable")}
 if _,ok:=runRetiredBlockerReceipt(x,spec,h,msg);!ok{t.Fatal("exact status-only recheck candidate unavailable")}
 for _,tc:=range []struct{name string;mutate func(*agentchat.Session,*[]agentchat.HistoryItem)}{
  {"foreign ledger",func(y *agentchat.Session,_ *[]agentchat.HistoryItem){y.ToolCalls[0].AgentRunID="other"}},
  {"foreign provider",func(_ *agentchat.Session,z *[]agentchat.HistoryItem){(*z)[1].ProviderID="other"}},
  {"foreign parent",func(_ *agentchat.Session,z *[]agentchat.HistoryItem){(*z)[0].ParentTurnID="other"}},
  {"changed proposal",func(_ *agentchat.Session,z *[]agentchat.HistoryItem){(*z)[0].Arguments="{}"}},
  {"changed output",func(_ *agentchat.Session,z *[]agentchat.HistoryItem){(*z)[1].Content="other"}},
  {"duplicate pair",func(_ *agentchat.Session,z *[]agentchat.HistoryItem){*z=append(*z,(*z)[1])}},
  {"duplicate ledger",func(y *agentchat.Session,_ *[]agentchat.HistoryItem){y.ToolCalls=append(y.ToolCalls,y.ToolCalls[0])}},
  {"missing native id",func(y *agentchat.Session,z *[]agentchat.HistoryItem){y.ToolCalls[0].Result=`{"status":"FAIL"}`;(*z)[1].Content=y.ToolCalls[0].Result}},
  {"unknown delivery",func(y *agentchat.Session,_ *[]agentchat.HistoryItem){y.ToolCalls[0].FeedbackStatus="unknown"}},
  {"fresh user turn",func(_ *agentchat.Session,z *[]agentchat.HistoryItem){*z=append(*z,agentchat.HistoryItem{Type:"user",Content:"recover"})}},
 }{
  t.Run(tc.name,func(t *testing.T){y:=x;y.ToolCalls=append([]agentchat.ToolCallRecord(nil),x.ToolCalls...);z:=append([]agentchat.HistoryItem(nil),h...);tc.mutate(&y,&z)
   if _,ok:=runRetiredBlockerReceipt(y,spec,z,msg);ok{t.Fatal("unsafe recheck admitted")}
  })
 }
 for _,text:=range []string{"BLOCKED: missing credentials","BLOCKED: predecessor disposition for "+call.RunID+"9"}{
  if _,ok:=runRetiredBlockerReceipt(x,spec,h,text);ok{t.Fatal("unrelated blocker selected")}
 }
 // No new native receipt or plan acceptance is manufactured by this
 // selector; live retirement must still be checked in the execution root.
}
