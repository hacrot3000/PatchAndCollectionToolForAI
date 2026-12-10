package server

import (
 "context"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "os"
 "path/filepath"
 "regexp"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/identity"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
 "bletonfc/vscode_tasks_menu/internal/session"
)

const privateTempRetention=7*24*time.Hour
const privateTempScanLimit=4096
const privateTempCleanupLimit=128
const privateTempRuntimeLimit=32

// Only Go CreateTemp names in a known private directory. Never infer
// ownership from a filename in project patchs/, or traverse subdirectories.
var privateVaultTempName=regexp.MustCompile(`^\.package-[0-9]{1,20}$`)
var privateDispatchTempName=regexp.MustCompile(`^\.taskdeck-private-dispatch-[0-9]{1,20}$`)

type privateTempCandidate struct{
 dir,name string
 dirInfo,info os.FileInfo
}
type privateTempInventory struct{
 candidates []privateTempCandidate
 scanned int
 truncated,incomplete bool
}
func(v *privateTempInventory) scan(ctx context.Context,dir string,pattern *regexp.Regexp,cutoff time.Time){
 if ctx.Err()!=nil{v.incomplete=true;return}
 if v.scanned>=privateTempScanLimit||len(v.candidates)>=privateTempCleanupLimit{v.truncated=true;return}
 st,e:=os.Lstat(dir)
 if e!=nil{if !os.IsNotExist(e){v.incomplete=true};return}
 if !st.IsDir()||st.Mode().Perm()&0077!=0{v.incomplete=true;return}
 fd,e:=os.Open(dir);if e!=nil{v.incomplete=true;return}
 defer fd.Close()
 opened,e:=fd.Stat();if e!=nil||!os.SameFile(st,opened){v.incomplete=true;return}
 remaining:=privateTempScanLimit-v.scanned
 entries,e:=fd.ReadDir(remaining+1)
 if e!=nil&&!errors.Is(e,io.EOF){v.incomplete=true;return}
 if len(entries)>remaining{entries=entries[:remaining];v.truncated=true}
 for _,entry:=range entries{
  v.scanned++
  if ctx.Err()!=nil{v.incomplete=true;return}
  if len(v.candidates)>=privateTempCleanupLimit{v.truncated=true;return}
  if !pattern.MatchString(entry.Name())||!entry.Type().IsRegular(){continue}
  fi,e:=entry.Info();if e!=nil{v.incomplete=true;continue}
  if !fi.Mode().IsRegular()||fi.Mode().Perm()&0077!=0||fi.ModTime().After(cutoff){continue}
  v.candidates=append(v.candidates,privateTempCandidate{dir,entry.Name(),st,fi})
 }
}
func(v *privateTempInventory) bytes()int64{
 var n int64
 for _,f:=range v.candidates{n+=f.info.Size()}
 return n
}

// Conversation lease excludes live Go staging/dispatch writers. For v3,
// inspect only exact directories linked to terminal verified current calls.
// No global owner scan, raw native artifacts, lock/claim or canonical files.
func(s *Server) privateTempInventory(ctx context.Context,x agentchat.Session)privateTempInventory{
 var v privateTempInventory
 cutoff:=time.Now().Add(-privateTempRetention)
 if dir,e:=s.agentPrivatePackageDirectory(agentPrivateQueueOrigin{x.Owner,x.ID},false);e==nil{
  v.scan(ctx,dir,privateVaultTempName,cutoff)
 }
 seen:=map[string]bool{}
 inspected:=0
 for _,call:=range x.ToolCalls{
  name:=filepath.Base(call.QueuePath)
  if !agentPrivatePackageRuntimeName(name)||seen[name]||!(call.Status=="done"||call.Status=="error"){continue}
  if inspected>=privateTempRuntimeLimit{v.truncated=true;break}
  inspected++
  seen[name]=true
  i,_,ok:=s.boundSharedAgentFinal(x.Owner,x.ID,call)
  if !ok||s.Sessions==nil{continue}
  meta,ok:=s.Sessions.Metadata(i.NativeID)
  if !ok||!s.sharedAgentPatchFinalMetadataMatches(meta,i)||(meta.Status!="exited"&&meta.Status!="stopped"){continue}
  dir,e:=session.PrivateNativeRuntimeDir(i.Workspace,string(i.ProjectID),string(i.UserID),name,false)
  if e!=nil{continue}
  v.scan(ctx,dir,privateDispatchTempName,cutoff)
 }
 return v
}

