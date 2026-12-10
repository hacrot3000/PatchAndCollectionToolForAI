package server

import (
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "net/http"
 "os"
 "path/filepath"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/identity"
 "bletonfc/vscode_tasks_menu/internal/session"
 "bletonfc/vscode_tasks_menu/internal/tasks"
)

const privateTaskHistoryVersion=2
const privateTaskLogLimit=2<<20

type privateTaskHistoryEntry struct{
 Record taskRunRecord `json:"record"`
 LogSHA256 string `json:"log_sha256"`
}
type privateTaskHistory struct{
 Version int `json:"version"`
 Scope string `json:"scope"`
 Owner string `json:"owner"`
 Project string `json:"project"`
 Runs []privateTaskHistoryEntry `json:"runs"`
}
type privateTaskLog struct{
 Version int `json:"version"`
 Scope string `json:"scope"`
 SessionID string `json:"session_id"`
 Output []byte `json:"output"`
}
func privateTaskDigest(raw []byte)string{sum:=sha256.Sum256(raw);return hex.EncodeToString(sum[:])}
func privateTaskRunID(sessionID string)string{return "run-"+privateTaskDigest([]byte(sessionID))}
func privateTaskEntryValid(h privateTaskHistory,e privateTaskHistoryEntry)bool{
 r:=e.Record
 return r.SessionID!=""&&len(r.SessionID)<=256&&r.ID==privateTaskRunID(r.SessionID)&&r.TaskID>0&&
 r.OwnerUserID!=""&&h.Owner=="user:"+r.OwnerUserID&&r.ProjectID==h.Project&&
 (r.Status=="PASS"||r.Status=="FAIL"||r.Status=="STOPPED"||r.Status=="EXITED")&&
 r.LogBytes>=0&&r.LogBytes<=maxTaskRunLogBytes&&len(e.LogSHA256)==64&&strings.Trim(e.LogSHA256,"0123456789abcdef")==""
}

