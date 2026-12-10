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

func TestOMPUCEPredecessorExactNativeEvidenceLifecycleCache(t *testing.T) {
	proposal, err := uce.Parse("r F1:1\n+new")
	if err != nil { t.Fatal(err) }
	p, err := uce.StoreBoundProposal(proposal, uce.DigestString("pkg"), "", "call", uce.DigestString("raw"), uce.DigestString("normalized"))
	if err != nil { t.Fatal(err) }
	call := agentchat.ToolCallRecord{CallID:"call", PackageSHA256:p.PackageDigest, ArgumentsSHA256:p.NormalizedArgumentsSHA, RunID:"run",Status:"done",Result:"{\"status\":\"PASS\",\"run_id\":\"run\",\"mutation_state\":\"COMPLETE\"}"}
	got, err := agentBoundUCELifecycleOutcome(p,call)
	if err != nil || got.Status!="PASS" || got.NativeRunID!="run" || !got.EvidenceVerified || p.Terminal { t.Fatal("valid bound projection failed",err) }
	for name,change := range map[string]func(*agentchat.ToolCallRecord){
		"call":func(c *agentchat.ToolCallRecord){c.CallID="foreign"},
		"package":func(c *agentchat.ToolCallRecord){c.PackageSHA256=uce.DigestString("foreign")},
		"arguments":func(c *agentchat.ToolCallRecord){c.ArgumentsSHA256=uce.DigestString("foreign")},
		"run":func(c *agentchat.ToolCallRecord){c.RunID="foreign"},
		"status":func(c *agentchat.ToolCallRecord){c.Status="error"},
		"text":func(c *agentchat.ToolCallRecord){c.TextFallback=true},
	} {
		t.Run(name,func(t *testing.T){ bad:=call;change(&bad);if _,err:=agentBoundUCELifecycleOutcome(p,bad);err==nil{t.Fatal("mismatched native binding accepted")} })
	}
	bad:=call
	bad.Result="{\"status\":\"PASS\",\"run_id\":\"run\",\"mutation_state\":\"UNCHANGED\"}"
	if _,err:=agentBoundUCELifecycleOutcome(got,bad);err==nil{t.Fatal("contradictory terminal mutation accepted")}
}


func TestUCEPredecessorEvidenceRefusalCodes(t *testing.T){
 for _,tc:=range []struct{e agentFailureEvidence;want string}{
  {agentFailureEvidence{PredecessorSource:"native_transaction_recovery_required"},"native_transaction_recovery_required"},
  {agentFailureEvidence{Integrity:"receipt_only"},"native_history_or_package_unverified"},
  {agentFailureEvidence{Integrity:"native_history_sha_bound",Availability:"handoff_integrity_or_limit_refused"},"native_handoff_unverified"},
  {agentFailureEvidence{Integrity:"native_history_sha_bound",Predecessor:"retained"},"native_retirement_unconfirmed"},
  {agentFailureEvidence{Integrity:"native_history_sha_bound",Predecessor:"retired",MutationState:"UNKNOWN"},"mutation_not_proven_unchanged_collect_fresh_source"},
  {agentFailureEvidence{Integrity:"native_history_sha_bound",Predecessor:"retired",MutationState:"UNCHANGED",NativeStatus:"INCOMPLETE"},"native_failure_status_not_revision_eligible"},
 }{if got:=ucePredecessorEvidenceRefusal(tc.e);got!=tc.want{t.Fatalf("got %s want %s",got,tc.want)}}
}
