package agentchat

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type fixedPromptOptions struct{ config RequestConfig }

func (o fixedPromptOptions) Options(RunSpec, ProviderConfig, ModelConfig) (RequestConfig, error) {
	return o.config, nil
}

func TestCanonicalPayloadBuilderMapsHistoryAndDropsOpaqueSessionState(t *testing.T) {
	builder := CanonicalProviderPayloadBuilder{Options: fixedPromptOptions{config: RequestConfig{
		Instructions: "Task policy", Mode: Conversation, PreviousResponseID: "composer-response-secret",
		ConversationID: "composer-thread-secret", MaxOutputTokens: 100,
		Next: []HistoryItem{{Type: "user", Content: "continue"}},
	}}}
	provider := ProviderConfig{ID: "gpt", APIType: "chat_completions", Models: []ModelConfig{{ID: "gpt-model"}}}
	spec := runSpecFor("gpt", "gpt-model", "run-102")
	history := []HistoryItem{{Type: "assistant", Content: "visible result", ProviderID: "composer", OriginRunID: "run-101"}}
	body, err := builder.Build(spec, provider, provider.Models[0], history)
	if err != nil {
		t.Fatal(err)
	}
	// The run builder must return canonical input, not the wire body.
	var canonical map[string]any
	if err := json.Unmarshal(body, &canonical); err != nil {
		t.Fatal(err)
	}
	if canonical["instructions"] != "Task policy" || canonical["input"] == nil || canonical["messages"] != nil {
		t.Fatalf("run payload was prematurely converted: %s", body)
	}
	body, err = BuildChatCompletionsRequest(body)
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["model"] != "gpt-model" {
		t.Fatalf("wrong pinned model: %#v", payload["model"])
	}
	messages, ok := payload["messages"].([]any)
	if !ok || len(messages) != 3 {
		t.Fatalf("canonical history and next turn not mapped: %#v", payload["messages"])
	}
	encoded, _ := json.Marshal(payload)
	for _, forbidden := range []string{"composer-response-secret", "composer-thread-secret", "origin_run_id", "provider_id"} {
		if strings.Contains(string(encoded), forbidden) {
			t.Fatalf("opaque/provider metadata leaked to GPT payload: %s", encoded)
		}
	}
	if !strings.Contains(string(encoded), "visible result") || !strings.Contains(string(encoded), "continue") {
		t.Fatalf("visible history did not cross provider boundary: %s", encoded)
	}
}

func TestCanonicalPayloadBuilderReplaysToolContinuationForBothProviderAPIs(t *testing.T) {
	history := []HistoryItem{
		{Type: "assistant", Content: "prior context"},
		{Type: "user", Content: "make the requested change", ParentTurnID: "turn-1"},
		{Type: "function_call", CallID: "call-native-1", Name: "taskdeck_submit_patch", Arguments: `{"name":"change","patch_python":"print(1)"}`},
		{Type: "function_call_output", CallID: "call-native-1", Content: "Native Patch PASS: changed one file"},
	}
	for _, apiType := range []string{"responses", "chat_completions"} {
		t.Run(apiType, func(t *testing.T) {
			builder := CanonicalProviderPayloadBuilder{Options: fixedPromptOptions{config: RequestConfig{Instructions: "Task policy"}}}
			provider := ProviderConfig{ID: "gpt", APIType: apiType, Models: []ModelConfig{{ID: "gpt-model", ToolCalling: true}}}
			spec := runSpecFor("gpt", "gpt-model", "run-continuation")
			spec.ParentTurnID = "turn-1"
			body, err := builder.Build(spec, provider, provider.Models[0], history)
			if err != nil {
				t.Fatal(err)
			}
			// Exactly the same conversion the production HTTP transport performs.
			if apiType == "chat_completions" {
				body, err = BuildChatCompletionsRequest(body)
				if err != nil {
					t.Fatal(err)
				}
			}
			var payload struct {
				Input    []map[string]any `json:"input"`
				Messages []map[string]any `json:"messages"`
			}
			if err := json.Unmarshal(body, &payload); err != nil {
				t.Fatal(err)
			}
			if apiType == "responses" {
				if len(payload.Input) != 4 || payload.Input[1]["role"] != "user" || payload.Input[2]["call_id"] != "call-native-1" || payload.Input[3]["call_id"] != "call-native-1" || payload.Input[3]["output"] != "Native Patch PASS: changed one file" {
					t.Fatalf("Responses continuation omitted/reordered canonical tool history: %s", body)
				}
				return
			}
			if len(payload.Messages) != 5 || payload.Messages[2]["role"] != "user" || payload.Messages[3]["role"] != "assistant" || payload.Messages[4]["role"] != "tool" || payload.Messages[4]["tool_call_id"] != "call-native-1" || payload.Messages[4]["content"] != "Native Patch PASS: changed one file" {
				t.Fatalf("Chat Completions continuation omitted/reordered canonical tool history: %s", body)
			}
		})
	}
}

