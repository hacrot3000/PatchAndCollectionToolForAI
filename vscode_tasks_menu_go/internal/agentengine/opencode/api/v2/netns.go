package v2

import(
 "context"
 "net"
 "net/http"
 "strconv"
 "time"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/netns"
)
// NewNamespaceClient dials only the pinned namespace, never host loopback.
func NewNamespaceClient(ns netns.Ref,port uint16,expected ExpectedIdentity,guard RuntimeGuard)(*Client,error){
 if !ns.Valid()||port<1024{return nil,ErrIdentity}
 endpoint:="http://127.0.0.1:"+strconv.Itoa(int(port));c,e:=NewClient(endpoint,expected,guard);if e!=nil{return nil,e}
 c.http.Transport=&http.Transport{Proxy:nil,DisableKeepAlives:true,ResponseHeaderTimeout:10*time.Second,MaxResponseHeaderBytes:64<<10,DialContext:func(ctx context.Context,network,address string)(net.Conn,error){
  if network!="tcp"||address!="127.0.0.1:"+strconv.Itoa(int(port)){return nil,ErrIdentity};return netns.Dial(ctx,ns,port)
 }}
 return c,nil
}
