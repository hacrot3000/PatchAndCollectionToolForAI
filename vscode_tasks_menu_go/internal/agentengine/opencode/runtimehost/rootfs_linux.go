//go:build linux && (amd64 || arm64)

package runtimehost

import (
 "crypto/sha256"
 "encoding/hex"
 "fmt"
 "strconv"
 "io"
 "os"
 "path/filepath"
 "sort"
 "strings"
 "syscall"
)

// RootBind maps a host-approved canonical file or directory into a fresh
// runtime root. No recursive binds. Sources must be independently curated
// and pinned by the host policy (including hardlinks and secret contents).
type RootBind struct { Source, Target string; ReadOnly bool }
type RootFSPlan struct { Binds []RootBind; ManagedConfigSHA256 string }
type rootFSReceipt struct { Intent LaunchIntent; Root string; View MountView }

func (p RootFSPlan) validate() error {
 if len(p.Binds)==0||len(p.Binds)>128{return ErrBoundary}
 for n,b:=range p.Binds{
  if !mountPath(b.Source)||!mountPath(b.Target)||b.Source=="/"||b.Target=="/"{return ErrBoundary}
  for _,bad:=range []string{"/proc","/sys","/run","/dev"}{if within(bad,b.Target)||within(bad,b.Source){return ErrBoundary}}
  for _,old:=range p.Binds[:n]{if within(old.Target,b.Target)||within(b.Target,old.Target){return ErrBoundary}}
  // A writable bind must be an exact same-path workspace or data directory;
  // the higher-level driver checks the exact set against its Layout.
  if !b.ReadOnly&&b.Source!=b.Target{return ErrBoundary}
 };return nil
}

func (p RootFSPlan) validateLayout(l Layout,binary,launcher,private string)error{
 if p.validate()!=nil||!hexDigest(p.ManagedConfigSHA256){return ErrBoundary}
 configFound:=false
 required:=map[string]bool{l.Workspace:false,l.Home:false,l.Config:false,l.Data:false,l.Cache:false,l.State:false,l.Temp:false,l.Logs:false}
 for _,b:=range p.Binds{
  if within(private,b.Source)||within(b.Source,private)||within(private,b.Target)||within(b.Target,private){return ErrBoundary}
  if b.Target=="/etc/opencode/opencode.json"{if !b.ReadOnly||verifyManagedConfig(b.Source,p.ManagedConfigSHA256)!=nil{return ErrBoundary};configFound=true}
  if !b.ReadOnly{if _,ok:=required[b.Target];!ok{return ErrBoundary};required[b.Target]=true
  }else if within(l.Root,b.Source)||within(b.Source,l.Root)||within(l.Workspace,b.Source)||within(b.Source,l.Workspace){
   // Runtime content must not be exposed via broader read-only aliases.
   return ErrBoundary
  }
 }
 if !configFound{return ErrBoundary}
 for _,ok:=range required{if !ok{return ErrBoundary}}
 for _,path:=range []string{binary,launcher}{
  found:=false;for _,b:=range p.Binds{if b.ReadOnly&&b.Source==b.Target&&within(b.Target,path){found=true}}
  if !found{return ErrBoundary}
 }
 return nil
}

