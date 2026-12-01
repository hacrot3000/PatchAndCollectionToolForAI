package agentchat

import (
	"encoding/json"
	"strings"
)

// CompactProviderHistory replaces verbose native COLLECT observation wrappers
// only in the request projection. Canonical session history and local artifacts
// remain unchanged; requested source, coverage and diagnostics are retained.
func CompactProviderHistory(history []HistoryItem) []HistoryItem {
	if len(history) == 0 {
		return history
	}
	out := append([]HistoryItem(nil), history...)
	calls := make(map[string]string)
	for i := range out {
		item := &out[i]
		if item.Type == "function_call" {
			calls[item.CallID] = item.Name
			continue
		}
		if item.Type != "function_call_output" || item.Content == "" {
			continue
		}
		if compact, ok := CompactNativeCollectionObservation(item.Content); ok {
			item.Content = compact
			continue
		}
		if calls[item.CallID] == "taskdeck_collect_workspace" {
			if compact, ok := CompactCollectionDiagnostic(item.Content); ok {
				item.Content = compact
			}
		} else if calls[item.CallID] == "taskdeck_edit" {
			if compact, ok := CompactUCEFeedback(item.Content); ok {
				item.Content = compact
			}
		} else if calls[item.CallID] == AIManifestToolName {
			if compact, ok := CompactAIDocumentObservation(item.Content); ok {
				item.Content = compact
			}
		}
	}
	return out
}

func CompactAIDocumentObservation(raw string) (string, bool) {
	var in map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &in) != nil || in == nil {
		return "", false
	}
	// Manifest denials use the common nested diagnostic envelope. Never
	// reduce them to a bare status or lose the repair example.
	if len(in["error"]) > 0 {return CompactCollectionDiagnostic(raw)}
	if len(in["status"]) == 0 {return "",false}
	out := map[string]json.RawMessage{}
	for source, target := range map[string]string{
		"status": "s", "name": "n", "part": "p", "parts": "q", "sync_part": "i",
		"sync_parts": "j", "content_sha256": "h", "content": "t", "message": "e",
	} {
		if value := in[source]; len(value) > 0 && string(value) != "null" {
			out[target] = value
		}
	}
	if len(in["catalog"]) > 0 {
		var catalog []struct {
			Name  string `json:"name"`
			Parts int    `json:"parts"`
		}
		if json.Unmarshal(in["catalog"], &catalog) == nil {
			compact := make([]map[string]any, 0, len(catalog))
			for _, item := range catalog {
				compact = append(compact, map[string]any{"n": item.Name, "p": item.Parts})
			}
			out["c"], _ = json.Marshal(compact)
		}
	}
	encoded, err := json.Marshal(out)
	if err != nil || len(out) == 0 {
		return "", false
	}
	return string(encoded), true
}

func CompactCollectionDiagnostic(raw string) (string, bool) {
	var in map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &in) != nil || in == nil {
		return "", false
	}
	var out = map[string]json.RawMessage{}
	copyFirst := func(to string, keys ...string) {
		for _, key := range keys {
			if value := in[key]; len(value) > 0 && string(value) != "null" {
				out[to] = value
				return
			}
		}
	}
	copyFirst("s", "status")
	copyFirst("r", "code", "reason_code")
	copyFirst("e", "message", "action")
	copyFirst("a", "retry_allowed", "retryable_by_ai")
	// Preserve the actionable example, explicit side-effect flags and retry
	// attempt. Canonical storage retains verbose fingerprint and validation.
	copyFirst("q","queued")
	copyFirst("x","executed")
	copyFirst("i","repair_attempt")
	var validation map[string]json.RawMessage
	if json.Unmarshal(in["validation"],&validation)==nil {
		if value:=validation["example"];len(value)>0{out["h"]=value}
	}
	var nested map[string]json.RawMessage
	if json.Unmarshal(in["error"], &nested) == nil {
		for _, key := range []string{"code", "message", "action", "retry_allowed"} {
			if len(nested[key]) == 0 {
				continue
			}
			target := map[string]string{"code": "r", "message": "e", "action": "e", "retry_allowed": "a"}[key]
			if len(out[target]) == 0 {
				out[target] = nested[key]
			}
		}
	}
	// A success receipt is not a diagnostic. Keep complete unknown/legacy
	// observation formats rather than dropping their evidence fields.
	if len(out["r"])==0 && len(in["error"])==0 {return "",false}
	if len(out) == 0 {return "", false}
	encoded, err := json.Marshal(out)
	if err != nil {return "", false}
	return string(encoded), true
}

