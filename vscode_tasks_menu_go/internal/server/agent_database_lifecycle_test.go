package server

import (
 "context"
 "encoding/json"
 "fmt"
 "net/http"
 "os"
 "os/exec"
 "path/filepath"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentdb"
 "bletonfc/vscode_tasks_menu/internal/dbadapter"
 "bletonfc/vscode_tasks_menu/internal/dbprofile"
 "bletonfc/vscode_tasks_menu/internal/dbsqlite"
)

// Child process speaks the real adapter protocol with the real embedded
// SQLite helper. All writes are to a temporary database owned by this test.
func TestAgentDatabaseSQLiteHelper(t *testing.T){
 if os.Getenv("TASKDECK_AGENT_DB_TEST_HELPER")!="1"{return}
 handler,err:=dbsqlite.NewHandler(os.Args[0])
 if err!=nil{os.Exit(2)}
 if err=dbadapter.Serve(context.Background(),os.Stdin,os.Stdout,handler);err!=nil{os.Exit(3)}
 os.Exit(0)
}

func TestAgentDatabaseLocalLifecycle(t *testing.T){
 t.Setenv("TASKDECK_AGENT_DB_TEST_HELPER","1")
 python,err:=dbsqlite.FindPython();if err!=nil{t.Fatal(err)}
 s,id:=newAgentConversationFixture(t,"stateless")
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 manifest,err:=dbsqlite.BuiltinManifest(os.Args[0]);if err!=nil{t.Fatal(err)}
 manifest.Args=[]string{"-test.run=^TestAgentDatabaseSQLiteHelper$"}
 s.DBAdapters=dbadapter.NewRegistry()
 if err=s.DBAdapters.Register(manifest);err!=nil{t.Fatal(err)}
 s.DBProfiles,err=dbprofile.NewStore(filepath.Join(t.TempDir(),"profiles.json"));if err!=nil{t.Fatal(err)}
 path:=filepath.Join(t.TempDir(),"fixture.sqlite")
 runPython:=func(code string)string{
  t.Helper()
  out,e:=exec.Command(python.Path,"-I","-c",code,path).CombinedOutput()
  if e!=nil{t.Fatalf("SQLite fixture: %v %s",e,out)}
  return strings.TrimSpace(string(out))
 }
 runPython("import sqlite3,sys; c=sqlite3.connect(sys.argv[1]); c.execute('CREATE TABLE items(id INTEGER PRIMARY KEY, label TEXT)'); c.commit()")
 profile,err:=s.DBProfiles.Create(dbprofile.Profile{ID:"db-fixture",Name:"Fixture",AdapterID:manifest.ID,Transport:dbprofile.TransportDirect,File:path})
 if err!=nil{t.Fatal(err)}
 get:=func()agentchat.Session{t.Helper();x,e:=store.Get(id,"local");if e!=nil{t.Fatal(e)};return x}
 scope:=agentDBScope(get())
 t.Cleanup(func(){agentDatabaseGrants.Clear(scope)})
 const permission=`{"profile_id":"Fixture","database":"main","reason":"fixture","tables":[{"table":"items","operations":["insert","delete"]},{"table":"created","operations":["create"]}]}`
 const insert=`{"profile_id":"Fixture","database":"main","table":"items","mutations":[{"action":"insert","values":{"id":9007199254740993,"label":"ok"}}]}`
 const create=`{"profile_id":"db-fixture","database":"main","table":"created","create":{"columns":[{"name":"id","type":"integer"}],"primary_key":["id"]}}`
 calls:=0
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,body []byte)(agentchat.ResponsesResult,error){
  calls++
  if !strings.Contains(string(body),agentdb.PermissionTool)||!strings.Contains(string(body),agentdb.ExecuteTool){t.Fatal("native DB tools missing")}
  result:=agentchat.ResponsesResult{ResponseID:fmt.Sprintf("response-db-%d",calls)}
  switch calls{
  case 1:result.Calls=[]agentchat.FunctionCall{{Name:agentdb.PermissionTool,CallID:"permission-1",Arguments:permission}}
  case 2:
   if !strings.Contains(string(body),"GRANTED")||!strings.Contains(string(body),"fixture owner approval"){t.Fatal("permission result or owner reason missing")}
   result.Calls=[]agentchat.FunctionCall{{Name:agentdb.ExecuteTool,CallID:"write-1",Arguments:insert}}
  case 3:
   x:=get()
   found:=false
   for _,it:=range x.History{if it.Type=="function_call_output"&&it.CallID=="write-1"&&agentDBReceiptStatus(it.Content)=="PASS"{found=true}}
   if !found{t.Fatal("DB receipt not durable before provider continuation")}
   result.Calls=[]agentchat.FunctionCall{{Name:agentdb.ExecuteTool,CallID:"write-2",Arguments:create}}
  case 4:result.Text="fixture finished"
  case 5:result.Calls=[]agentchat.FunctionCall{{Name:agentdb.ExecuteTool,CallID:"write-unknown",Arguments:create}}
  default:t.Fatalf("unexpected provider call %d",calls)
  }
  return result,nil
 }
 w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/messages",map[string]any{"message":"Test database permissions","expected_revision":get().Revision,"confirm_external":true,"request_id":"db-fixture"})
 if w.Code!=200{t.Fatalf("request: %d %s",w.Code,w.Body)}
 x:=get()
 if x.Status!="waiting_tool"||len(x.ToolCalls)!=1||!agentchat.ValidDatabasePermissionRecord(x.ToolCalls[0],x.History){t.Fatalf("pending record: %+v",x.ToolCalls)}
 endpoint:="/api/agent/sessions/"+id+"/tools/permission-1/database-permission"
 decision:=func(action,challenge string,selected []agentdb.Choice,revision uint64) (int,string){
  t.Helper()
  req:=map[string]any{"action":action,"challenge":challenge,"selected":selected,"confirm_external":true,"arguments_sha256":x.ToolCalls[0].ArgumentsSHA256,"expected_revision":revision}
  if action=="decide"{req["owner_reason"]="fixture owner approval"}
  w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,endpoint,req)
  return w.Code,w.Body.String()
 }
 review:=func()string{
  t.Helper()
  code,body:=decision("prepare","",nil,x.Revision);if code!=200{t.Fatalf("review: %d %s",code,body)}
  var r struct{Challenge string `json:"challenge"`}
  if json.Unmarshal([]byte(body),&r)!=nil||r.Challenge==""{t.Fatal("missing challenge")}
  return r.Challenge
 }
 old:=review()
 if review()!=old{t.Fatal("reload changed live challenge")}
 // Simulate loss of daemon RAM without replacing the process-wide manager.
 agentDatabaseGrants.Clear(scope)
 selected:=[]agentdb.Choice{{Table:"items",Operation:agentdb.Insert},{Table:"created",Operation:agentdb.Create}}
 if code,_:=decision("decide",old,selected,x.Revision);code!=409{t.Fatalf("old challenge accepted: %d",code)}
 fresh:=review()
 if fresh==old{t.Fatal("new challenge reused")}
 if code,_:=decision("decide",fresh,selected,x.Revision+1);code!=409{t.Fatal("stale revision accepted")}
 if code,_:=decision("decide",fresh,[]agentdb.Choice{{Table:"other",Operation:agentdb.Delete}},x.Revision);code!=400{t.Fatal("unrequested grant accepted")}
 if code,body:=decision("decide",fresh,selected,x.Revision);code!=200{t.Fatalf("decision: %d %s",code,body)}
 if calls!=4{t.Fatalf("provider calls=%d",calls)}
 for _,grant:=range agentDatabaseGrants.List(scope){if grant.ProfileID!=profile.ID{t.Fatal("name was stored as grant identity",grant)}}
 if got:=runPython("import sqlite3,sys; c=sqlite3.connect(sys.argv[1]); print(c.execute('SELECT id,label FROM items').fetchall()); print(c.execute(\"SELECT count(*) FROM sqlite_master WHERE name='created'\").fetchone()[0])");got!="[(9007199254740993, 'ok')]\n1"{t.Fatalf("DB state: %s",got)}
 if code,_:=decision("decide",fresh,selected,x.Revision);code!=409{t.Fatal("approval replay accepted")}
 expectDenied:=func(session agentchat.Session,raw string){
  t.Helper();var receipt agentDBReceipt
  _=json.Unmarshal([]byte(s.agentDBExecuteObservation(context.Background(),session,raw)),&receipt)
  if receipt.Status!="REJECTED"||receipt.Code!="DB_PERMISSION_REQUIRED"{t.Fatalf("expected denial: %+v",receipt)}
 }
 x=get()
 expectDenied(x,`{"profile_id":"db-fixture","database":"main","table":"items","mutations":[{"action":"delete","identity":{"id":9007199254740993}}]}`)
 expectDenied(x,`{"profile_id":"db-fixture","database":"main","table":"created","mutations":[{"action":"insert","values":{"id":1}}]}`)
 other:=x;other.ID="different-conversation"
 expectDenied(other,insert)
 w=invokeAI(t,s.agentChatSessionItemAPI,http.MethodDelete,"/api/agent/sessions/"+id+"/database-permissions",map[string]any{"grant":agentdb.Grant{ProfileID:profile.ID,Database:"main",Table:"items",Operation:agentdb.Insert}})
 if w.Code!=200{t.Fatalf("revoke: %d %s",w.Code,w.Body)}
 expectDenied(x,insert)
 // Existing CREATE permission is still live. A duplicate CREATE produces
 // an unconfirmed receipt; it must retire every grant and stop provider egress.
 w=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPost,"/api/agent/sessions/"+id+"/messages",map[string]any{"message":"Try the existing table again","expected_revision":get().Revision,"confirm_external":true,"request_id":"db-unknown"})
 if w.Code==200||calls!=5{t.Fatalf("unconfirmed write continued: %d calls=%d %s",w.Code,calls,w.Body)}
 x=get()
 if !agentDBUnconfirmedSinceOwnerMessage(x){t.Fatal("uncertain write not fenced")}
 if len(agentDatabaseGrants.List(scope))!=0{t.Fatal("uncertain write retained grants")}
 expectDenied(x,create)
}

