package server

import (
 "encoding/json"
 "net/http"
 "net/http/httptest"
 "os"
 "path/filepath"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentdb"
 "bletonfc/vscode_tasks_menu/internal/dbadapter"
 "bletonfc/vscode_tasks_menu/internal/dbprofile"
)

func TestAgentDatabaseProfileInvalidationHTTP(t *testing.T){
 s,id:=newAgentConversationFixture(t,"stateless")
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 s.DBProfiles,err=dbprofile.NewStore(filepath.Join(t.TempDir(),"profiles.json"));if err!=nil{t.Fatal(err)}
 s.DBAdapters=dbadapter.NewRegistry()
 manifest:=serverDBTestManifest();manifest.Kind="mysql";manifest.Capabilities.MutateRows=true
 if err=s.DBAdapters.Register(manifest);err!=nil{t.Fatal(err)}
 scope:=agentDBScope(x)
 other:=scope;other.ConversationID="other-conversation"
 t.Cleanup(func(){agentDatabaseGrants.Clear(scope);agentDatabaseGrants.Clear(other)})
 handler:=s.Handler()
 request:=func(method,path,body string,want int)string{
  t.Helper();r:=httptest.NewRequest(method,path,strings.NewReader(body));r.Header.Set("Content-Type","application/json")
  w:=httptest.NewRecorder();handler.ServeHTTP(w,r)
  if w.Code!=want{t.Fatalf("%s %s: %d %s",method,path,w.Code,w.Body)}
  return w.Body.String()
 }
 body:=func(name,secret string,readOnly bool)string{
  b,_:=json.Marshal(map[string]interface{}{"name":name,"adapter_id":manifest.ID,"transport":"direct","host":"127.0.0.1","port":3306,"username":"fixture","database":"config_tool","secret":secret,"read_only":readOnly})
  return string(b)
 }
 var profile struct{ID string `json:"id"`}
 if err=json.Unmarshal([]byte(request("POST","/api/db/profiles",body("Fixture","first",false),201)),&profile);err!=nil||profile.ID==""{t.Fatal("create profile",err)}
 endpoint:="/api/db/profiles/"+profile.ID
 resolve:=func()agentdb.Target{
  t.Helper();agentDatabaseProfileMu.RLock();defer agentDatabaseProfileMu.RUnlock()
  v,e:=s.agentDBResolve(x,profile.ID,"config_tool");if e!=nil{t.Fatal(e)};defer v.clear();return v.Target
 }
 choice:=[]agentdb.Choice{{Table:"items",Operation:agentdb.Insert}}
 permission:=agentdb.PermissionRequest{ProfileID:profile.ID,Database:"config_tool",Reason:"test",Tables:[]agentdb.TablePermission{{Table:"items",Operations:[]agentdb.Operation{agentdb.Insert}}}}
 grant:=func(sc agentdb.Scope,target agentdb.Target){
  t.Helper();p,e:=agentDatabaseGrants.Begin(sc,target,"call",permission);if e!=nil{t.Fatal(e)}
  if _,e=agentDatabaseGrants.Decide(sc,target,p.ID,"call",choice);e!=nil{t.Fatal(e)}
 }
 old:=resolve();grant(scope,old);grant(other,old)
 pending,e:=agentDatabaseGrants.Begin(scope,old,"pending",permission);if e!=nil{t.Fatal(e)}
 request("PUT",endpoint,body("Fixture renamed","second",false),200)
 fresh:=resolve()
 if fresh==old||len(agentDatabaseGrants.List(scope))!=0||len(agentDatabaseGrants.List(other))!=0{t.Fatal("rotation retained rights")}
 if _,e=agentDatabaseGrants.Decide(scope,old,pending.ID,"pending",choice);e==nil{t.Fatal("old approval accepted")}
 request("PUT",endpoint,body("Fixture","first",false),200)
 if e=agentDatabaseGrants.WithAuthorization(scope,resolve(),choice,func()error{t.Fatal("old rights revived");return nil});e==nil{t.Fatal("grant revived")}
 grant(scope,resolve())
 request("PUT",endpoint,body("Fixture","first",true),200)
 if _,e=s.agentDBResolve(x,profile.ID,"config_tool");e==nil{t.Fatal("read-only target allowed")}
 if len(agentDatabaseGrants.List(scope))!=0{t.Fatal("read-only update retained rights")}
 request("PUT",endpoint,body("Fixture","first",false),200)
 grant(scope,resolve())
 request("DELETE",endpoint,"",204)
 if len(agentDatabaseGrants.List(scope))!=0{t.Fatal("delete retained rights")}
 if _,e=s.agentDBResolve(x,profile.ID,"config_tool");e==nil{t.Fatal("deleted profile resolved")}
}

