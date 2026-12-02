package agentchat

import (
 "context"
 "crypto/tls"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net"
 "net/http"
 "net/http/httptrace"
 "net/url"
 "sort"
 "strings"
 "sync"
 "sync/atomic"
 "time"
)

// Connection reuse is local only, opt-in except for the exact R2D HTTPS gateway.
// Only trusted owner/session
// attempts (WithProviderAffinity) may obtain a pool. Probes and unbound
// requests preserve the original one-shot hardened client.
type providerPoolScopeKey struct{}
type providerPoolScope struct{ key, endpoint string }
const providerPoolLimit=32
// Keep an explicitly enabled connection warm across native tool work and
// human response gaps. A server can still close its socket sooner.
const providerPoolIdle=4*time.Minute

type providerPoolEntry struct{
 transport *http.Transport
 binding string
 touched time.Time
 active int
}
type providerConnectionPool struct{
 mu sync.Mutex
 entries map[string]providerPoolEntry
 generation uint64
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
 p.generation++
 for k,e:=range p.entries{e.transport.CloseIdleConnections();delete(p.entries,k)}
}

// Public configuration and credential mutations close idle sockets and
// fence clients already constructed before the mutation. Active requests
// retain their pinned authority and are not canceled or replayed.
func InvalidateProviderConnectionPool(){sharedProviderConnections.clear()}

func(p *providerConnectionPool) currentGeneration()uint64{
 p.mu.Lock();defer p.mu.Unlock()
 return p.generation
}
func(p *providerConnectionPool) removeForGeneration(scope string,generation uint64){
 p.mu.Lock();defer p.mu.Unlock()
 if p.generation!=generation{return}
 if e,ok:=p.entries[scope];ok{e.transport.CloseIdleConnections();delete(p.entries,scope)}
}
// Only completed/closed responses start the idle-age clock. Never let a
// late close/error from an old transport update a replacement's state.
func (p *providerConnectionPool) finish(scope string,t *http.Transport,now time.Time,failed bool){
 p.mu.Lock()
 defer p.mu.Unlock()
 e,ok:=p.entries[scope]
 if !ok||e.transport!=t{t.CloseIdleConnections();return}
 if failed{t.CloseIdleConnections();delete(p.entries,scope);return}
 if e.active>0{e.active--}
 e.touched=now
 p.entries[scope]=e
}
func (p *providerConnectionPool) get(scope,binding string,now time.Time,makeTransport func()*http.Transport)*http.Transport{
 return p.getForGeneration(scope,binding,p.currentGeneration(),now,makeTransport)
}
func (p *providerConnectionPool) getForGeneration(scope,binding string,generation uint64,now time.Time,makeTransport func()*http.Transport)*http.Transport{
 p.mu.Lock()
 defer p.mu.Unlock()
 if generation!=p.generation{
  // An admitted old attempt may finish, but cannot recreate a shared
  // transport after invalidation. Its network checks are still fresh.
  t:=makeTransport();t.DisableKeepAlives=true;return t
 }
 if p.entries==nil{p.entries=map[string]providerPoolEntry{}}
 for k,e:=range p.entries{
  if (e.active==0&&now.Sub(e.touched)>=providerPoolIdle)||(k==scope&&e.binding!=binding){
   e.transport.CloseIdleConnections()
   delete(p.entries,k)
  }
 }
 if e,ok:=p.entries[scope];ok{e.active++;e.touched=now;p.entries[scope]=e;return e.transport}
 if len(p.entries)>=providerPoolLimit{
  // Evict only idle scopes: a slow concurrent Agent must not lose its
  // route merely because another scope starts. If all are in flight,
  // use a one-shot transport for this additional scope.
  oldest:=""
  for k,e:=range p.entries{
   if e.active==0&&(oldest==""||e.touched.Before(p.entries[oldest].touched)){oldest=k}
  }
  if oldest==""{t:=makeTransport();t.DisableKeepAlives=true;return t}
  p.entries[oldest].transport.CloseIdleConnections()
  delete(p.entries,oldest)
 }
 t:=makeTransport()
 p.entries[scope]=providerPoolEntry{transport:t,binding:binding,touched:now,active:1}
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
 generation uint64
}
// Package-local seams permit real TLS/SSE tests without allowing private
// IPs or installing a custom resolver in production.
func (r scopedProviderRoundTripper) RoundTrip(req *http.Request)(*http.Response,error){
 return r.roundTrip(req,&sharedProviderConnections,net.DefaultResolver.LookupIPAddr,newPinnedPoolTransport,time.Now)
}
type pooledResponseBody struct{
 io.ReadCloser
 once sync.Once
 done func()
 cancel context.CancelFunc
 eof atomic.Bool
}
func(b *pooledResponseBody)Read(p []byte)(int,error){
 n,e:=b.ReadCloser.Read(p)
 if e==io.EOF{b.eof.Store(true)}
 return n,e
}

