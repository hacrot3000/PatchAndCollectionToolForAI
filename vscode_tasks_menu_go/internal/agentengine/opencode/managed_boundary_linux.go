//go:build linux && (amd64 || arm64)

package opencode

import (
 "context"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"
 "reflect"
 "sync"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/egress"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/netns"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/runtimehost"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/sandbox"
)

type ManagedLaunchSpec struct{
 Grant egress.Grant
 Catalog egress.ManagedProvider
 Network netns.Ref
 UID,GID uint32
 APIPort,GatewayPort uint16
 Launcher,LauncherSHA256,ToolchainPath string
 Paths map[string]string
 Toolchain []runtimehost.RootBind
}
// ManagedLaunchAuthority must independently authorize the exact workspace,
// UID and exclusive namespace, attest toolchain contents and pinned binary
// dialect, and enforce live credential generation and egress policy.
// Resolve is called only on the winning launch reservation. Check must be
// read-only and live; a static configuration is NOT adequate authorization.
type ManagedLaunchAuthority interface {
 Resolve(context.Context,agentengine.Scope,agentengine.RuntimeAdmission,runtimehost.LaunchIntent,runtimehost.Layout,string)(ManagedLaunchSpec,error)
 Check(context.Context,runtimehost.LaunchIntent,runtimehost.Layout,ManagedLaunchSpec)error
}
type managedReceipt struct {
 Version int
 Intent runtimehost.LaunchIntent
 Layout runtimehost.Layout
 Binary string
 Spec ManagedLaunchSpec
 Config egress.PreparedConfig
}

