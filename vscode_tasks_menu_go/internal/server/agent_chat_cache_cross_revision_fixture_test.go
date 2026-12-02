package server

import (
 "encoding/json"
 "fmt"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

// This fixture intentionally uses the common pre-OMP Legacy request API.
// The offline comparison runner copies THIS exact file into detached
// worktrees. It does not use a provider, credentials, native tools or a
// real session. Compare same-revision consecutive final wire projections,
// not epoch IDs or provider-specific token/cache estimates.
func TestAgentCacheCrossRevisionWireFixture(t *testing.T){
 t.Setenv("TASKDECK_EDIT_MODE","legacy")
 for _,api:=range []string{"responses","chat_completions"}{
  t.Run(api,func(t *testing.T){
   p:=agentchat.ProviderConfig{APIType:api}
   m:=agentchat.ModelConfig{MaxInputTokens:65536}
   x:=agentchat.Session{Owner:"local",ProjectID:"fixture-project",History:[]agentchat.HistoryItem{{Type:"user",Content:"Original synthetic objective"}}}
   var previous struct{ instructions,tools string; input []json.RawMessage }
   emit:=func(phase string, next []agentchat.HistoryItem, advisory string){
    t.Helper()
    stable,current:=agentChatInstructionsWithAutomationParts(x,true,"fixture")
    c:=agentchat.RequestConfig{Model:"fixture-model",Mode:agentchat.Stateless,Instructions:stable,CurrentInstructions:current+advisory,
     EnablePatchTool:true,EnableCollectionTool:true,EnableAskUserTool:true,ReasoningEffort:"high",MaxOutputTokens:4096,Next:next}
    body,_,projection,err:=agentBuildContextEpoch(x,m,p,c,nil,true)
    if err!=nil{t.Fatalf("fixture %s: %v",phase,err)}
    wire:=body
    if api=="chat_completions"{wire,err=agentchat.BuildChatCompletionsRequest(body);if err!=nil{t.Fatal(err)}}
    var v struct{Instructions json.RawMessage;Tools json.RawMessage;Input []json.RawMessage;Messages []json.RawMessage}
    if json.Unmarshal(wire,&v)!=nil{t.Fatal("invalid wire")}
    if api=="chat_completions"{
     if len(v.Messages)==0{t.Fatal("missing system message")}
     v.Instructions=v.Messages[0];v.Input=v.Messages[1:]
    }
    if len(v.Instructions)==0||len(v.Input)==0||!strings.Contains(string(wire),"Original synthetic objective"){t.Fatal("missing mandatory fixture context")}
    for _,item:=range next{
     // Synthetic receipts are plain text, so both serializers must keep
     // each exact payload once. No assertion of live authorization.
     if item.Content!=""&&strings.Count(string(wire),item.Content)!=1{t.Fatal("lost or duplicate fixture receipt",phase)}
    }
    sameInstructions:=previous.instructions==string(v.Instructions)
    sameTools:=previous.tools==string(v.Tools)
    common,commonBytes:=0,0
    if sameInstructions&&sameTools{
     commonBytes=len(v.Instructions)+len(v.Tools)
     for common<len(previous.input)&&common<len(v.Input)&&string(previous.input[common])==string(v.Input[common]){
      commonBytes+=len(v.Input[common]);common++
     }
    }
    oldBytes:=len(previous.instructions)+len(previous.tools)
    for _,it:=range previous.input{oldBytes+=len(it)}
    currentBytes:=len(v.Instructions)+len(v.Tools)
    for _,it:=range v.Input{currentBytes+=len(it)}
    row:=map[string]any{"api":api,"phase":phase,"projection":projection,"wire_bytes":len(wire),
     "instruction_bytes":len(v.Instructions),"tool_bytes":len(v.Tools),"input_items":len(v.Input),
     "previous_segment_bytes":oldBytes,"current_segment_bytes":currentBytes,"common_segment_bytes":commonBytes,"common_input_items":common,
     "same_instructions":sameInstructions,"same_tools":sameTools}
    encoded,err:=json.Marshal(row);if err!=nil{t.Fatal(err)}
    t.Logf("CACHE_WIRE_FIXTURE %s",encoded)
    if (phase=="ordinary_append"||phase=="manifest_feedback")&&(!sameInstructions||!sameTools||common!=len(previous.input)){
     t.Fatal("unchanged ordinary/manifest prefix rewritten",phase)
    }
    previous.instructions,previous.tools,previous.input=string(v.Instructions),string(v.Tools),v.Input
    x.History=append(x.History,next...)
   }
   emit("ordinary",[]agentchat.HistoryItem{{Type:"user",Content:"Synthetic next step A"}},"")
   emit("ordinary_append",[]agentchat.HistoryItem{{Type:"user",Content:"Synthetic next step B"}},"")
   x.History=append(x.History,agentchat.HistoryItem{Type:"function_call",Name:"taskdeck_ai_manifest",CallID:"fixture-manifest",Arguments:`{"name":"HANDOFF.md"}`})
   emit("manifest_feedback",[]agentchat.HistoryItem{{Type:"function_call_output",CallID:"fixture-manifest",Content:"Synthetic manifest receipt C"}},"")
   emit("recovery_guidance",[]agentchat.HistoryItem{{Type:"user",Content:"Synthetic recovery step D"}}," Current trusted fixture recovery: inspect only the exact missing evidence.")
   emit("recovery_cleared",[]agentchat.HistoryItem{{Type:"user",Content:"Synthetic recovery follow-up E"}},"")
   // Construct the same pre-Save boundary at each revision. The old
   // implementation may compact here; report it instead of treating
   // historical behavior as a failed experiment.
   for len(x.History)<254{
    x.History=append(x.History,agentchat.HistoryItem{Type:"assistant",Content:fmt.Sprintf("Synthetic retained narration %03d",len(x.History))})
   }
   x.ArchivedHistoryItems=100;x.HistoryArchiveParts=1;x.ArchivedPatchCalls=1
   x.History=append(x.History,agentchat.HistoryItem{Type:"function_call",Name:"taskdeck_submit_patch",CallID:"fixture-patch",Arguments:`{"name":"fixture","patch_python":"print(1)"}`})
   emit("archive_boundary",[]agentchat.HistoryItem{{Type:"function_call_output",CallID:"fixture-patch",Content:"Synthetic exact patch receipt F"}},"")
  })
 }
}
