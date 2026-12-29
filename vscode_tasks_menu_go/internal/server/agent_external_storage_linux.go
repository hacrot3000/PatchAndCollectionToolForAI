//go:build linux && (amd64 || arm64)

package server

import (
 "context"
 "encoding/json"
 "io"
 "os"
 "path/filepath"
 "syscall"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/runtimehost"
 "bletonfc/vscode_tasks_menu/internal/agentengine/taskdeckbridge"
)

const (
 externalStorageMaxEntries=16384
 externalStorageMaxDepth=24
 externalStorageOPath=0x200000 // Linux O_PATH: metadata-only descriptor, no device/file I/O
)
type localExternalStorage struct{
 authority *LocalExternalAuthority
 runtimeRoot string
 attachments *localExternalAttachments
}
var _ taskdeckbridge.StorageObserver=(*localExternalStorage)(nil)

// Observation is explicitly requested with run history, never polled.
// Both counts are best-effort live metadata observations. Bounds, detected races,
// inaccessible or suspicious records yield unknown, never a partial sum.
func(s *localExternalStorage) ObserveStorage(ctx context.Context,ref agentengine.SessionRef)(taskdeckbridge.StorageObservation,error){
 var view taskdeckbridge.StorageObservation
 if s==nil||s.authority==nil||ctx==nil||ctx.Err()!=nil||ref.Validate(ref.Scope,agentengine.OpenCodeEngine)!=nil||
  ref.RuntimeID!=s.authority.profile.RuntimeID||ref.RuntimeGeneration!=s.authority.profile.RuntimeGeneration{return view,agentengine.ErrScope}
 if e:=s.authority.Authorize(ctx,ref.Scope,agentengine.ActionObserve,ref.ConversationID);e!=nil{return view,e}
 budget,cancel:=context.WithTimeout(ctx,2*time.Second);defer cancel()
 if size,ok:=externalRuntimeLogicalBytes(budget,s.runtimeRoot,ref.Scope);ok{view.RuntimeFileBytes=&size}
 if s.attachments!=nil{if size,count,ok:=externalSessionAttachmentUsage(budget,s.attachments,ref);ok{view.SessionAttachmentBytes=&size;view.SessionAttachmentCount=&count}}
 if e:=s.authority.Authorize(ctx,ref.Scope,agentengine.ActionObserve,ref.ConversationID);e!=nil{return taskdeckbridge.StorageObservation{},e}
 return view,nil
}
func externalRuntimeLogicalBytes(ctx context.Context,parent string,scope agentengine.Scope)(uint64,bool){
 if ctx.Err()!=nil||localRootOwnedPath(parent,false)!=nil{return 0,false}
 key,e:=runtimehost.RuntimeKey(scope);if e!=nil{return 0,false}
 p,e:=syscall.Open(parent,syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC,0);if e!=nil{return 0,false};defer syscall.Close(p)
 fd,e:=syscall.Openat(p,key,syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC,0);if e!=nil{return 0,false}
 f:=os.NewFile(uintptr(fd),"runtime");defer f.Close()
 var root syscall.Stat_t
 if syscall.Fstat(fd,&root)!=nil||root.Mode&syscall.S_IFMT!=syscall.S_IFDIR{return 0,false}
 remaining:=externalStorageMaxEntries
 return externalCountFileBytes(ctx,f,root.Dev,0,&remaining)
}

// Count regular-file logical bytes within the selected private runtime
// directory. Never open file contents or follow symlinks; use directory FDs
// and verify inode identity before traversing. Multiple links, device
// transitions, or incomplete enumeration are unknown. As elsewhere in
// the managed runtime, the OS boundary must prohibit agent-created mounts.
func externalCountFileBytes(ctx context.Context,dir *os.File,device uint64,depth int,remaining *int)(uint64,bool){
 if depth>externalStorageMaxDepth||ctx.Err()!=nil{return 0,false}
 var before syscall.Stat_t
 if syscall.Fstat(int(dir.Fd()),&before)!=nil||before.Dev!=device{return 0,false}
 var total uint64
 for{
  if ctx.Err()!=nil{return 0,false}
  entries,readErr:=dir.ReadDir(128)
  if readErr!=nil&&readErr!=io.EOF{return 0,false}
  for _,entry:=range entries{
   if ctx.Err()!=nil||*remaining<=0{return 0,false};(*remaining)--
   name:=entry.Name()
   if name==""||name=="."||name==".."{return 0,false}
   fd,e:=syscall.Openat(int(dir.Fd()),name,externalStorageOPath|syscall.O_NOFOLLOW|syscall.O_CLOEXEC,0)
   if e!=nil{return 0,false}
   var st syscall.Stat_t;e=syscall.Fstat(fd,&st);syscall.Close(fd)
   if e!=nil||st.Dev!=device{return 0,false}
   var size uint64
   switch st.Mode&syscall.S_IFMT{
   case syscall.S_IFREG:
    if st.Nlink!=1||st.Size<0{return 0,false};size=uint64(st.Size)
   case syscall.S_IFDIR:
    sub,e:=syscall.Openat(int(dir.Fd()),name,syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC,0)
    if e!=nil{return 0,false}
    var actual syscall.Stat_t
    if syscall.Fstat(sub,&actual)!=nil||actual.Dev!=st.Dev||actual.Ino!=st.Ino{syscall.Close(sub);return 0,false}
    child:=os.NewFile(uintptr(sub),"runtime-subdir")
    var ok bool;size,ok=externalCountFileBytes(ctx,child,device,depth+1,remaining);child.Close();if !ok{return 0,false}
   default:
    // Special entries and symlinks contribute no regular-file bytes.
    continue
   }
   if ^uint64(0)-total<size{return 0,false};total+=size
  }
  if readErr==io.EOF{
   var after syscall.Stat_t
   if syscall.Fstat(int(dir.Fd()),&after)!=nil||after.Dev!=before.Dev||after.Ino!=before.Ino||after.Mtim!=before.Mtim||after.Ctim!=before.Ctim{return 0,false}
   return total,ctx.Err()==nil
  }
  if len(entries)==0{return 0,false}
 }
}

