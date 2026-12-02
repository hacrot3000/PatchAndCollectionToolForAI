package agentchat

import (
 "context"
 "crypto/tls"
 "encoding/json"
 "errors"
 "fmt"
 "net"
 "net/http"
 "net/http/httptrace"
 "sort"
 "strings"
 "sync"
 "sync/atomic"
 "time"
)

// Connection reuse is opt-in and local only. Only trusted owner/session
// attempts (WithProviderAffinity) may obtain a pool. Probes and unbound
// requests preserve the original one-shot hardened client.
type providerPoolScopeKey struct{}
type providerPoolScope struct{ key, endpoint string }
const providerPoolLimit=32
const providerPoolIdle=20*time.Second

type providerPoolEntry struct{
 transport *http.Transport
 binding string
 touched time.Time
}
type providerConnectionPool struct{
 mu sync.Mutex
 entries map[string]providerPoolEntry
}
var sharedProviderConnections=providerConnectionPool{}

func (p *providerConnectionPool) remove(scope string){
 p.mu.Lock()
 defer p.mu.Unlock()
 if e,ok:=p.entries[scope];ok{
  e.transport.CloseIdleConnections()
  delete(p.entries,scope)
 }
}
func (p *providerConnectionPool) clear(){
 p.mu.Lock()
 defer p.mu.Unlock()
 for k,e:=range p.entries{e.transport.CloseIdleConnections();delete(p.entries,k)}
}
func (p *providerConnectionPool) get(scope,binding string,now time.Time,makeTransport func()*http.Transport)*http.Transport{
 p.mu.Lock()
 defer p.mu.Unlock()
 if p.entries==nil{p.entries=map[string]providerPoolEntry{}}
 for k,e:=range p.entries{
  if now.Sub(e.touched)>=providerPoolIdle||(k==scope&&e.binding!=binding){
   e.transport.CloseIdleConnections()
   delete(p.entries,k)
  }
 }
 if e,ok:=p.entries[scope];ok{e.touched=now;p.entries[scope]=e;return e.transport}
 if len(p.entries)>=providerPoolLimit{
  oldest:=""
  for k,e:=range p.entries{if oldest==""||e.touched.Before(p.entries[oldest].touched){oldest=k}}
  p.entries[oldest].transport.CloseIdleConnections()
  delete(p.entries,oldest)
 }
 t:=makeTransport()
 p.entries[scope]=providerPoolEntry{t,binding,now}
 return t
}

// Validate the whole fresh DNS answer, including when a connection might
// already exist. Pin the transport to exactly that canonical address set.
func providerPoolAddresses(ips []net.IPAddr,p ProviderConfig)([]string,error){
 if err:=validateProviderDNS(ips,p);err!=nil{return nil,err}
 seen:=map[string]bool{}
 for _,ip:=range ips{
  if ip.Zone!=""{return nil,errors.New("provider DNS returned scoped address")}
  seen[ip.IP.String()]=true
 }
 out:=make([]string,0,len(seen))
 for ip:=range seen{out=append(out,ip)}
 sort.Strings(out)
 return out,nil
}
func providerPoolBinding(p ProviderConfig,scope providerPoolScope,credentialFingerprint string,addresses []string)string{
 // Includes complete current public config and a credential digest.
 raw,_:=json.Marshal([]any{"provider-http-pool-v1",scope.key,scope.endpoint,p,credentialFingerprint,addresses})
 return BodyDigest(raw)
}
func newPinnedPoolTransport(host,port string,addresses []string)*http.Transport{
 pinned:=append([]string(nil),addresses...)
 d:=&net.Dialer{Timeout:8*time.Second}
 return &http.Transport{
  Proxy:nil,
  TLSHandshakeTimeout:10*time.Second,
  ResponseHeaderTimeout:ProviderAttemptTimeout,
  IdleConnTimeout:providerPoolIdle,
  MaxIdleConns:1,
  MaxIdleConnsPerHost:1,
  // No multiplexing or HTTP/2 automatic stream replay.
  ForceAttemptHTTP2:false,
  TLSNextProto:map[string]func(string,*tls.Conn)http.RoundTripper{},
  DialContext:func(ctx context.Context,network,address string)(net.Conn,error){
   h,v,err:=net.SplitHostPort(address)
   if err!=nil||!strings.EqualFold(h,host)||v!=port{return nil,errors.New("provider pooled dial endpoint mismatch")}
   var last error
   for _,ip:=range pinned{
    c,e:=d.DialContext(ctx,network,net.JoinHostPort(ip,port))
    if e==nil{return c,nil}
    last=e
   }
   return nil,fmt.Errorf("provider connection failed: %w",last)
  },
 }
}

