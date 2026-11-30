package agentchat

import (
	"encoding/json"
	"testing"
)

func TestCompactCollectionToolSchemaRequiresC(t *testing.T) {
	schema, _ := compactCollectionToolContract(nil)
	req := schema["required"].([]string)
	if len(req) != 1 || req[0] != "c" {
		t.Fatalf("unexpected required: %#v", req)
	}
	if _, ok := schema["properties"].(map[string]any)["id"]; ok {
		t.Fatal("compact schema must not include id")
	}
	args := map[string]string{"c": "ls .\n"}
	body, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	var probe map[string]any
	if err := json.Unmarshal(body, &probe); err != nil || probe["c"] == nil {
		t.Fatalf("invalid wire args: %s", body)
	}
}
