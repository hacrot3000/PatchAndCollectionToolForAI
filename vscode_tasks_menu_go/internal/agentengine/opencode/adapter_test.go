//go:build linux

package opencode

import (
 "context"
 "encoding/json"
 "errors"
 "fmt"
 "net/http"
 "net/http/httptest"
 "os"
 "strings"
 "sync"
 "sync/atomic"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/api/v2"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/runtimehost"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)

type fakeRuntime struct{ r runtimehost.Runtime; starts atomic.Int32 }
func(f *fakeRuntime)Ensure(context.Context,agentengine.Scope)(runtimehost.Runtime,error){f.starts.Add(1);return f.r,nil}
func(f *fakeRuntime)Lookup(context.Context,agentengine.Scope)(runtimehost.Runtime,error){return f.r,nil}
type fakeDialect struct{ loc v2.SessionLocation; streaming bool }
func(f fakeDialect)Verify(context.Context,agentengine.Scope,runtimehost.Runtime)(v2.SessionLocation,bool,error){return f.loc,f.streaming,nil}
type fakeAuth struct{ deny atomic.Bool }
func(f *fakeAuth)Authorize(context.Context,agentengine.Scope,agentengine.Action,string)error{if f.deny.Load(){return agentengine.ErrScope};return nil}
type fakeGuard struct{}
func(fakeGuard)Authorization(context.Context)(string,error){return "Basic fake",nil}
type serverState struct{ mu sync.Mutex; id string; creates int; prompts []map[string]any; lost bool; interrupts int; permission bool; decision string; form bool; answer map[string]json.RawMessage; loseCreate, hideSession, child bool; terminal bool }
func adapterFixture(t *testing.T)(*Adapter,*fakeRuntime,*fakeAuth,*serverState,agentengine.Scope){
 t.Helper();scope:=agentengine.Scope{ProjectID:"p",NativeUUID:"u",OwnerID:"o",WorkspaceID:"w",WorkspaceRoot:t.TempDir(),PolicyGeneration:"1",CredentialGeneration:"1"};state:=&serverState{}
 srv:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  state.mu.Lock();defer state.mu.Unlock();if r.Header.Get("Authorization")!="Basic fake"{t.Error("missing auth");w.WriteHeader(401);return};w.Header().Set("Content-Type","application/json");switch r.URL.Path {
  case "/api/info":fmt.Fprint(w,`{"version":"2.5.1","pid":123,"paths":{"data":"/fake"}}`)
  case "/api/session":if r.Method==http.MethodGet{parent:=r.URL.Query().Get("parentID");if parent==state.id&&!state.terminal{fmt.Fprintf(w,`{"data":[{"id":"ses_child","parentID":%q,"projectID":"native","location":{"directory":%q}}],"cursor":{}}`,state.id,scope.WorkspaceRoot)}else{fmt.Fprint(w,`{"data":[],"cursor":{}}`)};return};var input struct{ID string};if e:=json.NewDecoder(r.Body).Decode(&input);e!=nil{t.Error(e);w.WriteHeader(400);return};state.id=input.ID;state.creates++;if state.loseCreate{c,_,e:=w.(http.Hijacker).Hijack();if e!=nil{t.Error(e);return};c.Close();return};fmt.Fprintf(w,`{"data":{"id":%q}}`,state.id)
  case "/api/session/"+state.id:if state.hideSession{w.WriteHeader(404);return};if state.child{fmt.Fprintf(w,`{"data":{"id":%q,"projectID":"native","parentID":"ses_parent","location":{"directory":%q}}}`,state.id,scope.WorkspaceRoot);return};fmt.Fprintf(w,`{"data":{"id":%q,"projectID":"native","location":{"directory":%q}}}`,state.id,scope.WorkspaceRoot)
  case "/api/session/"+state.id+"/prompt":var p map[string]any;if e:=json.NewDecoder(r.Body).Decode(&p);e!=nil{t.Error(e);w.WriteHeader(400);return};state.prompts=append(state.prompts,p);if state.lost{c,_,e:=w.(http.Hijacker).Hijack();if e!=nil{t.Error(e);return};c.Close();return};fmt.Fprintf(w,`{"data":{"id":%q,"sessionID":%q,"type":"user","delivery":"queue"}}`,p["id"],state.id)
  case "/api/session/"+state.id+"/inbox":if state.terminal{fmt.Fprint(w,`{"data":[]}`);return};fmt.Fprint(w,"{\"data\":[");for i,p:=range state.prompts{if i>0{fmt.Fprint(w,",")};fmt.Fprintf(w,`{"id":%q,"sessionID":%q,"type":"user","delivery":"queue"}`,p["id"],state.id)};fmt.Fprint(w,"]}")
  case "/api/session/active":fmt.Fprint(w,`{"data":{"ses_child":{"type":"running"}}}`)
  case "/api/session/"+state.id+"/message":if state.terminal&&len(state.prompts)>0{fmt.Fprintf(w,`{"data":[{"id":"msg_idle","type":"idle","outcome":"succeeded","time":{"created":30}},{"id":"msg_answer","type":"assistant","time":{"created":20,"completed":25},"content":[{"type":"text","text":"answer"}]},{"id":%q,"type":"user","time":{"created":10}}],"cursor":{}}`,state.prompts[len(state.prompts)-1]["id"]);return};fmt.Fprint(w,`{"data":[{"id":"msg_answer","type":"assistant","content":[{"type":"text","text":"answer"}]}],"cursor":{}}`)
  case "/api/session/"+state.id+"/interrupt":state.interrupts++;fmt.Fprint(w,`{"interrupted":true}`)
  case "/api/session/"+state.id+"/permission":
 if state.permission {fmt.Fprintf(w,`{"data":[{"id":"per_1","sessionID":%q,"action":"read","resources":["fixture"]}]}`,state.id)}else{fmt.Fprint(w,`{"data":[]}`)}
 case "/api/session/"+state.id+"/permission/per_1/reply":
 var d map[string]string;if e:=json.NewDecoder(r.Body).Decode(&d);e!=nil{t.Error(e);w.WriteHeader(400);return};state.decision=d["decision"];state.permission=false;w.WriteHeader(204)
 case "/api/session/"+state.id+"/form":
 if state.form{fmt.Fprintf(w,`{"data":[{"id":"frm_1","sessionID":%q,"title":"Choose","metadata":{"secret":"discard"},"fields":[{"key":"name","type":"string","required":true,"options":[{"value":"yes","label":"Yes"}]}]}]}`,state.id)}else{fmt.Fprint(w,`{"data":[]}`)}
 case "/api/session/"+state.id+"/form/frm_1/reply":
 var d struct{Answer map[string]json.RawMessage};if e:=json.NewDecoder(r.Body).Decode(&d);e!=nil{t.Error(e);w.WriteHeader(400);return};state.answer=d.Answer;state.form=false;w.WriteHeader(204)
 case "/api/event":w.Header().Set("Content-Type","text/event-stream");fmt.Fprintf(w,"data: {\"type\":\"session.text.delta\",\"location\":{\"directory\":%q},\"data\":{\"sessionID\":\"ses_other\"}}\n\ndata: {\"type\":\"session.future\",\"location\":{\"directory\":%q},\"data\":{\"sessionID\":%q,\"secret\":\"discard\"}}\n\n",scope.WorkspaceRoot,scope.WorkspaceRoot,state.id)
  default:if strings.HasPrefix(r.URL.Path,"/api/session/"+state.id+"/message/"){w.WriteHeader(404);return};t.Errorf("unexpected %s",r.URL.Path);w.WriteHeader(404)
  }
 }));t.Cleanup(srv.Close)
 client,e:=v2.NewClient(srv.URL,v2.ExpectedIdentity{Version:"2.5.1",PID:123,Paths:map[string]string{"data":"/fake"}},fakeGuard{});if e!=nil{t.Fatal(e)};key,e:=runtimehost.RuntimeKey(scope);if e!=nil{t.Fatal(e)};runtime:=&fakeRuntime{r:runtimehost.Runtime{Intent:runtimehost.LaunchIntent{Key:key,RuntimeID:"r",Generation:1,Version:"2.5.1"},Client:client}}
 root:=t.TempDir();if e=os.Chmod(root,0700);e!=nil{t.Fatal(e)};journal,e:=operation.Open(root);if e!=nil{t.Fatal(e)};bindRoot:=t.TempDir();if e=os.Chmod(bindRoot,0700);e!=nil{t.Fatal(e)};bindings,e:=agentengine.NewBindingStore(bindRoot);if e!=nil{t.Fatal(e)};auth:=&fakeAuth{};a:=&Adapter{Runtimes:runtime,Dialect:fakeDialect{v2.SessionLocation{ProjectID:"native",Directory:scope.WorkspaceRoot},true},Authz:auth,Bindings:bindings,Operations:journal};return a,runtime,auth,state,scope
}
func TestAdapterDelegatesFreshInputAndRestoresBinding(t *testing.T){a,r,auth,s,scope:=adapterFixture(t);ctx:=context.Background();spec:=agentengine.SessionSpec{Scope:scope,ConversationID:"conv",Title:"fixture"};ref,e:=a.CreateSession(ctx,spec);if e!=nil{t.Fatal(e)};again,e:=a.CreateSession(ctx,spec);if e!=nil||again!=ref||r.starts.Load()!=1{t.Fatal(again,e)};for _,req:=range []agentengine.SubmitRequest{{MessageID:"1",Text:"first"},{MessageID:"2",Text:"second"},{MessageID:"2",Text:"second"}}{receipt,e:=a.Submit(ctx,ref,req);if e!=nil||receipt.Certainty!=agentengine.Accepted{t.Fatal(receipt,e)}};s.mu.Lock();if s.creates!=1||len(s.prompts)!=2||s.prompts[0]["text"]!="first"||s.prompts[1]["text"]!="second"||len(s.prompts[1])!=4{t.Fatal(s.creates,s.prompts)};s.mu.Unlock();snap,e:=a.Snapshot(ctx,ref);if e!=nil||snap.Status!=agentengine.Idle||len(snap.Messages)!=1{t.Fatal(snap,e)};forged:=ref;forged.ExternalID="ses_other";if _,e=a.Snapshot(ctx,forged);!errors.Is(e,agentengine.ErrScope){t.Fatal(e)};auth.deny.Store(true);if _,e=a.Submit(ctx,ref,agentengine.SubmitRequest{MessageID:"3",Text:"third"});!errors.Is(e,agentengine.ErrScope){t.Fatal(e)};auth.deny.Store(false);if e=a.Interrupt(ctx,ref);e!=nil{t.Fatal(e)};s.mu.Lock();defer s.mu.Unlock();if s.interrupts!=1||len(s.prompts)!=2{t.Fatal("unexpected dispatch")}}
func TestAdapterLostSubmitBlocksReplayAndNext(t *testing.T){a,_,_,s,scope:=adapterFixture(t);ctx:=context.Background();ref,e:=a.CreateSession(ctx,agentengine.SessionSpec{Scope:scope,ConversationID:"conv"});if e!=nil{t.Fatal(e)};s.mu.Lock();s.lost=true;s.mu.Unlock();for _,id:=range []string{"1","1","2"}{if _,e=a.Submit(ctx,ref,agentengine.SubmitRequest{MessageID:id,Text:"edit"});!errors.Is(e,operation.ErrUnknown){t.Fatal(e)}};s.mu.Lock();defer s.mu.Unlock();if len(s.prompts)!=1{t.Fatal(s.prompts)}}
func TestAdapterSSEFiltersSessionAndRequiresSnapshot(t *testing.T){a,_,_,_,scope:=adapterFixture(t);ctx:=context.Background();ref,e:=a.CreateSession(ctx,agentengine.SessionSpec{Scope:scope,ConversationID:"conv"});if e!=nil{t.Fatal(e)};sub,e:=a.Subscribe(ctx,ref,"");if e!=nil{t.Fatal(e)};defer sub.Close();n:=0;for ev:=range sub.Events{n++;if ev.Kind!="snapshot_required"||ev.SessionID!=ref.ExternalID||ev.Projection!=nil||ev.Cursor!=""||strings.Contains(fmt.Sprint(ev),"discard"){t.Fatal(ev)}};if n!=1{t.Fatal(n)};if e=<-sub.Errors;e==nil{t.Fatal("disconnect missing")};if _,e=a.Subscribe(ctx,ref,"not-a-replay-cursor");!errors.Is(e,agentengine.ErrUnsupported){t.Fatal(e)}}

