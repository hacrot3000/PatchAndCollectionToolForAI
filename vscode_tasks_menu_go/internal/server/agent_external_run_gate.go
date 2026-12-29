package server

import (
 "context"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"
 "sync"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/egress"
 "bletonfc/vscode_tasks_menu/internal/agentrun"
)

const maxExternalRunRecords=4096
const maxExternalRunBytes=16<<20
var errExternalRunBusy=errors.New("external primary run or workspace unavailable")

// ExternalRunTerminalProof is trusted host-side evidence, not a browser
// decision. VerifyTerminal must establish the exact turn's terminal state,
// no active descendants/tools/queued continuation, and no unresolved side
// effects. Native idle alone is insufficient. The evidence reference is
// bounded, non-secret, and not interpreted as workflow completion.
type ExternalRunTerminalProof interface {
 VerifyTerminal(context.Context,agentengine.SessionRef,string,agentengine.SubmitReceipt)(string,error)
}
type externalRunRecord struct {
 Ref agentengine.SessionRef
 MessageID, Digest string
 Receipt agentengine.SubmitReceipt
 Settled bool
 Evidence string
 // Host wall-clock accounting only; legacy records have unknown times.
 ReservedAt int64 `json:",omitempty"`
 SettledAt int64 `json:",omitempty"`
 // Positive observation of prolonged inactivity, not terminal proof.
 InactivityDetectedAt int64 `json:",omitempty"`
}
type externalRunLedger struct{Version int; Records map[string]externalRunRecord; Attempts map[string]externalProviderAttempt; Effects map[string]externalMCPEffect; Queue map[string]externalQueuedMessage `json:",omitempty"`; QueueSequence uint64 `json:",omitempty"`; PausedQueue map[string]agentengine.SessionRef `json:",omitempty"`}
type externalRunHold struct{release func(); inflight,settling,egressSeen,control bool; egressActive int; activeAttempts map[string]bool; watchdog externalProgressWatch; progressEpoch uint64}

// ExternalRunGate reuses the actual Native global admission and workspace
// exclusion functions. No new worker pool or agent loop. Construct/recover
// before accepting ANY Native or external runs on startup. One host process
// owns the ledger; the existing workspace OS lock provides extra exclusion.
type ExternalRunGate struct{
 mu sync.Mutex
 root string
 records map[string]externalRunRecord
 attempts map[string]externalProviderAttempt
 effects map[string]externalMCPEffect
 queue map[string]externalQueuedMessage
 queueSequence uint64
 pausedQueue map[string]agentengine.SessionRef
 holds map[string]*externalRunHold
 auth agentengine.Authz
 proof ExternalRunTerminalProof
 poisoned bool
 closed bool
 idleControls int
 inactivityTimeout time.Duration
 drainOnly bool // immutable host startup setting; does not alter durable queue state
 unlockLedger func()
}
var _ agentengine.RunDispatcher=(*ExternalRunGate)(nil)

