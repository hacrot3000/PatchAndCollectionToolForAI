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


func TestPriorityManifestInterruptedCheckpoint(t *testing.T){
 x:=agentchat.Session{Status:"failed",ProviderRun:&agentchat.ProviderRun{ID:"run",Phase:"acknowledged"},History:[]agentchat.HistoryItem{{Type:"function_call",Name:agentchat.AIManifestToolName,CallID:"m",Arguments:"{\"name\":\"UCC\"}"}}}
 x.AppendEvent("manifest_response_checkpoint","requesting_ai","m","run")
 if !agentCloseInterruptedCollection(&x)||len(x.History)!=2||!strings.Contains(x.History[1].Content,"AI_MANIFEST_LOCAL_INTERRUPTED"){t.Fatal("missing interrupted manifest denial")}
 if agentCloseInterruptedCollection(&x){t.Fatal("manifest closed twice")}
}

func TestPriorityManifestHelpCannotResetRepairWindow(t *testing.T){
 history:=[]agentchat.HistoryItem{{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"c"},{Type:"function_call_output",CallID:"c",Content:agentCollectionRepairFeedback("INVALID_COLLECTION_REQUEST","UCC_UNKNOWN",1)},{Type:"function_call",Name:agentchat.AIManifestToolName,CallID:"m"},{Type:"function_call_output",CallID:"m",Content:"{\"status\":\"help\",\"name\":\"UCC\",\"content\":\"read file\"}"}}
 if agentConsecutiveNativeRepairOutputs(history)!=1||agentConsecutiveDenialOutputs(history)!=1{t.Fatal("help erased repair budget")}
}


func TestPriorityManifestSemanticDenial(t *testing.T){
 raw,_,_,repair,err:=agentManifestObservation(t.TempDir(), "{\"name\":\"UCC\",\"part\":2}")
 if err!=nil||!repair||!strings.Contains(raw,"AI_MANIFEST_INVALID"){t.Fatal("out-of-range grammar request accepted",raw,err)}
 for _,status:=range []string{"not_found","exhausted",""}{if agentManifestDeliveryStatus(status){t.Fatal("denial marked delivered")}}
 if !agentManifestSuccessfulHelp("{\"status\":\"delivered_part\",\"content\":\"exact\"}"){t.Fatal("document help resets repair window")}
}


func TestPriorityManifestExactWireObservation(t *testing.T){
 raw:="{\"status\":\"help\",\"name\":\"UCC\",\"content\":\"read HANDOFF.md\"}"
 x:=agentchat.Session{ProviderRun:&agentchat.ProviderRun{ID:"run",Kind:"ai_manifest",Phase:"sending",CallID:"m"},History:[]agentchat.HistoryItem{{Type:"function_call",Name:agentchat.AIManifestToolName,CallID:"m",Arguments:"{\"name\":\"UCC\"}"},{Type:"function_call_output",CallID:"m",Content:raw}}}
 compact,ok:=agentchat.CompactAIDocumentObservation(raw);if !ok{t.Fatal("no compact output")}
 wire:=func(outputs ...string)[]byte{
  input:=[]map[string]string{}
  for _,output:=range outputs{input=append(input,map[string]string{"type":"function_call_output","call_id":"m","output":output})}
  data,e:=json.Marshal(map[string]any{"input":input});if e!=nil{t.Fatal(e)};return data
 }
 for _,output:=range []string{raw,compact}{
  if doc,name,ok:=agentManifestWireObservation(x,"run",wire(output));!ok||name!="UCC"||doc.Content!="read HANDOFF.md"{t.Fatal("valid wire not bound")}
 }
 for _,bad:=range [][]byte{wire(),wire(raw,raw),wire("{\"s\":\"help\"}"),wire("altered")}{
  if _,_,ok:=agentManifestWireObservation(x,"run",bad);ok{t.Fatal("missing/duplicate/altered wire accepted")}
 }
 if _,_,ok:=agentManifestWireObservation(x,"other",wire(raw));ok{t.Fatal("foreign run accepted")}
 x.ProviderRun.Phase="unknown"
 if _,_,ok:=agentManifestWireObservation(x,"run",wire(raw));ok{t.Fatal("unknown phase accepted")}
}


func TestPriorityManifestRunWireProvenance(t *testing.T){
 spec:=agentchat.RunSpec{RunID:"r",ProviderID:"p",ModelID:"m",ParentTurnID:"t"}
 raw:="{\"status\":\"help\",\"name\":\"UCC\",\"content\":\"read HANDOFF.md\"}"
 history:=[]agentchat.HistoryItem{{Type:"function_call",Name:agentchat.AIManifestToolName,CallID:"c",Arguments:"{\"name\":\"UCC\"}",OriginRunID:"r",ProviderID:"p",ModelID:"m",ParentTurnID:"t"},{Type:"function_call_output",CallID:"c",Content:raw,OriginRunID:"r",ProviderID:"p",ModelID:"m",ParentTurnID:"t"}}
 compact,_:=agentchat.CompactAIDocumentObservation(raw)
 wire,_:=json.Marshal(map[string]any{"input":[]any{map[string]string{"type":"function_call_output","call_id":"c","output":compact}}})
 if _,_,ok:=agentRunManifestWireObservation(spec,history,wire);!ok{t.Fatal("exact run delivery not recognized")}
 for i:=range history{
  changed:=append([]agentchat.HistoryItem(nil),history...)
  changed[i].OriginRunID="foreign"
  if _,_,ok:=agentRunManifestWireObservation(spec,changed,wire);ok{t.Fatal("foreign provenance accepted")}
 }
}