func TestAdapterReconcileAcceptedWithoutReplay(t *testing.T){a,_,_,s,scope:=adapterFixture(t);ctx:=context.Background();ref,e:=a.CreateSession(ctx,agentengine.SessionSpec{Scope:scope,ConversationID:"conv"});if e!=nil{t.Fatal(e)};s.mu.Lock();s.lost=true;s.mu.Unlock();req:=agentengine.SubmitRequest{MessageID:"1",Text:"edit"};if _,e=a.Submit(ctx,ref,req);!errors.Is(e,operation.ErrUnknown){t.Fatal(e)};snap,e:=a.Snapshot(ctx,ref);if e!=nil||snap.Status!=agentengine.OutcomeUnknown{t.Fatal(snap,e)};receipt,e:=a.ReconcileSubmit(ctx,ref,"1");if e!=nil||receipt.Certainty!=agentengine.Accepted{t.Fatal(receipt,e)};if r,e:=a.Submit(ctx,ref,req);e!=nil||r!=receipt{t.Fatal(r,e)};s.mu.Lock();defer s.mu.Unlock();if len(s.prompts)!=1{t.Fatal(s.prompts)}}

func TestAdapterRecoverLostCreateWithoutReplay(t *testing.T){a,_,_,s,scope:=adapterFixture(t);ctx:=context.Background();s.mu.Lock();s.loseCreate=true;s.hideSession=true;s.mu.Unlock();spec:=agentengine.SessionSpec{Scope:scope,ConversationID:"conv",Title:"fixture"};if _,e:=a.CreateSession(ctx,spec);!errors.Is(e,operation.ErrUnknown){t.Fatal(e)};if _,e:=a.Bindings.Get(scope,"conv");!errors.Is(e,os.ErrNotExist){t.Fatal(e)};s.mu.Lock();s.hideSession=false;s.child=true;s.mu.Unlock();if _,e:=a.CreateSession(ctx,spec);!errors.Is(e,operation.ErrUnknown){t.Fatal(e)};s.mu.Lock();s.child=false;s.mu.Unlock();wrong:=spec;wrong.Title="changed";if _,e:=a.CreateSession(ctx,wrong);!errors.Is(e,agentengine.ErrConflict){t.Fatal(e)};ref,e:=a.CreateSession(ctx,spec);if e!=nil{t.Fatal(e)};b,e:=a.Bindings.Get(scope,"conv");if e!=nil||b.Ref!=ref{t.Fatal(b,e)};s.mu.Lock();defer s.mu.Unlock();if s.creates!=1||ref.ExternalID!=s.id{t.Fatal(s.creates,ref)}}