// Owner and RBAC project come from an exact live browser login, never from
// the query, record request or a project-owned JSON history row.
func(s *Server) privateTaskPrincipal(r *http.Request,write bool)(identity.Principal,bool){
 b,ok:=r.Context().Value(agentBrowserSessionContextKey{}).(agentBrowserSessionBinding)
 if !ok{return identity.Principal{},false}
 p,ok:=s.sharedSocketPrincipal(r.Context(),b)
 if !ok||p.UserID==""||p.ProjectID==""||p.UserID!=b.userID||p.ProjectID!=b.projectID||!p.Allowed(identity.PermissionTasksView){return identity.Principal{},false}
 if write&&!p.Allowed(identity.PermissionTasksRun){return identity.Principal{},false}
 return p,true
}
func(s *Server) privateTaskHistoryDirectory(p identity.Principal,create bool)(string,privateTaskHistory,error){
 h:=privateTaskHistory{Version:privateTaskHistoryVersion,Owner:"user:"+string(p.UserID),Project:string(p.ProjectID),Runs:[]privateTaskHistoryEntry{}}
 if !s.Config.SharedServerEnabled||p.UserID==""||p.ProjectID==""{return "",h,errors.New("private Task owner unavailable")}
 project,e:=s.agentSharedIdentityProjectID()
 if e!=nil||project!=h.Project{return "",h,errors.New("private Task project mismatch")}
 h.Scope,e=s.agentArtifactOwnerScope(h.Owner);if e!=nil{return "",h,e}
 private,e:=aiPrivatePath(s.agentOwnerWorkspace());if e!=nil{return "",h,e}
 base:=filepath.Dir(private)
 if create{if e=os.MkdirAll(base,0700);e!=nil{return "",h,e}}
 base,e=filepath.EvalSymlinks(base);if e!=nil{return "",h,e}
 base,e=filepath.Abs(base);if e!=nil{return "",h,e}
 root,e:=filepath.EvalSymlinks(s.Workspace);if e!=nil{return "",h,e}
 root,e=filepath.Abs(root);if e!=nil{return "",h,e}
 rel,e:=filepath.Rel(root,base)
 if e!=nil||rel=="."||(rel!=".."&&!strings.HasPrefix(rel,".."+string(os.PathSeparator))){return "",h,errors.New("private Task store inside workspace")}
 dir:=filepath.Join(base,"task-history-v2-"+privateTaskDigest([]byte(h.Scope)))
 for _,folder:=range []string{base,dir}{
  if create&&folder==dir{if e=os.Mkdir(folder,0700);e!=nil&&!os.IsExist(e){return "",h,e}}
  st,e:=os.Lstat(folder);if e!=nil{return "",h,e}
  if !st.IsDir()||st.Mode().Perm()&0077!=0{return "",h,errors.New("unsafe private Task directory")}
 }
 return dir,h,nil
}
func readPrivateTaskHistory(dir string,expected privateTaskHistory)(privateTaskHistory,error){
 raw,e:=readPinnedTaskReceiptFile(filepath.Join(dir,"history.json"),maxTaskRunHistoryBytes)
 if os.IsNotExist(e){return expected,nil}
 if e!=nil{return expected,e}
 var h privateTaskHistory
 if json.Unmarshal(raw,&h)!=nil||h.Version!=expected.Version||h.Scope!=expected.Scope||h.Owner!=expected.Owner||h.Project!=expected.Project||len(h.Runs)>maxTaskRunHistory{return expected,errors.New("invalid private Task history")}
 seen:=map[string]bool{}
 for _,entry:=range h.Runs{
  if !privateTaskEntryValid(h,entry)||seen[entry.Record.ID]{return expected,errors.New("invalid private Task history entry")}
  seen[entry.Record.ID]=true
 }
 return h,nil
}
func writePrivateTaskFile(dir,name string,raw []byte,immutable bool)error{
 target:=filepath.Join(dir,name)
 f,e:=os.CreateTemp(dir,".task-history-*.tmp");if e!=nil{return e}
 defer os.Remove(f.Name())
 if _,e=f.Write(raw);e!=nil{f.Close();return e}
 if e=f.Sync();e!=nil{f.Close();return e}
 if e=f.Close();e!=nil{return e}
 if immutable{e=os.Link(f.Name(),target)}else{e=os.Rename(f.Name(),target)}
 if e!=nil{return e}
 d,e:=os.Open(dir);if e!=nil{return e}
 defer d.Close();return d.Sync()
}
func readPrivateTaskLog(dir string,h privateTaskHistory,entry privateTaskHistoryEntry)([]byte,error){
 if !privateTaskEntryValid(h,entry){return nil,errors.New("invalid Task history log identity")}
 raw,e:=readPinnedTaskReceiptFile(filepath.Join(dir,entry.Record.ID+".log.json"),privateTaskLogLimit)
 if e!=nil{return nil,e}
 var log privateTaskLog
 if json.Unmarshal(raw,&log)!=nil||log.Version!=h.Version||log.Scope!=h.Scope||log.SessionID!=entry.Record.SessionID||
 len(log.Output)!=entry.Record.LogBytes||privateTaskDigest(log.Output)!=entry.LogSHA256{return nil,errors.New("private Task log verification failed")}
 return log.Output,nil
}
func samePrivateTaskMetadata(a,b session.Metadata)bool{
 return a.ID==b.ID&&a.Kind==b.Kind&&a.TaskID==b.TaskID&&a.OwnerUserID==b.OwnerUserID&&a.ProjectID==b.ProjectID&&
 a.Cwd==b.Cwd&&a.CommandSHA256==b.CommandSHA256&&a.Status==b.Status&&a.StartedAt==b.StartedAt&&a.EndedAt==b.EndedAt&&
 a.OutputBytes==b.OutputBytes&&a.RetainedBytes==b.RetainedBytes&&
 ((a.ExitCode==nil&&b.ExitCode==nil)||(a.ExitCode!=nil&&b.ExitCode!=nil&&*a.ExitCode==*b.ExitCode))
}
func(s *Server) recordPrivateTaskRun(r *http.Request,req taskRunRecordRequest)(taskRunRecord,error){
 var empty taskRunRecord
 p,ok:=s.privateTaskPrincipal(r,true);if !ok{return empty,errors.New("task run is not visible")}
 capability,ok:=s.Sessions.(session.OwnershipCapability)
 if !ok||!capability.SupportsSessionOwnership(){return empty,errors.New("owned native Task service unavailable")}
 ref:=strings.TrimSpace(req.SessionID)
 if ref==""||len(ref)>256{return empty,errors.New("task run is not visible")}
 meta,ok:=s.Sessions.Metadata(ref)
 if !ok||meta.ID!=ref||meta.Kind!=tasks.SessionKindTask||meta.OwnerUserID!=string(p.UserID)||meta.ProjectID!=string(p.ProjectID)||meta.TaskID<1{return empty,errors.New("task run is not visible")}
 if (meta.Status!="exited"&&meta.Status!="stopped")||meta.EndedAt==""{return empty,errors.New("task run is still active")}
 s.taskRunHistoryMu.Lock();defer s.taskRunHistoryMu.Unlock()
 dir,scope,e:=s.privateTaskHistoryDirectory(p,true);if e!=nil{return empty,errors.New("private Task history unavailable")}
 release,e:=acquirePrivateTaskHistoryLock(dir);if e!=nil{return empty,errors.New("private Task history busy")};defer release()
 check:=func()bool{fresh,ok:=s.privateTaskPrincipal(r,true);return ok&&fresh.UserID==p.UserID&&fresh.ProjectID==p.ProjectID}
 if !check(){return empty,errors.New("task run is not visible")}
 h,e:=readPrivateTaskHistory(dir,scope);if e!=nil{return empty,errors.New("private Task history unavailable")}
 id:=privateTaskRunID(ref)
 for _,old:=range h.Runs{
  if old.Record.ID==id{
   if _,e:=readPrivateTaskLog(dir,h,old);e!=nil{return empty,errors.New("private Task log unavailable")}
   return old.Record,nil
  }
 }
 // Browser log is deliberately ignored. Only retained native output from
 // the exact owner-bound terminal session may be published.
 output,_,cancel,e:=s.Sessions.Subscribe(ref);if e!=nil{return empty,errors.New("native Task output unavailable")}
 if cancel!=nil{cancel()}
 fresh,exists:=s.Sessions.Metadata(ref)
 if !exists||!samePrivateTaskMetadata(meta,fresh)||int64(len(output))!=meta.RetainedBytes||meta.OutputBytes<meta.RetainedBytes{return empty,errors.New("native Task output changed")}
 truncated:=meta.OutputBytes>int64(len(output))||len(output)>maxTaskRunLogBytes
 if len(output)>maxTaskRunLogBytes{output=output[len(output)-maxTaskRunLogBytes:]}
 if !check(){return empty,errors.New("task run is not visible")}
 item:=normalizeTaskRunRecord(taskRunRecord{ID:id,SessionID:meta.ID,TaskID:meta.TaskID,Label:meta.Label,Status:taskRunStatus(meta),ExitCode:meta.ExitCode,
  StartedAt:meta.StartedAt,EndedAt:meta.EndedAt,Duration:taskRunDuration(meta),GitCommit:taskRunGitCommit(r.Context(),s,meta.Cwd),
  Cwd:meta.Cwd,CommandPreview:meta.CommandPreview,CommandSHA256:meta.CommandSHA256,TargetType:meta.TargetType,TargetProfileID:meta.TargetProfileID,
  ProjectProfileID:req.ProjectProfileID,OwnerUserID:meta.OwnerUserID,ProjectID:meta.ProjectID,LogBytes:len(output),LogTruncated:truncated})
 if !check(){return empty,errors.New("task run is not visible")}
 item.VerifiedReceipt=s.recordTaskReceiptBestEffort(meta)
 entry:=privateTaskHistoryEntry{Record:item,LogSHA256:privateTaskDigest(output)}
 if !privateTaskEntryValid(h,entry){return empty,errors.New("invalid native Task history record")}
 payload,e:=json.Marshal(privateTaskLog{Version:h.Version,Scope:h.Scope,SessionID:ref,Output:output})
 if e!=nil||len(payload)>privateTaskLogLimit{return empty,errors.New("private Task log too large")}
 // An interrupted publication may leave an orphan. Reuse only the same
 // verified bytes, never replace a durable log with new data.
 if e=writePrivateTaskFile(dir,id+".log.json",payload,true);e!=nil{
  if !os.IsExist(e){return empty,errors.New("private Task log publication failed")}
  if _,e=readPrivateTaskLog(dir,h,entry);e!=nil{return empty,errors.New("private Task log conflict")}
 }
 next:=append([]privateTaskHistoryEntry{entry},h.Runs...)
 evicted:=[]privateTaskHistoryEntry{}
 if len(next)>maxTaskRunHistory{evicted=next[maxTaskRunHistory:];next=next[:maxTaskRunHistory]}
 h.Runs=next
 raw,e:=json.Marshal(h);if e!=nil||len(raw)>maxTaskRunHistoryBytes{return empty,errors.New("private Task history size limit")}
 if !check(){return empty,errors.New("task run is not visible")}
 if e=writePrivateTaskFile(dir,"history.json",raw,false);e!=nil{return empty,errors.New("private Task history publication failed")}
 // Prune only the exact verified former indexed log, after the new
 // durable index is committed. Never delete signed completion receipts.
 for _,old:=range evicted{
  if !check(){break}
  if _,e:=readPrivateTaskLog(dir,h,old);e==nil{_ =os.Remove(filepath.Join(dir,old.Record.ID+".log.json"))}
 }
 if !check(){return empty,errors.New("task run is not visible")}
 return item,nil
}
func(s *Server) privateTaskHistoryGET(w http.ResponseWriter,r *http.Request,log bool){
 if r.Method!=http.MethodGet{http.Error(w,"method not allowed",405);return}
 p,ok:=s.privateTaskPrincipal(r,false);if !ok{http.Error(w,"task run is not visible",403);return}
 s.taskRunHistoryMu.Lock();defer s.taskRunHistoryMu.Unlock()
 dir,scope,e:=s.privateTaskHistoryDirectory(p,false)
 id:=strings.TrimSpace(r.URL.Query().Get("id"))
 w.Header().Set("Cache-Control","no-store")
 if os.IsNotExist(e){
  if id!=""||log{http.NotFound(w,r);return}
  writeJSON(w,200,map[string]any{"version":2,"runs":[]taskRunRecord{},"scope":"owner"});return
 }
 if e!=nil{http.Error(w,"private Task history unavailable",503);return}
 release,e:=acquirePrivateTaskHistoryLock(dir);if e!=nil{http.Error(w,"private Task history busy",409);return};defer release()
 h,e:=readPrivateTaskHistory(dir,scope);if e!=nil{http.Error(w,"private Task history unavailable",503);return}
 check:=func()bool{fresh,ok:=s.privateTaskPrincipal(r,false);return ok&&fresh.UserID==p.UserID&&fresh.ProjectID==p.ProjectID}
 if id==""&&!log{
  out:=make([]taskRunRecord,0,len(h.Runs));for _,v:=range h.Runs{out=append(out,v.Record)}
  if !check(){http.Error(w,"task run is not visible",403);return}
  writeJSON(w,200,map[string]any{"version":2,"runs":out,"scope":"owner"});return
 }
 for _,v:=range h.Runs{
  if v.Record.ID!=id{continue}
  if !log{
   if !check(){http.Error(w,"task run is not visible",403);return}
   writeJSON(w,200,v.Record);return
  }
  raw,e:=readPrivateTaskLog(dir,h,v);if e!=nil{http.NotFound(w,r);return}
  if !check(){http.Error(w,"task run is not visible",403);return}
  w.Header().Set("Content-Type","text/plain; charset=utf-8")
  w.Header().Set("X-Content-Type-Options","nosniff")
  if r.URL.Query().Get("download")=="1"{w.Header().Set("Content-Disposition",fmt.Sprintf("attachment; filename=%q",v.Record.ID+".log"))}
  w.WriteHeader(200);_,_=w.Write(raw);return
 }
 http.NotFound(w,r)
}