// Unlike a curated child view, a host can legitimately have stacked mounts
// at unrelated mountpoints. Filter first, then apply the strict parser.
// Never ignore duplicate entries inside the actual runtime subtree.
func hostMountLines()(string,error){
 f,e:=os.Open("/proc/self/mountinfo");if e!=nil{return "",e};defer f.Close()
 b,e:=io.ReadAll(io.LimitReader(f,(4<<20)+1));if e!=nil||len(b)>4<<20{return "",ErrBoundary};return string(b),nil
}
func selectMountLines(raw,root,id string)(string,error){
 var selected strings.Builder
 for _,line:=range strings.Split(raw,"\n"){
  if line==""{continue};fields:=strings.Fields(line);if len(fields)<6{return "",ErrBoundary}
  if id!=""{if fields[0]!=id{continue}}else{
   path,e:=mountUnescape(fields[4]);if e!=nil||!mountPath(path){return "",ErrBoundary};if !within(root,path){continue}
  }
  selected.WriteString(line);selected.WriteByte('\n')
 }
 if selected.Len()==0{return "",ErrBoundary};return selected.String(),nil
}
func privateMountParent(path string)error{
 // Read the actual mount ID associated with the directory FD rather than
 // guessing the visible parent from possibly stacked mountpoint paths.
 f,e:=os.Open(path);if e!=nil{return e};defer f.Close()
 info,e:=os.ReadFile("/proc/self/fdinfo/"+strconv.FormatUint(uint64(f.Fd()),10));if e!=nil{return e}
 id:="";for _,line:=range strings.Split(string(info),"\n"){fields:=strings.Fields(line);if len(fields)==2&&fields[0]=="mnt_id:"{if id!=""{return ErrBoundary};id=fields[1]}}
 if id==""{return ErrBoundary}
 raw,e:=hostMountLines();if e!=nil{return e};selected,e:=selectMountLines(raw,"",id);if e!=nil{return e}
 table,e:=parseMounts(strings.NewReader(selected));if e!=nil||len(table)!=1{return ErrBoundary}
 for mount,entry:=range table{if !within(mount,path)||!entry.private{return ErrBoundary}}
 return nil
}
func rootView(root string)(MountView,error){
 raw,e:=hostMountLines();if e!=nil{return MountView{},e}
 selected,e:=selectMountLines(raw,root,"");if e!=nil{return MountView{},e}
 table,e:=parseMounts(strings.NewReader(selected));if e!=nil{return MountView{},e}
 // Placeholder is replaced with the child's independently observed namespace
 // identity before inspection; the mount rules themselves are immutable.
 v:=MountView{Namespace:"mnt:[1]"}
 for path,entry:=range table{
  if !within(root,path){continue};if !entry.private||!entry.nosuid||!entry.nodev{return MountView{},ErrBoundary}
  rel,e:=filepath.Rel(root,path);if e!=nil{return MountView{},ErrBoundary}
  r:=entry.rule;r.Path="/";if rel!="."{r.Path="/"+filepath.ToSlash(rel)};v.Rules=append(v.Rules,r)
 }
 sort.Slice(v.Rules,func(i,j int)bool{return v.Rules[i].Path<v.Rules[j].Path});if e=v.Validate();e!=nil{return MountView{},e};return v,nil
}
func sameView(a,b MountView)bool{
 if len(a.Rules)!=len(b.Rules){return false}
 for i:=range a.Rules{if a.Rules[i]!=b.Rules[i]{return false}};return true
}