func TestAdapterFreshMessageReadinessNeverDispatchesOrClearsUnknown(t *testing.T){
 a,rt,auth,state,scope:=adapterFixture(t);ctx:=context.Background()
 ref,e:=a.CreateSession(ctx,agentengine.SessionSpec{Scope:scope,ConversationID:"conv",Title:"fixture"});if e!=nil{t.Fatal(e)}
 if e=a.CheckFreshMessage(ctx,ref);e!=nil{t.Fatal(e)}
 digest,e:=operation.Digest("fixture-selection");if e!=nil{t.Fatal(e)}
 if _,e=a.Operations.Do(ctx,scope,ref.ConversationID,"selection:op","session.selection",digest,func()(agentengine.SubmitReceipt,error){return agentengine.SubmitReceipt{Certainty:agentengine.Unknown},operation.ErrUnknown});!errors.Is(e,operation.ErrUnknown){t.Fatal(e)}
 if e=a.CheckFreshMessage(ctx,ref);!errors.Is(e,operation.ErrUnknown){t.Fatal(e)}
 record,pending,e:=a.Operations.Pending(scope,ref.ConversationID);if e!=nil||!pending||record.ID!="selection:op"{t.Fatal(record,pending,e)}
 auth.deny.Store(true);if e=a.CheckFreshMessage(ctx,ref);!errors.Is(e,agentengine.ErrScope){t.Fatal(e)}
 state.mu.Lock();defer state.mu.Unlock();if state.creates!=1||len(state.prompts)!=0||rt.starts.Load()!=1{t.Fatal("readiness dispatched")}
}

