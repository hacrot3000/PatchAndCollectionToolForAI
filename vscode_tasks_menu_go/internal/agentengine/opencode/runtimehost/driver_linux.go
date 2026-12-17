//go:build linux && (amd64 || arm64)

package runtimehost

import (
 "context"
 "crypto/rand"
 "crypto/sha256"
 "encoding/base64"
 "encoding/hex"
 "encoding/json"
 "io"
 "net"
 "os"
 "os/exec"
 "path/filepath"
 "strconv"
 "strings"
 "syscall"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/api/v2"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/netns"
)

// LaunchPlan is supplied by trusted host composition, not a project or client.
// Launcher must exec the pinned OpenCode binary in the same PID, inside a
// pre-provisioned isolated execution boundary. The plan must be stable for a
// launch ID. The private endpoint must be reachable only through that boundary.
// Paths are exact verified native /api/info paths, not guesses from XDG.
// No provider credentials may be included in this plan or launcher arguments.
type LaunchPlan struct {
 Launcher, LauncherSHA256 string
 Prefix []string
 ToolchainPath string
 UID, GID uint32
 Port uint16
 Paths map[string]string
 Network netns.Ref
 Mount *MountView
 RootFS *RootFSPlan
}

// LaunchBoundary is the OS containment implementation. PrepareLaunch must actually
// provision/attest a dedicated filesystem, process and egress boundary, pin
// both executables against replacement, and verify native version/flags.
// Inspect must recheck live policy, endpoint ownership, containment, API
// credential isolation and descendants. Abort and Stop must target only the
// original launch and stop its descendants; no unrestricted fallback exists.
// Merely returning nil from these methods is not an isolation implementation.
type LaunchBoundary interface {
 // Plan is a read-only, stable description. No launch or provision on lookup.
 Plan(context.Context, LaunchIntent, Layout, string) (LaunchPlan,error)
 PrepareLaunch(context.Context, LaunchIntent, Layout, LaunchPlan) error
 Inspect(context.Context, LaunchIntent, Layout, LaunchPlan, ProcessIdentity, ProcessEvidence) error
 Abort(context.Context, LaunchIntent, Layout, LaunchPlan) error
 Stop(context.Context, LaunchIntent, Layout, LaunchPlan, ProcessIdentity, *PinnedProcess) error
}

type LinuxDriver struct {
 Binary string
 Private *LaunchJournal // server-only directory, not runtime layout or workspace
 Boundary LaunchBoundary
 Cgroups *CgroupManager // optional independently enforced process/resource fence
 Identities *IdentityPool // required for curated root mode
}
var _ Driver = (*LinuxDriver)(nil)

type launchSecret struct { Intent LaunchIntent; PlanDigest, Password string }
type driverReceipt struct { Intent LaunchIntent; Process ProcessIdentity }

func(d *LinuxDriver) plan(ctx context.Context,i LaunchIntent,l Layout)(LaunchPlan,string,error){
 if d==nil||d.Private==nil||d.Boundary==nil||!validIntent(i)||l.Key!=i.Key||d.Binary==""||!filepath.IsAbs(l.Workspace)||within(l.Root,d.Private.root)||within(d.Private.root,l.Root)||within(l.Workspace,d.Private.root)||within(d.Private.root,l.Workspace){return LaunchPlan{},"",ErrBoundary}
 if _,e:=VerifyExecutable(d.Binary,i.BinarySHA256);e!=nil{return LaunchPlan{},"",ErrBoundary}
 p,e:=d.Boundary.Plan(ctx,i,l,d.Binary);if e!=nil{return LaunchPlan{},"",ErrBoundary}
 if p.Launcher==d.Binary||p.UID==0||p.Port<1024||!hexDigest(p.LauncherSHA256)||len(p.Paths)==0||len(p.Prefix)>128{return LaunchPlan{},"",ErrBoundary}
 for _,arg:=range p.Prefix{if len(arg)>8192||strings.ContainsRune(arg,0){return LaunchPlan{},"",ErrBoundary}}
 if _,e=VerifyExecutable(p.Launcher,p.LauncherSHA256);e!=nil{return LaunchPlan{},"",ErrBoundary};st,e:=os.Stat(p.Launcher);if e!=nil||st.Mode()&(os.ModeSetuid|os.ModeSetgid)!=0{return LaunchPlan{},"",ErrBoundary}
 if p.Network!=(netns.Ref{})&&!p.Network.Valid(){return LaunchPlan{},"",ErrBoundary}
 if p.Mount!=nil&&p.Mount.Validate()!=nil{return LaunchPlan{},"",ErrBoundary}
 if p.RootFS!=nil&&(p.Mount!=nil||d.Cgroups==nil||d.Identities==nil||!d.Identities.valid(i,p.UID,p.GID)||!p.Network.Valid()||os.Geteuid()!=0||p.RootFS.validateLayout(l,d.Binary,p.Launcher,d.Private.root)!=nil){return LaunchPlan{},"",ErrBoundary}
 if _,e=l.Environment(p.ToolchainPath);e!=nil{return LaunchPlan{},"",e}
 raw,e:=json.Marshal(p);if e!=nil{return LaunchPlan{},"",ErrBoundary};sum:=sha256.Sum256(raw);return p,hex.EncodeToString(sum[:]),nil
}
func endpoint(p LaunchPlan)string{return "http://"+net.JoinHostPort("127.0.0.1",strconv.Itoa(int(p.Port)))}
func(d *LinuxDriver) secret(i LaunchIntent,digest string)(launchSecret,error){var s launchSecret;if e:=d.Private.read(i.Key+".driver-secret.json",&s);e!=nil{return s,ErrBoundary};if s.Intent!=i||s.PlanDigest!=digest||!hexDigest(s.Password){return launchSecret{},ErrBoundary};return s,nil}