type scopedProviderRoundTripper struct{
 p ProviderConfig
 scope providerPoolScope
 credentialFingerprint string
}
func (r scopedProviderRoundTripper) RoundTrip(req *http.Request)(*http.Response,error){
 if req.Method!=http.MethodPost||req.URL==nil||req.URL.String()!=r.scope.endpoint{return nil,errors.New("provider pooled request endpoint mismatch")}
 host,port:=req.URL.Hostname(),req.URL.Port()
 if port==""{port="443"}
 ctx,cancel:=context.WithTimeout(req.Context(),8*time.Second)
 defer cancel()
 var ips []net.IPAddr
 if ip:=net.ParseIP(host);ip!=nil{ips=[]net.IPAddr{{IP:ip}}}else{
  var err error
  ips,err=net.DefaultResolver.LookupIPAddr(ctx,host)
  if err!=nil{sharedProviderConnections.remove(r.scope.key);return nil,fmt.Errorf("provider DNS lookup failed: %w",err)}
 }
 addresses,err:=providerPoolAddresses(ips,r.p)
 if err!=nil{sharedProviderConnections.remove(r.scope.key);return nil,err}
 if err=req.Context().Err();err!=nil{return nil,err}
 binding:=providerPoolBinding(r.p,r.scope,r.credentialFingerprint,addresses)
 transport:=sharedProviderConnections.get(r.scope.key,binding,time.Now(),func()*http.Transport{return newPinnedPoolTransport(host,port,addresses)})
 // Prevent net/http from recreating a non-idempotent request body on a
 // stale idle socket. The existing audited server retry loop owns retry.
 q:=req.Clone(req.Context())
 q.GetBody=nil
 q.Header.Del("Idempotency-Key")
 q.Header.Del("X-Idempotency-Key")
 var connection atomic.Int32
 trace:=&httptrace.ClientTrace{GotConn:func(info httptrace.GotConnInfo){if info.Reused{connection.Store(2)}else{connection.Store(1)}}}
 q=q.WithContext(httptrace.WithClientTrace(q.Context(),trace))
 resp,err:=transport.RoundTrip(q)
 state:="unobserved"
 switch connection.Load(){case 1:state="new";case 2:state="reused"}
 RecordProviderDiagnostic(req.Context(),DiagnosticEvent{Level:"info",Stage:"provider_cache",Event:"cache.connection",SafeMessage:"http1_connection="+state})
 if err!=nil{sharedProviderConnections.remove(r.scope.key)}
 return resp,err
}

func providerAttemptClient(ctx context.Context,p ProviderConfig,key string)(*http.Client,func()){
 scope,ok:=ctx.Value(providerPoolScopeKey{}).(providerPoolScope)
 endpoint,err:=p.APIURL(p.APIType)
 if ok&&validAffinityKey(scope.key)&&err==nil&&scope.endpoint==endpoint{
  if p.CacheConnectionReuse&&key!=""&&len(key)<=8192{
   // Copy mutable config slice before binding the network policy.
   p.TrustedSharedIPs=append([]string(nil),p.TrustedSharedIPs...)
   return &http.Client{Transport:scopedProviderRoundTripper{p,scope,RunCredentialFingerprint([]byte(key))},Timeout:ProviderAttemptTimeout,CheckRedirect:func(*http.Request,[]*http.Request)error{return errors.New("provider redirect refused")}},func(){}
  }
  sharedProviderConnections.remove(scope.key)
 }
 c:=newProviderClient(p)
 return c,c.CloseIdleConnections
}