func TestAgentDatabaseArchiveDeleteRevokesHTTP(t *testing.T){
 s,id:=newAgentConversationFixture(t,"stateless")
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 get:=func()agentchat.Session{t.Helper();x,e:=store.Get(id,"local");if e!=nil{t.Fatal(e)};return x}
 scope:=agentDBScope(get())
 t.Cleanup(func(){agentDatabaseGrants.Clear(scope)})
 target:=agentdb.Target{ProfileID:"fixture",Database:"main",Fingerprint:"fp"}
 permission:=agentdb.PermissionRequest{ProfileID:"fixture",Database:"main",Reason:"test",Tables:[]agentdb.TablePermission{{Table:"items",Operations:[]agentdb.Operation{agentdb.Insert}}}}
 grant:=func(){t.Helper();p,e:=agentDatabaseGrants.Begin(scope,target,"call",permission);if e!=nil{t.Fatal(e)};if _,e=agentDatabaseGrants.Decide(scope,target,p.ID,"call",[]agentdb.Choice{{Table:"items",Operation:agentdb.Insert}});e!=nil{t.Fatal(e)}}
 grant()
 endpoint:="/api/agent/sessions/"+id
 for _,archived:=range []bool{true,false}{
  w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodPatch,endpoint+"/metadata",map[string]any{"archived":archived,"expected_revision":get().Revision})
  if w.Code!=200{t.Fatalf("archive: %d %s",w.Code,w.Body)}
  if len(agentDatabaseGrants.List(scope))!=0{t.Fatal("archive/unarchive retained grant")}
 }
 grant()
 w:=invokeAI(t,s.agentChatSessionItemAPI,http.MethodDelete,endpoint,map[string]any{"expected_revision":get().Revision})
 if w.Code!=200{t.Fatalf("delete: %d %s",w.Code,w.Body)}
 if len(agentDatabaseGrants.List(scope))!=0{t.Fatal("delete retained grant")}
}

func TestAgentDatabaseObservedSymlinkSwitchCannotReviveIdentity(t *testing.T){
 dir:=t.TempDir()
 a,b,link:=filepath.Join(dir,"a.db"),filepath.Join(dir,"b.db"),filepath.Join(dir,"current.db")
 for _,p:=range []string{a,b}{if e:=os.WriteFile(p,nil,0600);e!=nil{t.Fatal(e)}}
 if e:=os.Symlink(a,link);e!=nil{t.Skip("symlink unavailable")}
 _,first,e:=agentDBSQLiteIdentity(link);if e!=nil{t.Fatal(e)}
 for _,p:=range []string{b,a}{
  if e=os.Remove(link);e!=nil{t.Fatal(e)}
  if e=os.Symlink(p,link);e!=nil{t.Fatal(e)}
  _,next,e:=agentDBSQLiteIdentity(link);if e!=nil||next==first{t.Fatal("observed file identity revived",e)}
 }
}

