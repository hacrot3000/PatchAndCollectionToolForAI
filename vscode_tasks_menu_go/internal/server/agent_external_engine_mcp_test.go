package server

import (
 "context"
 "errors"
 "os"
 "path/filepath"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
 "bletonfc/vscode_tasks_menu/internal/session"
)

type externalCatalogAuth struct{deny bool}
func(a *externalCatalogAuth) Authorize(context.Context,agentengine.Scope,agentengine.Action,string)error{if a.deny{return agentengine.ErrScope};return nil}
type externalCatalogFixturePolicy struct{deny bool;deniedResource string}
func(p *externalCatalogFixturePolicy)AuthorizeCatalog(_ context.Context,_ agentengine.SessionRef,_ string,resource string)error{if p.deny||(resource!=""&&resource==p.deniedResource){return agentengine.ErrScope};return nil}
func TestExternalMCPReadBackendUsesRealTaskCatalog(t *testing.T){
 root:=t.TempDir();root,e:=filepath.EvalSymlinks(root);if e!=nil{t.Fatal(e)}
 identity,e:=patchtool.EnsureProjectIdentity(root);if e!=nil{t.Fatal(e)}
 s:=&Server{Workspace:root,OwnerWorkspace:root};project,e:=s.agentProviderProjectScope();if e!=nil{t.Fatal(e)}
 storeRoot:=t.TempDir();if e=os.Chmod(storeRoot,0700);e!=nil{t.Fatal(e)};store,e:=agentengine.NewBindingStore(storeRoot);if e!=nil{t.Fatal(e)}
 scope:=agentengine.Scope{ProjectID:project,NativeUUID:identity.ID,OwnerID:"local",WorkspaceID:"lease",WorkspaceRoot:root,PolicyGeneration:"1",CredentialGeneration:"1"}
 ref:=agentengine.SessionRef{Engine:agentengine.OpenCodeEngine,ExternalID:"ses_a",RuntimeID:"runtime",RuntimeGeneration:1,Scope:scope,ConversationID:"ext_1234567890123456"}
 if e=store.Create(scope,agentengine.Binding{SchemaVersion:1,ConversationID:ref.ConversationID,Ref:ref});e!=nil{t.Fatal(e)}
 if e=os.Mkdir(filepath.Join(root,".vscode"),0700);e!=nil{t.Fatal(e)}
 if e=os.WriteFile(filepath.Join(root,".vscode","tasks.json"),[]byte(`{"tasks":[{"label":"build","type":"shell","command":"PRIVATE_COMMAND","args":["PRIVATE_ARG"]}]}`),0600);e!=nil{t.Fatal(e)}
 auth:=&externalCatalogAuth{};policy:=&externalCatalogFixturePolicy{};b:=&ExternalMCPReadBackend{Server:s,Authz:auth,Policy:policy,Bindings:store}
 ctx:=context.Background();req:=agentengine.MCPRequest{OperationID:"tdmcp_"+strings.Repeat("a",64),Tool:"list_tasks",Arguments:[]byte("{}")}
 result,e:=b.Execute(ctx,ref,req);if e!=nil||result.Certainty!=agentengine.Accepted||!strings.Contains(string(result.Result),"build")||strings.Contains(string(result.Result),"PRIVATE"){t.Fatal(result,e)}
 wrong:=ref;wrong.ExternalID="ses_other";if _,e=b.Execute(ctx,wrong,req);!errors.Is(e,agentengine.ErrScope){t.Fatal(e)}
 req.Tool="run_task";if _,e=b.Execute(ctx,ref,req);!errors.Is(e,agentengine.ErrUnsupported){t.Fatal(e)};req.Tool="list_tasks"
 auth.deny=true;if _,e=b.Execute(ctx,ref,req);!errors.Is(e,agentengine.ErrScope){t.Fatal(e)};auth.deny=false
 path:=filepath.Join(root,".vscode","tasks.json");outside:=filepath.Join(t.TempDir(),"tasks.json");if e=os.Rename(path,outside);e!=nil{t.Fatal(e)};if e=os.Symlink(outside,path);e!=nil{t.Fatal(e)};if _,e=b.Execute(ctx,ref,req);!errors.Is(e,agentengine.ErrScope){t.Fatal(e)}
}

type externalObservationSession struct{session.Service;meta session.Metadata;window session.OutputWindow;reads int}
func(s *externalObservationSession)Metadata(id string)(session.Metadata,bool){return s.meta,id==s.meta.ID}
func(s *externalObservationSession)ReadOutputWindow(id string,offset int64,limit int)(session.OutputWindow,error){s.reads++;return s.window,nil}
func TestExternalMCPTaskObservationUsesNativeMetadata(t *testing.T){
 root:=t.TempDir();root,e:=filepath.EvalSymlinks(root);if e!=nil{t.Fatal(e)}
 scope:=agentengine.Scope{WorkspaceRoot:root,ProjectID:"p"};ref:=agentengine.SessionRef{Scope:scope}
 fixture:=&externalObservationSession{meta:session.Metadata{ID:"task-1",TaskID:1,Kind:"task",Status:"running",Cwd:root,OutputBytes:2,RetainedBytes:2,CommandPreview:"PRIVATE_COMMAND"},window:session.OutputWindow{Offset:0,Next:2,Total:2,Data:[]byte("ok")}}
 backend:=&ExternalMCPReadBackend{Server:&Server{Sessions:fixture}}
 ctx:=context.Background();v,e:=backend.taskObservation(ctx,ref,"task_status","task-1");if e!=nil||v.Status!="running"||v.Output!=nil||fixture.reads!=0{t.Fatal(v,e)}
 v,e=backend.taskObservation(ctx,ref,"task_logs","task-1");if e!=nil||v.Output==nil||v.Output.Text!="ok"||v.Output.Partial||fixture.reads!=1{t.Fatal(v,e)}
 fixture.meta.OwnerUserID="other";if _,e=backend.taskObservation(ctx,ref,"task_logs","task-1");e==nil||fixture.reads!=1{t.Fatal("foreign task read",e)}
 fixture.meta.OwnerUserID="";fixture.window.Next=1;if _,e=backend.taskObservation(ctx,ref,"task_logs","task-1");e==nil{t.Fatal("unverified output offsets")}
 for _,raw:=range []string{`{"run_id":"one","run_id":"two"}`,`{"run_id":"one","owner":"local"}`,`{"run_id":"../bad"}`}{if _,e:=externalMCPTaskResource([]byte(raw));e==nil{t.Fatal(raw)}}
 if id,e:=externalMCPTaskResource([]byte(`{"run_id":"task-1"}`));e!=nil||id!="task-1"{t.Fatal(id,e)}
}
