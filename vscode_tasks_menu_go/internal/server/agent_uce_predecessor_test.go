package server

import (
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)
func TestOMPUCEPredecessorExactNativeEvidence(t *testing.T){
 p:=&uce.StoredProposal{InvocationID:"c",PackageDigest:uce.DigestString("pkg"),NormalizedArgumentsSHA:uce.DigestString("args")}
 c:=agentchat.ToolCallRecord{CallID:"c",Name:"taskdeck_submit_patch",Status:"error",RunID:"r",QueuePath:"patchs/a.zip",PackageSize:1,PackageSHA256:p.PackageDigest,ArgumentsSHA256:p.NormalizedArgumentsSHA,FeedbackSent:true,FeedbackStatus:"acknowledged",Result:"receipt"}
 e:=agentFailureEvidence{CallID:c.CallID,RunID:c.RunID,PackageSHA256:c.PackageSHA256,ReceiptSHA256:agentchat.ProviderPayloadDigest([]byte(c.Result)),Integrity:"native_history_sha_bound",NativeStatus:"PREFLIGHT_FAIL",MutationState:"UNCHANGED",Predecessor:"retired",PredecessorSource:"durable_native_retirement_and_archive"}
 if !ucePredecessorCallMatches(c,p)||!ucePredecessorEvidenceMatches(e,c,p){t.Fatal("exact evidence refused")}
 for _,mut:=range []func(*agentFailureEvidence){
  func(v *agentFailureEvidence){v.NativeStatus="PARTIAL"},
  func(v *agentFailureEvidence){v.MutationState="UNKNOWN"},
  func(v *agentFailureEvidence){v.Predecessor="retained"},
  func(v *agentFailureEvidence){v.Integrity="receipt_only"},
  func(v *agentFailureEvidence){v.PredecessorSource="native_transaction_recovery_required"},
  func(v *agentFailureEvidence){v.ReceiptSHA256=uce.DigestString("different")},
 }{x:=e;mut(&x);if ucePredecessorEvidenceMatches(x,c,p){t.Fatal("uncertain evidence accepted",x)}}
 c.FeedbackStatus="prepared"
 if ucePredecessorCallMatches(c,p){t.Fatal("unacknowledged predecessor accepted")}
}
