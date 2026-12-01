package server

import (
 "context"
 "encoding/json"
 "net/http"
 "os"
 "os/exec"
 "path/filepath"
 "strings"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentdb"
 "bletonfc/vscode_tasks_menu/internal/dbadapter"
 "bletonfc/vscode_tasks_menu/internal/dbprofile"
 "bletonfc/vscode_tasks_menu/internal/dbsqlite"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

// Separate OS processes share only the durable conversation/profile and DB
// files. This is a server test binary, not the installed release daemon.
func TestAgentDatabaseProcessRestart(t *testing.T){
 const modeKey="TASKDECK_DB_PROCESS_RESTART_MODE"
 const rootKey="TASKDECK_DB_PROCESS_RESTART_ROOT"
 mode:=os.Getenv(modeKey)
 if mode==""{
  root:=t.TempDir()
  for _,phase:=range []string{"grant","restart"}{
   ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second)
   cmd:=exec.CommandContext(ctx,os.Args[0],"-test.run=^TestAgentDatabaseProcessRestart$","-test.v")
   cmd.Env=append(os.Environ(),modeKey+"="+phase,rootKey+"="+root,"XDG_CONFIG_HOME="+filepath.Join(root,"config"),"TASKDECK_AGENT_DB_TEST_HELPER=1")
   out,e:=cmd.CombinedOutput();cancel()
   if e!=nil{t.Fatalf("%s subprocess: %v\n%s",phase,e,out)}
   t.Logf("%s subprocess: %s",phase,out)
  }
  return
 }
 root:=os.Getenv(rootKey);if root==""{t.Fatal("fixture root missing")}
 workspace:=filepath.Join(root,"project")
 path:=filepath.Join(root,"fixture.sqlite")
 if e:=os.MkdirAll(workspace,0700);e!=nil{t.Fatal(e)}
 if e:=os.MkdirAll(os.Getenv("XDG_CONFIG_HOME"),0700);e!=nil{t.Fatal(e)}
 s:=&Server{Workspace:workspace,ConnectionSecrets:&mockAISecretStore{}}
 s.AgentCollectionCall=func(string,patchtool.ProjectIdentity,[]byte)string{return "{}"}
 python,e:=dbsqlite.FindPython();if e!=nil{t.Fatal(e)}
 sql:=func(code string)string{
  t.Helper();out,e:=exec.Command(python.Path,"-I","-c",code,path).CombinedOutput()
  if e!=nil{t.Fatalf("SQLite: %v %s",e,out)}
  return strings.TrimSpace(string(out))
 }
 manifest,e:=dbsqlite.BuiltinManifest(os.Args[0]);if e!=nil{t.Fatal(e)}
 manifest.Args=[]string{"-test.run=^TestAgentDatabaseSQLiteHelper$"}
 s.DBAdapters=dbadapter.NewRegistry();if e=s.DBAdapters.Register(manifest);e!=nil{t.Fatal(e)}
 s.DBProfiles,e=dbprofile.NewStore(filepath.Join(root,"profiles.json"));if e!=nil{t.Fatal(e)}
 provider:=agentProviderFixture()
 providers,e:=s.agentChatProviders();if e!=nil{t.Fatal(e)}
 if e=providers.Put("local",provider);e!=nil{t.Fatal(e)}
 if e=s.ConnectionSecrets.Put(agentProviderSecretID(workspace,"local",provider.ID),[]byte("TEST-KEY"));e!=nil{t.Fatal(e)}
 const permission=`{"profile_id":"restart-db","database":"main","reason":"fixture","tables":[{"table":"items","operations":["insert"]}]}`
 const insert=`{"profile_id":"restart-db","database":"main","table":"items","mutations":[{"action":"insert","values":{"id":1}}]}`
 type savedBinding struct{SessionID,Challenge,CallID string}
 var saved savedBinding
 choices:=[]agentdb.Choice{{Table:"items",Operation:agentdb.Insert}}
 get:=func()agentchat.Session{
  t.Helper();store,e:=s.agentChatStore();if e!=nil{t.Fatal(e)}
  x,e:=store.Get(saved.SessionID,"local");if e!=nil{t.Fatal(e)}
  return x
 }
 target:=func(x agentchat.Session)agentdb.Target{
  t.Helper();agentDatabaseProfileMu.RLock();defer agentDatabaseProfileMu.RUnlock()
  resolved,e:=s.agentDBResolve(x,"restart-db","main");if e!=nil{t.Fatal(e)};defer resolved.clear();return resolved.Target
 }
 req,e:=agentdb.ParsePermission(permission);if e!=nil{t.Fatal(e)}
 fixtureFile:=filepath.Join(root,"binding.json")
 if mode=="grant"{
  sql("import sqlite3,sys; c=sqlite3.connect(sys.argv[1]); c.execute('CREATE TABLE items(id INTEGER PRIMARY KEY)'); c.commit()")
  if _,e=s.DBProfiles.Create(dbprofile.Profile{ID:"restart-db",Name:"Restart fixture",AdapterID:manifest.ID,Transport:dbprofile.TransportDirect,File:path});e!=nil{t.Fatal(e)}
  w:=invokeAI(t,s.agentChatSessionsAPI,http.MethodPost,"/api/agent/sessions",map[string]any{"mode":"stateless","provider_id":provider.ID,"model_id":provider.Models[0].ID})
  var created struct{Session agentchat.Session `json:"session"`}
  if w.Code!=201||json.Unmarshal(w.Body.Bytes(),&created)!=nil||created.Session.ID==""{t.Fatalf("session create: %d %s",w.Code,w.Body)}
  saved.SessionID=created.Session.ID
  x:=get();scope:=agentDBScope(x);resolved:=target(x)
  p,e:=agentDatabaseGrants.BeginAtRevision(scope,resolved,"approved",req,x.Revision);if e!=nil{t.Fatal(e)}
  if _,e=agentDatabaseGrants.DecideAtRevision(scope,resolved,p.ID,p.CallID,choices,x.Revision,nil);e!=nil{t.Fatal(e)}
  if got:=agentDBReceiptStatus(s.agentDBExecuteAuthorizedObservation(context.Background(),x,insert));got!="PASS"{t.Fatal("initial write",got)}
  saved.CallID="pending-after-grant"
  p,e=agentDatabaseGrants.BeginAtRevision(scope,resolved,saved.CallID,req,x.Revision);if e!=nil{t.Fatal(e)}
  saved.Challenge=p.ID
  // Persist only the test's stale browser binding, not registry authority.
  raw,e:=json.Marshal(saved);if e!=nil{t.Fatal(e)}
  if e=os.WriteFile(fixtureFile,raw,0600);e!=nil{t.Fatal(e)}
  w=invokeAI(t,s.agentChatSessionItemAPI,http.MethodGet,"/api/agent/sessions/"+saved.SessionID+"/database-permissions",nil)
  var view struct{Grants []agentdb.Grant `json:"grants"`}
  if w.Code!=200||json.Unmarshal(w.Body.Bytes(),&view)!=nil||len(view.Grants)!=1{t.Fatalf("live reload lost grant: %d %s",w.Code,w.Body)}
  return
 }
 if mode!="restart"{t.Fatal("unknown fixture phase")}
 raw,e:=os.ReadFile(fixtureFile);if e!=nil{t.Fatal(e)}
 if e=json.Unmarshal(raw,&saved);e!=nil{t.Fatal(e)}
 x:=get();scope:=agentDBScope(x);resolved:=target(x)
 if len(agentDatabaseGrants.List(scope))!=0{t.Fatal("restart reconstructed authority")}
 if _,ok:=agentDatabaseGrants.Pending(scope);ok{t.Fatal("restart retained challenge")}
 if _,e=agentDatabaseGrants.DecideAtRevision(scope,resolved,saved.Challenge,saved.CallID,choices,x.Revision,nil);e==nil{t.Fatal("stale challenge accepted after process restart")}
 var receipt agentDBReceipt
 if e=json.Unmarshal([]byte(s.agentDBExecuteAuthorizedObservation(context.Background(),x,strings.Replace(insert,`"id":1`,`"id":2`,1))),&receipt);e!=nil||receipt.Code!="DB_PERMISSION_REQUIRED"{t.Fatal("restart write was not denied",receipt,e)}
 if got:=sql("import sqlite3,sys; c=sqlite3.connect(sys.argv[1]); print(c.execute('SELECT id FROM items ORDER BY id').fetchall())");got!="[(1,)]"{t.Fatal("database changed without permission",got)}
 fresh,e:=agentDatabaseGrants.BeginAtRevision(scope,resolved,saved.CallID,req,x.Revision);if e!=nil||fresh.ID==saved.Challenge{t.Fatal("fresh challenge not generated",e)}
 if _,e=agentDatabaseGrants.DecideAtRevision(scope,resolved,fresh.ID,fresh.CallID,choices,x.Revision,nil);e!=nil{t.Fatal(e)}
 if got:=agentDBReceiptStatus(s.agentDBExecuteAuthorizedObservation(context.Background(),x,strings.Replace(insert,`"id":1`,`"id":2`,1)));got!="PASS"{t.Fatal("fresh approval write",got)}
 if got:=sql("import sqlite3,sys; c=sqlite3.connect(sys.argv[1]); print(c.execute('SELECT id FROM items ORDER BY id').fetchall())");got!="[(1,), (2,)]"{t.Fatal("fresh approval did not write",got)}
}