// ManagedBoundary is a concrete launch/config/gateway coordinator for the
// curated root LinuxDriver. Actual OS restrictions are applied by the driver
// (cgroup, UID, namespace, chroot) and the pinned Landlock launcher. It cannot
// be enabled without a real host authority, egress policy and credential
// broker. The host lifecycle context must outlive HTTP session creation.
type ManagedBoundary struct{
 root string
 life context.Context
 authority ManagedLaunchAuthority
 configs *egress.ConfigStore
 policy egress.Policy
 keys egress.CredentialBroker
 mu sync.Mutex
 gateways map[string]*egress.PrivateGateway
}
var _ runtimehost.LaunchBoundary=(*ManagedBoundary)(nil)
var _ runtimehost.ReservedLaunchPreparer=(*ManagedBoundary)(nil)
func OpenManagedBoundary(life context.Context,root string,authority ManagedLaunchAuthority,configs *egress.ConfigStore,policy egress.Policy,keys egress.CredentialBroker)(*ManagedBoundary,error){
 if life==nil||life.Err()!=nil||authority==nil||configs==nil||policy==nil||keys==nil||!filepath.IsAbs(root)||filepath.Clean(root)!=root||root=="/"{return nil,agentengine.ErrDisabled}
 actual,e:=filepath.EvalSymlinks(root);if e!=nil||actual!=root{return nil,agentengine.ErrScope}
 st,e:=os.Lstat(root);if e!=nil||!st.IsDir()||st.Mode().Perm()!=0700{return nil,agentengine.ErrScope}
 return &ManagedBoundary{root:root,life:life,authority:authority,configs:configs,policy:policy,keys:keys,gateways:map[string]*egress.PrivateGateway{}},nil
}
func validManaged(i runtimehost.LaunchIntent,l runtimehost.Layout,s ManagedLaunchSpec)bool{
 key,e:=runtimehost.RuntimeKey(s.Grant.Scope);return e==nil&&key==i.Key&&l.Key==key&&s.Grant.Scope.WorkspaceRoot==l.Workspace&&s.Grant.RuntimeID==i.RuntimeID&&s.Grant.RuntimeGeneration==i.Generation&&s.Network.Valid()&&s.UID>=10000&&s.UID==s.GID&&s.APIPort>=1024&&s.GatewayPort>=1024&&s.APIPort!=s.GatewayPort&&len(s.Paths)>0&&len(s.Toolchain)>0&&len(s.Toolchain)<=64
}
func(b *ManagedBoundary) receiptPath(i runtimehost.LaunchIntent)(string,error){
 if b==nil||len(i.Key)!=64||len(i.LaunchID)!=32{return "",agentengine.ErrScope}
 for _,c:=range i.Key+i.LaunchID{if !((c>='0'&&c<='9')||(c>='a'&&c<='f')){return "",agentengine.ErrScope}}
 return filepath.Join(b.root,i.Key+".json"),nil
}
func(b *ManagedBoundary) publish(i runtimehost.LaunchIntent,r managedReceipt)error{
 path,e:=b.receiptPath(i);if e!=nil{return e};raw,e:=json.Marshal(r);if e!=nil||len(raw)>256<<10{return agentengine.ErrScope}
 f,e:=os.CreateTemp(b.root,".managed-");if e!=nil{return e};defer os.Remove(f.Name())
 if _,e=f.Write(raw);e!=nil{f.Close();return e};if e=f.Sync();e!=nil{f.Close();return e};if e=f.Close();e!=nil{return e}
 if e=os.Link(f.Name(),path);e!=nil{return e};d,e:=os.Open(b.root);if e!=nil{return e};defer d.Close();return d.Sync()
}
func(b *ManagedBoundary) read(ctx context.Context,i runtimehost.LaunchIntent,l runtimehost.Layout)(managedReceipt,error){
 var r managedReceipt;path,e:=b.receiptPath(i);if e!=nil||ctx==nil||ctx.Err()!=nil||b.life.Err()!=nil{return r,agentengine.ErrScope}
 st,e:=os.Lstat(path);if e!=nil||!st.Mode().IsRegular()||st.Mode().Perm()!=0600||st.Size()>256<<10{return r,agentengine.ErrScope}
 f,e:=os.Open(path);if e!=nil{return r,e};defer f.Close();opened,e:=f.Stat();if e!=nil||!os.SameFile(st,opened){return r,agentengine.ErrScope}
 raw,e:=io.ReadAll(io.LimitReader(f,(256<<10)+1));if e!=nil||len(raw)>256<<10||json.Unmarshal(raw,&r)!=nil||r.Version!=1||r.Intent!=i||r.Layout!=l||!validManaged(i,l,r.Spec){return managedReceipt{},agentengine.ErrScope}
 ref,e:=b.configs.Lookup(r.Spec.Grant,i.LaunchID,r.Spec.Catalog,r.Spec.GatewayPort);if e!=nil||ref!=r.Config{return managedReceipt{},agentengine.ErrScope}
 if e=b.authority.Check(ctx,i,l,r.Spec);e!=nil{return managedReceipt{},e};return r,nil
}
func(b *ManagedBoundary) PrepareReserved(ctx context.Context,scope agentengine.Scope,a agentengine.RuntimeAdmission,i runtimehost.LaunchIntent,l runtimehost.Layout,binary string)error{
 if b==nil||ctx==nil||ctx.Err()!=nil||b.life.Err()!=nil{return agentengine.ErrScope}
 path,e:=b.receiptPath(i);if e!=nil{return e};if _,e=os.Lstat(path);!errors.Is(e,os.ErrNotExist){return runtimehost.ErrLaunchUnknown}
 s,e:=b.authority.Resolve(ctx,scope,a,i,l,binary);if e!=nil||s.Grant.Scope!=scope||!validManaged(i,l,s)||a.RuntimeID!=i.RuntimeID||a.Generation!=i.Generation{return agentengine.ErrScope}
 if e=b.authority.Check(ctx,i,l,s);e!=nil{return e}
 if e=netns.Verify(ctx,s.Network);e!=nil{return e}
 ref,e:=b.configs.Provision(s.Grant,i.LaunchID,s.Catalog,s.GatewayPort);if e!=nil{return e}
 r:=managedReceipt{1,i,l,binary,s,ref}
 if _,e=managedPlan(r);e!=nil{return e}
 return b.publish(i,r)
}
func managedPlan(r managedReceipt)(runtimehost.LaunchPlan,error){
 s,l:=r.Spec,r.Layout
 binds:=append([]runtimehost.RootBind(nil),s.Toolchain...)
 ro:=[]string{};for _,v:=range binds{if !v.ReadOnly||v.Source!=v.Target{return runtimehost.LaunchPlan{},agentengine.ErrScope};ro=append(ro,v.Target)}
 rw:=[]string{l.Workspace,l.Home,l.Config,l.Data,l.Cache,l.State,l.Temp,l.Logs}
 for _,dir:=range rw{binds=append(binds,runtimehost.RootBind{Source:dir,Target:dir})}
 config:="/etc/opencode/opencode.json"
 binds=append(binds,runtimehost.RootBind{Source:r.Config.Path,Target:config,ReadOnly:true});ro=append(ro,config)
 token,e:=sandbox.Encode(sandbox.Policy{ReadOnly:ro,Writable:rw,BindPort:s.APIPort,ConnectPorts:[]uint16{s.GatewayPort}});if e!=nil||len(token)>8192{return runtimehost.LaunchPlan{},agentengine.ErrScope}
 return runtimehost.LaunchPlan{Launcher:s.Launcher,LauncherSHA256:s.LauncherSHA256,Prefix:[]string{"--policy",token},ToolchainPath:s.ToolchainPath,UID:s.UID,GID:s.GID,Port:s.APIPort,Paths:s.Paths,Network:s.Network,RootFS:&runtimehost.RootFSPlan{Binds:binds,ManagedConfigSHA256:r.Config.SHA256}},nil
}
func(b *ManagedBoundary) Plan(ctx context.Context,i runtimehost.LaunchIntent,l runtimehost.Layout,binary string)(runtimehost.LaunchPlan,error){
 r,e:=b.read(ctx,i,l);if e!=nil||r.Binary!=binary{return runtimehost.LaunchPlan{},agentengine.ErrScope};return managedPlan(r)
}
func(b *ManagedBoundary) PrepareLaunch(ctx context.Context,i runtimehost.LaunchIntent,l runtimehost.Layout,p runtimehost.LaunchPlan)error{
 r,e:=b.read(ctx,i,l);if e!=nil{return e};expected,e:=managedPlan(r);if e!=nil||!reflect.DeepEqual(expected,p){return agentengine.ErrScope}
 b.mu.Lock();defer b.mu.Unlock()
 if b.gateways[i.Key]!=nil{return runtimehost.ErrLaunchUnknown}
 g,e:=b.configs.ListenPrepared(b.life,r.Spec.Network,r.Spec.Grant,i.LaunchID,r.Spec.Catalog,r.Spec.GatewayPort,b.policy,b.keys);if e!=nil{return e}
 b.gateways[i.Key]=g;return nil
}
func(b *ManagedBoundary) Inspect(ctx context.Context,i runtimehost.LaunchIntent,l runtimehost.Layout,p runtimehost.LaunchPlan,identity runtimehost.ProcessIdentity,ev runtimehost.ProcessEvidence)error{
 r,e:=b.read(ctx,i,l);if e!=nil{return e};expected,e:=managedPlan(r);if e!=nil||!reflect.DeepEqual(expected,p)||identity.Network!=r.Spec.Network||ev.NetNS!=r.Spec.Network.Marker()||ev.UID!=r.Spec.UID||identity.MountNS==""||identity.MountNS!=ev.MountNS{return agentengine.ErrScope}
 b.mu.Lock();g:=b.gateways[i.Key];b.mu.Unlock();if g==nil{return runtimehost.ErrBoundary};select{case <-g.Done():return runtimehost.ErrBoundary;default:return nil}
}
func(b *ManagedBoundary) closeGateway(i runtimehost.LaunchIntent){
 b.mu.Lock();g:=b.gateways[i.Key];delete(b.gateways,i.Key);b.mu.Unlock();if g!=nil{g.Close()}
}
func(b *ManagedBoundary) Abort(_ context.Context,i runtimehost.LaunchIntent,_ runtimehost.Layout,_ runtimehost.LaunchPlan)error{b.closeGateway(i);return nil}
func(b *ManagedBoundary) Stop(ctx context.Context,i runtimehost.LaunchIntent,_ runtimehost.Layout,_ runtimehost.LaunchPlan,_ runtimehost.ProcessIdentity,p *runtimehost.PinnedProcess)error{
 b.closeGateway(i);if ctx.Err()!=nil||p==nil{return runtimehost.ErrBoundary};return p.Terminate()
}

