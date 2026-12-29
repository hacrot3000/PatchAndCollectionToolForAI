package server

import (
 "context"
 "encoding/json"
 "sort"
 "strings"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)

const (
 externalQueueWaiting = "queued"
 externalQueueDispatched = "dispatched"
 externalQueueCancelled = "cancelled"
 maxExternalQueuePending = 128
 maxExternalQueuePayload = 64 << 10
)
type externalQueuedMessage struct {
 Ref agentengine.SessionRef
 MessageID, Digest, State string
 Sequence uint64
 Request *agentengine.SubmitRequest `json:",omitempty"`
 RetriedAs string `json:",omitempty"`
 EnqueuedAt int64 `json:",omitempty"`
 CancelledAt int64 `json:",omitempty"`
}
var _ agentengine.MessageQueue=(*ExternalRunGate)(nil)

// Only unsent fresh input is retained under the existing private run ledger.
// No provider prompt/history, model override, credentials or native tool state.
func validQueuedInput(req agentengine.SubmitRequest)bool{
 if req.MessageID==""||len(req.MessageID)>200||(strings.TrimSpace(req.Text)==""&&len(req.Attachments)==0)||len(req.Attachments)>16||req.Model!=(agentengine.ModelRef{})||req.Agent!=""{return false}
 for _,a:=range req.Attachments{if a.ID==""||len(a.ID)>256||len(a.MediaType)>256{return false}}
 raw,e:=json.Marshal(req);return e==nil&&len(raw)<=maxExternalQueuePayload
}
func validateExternalQueue(state externalRunLedger)error{
 if len(state.Queue)>maxExternalRunRecords||len(state.PausedQueue)>maxExternalRunRecords{return operation.ErrStorage}
 for key,ref:=range state.PausedQueue{expected,e:=externalRunKey(ref,"");if e!=nil||expected!=key||ref.Engine==""||ref.Engine==agentengine.NativeEngine||ref.ConversationID==""||ref.Validate(ref.Scope,ref.Engine)!=nil{return operation.ErrStorage}}
 seen:=map[uint64]bool{};replacement:=map[string]bool{};pending,retained:=0,0
 for key,q:=range state.Queue{
  expected,e:=externalRunKey(q.Ref,q.MessageID)
  if e!=nil||expected!=key||q.Ref.Engine==""||q.Ref.Engine==agentengine.NativeEngine||q.Ref.Validate(q.Ref.Scope,q.Ref.Engine)!=nil||q.Ref.ConversationID==""||q.MessageID==""||len(q.MessageID)>200||len(q.Digest)!=64||q.Sequence==0||q.Sequence>state.QueueSequence||seen[q.Sequence]{return operation.ErrStorage}
  seen[q.Sequence]=true
  if q.EnqueuedAt<0||q.CancelledAt<0||(q.CancelledAt!=0&&(q.State!=externalQueueCancelled||externalElapsedSeconds(q.EnqueuedAt,q.CancelledAt)==nil)){return operation.ErrStorage}
  r,exists:=state.Records[key]
  switch q.State{
  case externalQueueWaiting:
   pending++;retained++
   if q.RetriedAs!=""||exists||q.Request==nil||q.Request.MessageID!=q.MessageID||!validQueuedInput(*q.Request){return operation.ErrStorage}
   digest,e:=operation.Digest(*q.Request);if e!=nil||digest!=q.Digest{return operation.ErrStorage}
  case externalQueueDispatched:
   if !exists||r.Ref!=q.Ref||r.Digest!=q.Digest||r.MessageID!=q.MessageID{return operation.ErrStorage}
   if q.Request!=nil||q.RetriedAs!=""{
    if r.Receipt.Certainty!=agentengine.NotAccepted||!r.Settled{return operation.ErrStorage}
    if q.Request!=nil{retained++;if q.RetriedAs!=""||q.Request.MessageID!=q.MessageID||!validQueuedInput(*q.Request){return operation.ErrStorage};d,e:=operation.Digest(*q.Request);if e!=nil||d!=q.Digest{return operation.ErrStorage}}
    if q.RetriedAs!=""{next,e:=externalRunKey(q.Ref,q.RetriedAs);n,ok:=state.Queue[next];if e!=nil||!ok||n.Ref!=q.Ref||n.Sequence<=q.Sequence||n.MessageID!=q.RetriedAs||replacement[next]{return operation.ErrStorage};replacement[next]=true}
   }
  case externalQueueCancelled:
   if q.Request!=nil||q.RetriedAs!=""||exists{return operation.ErrStorage}
  default:return operation.ErrStorage
  }
 }
 if retained>maxExternalQueuePending||pending+len(state.Records)>maxExternalRunRecords{return operation.ErrStorage}
 return nil
}
func(g *ExternalRunGate) pendingQueueLocked()int{
 n:=0;for _,q:=range g.queue{if q.State==externalQueueWaiting{n++}};return n
}
// Count a transient dispatch slot as retained until its receipt is known; a
// concurrent enqueue cannot exhaust the recovery budget during that call.
func(g *ExternalRunGate) retainedQueueLocked()int{
 n:=0;for k,q:=range g.queue{if q.Request!=nil||(q.State==externalQueueDispatched&&g.holds[k]!=nil&&g.holds[k].inflight){n++}};return n
}
func(g *ExternalRunGate) oldestQueuedLocked(workspace string)string{
 var key string;var seq uint64
 for k,q:=range g.queue{if q.State==externalQueueWaiting&&q.Ref.Scope.WorkspaceRoot==workspace&&!g.queuePausedLocked(q.Ref)&&(key==""||q.Sequence<seq){key=k;seq=q.Sequence}}
 return key
}
func(g *ExternalRunGate) queueViewLocked(key string,q externalQueuedMessage)agentengine.QueuedMessageView{
 state:=q.State
 if state==externalQueueWaiting&&g.queuePausedLocked(q.Ref){state="paused"}
 if state==externalQueueDispatched{
  r:=g.records[key];h:=g.holds[key]
  switch{
  case h!=nil&&h.inflight:state="submitting"
  case r.Receipt.Certainty==agentengine.NotAccepted:state="not_accepted"
  case r.Settled:state="settled"
  case r.Receipt.Certainty==agentengine.Accepted:state="accepted"
  default:state="outcome_unknown"
  }
 }
 var wait,reservation *int64
 now:=time.Now().Unix()
 switch q.State{
 case externalQueueWaiting:wait=externalElapsedSeconds(q.EnqueuedAt,now)
 case externalQueueCancelled:wait=externalElapsedSeconds(q.EnqueuedAt,q.CancelledAt)
 case externalQueueDispatched:
  r:=g.records[key];wait=externalElapsedSeconds(q.EnqueuedAt,r.ReservedAt);end:=now;if r.Settled{end=r.SettledAt};reservation=externalElapsedSeconds(r.ReservedAt,end)
 }
 return agentengine.QueuedMessageView{MessageID:q.MessageID,Sequence:q.Sequence,State:state,RetryAvailable:state=="not_accepted"&&q.Request!=nil,RetriedAs:q.RetriedAs,WaitSeconds:wait,ReservationSeconds:reservation}
}
func(g *ExternalRunGate) Enqueue(ctx context.Context,engine agentengine.Engine,ref agentengine.SessionRef,req agentengine.SubmitRequest)(agentengine.QueuedMessageView,error){
 var zero agentengine.QueuedMessageView
 if e:=g.authorize(ctx,engine,ref,agentengine.ActionSubmit);e!=nil{return zero,e}
 if !validQueuedInput(req){return zero,agentengine.ErrScope}
 if req.Attachments!=nil{req.Attachments=append(make([]agentengine.AttachmentRef,0,len(req.Attachments)),req.Attachments...)}
 key,e:=externalRunKey(ref,req.MessageID);if e!=nil{return zero,e};digest,e:=operation.Digest(req);if e!=nil{return zero,e}
 g.mu.Lock();defer g.mu.Unlock()
 if g.closed||g.poisoned{return zero,operation.ErrStorage}
 if old,ok:=g.queue[key];ok{if old.Ref!=ref||old.Digest!=digest{return zero,agentengine.ErrConflict};return g.queueViewLocked(key,old),nil}
 if g.drainOnly{return zero,agentengine.ErrDisabled}
 if _,ok:=g.records[key];ok{return zero,agentengine.ErrConflict}
 pending:=g.pendingQueueLocked()
 if g.retainedQueueLocked()>=maxExternalQueuePending||len(g.queue)>=maxExternalRunRecords||len(g.records)+pending>=maxExternalRunRecords||g.queueSequence==^uint64(0){return zero,agentengine.ErrConflict}
 g.queueSequence++
 q:=externalQueuedMessage{Ref:ref,MessageID:req.MessageID,Digest:digest,State:externalQueueWaiting,Sequence:g.queueSequence,Request:&req,EnqueuedAt:time.Now().Unix()}
 g.queue[key]=q
 if e=g.persist();e!=nil{g.poisoned=true;return zero,operation.ErrStorage}
 return g.queueViewLocked(key,q),nil
}
func(g *ExternalRunGate) authorizeQueue(ctx context.Context,ref agentengine.SessionRef,action agentengine.Action)error{
 if g==nil||ctx==nil||ctx.Err()!=nil||ref.Engine==""||ref.Engine==agentengine.NativeEngine||ref.ConversationID==""||ref.Validate(ref.Scope,ref.Engine)!=nil{return agentengine.ErrScope}
 return g.auth.Authorize(ctx,ref.Scope,action,ref.ConversationID)
}
func(g *ExternalRunGate) QueuedMessages(ctx context.Context,ref agentengine.SessionRef)([]agentengine.QueuedMessageView,error){
 if e:=g.authorizeQueue(ctx,ref,agentengine.ActionObserve);e!=nil{return nil,e}
 g.mu.Lock();defer g.mu.Unlock()
 if g.closed||g.poisoned{return nil,operation.ErrStorage}
 out:=[]agentengine.QueuedMessageView{}
 for key,q:=range g.queue{if q.Ref==ref{out=append(out,g.queueViewLocked(key,q))}}
 sort.Slice(out,func(i,j int)bool{return out[i].Sequence<out[j].Sequence})
 return out,nil
}
func(g *ExternalRunGate) CancelQueued(ctx context.Context,ref agentengine.SessionRef,id string)(agentengine.QueuedMessageView,error){
 var zero agentengine.QueuedMessageView
 if e:=g.authorizeQueue(ctx,ref,agentengine.ActionSubmit);e!=nil{return zero,e}
 key,e:=externalRunKey(ref,id);if e!=nil{return zero,e}
 g.mu.Lock();defer g.mu.Unlock()
 if g.closed||g.poisoned{return zero,operation.ErrStorage}
 q,ok:=g.queue[key];if !ok||q.Ref!=ref{return zero,agentengine.ErrScope}
 if q.State==externalQueueCancelled{return g.queueViewLocked(key,q),nil}
 if q.State!=externalQueueWaiting{return zero,agentengine.ErrConflict}
 q.State=externalQueueCancelled;q.Request=nil;q.CancelledAt=externalEndTime(q.EnqueuedAt);g.queue[key]=q
 if e=g.persist();e!=nil{g.poisoned=true;return zero,operation.ErrStorage}
 return g.queueViewLocked(key,q),nil
}