// Recheck exact inode, permissions, size, age and directory identity at
// deletion. Removing a temp hardlink cannot remove its published sibling.
func removePrivateTemp(f privateTempCandidate,cutoff time.Time)error{
 dir,e:=os.Lstat(f.dir)
 if e!=nil||!dir.IsDir()||dir.Mode().Perm()&0077!=0||!os.SameFile(dir,f.dirInfo){return errors.New("private directory changed")}
 path:=filepath.Join(f.dir,f.name)
 st,e:=os.Lstat(path)
 if e!=nil||!st.Mode().IsRegular()||st.Mode().Perm()&0077!=0||!os.SameFile(st,f.info)||st.Size()!=f.info.Size()||!st.ModTime().Equal(f.info.ModTime())||st.ModTime().After(cutoff){return errors.New("private temporary file changed")}
 if e=os.Remove(path);e!=nil{return e}
 fd,e:=os.Open(f.dir);if e!=nil{return e}
 defer fd.Close()
 return fd.Sync()
}

func(s *Server) agentPrivateStorageAPI(w http.ResponseWriter,r *http.Request,id string){
 if r.Method!=http.MethodGet&&r.Method!=http.MethodPost{http.Error(w,"method not allowed",405);return}
 if !s.Config.SharedServerEnabled{http.Error(w,"private storage unavailable",404);return}
 owner:=aiPlanOwner(r)
 if _,ok:=r.Context().Value(agentBrowserSessionContextKey{}).(agentBrowserSessionBinding);!ok{http.Error(w,"verified login required",403);return}
 check:=func()bool{return s.agentLivePermissionAdmission(r.Context(),owner,identity.PermissionSettingsRead,identity.PermissionPatchView,identity.PermissionPatchRun)==nil}
 if !check(){http.Error(w,"private storage access denied",403);return}
 var req struct{
  ExpectedRevision uint64 `json:"expected_revision"`
  ConfirmCleanup bool `json:"confirm_cleanup"`
 }
 if r.Method==http.MethodPost{
  r.Body=http.MaxBytesReader(w,r.Body,4096)
  d:=json.NewDecoder(r.Body);d.DisallowUnknownFields()
  var extra any
  if d.Decode(&req)!=nil||d.Decode(&extra)!=io.EOF||!req.ConfirmCleanup{http.Error(w,"explicit cleanup confirmation required",400);return}
 }
 release,ok:=s.lockAgentTurn(owner,id);if !ok{http.Error(w,"conversation busy",409);return};defer release()
 store,e:=s.agentChatStore();if e!=nil{http.Error(w,"journal unavailable",503);return}
 x,e:=store.Get(id,owner)
 if e!=nil||x.Workspace!=s.agentOwnerWorkspace(){http.Error(w,"conversation not found",404);return}
 project,e:=patchtool.ReadProjectIdentity(s.Workspace)
 if e!=nil||project.ID!=x.ProjectID{http.Error(w,"project identity mismatch",409);return}
 if r.Method==http.MethodPost&&x.Revision!=req.ExpectedRevision{http.Error(w,"conversation changed; preview again",409);return}
 v:=s.privateTempInventory(r.Context(),x)
 if !check(){http.Error(w,"private storage access denied",403);return}
 result:=map[string]any{"revision":x.Revision,"retention_days":7,"eligible_files":len(v.candidates),"eligible_bytes":v.bytes(),"truncated":v.truncated,"incomplete":v.incomplete,"execution_evidence_preserved":true}
 if r.Method==http.MethodGet{
  result["durable"]=s.agentPrivateEvidenceInventory(r.Context(),store,x)
 }
 if r.Method==http.MethodPost{
  count:=0;var size int64
  cutoff:=time.Now().Add(-privateTempRetention)
  for _,f:=range v.candidates{
   if !check(){v.incomplete=true;break}
   if e:=removePrivateTemp(f,cutoff);e!=nil{v.incomplete=true;continue}
   count++;size+=f.info.Size()
  }
  result["removed_files"]=count;result["removed_bytes"]=size;result["incomplete"]=v.incomplete
  s.auditSharedSuccess(r,"agent.private_storage_cleanup","agent_conversation",id,map[string]any{"removed_files":count,"removed_bytes":size,"incomplete":v.incomplete})
 }
 if !check(){http.Error(w,"private storage access revoked",403);return}
 w.Header().Set("Cache-Control","no-store");writeJSON(w,200,result)
}