func externalRunKey(ref agentengine.SessionRef,id string)(string,error){
 return operation.Digest(struct{Scope agentengine.Scope; Conversation,Message string}{ref.Scope,ref.ConversationID,id})
}
// Unknown legacy, absent endpoints or reversed wall-clock observations are
// never represented as zero elapsed time. These values do not drive admission.
func externalElapsedSeconds(start,end int64)*int64{if start<=0||end<start{return nil};v:=end-start;return &v}
func externalEndTime(start int64)int64{now:=time.Now().Unix();if externalElapsedSeconds(start,now)==nil{return 0};return now}
func validExternalRun(r externalRunRecord)bool{
 if r.ReservedAt<0||r.SettledAt<0||(r.SettledAt!=0&&(!r.Settled||externalElapsedSeconds(r.ReservedAt,r.SettledAt)==nil)){return false}
 if r.InactivityDetectedAt<0||(r.InactivityDetectedAt!=0&&r.Receipt.Certainty!=agentengine.Accepted){return false}
 if r.Ref.Engine==""||r.Ref.Engine==agentengine.NativeEngine||r.Ref.Validate(r.Ref.Scope,r.Ref.Engine)!=nil||r.Ref.ConversationID==""||r.MessageID==""||len(r.MessageID)>200||len(r.Digest)!=64||len(r.Evidence)>1024||len(r.Receipt.ExternalMessageID)>256||len(r.Receipt.Correlation)>256{return false}
 switch r.Receipt.Certainty{case agentengine.Unknown:return !r.Settled&&r.Receipt.ExternalMessageID==""&&r.Evidence==""
 case agentengine.NotAccepted:return r.Settled&&r.Evidence==""&&r.Receipt.ExternalMessageID==""
 case agentengine.Accepted:return r.Receipt.ExternalMessageID!=""&&(r.Settled==(r.Evidence!=""))
 default:return false}
}
func OpenExternalRunGate(ctx context.Context,root string,auth agentengine.Authz,proof ExternalRunTerminalProof)(*ExternalRunGate,error){
 if auth==nil||proof==nil||ctx==nil||ctx.Err()!=nil||!filepath.IsAbs(root)||filepath.Clean(root)!=root{return nil,agentengine.ErrDisabled}
 real,e:=filepath.EvalSymlinks(root);if e!=nil||real!=root{return nil,agentengine.ErrScope};st,e:=os.Lstat(root);if e!=nil||!st.IsDir()||st.Mode().Perm()&0077!=0{return nil,agentengine.ErrScope}
 unlock,e:=lockExternalRunLedger(root);if e!=nil{return nil,e}
 keep:=false;defer func(){if !keep{unlock()}}()
 g:=&ExternalRunGate{root:root,records:map[string]externalRunRecord{},attempts:map[string]externalProviderAttempt{},effects:map[string]externalMCPEffect{},queue:map[string]externalQueuedMessage{},pausedQueue:map[string]agentengine.SessionRef{},holds:map[string]*externalRunHold{},auth:auth,proof:proof,unlockLedger:unlock,inactivityTimeout:defaultExternalInactivityTimeout}
 path:=filepath.Join(root,"primary-runs.json");st,e=os.Lstat(path)
 if errors.Is(e,os.ErrNotExist){keep=true;return g,nil}
 if e!=nil||!st.Mode().IsRegular()||st.Mode().Perm()&0077!=0||st.Size()>maxExternalRunBytes{return nil,operation.ErrStorage}
 f,e:=os.Open(path);if e!=nil{return nil,e};opened,e:=f.Stat();if e!=nil||!os.SameFile(st,opened){f.Close();return nil,operation.ErrStorage};raw,e:=io.ReadAll(io.LimitReader(f,maxExternalRunBytes+1));f.Close()
 var state externalRunLedger;if e!=nil||len(raw)>maxExternalRunBytes||json.Unmarshal(raw,&state)!=nil||state.Version!=1||state.Records==nil||len(state.Records)>maxExternalRunRecords{return nil,operation.ErrStorage}
 active:=0;workspaces:=map[string]bool{}
 for key,r:=range state.Records{expected,e:=externalRunKey(r.Ref,r.MessageID);if e!=nil||expected!=key||!validExternalRun(r){return nil,operation.ErrStorage};if !r.Settled{active++;if workspaces[r.Ref.Scope.WorkspaceRoot]||active>agentrun.MaxConcurrentRuns{return nil,operation.ErrStorage};workspaces[r.Ref.Scope.WorkspaceRoot]=true}}
 // Reacquire reservations without resending, even for revoked or unknown
 // operations. If recovery fails, caller must not start the server. Releasing
 // partial in-process holds here does not authorize a replacement run.
 if e=validateExternalAttempts(state);e!=nil{return nil,e};if e=validateExternalMCPEffects(state);e!=nil{return nil,e}
 if e=validateExternalQueue(state);e!=nil{return nil,e}
 for _,r:=range state.Records{if !r.Settled&&r.InactivityDetectedAt!=0{key,e:=externalRunKey(r.Ref,"");if e!=nil||state.PausedQueue[key]!=r.Ref{return nil,operation.ErrStorage}}}
 if state.Queue!=nil{g.queue=state.Queue};g.queueSequence=state.QueueSequence;if state.PausedQueue!=nil{g.pausedQueue=state.PausedQueue}
 g.records=state.Records;if state.Attempts!=nil{g.attempts=state.Attempts};if state.Effects!=nil{g.effects=state.Effects}
 for key,r:=range g.records{if r.Settled{continue};release,e:=acquireExternalPrimary(ctx,r.Ref.Scope.WorkspaceRoot);if e!=nil{for _,h:=range g.holds{h.release()};return nil,e};g.holds[key]=&externalRunHold{release:release,egressSeen:g.hasProviderAttempt(key)}}
 keep=true;return g,nil
}
func acquireExternalPrimary(ctx context.Context,workspace string)(func(),error){
 if ctx==nil||ctx.Err()!=nil{return nil,errExternalRunBusy}
 real,e:=filepath.EvalSymlinks(workspace);if e!=nil||real!=workspace||!filepath.IsAbs(workspace){return nil,agentengine.ErrScope}
 // Do not block the HTTP handler indefinitely when all primary slots are busy.
 wait,cancel:=context.WithTimeout(ctx,100*time.Millisecond);defer cancel()
 releaseSlot,ok:=agentrun.AcquireGlobalSlot(wait);if !ok{return nil,errExternalRunBusy}
 releaseWorkspace,e:=agentReserveWorkspaceExecution(wait,workspace);if e!=nil{releaseSlot();return nil,e}
 if ctx.Err()!=nil{releaseWorkspace();releaseSlot();return nil,ctx.Err()}
 var once sync.Once;return func(){once.Do(func(){releaseWorkspace();releaseSlot()})},nil
}
func(g *ExternalRunGate) persist()error{
 if g.closed||g.unlockLedger==nil{return operation.ErrStorage}
 raw,e:=json.Marshal(externalRunLedger{Version:1,Records:g.records,Attempts:g.attempts,Effects:g.effects,Queue:g.queue,QueueSequence:g.queueSequence,PausedQueue:g.pausedQueue});if e!=nil||len(raw)>maxExternalRunBytes{return operation.ErrStorage}
 f,e:=os.CreateTemp(g.root,".primary-runs-");if e!=nil{return e};defer os.Remove(f.Name())
 if _,e=f.Write(raw);e!=nil{f.Close();return e};if e=f.Sync();e!=nil{f.Close();return e};if e=f.Close();e!=nil{return e}
 if e=os.Rename(f.Name(),filepath.Join(g.root,"primary-runs.json"));e!=nil{return e};d,e:=os.Open(g.root);if e!=nil{return e};defer d.Close();return d.Sync()
}
func(g *ExternalRunGate) authorize(ctx context.Context,engine agentengine.Engine,ref agentengine.SessionRef,action agentengine.Action)error{
 if g==nil||ctx==nil||engine==nil||ref.Engine==agentengine.NativeEngine||ref.ConversationID==""||ref.Validate(ref.Scope,engine.ID())!=nil{return agentengine.ErrScope}
 return g.auth.Authorize(ctx,ref.Scope,action,ref.ConversationID)
}
func(g *ExternalRunGate) Submit(ctx context.Context,engine agentengine.Engine,ref agentengine.SessionRef,req agentengine.SubmitRequest)(agentengine.SubmitReceipt,error){
 return g.submit(ctx,engine,ref,req,false)
}
func(g *ExternalRunGate) submit(ctx context.Context,engine agentengine.Engine,ref agentengine.SessionRef,req agentengine.SubmitRequest,queued bool)(agentengine.SubmitReceipt,error){
 rejected:=agentengine.SubmitReceipt{Certainty:agentengine.NotAccepted};unknown:=agentengine.SubmitReceipt{Certainty:agentengine.Unknown}
 if e:=g.authorize(ctx,engine,ref,agentengine.ActionSubmit);e!=nil{return rejected,e};if req.MessageID==""||len(req.MessageID)>200{return rejected,agentengine.ErrScope}
 key,e:=externalRunKey(ref,req.MessageID);if e!=nil{return rejected,e};digest,e:=operation.Digest(req);if e!=nil{return rejected,e}
 g.mu.Lock()
 if g.poisoned||g.closed{g.mu.Unlock();return unknown,operation.ErrStorage}
 if old,ok:=g.records[key];ok{g.mu.Unlock();if old.Ref!=ref||old.Digest!=digest{return rejected,agentengine.ErrConflict};if old.Receipt.Certainty==agentengine.Unknown{return unknown,operation.ErrUnknown};return old.Receipt,nil}
 // The original receipt is still inspectable, but drain-only admission
 // cannot reserve a new turn or consume a waiting queue payload.
 if g.drainOnly{g.mu.Unlock();return rejected,agentengine.ErrDisabled}
 if g.queuePausedLocked(ref){g.mu.Unlock();return rejected,errExternalRunBusy}
 q,exists:=g.queue[key]
 if queued{
  if !exists||q.State!=externalQueueWaiting||q.Ref!=ref||q.Digest!=digest||g.oldestQueuedLocked(ref.Scope.WorkspaceRoot)!=key{g.mu.Unlock();return rejected,agentengine.ErrConflict}
 }else{
  if exists{g.mu.Unlock();return rejected,agentengine.ErrConflict}
  if g.oldestQueuedLocked(ref.Scope.WorkspaceRoot)!=""{g.mu.Unlock();return rejected,errExternalRunBusy}
  if len(g.records)+g.pendingQueueLocked()>=maxExternalRunRecords{g.mu.Unlock();return rejected,operation.ErrStorage}
 }
 if len(g.records)>=maxExternalRunRecords{g.mu.Unlock();return rejected,operation.ErrStorage}
 // No concurrent primary turn on the same workspace, even with different
 // conversations. Existing leases also exclude Native Agent execution.
 release,e:=acquireExternalPrimary(ctx,ref.Scope.WorkspaceRoot);if e!=nil{g.mu.Unlock();return rejected,e}
 hold:=&externalRunHold{release:release,inflight:true}
 r:=externalRunRecord{Ref:ref,MessageID:req.MessageID,Digest:digest,Receipt:unknown,ReservedAt:time.Now().Unix()}
 g.records[key]=r;g.holds[key]=hold
 // A queued payload is consumed in the SAME durable transaction as the
 // unknown admission receipt. A restarted host can never resend it.
 if queued{q.State=externalQueueDispatched;q.Request=nil;g.queue[key]=q}
 if e=g.persist();e!=nil{hold.inflight=false;g.poisoned=true;g.mu.Unlock();return unknown,operation.ErrStorage}
 g.mu.Unlock()
 defer func(){g.mu.Lock();hold.inflight=false;g.mu.Unlock()}()
 // No cancellation of the lease on HTTP disconnect. The native call may
 // still have been accepted. Recheck live authorization before dispatch.
 receipt:=rejected;dispatchErr:=g.authorize(ctx,engine,ref,agentengine.ActionSubmit)
 if dispatchErr==nil{receipt,dispatchErr=engine.Submit(ctx,ref,req)}
 g.mu.Lock();defer g.mu.Unlock()
 r.Receipt=receipt;r.Settled=receipt.Certainty==agentengine.NotAccepted
 if !validExternalRun(r)||(r.Settled&&(hold.egressSeen||g.hasMCPEffect(key))){r.Receipt=unknown;r.Settled=false;dispatchErr=operation.ErrUnknown}
 if r.Settled{r.SettledAt=externalEndTime(r.ReservedAt)}
 g.records[key]=r
 // Restore only after a positive no-admission receipt with no observed
 // side effect. The unknown crash window still has no replayable payload.
 if queued&&r.Settled{if d,e:=operation.Digest(req);e==nil&&d==q.Digest&&validQueuedInput(req){q.Request=&req;g.queue[key]=q}}
 if e=g.persist();e!=nil{g.poisoned=true;return unknown,operation.ErrStorage}
 if r.Settled{delete(g.holds,key);hold.release()}
 if r.Receipt.Certainty==agentengine.Unknown{return unknown,operation.ErrUnknown}
 return r.Receipt,dispatchErr
}
func(g *ExternalRunGate) Reconcile(ctx context.Context,engine agentengine.Engine,ref agentengine.SessionRef,id string)(agentengine.SubmitReceipt,error){
 unknown:=agentengine.SubmitReceipt{Certainty:agentengine.Unknown}
 if e:=g.authorize(ctx,engine,ref,agentengine.ActionObserve);e!=nil{return unknown,e}
 key,e:=externalRunKey(ref,id);if e!=nil{return unknown,e}
 g.mu.Lock()
 if g.poisoned||g.closed{g.mu.Unlock();return unknown,operation.ErrStorage};r,ok:=g.records[key];if !ok||r.Ref!=ref{g.mu.Unlock();return unknown,agentengine.ErrScope}
 if r.Receipt.Certainty==agentengine.Accepted{g.mu.Unlock();return r.Receipt,nil}
 hold:=g.holds[key];if r.Settled||hold==nil||hold.inflight||hold.control||hold.settling{g.mu.Unlock();return unknown,operation.ErrUnknown}
 reconciler,ok:=engine.(agentengine.SubmitReconciler);if !ok{g.mu.Unlock();return unknown,agentengine.ErrUnsupported}
 hold.inflight=true;g.mu.Unlock()
 defer func(){g.mu.Lock();hold.inflight=false;g.mu.Unlock()}()
 receipt,e:=reconciler.ReconcileSubmit(ctx,ref,id);if e!=nil||receipt.Certainty!=agentengine.Accepted{return unknown,operation.ErrUnknown}
 if e=g.authorize(ctx,engine,ref,agentengine.ActionObserve);e!=nil{return unknown,e}
 g.mu.Lock();defer g.mu.Unlock()
 if g.poisoned||g.closed{return unknown,operation.ErrStorage}
 if current,ok:=g.records[key];!ok||current!=r||g.holds[key]!=hold{return unknown,operation.ErrUnknown}
 r.Receipt=receipt;if !validExternalRun(r){return unknown,operation.ErrUnknown};g.records[key]=r
 if e=g.persist();e!=nil{g.poisoned=true;return unknown,operation.ErrStorage};return receipt,nil
}
// Settle is called only by trusted host lifecycle handling. A positive
// terminal receipt releases resources but does NOT mark a workflow complete.
func(g *ExternalRunGate) Settle(ctx context.Context,ref agentengine.SessionRef,id string)error{
 if g==nil||ctx==nil||ctx.Err()!=nil{return agentengine.ErrScope}
 key,e:=externalRunKey(ref,id);if e!=nil{return e};g.mu.Lock()
 if g.poisoned||g.closed{g.mu.Unlock();return operation.ErrStorage};r,ok:=g.records[key];if !ok||r.Ref!=ref{g.mu.Unlock();return agentengine.ErrScope};if r.Settled{g.mu.Unlock();return nil}
 hold:=g.holds[key];if hold==nil||hold.inflight||hold.control||hold.settling||hold.egressActive!=0||(g.unresolvedProviderAttempt(key)||g.unresolvedMCPEffect(key))||r.Receipt.Certainty!=agentengine.Accepted{g.mu.Unlock();return operation.ErrUnknown}
 // Fence new provider requests while proving terminal state. An existing
 // request prevents settlement; a failed proof reopens admission.
 hold.settling=true
 g.mu.Unlock()
 defer func(){g.mu.Lock();hold.settling=false;g.mu.Unlock()}()
 evidence,e:=g.proof.VerifyTerminal(ctx,ref,id,r.Receipt);if e!=nil||ctx.Err()!=nil||evidence==""||len(evidence)>1024{return operation.ErrUnknown}
 g.mu.Lock();defer g.mu.Unlock()
 if g.poisoned||g.closed{return operation.ErrStorage}
 current,ok:=g.records[key];if !ok||current.Ref!=ref{return agentengine.ErrScope};if current.Settled{return nil}
 if current!=r||g.holds[key]!=hold||hold.inflight||hold.control||hold.egressActive!=0||(g.unresolvedProviderAttempt(key)||g.unresolvedMCPEffect(key)){return operation.ErrUnknown}
 r.Settled=true;r.Evidence=evidence;r.SettledAt=externalEndTime(r.ReservedAt);g.records[key]=r
 if e=g.persist();e!=nil{g.poisoned=true;return operation.ErrStorage};delete(g.holds,key);hold.release();return nil
}

