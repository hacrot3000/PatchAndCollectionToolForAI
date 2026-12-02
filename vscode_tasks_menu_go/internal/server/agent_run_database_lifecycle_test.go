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
 executor,e:=s.NewAgentRunProviderExecutor("local");if e!=nil{t.Fatal(e)}
 dir,e:=s.agentRunJournalDir("local");if e!=nil{t.Fatal(e)}
 manager,e:=agentrun.NewManager(dir,1,executor);if e!=nil{t.Fatal(e)}
 defer manager.Close()
 s.agentRunManagersMu.Lock();s.agentRunManagers=map[string]*agentrun.Manager{"local":manager};s.agentRunManagersMu.Unlock()
 const permission=`{"profile_id":"Fixture","database":"main","reason":"fixture","tables":[{"table":"items","operations":["insert","delete"]}]}`
 const insert=`{"profile_id":"Fixture","database":"main","table":"items","mutations":[{"action":"insert","values":{"id":1,"label":"ok"}}]}`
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
   if !strings.Contains(string(payload),"fixture owner reason"){return result,fmt.Errorf("owner reason missing from provider feedback")}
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
 listed:=invokeAI(t,s.agentRunAPI,http.MethodGet,"/api/agent/runs",nil)
 var list struct{DatabaseToolsEnabled bool `json:"database_tools_enabled"`;Bindings map[string]agentRunDBReviewBinding `json:"database_review_bindings"`}
 if listed.Code!=200||json.Unmarshal(listed.Body.Bytes(),&list)!=nil||!list.DatabaseToolsEnabled{t.Fatalf("missing review projection: %d %s",listed.Code,listed.Body)}
 expectedBinding:=agentRunDBReviewBinding{run.Spec.AttemptID,run.Spec.ContextSnapshotID,call.CallID,agentchat.BodyDigest([]byte(call.Arguments))}
 if list.Bindings[spec.RunID]!=expectedBinding{t.Fatal("review binding differs from canonical call",list.Bindings)}
 if len(agentRunDBReviewBindings([]agentrun.Record{run},false))!=0{t.Fatal("disabled mode leaked review binding")}
 decision:=func(action,challenge string,selected []agentdb.Choice,rev uint64)(int,string){
  req:=map[string]any{"action":action,"challenge":challenge,"selected":selected,"expected_revision":rev,"arguments_sha256":agentchat.BodyDigest([]byte(call.Arguments)),"attempt_id":run.Spec.AttemptID,"input_snapshot_id":run.Spec.ContextSnapshotID,"confirm_external":true}
  if action=="decide"{req["owner_reason"]="fixture owner reason"}
  w:=invokeAI(t,s.agentRunItemAPI,http.MethodPost,"/api/agent/runs/"+spec.RunID+"/tools/"+call.CallID+"/database-permission",req)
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
 if grants:=agentDatabaseGrants.List(scope);len(grants)!=1||grants[0].Operation!=agentdb.Insert||grants[0].ProfileID!="db-fixture"{t.Fatal("wrong scope grants",grants)}
 other:=scope;other.ConversationID="another-conversation"
 if len(agentDatabaseGrants.List(other))!=0{t.Fatal("conversation grant leaked")}

 // Start a distinct owner turn/run in the SAME conversation. It may use
 // the existing exact INSERT grant without asking again.
 snapshots,e:=s.agentContextSnapshotStore("local");if e!=nil{t.Fatal(e)}
 old,e:=snapshots.Get(spec.ContextSnapshotID,spec.OwnerWorkspaceID,id,x.ProjectID);if e!=nil{t.Fatal(e)}
 second:=spec;second.RunID="run-db-reuse";second.ParentTurnID="turn-db-reuse";second.AttemptID="attempt-db-reuse";second.IdempotencyKey="request-db-reuse"
 policy:=*old.Policy;binding:=*policy.RunBinding;binding.RunID=second.RunID;binding.ParentTurnID=second.ParentTurnID;policy.RunBinding=&binding
 secondHistory:=[]agentchat.HistoryItem{{Type:"user",Content:"Reuse approved insert",ParentTurnID:second.ParentTurnID}}
 snap,e:=snapshots.CreateWithPolicy(second.OwnerWorkspaceID,id,x.ProjectID,secondHistory,old.SourceRefs,&policy);if e!=nil{t.Fatal(e)}
 second.ContextSnapshotID=snap.ID
 // Only after the first worker has stopped can the fixture change transport.
 manager.Close()
 var followups atomic.Int32
 s.AgentChatCall=func(_ context.Context,_ agentchat.ProviderConfig,_ string,payload []byte)(agentchat.ResponsesResult,error){
  n:=followups.Add(1)
  if n==1{return agentchat.ResponsesResult{ResponseID:"reuse-1",Calls:[]agentchat.FunctionCall{{Name:agentdb.ExecuteTool,CallID:"db-reuse-write",Arguments:strings.Replace(insert,`"id":1`,`"id":2`,1)}}},nil}
  if !strings.Contains(string(payload),"db-reuse-write")||!strings.Contains(string(payload),"PASS"){return agentchat.ResponsesResult{},fmt.Errorf("missing known receipt on feedback")}
  if n==2{return agentchat.ResponsesResult{},fmt.Errorf("fixture feedback failed")}
  if n==3{return agentchat.ResponsesResult{ResponseID:"reuse-3",Text:"Known receipt reviewed."},nil}
  return agentchat.ResponsesResult{},fmt.Errorf("unexpected feedback request")
 }
 manager,e=agentrun.NewManager(dir,1,executor);if e!=nil{t.Fatal(e)};defer manager.Close()
 s.agentRunManagersMu.Lock();s.agentRunManagers["local"]=manager;s.agentRunManagersMu.Unlock()
 if _,e=manager.Submit(second,secondHistory);e!=nil{t.Fatal(e)}
 waitForAgentRunStatus(t,manager,second.RunID,agentrun.Failed)
 if followups.Load()!=2{t.Fatal("unexpected feedback attempts",followups.Load())}
 if got:=sql("import sqlite3,sys; c=sqlite3.connect(sys.argv[1]); print(c.execute('SELECT id FROM items ORDER BY id').fetchall())");got!="[(1,), (2,)]"{t.Fatal("reuse write missing or repeated",got)}
 manager.Close()
 // Reopen the manager with no live grants (daemon restart equivalent).
 agentDatabaseGrants.Clear(scope)
 manager,e=agentrun.NewManager(dir,1,executor);if e!=nil{t.Fatal(e)};defer manager.Close()
 s.agentRunManagersMu.Lock();s.agentRunManagers["local"]=manager;s.agentRunManagersMu.Unlock()
 if _,e=manager.ResumeAfterReview(second.RunID,true);e!=nil{t.Fatal(e)}
 waitForAgentRunStatus(t,manager,second.RunID,agentrun.Completed)
 if followups.Load()!=3||len(agentDatabaseGrants.List(scope))!=0{t.Fatal("feedback restored rights or repeated provider call")}
 if got:=sql("import sqlite3,sys; c=sqlite3.connect(sys.argv[1]); print(c.execute('SELECT id FROM items ORDER BY id').fetchall())");got!="[(1,), (2,)]"{t.Fatal("feedback retry changed database",got)}
}