// DispatchQueued attempts only fresh, explicitly queued user messages. A
// busy workspace, disabled engine, stale binding or denied scope leaves the
// record queued for inspection/cancellation. It never retries a dispatched
// record, and never generates agent continuation or provider retries.
func(g *ExternalRunGate) DispatchQueued(ctx context.Context,registry *agentengine.Registry,bindings *agentengine.BindingStore)error{
 if g==nil||ctx==nil||ctx.Err()!=nil||registry==nil||bindings==nil{return agentengine.ErrScope}
 g.mu.Lock()
 if g.closed||g.poisoned{g.mu.Unlock();return operation.ErrStorage}
 // MonitorQueue still runs terminal/recovery observation during drain.
 // Do not even probe queued sessions for a new admission.
 if g.drainOnly{g.mu.Unlock();return nil}
 candidates:=[]externalQueuedMessage{}
 occupied:=map[string]bool{}
 for _,r:=range g.records{if !r.Settled{occupied[r.Ref.Scope.WorkspaceRoot]=true}}
 for key,q:=range g.queue{if q.State==externalQueueWaiting&&!occupied[q.Ref.Scope.WorkspaceRoot]&&g.oldestQueuedLocked(q.Ref.Scope.WorkspaceRoot)==key{candidates=append(candidates,q)}}
 g.mu.Unlock()
 sort.Slice(candidates,func(i,j int)bool{return candidates[i].Sequence<candidates[j].Sequence})
 for _,q:=range candidates{
  if ctx.Err()!=nil{return ctx.Err()}
  if e:=g.authorizeQueue(ctx,q.Ref,agentengine.ActionSubmit);e!=nil{continue}
  b,e:=bindings.Get(q.Ref.Scope,q.Ref.ConversationID);if e!=nil||b.Ref!=q.Ref{continue}
  engine,e:=registry.Resolve(q.Ref.Engine);if e!=nil||engine==nil{continue}
  call,cancel:=context.WithTimeout(ctx,30*time.Second)
  if ready,ok:=engine.(agentengine.FreshMessageReadiness);ok{if e=ready.CheckFreshMessage(call,q.Ref);e!=nil{cancel();continue}}
  _,_ = g.submit(call,engine,q.Ref,*q.Request,true)
  cancel()
  g.mu.Lock();unavailable:=g.closed||g.poisoned;g.mu.Unlock()
  if unavailable{return operation.ErrStorage}
 }
 return nil
}

