package server

import (
 "strings"
 "testing"
 "bletonfc/vscode_tasks_menu/internal/agentchat"
)
func TestAgentFailedQueueRetirementEligibility(t *testing.T){
 call:=agentchat.ToolCallRecord{Name:"taskdeck_submit_patch",Status:"error",RunID:"native-1",QueuePath:"patchs/PATCH_CLEAR_TEXT_test.zip",PackageSHA256:strings.Repeat("a",64),Result:`{"status":"FAIL"}`}
 if !agentFailedPatchRetirementEligible(call){t.Fatal("verified terminal failure rejected")}
 for _,status:=range []string{"done","unknown","running","pending","rejected"}{
  x:=call;x.Status=status
  if agentFailedPatchRetirementEligible(x){t.Fatalf("unsafe %s eligible",status)}
 }
 x:=call;x.Result=`{"status":"PASS"}`
 if agentFailedPatchRetirementEligible(x){t.Fatal("PASS evidence eligible")}
 x=call;x.AgentRunID="other-engine"
 if agentFailedPatchRetirementEligible(x){t.Fatal("foreign engine eligible")}
 x=call;x.PackageSHA256=""
 if agentFailedPatchRetirementEligible(x){t.Fatal("missing digest eligible")}
}


// The legacy feedback path compacts UCE receipts before retiring the failed
// queue package. Exercise the actual producer, including already saved output.
func TestAgentFailedQueueRetirementCompactFeedback(t *testing.T){
 call:=agentchat.ToolCallRecord{Name:"taskdeck_submit_patch",Status:"error",RunID:"native-1",QueuePath:"patchs/PATCH_CLEAR_TEXT_uce-edit_test.zip",PackageSHA256:strings.Repeat("a",64)}
 for _,status:=range []string{"FAIL","PREFLIGHT_FAIL","INCOMPLETE"}{
  call.Result=agentCompactUCEProviderFeedback(`{"status":"`+status+`","run_id":"native-1","mutation_state":"UNKNOWN","patch_queued":true,"failure_reason":"source drift"}`)
  if !agentFailedPatchRetirementEligible(call)||agentFailedQueueReceiptStatus(call.Result)!=status{
   t.Fatalf("terminal compact receipt stranded: %s",call.Result)
  }
 }
 for _,raw:=range []string{
  `{"s":"PASS"}`,`{"s":"UNKNOWN"}`,`{"s":"REJECTED"}`,
  `{"s":"PARTIAL"}`,`{"s":"FAIL","status":"PASS"}`,
  `{"s":"PREFLIGHT_FAIL","N":"PASS"}`,`{"status":"FAIL","s":"UNKNOWN"}`,
  `{"N":"FAIL"}`,`{"s":true}`,`{"s":"FAIL"`,
 }{
  call.Result=raw
  if agentFailedPatchRetirementEligible(call){t.Fatalf("unsafe compact receipt eligible: %s",raw)}
 }
 call.Result=`{"s":"FAIL"}`
 call.Status="running"
 if agentFailedPatchRetirementEligible(call){t.Fatal("active compact receipt eligible")}
 call.Status="error";call.AgentRunID="foreign-run"
 if agentFailedPatchRetirementEligible(call){t.Fatal("foreign-run compact receipt eligible")}
}