func TestAgentDatabaseInterruptedCheckpointNeverReplays(t *testing.T){
 x:=agentchat.Session{ProviderRun:&agentchat.ProviderRun{ID:"db-run",Phase:"acknowledged"}}
 x.History=[]agentchat.HistoryItem{{Type:"function_call",Name:agentdb.ExecuteTool,CallID:"write",Arguments:"{}"}}
 x.AppendEvent("database_write_checkpoint","requesting_ai","write","db-run")
 if !agentCloseInterruptedCollection(&x)||len(x.History)!=2||agentDBReceiptStatus(x.History[1].Content)!="UNKNOWN"{t.Fatal("missing unknown receipt")}
 if agentCloseInterruptedCollection(&x)||len(x.History)!=2{t.Fatal("duplicate recovery")}
}

func TestAgentDatabaseManualWorkbenchCannotSetGuard(t *testing.T){
 raw:=json.RawMessage(`{"catalog":"main","kind":"table","name":"items","agent_guarded":true,"mutations":[{"action":"insert","values":{"id":1}}]}`)
 if _,err:=normalizeBrowserDBOperation(dbadapter.OpMutateRows,raw);err==nil{t.Fatal("browser accepted internal mode")}
}

func TestAgentDatabaseAdapterPreflightClassification(t *testing.T){
 manifest:=dbadapter.Manifest{ID:"mysql-cli",Kind:"mysql",Args:[]string{"--db-adapter","mysql"}}
 for _,code:=range []string{"AGENT_DATABASE_SCOPE","AGENT_DATABASE_TRANSACTION","AGENT_DATABASE_METADATA_VISIBILITY","AGENT_DATABASE_METADATA_LOCK","AGENT_DATABASE_BASE_TABLE_REQUIRED","AGENT_DATABASE_METADATA_UNVERIFIED","AGENT_DATABASE_INDIRECT_WRITE","AGENT_DATABASE_TRIGGER_UNSAFE","AGENT_DATABASE_FK_CASCADE","AGENT_DATABASE_ROW_IDENTITY","AGENT_DATABASE_INVALID_MUTATION","AGENT_DATABASE_MUTATION_FAILED","AGENT_DATABASE_ROW_NOT_CHANGED","AGENT_DATABASE_COMMIT_UNKNOWN","UNRECOGNIZED"}{
  r:=agentDBReceipt{Status:"UNKNOWN",Code:"DB_WRITE_UNCONFIRMED",Message:"verify exact rows"}
  agentDBApplyAdapterFailure(&r,manifest,dbadapter.OpMutateRows,&dbadapter.ProtocolError{Code:code,Message:"secret SQL and row values"})
  unknown:=code=="AGENT_DATABASE_MUTATION_FAILED"||code=="AGENT_DATABASE_ROW_NOT_CHANGED"||code=="AGENT_DATABASE_COMMIT_UNKNOWN"||code=="UNRECOGNIZED"
  if (r.Status=="UNKNOWN")!=unknown||strings.Contains(r.text(),"secret SQL"){t.Fatalf("%s: %+v",code,r)}
  if code=="UNRECOGNIZED"{if r.Code!="DB_ADAPTER_ERROR_UNCLASSIFIED"{t.Fatal("missing unknown adapter classification",r)}}else if r.Code!=code{t.Fatal("lost adapter code",r)}
 }
 for _,tc:=range []struct{m dbadapter.Manifest;op dbadapter.Operation}{
  {manifest,dbadapter.OpExecute},{dbadapter.Manifest{ID:"other",Kind:"mysql"},dbadapter.OpMutateRows},
 }{
  r:=agentDBReceipt{Status:"UNKNOWN",Code:"DB_WRITE_UNCONFIRMED"}
  agentDBApplyAdapterFailure(&r,tc.m,tc.op,&dbadapter.ProtocolError{Code:"AGENT_DATABASE_METADATA_VISIBILITY"})
  if r.Status!="UNKNOWN"{t.Fatal("untrusted phase classification",r)}
 }
}

