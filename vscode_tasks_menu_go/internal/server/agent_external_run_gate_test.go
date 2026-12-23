package server

import(
 "context"
 "errors"
 "os"
 "strings"
 "testing"
 "time"
 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
 "bletonfc/vscode_tasks_menu/internal/agentrun"
)
type externalGateEngine struct{agentengine.Engine; calls int; unknown bool}
func(*externalGateEngine)ID()agentengine.EngineID{return agentengine.OpenCodeEngine}
func(e *externalGateEngine)Submit(context.Context,agentengine.SessionRef,agentengine.SubmitRequest)(agentengine.SubmitReceipt,error){e.calls++;if e.unknown{return agentengine.SubmitReceipt{Certainty:agentengine.Unknown},errors.New("lost response")};return agentengine.SubmitReceipt{Certainty:agentengine.Accepted,ExternalMessageID:"msg_native"},nil}
func(e *externalGateEngine)ReconcileSubmit(context.Context,agentengine.SessionRef,string)(agentengine.SubmitReceipt,error){return agentengine.SubmitReceipt{Certainty:agentengine.Accepted,ExternalMessageID:"msg_native"},nil}
type gateProof struct{terminal bool}
func(p *gateProof)VerifyTerminal(context.Context,agentengine.SessionRef,string,agentengine.SubmitReceipt)(string,error){if !p.terminal{return "",operation.ErrUnknown};return "verified-test-terminal",nil}
func gateRef(work,id string)agentengine.SessionRef{return agentengine.SessionRef{Engine:agentengine.OpenCodeEngine,ExternalID:"ses_"+id,RuntimeID:"r",RuntimeGeneration:1,ConversationID:id,Scope:agentengine.Scope{ProjectID:"p",NativeUUID:"n",OwnerID:"local",WorkspaceID:id,WorkspaceRoot:work,PolicyGeneration:"1",CredentialGeneration:"1"}}}
func TestExternalRunGateSharesNativeSlotsAndHoldsUntilProof(t *testing.T){
 ctx:=context.Background();root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)};proof:=&gateProof{};g,e:=OpenExternalRunGate(ctx,root,&externalCatalogAuth{},proof);if e!=nil{t.Fatal(e)}
 defer g.Close()
 var native []func();for i:=0;i<agentrun.MaxConcurrentRuns-1;i++{r,ok:=agentrun.AcquireGlobalSlot(ctx);if !ok{t.Fatal("slot")};native=append(native,r)};defer func(){for _,r:=range native{r()}}()
 ref:=gateRef(t.TempDir(),"one");engine:=&externalGateEngine{};req:=agentengine.SubmitRequest{MessageID:"m",Text:"fresh"}
 if r,e:=g.Submit(ctx,engine,ref,req);e!=nil||r.Certainty!=agentengine.Accepted{t.Fatal(r,e)}
 defer func(){proof.terminal=true;_ = g.Settle(ctx,ref,"m")}()
 timeout,cancel:=context.WithTimeout(ctx,20*time.Millisecond);defer cancel();if r,ok:=agentrun.AcquireGlobalSlot(timeout);ok{r();t.Fatal("external run did not hold shared slot")}
 if _,e=g.Submit(ctx,engine,gateRef(t.TempDir(),"two"),req);e==nil{t.Fatal("global limit bypass")}
 if e=g.Settle(ctx,ref,"m");!errors.Is(e,operation.ErrUnknown){t.Fatal(e)}
 if r,e:=g.Submit(ctx,engine,ref,req);e!=nil||r.Certainty!=agentengine.Accepted||engine.calls!=1{t.Fatal(r,e,engine.calls)}
 proof.terminal=true;if e=g.Settle(ctx,ref,"m");e!=nil{t.Fatal(e)}
 timeout2,cancel2:=context.WithTimeout(ctx,time.Second);defer cancel2();r,ok:=agentrun.AcquireGlobalSlot(timeout2);if !ok{t.Fatal("terminal proof did not release")};r()
}
func TestExternalRunGateRecoveryNeverReplays(t *testing.T){
 ctx:=context.Background();root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)};proof:=&gateProof{};auth:=&externalCatalogAuth{};g,e:=OpenExternalRunGate(ctx,root,auth,proof);if e!=nil{t.Fatal(e)}
 ref:=gateRef(t.TempDir(),"one");engine:=&externalGateEngine{unknown:true};req:=agentengine.SubmitRequest{MessageID:"m",Text:"PRIVATE_PROMPT"}
 if _,e=g.Submit(ctx,engine,ref,req);!errors.Is(e,operation.ErrUnknown){t.Fatal(e)}
 // Simulate the former process exiting: only kernel/process-local holds
 // disappear, never the durable reservation.
 if e=g.Close();!errors.Is(e,operation.ErrUnknown){t.Fatal("active close",e)}
 if _,e=OpenExternalRunGate(ctx,root,auth,proof);!errors.Is(e,errExternalRunBusy){t.Fatal("second gate admitted",e)}
 // Test-only simulation of process exit, not a production close API.
 for _,h:=range g.holds{h.release()};g.unlockLedger();g.closed=true
 g,e=OpenExternalRunGate(ctx,root,auth,proof);if e!=nil{t.Fatal(e)};defer func(){if len(g.holds)==0{_ = g.Close()}else{for _,h:=range g.holds{h.release()};g.unlockLedger()}}()
 if len(g.holds)!=1{t.Fatal("reservation not restored")}
 view,e:=g.ActiveRun(ctx,ref);if e!=nil||view==nil||view.MessageID!="m"||view.Certainty!=agentengine.Unknown||view.Submitting{t.Fatal(view,e)}
 if e=g.ReconcileTerminals(ctx);e!=nil||len(g.holds)!=1||engine.calls!=1{t.Fatal(e,engine.calls)}
 if _,e=g.Submit(ctx,engine,ref,req);!errors.Is(e,operation.ErrUnknown)||engine.calls!=1{t.Fatal(e,engine.calls)}
 if _,e=g.Reconcile(ctx,engine,ref,"m");e!=nil{t.Fatal(e)}
 if e=g.Settle(ctx,ref,"m");!errors.Is(e,operation.ErrUnknown){t.Fatal(e)}
 proof.terminal=true;if e=g.ReconcileTerminals(ctx);e!=nil{t.Fatal(e)}
 if view,e=g.ActiveRun(ctx,ref);e!=nil||view!=nil{t.Fatal(view,e)}
 raw,e:=os.ReadFile(root+"/primary-runs.json");if e!=nil||strings.Contains(string(raw),"PRIVATE_PROMPT"){t.Fatal(e)}
 if _,e=g.Submit(ctx,engine,ref,req);e!=nil||engine.calls!=1{t.Fatal(e,engine.calls)}
}

