package server

import (
 "crypto/sha256"
 "encoding/hex"
 "errors"
 "io"
 "mime"
 "net/http"
 "os"
 "path/filepath"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
 "bletonfc/vscode_tasks_menu/internal/identity"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

const agentPackageDownloadMax int64=2<<20

func agentDownloadablePatchReceipt(c agentchat.ToolCallRecord)bool{
 if c.Name!="taskdeck_submit_patch"&&c.Name!=uce.ToolName{return false}
 name:=filepath.Base(c.QueuePath)
 digest,e:=hex.DecodeString(c.PackageSHA256)
 return c.QueuePath=="patchs/"+name&&name!=""&&name!="."&&name!=".."&&
  !strings.ContainsAny(name,"\\\x00\r\n")&&strings.EqualFold(filepath.Ext(name),".zip")&&
  e==nil&&len(digest)==sha256.Size&&c.PackageSize>0&&c.PackageSize<=agentPackageDownloadMax
}

// Only receipt-bound candidate locations. Validate the exact bytes that
// will be returned, not a file reopened after a successful digest check.
func(s *Server) agentReadDownloadPackage(c agentchat.ToolCallRecord)([]byte,string,error){
 if !agentDownloadablePatchReceipt(c){return nil,"",errors.New("package receipt unavailable")}
 name:=filepath.Base(c.QueuePath)
 if s.Config.SharedServerEnabled&&agentPrivatePackageRuntimeName(name){return nil,"",errors.New("private runtime requires owner-bound package lookup")}
 candidates:=[][]string{{"patchs",name},{"patchs","patched",name}}
 // Shared private runs must not resolve digest-only aliases belonging
 // to another user. Local failed retirement retains its old behavior.
 if c.Status=="error"&&!s.Config.SharedServerEnabled{candidates=append(candidates,[]string{"patchs","ignore","agent-failed-"+c.PackageSHA256+".zip"})}
 for _,parts:=range candidates{
  root:=s.Workspace
  safe:=true
  for _,part:=range parts[:len(parts)-1]{
   root=filepath.Join(root,part)
   st,e:=os.Lstat(root);if e!=nil||!st.IsDir()||st.Mode()&os.ModeSymlink!=0{safe=false;break}
  }
  if !safe{continue}
  path:=filepath.Join(root,parts[len(parts)-1])
  st,e:=os.Lstat(path);if e!=nil||!st.Mode().IsRegular()||st.Size()!=c.PackageSize{continue}
  f,e:=os.Open(path);if e!=nil{continue}
  opened,e:=f.Stat()
  if e!=nil||!os.SameFile(st,opened)||opened.Size()!=c.PackageSize{f.Close();continue}
  data,e:=io.ReadAll(io.LimitReader(f,c.PackageSize+1));f.Close()
  if e!=nil||int64(len(data))!=c.PackageSize{continue}
  digest:=sha256.Sum256(data)
  if hex.EncodeToString(digest[:])!=c.PackageSHA256{continue}
  return data,name,nil
 }
 return nil,"",errors.New("verified package bytes unavailable")
}

// A shared transcript is inert. Only the actual owner can use this route;
// no client-controlled path, digest, alternate owner or execution workspace.
func(s *Server) agentChatPackageDownloadAPI(w http.ResponseWriter,r *http.Request,id,callID string){
 if r.Method!=http.MethodGet{http.Error(w,"method not allowed",405);return}
 w.Header().Set("Cache-Control","no-store")
 w.Header().Set("X-Content-Type-Options","nosniff")
 owner:=aiPlanOwner(r)
 if s.Config.SharedServerEnabled {
  if _,ok:=r.Context().Value(agentBrowserSessionContextKey{}).(agentBrowserSessionBinding);!ok{http.Error(w,"verified login required",403);return}
  if e:=s.agentLivePermissionAdmission(r.Context(),owner,identity.PermissionSettingsRead,identity.PermissionPatchView,identity.PermissionFilesRead);e!=nil{http.Error(w,"package access denied",403);return}
 }
 store,e:=s.agentChatStore();if e!=nil{http.Error(w,"journal unavailable",503);return}
 x,e:=store.Get(id,owner)
 if e!=nil||x.Workspace!=s.agentOwnerWorkspace(){http.Error(w,"package not found",404);return}
 project,e:=patchtool.ReadProjectIdentity(s.Workspace)
 if e!=nil||project.ID!=x.ProjectID{http.Error(w,"package not found",404);return}
 var record *agentchat.ToolCallRecord
 for i:=range x.ToolCalls{if x.ToolCalls[i].CallID==callID{if record!=nil{http.Error(w,"package not found",404);return};record=&x.ToolCalls[i]}}
 if record==nil{http.Error(w,"package not found",404);return}
 var data []byte
 var name string
 if s.Config.SharedServerEnabled&&agentPrivatePackageVaultName(filepath.Base(record.QueuePath)){
  data,name,e=s.readAgentPrivatePackage(agentPrivateQueueOrigin{owner,id},*record)
 }else{
  // Legacy receipts keep exact-name workspace lookup; never migrate or
  // infer a vault owner from a bare digest or a caller-supplied path.
  data,name,e=s.agentReadDownloadPackage(*record)
 }
 if e!=nil{http.Error(w,"verified package unavailable",404);return}
 // Recheck live authorization immediately before releasing bytes.
 if e=s.agentLivePermissionAdmission(r.Context(),owner,identity.PermissionSettingsRead,identity.PermissionPatchView,identity.PermissionFilesRead);e!=nil{http.Error(w,"package access denied",403);return}
 w.Header().Set("Content-Type","application/zip")
 w.Header().Set("Content-Disposition",mime.FormatMediaType("attachment",map[string]string{"filename":name}))
 w.Write(data)
}
