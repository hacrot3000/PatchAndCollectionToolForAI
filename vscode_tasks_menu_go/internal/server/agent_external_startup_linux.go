//go:build linux && (amd64 || arm64)

package server

import (
 "context"
 "errors"
 "os"
 "path/filepath"
 "strings"
 "sync"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/egress"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/runtimehost"
 "bletonfc/vscode_tasks_menu/internal/agentengine/taskdeckbridge"
)

// LocalExternalStartup wires the real local host composition. It is not
// populated by project config or browser requests. The deployment entrypoint
// must supply a validated pinned dialect and terminal/side-effect policy.
// No permissive defaults. No Native Agent loop changes.
type LocalExternalStartup struct{
 ProfilePath, ProfileSHA256, PrivateRoot, IdentityRoot, CgroupRoot string
 UIDFirst, UIDLast uint32
 Limits runtimehost.CgroupLimits
 InactivitySeconds int64
 // DrainOnly is a root-owned deployment switch applied on server startup.
 // Keep scope identity unchanged so existing reservations can reconcile.
 DrainOnly bool
 Dialect opencode.DialectAdmission
 Terminal opencode.TerminalPolicy
 Permissions opencode.PermissionPolicy
 Forms opencode.FormPolicy
 Children opencode.ChildPolicy
 Selection opencode.SelectionPolicy
 Attachments opencode.AttachmentPolicy
}
var _ ExternalAgentStartup=(*LocalExternalStartup)(nil)

