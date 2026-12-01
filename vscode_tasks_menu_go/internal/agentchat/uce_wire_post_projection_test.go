package agentchat

import (
 "encoding/json"
 "testing"
)

func TestOMPCompactPostStateWireCandidate(t *testing.T){
 raw:=`{"s":"PASS","z":true,"c":"UCE post-state refs (historical carry only):\nFn1 a.txt seen=2:2"}`
 history:=[]HistoryItem{{Type:"function_call",Name:"taskdeck_edit",CallID:"c"},{Type:"function_call_output",CallID:"c",Content:raw}}
 wire:=func(value string)[]byte{b,_:=json.Marshal(map[string]any{"input":[]any{map[string]any{"type":"function_call_output","call_id":"c","output":value}}});return b}
 if p:=ProjectUCEWire("p",history,"run",1,wire(raw));p==nil||len(p.Receipts)!=1{t.Fatal("compact candidate absent")}
 if p:=ProjectUCEWire("p",history,"run",1,wire(raw+" "));p!=nil{t.Fatal("changed compact bytes accepted")}
 history[0].Name="taskdeck_collect_workspace"
 if p:=ProjectUCEWire("p",history,"run",1,wire(raw));p!=nil{t.Fatal("post-state became collect proof")}
}
