package session

import (
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "os"
 "path/filepath"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/secretstore"
 "bletonfc/vscode_tasks_menu/internal/tasks"
)

func PrivateNativeRuntimeName(name string)bool{
 if !validPrivateNativeName(name)||!strings.HasSuffix(name,"_vault3.zip"){return false}
 raw:=strings.TrimSuffix(strings.TrimPrefix(name,"PATCH_CLEAR_TEXT_TASKDECK_PRIVATE_AGENT_"),"_vault3.zip")
 parts:=strings.Split(raw,"_")
 if len(parts)!=2{return false}
 for _,part:=range parts{
  decoded,e:=hex.DecodeString(part)
  if e!=nil||len(decoded)!=16||hex.EncodeToString(decoded)!=part{return false}
 }
 return true
}

// Same deterministic directory derivation in daemon and broker. No
// browser path, global name lookup or owner-independent digest lookup.
func PrivateNativeRuntimeDir(workspace,project,owner,name string,create bool)(string,error){
 if workspace==""||project==""||owner==""||!PrivateNativeRuntimeName(name){return "",errors.New("invalid private runtime identity")}
 base,e:=secretstore.DefaultDir();if e!=nil{return "",e}
 if create{if e=os.MkdirAll(base,0700);e!=nil{return "",e}}
 base,e=filepath.EvalSymlinks(base);if e!=nil{return "",e}
 base,e=filepath.Abs(base);if e!=nil{return "",e}
 root,e:=filepath.EvalSymlinks(workspace);if e!=nil{return "",e}
 root,e=filepath.Abs(root);if e!=nil{return "",e}
 rel,e:=filepath.Rel(root,base)
 if e!=nil||rel=="."||(!strings.HasPrefix(rel,".."+string(os.PathSeparator))&&rel!=".."){return "",errors.New("private runtime directory inside project")}
 scope,_:=json.Marshal([]string{"private-native-runtime-v1",root,project,owner})
 digest:=sha256.Sum256(scope)
 parent:=filepath.Join(base,"native-runtime-"+hex.EncodeToString(digest[:]))
 dir:=filepath.Join(parent,strings.TrimSuffix(name,".zip"))
 for _,folder:=range []string{base,parent,dir}{
  if create&&folder!=base{
   if e=os.Mkdir(folder,0700);e!=nil&&!os.IsExist(e){return "",e}
  }
  st,e:=os.Lstat(folder)
  if e!=nil||!st.IsDir()||st.Mode().Perm()&0077!=0{return "",errors.New("unsafe private runtime directory")}
  resolved,e:=filepath.EvalSymlinks(folder)
  if e!=nil||resolved!=folder{return "",errors.New("private runtime directory changed")}
  if create&&folder!=base{
   p,e:=os.Open(filepath.Dir(folder));if e!=nil{return "",e}
   e=p.Sync();p.Close();if e!=nil{return "",e}
  }
 }
 return dir,nil
}

// Execution bytes, not the immutable source vault, establish the package
// match. Successful runs require the private patched archive.
func VerifyPrivateNativeRuntimePackage(workspace,project,owner,name,digest string,size int64,archived bool)error{
 dir,e:=PrivateNativeRuntimeDir(workspace,project,owner,name,false);if e!=nil{return e}
 n,ok:=privateNativeDigestInDir(dir,name,digest,archived)
 if !ok||size<=0||n!=size{return errors.New("private runtime package digest mismatch")}
 return nil
}

// Treat the versioned name as a request even if the path is missing, so
// an incomplete binding cannot silently run in the legacy shared queue.
func PrivateNativeRuntimeRequested(spec tasks.Execution)bool{
 return privateNativeEnv(spec.Env,"TASKDECK_PATCH_AGENT_RUNTIME_QUEUE")!=""||
 strings.HasSuffix(privateNativeEnv(spec.Env,"TASKDECK_PATCH_AGENT_EXACT_NAME"),"_vault3.zip")
}
func validatePrivateNativeRuntimeLaunch(spec tasks.Execution)error{
 if spec.SessionKind!=tasks.SessionKindPatch||!spec.ProtocolEvents||!spec.ProtocolCommands||
 !strings.HasSuffix(spec.Label," [private-queue-v1] · AI Agent"){return errors.New("private native launch requires exact owned Patch protocol")}
 name:=privateNativeEnv(spec.Env,"TASKDECK_PATCH_AGENT_EXACT_NAME")
 digest:=privateNativeEnv(spec.Env,"TASKDECK_PATCH_AGENT_EXACT_SHA256")
 dir,e:=PrivateNativeRuntimeDir(spec.Cwd,spec.ProjectID,spec.OwnerUserID,name,false)
 if e!=nil||dir!=privateNativeEnv(spec.Env,"TASKDECK_PATCH_AGENT_RUNTIME_QUEUE"){return errors.New("private native launch binding mismatch")}
 if _,ok:=privateNativeDigestInDir(dir,name,digest,false);!ok{return errors.New("private native launch input mismatch")}
 return nil
}
