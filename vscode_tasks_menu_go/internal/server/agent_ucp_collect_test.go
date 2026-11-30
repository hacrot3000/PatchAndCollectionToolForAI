package server

import (
	"encoding/json"
		"testing"
)

func TestAgentExpandUCCCollectionArguments(t *testing.T) {
	t.Setenv("TASKDECK_EDIT_MODE", "uce")
	raw := `{"c":"ls .\nread README.md\n"}`
	expanded, err := agentExpandCollectionToolArguments(raw)
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err := json.Unmarshal([]byte(expanded), &root); err != nil {
		t.Fatal(err)
	}
	if _, ok := root["c"]; ok {
		t.Fatal("expanded payload still contains c")
	}
	actions, ok := root["actions"].([]any)
	if !ok || len(actions) != 2 {
		t.Fatalf("expected 2 actions: %#v", root["actions"])
	}
	first := actions[0].(map[string]any)
	if first["type"] != "ls" || first["path"] != "." {
		t.Fatalf("unexpected ls action: %#v", first)
	}
}
