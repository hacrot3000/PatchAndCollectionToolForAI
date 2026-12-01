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
  before,after:=build(tc.raw),build(compact)
  for _,api:=range []string{"responses","chat_completions"}{
   b,e:=agentchat.MeasureProviderPayload(api,before);if e!=nil{t.Fatal(e)}
   a,e:=agentchat.MeasureProviderPayload(api,after);if e!=nil{t.Fatal(e)}
   if a.WireBytes>=b.WireBytes||a.ToolsBytes!=b.ToolsBytes||a.InstructionsBytes!=b.InstructionsBytes{t.Fatal("unmatched pair",b,a)}
   t.Logf("api=%s feedback_bytes=%d->%d input_wire_template_bytes=%d->%d estimated_input=%d->%d (not billed)",api,len(tc.raw),len(compact),b.WireBytes,a.WireBytes,b.EstimatedInputTokens,a.EstimatedInputTokens)
  }
 })}
}