// RestoreGateway is invoked only by explicit startup recovery after the
// LinuxDriver independently attests the exact existing process. Never call
// Resolve, Provision or PrepareLaunch here. A failed bind leaves the runtime
// inaccessible and its reservations intact.
func(b *ManagedBoundary) RestoreGateway(ctx context.Context,i runtimehost.LaunchIntent,l runtimehost.Layout,p runtimehost.LaunchPlan,identity runtimehost.ProcessIdentity,ev runtimehost.ProcessEvidence)(func(),error){
 r,e:=b.read(ctx,i,l);if e!=nil{return nil,e}
 expected,e:=managedPlan(r);if e!=nil||!reflect.DeepEqual(expected,p)||identity.Network!=r.Spec.Network||ev.NetNS!=r.Spec.Network.Marker()||ev.UID!=r.Spec.UID||identity.MountNS==""||identity.MountNS!=ev.MountNS{return nil,agentengine.ErrScope}
 if e=netns.Verify(ctx,r.Spec.Network);e!=nil{return nil,e}
 b.mu.Lock();defer b.mu.Unlock()
 if old:=b.gateways[i.Key];old!=nil{
  select{case <-old.Done():delete(b.gateways,i.Key);default:return func(){},nil}
 }
 g,e:=b.configs.ListenPrepared(b.life,r.Spec.Network,r.Spec.Grant,i.LaunchID,r.Spec.Catalog,r.Spec.GatewayPort,b.policy,b.keys);if e!=nil{return nil,e}
 b.gateways[i.Key]=g
 return func(){b.mu.Lock();if b.gateways[i.Key]==g{delete(b.gateways,i.Key)};b.mu.Unlock();g.Close()},nil
}
