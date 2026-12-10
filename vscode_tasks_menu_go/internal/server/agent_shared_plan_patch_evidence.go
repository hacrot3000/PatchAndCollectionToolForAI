package server

import (
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

const sharedPlanPatchArchiveLimit=64

type verifiedSharedPlanPatch struct{
 owner,workspace,project,conversation string
 revision uint64
 proof agentchat.TaskPlanEvidence
}
func(v verifiedSharedPlanPatch) forSession(x agentchat.Session)(agentchat.TaskPlanEvidence,error){
 if x.Owner!=v.owner||x.Workspace!=v.workspace||x.ProjectID!=v.project||x.ID!=v.conversation||x.Revision!=v.revision{
  return agentchat.TaskPlanEvidence{},errors.New("shared Patch proof journal scope changed")
 }
 return v.proof,nil
}

// No first-match or successful-only lookup. A repeated provider call ID,
// even one in a failed or archived record, makes an unqualified reference
// ambiguous. Scan a bounded number of authenticated archive segments or
// fail closed; do not read project-owned raw History.
func uniqueSharedPlanPatchCall(store *agentchat.Store,x agentchat.Session,ref string)(agentchat.ToolCallRecord,error){
 var match agentchat.ToolCallRecord
 if ref==""||len(ref)>256||strings.TrimSpace(ref)!=ref||strings.HasPrefix(ref,"run:")||strings.ContainsAny(ref,"\r\n\x00"){
  return match,errors.New("exact unqualified Patch call required")
 }
 if x.PatchArchiveParts>sharedPlanPatchArchiveLimit{return match,errors.New("Patch archive evidence scan limit exceeded")}
 found:=false
 visit:=func(c agentchat.ToolCallRecord)error{
  if c.CallID!=ref{return nil}
  if found{return errors.New("ambiguous Patch evidence call ID")}
  match=c;found=true;return nil
 }
 for _,c:=range x.ToolCalls{if e:=visit(c);e!=nil{return match,e}}
 for part:=x.PatchArchiveParts;part>0;part--{
  if store==nil{return match,errors.New("Patch archive unavailable")}
  entries,e:=store.ArchivedPatchHistory(x.ID,x.Owner,part);if e!=nil{return match,e}
  for _,entry:=range entries{if e=visit(entry.Call);e!=nil{return match,e}}
 }
 if !found{return match,errors.New("Patch evidence call unavailable")}
 return match,nil
}
func(s *Server) resolveSharedPlanPatch(store *agentchat.Store,x agentchat.Session,ref,note string,automatic bool)(verifiedSharedPlanPatch,error){
 var out verifiedSharedPlanPatch
 if !s.Config.SharedServerEnabled||x.Archived||x.Workspace!=s.agentOwnerWorkspace(){return out,errors.New("shared Patch proof scope mismatch")}
 native,e:=patchtool.ReadProjectIdentity(s.Workspace)
 if e!=nil||native.ID==""||native.ID!=x.ProjectID{return out,errors.New("native project identity mismatch")}
 call,e:=uniqueSharedPlanPatchCall(store,x,ref)
 if e!=nil{return out,e}
 if call.Status!="done"||!call.FeedbackSent||call.FeedbackStatus!="acknowledged"{return out,errors.New("acknowledged native PASS required")}
 if e=s.verifySharedRunNativeFinal(x,call);e!=nil{return out,e}
 intent,final,ok:=s.boundSharedAgentFinal(x.Owner,x.ID,call)
 if !ok||final.Status!="done"{return out,errors.New("private final PASS unavailable")}
 // Compact provider feedback is not the native proof; use the verified
 // immutable final result for the existing narrow PASS validator.
 call.Result=final.Result
 scoped:=agentchat.Session{ProjectID:x.ProjectID,ToolCalls:[]agentchat.ToolCallRecord{call}}
 var proof agentchat.TaskPlanEvidence
 if automatic{proof,e=agentchat.VerifyTaskAutoCheck(scoped,&agentchat.TaskAutoCheck{Kind:"patch_pass",CallID:ref})}else{proof,e=agentchat.VerifyTaskPlanEvidence(scoped,"patch",ref,note)}
 if e!=nil{return out,e}
 raw,_:=json.Marshal([]string{"shared-plan-patch-v1",intent.Scope,x.Owner,x.ID,x.ProjectID,intent.NativeID,final.RunID,sharedAgentHistoryFinalSHA(final),proof.Digest})
 sum:=sha256.Sum256(raw);proof.Digest=hex.EncodeToString(sum[:])
 return verifiedSharedPlanPatch{x.Owner,x.Workspace,x.ProjectID,x.ID,x.Revision,proof},nil
}