// MonitorQueue is the host user-message admission/terminal observation loop,
// not an agent loop. Runtime continuations remain owned by OpenCode.
func(g *ExternalRunGate) MonitorQueue(ctx context.Context,registry *agentengine.Registry,bindings *agentengine.BindingStore,interval time.Duration)error{
 if g==nil||ctx==nil||registry==nil||bindings==nil||interval<time.Second||interval>time.Minute{return agentengine.ErrScope}
 tick:=time.NewTicker(interval);defer tick.Stop()
 for{
  if e:=g.ReconcileUnknownSubmissions(ctx,registry,bindings);e!=nil{return e}
  if e:=g.ReconcileTerminals(ctx);e!=nil{return e}
  if e:=g.ObserveRunProgress(ctx,registry,bindings);e!=nil{return e}
  if e:=g.DispatchQueued(ctx,registry,bindings);e!=nil{return e}
  select{case <-ctx.Done():return ctx.Err();case <-tick.C:}
 }
}

// Queue pause is scoped to the immutable root conversation. It changes
// TaskDeck admission only, never OpenCode's context or native agent loop.
var _ agentengine.QueueControl=(*ExternalRunGate)(nil)
func(g *ExternalRunGate) queuePausedLocked(ref agentengine.SessionRef)bool{
 key,e:=externalRunKey(ref,"");if e!=nil{return true};_,ok:=g.pausedQueue[key];return ok
}
func(g *ExternalRunGate) setQueuePausedLocked(ref agentengine.SessionRef,paused bool)error{
 key,e:=externalRunKey(ref,"");if e!=nil{return e}
 old,exists:=g.pausedQueue[key];if exists&&old!=ref{return agentengine.ErrConflict}
 if exists==paused{return nil}
 if paused{
  if len(g.pausedQueue)>=maxExternalRunRecords{return operation.ErrStorage}
  g.pausedQueue[key]=ref
 }else{
  for k,r:=range g.records{if !r.Settled&&r.Ref==ref{if h:=g.holds[k];h!=nil&&(h.control||r.InactivityDetectedAt!=0){return errExternalRunBusy}}}
  delete(g.pausedQueue,key)
 }
 if e=g.persist();e!=nil{g.poisoned=true;return operation.ErrStorage};return nil
}
func(g *ExternalRunGate) QueuePaused(ctx context.Context,ref agentengine.SessionRef)(bool,error){
 if e:=g.authorizeQueue(ctx,ref,agentengine.ActionObserve);e!=nil{return false,e}
 g.mu.Lock();defer g.mu.Unlock();if g.closed||g.poisoned{return false,operation.ErrStorage}
 return g.queuePausedLocked(ref),nil
}
func(g *ExternalRunGate) SetQueuePaused(ctx context.Context,ref agentengine.SessionRef,paused bool)error{
 if e:=g.authorizeQueue(ctx,ref,agentengine.ActionSubmit);e!=nil{return e}
 g.mu.Lock();defer g.mu.Unlock();if g.closed||g.poisoned{return operation.ErrStorage}
 if g.drainOnly&&!paused{return agentengine.ErrDisabled}
 return g.setQueuePausedLocked(ref,paused)
}