func TestAgentDatabaseManualWorkbenchCannotSetBatch(t *testing.T){
 for _,raw:=range []string{`{"catalog":"main","kind":"table","agent_batch":[{"table":"items","mutations":[{"action":"insert","values":{"id":1}}]}]}`,`{"catalog":"main","kind":"table","agent_guarded":true,"agent_batch":[]}`}{if _,err:=normalizeBrowserDBOperation(dbadapter.OpMutateRows,json.RawMessage(raw));err==nil{t.Fatal("browser accepted internal batch")}}
}

func TestAgentDatabaseConfirmedRollbackReceipt(t *testing.T){
 r:=agentDBReceipt{Status:"UNKNOWN",Code:"DB_WRITE_UNCONFIRMED"}
 agentDBApplyAdapterFailure(&r,dbadapter.Manifest{ID:"mysql-cli",Kind:"mysql",Args:[]string{"--db-adapter","mysql"}},dbadapter.OpMutateRows,&dbadapter.ProtocolError{Code:"AGENT_DATABASE_ROLLED_BACK"})
 if r.Status!="REJECTED"||!strings.Contains(r.Message,"No mutations from this request were committed")||strings.Contains(r.Message,"No mutation statement was dispatched"){t.Fatalf("wrong rollback receipt: %+v",r)}
}

