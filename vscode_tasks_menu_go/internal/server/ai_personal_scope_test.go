package server

import (
 "bytes"
 "context"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/identity"
)

func TestAgentSmartTerminalPersonalCredentialIsolation(t *testing.T){
 a:=newAIServerForTest(t);a.Config.SharedServerEnabled=true
 project:=seedAgentSharedProject(t,a,"smart-terminal-a")
 b:=&Server{Workspace:a.Workspace,Config:a.Config,Identity:a.Identity,ConnectionSecrets:a.ConnectionSecrets}
 now:=time.Now()
 other,e:=a.Identity.EnsureProject(context.Background(),identity.Project{ID:"smart-terminal-b",Key:"smart-terminal-b",DisplayName:"B",Enabled:true,CreatedAt:now,UpdatedAt:now})
 if e!=nil{t.Fatal(e)};b.Config.SharedProjectID=other.Key
 call:=func(s *Server,project identity.ID,user,method string,body any)*httptest.ResponseRecorder{
  raw,_:=json.Marshal(body)
  r:=httptest.NewRequest(method,"/api/ai/settings",bytes.NewReader(raw))
  r=r.WithContext(context.WithValue(r.Context(),sharedPrincipalContextKey{},identity.Principal{UserID:identity.ID(user),ProjectID:project,Permissions:map[string]bool{identity.PermissionSettingsRead:true,identity.PermissionSettingsWrite:true}}))
  w:=httptest.NewRecorder();s.aiSettingsAPI(w,r);return w
 }
 if e=a.ConnectionSecrets.Put(aiProviderSecretID(a.Workspace,"openai"),[]byte("unbound-legacy"));e!=nil{t.Fatal(e)}
 for _,tc:=range []struct{s *Server;project identity.ID;user,key string}{{a,project,"alice","smart-fixture-a"},{a,project,"bob","smart-fixture-b"},{b,other.ID,"alice","smart-fixture-other"}}{
  w:=call(tc.s,tc.project,tc.user,http.MethodGet,nil)
  if w.Code!=200||strings.Contains(w.Body.String(),`"has_api_key":true`){t.Fatal("legacy or cross-tenant key leaked",w.Code)}
  w=call(tc.s,tc.project,tc.user,http.MethodPut,aiSettings{Provider:"openai",Enabled:true,Consent:true,APIKey:tc.key})
  if w.Code!=200||strings.Contains(w.Body.String(),tc.key){t.Fatal("unsafe save",w.Code)}
 }
 for _,tc:=range []struct{s *Server;owner,key string}{{a,"user:alice","smart-fixture-a"},{a,"user:bob","smart-fixture-b"},{b,"user:alice","smart-fixture-other"}}{
  id,e:=tc.s.aiPersonalSecretID(tc.owner,"openai");if e!=nil{t.Fatal(e)}
  key,e:=tc.s.ConnectionSecrets.Get(id);if e!=nil||string(key)!=tc.key{t.Fatal("wrong Smart Terminal key")}
 }
 if e=a.saveAIPlansForOwner("user:alice",[]aiGuidedPlan{{ID:"alice-plan",Owner:"user:alice"}});e!=nil{t.Fatal(e)}
 for _,tc:=range []struct{s *Server;owner string}{{a,"user:bob"},{b,"user:alice"}}{
  plans,e:=tc.s.readAIPlansForOwner(tc.owner);if e!=nil||len(plans)!=0{t.Fatal("cross-tenant plan data")}
 }
}