// Observe unknown admission from a restored runtime with positive native
// correlation only. No dispatch, negative inference, new session or retry.
func(g *ExternalRunGate) ReconcileUnknownSubmissions(ctx context.Context,registry *agentengine.Registry,bindings *agentengine.BindingStore)error{
 if g==nil||ctx==nil||ctx.Err()!=nil||registry==nil||bindings==nil{return agentengine.ErrScope}
 g.mu.Lock();if g.closed||g.poisoned{g.mu.Unlock();return operation.ErrStorage}
 candidates:=[]externalRunRecord{}
 for key,r:=range g.records{
  h:=g.holds[key];if !r.Settled&&r.Receipt.Certainty==agentengine.Unknown&&h!=nil&&!h.inflight&&!h.control&&!h.settling{candidates=append(candidates,r)}
 }
 g.mu.Unlock()
 for _,r:=range candidates{
  if ctx.Err()!=nil{return ctx.Err()}
  if e:=g.authorizeQueue(ctx,r.Ref,agentengine.ActionObserve);e!=nil{continue}
  binding,e:=bindings.Get(r.Ref.Scope,r.Ref.ConversationID);if e!=nil||binding.Ref!=r.Ref{continue}
  engine,e:=registry.Resolve(r.Ref.Engine);if e!=nil||engine==nil{continue}
  if _,ok:=engine.(agentengine.SubmitReconciler);!ok{continue}
  probe,cancel:=context.WithTimeout(ctx,5*time.Second);_,_ = g.Reconcile(probe,engine,r.Ref,r.MessageID);cancel()
  g.mu.Lock();unavailable:=g.closed||g.poisoned;g.mu.Unlock();if unavailable{return operation.ErrStorage}
 }
 return nil
}

