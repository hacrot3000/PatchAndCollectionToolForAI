package server

import(
 "context"
 "encoding/json"
 "unicode/utf8"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)
var _ agentengine.SettledTextAdmission=(*ExternalRunGate)(nil)

// The settled history must come from an immutable exact root binding and
// positive terminal evidence for every admitted user message. Take the
// same workspace lease used by execution; never infer settlement from idle.
func(g *ExternalRunGate) ReadSettledHistory(ctx context.Context,engine agentengine.Engine,ref agentengine.SessionRef)(agentengine.SettledText,error){
 var zero agentengine.SettledText
 if e:=g.authorize(ctx,engine,ref,agentengine.ActionObserve);e!=nil{return zero,e}
 reader,ok:=engine.(agentengine.SettledTextReader);if !ok{return zero,agentengine.ErrUnsupported}
 g.mu.Lock()
 if g.closed||g.poisoned{g.mu.Unlock();return zero,operation.ErrStorage}
 accepted:=[]string{}
 for _,r:=range g.records{
  if !r.Settled&&(r.Ref.Scope.WorkspaceRoot==ref.Scope.WorkspaceRoot||r.Ref.Scope==ref.Scope&&r.Ref.RuntimeID==ref.RuntimeID&&r.Ref.RuntimeGeneration==ref.RuntimeGeneration){g.mu.Unlock();return zero,errExternalRunBusy}
  if r.Ref==ref&&r.Receipt.Certainty==agentengine.Accepted{
   if !r.Settled||r.Evidence==""{g.mu.Unlock();return zero,operation.ErrUnknown}
   accepted=append(accepted,r.Receipt.ExternalMessageID)
  }
 }
 for _,q:=range g.queue{if q.Ref==ref&&q.State==externalQueueWaiting{g.mu.Unlock();return zero,errExternalRunBusy}}
 if len(accepted)==0||len(accepted)>100{g.mu.Unlock();return zero,agentengine.ErrUnsupported}
 release,e:=acquireExternalPrimary(ctx,ref.Scope.WorkspaceRoot);if e!=nil{g.mu.Unlock();return zero,e}
 g.idleControls++;g.mu.Unlock()
 defer func(){release();g.mu.Lock();g.idleControls--;g.mu.Unlock()}()
 rows,e:=reader.ReadSettledText(ctx,ref,accepted);if e!=nil{return zero,e}
 if len(rows)==0||len(rows)>4096{return zero,agentengine.ErrUnsupported}
 total:=0
 for _,row:=range rows{
  if (row.Role!="user"&&row.Role!="assistant")||!utf8.ValidString(row.Text)||len(row.Text)>agentengine.MaxSettledTextBytes-total{return zero,agentengine.ErrScope}
  total+=len(row.Text)
 }
 raw,e:=json.Marshal(rows);if e!=nil||len(raw)>agentengine.MaxSettledTextBytes{return zero,agentengine.ErrUnsupported}
 // Existing reject-only scrubber is best effort; owner review is still
 // required before publishing. Never mutate or persist native history here.
 if e=inspectExternalJSON(ctx,raw);e!=nil{return zero,agentengine.ErrScope}
 if e=g.authorize(ctx,engine,ref,agentengine.ActionObserve);e!=nil{return zero,e}
 fingerprint,e:=operation.Digest(rows);if e!=nil{return zero,e}
 g.mu.Lock();defer g.mu.Unlock()
 if g.closed||g.poisoned{return zero,operation.ErrStorage}
 for _,q:=range g.queue{if q.Ref==ref&&q.State==externalQueueWaiting{return zero,errExternalRunBusy}}
 return agentengine.SettledText{Coverage:agentengine.SettledRootTextCoverage,Fingerprint:fingerprint,Rows:rows},nil
}
