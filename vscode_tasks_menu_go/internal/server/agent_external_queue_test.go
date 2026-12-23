package server

import(
 "context"
 "errors"
 "os"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
)

func TestExternalRunQueueDurableFIFOAndNoReplay(t *testing.T){
 ctx:=context.Background();root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 auth:=&externalCatalogAuth{};proof:=&gateProof{terminal:true}
 g,e:=OpenExternalRunGate(ctx,root,auth,proof);if e!=nil{t.Fatal(e)}
 // Test-only cleanup also simulates kernel holds disappearing on crash.
 defer func(){if !g.closed{for _,h:=range g.holds{h.release()};g.unlockLedger()}}()
 work:=t.TempDir();ref:=gateRef(work,"one");other:=gateRef(work,"two")
 engine:=&externalGateEngine{unknown:true};registry:=agentengine.NewRegistry()
 if e=registry.Register(engine);e!=nil{t.Fatal(e)};if e=registry.Enable(engine.ID(),true);e!=nil{t.Fatal(e)}
 bindingRoot:=t.TempDir();if e=os.Chmod(bindingRoot,0700);e!=nil{t.Fatal(e)}
 bindings,e:=agentengine.NewBindingStore(bindingRoot);if e!=nil{t.Fatal(e)}
 for _,r:=range []agentengine.SessionRef{ref,other}{if e=bindings.Create(r.Scope,agentengine.Binding{SchemaVersion:1,ConversationID:r.ConversationID,Ref:r});e!=nil{t.Fatal(e)}}
 first:=agentengine.SubmitRequest{MessageID:"first",Text:"PRIVATE_FIRST"}
 second:=agentengine.SubmitRequest{MessageID:"second",Text:"PRIVATE_SECOND"}
 third:=agentengine.SubmitRequest{MessageID:"third",Text:"PRIVATE_CANCELLED"}
 one,e:=g.Enqueue(ctx,engine,ref,first);if e!=nil||one.State!="queued"{t.Fatal(one,e)}
 if same,e:=g.Enqueue(ctx,engine,ref,first);e!=nil||!sameExternalQueuedAdmission(same,one){t.Fatal(same,e)}
 changed:=first;changed.Text="changed";if _,e=g.Enqueue(ctx,engine,ref,changed);!errors.Is(e,agentengine.ErrConflict){t.Fatal(e)}
 two,e:=g.Enqueue(ctx,engine,other,second);if e!=nil||two.Sequence<=one.Sequence{t.Fatal(two,e)}
 if _,e=g.Enqueue(ctx,engine,ref,third);e!=nil{t.Fatal(e)}
 if _,e=g.CancelQueued(ctx,other,third.MessageID);!errors.Is(e,agentengine.ErrScope){t.Fatal(e)}
 if v,e:=g.CancelQueued(ctx,ref,third.MessageID);e!=nil||v.State!="cancelled"{t.Fatal(v,e)}
 if got,e:=g.QueuedMessages(ctx,other);e!=nil||len(got)!=1||!sameExternalQueuedAdmission(got[0],two){t.Fatal(got,e)}
 if _,e=g.Submit(ctx,engine,ref,agentengine.SubmitRequest{MessageID:"bypass",Text:"new"});!errors.Is(e,errExternalRunBusy)||engine.calls!=0{t.Fatal(e,engine.calls)}
 if e=g.Close();e!=nil{t.Fatal(e)}
 g,e=OpenExternalRunGate(ctx,root,auth,proof);if e!=nil{t.Fatal(e)}
 if e=g.DispatchQueued(ctx,registry,bindings);e!=nil||engine.calls!=1{t.Fatal(e,engine.calls)}
 if got,e:=g.QueuedMessages(ctx,ref);e!=nil||len(got)!=2||got[0].State!="outcome_unknown"||got[1].State!="cancelled"{t.Fatal(got,e)}
 if _,e=g.CancelQueued(ctx,ref,first.MessageID);!errors.Is(e,agentengine.ErrConflict){t.Fatal(e)}
 raw,e:=os.ReadFile(root+"/primary-runs.json");if e!=nil||strings.Contains(string(raw),"PRIVATE_FIRST")||strings.Contains(string(raw),"PRIVATE_CANCELLED")||!strings.Contains(string(raw),"PRIVATE_SECOND"){t.Fatal("unsent payload lifetime",e)}
 // An unknown receipt reserves the workspace across reload and fences the
 // next user message. The durable queue must not re-dispatch the first.
 for _,h:=range g.holds{h.release()};g.unlockLedger();g.closed=true
 g,e=OpenExternalRunGate(ctx,root,auth,proof);if e!=nil{t.Fatal(e)}
 if e=g.DispatchQueued(ctx,registry,bindings);e!=nil||engine.calls!=1{t.Fatal(e,engine.calls)}
 if _,e=g.Reconcile(ctx,engine,ref,first.MessageID);e!=nil{t.Fatal(e)}
 if e=g.ReconcileTerminals(ctx);e!=nil{t.Fatal(e)}
 engine.unknown=false
 if e=g.DispatchQueued(ctx,registry,bindings);e!=nil||engine.calls!=2{t.Fatal(e,engine.calls)}
 if e=g.ReconcileTerminals(ctx);e!=nil{t.Fatal(e)}
 if got,e:=g.QueuedMessages(ctx,other);e!=nil||len(got)!=1||got[0].State!="settled"{t.Fatal(got,e)}
 if e=g.DispatchQueued(ctx,registry,bindings);e!=nil||engine.calls!=2{t.Fatal(e,engine.calls)}
 raw,e=os.ReadFile(root+"/primary-runs.json");if e!=nil||strings.Contains(string(raw),"PRIVATE_"){t.Fatal("dispatched payload retained",e)}
 if e=g.Close();e!=nil{t.Fatal(e)}
}
func TestExternalRunQueueRequiresLiveBindingAndEnabledEngine(t *testing.T){
 ctx:=context.Background();root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 g,e:=OpenExternalRunGate(ctx,root,&externalCatalogAuth{},&gateProof{terminal:true});if e!=nil{t.Fatal(e)}
 defer g.Close()
 ref:=gateRef(t.TempDir(),"one");engine:=&externalGateEngine{};registry:=agentengine.NewRegistry()
 if e=registry.Register(engine);e!=nil{t.Fatal(e)}
 bindingRoot:=t.TempDir();if e=os.Chmod(bindingRoot,0700);e!=nil{t.Fatal(e)}
 bindings,e:=agentengine.NewBindingStore(bindingRoot);if e!=nil{t.Fatal(e)}
 req:=agentengine.SubmitRequest{MessageID:"m",Text:"fresh"}
 if _,e=g.Enqueue(ctx,engine,ref,req);e!=nil{t.Fatal(e)}
 if e=g.DispatchQueued(ctx,registry,bindings);e!=nil||engine.calls!=0{t.Fatal(e,engine.calls)}
 if e=registry.Enable(engine.ID(),true);e!=nil{t.Fatal(e)}
 if e=g.DispatchQueued(ctx,registry,bindings);e!=nil||engine.calls!=0{t.Fatal(e,engine.calls)}
 if got,e:=g.QueuedMessages(ctx,ref);e!=nil||len(got)!=1||got[0].State!="queued"{t.Fatal(got,e)}
 if _,e=g.CancelQueued(ctx,ref,"m");e!=nil{t.Fatal(e)}
}

