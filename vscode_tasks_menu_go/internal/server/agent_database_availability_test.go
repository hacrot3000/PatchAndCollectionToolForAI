package server

import (
 "strings"
 "testing"
 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentdb"
 "bletonfc/vscode_tasks_menu/internal/dbadapter"
)

func TestAgentDatabaseProductionAvailabilityAndHelp(t *testing.T){
 s,id:=newAgentConversationFixture(t,"stateless")
 store,err:=s.agentChatStore();if err!=nil{t.Fatal(err)}
 x,err:=store.Get(id,"local");if err!=nil{t.Fatal(err)}
 s.DBAdapters=dbadapter.NewRegistry()
 if !s.agentDatabaseToolsAvailable(x){t.Fatal("local production lane not enabled")}
 for _,mutate:=range []func(*agentchat.Session){
  func(x *agentchat.Session){x.Owner="remote"},
  func(x *agentchat.Session){x.Archived=true},
  func(x *agentchat.Session){x.Workspace="/different"},
 }{
  invalid:=x;mutate(&invalid)
  if s.agentDatabaseToolsAvailable(invalid){t.Fatal("unsupported session advertised DB writes")}
 }
 s.Config.SharedServerEnabled=true
 if s.agentDatabaseToolsAvailable(x){t.Fatal("shared mode advertised DB writes")}
 s.Config.SharedServerEnabled=false
 s.DBAdapters=nil
 if s.agentDatabaseToolsAvailable(x){t.Fatal("missing registry advertised DB writes")}
 for _,available:=range []bool{true,false}{
  observed,doc,_,repair,err:=agentManifestObservation(s.Workspace,`{"name":"DATABASE"}`,available)
  if err!=nil{t.Fatal(err)}
  if available{
   if repair||doc.Name!="DATABASE"||doc.Status!="help"||!strings.Contains(doc.Content,agentdb.PermissionTool)||!strings.Contains(doc.Content,agentdb.ExecuteTool){t.Fatal("missing scoped DB grammar")}
  }else if repair||!strings.Contains(observed,"DB_TOOL_UNAVAILABLE")||doc.Content!=""||!strings.Contains(observed,`"retry_allowed":false`){t.Fatal("unavailable lane exposed grammar or requested repair")}
 }
}
