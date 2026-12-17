package taskdeckbridge

import (
 "context"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
 "bletonfc/vscode_tasks_menu/internal/agentengine"
)

type eventEngine struct{*fakeEngine;closed bool;subscribeCalls int}
func(e *eventEngine)Subscribe(_ context.Context,ref agentengine.SessionRef,cursor agentengine.Cursor)(agentengine.EventSubscription,error){
 e.subscribeCalls++;events:=make(chan agentengine.Event,2);errs:=make(chan error);events<-agentengine.Event{SessionID:"foreign",Kind:"secret-foreign"};events<-agentengine.Event{SessionID:ref.ExternalID,Kind:"secret-native",Projection:&agentengine.Projection{Text:"PRIVATE"}};close(events);return agentengine.EventSubscription{Events:events,Errors:errs,Close:func(){e.closed=true}},nil
}
func(e *eventEngine)Capabilities(context.Context,agentengine.Scope)(agentengine.Capabilities,error){return agentengine.Capabilities{Streaming:true},nil}
func TestExternalEventsOnlyAuthorizedInvalidation(t *testing.T){
 a,f:=fixture(t);p:=ExternalPrefix+"ext_1234567890123456";if r:=request(a,"POST",p,`{"engine":"third"}`,"owner");r.Code!=201{t.Fatal(r.Code,r.Body)}
 e:=&eventEngine{fakeEngine:f};registry:=agentengine.NewRegistry();if err:=registry.Register(e);err!=nil{t.Fatal(err)};if err:=registry.Enable(e.ID(),true);err!=nil{t.Fatal(err)};a.Registry=registry
 if w:=request(a,"GET",p+"/capabilities","","owner");w.Code!=200||!strings.Contains(w.Body.String(),`"Streaming":true`){t.Fatal(w.Code,w.Body)}
 if w:=request(a,"GET",p+"/events","","other");w.Code!=404||e.subscribeCalls!=0{t.Fatal(w.Code)}
 r:=httptest.NewRequest(http.MethodGet,p+"/events",nil);r.Header.Set("X-Fixture-Auth","owner");r.Header.Set("Last-Event-ID","made-up");w:=httptest.NewRecorder();a.ServeHTTP(w,r);if w.Code!=400||e.subscribeCalls!=0{t.Fatal(w.Code)}
 w=request(a,"GET",p+"/events","","owner");body:=w.Body.String();if w.Code!=200||!w.Flushed||strings.Count(body,"event: snapshot_required")!=2||strings.Contains(body,"PRIVATE")||strings.Contains(body,"secret")||strings.Contains(body,"private-session")||!e.closed{t.Fatal(w.Code,body,e.closed)}
}
func TestExternalEventsRecheckLiveScope(t *testing.T){
 a,f:=fixture(t);p:=ExternalPrefix+"ext_1234567890123456";if r:=request(a,"POST",p,`{"engine":"third"}`,"owner");r.Code!=201{t.Fatal(r.Code)}
 e:=&eventEngine{fakeEngine:f};registry:=agentengine.NewRegistry();if err:=registry.Register(e);err!=nil{t.Fatal(err)};if err:=registry.Enable(e.ID(),true);err!=nil{t.Fatal(err)};a.Registry=registry
 original:=a.Scope;calls:=0;a.Scope=func(r *http.Request,id string,action agentengine.Action)(agentengine.Scope,error){calls++;if calls>=5{return agentengine.Scope{},agentengine.ErrScope};return original(r,id,action)}
 w:=request(a,"GET",p+"/events","","owner");if w.Code!=200||strings.Count(w.Body.String(),"event: snapshot_required")!=1||!e.closed{t.Fatal(w.Code,w.Body,calls)}
}
