package server

import (
 "encoding/json"
 "fmt"
 "io"
 "os"
 "path"
 "path/filepath"
 "strings"
 "unicode/utf8"

 "bletonfc/vscode_tasks_menu/internal/patchtool"
 "bletonfc/vscode_tasks_menu/internal/session"
)

const sharedAgentArtifactLimit=128<<10

type sharedAgentArtifactCommand struct {
 Index int `json:"index"`
 Stage string `json:"stage"`
 Status string `json:"status"`
 RC *int `json:"rc,omitempty"`
 TimedOut bool `json:"timed_out,omitempty"`
 Excerpt string `json:"excerpt"`
}
type sharedAgentArtifactDetails struct {
 RunID string `json:"run_id"`
 FailureHandoffVerified bool `json:"failure_handoff_verified"`
 CommandLogs []sharedAgentArtifactCommand `json:"command_logs,omitempty"`
}
type sharedAgentArtifacts struct {
 Version int
 Intent sharedAgentPatchIntent
 FinalSHA256 string
 Details sharedAgentArtifactDetails
}
func(f sharedAgentArtifacts)valid(i sharedAgentPatchIntent,final sharedAgentPatchFinal)bool{
 if !final.valid(i)||f.Version!=1||f.Intent!=i||f.FinalSHA256!=sharedAgentHistoryFinalSHA(final)||
 f.Details.RunID!=final.RunID||len(f.Details.CommandLogs)>24{return false}
 if f.Details.FailureHandoffVerified&&final.Status!="error"{return false}
 seen:=map[int]bool{}
 for _,c:=range f.Details.CommandLogs{
  if c.Index<1||c.Index>64||seen[c.Index]||len(c.Excerpt)>8192{return false}
  seen[c.Index]=true
 }
 return len(f.Details.CommandLogs)>0||f.Details.FailureHandoffVerified
}
func(s *Server) readSharedAgentArtifacts(i sharedAgentPatchIntent,final sharedAgentPatchFinal)(sharedAgentArtifacts,bool){
 var f sharedAgentArtifacts
 filename,scope,e:=s.sharedAgentPatchIntentPath(i.NativeID,false)
 if e!=nil||scope!=i.Scope{return f,false}
 filename+=".artifacts.json"
 st,e:=os.Lstat(filename)
 if e!=nil||!st.Mode().IsRegular()||st.Mode().Perm()&0077!=0||st.Size()<1||st.Size()>sharedAgentArtifactLimit{return f,false}
 h,e:=os.Open(filename);if e!=nil{return f,false};defer h.Close()
 opened,e:=h.Stat();if e!=nil||!os.SameFile(st,opened)||opened.Size()!=st.Size(){return f,false}
 raw,e:=io.ReadAll(io.LimitReader(h,sharedAgentArtifactLimit+1))
 if e!=nil||int64(len(raw))!=st.Size()||json.Unmarshal(raw,&f)!=nil||!f.valid(i,final){return sharedAgentArtifacts{},false}
 return f,true
}

type sharedAgentLogCandidate struct{
 Index int `json:"index"`
 Stage string `json:"stage"`
 Status string `json:"status"`
 RC *int `json:"rc"`
 TimedOut bool `json:"timed_out"`
 LogPath string `json:"log_path"`
}
func sharedAgentSameCommand(a,b sharedAgentLogCandidate)bool{
 return a.Index==b.Index&&a.Stage==b.Stage&&a.Status==b.Status&&a.TimedOut==b.TimedOut&&
 ((a.RC==nil&&b.RC==nil)||(a.RC!=nil&&b.RC!=nil&&*a.RC==*b.RC))
}
func sharedAgentLogPath(run string,item,index int,rel string)bool{
 parts:=strings.Split(rel,"/")
 return len(parts)==8&&parts[0]=="artifacts"&&parts[1]=="patch_tool"&&parts[2]=="runs"&&parts[3]==run&&
 parts[4]=="command_items"&&strings.HasPrefix(parts[5],fmt.Sprintf("%03d_",item))&&parts[6]=="command_logs"&&
 strings.HasPrefix(parts[7],fmt.Sprintf("%03d_",index))&&strings.HasSuffix(parts[7],".log")&&path.Clean(rel)==rel
}

