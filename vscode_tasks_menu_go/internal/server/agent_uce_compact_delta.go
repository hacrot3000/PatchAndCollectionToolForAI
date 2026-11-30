package server

import (
 "fmt"

 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

// Only called after the existing exact native History/post-package proof.
// Aggregate counts over verified targets. Missing base or exhausted diff
// budget increments unknown, never silently supplies zero changes.
func agentUCEVerifiedDelta(reg *uce.Registry,scope uce.RegistryScope,proof *ucePostState,ops map[string]ucePostOp)string{
 if reg==nil||proof==nil||len(proof.Files)==0||len(proof.Files)>64{return ""}
 total,known,added,removed:=len(proof.Files),0,0,0
 budget:=8<<20
 for _,row:=range proof.Files{
  op,ok:=ops[row.Path];if !ok{continue}
  var before,after []byte
  if row.Action=="modify"||row.Action=="delete"{
   if row.Before.Size==nil||*row.Before.Size<0||*row.Before.Size>uce.MaxCompactDeltaBytes||*row.Before.Size>budget{continue}
   before,ok=reg.DeliveredDeltaBase(scope,row.Path,row.Before.SHA256,*row.Before.Size)
   if !ok{continue}
   budget-=len(before)
  }else if row.Action!="create"{continue}
  if row.Action!="delete"{
   if op.Content==nil||len(*op.Content)>budget||len(*op.Content)>uce.MaxCompactDeltaBytes{continue}
   after=[]byte(*op.Content);budget-=len(after)
  }
  count,ok:=uce.ExactCompactDelta(before,after);if !ok{continue}
  known++;added+=count.Added;removed+=count.Removed
 }
 return fmt.Sprintf("native targets=%d counted=%d unknown=%d rows +%d -%d (counted targets only; tests separate)",total,known,total-known,added,removed)
}
