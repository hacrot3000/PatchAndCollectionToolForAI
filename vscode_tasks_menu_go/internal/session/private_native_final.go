package session

import (
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "os"
 "path/filepath"
 "strings"
 "time"

 "bletonfc/vscode_tasks_menu/internal/secretstore"
)

// Broker-owned evidence, not a runnable session or transferable authority.
// No argv, environment, raw terminal output or credentials are persisted.
type PrivateNativeFinal struct {
 Version int
 Workspace, ProjectID, OwnerUserID, NativeID string
 Name, SHA256, PromptID string
 Size int64
 Item ProtocolItemState
 ObservedAt time.Time
}

type privateNativeSelection struct{
 name,sha,prompt string
 size int64
 index int
}

func privateNativeEnv(env []string,key string)string{
 var value string
 for _,entry:=range env{
  if v,ok:=strings.CutPrefix(entry,key+"=");ok{value=v}
 }
 return value
}

func validPrivateNativeName(name string)bool{
 return len(name)<=255&&filepath.Base(name)==name&&
 strings.HasPrefix(name,"PATCH_CLEAR_TEXT_TASKDECK_PRIVATE_AGENT_")&&
 strings.HasSuffix(name,".zip")&&!strings.ContainsAny(name,"\\\x00\r\n")
}

func privateNativeDigestInDir(dir,name,expected string,archived bool)(int64,bool){
 if !validPrivateNativeName(name){return 0,false}
 digest,e:=hex.DecodeString(expected);if e!=nil||len(digest)!=sha256.Size{return 0,false}
 info,e:=os.Lstat(dir);if e!=nil||!info.IsDir(){return 0,false}
 strict:=PrivateNativeRuntimeName(name)
 if strict&&info.Mode().Perm()&0077!=0{return 0,false}
 if archived{
  dir=filepath.Join(dir,"patched")
  info,e=os.Lstat(dir);if e!=nil||!info.IsDir(){return 0,false}
  if strict&&info.Mode().Perm()&0077!=0{return 0,false}
 }
 path:=filepath.Join(dir,name)
 info,e=os.Lstat(path)
 if e!=nil||!info.Mode().IsRegular()||info.Size()<1||info.Size()>2<<20||(strict&&info.Mode().Perm()&0077!=0){return 0,false}
 f,e:=os.Open(path);if e!=nil{return 0,false};defer f.Close()
 opened,e:=f.Stat();if e!=nil||!os.SameFile(info,opened)||opened.Size()!=info.Size(){return 0,false}
 h:=sha256.New()
 n,e:=io.Copy(h,io.LimitReader(f,info.Size()+1))
 return n,e==nil&&n==info.Size()&&hex.EncodeToString(h.Sum(nil))==expected
}

func(s *managedSession) privateNativeDigest(name,digest string,archived bool)(int64,bool){
 dir:=filepath.Join(s.meta.Cwd,"patchs")
 raw:=privateNativeEnv(s.launch.Env,"TASKDECK_PATCH_AGENT_RUNTIME_QUEUE")
 if PrivateNativeRuntimeName(name){
  expected,e:=PrivateNativeRuntimeDir(s.meta.Cwd,s.meta.ProjectID,s.meta.OwnerUserID,name,false)
  if e!=nil||raw!=expected{return 0,false}
  dir=expected
 }else if raw!=""{return 0,false}
 return privateNativeDigestInDir(dir,name,digest,archived)
}

