package server

import (
	"encoding/json"
	"reflect"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/agentchat/ucc"
)

// agentReadBatchCorrection is an advisory only. Never enqueue, execute, change
// call IDs, or automatically retry a rejected batch. Only suggest consolidation
// of modest, pure workspace read programs without request-level options. Compile
// both forms and compare their exact actions so aliases, block boundaries, etc.
// cannot change the requested targets. Never echo command/DB/permission arguments.
func agentReadBatchCorrection(calls []agentchat.FunctionCall) string {
	if len(calls) < 2 || len(calls) > 8 {
		return ""
	}
	type compiled struct {
		Actions []json.RawMessage `json:"actions"`
		Limits  json.RawMessage   `json:"limits"`
	}
	compile := func(program string) (compiled, bool) {
		var out compiled
		raw, err := ucc.CompileRequest(program)
		if err != nil || json.Unmarshal(raw, &out) != nil || len(out.Limits) != 0 || len(out.Actions) == 0 {
			return compiled{}, false
		}
		return out, true
	}
	var programs []string
	var actions []json.RawMessage
	seen := map[string]bool{}
	size := 0
	for _, call := range calls {
		if call.Name != "taskdeck_collect_workspace" || call.CallID == "" || seen[call.CallID] ||
			len(call.Arguments) > 1600 || ucc.ValidateUniqueJSON(call.Arguments) != nil {
			return ""
		}
		seen[call.CallID] = true
		var env map[string]json.RawMessage
		var program string
		if json.Unmarshal([]byte(call.Arguments), &env) != nil || len(env) != 1 ||
			json.Unmarshal(env["c"], &program) != nil || strings.TrimSpace(program) == "" {
			return ""
		}
		// Avoid carrying arbitrary inline JSON, search query strings or other
		// potentially sensitive operands into denial receipts. The correction
		// is limited to ordinary file/range and directory reads.
		result, ok := compile(program)
		if !ok {
			return ""
		}
		for _, action := range result.Actions {
			var meta struct{ Type string }
			if json.Unmarshal(action, &meta) != nil {
				return ""
			}
			switch meta.Type {
			case "file", "range", "head", "tail", "ls", "tree", "overview", "directory", "pack", "zip", "find":
			default:
				return ""
			}
		}
		// Inline native extension objects are intentionally not included,
		// even when their declared action type happens to be a read.
		for _, line := range strings.Split(program, "\n") {
			fields := strings.Fields(line)
			if len(fields) != 0 && strings.EqualFold(fields[0], "ext") {
				return ""
			}
		}
		size += len(program) + 1
		actions = append(actions, result.Actions...)
		if size > 1600 || len(actions) > 8 {
			return ""
		}
		programs = append(programs, program)
	}
	combined := strings.Join(programs, "\n")
	result, ok := compile(combined)
	if !ok || !reflect.DeepEqual(actions, result.Actions) {
		return ""
	}
	example, err := json.Marshal(map[string]string{"c": combined})
	if err != nil {
		return ""
	}
	message := "TaskDeck rejected every function call in this batch. No tool was executed. Submit exactly ONE new taskdeck_collect_workspace call with these parser-checked combined arguments from your original read requests: " + string(example) + ". Wait for its native result before the next call. Normal validation, scope and approval still apply."
	receipt := agentRejectedPatchFeedback("MULTIPLE_TOOL_CALLS", message, true)
	if len(receipt) > agentPatchFeedbackLimit-500 {
		return ""
	}
	return receipt
}
