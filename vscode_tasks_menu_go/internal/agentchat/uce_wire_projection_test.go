package agentchat

import (
	"encoding/json"
	"testing"
)

func TestUCEWireProjectionExactCommittedObservation(t *testing.T) {
	raw := `{"source":"native_patch_tool_collect","status":"PASS","evidence_verified":true,"text_excerpt_truncated":false,"text_excerpt":"actual rows","result_zip":"native.zip","uce_catalog":"UCE refs (immutable; delivered coverage only):\nFn1 a.go seen=1:2","project":{"id":"p"}}`
	x := Session{ProjectID: "p", History: []HistoryItem{{Type: "function_call", Name: "taskdeck_collect_workspace", CallID: "c"}, {Type: "function_call_output", CallID: "c", Content: raw}}}
	payload := func(content string, chat bool) []byte {
		var v any
		if chat {
			v = map[string]any{"messages": []any{map[string]any{"role": "tool", "tool_call_id": "c", "content": content}}}
		} else {
			v = map[string]any{"input": []any{map[string]any{"type": "function_call_output", "call_id": "c", "output": content}}}
		}
		b, _ := json.Marshal(v)
		return b
	}
	for _, chat := range []bool{false, true} {
		b := payload(raw, chat)
		p := buildUCEWireProjection(x, "run", 1, ProviderPayloadDigest(b), b)
		if !validUCEWireProjection(p, "run", ProviderAttempt{Attempt: 1, PayloadSHA256: ProviderPayloadDigest(b)}) || len(p.Receipts) != 1 {
			t.Fatalf("missing exact projection: %+v", p)
		}
		b = payload(raw+" ", chat)
		if p = buildUCEWireProjection(x, "run", 2, ProviderPayloadDigest(b), b); p != nil {
			t.Fatal("modified output accepted")
		}
		compact, ok := CompactNativeCollectionObservation(raw)
		if !ok {
			t.Fatal("native receipt did not compact")
		}
		b = payload(compact, chat)
		p = buildUCEWireProjection(x, "run", 3, ProviderPayloadDigest(b), b)
		if !validUCEWireProjection(p, "run", ProviderAttempt{Attempt: 3, PayloadSHA256: ProviderPayloadDigest(b)}) || len(p.Receipts) != 1 {
			t.Fatalf("missing exact compact projection: %+v", p)
		}
		b = payload(compact+" ", chat)
		if p = buildUCEWireProjection(x, "run", 4, ProviderPayloadDigest(b), b); p != nil {
			t.Fatal("modified compact output accepted")
		}
	}
	x.History = append(x.History, HistoryItem{Type: "function_call", Name: "taskdeck_collect_workspace", CallID: "c"})
	b := payload(raw, false)
	if p := buildUCEWireProjection(x, "run", 3, ProviderPayloadDigest(b), b); p != nil {
		t.Fatal("ambiguous call ID accepted")
	}
}


// A provider-history optimization must not rewrite a post-state receipt
// after its exact bytes have been bound to native delivery metadata.
func TestOMPBoundPostStateProjectionPreservesExactBytes(t *testing.T) {
	for _, raw := range []string{
		`{"s":"PASS","z":true,"c":"UCE post-state refs (historical carry only):\nFn1 a.go seen=1:2"}`,
		`{"source":"native_patch_history","status":"PASS","uce_post_state_verified":true,"uce_project_id":"p","run_id":"native","uce_catalog":"UCE post-state refs (historical carry only):\nFn1 a.go seen=1:2"}`,
	} {
		history := []HistoryItem{{Type:"function_call",Name:"taskdeck_edit",CallID:"c"},{Type:"function_call_output",CallID:"c",Content:raw}}
		for _, projected := range [][]HistoryItem{CompactProviderHistory(history),compactUCEFeedbackHistory(history)} {
			if projected[1].Content != raw || history[1].Content != raw { t.Fatal("bound post-state observation rewritten") }
			wire, err := json.Marshal(map[string]any{"input":[]any{map[string]any{"type":"function_call_output","call_id":"c","output":projected[1].Content}}})
			if err != nil { t.Fatal(err) }
			proof := ProjectUCEWire("p", history, "run", 1, wire)
			if proof == nil || len(proof.Receipts)!=1 || proof.Receipts[0].ObservationSHA256!=ProviderPayloadDigest([]byte(raw)) { t.Fatal("exact bound observation not recognized") }
		}
	}
	for _, raw := range []string{`{"status":"PASS"}`, `{"status":"REJECTED","patch_executed":false}`, `{"status":"PASS","patch_executed":true}`} {
		compact, ok := CompactUCEFeedback(raw)
		if !ok { t.Fatal("ordinary feedback not compacted") }
		var before, after map[string]json.RawMessage
		if json.Unmarshal([]byte(raw), &before)!=nil || json.Unmarshal([]byte(compact), &after)!=nil { t.Fatal("invalid feedback") }
		if string(before["patch_executed"]) != string(after["x"]) { t.Fatal("execution state invented or lost") }
	}
}
