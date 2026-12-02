package agentchat

import (
 "bufio"
 "context"
 "crypto/tls"
 "encoding/json"
 "io"
 "net"
 "net/http"
 "net/http/httptest"
 "reflect"
 "strings"
 "sync/atomic"
 "testing"
 "time"
)

func TestProviderConnectionPoolPolicyAndIsolation(t *testing.T){
 x,p:=affinityFixture(t)
 on,off:=true,false
 p.CacheConnectionReuse=&on
 scopeKey:=ProviderAffinityKey(x,p,"model")
 endpoint,e:=p.APIURL(p.APIType);if e!=nil{t.Fatal(e)}
 scope:=providerPoolScope{scopeKey,endpoint}
 ctx:=WithProviderAffinity(context.Background(),p,scopeKey)
 client,closeClient:=providerAttemptClient(ctx,p,"key");defer closeClient()
 if _,ok:=client.Transport.(scopedProviderRoundTripper);!ok{t.Fatal("bound opt-in did not get scoped client")}
 client,closeClient=providerAttemptClient(context.Background(),p,"key");defer closeClient()
 if tr,ok:=client.Transport.(*http.Transport);!ok||!tr.DisableKeepAlives{t.Fatal("unbound request unexpectedly pooled")}
 p.CacheConnectionReuse=&off
 client,closeClient=providerAttemptClient(ctx,p,"key");defer closeClient()
 if tr,ok:=client.Transport.(*http.Transport);!ok||!tr.DisableKeepAlives{t.Fatal("default request unexpectedly pooled")}
 p.CacheConnectionReuse=&on
 p.CacheAffinity="off"
 ctx=WithProviderAffinity(context.Background(),p,scopeKey)
 client,closeClient=providerAttemptClient(ctx,p,"key");defer closeClient()
 if _,ok:=client.Transport.(scopedProviderRoundTripper);!ok{t.Fatal("local scope incorrectly depends on transmitted header")}
 req,e:=newProviderRequest(ctx,endpoint,"key",[]byte("{}"));if e!=nil||req.Header.Get("X-Session-Id")!=""{t.Fatal("opt-in leaked disabled affinity")}
 ips:=[]net.IPAddr{{IP:net.ParseIP("8.8.8.8")},{IP:net.ParseIP("1.1.1.1")},{IP:net.ParseIP("8.8.8.8")}}
 addresses,e:=providerPoolAddresses(ips,p);if e!=nil||!reflect.DeepEqual(addresses,[]string{"1.1.1.1","8.8.8.8"}){t.Fatal(addresses,e)}
 if _,e=providerPoolAddresses(append(ips,net.IPAddr{IP:net.ParseIP("127.0.0.1")}),p);e==nil{t.Fatal("mixed DNS accepted")}
 b:=providerPoolBinding(p,scope,RunCredentialFingerprint([]byte("key")),addresses)
 if b==providerPoolBinding(p,scope,RunCredentialFingerprint([]byte("other")),addresses)||b==providerPoolBinding(p,scope,RunCredentialFingerprint([]byte("key")),addresses[:1]){t.Fatal("credential/DNS changes did not isolate")}
 p.TrustedSharedIPs=[]string{"100.64.0.9"}
 if b==providerPoolBinding(p,scope,RunCredentialFingerprint([]byte("key")),addresses){t.Fatal("trust change did not isolate")}
 pool:=providerConnectionPool{};defer pool.clear()
 now:=time.Now()
 makeT:=func()*http.Transport{return newPinnedPoolTransport("gateway.example","443",addresses)}
 a:=pool.get(scope.key,b,now,makeT)
 if a!=pool.get(scope.key,b,now,makeT)||a.Proxy!=nil||a.DisableKeepAlives||a.TLSNextProto==nil||a.MaxIdleConnsPerHost!=1||a.IdleConnTimeout!=providerPoolIdle{t.Fatal("wrong pool transport")}
 if a==pool.get(scope.key,"changed",now,makeT){t.Fatal("changed binding reused")}
 if a==pool.get("other",b,now,makeT){t.Fatal("cross-conversation reuse")}
 old:=pool.get(scope.key,b,now,makeT)
 pool.finish(scope.key,old,now,false)
 if old==pool.get(scope.key,b,now.Add(providerPoolIdle),makeT){t.Fatal("expired transport reused")}
 if c,e:=a.DialContext(context.Background(),"tcp","other.example:443");e==nil{c.Close();t.Fatal("cross-endpoint dial allowed")}
 for i:=0;i<providerPoolLimit+3;i++{pool.get(BodyDigest([]byte{byte(i)}),b,now,makeT)}
 if len(pool.entries)>providerPoolLimit{t.Fatal("unbounded pool")}
}


