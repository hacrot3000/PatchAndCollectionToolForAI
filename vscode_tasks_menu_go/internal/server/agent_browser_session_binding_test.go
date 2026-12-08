package server

import (
 "context"
 "errors"
 "net/http"
 "net/http/httptest"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/identity"
)

func TestAgentBrowserSessionRevocationIsolation(t *testing.T){
 s:=sharedLoginTestServer(t)
 ctx,cancel:=context.WithTimeout(context.Background(),20*time.Second);defer cancel()
 user,err:=s.Identity.UserByUsername(ctx,"alice");if err!=nil{t.Fatal(err)}
 project,err:=s.Identity.ProjectByKey(ctx,s.Config.SharedProjectID);if err!=nil{t.Fatal(err)}
 owner:="user:"+string(user.ID)
 tokenA,a,err:=identity.CreateBrowserSession(ctx,s.Identity,project.ID,user.ID,time.Now());if err!=nil{t.Fatal(err)}
 tokenB,b,err:=identity.CreateBrowserSession(ctx,s.Identity,project.ID,user.ID,time.Now());if err!=nil{t.Fatal(err)}
 capture:=func(token string)context.Context{
  t.Helper()
  var detached context.Context
  h:=s.sharedAuth(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
   detached=s.agentServerContextForRequest(r.Context())
   w.WriteHeader(http.StatusNoContent)
  }))
  req:=httptest.NewRequest(http.MethodGet,"https://taskdeck.test/api/agent/sessions",nil)
  // Use the same cookie name as a real login, without rotating either test session.
  c:=sharedAPILogin(t,s,"alice")
  c.Value=token
  req.AddCookie(c)
  w:=httptest.NewRecorder();h.ServeHTTP(w,req)
  if w.Code!=204||detached==nil{t.Fatalf("authentication failed: %d",w.Code)}
  binding,ok:=detached.Value(agentBrowserSessionContextKey{}).(agentBrowserSessionBinding)
  if !ok||binding.userID!=user.ID||binding.projectID!=project.ID{t.Fatal("detached context lost verified identity")}
  return detached
 }
 ca:=capture(tokenA);cb:=capture(tokenB)
 if ca.Value(agentBrowserSessionContextKey{}).(agentBrowserSessionBinding).sessionID!=a.ID||cb.Value(agentBrowserSessionContextKey{}).(agentBrowserSessionBinding).sessionID!=b.ID{t.Fatal("wrong session binding")}
 ioCtx,finish,err:=s.beginAgentLiveIOWithInterval(ca,owner,10*time.Millisecond,agentMessageIOPermissions()...)
 if err!=nil{t.Fatal(err)};defer finish()
 if err=identity.RevokeBrowserSession(ctx,s.Identity,s.Config.SharedProjectID,tokenA,time.Now());err!=nil{t.Fatal(err)}
 select{case <-ioCtx.Done():case <-ctx.Done():t.Fatal("revoked session I/O not cancelled")}
 var pe *agentchat.ProviderError
 if err=finish();!errors.As(err,&pe)||pe.Code!="SHARED_AGENT_ACCESS_REVOKED"{t.Fatalf("unexpected revocation: %v",err)}
 if err=s.agentLiveProviderAdmission(cb,owner);err!=nil{t.Fatalf("unrelated login revoked: %v",err)}
 called:=false
 _,err=s.guardedAgentProviderCall(ca,owner,agentMessageIOPermissions(),func(context.Context)(agentchat.ResponsesResult,error){called=true;return agentchat.ResponsesResult{},nil})
 if called||!errors.As(err,&pe){t.Fatal("revoked session sent provider request")}
 result,err:=s.guardedAgentProviderCall(cb,owner,agentMessageIOPermissions(),func(context.Context)(agentchat.ResponsesResult,error){
  if e:=s.Identity.RevokeAuthSession(ctx,b.ID,time.Now());e!=nil{return agentchat.ResponsesResult{},e}
  return agentchat.ResponsesResult{Text:"private response"},nil
 })
 if !errors.As(err,&pe)||!pe.Ambiguous||result.Text!=""{t.Fatal("late response from revoked login accepted")}
}
