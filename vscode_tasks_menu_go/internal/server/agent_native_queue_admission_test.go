package server

import (
 "context"
 "net/http"
 "net/http/httptest"
 "os"
 "path/filepath"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
 "bletonfc/vscode_tasks_menu/internal/identity"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
 "bletonfc/vscode_tasks_menu/internal/session"
)

func TestSharedNativeUCEQueueRetainsAuthenticatedPrincipal(t *testing.T){
 t.Setenv("XDG_CONFIG_HOME",t.TempDir())
 t.Setenv("TASKDECK_EDIT_MODE","uce")
 s:=sharedLoginTestServer(t)
 native,err:=patchtool.EnsureProjectIdentity(s.Workspace);if err!=nil{t.Fatal(err)}
 user,err:=s.Identity.UserByUsername(context.Background(),"alice");if err!=nil{t.Fatal(err)}
 owner:="user:"+string(user.ID)
 cookie:=sharedAPILogin(t,s,"alice")
 p,err:=uce.Parse("c \"new.go\"\n+package p");if err!=nil{t.Fatal(err)}
 res,err:=s.agentResolveUCEProposal(owner,"shared-queue-test",p);if err!=nil{t.Fatal(err)}
 digest,err:=s.agentValidateUCEAdmission(owner,"shared-queue-test","call-1",p,native);if err!=nil{t.Fatal(err)}
 if _,err=s.agentQueueUCE(context.Background(),owner,"shared-queue-test","call-1","test",p,res,native,digest);err==nil{t.Fatal("unbound queue admitted")}
 if _,err=os.Stat(filepath.Join(s.Workspace,"patchs"));!os.IsNotExist(err){t.Fatalf("unbound queue touched directory: %v",err)}
 h:=s.sharedAuth(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  ctx:=r.Context()
  if e:=s.agentNativeQueueAdmission(ctx,owner);e!=nil{t.Fatal(e)}
  if e:=s.agentNativeQueueAdmission(ctx,"user:other");e==nil{t.Fatal("wrong owner admitted")}
  principal,_:=PrincipalFromContext(ctx)
  principal.ProjectID=identity.ID("wrong-project")
  wrong:=context.WithValue(ctx,sharedPrincipalContextKey{},principal)
  if e:=s.agentNativeQueueAdmission(wrong,owner);e==nil{t.Fatal("wrong principal project admitted")}
  queued,e:=s.agentQueueUCE(ctx,owner,"shared-queue-test","call-1","test",p,res,native,digest)
  if e!=nil{t.Fatal(e)}
  if queued.Receipt.SHA256!=digest{t.Fatal("approval digest changed")}
  if !isAgentPrivateQueueName(queued.Receipt.Name)||strings.Contains(queued.Receipt.Name,"test"){t.Fatal("private package name is not opaque")}
  a,e:=s.agentPrivateQueueName(ctx,agentPrivateQueueOrigin{owner,"shared-queue-test"});if e!=nil{t.Fatal(e)}
  b,e:=s.agentPrivateQueueName(ctx,agentPrivateQueueOrigin{owner,"other-conversation"});if e!=nil{t.Fatal(e)}
  if a==b||a[:len(agentPrivateQueuePrefix)+32]==b[:len(agentPrivateQueuePrefix)+32]{t.Fatal("conversation namespaces collided")}
  if !agentPrivatePackageStagedName(queued.Receipt.Name){t.Fatal("expected vault-only staging")}
  if _,e=os.Lstat(filepath.Join(s.Workspace,queued.Receipt.QueuePath));!os.IsNotExist(e){t.Fatalf("staged package leaked to queue: %v",e)}
  record:=agentchat.ToolCallRecord{Name:"taskdeck_submit_patch",QueuePath:queued.Receipt.QueuePath,PackageSize:queued.Receipt.Size,PackageSHA256:queued.Receipt.SHA256}
  if _,_,e=s.readAgentPrivatePackage(agentPrivateQueueOrigin{owner,"shared-queue-test"},record);e!=nil{t.Fatal(e)}
  if _,_,e=s.readAgentPrivatePackage(agentPrivateQueueOrigin{owner,"other-conversation"},record);e==nil{t.Fatal("foreign conversation read admitted")}
  w.WriteHeader(http.StatusNoContent)
 }))
 req:=httptest.NewRequest(http.MethodGet,"https://taskdeck.test/api/agent/sessions",nil);req.AddCookie(cookie)
 w:=httptest.NewRecorder();h.ServeHTTP(w,req)
 if w.Code!=204{t.Fatalf("authenticated queue request failed: %d %s",w.Code,w.Body.String())}
}

func TestSharedExactArtifactRefsRefuseWildcardMetadata(t *testing.T){
 r:=agentchat.ToolCallRecord{QueuePath:"patchs/approved.zip",RunID:"run-a"}
 artifacts:=[]session.ProtocolArtifactState{
  {RunID:"run-a",ItemName:"approved.zip",ArtifactKind:"approved"},
  {RunID:"",ItemName:"approved.zip",ArtifactKind:"missing-run"},
  {RunID:"run-a",ItemName:"",ArtifactKind:"missing-item"},
  {RunID:"run-b",ItemName:"approved.zip",ArtifactKind:"other-run"},
  {RunID:"run-a",ItemName:"other.zip",ArtifactKind:"other-item"},
 }
 got:=agentExactArtifactRefs(artifacts,&r)
 if len(got)!=1||got[0]["kind"]!="approved"{t.Fatalf("foreign artifact metadata exposed: %+v",got)}
 r.RunID=""
 if len(agentExactArtifactRefs(artifacts,&r))!=0{t.Fatal("unbound run exposed")}
}

func TestAgentPrivateQueueRollbackAliases(t *testing.T) {
 private := agentPrivateQueuePrefix + strings.Repeat("a", 32) + "_" + strings.Repeat("b", 32) + ".zip"
 for _, name := range []string{private, "RETRY-2026-12-09-" + private, "RETRY-2026-12-09-2-" + private, "retry-2026-12-09-3-RETRY-2026-12-08-" + private} {
  if !isAgentPrivateQueueName(name) { t.Errorf("private alias not reserved: %s", name) }
 }
 for _, name := range []string{"manual.zip", "RETRY-2026-12-09-manual.zip", "RETRY-2026-12-09-2-manual.zip", "manual-" + private} {
  if isAgentPrivateQueueName(name) { t.Errorf("ordinary name reserved: %s", name) }
 }
}
