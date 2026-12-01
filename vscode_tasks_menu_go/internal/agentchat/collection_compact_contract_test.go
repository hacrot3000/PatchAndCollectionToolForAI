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
	props:=schema["properties"].(map[string]any)
	if _, ok := props["id"]; ok {
		t.Fatal("compact schema must not include id")
	}
	if props["limits"]==nil||props["ai_context"]==nil{t.Fatal("supported optional limits/sync not advertised")}
	syncProps:=props["ai_context"].(map[string]any)["properties"].(map[string]any)
	if len(syncProps)!=1||syncProps["request_full_sync"]==nil{t.Fatal("sync envelope exposed server-owned metadata")}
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
