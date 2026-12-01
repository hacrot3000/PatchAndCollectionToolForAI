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