func TestExternalRunQueueStopPauseSurvivesRestart(t *testing.T){
 ctx:=context.Background();root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 auth:=&externalCatalogAuth{};proof:=&gateProof{terminal:true}
 g,e:=OpenExternalRunGate(ctx,root,auth,proof);if e!=nil{t.Fatal(e)}
 defer func(){if !g.closed{for _,h:=range g.holds{h.release()};g.unlockLedger()}}()
 ref:=gateRef(t.TempDir(),"one");engine:=&externalGateEngine{};registry:=agentengine.NewRegistry()
 if e=registry.Register(engine);e!=nil{t.Fatal(e)};if e=registry.Enable(engine.ID(),true);e!=nil{t.Fatal(e)}
 bindingRoot:=t.TempDir();if e=os.Chmod(bindingRoot,0700);e!=nil{t.Fatal(e)}
 bindings,e:=agentengine.NewBindingStore(bindingRoot);if e!=nil{t.Fatal(e)}
 if e=bindings.Create(ref.Scope,agentengine.Binding{SchemaVersion:1,ConversationID:ref.ConversationID,Ref:ref});e!=nil{t.Fatal(e)}
 if _,e=g.Submit(ctx,engine,ref,agentengine.SubmitRequest{MessageID:"active",Text:"fresh"});e!=nil{t.Fatal(e)}
 if _,e=g.Enqueue(ctx,engine,ref,agentengine.SubmitRequest{MessageID:"waiting",Text:"queued"});e!=nil{t.Fatal(e)}
 release,e:=g.BeginControl(ctx,engine,ref,agentengine.ActionInterrupt);if e!=nil{t.Fatal(e)}
 if e=g.SetQueuePaused(ctx,ref,false);!errors.Is(e,errExternalRunBusy){release();t.Fatal(e)}
 release()
 if e=g.Settle(ctx,ref,"active");e!=nil{t.Fatal(e)}
 if e=g.Close();e!=nil{t.Fatal(e)}
 g,e=OpenExternalRunGate(ctx,root,auth,proof);if e!=nil{t.Fatal(e)}
 if paused,e:=g.QueuePaused(ctx,ref);e!=nil||!paused{t.Fatal(paused,e)}
 if got,e:=g.QueuedMessages(ctx,ref);e!=nil||len(got)!=1||got[0].State!="paused"{t.Fatal(got,e)}
 if e=g.DispatchQueued(ctx,registry,bindings);e!=nil||engine.calls!=1{t.Fatal(e,engine.calls)}
 if _,e=g.Submit(ctx,engine,ref,agentengine.SubmitRequest{MessageID:"bypass",Text:"fresh"});!errors.Is(e,errExternalRunBusy){t.Fatal(e)}
 if e=g.SetQueuePaused(ctx,ref,false);e!=nil{t.Fatal(e)}
 engine.unknown=true
 if e=g.DispatchQueued(ctx,registry,bindings);e!=nil||engine.calls!=2{t.Fatal(e,engine.calls)}
 if e=g.ReconcileUnknownSubmissions(ctx,registry,bindings);e!=nil||engine.calls!=2{t.Fatal(e,engine.calls)}
 if e=g.ReconcileTerminals(ctx);e!=nil{t.Fatal(e)}
 if got,e:=g.QueuedMessages(ctx,ref);e!=nil||len(got)!=1||got[0].State!="settled"{t.Fatal(got,e)}
 if e=g.Close();e!=nil{t.Fatal(e)}
}

