package server

import (
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "os"
 "path/filepath"
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "strings"
 "sync"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/identity"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestAgentSharedConversationIsolationThroughAuthenticatedHTTP(t *testing.T){
 t.Setenv("XDG_CONFIG_HOME",t.TempDir())
 s:=sharedLoginTestServer(t)
 s.ConnectionSecrets=&mockAISecretStore{}
 native,e:=patchtool.EnsureProjectIdentity(s.Workspace);if e!=nil{t.Fatal(e)}
 ctx:=context.Background()
 alice,e:=s.Identity.UserByUsername(ctx,"alice");if e!=nil{t.Fatal(e)}
 project,e:=s.Identity.ProjectByKey(ctx,s.Config.SharedProjectID);if e!=nil{t.Fatal(e)}
 member,e:=s.Identity.ProjectMember(ctx,project.ID,alice.ID);if e!=nil{t.Fatal(e)}
 for _,name:=range []string{"bob","charlie","dave"}{
  now:=time.Now()
  if e=s.Identity.CreateUser(ctx,identity.User{ID:identity.ID(name),Username:name,PasswordHash:alice.PasswordHash,Enabled:true,CreatedAt:now,UpdatedAt:now});e!=nil{t.Fatal(e)}
  m:=member;m.UserID=identity.ID(name)
  if e=s.Identity.UpsertProjectMember(ctx,m);e!=nil{t.Fatal(e)}
 }
 if e=s.Identity.SetMemberPermission(ctx,identity.MemberPermission{ProjectID:project.ID,UserID:"dave",PermissionID:identity.PermissionSettingsRead,Effect:identity.PermissionDeny});e!=nil{t.Fatal(e)}
 ca:=sharedAPILogin(t,s,"alice");cb:=sharedAPILogin(t,s,"bob");cc:=sharedAPILogin(t,s,"charlie");cd:=sharedAPILogin(t,s,"dave")
 now:=time.Now()
 otherProject,e:=s.Identity.EnsureProject(ctx,identity.Project{ID:"agent-shares-other",Key:"agent-shares-other",DisplayName:"Other",Enabled:true,CreatedAt:now,UpdatedAt:now});if e!=nil{t.Fatal(e)}
 m:=member;m.ProjectID=otherProject.ID
 if e=s.Identity.UpsertProjectMember(ctx,m);e!=nil{t.Fatal(e)}
 other:=authTestServer()
 other.Workspace=s.Workspace;other.Config=s.Config;other.Config.SharedProjectID=otherProject.Key;other.Identity=s.Identity;other.ConnectionSecrets=s.ConnectionSecrets;other.Sessions=s.Sessions
 co:=sharedAPILogin(t,other,"alice")
 h,oh:=s.Handler(),other.Handler()
 call:=func(handler http.Handler,cookie *http.Cookie,method,path string,body any)*httptest.ResponseRecorder{
  b,_:=json.Marshal(body);req:=httptest.NewRequest(method,"https://taskdeck.test"+path,bytes.NewReader(b));req.Header.Set("Content-Type","application/json")
  if cookie!=nil{req.AddCookie(cookie)}
  w:=httptest.NewRecorder();handler.ServeHTTP(w,req);return w
 }
 want:=func(w *httptest.ResponseRecorder,code int){t.Helper();if w.Code!=code{t.Fatalf("status=%d want=%d: %s",w.Code,code,w.Body.String())}}
 p:=agentProviderFixture()
 for _,tc:=range []struct{c *http.Cookie;key string}{{ca,"fixture-key-a"},{cb,"fixture-key-b"}}{
  want(call(h,tc.c,http.MethodPut,"/api/agent/providers",map[string]any{"provider":p,"api_key":tc.key}),200)
 }
 // Same workspace and native UUID, but other authenticated RBAC project.
 want(call(oh,co,http.MethodPut,"/api/agent/providers",map[string]any{"provider":p,"api_key":"fixture-key-other"}),200)
 create:=func(handler http.Handler,c *http.Cookie)agentchat.Session{
  w:=call(handler,c,http.MethodPost,"/api/agent/sessions",map[string]any{"provider_id":p.ID,"model_id":p.Models[0].ID,"mode":"previous_response"})
  want(w,201)
  var v struct{Session agentchat.Session `json:"session"`};if e:=json.Unmarshal(w.Body.Bytes(),&v);e!=nil{t.Fatal(e)}
  if v.Session.Mode!=agentchat.Stateless{t.Fatal("shared session admitted provider-side state")}
  return v.Session
 }
 a,b,o:=create(h,ca),create(h,cb),create(oh,co)
 // The canonical tenant journal directory must also be the turn lease
 // directory. Even the same synthetic session ID in another RBAC project
 // cannot contend with this tenant's lease.
 releaseA,ok:=s.lockAgentTurn(a.Owner,a.ID)
 if !ok{t.Fatal("tenant turn lease unavailable")}
 if duplicate,ok:=s.lockAgentTurn(a.Owner,a.ID);ok{duplicate();releaseA();t.Fatal("duplicate turn admitted")}
 releaseOther,ok:=other.lockAgentTurn(a.Owner,a.ID)
 if !ok{releaseA();t.Fatal("other tenant contends for same session lease")}
 releaseOther();releaseA()
 for _,tc:=range []struct{handler http.Handler;c *http.Cookie;id string}{{h,cb,a.ID},{h,ca,b.ID},{oh,co,a.ID},{h,ca,o.ID}}{
  want(call(tc.handler,tc.c,http.MethodGet,"/api/agent/sessions/"+tc.id,nil),404)
  want(call(tc.handler,tc.c,http.MethodGet,"/api/agent/shares/"+tc.id,nil),404)
 }
 s.AgentChatPack=func(workspace,executable string)(patchtool.AIPackResult,error){return patchtool.AIPackResult{TextContent:"verified fixture pack",Fingerprint:"fixture-pack",ProjectIdentity:native},nil}
 var mu sync.Mutex
 var keys []string
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,key string,body []byte)(agentchat.ResponsesResult,error){
  mu.Lock();defer mu.Unlock()
  keys=append(keys,key)
  if !agentSharedStatelessPayload(body){t.Error("shared provider call carried stateful references")}
  text:=string(body)
  if strings.Contains(text,"private-a-goal")&&strings.Contains(text,"private-b-goal"){t.Error("mixed user transcript")}
  if strings.Contains(text,"private-a-goal")&&strings.Contains(text,"fixture-b-import"){
   if key!="fixture-key-b"||strings.Contains(text,`"previous_response_id"`){t.Error("recipient reused source credentials or response chain")}
  }else if strings.Contains(text,"private-a-goal")&&key!="fixture-key-a"{t.Error("wrong Alice credential")}else if strings.Contains(text,"private-b-goal")&&key!="fixture-key-b"{t.Error("wrong Bob credential")}
  return agentchat.ResponsesResult{ResponseID:"fixture-response-"+key[len(key)-1:],Text:"fixture answer"},nil
 }
 // Two active users may submit the same provider/model concurrently.
 send:=func(c *http.Cookie,x agentchat.Session,msg string)*httptest.ResponseRecorder{return call(h,c,http.MethodPost,"/api/agent/sessions/"+x.ID+"/messages",map[string]any{"message":msg,"confirm_external":true,"expected_revision":x.Revision})}
 var wa,wb *httptest.ResponseRecorder
 var wg sync.WaitGroup;wg.Add(2)
 go func(){defer wg.Done();wa=send(ca,a,"private-a-goal")}()
 go func(){defer wg.Done();wb=send(cb,b,"private-b-goal")}()
 wg.Wait();want(wa,200);want(wb,200)
 store,e:=s.agentChatStore();if e!=nil{t.Fatal(e)}
 a,e=store.Get(a.ID,a.Owner);if e!=nil{t.Fatal(e)}
 if a.PreviousResponseID!=""||a.ConversationID!=""{t.Fatal("provider-side references persisted for shared session")}
 sharePath:="/api/agent/shares/"+a.ID
 want(call(h,cb,http.MethodPut,sharePath,map[string]any{"public":true,"confirm_share":true}),404)
 want(call(h,ca,http.MethodPut,sharePath,map[string]any{"usernames":[]string{"bob"},"expected_revision":0,"confirm_share":true}),200)
 want(call(h,cb,http.MethodGet,sharePath,nil),200)
 want(call(h,cc,http.MethodGet,sharePath,nil),404)
 // A permission-denied project member is rejected independently of share ACL.
 want(call(h,cd,http.MethodGet,sharePath,nil),403)
 want(call(h,cd,http.MethodGet,"/api/agent/shares",nil),403)
 want(call(h,ca,http.MethodPut,sharePath,map[string]any{"public":true,"expected_revision":1,"confirm_share":true}),200)
 for _,c:=range []*http.Cookie{ca,cb,cc}{
  w:=call(h,c,http.MethodGet,"/api/agent/shares",nil);want(w,200)
  if !strings.Contains(w.Body.String(),a.ID)||strings.Contains(w.Body.String(),b.ID){t.Fatal("public catalog not scoped")}
 }
 view:=call(h,cc,http.MethodGet,sharePath,nil);want(view,200)
 // Public share is visible to ordinary project members, not principals
 // explicitly denied the current transcript read permission.
 want(call(h,cd,http.MethodGet,sharePath,nil),403)
 want(call(h,cd,http.MethodGet,"/api/agent/shares",nil),403)
 if !strings.Contains(view.Body.String(),"private-a-goal")||strings.Contains(view.Body.String(),"fixture-key-a")||strings.Contains(view.Body.String(),"fixture-response-"){t.Fatal("unsafe shared view")}
 want(call(h,nil,http.MethodGet,sharePath,nil),401)
 want(call(oh,co,http.MethodGet,sharePath,nil),404)
 want(call(h,cb,http.MethodGet,"/api/agent/sessions/"+a.ID,nil),404)
 want(call(h,cb,http.MethodPost,"/api/agent/sessions/"+a.ID+"/messages",map[string]any{"message":"cross-owner","confirm_external":true,"expected_revision":a.Revision}),404)
 importBody:=map[string]any{"provider_id":p.ID,"model_id":p.Models[0].ID,"expected_revision":a.Revision,"expected_sharing_revision":2,"confirm_import":true}
 w:=call(h,cb,http.MethodPost,sharePath,importBody);want(w,201)
 var result struct{ID string `json:"conversation_id"`};if e=json.Unmarshal(w.Body.Bytes(),&result);e!=nil||result.ID==""||result.ID==a.ID{t.Fatal("invalid recipient id",e)}
 retry:=call(h,cb,http.MethodPost,sharePath,importBody);want(retry,201)
 if !strings.Contains(retry.Body.String(),result.ID){t.Fatal("duplicate import")}
 copied,e:=store.Get(result.ID,b.Owner);if e!=nil{t.Fatal(e)}
 if copied.Sharing!=nil||copied.PreviousResponseID!=""||copied.ProviderRun!=nil||copied.TurnBinding!=nil||len(copied.ToolCalls)!=0||copied.AutoPatch||copied.AutoFeedback||copied.AutoExecuteCollection||copied.SharedOrigin==nil{t.Fatal("recipient inherited executable state")}
 if _,e=store.Get(copied.ID,a.Owner);e==nil{t.Fatal("sender can read recipient copy")}
 if len(keys)!=2{t.Fatal("sharing/import sent a provider request")}
 want(send(cb,copied,"fixture-b-import"),200)
 want(call(h,ca,http.MethodPut,sharePath,map[string]any{"public":false,"expected_revision":2}),200)
 want(call(h,cb,http.MethodGet,sharePath,nil),404)
 want(call(h,cb,http.MethodPost,sharePath,importBody),404)
 want(call(h,cd,http.MethodPost,sharePath,importBody),403)
 if _,e=store.Get(copied.ID,b.Owner);e!=nil{t.Fatal("revocation destroyed independent recipient journal")}
 // Synthetic canonical receipt: no native worker or provider invocation.
 a,e=store.Get(a.ID,a.Owner);if e!=nil{t.Fatal(e)}
 pkg:=[]byte("synthetic owner-bound package")
 digest:=sha256.Sum256(pkg)
 name:="approved-download.zip"
 if e=os.MkdirAll(filepath.Join(s.Workspace,"patchs"),0700);e!=nil{t.Fatal(e)}
 if e=os.WriteFile(filepath.Join(s.Workspace,"patchs",name),pkg,0600);e!=nil{t.Fatal(e)}
 // Keep the synthetic download receipt bound to its canonical source.
 // This tests package authorization, not admission of orphan tool records.
 a.History=append(a.History,agentchat.HistoryItem{Type:"function_call",CallID:"download-test",Name:"taskdeck_submit_patch",Arguments:"{}"})
 a.ToolCalls=append(a.ToolCalls,agentchat.ToolCallRecord{CallID:"download-test",Name:"taskdeck_submit_patch",Status:"done",QueuePath:"patchs/"+name,PackageSHA256:hex.EncodeToString(digest[:]),PackageSize:int64(len(pkg)),Result:"synthetic receipt"})
 a,e=store.Save(a,a.Revision);if e!=nil{t.Fatal(e)}
 endpoint:="/api/agent/sessions/"+a.ID+"/tools/download-test/package"
 download:=call(h,ca,http.MethodGet,endpoint,nil);want(download,200)
 if !bytes.Equal(download.Body.Bytes(),pkg)||download.Header().Get("Cache-Control")!="no-store"{t.Fatal("verified bytes or headers differ")}
 want(call(h,cb,http.MethodGet,endpoint,nil),404)
 want(call(oh,co,http.MethodGet,endpoint,nil),404)
 want(call(h,nil,http.MethodGet,endpoint,nil),401)
 want(call(h,cb,http.MethodGet,"/api/agent/sessions/"+copied.ID+"/tools/download-test/package",nil),404)
 if e=os.WriteFile(filepath.Join(s.Workspace,"patchs",name),bytes.Repeat([]byte("x"),len(pkg)),0600);e!=nil{t.Fatal(e)}
 want(call(h,ca,http.MethodGet,endpoint,nil),404)

}
