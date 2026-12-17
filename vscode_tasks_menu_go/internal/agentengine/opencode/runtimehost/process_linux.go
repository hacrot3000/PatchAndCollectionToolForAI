//go:build linux && (amd64 || arm64)

package runtimehost

import (
 "crypto/sha256"
 "encoding/hex"
 "io"
 "os"
 "path/filepath"
 "strconv"
 "strings"
 "sync"
 "syscall"
)

// Linux syscall numbers are identical on the explicitly supported amd64 and
// arm64 architectures. Older kernels fail closed; never fall back to kill(pid).
const ( sysPIDFDOpen=434; sysPIDFDSendSignal=424; maxExecutableBytes=512<<20 )

type ProcessEvidence struct { StartMarker, BinarySHA256 string; UID uint32; MountNS, NetNS, PIDNS, UserNS, Cgroup string }
func procStart(raw string)(string,error){
 end:=strings.LastIndex(raw,")");if end<0||end+2>=len(raw)||raw[end+1]!=' ' {return "",ErrBoundary};fields:=strings.Fields(raw[end+2:]);if len(fields)<20||fields[0]=="Z"||fields[0]=="X"||fields[0]=="x"{return "",ErrBoundary};if n,e:=strconv.ParseUint(fields[19],10,64);e!=nil||n==0{return "",ErrBoundary};return fields[19],nil
}
func processEvidence(pid int)(ProcessEvidence,error){
 if pid<=0{return ProcessEvidence{},ErrBoundary};root:=filepath.Join("/proc",strconv.Itoa(pid));boot,e:=os.ReadFile("/proc/sys/kernel/random/boot_id");if e!=nil||len(strings.TrimSpace(string(boot)))!=36{return ProcessEvidence{},ErrBoundary};stat,e:=os.ReadFile(filepath.Join(root,"stat"));if e!=nil{return ProcessEvidence{},ErrBoundary};start,e:=procStart(string(stat));if e!=nil{return ProcessEvidence{},e};out:=ProcessEvidence{StartMarker:strings.TrimSpace(string(boot))+":"+start}
 status,e:=os.ReadFile(filepath.Join(root,"status"));if e!=nil{return ProcessEvidence{},ErrBoundary};found:=false;for _,line:=range strings.Split(string(status),"\n"){if strings.HasPrefix(line,"Uid:"){f:=strings.Fields(line);if len(f)!=5{return ProcessEvidence{},ErrBoundary};n,e:=strconv.ParseUint(f[1],10,32);if e!=nil||f[1]!=f[2]||f[1]!=f[3]||f[1]!=f[4]{return ProcessEvidence{},ErrBoundary};out.UID=uint32(n);found=true;break}};if !found{return ProcessEvidence{},ErrBoundary}
 for name,dst:=range map[string]*string{"mnt":&out.MountNS,"net":&out.NetNS,"pid":&out.PIDNS,"user":&out.UserNS}{v,e:=os.Readlink(filepath.Join(root,"ns",name));if e!=nil||v==""{return ProcessEvidence{},ErrBoundary};*dst=v};cg,e:=os.ReadFile(filepath.Join(root,"cgroup"));if e!=nil||len(cg)==0||len(cg)>65536{return ProcessEvidence{},ErrBoundary};out.Cgroup=string(cg)
 f,e:=os.Open(filepath.Join(root,"exe"));if e!=nil{return ProcessEvidence{},ErrBoundary};defer f.Close();st,e:=f.Stat();if e!=nil||!st.Mode().IsRegular()||st.Size()<=0||st.Size()>maxExecutableBytes{return ProcessEvidence{},ErrBoundary};h:=sha256.New();n,e:=io.Copy(h,io.LimitReader(f,maxExecutableBytes+1));if e!=nil||n!=st.Size(){return ProcessEvidence{},ErrBoundary};out.BinarySHA256=hex.EncodeToString(h.Sum(nil));again,e:=os.ReadFile(filepath.Join(root,"stat"));if e!=nil{return ProcessEvidence{},ErrBoundary};end,e:=procStart(string(again));if e!=nil||end!=start{return ProcessEvidence{},ErrBoundary};return out,nil
}
// ObserveProcess is observational only, not a sandbox or authorization proof.
func ObserveProcess(pid int)(ProcessEvidence,error){return processEvidence(pid)}

// PinnedProcess owns a kernel pidfd. The descriptor identifies the original
// task even if its numeric PID is reused. It never targets a process group.
// The host driver must separately verify its cgroup and descendant policy.
type PinnedProcess struct{mu sync.Mutex;fd int;valid bool;Evidence ProcessEvidence}
func pidfdSignal(fd int,sig syscall.Signal)error{_,_,errno:=syscall.Syscall6(sysPIDFDSendSignal,uintptr(fd),uintptr(sig),0,0,0,0);if errno!=0{return errno};return nil}
func PinProcess(p ProcessIdentity,uid uint32)(*PinnedProcess,error){
 if p.PID<=0||p.StartMarker==""||!hexDigest(p.BinarySHA256){return nil,ErrBoundary};fd,_,errno:=syscall.Syscall(sysPIDFDOpen,uintptr(p.PID),0,0);if errno!=0{return nil,ErrBoundary};ok:=false;defer func(){if !ok{syscall.Close(int(fd))}}();if e:=pidfdSignal(int(fd),0);e!=nil{return nil,ErrBoundary};ev,e:=processEvidence(p.PID);if e!=nil||ev.StartMarker!=p.StartMarker||ev.BinarySHA256!=p.BinarySHA256||ev.UID!=uid{return nil,ErrBoundary};if e=pidfdSignal(int(fd),0);e!=nil{return nil,ErrBoundary};ok=true;return &PinnedProcess{fd:int(fd),valid:true,Evidence:ev},nil
}
func(p *PinnedProcess)Terminate()error{if p==nil{return ErrBoundary};p.mu.Lock();defer p.mu.Unlock();if !p.valid||p.fd<0{return ErrBoundary};return pidfdSignal(p.fd,syscall.SIGTERM)}
func(p *PinnedProcess)Close()error{if p==nil{return nil};p.mu.Lock();defer p.mu.Unlock();if !p.valid||p.fd<0{return nil};e:=syscall.Close(p.fd);p.fd=-1;p.valid=false;return e}
