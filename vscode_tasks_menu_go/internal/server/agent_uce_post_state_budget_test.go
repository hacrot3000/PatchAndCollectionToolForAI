package server

import (
 "encoding/json"
 "fmt"
 "strings"
 "testing"
)

func TestUCEPostStateSummaryPreservesLocalProof(t *testing.T){
 proof:=&ucePostState{Version:1,PackageSHA256:strings.Repeat("a",64),Scope:"declared_uce_targets"}
 size:=1
 for i:=0;i<64;i++{
  proof.Files=append(proof.Files,ucePostFile{Path:fmt.Sprintf("dir/%03d.go",i),Action:"modify",
   Before:uceTargetState{Kind:"file",Size:&size,SHA256:strings.Repeat("b",64)},
   After:uceTargetState{Kind:"file",Size:&size,SHA256:strings.Repeat("c",64)}})
 }
 evidence:=map[string]any{"status":"PASS","stdout_tail":strings.Repeat("x",1400)}
 attachUCEPostStateSummary(evidence,proof)
 raw,ok:=agentBoundPatchFeedback(evidence)
 if !ok||len(raw)>agentPatchFeedbackLimit{t.Fatal("feedback exceeds budget")}
 var got map[string]any
 if json.Unmarshal(raw,&got)!=nil||got["uce_post_state_verified"]!=true||got["uce_post_state_local_only"]!=true||got["uce_post_state_file_count"]!=float64(64)||got["uce_post_state"]!=nil{t.Fatalf("incorrect proof summary: %v",got)}
 if len(proof.Files)!=64{t.Fatal("local proof was truncated")}
}
