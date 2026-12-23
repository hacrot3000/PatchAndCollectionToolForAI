package taskdeckbridge

import(
 "context"
 "errors"
 "net/http"
 "net/http/httptest"
 "os"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
)
type fakeEngine struct{agentengine.Engine;store *agentengine.BindingStore;creates,submits int;id agentengine.EngineID}
func(f *fakeEngine)ID()agentengine.EngineID{return f.id}
func(f *fakeEngine)CreateSession(_ context.Context,s agentengine.SessionSpec)(agentengine.SessionRef,error){f.creates++;ref:=agentengine.SessionRef{Engine:f.id,ExternalID:"private-session",RuntimeID:"private-runtime",RuntimeGeneration:1,Scope:s.Scope,ConversationID:s.ConversationID};return ref,f.store.Create(s.Scope,agentengine.Binding{SchemaVersion:1,ConversationID:s.ConversationID,Ref:ref})}
func(f *fakeEngine)Submit(_ context.Context,_ agentengine.SessionRef,r agentengine.SubmitRequest)(agentengine.SubmitReceipt,error){f.submits++;if r.Text!="fresh"{return agentengine.SubmitReceipt{Certainty:agentengine.Unknown},errors.New("private error")};return agentengine.SubmitReceipt{Certainty:agentengine.Accepted,ExternalMessageID:"private-message"},nil}
func(f *fakeEngine)Snapshot(context.Context,agentengine.SessionRef)(agentengine.Snapshot,error){return agentengine.Snapshot{Status:agentengine.Idle},nil}
func(f *fakeEngine)Interrupt(context.Context,agentengine.SessionRef)error{return nil}
// Fixture only: production composition requires the host run gate.
type fixtureRunDispatch struct{}
func(fixtureRunDispatch)Submit(ctx context.Context,e agentengine.Engine,r agentengine.SessionRef,q agentengine.SubmitRequest)(agentengine.SubmitReceipt,error){return e.Submit(ctx,r,q)}
func(fixtureRunDispatch)Reconcile(ctx context.Context,e agentengine.Engine,r agentengine.SessionRef,id string)(agentengine.SubmitReceipt,error){return e.(agentengine.SubmitReconciler).ReconcileSubmit(ctx,r,id)}
func fixture(t *testing.T)(*API,*fakeEngine){t.Helper();root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)};store,e:=agentengine.NewBindingStore(root);if e!=nil{t.Fatal(e)};registry:=agentengine.NewRegistry();f:=&fakeEngine{store:store,id:"third"};if e=registry.Register(f);e!=nil{t.Fatal(e)};if e=registry.Enable(f.id,true);e!=nil{t.Fatal(e)};scope:=agentengine.Scope{ProjectID:"p",NativeUUID:"n",OwnerID:"o",WorkspaceID:"w",WorkspaceRoot:"/private-work",PolicyGeneration:"1",CredentialGeneration:"1"};return &API{Enabled:true,Registry:registry,Bindings:store,Runs:fixtureRunDispatch{},Scope:func(r *http.Request,_ string,_ agentengine.Action)(agentengine.Scope,error){if r.Header.Get("X-Fixture-Auth")!="owner"{return agentengine.Scope{},agentengine.ErrScope};return scope,nil}},f}
func request(a *API,method,path,body,owner string)*httptest.ResponseRecorder{r:=httptest.NewRequest(method,path,strings.NewReader(body));r.Header.Set("X-Fixture-Auth",owner);w:=httptest.NewRecorder();a.ServeHTTP(w,r);return w}
func TestDiscoveryDisabledDoesNotInitializeEngine(t *testing.T){var a *API;options:=a.Discovery(false);if len(options)!=2||options[0].ID!=agentengine.NativeEngine||!options[0].Enabled||options[1].Enabled{t.Fatal(options)};a,f:=fixture(t);if options=a.Discovery(true);len(options)!=3||options[1].Enabled||f.creates!=0{t.Fatal(options)};a.Enabled=false;if r:=request(a,"POST",ExternalPrefix+"ext_1234567890123456",`{"engine":"third"}`,"owner");r.Code!=503||f.creates!=0{t.Fatal(r.Code)}}
func TestExternalAPIThirdEngineScopeAndNoInternalIdentifiers(t *testing.T){a,f:=fixture(t);p:=ExternalPrefix+"ext_1234567890123456";for _,body:=range []string{`{"engine":"third","owner":"other"}`,`{"engine":"taskdeck-native"}`,`{"engine":"third"} {}`}{if r:=request(a,"POST",p,body,"owner");r.Code!=400{t.Fatal(r.Code,r.Body)}};if r:=request(a,"POST",p,`{"engine":"third"}`,"other");r.Code!=404{t.Fatal(r.Code)};if r:=request(a,"POST",p,`{"engine":"third"}`,"owner");r.Code!=201||strings.Contains(r.Body.String(),"private"){t.Fatal(r.Code,r.Body)};if r:=request(a,"GET",p,"","other");r.Code!=404{t.Fatal(r.Code)};if r:=request(a,"POST",p+"/messages",`{"message_id":"1","text":"fresh"}`,"owner");r.Code!=202||strings.Contains(r.Body.String(),"private"){t.Fatal(r.Code,r.Body)};if r:=request(a,"POST",p+"/messages",`{"message_id":"2","text":"uncertain"}`,"owner");r.Code!=409||strings.Contains(r.Body.String(),"private error"){t.Fatal(r.Code,r.Body)};if f.creates!=1||f.submits!=2{t.Fatal(f.creates,f.submits)};if e:=a.Registry.Enable("third",false);e!=nil{t.Fatal(e)};if r:=request(a,"GET",p,"","owner");r.Code!=503{t.Fatal(r.Code)}}

