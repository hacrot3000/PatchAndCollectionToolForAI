package server

import (
 "strings"
 "testing"
 "fmt"
 "os"
 "path/filepath"
 "reflect"
 "context"
 "encoding/json"
 "time"
 "bletonfc/vscode_tasks_menu/internal/agentrun"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

func TestAgentRunFailureBindingAndOneShotRecheck(t *testing.T){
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


func TestAgentRunRetiredFailureAfterCollectionChain(t *testing.T) {
 spec:=agentchat.RunSpec{RunID:"run-owned",ConversationID:"conv",ProviderID:"provider",ModelID:"model",ParentTurnID:"parent"}
 item:=func(typ,id,name,args,content string)agentchat.HistoryItem{
  return agentchat.HistoryItem{Type:typ,CallID:id,Name:name,Arguments:args,Content:content,OriginRunID:spec.RunID,ProviderID:spec.ProviderID,ModelID:spec.ModelID,ParentTurnID:spec.ParentTurnID}
 }
 patch:=item("function_call","failed","taskdeck_submit_patch",`{"name":"test"}`,"")
 out:=item("function_call_output","failed","","",`{"status":"FAIL","run_id":"native-123456","rc":1}`)
 call:=agentchat.ToolCallRecord{AgentRunID:spec.RunID,CallID:patch.CallID,Name:patch.Name,Status:"error",RunID:"native-123456",QueuePath:"patchs/PATCH_CLEAR_TEXT_test.zip",PackageSHA256:strings.Repeat("a",64),PackageSize:30,ArgumentsSHA256:agentPatchPayloadSHA256(patch.Arguments),Result:out.Content,FeedbackSent:true,FeedbackStatus:"acknowledged"}
 x:=agentchat.Session{ID:spec.ConversationID,ToolCalls:[]agentchat.ToolCallRecord{call}}
 read:=item("function_call","read","taskdeck_collect_workspace",`{}`,"")
 result:=item("function_call_output","read","","",`{"source":"native_patch_tool_collect","status":"PASS","native_status":"PASS","native_session_id":"native-session","run_id":"read-run","evidence_verified":true,"rc":0}`)
 h:=[]agentchat.HistoryItem{patch,out,read,result}
 msg:="BLOCKED: missing predecessor disposition for "+call.RunID
 if got,ok:=runRetiredBlockerReceipt(x,spec,h,msg);!ok||got.CallID!=call.CallID{t.Fatal("verified Collection hid exact failure")}
 if _,ok:=runRetiredBlockerReceipt(x,spec,h,"Thiếu trạng thái xử lý gói trước "+call.RunID);!ok{t.Fatal("localized lifecycle blocker rejected")}
 read2,result2:=read,result
 read2.CallID="read2";result2.CallID="read2"
 if _,ok:=runRetiredBlockerReceipt(x,spec,append(append([]agentchat.HistoryItem(nil),h...),read2,result2),msg);!ok{t.Fatal("consecutive verified Collections rejected")}
 for _,tc:=range []struct{name string;mutate func(*agentchat.Session,*[]agentchat.HistoryItem);text string}{
  {"unverified read",func(_ *agentchat.Session,z *[]agentchat.HistoryItem){(*z)[3].Content=strings.Replace((*z)[3].Content,"true","false",1)},msg},
  {"partial read",func(_ *agentchat.Session,z *[]agentchat.HistoryItem){(*z)[3].Content=strings.Replace((*z)[3].Content,`"status":"PASS"`,`"status":"PARTIAL"`,1)},msg},
  {"denied read",func(_ *agentchat.Session,z *[]agentchat.HistoryItem){(*z)[3].Content=`{"error":{"code":"COLLECTION_NOT_AUTHORIZED"}}`},msg},
  {"missing rc",func(_ *agentchat.Session,z *[]agentchat.HistoryItem){(*z)[3].Content=strings.Replace((*z)[3].Content,`,"rc":0`,"",1)},msg},
  {"foreign collection",func(_ *agentchat.Session,z *[]agentchat.HistoryItem){(*z)[2].OriginRunID="sibling"},msg},
  {"foreign parent",func(_ *agentchat.Session,z *[]agentchat.HistoryItem){(*z)[3].ParentTurnID="other"},msg},
  {"ambiguous collection",func(_ *agentchat.Session,z *[]agentchat.HistoryItem){*z=append((*z)[:3],read,result)},msg},
  {"user turn between",func(_ *agentchat.Session,z *[]agentchat.HistoryItem){*z=[]agentchat.HistoryItem{patch,out,item("user","","","","previous recovery"),read,result}},msg},
  {"later user turn",func(_ *agentchat.Session,z *[]agentchat.HistoryItem){*z=append(*z,item("user","","","","previous recovery"))},msg},
  {"unknown PATCH ACK",func(y *agentchat.Session,_ *[]agentchat.HistoryItem){y.ToolCalls[0].FeedbackStatus="unknown"},msg},
  {"unrelated blocker",func(_ *agentchat.Session,_ *[]agentchat.HistoryItem){},"BLOCKED: credentials for "+call.RunID},
  {"prefix collision",func(_ *agentchat.Session,_ *[]agentchat.HistoryItem){},msg+"9"},
 }{
  t.Run(tc.name,func(t *testing.T){
   y:=x;y.ToolCalls=append([]agentchat.ToolCallRecord(nil),x.ToolCalls...)
   z:=append([]agentchat.HistoryItem(nil),h...)
   tc.mutate(&y,&z)
   if _,ok:=runRetiredBlockerReceipt(y,spec,z,tc.text);ok{t.Fatal("unsafe recovery admitted")}
  })
 }
}


func TestAgentRunArchivedFailureAdvisoryBinding(t *testing.T){
 spec:=agentchat.RunSpec{RunID:"run-owned",ConversationID:"conv",ProviderID:"provider",ModelID:"model",ParentTurnID:"parent"}
 patch:=agentchat.HistoryItem{Type:"function_call",CallID:"failed",Name:"taskdeck_submit_patch",Arguments:`{"name":"test"}`,OriginRunID:spec.RunID,ProviderID:spec.ProviderID,ModelID:spec.ModelID,ParentTurnID:spec.ParentTurnID}
 out:=agentchat.HistoryItem{Type:"function_call_output",CallID:patch.CallID,Content:`{"status":"FAIL","run_id":"native-123456","rc":1}`,OriginRunID:spec.RunID,ProviderID:spec.ProviderID,ModelID:spec.ModelID,ParentTurnID:spec.ParentTurnID}
 call:=agentchat.ToolCallRecord{AgentRunID:spec.RunID,CallID:patch.CallID,Name:patch.Name,Status:"error",RunID:"native-123456",QueuePath:"patchs/PATCH_CLEAR_TEXT_test.zip",PackageSHA256:strings.Repeat("a",64),PackageSize:30,ArgumentsSHA256:agentPatchPayloadSHA256(patch.Arguments),Result:out.Content,FeedbackSent:true,FeedbackStatus:"acknowledged"}
 x:=agentchat.Session{ID:spec.ConversationID}
 h:=[]agentchat.HistoryItem{patch,out}
 entries:=[]agentchat.PatchArchiveEntry{{Call:call,History:append([]agentchat.HistoryItem(nil),h...)}}
 if got,ok:=runArchivedFailureMatch(x,spec,h,call.CallID,entries);!ok||got.RunID!=call.RunID{t.Fatal("bound archive not projected")}
 if len(x.ToolCalls)!=0{t.Fatal("archive imported into active ledger")}
 if _,ok:=runRetiredBlockerReceipt(x,spec,h,"BLOCKED: predecessor "+call.RunID);ok{t.Fatal("archive authorized automatic recovery")}
 for _,tc:=range []struct{name string;mutate func(*agentchat.Session,*[]agentchat.PatchArchiveEntry)}{
  {"active conflict",func(y *agentchat.Session,_ *[]agentchat.PatchArchiveEntry){y.ToolCalls=[]agentchat.ToolCallRecord{call}}},
  {"duplicate archive",func(_ *agentchat.Session,z *[]agentchat.PatchArchiveEntry){*z=append(*z,(*z)[0])}},
  {"foreign run",func(_ *agentchat.Session,z *[]agentchat.PatchArchiveEntry){(*z)[0].Call.AgentRunID="other"}},
  {"unknown ACK",func(_ *agentchat.Session,z *[]agentchat.PatchArchiveEntry){(*z)[0].Call.FeedbackStatus="unknown"}},
  {"changed archive output",func(_ *agentchat.Session,z *[]agentchat.PatchArchiveEntry){(*z)[0].History[1].Content="changed"}},
  {"changed archive call",func(_ *agentchat.Session,z *[]agentchat.PatchArchiveEntry){(*z)[0].History[0].Arguments="{}"}},
  {"foreign archive parent",func(_ *agentchat.Session,z *[]agentchat.PatchArchiveEntry){(*z)[0].History[1].ParentTurnID="other"}},
 }{
  t.Run(tc.name,func(t *testing.T){
   y:=x;z:=append([]agentchat.PatchArchiveEntry(nil),entries...)
   z[0].History=append([]agentchat.HistoryItem(nil),entries[0].History...)
   tc.mutate(&y,&z)
   if _,ok:=runArchivedFailureMatch(y,spec,h,call.CallID,z);ok{t.Fatal("unsafe archive projection")}
  })
 }
}


// Exercise the real checksummed Store, not an injected archive slice. The
// run input stays independent of the conversation's archived projection.
func TestAgentRunArchivedFailureAdvisoryStoreRestart(t *testing.T){
 for _,mode:=range []string{"legacy","uce"}{
  t.Run(mode,func(t *testing.T){
   dir:=filepath.Join(t.TempDir(),"private","agent")
   store,err:=agentchat.NewStore(dir);if err!=nil{t.Fatal(err)}
   x,err:=agentchat.NewSession("local","/workspace/test","project-uuid","provider","model",agentchat.Stateless);if err!=nil{t.Fatal(err)}
   spec:=agentchat.RunSpec{RunID:"run-owned",ConversationID:x.ID,ProviderID:"provider",ModelID:"model",ParentTurnID:"parent"}
   patch:=agentchat.HistoryItem{Type:"function_call",CallID:"failed",Name:"taskdeck_submit_patch",Arguments:`{"name":"test"}`,OriginRunID:spec.RunID,ProviderID:spec.ProviderID,ModelID:spec.ModelID,ParentTurnID:spec.ParentTurnID}
   if mode=="uce"{patch.Name="taskdeck_edit";patch.Arguments=`{"e":"@F7\nd 2"}`}
   out:=agentchat.HistoryItem{Type:"function_call_output",CallID:patch.CallID,Content:`{"status":"FAIL","run_id":"native-123456","rc":1}`,OriginRunID:spec.RunID,ProviderID:spec.ProviderID,ModelID:spec.ModelID,ParentTurnID:spec.ParentTurnID}
   digest:=runPatchPairArgumentSHA(patch)
   if digest==""{t.Fatal("invalid fixture proposal")}
   call:=agentchat.ToolCallRecord{AgentRunID:spec.RunID,CallID:patch.CallID,Name:"taskdeck_submit_patch",Status:"error",RunID:"native-123456",QueuePath:"patchs/PATCH_CLEAR_TEXT_test.zip",PackageSHA256:strings.Repeat("a",64),PackageSize:30,ArgumentsSHA256:digest,Result:out.Content,FeedbackSent:true,FeedbackStatus:"acknowledged"}
   pinned:=[]agentchat.HistoryItem{{Type:"user",Content:"Original goal"},patch,out}
   stored:=patch
   if mode=="uce"{
    normalized,_,ok,e:=normalizeAgentCall(agentchat.FunctionCall{CallID:patch.CallID,Name:patch.Name,Arguments:patch.Arguments},true)
    if e!=nil||!ok{t.Fatalf("normalize: %v",e)}
    stored.Name,stored.Arguments=normalized.Name,normalized.Arguments
   }
   x.History=[]agentchat.HistoryItem{pinned[0],stored,out}
   x.ToolCalls=[]agentchat.ToolCallRecord{call}
   for i:=0;i<25;i++{
    id:=fmt.Sprintf("later-%02d",i)
    result:=`{"status":"PASS","rc":0}`
    x.History=append(x.History,agentchat.HistoryItem{Type:"function_call",CallID:id,Name:"taskdeck_submit_patch",Arguments:`{"name":"later"}`},agentchat.HistoryItem{Type:"function_call_output",CallID:id,Content:result})
    x.ToolCalls=append(x.ToolCalls,agentchat.ToolCallRecord{CallID:id,Name:"taskdeck_submit_patch",Status:"done",Result:result,FeedbackSent:true,FeedbackStatus:"acknowledged"})
   }
   x,err=store.Save(x,0);if err!=nil{t.Fatal(err)}
   if x.PatchArchiveParts<2{t.Fatal("fixture did not create multiple archive parts")}
   for _,c:=range x.ToolCalls{if c.CallID==call.CallID{t.Fatal("fixture did not archive target")}}
   reopened,err:=agentchat.NewStore(dir);if err!=nil{t.Fatal(err)}
   fresh,err:=reopened.Get(x.ID,x.Owner);if err!=nil{t.Fatal(err)}
   got,ok:=runArchivedFailureAdvisory(reopened,fresh,spec,pinned,call.CallID)
   if !ok||!reflect.DeepEqual(got,call){t.Fatalf("archive receipt lost after restart: %+v %v",got,ok)}
   if _,ok:=runRetiredBlockerReceipt(fresh,spec,pinned,"BLOCKED: predecessor "+call.RunID);ok{t.Fatal("archive authorized automatic recheck")}
   wrong:=fresh;wrong.Owner="foreign"
   if _,ok:=runArchivedFailureAdvisory(reopened,wrong,spec,pinned,call.CallID);ok{t.Fatal("foreign archive read")}
   changed:=append([]agentchat.HistoryItem(nil),pinned...)
   changed[1].Arguments=`{"name":"different"}`
   if _,ok:=runArchivedFailureAdvisory(reopened,fresh,spec,changed,call.CallID);ok{t.Fatal("changed pinned input accepted")}
   after,err:=reopened.Get(x.ID,x.Owner);if err!=nil||!reflect.DeepEqual(after,fresh){t.Fatal("advisory mutated canonical journal")}
   // A missing later segment must invalidate the entire bounded scan,
   // even when the requested receipt remains intact in the first part.
   last:=filepath.Join(dir,fmt.Sprintf("%s.patch.%d.json",fresh.ID,fresh.PatchArchiveParts))
   if err=os.Remove(last);err!=nil{t.Fatal(err)}
   if _,ok:=runArchivedFailureAdvisory(reopened,fresh,spec,pinned,call.CallID);ok{t.Fatal("incomplete archive scan accepted")}
  })
 }
}


// Real canonical builder + owner-bound snapshot + persisted archive + native
// History files. Native artifacts are fixtures, not a newly executed PATCH.
func TestAgentRunArchivedFailureAdvisoryProviderPayload(t *testing.T){
 s,id,_,spec:=providerToolRunFixture(t,"run-archived-payload")
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 identity,err:=patchtool.ReadProjectIdentity(s.Workspace);if err!=nil{t.Fatal(err)}
 snapshots,err:=s.agentContextSnapshotStore("local");if err!=nil{t.Fatal(err)}
 initial,err:=snapshots.Get(spec.ContextSnapshotID,spec.OwnerWorkspaceID,id,x.ProjectID);if err!=nil{t.Fatal(err)}
 pkg:=[]byte("immutable fixture package")
 digest:=agentFailureSHA(pkg)
 nativeID:="1795779890654600_1055702"
 name:="PATCH_CLEAR_TEXT_payload.zip"
 source:=agentchat.HistoryItem{Type:"function_call",CallID:"failed-payload",Name:"taskdeck_submit_patch",Arguments:`{"name":"fixture"}`,OriginRunID:spec.RunID,ProviderID:spec.ProviderID,ModelID:spec.ModelID,ParentTurnID:spec.ParentTurnID}
 result:=agentchat.HistoryItem{Type:"function_call_output",CallID:source.CallID,Content:`{"status":"FAIL","run_id":"1795779890654600_1055702","rc":5,"receipt_marker":"exact-current-failure"}`,OriginRunID:spec.RunID,ProviderID:spec.ProviderID,ModelID:spec.ModelID,ParentTurnID:spec.ParentTurnID}
 call:=agentchat.ToolCallRecord{AgentRunID:spec.RunID,CallID:source.CallID,Name:source.Name,Status:"error",RunID:nativeID,QueuePath:"patchs/"+name,SelectedIndex:1,PackageSHA256:digest,PackageSize:int64(len(pkg)),ArgumentsSHA256:agentPatchPayloadSHA256(source.Arguments),Result:result.Content,FeedbackSent:true,FeedbackStatus:"acknowledged"}
 pinned:=append(append([]agentchat.HistoryItem(nil),initial.History...),source,result)
 snapshot,err:=snapshots.CreateWithPolicy(spec.OwnerWorkspaceID,id,x.ProjectID,pinned,initial.SourceRefs,initial.Policy);if err!=nil{t.Fatal(err)}
 spec.ContextSnapshotID=snapshot.ID
 archivePath:=filepath.Join(s.Workspace,"patchs","ignore","agent-failed-"+digest+".zip")
 if err=os.MkdirAll(filepath.Dir(archivePath),0700);err!=nil{t.Fatal(err)}
 if err=os.WriteFile(archivePath,pkg,0600);err!=nil{t.Fatal(err)}
 patch:=map[string]any{"patch_sha256":digest,"stage":"apply","diagnosis":map[string]any{"kind":"source_drift","message":"verified fixture anchor mismatch"},"partial_modification":map[string]any{"detected":true}}
 row:=map[string]any{"name":name,"kind":"PATCH","status":"FAIL","rc":5,"patch_result":patch}
 nativeDir:=filepath.Join(s.Workspace,"artifacts","patch_tool")
 reportPath:=filepath.Join(nativeDir,"history",nativeID+".json")
 report:=map[string]any{"format":"python-patch-tool-last-run","format_version":2,"project_identity":identity,"run_id":nativeID,"finished_at":time.Now().UTC().Format(time.RFC3339Nano),"selected":[]string{name},"execution_order":[]string{name},"results":[]any{row}}
 writeCLP10JSON(t,reportPath,report)
 writeCLP10JSON(t,filepath.Join(nativeDir,"UNRESOLVED_FAILURES.json"),map[string]any{"format":"python-patch-tool-unresolved-failures","format_version":1,"entries":[]any{map[string]any{"last_run_id":nativeID,"resolved":true,"resolution":"agent_retired_failed_queue_item","row":row}}})
 x.History=append([]agentchat.HistoryItem(nil),pinned...)
 x.ToolCalls=[]agentchat.ToolCallRecord{call}
 for i:=0;i<25;i++{
  later:=fmt.Sprintf("payload-later-%02d",i)
  receipt:=`{"status":"PASS","rc":0}`
  x.History=append(x.History,agentchat.HistoryItem{Type:"function_call",CallID:later,Name:source.Name,Arguments:`{"name":"later"}`},agentchat.HistoryItem{Type:"function_call_output",CallID:later,Content:receipt})
  x.ToolCalls=append(x.ToolCalls,agentchat.ToolCallRecord{CallID:later,Name:source.Name,Status:"done",Result:receipt,FeedbackSent:true,FeedbackStatus:"acknowledged"})
 }
 x,err=store.Save(x,x.Revision);if err!=nil{t.Fatal(err)}
 if x.PatchArchiveParts==0{t.Fatal("fixture did not archive")}
 restarted:=&Server{Workspace:s.Workspace,Config:s.Config,ConnectionSecrets:s.ConnectionSecrets,AgentChatPack:s.AgentChatPack}
 registry,err:=restarted.agentChatProviders();if err!=nil{t.Fatal(err)}
 provider,err:=registry.Get("local",spec.ProviderID);if err!=nil{t.Fatal(err)}
 model,ok:=provider.FindModel(spec.ModelID);if !ok{t.Fatal("model missing")}
 options:=serverAgentRunPromptOptions{server:restarted,owner:"local"}
 if notes:=options.HistoryAdvisory(spec,pinned);len(notes)!=1||!strings.Contains(notes[0].Content,"verified fixture anchor mismatch"){t.Fatalf("native archive advisory missing: %+v",notes)}
 builder:=agentchat.CanonicalProviderPayloadBuilder{Options:options}
 body,err:=builder.Build(spec,provider,model,pinned);if err!=nil{t.Fatal(err)}
 var wire struct{Input []struct{Type,Role,Content,Output string;CallID string `json:"call_id"`} `json:"input"`}
 if err=json.Unmarshal(body,&wire);err!=nil{t.Fatal(err)}
 notes,calls,outputs:=0,0,0
 for _,it:=range wire.Input{
  if it.Role=="assistant"&&strings.Contains(it.Content,"verified fixture anchor mismatch"){
   notes++;if !strings.Contains(it.Content,"native_history_sha_bound")||!strings.Contains(it.Content,"retired"){t.Fatalf("unbound native advisory: %s",it.Content)}
  }
  if it.Type=="function_call"&&it.CallID==source.CallID{calls++}
  if it.Type=="function_call_output"&&it.CallID==source.CallID{outputs++;if it.Output!=result.Content{t.Fatal("mandatory receipt changed")}}
 }
 if notes!=1||calls!=1||outputs!=1{t.Fatalf("notes=%d calls=%d outputs=%d",notes,calls,outputs)}
 if len(wire.Input)==0||wire.Input[len(wire.Input)-1].Output!=result.Content{t.Fatal("mandatory suffix displaced")}
 changed:=append([]agentchat.HistoryItem(nil),pinned...);changed[len(changed)-1].Content="different"
 if _,err=builder.Build(spec,provider,model,changed);err==nil{t.Fatal("changed snapshot admitted")}
 reopened,err:=restarted.agentChatStore();if err!=nil{t.Fatal(err)}
 after,err:=reopened.Get(id,"local");if err!=nil||!reflect.DeepEqual(after,x){t.Fatal("builder mutated canonical journal")}
 inputs,err:=restarted.ResolveAgentRunInputs(agentrun.WithPrincipalOwner(context.Background(),"local"),spec);if err!=nil||!reflect.DeepEqual(inputs.Snapshot.History,pinned){t.Fatal("builder mutated pinned snapshot")}
 if err=os.Remove(reportPath);err!=nil{t.Fatal(err)}
 body,err=builder.Build(spec,provider,model,pinned);if err!=nil{t.Fatal(err)}
 if strings.Contains(string(body),"verified fixture anchor mismatch")||!strings.Contains(string(body),"exact-current-failure"){t.Fatal("missing History fabricated diagnosis or suppressed mandatory receipt")}
}
