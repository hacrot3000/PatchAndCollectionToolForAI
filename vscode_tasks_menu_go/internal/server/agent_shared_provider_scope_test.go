package server

import (
 "bytes"
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/identity"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

func seedAgentSharedProject(t *testing.T,s *Server,key string)identity.ID{
 t.Helper()
 ctx:=context.Background()
 db,err:=identity.OpenSQLiteStore(ctx,filepath.Join(t.TempDir(),"identity.db"))
 if err!=nil{t.Fatal(err)}
 t.Cleanup(func(){db.Close()})
 now:=time.Now().UTC()
 p,err:=db.EnsureProject(ctx,identity.Project{ID:identity.ID(key+"-id"),Key:key,DisplayName:key,Enabled:true,CreatedAt:now,UpdatedAt:now})
 if err!=nil{t.Fatal(err)}
 s.Identity=db;s.Config.SharedProjectID=key
 if err=os.MkdirAll(s.Workspace,0700);err!=nil{t.Fatal(err)}
 if _,err=patchtool.EnsureProjectIdentity(s.Workspace);err!=nil{t.Fatal(err)}
 return p.ID
}
func TestAgentSharedProviderTenantIsolation(t *testing.T){
 a:=newAIServerForTest(t);a.Config.SharedServerEnabled=true
 projectA:=seedAgentSharedProject(t,a,"agent-project-a")
 b:=&Server{Workspace:a.Workspace,Config:a.Config,Identity:a.Identity,ConnectionSecrets:a.ConnectionSecrets}
 now:=time.Now().UTC()
 projectB,err:=a.Identity.EnsureProject(context.Background(),identity.Project{ID:"agent-project-b-id",Key:"agent-project-b",DisplayName:"B",Enabled:true,CreatedAt:now,UpdatedAt:now})
 if err!=nil{t.Fatal(err)}
 b.Config.SharedProjectID=projectB.Key
 p:=agentProviderFixture()
 call:=func(s *Server,project identity.ID,user,method string,body any)*httptest.ResponseRecorder{
  data,_:=json.Marshal(body)
  req:=httptest.NewRequest(method,"/api/agent/providers",bytes.NewReader(data))
  req.Header.Set("Content-Type","application/json")
  if user!=""{
   principal:=identity.Principal{UserID:identity.ID(user),ProjectID:project,Permissions:map[string]bool{identity.PermissionSettingsRead:true,identity.PermissionSettingsWrite:true}}
   req=req.WithContext(context.WithValue(req.Context(),sharedPrincipalContextKey{},principal))
  }
  w:=httptest.NewRecorder();s.agentChatProvidersAPI(w,req);return w
 }
 for _,tc:=range []struct{s *Server;project identity.ID;user,key string}{{a,projectA,"alice","fixture-alice-a"},{a,projectA,"bob","fixture-bob-a"},{b,projectB.ID,"alice","fixture-alice-b"}}{
  w:=call(tc.s,tc.project,tc.user,http.MethodPut,map[string]any{"provider":p,"api_key":tc.key})
  if w.Code!=200||strings.Contains(w.Body.String(),tc.key){t.Fatal("provider configuration failed",w.Code)}
 }
 for _,tc:=range []struct{s *Server;user,key string}{{a,"user:alice","fixture-alice-a"},{a,"user:bob","fixture-bob-a"},{b,"user:alice","fixture-alice-b"}}{
  got,err:=tc.s.agentProviderGetKey(tc.user,p.ID);if err!=nil||string(got)!=tc.key{t.Fatal("cross-tenant credential resolution",err)}
 }
 if got:=call(b,projectB.ID,"bob",http.MethodGet,nil);got.Code!=200||strings.Contains(got.Body.String(),p.ID){t.Fatal("provider leaked across project")}
 if _,err=b.agentProviderGetKey("user:bob",p.ID);err==nil{t.Fatal("key fallback across project")}
 if got:=call(a,projectB.ID,"alice",http.MethodGet,nil);got.Code!=403{t.Fatal("wrong project principal accepted",got.Code)}
 if got:=call(a,projectA,"",http.MethodGet,nil);got.Code!=401{t.Fatal("missing principal accepted",got.Code)}
 // Old workspace-only key cannot be attributed to a verified shared project.
 if err=a.ConnectionSecrets.Put(agentProviderSecretID(a.Workspace,"user:bob","old-provider"),[]byte("old-unbound"));err!=nil{t.Fatal(err)}
 if _,err=a.agentProviderGetKey("user:bob","old-provider");err==nil{t.Fatal("legacy shared key fallback")}
 if got:=call(a,projectA,"alice",http.MethodDelete,map[string]any{"provider_id":p.ID,"delete_key":true});got.Code!=200{t.Fatal("delete failed",got.Code)}
 if got,err:=b.agentProviderGetKey("user:alice",p.ID);err!=nil||string(got)!="fixture-alice-b"{t.Fatal("cross-project delete")}
 if got,err:=a.agentProviderGetKey("user:bob",p.ID);err!=nil||string(got)!="fixture-bob-a"{t.Fatal("cross-user delete")}
}