// Exact worker launch metadata was stamped by the server, not the client.
// Bind the actual machine command to the active queue prompt before FD4.
func(s *managedSession) privateNativeSelectionLocked(line []byte)(*privateNativeSelection,bool,error){
 if s.meta.Kind!="patch"||s.meta.OwnerUserID==""||s.meta.ProjectID==""||
 !strings.HasSuffix(s.meta.Label," [private-queue-v1] · AI Agent"){return nil,false,nil}
 name:=privateNativeEnv(s.launch.Env,"TASKDECK_PATCH_AGENT_EXACT_NAME")
 digest:=privateNativeEnv(s.launch.Env,"TASKDECK_PATCH_AGENT_EXACT_SHA256")
 if !validPrivateNativeName(name){
  // Other native work (e.g. COLLECT) does not acquire a PATCH final
  // receipt. Server admission and existing protocol checks still apply.
  if privateNativeEnv(s.launch.Env,"TASKDECK_PATCH_AGENT_RUNTIME_QUEUE")!=""{return nil,false,errors.New("invalid private native worker binding")}
  return nil,false,nil
 }
 var cmd struct{
  Command string `json:"command"`
  Payload struct{
   PromptID string `json:"prompt_id"`
   Action string `json:"action"`
   Indexes []int `json:"indexes"`
  } `json:"payload"`
 }
 var prompt struct{
  ID string `json:"prompt_id"`
  Kind string `json:"prompt_kind"`
  Items []struct{
   Index int `json:"index"`
   Name string `json:"name"`
   Kind string `json:"kind"`
   Selectable *bool `json:"selectable"`
  } `json:"items"`
 }
 if json.Unmarshal(line,&cmd)!=nil||cmd.Command!="prompt_response"||cmd.Payload.Action!="select"||
 len(cmd.Payload.Indexes)!=1||cmd.Payload.Indexes[0]<1||
 json.Unmarshal(s.protocol.Prompt,&prompt)!=nil||prompt.Kind!="queue_selection"||
 prompt.ID==""||prompt.ID!=cmd.Payload.PromptID||s.nativeFinalSelection!=nil{
  return nil,false,errors.New("private native worker requires one exact selection")
 }
 index:=cmd.Payload.Indexes[0]
 matches:=0
 for _,item:=range prompt.Items{
  if item.Index==index||item.Name==name{
   if item.Index!=index||item.Name!=name||!strings.EqualFold(item.Kind,"PATCH")||(item.Selectable!=nil&&!*item.Selectable){
    return nil,false,errors.New("private native selection mismatch")
   }
   matches++
  }
 }
 if matches!=1{return nil,false,errors.New("ambiguous private native selection")}
 size,ok:=s.privateNativeDigest(name,digest,false)
 if !ok{return nil,false,errors.New("private native package digest mismatch")}
 return &privateNativeSelection{name:name,sha:digest,prompt:prompt.ID,size:size,index:index},true,nil
}

func privateNativeFinalPath(workspace,project,owner,id string,create bool)(string,error){
 if workspace==""||project==""||owner==""||id==""{return "",errors.New("missing private native identity")}
 base,e:=secretstore.DefaultDir();if e!=nil{return "",e}
 if create{if e=os.MkdirAll(base,0700);e!=nil{return "",e}}
 info,e:=os.Lstat(base);if e!=nil||!info.IsDir()||info.Mode().Perm()&0077!=0{return "",errors.New("unsafe native evidence base")}
 scope,_:=json.Marshal([]string{"private-native-final-v1",workspace,project,owner})
 h:=sha256.Sum256(scope)
 dir:=filepath.Join(base,"native-final-"+hex.EncodeToString(h[:]))
 if create{if e=os.MkdirAll(dir,0700);e!=nil{return "",e}}
 info,e=os.Lstat(dir);if e!=nil||!info.IsDir()||info.Mode().Perm()&0077!=0{return "",errors.New("unsafe native evidence directory")}
 key:=sha256.Sum256([]byte(id))
 return filepath.Join(dir,hex.EncodeToString(key[:])+".json"),nil
}

func(f PrivateNativeFinal)valid(workspace,project,owner,id string)bool{
 if f.Version!=1||f.Workspace!=workspace||f.ProjectID!=project||f.OwnerUserID!=owner||f.NativeID!=id||
 !validPrivateNativeName(f.Name)||f.Size<1||f.Size>2<<20||f.PromptID==""||f.ObservedAt.IsZero()||
 f.Item.Name!=f.Name||f.Item.Kind!="PATCH"||f.Item.Index<1||f.Item.RunID==""||len(f.Item.RunID)>96{return false}
 d,e:=hex.DecodeString(f.SHA256);if e!=nil||len(d)!=sha256.Size{return false}
 switch f.Item.Status{
 case "PASS":return f.Item.RC!=nil&&*f.Item.RC==0
 case "FAIL","PREFLIGHT_FAIL","INCOMPLETE":return f.Item.RC==nil||*f.Item.RC!=0
 }
 return false
}

