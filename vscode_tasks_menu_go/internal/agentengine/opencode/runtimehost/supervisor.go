package runtimehost

import (
 "context"
 "errors"
 "os"
 "net/url"
 "strconv"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/netns"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/api/v2"
)

var ErrLaunchUnknown = errors.New("opencode launch outcome unknown; reconciliation required")

// Driver is a trusted host-side implementation of the actual OS boundary.
// It must not launch an unrestricted child under the TaskDeck service UID.
// Verify must independently authenticate the process, transport and sandbox,
// including live revocation. Recover may only locate the original launch ID.
// Stop must use a pinned OS handle, never kill a bare PID from the journal.
type Driver interface {
 Start(context.Context, LaunchIntent, Layout, string) (ProcessIdentity, error)
 Recover(context.Context, LaunchIntent, Layout) (ProcessIdentity, error)
 Verify(context.Context, LaunchIntent, Layout, ProcessIdentity) (v2.RuntimeGuard, v2.ExpectedIdentity, error)
 Stop(context.Context, LaunchIntent, Layout, ProcessIdentity) error
}

// ReservedLaunchPreparer receives the authoritative scope only after durable
// reservation. It may provision the exact launch once; ordinary Lookup and
// Plan must remain read-only. Failure leaves launch outcome unknown.
type ReservedLaunchPreparer interface {
 PrepareReserved(context.Context,agentengine.Scope,agentengine.RuntimeAdmission,LaunchIntent,Layout,string)error
}
type Supervisor struct {
 Journal *LaunchJournal
 Root, Binary, Version, Digest string
 Policy agentengine.RuntimePolicy
 Workspaces agentengine.WorkspaceResolver
 Credentials agentengine.CredentialBroker
 Driver Driver
 StartupTimeout time.Duration
}

type Runtime struct {
 Intent LaunchIntent
 Process ProcessIdentity
 Client *v2.Client
}

func (s *Supervisor) admission(ctx context.Context, scope agentengine.Scope) (Layout, agentengine.RuntimeAdmission, error) {
 if s == nil || s.Journal == nil || s.Policy == nil || s.Workspaces == nil || s.Credentials == nil || s.Driver == nil || scope.Validate()!=nil || s.Digest=="" || s.Version=="" { return Layout{},agentengine.RuntimeAdmission{},ErrBoundary }
 lease,err:=s.Workspaces.ResolveWorkspace(ctx,scope);if err!=nil{return Layout{},agentengine.RuntimeAdmission{},err}
 if lease.ID!=scope.WorkspaceID||lease.Root!=scope.WorkspaceRoot{return Layout{},agentengine.RuntimeAdmission{},agentengine.ErrScope}
 a,err:=s.Policy.AdmitRuntime(ctx,scope,lease);if err!=nil{return Layout{},a,err}
 if !a.IsolationVerified||!a.EgressVerified||a.RuntimeID==""||a.Generation==0{return Layout{},a,ErrBoundary}
 l,err:=PrepareLayout(s.Root,scope);return l,a,err
}

func (s *Supervisor) connect(ctx context.Context, i LaunchIntent,l Layout,p ProcessIdentity)(Runtime,error){
 if !validProcess(i,p){return Runtime{},ErrBoundary}
 guard,expected,err:=s.Driver.Verify(ctx,i,l,p);if err!=nil{return Runtime{},err}
 nativePID:=p.NativePID;if nativePID==0{nativePID=p.PID};if expected.PID!=nativePID||expected.Version!=i.Version{return Runtime{},ErrBoundary}
 c,err:=clientForProcess(p,expected,guard);if err!=nil{return Runtime{},err}
 if err=c.Probe(ctx);err!=nil{return Runtime{},err}
 return Runtime{i,p,c},nil
}

// Ensure reserves a single launch, then calls the trusted driver exactly once.
// A failed or cancelled start leaves an ambiguous journal entry. Subsequent
// calls may recover that exact launch, but cannot silently spawn a replacement.
func(s *Supervisor) Ensure(ctx context.Context,scope agentengine.Scope)(Runtime,error){
 l,a,err:=s.admission(ctx,scope);if err!=nil{return Runtime{},err}
 digest,err:=VerifyExecutable(s.Binary,s.Digest);if err!=nil{return Runtime{},err}
 timeout:=s.StartupTimeout;if timeout<=0||timeout>2*time.Minute{timeout=30*time.Second};ctx,cancel:=context.WithTimeout(ctx,timeout);defer cancel()
 i,won,err:=s.Journal.Reserve(scope,a,s.Version,digest);if err!=nil{return Runtime{},err}
 var p ProcessIdentity
 if won {
  if err=s.Credentials.Provision(ctx,scope,a);err!=nil{return Runtime{},ErrLaunchUnknown}
  if prepare,ok:=s.Driver.(ReservedLaunchPreparer);ok{if err=prepare.PrepareReserved(ctx,scope,a,i,l,s.Binary);err!=nil{return Runtime{},ErrLaunchUnknown}}
  p,err=s.Driver.Start(ctx,i,l,s.Binary)
 } else {
  record,e:=s.Journal.Lookup(scope);if e!=nil{return Runtime{},e};if record.Intent!=i{return Runtime{},ErrBoundary}
  if record.Process!=nil{return s.connect(ctx,i,l,*record.Process)}
  p,err=s.Driver.Recover(ctx,i,l)
 }
 if err!=nil{return Runtime{},ErrLaunchUnknown}
 r,err:=s.connect(ctx,i,l,p);if err!=nil{return Runtime{},err}
 if err=s.Journal.RecordReady(i,p);err!=nil{return Runtime{},err};return r,nil
}

