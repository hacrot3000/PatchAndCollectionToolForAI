package server

import (
 "encoding/json"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

func TestOMPUCEDenialUsesExistingRepairWindow(t *testing.T) {
 feedback:=agentUCERejectionFeedback(&uce.UCError{Code:uce.CodeNoChange,Op:"OP2",Line:3,Msg:"private source"})
 if !agentRepairableDenialOutput(feedback)||!strings.Contains(feedback,"UCE_NO_CHANGE")||strings.Contains(feedback,"private source"){t.Fatal(feedback)}
 var receipt map[string]any
 if err:=json.Unmarshal([]byte(feedback),&receipt);err!=nil||receipt["patch_queued"]!=false||receipt["patch_executed"]!=false {t.Fatalf("bad denial: %s",feedback)}
 var history []agentchat.HistoryItem
 for i:=0;i<agentMaxConsecutiveDenials;i++{history=append(history,agentchat.HistoryItem{Type:"function_call_output",Content:feedback})}
 if agentConsecutiveDenialOutputs(history)!=agentMaxConsecutiveDenials{t.Fatal("UCE denials bypass existing guard")}
 history=append(history,agentchat.HistoryItem{Type:"user",Content:"new task"})
 if agentConsecutiveDenialOutputs(history)!=0{t.Fatal("user input did not reset repair window")}
 if agentRepairableDenialOutput(agentRejectedPatchFeedback("USER_REJECTED","owner rejected",false)){t.Fatal("owner refusal became repairable")}
}

func TestOMPInvalidUCEFeedbackHasTypedRepair(t *testing.T){
 _,_,_,err:=normalizeAgentCall(agentchat.FunctionCall{CallID:"bad",Name:uce.ToolName,Arguments:`{"e":"r F1:2"}`},true)
 if err==nil{t.Fatal("incomplete body accepted")}
 feedback:=agentUCERejectionFeedback(err)
 if !agentRepairableDenialOutput(feedback)||!strings.Contains(feedback,"UCE_SYNTAX")||!strings.Contains(feedback,"op=OP1"){t.Fatal(feedback)}
}
