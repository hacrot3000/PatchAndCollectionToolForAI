package server

import (
 "encoding/json"
 "strings"
 "testing"
 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

func TestOMPNoChangeRepeatSignal(t *testing.T){
 e:=&uce.UCError{Code:uce.CodeNoChange,NoChangeSHA256:strings.Repeat("a",64)}
 first:=agentUCERejectionFeedback(e)
 history:=[]agentchat.HistoryItem{{Type:"function_call_output",CallID:"a",Content:first}}
 decode:=func(raw string)agentUCENoChangeReceipt{var r agentUCENoChangeReceipt;if json.Unmarshal([]byte(raw),&r)!=nil{t.Fatal(raw)};return r}
 repeat:=agentUCERejectionFeedbackForHistory(e,history)
 if !decode(repeat).Repeated||!agentRepairableDenialOutput(repeat){t.Fatal(repeat)}
 if decode(agentUCERejectionFeedbackForHistory(e,append(history,agentchat.HistoryItem{Type:"user"}))).Repeated{t.Fatal("crossed objective boundary")}
 e.NoChangeSHA256=strings.Repeat("b",64)
 if decode(agentUCERejectionFeedbackForHistory(e,history)).Repeated{t.Fatal("different baseline marked repeat")}
}
func TestOMPNormalizedUCERejectionRecovery(t *testing.T){
 item:=agentchat.HistoryItem{Type:"function_call",CallID:"c",Name:uce.ToolName,Arguments:`{"e":"d F1:1"}`}
 normalized,_,_,err:=normalizeAgentCall(agentchat.FunctionCall{CallID:item.CallID,Name:item.Name,Arguments:item.Arguments},true)
 if err!=nil{t.Fatal(err)}
 call:=agentchat.ToolCallRecord{CallID:item.CallID,Name:normalized.Name,ArgumentsSHA256:agentPatchPayloadSHA256(normalized.Arguments)}
 if !agentRejectedCallMatchesWire(call,item){t.Fatal("exact normalized binding rejected")}
 item.Arguments=`{"e":"d F1:2"}`
 if agentRejectedCallMatchesWire(call,item){t.Fatal("changed UCE accepted")}
}
