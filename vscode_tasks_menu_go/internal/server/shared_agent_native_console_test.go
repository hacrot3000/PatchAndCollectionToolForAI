package server

import (
 "net/http"
 "net/http/httptest"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/identity"
 "bletonfc/vscode_tasks_menu/internal/session"
 "bletonfc/vscode_tasks_menu/internal/tasks"
)

func TestSharedAgentNativeConsoleIsOwnerBoundAndNotRawControlled(t *testing.T){
 meta:=session.Metadata{ID:"agent-patch",ProjectID:"project-1",OwnerUserID:"alice",Kind:tasks.SessionKindPatch,Label:"Patch Tool"+agentNativeRunLabelSuffix,Status:"running"}
 manual:=meta;manual.ID="manual-patch";manual.Label="Patch Tool"
 f:=&ownershipTestService{supported:true,items:[]session.Metadata{meta,manual}}
 s:=sharedSessionTestServer(t,f)
 permissions:=map[string]bool{identity.PermissionPatchView:true,identity.PermissionPatchRun:true,identity.PermissionPatchHistory:true,identity.PermissionSessionsManage:true}
 alice:=identity.Principal{UserID:"alice",ProjectID:"project-1",Permissions:permissions}
 bob:=alice;bob.UserID="bob"
 foreign:=alice;foreign.ProjectID="other"
 for _,p:=range []identity.Principal{bob,foreign}{
  if sharedSessionVisible(p,meta)||sharedSessionControlAllowed(p,meta)||sharedSessionActionAllowed(p,meta,http.MethodGet,""){t.Fatal("foreign Agent worker exposed")}
 }
 if !sharedSessionVisible(alice,meta)||!sharedSessionActionAllowed(alice,meta,http.MethodGet,""){t.Fatal("owner metadata denied")}
 if sharedSessionControlAllowed(alice,meta){t.Fatal("owner raw PTY control admitted")}
 for _,action:=range []string{"protocol","ws","prompt-response","item-action","queue-delete","history-detail","history-manage","history-support","history-cleanup","resume-action","stop","kill","clear","title","mutation-lock","parallel-collect"}{
  for _,method:=range []string{http.MethodGet,http.MethodPost,http.MethodDelete}{
   if sharedSessionActionAllowed(alice,meta,method,action){t.Fatalf("raw Agent action admitted %s %s",method,action)}
  }
 }
 for _,action:=range []string{"","protocol","ws","stop","prompt-response"}{
  url:="/api/sessions/"+meta.ID
  if action!=""{url+="/"+action}
  w:=httptest.NewRecorder();s.sessionItem(w,sharedSessionRequest(http.MethodGet,url,"",bob))
  if w.Code!=404{t.Fatalf("foreign session route status %d for %s",w.Code,action)}
 }
 w:=httptest.NewRecorder();s.sessionItem(w,sharedSessionRequest(http.MethodPost,"/api/sessions/"+meta.ID+"/prompt-response",`{"action":"select","indexes":[1]}`,alice))
 if w.Code!=403{t.Fatalf("browser selection status %d",w.Code)}
 if !sharedSessionVisible(bob,manual)||!sharedSessionControlAllowed(bob,manual){t.Fatal("manual project Patch permissions changed")}
}
