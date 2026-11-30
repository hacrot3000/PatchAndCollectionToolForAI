package server

import "testing"

func TestAgentFailureLifecycleDecision(t *testing.T){
 for _,tc:=range []struct{
  name string
  evidence agentFailureEvidence
  action agentFailureNextAction
  refusal string
 }{
  {"test_failure_retired",agentFailureEvidence{Integrity:"native_history_sha_bound",NativeStatus:"FAIL",ProposalKind:"verified_command_only",Predecessor:"retired",MutationState:"NO_PARTIAL_MODIFICATION_REPORTED"},failureInspectAndPropose,""},
  {"partial_mutation",agentFailureEvidence{Integrity:"native_history_and_handoff_sha_bound",NativeStatus:"FAIL",Predecessor:"retired",MutationState:"PARTIAL_MODIFICATION_DETECTED"},failureInspectAndPropose,""},
  {"retired_preflight",agentFailureEvidence{Integrity:"native_history_sha_bound",NativeStatus:"PREFLIGHT_FAIL",Predecessor:"retired",MutationState:"UNCHANGED"},failureProposeCorrection,""},
  {"prior_refusal",agentFailureEvidence{Integrity:"native_history_sha_bound",NativeStatus:"PREFLIGHT_FAIL",Predecessor:"retired",Diagnosis:"previous_failure_action_required",MutationState:"UNCHANGED"},failureInspectNativeRefusal,"previous_failure_action_required"},
  {"unresolved_refusal",agentFailureEvidence{Integrity:"native_history_sha_bound",NativeStatus:"PREFLIGHT_FAIL",Predecessor:"unknown",Diagnosis:"multiple_previous_failures_action_required"},failureReconcilePredecessor,"multiple_previous_failures_action_required"},
  {"resource",agentFailureEvidence{Integrity:"native_history_sha_bound",NativeStatus:"PREFLIGHT_FAIL",Predecessor:"retired",Diagnosis:"insufficient_disk_space"},failureInspectResource,""},
  {"transaction",agentFailureEvidence{Integrity:"native_history_sha_bound",NativeStatus:"FAIL",Predecessor:"unknown",PredecessorSource:"native_transaction_recovery_required"},failureNativeTransactionRecovery,""},
  {"aged_history",agentFailureEvidence{Integrity:"receipt_only",Availability:"verified_retirement_history_unavailable",Predecessor:"retired",MutationState:"UNKNOWN"},failureInspectAndPropose,""},
  {"unverified",agentFailureEvidence{Integrity:"receipt_only",NativeStatus:"PREFLIGHT_FAIL",Diagnosis:"previous_failure_action_required",Predecessor:"unknown"},failureInspectEvidence,""},
  {"wrong_status",agentFailureEvidence{Integrity:"native_history_sha_bound",NativeStatus:"FAIL",Diagnosis:"previous_failure_action_required",Predecessor:"retired"},failureInspectAndPropose,""},
 }{
  t.Run(tc.name,func(t *testing.T){
   got:=agentFailureLifecycleFor(tc.evidence)
   if got.NextAction!=tc.action||got.HistoricalPlannerRefusal!=tc.refusal||got.ReasonCode==""||got.SuccessorAdmission!="native_planning_required"{
    t.Fatalf("unexpected lifecycle advisory: %+v",got)
   }
  })
 }
}

func TestAgentFailureLifecycleIncludesVerifiedNativeHistory(t *testing.T){
 f:=newCLP10FailureFixture(t)
 e:=f.s.agentResolveFailedPatchEvidence(f.store,f.x,f.call)
 if e.Lifecycle.NextAction!=failureInspectAndPropose||e.Lifecycle.SuccessorAdmission!="native_planning_required"{
  t.Fatalf("missing recovery decision: %+v",e)
 }
}