func TestInteractionRoutesFailClosed(t *testing.T){a,_:=fixture(t);p:=ExternalPrefix+"ext_1234567890123456";if r:=request(a,"POST",p,`{"engine":"third"}`,"owner");r.Code!=201{t.Fatal(r.Code,r.Body)};fingerprint:=strings.Repeat("a",64);for _,tc:=range []struct{path,body,owner string;code int}{{"permission",`{"request_id":"p","fingerprint":"`+fingerprint+`"}`,"owner",400},{"permission",`{"request_id":"p","fingerprint":"`+fingerprint+`","allow":false}`,"other",404},{"permission",`{"request_id":"p","fingerprint":"`+fingerprint+`","allow":false}`,"owner",422},{"form",`{"form_id":"f","fingerprint":"`+fingerprint+`","answer":{}}`,"owner",422},{"form",`{"form_id":"f","fingerprint":"`+fingerprint+`","answer":{},"scope":"other"}`,"owner",400}}{if r:=request(a,"POST",p+"/"+tc.path,tc.body,tc.owner);r.Code!=tc.code{t.Fatal(tc,r.Code,r.Body)}}}

func TestSelectionRouteRejectsUnsupportedAndAmbiguous(t *testing.T){a,_:=fixture(t);p:=ExternalPrefix+"ext_1234567890123456";if r:=request(a,"POST",p,`{"engine":"third"}`,"owner");r.Code!=201{t.Fatal(r.Code,r.Body)};for _,tc:=range []struct{body,owner string;code int}{{`{"operation_id":"1","agent":"plan"}`,"owner",422},{`{"operation_id":"1","agent":"plan"}`,"other",404},{`{"operation_id":"1","agent":"plan","model":{"Provider":"p","Model":"m"}}`,"owner",400},{`{"agent":"plan"}`,"owner",400}}{if r:=request(a,"POST",p+"/selection",tc.body,tc.owner);r.Code!=tc.code{t.Fatal(tc,r.Code,r.Body)}}}

