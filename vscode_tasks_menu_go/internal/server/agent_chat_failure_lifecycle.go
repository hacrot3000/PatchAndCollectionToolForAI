package server

// Lifecycle is a bounded machine-readable advisory derived from the exact
// conversation failure observation. It is NOT a native planning result for
// an unsent successor. All proposals still pass native admission/approval.
type agentFailureNextAction string
const (
 failureInspectAndPropose agentFailureNextAction = "inspect_source_then_propose"
 failureProposeCorrection agentFailureNextAction = "propose_corrected_patch"
 failureReconcilePredecessor agentFailureNextAction = "reconcile_predecessor_then_propose"
 failureNativeTransactionRecovery agentFailureNextAction = "native_transaction_recovery"
 failureInspectNativeRefusal agentFailureNextAction = "inspect_native_planner_refusal"
 failureInspectEvidence agentFailureNextAction = "inspect_exact_failure_evidence"
 failureInspectResource agentFailureNextAction = "resolve_native_resource_prerequisite"
)

type agentFailureLifecycle struct {
 NextAction agentFailureNextAction `json:"next_action"`
 ReasonCode string `json:"reason_code"`
 HistoricalPlannerRefusal string `json:"historical_planner_refusal,omitempty"`
 SuccessorAdmission string `json:"successor_admission"`
}

func agentFailurePlannerRefusal(code string)bool{
 switch code{
 case "previous_failure_action_required","previous_failure_action_invalid","previous_failure_action_mismatch",
  "previous_failure_blocked","previous_failure_missing","multiple_previous_failures_action_required",
  "transaction_incompatible","dependency_ambiguous","dependency_missing","dependency_cycle",
  "package_input_changed","package_invalid","batch_plan_invalid":
  return true
 }
 return false
}

func agentFailureLifecycleFor(e agentFailureEvidence)agentFailureLifecycle{
 out:=agentFailureLifecycle{NextAction:failureInspectEvidence,ReasonCode:"failure_evidence_unverified",SuccessorAdmission:"native_planning_required"}
 // Do not classify a model claim, malformed report or receipt-only fallback
 // as an authoritative native planner decision. The historical refusal says
 // nothing about whether the next proposal will be accepted.
 verifiedHistory:=e.Integrity=="native_history_sha_bound"||e.Integrity=="native_history_and_handoff_sha_bound"
 if verifiedHistory&&e.NativeStatus=="PREFLIGHT_FAIL"&&agentFailurePlannerRefusal(e.Diagnosis){
  out.HistoricalPlannerRefusal=e.Diagnosis
 }
 if e.PredecessorSource=="native_transaction_recovery_required"{
  out.NextAction=failureNativeTransactionRecovery;out.ReasonCode="transaction_predecessor_preserved";return out
 }
 if !verifiedHistory&&e.Availability!="verified_retirement_history_unavailable"{
  return out
 }
 if e.Predecessor!="retired"{
  out.NextAction=failureReconcilePredecessor;out.ReasonCode="current_predecessor_not_confirmed_retired"
  return out
 }
 if out.HistoricalPlannerRefusal!=""{
  out.NextAction=failureInspectNativeRefusal;out.ReasonCode="prior_native_planner_refused"
  return out
 }
 if verifiedHistory&&e.NativeStatus=="PREFLIGHT_FAIL"&&e.Diagnosis=="insufficient_disk_space"{
  out.NextAction=failureInspectResource;out.ReasonCode="native_disk_preflight_failed";return out
 }
 // Even command-only tests can mutate files outside their source-hash scope.
 // A clean queue retirement does not certify the current source.
 if e.MutationState!="UNCHANGED"{
  out.NextAction=failureInspectAndPropose
  out.ReasonCode="retired_failure_requires_current_source_inspection"
  return out
 }
 out.NextAction=failureProposeCorrection
 out.ReasonCode="retired_preflight_failure"
 return out
}