func TestCanonicalPayloadBuilderFullInputDespiteEstimatedModelBudget(t *testing.T) {
	goal:=HistoryItem{Type:"user",Content:strings.Repeat("source evidence ",1000)}
	for _,api:=range []string{"responses","chat_completions"}{
		t.Run(api,func(t *testing.T){
			builder := CanonicalProviderPayloadBuilder{Options: fixedPromptOptions{config: RequestConfig{
				Instructions: "Long system context", Next: []HistoryItem{goal},
			}}}
			provider := ProviderConfig{ID: "gpt", APIType: api, Models: []ModelConfig{{ID: "gpt-model", MaxInputTokens: 8}}}
			spec := runSpecFor("gpt", "gpt-model", "run-budget")
			body,err:=builder.Build(spec, provider, provider.Models[0], nil)
			if err!=nil{t.Fatal("estimated model limit rejected full input",err)}
			m,err:=MeasureProviderPayload(api,body)
			var wire struct{Input []map[string]string}
			if err!=nil||m.WireBytes<=8||json.Unmarshal(body,&wire)!=nil||len(wire.Input)!=1||wire.Input[0]["content"]!=goal.Content{t.Fatal("input changed or fixture invalid",err)}
			// Actual local technical bounds remain mandatory, even with a
			// very large configured context. No silently truncated receipt.
			var big []HistoryItem
			for i:=0;i<9;i++{big=append(big,HistoryItem{Type:"assistant",Content:strings.Repeat("x",500<<10)})}
			provider.Models[0].MaxInputTokens=4000000
			if _,err=builder.Build(spec,provider,provider.Models[0],big);err==nil||!strings.Contains(err.Error(),"4 MiB"){t.Fatal("technical wire limit bypassed",err)}
		})
	}
}

func TestCanonicalPayloadBuilderRefusesUnsupportedToolHistory(t *testing.T) {
	builder := CanonicalProviderPayloadBuilder{Options: fixedPromptOptions{config: RequestConfig{
		Instructions: "Task policy", Next: []HistoryItem{{Type: "user", Content: "continue"}},
	}}}
	provider := ProviderConfig{ID: "plain", APIType: "responses", Models: []ModelConfig{{ID: "plain-model", ToolCalling: false}}}
	spec := runSpecFor("plain", "plain-model", "run-1")
	history := []HistoryItem{{Type: "function_call", CallID: "call-1", Name: "inspect", Arguments: `{}`}}
	if _, err := builder.Build(spec, provider, provider.Models[0], history); !errors.Is(err, ErrProviderCapabilityMismatch) {
		t.Fatalf("unsupported tool history was not rejected: %v", err)
	}
}


type lifecycleAdvisoryPromptOptions struct {
 fixedPromptOptions
 notes []HistoryItem
}
func(o lifecycleAdvisoryPromptOptions) HistoryAdvisory(RunSpec,[]HistoryItem)[]HistoryItem{return o.notes}