func TestProviderPoolTLSReuseAfterLongResponseAndFreshDNS(t *testing.T){
 var count atomic.Int32
 srv:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  n:=count.Add(1)
  if r.Method!=http.MethodPost{t.Error("wrong method")}
  if n==3{
   // Simulate a gateway closing the socket after receiving a POST.
   c,_,e:=w.(http.Hijacker).Hijack();if e!=nil{t.Error(e);return};c.Close();return
  }
  w.Header().Set("Content-Type","text/event-stream")
  io.WriteString(w,"data: [DONE]\n\n")
 }))
 defer srv.Close()
 pool:=providerConnectionPool{};defer pool.clear()
 _,p:=affinityFixture(t)
 scope:=providerPoolScope{key:BodyDigest([]byte("tls-test")),endpoint:"https://example.com/v1/responses"}
 r:=scopedProviderRoundTripper{p:p,scope:scope,credentialFingerprint:RunCredentialFingerprint([]byte("fixture"))}
 dnsCalls:=0;blocked:=false
 lookup:=func(context.Context,string)([]net.IPAddr,error){
  dnsCalls++
  ips:=[]net.IPAddr{{IP:net.ParseIP("8.8.8.8")}}
  if blocked{ips=append(ips,net.IPAddr{IP:net.ParseIP("127.0.0.1")})}
  return ips,nil
 }
 factory:=func(host,port string,ips []string)*http.Transport{
  tr:=newPinnedPoolTransport(host,port,ips)
  // Test-only TLS trust and socket routing to httptest; production uses
  // the validated public IP and standard certificate verification.
  fixture:=srv.Client().Transport.(*http.Transport)
  tr.TLSClientConfig=fixture.TLSClientConfig.Clone()
  tr.TLSClientConfig.ServerName="example.com"
  tr.TLSClientConfig.MinVersion=tls.VersionTLS12
  tr.DialContext=func(ctx context.Context,network,_ string)(net.Conn,error){return (&net.Dialer{}).DialContext(ctx,network,srv.Listener.Addr().String())}
  return tr
 }
 now:=time.Now()
 sink:=&testDiagnosticSink{}
 do:=func()(*http.Response,error){
  req,e:=newProviderRequest(WithDiagnosticSink(context.Background(),sink),scope.endpoint,"fixture",[]byte("{}"));if e!=nil{t.Fatal(e)}
  client:=&http.Client{Transport:providerPoolTestRoundTripper(func(q *http.Request)(*http.Response,error){
   return r.roundTrip(q,&pool,lookup,factory,func()time.Time{return now})
  })}
  return client.Do(req)
 }
 resp,e:=do();if e!=nil{t.Fatal(e)}
 now=now.Add(2*providerPoolIdle)
 // Use the real Client.Do body (not direct RoundTrip) and a buffered
 // SSE terminal read. Verify the helper sees the concrete pooled body.
 if _,ok:=resp.Body.(*pooledResponseBody);!ok{t.Fatal("client hid pooled body")}
 reader:=bufio.NewReader(resp.Body)
 raw,e:=reader.ReadString('\n');if e!=nil||!strings.Contains(raw,"[DONE]"){t.Fatal(e,raw)}
 result,e:=finishPooledStream(WithDiagnosticSink(context.Background(),sink),resp.Body,ResponsesResult{Text:"ok"},nil)
 if e!=nil||result.Text!="ok"{t.Fatal("validated stream result changed",e)}
 if len(sink.events)!=2||sink.events[1].Event!="cache.stream_tail"{t.Fatal("tail helper not reached through HTTP client",sink.events)}
 sink.events=sink.events[:1]
 if e=resp.Body.Close();e!=nil{t.Fatal(e)}
 now=now.Add(time.Second)
 resp,e=do();if e!=nil{t.Fatal(e)}
 io.Copy(io.Discard,resp.Body);resp.Body.Close()
 if len(sink.events)!=2||sink.events[0].SafeMessage!="http1_connection=new"||sink.events[1].SafeMessage!="http1_connection=reused"{t.Fatal("TLS reuse not observed",sink.events)}
 if resp,e=do();e==nil{resp.Body.Close();t.Fatal("lost POST response accepted")}
 if count.Load()!=3{t.Fatal("POST replayed",count.Load())}
 blocked=true
 if resp,e=do();e==nil{resp.Body.Close();t.Fatal("mixed DNS allowed")}
 if count.Load()!=3||dnsCalls!=4{t.Fatal("DNS was not refreshed before every request",dnsCalls,count.Load())}
}