// Current compact protocol must still retain the exact canonical receipt
// while projecting a deterministic shorter wire result, including at a
// restart with an acknowledged or UNKNOWN provider boundary.
func TestPriorityManifestCompactContextPreservesCanonicalReceipt(t *testing.T){
 t.Setenv("TASKDECK_EDIT_MODE","uce")
 raw:="{\"source\":\"native_patch_tool_collect\",\"status\":\"PASS\",\"native_status\":\"PASS\",\"evidence_verified\":true,\"text_excerpt\":\"verified-source\",\"run_id\":\"native-read\",\"result_zip\":\"private.zip\"}"
 x:=agentchat.Session{Mode:agentchat.PreviousResponse,PreviousResponseID:"old",History:[]agentchat.HistoryItem{{Type:"user",Content:"Original goal"},{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"c",Arguments:"{\"c\":\"read a.go\"}"},{Type:"function_call_output",CallID:"c",Content:raw}}}
 for _,name:=range []string{"taskdeck_edit",agentchat.AIManifestToolName,"taskdeck_ask_user"}{
  probe:=agentchat.Session{Mode:agentchat.PreviousResponse,PreviousResponseID:"old",History:[]agentchat.HistoryItem{{Type:"user",Content:"goal"},{Type:"function_call",Name:name,CallID:"m"}}}
  if agentContextRequestMode(probe,"responses",true)!=agentchat.Stateless{t.Fatal("tool exchange reused stale stateful lineage",name)}
 }
 projected,ok:=agentchat.CompactNativeCollectionObservation(raw);if !ok{t.Fatal("missing compact projection")}
 for _,api:=range []string{"responses","chat_completions"}{
  wire,err:=agentBuildContextRequest(x,agentchat.ModelConfig{MaxInputTokens:65536},agentchat.ProviderConfig{APIType:api},agentchat.RequestConfig{Model:"m",Mode:agentchat.Stateless,Instructions:"Current UCC policy",EnableCollectionTool:true,EnableCompactCollectionTool:true,Next:[]agentchat.HistoryItem{{Type:"user",Content:"Continue original goal"}}})
  if err!=nil{t.Fatal(err)}
  var body struct{Input []struct{Type string;CallID string `json:"call_id"`;Output string}}
  if json.Unmarshal(wire,&body)!=nil{t.Fatal("invalid wire")}
  n:=0
  for _,it:=range body.Input{if it.Type=="function_call_output"&&it.CallID=="c"{n++;if it.Output!=projected{t.Fatal("wrong compact projection")}}}
  if n!=1||x.History[2].Content!=raw{t.Fatal("canonical receipt changed or projected twice")}
  if api=="chat_completions"{
   converted,e:=agentchat.BuildChatCompletionsRequest(wire);if e!=nil{t.Fatal(e)}
   var target struct{Messages []struct{Role string;CallID string `json:"tool_call_id"`;Content string}}
   if json.Unmarshal(converted,&target)!=nil{t.Fatal("invalid converted wire")}
   n=0;for _,it:=range target.Messages{if it.Role=="tool"&&it.CallID=="c"{n++;if it.Content!=projected{t.Fatal("conversion changed receipt")}}}
   if n!=1{t.Fatal("converted receipt missing or duplicate")}
  }
 }
}

func TestPriorityManifestWireBindsRequestedDocumentAndPart(t *testing.T){
 doc:=patchtool.AIPackDocResponse{Status:"delivered_part",Name:"DATABASE_SELECT_ACTIVE_BUILDER.md",Part:2,Parts:3,SyncPart:2,SyncParts:3,Content:"exact page"}
 doc.ContentSHA256=agentchat.ProviderPayloadDigest([]byte(doc.Content))
 for _,tc:=range []struct{args string;doc patchtool.AIPackDocResponse;ok bool}{
  {`{"name":"DATABASE_SELECT_ACTIVE_BUILDER.md","part":2}`,doc,true},
  {`{"name":"DATABASE_SELECT_ACTIVE_BUILDER.md"}`,doc,false},
  {`{"name":"OTHER.md","part":2}`,doc,false},
  {`{"name":"full_sync","part":2}`,doc,true},
  {`{"name":"full_sync","part":3}`,doc,false},
  {`{"name":"catalog"}`,doc,false},
  {`{"name":"UCC"}`,patchtool.AIPackDocResponse{Status:"help",Name:"UCE",Content:"different grammar"},false},
 }{
  raw,e:=json.Marshal(tc.doc);if e!=nil{t.Fatal(e)}
  x:=agentchat.Session{ProviderRun:&agentchat.ProviderRun{ID:"run",Kind:"ai_manifest",Phase:"sending",CallID:"m"},History:[]agentchat.HistoryItem{{Type:"function_call",Name:agentchat.AIManifestToolName,CallID:"m",Arguments:tc.args},{Type:"function_call_output",CallID:"m",Content:string(raw)}}}
  compact,_:=agentchat.CompactAIDocumentObservation(string(raw))
  for _,output:=range []string{string(raw),compact}{
   wire,e:=json.Marshal(map[string]any{"input":[]any{map[string]string{"type":"function_call_output","call_id":"m","output":output}}});if e!=nil{t.Fatal(e)}
   if _,_,ok:=agentManifestWireObservation(x,"run",wire);ok!=tc.ok{t.Fatalf("request %s: got %t want %t",tc.args,ok,tc.ok)}
  }
 }
}
