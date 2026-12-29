//go:build linux && (amd64 || arm64)

package opencode

import (
 "net/http"
 "os"
 "path/filepath"
 "strings"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/runtimehost"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
 "bletonfc/vscode_tasks_menu/internal/agentengine/taskdeckbridge"
)

// HostComposition is populated exclusively by trusted host startup. It is
// not deserialized from project configuration or exposed to browser input.
// The boundary and policy implementations must independently attest actual
// OS isolation, egress and live grants. This constructor cannot create them.
type HostComposition struct {
 Enabled bool
 DrainOnly bool
 PrivateRoot, Binary, Version, SHA256 string
 WorkspaceRoots []string
 StartupTimeout time.Duration
 Scope taskdeckbridge.ResolveScope
 Runs agentengine.RunDispatcher
 Authz agentengine.Authz
 Workspaces agentengine.WorkspaceResolver
 RuntimePolicy agentengine.RuntimePolicy
 Credentials agentengine.CredentialBroker
 Boundary runtimehost.LaunchBoundary
 Cgroups *runtimehost.CgroupManager
 Identities *runtimehost.IdentityPool
 Dialect DialectAdmission
 Permissions PermissionPolicy
 Forms FormPolicy
 Children ChildPolicy
 Selection SelectionPolicy
 Attachments AttachmentPolicy
 Terminal TerminalPolicy
}

type ComposedHost struct {
 API *taskdeckbridge.API
 Supervisor *runtimehost.Supervisor
 Adapter *Adapter
}

func canonicalPrivateRoot(root string,workspaces []string)bool{
 if !filepath.IsAbs(root)||filepath.Clean(root)!=root||len(workspaces)==0{return false}
 actual,e:=filepath.EvalSymlinks(root);if e!=nil||actual!=root{return false};st,e:=os.Lstat(root);if e!=nil||!st.IsDir()||st.Mode().Perm()&0077!=0{return false}
 for _,work:=range workspaces{
  if !filepath.IsAbs(work)||filepath.Clean(work)!=work{return false};actual,e:=filepath.EvalSymlinks(work);if e!=nil||actual!=work{return false}
  if root==work||strictSubpath(root,work)||strictSubpath(work,root){return false}
 };return true
}
func privateSubdir(root,name string)(string,error){
 path:=filepath.Join(root,name);if e:=os.Mkdir(path,0700);e!=nil&&!os.IsExist(e){return "",e};st,e:=os.Lstat(path);if e!=nil||!st.IsDir()||st.Mode().Perm()&0077!=0{return "",agentengine.ErrScope};return path,nil
}

// Compose wires the existing concrete journal, driver, supervisor, adapter and
// HTTP dispatcher. Disabled mode deliberately does not inspect files, resolve
// credentials or initialize processes. Enabled construction still does not
// launch anything; every conversation requires live runtime admission.
// A host must not enable this until its OS boundary and authorization ports
// are implemented and validated. No unrestricted default ports are supplied.
func Compose(c HostComposition)(*ComposedHost,error){
 if !c.Enabled{return &ComposedHost{},nil}
 if c.Terminal==nil||c.Runs==nil||c.Scope==nil||c.Authz==nil||c.Workspaces==nil||c.RuntimePolicy==nil||c.Credentials==nil||c.Boundary==nil||c.Dialect==nil||!canonicalPrivateRoot(c.PrivateRoot,c.WorkspaceRoots)||len(c.SHA256)!=64||!strings.HasPrefix(c.Version,"2."){return nil,agentengine.ErrDisabled}
 digest,e:=runtimehost.VerifyExecutable(c.Binary,c.SHA256);if e!=nil||digest!=c.SHA256{return nil,agentengine.ErrDisabled}
 roots:=map[string]string{};for _,name:=range []string{"bindings","operations","launch","driver","runtime","preferences"}{dir,e:=privateSubdir(c.PrivateRoot,name);if e!=nil{return nil,e};roots[name]=dir}
 bindings,e:=agentengine.NewBindingStore(roots["bindings"]);if e!=nil{return nil,e}
 prefs,e:=agentengine.OpenPreferences(roots["preferences"]);if e!=nil{return nil,e}
 operations,e:=operation.Open(roots["operations"]);if e!=nil{return nil,e}
 launches,e:=runtimehost.NewLaunchJournal(roots["launch"]);if e!=nil{return nil,e}
 driverState,e:=runtimehost.NewLaunchJournal(roots["driver"]);if e!=nil{return nil,e}
 driver:=&runtimehost.LinuxDriver{Binary:c.Binary,Private:driverState,Boundary:c.Boundary,Cgroups:c.Cgroups,Identities:c.Identities}
 supervisor:=&runtimehost.Supervisor{Journal:launches,Root:roots["runtime"],Binary:c.Binary,Version:c.Version,Digest:digest,Policy:c.RuntimePolicy,Workspaces:c.Workspaces,Credentials:c.Credentials,Driver:driver,StartupTimeout:c.StartupTimeout}
 adapter:=&Adapter{DrainOnly:c.DrainOnly,Runtimes:supervisor,Dialect:c.Dialect,Authz:c.Authz,Bindings:bindings,Operations:operations,Permissions:c.Permissions,Forms:c.Forms,ChildrenPolicy:c.Children,Selection:c.Selection,Attachments:c.Attachments,Terminal:c.Terminal}
 registry:=agentengine.NewRegistry();if e=registry.Register(adapter);e!=nil{return nil,e};if e=registry.Enable(adapter.ID(),true);e!=nil{return nil,e}
 // Restrict HTTP scope to the provisioned workspace roots as a second check.
 // The scope resolver remains responsible for authoritative user/project/ACL.
 rootsAllowed:=append([]string(nil),c.WorkspaceRoots...)
 resolver:=func(r *http.Request,id string,action agentengine.Action)(agentengine.Scope,error){
  scope,e:=c.Scope(r,id,action);if e!=nil||scope.Validate()!=nil{return agentengine.Scope{},agentengine.ErrScope}
  for _,root:=range rootsAllowed{if scope.WorkspaceRoot==root{return scope,nil}}
  return agentengine.Scope{},agentengine.ErrScope
 }
 return &ComposedHost{API:&taskdeckbridge.API{Enabled:true,DrainOnly:c.DrainOnly,Registry:registry,Bindings:bindings,Preferences:prefs,Runs:c.Runs,Scope:resolver},Supervisor:supervisor,Adapter:adapter},nil
}