type readinessGateEngine struct{externalGateEngine; blocked bool;checks int}
func(e *readinessGateEngine) CheckFreshMessage(context.Context,agentengine.SessionRef)error{e.checks++;if e.blocked{return agentengine.ErrConflict};return nil}
func TestExternalRunQueueWaitsForReadOnlyReadiness(t *testing.T){
 ctx:=context.Background();root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 g,e:=OpenExternalRunGate(ctx,root,&externalCatalogAuth{},&gateProof{terminal:true});if e!=nil{t.Fatal(e)}
 defer func(){if !g.closed{for _,h:=range g.holds{h.release()};g.unlockLedger()}}()
 ref:=gateRef(t.TempDir(),"one");engine:=&readinessGateEngine{blocked:true};registry:=agentengine.NewRegistry()
 if e=registry.Register(engine);e!=nil{t.Fatal(e)};if e=registry.Enable(engine.ID(),true);e!=nil{t.Fatal(e)}
 bindingRoot:=t.TempDir();if e=os.Chmod(bindingRoot,0700);e!=nil{t.Fatal(e)}
 bindings,e:=agentengine.NewBindingStore(bindingRoot);if e!=nil{t.Fatal(e)}
 if e=bindings.Create(ref.Scope,agentengine.Binding{SchemaVersion:1,ConversationID:ref.ConversationID,Ref:ref});e!=nil{t.Fatal(e)}
 if _,e=g.Enqueue(ctx,engine,ref,agentengine.SubmitRequest{MessageID:"m",Text:"PENDING_INPUT"});e!=nil{t.Fatal(e)}
 if e=g.DispatchQueued(ctx,registry,bindings);e!=nil||engine.calls!=0||engine.checks!=1{t.Fatal(e,engine.calls,engine.checks)}
 if got,e:=g.QueuedMessages(ctx,ref);e!=nil||len(got)!=1||got[0].State!="queued"{t.Fatal(got,e)}
 raw,e:=os.ReadFile(root+"/primary-runs.json");if e!=nil||!strings.Contains(string(raw),"PENDING_INPUT"){t.Fatal("waiting payload lost",e)}
 engine.blocked=false
 if e=g.DispatchQueued(ctx,registry,bindings);e!=nil||engine.calls!=1||engine.checks!=2{t.Fatal(e,engine.calls,engine.checks)}
 if e=g.ReconcileTerminals(ctx);e!=nil{t.Fatal(e)}
 if e=g.Close();e!=nil{t.Fatal(e)}
}

