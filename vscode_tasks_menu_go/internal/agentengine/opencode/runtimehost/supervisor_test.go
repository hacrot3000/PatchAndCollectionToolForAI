package runtimehost

import (
 "context"
 "errors"
 "fmt"
 "net/http"
 "net/http/httptest"
 "os"
 "path/filepath"
 "sync"
 "sync/atomic"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/api/v2"
)

type hostFixture struct{ admission agentengine.RuntimeAdmission; provision atomic.Int32 }
func(h *hostFixture) ResolveWorkspace(_ context.Context,s agentengine.Scope)(agentengine.WorkspaceLease,error){return agentengine.WorkspaceLease{ID:s.WorkspaceID,Root:s.WorkspaceRoot,Writable:true},nil}
func(h *hostFixture) AdmitRuntime(context.Context,agentengine.Scope,agentengine.WorkspaceLease)(agentengine.RuntimeAdmission,error){return h.admission,nil}
func(h *hostFixture) Provision(context.Context,agentengine.Scope,agentengine.RuntimeAdmission)error{h.provision.Add(1);return nil}
type fixtureGuard struct{}
func(fixtureGuard)Authorization(context.Context)(string,error){return "Basic synthetic",nil}
type driverFixture struct{mu sync.Mutex; p ProcessIdentity; start atomic.Int32; stop atomic.Int32; failStart bool; wrongIdentity bool; endpoint string}
func(d *driverFixture)Start(_ context.Context,i LaunchIntent,_ Layout,_ string)(ProcessIdentity,error){d.mu.Lock();defer d.mu.Unlock();d.start.Add(1);d.p=ProcessIdentity{PID:42,StartMarker:"boot:42",Endpoint:d.endpoint,Version:i.Version,BinarySHA256:i.BinarySHA256};if d.failStart{return ProcessIdentity{},errors.New("lost launch reply")};return d.p,nil}
func(d *driverFixture)Recover(context.Context,LaunchIntent,Layout)(ProcessIdentity,error){d.mu.Lock();defer d.mu.Unlock();if d.p.PID==0{return ProcessIdentity{},ErrLaunchUnknown};return d.p,nil}
func(d *driverFixture)Verify(_ context.Context,_ LaunchIntent,_ Layout,p ProcessIdentity)(v2.RuntimeGuard,v2.ExpectedIdentity,error){d.mu.Lock();defer d.mu.Unlock();if d.wrongIdentity||p!=d.p{return nil,v2.ExpectedIdentity{},ErrBoundary};return fixtureGuard{},v2.ExpectedIdentity{Version:p.Version,PID:p.PID,Paths:map[string]string{"data":"/fake"}},nil}
func(d *driverFixture)Stop(context.Context,LaunchIntent,Layout,ProcessIdentity)error{d.stop.Add(1);return nil}
func supervisorFixture(t *testing.T)(*Supervisor,*driverFixture,*hostFixture,agentengine.Scope){t.Helper();root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)};journal:=t.TempDir();if e:=os.Chmod(journal,0700);e!=nil{t.Fatal(e)};j,e:=NewLaunchJournal(journal);if e!=nil{t.Fatal(e)};bin:=filepath.Join(t.TempDir(),"fake-opencode");if e=os.WriteFile(bin,[]byte("fake"),0700);e!=nil{t.Fatal(e)};digest,e:=VerifyExecutable(bin,"");if e!=nil{t.Fatal(e)};server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){if r.Header.Get("Authorization")!="Basic synthetic"||r.URL.Path!="/api/info"{t.Error("unexpected call");w.WriteHeader(401);return};w.Header().Set("Content-Type","application/json");fmt.Fprint(w,`{"version":"2.5.1","pid":42,"paths":{"data":"/fake"}}`)}));t.Cleanup(server.Close);d:=&driverFixture{endpoint:server.URL};h:=&hostFixture{admission:agentengine.RuntimeAdmission{RuntimeID:"r",Generation:1,IsolationVerified:true,EgressVerified:true}};s:=&Supervisor{Journal:j,Root:root,Binary:bin,Version:"2.5.1",Digest:digest,Policy:h,Workspaces:h,Credentials:h,Driver:d};return s,d,h,fixtureScope(t.TempDir())}
func TestSupervisorLostStartReconcilesWithoutDuplicate(t *testing.T){s,d,h,scope:=supervisorFixture(t);d.failStart=true;ctx:=context.Background();if _,e:=s.Ensure(ctx,scope);!errors.Is(e,ErrLaunchUnknown){t.Fatal(e)};if _,e:=s.Lookup(ctx,scope);!errors.Is(e,ErrLaunchUnknown){t.Fatal(e)};r,e:=s.Ensure(ctx,scope);if e!=nil||r.Process.PID!=42{t.Fatal(r,e)};if d.start.Load()!=1||h.provision.Load()!=1{t.Fatal("duplicate side effect")};r,e=s.Lookup(ctx,scope);if e!=nil||r.Client==nil{t.Fatal(r,e)};d.wrongIdentity=true;if e=s.Stop(ctx,scope);e==nil||d.stop.Load()!=0{t.Fatal("stopped unverified process",e)};d.wrongIdentity=false;if e=s.Stop(ctx,scope);e!=nil||d.stop.Load()!=1{t.Fatal(e)} }
func TestSupervisorConcurrentAdmissionAndRevocation(t *testing.T){s,d,h,scope:=supervisorFixture(t);ctx:=context.Background();var wg sync.WaitGroup;for i:=0;i<12;i++{wg.Add(1);go func(){defer wg.Done();_,e:=s.Ensure(ctx,scope);if e!=nil&&!errors.Is(e,ErrLaunchUnknown){t.Error(e)}}()};wg.Wait();if d.start.Load()!=1||h.provision.Load()!=1{t.Fatal("duplicate start")};h.admission.EgressVerified=false;if _,e:=s.Lookup(ctx,scope);!errors.Is(e,ErrBoundary){t.Fatal(e)};if _,e:=s.Ensure(ctx,scope);!errors.Is(e,ErrBoundary){t.Fatal(e)}}