var _ agentengine.RejectedQueueRetry=(*ExternalRunGate)(nil)

// RetryRejected is an explicit new user admission. Preserve the old receipt
// and its one-way lineage; lost acknowledgements may inspect/repeat the
// exact replacement ID but cannot generate another retry of the old entry.
func(g *ExternalRunGate) RetryRejected(ctx context.Context,engine agentengine.Engine,ref agentengine.SessionRef,oldID,newID string)(agentengine.QueuedMessageView,error){
 var zero agentengine.QueuedMessageView
 if e:=g.authorize(ctx,engine,ref,agentengine.ActionSubmit);e!=nil{return zero,e}
 if oldID==""||newID==""||oldID==newID||len(oldID)>200||len(newID)>200{return zero,agentengine.ErrScope}
 oldKey,e:=externalRunKey(ref,oldID);if e!=nil{return zero,e};newKey,e:=externalRunKey(ref,newID);if e!=nil{return zero,e}
 g.mu.Lock();defer g.mu.Unlock()
 if g.closed||g.poisoned{return zero,operation.ErrStorage}
 q,ok:=g.queue[oldKey];if !ok||q.Ref!=ref{return zero,agentengine.ErrScope}
 r,ok:=g.records[oldKey];if !ok||!r.Settled||r.Receipt.Certainty!=agentengine.NotAccepted||q.State!=externalQueueDispatched{return zero,agentengine.ErrConflict}
 if q.RetriedAs!=""{if q.RetriedAs!=newID{return zero,agentengine.ErrConflict};n,ok:=g.queue[newKey];if !ok||n.Ref!=ref{return zero,operation.ErrStorage};return g.queueViewLocked(newKey,n),nil}
 if g.drainOnly{return zero,agentengine.ErrDisabled}
 if q.Request==nil{return zero,agentengine.ErrConflict}
 if _,ok=g.queue[newKey];ok{return zero,agentengine.ErrConflict};if _,ok=g.records[newKey];ok{return zero,agentengine.ErrConflict}
 if len(g.queue)>=maxExternalRunRecords||len(g.records)+g.pendingQueueLocked()>=maxExternalRunRecords||g.queueSequence==^uint64(0){return zero,agentengine.ErrConflict}
 req:=*q.Request;req.MessageID=newID
 if !validQueuedInput(req){return zero,agentengine.ErrScope}
 digest,e:=operation.Digest(req);if e!=nil{return zero,e}
 g.queueSequence++
 next:=externalQueuedMessage{Ref:ref,MessageID:newID,Digest:digest,State:externalQueueWaiting,Sequence:g.queueSequence,Request:&req,EnqueuedAt:time.Now().Unix()}
 q.Request=nil;q.RetriedAs=newID;g.queue[oldKey]=q;g.queue[newKey]=next
 if e=g.persist();e!=nil{g.poisoned=true;return zero,operation.ErrStorage}
 return g.queueViewLocked(newKey,next),nil
}

// DiscardRejected removes the retained unsent text while keeping the
// terminal rejection tombstone. It does not cancel an admitted run.
func(g *ExternalRunGate) DiscardRejected(ctx context.Context,ref agentengine.SessionRef,id string)(agentengine.QueuedMessageView,error){
 var zero agentengine.QueuedMessageView
 if e:=g.authorizeQueue(ctx,ref,agentengine.ActionSubmit);e!=nil{return zero,e}
 key,e:=externalRunKey(ref,id);if e!=nil{return zero,e}
 g.mu.Lock();defer g.mu.Unlock()
 if g.closed||g.poisoned{return zero,operation.ErrStorage}
 q,ok:=g.queue[key];if !ok||q.Ref!=ref{return zero,agentengine.ErrScope}
 r,ok:=g.records[key];if !ok||!r.Settled||r.Receipt.Certainty!=agentengine.NotAccepted||q.State!=externalQueueDispatched||q.RetriedAs!=""{return zero,agentengine.ErrConflict}
 if q.Request!=nil{q.Request=nil;g.queue[key]=q;if e=g.persist();e!=nil{g.poisoned=true;return zero,operation.ErrStorage}}
 return g.queueViewLocked(key,q),nil
}