func TestExternalRunLedgerExclusiveAndClosed(t *testing.T){
 ctx:=context.Background();root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 auth:=&externalCatalogAuth{};proof:=&gateProof{}
 first,e:=OpenExternalRunGate(ctx,root,auth,proof);if e!=nil{t.Fatal(e)};defer first.Close()
 if _,e=OpenExternalRunGate(ctx,root,auth,proof);!errors.Is(e,errExternalRunBusy){t.Fatal(e)}
 if e=first.Close();e!=nil{t.Fatal(e)}
 second,e:=OpenExternalRunGate(ctx,root,auth,proof);if e!=nil{t.Fatal(e)};defer second.Close()
 engine:=&externalGateEngine{};ref:=gateRef(t.TempDir(),"one")
 if _,e=first.Submit(ctx,engine,ref,agentengine.SubmitRequest{MessageID:"m",Text:"fresh"});!errors.Is(e,operation.ErrStorage)||engine.calls!=0{t.Fatal(e,engine.calls)}
}

func TestExternalRunControlFencesSettlementAndSibling(t *testing.T){
 ctx:=context.Background();root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 proof:=&gateProof{terminal:true};g,e:=OpenExternalRunGate(ctx,root,&externalCatalogAuth{},proof);if e!=nil{t.Fatal(e)}
 defer func(){if e:=g.Close();e!=nil{t.Error(e)}}()
 engine:=&externalGateEngine{};work:=t.TempDir();ref:=gateRef(work,"one");sibling:=gateRef(work,"two")
 if _,e=g.BeginControl(ctx,engine,ref,agentengine.ActionPermission);e==nil{t.Fatal("permission without active run")}
 if _,e=g.Submit(ctx,engine,ref,agentengine.SubmitRequest{MessageID:"m",Text:"fresh"});e!=nil{t.Fatal(e)}
 defer g.Settle(ctx,ref,"m")
 for _,action:=range []agentengine.Action{agentengine.ActionForm,agentengine.ActionPermission,agentengine.ActionInterrupt}{
  if _,e=g.BeginControl(ctx,engine,sibling,action);e==nil{t.Fatal("sibling control accepted")}
  release,e:=g.BeginControl(ctx,engine,ref,action);if e!=nil{t.Fatal(e)}
  if _,e=g.BeginControl(ctx,engine,ref,action);e==nil{t.Fatal("concurrent control accepted")}
  if e=g.Settle(ctx,ref,"m");!errors.Is(e,operation.ErrUnknown){t.Fatal("settled during control",e)}
  release();release()
 }
 if _,e=g.BeginControl(ctx,engine,ref,agentengine.ActionSelection);e==nil{t.Fatal("selection during run")}
 if e=g.Settle(ctx,ref,"m");e!=nil{t.Fatal(e)}
 if e=g.SetQueuePaused(ctx,ref,false);e!=nil{t.Fatal(e)}
 release,e:=g.BeginControl(ctx,engine,ref,agentengine.ActionSelection);if e!=nil{t.Fatal(e)};defer release()
 if _,e=g.Submit(ctx,engine,ref,agentengine.SubmitRequest{MessageID:"next",Text:"fresh"});e==nil{t.Fatal("submit during idle selection")}
 if e=g.Close();!errors.Is(e,operation.ErrUnknown){t.Fatal("closed with idle selection",e)}
 release()
 if engine.calls!=1{t.Fatal(engine.calls)}
}

