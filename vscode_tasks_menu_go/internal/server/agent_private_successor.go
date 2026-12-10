package server

import (
 "archive/zip"
 "bytes"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/session"
)

// A fresh approved successor may supersede only its own explicitly named,
// retired predecessor. This server-owned sidecar is written before the
// executable copy exists and is never read from the proposal archive.
func(s *Server) preparePrivateSuccessorBinding(x agentchat.Session,c agentchat.ToolCallRecord,data []byte,dir,project,owner string)error{
 reader,e:=zip.NewReader(bytes.NewReader(data),int64(len(data)));if e!=nil{return e}
 var raw []byte
 for _,member:=range reader.File{
  if member.Name!="PATCH_TOOL_MANIFEST.json"{continue}
  if raw!=nil||member.UncompressedSize64>2<<20{return errors.New("ambiguous private successor manifest")}
  f,e:=member.Open();if e!=nil{return e}
  raw,e=io.ReadAll(io.LimitReader(f,(2<<20)+1));f.Close()
  if e!=nil||len(raw)>2<<20{return errors.New("private successor manifest unavailable")}
 }
 if raw==nil{return errors.New("private successor manifest missing")}
 var manifest struct{Batch struct{Previous *struct{
  File string `json:"patch_file"`
  Action string `json:"action"`
  Reason string `json:"reason"`
 } `json:"previous_failure"`} `json:"batch"`}
 if json.Unmarshal(raw,&manifest)!=nil{return errors.New("invalid private successor manifest")}
 prev:=manifest.Batch.Previous
 if prev==nil||!isAgentPrivateQueueName(prev.File){return nil}
 if prev.Action!="delete"||strings.TrimSpace(prev.Reason)==""||!agentPrivatePackageRuntimeName(prev.File){return errors.New("private predecessor requires explicit retired v3 package declaration")}
 var prior *agentchat.ToolCallRecord
 for n:=range x.ToolCalls{
  old:=&x.ToolCalls[n]
  if old.QueuePath!="patchs/"+prev.File{continue}
  if prior!=nil{return errors.New("ambiguous private predecessor")}
  prior=old
 }
 if prior==nil||prior.CallID==c.CallID||prior.Status!="error"||prior.RunID==""{return errors.New("private predecessor not verified in this conversation")}
 i,f,ok:=s.boundSharedAgentFinal(x.Owner,x.ID,*prior)
 if !ok||f.Status!="error"||i.Owner!=x.Owner||string(i.ProjectID)!=project||string(i.UserID)!=owner{return errors.New("private predecessor evidence mismatch")}
 if _,_,e=s.readAgentPrivatePackage(agentPrivateQueueOrigin{x.Owner,x.ID},*prior);e!=nil{return e}
 if session.PrivateNativeRetirementState(i.Workspace,project,owner,prev.File,i.SHA256,i.Size)!="retired"{return errors.New("archive failed private input before approving successor")}
 raw,e=json.Marshal(map[string]any{"version":1,"successor_name":filepath.Base(c.QueuePath),"successor_sha256":c.PackageSHA256,
 "predecessor_name":prev.File,"predecessor_sha256":i.SHA256,"predecessor_run_id":f.RunID})
 if e!=nil||len(raw)>4096{return errors.New("private successor binding unavailable")}
 file,e:=os.OpenFile(filepath.Join(dir,"successor.json"),os.O_WRONLY|os.O_CREATE|os.O_EXCL,0600)
 if e!=nil{return e}
 if _,e=file.Write(raw);e!=nil{file.Close();return e}
 if e=file.Sync();e!=nil{file.Close();return e}
 if e=file.Close();e!=nil{return e}
 parent,e:=os.Open(dir);if e!=nil{return e}
 e=parent.Sync();parent.Close();return e
}