var _ agentengine.PrimaryRunInspector=(*ExternalRunGate)(nil)

// ActiveRun reads the durable admission ledger, not the browser's state.
// A restored unknown reservation remains visible after a process restart.
func(g *ExternalRunGate) ActiveRun(ctx context.Context,ref agentengine.SessionRef)(*agentengine.PrimaryRunView,error){
 if g==nil||ctx==nil||ctx.Err()!=nil||ref.Engine==""||ref.Engine==agentengine.NativeEngine||ref.ConversationID==""||ref.Validate(ref.Scope,ref.Engine)!=nil{return nil,agentengine.ErrScope}
 if e:=g.auth.Authorize(ctx,ref.Scope,agentengine.ActionObserve,ref.ConversationID);e!=nil{return nil,e}
 g.mu.Lock();defer g.mu.Unlock();if g.poisoned||g.closed{return nil,operation.ErrStorage}
 var view *agentengine.PrimaryRunView
 for key,r:=range g.records{
  if r.Settled||r.Ref!=ref{continue};hold:=g.holds[key];if view!=nil||hold==nil{return nil,operation.ErrStorage}
  view=&agentengine.PrimaryRunView{MessageID:r.MessageID,Certainty:r.Receipt.Certainty,Submitting:hold.inflight,ReservationSeconds:externalElapsedSeconds(r.ReservedAt,time.Now().Unix()),UnresolvedProviderAttempts:g.orphanedProviderAttempts(key,hold),InactivityDetectedAt:r.InactivityDetectedAt,InactivityTimeoutSeconds:int64(g.inactivityTimeout/time.Second),ProgressState:hold.watchdog.state}
  if hold.inflight{view.ProgressState="submitting"}else if r.Receipt.Certainty!=agentengine.Accepted{view.ProgressState="outcome_unknown"}else if view.ProgressState==""{view.ProgressState="unobserved"}
 }
 return view,nil
}

