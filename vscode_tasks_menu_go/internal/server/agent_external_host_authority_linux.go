//go:build linux && (amd64 || arm64)

package server

import (
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "io"
 "net/http"
 "net/netip"
 "os"
 "path/filepath"
 "reflect"
 "strings"
 "syscall"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/egress"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/netns"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/runtimehost"
)

// LocalExternalProfile is an administrator-owned deployment artifact, never
// a TaskDeck project setting or HTTP input. It authorizes exactly one local
// project/runtime generation and a pre-reserved UID/network namespace. The
// administrator must curate its workspace and toolchain mounts (including
// secrets, hardlinks, ownership and external writers), reserve the namespace
// exclusively, and attest actual binary/dialect compatibility separately.
// A pinned profile is not by itself proof that an OpenCode binary is safe.
type LocalExternalProfile struct {
 Version int
 ProjectID, NativeUUID, WorkspaceID, WorkspaceRoot string
 ProviderID, ProviderVersion, CredentialGeneration string
 RuntimeID string
 RuntimeGeneration uint64
 PinnedIP netip.Addr
 Network netns.Ref
 UID uint32
 APIPort, GatewayPort uint16
 Binary, BinarySHA256, NativeVersion string
 Launcher, LauncherSHA256, ToolchainPath string
 Paths map[string]string
 Toolchain []runtimehost.RootBind
 DefaultModel string
 // Optional, explicitly pinned administrator evidence for the V2 dialect.
 DialectSchemaPath, DialectSchemaSHA256, DialectReportPath, DialectReportSHA256 string
 ContextLimits map[string]int
 // Optional controls are administrator-owned and included in the profile pin.
 Controls LocalExternalControls
 // Zero disables child capability. Nonzero requires pinned native budget
 // and independent child permission attestation, not a prompt-based limit.
 ChildActiveLimit int
 // Opt-in text snapshots use the existing host/client project-file pipeline.
 TextAttachments bool
}

type LocalExternalAuthority struct {
 access *ExternalProviderAccess
 path, digest string
 profile LocalExternalProfile
}
var _ agentengine.Authz=(*LocalExternalAuthority)(nil)
var _ agentengine.WorkspaceResolver=(*LocalExternalAuthority)(nil)
var _ agentengine.RuntimePolicy=(*LocalExternalAuthority)(nil)
var _ agentengine.CredentialBroker=(*LocalExternalAuthority)(nil)
var _ opencode.ManagedLaunchAuthority=(*LocalExternalAuthority)(nil)

