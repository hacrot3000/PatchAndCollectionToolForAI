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
	if len(in["error"]) > 0 {
		return CompactCollectionDiagnostic(raw)
	}
	if len(in["status"]) == 0 {
		return "", false
	}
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
	// Status-bearing historical receipts can still carry the only copy of
	// requested evidence. This projector is for repair diagnostics, not results.
	for _, key := range []string{"results", "text", "files", "content", "report", "matches", "rows"} {
		if value := in[key]; len(value) > 0 && string(value) != "null" && string(value) != "[]" && string(value) != `""` {
			return "", false
		}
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
	copyFirst("q", "queued")
	copyFirst("x", "executed")
	copyFirst("i", "repair_attempt")
	var validation map[string]json.RawMessage
	if json.Unmarshal(in["validation"], &validation) == nil {
		if value := validation["example"]; len(value) > 0 {
			out["h"] = value
		}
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
	if len(out["r"]) == 0 && len(in["error"]) == 0 {
		return "", false
	}
	if len(out) == 0 {
		return "", false
	}
	encoded, err := json.Marshal(out)
	if err != nil {
		return "", false
	}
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
	// Historical native wrappers can carry their only requested evidence
	// in structured fields rather than text_excerpt. Do not silently drop
	// these bytes when upgrading a conversation to compact mode.
	for _, key := range []string{"results", "text", "files", "content", "report", "matches", "rows"} {
		if value := in[key]; len(value) > 0 && string(value) != "null" && string(value) != "[]" && string(value) != `""` {
			return "", false
		}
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
	if text, ok := out["t"]; ok {
		var excerpt string
		if json.Unmarshal(text, &excerpt) == nil {
			if compact, changed := CompactNativeCollectionCompanion(excerpt); changed {
				out["t"], _ = json.Marshal(compact)
			}
		}
	}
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

// CompactNativeCollectionCompanion removes clear-text ZIP wrapper metadata
// while retaining each emitted evidence body. The original companion remains
// unchanged in local Patch Tool History.
func CompactNativeCollectionCompanion(raw string) (string, bool) {
	const marker = "[PTV CLEAR-TEXT ENTRY "
	if !strings.Contains(raw, marker) {
		return raw, false
	}
	lines := strings.Split(raw, "\n")
	var result strings.Builder
	entries := 0
	for i := 0; i < len(lines); i++ {
		if !strings.HasPrefix(lines[i], marker) {
			continue
		}
		var path string
		for i++; i < len(lines) && !strings.HasPrefix(lines[i], marker); i++ {
			line := strings.TrimSpace(lines[i])
			if strings.HasPrefix(line, "Path") {
				if colon := strings.IndexByte(line, ':'); colon >= 0 {
					path = strings.TrimSpace(line[colon+1:])
				}
			}
			if !strings.HasPrefix(line, "[BEGIN ") || !strings.HasSuffix(line, " CONTENT]") {
				continue
			}
			kind := strings.TrimSuffix(strings.TrimPrefix(line, "[BEGIN "), " CONTENT]")
			end := "[END " + kind + " CONTENT]"
			bodyStart := i + 1
			j := bodyStart
			for ; j < len(lines) && lines[j] != end && !strings.HasPrefix(lines[j], marker); j++ {
			}
			complete := j < len(lines) && lines[j] == end
			if path != "" && !nativeCollectionMetadataPath(path) {
				result.WriteByte('\n')
				result.WriteString(path)
				result.WriteByte('\n')
				result.WriteString(strings.Join(lines[bodyStart:j], "\n"))
				result.WriteByte('\n')
			}
			entries++
			if complete {
				i = j
			} else {
				i = j - 1
			}
			break
		}
	}
	if entries == 0 {
		return raw, false
	}
	return strings.TrimSpace(result.String()), true
}

func nativeCollectionMetadataPath(path string) bool {
	path = strings.TrimPrefix(strings.ReplaceAll(path, "\\", "/"), "./")
	upper := strings.ToUpper(path)
	return strings.HasPrefix(upper, "AI_TOOL_SYNC/") ||
		strings.HasPrefix(upper, "AI_SYNC/") ||
		upper == "PROJECT_IDENTITY.JSON" ||
		upper == "PROJECT_IDENTITY_INSTRUCTIONS.TXT" ||
		upper == "COLLECTION_MANIFEST.JSON"
}
