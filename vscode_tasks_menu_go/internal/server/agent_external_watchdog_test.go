package server

import (
 "context"
 "errors"
 "os"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)

func TestExternalRunWatchdogWaitsForObservableInactivity(t *testing.T){
 ctx:=context.Background();root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 auth:=&externalCatalogAuth{};proof:=&gateProof{};g,e:=OpenExternalRunGate(ctx,root,auth,proof);if e!=nil{t.Fatal(e)}
 defer func(){if !g.closed{for _,h:=range g.holds{h.release()};g.unlockLedger()}}()
 g.inactivityTimeout=30*time.Second
 ref:=gateRef(t.TempDir(),"one");engine:=&externalGateEngine{}
 if r,e:=g.Submit(ctx,engine,ref,agentengine.SubmitRequest{MessageID:"m",Text:"fresh"});e!=nil||r.Certainty!=agentengine.Accepted{t.Fatal(r,e)}
 key,e:=externalRunKey(ref,"m");if e!=nil{t.Fatal(e)}
 now:=time.Now()
 step:=func(offset time.Duration,status agentengine.Status,text string){
  t.Helper();s,e:=externalProgressOf(agentengine.Snapshot{Status:status,Messages:[]agentengine.Projection{{Text:text}}});if e!=nil{t.Fatal(e)}
  g.mu.Lock();defer g.mu.Unlock();if e=g.applyExternalProgressLocked(key,g.records[key],g.holds[key],s,now.Add(offset));e!=nil{t.Fatal(e)}
 }
 step(0,agentengine.Running,"first")
 step(20*time.Second,agentengine.Running,"progress")
 step(40*time.Second,agentengine.WaitingPermission,"progress")
 step(80*time.Second,agentengine.WaitingPermission,"progress")
 step(90*time.Second,agentengine.RetryingNative,"progress")
 step(130*time.Second,agentengine.RetryingNative,"progress")
 step(140*time.Second,agentengine.Running,"progress")
 step(290*time.Second,agentengine.Running,"progress") // gap > 2 min: unknown interval
 step(310*time.Second,agentengine.Running,"progress")
 if view,e:=g.ActiveRun(ctx,ref);e!=nil||view==nil||view.InactivityDetectedAt!=0{t.Fatal(view,e)}
 if paused,e:=g.QueuePaused(ctx,ref);e!=nil||paused{t.Fatal(paused,e)}
 step(320*time.Second,agentengine.Running,"progress")
 view,e:=g.ActiveRun(ctx,ref);if e!=nil||view==nil||view.InactivityDetectedAt==0||view.ProgressState!="running"||view.Certainty!=agentengine.Accepted{t.Fatal(view,e)}
 if paused,e:=g.QueuePaused(ctx,ref);e!=nil||!paused{t.Fatal(paused,e)}
 if e=g.SetQueuePaused(ctx,ref,false);!errors.Is(e,errExternalRunBusy){t.Fatal("resume before settlement",e)}
 if e=g.Settle(ctx,ref,"m");!errors.Is(e,operation.ErrUnknown){t.Fatal("timeout released reservation",e)}
 if engine.calls!=1{t.Fatal("timeout dispatched native work",engine.calls)}
 if e=g.Close();!errors.Is(e,operation.ErrUnknown){t.Fatal(e)}
 // Simulate process exit. Durable pause and receipt survive, no progress
 // digest/clock is recovered as if the disconnected interval were observed.
 for _,h:=range g.holds{h.release()};g.unlockLedger();g.closed=true
 g,e=OpenExternalRunGate(ctx,root,auth,proof);if e!=nil{t.Fatal(e)}
 restored,e:=g.ActiveRun(ctx,ref);if e!=nil||restored==nil||restored.InactivityDetectedAt!=view.InactivityDetectedAt||restored.ProgressState!="unobserved"{t.Fatal(restored,e)}
 if e=g.SetQueuePaused(ctx,ref,false);!errors.Is(e,errExternalRunBusy){t.Fatal(e)}
 proof.terminal=true;if e=g.Settle(ctx,ref,"m");e!=nil{t.Fatal(e)}
 if paused,e:=g.QueuePaused(ctx,ref);e!=nil||!paused{t.Fatal("timeout auto-unpaused",paused,e)}
 if e=g.SetQueuePaused(ctx,ref,false);e!=nil{t.Fatal(e)}
 if e=g.Close();e!=nil{t.Fatal(e)}
}