// ReconcileTerminals performs a bounded pass over accepted active reservations.
// It never submits or interrupts a native turn, never resolves an unknown
// admission and never completes a TaskDeck DAG node. Host-owned lifecycle
// handling must call this independently of any browser connection.
func(g *ExternalRunGate) ReconcileTerminals(ctx context.Context)error{
 if g==nil||ctx==nil||ctx.Err()!=nil{return agentengine.ErrScope}
 g.mu.Lock();if g.poisoned||g.closed{g.mu.Unlock();return operation.ErrStorage}
 active:=make([]externalRunRecord,0,agentrun.MaxConcurrentRuns)
 for key,r:=range g.records{h:=g.holds[key];if !r.Settled&&r.Receipt.Certainty==agentengine.Accepted&&h!=nil&&!h.inflight{active=append(active,r)}}
 g.mu.Unlock()
 for _,r:=range active{
  if ctx.Err()!=nil{return ctx.Err()}
  probe,cancel:=context.WithTimeout(ctx,5*time.Second);e:=g.Settle(probe,r.Ref,r.MessageID);cancel()
  if e!=nil&&!errors.Is(e,operation.ErrUnknown){return e}
 }
 return nil
}

// Monitor is a host lifecycle loop, not an agent scheduler. It polls terminal
// evidence independently of UI traffic, performs no prompt dispatch, and
// does not drop active leases on cancellation. Caller owns startup/shutdown.
func(g *ExternalRunGate) Monitor(ctx context.Context,interval time.Duration)error{
 if g==nil||ctx==nil||interval<time.Second||interval>time.Minute{return agentengine.ErrScope}
 tick:=time.NewTicker(interval);defer tick.Stop()
 for{
  if e:=g.ReconcileTerminals(ctx);e!=nil{return e}
  select{case <-ctx.Done():return ctx.Err();case <-tick.C:}
 }
}


