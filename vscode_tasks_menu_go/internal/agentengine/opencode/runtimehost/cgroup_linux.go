//go:build linux && (amd64 || arm64)

package runtimehost

import (
 "context"
 "io"
 "os"
 "path/filepath"
 "strconv"
 "strings"
 "syscall"
 "time"
)

const cgroup2Magic=0x63677270
const cgroupMount="/sys/fs/cgroup"

// CgroupLimits is an explicit host resource budget, not a model setting.
// CPUQuota is microseconds per 100ms; PIDs includes threads.
type CgroupLimits struct { MemoryBytes, PIDs, CPUQuota int64 }
type CgroupManager struct {root string; limits CgroupLimits}
type CgroupReceipt struct { Name string; Dev, Ino uint64; Limits CgroupLimits }

func validCgroupLimits(l CgroupLimits)bool{
 return l.MemoryBytes>=64<<20&&l.MemoryBytes<=1<<40&&l.PIDs>=16&&l.PIDs<=65536&&l.CPUQuota>=1000&&l.CPUQuota<=25600000
}
func cgroupName(i LaunchIntent)(string,error){
 if !validIntent(i)||len(i.LaunchID)!=32||!strings.HasPrefix(i.Key,strings.ToLower(i.Key)){return "",ErrBoundary}
 if _,e:=strconv.ParseUint(i.LaunchID[:16],16,64);e!=nil{return "",ErrBoundary}
 if _,e:=strconv.ParseUint(i.LaunchID[16:],16,64);e!=nil||strings.ToLower(i.LaunchID)!=i.LaunchID{return "",ErrBoundary}
 return "td-"+i.Key+"-"+i.LaunchID,nil
}
// OpenCgroups requires a dedicated, already delegated cgroup-v2 subtree,
// under the host mount with memory/pids/cpu controllers enabled. It never
// changes controller settings or kills processes in the parent subtree.
// The host administrator must prevent renaming/mount replacement of the
// subtree and must use a runtime UID distinct from its owner. This is
// resource/process containment, NOT filesystem or network isolation.
func OpenCgroups(root string,limits CgroupLimits)(*CgroupManager,error){
 if !validCgroupLimits(limits)||!filepath.IsAbs(root)||filepath.Clean(root)!=root||root==cgroupMount||!within(cgroupMount,root){return nil,ErrBoundary}
 real,e:=filepath.EvalSymlinks(root);if e!=nil||real!=root{return nil,ErrBoundary}
 mountInfo,e:=os.ReadFile("/proc/self/mountinfo");if e!=nil{return nil,ErrBoundary};fullMount:=false
 for _,line:=range strings.Split(string(mountInfo),"\n"){parts:=strings.SplitN(line," - ",2);if len(parts)!=2{continue};f:=strings.Fields(parts[0]);tail:=strings.Fields(parts[1]);if len(f)>=6&&len(tail)>0&&f[3]=="/"&&f[4]==cgroupMount&&tail[0]=="cgroup2"{fullMount=true}}
 if !fullMount{return nil,ErrBoundary}
 m:=&CgroupManager{root,limits};f,e:=openCgroupDir(root);if e!=nil{return nil,e};defer f.Close()
 raw,e:=readCgroup(f,"cgroup.subtree_control");if e!=nil{return nil,e};controllers:=map[string]bool{};for _,s:=range strings.Fields(raw){controllers[s]=true};if !controllers["memory"]||!controllers["pids"]||!controllers["cpu"]{return nil,ErrBoundary}
 return m,nil
}
func openCgroupDir(path string)(*os.File,error){
 fd,e:=syscall.Open(path,syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC,0);if e!=nil{return nil,ErrBoundary}
 f:=os.NewFile(uintptr(fd),path);var fs syscall.Statfs_t;var st syscall.Stat_t
 if e=syscall.Fstatfs(fd,&fs);e!=nil||uint64(fs.Type)!=cgroup2Magic{f.Close();return nil,ErrBoundary}
 if e=syscall.Fstat(fd,&st);e!=nil||st.Uid!=uint32(os.Geteuid())||st.Mode&0022!=0{f.Close();return nil,ErrBoundary}
 return f,nil
}
func openCgroupControl(dir *os.File,name string,write bool)(*os.File,error){
 flag:=syscall.O_RDONLY;if write{flag=syscall.O_WRONLY}
 fd,e:=syscall.Openat(int(dir.Fd()),name,flag|syscall.O_NOFOLLOW|syscall.O_CLOEXEC,0);if e!=nil{return nil,ErrBoundary}
 f:=os.NewFile(uintptr(fd),name);var st syscall.Stat_t
 if e=syscall.Fstat(fd,&st);e!=nil||st.Mode&syscall.S_IFMT!=syscall.S_IFREG||st.Uid!=uint32(os.Geteuid())||st.Mode&0022!=0{f.Close();return nil,ErrBoundary}
 return f,nil
}
func readCgroup(dir *os.File,name string)(string,error){
 f,e:=openCgroupControl(dir,name,false);if e!=nil{return "",e};defer f.Close();b,e:=io.ReadAll(io.LimitReader(f,65537));if e!=nil||len(b)>65536{return "",ErrBoundary};return strings.TrimSpace(string(b)),nil
}
func writeCgroup(dir *os.File,name,value string)error{
 f,e:=openCgroupControl(dir,name,true);if e!=nil{return e};defer f.Close();n,e:=io.WriteString(f,value);if e!=nil||n!=len(value){return ErrBoundary};return nil
}
func limitValues(l CgroupLimits)map[string]string{return map[string]string{"memory.max":strconv.FormatInt(l.MemoryBytes,10),"pids.max":strconv.FormatInt(l.PIDs,10),"cpu.max":strconv.FormatInt(l.CPUQuota,10)+" 100000"}}
func cgroupPopulated(dir *os.File)(bool,error){
 raw,e:=readCgroup(dir,"cgroup.events");if e!=nil{return false,e};return parsePopulated(raw)
}
func parsePopulated(raw string)(bool,error){
 found:=false;value:=false
 for _,line:=range strings.Split(raw,"\n"){f:=strings.Fields(line);if len(f)==0||f[0]!="populated"{continue};if found||len(f)!=2||(f[1]!="0"&&f[1]!="1"){return false,ErrBoundary};found=true;value=f[1]=="1"}
 if !found{return false,ErrBoundary};return value,nil
}
// Prepare exclusively creates a leaf and returns its directory FD. The
// launcher uses clone3(CLONE_INTO_CGROUP) so there is no spawn/move race.
// A failed reservation is not reused; its evidence is retained.
func(m *CgroupManager) Prepare(i LaunchIntent,uid uint32)(CgroupReceipt,*os.File,error){
 if m==nil||uid==0||uid==uint32(os.Geteuid()){return CgroupReceipt{},nil,ErrBoundary}
 name,e:=cgroupName(i);if e!=nil{return CgroupReceipt{},nil,e};parent,e:=openCgroupDir(m.root);if e!=nil{return CgroupReceipt{},nil,e};defer parent.Close()
 path:=filepath.Join(m.root,name);if e=os.Mkdir(path,0755);e!=nil{return CgroupReceipt{},nil,ErrBoundary}
 dir,e:=openCgroupDir(path);if e!=nil{return CgroupReceipt{},nil,e};ok:=false;defer func(){if !ok{dir.Close()}}()
 var st syscall.Stat_t;if e=syscall.Fstat(int(dir.Fd()),&st);e!=nil{return CgroupReceipt{},nil,ErrBoundary}
 rec:=CgroupReceipt{name,uint64(st.Dev),st.Ino,m.limits}
 populated,e:=cgroupPopulated(dir);if e!=nil||populated{return CgroupReceipt{},nil,ErrBoundary}
 for k,v:=range limitValues(m.limits){if e=writeCgroup(dir,k,v);e!=nil{return CgroupReceipt{},nil,e}}
 // Require cgroup.kill support before launch; do not fall back to numeric PID.
 kill,e:=openCgroupControl(dir,"cgroup.kill",true);if e!=nil{return CgroupReceipt{},nil,e};kill.Close()
 if e=m.check(dir,rec);e!=nil{return CgroupReceipt{},nil,e};ok=true;return rec,dir,nil
}
func(m *CgroupManager) check(dir *os.File,r CgroupReceipt)error{
 if m==nil||r.Limits!=m.limits{return ErrBoundary};var st syscall.Stat_t
 if e:=syscall.Fstat(int(dir.Fd()),&st);e!=nil||uint64(st.Dev)!=r.Dev||st.Ino!=r.Ino{return ErrBoundary}
 for k,v:=range limitValues(r.Limits){actual,e:=readCgroup(dir,k);if e!=nil||actual!=v{return ErrBoundary}}
 // The runtime cannot change its membership or delegate a child cgroup.
 for _,name:=range []string{"cgroup.procs","cgroup.threads","cgroup.subtree_control"}{f,e:=openCgroupControl(dir,name,false);if e!=nil{return e};f.Close()}
 return nil
}
func(m *CgroupManager) open(i LaunchIntent,r CgroupReceipt)(*os.File,error){
 if m==nil{return nil,ErrBoundary};name,e:=cgroupName(i);if e!=nil||name!=r.Name{return nil,ErrBoundary}
 f,e:=openCgroupDir(filepath.Join(m.root,name));if e!=nil{return nil,e};if e=m.check(f,r);e!=nil{f.Close();return nil,e};return f,nil
}
func(m *CgroupManager) Inspect(i LaunchIntent,r CgroupReceipt,ev ProcessEvidence)error{
 f,e:=m.open(i,r);if e!=nil{return e};defer f.Close()
 rel,e:=filepath.Rel(cgroupMount,filepath.Join(m.root,r.Name));if e!=nil||strings.TrimSpace(ev.Cgroup)!="0::/"+filepath.ToSlash(rel)||ev.UID==0||ev.UID==uint32(os.Geteuid()){return ErrBoundary}
 populated,e:=cgroupPopulated(f);if e!=nil||!populated{return ErrBoundary};return nil
}
// Kill targets only the exact recorded leaf and all descendants via kernel
// cgroup.kill, even if the original leader has exited. It never removes the
// leaf or permits generation reuse. On timeout retain the reservation.
func(m *CgroupManager) Kill(ctx context.Context,i LaunchIntent,r CgroupReceipt)error{
 if ctx==nil||ctx.Err()!=nil{return ErrBoundary};f,e:=m.open(i,r);if e!=nil{return e};defer f.Close()
 if e=writeCgroup(f,"cgroup.kill","1");e!=nil{return e};tick:=time.NewTicker(50*time.Millisecond);defer tick.Stop()
 for{populated,e:=cgroupPopulated(f);if e!=nil{return e};if !populated{return nil};select{case <-ctx.Done():return ctx.Err();case <-tick.C:}}
}

