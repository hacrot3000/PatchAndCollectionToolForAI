package commandrequest

import "testing"

func TestToolSchemaForCurrentTargetIDs(t *testing.T){
 properties:=func(s map[string]any)map[string]any{
  return s["parameters"].(map[string]any)["properties"].(map[string]any)["blocks"].(map[string]any)["items"].(map[string]any)["properties"].(map[string]any)["target"].(map[string]any)["properties"].(map[string]any)
 }
 p:=properties(ToolSchemaForTargets([]TargetDescription{{ProfileID:"current-id",Name:"dev"},{ProfileID:"current-id",Name:"duplicate"},{ProfileID:"invalid id",Name:"invalid"}}))
 ids:=p["profile_id"].(map[string]any)["enum"].([]string)
 if len(ids)!=1||ids[0]!="current-id"{t.Fatalf("unexpected current IDs: %v",ids)}
 p=properties(ToolSchemaForTargets(nil))
 types:=p["type"].(map[string]any)["enum"].([]string)
 if len(types)!=1||types[0]!="local"||p["profile_id"]!=nil{t.Fatal("SSH advertised without a current profile")}
}
