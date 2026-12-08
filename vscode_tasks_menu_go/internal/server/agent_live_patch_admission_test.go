package server

import (
 "context"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/identity"
)

func TestAgentLivePatchAdmissionRequiresExactLoginAndCurrentPermission(t *testing.T){
 s:=sharedLoginTestServer(t)
 ctx,cancel:=context.WithTimeout(context.Background(),20*time.Second);defer cancel()
 user,err:=s.Identity.UserByUsername(ctx,"alice");if err!=nil{t.Fatal(err)}
 project,err:=s.Identity.ProjectByKey(ctx,s.Config.SharedProjectID);if err!=nil{t.Fatal(err)}
 owner:="user:"+string(user.ID)
 _,a,err:=identity.CreateBrowserSession(ctx,s.Identity,project.ID,user.ID,time.Now());if err!=nil{t.Fatal(err)}
 _,b,err:=identity.CreateBrowserSession(ctx,s.Identity,project.ID,user.ID,time.Now());if err!=nil{t.Fatal(err)}
 bind:=func(session identity.AuthSession)context.Context{
  return context.WithValue(ctx,agentBrowserSessionContextKey{},agentBrowserSessionBinding{session.ID,session.ProjectID,session.UserID})
 }
 ca,cb:=bind(a),bind(b)
 if s.agentLivePatchAdmission(ctx,owner)==nil{t.Fatal("unbound shared approval admitted")}
 if err=s.agentLivePatchAdmission(ca,owner);err!=nil{t.Fatal(err)}
 if err=s.Identity.RevokeAuthSession(ctx,a.ID,time.Now());err!=nil{t.Fatal(err)}
 if s.agentLivePatchAdmission(ca,owner)==nil{t.Fatal("revoked approval admitted")}
 if err=s.agentLivePatchAdmission(cb,owner);err!=nil{t.Fatalf("other login blocked: %v",err)}
 if err=s.Identity.SetMemberPermission(ctx,identity.MemberPermission{ProjectID:project.ID,UserID:user.ID,PermissionID:identity.PermissionPatchRun,Effect:identity.PermissionDeny});err!=nil{t.Fatal(err)}
 if s.agentLivePatchAdmission(cb,owner)==nil{t.Fatal("revoked patch.run still admitted")}
 local:=authTestServer()
 if err=local.agentLivePatchAdmission(ctx,"local");err!=nil{t.Fatal(err)}
}
