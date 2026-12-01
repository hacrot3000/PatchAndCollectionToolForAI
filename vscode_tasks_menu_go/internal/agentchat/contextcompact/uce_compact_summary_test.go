package contextcompact

import (
 "strings"
 "testing"
 "bletonfc/vscode_tasks_menu/internal/agentchat"
)
func TestOMPUCECompactSummaryKeepsLifecycleNotActiveCatalog(t *testing.T){
 call:=agentchat.HistoryItem{Type:"function_call",CallID:"c",Name:"taskdeck_edit",Arguments:`{"e":"d F1:1"}`}
 output:=agentchat.HistoryItem{Type:"function_call_output",CallID:"c",Content:`{"s":"PARTIAL","m":"UNKNOWN","p":"Pabc","c":"F7 secret-source","e":"check failed"}`}
 got:=patchSummary(call,output)
 for _,v:=range []string{"PARTIAL","UNKNOWN","Pabc","check failed"}{if !strings.Contains(got,v){t.Fatal(got)}}
 if strings.Contains(got,"secret-source")||strings.Contains(got,"F7"){t.Fatal("catalog promoted",got)}
}