type optionsFixtureEngine struct{*fakeEngine}
func(e *optionsFixtureEngine)SelectionOptions(_ context.Context,ref agentengine.SessionRef)(agentengine.SelectionOptions,error){
 if ref.Engine!=e.ID(){return agentengine.SelectionOptions{},agentengine.ErrScope}
 return agentengine.SelectionOptions{Models:[]agentengine.ModelRef{{Provider:"p",Model:"m"}},Agents:[]string{"plan"},PendingSelection:true},nil
}
func TestSelectionOptionsScopedAndReadOnly(t *testing.T){
 a,f:=fixture(t);registry:=agentengine.NewRegistry();engine:=&optionsFixtureEngine{f};if e:=registry.Register(engine);e!=nil{t.Fatal(e)};if e:=registry.Enable(engine.ID(),true);e!=nil{t.Fatal(e)};a.Registry=registry
 p:=ExternalPrefix+"ext_1234567890123456";if w:=request(a,"POST",p,`{"engine":"third"}`,"owner");w.Code!=201{t.Fatal(w.Code,w.Body)}
 if w:=request(a,"GET",p+"/selection","","other");w.Code!=404{t.Fatal(w.Code,w.Body)}
 if w:=request(a,"GET",p+"/selection?owner=other","","owner");w.Code!=400{t.Fatal(w.Code,w.Body)}
 if w:=request(a,"GET",p+"/selection","","owner");w.Code!=200||!strings.Contains(w.Body.String(),`"pending_selection":true`)||!strings.Contains(w.Body.String(),`"plan"`)||strings.Contains(w.Body.String(),"private-runtime"){t.Fatal(w.Code,w.Body)}
 if f.submits!=0||f.creates!=1{t.Fatal(f.submits,f.creates)}
}

type selectionReceiptFixture struct{*fakeEngine;reads int}
func(f *selectionReceiptFixture)ReadSelectionReceipt(_ context.Context,ref agentengine.SessionRef,id string)(agentengine.Certainty,error){
 if ref.Engine!=f.ID()||id!="op"{return agentengine.Unknown,agentengine.ErrScope};f.reads++;return agentengine.Unknown,nil
}
func TestReadSelectionReceiptRouteNeverMutates(t *testing.T){
 a,f:=fixture(t);registry:=agentengine.NewRegistry();engine:=&selectionReceiptFixture{fakeEngine:f};if e:=registry.Register(engine);e!=nil{t.Fatal(e)};if e:=registry.Enable(engine.ID(),true);e!=nil{t.Fatal(e)};a.Registry=registry
 p:=ExternalPrefix+"ext_1234567890123456";if w:=request(a,"POST",p,`{"engine":"third"}`,"owner");w.Code!=201{t.Fatal(w.Code,w.Body)}
 for _,tc:=range []struct{body,owner string;code int}{{`{"operation_id":"op"}`,"other",404},{`{"operation_id":"op","agent":"injected"}`,"owner",400},{`{}`,"owner",400},{`{"operation_id":"op"}`,"owner",200}}{
  w:=request(a,"POST",p+"/selection-receipt",tc.body,tc.owner);if w.Code!=tc.code||strings.Contains(w.Body.String(),"private-runtime"){t.Fatal(tc,w.Code,w.Body)}
  if tc.code==200&&(!strings.Contains(w.Body.String(),`"certainty":"unknown"`)||!strings.Contains(w.Body.String(),`"operation_id":"op"`)){t.Fatal(w.Body)}
 }
 if engine.reads!=1||f.submits!=0{t.Fatal(engine.reads,f.submits)}
}