func TestProviderPoolLateCompletionCannotReviveReplacedBinding(t *testing.T){
 pool:=providerConnectionPool{};defer pool.clear()
 now:=time.Now()
 makeT:=func()*http.Transport{return newPinnedPoolTransport("example.com","443",[]string{"8.8.8.8"})}
 old:=pool.get("scope","old",now,makeT)
 next:=pool.get("scope","new",now,makeT)
 pool.finish("scope",old,now.Add(time.Hour),true)
 if pool.entries["scope"].transport!=next||pool.entries["scope"].active!=1{t.Fatal("old completion evicted current binding")}
 pool.finish("scope",next,now,false)
 if pool.entries["scope"].active!=0{t.Fatal("active lease leaked")}
}


func TestProviderPoolSSETerminalTailBounded(t *testing.T){
 for _,mode:=range []string{"drained","timeout","byte_limit","invalid_result"}{
  t.Run(mode,func(t *testing.T){
   ctx,cancel:=context.WithCancel(context.Background());defer cancel()
   reader,writer:=io.Pipe()
   defer writer.Close()
   done:=make(chan struct{})
   go func(){
    defer close(done)
    switch mode{
    case "drained":_,_=io.WriteString(writer,"\r\n");writer.Close()
    case "byte_limit":_,_=io.WriteString(writer,strings.Repeat("x",providerStreamTailBytes+1));writer.Close()
    default:<-ctx.Done();writer.CloseWithError(ctx.Err())
    }
   }()
   // The real HTTP transport wakes blocked reads on request cancellation.
   // Simulate precisely that ownership here with a cancel-aware pipe.
   b:=&pooledResponseBody{ReadCloser:reader,cancel:func(){cancel();reader.CloseWithError(context.Canceled)},done:func(){}}
   sink:=&testDiagnosticSink{}
   start:=time.Now()
   var terminalErr error
   if mode=="invalid_result"{terminalErr=io.ErrUnexpectedEOF}
   got,e:=finishPooledStream(WithDiagnosticSink(ctx,sink),b,ResponsesResult{Text:"validated"},terminalErr)
   if got.Text!="validated"||e!=terminalErr{t.Fatal("tail changed terminal result",e)}
   if time.Since(start)>2*time.Second{t.Fatal("tail blocked completion")}
   if mode=="invalid_result"{
    if len(sink.events)!=0||ctx.Err()!=nil{t.Fatal("invalid stream drained")}
   }else if len(sink.events)!=1||sink.events[0].SafeMessage!="tail="+mode{t.Fatal("wrong tail result",sink.events)}
   _=b.Close()
   <-done
  })
 }
}


type providerPoolTestRoundTripper func(*http.Request)(*http.Response,error)
func(f providerPoolTestRoundTripper)RoundTrip(r *http.Request)(*http.Response,error){return f(r)}

func TestProviderPoolInvalidationFencesOldClients(t *testing.T){
 pool:=providerConnectionPool{};defer pool.clear()
 now:=time.Now()
 factory:=func()*http.Transport{return newPinnedPoolTransport("example.com","443",[]string{"8.8.8.8"})}
 generation:=pool.currentGeneration()
 old:=pool.getForGeneration("scope","old",generation,now,factory)
 pool.clear()
 nextGeneration:=pool.currentGeneration()
 if nextGeneration==generation||len(pool.entries)!=0{t.Fatal("pool not invalidated")}
 next:=pool.getForGeneration("scope","new",nextGeneration,now,factory)
 stale:=pool.getForGeneration("scope","old",generation,now,factory)
 if stale==old||stale==next||!stale.DisableKeepAlives{t.Fatal("stale client admitted to shared pool")}
 pool.removeForGeneration("scope",generation)
 pool.finish("scope",old,now,false)
 pool.finish("scope",stale,now,false)
 if pool.entries["scope"].transport!=next||pool.entries["scope"].active!=1{t.Fatal("old client modified replacement")}
 pool.finish("scope",next,now,false)
}