// Called under the protocol mutex from the validated item_finished event.
// Synchronous bounded publication minimizes the broker crash window.
func readPrivateTerminalFile(dir,name string,max int64)([]byte,error){
 path:=filepath.Join(dir,name)
 info,e:=os.Lstat(path)
 if e!=nil||!info.Mode().IsRegular()||info.Mode().Perm()&0077!=0||info.Size()<1||info.Size()>max{return nil,errors.New("private terminal evidence unavailable")}
 f,e:=os.Open(path);if e!=nil{return nil,e};defer f.Close()
 opened,e:=f.Stat();if e!=nil||!os.SameFile(info,opened)||opened.Size()!=info.Size(){return nil,errors.New("private terminal evidence replaced")}
 data,e:=io.ReadAll(io.LimitReader(f,max+1))
 after,statErr:=f.Stat();current,pathErr:=os.Lstat(path)
 if e!=nil||statErr!=nil||pathErr!=nil||int64(len(data))!=info.Size()||after.Size()!=info.Size()||!after.ModTime().Equal(info.ModTime())||!os.SameFile(info,current){return nil,errors.New("private terminal evidence changed")}
 return data,nil
}

func(s *managedSession)verifyPrivateTerminalProof(sel *privateNativeSelection,item ProtocolItemState)bool{
 dir,e:=PrivateNativeRuntimeDir(s.meta.Cwd,s.meta.ProjectID,s.meta.OwnerUserID,sel.name,false);if e!=nil{return false}
 raw,e:=readPrivateTerminalFile(dir,"terminal-proof.json",4096);if e!=nil{return false}
 var proof struct{
  Version,Index,Total int
  Name,Kind,Status string
  RunID string `json:"run_id"`
  SHA256 string `json:"sha256"`
  RunnerSHA string `json:"runner_result_sha256"`
  RC *int
 }
 if json.Unmarshal(raw,&proof)!=nil||proof.Version!=1||proof.Name!=sel.name||proof.SHA256!=sel.sha||
 proof.RunID!=item.RunID||proof.Index!=sel.index||proof.Total!=1||item.Total!=1||
 proof.Kind!="PATCH"||proof.Status!=item.Status||proof.RC==nil||item.RC==nil||*proof.RC!=*item.RC{return false}
 if proof.RunnerSHA==""{
  if proof.Status!="PREFLIGHT_FAIL"||*proof.RC==0{return false}
  if _,e=os.Lstat(filepath.Join(dir,"runner-result.json"));!os.IsNotExist(e){return false}
 }else{
  result,e:=readPrivateTerminalFile(dir,"runner-result.json",4<<20);if e!=nil{return false}
  sum:=sha256.Sum256(result);if hex.EncodeToString(sum[:])!=proof.RunnerSHA{return false}
  var r struct{
   Name string `json:"patch_file"`
   SHA string `json:"patch_sha256"`
   Status string
   RC *int
   Confirmed bool `json:"private_child_scope_confirmed"`
  }
  if json.Unmarshal(result,&r)!=nil||r.Name!=sel.name||r.SHA!=sel.sha||r.Status!=proof.Status||r.RC==nil||*r.RC!=*proof.RC||!r.Confirmed{return false}
 }
 fd,e:=os.Open(dir);if e!=nil{return false}
 e=fd.Sync();fd.Close()
 return e==nil
}