func TestCanonicalPayloadBuilderKeepsRunAdvisoryOutsideMandatorySuffix(t *testing.T){
 history:=[]HistoryItem{
  {Type:"user",Content:"Repair the test",ParentTurnID:"turn-1"},
  {Type:"function_call",Name:"taskdeck_submit_patch",CallID:"failed",Arguments:`{"name":"test","patch_python":""}`},
  {Type:"function_call_output",CallID:"failed",Content:`{"status":"FAIL","run_id":"native-run-1"}`},
 }
 fixed:=fixedPromptOptions{config:RequestConfig{Instructions:"Task policy"}}
 note:=HistoryItem{Type:"assistant",Content:"Historical failure: predecessor retired; native planning still required."}
 baseBuilder:=CanonicalProviderPayloadBuilder{Options:fixed}
 for _,api:=range []string{"responses","chat_completions"}{
  t.Run(api,func(t *testing.T){
   provider:=ProviderConfig{ID:"gpt",APIType:api}
   model:=ModelConfig{ID:"gpt-model",ToolCalling:true}
   spec:=runSpecFor("gpt","gpt-model","run-advisory")
   spec.ParentTurnID="turn-1"
   original,_:=json.Marshal(history)
   base,err:=baseBuilder.Build(spec,provider,model,history);if err!=nil{t.Fatal(err)}
   builder:=CanonicalProviderPayloadBuilder{Options:lifecycleAdvisoryPromptOptions{fixedPromptOptions:fixed,notes:[]HistoryItem{note}}}
   enriched,err:=builder.Build(spec,provider,model,history);if err!=nil{t.Fatal(err)}
   var a,b struct{Input []json.RawMessage `json:"input"`}
   if json.Unmarshal(base,&a)!=nil||json.Unmarshal(enriched,&b)!=nil||len(b.Input)!=len(a.Input)+1{t.Fatal("advisory missing")}
   if !strings.Contains(string(b.Input[0]),note.Content){t.Fatal("advisory placed inside mandatory suffix")}
   for i,item:=range a.Input{if string(item)!=string(b.Input[i+1]){t.Fatal("canonical suffix changed")}}
   now,_:=json.Marshal(history);if string(now)!=string(original){t.Fatal("immutable snapshot modified")}
   m,err:=MeasureProviderPayload(api,base);if err!=nil{t.Fatal(err)}
   model.MaxInputTokens=m.WireBytes
   small,err:=builder.Build(spec,provider,model,history);if err!=nil||string(small)!=string(enriched){t.Fatal("estimated budget discarded historical advisory",err)}
   model.MaxInputTokens=0
   invalid:=CanonicalProviderPayloadBuilder{Options:lifecycleAdvisoryPromptOptions{fixedPromptOptions:fixed,notes:[]HistoryItem{{Type:"function_call_output",CallID:"forged",Content:"PASS"}}}}
   rejected,err:=invalid.Build(spec,provider,model,history);if err!=nil||string(rejected)!=string(base){t.Fatal("advisory forged a tool result",err)}
  })
 }
}


func TestUnifiedTrustedSuffixRetainedDespiteEstimatedBudget(t *testing.T){
 for _,api:=range []string{"responses","chat_completions"}{
  p:=ProviderConfig{ID:"gpt",APIType:api}
  m:=ModelConfig{ID:"gpt-model"}
  spec:=runSpecFor("gpt","gpt-model","suffix-budget");spec.ParentTurnID=""
  history:=[]HistoryItem{{Type:"user",Content:"goal"}}
  cfg:=RequestConfig{Model:m.ID,Instructions:"stable",CurrentInstructions:" current advisory",Mode:Stateless,Next:history}
  inline,e:=BuildResponsesRequest(cfg);if e!=nil{t.Fatal(e)}
  budget,e:=MeasureProviderPayload(api,inline);if e!=nil{t.Fatal(e)}
  m.MaxInputTokens=budget.WireBytes
  cfg.Next=nil;cfg.TrustedCurrentSuffix=true
  b:=CanonicalProviderPayloadBuilder{Options:fixedPromptOptions{config:cfg}}
  got,e:=b.Build(spec,p,m,history)
  if e!=nil{t.Fatal("estimated model limit rejected suffix",api,e)}
  suffix,e:=TrustedCurrentSuffix(got)
  if e!=nil||suffix!=" current advisory"{t.Fatal("estimated budget changed trusted suffix layout or lost advice",api,e)}
  if _,e=MeasureProviderPayload(api,got);e!=nil{t.Fatal("invalid target payload",api,e)}
 }
}
