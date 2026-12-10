package server

import (
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "io"
 "os"
 "path/filepath"
 "strings"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
 "bletonfc/vscode_tasks_menu/internal/session"
)

// Supplemental immutable projection, never an execution grant or a
// replacement for the final broker observation.
type sharedAgentHistoryDetails struct {
 RunID string `json:"run_id"`
 Status string `json:"status"`
 FinishedAt time.Time `json:"finished_at"`
 Stage string `json:"stage,omitempty"`
 Diagnosis string `json:"diagnosis_kind,omitempty"`
 Reason string `json:"failure_reason,omitempty"`
 Excerpt string `json:"diagnostic_excerpt,omitempty"`
 PartialModification *bool `json:"partial_modification_detected,omitempty"`
 BatchRolledBack bool `json:"batch_rolled_back,omitempty"`
 Requeued bool `json:"requeued,omitempty"`
}
type sharedAgentHistory struct {
 Version int
 Intent sharedAgentPatchIntent
 FinalSHA256 string
 Details sharedAgentHistoryDetails
}
func(s *Server) boundSharedAgentFinal(owner,id string,c agentchat.ToolCallRecord)(sharedAgentPatchIntent,sharedAgentPatchFinal,bool){
 i,ok:=s.readSharedAgentPatchIntent(c.PatchSessionID)
 if !ok||!i.matches(owner,id,c){return i,sharedAgentPatchFinal{},false}
 f,ok:=s.readSharedAgentPatchFinal(i)
 if !ok||(c.RunID!=""&&c.RunID!=f.RunID)||
 ((c.Status=="done"||c.Status=="error")&&(c.Status!=f.Status||c.RunID!=f.RunID)){return i,f,false}
 // The immutable final receipt is authoritative; the journal may have
 // compacted its native JSON for provider feedback.
 return i,f,true
}
func sharedAgentHistoryFinalSHA(f sharedAgentPatchFinal)string{
 raw,_:=json.Marshal(f)
 h:=sha256.Sum256(raw)
 return hex.EncodeToString(h[:])
}
func(f sharedAgentHistory) valid(i sharedAgentPatchIntent,final sharedAgentPatchFinal)bool{
 var result struct{Status string `json:"status"`}
 return final.valid(i)&&json.Unmarshal([]byte(final.Result),&result)==nil&&
 f.Version==1&&f.Intent==i&&f.FinalSHA256==sharedAgentHistoryFinalSHA(final)&&
 f.Details.RunID==final.RunID&&f.Details.Status==result.Status&&!f.Details.FinishedAt.IsZero()
}
func(s *Server) readSharedAgentHistory(i sharedAgentPatchIntent,final sharedAgentPatchFinal)(sharedAgentHistory,bool){
 var f sharedAgentHistory
 path,scope,e:=s.sharedAgentPatchIntentPath(i.NativeID,false)
 if e!=nil||scope!=i.Scope{return f,false}
 path+=".history.json"
 st,e:=os.Lstat(path);if e!=nil||!st.Mode().IsRegular()||st.Mode().Perm()&0077!=0||st.Size()<1||st.Size()>32768{return f,false}
 handle,e:=os.Open(path);if e!=nil{return f,false};defer handle.Close()
 opened,e:=handle.Stat();if e!=nil||!os.SameFile(st,opened)||opened.Size()!=st.Size(){return f,false}
 data,e:=io.ReadAll(io.LimitReader(handle,32769))
 if e!=nil||int64(len(data))!=st.Size()||json.Unmarshal(data,&f)!=nil||!f.valid(i,final){return sharedAgentHistory{},false}
 return f,true
}