func TestProviderPoolRetainsWarmRouteAcrossToolWorkAndProtectsActiveScopes(t *testing.T){
 p:=providerConnectionPool{};defer p.clear()
 now:=time.Now()
 factory:=func()*http.Transport{return newPinnedPoolTransport("example.com","443",[]string{"8.8.8.8"})}
 first:=p.get("warm","binding",now,factory)
 p.finish("warm",first,now,false)
 // Incident tool/human gap was ~186 seconds. Test the local transport
 // lifetime without sleeping or contacting a real provider.
 reused:=p.get("warm","binding",now.Add(186*time.Second),factory)
 if reused!=first{t.Fatal("warm scoped transport unnecessarily replaced")}
 for i:=1;i<providerPoolLimit;i++{p.get(BodyDigest([]byte{byte(i)}),"binding",now.Add(186*time.Second),factory)}
 overflow:=p.get("overflow","binding",now.Add(187*time.Second),factory)
 if !overflow.DisableKeepAlives||len(p.entries)!=providerPoolLimit||p.entries["warm"].transport!=first{t.Fatal("overflow evicted active route")}
 p.finish("warm",first,now.Add(187*time.Second),false)
 next:=p.get("overflow","binding",now.Add(188*time.Second),factory)
 if next==overflow||next.DisableKeepAlives||len(p.entries)!=providerPoolLimit{t.Fatal("idle slot not recycled")}
 if _,ok:=p.entries["warm"];ok{t.Fatal("idle scope not evicted")}
}


func TestProviderConnectionReuseR2DDefaultAndExplicitOff(t *testing.T){
 x,p:=affinityFixture(t)
 on,off:=true,false
 for _,tc:=range []struct{url,affinity string;setting *bool;want bool;source string}{
  {"https://api.r2d.dev/v1","",nil,true,"r2d_default"},
  {"https://api.r2d.dev:443/v1","headers",nil,true,"r2d_default"},
  {"https://api.r2d.dev/v1","", &off,false,"explicit_off"},
  {"https://api.r2d.dev/v1","off",nil,false,"default_off"},
  {"https://api.r2d.dev.evil.example/v1","",nil,false,"default_off"},
  {"https://api.r2d.dev:8443/v1","",nil,false,"default_off"},
  {"https://api.openai.com/v1","",nil,false,"default_off"},
  {"https://gateway.example/v1","", &on,true,"explicit_on"},
 }{
  p.BaseURL,p.CacheAffinity,p.CacheConnectionReuse=tc.url,tc.affinity,tc.setting
  got,source:=providerConnectionReusePolicy(p)
  if got!=tc.want||source!=tc.source{t.Fatalf("%s: %t %s",tc.url,got,source)}
  sink:=&testDiagnosticSink{}
  ctx:=WithProviderAffinity(WithDiagnosticSink(context.Background(),sink),p,ProviderAffinityKey(x,p,"model"))
  client,closeClient:=providerAttemptClient(ctx,p,"fixture")
  _,pooled:=client.Transport.(scopedProviderRoundTripper)
  closeClient()
  if pooled!=tc.want||len(sink.events)!=1||!strings.Contains(sink.events[0].SafeMessage,"source="+tc.source){t.Fatal(tc.url,pooled,sink.events)}
  // Probes and non-owner-bound requests never join an owner route.
  client,closeClient=providerAttemptClient(context.Background(),p,"fixture")
  _,pooled=client.Transport.(scopedProviderRoundTripper);closeClient()
  if pooled{t.Fatal("unbound client pooled")}
 }
 p.BaseURL,p.CacheAffinity,p.CacheConnectionReuse="https://api.r2d.dev/v1","",nil
 if ProviderUsesPromptCacheKey(p){t.Fatal("auto transport enabled undocumented body option")}
 originalVersion:=RunProviderConfigVersion(p,p.Models[0])
 raw,e:=json.Marshal(p);if e!=nil||strings.Contains(string(raw),"cache_connection_reuse"){t.Fatal("implicit default was persisted",e)}
 var q ProviderConfig
 if e=json.Unmarshal(raw,&q);e!=nil||q.CacheConnectionReuse!=nil||RunProviderConfigVersion(q,q.Models[0])!=originalVersion{t.Fatal("legacy omitted config did not round trip",e)}
 p.CacheConnectionReuse=&off
 raw,e=json.Marshal(p);if e!=nil||!strings.Contains(string(raw),`"cache_connection_reuse":false`){t.Fatal("explicit off lost",e)}
 if e=json.Unmarshal(raw,&q);e!=nil||q.CacheConnectionReuse==nil||*q.CacheConnectionReuse{t.Fatal("off not preserved",e)}
 if enabled,_:=providerConnectionReusePolicy(q);enabled{t.Fatal("explicit off enabled after reload")}
 if RunProviderConfigVersion(q,q.Models[0])==originalVersion{t.Fatal("explicit config drift not pinned")}
}
