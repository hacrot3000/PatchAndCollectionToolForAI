package egress

import(
 "context"
 "crypto/rand"
 "crypto/sha256"
 "crypto/subtle"
 "encoding/hex"
 "errors"
 "io"
 "log"
 "net"
 "net/http"
 "strconv"
 "sync"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/netns"
)

// RuntimeToken is a synthetic gateway credential, never a provider key. A
// trusted provisioner must store it only in the exact runtime configuration.
// It is runtime-scoped, NOT a grant to execute MCP or use another session.
// Every request still requires current policy and active run admission.
func NewRuntimeToken()(string,error){b:=make([]byte,32);if _,e:=rand.Read(b);e!=nil{return "",ErrDenied};return hex.EncodeToString(b),nil}
type privateAuth struct{grant Grant;digest [32]byte;host string}
func(a privateAuth) Authenticate(r *http.Request)(Grant,error){
 if r==nil||r.Host!=a.host||r.URL.Path!=a.grant.Route||r.Header.Get("Origin")!=""||len(r.Header.Values("Authorization"))!=1{return Grant{},ErrDenied}
 raw:=r.Header.Get("Authorization");if len(raw)!=71||raw[:7]!="Bearer "{return Grant{},ErrDenied}
 digest:=sha256.Sum256([]byte(raw[7:]));if subtle.ConstantTimeCompare(digest[:],a.digest[:])!=1{return Grant{},ErrDenied};return a.grant,nil
}

type PrivateGateway struct{
 server *http.Server
 listener net.Listener
 cancel context.CancelFunc
 done chan struct{}
 once sync.Once
 mu sync.Mutex
 err error
}
func(p *PrivateGateway) Done()<-chan struct{}{return p.done}
func(p *PrivateGateway) Err()error{p.mu.Lock();defer p.mu.Unlock();return p.err}
// Close first cancels all active request contexts, then closes the listener
// and active connections. No grant survives this gateway instance.
func(p *PrivateGateway) Close(){if p==nil{return};p.once.Do(func(){p.cancel();_ = p.server.Close();_ = p.listener.Close()})}
type namespacePolicy struct{namespace netns.Ref;inner Policy}
func(p namespacePolicy) CheckLive(ctx context.Context,g Grant)error{
 if e:=netns.Verify(ctx,p.namespace);e!=nil{return ErrDenied};return p.inner.CheckLive(ctx,g)
}
func(p namespacePolicy) Inspect(ctx context.Context,g Grant,b []byte)error{return p.inner.Inspect(ctx,g,b)}

// ListenPrivate starts the real gateway on loopback INSIDE the pinned
// namespace, not on the host network. The handler runs on ordinary host
// threads and can call only the fixed provider route. The caller owns the
// namespace reservation, token provisioning, policy and lifetime; it must
// not accept an agent-provided namespace, URL, identity or token.
func ListenPrivate(ctx context.Context,ns netns.Ref,port uint16,grant Grant,token string,policy Policy,credentials CredentialBroker)(*PrivateGateway,error){
 if ctx==nil||ctx.Err()!=nil||!ns.Valid()||port<1024||policy==nil||credentials==nil{return nil,ErrDenied}
 if e:=validatePrivate(grant,token);e!=nil{return nil,e}
 if e:=policy.CheckLive(ctx,grant);e!=nil{return nil,ErrDenied}
 listener,e:=netns.Listen(ctx,ns,port);if e!=nil{return nil,ErrDenied}
 return servePrivate(ctx,listener,port,grant,token,namespacePolicy{ns,policy},credentials,nil)
}
func validatePrivate(grant Grant,token string)error{
 decoded,e:=hex.DecodeString(token);if e!=nil||len(decoded)!=32||hex.EncodeToString(decoded)!=token{return ErrDenied}
 if _,_,e=target(grant);e!=nil{return e};return nil
}
// Test-only transport injection is confined to this unexported helper.
func servePrivate(ctx context.Context,listener net.Listener,port uint16,grant Grant,token string,policy Policy,credentials CredentialBroker,transport func(Grant)(http.RoundTripper,error))(*PrivateGateway,error){
 if e:=validatePrivate(grant,token);e!=nil{listener.Close();return nil,e}
 host:="127.0.0.1:"+strconv.Itoa(int(port));auth:=privateAuth{grant:grant,digest:sha256.Sum256([]byte(token)),host:host}
 gateway:=New(auth,policy,credentials);if transport!=nil{gateway.transport=transport}
 life,cancel:=context.WithCancel(ctx)
 s:=&http.Server{Handler:gateway,ReadHeaderTimeout:5*time.Second,ReadTimeout:30*time.Second,IdleTimeout:5*time.Second,MaxHeaderBytes:32<<10,ErrorLog:log.New(io.Discard,"",0),BaseContext:func(net.Listener)context.Context{return life}}
 s.SetKeepAlivesEnabled(false)
 p:=&PrivateGateway{server:s,listener:listener,cancel:cancel,done:make(chan struct{})}
 go func(){defer close(p.done);e:=s.Serve(listener);if e!=nil&&!errors.Is(e,http.ErrServerClosed)&&!errors.Is(e,net.ErrClosed){p.mu.Lock();p.err=ErrDenied;p.mu.Unlock()};p.Close()}()
 go func(){<-life.Done();p.Close()}()
 return p,nil
}

func(p namespacePolicy) BeginRequest(ctx context.Context,g Grant)(context.Context,func(),error){
 if e:=netns.Verify(ctx,p.namespace);e!=nil{return nil,nil,ErrDenied}
 if a,ok:=p.inner.(RequestAdmission);ok{return a.BeginRequest(ctx,g)}
 return ctx,func(){},nil
}

func(p namespacePolicy) BeginAttempt(ctx context.Context,g Grant,digest string)(func(AttemptOutcome)error,error){
 if e:=netns.Verify(ctx,p.namespace);e!=nil{return nil,ErrDenied}
 if a,ok:=p.inner.(AttemptJournal);ok{return a.BeginAttempt(ctx,g,digest)}
 return func(AttemptOutcome)error{return nil},nil
}
