package server

import (
 "net/http"
 "net/http/httptest"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/dbadapter"
)

func TestAgentDatabaseRunManagerProductionGate(t *testing.T) {
 if !agentRunDatabaseToolsEnabled{t.Fatal("verified Run Manager native database lane disabled")}
 for _,tc:=range []struct{name,owner string;shared,registry bool}{
  {"missing adapter","local",false,false},
  {"shared local","local",true,true},
  {"nonlocal owner","remote",false,true},
 }{
  t.Run(tc.name,func(t *testing.T){
   s:=&Server{};s.Config.SharedServerEnabled=tc.shared
   if tc.registry{s.DBAdapters=dbadapter.NewRegistry()}
   r:=httptest.NewRequest(http.MethodPost,"/api/agent/runs/r/tools/c/database-permission",nil)
   w:=httptest.NewRecorder()
   s.agentRunDatabasePermissionAPI(w,r,tc.owner,"r","c",agentRunDatabaseToolsEnabled)
   if w.Code!=http.StatusForbidden{t.Fatalf("unsupported Run Manager permission route exposed: %d",w.Code)}
  })
 }
}
