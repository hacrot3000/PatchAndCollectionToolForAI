//go:build linux && (amd64 || arm64)

package sandbox

import (
 "encoding/base64"
 "encoding/binary"
 "encoding/json"
 "errors"
 "os"
 "path/filepath"
 "runtime"
 "strings"
 "syscall"
 "unsafe"
)

// Landlock ABI 6: filesystem read/write/execute, device ioctl, TCP bind/connect,
// abstract Unix sockets and signal scopes. This is defense in depth, NOT a
// network namespace, mount sandbox or protection of all filesystem metadata.
const (
 sysCreate=444
 sysAdd=445
 sysRestrict=446
 createVersion=1
 rulePath=1
 ruleNet=2
 handledFS=uint64(0xffff)
 readFile=uint64(1<<2)
 execute=uint64(1)
 readDir=uint64(1<<3)
 writeFile=uint64(1<<1)
 truncate=uint64(1<<14)
 // No device creation, device ioctl or filesystem socket creation.
 writable=handledFS &^ ((1<<6)|(1<<9)|(1<<11)|(1<<15))
 bindTCP=uint64(1)
 connectTCP=uint64(2)
 oPath=0x200000
)
var ErrSandbox=errors.New("OpenCode kernel sandbox unavailable")

type Policy struct {
 ReadOnly []string
 Writable []string
 Devices []string
 BindPort uint16
 ConnectPorts []uint16
}
type rulesetAttr struct { FS, Net, Scope uint64 }
type netAttr struct { Access, Port uint64 }

