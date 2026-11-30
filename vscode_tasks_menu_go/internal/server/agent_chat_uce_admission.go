package server

import (
	"encoding/json"
	"errors"
	"fmt"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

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