func TestAgentDatabaseObservedUnavailableSQLiteIdentityCannotRevive(t *testing.T){
 dir:=t.TempDir()
 file,link:=filepath.Join(dir,"db.sqlite"),filepath.Join(dir,"current.sqlite")
 if e:=os.WriteFile(file,nil,0600);e!=nil{t.Fatal(e)}
 if e:=os.Symlink(file,link);e!=nil{t.Skip("symlink unavailable")}
 _,nonce,e:=agentDBSQLiteIdentity(link);if e!=nil{t.Fatal(e)}
 scope:=agentdb.Scope{Owner:"local",Workspace:dir,ProjectID:"fixture",ConversationID:"conversation"}
 target:=agentdb.Target{ProfileID:"db",Database:"main",Fingerprint:nonce}
 req:=agentdb.PermissionRequest{ProfileID:"db",Database:"main",Reason:"fixture",Tables:[]agentdb.TablePermission{{Table:"items",Operations:[]agentdb.Operation{agentdb.Insert}}}}
 choices:=[]agentdb.Choice{{Table:"items",Operation:agentdb.Insert}}
 grants:=agentdb.NewManager()
 p,e:=grants.Begin(scope,target,"approved",req);if e!=nil{t.Fatal(e)}
 if _,e=grants.Decide(scope,target,p.ID,p.CallID,choices);e!=nil{t.Fatal(e)}
 pending,e:=grants.Begin(scope,target,"pending",req);if e!=nil{t.Fatal(e)}
 for _,kind:=range []string{"missing","directory"}{
  if e=os.Remove(link);e!=nil{t.Fatal(e)}
  if kind=="directory"{if e=os.Symlink(dir,link);e!=nil{t.Fatal(e)}}
  if _,_,e=agentDBSQLiteIdentity(link);e==nil{t.Fatal("invalid target resolved",kind)}
  if kind=="directory"{if e=os.Remove(link);e!=nil{t.Fatal(e)}}
  if e=os.Symlink(file,link);e!=nil{t.Fatal(e)}
  _,fresh,e:=agentDBSQLiteIdentity(link);if e!=nil||fresh==nonce{t.Fatal("old identity revived",kind,e)}
  current:=target;current.Fingerprint=fresh
  if e=grants.WithAuthorization(scope,current,choices,func()error{t.Fatal("old grant revived");return nil});e==nil{t.Fatal("old grant accepted")}
  if _,e=grants.Decide(scope,current,pending.ID,pending.CallID,choices);e==nil{t.Fatal("old challenge revived")}
  nonce=fresh
 }
}

func TestAgentDatabaseProfileSelectorExactNameAndAmbiguity(t *testing.T){
 store,e:=dbprofile.NewStore(filepath.Join(t.TempDir(),"profiles.json"));if e!=nil{t.Fatal(e)}
 one:=dbprofile.Profile{ID:"abc123",Name:"HaiTacLocal",AdapterID:"mysql"}
 if _,e=store.Create(one);e!=nil{t.Fatal(e)}
 for _,selector:=range []string{"HaiTacLocal","abc123"}{
  got,e:=agentDBResolveProfileSelector(store,selector);if e!=nil||got.ID!=one.ID{t.Fatalf("resolve %q: %+v %v",selector,got,e)}
 }
 for _,selector:=range []string{"haitaclocal","unknown",""}{if _,e=agentDBResolveProfileSelector(store,selector);e==nil{t.Fatalf("unexpected match: %q",selector)}}
 two:=one;two.ID="def456"
 if _,e=store.Create(two);e!=nil{t.Fatal(e)}
 if _,e=agentDBResolveProfileSelector(store,"HaiTacLocal");e==nil{t.Fatal("duplicate name resolved")}
 if got,e:=agentDBResolveProfileSelector(store,"abc123");e!=nil||got.ID!=one.ID{t.Fatal("unique exact ID rejected",e)}
 two.Name=one.ID
 if _,e=store.Replace(two.ID,two);e!=nil{t.Fatal(e)}
 if _,e=agentDBResolveProfileSelector(store,"abc123");e==nil{t.Fatal("cross-profile name/ID collision resolved")}
}