type receiptSelectionPolicy struct{}
func(receiptSelectionPolicy) VerifySelection(context.Context,agentengine.Scope,runtimehost.Runtime)error{return nil}
func(receiptSelectionPolicy) AuthorizeSelection(context.Context,agentengine.Scope,string,agentengine.ModelRef,string)error{return nil}
func(receiptSelectionPolicy) SelectionOptions(context.Context,agentengine.Scope,string)(agentengine.SelectionOptions,error){return agentengine.SelectionOptions{Agents:[]string{"plan"}},nil}
func TestAdapterSelectionReceiptReadOnlyAndUnknownStaysFenced(t *testing.T){
 a,_,auth,state,scope:=adapterFixture(t);a.Selection=receiptSelectionPolicy{};ctx:=context.Background()
 ref,e:=a.CreateSession(ctx,agentengine.SessionSpec{Scope:scope,ConversationID:"conv"});if e!=nil{t.Fatal(e)}
 // Existing durable receipts are the only proof; the fixture has no native
 // mutation or selection read-back route, so any accidental call fails.
 for _,tc:=range []struct{id string;certainty agentengine.Certainty}{{"accepted",agentengine.Accepted},{"rejected",agentengine.NotAccepted},{"unknown",agentengine.Unknown}}{
  digest,e:=operation.Digest(agentengine.SelectionChange{OperationID:tc.id,Agent:"plan"});if e!=nil{t.Fatal(e)}
  _,e=a.Operations.Do(ctx,scope,"conv","selection:"+tc.id,"session.selection",digest,func()(agentengine.SubmitReceipt,error){return agentengine.SubmitReceipt{Certainty:tc.certainty},nil})
  if tc.certainty==agentengine.Unknown{if !errors.Is(e,operation.ErrUnknown){t.Fatal(e)}}else if e!=nil{t.Fatal(e)}
  if v,e:=a.ReadSelectionReceipt(ctx,ref,tc.id);e!=nil||v!=tc.certainty{t.Fatal(v,e)}
 }
 options,e:=a.SelectionOptions(ctx,ref);if e!=nil||!options.PendingSelection||options.PendingOperationID!="unknown"||!options.ReceiptSupported{t.Fatal(options,e)}
 if _,e=a.ReadSelectionReceipt(ctx,ref,"unrecorded");e==nil{t.Fatal("absence was inferred as receipt")}
 if e=a.CheckFreshMessage(ctx,ref);!errors.Is(e,operation.ErrUnknown){t.Fatal(e)}
 forged:=ref;forged.ExternalID="other";if _,e=a.ReadSelectionReceipt(ctx,forged,"accepted");e==nil{t.Fatal("wrong native root accepted")}
 auth.deny.Store(true);if _,e=a.ReadSelectionReceipt(ctx,ref,"accepted");e==nil{t.Fatal("revoked scope accepted")};auth.deny.Store(false)
 state.mu.Lock();defer state.mu.Unlock();if len(state.prompts)!=0{t.Fatal("prompt replay")}
}

