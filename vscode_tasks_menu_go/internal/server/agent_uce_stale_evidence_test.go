package server

import (
 "encoding/json"
 "strings"
 "testing"
 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)
func TestOMPStaleEvidenceAndLineage(t *testing.T){
 p:=&uce.StoredProposal{InvocationID:"c",PackageDigest:strings.Repeat("a",64),NormalizedArgumentsSHA:strings.Repeat("b",64),NativeRunID:"n",Status:"PREFLIGHT_FAIL",MutationState:"UNCHANGED"}
 call:=agentchat.ToolCallRecord{CallID:"c",Name:"taskdeck_submit_patch",Status:"error",QueuePath:"patchs/x.zip",PackageSize:1,PackageSHA256:p.PackageDigest,ArgumentsSHA256:p.NormalizedArgumentsSHA,RunID:"n"}
 if !stalePredecessorLedgerMatches(call,p){t.Fatal("exact ledger rejected")}
 call.RunID="other"
 if stalePredecessorLedgerMatches(call,p){t.Fatal("wrong native run accepted")}
 raw:=`{"source":"native_patch_history","status":"PREFLIGHT_FAIL","run_id":"n","mutation_state":"UNCHANGED","project_unchanged":true}`
 if !stalePredecessorReceiptMatches(raw,p){t.Fatal("exact History rejected")}
 for _,v:=range []string{strings.ReplaceAll(raw,"UNCHANGED","UNKNOWN"),strings.ReplaceAll(raw,"PREFLIGHT_FAIL","PARTIAL"),strings.ReplaceAll(raw,"true","false"),strings.ReplaceAll(raw,"native_patch_history","assistant")}{
  if stalePredecessorReceiptMatches(v,p){t.Fatal("uncertain evidence accepted")}
 }
 c:=&uce.StaleCandidate{ParentID:"Pabc",ParentSHA256:p.PackageDigest,RevisionSHA256:p.PackageDigest,NativeReceiptSHA256:p.PackageDigest,Edits:[]uce.StaleCandidateEdit{{OpID:"OP1",Header:"r F2:3"}}}
 e:=&uce.UCError{Code:uce.CodeStaleCandidate,StaleMapping:c}
 feedback:=agentUCERejectionFeedback(e)
 var receipt struct{Candidate *uce.StaleCandidate `json:"stale_candidate"`;Queued bool `json:"patch_queued"`}
 if json.Unmarshal([]byte(feedback),&receipt)!=nil||receipt.Candidate==nil||receipt.Queued||!agentRepairableDenialOutput(feedback){t.Fatal(feedback)}
}