type reservationGateProof struct{gate *ExternalRunGate;seen bool}
func(p *reservationGateProof)VerifyTerminal(ctx context.Context,ref agentengine.SessionRef,id string,r agentengine.SubmitReceipt)(string,error){
 current,e:=p.gate.terminalReservation(ctx,ref,id);if e!=nil||current!=r{return "",operation.ErrUnknown}
 if _,e=p.gate.terminalReservation(ctx,ref,"wrong");e==nil{return "",operation.ErrUnknown}
 p.seen=true;return "fixture-reservation-seal",nil
}
func TestExternalTerminalReservationOnlyDuringSettlement(t *testing.T){
 ctx:=context.Background();root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 proof:=&reservationGateProof{};g,e:=OpenExternalRunGate(ctx,root,&externalCatalogAuth{},proof);if e!=nil{t.Fatal(e)};proof.gate=g;defer g.Close()
 ref:=gateRef(t.TempDir(),"one");engine:=&externalGateEngine{}
 if _,e=g.Submit(ctx,engine,ref,agentengine.SubmitRequest{MessageID:"m",Text:"fresh"});e!=nil{t.Fatal(e)}
 defer g.Settle(ctx,ref,"m")
 if _,e=g.terminalReservation(ctx,ref,"m");e==nil{t.Fatal("sealed outside terminal fence")}
 if e=g.Settle(ctx,ref,"m");e!=nil||!proof.seen{t.Fatal(e,proof.seen)}
 if _,e=g.terminalReservation(ctx,ref,"m");e==nil{t.Fatal("sealed settled reservation")}
}

func TestExternalRunTimingReflectsHostReservationOnly(t *testing.T){
 ctx:=context.Background();root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)};proof:=&gateProof{terminal:true};g,e:=OpenExternalRunGate(ctx,root,&externalCatalogAuth{},proof);if e!=nil{t.Fatal(e)}
 defer g.Close()
 engine:=&externalGateEngine{};ref:=gateRef(t.TempDir(),"timing");req:=agentengine.SubmitRequest{MessageID:"m",Text:"fresh"}
 key,e:=externalRunKey(ref,req.MessageID);if e!=nil{t.Fatal(e)}
 if externalElapsedSeconds(0,100)!=nil||externalElapsedSeconds(100,99)!=nil||*externalElapsedSeconds(100,100)!=0{t.Fatal("legacy or reversed time fabricated")}
 item,e:=g.Enqueue(ctx,engine,ref,req);if e!=nil||item.WaitSeconds==nil||item.ReservationSeconds!=nil{t.Fatal(item,e)}
 g.mu.Lock();queued:=g.queue[key];queued.EnqueuedAt=time.Now().Unix()-60;g.queue[key]=queued;g.mu.Unlock()
 if r,e:=g.submit(ctx,engine,ref,req,true);e!=nil||r.Certainty!=agentengine.Accepted{t.Fatal(r,e)}
 defer g.Settle(ctx,ref,req.MessageID)
 view,e:=g.ActiveRun(ctx,ref);if e!=nil||view==nil||view.ReservationSeconds==nil{t.Fatal(view,e)}
 rows,e:=g.QueuedMessages(ctx,ref);if e!=nil||len(rows)!=1||rows[0].WaitSeconds==nil||*rows[0].WaitSeconds<60||rows[0].ReservationSeconds==nil{t.Fatal(rows,e)}
 if e=g.Settle(ctx,ref,req.MessageID);e!=nil{t.Fatal(e)}
 rows,e=g.QueuedMessages(ctx,ref);if e!=nil||len(rows)!=1||rows[0].State!="settled"||rows[0].ReservationSeconds==nil{t.Fatal(rows,e)}
 wait,duration:=*rows[0].WaitSeconds,*rows[0].ReservationSeconds
 if e=g.Close();e!=nil{t.Fatal(e)}
 reopened,e:=OpenExternalRunGate(ctx,root,&externalCatalogAuth{},proof);if e!=nil{t.Fatal(e)};defer reopened.Close()
 rows,e=reopened.QueuedMessages(ctx,ref);if e!=nil||len(rows)!=1||rows[0].WaitSeconds==nil||rows[0].ReservationSeconds==nil||*rows[0].WaitSeconds!=wait||*rows[0].ReservationSeconds!=duration{t.Fatal(rows,e)}
 sibling:=gateRef(ref.Scope.WorkspaceRoot,"sibling");if rows,e=reopened.QueuedMessages(ctx,sibling);e!=nil||len(rows)!=0{t.Fatal(rows,e)}
 reopened.mu.Lock();record:=reopened.records[key];record.ReservedAt=0;record.SettledAt=0;reopened.records[key]=record;queued=reopened.queue[key];queued.EnqueuedAt=0;reopened.queue[key]=queued;reopened.mu.Unlock()
 rows,e=reopened.QueuedMessages(ctx,ref);if e!=nil||len(rows)!=1||rows[0].WaitSeconds!=nil||rows[0].ReservationSeconds!=nil{t.Fatal(rows,e)}
 if engine.calls!=1{t.Fatal("observation dispatched a message",engine.calls)}
}

