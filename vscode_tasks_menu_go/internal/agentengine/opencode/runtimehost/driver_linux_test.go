//go:build linux && (amd64 || arm64)

package runtimehost

import (
 "context"
 "encoding/json"
 "errors"
 "net"
 "net/http"
 "os"
 "path/filepath"
 "strconv"
 "strings"
 "sync/atomic"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/api/v2"
)

// This boundary is explicitly a fixture; it does NOT implement containment.
type driverBoundaryFixture struct{plan LaunchPlan; prepared atomic.Int32; revoked atomic.Bool}
func(f *driverBoundaryFixture)Plan(context.Context,LaunchIntent,Layout,string)(LaunchPlan,error){return f.plan,nil}
func(f *driverBoundaryFixture)PrepareLaunch(context.Context,LaunchIntent,Layout,LaunchPlan)error{f.prepared.Add(1);return nil}
func(f *driverBoundaryFixture)Inspect(_ context.Context,_ LaunchIntent,_ Layout,p LaunchPlan,_ ProcessIdentity,e ProcessEvidence)error{if f.revoked.Load()||e.UID!=p.UID{return ErrBoundary};return nil}
func(f *driverBoundaryFixture)Abort(context.Context,LaunchIntent,Layout,LaunchPlan)error{return nil}
func(f *driverBoundaryFixture)Stop(_ context.Context,_ LaunchIntent,_ Layout,_ LaunchPlan,_ ProcessIdentity,p *PinnedProcess)error{return p.Terminate()}

func TestLinuxDriverFixtureServer(t *testing.T){
 // Invoked only by the disposable launcher fixture, not by normal test runs.
 args:=os.Args;at:=-1;for n,s:=range args{if s=="--"{at=n;break}};if at<0{return};args=args[at+1:];if len(args)!=5||args[0]!="serve"||args[1]!="--hostname"||args[2]!="127.0.0.1"||args[3]!="--port"{t.Fatal(args)}
 password:=os.Getenv("OPENCODE_PASSWORD");if !hexDigest(password)||os.Getenv("OPENAI_API_KEY")!=""{t.Fatal("invalid fixture environment")};if os.Geteuid()==0{t.Fatal("root runtime")}
 mux:=http.NewServeMux();mux.HandleFunc("/api/info",func(w http.ResponseWriter,r *http.Request){u,p,ok:=r.BasicAuth();if !ok||u!="opencode"||p!=password{w.WriteHeader(401);return};w.Header().Set("Content-Type","application/json");_ = json.NewEncoder(w).Encode(map[string]any{"version":"2.5.1","pid":os.Getpid(),"paths":map[string]string{"data":os.Getenv("XDG_DATA_HOME")}})})
 t.Fatal(http.ListenAndServe("127.0.0.1:"+args[4],mux))
}
func TestLinuxDriverLaunchRecoverAndLiveRevocation(t *testing.T){
 if os.Geteuid()==0{t.Skip("run separately as unprivileged user; fixture is not a sandbox")}
 root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)};private:=t.TempDir();if e:=os.Chmod(private,0700);e!=nil{t.Fatal(e)};j,e:=NewLaunchJournal(private);if e!=nil{t.Fatal(e)};scope:=fixtureScope(t.TempDir());l,e:=PrepareLayout(root,scope);if e!=nil{t.Fatal(e)}
 binary,e:=os.Executable();if e!=nil{t.Fatal(e)};binary,e=filepath.EvalSymlinks(binary);if e!=nil{t.Fatal(e)};digest,e:=VerifyExecutable(binary,"");if e!=nil{t.Fatal(e)}
 wrapper:=filepath.Join(t.TempDir(),"fixture-launcher");if e=os.WriteFile(wrapper,[]byte("#!/bin/sh\nbinary=$1; shift; exec \"$binary\" -test.run='^TestLinuxDriverFixtureServer$' -- \"$@\"\n"),0700);e!=nil{t.Fatal(e)};wrapperHash,e:=VerifyExecutable(wrapper,"");if e!=nil{t.Fatal(e)}
 listener,e:=net.Listen("tcp","127.0.0.1:0");if e!=nil{t.Fatal(e)};port:=listener.Addr().(*net.TCPAddr).Port;listener.Close();f:=&driverBoundaryFixture{plan:LaunchPlan{Launcher:wrapper,LauncherSHA256:wrapperHash,ToolchainPath:"/usr/bin:/bin",UID:uint32(os.Geteuid()),GID:uint32(os.Getegid()),Port:uint16(port),Paths:map[string]string{"data":l.Data}}};d:=&LinuxDriver{Binary:binary,Private:j,Boundary:f}
 i:=LaunchIntent{Key:l.Key,LaunchID:strings.Repeat("1",32),RuntimeID:"fixture",Generation:1,Version:"2.5.1",BinarySHA256:digest};ctx,cancel:=context.WithTimeout(context.Background(),15*time.Second);defer cancel();t.Setenv("OPENAI_API_KEY","must-not-inherit");p,e:=d.Start(ctx,i,l,binary);if e!=nil{t.Fatal(e)};defer func(){f.revoked.Store(false);_ = d.Stop(context.Background(),i,l,p)}()
 if p.PID<=0||p.Endpoint!="http://127.0.0.1:"+strconv.Itoa(port)||f.prepared.Load()!=1{t.Fatal(p)}
 d2:=&LinuxDriver{Binary:binary,Private:j,Boundary:f};if got,e:=d2.Recover(ctx,i,l);e!=nil||got!=p{t.Fatal(got,e)};if _,e=d2.Start(ctx,i,l,binary);!errors.Is(e,ErrLaunchUnknown)||f.prepared.Load()!=1{t.Fatal(e)};g,expected,e:=d2.Verify(ctx,i,l,p);if e!=nil{t.Fatal(e)};c,e:=v2.NewClient(p.Endpoint,expected,g);if e!=nil{t.Fatal(e)};if e=c.VerifyAuthentication(ctx);e!=nil{t.Fatal(e)};if e=c.Probe(ctx);e!=nil{t.Fatal(e)}
 f.revoked.Store(true);if _,e=g.Authorization(ctx);!errors.Is(e,ErrBoundary){t.Fatal(e)};f.revoked.Store(false);wrong:=p;wrong.StartMarker+="stale";if _,_,e=d2.Verify(ctx,i,l,wrong);!errors.Is(e,ErrBoundary){t.Fatal(e)}
 if e=d2.Stop(ctx,i,l,p);e!=nil{t.Fatal(e)}
}
func TestLinuxDriverRefusesUnverifiedPlan(t *testing.T){
 root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)};j,e:=NewLaunchJournal(root);if e!=nil{t.Fatal(e)};scope:=fixtureScope(t.TempDir());l:=Layout{Key:strings.Repeat("a",64),Root:scope.WorkspaceRoot+"-runtime",Workspace:scope.WorkspaceRoot};d:=&LinuxDriver{Private:j};i:=LaunchIntent{Key:l.Key,LaunchID:strings.Repeat("1",32),RuntimeID:"r",Generation:1,Version:"2.5.1",BinarySHA256:strings.Repeat("b",64)};if _,_,e=d.plan(context.Background(),i,l);!errors.Is(e,ErrBoundary){t.Fatal(e)}
 // No policy admission from a caller-selected scope: the supervisor's gate remains mandatory.
}