// Lookup never launches. It can reconcile an existing reservation only. This
// is used by session operations, not by initial conversation admission.
func(s *Supervisor) Lookup(ctx context.Context,scope agentengine.Scope)(Runtime,error){
 l,a,err:=s.admission(ctx,scope);if err!=nil{return Runtime{},err}
 record,err:=s.Journal.Lookup(scope);if errors.Is(err,os.ErrNotExist){return Runtime{},ErrLaunchUnknown};if err!=nil{return Runtime{},err}
 i:=record.Intent;if i.RuntimeID!=a.RuntimeID||i.Generation!=a.Generation||i.Version!=s.Version||i.BinarySHA256!=s.Digest{return Runtime{},ErrBoundary}
 if record.Process==nil{return Runtime{},ErrLaunchUnknown};return s.connect(ctx,i,l,*record.Process)
}

// Stop is explicit; it never deletes a journal, frees a workspace lease, or
// marks a run complete. The driver verifies and terminates the pinned process.
func(s *Supervisor) Stop(ctx context.Context,scope agentengine.Scope)error{
 r,err:=s.Lookup(ctx,scope);if err!=nil{return err}
 l,err:=PrepareLayout(s.Root,scope);if err!=nil{return err};return s.Driver.Stop(ctx,r.Intent,l,r.Process)
}

// clientForProcess does not permit fallback between the verified transports.
func clientForProcess(p ProcessIdentity,expected v2.ExpectedIdentity,guard v2.RuntimeGuard)(*v2.Client,error){
 if p.Unix!=(v2.UnixEndpoint{}){if p.Endpoint!=""{return nil,ErrBoundary};return v2.NewUnixClient(p.Unix,expected,guard)}
 if p.Network!=(netns.Ref{}){u,e:=url.Parse(p.Endpoint);if e!=nil||u.Hostname()!="127.0.0.1"{return nil,ErrBoundary};port,e:=strconv.ParseUint(u.Port(),10,16);if e!=nil{return nil,ErrBoundary};return v2.NewNamespaceClient(p.Network,uint16(port),expected,guard)}
 return v2.NewClient(p.Endpoint,expected,guard)
}

// ReadyRuntimeRestorer is an explicit host startup operation, never invoked
// by Ensure, Lookup or an HTTP conversation read. It must not spawn a process,
// rotate credentials, or replay a native/provider request.
type ReadyRuntimeRestorer interface {
 RestoreReady(context.Context,LaunchIntent,Layout,ProcessIdentity)(func(),error)
}

// RestoreReadyRuntime must run under the host's exclusive startup ownership,
// after restoring run reservations and before accepting requests. Only a
// previously recorded ready identity is eligible; a pending launch stays
// unresolved. Rollback closes only the gateway opened by this restoration.
func(s *Supervisor) RestoreReadyRuntime(ctx context.Context,scope agentengine.Scope)(Runtime,error){
 l,a,e:=s.admission(ctx,scope);if e!=nil{return Runtime{},e}
 record,e:=s.Journal.Lookup(scope);if e!=nil||record.Process==nil{return Runtime{},ErrLaunchUnknown}
 i:=record.Intent;if i.RuntimeID!=a.RuntimeID||i.Generation!=a.Generation||i.Version!=s.Version||i.BinarySHA256!=s.Digest{return Runtime{},ErrBoundary}
 restorer,ok:=s.Driver.(ReadyRuntimeRestorer);if !ok{return Runtime{},agentengine.ErrUnsupported}
 rollback,e:=restorer.RestoreReady(ctx,i,l,*record.Process);if e!=nil||rollback==nil{return Runtime{},ErrLaunchUnknown}
 r,e:=s.connect(ctx,i,l,*record.Process);if e!=nil{rollback();return Runtime{},e}
 return r,nil
}

// DescendantObserver is an optional host OS evidence capability. It must
// inspect the real execution boundary rather than trusting native tool status.
type DescendantObserver interface{
 VerifyNoDescendants(context.Context,LaunchIntent,Layout,ProcessIdentity)error
}
func(s *Supervisor) VerifyNoDescendants(ctx context.Context,scope agentengine.Scope,expected Runtime)error{
 if s==nil||ctx==nil||ctx.Err()!=nil{return ErrBoundary}
 observer,ok:=s.Driver.(DescendantObserver);if !ok{return ErrBoundary}
 current,e:=s.Lookup(ctx,scope);if e!=nil{return e}
 if current.Intent!=expected.Intent||current.Process!=expected.Process{return ErrBoundary}
 l,e:=PrepareLayout(s.Root,scope);if e!=nil{return e}
 return observer.VerifyNoDescendants(ctx,current.Intent,l,current.Process)
}
