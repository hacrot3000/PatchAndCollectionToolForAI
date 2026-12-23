package server

import(
 "context"
 "net/http"
 "path/filepath"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/sharing"
 "bletonfc/vscode_tasks_menu/internal/agentengine/taskdeckbridge"
 "bletonfc/vscode_tasks_menu/internal/identity"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

// ExternalShareAuthority reuses the actual shared browser-session binding,
// live permission admission and identity membership. It is an optional host
// composition port, not permission to enable shared external execution.
type ExternalShareAuthority struct{server *Server}
var _ sharing.Authority=(*ExternalShareAuthority)(nil)
var _ taskdeckbridge.ShareAccess=(*ExternalShareAuthority)(nil)

func OpenExternalShareStore(s *Server,root string)(*sharing.Store,*ExternalShareAuthority,error){
 if s==nil||s.Identity==nil||!s.Config.SharedServerEnabled||s.Config.Restricted!=nil{return nil,nil,agentengine.ErrDisabled}
 workspace,e:=filepath.EvalSymlinks(s.agentOwnerWorkspace());if e!=nil{return nil,nil,e}
 overlaps:=func(a,b string)bool{r,e:=filepath.Rel(a,b);return e==nil&&(r=="."||r!=".."&&!strings.HasPrefix(r,".."+string(filepath.Separator)))}
 if !filepath.IsAbs(workspace)||overlaps(workspace,root)||overlaps(root,workspace){return nil,nil,agentengine.ErrScope}
 authority:=&ExternalShareAuthority{server:s};store,e:=sharing.Open(root,authority);if e!=nil{return nil,nil,e};return store,authority,nil
}
func(a *ExternalShareAuthority) namespace(ctx context.Context)(string,string,error){
 if a==nil||a.server==nil||ctx==nil||ctx.Err()!=nil{return "","",agentengine.ErrScope}
 s:=a.server;if s.Identity==nil||!s.Config.SharedServerEnabled||s.Config.Restricted!=nil{return "","",agentengine.ErrDisabled}
 project,e:=s.agentSharedIdentityProjectID();if e!=nil{return "","",e}
 native,e:=patchtool.ReadProjectIdentity(s.agentOwnerWorkspace());if e!=nil||native.ID==""{return "","",agentengine.ErrScope}
 return project,native.ID,nil
}
func(a *ExternalShareAuthority) Member(ctx context.Context,p sharing.Principal)error{
 project,native,e:=a.namespace(ctx);if e!=nil||project!=p.ProjectID||native!=p.NativeUUID||!strings.HasPrefix(p.OwnerID,"user:"){return agentengine.ErrScope}
 userID:=identity.ID(strings.TrimPrefix(p.OwnerID,"user:"));if userID==""{return agentengine.ErrScope}
 s:=a.server;user,e:=s.Identity.UserByID(ctx,userID);if e!=nil||!user.Enabled||user.ID!=userID{return agentengine.ErrScope}
 member,e:=s.Identity.ProjectMember(ctx,identity.ID(project),userID);if e!=nil||!member.Enabled||member.ProjectID!=identity.ID(project)||member.UserID!=userID{return agentengine.ErrScope};return nil
}
func(a *ExternalShareAuthority) Authorize(ctx context.Context,p sharing.Principal,write bool)error{
 if e:=a.Member(ctx,p);e!=nil{return e}
 principal,ok:=PrincipalFromContext(ctx);if !ok||principal.Restricted||principal.RoleID==identity.RestrictedDeveloperRoleID||string(principal.ProjectID)!=p.ProjectID||"user:"+string(principal.UserID)!=p.OwnerID{return agentengine.ErrScope}
 if _,ok=ctx.Value(agentBrowserSessionContextKey{}).(agentBrowserSessionBinding);!ok{return agentengine.ErrScope}
 if e:=a.server.agentLivePermissionAdmission(ctx,p.OwnerID,identity.PermissionSettingsRead);e!=nil{return e}
 if write{return a.server.agentLivePermissionAdmission(ctx,p.OwnerID,identity.PermissionSettingsWrite)}
 return nil
}
func(a *ExternalShareAuthority) Principal(r *http.Request)(sharing.Principal,error){
 var zero sharing.Principal
 if r==nil{return zero,agentengine.ErrScope}
 principal,ok:=PrincipalFromContext(r.Context());if !ok{return zero,agentengine.ErrScope}
 project,native,e:=a.namespace(r.Context());if e!=nil||string(principal.ProjectID)!=project{return zero,agentengine.ErrScope}
 p:=sharing.Principal{ProjectID:project,NativeUUID:native,OwnerID:"user:"+string(principal.UserID)}
 if e=a.Authorize(r.Context(),p,false);e!=nil{return zero,e};return p,nil
}
func(a *ExternalShareAuthority) ResolveRecipient(r *http.Request,name string)(string,error){
 p,e:=a.Principal(r);if e!=nil{return "",e}
 if e=a.Authorize(r.Context(),p,true);e!=nil{return "",e}
 user,e:=a.server.Identity.UserByUsername(r.Context(),strings.TrimSpace(name));if e!=nil||!user.Enabled{return "",agentengine.ErrScope}
 owner:="user:"+string(user.ID);if owner==p.OwnerID{return "",agentengine.ErrScope}
 if e=a.Member(r.Context(),sharing.Principal{ProjectID:p.ProjectID,NativeUUID:p.NativeUUID,OwnerID:owner});e!=nil{return "",e};return owner,nil
}
