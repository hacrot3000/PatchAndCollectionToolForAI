package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

type agentUCEExecution struct {
	Call     agentchat.FunctionCall
	Args     agentPatchArguments
	Proposal *uce.Proposal
}

// normalizeAgentCall converts a verified UCE function call into the canonical
// patch-call shape used by the existing approval/queue/lifecycle machinery.
// The provider history keeps its original name; only the normalized proposal
// record carries the UCE marker. Returned arguments are a canonical JSON
// envelope, never the raw source contents of the workspace.
func normalizeAgentCall(call agentchat.FunctionCall, allowed bool) (agentchat.FunctionCall, agentPatchArguments, bool, error) {
	if call.Name != uce.ToolName {
		return call, agentPatchArguments{}, false, nil
	}
	if !allowed {
		return call, agentPatchArguments{}, true, errors.New("UCE tool was not advertised for this request")
	}
	args, err := parseAgentUCEToolArguments(call.Arguments)
	if err != nil {
		return call, agentPatchArguments{}, true, err
	}
	canonical, err := json.Marshal(args)
	if err != nil {
		return call, agentPatchArguments{}, true, err
	}
	call.Name = "taskdeck_submit_patch"
	call.Arguments = string(canonical)
	return call, args, true, nil
}

// agentParseUCEExecution keeps both representations: the raw provider call is
// used for canonical history and its digest, while a normalized canonical
// proposal is used only for execution and approval binding.
func agentParseUCEExecution(call agentchat.FunctionCall, allowed bool) (*agentUCEExecution, error) {
	normalized, args, isUCE, err := normalizeAgentCall(call, allowed)
	if err != nil {
		return nil, err
	}
	if !isUCE {
		return nil, errors.New("not a UCE tool call")
	}
	proposal, err := agentUCEProposal(args)
	if err != nil {
		return nil, err
	}
	return &agentUCEExecution{Call: normalized, Args: args, Proposal: proposal}, nil
}

func agentUCENativeResult(result string) string {
	var envelope struct {
		Result json.RawMessage `json:"result"`
	}
	if json.Unmarshal([]byte(result), &envelope) == nil && len(envelope.Result) > 0 {
		return string(envelope.Result)
	}
	return result
}

// agentUCEOutcomeFromNative derives compact feedback ONLY from a verified
// native result. A FAIL without mutation evidence is UNKNOWN, never NONE.
func agentUCEOutcomeFromNative(nativeResult string) (status, mutation, failedOp, runID string, files int) {
	var result struct {
		Status           string `json:"status"`
		MutationState    string `json:"mutation_state"`
		ProjectUnchanged *bool  `json:"project_unchanged"`
		FailureEvidence  string `json:"failure_evidence"`
		TestVerification string `json:"test_verification"`
		Commands         []struct {
			Status string `json:"status"`
			Name   string `json:"name"`
		} `json:"commands"`
		StdoutTail string `json:"stdout_tail"`
		RunID      string `json:"run_id"`
	}
	if json.Unmarshal([]byte(agentUCENativeResult(nativeResult)), &result) != nil {
		return "UNKNOWN", "UNKNOWN", "", "", 0
	}
	status = strings.ToUpper(strings.TrimSpace(result.Status))
	mutation = strings.ToUpper(strings.TrimSpace(result.MutationState))
	if mutation == "" {
		if result.ProjectUnchanged != nil && *result.ProjectUnchanged {
			mutation = "UNCHANGED"
		} else {
			mutation = "UNKNOWN"
		}
	}
	if mutation == "UNCHANGED" && result.ProjectUnchanged != nil && !*result.ProjectUnchanged {
		mutation = "UNKNOWN"
	}
	for _, command := range result.Commands {
		if strings.EqualFold(command.Status, "FAIL") || strings.EqualFold(command.Status, "ERROR") {
			failedOp = command.Name
			break
		}
	}
	if failedOp == "" && strings.TrimSpace(result.TestVerification) != "" && status == "FAIL" {
		failedOp = "test_verification"
	}
	if failedOp == "" && strings.TrimSpace(result.FailureEvidence) != "" && status == "FAIL" {
		failedOp = "native_evidence"
	}
	_ = result.StdoutTail
	runID = result.RunID
	files = 0
	return status, mutation, failedOp, runID, files
}

// agentUCEProposal parses normalized UCE arguments and requires the compact
// program to be structurally valid before any native package is produced.
func agentUCEProposal(args agentPatchArguments) (*uce.Proposal, error) {
	if !args.UCE {
		return nil, errors.New("arguments are not UCE-bound")
	}
	p, err := uce.Parse(args.E)
	if err != nil {
		return nil, fmt.Errorf("invalid UCE program: %w", err)
	}
	if err = uce.Validate(p); err != nil {
		return nil, fmt.Errorf("invalid UCE operations: %w", err)
	}
	return p, nil
}
