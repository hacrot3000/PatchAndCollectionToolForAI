package taskdeckbridge

import(
 "context"
 "strings"
 "testing"
 "bletonfc/vscode_tasks_menu/internal/agentengine"
)
type inspectorFixture struct{fixtureRunDispatch;reads int}
func(f *inspectorFixture)ActiveRun(context.Context,agentengine.SessionRef)(*agentengine.PrimaryRunView,error){
 f.reads++;return &agentengine.PrimaryRunView{MessageID:"td-message",Certainty:agentengine.Unknown},nil
}
func TestRunViewScopedAndNoNativeID(t *testing.T){
 a,f:=fixture(t);p:=ExternalPrefix+"ext_1234567890123456"
 if w:=request(a,"POST",p,`{"engine":"third"}`,"owner");w.Code!=201{t.Fatal(w.Code,w.Body)}
 inspect:=&inspectorFixture{};a.Runs=inspect
 if w:=request(a,"GET",p+"/run","","other");w.Code!=404||inspect.reads!=0{t.Fatal(w.Code)}
 w:=request(a,"GET",p+"/run","","owner");if w.Code!=200||!strings.Contains(w.Body.String(),`"message_id":"td-message"`)||!strings.Contains(w.Body.String(),`"certainty":"unknown"`)||strings.Contains(w.Body.String(),"private-session")||inspect.reads!=1||f.submits!=0{t.Fatal(w.Code,w.Body)}
}
