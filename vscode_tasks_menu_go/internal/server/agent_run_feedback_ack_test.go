package server

import (
 "context"
 "reflect"
 "testing"
 "strings"
 "encoding/json"
 "time"
 "sync/atomic"
 "bletonfc/vscode_tasks_menu/internal/agentrun"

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


// Use the real manager and owner-bound executor, with only the provider
// transport mocked. The native result here is pre-seeded evidence, not a
// new native execution. Stop during egress must not convert PREPARED to ACK.
func TestAgentRunPatchFeedbackAckManagerRestart(t *testing.T){
 for _,cancelled:=range []bool{false,true}{
  name:="complete";if cancelled{name="cancel"}
  t.Run(name,func(t *testing.T){
   s,id,_,spec:=providerToolRunFixture(t,"run-ack-"+name)
   store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
   x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
   snapshots,err:=s.agentContextSnapshotStore("local");if err!=nil{t.Fatal(err)}
   initial,err:=snapshots.Get(spec.ContextSnapshotID,spec.OwnerWorkspaceID,id,x.ProjectID);if err!=nil{t.Fatal(err)}
   patch:=agentchat.HistoryItem{Type:"function_call",CallID:"patch-ack",Name:"taskdeck_submit_patch",Arguments:`{"name":"fixture"}`,OriginRunID:spec.RunID,ProviderID:spec.ProviderID,ModelID:spec.ModelID,ParentTurnID:spec.ParentTurnID}
   out:=agentchat.HistoryItem{Type:"function_call_output",CallID:patch.CallID,Content:`{"status":"FAIL","run_id":"native-ack-fixture","rc":1}`,OriginRunID:spec.RunID,ProviderID:spec.ProviderID,ModelID:spec.ModelID,ParentTurnID:spec.ParentTurnID}
   h:=append(append([]agentchat.HistoryItem(nil),initial.History...),patch,out)
   snapshot,err:=snapshots.CreateWithPolicy(spec.OwnerWorkspaceID,id,x.ProjectID,h,initial.SourceRefs,initial.Policy);if err!=nil{t.Fatal(err)}
   spec.ContextSnapshotID=snapshot.ID
   x.History=append([]agentchat.HistoryItem(nil),h...)
   x.Status="requesting_ai"
   x.ToolCalls=[]agentchat.ToolCallRecord{{AgentRunID:spec.RunID,CallID:patch.CallID,Name:patch.Name,Status:"error",RunID:"native-ack-fixture",ArgumentsSHA256:agentPatchPayloadSHA256(patch.Arguments),Result:out.Content,FeedbackSent:true,FeedbackStatus:"prepared"}}
   x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
   entered:=make(chan struct{},1)
   var requests atomic.Int32
   s.AgentChatCall=func(ctx context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
    requests.Add(1)
    var wire struct{Input []struct{Type,Output string;CallID string `json:"call_id"`} `json:"input"`}
    if e:=json.Unmarshal(payload,&wire);e!=nil{return agentchat.ResponsesResult{},e}
    count:=0;for _,it:=range wire.Input{if it.Type=="function_call_output"&&it.CallID==patch.CallID&&it.Output==out.Content{count++}}
    if count!=1{t.Errorf("exact receipt count %d",count)}
    select{case entered<-struct{}{}:default:}
    if cancelled{<-ctx.Done();return agentchat.ResponsesResult{},ctx.Err()}
    return agentchat.ResponsesResult{ResponseID:"ack-complete",Text:"Failure reviewed."},nil
   }
   manager,err:=s.agentRunManager("local");if err!=nil{t.Fatal(err)}
   defer manager.Close()
   if _,err=manager.Submit(spec,h);err!=nil{t.Fatal(err)}
   select{case <-entered:case <-time.After(10*time.Second):t.Fatal("provider was not reached")}
   want:=agentrun.Completed;ack:="acknowledged"
   if cancelled{
    if err=manager.Stop(context.Background(),spec.RunID);err!=nil{t.Fatal(err)}
    want=agentrun.Stopped;ack="prepared"
   }
   waitForAgentRunStatus(t,manager,spec.RunID,want)
   manager.Close()
   restarted:=&Server{Workspace:s.Workspace,Config:s.Config,ConnectionSecrets:s.ConnectionSecrets,AgentChatPack:s.AgentChatPack}
   freshStore,err:=restarted.agentChatStore();if err!=nil{t.Fatal(err)}
   fresh,err:=freshStore.Get(id,"local");if err!=nil{t.Fatal(err)}
   if len(fresh.ToolCalls)!=1||fresh.ToolCalls[0].FeedbackStatus!=ack||fresh.ToolCalls[0].Result!=out.Content{t.Fatalf("restart changed receipt or ACK: %+v",fresh.ToolCalls)}
   records,err:=restarted.agentRunRecords("local");if err!=nil{t.Fatal(err)}
   found:=false
   for _,rec:=range records{if rec.Spec.RunID==spec.RunID{
    found=true
    if rec.Status!=want||rec.Spec.ContextSnapshotID!=spec.ContextSnapshotID||!reflect.DeepEqual(rec.History,h){t.Fatalf("run journal changed: %+v",rec)}
    if cancelled&&rec.RetrySafe{t.Fatal("stopped ambiguous attempt marked retry-safe")}
   }}
   if !found||requests.Load()!=1||len(restarted.agentRunManagers)!=0{t.Fatal("restart lost run or scheduled provider work")}
   events:=0;for _,e:=range fresh.Events{if e.Kind=="feedback_acknowledged"&&strings.Contains(e.CallID,patch.CallID){events++}}
   if cancelled&&events!=0||!cancelled&&events!=1{t.Fatalf("ACK event count %d",events)}
  })
 }
}
