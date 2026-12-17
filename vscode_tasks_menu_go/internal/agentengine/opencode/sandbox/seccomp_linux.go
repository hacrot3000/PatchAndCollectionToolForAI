//go:build linux && (amd64 || arm64)

package sandbox

import (
 "runtime"
 "syscall"
 "unsafe"
)

// Socket filtering supplements Landlock's TCP port rules: UDP, raw/packet,
// netlink and pathname/abstract Unix socket creation are denied. A private
// connected Unix stream socketpair remains available for subprocess IPC.
// No pre-existing untrusted sockets or io_uring FDs may be inherited.
// This is NOT destination-IP enforcement; a separate host network boundary
// must restrict allowed TCP ports to the authorized gateway endpoint.
const (
 bpfLoad=0x20
 bpfAnd=0x54
 bpfEq=0x15
 bpfGE=0x35
 bpfRet=0x06
 seccompAllow=0x7fff0000
 seccompDeny=0x00050000|uint32(syscall.EPERM)
 seccompKill=0x80000000
)
func stmt(code uint16,k uint32)syscall.SockFilter{return syscall.SockFilter{Code:code,K:k}}
func jump(code uint16,k uint32,jt,jf uint8)syscall.SockFilter{return syscall.SockFilter{Code:code,K:k,Jt:jt,Jf:jf}}
func socketFilter()[]syscall.SockFilter{
 // Audit architectures and syscall numbers are for Linux amd64/arm64 only.
 // Compat/foreign architectures fail closed (including x32).
 arch:=uint32(0xc000003e)
 blocked:=[]uint32{425,426,427,438,101,310,311,321,298,272,308}
 if runtime.GOARCH=="arm64"{arch=0xc00000b7;blocked=[]uint32{425,426,427,438,117,270,271,280,241,97,268}}
 f:=[]syscall.SockFilter{stmt(bpfLoad,4),jump(bpfEq,arch,1,0),stmt(bpfRet,seccompKill),stmt(bpfLoad,0),jump(bpfGE,0x40000000,0,1),stmt(bpfRet,seccompDeny)}
 for _,nr:=range blocked{f=append(f,jump(bpfEq,nr,0,1),stmt(bpfRet,seccompDeny))}
 // seccomp_data.args are u64; these syscall arguments are kernel ints.
 // Test family, base socket type (ignoring only documented creation flags)
 // and protocol. Return directly from the socket-specific branches.
 socket:=[]syscall.SockFilter{
  stmt(bpfLoad,16),jump(bpfEq,syscall.AF_INET,2,0),jump(bpfEq,syscall.AF_INET6,1,0),stmt(bpfRet,seccompDeny),
  stmt(bpfLoad,24),stmt(bpfAnd,^uint32(syscall.SOCK_NONBLOCK|syscall.SOCK_CLOEXEC)),jump(bpfEq,syscall.SOCK_STREAM,1,0),stmt(bpfRet,seccompDeny),
  stmt(bpfLoad,32),jump(bpfEq,0,1,0),jump(bpfEq,syscall.IPPROTO_TCP,0,1),stmt(bpfRet,seccompAllow),stmt(bpfRet,seccompDeny),
 }
 pair:=[]syscall.SockFilter{
  stmt(bpfLoad,16),jump(bpfEq,syscall.AF_UNIX,1,0),stmt(bpfRet,seccompDeny),
  stmt(bpfLoad,24),stmt(bpfAnd,^uint32(syscall.SOCK_NONBLOCK|syscall.SOCK_CLOEXEC)),jump(bpfEq,syscall.SOCK_STREAM,1,0),stmt(bpfRet,seccompDeny),
  stmt(bpfLoad,32),jump(bpfEq,0,1,0),stmt(bpfRet,seccompDeny),stmt(bpfRet,seccompAllow),
 }
 f=append(f,jump(bpfEq,syscall.SYS_SOCKET,0,uint8(len(socket))));f=append(f,socket...)
 f=append(f,jump(bpfEq,syscall.SYS_SOCKETPAIR,0,uint8(len(pair))));f=append(f,pair...)
 return append(f,stmt(bpfRet,seccompAllow))
}
func restrictSockets()error{
 filters:=socketFilter();prog:=syscall.SockFprog{Len:uint16(len(filters)),Filter:&filters[0]}
 // PR_SET_SECCOMP, SECCOMP_MODE_FILTER. No-new-privs was set on this thread.
 _,_,e:=syscall.Syscall6(syscall.SYS_PRCTL,22,2,uintptr(unsafe.Pointer(&prog)),0,0,0)
 runtime.KeepAlive(filters);runtime.KeepAlive(&prog)
 if e!=0{return ErrSandbox};return nil
}