func TestExternalRunHistoryScopedBoundedAndNoNativeReplay(t *testing.T){
 ctx:=context.Background();root:=t.TempDir();if e:=os.Chmod(root,0700);e!=nil{t.Fatal(e)}
 proof:=&gateProof{terminal:true};g,e:=OpenExternalRunGate(ctx,root,&externalCatalogAuth{},proof);if e!=nil{t.Fatal(e)}
 defer g.Close()
 ref:=gateRef(t.TempDir(),"history");engine:=&externalGateEngine{}
 req:=agentengine.SubmitRequest{MessageID:"direct",Text:"fresh"}
 if _,e=g.Submit(ctx,engine,ref,req);e!=nil{t.Fatal(e)}
 if e=g.Settle(ctx,ref,req.MessageID);e!=nil{t.Fatal(e)}
 q:=agentengine.SubmitRequest{MessageID:"queued",Text:"fresh"}
 if _,e=g.Enqueue(ctx,engine,ref,q);e!=nil{t.Fatal(e)}
 if _,e=g.submit(ctx,engine,ref,q,true);e!=nil{t.Fatal(e)}
 defer g.Settle(ctx,ref,q.MessageID)
 view,e:=g.RunHistory(ctx,ref);if e!=nil||view.Records!=2||view.Accepted!=2||view.Settled!=1||view.Active!=1||len(view.Recent)!=2||view.Truncated{t.Fatal(view,e)}
 for _,item:=range view.Recent{
  if item.ReservationSeconds==nil{t.Fatal("missing measured host duration")}
  if item.MessageID=="direct"&&(item.Queued||!item.Settled||item.WaitSeconds!=nil){t.Fatal(item)}
  if item.MessageID=="queued"&&(!item.Queued||item.Settled||item.WaitSeconds==nil){t.Fatal(item)}
 }
 if view,e=g.RunHistory(ctx,gateRef(ref.Scope.WorkspaceRoot,"other"));e!=nil||view.Records!=0||len(view.Recent)!=0{t.Fatal(view,e)}
 if e=g.Settle(ctx,ref,q.MessageID);e!=nil{t.Fatal(e)}
 // More than the bounded display limit of legacy, non-admitted fixture
 // records; unknown historical timestamps stay nil, not fabricated zero.
 g.mu.Lock()
 for i:=0;i<25;i++{id:="legacy-"+string(rune('a'+i));key,_:=externalRunKey(ref,id);g.records[key]=externalRunRecord{Ref:ref,MessageID:id,Digest:strings.Repeat("a",64),Receipt:agentengine.SubmitReceipt{Certainty:agentengine.NotAccepted},Settled:true}}
 g.mu.Unlock()
 view,e=g.RunHistory(ctx,ref);if e!=nil||view.Records!=27||view.NotAccepted!=25||view.Settled!=27||view.Active!=0||len(view.Recent)!=20||!view.Truncated{t.Fatal(view,e)}
 for _,item:=range view.Recent{if strings.HasPrefix(item.MessageID,"legacy-")&&item.ReservationSeconds!=nil{t.Fatal("legacy time invented")}}
 if engine.calls!=2{t.Fatal("history dispatched work",engine.calls)}
}
