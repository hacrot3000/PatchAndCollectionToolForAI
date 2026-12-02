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

// Run under the normal ^TestAgent server CI selection, not just OMP-specific
// suites. Exercise the actual wire normalizer and denial receipt.
func TestAgentUCEEnvelopeDenialGivesExactRepairWithoutSourceRecall(t *testing.T){
 for _,tc:=range []struct{name,raw,want string}{
  {"empty","","UCE_ENVELOPE_SIZE"},
  {"object","[]","UCE_ENVELOPE_OBJECT"},
  {"field",`{"patch_python":"private-input-marker"}`,"UCE_ENVELOPE_FIELD"},
  {"duplicate",`{"e":"d F1:1","e":"d F1:2"}`,"UCE_ENVELOPE_FIELD"},
  {"extra",`{"e":"d F1:1","name":"private-input-marker"}`,"UCE_ENVELOPE_FIELD"},
  {"null",`{"e":null}`,"UCE_ENVELOPE_STRING"},
  {"wrong_type",`{"e":42}`,"UCE_ENVELOPE_STRING"},
  {"trailing",`{"e":"d F1:1"} {"e":"d F1:2"}`,"UCE_ENVELOPE_OBJECT"},
 }{
  t.Run(tc.name,func(t *testing.T){
   _,_,_,err:=normalizeAgentCall(agentchat.FunctionCall{CallID:"bad",Name:uce.ToolName,Arguments:tc.raw},true)
   if err==nil{t.Fatal("invalid envelope accepted")}
   feedback:=agentUCERejectionFeedback(err)
   if !agentRepairableDenialOutput(feedback)||!strings.Contains(feedback,tc.want)||
    !strings.Contains(feedback,"No new COLLECT needed")||strings.Contains(feedback,"private-input-marker")||
    strings.Contains(feedback,"fresh targeted COLLECT"){t.Fatal(feedback)}
   var receipt struct{Status string `json:"status"`;Reason string `json:"reason_code"`;Queued *bool `json:"patch_queued"`;Executed *bool `json:"patch_executed"`}
   if json.Unmarshal([]byte(feedback),&receipt)!=nil||receipt.Status!="REJECTED"||receipt.Reason!="UCE_INVALID"||
    receipt.Queued==nil||*receipt.Queued||receipt.Executed==nil||*receipt.Executed{t.Fatal("unsafe denial",feedback)}
   if len(feedback)>512{t.Fatal("envelope denial too verbose",len(feedback))}
  })
 }
 // Program failures still receive their existing typed diagnostics.
 _,_,_,err:=normalizeAgentCall(agentchat.FunctionCall{CallID:"bad",Name:uce.ToolName,Arguments:`{"e":"r F1:2"}`},true)
 if err==nil||!strings.Contains(agentUCERejectionFeedback(err),"UCE_SYNTAX"){t.Fatal("program diagnostics lost")}
}
