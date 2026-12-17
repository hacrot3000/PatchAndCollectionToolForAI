package taskdeckbridge

import(
 "context"
 "errors"
 "strings"
 "testing"
 "bletonfc/vscode_tasks_menu/internal/agentengine"
)
type recoveryEngine struct{*fakeEngine;checks int;accepted bool}
func(e *recoveryEngine)ReconcileSubmit(_ context.Context,_ agentengine.SessionRef,id string)(agentengine.SubmitReceipt,error){
 e.checks++;if id!="one"||!e.accepted{return agentengine.SubmitReceipt{Certainty:agentengine.Unknown},errors.New("private upstream error")};return agentengine.SubmitReceipt{Certainty:agentengine.Accepted,ExternalMessageID:"private-message"},nil
}
func TestExternalReconcileReadOnlyAndScoped(t *testing.T){
 a,f:=fixture(t);p:=ExternalPrefix+"ext_1234567890123456";if w:=request(a,"POST",p,`{"engine":"third"}`,"owner");w.Code!=201{t.Fatal(w.Code)}
 e:=&recoveryEngine{fakeEngine:f};registry:=agentengine.NewRegistry();if err:=registry.Register(e);err!=nil{t.Fatal(err)};if err:=registry.Enable(e.ID(),true);err!=nil{t.Fatal(err)};a.Registry=registry
 if w:=request(a,"POST",p+"/reconcile",`{"message_id":"one"}`,"other");w.Code!=404||e.checks!=0{t.Fatal(w.Code)}
 if w:=request(a,"POST",p+"/reconcile",`{"message_id":"one","text":"do again"}`,"owner");w.Code!=400||e.checks!=0{t.Fatal(w.Code)}
 if w:=request(a,"POST",p+"/reconcile",`{"message_id":"one"}`,"owner");w.Code!=409||strings.Contains(w.Body.String(),"private"){t.Fatal(w.Code,w.Body)}
 e.accepted=true;if w:=request(a,"POST",p+"/reconcile",`{"message_id":"one"}`,"owner");w.Code!=200||!strings.Contains(w.Body.String(),`"certainty":"accepted"`)||strings.Contains(w.Body.String(),"private"){t.Fatal(w.Code,w.Body)}
 if e.checks!=2||f.submits!=0{t.Fatal(e.checks,f.submits)}
}