// Only a fully validated terminal SSE result is eligible. The timer
// cancels this request's context, never sets a shared socket deadline.
// Bytes already buffered by the SSE reader have been read from transport.
// No new model response, tool call, or receipt can be accepted here.
const providerStreamTailBytes=4096
const providerStreamTailTimeout=100*time.Millisecond

func finishPooledStream(ctx context.Context,body io.ReadCloser,result ResponsesResult,err error)(ResponsesResult,error){
 b,ok:=body.(*pooledResponseBody)
 if !ok||err!=nil||ctx.Err()!=nil{return result,err}
 state:="already_eof"
 if !b.eof.Load(){
  timer:=time.AfterFunc(providerStreamTailTimeout,b.cancel)
  _,readErr:=io.CopyN(io.Discard,b,providerStreamTailBytes+1)
  stopped:=timer.Stop()
  switch {
  case !stopped:state="timeout"
  case readErr==io.EOF:state="drained"
  case readErr==nil:state="byte_limit"
  default:state="read_error"
  }
 }
 RecordProviderDiagnostic(ctx,DiagnosticEvent{Level:"info",Stage:"provider_cache",Event:"cache.stream_tail",SafeMessage:"tail="+state})
 return result,err
}
func (b *pooledResponseBody) Close()error{
 err:=b.ReadCloser.Close()
 b.once.Do(func(){b.cancel();b.done()})
 return err
}
func (r scopedProviderRoundTripper) roundTrip(req *http.Request,pool *providerConnectionPool,lookup func(context.Context,string)([]net.IPAddr,error),makeTransport func(string,string,[]string)*http.Transport,now func()time.Time)(*http.Response,error){
 // RoundTripper owns the body even when rejecting before transport.
 handedOff:=false
 defer func(){if !handedOff&&req.Body!=nil{_ = req.Body.Close()}}()
 if req.Method!=http.MethodPost||req.URL==nil||req.URL.String()!=r.scope.endpoint{return nil,errors.New("provider pooled request endpoint mismatch")}
 host,port:=req.URL.Hostname(),req.URL.Port()
 if port==""{port="443"}
 // Keep the whole-attempt timeout inside the transport context rather
 // than http.Client.Timeout, whose cancelTimerBody hides pooledResponseBody
 // from the SSE terminal drain helper. Close cancels the child after EOF.
 requestCtx,requestCancel:=context.WithTimeout(req.Context(),ProviderAttemptTimeout)
 defer func(){if !handedOff{requestCancel()}}()
 ctx,cancel:=context.WithTimeout(requestCtx,8*time.Second)
 defer cancel()
 var ips []net.IPAddr
 if ip:=net.ParseIP(host);ip!=nil{ips=[]net.IPAddr{{IP:ip}}}else{
  var err error
  ips,err=lookup(ctx,host)
  if err!=nil{pool.removeForGeneration(r.scope.key,r.generation);return nil,fmt.Errorf("provider DNS lookup failed: %w",err)}
 }
 addresses,err:=providerPoolAddresses(ips,r.p)
 if err!=nil{pool.removeForGeneration(r.scope.key,r.generation);return nil,err}
 if err=requestCtx.Err();err!=nil{return nil,err}
 binding:=providerPoolBinding(r.p,r.scope,r.credentialFingerprint,addresses)
 transport:=pool.getForGeneration(r.scope.key,binding,r.generation,now(),func()*http.Transport{return makeTransport(host,port,addresses)})
 // Prevent net/http from recreating a non-idempotent request body on a
 // stale idle socket. The existing audited server retry loop owns retry.
 q:=req.Clone(requestCtx)
 q.GetBody=nil
 q.Header.Del("Idempotency-Key")
 q.Header.Del("X-Idempotency-Key")
 var connection atomic.Int32
 trace:=&httptrace.ClientTrace{GotConn:func(info httptrace.GotConnInfo){if info.Reused{connection.Store(2)}else{connection.Store(1)}}}
 q=q.WithContext(httptrace.WithClientTrace(q.Context(),trace))
 handedOff=true
 resp,err:=transport.RoundTrip(q)
 state:="unobserved"
 switch connection.Load(){case 1:state="new";case 2:state="reused"}
 RecordProviderDiagnostic(req.Context(),DiagnosticEvent{Level:"info",Stage:"provider_cache",Event:"cache.connection",SafeMessage:"http1_connection="+state})
 if err!=nil{requestCancel();pool.finish(r.scope.key,transport,now(),true);return resp,err}
 resp.Body=&pooledResponseBody{ReadCloser:resp.Body,cancel:requestCancel,done:func(){pool.finish(r.scope.key,transport,now(),false)}}
 return resp,nil
}