type rejectedQueueEngine struct{externalGateEngine; reject bool; got agentengine.SubmitRequest}
func(e *rejectedQueueEngine) Submit(ctx context.Context,ref agentengine.SessionRef,req agentengine.SubmitRequest)(agentengine.SubmitReceipt,error){
 e.got=req
 if e.reject{e.calls++;return agentengine.SubmitReceipt{Certainty:agentengine.NotAccepted},agentengine.ErrConflict}
 return e.externalGateEngine.Submit(ctx,ref,req)
}
func TestExternalRunQueueExplicitRetryAfterPositiveRejection(t *testing.T){
 ctx:=context.Background();root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 auth:=&externalCatalogAuth{};proof:=&gateProof{terminal:true}
 g,e:=OpenExternalRunGate(ctx,root,auth,proof);if e!=nil{t.Fatal(e)}
 defer func(){if !g.closed{for _,h:=range g.holds{h.release()};g.unlockLedger()}}()
 ref:=gateRef(t.TempDir(),"one");engine:=&rejectedQueueEngine{reject:true};registry:=agentengine.NewRegistry()
 if e=registry.Register(engine);e!=nil{t.Fatal(e)};if e=registry.Enable(engine.ID(),true);e!=nil{t.Fatal(e)}
 bindingRoot:=t.TempDir();if e=os.Chmod(bindingRoot,0700);e!=nil{t.Fatal(e)}
 bindings,e:=agentengine.NewBindingStore(bindingRoot);if e!=nil{t.Fatal(e)}
 if e=bindings.Create(ref.Scope,agentengine.Binding{SchemaVersion:1,ConversationID:ref.ConversationID,Ref:ref});e!=nil{t.Fatal(e)}
 req:=agentengine.SubmitRequest{MessageID:"first",Text:"REJECTED_PRIVATE_INPUT"}
 if _,e=g.Enqueue(ctx,engine,ref,req);e!=nil{t.Fatal(e)}
 if e=g.DispatchQueued(ctx,registry,bindings);e!=nil||engine.calls!=1{t.Fatal(e,engine.calls)}
 if e=g.DispatchQueued(ctx,registry,bindings);e!=nil||engine.calls!=1{t.Fatal("automatic retry",e,engine.calls)}
 items,e:=g.QueuedMessages(ctx,ref);if e!=nil||len(items)!=1||items[0].State!="not_accepted"||!items[0].RetryAvailable{t.Fatal(items,e)}
 if e=g.Close();e!=nil{t.Fatal(e)}
 g,e=OpenExternalRunGate(ctx,root,auth,proof);if e!=nil{t.Fatal(e)}
 if _,e=g.RetryRejected(ctx,engine,gateRef(ref.Scope.WorkspaceRoot,"other"),"first","new");e==nil{t.Fatal("cross-root retry")}
 if e=g.SetQueuePaused(ctx,ref,true);e!=nil{t.Fatal(e)}
 replacement,e:=g.RetryRejected(ctx,engine,ref,"first","second");if e!=nil||replacement.State!="paused"||replacement.Sequence<=items[0].Sequence{t.Fatal(replacement,e)}
 if same,e:=g.RetryRejected(ctx,engine,ref,"first","second");e!=nil||!sameExternalQueuedAdmission(same,replacement){t.Fatal(same,e)}
 if _,e=g.RetryRejected(ctx,engine,ref,"first","duplicate");!errors.Is(e,agentengine.ErrConflict){t.Fatal(e)}
 if _,e=g.DiscardRejected(ctx,ref,"first");!errors.Is(e,agentengine.ErrConflict){t.Fatal(e)}
 if e=g.Close();e!=nil{t.Fatal(e)}
 g,e=OpenExternalRunGate(ctx,root,auth,proof);if e!=nil{t.Fatal(e)}
 items,e=g.QueuedMessages(ctx,ref);if e!=nil||len(items)!=2||items[0].RetryAvailable||items[0].RetriedAs!="second"{t.Fatal(items,e)}
 if e=g.DispatchQueued(ctx,registry,bindings);e!=nil||engine.calls!=1{t.Fatal(e,engine.calls)}
 if e=g.SetQueuePaused(ctx,ref,false);e!=nil{t.Fatal(e)}
 if e=g.DispatchQueued(ctx,registry,bindings);e!=nil||engine.calls!=2||engine.got.MessageID!="second"||engine.got.Text!=req.Text{t.Fatal(e,engine.calls,engine.got)}
 if v,e:=g.DiscardRejected(ctx,ref,"second");e!=nil||v.RetryAvailable||v.State!="not_accepted"{t.Fatal(v,e)}
 if _,e=g.RetryRejected(ctx,engine,ref,"second","third");!errors.Is(e,agentengine.ErrConflict){t.Fatal(e)}
 raw,e:=os.ReadFile(root+"/primary-runs.json");if e!=nil||strings.Contains(string(raw),req.Text){t.Fatal("discard retained text",e)}
 engine.reject=false;engine.unknown=true
 if _,e=g.Enqueue(ctx,engine,ref,agentengine.SubmitRequest{MessageID:"ambiguous",Text:"UNKNOWN_PRIVATE"});e!=nil{t.Fatal(e)}
 if e=g.DispatchQueued(ctx,registry,bindings);e!=nil||engine.calls!=3{t.Fatal(e,engine.calls)}
 if _,e=g.RetryRejected(ctx,engine,ref,"ambiguous","unsafe");!errors.Is(e,agentengine.ErrConflict){t.Fatal(e)}
 raw,e=os.ReadFile(root+"/primary-runs.json");if e!=nil||strings.Contains(string(raw),"UNKNOWN_PRIVATE"){t.Fatal("unknown payload retained",e)}
 if _,e=g.Reconcile(ctx,engine,ref,"ambiguous");e!=nil{t.Fatal(e)}
 if e=g.ReconcileTerminals(ctx);e!=nil{t.Fatal(e)}
 if e=g.Close();e!=nil{t.Fatal(e)}
}

// Elapsed observations may change between idempotent lookups; the stable
// queue identity/state/lineage still must compare exactly.
func sameExternalQueuedAdmission(a,b agentengine.QueuedMessageView)bool{
 a.WaitSeconds=nil;a.ReservationSeconds=nil;b.WaitSeconds=nil;b.ReservationSeconds=nil
 return a==b
}
