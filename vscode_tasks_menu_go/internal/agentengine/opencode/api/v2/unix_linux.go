//go:build linux

package v2

import (
 "context"
 "net"
 "net/http"
 "os"
 "path/filepath"
 "syscall"
 "time"
)

// UnixEndpoint is trusted host metadata. The host must additionally pin the
// socket directory and process identity (including start marker), and enforce
// the actual filesystem/network sandbox. Peer UID/PID alone is insufficient.
type UnixEndpoint struct { Path string; PeerPID int; PeerUID uint32 }
func ValidUnixEndpoint(p UnixEndpoint)bool{
 return filepath.IsAbs(p.Path)&&filepath.Clean(p.Path)==p.Path&&len(p.Path)<108&&p.PeerPID>0&&p.PeerUID!=0
}

// NewUnixClient never dials TCP or follows redirects. Kernel peer credentials
// are checked on every new connection, before any HTTP credentials are sent.
// The runtime guard still runs before each request and checks live policy.
func NewUnixClient(endpoint UnixEndpoint,expected ExpectedIdentity,guard RuntimeGuard)(*Client,error){
 if !ValidUnixEndpoint(endpoint){return nil,ErrIdentity}
 c,e:=NewClient("http://127.0.0.1:1",expected,guard);if e!=nil{return nil,e}
 tr:=c.http.Transport
 transport,ok:=tr.(interface{CloseIdleConnections()});if ok{transport.CloseIdleConnections()}
 // NewClient always constructs the standard transport.
 t:=newUnixTransport(endpoint)
 c.http.Transport=t
 return c,nil
}
func newUnixTransport(endpoint UnixEndpoint)*http.Transport{
 return &http.Transport{Proxy:nil,DisableKeepAlives:true,ResponseHeaderTimeout:10*time.Second,MaxResponseHeaderBytes:64<<10,
 DialContext:func(ctx context.Context,network,address string)(net.Conn,error){
  if network!="tcp"||address!="127.0.0.1:1"{return nil,ErrIdentity}
  before,e:=os.Lstat(endpoint.Path);if e!=nil||before.Mode()&os.ModeSocket==0{return nil,ErrIdentity}
  canonical,e:=filepath.EvalSymlinks(endpoint.Path);if e!=nil||canonical!=endpoint.Path{return nil,ErrIdentity}
  conn,e:=(&net.Dialer{Timeout:5*time.Second}).DialContext(ctx,"unix",endpoint.Path);if e!=nil{return nil,ErrIdentity}
  valid:=false;defer func(){if !valid{conn.Close()}}()
  u,ok:=conn.(*net.UnixConn);if !ok{return nil,ErrIdentity};raw,e:=u.SyscallConn();if e!=nil{return nil,ErrIdentity}
  var peer *syscall.Ucred;var peerErr error
  if e=raw.Control(func(fd uintptr){peer,peerErr=syscall.GetsockoptUcred(int(fd),syscall.SOL_SOCKET,syscall.SO_PEERCRED)});e!=nil||peerErr!=nil||peer==nil||int(peer.Pid)!=endpoint.PeerPID||peer.Uid!=endpoint.PeerUID{return nil,ErrIdentity}
  after,e:=os.Lstat(endpoint.Path);if e!=nil||!os.SameFile(before,after){return nil,ErrIdentity}
  valid=true;return conn,nil
 }}
}
