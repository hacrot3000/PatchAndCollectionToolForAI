package v2

import (
 "context"
 "fmt"
 "net/http"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
)

func TestV2BoundProjectionAndIdleObservation(t *testing.T){
 c,_:=fixtureClient(t,func(w http.ResponseWriter,r *http.Request){
  switch r.URL.Path{
  case "/api/session/ses_a":fmt.Fprint(w,`{"data":{"id":"ses_a","projectID":"p","location":{"directory":"/work"}}}`)
  case "/api/session/active":fmt.Fprint(w,`{"data":{"ses_other":{"type":"running"}}}`)
  case "/api/session/ses_a/message":
   if r.URL.Query().Get("cursor")!="opaque+/?"||r.URL.Query().Has("order"){t.Errorf("unexpected pagination: %v",r.URL.Query())}
   fmt.Fprint(w,`{"data":[{"id":"msg_a","type":"user","text":"hello"},{"id":"msg_b","type":"assistant","credentialID":"secret-id","content":[{"type":"reasoning","text":"private"},{"type":"text","text":"answer"},{"type":"tool","name":"read","state":{"status":"completed","output":"private"}}]}],"cursor":{"previous":null,"next":"next"}}`)
  default:t.Errorf("unexpected request %s",r.URL.Path);w.WriteHeader(404)
  }
 })
 ctx:=context.Background();loc:=SessionLocation{"p","/work"}
 status,e:=c.ActiveState(ctx,"ses_a",loc);if e!=nil||status!=agentengine.Idle{t.Fatalf("state %s %v",status,e)}
 page,e:=c.ReadMessages(ctx,"ses_a",loc,"opaque+/?",10);if e!=nil||len(page.Messages)!=3||page.Next!="next"{t.Fatalf("page %+v %v",page,e)}
 if page.Messages[1].Text!="answer"||page.Messages[2].Kind!="tool"||strings.Contains(fmt.Sprint(page),"private")||strings.Contains(fmt.Sprint(page),"secret-id"){t.Fatalf("projection leaked or missing: %+v",page)}
 if _,e=c.ReadMessages(ctx,"ses_a",SessionLocation{"p","/other"},"",10);e!=ErrIdentity{t.Fatalf("scope mismatch %v",e)}
}

func TestV2ProjectionFailsClosedOnMissingEnvelope(t *testing.T){
 c,_:=fixtureClient(t,func(w http.ResponseWriter,r *http.Request){if r.URL.Path=="/api/session/ses_a"{fmt.Fprint(w,`{"data":{"id":"ses_a","projectID":"p","location":{"directory":"/work"}}}`)}else{fmt.Fprint(w,`{}`)}})
 ctx:=context.Background();loc:=SessionLocation{"p","/work"}
 if status,e:=c.ActiveState(ctx,"ses_a",loc);e!=ErrProtocol||status!=agentengine.OutcomeUnknown{t.Fatalf("state %s %v",status,e)}
 if _,e:=c.ReadMessages(ctx,"ses_a",loc,"",10);e!=ErrProtocol{t.Fatalf("page %v",e)}
}