// Close releases the singleton only after every durable reservation settles.
// A shutdown with unknown or active work must retain exclusion until actual
// process exit; restart restores the reservations before admission.
func(g *ExternalRunGate) Close()error{
 if g==nil{return nil};g.mu.Lock();defer g.mu.Unlock()
 if g.closed{return nil}
 if g.poisoned||len(g.holds)!=0||g.idleControls!=0{return operation.ErrUnknown}
 g.closed=true;if g.unlockLedger!=nil{g.unlockLedger();g.unlockLedger=nil};return nil
}

// providerRunRef resolves only an already-reserved exact runtime and scope.
// A provider token does not identify an arbitrary conversation. An unknown
// submission may already be executing natively, so it retains its lease.
func(g *ExternalRunGate) providerRunRef(ctx context.Context,grant egress.Grant)(agentengine.SessionRef,bool,error){
 if g==nil||ctx==nil||ctx.Err()!=nil||grant.Scope.Validate()!=nil{return agentengine.SessionRef{},false,egress.ErrDenied}
 g.mu.Lock();defer g.mu.Unlock()
 if g.poisoned||g.closed{return agentengine.SessionRef{},false,egress.ErrDenied}
 var ref agentengine.SessionRef
 for key,r:=range g.records{
  if r.Settled||r.Ref.Scope!=grant.Scope||r.Ref.RuntimeID!=grant.RuntimeID||r.Ref.RuntimeGeneration!=grant.RuntimeGeneration{continue}
  if ref.ExternalID!=""||g.holds[key]==nil||r.Ref.Engine!=agentengine.OpenCodeEngine{return agentengine.SessionRef{},false,egress.ErrDenied}
  ref=r.Ref
 }
 return ref,ref.ExternalID!="",nil
}

