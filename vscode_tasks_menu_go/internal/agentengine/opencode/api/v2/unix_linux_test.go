//go:build linux

package v2

import (
 "context"
 "fmt"
 "net"
 "net/http"
 "os"
 "path/filepath"
 "sync/atomic"
 "testing"
)
func TestUnixClientChecksKernelPeerBeforeCredential(t *testing.T){
 if os.Geteuid()==0{t.Skip("unprivileged socket peer required")}
 dir,e:=os.MkdirTemp("","td-uds-");if e!=nil{t.Fatal(e)};defer os.RemoveAll(dir)
 path:=filepath.Join(dir,"api.sock");listener,e:=net.Listen("unix",path);if e!=nil{t.Fatal(e)};defer listener.Close()
 var calls atomic.Int32
 s:=&http.Server{Handler:http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){calls.Add(1);if r.Header.Get("Authorization")!="Basic fake"{w.WriteHeader(401);return};w.Header().Set("Content-Type","application/json");fmt.Fprintf(w,`{"version":"2.5.1","pid":42,"paths":{"data":"/private"}}`)})};defer s.Close();go s.Serve(listener)
 exp:=ExpectedIdentity{"2.5.1",42,map[string]string{"data":"/private"}}
 guard:=guardFunc(func(context.Context)(string,error){return "Basic fake",nil})
 endpoint:=UnixEndpoint{path,os.Getpid(),uint32(os.Geteuid())}
 c,e:=NewUnixClient(endpoint,exp,guard);if e!=nil{t.Fatal(e)};if e=c.Probe(context.Background());e!=nil{t.Fatal(e)}
 wrong:=endpoint;wrong.PeerPID++;c,e=NewUnixClient(wrong,exp,guard);if e!=nil{t.Fatal(e)};if e=c.Probe(context.Background());e==nil{t.Fatal("wrong peer PID accepted")}
 wrong=endpoint;wrong.PeerUID++;c,e=NewUnixClient(wrong,exp,guard);if e!=nil{t.Fatal(e)};if e=c.Probe(context.Background());e==nil{t.Fatal("wrong peer UID accepted")}
 link:=filepath.Join(dir,"link.sock");if e=os.Symlink(path,link);e!=nil{t.Fatal(e)};wrong=endpoint;wrong.Path=link;c,e=NewUnixClient(wrong,exp,guard);if e!=nil{t.Fatal(e)};if e=c.Probe(context.Background());e==nil{t.Fatal("symlink socket accepted")}
 if calls.Load()!=1{t.Fatal(calls.Load())}
}
