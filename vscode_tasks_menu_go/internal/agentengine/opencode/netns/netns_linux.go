//go:build linux && (amd64 || arm64)

package netns

import(
 "context"
 "net"
 "os"
 "path/filepath"
 "runtime"
 "strconv"
 "syscall"
 "time"
)
const nsfsMagic=0x6e736673
const nsGetType=0xb703
func setns(fd int)error{nr:=uintptr(308);if runtime.GOARCH=="arm64"{nr=268};_,_,e:=syscall.Syscall(nr,uintptr(fd),syscall.CLONE_NEWNET,0);if e!=0{return ErrBoundary};return nil}
func statRef(f *os.File)(Ref,error){
 var st syscall.Stat_t;var fs syscall.Statfs_t
 if e:=syscall.Fstat(int(f.Fd()),&st);e!=nil{return Ref{},ErrBoundary}
 if e:=syscall.Fstatfs(int(f.Fd()),&fs);e!=nil||uint64(fs.Type)!=nsfsMagic{return Ref{},ErrBoundary}
 typ,_,e:=syscall.Syscall(syscall.SYS_IOCTL,f.Fd(),nsGetType,0);if e!=0||typ!=syscall.CLONE_NEWNET{return Ref{},ErrBoundary}
 return Ref{Dev:uint64(st.Dev),Ino:st.Ino},nil
}
func open(path string)(*os.File,Ref,error){
 fd,e:=syscall.Open(path,syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW,0);if e!=nil{return nil,Ref{},ErrBoundary}
 f:=os.NewFile(uintptr(fd),path);r,e:=statRef(f);if e!=nil{f.Close();return nil,Ref{},e};r.Path=path;return f,r,nil
}
// Pin accepts only a root-owned, non-writable administrator namespace mount
// under /run/netns. The provisioner must reserve it exclusively per runtime,
// ensure no other service or agent shares it, and keep the mount stable.
func Pin(path string)(Ref,error){
 if !filepath.IsAbs(path)||filepath.Clean(path)!=path||filepath.Dir(path)!="/run/netns"{return Ref{},ErrBoundary}
 for _,parent:=range []string{"/run","/run/netns"}{st,e:=os.Lstat(parent);if e!=nil||!st.IsDir()||st.Mode().Perm()&0022!=0{return Ref{},ErrBoundary};v,ok:=st.Sys().(*syscall.Stat_t);if !ok||v.Uid!=0{return Ref{},ErrBoundary}}
 f,r,e:=open(path);if e!=nil{return Ref{},e};defer f.Close()
 if !r.Valid(){return Ref{},ErrBoundary}
 if e=Run(context.Background(),r,func()error{return nil});e!=nil{return Ref{},e};return r,nil
}
func onlyLoopback(interfaces []net.Interface,addresses func(net.Interface)([]net.Addr,error))error{
 if len(interfaces)!=1{return ErrBoundary}
 lo:=interfaces[0];if lo.Name!="lo"||lo.Flags&net.FlagLoopback==0||lo.Flags&net.FlagUp==0{return ErrBoundary}
 addrs,e:=addresses(lo);if e!=nil{return ErrBoundary}
 ipv4:=false
 for _,addr:=range addrs{ip,_,e:=net.ParseCIDR(addr.String());if e!=nil||!ip.IsLoopback(){return ErrBoundary};if ip.Equal(net.IPv4(127,0,0,1)){ipv4=true}}
 if !ipv4{return ErrBoundary};return nil
}
func verifyInterfaces()error{ifs,e:=net.Interfaces();if e!=nil{return ErrBoundary};return onlyLoopback(ifs,func(i net.Interface)([]net.Addr,error){return i.Addrs()})}
// Run invokes a synchronous host operation on a dedicated locked OS thread
// inside the pinned namespace. fn must not launch asynchronous goroutines
// that expect to inherit the namespace. The original thread is restored
// before success; a failed restore retires that OS thread, never returning
// it to the scheduler. No callback is invoked if identity/isolation fails.
func Run(ctx context.Context,r Ref,fn func()error)error{
 if ctx==nil||ctx.Err()!=nil||!r.Valid()||fn==nil{return ErrBoundary}
 result:=make(chan error,1)
 go func(){
  runtime.LockOSThread()
  restored:=true;defer func(){if restored{runtime.UnlockOSThread()}}()
  // /proc/thread-self is a kernel symlink, intentionally followed here.
  original,e:=os.Open("/proc/thread-self/ns/net");if e!=nil{result<-ErrBoundary;return};defer original.Close()
  prior,e:=statRef(original);if e!=nil||prior.Dev==r.Dev&&prior.Ino==r.Ino{result<-ErrBoundary;return}
  target,actual,e:=open(r.Path);if e!=nil{result<-ErrBoundary;return};defer target.Close()
  if actual!=r||ctx.Err()!=nil{result<-ErrBoundary;return}
  if e=setns(int(target.Fd()));e!=nil{result<-e;return};restored=false
  // Never leak a changed namespace even if a trusted callback panics.
  defer func(){if !restored{if setns(int(original.Fd()))==nil{restored=true}}}()
  e=verifyInterfaces();if e==nil&&ctx.Err()==nil{e=fn()}else{e=ErrBoundary}
  if restore:=setns(int(original.Fd()));restore!=nil{result<-ErrBoundary;return};restored=true
  result<-e
 }()
 // Wait for restoration even on cancellation; never report a failed launch
 // while the callback is still capable of spawning a process.
 return <-result
}
func Verify(ctx context.Context,r Ref)error{return Run(ctx,r,func()error{return nil})}
// Listen creates a private IPv4 loopback listener inside the namespace.
// Only a trusted gateway handler should receive this listener; the handler
// itself runs outside the namespace and may contact the authorized upstream.
func Listen(ctx context.Context,r Ref,port uint16)(net.Listener,error){
 if port<1024{return nil,ErrBoundary}
 var listener net.Listener
 e:=Run(ctx,r,func()error{var err error;listener,err=net.Listen("tcp4","127.0.0.1:"+strconv.Itoa(int(port)));return err})
 if e!=nil{if listener!=nil{listener.Close()};return nil,e};return listener,nil
}
// Dial creates the socket synchronously on the locked thread (not through
// a DNS/happy-eyeballs goroutine). Only the exact local IPv4 port is allowed.
// Nonblocking connect keeps a malicious/full backlog from hanging the host.
func Dial(ctx context.Context,r Ref,port uint16)(net.Conn,error){
 if port<1024{return nil,ErrBoundary}
 var file *os.File
 e:=Run(ctx,r,func()error{
  fd,err:=syscall.Socket(syscall.AF_INET,syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC|syscall.SOCK_NONBLOCK,syscall.IPPROTO_TCP);if err!=nil{return ErrBoundary}
  f:=os.NewFile(uintptr(fd),"netns-api");err=syscall.Connect(fd,&syscall.SockaddrInet4{Port:int(port),Addr:[4]byte{127,0,0,1}})
  if err!=nil&&err!=syscall.EINPROGRESS{f.Close();return ErrBoundary};file=f;return nil
 })
 if e!=nil{if file!=nil{file.Close()};return nil,e};defer file.Close()
 conn,e:=net.FileConn(file);if e!=nil{return nil,ErrBoundary}
 // The first HTTP write observes connect failure via the Go poller.
 // A bounded deadline prevents an unresolved handshake from hanging.
 if ctx.Err()!=nil{conn.Close();return nil,ctx.Err()}
 deadline:=time.Now().Add(5*time.Second);if d,ok:=ctx.Deadline();ok&&d.Before(deadline){deadline=d}
 if e=conn.SetWriteDeadline(deadline);e!=nil{conn.Close();return nil,e};return conn,nil
}