type externalStartupProof struct{adapter *opencode.Adapter}
func(p *externalStartupProof)VerifyTerminal(ctx context.Context,ref agentengine.SessionRef,id string,r agentengine.SubmitReceipt)(string,error){
 if p.adapter==nil{return "",agentengine.ErrDisabled};return p.adapter.VerifyTerminal(ctx,ref,id,r)
}
func localStartupDir(parent,name string)(string,error){
 path:=filepath.Join(parent,name);if e:=os.Mkdir(path,0700);e!=nil&&!os.IsExist(e){return "",e}
 if e:=localRootOwnedPath(path,false);e!=nil{return "",e};st,e:=os.Lstat(path);if e!=nil||st.Mode().Perm()!=0700{return "",agentengine.ErrScope};return path,nil
}
func localStartupOverlap(a,b string)bool{
 contains:=func(root,path string)bool{rel,e:=filepath.Rel(root,path);return e==nil&&(rel=="."||rel!=".."&&!strings.HasPrefix(rel,".."+string(filepath.Separator)))}
 return contains(a,b)||contains(b,a)
}
func(c *LocalExternalStartup)Start(parent context.Context,s *Server)(*taskdeckbridge.API,func(context.Context)error,func(),error){
 if c==nil||s==nil||parent==nil||parent.Err()!=nil||os.Geteuid()!=0||s.Config.SharedServerEnabled||s.Config.RemoteAccessEnabled||s.Config.Restricted!=nil{return nil,nil,nil,agentengine.ErrDisabled}
 timeout,e:=externalInactivityDuration(c.InactivitySeconds);if e!=nil{return nil,nil,nil,e}
 p,e:=readLocalExternalProfile(c.ProfilePath,c.ProfileSHA256);if e!=nil{return nil,nil,nil,e}
 dialect:=c.Dialect
 if dialect==nil{dialect,e=openPinnedExternalDialect(p,c.ProfileSHA256);if e!=nil{return nil,nil,nil,e}}
 if localRootOwnedPath(c.PrivateRoot,false)!=nil||localRootOwnedPath(c.IdentityRoot,false)!=nil||localStartupOverlap(c.PrivateRoot,c.IdentityRoot)||localStartupOverlap(c.PrivateRoot,p.WorkspaceRoot)||localStartupOverlap(c.IdentityRoot,p.WorkspaceRoot)||localStartupOverlap(c.ProfilePath,p.WorkspaceRoot){return nil,nil,nil,agentengine.ErrScope}
 st,e:=os.Lstat(c.PrivateRoot);if e!=nil||st.Mode().Perm()!=0700{return nil,nil,nil,agentengine.ErrScope}
 dirs:=map[string]string{};for _,name:=range []string{"run-ledger","managed","configs","engine"}{d,e:=localStartupDir(c.PrivateRoot,name);if e!=nil{return nil,nil,nil,e};dirs[name]=d}
 access:=&ExternalProviderAccess{Server:s,Inspector:ExternalRedactionInspector{},ProviderVersion:p.ProviderVersion}
 authority,e:=OpenLocalExternalAuthority(access,c.ProfilePath,c.ProfileSHA256);if e!=nil{return nil,nil,nil,e};access.Authz=authority
 proof:=&externalStartupProof{}
 // Acquire all durable reservations BEFORE Native workers can start. The
 // proof adapter is installed before any monitor or API becomes visible.
 gate,e:=OpenExternalRunGate(parent,dirs["run-ledger"],authority,proof);if e!=nil{return nil,nil,nil,e}
 gate.inactivityTimeout=timeout
 gate.drainOnly=c.DrainOnly
 access.Runs=gate
 life,cancel:=context.WithCancel(parent)
 success:=false;defer func(){if !success{cancel();_ = gate.Close()}}()
 scope:=p.scope(c.ProfileSHA256)
 // Never silently discard or cross-scope restore old active reservations.
 for _,r:=range gate.records{if !r.Settled&&r.Ref.Scope!=scope{return nil,nil,nil,agentengine.ErrScope}}
 if e=authority.Authorize(life,scope,agentengine.ActionObserve,"startup");e!=nil{return nil,nil,nil,e}
 groups,e:=runtimehost.OpenCgroups(c.CgroupRoot,c.Limits);if e!=nil{return nil,nil,nil,e}
 identities,e:=runtimehost.OpenIdentityPool(c.IdentityRoot,c.UIDFirst,c.UIDLast);if e!=nil{return nil,nil,nil,e}
 if p.UID<c.UIDFirst||p.UID>c.UIDLast{return nil,nil,nil,agentengine.ErrScope}
 configs,e:=egress.OpenConfigStore(dirs["configs"]);if e!=nil{return nil,nil,nil,e}
 boundary,e:=opencode.OpenManagedBoundary(life,dirs["managed"],authority,configs,access,access);if e!=nil{return nil,nil,nil,e}
 permissions,forms,selection,children:=c.Permissions,c.Forms,c.Selection,c.Children
 attachmentPolicy:=c.Attachments
 var localAttachments *localExternalAttachments
 terminal:=c.Terminal
 var localTerminal *localExternalTerminal
 if terminal==nil{
  pinned,ok:=dialect.(*pinnedExternalDialect);if !ok||c.Permissions!=nil||c.Forms!=nil||c.Children!=nil||c.Selection!=nil||c.Attachments!=nil{return nil,nil,nil,agentengine.ErrDisabled}
  if e=pinned.terminalEvidence();e!=nil{return nil,nil,nil,e}
  controls,e:=newLocalExternalControls(authority,pinned);if e!=nil{return nil,nil,nil,e}
  if controls!=nil{
   if p.Controls.Permissions{permissions=controls}
   if p.Controls.Forms{forms=controls}
   if p.Controls.Selection{selection=controls}
  }
  childPolicy,e:=newLocalExternalChildren(authority,pinned);if e!=nil{return nil,nil,nil,e}
  if childPolicy!=nil{children=childPolicy}
  if p.TextAttachments{
   localAttachments,e=newLocalExternalAttachments(s,authority,pinned);if e!=nil{return nil,nil,nil,e};attachmentPolicy=localAttachments
  }
  localTerminal=&localExternalTerminal{dialect:pinned,gate:gate,children:childPolicy}
  terminal=localTerminal
 }
 host,e:=opencode.Compose(opencode.HostComposition{Enabled:true,DrainOnly:c.DrainOnly,PrivateRoot:dirs["engine"],Binary:p.Binary,Version:p.NativeVersion,SHA256:p.BinarySHA256,WorkspaceRoots:[]string{scope.WorkspaceRoot},Scope:authority.Scope,Runs:gate,Authz:authority,Workspaces:authority,RuntimePolicy:authority,Credentials:authority,Boundary:boundary,Cgroups:groups,Identities:identities,Dialect:dialect,Terminal:terminal,Permissions:permissions,Forms:forms,Children:children,Selection:selection,Attachments:attachmentPolicy});if e!=nil{return nil,nil,nil,e}
 if localTerminal!=nil{localTerminal.supervisor=host.Supervisor}
 if localAttachments!=nil{localAttachments.supervisor=host.Supervisor;host.API.Attachments=localAttachments;host.API.NativeHistory=&externalNativeHistory{server:s,auth:authority}}
 host.API.Storage=&localExternalStorage{authority:authority,runtimeRoot:host.Supervisor.Root,attachments:localAttachments}
 proof.adapter=host.Adapter
 // Restore a ready runtime only. A pending launch is never silently replaced.
 record,e:=host.Supervisor.Journal.Lookup(scope)
 if e==nil{
  if record.Process==nil{return nil,nil,nil,runtimehost.ErrLaunchUnknown}
  restore,stop:=context.WithTimeout(life,30*time.Second);_,e=host.Supervisor.RestoreReadyRuntime(restore,scope);stop();if e!=nil{return nil,nil,nil,e}
 }else if !errors.Is(e,os.ErrNotExist)||len(gate.holds)!=0{return nil,nil,nil,runtimehost.ErrLaunchUnknown}
 var once sync.Once
 closeHost:=func(){once.Do(func(){cancel();_ = gate.Close()})}
 monitor:=func(ctx context.Context)error{return gate.MonitorQueue(ctx,host.API.Registry,host.API.Bindings,2*time.Second)}
 success=true
 return host.API,monitor,closeHost,nil
}
