package agentchat

import (
 "encoding/json"
 "testing"
)

func TestOMPUCEWireMalformedDuplicateInvalidatesProof(t *testing.T){
 raw:=`{"source":"native_patch_tool_collect","status":"PASS","evidence_verified":true,"text_excerpt_truncated":false,"text_excerpt":"rows","result_zip":"native.zip","uce_catalog":"UCE refs (immutable; delivered coverage only):\nFn1 a.go seen=1:2","project":{"id":"p"}}`
 history:=[]HistoryItem{{Type:"function_call",Name:"taskdeck_collect_workspace",CallID:"c"},{Type:"function_call_output",CallID:"c",Content:raw}}
 msg:=map[string]any{"role":"tool","tool_call_id":"c","content":raw}
 duplicate:=map[string]any{"role":"tool","tool_call_id":"c","content":[]any{}}
 b,_:=json.Marshal(map[string]any{"messages":[]any{msg,duplicate}})
 if p:=ProjectUCEWire("p",history,"run",1,b);p!=nil{t.Fatal("ambiguous duplicate projected")}
}
