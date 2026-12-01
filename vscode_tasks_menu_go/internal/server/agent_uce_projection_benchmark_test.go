package server

import (
 "encoding/json"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

// Paired synthetic fixture, same model, instructions and history; only
// the tool feedback changes. Reports actual serialized bytes, not actual
// provider tokens. Existing provider usage records measure real requests.
func TestOMPUCEPairedProjectionMeasurement(t *testing.T){
 fixtures:=[]struct{name,raw string}{
  {"pass",`{"status":"PASS","mutation_state":"COMPLETE","run_id":"native-run-1234","uce_proposal":"Pabc","uce_delta":"native targets=2 counted=2 unknown=0 rows +2 -1 (counted targets only; tests separate)","uce_post_state_local_only":true,"project":{"key":"example","id":"example-id"}}`},
  {"failure",`{"status":"FAIL","mutation_state":"UNKNOWN","run_id":"native-run-1234","patch_queued":true,"patch_executed":true,"failure_reason":"post-patch test failed","diagnosis_kind":"test_failure","project_unchanged":false,"uce_proposal":"Pabc"}`},
  {"denial",`{"status":"REJECTED","reason_code":"UCE_INVALID","message":"code=UCE_SYNTAX slip=body_frame","patch_queued":false,"patch_executed":false,"retryable_by_ai":true}`},
 }
 for _,tc:=range fixtures{t.Run(tc.name,func(t *testing.T){
  compact:=agentCompactUCEProviderFeedback(tc.raw)
  if !json.Valid([]byte(compact))||len(compact)>=len(tc.raw){t.Fatalf("feedback bytes old=%d compact=%d",len(tc.raw),len(compact))}
  args:=`{"e":"r F1:2\\n+new"}`
  build:=func(result string)[]byte{
   t.Helper()
   payload,e:=agentchat.BuildResponsesRequest(agentchat.RequestConfig{Model:"fixture-model",Mode:agentchat.Stateless,Instructions:"Use verified native tool evidence.",MaxOutputTokens:1024,EnableEditTool:true,Next:[]agentchat.HistoryItem{
    {Type:"user",Content:"Update the selected row."},
    {Type:"function_call",CallID:"c",Name:"taskdeck_edit",Arguments:args},
    {Type:"function_call_output",CallID:"c",Content:result},
   }})
   if e!=nil{t.Fatal(e)}
   return payload
  }
  // The current builder compacts historical UCE feedback automatically.
  // Construct a counterfactual unprojected template from the same real
  // request, replacing ONLY the exactly matched synthetic output. Do not
  // disable runtime protection or change tool definitions for the benchmark.
  projected,after:=build(tc.raw),build(compact)
  var request map[string]json.RawMessage
  if err:=json.Unmarshal(projected,&request);err!=nil{t.Fatal(err)}
  var input []map[string]json.RawMessage
  if err:=json.Unmarshal(request["input"],&input);err!=nil{t.Fatal(err)}
  found:=0
  var observed string
  for _,item:=range input{
   if string(item["type"])!=`"function_call_output"`||string(item["call_id"])!=`"c"`{continue}
   found++
   if err:=json.Unmarshal(item["output"],&observed);err!=nil{t.Fatal(err)}
   item["output"],_=json.Marshal(tc.raw)
  }
  if found!=1{t.Fatalf("expected one exact paired result, got %d",found)}
  // Actual history projection must preserve every mapped field supplied
  // by this fixture, including false queue/execution flags and diagnostic.
  var expected,actual map[string]json.RawMessage
  if err:=json.Unmarshal([]byte(compact),&expected);err!=nil{t.Fatal(err)}
  if err:=json.Unmarshal([]byte(observed),&actual);err!=nil{t.Fatal(err)}
  for _,key:=range []string{"s","m","q","x","r","e","f","d","u","N","a","p","c","v","z","h","k","o","j"}{
   // Native projection can enrich an absent mutation state; require exact
   // parity for all fields explicitly present in the original fixture.
   if key=="m"&&tc.name=="denial"{continue}
   if want:=expected[key];len(want)>0&&string(actual[key])!=string(want){t.Fatalf("history projection lost %s",key)}
  }
  request["input"],_=json.Marshal(input)
  before,e:=json.Marshal(request);if e!=nil{t.Fatal(e)}
  for _,api:=range []string{"responses","chat_completions"}{
   b,e:=agentchat.MeasureProviderPayload(api,before);if e!=nil{t.Fatal(e)}
   a,e:=agentchat.MeasureProviderPayload(api,after);if e!=nil{t.Fatal(e)}
   live,e:=agentchat.MeasureProviderPayload(api,projected);if e!=nil{t.Fatal(e)}
   if a.WireBytes>=b.WireBytes||live.WireBytes>=b.WireBytes||a.ToolsBytes!=b.ToolsBytes||a.InstructionsBytes!=b.InstructionsBytes||live.ToolsBytes!=b.ToolsBytes||live.InstructionsBytes!=b.InstructionsBytes{t.Fatal("unmatched pair",b,a,live)}
   t.Logf("api=%s feedback_bytes=%d->%d input_wire_template_bytes=%d->%d estimated_input=%d->%d history_projected_wire=%d (not billed)",api,len(tc.raw),len(compact),b.WireBytes,a.WireBytes,b.EstimatedInputTokens,a.EstimatedInputTokens,live.WireBytes)
  }
 })}
}