func(d *LinuxDriver) Start(ctx context.Context,i LaunchIntent,l Layout,binary string)(ProcessIdentity,error){
 if d==nil||binary!=d.Binary{return ProcessIdentity{},ErrBoundary};p,digest,e:=d.plan(ctx,i,l);if e!=nil{return ProcessIdentity{},e};if e=ctx.Err();e!=nil{return ProcessIdentity{},e}
 password:=make([]byte,32);if _,e=rand.Read(password);e!=nil{return ProcessIdentity{},ErrBoundary};s:=launchSecret{i,digest,hex.EncodeToString(password)}
 // Persist before spawn. A second Start is never allowed, even after failure.
 if e=d.Private.publish(i.Key+".driver-secret.json",s);e!=nil{return ProcessIdentity{},ErrLaunchUnknown}
 env,e:=l.Environment(p.ToolchainPath);if e!=nil{return ProcessIdentity{},e};env=append(env,"OPENCODE_PASSWORD="+s.Password)
 args:=append(append([]string{},p.Prefix...),binary,"serve","--hostname","127.0.0.1","--port",strconv.Itoa(int(p.Port)))
 cmd:=exec.Command(p.Launcher,args...);cmd.Dir=l.Workspace;cmd.Env=env;cmd.Stdout=io.Discard;cmd.Stderr=io.Discard // native server may print its password
 cmd.SysProcAttr=&syscall.SysProcAttr{Setpgid:true}
 if os.Geteuid()==0{cmd.SysProcAttr.Credential=&syscall.Credential{Uid:p.UID,Gid:p.GID,Groups:[]uint32{}}}else if uint32(os.Geteuid())!=p.UID||uint32(os.Getegid())!=p.GID{return ProcessIdentity{},ErrBoundary}
 if e=ctx.Err();e!=nil{return ProcessIdentity{},e}
 if e=d.Boundary.PrepareLaunch(ctx,i,l,p);e!=nil{return ProcessIdentity{},ErrBoundary}
 var cg CgroupReceipt
 var fs *rootFSReceipt
 complete:=false;defer func(){if !complete{cleanup,cancel:=context.WithTimeout(context.Background(),10*time.Second);defer cancel();if d.Cgroups!=nil&&cg.Name!=""{if e:=d.Cgroups.Kill(cleanup,i,cg);e==nil&&fs!=nil{_ = unmountRootFS(fs.Root,fs.View)}};_ = d.Boundary.Abort(cleanup,i,l,p)}}()
 if d.Cgroups!=nil{
  var fd *os.File;cg,fd,e=d.Cgroups.Prepare(i,p.UID);if e!=nil{return ProcessIdentity{},ErrBoundary};defer fd.Close()
  if e=d.Private.publish(i.Key+".driver-cgroup.json",cg);e!=nil{return ProcessIdentity{},ErrLaunchUnknown}
  cmd.SysProcAttr.UseCgroupFD=true;cmd.SysProcAttr.CgroupFD=int(fd.Fd())
 }
 if p.RootFS!=nil{
  if e=d.Identities.Reserve(i,p.UID,p.GID);e!=nil{return ProcessIdentity{},ErrBoundary}
  if e=d.Identities.PrepareLayoutIdentity(i,l,p.UID,p.GID);e!=nil{return ProcessIdentity{},ErrBoundary}
  root:=filepath.Join(d.Private.root,i.Key+".root");view,err:=provisionRootFS(root,*p.RootFS);if err!=nil{return ProcessIdentity{},ErrBoundary}
  fs=&rootFSReceipt{i,root,view};if e=verifyManagedConfig(filepath.Join(root,"etc/opencode/opencode.json"),p.RootFS.ManagedConfigSHA256);e!=nil{return ProcessIdentity{},ErrBoundary};if e=d.Private.publish(i.Key+".driver-rootfs.json",fs);e!=nil{return ProcessIdentity{},ErrLaunchUnknown}
  for path,pin:=range map[string]string{binary:i.BinarySHA256,p.Launcher:p.LauncherSHA256}{if _,e=VerifyExecutable(filepath.Join(root,strings.TrimPrefix(path,"/")),pin);e!=nil{return ProcessIdentity{},ErrBoundary}}
  cmd.SysProcAttr.Chroot=root;cmd.SysProcAttr.Unshareflags=syscall.CLONE_NEWNS
 }
 if e=ctx.Err();e!=nil{return ProcessIdentity{},e}
 if p.Network!=(netns.Ref{}){e=netns.Run(ctx,p.Network,cmd.Start)}else{e=cmd.Start()};if e!=nil{return ProcessIdentity{},ErrLaunchUnknown};exited:=make(chan struct{});go func(){_ = cmd.Wait();close(exited)}()
 tick:=time.NewTicker(100*time.Millisecond);defer tick.Stop();var identity ProcessIdentity
 // Wrapper must have exec'ed OpenCode; never record a launcher PID as ready.
 for{if ev,err:=ObserveProcess(cmd.Process.Pid);err==nil&&ev.BinarySHA256==i.BinarySHA256&&ev.UID==p.UID{identity=ProcessIdentity{PID:cmd.Process.Pid,StartMarker:ev.StartMarker,Endpoint:endpoint(p),Version:i.Version,BinarySHA256:i.BinarySHA256,Network:p.Network};if fs!=nil{identity.MountNS=ev.MountNS};break};select{case <-ctx.Done():return ProcessIdentity{},ErrLaunchUnknown;case <-exited:return ProcessIdentity{},ErrLaunchUnknown;case <-tick.C:}}
 if e=d.Private.publish(i.Key+".driver-process.json",driverReceipt{i,identity});e!=nil{return ProcessIdentity{},ErrLaunchUnknown}
 // Inspect may require a listening endpoint; wait within startup deadline.
 // Never publish ready merely because the port listens.
 for{probe,cancel:=context.WithTimeout(ctx,2*time.Second);guard,expected,err:=d.Verify(probe,i,l,identity);if err==nil{var client *v2.Client;client,err=clientForProcess(identity,expected,guard);if err==nil{err=client.VerifyAuthentication(probe);if err==nil{err=client.Probe(probe)}}};cancel();e=err;if e==nil{complete=true;return identity,nil};select{case <-ctx.Done():return ProcessIdentity{},ErrLaunchUnknown;case <-exited:return ProcessIdentity{},ErrLaunchUnknown;case <-tick.C:}}
}
func(d *LinuxDriver) Recover(ctx context.Context,i LaunchIntent,l Layout)(ProcessIdentity,error){
 if d==nil||d.Private==nil||!validIntent(i){return ProcessIdentity{},ErrBoundary};var r driverReceipt;if e:=d.Private.read(i.Key+".driver-process.json",&r);e!=nil||r.Intent!=i{return ProcessIdentity{},ErrLaunchUnknown};if _,_,e:=d.Verify(ctx,i,l,r.Process);e!=nil{return ProcessIdentity{},e};return r.Process,nil
}
type linuxGuard struct {driver *LinuxDriver; intent LaunchIntent; layout Layout; process ProcessIdentity; planDigest string}
func(g linuxGuard) Authorization(ctx context.Context)(string,error){
 p,digest,e:=g.driver.plan(ctx,g.intent,g.layout);if e!=nil||digest!=g.planDigest||g.process.Endpoint!=endpoint(p)||g.process.Network!=p.Network{return "",ErrBoundary};s,e:=g.driver.secret(g.intent,digest);if e!=nil{return "",e};pin,e:=PinProcess(g.process,p.UID);if e!=nil{return "",e};defer pin.Close();if p.Network!=(netns.Ref{}){if pin.Evidence.NetNS!=p.Network.Marker()||netns.Verify(ctx,p.Network)!=nil{return "",ErrBoundary}};if p.RootFS!=nil{if e=g.driver.Identities.VerifyLayoutIdentity(g.intent,g.layout,p.UID,p.GID);e!=nil{return "",ErrBoundary}};if e=g.driver.inspectRootFS(g.intent,p,g.process,pin.Evidence);e!=nil{return "",ErrBoundary};if p.Mount!=nil{if e=InspectMountView(g.process.PID,pin.Evidence,*p.Mount);e!=nil{return "",ErrBoundary}};if e=g.driver.Boundary.Inspect(ctx,g.intent,g.layout,p,g.process,pin.Evidence);e!=nil{return "",ErrBoundary};if e=g.driver.inspectCgroup(g.intent,pin.Evidence);e!=nil{return "",ErrBoundary};return "Basic "+base64.StdEncoding.EncodeToString([]byte("opencode:"+s.Password)),nil
}
func(d *LinuxDriver) Verify(ctx context.Context,i LaunchIntent,l Layout,identity ProcessIdentity)(v2.RuntimeGuard,v2.ExpectedIdentity,error){
 if !validProcess(i,identity){return nil,v2.ExpectedIdentity{},ErrBoundary};p,digest,e:=d.plan(ctx,i,l);if e!=nil||identity.Endpoint!=endpoint(p)||identity.Network!=p.Network{return nil,v2.ExpectedIdentity{},ErrBoundary};var receipt driverReceipt;if e=d.Private.read(i.Key+".driver-process.json",&receipt);e!=nil||receipt.Intent!=i||receipt.Process!=identity{return nil,v2.ExpectedIdentity{},ErrBoundary};guard:=linuxGuard{d,i,l,identity,digest};if _,e=guard.Authorization(ctx);e!=nil{return nil,v2.ExpectedIdentity{},e};return guard,v2.ExpectedIdentity{Version:i.Version,PID:identity.PID,Paths:p.Paths},nil
}
func(d *LinuxDriver) Stop(ctx context.Context,i LaunchIntent,l Layout,identity ProcessIdentity)error{
 if _,_,e:=d.Verify(ctx,i,l,identity);e!=nil{return e};p,_,e:=d.plan(ctx,i,l);if e!=nil{return e};pin,e:=PinProcess(identity,p.UID);if e!=nil{return e};defer pin.Close();if e=d.Boundary.Inspect(ctx,i,l,p,identity,pin.Evidence);e!=nil{return ErrBoundary};stopErr:=d.Boundary.Stop(ctx,i,l,p,identity,pin);if d.Cgroups!=nil{var cg CgroupReceipt;if e=d.Private.read(i.Key+".driver-cgroup.json",&cg);e!=nil{return ErrBoundary};if e=d.Cgroups.Kill(ctx,i,cg);e!=nil{return e};if p.RootFS!=nil{var fs rootFSReceipt;if e=d.Private.read(i.Key+".driver-rootfs.json",&fs);e!=nil||fs.Intent!=i||fs.Root!=filepath.Join(d.Private.root,i.Key+".root"){return ErrBoundary};if e=unmountRootFS(fs.Root,fs.View);e!=nil{return e}}};return stopErr
}