type externalEgressContextKey struct{}
type externalEgressLease struct{gate *ExternalRunGate; key string; hold *externalRunHold; ref agentengine.SessionRef; grant egress.Grant; active,attemptStarted bool; attemptID string}

// beginProviderRequest pins the exact durable reservation for the request
// lifetime. No new request may enter while terminal proof is in progress.
func(g *ExternalRunGate) beginProviderRequest(ctx context.Context,grant egress.Grant)(context.Context,func(),error){
 if g==nil||ctx==nil||ctx.Err()!=nil||grant.Scope.Validate()!=nil{return nil,nil,egress.ErrDenied}
 g.mu.Lock();defer g.mu.Unlock()
 if g.poisoned||g.closed{return nil,nil,egress.ErrDenied}
 var lease *externalEgressLease
 for key,r:=range g.records{
  if r.Settled||r.Ref.Scope!=grant.Scope||r.Ref.RuntimeID!=grant.RuntimeID||r.Ref.RuntimeGeneration!=grant.RuntimeGeneration{continue}
  h:=g.holds[key]
  if lease!=nil||h==nil||h.settling||h.egressActive>=32||g.orphanedProviderAttempts(key,h)>0||r.Ref.Engine!=agentengine.OpenCodeEngine{return nil,nil,egress.ErrDenied}
  lease=&externalEgressLease{gate:g,key:key,hold:h,ref:r.Ref,grant:grant,active:true}
 }
 if lease==nil{return nil,nil,egress.ErrDenied}
 lease.hold.egressActive++;lease.hold.egressSeen=true
 return context.WithValue(ctx,externalEgressContextKey{},lease),func(){
  g.mu.Lock();defer g.mu.Unlock()
  if lease.active{lease.active=false;lease.hold.egressActive--;if lease.attemptID!=""{delete(lease.hold.activeAttempts,lease.attemptID)}}
 },nil
}
func(g *ExternalRunGate) pinnedProviderRef(ctx context.Context,grant egress.Grant)(agentengine.SessionRef,error){
 if g==nil||ctx==nil||ctx.Err()!=nil{return agentengine.SessionRef{},egress.ErrDenied}
 lease,ok:=ctx.Value(externalEgressContextKey{}).(*externalEgressLease)
 if !ok||lease==nil||lease.gate!=g||lease.grant!=grant{return agentengine.SessionRef{},egress.ErrDenied}
 g.mu.Lock();defer g.mu.Unlock()
 r,found:=g.records[lease.key];if g.poisoned||g.closed||!lease.active||!found||r.Settled||r.Ref!=lease.ref||g.holds[lease.key]!=lease.hold||lease.hold.egressActive<=0{return agentengine.SessionRef{},egress.ErrDenied}
 return lease.ref,nil
}