// A native History report alone never establishes execution. Only enrich an
// existing durable final receipt with one exact, digest-bound PATCH row.
func(s *Server) captureSharedAgentHistory(i sharedAgentPatchIntent,final sharedAgentPatchFinal)bool{
 if !s.Config.SharedServerEnabled||!final.valid(i)||!agentFailureRunID.MatchString(final.RunID){return false}
 _,historyExists:=s.readSharedAgentHistory(i,final)
 if historyExists{
  if _,ok:=s.readSharedAgentArtifacts(i,final);ok{return true}
 }
 stored,ok:=s.readSharedAgentPatchFinal(i);if !ok||sharedAgentHistoryFinalSHA(stored)!=sharedAgentHistoryFinalSHA(final){return false}
 var result struct{Status string `json:"status"`;RC *int `json:"rc"`}
 if json.Unmarshal([]byte(final.Result),&result)!=nil||result.RC==nil{return false}
 project,e:=patchtool.ReadProjectIdentity(s.Workspace);if e!=nil||project.ID==""{return false}
 evidenceRoot:=s.Workspace
 if agentPrivatePackageRuntimeName(filepath.Base(i.QueuePath)){
  evidenceRoot,e=session.PrivateNativeRuntimeDir(i.Workspace,string(i.ProjectID),string(i.UserID),filepath.Base(i.QueuePath),false)
  if e!=nil{return false}
 }
 dir:=evidenceRoot
 for _,part:=range []string{"artifacts","patch_tool","history"}{
  dir=filepath.Join(dir,part)
  st,e:=os.Lstat(dir);if e!=nil||!st.IsDir(){return false}
 }
 handle,e:=os.Open(dir);if e!=nil{return false}
 entries,e:=handle.ReadDir(agentHistoryReconcileMaxEntries+1);handle.Close()
 if (e!=nil&&e!=io.EOF)||len(entries)>agentHistoryReconcileMaxEntries{return false}
 filename:=""
 for _,entry:=range entries{
  if entry.Name()==final.RunID+".json"||strings.HasSuffix(entry.Name(),"_"+final.RunID+".json"){
   if filename!=""||!entry.Type().IsRegular(){return false}
   filename=entry.Name()
  }
 }
 if filename==""{return false}
 raw,e:=agentFailureReadFile(evidenceRoot,"artifacts/patch_tool/history/"+filename,agentFailureHistoryLimit)
 if e!=nil{return false}
 var report agentFailureHistoryReport
 name:=filepath.Base(i.QueuePath)
 if json.Unmarshal(raw,&report)!=nil||report.Format!="python-patch-tool-last-run"||report.Version!=2||
 report.Project!=project||report.RunID!=final.RunID||len(report.Selected)!=1||report.Selected[0]!=name||
 len(report.Results)!=1||len(report.ExecutionOrder)>1{return false}
 if len(report.ExecutionOrder)==1&&report.ExecutionOrder[0]!=name{return false}
 if len(report.ExecutionOrder)==0&&result.Status!="PREFLIGHT_FAIL"{return false}
 row:=report.Results[0]
 var patch agentFailurePatchResult
 if row.Name!=name||row.Kind!="PATCH"||row.Status!=result.Status||row.RC==nil||*row.RC!=*result.RC||
 json.Unmarshal(row.PatchResult,&patch)!=nil||patch.SHA256!=i.SHA256{return false}
 finished,e:=time.Parse(time.RFC3339Nano,report.FinishedAt);if e!=nil{return false}
 // Separate projection; failure to capture supplemental artifacts cannot
 // invalidate the already proven terminal result or History.
 s.captureSharedAgentArtifacts(i,final,row,project)
 if historyExists{return true}
 diagnosis:=row.DiagnosisKind;if diagnosis==""{diagnosis=row.Diagnosis.Kind};if diagnosis==""{diagnosis=patch.Diagnosis.Kind}
 reason:=row.Reason;if reason==""{reason=row.Diagnosis.Message};if reason==""{reason=patch.Diagnosis.Message}
 f:=sharedAgentHistory{Version:1,Intent:i,FinalSHA256:sharedAgentHistoryFinalSHA(final),Details:sharedAgentHistoryDetails{
 RunID:final.RunID,Status:result.Status,FinishedAt:finished,Stage:scrubAIContext(patch.Stage,80),
 Diagnosis:scrubAIContext(diagnosis,128),Reason:scrubAIContext(reason,600),Excerpt:agentPatchLogExcerpt(row.OutputTail,700),
 PartialModification:patch.Partial.Detected,BatchRolledBack:row.BatchRolledBack,Requeued:row.RequeuedAs!="",
 }}
 path,scope,e:=s.sharedAgentPatchIntentPath(i.NativeID,false);if e!=nil||scope!=i.Scope{return false}
 data,e:=json.Marshal(f);if e!=nil||len(data)>32768{return false}
 tmp,e:=os.CreateTemp(filepath.Dir(path),".native-history-");if e!=nil{return false}
 defer os.Remove(tmp.Name())
 if _,e=tmp.Write(data);e!=nil{tmp.Close();return false}
 if e=tmp.Sync();e!=nil{tmp.Close();return false}
 if e=tmp.Close();e!=nil{return false}
 if e=os.Link(tmp.Name(),path+".history.json");e!=nil{_,ok:=s.readSharedAgentHistory(i,final);return ok}
 parent,e:=os.Open(filepath.Dir(path));if e!=nil{return false}
 e=parent.Sync();parent.Close();return e==nil
}