func localProfileDigest(raw []byte)string{h:=sha256.Sum256(raw);return hex.EncodeToString(h[:])}
func localRootOwnedPath(path string,file bool)error{
 if !filepath.IsAbs(path)||filepath.Clean(path)!=path||path=="/"{return agentengine.ErrScope}
 for here:=path;;here=filepath.Dir(here){
  st,e:=os.Lstat(here);if e!=nil{return agentengine.ErrScope}
  owner,ok:=st.Sys().(*syscall.Stat_t)
  if !ok||owner.Uid!=0||st.Mode().Perm()&0022!=0{return agentengine.ErrScope}
  if here==path&&file{if !st.Mode().IsRegular()||st.Mode().Perm()&0077!=0{return agentengine.ErrScope}
  }else if !st.IsDir(){return agentengine.ErrScope}
  if here=="/"{break}
 };return nil
}
func readLocalExternalProfile(path,pin string)(LocalExternalProfile,error){
 var p LocalExternalProfile
 if len(pin)!=64||localRootOwnedPath(path,true)!=nil{return p,agentengine.ErrDisabled}
 st,e:=os.Lstat(path);if e!=nil||st.Size()<=0||st.Size()>128<<10{return p,agentengine.ErrScope}
 f,e:=os.Open(path);if e!=nil{return p,agentengine.ErrScope};defer f.Close()
 opened,e:=f.Stat();if e!=nil||!os.SameFile(st,opened){return p,agentengine.ErrScope}
 raw,e:=io.ReadAll(io.LimitReader(f,(128<<10)+1));if e!=nil||len(raw)>128<<10||localProfileDigest(raw)!=pin{return p,agentengine.ErrScope}
 d:=json.NewDecoder(bytes.NewReader(raw));d.DisallowUnknownFields();var extra any
 if d.Decode(&p)!=nil||d.Decode(&extra)!=io.EOF||p.Version!=1{return LocalExternalProfile{},agentengine.ErrScope}
 return p,nil
}
func(p LocalExternalProfile) scope(pin string)agentengine.Scope{
 return agentengine.Scope{ProjectID:p.ProjectID,NativeUUID:p.NativeUUID,OwnerID:"local",WorkspaceID:p.WorkspaceID,WorkspaceRoot:p.WorkspaceRoot,PolicyGeneration:pin,CredentialGeneration:p.CredentialGeneration}
}
func(p LocalExternalProfile) admission()agentengine.RuntimeAdmission{
 return agentengine.RuntimeAdmission{RuntimeID:p.RuntimeID,Generation:p.RuntimeGeneration,IsolationVerified:true,EgressVerified:true}
}
func(p LocalExternalProfile) grant(pin,endpoint string)egress.Grant{
 return egress.Grant{Scope:p.scope(pin),RuntimeID:p.RuntimeID,RuntimeGeneration:p.RuntimeGeneration,ProviderID:p.ProviderID,Route:"/v1/chat/completions",Upstream:endpoint,PinnedIP:p.PinnedIP}
}
// Reuse exact provider catalog, not a second independent model configuration.
// TaskDeck's input/output limits do not establish total context length: require
// explicit administrator-attested context limit for every selected model.
// Media is disabled until the external redaction path supports it.
func localManagedCatalog(p LocalExternalProfile,provider agentchat.ProviderConfig)(egress.ManagedProvider,error){
 m:=egress.ManagedProvider{ProviderID:p.ProviderID,DefaultModel:p.DefaultModel}
 if provider.ID!=p.ProviderID||provider.APIType!="chat_completions"||len(provider.TrustedSharedIPs)!=0||len(p.ContextLimits)==0||len(p.ContextLimits)>len(provider.Models){return m,agentengine.ErrScope}
 for _,model:=range provider.Models{
  limit,ok:=p.ContextLimits[model.ID];if !ok{continue}
  if model.MaxInputTokens<=0||model.MaxOutputTokens<=0||limit<model.MaxInputTokens||limit<model.MaxOutputTokens{return m,agentengine.ErrScope}
  efforts:=[]string{};for _,effort:=range model.ReasoningEfforts{if effort!="none"{efforts=append(efforts,effort)}}
  name:=model.Name;if name==""{name=model.ID}
  m.Models=append(m.Models,egress.ModelConfig{ID:model.ID,Name:name,Context:limit,Input:model.MaxInputTokens,Output:model.MaxOutputTokens,Tools:model.ToolCalling,Images:false,ReasoningEfforts:efforts})
 }
 if len(m.Models)!=len(p.ContextLimits){return m,agentengine.ErrScope}
 return m,nil
}
func OpenLocalExternalAuthority(access *ExternalProviderAccess,path,pin string)(*LocalExternalAuthority,error){
 if access==nil||access.Server==nil||access.Inspector==nil||os.Geteuid()!=0{return nil,agentengine.ErrDisabled}
 p,e:=readLocalExternalProfile(path,pin);if e!=nil{return nil,e}
 if p.scope(pin).Validate()!=nil||p.ProviderVersion!=access.ProviderVersion||p.RuntimeID==""||p.RuntimeGeneration==0||p.UID<10000||!p.Network.Valid()||p.APIPort<1024||p.GatewayPort<1024||p.APIPort==p.GatewayPort||!strings.HasPrefix(p.NativeVersion,"2.")||len(p.BinarySHA256)!=64||len(p.LauncherSHA256)!=64||len(p.Paths)==0||len(p.Toolchain)==0{return nil,agentengine.ErrScope}
 a:=&LocalExternalAuthority{access:access,path:path,digest:pin,profile:p}
 // Access.Authz must be set to this authority by trusted composition before
 // validation; do not mutate a live gateway or publish a partially wired API.
 return a,nil
}
func(a *LocalExternalAuthority) current(ctx context.Context)(LocalExternalProfile,egress.Grant,egress.ManagedProvider,error){
 var empty LocalExternalProfile;var g egress.Grant;var m egress.ManagedProvider
 if a==nil||a.access==nil||a.access.Authz!=a||ctx==nil||ctx.Err()!=nil{return empty,g,m,agentengine.ErrDisabled}
 p,e:=readLocalExternalProfile(a.path,a.digest);if e!=nil||!reflect.DeepEqual(p,a.profile){return empty,g,m,agentengine.ErrScope}
 // Resolve the live endpoint from the existing provider store. current()
 // independently checks project, endpoint, catalog and credential generation.
 store,e:=a.access.Server.agentChatProviders();if e!=nil{return empty,g,m,agentengine.ErrScope}
 provider,e:=store.Get("local",p.ProviderID);if e!=nil{return empty,g,m,agentengine.ErrScope}
 endpoint,e:=provider.APIURL("chat_completions");if e!=nil{return empty,g,m,agentengine.ErrScope}
 g=p.grant(a.digest,endpoint)
 provider,_,e=a.access.current(ctx,g);if e!=nil{return empty,g,m,e}
 m,e=localManagedCatalog(p,provider);if e!=nil{return empty,g,m,e}
 if _,e=m.ManagedJSON(g,p.GatewayPort,strings.Repeat("0",64));e!=nil{return empty,g,m,e}
 return p,g,m,nil
}
func(a *LocalExternalAuthority) Authorize(ctx context.Context,scope agentengine.Scope,action agentengine.Action,id string)error{
 if id==""||len(id)>256{return agentengine.ErrScope}
 // ActionMCP establishes only the local scope check; signed caller,
 // reservation, explicit capability grants and review remain enforced by
 // the separate MCP policy and bridge before any tool can run.
 switch action{case agentengine.ActionCreate,agentengine.ActionSubmit,agentengine.ActionObserve,agentengine.ActionInterrupt,agentengine.ActionPreference,agentengine.ActionSelection,agentengine.ActionPermission,agentengine.ActionForm,agentengine.ActionMCP:default:return agentengine.ErrUnsupported}
 p,_,_,e:=a.current(ctx);if e!=nil||scope!=p.scope(a.digest){return agentengine.ErrScope};return nil
}
// Scope is only for the existing authenticated local HTTP server. Shared
// or restricted mode is denied by access.current; immutable bindings are
// independently checked by taskdeckbridge.
func(a *LocalExternalAuthority) Scope(r *http.Request,id string,action agentengine.Action)(agentengine.Scope,error){
 if a==nil||r==nil{return agentengine.Scope{},agentengine.ErrScope}
 scope:=a.profile.scope(a.digest);if e:=a.Authorize(r.Context(),scope,action,id);e!=nil{return agentengine.Scope{},e};return scope,nil
}
func(a *LocalExternalAuthority) ResolveWorkspace(ctx context.Context,scope agentengine.Scope)(agentengine.WorkspaceLease,error){
 if e:=a.Authorize(ctx,scope,agentengine.ActionObserve,"workspace");e!=nil{return agentengine.WorkspaceLease{},e}
 return agentengine.WorkspaceLease{ID:scope.WorkspaceID,Root:scope.WorkspaceRoot,Writable:true},nil
}
func(a *LocalExternalAuthority) AdmitRuntime(ctx context.Context,scope agentengine.Scope,l agentengine.WorkspaceLease)(agentengine.RuntimeAdmission,error){
 if e:=a.Authorize(ctx,scope,agentengine.ActionObserve,"runtime");e!=nil||l.ID!=scope.WorkspaceID||l.Root!=scope.WorkspaceRoot||!l.Writable{return agentengine.RuntimeAdmission{},agentengine.ErrScope}
 if e:=netns.Verify(ctx,a.profile.Network);e!=nil{return agentengine.RuntimeAdmission{},e}
 return a.profile.admission(),nil
}
func(a *LocalExternalAuthority) Provision(ctx context.Context,scope agentengine.Scope,admission agentengine.RuntimeAdmission)error{
 // ManagedBoundary owns the one real config provisioning action. This
 // credential port only verifies the existing credential; never returns it.
 if e:=a.Authorize(ctx,scope,agentengine.ActionObserve,"credential");e!=nil||admission!=a.profile.admission(){return agentengine.ErrScope};return nil
}
func(a *LocalExternalAuthority) spec(ctx context.Context,i runtimehost.LaunchIntent,l runtimehost.Layout,binary string)(opencode.ManagedLaunchSpec,error){
 p,g,m,e:=a.current(ctx);if e!=nil{return opencode.ManagedLaunchSpec{},e}
 key,e:=runtimehost.RuntimeKey(g.Scope);if e!=nil||i.Key!=key||l.Key!=key||l.Workspace!=p.WorkspaceRoot||i.RuntimeID!=p.RuntimeID||i.Generation!=p.RuntimeGeneration||i.Version!=p.NativeVersion||i.BinarySHA256!=p.BinarySHA256||binary!=p.Binary{return opencode.ManagedLaunchSpec{},agentengine.ErrScope}
 if _,e=runtimehost.VerifyExecutable(p.Binary,p.BinarySHA256);e!=nil{return opencode.ManagedLaunchSpec{},e}
 if _,e=runtimehost.VerifyExecutable(p.Launcher,p.LauncherSHA256);e!=nil{return opencode.ManagedLaunchSpec{},e}
 return opencode.ManagedLaunchSpec{Grant:g,Catalog:m,Network:p.Network,UID:p.UID,GID:p.UID,APIPort:p.APIPort,GatewayPort:p.GatewayPort,Launcher:p.Launcher,LauncherSHA256:p.LauncherSHA256,ToolchainPath:p.ToolchainPath,Paths:p.Paths,Toolchain:p.Toolchain},nil
}
func(a *LocalExternalAuthority) Resolve(ctx context.Context,scope agentengine.Scope,admission agentengine.RuntimeAdmission,i runtimehost.LaunchIntent,l runtimehost.Layout,binary string)(opencode.ManagedLaunchSpec,error){
 if e:=a.Authorize(ctx,scope,agentengine.ActionCreate,"runtime");e!=nil||admission!=a.profile.admission(){return opencode.ManagedLaunchSpec{},agentengine.ErrScope}
 return a.spec(ctx,i,l,binary)
}
func(a *LocalExternalAuthority) Check(ctx context.Context,i runtimehost.LaunchIntent,l runtimehost.Layout,s opencode.ManagedLaunchSpec)error{
 expected,e:=a.spec(ctx,i,l,a.profile.Binary);if e!=nil||!reflect.DeepEqual(expected,s){return agentengine.ErrScope}
 return nil
}