func compactUCEFeedbackHistory(history []HistoryItem) []HistoryItem {
	if len(history) == 0 {
		return history
	}
	out := append([]HistoryItem(nil), history...)
	calls := make(map[string]string)
	for i := range out {
		item := &out[i]
		if item.Type == "function_call" {
			calls[item.CallID] = item.Name
			continue
		}
		if item.Type == "function_call_output" && calls[item.CallID] == "taskdeck_edit" {
			if compact, ok := CompactUCEFeedback(item.Content); ok {
				item.Content = compact
			}
		}
	}
	return out
}

func CompactUCEFeedback(raw string) (string, bool) {
	var in map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &in) != nil || in == nil {
		return "", false
	}
	// Post-state catalogs are already bound to exact observation bytes by
	// the native producer. Only that producer may rebind a new projection.
	// Retain either bound format verbatim, including a verbose fallback.
	for _, key := range []string{"uce_catalog", "c"} {
		var catalog string
		if json.Unmarshal(in[key], &catalog) == nil && strings.HasPrefix(catalog, "UCE post-state refs (historical carry only):\n") {
			return "", false
		}
	}
	out := map[string]json.RawMessage{}
	for _, key := range []string{"s", "m", "q", "x", "r", "e", "f", "d", "u", "N", "a", "i", "l", "p", "c", "v", "z", "h", "k", "o", "j", "n"} {
		if value := in[key]; len(value) > 0 && string(value) != "null" {
			out[key] = value
		}
	}
	for _, field := range [][2]string{
		{"status", "s"}, {"mutation_state", "m"}, {"patch_queued", "q"}, {"patch_executed", "x"},
		{"reason_code", "r"}, {"message", "e"}, {"failure_reason", "e"}, {"failure_evidence", "f"},
		{"diagnosis_kind", "d"}, {"project_unchanged", "u"}, {"native_status", "N"},
		{"retryable_by_ai", "a"}, {"repeated_no_change", "i"}, {"stale_candidate", "l"},
		{"uce_proposal", "p"}, {"uce_catalog", "c"}, {"uce_delta", "v"},
		{"uce_post_state_local_only", "z"}, {"uce_post_state_note", "h"},
		{"check_status", "k"}, {"check_output", "o"}, {"command_status", "j"},
	} {
		value := in[field[0]]
		if len(value) == 0 || string(value) == "null" || (field[1] == "e" && len(out["e"]) > 0) {
			continue
		}
		out[field[1]] = value
	}
	if len(out) == 0 {
		return "", false
	}
	if len(out["m"]) == 0 && len(out["s"]) > 0 {
		out["m"], _ = json.Marshal("UNKNOWN")
	}
	// Unknown execution is not false. Preserve x only from explicit evidence.
	encoded, err := json.Marshal(out)
	if err != nil {
		return "", false
	}
	return string(encoded), true
}

func CompactNativeCollectionObservation(raw string) (string, bool) {
	var in map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &in) != nil || in == nil {
		return "", false
	}
	var source string
	if json.Unmarshal(in["source"], &source) != nil || source != "native_patch_tool_collect" {
		return "", false
	}
	out := map[string]json.RawMessage{}
	copyFirst := func(to string, keys ...string) {
		for _, key := range keys {
			if value := in[key]; len(value) > 0 && string(value) != "null" {
				out[to] = value
				return
			}
		}
	}
	copyFirst("s", "status")
	copyFirst("n", "native_status")
	copyFirst("v", "evidence_verified")
	copyFirst("p", "partial_evidence_available")
	copyFirst("t", "text_excerpt")
	copyFirst("x", "text_excerpt_truncated")
	copyFirst("e", "error", "failure_reason", "artifact_error", "text_error")
	copyFirst("w", "warning", "continuation")
	copyFirst("g", "uce_coverage_status")
	copyFirst("h", "uce_next")
	copyFirst("u", "uce_catalog")
	copyFirst("d", "uce_delta")
	copyFirst("c", "ucr_compact")
	if len(out) == 0 {
		return "", false
	}
	encoded, err := json.Marshal(out)
	if err != nil {
		return "", false
	}
	return string(encoded), true
}
