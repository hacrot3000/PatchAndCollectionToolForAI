package server

import (
 "encoding/json"
 "strings"
 "testing"
 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)
func TestOMPStaleAdvisoryLineage(t *testing.T){
 p:=&uce.StoredProposal{InvocationID:"c",PackageDigest:strings.Repeat("a",64),NormalizedArgumentsSHA:strings.Repeat("b",64),NativeRunID:"n",Status:"PREFLIGHT_FAIL",MutationState:"UNCHANGED"}
 c:=&uce.StaleCandidate{ParentID:"Pabc",ParentSHA256:p.PackageDigest,RevisionSHA256:p.PackageDigest,NativeReceiptSHA256:p.PackageDigest,Edits:[]uce.StaleCandidateEdit{{OpID:"OP1",Header:"r F2:3"}}}
 e:=&uce.UCError{Code:uce.CodeStaleCandidate,StaleMapping:c}
 feedback:=agentUCERejectionFeedback(e)
 var receipt struct{Candidate *uce.StaleCandidate `json:"stale_candidate"`;Queued bool `json:"patch_queued"`}
 if json.Unmarshal([]byte(feedback),&receipt)!=nil||receipt.Candidate==nil||receipt.Queued||!agentRepairableDenialOutput(feedback){t.Fatal(feedback)}
}
