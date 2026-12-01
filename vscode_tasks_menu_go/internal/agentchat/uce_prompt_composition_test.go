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
		for _, want := range []string{"COLLECT FIRST:", "prefer dedicated actions over command", "Nim gateway", "Never substitute", "do not evade", "execution=run", "tail_lines=N", "grep=literal"} {
			if !strings.Contains(policy, want) {
				t.Fatalf("missing routing rule %q", want)
			}
		}
	}
}

func TestOMPCompactUCEPolicyRetainsSafetyAndGrammar(t *testing.T) {
	policy := UCEModeInstructions()
	for _, marker := range []string{
		"COLLECT FIRST:", "prefer dedicated actions over command", "Nim gateway", "do not evade",
		"taskdeck_collect_workspace", "taskdeck_edit", "verified immutable F/H/Q/X/P",
		"F1:42:block", "body F1:42:block", "F:after:line:block", "F:before:line:block",
		"explicit numeric F ranges", "no guessed relocation", "cut F1:100:299 @h",
		"each cut needs local paste", "keep @h", "native PASS+ACK", "paste Pabc @h F3:end",
		"expired/unpublished P: targeted COLLECT", "not staged exports",
		"rev P42", "drop OP7", "set OP8", "run X1 args", "recall F1 1:80",
		"recall L1 1:80", "recall C1 path 1:80",
		"UCE_INVALID", "not native receipt", "UCE_NO_CHANGE", "UCE_UNSUPPORTED",
		"COLLECT FAIL/INCOMPLETE", "Native FAIL/PARTIAL/PREFLIGHT_FAIL", "not rollback proof",
		"never replay uncertain mutation", "no direct shell/terminal/manual script",
		"Native validation, preview, approval and lifecycle",
	} {
		if !strings.Contains(policy, marker) { t.Fatalf("missing invariant %q", marker) }
	}
	if len(policy) > 3000 { t.Fatalf("canonical UCE policy byte budget exceeded: %d", len(policy)) }
	wire, err := BuildResponsesRequest(RequestConfig{Model:"m",Mode:Stateless,Instructions:policy+" scoped-policy",EnableEditTool:true,CurrentInstructions:" current-advice",Next:[]HistoryItem{{Type:"user",Content:"Continue"}}})
	if err != nil { t.Fatal(err) }
	var result struct { Instructions string; Tools []struct {Name string; Parameters struct {Required []string; AdditionalProperties bool} } }
	if err := json.Unmarshal(wire,&result);err!=nil { t.Fatal(err) }
	if result.Instructions != policy+" scoped-policy current-advice" { t.Fatal("policy duplicated or scoped guidance lost") }
	if len(result.Tools)!=1 || result.Tools[0].Name!="taskdeck_edit" || len(result.Tools[0].Parameters.Required)!=1 || result.Tools[0].Parameters.Required[0]!="e" || result.Tools[0].Parameters.AdditionalProperties { t.Fatal("UCE schema changed") }
}

func TestPriorityManifestDisabledCollectionOmitsNativeSchemaGuidance(t *testing.T){
 for _,edit:=range []bool{false,true}{
  c:=RequestConfig{Model:"m",Mode:Stateless,Instructions:"Pinned policy",EnableEditTool:edit,NativeCollectionContract:`{"tool_version":"disabled-contract-marker","actions":{"search":{"required":["query"]}}}`,CurrentInstructions:"\nCurrent trusted guidance.",Next:[]HistoryItem{{Type:"user",Content:"Continue"}}}
  body,err:=BuildResponsesRequest(c);if err!=nil{t.Fatal(err)}
  var wire struct{Instructions string;Tools []struct{Name string}}
  if err=json.Unmarshal(body,&wire);err!=nil{t.Fatal(err)}
  if strings.Contains(wire.Instructions,"disabled-contract-marker")||!strings.HasSuffix(wire.Instructions,"report the missing scope.")||!strings.Contains(wire.Instructions,"taskdeck_ai_manifest are unavailable"){t.Fatal("disabled collection guidance leaked or capability boundary absent",wire.Instructions)}
  for _,tool:=range wire.Tools{if tool.Name=="taskdeck_collect_workspace"||tool.Name==AIManifestToolName{t.Fatal("disabled read tool advertised")}}
 }
}
