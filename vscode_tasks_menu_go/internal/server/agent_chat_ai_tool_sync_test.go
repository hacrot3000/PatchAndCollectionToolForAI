package server

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAgentCollectRequestFullSync(t *testing.T) {
	body := []byte(`{"actions":[{"type":"overview","path":"."}],"ai_context":{"request_full_sync":true}}`)
	if !agentCollectRequestFullSync(body) {
		t.Fatal("expected request_full_sync true")
	}
	merged, err := agentMergeCollectAIContext(body, "agent_chat:abc", true)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]json.RawMessage
	if json.Unmarshal(merged, &got) != nil {
		t.Fatal("invalid merged collect json")
	}
	raw := got["ai_context"]
	if !strings.Contains(string(raw), `"agent_id":"agent_chat:abc"`) || !strings.Contains(string(raw), `"request_full_sync":true`) {
		t.Fatalf("merged ai_context=%s", raw)
	}
}
