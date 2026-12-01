package server

import (
	"encoding/json"
)

// UCE provider feedback is a projection of the locally retained native
// receipt. Keep lifecycle state, repair evidence and OMP catalogs; discard
// repeated transport IDs, project metadata, hashes and descriptive labels.
func agentCompactUCEProviderFeedback(raw string) string {
	var in map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &in) != nil || in == nil {
		return raw
	}
	fields := [][2]string{
		{"status", "s"}, {"mutation_state", "m"}, {"patch_queued", "q"}, {"patch_executed", "x"},
		{"reason_code", "r"}, {"message", "e"}, {"failure_reason", "e"}, {"failure_evidence", "f"},
		{"diagnosis_kind", "d"}, {"project_unchanged", "u"}, {"native_status", "N"},
		{"retryable_by_ai", "a"}, {"repeated_no_change", "i"}, {"stale_candidate", "l"},
		{"uce_proposal", "p"}, {"uce_catalog", "c"}, {"uce_delta", "v"},
		{"uce_post_state_local_only", "z"}, {"uce_post_state_note", "h"},
		{"check_status", "k"}, {"check_output", "o"}, {"command_status", "j"},
	}
	out := make(map[string]json.RawMessage)
	for _, field := range fields {
		source, target := field[0], field[1]
		value := in[source]
		if len(value) == 0 || string(value) == "null" {
			continue
		}
		if target == "e" && len(out[target]) > 0 {
			continue
		}
		out[target] = value
	}
	if len(out) == 0 {
		return raw
	}
	status, mutation, failedOp, _, files := agentUCEOutcomeFromNative(raw)
	if len(out["s"]) == 0 && status != "" {
		out["s"], _ = json.Marshal(status)
	}
	if len(out["m"]) == 0 && mutation != "" {
		out["m"], _ = json.Marshal(mutation)
	}
	if failedOp != "" {
		out["f"], _ = json.Marshal(failedOp)
	}
	if files > 0 {
		out["n"], _ = json.Marshal(files)
	}
	var check struct {
		TestVerification string `json:"test_verification"`
		StdoutTail       string `json:"stdout_tail"`
		Commands         []struct {
			Name       string `json:"name"`
			Status     string `json:"status"`
			OutputTail string `json:"output_tail"`
		} `json:"commands"`
	}
	if json.Unmarshal([]byte(agentUCENativeResult(raw)), &check) == nil {
		if check.TestVerification != "" {
			out["k"], _ = json.Marshal(scrubAIContext(check.TestVerification, 200))
		}
		for _, command := range check.Commands {
			if command.Name == "uce-check" || command.Name == "check" {
				if len(out["j"]) == 0 {
					out["j"], _ = json.Marshal(command.Status)
				}
				if command.OutputTail != "" {
					out["o"], _ = json.Marshal(scrubAIContext(command.OutputTail, 512))
				}
				break
			}
		}
		if len(out["o"]) == 0 && check.StdoutTail != "" {
			out["o"], _ = json.Marshal(scrubAIContext(check.StdoutTail, 512))
		}
	}
	encoded, err := json.Marshal(out)
	if err != nil || len(encoded) > agentPatchFeedbackLimit {
		return raw
	}
	return string(encoded)
}
