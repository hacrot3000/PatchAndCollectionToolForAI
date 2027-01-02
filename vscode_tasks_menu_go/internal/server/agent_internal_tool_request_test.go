package server

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

const composerMultilineCallID = "call_call-126050aa-d223-43a6-9ac7-30839df067b9-composer_call_lA6lK9lY\nopaque second line\r\n?x=%2F#fragment"

func TestAgentInternalToolRequestOpaqueCallID(t *testing.T) {
	for _, scope := range []string{"sessions", "runs"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			for _, callID := range []string{"ordinary-call", composerMultilineCallID, "a/b%?# c\t\x00"} {
				ctx, cancel := context.WithCancel(context.Background())
				req, err := newAgentInternalToolRequest(ctx, method, scope, "id", callID, "decision", strings.NewReader("payload"))
				if err != nil {
					cancel()
					t.Fatal(err)
				}
				target := "/api/agent/" + scope + "/id/tools/" + url.PathEscape(callID) + "/decision"
				if req.Context() != ctx || req.Method != method || req.RequestURI != target ||
					req.URL.EscapedPath() != target || req.URL.RawQuery != "" || req.URL.Fragment != "" ||
					req.URL.Path != "/api/agent/"+scope+"/id/tools/"+callID+"/decision" ||
					strings.ContainsAny(req.RequestURI, "\r\n\t ") {
					cancel()
					t.Fatalf("opaque ID changed or escaped path incorrectly: %q", req.RequestURI)
				}
				raw, err := io.ReadAll(req.Body)
				cancel()
				if err != nil || string(raw) != "payload" {
					t.Fatal("request body changed", err)
				}
			}
		}
	}
	if _, err := newAgentInternalToolRequest(context.Background(), http.MethodPost, "sessions", "id", "", "decision", nil); err == nil {
		t.Fatal("empty call ID accepted")
	}
}

func TestAgentAutoPatchComposerMultilineIDSurvivesRestart(t *testing.T) {
	s, id, _ := agentPendingCallIDFixture(t, true, composerMultilineCallID)
	store, err := s.agentChatStore()
	if err != nil {
		t.Fatal(err)
	}
	x, err := store.Get(id, "local")
	if err != nil {
		t.Fatal(err)
	}
	if len(x.ToolCalls) != 1 || x.ToolCalls[0].CallID != composerMultilineCallID {
		t.Fatal("provider fixture did not preserve exact call ID")
	}
	x.AutoPatch = true
	if _, err = store.Save(x, x.Revision); err != nil {
		t.Fatal(err)
	}
	// A fresh scheduler pass opens the same durable journal. This previously
	// panicked during construction of the approval request (before dispatch).
	s.runAgentAutoFeedback(context.Background())
	x, err = store.Get(id, "local")
	if err != nil {
		t.Fatal(err)
	}
	c := x.ToolCalls[0]
	if c.CallID != composerMultilineCallID || c.Status != "queued" || c.QueuePath == "" {
		t.Fatalf("exact pending call did not queue: %+v", c)
	}
	if x.History[len(x.History)-1].CallID != composerMultilineCallID {
		t.Fatal("canonical call identity changed")
	}
	s.runAgentAutoFeedback(context.Background())
	after, err := store.Get(id, "local")
	if err != nil {
		t.Fatal(err)
	}
	if len(after.ToolCalls) != 1 || after.ToolCalls[0].QueuePath != c.QueuePath || after.Revision != x.Revision {
		t.Fatal("auto patch was repeated")
	}
}

func TestAgentNativeToolResultSourceRefOpaqueCallID(t *testing.T) {
	if got := agentNativeToolResultSourceRef("regular"); got != "native-tool-result:regular" {
		t.Fatalf("legacy reference changed: %q", got)
	}
	for _, id := range []string{composerMultilineCallID, strings.Repeat("a", 256), "x\x00y"} {
		ref := agentNativeToolResultSourceRef(id)
		if !strings.HasPrefix(ref, "native-tool-result-sha256:") || len(ref) > 256 || strings.ContainsAny(ref, "\x00\r\n") || ref == agentNativeToolResultSourceRef(strings.ReplaceAll(id, "\n", " ")+"x") {
			t.Fatalf("unsafe or aliased source ref: %q", ref)
		}
	}
}
