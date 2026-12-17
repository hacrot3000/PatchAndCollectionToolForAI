package taskdeckbridge

import(
 "net/http"
 "strings"
 "testing"
 "bletonfc/vscode_tasks_menu/internal/agentengine"
)
func TestExternalCatalogScopedAndNeverLaunches(t *testing.T){
 a,f:=fixture(t);p:=ExternalPrefix;id:="ext_1234567890123456";hidden:="ext_9876543210987654"
 for _,v:=range []string{id,hidden}{if w:=request(a,"POST",p+v,`{"engine":"third"}`,"owner");w.Code!=201{t.Fatal(w.Code,w.Body)}}
 orig:=a.Scope;a.Scope=func(r *http.Request,resource string,action agentengine.Action)(agentengine.Scope,error){if resource==hidden{return agentengine.Scope{},agentengine.ErrScope};return orig(r,resource,action)}
 if w:=request(a,"GET",p,"","other");w.Code!=404{t.Fatal(w.Code)}
 w:=request(a,"GET",p,"","owner");if w.Code!=200||!strings.Contains(w.Body.String(),id)||strings.Contains(w.Body.String(),hidden)||strings.Contains(w.Body.String(),"private-")||!strings.Contains(w.Body.String(),`"available":true`){t.Fatal(w.Code,w.Body)}
 if e:=a.Registry.Enable("third",false);e!=nil{t.Fatal(e)};w=request(a,"GET",p,"","owner");if w.Code!=200||!strings.Contains(w.Body.String(),`"available":false`)||f.creates!=2||f.submits!=0{t.Fatal(w.Code,w.Body)}
}