func externalSessionAttachmentUsage(ctx context.Context,p *localExternalAttachments,ref agentengine.SessionRef)(uint64,uint64,bool){
 if ctx.Err()!=nil{return 0,0,false}
 root,e:=p.live(ctx,ref.Scope);if e!=nil{return 0,0,false}
 // Published attachment dirs are immutable under the root-owned protected
 // parent. Only read metadata; do not stage, read contents, or delete files.
 fd,e:=syscall.Open(root,syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC,0);if e!=nil{return 0,0,false}
 parent:=os.NewFile(uintptr(fd),"attachments");defer parent.Close()
 var before syscall.Stat_t
 if syscall.Fstat(fd,&before)!=nil||before.Uid!=0{return 0,0,false}
 var total,count uint64
 remaining:=externalAttachmentMaxFiles+2
 for{
  if ctx.Err()!=nil{return 0,0,false}
  entries,readErr:=parent.ReadDir(128)
  if readErr!=nil&&readErr!=io.EOF{return 0,0,false}
  for _,entry:=range entries{
   if ctx.Err()!=nil||remaining<=0{return 0,0,false};remaining--
   id:=entry.Name()
   if id==externalAttachmentStageLock||externalUnpublishedStageName(id){continue}
   if !validExternalAttachmentID(id){return 0,0,false}
   record,ok:=externalAttachmentUsageRecord(root,id);if !ok{return 0,0,false}
   if record.Session!=ref{continue}
   total+=uint64(record.Size);count++
  }
  if readErr==io.EOF{
   var after syscall.Stat_t
   if syscall.Fstat(fd,&after)!=nil||after.Dev!=before.Dev||after.Ino!=before.Ino||after.Mtim!=before.Mtim||after.Ctim!=before.Ctim{return 0,0,false}
   return total,count,ctx.Err()==nil
  }
  if len(entries)==0{return 0,0,false}
 }
}
// The protected root is verified by p.live. Published directory/file
// identity, ownership, metadata binding and payload length must agree.
func externalAttachmentUsageRecord(root,id string)(localExternalAttachmentRecord,bool){
 var record localExternalAttachmentRecord
 dir:=filepath.Join(root,id)
 st,e:=os.Lstat(dir);if e!=nil||!st.IsDir()||st.Mode().Perm()!=0755{return record,false}
 sys,ok:=st.Sys().(*syscall.Stat_t);if !ok||sys.Uid!=0{return record,false}
 regular:=func(name string,limit int64)(os.FileInfo,bool){
  st,e:=os.Lstat(filepath.Join(dir,name));if e!=nil||!st.Mode().IsRegular()||st.Mode().Perm()!=0444||st.Size()<0||st.Size()>limit{return nil,false}
  sys,ok:=st.Sys().(*syscall.Stat_t);return st,ok&&sys.Uid==0&&sys.Nlink==1
 }
 meta,ok:=regular("record.json",8192);if !ok{return record,false}
 f,e:=os.Open(filepath.Join(dir,"record.json"));if e!=nil{return record,false};defer f.Close()
 opened,e:=f.Stat();if e!=nil||!os.SameFile(meta,opened){return record,false}
 raw,e:=io.ReadAll(io.LimitReader(f,8193))
 if e!=nil||int64(len(raw))!=meta.Size()||json.Unmarshal(raw,&record)!=nil||
  record.Ref.ID!=id||record.Session.Validate(record.Session.Scope,agentengine.OpenCodeEngine)!=nil||
  record.Session.ConversationID==""||record.Size<0||record.Size>agentMaxAttachmentBytes||!validAttemptHex(record.SHA256,32)||
  (record.Ref.MediaType!="text/plain"&&record.Ref.MediaType!="application/json"){return record,false}
 derived,e:=externalAttachmentRecordID(record.Session,record.Name,record.Ref.MediaType,record.SHA256)
 if e!=nil||derived!=id{return record,false}
 content,ok:=regular("content",agentMaxAttachmentBytes);if !ok||content.Size()!=record.Size{return record,false}
 return record,true
}
