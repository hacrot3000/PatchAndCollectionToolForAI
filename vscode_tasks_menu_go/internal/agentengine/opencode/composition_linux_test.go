//go:build linux && (amd64 || arm64)

package opencode

import(
 "context"
 "errors"
 "net/http"
 "os"
 "path/filepath"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/api/v2"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/runtimehost"
)

type compositionFixture struct{calls int}
func(f *compositionFixture)VerifyTerminalDialect(context.Context,agentengine.SessionRef,runtimehost.Runtime)error{return agentengine.ErrScope}
func(f *compositionFixture)SealEffects(context.Context,agentengine.SessionRef,string,[]v2.TerminalWitness)(string,error){return "",agentengine.ErrScope}
func(f *compositionFixture)Submit(context.Context,agentengine.Engine,agentengine.SessionRef,agentengine.SubmitRequest)(agentengine.SubmitReceipt,error){return agentengine.SubmitReceipt{},agentengine.ErrScope}
func(f *compositionFixture)Reconcile(context.Context,agentengine.Engine,agentengine.SessionRef,string)(agentengine.SubmitReceipt,error){return agentengine.SubmitReceipt{},agentengine.ErrScope}
func(f *compositionFixture)Authorize(context.Context,agentengine.Scope,agentengine.Action,string)error{f.calls++;return agentengine.ErrScope}
func(f *compositionFixture)ResolveWorkspace(context.Context,agentengine.Scope)(agentengine.WorkspaceLease,error){f.calls++;return agentengine.WorkspaceLease{},agentengine.ErrScope}
func(f *compositionFixture)AdmitRuntime(context.Context,agentengine.Scope,agentengine.WorkspaceLease)(agentengine.RuntimeAdmission,error){f.calls++;return agentengine.RuntimeAdmission{},agentengine.ErrScope}
func(f *compositionFixture)Provision(context.Context,agentengine.Scope,agentengine.RuntimeAdmission)error{f.calls++;return agentengine.ErrScope}
func(f *compositionFixture)Plan(context.Context,runtimehost.LaunchIntent,runtimehost.Layout,string)(runtimehost.LaunchPlan,error){f.calls++;return runtimehost.LaunchPlan{},agentengine.ErrScope}
func(f *compositionFixture)PrepareLaunch(context.Context,runtimehost.LaunchIntent,runtimehost.Layout,runtimehost.LaunchPlan)error{f.calls++;return agentengine.ErrScope}
func(f *compositionFixture)Inspect(context.Context,runtimehost.LaunchIntent,runtimehost.Layout,runtimehost.LaunchPlan,runtimehost.ProcessIdentity,runtimehost.ProcessEvidence)error{return agentengine.ErrScope}
func(f *compositionFixture)Abort(context.Context,runtimehost.LaunchIntent,runtimehost.Layout,runtimehost.LaunchPlan)error{return agentengine.ErrScope}
func(f *compositionFixture)Stop(context.Context,runtimehost.LaunchIntent,runtimehost.Layout,runtimehost.LaunchPlan,runtimehost.ProcessIdentity,*runtimehost.PinnedProcess)error{return agentengine.ErrScope}
func(f *compositionFixture)Verify(context.Context,agentengine.Scope,runtimehost.Runtime)(v2.SessionLocation,bool,error){f.calls++;return v2.SessionLocation{},false,agentengine.ErrScope}

func TestComposeDisabledAndMissingBoundary(t *testing.T){
 h,e:=Compose(HostComposition{PrivateRoot:"/does-not-exist",Binary:"missing"});if e!=nil||h==nil||h.API!=nil||h.Adapter!=nil{t.Fatal(h,e)}
 if _,e=Compose(HostComposition{Enabled:true});!errors.Is(e,agentengine.ErrDisabled){t.Fatal(e)}
}
func TestComposeWiresConcreteAdapterWithoutLaunch(t *testing.T){
 root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)};work:=t.TempDir()
 bin:=filepath.Join(t.TempDir(),"fixture");if e:=os.WriteFile(bin,[]byte("fixture"),0700);e!=nil{t.Fatal(e)};digest,e:=runtimehost.VerifyExecutable(bin,"");if e!=nil{t.Fatal(e)}
 f:=&compositionFixture{};scope:=agentengine.Scope{ProjectID:"p",NativeUUID:"n",OwnerID:"local",WorkspaceID:"w",WorkspaceRoot:work,PolicyGeneration:"1",CredentialGeneration:"1"}
 c:=HostComposition{Enabled:true,PrivateRoot:root,Binary:bin,Version:"2.5.1",SHA256:digest,WorkspaceRoots:[]string{work},Runs:f,Terminal:f,Authz:f,Workspaces:f,RuntimePolicy:f,Credentials:f,Boundary:f,Dialect:f,Scope:func(*http.Request,string,agentengine.Action)(agentengine.Scope,error){return scope,nil}}
 h,e:=Compose(c);if e!=nil||h.API==nil||h.Supervisor==nil||h.Adapter==nil||f.calls!=0{t.Fatal(h,e,f.calls)}
 resolved,e:=h.API.Registry.Resolve(agentengine.OpenCodeEngine);if e!=nil||resolved!=h.Adapter{t.Fatal(resolved,e)}
 if _,e=h.API.Scope(nil,"conv",agentengine.ActionObserve);e!=nil{t.Fatal(e)}
 scope.WorkspaceRoot=t.TempDir();if _,e=h.API.Scope(nil,"conv",agentengine.ActionObserve);!errors.Is(e,agentengine.ErrScope){t.Fatal(e)}
 for _,name:=range []string{"bindings","operations","launch","driver","runtime"}{st,e:=os.Stat(filepath.Join(root,name));if e!=nil||st.Mode().Perm()!=0700{t.Fatal(name,e)}}
 c.WorkspaceRoots=[]string{root};if _,e=Compose(c);!errors.Is(e,agentengine.ErrDisabled){t.Fatal(e)}
 c.WorkspaceRoots=[]string{work};c.Boundary=nil;if _,e=Compose(c);!errors.Is(e,agentengine.ErrDisabled){t.Fatal(e)}
}