type restoreFixture struct{*driverFixture; restored,rolledBack atomic.Int32; reject bool}
func(d *restoreFixture)RestoreReady(_ context.Context,_ LaunchIntent,_ Layout,p ProcessIdentity)(func(),error){
 if p!=d.p{return nil,ErrBoundary};d.restored.Add(1)
 if d.reject{return nil,ErrBoundary};return func(){d.rolledBack.Add(1)},nil
}
func TestSupervisorExplicitReadyRestoreNeverStartsOrProvisions(t *testing.T){
 s,d,h,scope:=supervisorFixture(t);ctx:=context.Background();f:=&restoreFixture{driverFixture:d};s.Driver=f
 if _,e:=s.RestoreReadyRuntime(ctx,scope);!errors.Is(e,ErrLaunchUnknown)||f.restored.Load()!=0||d.start.Load()!=0{t.Fatal(e)}
 if _,e:=s.Ensure(ctx,scope);e!=nil{t.Fatal(e)}
 if _,e:=s.Lookup(ctx,scope);e!=nil||f.restored.Load()!=0{t.Fatal(e)}
 if _,e:=s.RestoreReadyRuntime(ctx,scope);e!=nil||f.restored.Load()!=1||h.provision.Load()!=1||d.start.Load()!=1{t.Fatal(e)}
 d.wrongIdentity=true;if _,e:=s.RestoreReadyRuntime(ctx,scope);e==nil||f.rolledBack.Load()!=1{t.Fatal(e)}
 d.wrongIdentity=false;h.admission.EgressVerified=false
 if _,e:=s.RestoreReadyRuntime(ctx,scope);e==nil||f.restored.Load()!=2{t.Fatal(e)}
}
func TestSupervisorPendingLaunchNotEligibleForGatewayRestore(t *testing.T){
 s,d,_,scope:=supervisorFixture(t);ctx:=context.Background();f:=&restoreFixture{driverFixture:d};s.Driver=f;d.failStart=true
 if _,e:=s.Ensure(ctx,scope);!errors.Is(e,ErrLaunchUnknown){t.Fatal(e)}
 if _,e:=s.RestoreReadyRuntime(ctx,scope);!errors.Is(e,ErrLaunchUnknown)||f.restored.Load()!=0||d.start.Load()!=1{t.Fatal(e)}
}
