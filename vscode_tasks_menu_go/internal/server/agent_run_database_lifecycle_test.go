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
 "sync/atomic"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentdb"
 "bletonfc/vscode_tasks_menu/internal/agentrun"
 "bletonfc/vscode_tasks_menu/internal/dbadapter"
 "bletonfc/vscode_tasks_menu/internal/dbprofile"
 "bletonfc/vscode_tasks_menu/internal/dbsqlite"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestAgentDatabaseRunManagerLifecycle(t *testing.T){
 t.Setenv("TASKDECK_AGENT_DB_TEST_HELPER","1")
 s,id,_,spec:=providerToolRunFixture(t,"run-database-native")
 spec,history:=enableRunAutomationFixture(t,s,spec,true,false)
 python,e:=dbsqlite.FindPython();if e!=nil{t.Fatal(e)}
 manifest,e:=dbsqlite.BuiltinManifest(os.Args[0]);if e!=nil{t.Fatal(e)}
 manifest.Args=[]string{"-test.run=^TestAgentDatabaseSQLiteHelper$"}
 s.DBAdapters=dbadapter.NewRegistry();if e=s.DBAdapters.Register(manifest);e!=nil{t.Fatal(e)}
 s.DBProfiles,e=dbprofile.NewStore(filepath.Join(t.TempDir(),"profiles.json"));if e!=nil{t.Fatal(e)}
 path:=filepath.Join(t.TempDir(),"db.sqlite")
 sql:=func(code string)string{t.Helper();out,err:=exec.Command(python.Path,"-I","-c",code,path).CombinedOutput();if err!=nil{t.Fatalf("SQLite: %v %s",err,out)};return strings.TrimSpace(string(out))}
 sql("import sqlite3,sys; c=sqlite3.connect(sys.argv[1]); c.execute('CREATE TABLE items(id INTEGER PRIMARY KEY, label TEXT)'); c.commit()")
 if _,e=s.DBProfiles.Create(dbprofile.Profile{ID:"db-fixture",Name:"Fixture",AdapterID:manifest.ID,Transport:dbprofile.TransportDirect,File:path});e!=nil{t.Fatal(e)}
 s.AgentCollectionCall=func(string,patchtool.ProjectIdentity,[]byte)string{t.Error("unexpected collection");return "{}"}
 store,e:=s.agentChatStore();if e!=nil{t.Fatal(e)}
 x,e:=store.Get(id,"local");if e!=nil{t.Fatal(e)}
 scope:=agentDBScope(x);defer agentDatabaseGrants.Clear(scope)
 executor,e:=s.newAgentRunProviderExecutor("local",true);if e!=nil{t.Fatal(e)}
 dir,e:=s.agentRunJournalDir("local");if e!=nil{t.Fatal(e)}
 manager,e:=agentrun.NewManager(dir,1,executor);if e!=nil{t.Fatal(e)}
 defer manager.Close()
 s.agentRunManagersMu.Lock();s.agentRunManagers=map[string]*agentrun.Manager{"local":manager};s.agentRunManagersMu.Unlock()
 const permission=`{"profile_id":"db-fixture","database":"main","reason":"fixture","tables":[{"table":"items","operations":["insert","delete"]}]}`
 const insert=`{"profile_id":"db-fixture","database":"main","table":"items","mutations":[{"action":"insert","values":{"id":1,"label":"ok"}}]}`
 const del=`{"profile_id":"db-fixture","database":"main","table":"items","mutations":[{"action":"delete","identity":{"id":1}}]}`
 var requests atomic.Int32
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  n:=requests.Add(1)
  if !strings.Contains(string(payload),agentdb.PermissionTool)||!strings.Contains(string(payload),agentdb.ExecuteTool){return agentchat.ResponsesResult{},fmt.Errorf("missing database schema")}
  result:=agentchat.ResponsesResult{ResponseID:fmt.Sprintf("db-run-response-%d",n)}
  check:=func(callID,status string)error{
   current,ok:=manager.Get(spec.RunID);if !ok{return fmt.Errorf("missing run")}
   for _,it:=range current.History{if it.Type=="function_call_output"&&it.CallID==callID&&strings.Contains(it.Content,`"status":"`+status+`"`)&&strings.Contains(string(payload),callID)&&strings.Contains(string(payload),status){return nil}}
   return fmt.Errorf("missing durable continuation %s %s",callID,status)
  }
  switch n{
  case 1:result.Calls=[]agentchat.FunctionCall{{Name:agentdb.PermissionTool,CallID:"db-permission",Arguments:permission}}
  case 2:
   if e:=check("db-permission","GRANTED");e!=nil{return result,e}
   result.Calls=[]agentchat.FunctionCall{{Name:agentdb.ExecuteTool,CallID:"db-write",Arguments:insert}}
  case 3:
   if e:=check("db-write","PASS");e!=nil{return result,e}
   result.Calls=[]agentchat.FunctionCall{{Name:agentdb.ExecuteTool,CallID:"db-denied",Arguments:del}}
  case 4:
   if e:=check("db-denied","REJECTED");e!=nil{return result,e}
   result.Text="Database fixture complete."
  default:return result,fmt.Errorf("unexpected request %d",n)
  }
  return result,nil
 }
 if _,e=manager.Submit(spec,history);e!=nil{t.Fatal(e)}
 waitForAgentRunStatus(t,manager,spec.RunID,agentrun.WaitingTool)
 run,_:=manager.Get(spec.RunID)
 call,ok:=agentrun.PendingDatabasePermission(run);if !ok{t.Fatal("permission missing")}
 decision:=func(action,challenge string,selected []agentdb.Choice,rev uint64)(int,string){
  w:=invokeAI(t,func(w http.ResponseWriter,r *http.Request){s.agentRunDatabasePermissionAPI(w,r,"local",spec.RunID,call.CallID,true)},http.MethodPost,"/api/agent/runs/"+spec.RunID+"/tools/"+call.CallID+"/database-permission",map[string]any{"action":action,"challenge":challenge,"selected":selected,"expected_revision":rev,"arguments_sha256":agentchat.BodyDigest([]byte(call.Arguments)),"attempt_id":run.Spec.AttemptID,"input_snapshot_id":run.Spec.ContextSnapshotID,"confirm_external":true})
  return w.Code,w.Body.String()
 }
 var prepared struct{Challenge string `json:"challenge"`}
 deadline:=time.Now().Add(3*time.Second)
 for{
  code,body:=decision("prepare","",nil,x.Revision)
  if code==200{if json.Unmarshal([]byte(body),&prepared)!=nil||prepared.Challenge==""{t.Fatal(body)};break}
  if code!=409||time.Now().After(deadline){t.Fatalf("prepare %d %s",code,body)}
  time.Sleep(10*time.Millisecond)
 }
 selected:=[]agentdb.Choice{{Table:"items",Operation:agentdb.Insert}}
 if code,_:=decision("decide",prepared.Challenge,selected,x.Revision+1);code!=409{t.Fatal("stale revision accepted",code)}
 if code,body:=decision("decide",prepared.Challenge,selected,x.Revision);code!=202{t.Fatalf("grant %d %s",code,body)}
 waitForAgentRunStatus(t,manager,spec.RunID,agentrun.Completed)
 if requests.Load()!=4{t.Fatal("unexpected provider calls",requests.Load())}
 if code,_:=decision("decide",prepared.Challenge,selected,x.Revision);code!=409{t.Fatal("replayed decision accepted",code)}
 if got:=sql("import sqlite3,sys; c=sqlite3.connect(sys.argv[1]); print(c.execute('SELECT id,label FROM items').fetchall())");got!="[(1, 'ok')]"{t.Fatal("wrong database state",got)}
 if grants:=agentDatabaseGrants.List(scope);len(grants)!=1||grants[0].Operation!=agentdb.Insert{t.Fatal("wrong scope grants",grants)}
 other:=scope;other.ConversationID="another-conversation"
 if len(agentDatabaseGrants.List(other))!=0{t.Fatal("conversation grant leaked")}
}
