package server

import (
 "context"
 "net/http"
 "net/http/httptest"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/commandrequest"
 "bletonfc/vscode_tasks_menu/internal/identity"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestCommandRequestSharedLiveOwnerAdmission(t *testing.T){
 s:=sharedLoginTestServer(t)
 cookie:=sharedAPILogin(t,s,"alice")
 p,login,err:=identity.AuthenticateBrowserSession(context.Background(),s.Identity,s.Config.SharedProjectID,cookie.Value,time.Now())
 if err!=nil{t.Fatal(err)}
 owner:="user:"+string(p.UserID)
 principalCtx:=context.WithValue(context.Background(),sharedPrincipalContextKey{},p)
 ctx:=context.WithValue(principalCtx,agentBrowserSessionContextKey{},agentBrowserSessionBinding{sessionID:login.ID,projectID:p.ProjectID,userID:p.UserID})
 local:=commandrequest.Target{Type:"local"}
 ssh:=commandrequest.Target{Type:"ssh",ProfileID:"fixture"}
 if err=s.sharedCERAdmission(ctx,owner,local);err!=nil{t.Fatal(err)}
 if err=s.sharedCERAdmission(ctx,owner,ssh);err!=nil{t.Fatal(err)}
 if s.sharedCERAdmission(principalCtx,owner,local)==nil{t.Fatal("missing verified browser login accepted")}
 if s.sharedCERAdmission(ctx,"user:foreign",local)==nil{t.Fatal("foreign principal accepted")}
 req:=httptest.NewRequest(http.MethodGet,"https://taskdeck.test/api/agent/sessions/example/tools/call/command-request",nil)
 w:=httptest.NewRecorder()
 if got,ok:=s.commandReviewOwner(w,req.WithContext(ctx));!ok||got!=owner{t.Fatal("verified owner denied",w.Code)}
 w=httptest.NewRecorder()
 if _,ok:=s.commandReviewOwner(w,req.WithContext(principalCtx));ok{t.Fatal("unbound review accepted")}
 if err=s.Identity.SetMemberPermission(ctx,identity.MemberPermission{ProjectID:p.ProjectID,UserID:p.UserID,PermissionID:identity.PermissionSSHUse,Effect:identity.PermissionDeny});err!=nil{t.Fatal(err)}
 if s.sharedCERAdmission(ctx,owner,ssh)==nil{t.Fatal("revoked SSH authority accepted")}
 if err=s.sharedCERAdmission(ctx,owner,local);err!=nil{t.Fatal("SSH revocation affected local",err)}
 if err=s.Identity.SetMemberPermission(ctx,identity.MemberPermission{ProjectID:p.ProjectID,UserID:p.UserID,PermissionID:identity.PermissionTerminalControlOwn,Effect:identity.PermissionDeny});err!=nil{t.Fatal(err)}
 if s.sharedCERAdmission(ctx,owner,local)==nil{t.Fatal("revoked terminal authority accepted")}
}

func TestCommandRequestSharedNoDaemonFallback(t *testing.T){
 t.Setenv("TASKDECK_COMMAND_REQUEST","1")
 t.Setenv("TASKDECK_SHARED_COMMAND_REQUEST","1")
 t.Setenv("TASKDECK_SHARED_CER_SOCKET","")
 s:=sharedLoginTestServer(t)
 p,err:=s.Identity.UserByUsername(context.Background(),"alice");if err!=nil{t.Fatal(err)}
 project,err:=patchtool.EnsureProjectIdentity(s.Workspace);if err!=nil{t.Fatal(err)}
 x:=agentchat.Session{Owner:"user:"+string(p.ID),ProjectID:project.ID,Workspace:s.Workspace}
 if _,err=s.sharedCERClient();err==nil{t.Fatal("missing supervisor admitted")}
 c:=agentchat.RequestConfig{}
 s.commandRequestConfigure(x,&c,true)
 if c.EnableCommandRequestTool||len(c.CommandRequestTargets)!=0{t.Fatal("shared tool advertised without provision")}
 if len(s.commandRequestCatalog())!=0{t.Fatal("daemon catalog leaked")}
 base:=commandrequest.Scope{Owner:x.Owner,ProjectID:x.ProjectID,Workspace:x.Workspace,Generation:"fixture",SessionID:"session",CallID:"call"}
 for _,b:=range []commandrequest.Block{{Target:commandrequest.Target{Type:"local"}},{Target:commandrequest.Target{Type:"ssh",ProfileID:"global"}}}{
  target:=s.commandRequestResolve(base,b)
  if target.Available||target.Profile.ID!=""{t.Fatal("unbound shared target fell back")}
 }
 for _,prefix:=range []string{"/api/agent/sessions/example/tools/call/","/api/agent/runs/example/tools/call/"}{
  for _,suffix:=range []string{"command-request","command-request-cancel"}{
   req:=httptest.NewRequest(http.MethodPost,"https://taskdeck.test"+prefix+suffix,nil)
   perms:=sharedRoutePermissions(req)
   if len(perms)!=2||perms[0]!=identity.PermissionSettingsRead||perms[1]!=identity.PermissionFilesRead{t.Fatal("review route not mapped",perms)}
  }
 }
}
