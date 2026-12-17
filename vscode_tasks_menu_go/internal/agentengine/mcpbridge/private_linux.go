//go:build linux && (amd64 || arm64)

package mcpbridge

import (
 "context"
 "crypto/ed25519"
 "io"
 "log"
 "net"
 "net/http"
 "strconv"
 "sync"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/netns"
)

type PrivateMCPListener struct{
 auth *CallerProofAuth
 server *http.Server
 listener net.Listener
 cancel context.CancelFunc
 done chan struct{}
 once sync.Once
}
func(p *PrivateMCPListener) Audience()string{return p.auth.Audience()}
func(p *PrivateMCPListener) Done()<-chan struct{}{return p.done}
func(p *PrivateMCPListener) Close(){if p!=nil{p.once.Do(func(){p.cancel();_ = p.server.Close();_ = p.listener.Close()})}}
type namespaceCallerAdmission struct{ns netns.Ref;inner CallerAdmission}
func(a namespaceCallerAdmission) VerifyCaller(ctx context.Context,p CallerProof)error{
 if e:=netns.Verify(ctx,a.ns);e!=nil{return agentengine.ErrScope};return a.inner.VerifyCaller(ctx,p)
}
// ListenPrivateMCP is intentionally separate from the provider gateway. The
// managed runtime must explicitly allow this dedicated port and provision a
// verified native caller attestor. No public routes or runtime bearer token
// can enter this handler. Closing cancels all in-flight request contexts.
func ListenPrivateMCP(ctx context.Context,ns netns.Ref,port uint16,key ed25519.PublicKey,admission CallerAdmission,bridge Bridge)(*PrivateMCPListener,error){
 if ctx==nil||ctx.Err()!=nil||!ns.Valid()||port<1024||admission==nil||bridge.Auth!=nil{return nil,agentengine.ErrDisabled}
 auth,e:=NewCallerProofAuth(key,"127.0.0.1:"+strconv.Itoa(int(port)),"/mcp",namespaceCallerAdmission{ns,admission});if e!=nil{return nil,e}
 bridge.Auth=auth;if !bridge.ready(){return nil,agentengine.ErrDisabled}
 listener,e:=netns.Listen(ctx,ns,port);if e!=nil{return nil,e}
 life,cancel:=context.WithCancel(ctx)
 server:=&http.Server{Handler:auth.Wrap(&bridge),ReadHeaderTimeout:5*time.Second,ReadTimeout:10*time.Second,WriteTimeout:70*time.Second,IdleTimeout:5*time.Second,MaxHeaderBytes:32<<10,ErrorLog:log.New(io.Discard,"",0),BaseContext:func(net.Listener)context.Context{return life}}
 server.SetKeepAlivesEnabled(false)
 p:=&PrivateMCPListener{auth:auth,server:server,listener:listener,cancel:cancel,done:make(chan struct{})}
 go func(){defer close(p.done);_ = server.Serve(listener);p.Close()}()
 go func(){<-life.Done();p.Close()}()
 return p,nil
}