func ABI()(int,error){
 r,_,e:=syscall.Syscall(sysCreate,0,0,createVersion);if e!=0||r<6{return 0,ErrSandbox};return int(r),nil
}
func safePath(path string)bool{
 if !filepath.IsAbs(path)||filepath.Clean(path)!=path||path=="/"||len(path)>4096||strings.ContainsRune(path,0){return false}
 for _,bad:=range []string{"/proc","/sys","/dev","/run","/var/run"}{if path==bad||strings.HasPrefix(path,bad+"/"){return false}}
 return true
}
func Validate(p Policy)error{
 if len(p.ReadOnly)==0||len(p.Writable)==0||len(p.ReadOnly)+len(p.Writable)>128||len(p.Devices)>4||len(p.ConnectPorts)>16||p.BindPort<1024{return ErrSandbox}
 seen:=map[string]bool{}
 for _,group:=range [][]string{p.ReadOnly,p.Writable}{for _,path:=range group{if !safePath(path)||seen[path]{return ErrSandbox};seen[path]=true}}
 for _,path:=range p.Devices{
  if seen[path]{return ErrSandbox};seen[path]=true
  switch path{case "/dev/null","/dev/zero","/dev/random","/dev/urandom":default:return ErrSandbox}
 }
 ports:=map[uint16]bool{};for _,port:=range p.ConnectPorts{if port==0||port==p.BindPort||ports[port]{return ErrSandbox};ports[port]=true}
 return nil
}
func Encode(p Policy)(string,error){
 if e:=Validate(p);e!=nil{return "",e};raw,e:=json.Marshal(p);if e!=nil||len(raw)>32768{return "",ErrSandbox};return base64.RawURLEncoding.EncodeToString(raw),nil
}
func Decode(token string)(Policy,error){
 var p Policy;if len(token)>44000{return p,ErrSandbox};raw,e:=base64.RawURLEncoding.DecodeString(token);if e!=nil||len(raw)>32768||json.Unmarshal(raw,&p)!=nil{return p,ErrSandbox};return p,Validate(p)
}
// struct landlock_path_beneath_attr is packed: u64 + s32 (12 bytes).
// Linux amd64 and arm64 (the only targets of this file) are little-endian.
// Use LittleEndian rather than NativeEndian to support the module's Go 1.20
// minimum, while preserving the exact native kernel ABI without padding.
func pathBeneathAttr(access uint64,parentFD int)[12]byte{
 var arg [12]byte
 binary.LittleEndian.PutUint64(arg[:8],access)
 binary.LittleEndian.PutUint32(arg[8:],uint32(parentFD))
 return arg
}
func pathRule(fd int,path string,access uint64,device bool)error{
 real,e:=filepath.EvalSymlinks(path);if e!=nil||real!=path{return ErrSandbox}
 p,e:=syscall.Open(path,oPath|syscall.O_CLOEXEC|syscall.O_NOFOLLOW,0);if e!=nil{return ErrSandbox};defer syscall.Close(p)
 var st syscall.Stat_t;if e=syscall.Fstat(p,&st);e!=nil{return ErrSandbox}
 switch st.Mode&syscall.S_IFMT{
 case syscall.S_IFDIR:if device{return ErrSandbox}
 case syscall.S_IFREG:if device{return ErrSandbox};access &= execute|readFile|writeFile|truncate
 case syscall.S_IFCHR:if !device{return ErrSandbox};access &= readFile|writeFile
 default:return ErrSandbox
 }
 arg:=pathBeneathAttr(access,p)
 _,_,errno:=syscall.Syscall6(sysAdd,uintptr(fd),rulePath,uintptr(unsafe.Pointer(&arg[0])),0,0,0)
 runtime.KeepAlive(&arg);if errno!=0{return ErrSandbox};return nil
}
func portRule(fd int,access uint64,port uint16)error{
 attr:=netAttr{access,uint64(port)}
 _,_,e:=syscall.Syscall6(sysAdd,uintptr(fd),ruleNet,uintptr(unsafe.Pointer(&attr)),0,0,0);runtime.KeepAlive(&attr);if e!=0{return ErrSandbox};return nil
}
// Exec applies restrictions to the calling OS thread and immediately replaces
// the trusted launcher image. Never call this in the TaskDeck server itself.
// All runtime code and descendants inherit the ruleset. The caller must use
// a dedicated UID, curated mounts/workspace, and independently enforced
// network isolation; port allowlists do not restrict destination IPs.
// Supplementary seccomp denies non-TCP sockets; the parent must close all
// unrelated inherited FDs and attest filesystem mounts and network routes.
func Exec(p Policy,binary string,args,env []string)error{
 runtime.LockOSThread()
 // On failure the command must exit, not run an unrestricted fallback.
 if os.Geteuid()==0||Validate(p)!=nil||!safePath(binary)||len(args)==0||args[0]!=binary{return ErrSandbox}
 real,e:=filepath.EvalSymlinks(binary);if e!=nil||real!=binary{return ErrSandbox}
 if _,e:=ABI();e!=nil{return e}
 attr:=rulesetAttr{handledFS,bindTCP|connectTCP,3}
 r,_,errno:=syscall.Syscall(sysCreate,uintptr(unsafe.Pointer(&attr)),unsafe.Sizeof(attr),0);runtime.KeepAlive(&attr);if errno!=0{return ErrSandbox};fd:=int(r);defer syscall.Close(fd)
 for _,path:=range p.ReadOnly{if e:=pathRule(fd,path,execute|readFile|readDir,false);e!=nil{return e}}
 for _,path:=range p.Writable{if e:=pathRule(fd,path,writable,false);e!=nil{return e}}
 for _,path:=range p.Devices{if e:=pathRule(fd,path,readFile|writeFile,true);e!=nil{return e}}
 if e:=portRule(fd,bindTCP,p.BindPort);e!=nil{return e}
 for _,port:=range p.ConnectPorts{if e:=portRule(fd,connectTCP,port);e!=nil{return e}}
 _,_,errno=syscall.Syscall6(syscall.SYS_PRCTL,38,1,0,0,0,0);if errno!=0{return ErrSandbox}
 _,_,errno=syscall.Syscall(sysRestrict,uintptr(fd),0,0);if errno!=0{return ErrSandbox}
 if e:=restrictSockets();e!=nil{return e}
 return syscall.Exec(binary,args,env)
}
