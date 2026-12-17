//go:build linux && (amd64 || arm64)

package runtimehost

import(
 "errors"
 "io"
 "os"
 "path/filepath"
 "strconv"
 "syscall"
)

// IdentityPool uses administrator-reserved numeric IDs that are not used by
// host accounts or other services. The caller is responsible for that host
// reservation, and must use one shared private pool directory. IDs are never
// automatically recycled, even after a failed launch or process termination.
type IdentityPool struct{ journal *LaunchJournal; first,last uint32 }
type IdentityReceipt struct{ Intent LaunchIntent; UID,GID uint32 }

func OpenIdentityPool(root string,first,last uint32)(*IdentityPool,error){
 if os.Geteuid()!=0||first<10000||last<first||last-first>65535||last>=2147483647{return nil,ErrBoundary}
 j,e:=NewLaunchJournal(root);if e!=nil{return nil,e}
 st,e:=os.Lstat(root);if e!=nil{return nil,e};v,ok:=st.Sys().(*syscall.Stat_t);if !ok||v.Uid!=0||st.Mode().Perm()!=0700{return nil,ErrBoundary}
 return &IdentityPool{j,first,last},nil
}
func(p *IdentityPool) name(uid uint32)string{return "uid-"+strconv.FormatUint(uint64(uid),10)+".json"}
func(p *IdentityPool) valid(i LaunchIntent,uid,gid uint32)bool{return p!=nil&&p.journal!=nil&&validIntent(i)&&uid>=p.first&&uid<=p.last&&gid==uid}
func(p *IdentityPool) Lookup(i LaunchIntent,uid,gid uint32)error{
 if !p.valid(i,uid,gid){return ErrBoundary}
 var r IdentityReceipt;if e:=p.journal.read(p.name(uid),&r);e!=nil||r!=(IdentityReceipt{i,uid,gid}){return ErrBoundary}
 return nil
}
// Reserve uses the immutable exclusive publication primitive. A duplicate
// exact receipt is a recovery, never authorization for another launch.
func(p *IdentityPool) Reserve(i LaunchIntent,uid,gid uint32)error{
 if !p.valid(i,uid,gid){return ErrBoundary}
 e:=p.journal.publish(p.name(uid),IdentityReceipt{i,uid,gid});if e==nil{return nil}
 if !errors.Is(e,os.ErrExist){return ErrBoundary};return p.Lookup(i,uid,gid)
}
func runtimeDirs(l Layout)[]string{return []string{l.Home,l.Config,l.Data,l.Cache,l.State,l.Temp,l.Logs}}
func inspectRuntimeDir(path string,uid,gid uint32,prepare bool)error{
 fd,e:=syscall.Open(path,syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC,0);if e!=nil{return ErrBoundary}
 f:=os.NewFile(uintptr(fd),path);defer f.Close()
 var st syscall.Stat_t;if e=syscall.Fstat(fd,&st);e!=nil||st.Mode&07777!=0700{return ErrBoundary}
 if st.Uid==uid&&st.Gid==gid{return nil}
 if !prepare||st.Uid!=0||st.Gid!=0{return ErrBoundary}
 // Never take ownership of an existing root-owned data tree, even if it
 // looks like a previous runtime. Only an empty fresh directory qualifies.
 names,e:=f.Readdirnames(1);if e!=io.EOF||len(names)!=0{return ErrBoundary}
 if e=syscall.Fchown(fd,int(uid),int(gid));e!=nil{return ErrBoundary}
 if e=syscall.Fstat(fd,&st);e!=nil||st.Uid!=uid||st.Gid!=gid||st.Mode&07777!=0700{return ErrBoundary}
 return nil
}
func verifyLayoutRoot(l Layout)error{
 if !mountPath(l.Root)||!hexDigest(l.Key)||filepath.Base(l.Root)!=l.Key{return ErrBoundary}
 for _,p:=range []string{filepath.Dir(l.Root),l.Root}{
  real,e:=filepath.EvalSymlinks(p);if e!=nil||real!=p{return ErrBoundary}
  st,e:=os.Lstat(p);if e!=nil||!st.IsDir()||st.Mode().Perm()!=0700{return ErrBoundary};v,ok:=st.Sys().(*syscall.Stat_t);if !ok||v.Uid!=0{return ErrBoundary}
 }
 for n,p:=range runtimeDirs(l){if p!=filepath.Join(l.Root,[]string{"home","config","data","cache","state","tmp","logs"}[n]){return ErrBoundary}}
 return nil
}
// PrepareLayoutIdentity changes only the seven pinned runtime directory
// inodes, never workspace, parent directory, or nested files. No recursive
// ownership change. Existing exact-owned data is left intact on recovery.
func(p *IdentityPool) PrepareLayoutIdentity(i LaunchIntent,l Layout,uid,gid uint32)error{
 if i.Key!=l.Key||verifyLayoutRoot(l)!=nil||p.Lookup(i,uid,gid)!=nil{return ErrBoundary}
 for _,dir:=range runtimeDirs(l){if e:=inspectRuntimeDir(dir,uid,gid,true);e!=nil{return e}}
 return nil
}
func(p *IdentityPool) VerifyLayoutIdentity(i LaunchIntent,l Layout,uid,gid uint32)error{
 if i.Key!=l.Key||verifyLayoutRoot(l)!=nil||p.Lookup(i,uid,gid)!=nil{return ErrBoundary}
 for _,dir:=range runtimeDirs(l){if e:=inspectRuntimeDir(dir,uid,gid,false);e!=nil{return e}}
 return nil
}