var _ agentengine.RunControlAdmission=(*ExternalRunGate)(nil)

// BeginControl serializes native continuation controls with terminal proof.
// The active run keeps its workspace/slot even if the control HTTP request
// disconnects; its operation journal remains the source of outcome certainty.
// Selection is idle-only and temporarily shares Native workspace exclusion.
func(g *ExternalRunGate) BeginControl(ctx context.Context,engine agentengine.Engine,ref agentengine.SessionRef,action agentengine.Action)(func(),error){
 switch action{case agentengine.ActionPermission,agentengine.ActionForm,agentengine.ActionInterrupt,agentengine.ActionSelection:default:return nil,agentengine.ErrUnsupported}
 if e:=g.authorize(ctx,engine,ref,action);e!=nil{return nil,e}
 g.mu.Lock();defer g.mu.Unlock()
 if g.poisoned||g.closed{return nil,operation.ErrStorage}
 var active *externalRunHold
 for key,r:=range g.records{
  if r.Settled||r.Ref.Scope.WorkspaceRoot!=ref.Scope.WorkspaceRoot{continue}
  // A sibling conversation cannot control an active workspace, even if
  // it happens to share the same external runtime or provider token.
  if action==agentengine.ActionSelection||r.Ref!=ref||active!=nil{return nil,errExternalRunBusy}
  active=g.holds[key];if active==nil{return nil,operation.ErrStorage}
 }
 if action==agentengine.ActionSelection{
  // Queued fresh input was admitted under the current session selection.
  // Do not change it out from under waiting or paused input.
  for _,q:=range g.queue{if q.Ref==ref&&q.State==externalQueueWaiting{return nil,errExternalRunBusy}}
  if active!=nil{return nil,errExternalRunBusy}
  release,e:=acquireExternalPrimary(ctx,ref.Scope.WorkspaceRoot);if e!=nil{return nil,e}
  g.idleControls++
  var once sync.Once
  return func(){once.Do(func(){release();g.mu.Lock();g.idleControls--;g.mu.Unlock()})},nil
 }
 // Stop fences new user input before attempting native interruption.
 // Even a lost or denied native control response must not unpause it.
 if action==agentengine.ActionInterrupt{if e:=g.setQueuePausedLocked(ref,true);e!=nil{return nil,e}}
 if active==nil||active.inflight||active.settling||active.control{return nil,errExternalRunBusy}
 active.control=true;active.progressEpoch++;active.watchdog=externalProgressWatch{}
 var once sync.Once
 return func(){once.Do(func(){g.mu.Lock();active.control=false;g.mu.Unlock()})},nil
}