func TestAdapterCreationReceiptDoesNotCreateOrStart(t *testing.T){
 a,r,auth,s,scope:=adapterFixture(t);ctx:=context.Background();spec:=agentengine.SessionSpec{Scope:scope,ConversationID:"conv",Title:"fixture"}
 if _,certainty,e:=a.ReconcileCreation(ctx,spec);!errors.Is(e,operation.ErrUnknown)||certainty!=agentengine.Unknown{t.Fatal(certainty,e)}
 if r.starts.Load()!=0||s.creates!=0{t.Fatal("receipt lookup dispatched creation")}
 s.mu.Lock();s.loseCreate=true;s.hideSession=true;s.mu.Unlock()
 if _,e:=a.CreateSession(ctx,spec);!errors.Is(e,operation.ErrUnknown){t.Fatal(e)}
 if _,certainty,e:=a.ReconcileCreation(ctx,spec);!errors.Is(e,operation.ErrUnknown)||certainty!=agentengine.Unknown{t.Fatal(certainty,e)}
 s.mu.Lock();s.hideSession=false;s.child=true;s.mu.Unlock()
 if _,certainty,e:=a.ReconcileCreation(ctx,spec);!errors.Is(e,operation.ErrUnknown)||certainty!=agentengine.Unknown{t.Fatal(certainty,e)}
 s.mu.Lock();s.child=false;s.mu.Unlock()
 wrong:=spec;wrong.Title="different"
 if _,_,e:=a.ReconcileCreation(ctx,wrong);!errors.Is(e,agentengine.ErrConflict){t.Fatal(e)}
 auth.deny.Store(true);if _,_,e:=a.ReconcileCreation(ctx,spec);!errors.Is(e,agentengine.ErrScope){t.Fatal(e)};auth.deny.Store(false)
 ref,certainty,e:=a.ReconcileCreation(ctx,spec);if e!=nil||certainty!=agentengine.Accepted{t.Fatal(ref,certainty,e)}
 if b,e:=a.Bindings.Get(scope,"conv");e!=nil||b.Ref!=ref{t.Fatal(b,e)}
 if again,certainty,e:=a.ReconcileCreation(ctx,spec);e!=nil||certainty!=agentengine.Accepted||again!=ref{t.Fatal(again,certainty,e)}
 if _,_,e:=a.ReconcileCreation(ctx,wrong);!errors.Is(e,agentengine.ErrConflict){t.Fatal(e)}
 s.mu.Lock();defer s.mu.Unlock();if r.starts.Load()!=1||s.creates!=1||len(s.prompts)!=0{t.Fatal(r.starts.Load(),s.creates,s.prompts)}
}
func TestAdapterCreationReceiptExplicitDurableRejection(t *testing.T){
 a,r,_,s,scope:=adapterFixture(t);ctx:=context.Background();spec:=agentengine.SessionSpec{Scope:scope,ConversationID:"conv",Title:"fixture"}
 nativeID,e:=operation.Digest([]string{r.r.Intent.Key,spec.ConversationID});if e!=nil{t.Fatal(e)}
 ref:=agentengine.SessionRef{Engine:agentengine.OpenCodeEngine,ExternalID:"ses_"+nativeID,RuntimeID:r.r.Intent.RuntimeID,RuntimeGeneration:r.r.Intent.Generation,Scope:scope,ConversationID:spec.ConversationID}
 digest,e:=operation.Digest(struct{Spec agentengine.SessionSpec; Ref agentengine.SessionRef}{spec,ref});if e!=nil{t.Fatal(e)}
 if _,e=a.Operations.Do(ctx,scope,spec.ConversationID,"create","session.create",digest,func()(agentengine.SubmitReceipt,error){return agentengine.SubmitReceipt{Certainty:agentengine.NotAccepted},nil});e!=nil{t.Fatal(e)}
 got,certainty,e:=a.ReconcileCreation(ctx,spec);if e!=nil||certainty!=agentengine.NotAccepted||got!=(agentengine.SessionRef{}){t.Fatal(got,certainty,e)}
 if r.starts.Load()!=0||s.creates!=0{t.Fatal("rejection dispatched native creation")}
}
