package server

import (
 "context"
 "sort"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)

const externalRecentRunLimit=20
var _ agentengine.RunHistoryInspector=(*ExternalRunGate)(nil)

// RunHistory is a bounded, exact-binding projection of durable host records.
// No native API call or runtime starts, no success inference from settlement.
func(g *ExternalRunGate) RunHistory(ctx context.Context,ref agentengine.SessionRef)(agentengine.RunHistoryView,error){
 var empty agentengine.RunHistoryView
 if g==nil||ctx==nil||ctx.Err()!=nil{return empty,agentengine.ErrScope}
 if e:=g.authorizeQueue(ctx,ref,agentengine.ActionObserve);e!=nil{return empty,e}
 g.mu.Lock();defer g.mu.Unlock()
 if g.closed||g.poisoned{return empty,operation.ErrStorage}
 type entry struct{key string;record externalRunRecord}
 records:=[]entry{};view:=agentengine.RunHistoryView{Recent:[]agentengine.RunTimingView{}}
 for key,r:=range g.records{
  if r.Ref!=ref{continue}
  records=append(records,entry{key,r});view.Records++
  switch r.Receipt.Certainty{case agentengine.Accepted:view.Accepted++;case agentengine.NotAccepted:view.NotAccepted++;case agentengine.Unknown:view.Unknown++;default:return empty,operation.ErrStorage}
  if r.Settled{view.Settled++}else{view.Active++}
 }
 sort.Slice(records,func(i,j int)bool{
  a,b:=records[i].record,records[j].record
  if a.ReservedAt!=b.ReservedAt{return a.ReservedAt>b.ReservedAt}
  // Old records have no chronology witness; ties are deterministic only.
  return a.MessageID<b.MessageID
 })
 if len(records)>externalRecentRunLimit{records=records[:externalRecentRunLimit];view.Truncated=true}
 now:=time.Now().Unix()
 for _,entry:=range records{
  r:=entry.record;end:=now;if r.Settled{end=r.SettledAt}
  item:=agentengine.RunTimingView{MessageID:r.MessageID,Certainty:r.Receipt.Certainty,Settled:r.Settled,ReservationSeconds:externalElapsedSeconds(r.ReservedAt,end)}
  if q,ok:=g.queue[entry.key];ok&&q.Ref==ref&&q.State==externalQueueDispatched{item.Queued=true;item.WaitSeconds=externalElapsedSeconds(q.EnqueuedAt,r.ReservedAt)}
  view.Recent=append(view.Recent,item)
 }
 return view,nil
}