// soleCgroupProcess checks process leaders, not individual threads. This is
// a point-in-time observation; a separate native admission fence is required
// to prove that no later subprocess or tool can be started for the old turn.
func soleCgroupProcess(raw string,pid int)bool{
 if pid<=0{return false}
 fields:=strings.Fields(raw);if len(fields)!=1{return false}
 // Reject noncanonical or ambiguous kernel output.
 return fields[0]==strconv.Itoa(pid)
}

// NoDescendants verifies the exact original leaf and confirms it contains
// only the server process, with no nested cgroups or delegated controllers.
// Never infer quiescence merely from a populated cgroup.
func(m *CgroupManager) NoDescendants(i LaunchIntent,r CgroupReceipt,pid int)error{
 f,e:=m.open(i,r);if e!=nil{return e};defer f.Close()
 children,e:=f.ReadDir(-1);if e!=nil{return ErrBoundary}
 for _,child:=range children{if child.IsDir()||child.Type()&os.ModeSymlink!=0{return ErrBoundary}}
 controllers,e:=readCgroup(f,"cgroup.subtree_control");if e!=nil||controllers!=""{return ErrBoundary}
 populated,e:=cgroupPopulated(f);if e!=nil||!populated{return ErrBoundary}
 procs,e:=readCgroup(f,"cgroup.procs");if e!=nil||!soleCgroupProcess(procs,pid){return ErrBoundary}
 return m.check(f,r)
}

// Empty checks the exact original cgroup leaf and confirms all processes
// and descendants are gone. A missing leaf is not positive evidence.
func(m *CgroupManager) Empty(i LaunchIntent,r CgroupReceipt)error{
 f,e:=m.open(i,r);if e!=nil{return e};defer f.Close()
 entries,e:=f.ReadDir(-1);if e!=nil{return ErrBoundary}
 for _,entry:=range entries{if entry.IsDir()||entry.Type()&os.ModeSymlink!=0{return ErrBoundary}}
 controllers,e:=readCgroup(f,"cgroup.subtree_control");if e!=nil||controllers!=""{return ErrBoundary}
 populated,e:=cgroupPopulated(f);if e!=nil||populated{return ErrBoundary}
 procs,e:=readCgroup(f,"cgroup.procs");if e!=nil||procs!=""{return ErrBoundary}
 return m.check(f,r)
}