// Once a cgroup receipt exists, changing configuration to omit the manager
// cannot silently bypass verification of the original runtime.
func(d *LinuxDriver) inspectCgroup(i LaunchIntent,ev ProcessEvidence)error{
 var cg CgroupReceipt;e:=d.Private.read(i.Key+".driver-cgroup.json",&cg)
 if d.Cgroups==nil{if os.IsNotExist(e){return nil};return ErrBoundary}
 if e!=nil{return ErrBoundary};return d.Cgroups.Inspect(i,cg,ev)
}

func(d *LinuxDriver) inspectRootFS(i LaunchIntent,p LaunchPlan,identity ProcessIdentity,ev ProcessEvidence)error{
 var fs rootFSReceipt;e:=d.Private.read(i.Key+".driver-rootfs.json",&fs)
 if p.RootFS==nil{if os.IsNotExist(e)&&identity.MountNS==""{return nil};return ErrBoundary}
 if e!=nil||fs.Intent!=i||fs.Root!=filepath.Join(d.Private.root,i.Key+".root")||identity.MountNS==""||identity.MountNS!=ev.MountNS{return ErrBoundary}
 if e=verifyRootFS(fs.Root,fs.View);e!=nil{return e};if e=verifyManagedConfig(filepath.Join(fs.Root,"etc/opencode/opencode.json"),p.RootFS.ManagedConfigSHA256);e!=nil{return e};view:=fs.View;view.Namespace=identity.MountNS
 return InspectMountView(identity.PID,ev,view)
}