// terminalReservation is callable only during the exact Settle proof. The
// settling flag fences provider requests and native controls. Unknown
// provider attempts, active dispatch and unrelated runs cannot be sealed.
func(g *ExternalRunGate) terminalReservation(ctx context.Context,ref agentengine.SessionRef,id string)(agentengine.SubmitReceipt,error){
 if g==nil||ctx==nil||ctx.Err()!=nil{return agentengine.SubmitReceipt{},operation.ErrUnknown}
 key,e:=externalRunKey(ref,id);if e!=nil{return agentengine.SubmitReceipt{},e}
 g.mu.Lock();defer g.mu.Unlock()
 r,ok:=g.records[key];h:=g.holds[key]
 if g.poisoned||g.closed||!ok||r.Ref!=ref||r.Settled||r.Receipt.Certainty!=agentengine.Accepted||h==nil||!h.settling||h.inflight||h.control||h.egressActive!=0||(g.unresolvedProviderAttempt(key)||g.unresolvedMCPEffect(key)){return agentengine.SubmitReceipt{},operation.ErrUnknown}
 for other,x:=range g.records{if other!=key&&!x.Settled&&x.Ref.RuntimeID==ref.RuntimeID&&x.Ref.RuntimeGeneration==ref.RuntimeGeneration&&x.Ref.Scope==ref.Scope{return agentengine.SubmitReceipt{},operation.ErrUnknown}}
 return r.Receipt,nil
}
