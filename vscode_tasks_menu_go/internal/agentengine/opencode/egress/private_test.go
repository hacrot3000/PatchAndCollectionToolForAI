package egress

import(
 "context"
 "io"
 "net"
 "net/http"
 "strconv"
 "strings"
 "sync/atomic"
 "testing"
 "time"
)
func TestPrivateGatewayTokenScopeAndShutdown(t *testing.T){
 _,policy,grant:=fixture(t);token,e:=NewRuntimeToken();if e!=nil{t.Fatal(e)}
 listener,e:=net.Listen("tcp4","127.0.0.1:0");if e!=nil{t.Fatal(e)};port:=uint16(listener.Addr().(*net.TCPAddr).Port)
 var calls atomic.Int32
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 gateway,e:=servePrivate(ctx,listener,port,grant,token,policy,fixtureKey{},func(g Grant)(http.RoundTripper,error){
  if g!=grant{t.Error("grant changed")}
  return roundTripFunc(func(r *http.Request)(*http.Response,error){calls.Add(1);if r.Header.Get("Authorization")!="Bearer synthetic-provider-key"{t.Error("wrong upstream credential")};return &http.Response{StatusCode:200,Header:http.Header{"Content-Type":{"application/json"}},Body:io.NopCloser(strings.NewReader(`{"ok":true}`))},nil}),nil
 });if e!=nil{t.Fatal(e)};defer gateway.Close()
 client:=&http.Client{Timeout:3*time.Second}
 for _,tc:=range []struct{path,token,host string;code int}{{grant.Route,"bad","",403},{"/other",token,"",403},{grant.Route,token,"other",403},{grant.Route,token,"",200}}{
  req,e:=http.NewRequest("POST","http://127.0.0.1:"+strconv.Itoa(int(port))+tc.path,strings.NewReader("{}"));if e!=nil{t.Fatal(e)};req.Header.Set("Authorization","Bearer "+tc.token);req.Header.Set("Content-Type","application/json");if tc.host!=""{req.Host=tc.host}
  resp,e:=client.Do(req);if e!=nil{t.Fatal(e)};resp.Body.Close();if resp.StatusCode!=tc.code{t.Fatal(tc,resp.StatusCode)}
 }
 if calls.Load()!=1{t.Fatal(calls.Load())}
 cancel();select{case <-gateway.Done():case <-time.After(3*time.Second):t.Fatal("gateway did not close")}
 if e=gateway.Err();e!=nil{t.Fatal(e)}
}
