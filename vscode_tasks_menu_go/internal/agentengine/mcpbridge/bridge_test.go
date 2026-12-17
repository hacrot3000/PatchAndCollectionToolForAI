//go:build linux

package mcpbridge

import("context";"encoding/json";"errors";"net/http";"net/http/httptest";"os";"strings";"testing";"bletonfc/vscode_tasks_menu/internal/agentengine";"bletonfc/vscode_tasks_menu/internal/agentengine/operation")
type authFunc func(*http.Request)(agentengine.SessionRef,error)
func(f authFunc)Authenticate(r *http.Request)(agentengine.SessionRef,error){return f(r)}
type policyFixture struct{revoked bool}
func(p *policyFixture)Allowed(_ context.Context,_ agentengine.SessionRef,name string)bool{return !p.revoked&&(name=="project_info"||name=="run_task"||name==statusTool)}
func(p *policyFixture)Authorize(context.Context,agentengine.SessionRef,agentengine.MCPRequest)error{if p.revoked{return agentengine.ErrScope};return nil}
func(p *policyFixture)AuthorizeReceipt(context.Context,agentengine.SessionRef,string,string)error{if p.revoked{return agentengine.ErrScope};return nil}
func(p *policyFixture)ProjectResult(_ context.Context,_ agentengine.SessionRef,_ string,raw []byte)([]byte,error){if strings.Contains(string(raw),"SECRET"){return nil,agentengine.ErrScope};return raw,nil}
type fixtureEffects struct{}
func(fixtureEffects)BeginEffect(context.Context,agentengine.SessionRef,agentengine.MCPRequest)error{return nil}
func(fixtureEffects)FinishEffect(context.Context,agentengine.SessionRef,string,string,agentengine.SubmitReceipt)error{return nil}
type executorFixture struct{calls int;lost bool;last string}
func(f *executorFixture)Execute(_ context.Context,_ agentengine.SessionRef,req agentengine.MCPRequest)(agentengine.MCPReceipt,error){f.calls++;f.last=req.OperationID;if f.lost{return agentengine.MCPReceipt{},errors.New("SECRET raw upstream failure")};return agentengine.MCPReceipt{OperationID:req.OperationID,Certainty:agentengine.Accepted,Result:[]byte(`{"project":"fixture"}`)},nil}
func(f *executorFixture)LookupOperation(_ context.Context,_ agentengine.SessionRef,id string)(agentengine.MCPReceipt,error){if id!=f.last{return agentengine.MCPReceipt{},agentengine.ErrScope};return agentengine.MCPReceipt{OperationID:id,Certainty:agentengine.Accepted,Result:[]byte(`{"project":"fixture"}`)},nil}
func fixture(t *testing.T)(*Bridge,*executorFixture,*policyFixture){t.Helper();jdir:=t.TempDir();rdir:=t.TempDir();for _,d:=range []string{jdir,rdir}{if e:=os.Chmod(d,0700);e!=nil{t.Fatal(e)}};j,e:=operation.Open(jdir);if e!=nil{t.Fatal(e)};receipts,e:=OpenReceipts(rdir);if e!=nil{t.Fatal(e)};scope:=agentengine.Scope{ProjectID:"p",NativeUUID:"n",OwnerID:"o",WorkspaceID:"w",WorkspaceRoot:"/work",PolicyGeneration:"1",CredentialGeneration:"1"};ref:=agentengine.SessionRef{Engine:agentengine.OpenCodeEngine,Scope:scope,ExternalID:"ses_a",RuntimeID:"r",RuntimeGeneration:1,ConversationID:"conv"};auth:=authFunc(func(r *http.Request)(agentengine.SessionRef,error){switch r.Header.Get("Authorization"){case "Bearer fixture":return ref,nil;case "Bearer other":other:=ref;other.Scope.OwnerID="other";return other,nil;default:return agentengine.SessionRef{},agentengine.ErrScope}});p:=&policyFixture{};x:=&executorFixture{};return &Bridge{Auth:auth,Policy:p,Executor:x,Journal:j,Receipts:receipts,Effects:fixtureEffects{}},x,p}
func rpc(b *Bridge,method string,params any,token string)*httptest.ResponseRecorder{raw,_:=json.Marshal(map[string]any{"jsonrpc":"2.0","id":1,"method":method,"params":params});r:=httptest.NewRequest("POST","/mcp",strings.NewReader(string(raw)));r.Header.Set("Content-Type","application/json");r.Header.Set("Authorization",token);w:=httptest.NewRecorder();b.ServeHTTP(w,r);return w}
func call(b *Bridge,name,id,token string)*httptest.ResponseRecorder{return rpc(b,"tools/call",map[string]any{"name":name,"arguments":map[string]string{"operation_id":id}},token)}
func TestMCPScopedCatalogAndDurableDuplicate(t *testing.T){b,x,p:=fixture(t);token:="Bearer fixture";if w:=rpc(b,"tools/list",map[string]any{},token);w.Code!=200||!strings.Contains(w.Body.String(),"project_info")||strings.Contains(w.Body.String(),"ssh_execute"){t.Fatal(w.Code,w.Body)};for i:=0;i<2;i++{w:=call(b,"project_info","one",token);if w.Code!=200||!strings.Contains(w.Body.String(),"accepted")||strings.Contains(w.Body.String(),"tdmcp_"){t.Fatal(w.Code,w.Body)}};if x.calls!=1{t.Fatal(x.calls)};if w:=call(b,statusTool,"one","Bearer other");strings.Contains(w.Body.String(),"fixture"){t.Fatal(w.Body)};if w:=call(b,statusTool,"one",token);!strings.Contains(w.Body.String(),"accepted"){t.Fatal(w.Body)};p.revoked=true;if w:=call(b,"project_info","two",token);!strings.Contains(w.Body.String(),"tool unavailable"){t.Fatal(w.Body)};if x.calls!=1{t.Fatal(x.calls)}}
func TestMCPUnknownReconcileNeverReplay(t *testing.T){b,x,_:=fixture(t);x.lost=true;token:="Bearer fixture";for _,id:=range []string{"one","one","two"}{w:=call(b,"project_info",id,token);if !strings.Contains(w.Body.String(),"do not retry")||strings.Contains(w.Body.String(),"SECRET"){t.Fatal(w.Body)}};if x.calls!=1{t.Fatal(x.calls)};b.Reconciler=x;if w:=call(b,statusTool,"one",token);!strings.Contains(w.Body.String(),"accepted"){t.Fatal(w.Body)};if w:=call(b,"project_info","one",token);!strings.Contains(w.Body.String(),"accepted"){t.Fatal(w.Body)};if x.calls!=1{t.Fatal(x.calls)}}
func TestMCPRejectsForgedIdentityAndArguments(t *testing.T){b,x,_:=fixture(t);token:="Bearer fixture";for _,args:=range []map[string]string{{"operation_id":"one","owner":"other"},{"operation_id":"one","approval":"always"},{"operation_id":"../other"}}{w:=rpc(b,"tools/call",map[string]any{"name":"project_info","arguments":args},token);if !strings.Contains(w.Body.String(),"invalid arguments"){t.Fatal(w.Body)}};r:=httptest.NewRequest("POST","/mcp",strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","method":"ping","params":{}}`));r.Header.Set("Authorization",token);r.Header.Set("Content-Type","application/json");w:=httptest.NewRecorder();b.ServeHTTP(w,r);if !strings.Contains(w.Body.String(),"invalid request"){t.Fatal(w.Body)};if w:=call(b,"project_info","one","bad");w.Code!=403{t.Fatal(w.Code)};if x.calls!=0{t.Fatal(x.calls)}}

type rejectingExecutor struct{calls int}
func(x *rejectingExecutor)Execute(_ context.Context,_ agentengine.SessionRef,req agentengine.MCPRequest)(agentengine.MCPReceipt,error){
 x.calls++;return agentengine.MCPReceipt{OperationID:req.OperationID,Certainty:agentengine.NotAccepted},agentengine.ErrScope
}
func TestMCPDefiniteRejectionDoesNotBecomeUnknown(t *testing.T){
 b,_,_:=fixture(t);x:=&rejectingExecutor{};b.Executor=x
 for _,id:=range []string{"one","one","two"}{w:=call(b,"project_info",id,"Bearer fixture");if !strings.Contains(w.Body.String(),"not_accepted")||strings.Contains(w.Body.String(),"do not retry"){t.Fatal(w.Body)}}
 if x.calls!=2{t.Fatal(x.calls)}
}
