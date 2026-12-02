package server

import (
	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestUCEJournalAcceptsBoundPendingAndSingleSafeDenial(t *testing.T) {
	t.Setenv("TASKDECK_EDIT_MODE", "uce")
	s, id := newAgentConversationFixture(t, "stateless")
	store, err := s.agentChatStore()
	if err != nil {
		t.Fatal(err)
	}
	x, err := store.Get(id, "local")
	if err != nil {
		t.Fatal(err)
	}
	raw := "{\"e\":\"c \\\"new.go\\\"\\n+package p\"}"
	appendAgentProviderResult(&x, agentchat.ResponsesResult{ResponseID: "r", Calls: []agentchat.FunctionCall{{CallID: "uce", Name: uce.ToolName, Arguments: raw}}}, true)
	if x.Status != "waiting_tool" || len(x.ToolCalls) != 1 {
		t.Fatal("valid UCE not staged")
	}
	if _, err = store.Save(x, x.Revision); err != nil {
		t.Fatalf("UCE pending journal rejected: %v", err)
	}
	y, err := store.Get(id, "local")
	if err != nil {
		t.Fatal(err)
	}
	y.ToolCalls[0].ArgumentsSHA256 = agentchat.ProviderPayloadDigest([]byte("other"))
	if _, err = store.Save(y, y.Revision); err == nil {
		t.Fatal("changed approval digest accepted")
	}
	s, id = newAgentConversationFixture(t, "stateless")
	store, err = s.agentChatStore()
	if err != nil {
		t.Fatal(err)
	}
	x, err = store.Get(id, "local")
	if err != nil {
		t.Fatal(err)
	}
	appendAgentProviderResult(&x, agentchat.ResponsesResult{ResponseID: "r", Calls: []agentchat.FunctionCall{{CallID: "bad", Name: uce.ToolName, Arguments: "{}"}}}, true)
	if x.Status != "tool_rejected" || len(x.ToolCalls) != 1 || x.ToolCalls[0].Result == "" || x.ToolCalls[0].QueuePath != "" {
		t.Fatal("invalid UCE denial not singular and safe")
	}
	if _, err = store.Save(x, x.Revision); err != nil {
		t.Fatalf("UCE rejection journal rejected: %v", err)
	}
	rejected, _ := store.Get(id, "local")
	canonicalReceipt := rejected.ToolCalls[0].Result
	if !strings.Contains(canonicalReceipt, "\"reason_code\":\"UCE_INVALID\"") {
		t.Fatalf("canonical local UCE rejection receipt was compacted or lost: %+v", rejected.History)
	}
	compact, err := agentchat.BuildResponsesRequest(agentchat.RequestConfig{
		Model: "model", Instructions: agentchat.UCEModeInstructions(), Mode: agentchat.Stateless,
		Next: []agentchat.HistoryItem{
			{Type: "function_call", CallID: "bad", Name: uce.ToolName, Arguments: "{}"},
			{Type: "function_call_output", CallID: "bad", Content: canonicalReceipt},
		},
		EnableEditTool: true, EnableCollectionTool: true,
		MaxOutputTokens: 1024,
	})
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		Input []struct {
			Output string `json:"output"`
		} `json:"input"`
	}
	if err = json.Unmarshal(compact, &wire); err != nil || len(wire.Input) != 2 {
		t.Fatalf("invalid provider request: %v", err)
	}
	if strings.Contains(wire.Input[1].Output, "reason_code") || !strings.Contains(wire.Input[1].Output, `"r":"UCE_INVALID"`) {
		t.Fatalf("provider-bound rejection was not compactly projected: %s", wire.Input[1].Output)
	}
}


// Regression: the real Legacy feedback admission must persist the full
// denial before egress, while sending the compact provider projection.
func TestAgentUCEInvalidDenialFeedbackPersistsCanonicalAndContinues(t *testing.T) {
 t.Setenv("TASKDECK_EDIT_MODE","uce")
 for _,automatic:=range []bool{false,true}{
  name:="manual";if automatic{name="automatic"}
  t.Run(name,func(t *testing.T){
   s,id:=newAgentConversationFixture(t,"stateless")
   store,e:=s.agentChatStore();if e!=nil{t.Fatal(e)}
   x,e:=store.Get(id,"local");if e!=nil{t.Fatal(e)}
   x.History=[]agentchat.HistoryItem{{Type:"user",Content:"Continue the original task"}}
   // Same class as the live syntax rejection: malformed compact edit.
   appendAgentProviderResult(&x,agentchat.ResponsesResult{ResponseID:"r",Calls:[]agentchat.FunctionCall{{CallID:"bad",Name:uce.ToolName,Arguments:`{"e":"?"}`}}},true)
   if x.Status!="tool_rejected"||len(x.ToolCalls)!=1{t.Fatal("fixture did not reject malformed UCE")}
   raw:=x.ToolCalls[0].Result
   if !agentRepairableDenialOutput(raw){t.Fatal("fixture is not a repairable rejection",raw)}
   if automatic{x.AutoFeedback=true;x.AutoFeedbackPersistent=true}
   x,e=store.Save(x,x.Revision);if e!=nil{t.Fatal(e)}
   calls:=0
   s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
    calls++
    var wire struct{Input []struct{CallID string `json:"call_id"`;Output string `json:"output"`}}
    if json.Unmarshal(payload,&wire)!=nil{t.Fatal("invalid wire")}
    count:=0
    for _,item:=range wire.Input{
     if item.CallID=="bad"&&item.Output!=""{
      count++
      var compact map[string]any
      if json.Unmarshal([]byte(item.Output),&compact)!=nil||compact["s"]!="REJECTED"||compact["r"]!="UCE_INVALID"||compact["q"]!=false||compact["x"]!=false||compact["a"]!=true{t.Fatal("lost compact denial semantics",item.Output)}
     }
    }
    if count!=1{t.Fatal("wrong wire output count",count)}
    persisted,e:=store.Get(id,"local");if e!=nil{t.Fatal(e)}
    if persisted.ToolCalls[0].Result!=raw||persisted.ToolCalls[0].FeedbackStatus!="sending"{t.Fatal("canonical rejection overwritten before egress")}
    n:=0
    for _,item:=range persisted.History{if item.Type=="function_call_output"&&item.CallID=="bad"{n++;if item.Content!=raw{t.Fatal("canonical history compacted")}}}
    if n!=1{t.Fatal("canonical output not recorded exactly once")}
    return agentchat.ResponsesResult{ResponseID:"ack",Text:"I will correct the rejected syntax."},nil
   }
   if automatic{s.autoFeedbackOne(context.Background(),store,id)}else{
    w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/tools/bad/continue",map[string]any{"confirm_external":true,"expected_revision":x.Revision})
    if w.Code!=200{t.Fatalf("manual feedback: %d %s",w.Code,w.Body)}
   }
   saved,e:=store.Get(id,"local");if e!=nil{t.Fatal(e)}
   if calls!=1||saved.ToolCalls[0].Result!=raw||!saved.ToolCalls[0].FeedbackSent||saved.ToolCalls[0].FeedbackStatus!="acknowledged"||saved.ToolCalls[0].QueuePath!=""{t.Fatal("rejection did not continue exactly once",calls)}
   s.autoFeedbackOne(context.Background(),store,id)
   if calls!=1{t.Fatal("denial resent")}
  })
 }
}
