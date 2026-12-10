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

func TestAgentUCERejectionExplainsReasonAndNextOnCompactWire(t *testing.T){
 for _,tc:=range []struct{code uce.ErrorCode;msg,why,next string}{
  {uce.CodeUnseen,"historical delivery proof missing; targeted native COLLECT required","no confirmed historical delivery proof","newly returned F/H/Q"},
  {uce.CodeScope,"reference belongs to another owner/session/workspace","different owner, conversation or workspace","discard this ref"},
  {uce.CodeScope,"whole-file edit needs full verified coverage","requires full verified coverage","use local r/d/s"},
  {uce.CodeSyntax,"missing + content body; use d for deletion","missing or orphaned literal body","no new COLLECT needed"},
  {uce.CodeConflict,"private source marker","overlap or conflict","original-snapshot ranges"},
  {uce.CodeNoChange,"private source marker","byte-identical","do not repeat"},
 }{
  raw:=agentUCERejectionFeedback(&uce.UCError{Code:tc.code,Op:"Fndi",Line:2,Msg:tc.msg})
  var canonical map[string]any
  if json.Unmarshal([]byte(raw),&canonical)!=nil||canonical["patch_queued"]!=false||canonical["patch_executed"]!=false||canonical["reason_code"]!="UCE_INVALID"{t.Fatal(raw)}
  msg,_:=canonical["message"].(string)
  if !strings.Contains(msg,"why=")||!strings.Contains(msg,tc.why)||!strings.Contains(msg,"next=")||!strings.Contains(msg,tc.next)||strings.Contains(msg,"private source marker"){t.Fatal(msg)}
  compact,ok:=agentchat.CompactUCEFeedback(raw)
  var wire map[string]any
  if !ok||json.Unmarshal([]byte(compact),&wire)!=nil||wire["e"]!=msg||wire["q"]!=false||wire["x"]!=false{t.Fatal("compact projection lost correction",compact)}
 }
}


func TestAgentUCEPredecessorRepairKeepsExactReasonOnWire(t *testing.T){
 for _,tc:=range []struct{reason,want string}{
  {"provider_feedback_unconfirmed_do_not_replay","do not replay provider feedback"},
  {"native_transaction_recovery_required","COLLECT cannot resolve the transaction"},
  {"native_retirement_unconfirmed","inspect the exact run History"},
  {"mutation_not_proven_unchanged_collect_fresh_source","fresh independent edit"},
  {"exact_ledger_call_unavailable","do not keep retrying rev"},
 }{
  raw:=agentUCERejectionFeedback(&uce.UCError{Code:uce.CodePredecessor,Msg:"exact unchanged retired predecessor required; reason="+tc.reason})
  if agentUCEDenialCode(raw)!="UCE_PREDECESSOR"||!strings.Contains(raw,"reason="+tc.reason)||!strings.Contains(raw,tc.want){t.Fatal(raw)}
  compact,ok:=agentchat.CompactUCEFeedback(raw)
  if !ok||!strings.Contains(compact,"reason="+tc.reason)||!strings.Contains(compact,tc.want){t.Fatal(compact)}
  var x agentchat.Session
  agentRecordUCEDenialDiagnostic(&x,"call",raw)
  if len(x.Events)!=1{t.Fatal("missing denial audit")}
  rows:=agentSafeDebugJournalEvents(x.Events)
  if rows[0]["uce_code"]!="UCE_PREDECESSOR"{t.Fatal(rows)}
 }
 raw:=agentUCERejectionFeedback(&uce.UCError{Code:uce.CodePredecessor,Msg:"exact unchanged retired predecessor required; reason=PRIVATE_SOURCE"})
 if strings.Contains(raw,"PRIVATE_SOURCE"){t.Fatal("arbitrary detail leaked")}
 rows:=agentSafeDebugJournalEvents([]agentchat.SessionEvent{{Kind:"uce_denial_diagnostic",Detail:"UCE_PRIVATE_SOURCE"}})
 if rows[0]["uce_code"]!=nil||rows[0]["detail_sha256"]==nil{t.Fatal("unknown reason exposed")}
}