// The incident gateway already receives conversation affinity. Prefer a
// warm connection there by default; this is a local transport decision,
// not an assumption that upstream cache stickiness is supported. Keep
// other endpoints opt-in and respect an explicit false.
func providerConnectionReusePolicy(p ProviderConfig)(bool,string){
 if p.CacheConnectionReuse!=nil{
  if *p.CacheConnectionReuse{return true,"explicit_on"}
  return false,"explicit_off"
 }
 u,err:=url.Parse(p.BaseURL)
 if err==nil&&u.Scheme=="https"&&u.User==nil&&strings.EqualFold(u.Hostname(),"api.r2d.dev")&&(u.Port()==""||u.Port()=="443")&&p.CacheAffinity!="off"{
  return true,"r2d_default"
 }
 return false,"default_off"
}

func providerAttemptClient(ctx context.Context,p ProviderConfig,key string)(*http.Client,func()){
 scope,ok:=ctx.Value(providerPoolScopeKey{}).(providerPoolScope)
 endpoint,err:=p.APIURL(p.APIType)
 if ok&&validAffinityKey(scope.key)&&err==nil&&scope.endpoint==endpoint{
  enabled,origin:=providerConnectionReusePolicy(p)
  if enabled&&key!=""&&len(key)<=8192{
   // Copy mutable config slice before binding the network policy.
   p.TrustedSharedIPs=append([]string(nil),p.TrustedSharedIPs...)
   if p.CacheConnectionReuse!=nil{v:=*p.CacheConnectionReuse;p.CacheConnectionReuse=&v}
   RecordProviderDiagnostic(ctx,DiagnosticEvent{Level:"info",Stage:"provider_cache",Event:"cache.connection_policy",SafeMessage:"scoped_http1; idle_limit=240s; fresh_dns=true; source="+origin})
   return &http.Client{Transport:scopedProviderRoundTripper{p:p,scope:scope,credentialFingerprint:RunCredentialFingerprint([]byte(key)),generation:sharedProviderConnections.currentGeneration()},CheckRedirect:func(*http.Request,[]*http.Request)error{return errors.New("provider redirect refused")}},func(){}
  }
  sharedProviderConnections.remove(scope.key)
  if enabled{origin="credential_unavailable"}
  RecordProviderDiagnostic(ctx,DiagnosticEvent{Level:"info",Stage:"provider_cache",Event:"cache.connection_policy",SafeMessage:"one_shot; source="+origin})
 }
 c:=newProviderClient(p)
 return c,c.CloseIdleConnections
}