// provisionRootFS constructs a new private tmpfs root in a trusted host
// mount namespace. The parent must already have private propagation. This
// is root-only, never a project-controlled mount command. Failed provision
// is not reused. Cleanup is exact and non-lazy; caller must first prove the
// original process tree is gone. Mount creation must be externally serialized.
func provisionRootFS(root string,p RootFSPlan)(MountView,error){
 if os.Geteuid()!=0||p.validate()!=nil||!mountPath(root)||root=="/"{return MountView{},ErrBoundary}
 parent:=filepath.Dir(root);real,e:=filepath.EvalSymlinks(parent);if e!=nil||real!=parent{return MountView{},ErrBoundary}
 st,e:=os.Lstat(parent);if e!=nil||!st.IsDir()||st.Mode().Perm()&0077!=0{return MountView{},ErrBoundary};owner,ok:=st.Sys().(*syscall.Stat_t);if !ok||owner.Uid!=0{return MountView{},ErrBoundary}
 if e=privateMountParent(parent);e!=nil{return MountView{},fmt.Errorf("rootfs parent mount: %w",e)}
 if e=os.Mkdir(root,0700);e!=nil{return MountView{},e}
 if e=syscall.Mount("tmpfs",root,"tmpfs",syscall.MS_NOSUID|syscall.MS_NODEV,"size=16m,mode=0755");e!=nil{return MountView{},fmt.Errorf("rootfs tmpfs: %w",e)}
 mounted:=[]string{root};complete:=false
 defer func(){if !complete{for i:=len(mounted)-1;i>=0;i--{_ = syscall.Unmount(mounted[i],0)}}}()
 if e=syscall.Mount("",root,"",syscall.MS_PRIVATE,"");e!=nil{return MountView{},e}
 for index,b:=range p.Binds{
  real,e=filepath.EvalSymlinks(b.Source);if e!=nil||real!=b.Source||within(root,b.Source)||within(b.Source,root){return MountView{},fmt.Errorf("rootfs bind %d source: %w",index,ErrBoundary)}
  src,e:=os.Lstat(b.Source);if e!=nil||(!src.IsDir()&&!src.Mode().IsRegular()){return MountView{},ErrBoundary}
  target:=filepath.Join(root,strings.TrimPrefix(b.Target,"/"))
  if e=os.MkdirAll(filepath.Dir(target),0755);e!=nil{return MountView{},e}
  if src.IsDir(){e=os.Mkdir(target,0755)}else{var f *os.File;f,e=os.OpenFile(target,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600);if e==nil{e=f.Close()}}
  if e!=nil{return MountView{},e}
  if e=syscall.Mount(b.Source,target,"",syscall.MS_BIND,"");e!=nil{return MountView{},fmt.Errorf("rootfs bind %d mount: %w",index,e)};mounted=append(mounted,target)
  if e=syscall.Mount("",target,"",syscall.MS_PRIVATE,"");e!=nil{return MountView{},e}
  flags:=uintptr(syscall.MS_BIND|syscall.MS_REMOUNT|syscall.MS_NOSUID|syscall.MS_NODEV);if b.ReadOnly{flags|=syscall.MS_RDONLY}
  if e=syscall.Mount("",target,"",flags,"");e!=nil{return MountView{},fmt.Errorf("rootfs bind %d remount: %w",index,e)}
  got,e:=os.Stat(target);if e!=nil||!os.SameFile(src,got){return MountView{},ErrBoundary}
 }
 if e=syscall.Mount("",root,"",syscall.MS_REMOUNT|syscall.MS_RDONLY|syscall.MS_NOSUID|syscall.MS_NODEV,"");e!=nil{return MountView{},e}
 v,e:=rootView(root);if e!=nil{return MountView{},fmt.Errorf("rootfs mount view: %w",e)};if len(v.Rules)!=len(p.Binds)+1{return MountView{},fmt.Errorf("rootfs mount count: %w",ErrBoundary)}
 for _,b:=range p.Binds{found:=false;for _,r:=range v.Rules{if r.Path==b.Target&&r.ReadOnly==b.ReadOnly{found=true}};if !found{return MountView{},ErrBoundary}}
 complete=true;return v,nil
}
func verifyRootFS(root string,expected MountView)error{
 actual,e:=rootView(root);if e!=nil||!sameView(actual,expected){return ErrBoundary};return nil
}
func unmountRootFS(root string,expected MountView)error{
 if e:=verifyRootFS(root,expected);e!=nil{return e}
 paths:=make([]string,0,len(expected.Rules));for _,r:=range expected.Rules{paths=append(paths,filepath.Join(root,strings.TrimPrefix(r.Path,"/")))}
 sort.Slice(paths,func(i,j int)bool{return len(paths[i])>len(paths[j])})
 for _,path:=range paths{if e:=syscall.Unmount(path,0);e!=nil{return e}}
 // Keep the original empty reservation directory; no automatic reuse.
 return nil
}

// Verify exact immutable config content before mounting and on every guard.
// The source directory must still be trusted and inaccessible to the agent.
func verifyManagedConfig(path,pin string)error{
 if !hexDigest(pin){return ErrBoundary}
 st,e:=os.Lstat(path);if e!=nil||!st.Mode().IsRegular()||st.Mode().Perm()!=0444||st.Size()<=0||st.Size()>256<<10{return ErrBoundary}
 f,e:=os.Open(path);if e!=nil{return ErrBoundary};defer f.Close()
 opened,e:=f.Stat();if e!=nil||!os.SameFile(st,opened){return ErrBoundary}
 h:=sha256.New();n,e:=io.Copy(h,io.LimitReader(f,(256<<10)+1));if e!=nil||n!=st.Size()||hex.EncodeToString(h.Sum(nil))!=pin{return ErrBoundary};return nil
}
