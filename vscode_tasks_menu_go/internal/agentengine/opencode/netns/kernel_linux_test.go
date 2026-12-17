//go:build linux && (amd64 || arm64)

package netns

import(
 "context"
 "fmt"
 "io"
 "net"
 "net/http"
 "os"
 "strconv"
 "testing"
 "time"
)

// Explicit privileged fixture only. The workflow provisions a disposable
// namespace with loopback only, then removes it. No production credentials.
func TestKernelNamespaceIsolation(t *testing.T){
 path:=os.Getenv("TD_TEST_NETNS");if path==""{t.Skip("requires disposable administrator namespace")}
 ctx,cancel:=context.WithTimeout(context.Background(),15*time.Second);defer cancel()
 ns,e:=Pin(path);if e!=nil{t.Fatal(e)}
 // Same port can have completely different listeners in host and namespace.
 host,e:=net.Listen("tcp4","127.0.0.1:0");if e!=nil{t.Fatal(e)};defer host.Close()
 port:=uint16(host.Addr().(*net.TCPAddr).Port)
 isolated,e:=Listen(ctx,ns,port);if e!=nil{t.Fatal(e)};defer isolated.Close()
 h:=&http.Server{Handler:http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){fmt.Fprint(w,"host")})};defer h.Close();go h.Serve(host)
 n:=&http.Server{Handler:http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){fmt.Fprint(w,"isolated")})};defer n.Close();go n.Serve(isolated)
 url:="http://127.0.0.1:"+strconv.Itoa(int(port))
 local:=&http.Client{Timeout:3*time.Second,Transport:&http.Transport{Proxy:nil,DisableKeepAlives:true}}
 remote:=&http.Client{Timeout:3*time.Second,Transport:&http.Transport{Proxy:nil,DisableKeepAlives:true,DialContext:func(ctx context.Context,_,_ string)(net.Conn,error){return Dial(ctx,ns,port)}}}
 for _,tc:=range []struct{c *http.Client;want string}{{local,"host"},{remote,"isolated"},{local,"host"}}{
  resp,e:=tc.c.Get(url);if e!=nil{t.Fatal(e)};b,e:=io.ReadAll(resp.Body);resp.Body.Close();if e!=nil||string(b)!=tc.want{t.Fatal(string(b),e)}
 }
 bad:=ns;bad.Ino++;called:=false;if e=Run(ctx,bad,func()error{called=true;return nil});e==nil||called{t.Fatal("stale inode admitted")}
}