func(d *LinuxDriver) PrepareReserved(ctx context.Context,scope agentengine.Scope,a agentengine.RuntimeAdmission,i LaunchIntent,l Layout,binary string)error{
 if d==nil||d.Boundary==nil||binary!=d.Binary||ctx.Err()!=nil{return ErrBoundary}
 key,e:=RuntimeKey(scope);if e!=nil||key!=i.Key||l.Key!=key||a.RuntimeID!=i.RuntimeID||a.Generation!=i.Generation||!a.IsolationVerified||!a.EgressVerified{return ErrBoundary}
 if p,ok:=d.Boundary.(ReservedLaunchPreparer);ok{return p.PrepareReserved(ctx,scope,a,i,l,binary)}
 return nil
}

// GatewayRestorer restores only the previously provisioned gateway. The
// caller already verified the exact process and containment independently.
type GatewayRestorer interface {
 RestoreGateway(context.Context,LaunchIntent,Layout,LaunchPlan,ProcessIdentity,ProcessEvidence)(func(),error)
}

func(d *LinuxDriver) RestoreReady(ctx context.Context,i LaunchIntent,l Layout,identity ProcessIdentity)(func(),error){
 if ctx==nil||ctx.Err()!=nil||!validProcess(i,identity){return nil,ErrBoundary}
 p,digest,e:=d.plan(ctx,i,l);if e!=nil||p.RootFS==nil||!p.Network.Valid()||identity.Network!=p.Network||identity.Endpoint!=endpoint(p){return nil,ErrBoundary}
 var receipt driverReceipt;if e=d.Private.read(i.Key+".driver-process.json",&receipt);e!=nil||receipt.Intent!=i||receipt.Process!=identity{return nil,ErrBoundary}
 if _,e=d.secret(i,digest);e!=nil{return nil,e}
 pin,e:=PinProcess(identity,p.UID);if e!=nil{return nil,e};defer pin.Close()
 if pin.Evidence.NetNS!=p.Network.Marker()||netns.Verify(ctx,p.Network)!=nil{return nil,ErrBoundary}
 if e=d.Identities.VerifyLayoutIdentity(i,l,p.UID,p.GID);e!=nil{return nil,e}
 if e=d.inspectRootFS(i,p,identity,pin.Evidence);e!=nil{return nil,e}
 if e=d.inspectCgroup(i,pin.Evidence);e!=nil{return nil,e}
 restore,ok:=d.Boundary.(GatewayRestorer);if !ok{return nil,agentengine.ErrUnsupported}
 rollback,e:=restore.RestoreGateway(ctx,i,l,p,identity,pin.Evidence);if e!=nil||rollback==nil{return nil,ErrBoundary}
 // A restored listener is not enough: verify native authentication and
 // exact native identity again. Close only the new listener on failure.
 guard,expected,e:=d.Verify(ctx,i,l,identity)
 if e==nil{var c *v2.Client;c,e=clientForProcess(identity,expected,guard);if e==nil{e=c.VerifyAuthentication(ctx);if e==nil{e=c.Probe(ctx)}}}
 if e!=nil{rollback();return nil,ErrBoundary};return rollback,nil
}

// VerifyNoDescendants is read-only and requires the exact pinned runtime and
// cgroup receipt. It does not kill processes or release an execution lease.
func(d *LinuxDriver) VerifyNoDescendants(ctx context.Context,i LaunchIntent,l Layout,p ProcessIdentity)error{
 if ctx==nil||ctx.Err()!=nil||d==nil||d.Cgroups==nil{return ErrBoundary}
 if _,_,e:=d.Verify(ctx,i,l,p);e!=nil{return e}
 plan,_,e:=d.plan(ctx,i,l);if e!=nil{return e}
 pin,e:=PinProcess(p,plan.UID);if e!=nil{return e};defer pin.Close()
 var cg CgroupReceipt
 if e=d.Private.read(i.Key+".driver-cgroup.json",&cg);e!=nil{return ErrBoundary}
 if e=d.Cgroups.Inspect(i,cg,pin.Evidence);e!=nil{return e}
 if e=d.Cgroups.NoDescendants(i,cg,p.PID);e!=nil{return e}
 if _,_,e=d.Verify(ctx,i,l,p);e!=nil{return e}
 return d.Cgroups.NoDescendants(i,cg,p.PID)
}