func(s *managedSession)persistPrivateNativeFinalLocked(item ProtocolItemState){
 sel:=s.nativeFinalSelection
 if sel==nil||item.Index!=sel.index||item.Name!=sel.name||item.Kind!="PATCH"{return}
 for _,old:=range s.protocol.Items{
  if old.Index!=item.Index||old.Name!=item.Name||old.RunID!=item.RunID{return}
 }
 size,ok:=s.privateNativeDigest(sel.name,sel.sha,item.Status=="PASS")
 if !ok&&!PrivateNativeRuntimeName(sel.name){size,ok=s.privateNativeDigest(sel.name,sel.sha,item.Status!="PASS")}
 if !ok||size!=sel.size{return}
 if PrivateNativeRuntimeName(sel.name)&&!s.verifyPrivateTerminalProof(sel,item){return}
 // Keep structured command outcomes, but never persist raw argv/log paths
 // or unredacted diagnostic text to this cross-process receipt.
 safe:=ProtocolItemState{RunID:item.RunID,Index:item.Index,Total:item.Total,Name:item.Name,Kind:item.Kind,
 Status:item.Status,RC:item.RC,ElapsedSeconds:item.ElapsedSeconds}
 for _,command:=range item.Commands{
  safe.Commands=append(safe.Commands,ProtocolCommandEvidenceState{Index:command.Index,Stage:command.Stage,Status:command.Status,RC:command.RC,TimedOut:command.TimedOut})
 }
 f:=PrivateNativeFinal{Version:1,Workspace:s.meta.Cwd,ProjectID:s.meta.ProjectID,OwnerUserID:s.meta.OwnerUserID,NativeID:s.meta.ID,
 Name:sel.name,SHA256:sel.sha,Size:sel.size,PromptID:sel.prompt,Item:safe,ObservedAt:time.Now().UTC()}
 if !f.valid(f.Workspace,f.ProjectID,f.OwnerUserID,f.NativeID){return}
 path,e:=privateNativeFinalPath(f.Workspace,f.ProjectID,f.OwnerUserID,f.NativeID,true);if e!=nil{return}
 data,e:=json.Marshal(f);if e!=nil||len(data)>65536{return}
 tmp,e:=os.CreateTemp(filepath.Dir(path),".native-final-");if e!=nil{return}
 defer os.Remove(tmp.Name())
 if _,e=tmp.Write(data);e!=nil{tmp.Close();return}
 if e=tmp.Sync();e!=nil{tmp.Close();return}
 if e=tmp.Close();e!=nil{return}
 if e=os.Link(tmp.Name(),path);e!=nil{return}
 if dir,e:=os.Open(filepath.Dir(path));e==nil{_ = dir.Sync();_ = dir.Close()}
}

// Exact identity lookup only. Never enumerate or restore native sessions.
func ReadPrivateNativeFinal(workspace,project,owner,id string)(PrivateNativeFinal,error){
 var f PrivateNativeFinal
 path,e:=privateNativeFinalPath(workspace,project,owner,id,false);if e!=nil{return f,e}
 info,e:=os.Lstat(path)
 if e!=nil||!info.Mode().IsRegular()||info.Mode().Perm()&0077!=0||info.Size()<1||info.Size()>65536{return f,errors.New("private native final unavailable")}
 handle,e:=os.Open(path);if e!=nil{return f,e};defer handle.Close()
 opened,e:=handle.Stat();if e!=nil||!os.SameFile(info,opened)||opened.Size()!=info.Size(){return f,errors.New("private native final changed")}
 data,e:=io.ReadAll(io.LimitReader(handle,65537))
 if e!=nil||int64(len(data))!=info.Size()||json.Unmarshal(data,&f)!=nil||!f.valid(workspace,project,owner,id){
  return PrivateNativeFinal{},fmt.Errorf("invalid private native final")
 }
 if PrivateNativeRuntimeName(f.Name){
  // A prior link may have succeeded even when directory fsync failed.
  // Re-establish directory durability before adopting its immutable bytes.
  dir,e:=os.Open(filepath.Dir(path));if e!=nil{return PrivateNativeFinal{},e}
  e=dir.Sync();closeErr:=dir.Close()
  if e!=nil{return PrivateNativeFinal{},e}
  if closeErr!=nil{return PrivateNativeFinal{},closeErr}
 }
 return f,nil
}