func TestExternalRunWatchdogClassifiesInteractionChildAndConfig(t *testing.T){
 for _,tc:=range []struct{snapshot agentengine.Snapshot;state string}{
  {agentengine.Snapshot{Status:agentengine.Running,Pending:[]agentengine.Interaction{{Kind:"form"}}},"waiting_user"},
  {agentengine.Snapshot{Status:agentengine.Running,Pending:[]agentengine.Interaction{{Kind:"permission"}}},"waiting_permission"},
  {agentengine.Snapshot{Status:agentengine.Running,Pending:[]agentengine.Interaction{{Kind:"future"}}},"waiting_interaction"},
  {agentengine.Snapshot{Status:agentengine.Running,Children:[]agentengine.ChildSession{{Status:agentengine.RetryingNative}}},"child_retrying_native"},
  {agentengine.Snapshot{Status:agentengine.OutcomeUnknown},"outcome_unknown"},
  {agentengine.Snapshot{Status:"future"},"observation_unavailable"},
 }{got,e:=externalProgressOf(tc.snapshot);if e!=nil||got.state!=tc.state||got.digest!=""{t.Fatal(tc,got,e)}}
 if got,e:=externalInactivityDuration(0);e!=nil||got!=600*time.Second{t.Fatal(got,e)}
 if got,e:=externalInactivityDuration(90);e!=nil||got!=90*time.Second{t.Fatal(got,e)}
 for _,seconds:=range []int64{-1,29,86401}{if _,e:=externalInactivityDuration(seconds);e==nil{t.Fatal("invalid interval",seconds)}}
}

type watchdogFixtureEngine struct{externalGateEngine;reads int}
func(e *watchdogFixtureEngine) Snapshot(context.Context,agentengine.SessionRef)(agentengine.Snapshot,error){e.reads++;return agentengine.Snapshot{Status:agentengine.Running},nil}
func TestExternalRunWatchdogObservesOnlyLiveBinding(t *testing.T){
 ctx:=context.Background();root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 proof:=&gateProof{terminal:true};g,e:=OpenExternalRunGate(ctx,root,&externalCatalogAuth{},proof);if e!=nil{t.Fatal(e)}
 defer func(){if !g.closed{for _,h:=range g.holds{h.release()};g.unlockLedger()}}()
 ref:=gateRef(t.TempDir(),"one");engine:=&watchdogFixtureEngine{};registry:=agentengine.NewRegistry()
 if e=registry.Register(engine);e!=nil{t.Fatal(e)};if e=registry.Enable(engine.ID(),true);e!=nil{t.Fatal(e)}
 bindingRoot:=t.TempDir();if e=os.Chmod(bindingRoot,0700);e!=nil{t.Fatal(e)}
 bindings,e:=agentengine.NewBindingStore(bindingRoot);if e!=nil{t.Fatal(e)}
 if _,e=g.Submit(ctx,engine,ref,agentengine.SubmitRequest{MessageID:"m",Text:"fresh"});e!=nil{t.Fatal(e)}
 if e=g.ObserveRunProgress(ctx,registry,bindings);e!=nil||engine.reads!=0{t.Fatal(e,engine.reads)}
 if v,e:=g.ActiveRun(ctx,ref);e!=nil||v.ProgressState!="observation_unavailable"{t.Fatal(v,e)}
 if e=bindings.Create(ref.Scope,agentengine.Binding{SchemaVersion:1,ConversationID:ref.ConversationID,Ref:ref});e!=nil{t.Fatal(e)}
 key,_:=externalRunKey(ref,"m")
 g.mu.Lock();g.holds[key].watchdog.lastProbe=time.Time{};g.mu.Unlock()
 if e=g.ObserveRunProgress(ctx,registry,bindings);e!=nil||engine.reads!=1{t.Fatal(e,engine.reads)}
 if e=g.ObserveRunProgress(ctx,registry,bindings);e!=nil||engine.reads!=1{t.Fatal("poll not throttled",e,engine.reads)}
 if v,e:=g.ActiveRun(ctx,ref);e!=nil||v.ProgressState!="running"||v.InactivityDetectedAt!=0{t.Fatal(v,e)}
 if engine.calls!=1{t.Fatal("observation dispatched prompt",engine.calls)}
 if e=g.Settle(ctx,ref,"m");e!=nil{t.Fatal(e)};if e=g.Close();e!=nil{t.Fatal(e)}
}
