package server

import (
 "context"
 "errors"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/mcpbridge"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)

// recoverDurableMCPEffects repairs the journal/result -> primary-ledger
// crash window. Optional trusted observers may read authoritative remote
// settlement evidence, but never dispatch work or infer absent results. The primary lease is
// released only by the normal, independent terminal proof later.
func(g *ExternalRunGate) recoverDurableMCPEffects(ctx context.Context,bindings *agentengine.BindingStore,bridge *mcpbridge.Bridge)(int,error){
 if g==nil||bindings==nil||bridge==nil||ctx==nil||ctx.Err()!=nil{return 0,agentengine.ErrScope}
 if _,present:=mcpbridge.VerifiedCallerFromContext(ctx);present{return 0,agentengine.ErrScope}
 type candidate struct{id string;effect externalMCPEffect;ref agentengine.SessionRef}
 g.mu.Lock()
 if g.closed||g.poisoned{g.mu.Unlock();return 0,operation.ErrStorage}
 candidates:=[]candidate{}
 for id,effect:=range g.effects{
  if effect.Receipt.Certainty!=agentengine.Unknown{continue}
  record,ok:=g.records[effect.RunKey];hold:=g.holds[effect.RunKey]
  if !ok||record.Settled||hold==nil{g.mu.Unlock();return 0,operation.ErrStorage}
  if hold.inflight||hold.settling||hold.control||record.Receipt.Certainty!=agentengine.Accepted{continue}
  candidates=append(candidates,candidate{id,effect,record.Ref})
 }
 g.mu.Unlock()
 resolved:=0
 for _,c:=range candidates{
  if ctx.Err()!=nil{return resolved,ctx.Err()}
  if g.authorizeEffect(ctx,c.ref)!=nil{continue}
  binding,e:=bindings.Get(c.ref.Scope,c.ref.ConversationID)
  if e!=nil||binding.Ref!=c.ref{continue}
  // Individual evidence providers must honor cancellation. Bound one
  // remote observation so it cannot monopolize the recovery pass. Timeout
  // is never proof of acceptance or rejection, and causes no replay.
  probe,cancel:=context.WithTimeout(ctx,5*time.Second)
  receipt,e:=bridge.RecoverDurableEffect(probe,c.ref,c.id,c.effect.Tool,c.effect.Digest)
  probeErr:=probe.Err();cancel()
  if ctx.Err()!=nil{return resolved,ctx.Err()}
  if probeErr!=nil&&(e==nil||errors.Is(e,context.DeadlineExceeded)||errors.Is(e,context.Canceled)||errors.Is(e,operation.ErrUnknown)){continue}
  if errors.Is(e,operation.ErrUnknown)||errors.Is(e,operation.ErrBusy)||errors.Is(e,agentengine.ErrScope)||errors.Is(e,agentengine.ErrConflict){continue}
  if e!=nil{return resolved,e}
  binding,e=bindings.Get(c.ref.Scope,c.ref.ConversationID);if e!=nil||binding.Ref!=c.ref{continue}
  if g.authorizeEffect(ctx,c.ref)!=nil{continue}
  // FinishEffect verifies the exact immutable ledger effect/run binding,
  // current reservation and receipt shape, and fsyncs before returning.
  if e=g.FinishEffect(ctx,c.ref,c.id,c.effect.Tool,receipt);e!=nil{
   if errors.Is(e,operation.ErrUnknown)||errors.Is(e,agentengine.ErrScope)||errors.Is(e,agentengine.ErrConflict){continue};return resolved,e
  }
  resolved++
 }
 return resolved,nil
}
