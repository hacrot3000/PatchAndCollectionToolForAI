package taskdeckbridge

import (
 "context"
 "net/http"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
)

type exportEngineFixture struct{
 *fakeEngine
 snapshot agentengine.Snapshot
 onRead func()
}
func(f *exportEngineFixture)Snapshot(context.Context,agentengine.SessionRef)(agentengine.Snapshot,error){
 if f.onRead!=nil{f.onRead()}; return f.snapshot,nil
}
func TestProjectionExportBoundedAndLiveAuthorized(t *testing.T){
 a,base:=fixture(t)
 f:=&exportEngineFixture{fakeEngine:base,snapshot:agentengine.Snapshot{Status:agentengine.Running,Cursor:"PRIVATE_CURSOR",
 Messages:[]agentengine.Projection{
 {ID:"PRIVATE_ID",Role:"user",Kind:"text",Text:"hello"},
 {ID:"PRIVATE_ID2",Role:"assistant",Kind:"tool",Text:"PRIVATE_TOOL"},
 {ID:"PRIVATE_ID3",Role:"assistant",Kind:"text",Text:"reply"},
 },Pending:[]agentengine.Interaction{{ID:"PRIVATE_APPROVAL"}},Children:[]agentengine.ChildSession{{ID:"PRIVATE_CHILD"}}}}
 a.Registry=agentengine.NewRegistry()
 if e:=a.Registry.Register(f);e!=nil{t.Fatal(e)}
 if e:=a.Registry.Enable(f.ID(),true);e!=nil{t.Fatal(e)}
 p:=ExternalPrefix+"ext_1234567890123456"
 if w:=request(a,"POST",p,`{"engine":"third"}`,"owner");w.Code!=201{t.Fatal(w.Code,w.Body)}
 if w:=request(a,"GET",p+"/export","","other");w.Code!=404{t.Fatal(w.Code,w.Body)}
 if w:=request(a,"GET",p+"/export?scope=other","","owner");w.Code!=400{t.Fatal(w.Code,w.Body)}
 w:=request(a,"GET",p+"/export","","owner")
 if w.Code!=200||!strings.Contains(w.Body.String(),"bounded_text_projection_not_canonical_history")||
 !strings.Contains(w.Body.String(),"hello")||!strings.Contains(w.Body.String(),"reply")||
 strings.Contains(w.Body.String(),"PRIVATE")||!strings.Contains(w.Header().Get("Content-Disposition"),"projection.json")||
 w.Header().Get("Cache-Control")!="no-store"||f.submits!=0{t.Fatal(w.Code,w.Body,w.Header())}
 f.snapshot.Messages=[]agentengine.Projection{{Role:"assistant",Kind:"text",Text:strings.Repeat("a",externalProjectionExportLimit+1)}}
 if w=request(a,"GET",p+"/export","","owner");w.Code!=422{t.Fatal(w.Code)}
 f.snapshot.Messages=[]agentengine.Projection{{Role:"assistant",Kind:"text",Text:"PRIVATE_AFTER_REVOCATION"}}
 original:=a.Scope;revoked:=false
 a.Scope=func(r *http.Request,id string,action agentengine.Action)(agentengine.Scope,error){
  if revoked{return agentengine.Scope{},agentengine.ErrScope};return original(r,id,action)
 }
 f.onRead=func(){revoked=true}
 for _,route:=range []string{p,p+"/export"}{
  revoked=false
  w=request(a,"GET",route,"","owner")
  if w.Code!=404||strings.Contains(w.Body.String(),"PRIVATE_AFTER_REVOCATION"){t.Fatal(route,w.Code,w.Body)}
 }
}
