package server

import (
 "encoding/json"
 "strings"
 "testing"
 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

func TestAgentToolReliabilityCountsOnlyExactVisiblePairs(t *testing.T){
 var h []agentchat.HistoryItem
 add:=func(id,name,args,result string){h=append(h,agentchat.HistoryItem{Type:"function_call",CallID:id,Name:name,Arguments:args},agentchat.HistoryItem{Type:"function_call_output",CallID:id,Content:result})}
 add("a","taskdeck_edit","private_source",`{"status":"REJECTED","message":"private_source"}`)
 add("b","taskdeck_edit","private_source",`{"s":"PASS"}`)
 add("c","taskdeck_collect_workspace",`{"c":"recall F1 1:2"}`,`{"status":"PASS","text":"private_source"}`)
 add("d","taskdeck_collect_workspace",`{"c":"cmd execution=run echo x"}`,`{"status":"UNKNOWN"}`)
 add("e","taskdeck_collect_workspace",`{"c":"read a.go"}`,`{"error":{"code":"NATIVE_COLLECTION_FAILED"}}`)
 add("f","taskdeck_ai_manifest",`{"name":"UCE"}`,`{"status":"help"}`)
 h=append(h,agentchat.HistoryItem{Type:"function_call_output",CallID:"orphan",Content:`{"status":"PASS"}`})
 h=append(h,agentchat.HistoryItem{Type:"function_call_output",CallID:"f",Content:`{"status":"PASS"}`})
 report:=agentToolReliability(h)
 tools:=report["tools"].(map[string]*agentToolReliabilityCount)
 if tools["uce"].Observed!=2||tools["uce"].Rejected!=1||tools["uce"].Pass!=1||tools["recall"].Pass!=1||tools["command"].Unknown!=1||tools["collect"].Unclassified!=1||tools["manifest"]!=nil||report["unmatched_or_ambiguous"]!=2{t.Fatalf("wrong counts: %+v",report)}
 raw,_:=json.Marshal(report);if strings.Contains(string(raw),"private_source"){t.Fatal("raw content leaked")}
}
