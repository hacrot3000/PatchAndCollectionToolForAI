package agentchat

import (
	"context"
	"errors"
	"net/http"
	"io"
	"strings"
	"testing"
)

// R18 adapter regression: a partially streamed taskdeck_submit_patch call followed by
// an abrupt stream failure must NOT yield an executable native tool call.
// This drives the streaming HTTP adapter with an injected fake transport,
// not just the accumulator parser. No approval, dispatch or
// native execution intent may be derived from an incomplete call.
func TestR18PartialStreamedPatchCallNeverBecomesExecutable(t *testing.T) {
	const partial = "data: {\"id\":\"c\",\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call-r18\",\"type\":\"function\",\"function\":{\"name\":\"taskdeck_submit_patch\",\"arguments\":\"{\\\"name\\\":\\\"p\\\",\"}}]},\"finish_reason\":null}]}\n\n"
	// Both an incomplete JSON argument and a syntactically complete one are
	// uncommitted until the stream itself has finished.
	for _, tc := range []struct{name, frame, arguments string}{
		{"partial", partial, `{"name":"p",`},
		{"complete-json", strings.Replace(partial, `p\",`, `p\"}`, 1), `{"name":"p"}`},
	} {
	 t.Run(tc.name, func(t *testing.T) {
	requests := 0
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response,error) {
		requests++
		if req.URL.String() != "https://api.example.invalid/v1/chat/completions" { t.Errorf("wrong endpoint: %s",req.URL) }
		return &http.Response{StatusCode:200,Header:http.Header{"Content-Type":[]string{"text/event-stream"}},Body:io.NopCloser(strings.NewReader(tc.frame))},nil
	})}
	provider := ProviderConfig{ID: "r18", Name: "R18", APIType: "chat_completions", BaseURL: "https://api.example.invalid/v1",
		Models: []ModelConfig{{ID: "r18-model", ToolCalling: true}}}
	body, err := BuildResponsesRequest(RequestConfig{Model: "r18-model", Instructions: "policy",
		Mode: Stateless, Next: []HistoryItem{{Type: "user", Content: "apply patch"}}, EnablePatchTool: true})
	if err != nil { t.Fatal(err) }

	var deltas []StreamEvent
	res, invokeErr := doChatCompletionsStreamWithClient(context.Background(), provider, "test-key", body,
		func(ev StreamEvent) error { deltas = append(deltas, ev); return nil }, client)
	if requests != 1 { t.Fatalf("fake transport calls: %d", requests) }
	var providerErr *ProviderError
	if !errors.As(invokeErr, &providerErr) || providerErr.Code != "SSE_INCOMPLETE" || !providerErr.Ambiguous || !providerErr.Retryable {
		t.Fatalf("unexpected incomplete stream error: %v", invokeErr)
	}
	// The stream may emit a delta, but the final result must carry no complete
	// executable call. Any caller requiring len(Calls)==1 && valid JSON must
	// therefore refuse dispatch.
	if len(res.Calls) != 0 {
		t.Fatalf("incomplete stream yielded executable calls: %+v", res.Calls)
	}
	// Require evidence that the valid outer frame reached the accumulator,
	// not merely that an earlier parse or transport failure was rejected.
	matched := 0
	for _, ev := range deltas {
		if ev.Type == "tool.call.delta" && ev.CallID == "call-r18" && ev.CallName == "taskdeck_submit_patch" && ev.Arguments == tc.arguments {
			matched++
		}
	}
	if matched != 1 { t.Fatalf("partial tool delta count: %d", matched) }
	if res.Text != "" { t.Fatal("partial tool stream produced final assistant text") }
	 })
	}
}
