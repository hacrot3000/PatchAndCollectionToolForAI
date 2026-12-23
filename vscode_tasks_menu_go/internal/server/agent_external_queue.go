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
 if len(state.Queue)>maxExternalRunRecords{return operation.ErrStorage}
 seen:=map[uint64]bool{};pending:=0
 for key,q:=range state.Queue{
  expected,e:=externalRunKey(q.Ref,q.MessageID)
  if e!=nil||expected!=key||q.Ref.Engine==""||q.Ref.Engine==agentengine.NativeEngine||q.Ref.Validate(q.Ref.Scope,q.Ref.Engine)!=nil||q.Ref.ConversationID==""||q.MessageID==""||len(q.MessageID)>200||len(q.Digest)!=64||q.Sequence==0||q.Sequence>state.QueueSequence||seen[q.Sequence]{return operation.ErrStorage}
  seen[q.Sequence]=true
  r,exists:=state.Records[key]
  switch q.State{
  case externalQueueWaiting:
   pending++
   if exists||q.Request==nil||q.Request.MessageID!=q.MessageID||!validQueuedInput(*q.Request){return operation.ErrStorage}
   digest,e:=operation.Digest(*q.Request);if e!=nil||digest!=q.Digest{return operation.ErrStorage}
  case externalQueueDispatched:
   if q.Request!=nil||!exists||r.Ref!=q.Ref||r.Digest!=q.Digest||r.MessageID!=q.MessageID{return operation.ErrStorage}
  case externalQueueCancelled:
   if q.Request!=nil||exists{return operation.ErrStorage}
  default:return operation.ErrStorage
  }
 }
 if pending>maxExternalQueuePending||pending+len(state.Records)>maxExternalRunRecords{return operation.ErrStorage}
 return nil
}
func(g *ExternalRunGate) pendingQueueLocked()int{
 n:=0;for _,q:=range g.queue{if q.State==externalQueueWaiting{n++}};return n
}
func(g *ExternalRunGate) oldestQueuedLocked(workspace string)string{
 var key string;var seq uint64
 for k,q:=range g.queue{if q.State==externalQueueWaiting&&q.Ref.Scope.WorkspaceRoot==workspace&&(key==""||q.Sequence<seq){key=k;seq=q.Sequence}}
 return key
}
func(g *ExternalRunGate) queueViewLocked(key string,q externalQueuedMessage)agentengine.QueuedMessageView{
 state:=q.State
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
 return agentengine.QueuedMessageView{MessageID:q.MessageID,Sequence:q.Sequence,State:state}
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
 if _,ok:=g.records[key];ok{return zero,agentengine.ErrConflict}
 pending:=g.pendingQueueLocked()
 if pending>=maxExternalQueuePending||len(g.queue)>=maxExternalRunRecords||len(g.records)+pending>=maxExternalRunRecords||g.queueSequence==^uint64(0){return zero,agentengine.ErrConflict}
 g.queueSequence++
 q:=externalQueuedMessage{Ref:ref,MessageID:req.MessageID,Digest:digest,State:externalQueueWaiting,Sequence:g.queueSequence,Request:&req}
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
 q.State=externalQueueCancelled;q.Request=nil;g.queue[key]=q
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
 candidates:=[]externalQueuedMessage{}
 for key,q:=range g.queue{if q.State==externalQueueWaiting&&g.oldestQueuedLocked(q.Ref.Scope.WorkspaceRoot)==key{candidates=append(candidates,q)}}
 g.mu.Unlock()
 sort.Slice(candidates,func(i,j int)bool{return candidates[i].Sequence<candidates[j].Sequence})
 for _,q:=range candidates{
  if ctx.Err()!=nil{return ctx.Err()}
  if e:=g.authorizeQueue(ctx,q.Ref,agentengine.ActionSubmit);e!=nil{continue}
  b,e:=bindings.Get(q.Ref.Scope,q.Ref.ConversationID);if e!=nil||b.Ref!=q.Ref{continue}
  engine,e:=registry.Resolve(q.Ref.Engine);if e!=nil||engine==nil{continue}
  call,cancel:=context.WithTimeout(ctx,30*time.Second)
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
  if e:=g.ReconcileTerminals(ctx);e!=nil{return e}
  if e:=g.DispatchQueued(ctx,registry,bindings);e!=nil{return e}
  select{case <-ctx.Done():return ctx.Err();case <-tick.C:}
 }
}
