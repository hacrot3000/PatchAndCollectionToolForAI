package agentchat

import (
 "encoding/json"
 "strings"
 "testing"
)

func TestUCEPromptRetainsCurrentNativeSchemaAndGuidance(t *testing.T){
 for _,base:=range []string{"legacy base taskdeck_submit_patch patch_python",UCEModeInstructions()+" scoped owner policy"}{
  c:=RequestConfig{Model:"m",Mode:Stateless,Instructions:base,EnableEditTool:true,EnableCollectionTool:true,NativeCollectionContract:`{"tool_version":"new","actions":{"search":{"required":["query"]}}}`,CurrentInstructions:"\nCollection advisory metadata (not new evidence or authorization): exact-current-advice",Next:[]HistoryItem{{Type:"user",Content:"Continue"}}}
  body,err:=BuildResponsesRequest(c);if err!=nil{t.Fatal(err)}
  var wire struct{Instructions string;Tools []struct{Name string}}
  if err=json.Unmarshal(body,&wire);err!=nil{t.Fatal(err)}
  for _,want:=range []string{"search: required=query","exact-current-advice","keep @h","COLLECT FIRST:"}{
   if strings.Count(wire.Instructions,want)!=1{t.Fatalf("missing or duplicated %q in UCE prompt",want)}
  }
  if strings.HasPrefix(base,UCEModeInstructions())&&!strings.Contains(wire.Instructions,"scoped owner policy"){t.Fatal("trusted scoped policy discarded")}
  if strings.Contains(wire.Instructions,"legacy base taskdeck_submit_patch patch_python"){t.Fatal("legacy executable base leaked")}
  if !strings.HasSuffix(wire.Instructions,c.CurrentInstructions){t.Fatal("current instructions not last")}
  for _,tool:=range wire.Tools{if tool.Name=="taskdeck_submit_patch"{t.Fatal("legacy schema leaked")}}
 }
}

func TestCollectFirstModeRouting(t *testing.T) {
	for _, policy := range []string{UCEModeInstructions(), UCCModeInstructions()} {
		for _, want := range []string{"COLLECT FIRST:", "prefer dedicated actions over command", "Nim gateway", "Never substitute", "do not evade"} {
			if !strings.Contains(policy, want) {
				t.Fatalf("missing routing rule %q", want)
			}
		}
	}
}
