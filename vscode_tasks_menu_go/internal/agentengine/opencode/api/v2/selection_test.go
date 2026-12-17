package v2

import("context";"encoding/json";"fmt";"net/http";"testing";"bletonfc/vscode_tasks_menu/internal/agentengine")
func TestSelectionNativeV2Payload(t *testing.T){
 model:=agentengine.ModelRef{Provider:"custom-r2d",Model:"composer-2.5",Variant:"high"};calls:=0
 c,_:=fixtureClient(t,func(w http.ResponseWriter,r *http.Request){switch r.URL.Path{
 case "/api/session":var data struct{ID,Agent string;Model NativeModel};if e:=json.NewDecoder(r.Body).Decode(&data);e!=nil||data.ID!="ses_a"||data.Agent!="build"||data.Model!=(NativeModel{"composer-2.5","custom-r2d","high"}){t.Error(data,e)};calls++;fmt.Fprint(w,`{"data":{"id":"ses_a"}}`)
 case "/api/session/ses_a":fmt.Fprint(w,`{"data":{"id":"ses_a","projectID":"p","location":{"directory":"/work"},"agent":"build","model":{"id":"composer-2.5","providerID":"custom-r2d","variant":"high"}}}`)
 case "/api/session/ses_a/model":var data struct{Model NativeModel};if e:=json.NewDecoder(r.Body).Decode(&data);e!=nil||data.Model!=(NativeModel{"composer-2.5","custom-r2d","high"}){t.Error(data,e)};calls++;w.WriteHeader(204)
 case "/api/session/ses_a/agent":var data struct{Agent string};if e:=json.NewDecoder(r.Body).Decode(&data);e!=nil||data.Agent!="plan"{t.Error(data,e)};calls++;w.WriteHeader(204)
 default:t.Error(r.URL.Path);w.WriteHeader(404)}})
 ctx:=context.Background();loc:=SessionLocation{"p","/work"};if id,e:=c.CreateSelectedSession(ctx,"ses_a","title",model,"build");e!=nil||id!="ses_a"{t.Fatal(id,e)}
 if e:=c.VerifySelection(ctx,"ses_a",loc,model,"build");e!=nil{t.Fatal(e)};wrong:=model;wrong.Variant="medium";if e:=c.VerifySelection(ctx,"ses_a",loc,wrong,"build");e==nil{t.Fatal("wrong variant accepted")}
 if e:=c.SwitchSelection(ctx,"ses_a",agentengine.SelectionChange{OperationID:"m",Model:model});e!=nil{t.Fatal(e)}
 if e:=c.SwitchSelection(ctx,"ses_a",agentengine.SelectionChange{OperationID:"a",Agent:"plan"});e!=nil{t.Fatal(e)}
 for _,d:=range []agentengine.SelectionChange{{},{Model:model,Agent:"build"},{Model:agentengine.ModelRef{Model:"missing-provider"}},{Agent:"bad\nagent"}}{if e:=c.SwitchSelection(ctx,"ses_a",d);e==nil{t.Fatal("invalid selection accepted",d)}};if calls!=3{t.Fatal(calls)}
}