func TestAgentDatabaseRollbackPreservesSafeDiagnostic(t *testing.T){
 manifest:=dbadapter.Manifest{ID:"mysql-cli",Kind:"mysql",Args:[]string{"--db-adapter","mysql"}}
 d:=&dbadapter.AgentMutationDiagnostic{Cause:"AGENT_DATABASE_MUTATION_FAILED",Index:31,Table:"child",Action:"insert",MySQLNumber:1452,SQLState:"23000"}
 for _,code:=range []string{"AGENT_DATABASE_ROLLED_BACK","AGENT_DATABASE_MUTATION_FAILED"}{
  r:=agentDBReceipt{Status:"UNKNOWN",Code:"DB_WRITE_UNCONFIRMED",Message:"inspect state"}
  agentDBApplyAdapterFailure(&r,manifest,dbadapter.OpMutateRows,&dbadapter.ProtocolError{Code:code,Message:"secret SQL",Diagnostic:d})
  want:="UNKNOWN";if code=="AGENT_DATABASE_ROLLED_BACK"{want="REJECTED"}
  if r.Status!=want||r.Diagnostic==nil||!strings.Contains(r.Message,"MySQL ERROR 1452 (23000)")||!strings.Contains(r.Message,"mutation #31")||strings.Contains(r.text(),"secret SQL"){t.Fatalf("unexpected receipt: %+v",r)}
 }
}
