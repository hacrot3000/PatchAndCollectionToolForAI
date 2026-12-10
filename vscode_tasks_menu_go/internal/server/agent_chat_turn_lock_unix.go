//go:build linux || darwin

package server

import (
 "errors"
 "os"
 "path/filepath"
 "syscall"
)

var errAgentTurnLockUnavailable=errors.New("agent session OS lease unavailable")

// validateAgentTurnLockFile rejects a stale/renamed lock inode, hardlink or
// unsafe path. Check before AND after nonblocking flock: a path can change
// between the first inspection and acquiring the actual OS lease.
func validateAgentTurnLockFile(f *os.File,path string)bool{
 info,err:=f.Stat()
 if err!=nil||!info.Mode().IsRegular()||info.Mode().Perm()&0077!=0{return false}
 stat,ok:=info.Sys().(*syscall.Stat_t)
 if !ok||stat.Nlink!=1{return false}
 current,err:=os.Lstat(path)
 return err==nil&&current.Mode().IsRegular()&&current.Mode().Perm()&0077==0&&
  os.SameFile(info,current)
}

// acquireAgentTurnOSLock is a nonblocking per-session lease. It spans provider
// network I/O, Auto Continue and native feedback decisions, unlike the short
// Store.withLock journal CAS. A second daemon sharing a supported private
// LOCAL directory cannot start the same turn. This is NOT a distributed
// lease; process death drops flock but NEVER acknowledges provider egress.
func acquireAgentTurnOSLock(workspace,id string)(func(),error){
 return acquireAgentTurnOSLockInScope(workspace,aiWorkspaceHash(workspace),id)
}

func acquireAgentTurnOSLockInScope(workspace,scope,id string)(func(),error){
 // Scope is constructed by the server, never by a request. Also reject
 // path components outside the private journal directory.
 if scope==""||filepath.Base(scope)!=scope||scope=="."||scope==".."{return nil,errAgentTurnLockUnavailable}
 if len(id)!=32{return nil,errAgentTurnLockUnavailable}
 for _,c:=range id{
  if c<'0'||c>'9'&&c<'a'||c>'f'{return nil,errAgentTurnLockUnavailable}
 }
 settings,err:=aiPrivatePath(workspace)
 if err!=nil{return nil,errAgentTurnLockUnavailable}
 dir:=filepath.Join(filepath.Dir(settings),"agent-sessions-"+scope)
 parent,err:=os.Lstat(dir)
 if err!=nil||!parent.IsDir()||parent.Mode().Perm()&0077!=0{
  return nil,errAgentTurnLockUnavailable
 }
 path:=filepath.Join(dir,".agent-turn-"+id+".lock")
 f,err:=os.OpenFile(path,os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW,0600)
 if err!=nil{return nil,errAgentTurnLockUnavailable}
 closeOnFail:=func()(func(),error){_ =f.Close();return nil,errAgentTurnLockUnavailable}
 if !validateAgentTurnLockFile(f,path){return closeOnFail()}
 if err=syscall.Flock(int(f.Fd()),syscall.LOCK_EX|syscall.LOCK_NB);err!=nil{
  return closeOnFail()
 }
 if !validateAgentTurnLockFile(f,path){
  _=syscall.Flock(int(f.Fd()),syscall.LOCK_UN)
  return closeOnFail()
 }
 return func(){
  _=syscall.Flock(int(f.Fd()),syscall.LOCK_UN)
  _=f.Close()
 },nil
}


// An independent short lease for the owner-scoped Task History index.
// Unlike an Agent turn lease, this lock never spans provider execution.
func acquirePrivateTaskHistoryLock(dir string)(func(),error){
 path:=filepath.Join(dir,".history.lock")
 f,e:=os.OpenFile(path,os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW,0600)
 if e!=nil{return nil,e}
 if !validateAgentTurnLockFile(f,path){f.Close();return nil,errAgentTurnLockUnavailable}
 if e=syscall.Flock(int(f.Fd()),syscall.LOCK_EX|syscall.LOCK_NB);e!=nil{f.Close();return nil,e}
 if !validateAgentTurnLockFile(f,path){_ =syscall.Flock(int(f.Fd()),syscall.LOCK_UN);f.Close();return nil,errAgentTurnLockUnavailable}
 return func(){_ =syscall.Flock(int(f.Fd()),syscall.LOCK_UN);_ =f.Close()},nil
}
