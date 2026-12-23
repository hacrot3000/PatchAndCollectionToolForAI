package server

import (
 "context"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)

const defaultExternalInactivityTimeout=600*time.Second
const externalProgressPollInterval=10*time.Second
// Never treat a disconnected/suspended observer as proof of inactivity.
const externalProgressMaxGap=2*time.Minute

func externalInactivityDuration(seconds int64)(time.Duration,error){
 if seconds==0{return defaultExternalInactivityTimeout,nil}
 if seconds<30||seconds>86400{return 0,agentengine.ErrScope}
 return time.Duration(seconds)*time.Second,nil
}

// A progress digest is process-local, discarded on restart; it is never
// exposed or used for replay/acceptance/terminal proof. The durable timeout
// flag records only a host observation and queue admission fence.
type externalProgressWatch struct{
 state,digest string
 lastProbe,unchangedSince time.Time
}

type externalProgressSample struct{state,digest string}

func externalProgressOf(s agentengine.Snapshot)(externalProgressSample,error){
 // Pending forms/permissions and native retry are not inactivity timeouts.
 state:=s.Status
 for _,pending:=range s.Pending{
  if pending.Kind=="permission"{state=agentengine.WaitingPermission;break}
  if pending.Kind=="form"||pending.Kind=="question"{state=agentengine.WaitingUser}
 }
 if len(s.Pending)>0&&state==agentengine.Running{return externalProgressSample{state:"waiting_interaction"},nil}
 if state!=agentengine.Running{
  switch state{case agentengine.Queued,agentengine.Submitting,agentengine.WaitingPermission,agentengine.WaitingUser,agentengine.RetryingNative,agentengine.Idle,agentengine.Interrupted,agentengine.OutcomeUnknown,agentengine.Failed,agentengine.Cancelled:return externalProgressSample{state:string(state)},nil}
  return externalProgressSample{state:"observation_unavailable"},nil
 }
 for _,child:=range s.Children{
  switch child.Status{
  case agentengine.Running,agentengine.Idle,agentengine.Interrupted,agentengine.Failed,agentengine.Cancelled:
  case agentengine.WaitingPermission,agentengine.WaitingUser,agentengine.RetryingNative,agentengine.OutcomeUnknown,agentengine.Submitting,agentengine.Queued:return externalProgressSample{state:"child_"+string(child.Status)},nil
  default:return externalProgressSample{state:"child_observation_unavailable"},nil
  }
 }
 // The engine remains authoritative for native message data. Compare only
 // bounded projection observations in memory; don't retain text or rebuild
 // native context. Changes indicate observable progress, not completion.
 digest,e:=operation.Digest(s);if e!=nil{return externalProgressSample{},e}
 return externalProgressSample{state:string(agentengine.Running),digest:digest},nil
}

// Called with the run gate lock held, exact current record and hold verified.
// Timeout pauses new TaskDeck queue dispatch, but does not interrupt a native
// turn, release any reservation, or authorize a retry.
func(g *ExternalRunGate) applyExternalProgressLocked(key string,r externalRunRecord,h *externalRunHold,s externalProgressSample,now time.Time)error{
 w:=&h.watchdog
 if s.state==""{s.state="observation_unavailable"}
 gap:=now.Sub(w.lastProbe)
 continuous:=!w.lastProbe.IsZero()&&gap>=0&&gap<=externalProgressMaxGap
 if s.state!=string(agentengine.Running)||s.digest==""{
  *w=externalProgressWatch{state:s.state,lastProbe:now};return nil
 }
 if !continuous||w.state!=s.state||w.digest!=s.digest||w.unchangedSince.IsZero(){
  *w=externalProgressWatch{state:s.state,digest:s.digest,lastProbe:now,unchangedSince:now};return nil
 }
 w.lastProbe=now
 if r.InactivityDetectedAt!=0||now.Sub(w.unchangedSince)<g.inactivityTimeout{return nil}
 pauseKey,e:=externalRunKey(r.Ref,"");if e!=nil{return e}
 if old,exists:=g.pausedQueue[pauseKey];exists&&old!=r.Ref{return agentengine.ErrConflict}else if !exists&&len(g.pausedQueue)>=maxExternalRunRecords{return operation.ErrStorage}
 // Persist both together. A failure poisons admission rather than dropping
 // the fence or claiming a native timeout/interrupt occurred.
 r.InactivityDetectedAt=now.Unix()
 if r.InactivityDetectedAt<=0{return operation.ErrStorage}
 g.records[key]=r;g.pausedQueue[pauseKey]=r.Ref
 if e=g.persist();e!=nil{g.poisoned=true;return operation.ErrStorage}
 return nil
}

type externalProgressCandidate struct{key string;record externalRunRecord;hold *externalRunHold;epoch uint64}

// Read-only bounded observation runs independently of browser/SSE. It checks
// exact binding and current membership before and after the native read.
func(g *ExternalRunGate) ObserveRunProgress(ctx context.Context,registry *agentengine.Registry,bindings *agentengine.BindingStore)error{
 if g==nil||ctx==nil||ctx.Err()!=nil||registry==nil||bindings==nil{return agentengine.ErrScope}
 now:=time.Now()
 g.mu.Lock()
 if g.closed||g.poisoned{g.mu.Unlock();return operation.ErrStorage}
 candidates:=[]externalProgressCandidate{}
 for key,r:=range g.records{
  h:=g.holds[key]
  if r.Settled||r.Receipt.Certainty!=agentengine.Accepted||h==nil||h.inflight||h.settling||h.control{continue}
  if !h.watchdog.lastProbe.IsZero()&&now.Sub(h.watchdog.lastProbe)<externalProgressPollInterval{continue}
  candidates=append(candidates,externalProgressCandidate{key,r,h,h.progressEpoch})
 }
 g.mu.Unlock()
 for _,c:=range candidates{
  if ctx.Err()!=nil{return ctx.Err()}
  sample:=externalProgressSample{state:"observation_unavailable"}
  ref:=c.record.Ref
  probe,cancel:=context.WithTimeout(ctx,5*time.Second)
  if g.authorizeQueue(probe,ref,agentengine.ActionObserve)==nil{
   binding,e:=bindings.Get(ref.Scope,ref.ConversationID)
   engine,resolveErr:=registry.Resolve(ref.Engine)
   if e==nil&&binding.Ref==ref&&resolveErr==nil&&engine!=nil{
    snap,e:=engine.Snapshot(probe,ref)
    current,bindErr:=bindings.Get(ref.Scope,ref.ConversationID)
    if e==nil&&bindErr==nil&&current.Ref==ref&&g.authorizeQueue(probe,ref,agentengine.ActionObserve)==nil{
     if value,e:=externalProgressOf(snap);e==nil{sample=value}
    }
   }
  }
  cancel()
  g.mu.Lock()
  if g.closed||g.poisoned{g.mu.Unlock();return operation.ErrStorage}
  current,ok:=g.records[c.key];h:=g.holds[c.key]
  if ok&&current==c.record&&h==c.hold&&h.progressEpoch==c.epoch&&!h.inflight&&!h.settling&&!h.control{
   if e:=g.applyExternalProgressLocked(c.key,current,h,sample,time.Now());e!=nil{g.mu.Unlock();return e}
  }
  g.mu.Unlock()
 }
 return nil
}