// Called only after the unique History row has been validated against the
// exact durable result. No log path is accepted from the browser. Command
// outcomes must also match the broker/daemon final receipt; paths alone
// do not establish identity. Raw logs and handoff ZIPs stay inaccessible.
func(s *Server) captureSharedAgentArtifacts(i sharedAgentPatchIntent,final sharedAgentPatchFinal,row agentFailureHistoryRow,project patchtool.ProjectIdentity){
 if !final.valid(i)||!agentFailureRunID.MatchString(final.RunID){return}
 if _,ok:=s.readSharedAgentArtifacts(i,final);ok{return}
 evidenceRoot:=s.Workspace
 if agentPrivatePackageRuntimeName(filepath.Base(i.QueuePath)){
  var e error
  evidenceRoot,e=session.PrivateNativeRuntimeDir(i.Workspace,string(i.ProjectID),string(i.UserID),filepath.Base(i.QueuePath),false)
  if e!=nil{return}
 }
 var native struct{Commands []sharedAgentLogCandidate `json:"commands"`}
 var patch struct{Commands []sharedAgentLogCandidate `json:"commands"`}
 if json.Unmarshal([]byte(final.Result),&native)!=nil||json.Unmarshal(row.PatchResult,&patch)!=nil||len(native.Commands)>24||len(patch.Commands)>64{return}
 f:=sharedAgentArtifacts{Version:1,Intent:i,FinalSHA256:sharedAgentHistoryFinalSHA(final),
 Details:sharedAgentArtifactDetails{RunID:final.RunID}}
 if final.Status=="error"&&row.Handoff!=""{
  f.Details.FailureHandoffVerified=safeSharedAgentHandoff(evidenceRoot,row,project)
 }
 byIndex:=map[int]sharedAgentLogCandidate{}
 duplicate:=map[int]bool{}
 for _,cmd:=range patch.Commands{
  if _,ok:=byIndex[cmd.Index];ok{duplicate[cmd.Index]=true}
  byIndex[cmd.Index]=cmd
 }
 seen:=map[int]bool{}
 // Cap aggregate source reads to 6 MiB and stored excerpts to ~48 KiB.
 for _,cmd:=range native.Commands{
  if cmd.Index<1||cmd.Index>64||seen[cmd.Index]||duplicate[cmd.Index]{continue}
  seen[cmd.Index]=true
  candidate,ok:=byIndex[cmd.Index]
  if !ok||!sharedAgentSameCommand(cmd,candidate)||!sharedAgentLogPath(final.RunID,i.Index,cmd.Index,candidate.LogPath){continue}
  switch cmd.Status{case "PASS","FAIL","INTERRUPTED":default:continue}
  raw,e:=agentFailureReadFile(evidenceRoot,candidate.LogPath,256<<10)
  if e!=nil||!utf8.Valid(raw){continue}
  // Existing conservative scrubber plus bounded tail, never raw argv or
  // source ZIP. This is a diagnostic excerpt, not full command proof.
  excerpt:=agentPatchLogExcerpt(string(raw),2000)
  if excerpt==""{continue}
  f.Details.CommandLogs=append(f.Details.CommandLogs,sharedAgentArtifactCommand{Index:cmd.Index,
   Stage:scrubAIContext(cmd.Stage,80),Status:cmd.Status,RC:cmd.RC,TimedOut:cmd.TimedOut,Excerpt:excerpt})
 }
 if !f.valid(i,final){return}
 filename,scope,e:=s.sharedAgentPatchIntentPath(i.NativeID,false);if e!=nil||scope!=i.Scope{return}
 data,e:=json.Marshal(f);if e!=nil||len(data)>sharedAgentArtifactLimit{return}
 tmp,e:=os.CreateTemp(filepath.Dir(filename),".native-artifacts-");if e!=nil{return}
 defer os.Remove(tmp.Name())
 if _,e=tmp.Write(data);e!=nil{tmp.Close();return}
 if e=tmp.Sync();e!=nil{tmp.Close();return}
 if e=tmp.Close();e!=nil{return}
 if e=os.Link(tmp.Name(),filename+".artifacts.json");e!=nil{return}
 if parent,e:=os.Open(filepath.Dir(filename));e==nil{_ = parent.Sync();_ = parent.Close()}
}

// The existing bounded ZIP verifier checks the native summary against the
// precise History row and project. Do not store the ZIP, its path or source
// members in a user-facing artifact.
func safeSharedAgentHandoff(root string,row agentFailureHistoryRow,project patchtool.ProjectIdentity)bool{
 return agentFailureHandoff(root,row,project)==nil
}
