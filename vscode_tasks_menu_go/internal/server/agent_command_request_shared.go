package server

import (
 "context"
 "errors"
 "net/http"
 "os"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/commandrequest"
 "bletonfc/vscode_tasks_menu/internal/identity"
)

// Shared CER is separately opt-in. The daemon never starts a privileged
// supervisor, discovers arbitrary sockets, or falls back to local execution.
func(s *Server) sharedCERClient()(*commandrequest.SharedExecutorClient,error){
 if !s.Config.SharedServerEnabled||os.Getenv("TASKDECK_COMMAND_REQUEST")!="1"||os.Getenv("TASKDECK_SHARED_COMMAND_REQUEST")!="1"{return nil,errors.New("shared CER disabled")}
 return commandrequest.NewSharedExecutorClient(os.Getenv("TASKDECK_SHARED_CER_SOCKET"))
}
func(s *Server) sharedCERPermissions(target commandrequest.Target)[]string{
 p:=[]string{identity.PermissionSettingsRead,identity.PermissionFilesRead,identity.PermissionTerminalCreate,identity.PermissionTerminalControlOwn}
 if target.Type=="ssh"{p=append(p,identity.PermissionSSHUse)}
 return p
}
func(s *Server) sharedCERAdmission(ctx context.Context,owner string,target commandrequest.Target)error{
 if !s.Config.SharedServerEnabled{
  if owner!="local"{return errors.New("local owner required")}
  return ctx.Err()
 }
 // An approval is bound to a live browser login, not just an account ID.
 if _,ok:=ctx.Value(agentBrowserSessionContextKey{}).(agentBrowserSessionBinding);!ok{return errors.New("verified browser login required")}
 return s.agentLivePermissionAdmission(ctx,owner,s.sharedCERPermissions(target)...)
}
func(s *Server) commandReviewOwner(w http.ResponseWriter,r *http.Request)(string,bool){
 owner:=aiPlanOwner(r)
 if !s.Config.SharedServerEnabled{
  if owner=="local"{return owner,true}
  http.Error(w,"local owner required",403);return "",false
 }
 if !s.agentSharedChatPrincipalAllowed(w,r){return "",false}
 if _,ok:=r.Context().Value(agentBrowserSessionContextKey{}).(agentBrowserSessionBinding);!ok{
  http.Error(w,"verified browser login required",403);return "",false
 }
 if s.agentLiveProviderAdmission(r.Context(),owner)!=nil{http.Error(w,"project access revoked",403);return "",false}
 return owner,true
}
func(s *Server) sharedCERBinding(owner,project,workspace string)(commandrequest.SharedBinding,error){
 if !s.Config.SharedServerEnabled||!strings.HasPrefix(owner,"user:"){return commandrequest.SharedBinding{},errors.New("shared owner required")}
 id,err:=s.agentSharedIdentityProjectID();if err!=nil{return commandrequest.SharedBinding{},err}
 b:=commandrequest.SharedBinding{Owner:owner,SharedProjectID:id,ProjectID:project,Workspace:workspace}
 return b,b.Validate()
}
func(s *Server) sharedCERResolution(ctx context.Context,b commandrequest.SharedBinding)(commandrequest.SharedResolution,error){
 client,err:=s.sharedCERClient();if err!=nil{return commandrequest.SharedResolution{},err}
 if err=s.agentLivePermissionAdmission(ctx,b.Owner,s.sharedCERPermissions(commandrequest.Target{Type:"local"})...);err!=nil{return commandrequest.SharedResolution{},err}
 r,err:=client.Resolve(ctx,b);if err!=nil{return r,err}
 if s.agentLivePermissionAdmission(ctx,b.Owner,identity.PermissionSSHUse)!=nil{r.SSH=nil}
 return r,nil
}
// Scope drift or unavailable supervisor never reauthorizes a command. The
// original owner may still reject/preview historical evidence when disabled.
func(s *Server) sharedCERBase(base commandrequest.Scope)(commandrequest.Scope,error){
 b,err:=s.sharedCERBinding(base.Owner,base.ProjectID,base.Workspace)
 if err!=nil{return commandrequest.Scope{},err}
 base.SharedProjectID=b.SharedProjectID
 base.Generation="shared-unavailable"
 r,err:=s.sharedCERResolution(s.agentServerContext(),b)
 if err==nil{base.Generation=r.Generation}
 return base,nil
}
func(s *Server) sharedCEREnabled(x agentchat.Session,workspace string)bool{
 if !s.Config.SharedServerEnabled||x.Archived||!strings.HasPrefix(x.Owner,"user:"){return false}
 b,err:=s.sharedCERBinding(x.Owner,x.ProjectID,workspace);if err!=nil{return false}
 _,err=s.sharedCERResolution(s.agentServerContext(),b)
 return err==nil
}
func(s *Server) sharedCERCatalog(x agentchat.Session,workspace string)[]commandrequest.TargetDescription{
 b,err:=s.sharedCERBinding(x.Owner,x.ProjectID,workspace);if err!=nil{return nil}
 r,err:=s.sharedCERResolution(s.agentServerContext(),b);if err!=nil{return nil}
 out:=make([]commandrequest.TargetDescription,0,len(r.SSH))
 for _,t:=range r.SSH{out=append(out,commandrequest.TargetDescription{ProfileID:t.Target.ProfileID,Name:t.Name})}
 return out
}
func(s *Server) sharedCERTarget(base commandrequest.Scope,b commandrequest.Block)commandRequestTarget{
 t:=commandRequestTarget{Scope:base,Label:"Unavailable isolated target: "+b.Target.Type}
 t.Scope.TargetRevision="unavailable:"+b.Target.ProfileID
 t.Scope.TargetLabel=t.Label
 if base.Generation=="shared-unavailable"{return t}
 binding:=commandrequest.SharedBinding{Owner:base.Owner,SharedProjectID:base.SharedProjectID,ProjectID:base.ProjectID,Workspace:base.Workspace}
 r,err:=s.sharedCERResolution(s.agentServerContext(),binding)
 if err!=nil||r.Generation!=base.Generation{return t}
 target,ok:=r.Target(b.Target);if !ok{return t}
 t.Scope.TargetRevision=target.Revision;t.Scope.TargetLabel=target.Label;t.Label=target.Label;t.Available=true
 return t
}
func(s *Server) runSharedCER(ctx context.Context,e commandrequest.Entry,live commandrequest.Scope)(commandrequest.ExecutionReceipt,error){
 if live.SharedProjectID==""||!s.Config.SharedServerEnabled{return commandrequest.ExecutionReceipt{},errors.New("isolated supervisor required")}
 if err:=s.sharedCERAdmission(ctx,live.Owner,e.Block.Target);err!=nil{return commandrequest.ExecutionReceipt{},err}
 client,err:=s.sharedCERClient();if err!=nil{return commandrequest.ExecutionReceipt{},err}
 guarded,finish,err:=s.beginAgentLiveIO(ctx,live.Owner,s.sharedCERPermissions(e.Block.Target)...)
 if err!=nil{return commandrequest.ExecutionReceipt{},err}
 defer finish()
 r,err:=client.Execute(guarded,e,live)
 // Revocation cancels transport and subsequent dispatch. Preserve the
 // verified receipt or Unknown privately; never synthesize a failure or
 // automatically send it to the provider.
 if liveErr:=finish();liveErr!=nil&&r.Status!=""&&r.Status!=commandrequest.Unknown{r.Diagnostic="cancel_requested"}
 return r,err
}