type creationReceiptFixture struct{*fakeEngine;checks int}
func(f *creationReceiptFixture)ReconcileCreation(_ context.Context,s agentengine.SessionSpec)(agentengine.SessionRef,agentengine.Certainty,error){
 f.checks++
 if s.Title=="rejected"{return agentengine.SessionRef{},agentengine.NotAccepted,nil}
 b,e:=f.store.Get(s.Scope,s.ConversationID);if e!=nil{return agentengine.SessionRef{},agentengine.Unknown,e}
 return b.Ref,agentengine.Accepted,nil
}
func TestCreationReceiptRouteDoesNotCallCreate(t *testing.T){
 a,f:=fixture(t);p:=ExternalPrefix+"ext_1234567890123456";receipt:=p+"/creation-receipt"
 if w:=request(a,"POST",receipt,`{"engine":"third"}`,"owner");w.Code!=422||f.creates!=0{t.Fatal(w.Code,w.Body)}
 registry:=agentengine.NewRegistry();engine:=&creationReceiptFixture{fakeEngine:f};if e:=registry.Register(engine);e!=nil{t.Fatal(e)};if e:=registry.Enable(engine.ID(),true);e!=nil{t.Fatal(e)};a.Registry=registry
 if w:=request(a,"POST",receipt,`{"engine":"third"}`,"other");w.Code!=404{t.Fatal(w.Code,w.Body)}
 if w:=request(a,"POST",receipt,`{"engine":"third","owner":"other"}`,"owner");w.Code!=400{t.Fatal(w.Code,w.Body)}
 if w:=request(a,"POST",receipt,`{"engine":"third","title":"rejected"}`,"owner");w.Code!=200||!strings.Contains(w.Body.String(),`"certainty":"not_accepted"`){t.Fatal(w.Code,w.Body)}
 if f.creates!=0||f.submits!=0{t.Fatal("receipt dispatched work")}
 if w:=request(a,"POST",p,`{"engine":"third"}`,"owner");w.Code!=201{t.Fatal(w.Code,w.Body)}
 if w:=request(a,"POST",receipt,`{"engine":"third"}`,"owner");w.Code!=200||!strings.Contains(w.Body.String(),`"certainty":"accepted"`)||strings.Contains(w.Body.String(),"private"){t.Fatal(w.Code,w.Body)}
 if w:=request(a,"POST",receipt,`{"engine":"third","title":"rejected"}`,"owner");w.Code!=409{t.Fatal(w.Code,w.Body)}
 if f.creates!=1||f.submits!=0||engine.checks!=3{t.Fatal(f.creates,f.submits,engine.checks)}
}

type runHistoryFixture struct{fixtureRunDispatch;reads int}
func(f *runHistoryFixture)RunHistory(_ context.Context,ref agentengine.SessionRef)(agentengine.RunHistoryView,error){
 f.reads++;if ref.ExternalID!="private-session"{return agentengine.RunHistoryView{},agentengine.ErrScope}
 return agentengine.RunHistoryView{Records:1,Accepted:1,Settled:1,Recent:[]agentengine.RunTimingView{{MessageID:"known",Certainty:agentengine.Accepted,Settled:true}}},nil
}
func TestRunHistoryRouteScopedReadOnly(t *testing.T){
 a,f:=fixture(t);path:=ExternalPrefix+"ext_1234567890123456"
 if w:=request(a,"POST",path,`{"engine":"third"}`,"owner");w.Code!=201{t.Fatal(w.Code,w.Body)}
 if w:=request(a,"GET",path+"/run-history","","owner");w.Code!=422{t.Fatal(w.Code,w.Body)}
 runner:=&runHistoryFixture{};a.Runs=runner
 if w:=request(a,"GET",path+"/run-history","","other");w.Code!=404{t.Fatal(w.Code,w.Body)}
 if w:=request(a,"GET",path+"/run-history?owner=someone","","owner");w.Code!=400{t.Fatal(w.Code,w.Body)}
 if w:=request(a,"GET",path+"/run-history","","owner");w.Code!=200||!strings.Contains(w.Body.String(),`"message_id":"known"`)||!strings.Contains(w.Body.String(),`"reservation_seconds":null`)||strings.Contains(w.Body.String(),"private"){t.Fatal(w.Code,w.Body)}
 if runner.reads!=1||f.submits!=0||f.creates!=1{t.Fatal(runner.reads,f.submits,f.creates)}
}
