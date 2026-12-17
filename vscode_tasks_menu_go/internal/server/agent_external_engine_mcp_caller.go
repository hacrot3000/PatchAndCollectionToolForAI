package server

import (
 "context"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/mcpbridge"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/runtimehost"
)

// ExternalMCPCallerAdmission validates the trusted signed root caller
// against real host state, never a session selected by the model. Child
// capabilities remain disabled until an independently verified child
// binding/lineage grant exists. This code alone does not enable MCP.
type ExternalMCPCallerAdmission struct{
 Gate *ExternalRunGate
 Bindings *agentengine.BindingStore
 Supervisor *runtimehost.Supervisor
 Dialect opencode.DialectAdmission
}
var _ mcpbridge.CallerAdmission=(*ExternalMCPCallerAdmission)(nil)

func externalMCPCallerMatches(ctx context.Context,ref agentengine.SessionRef,key string)bool{
 p,ok:=mcpbridge.VerifiedCallerFromContext(ctx)
 // Internal trusted service calls and owner browser decisions have no
 // native transport proof; they retain their existing distinct admission.
 // Never substitute a different reservation for an authenticated caller.
 return !ok||p.Ref==ref&&p.RunKey==key&&p.ExpiresAt>time.Now().Unix()
}

func(g *ExternalRunGate) verifyMCPCallerLocked(p mcpbridge.CallerProof)error{
 if g.closed||g.poisoned||p.ExpiresAt<=time.Now().Unix()||p.Ref.Engine!=agentengine.OpenCodeEngine||p.Ref.Validate(p.Ref.Scope,p.Ref.Engine)!=nil{return agentengine.ErrScope}
 record,ok:=g.records[p.RunKey];h:=g.holds[p.RunKey]
 if !ok||h==nil||record.Ref!=p.Ref||record.Settled||h.settling||h.inflight||
 record.Receipt.Certainty!=agentengine.Accepted{return agentengine.ErrScope}
 return nil
}
func(g *ExternalRunGate) verifyMCPCaller(ctx context.Context,p mcpbridge.CallerProof)error{
 if g==nil||ctx==nil||ctx.Err()!=nil{return agentengine.ErrScope}
 if e:=g.auth.Authorize(ctx,p.Ref.Scope,agentengine.ActionMCP,p.Ref.ConversationID);e!=nil{return e}
 g.mu.Lock();defer g.mu.Unlock()
 return g.verifyMCPCallerLocked(p)
}
func(a *ExternalMCPCallerAdmission)VerifyCaller(ctx context.Context,p mcpbridge.CallerProof)error{
 if a==nil||a.Gate==nil||a.Bindings==nil||a.Supervisor==nil||a.Dialect==nil{return agentengine.ErrDisabled}
 if e:=a.Gate.verifyMCPCaller(ctx,p);e!=nil{return e}
 ref:=p.Ref
 binding,e:=a.Bindings.Get(ref.Scope,ref.ConversationID)
 if e!=nil||binding.Ref!=ref{return agentengine.ErrScope}
 runtime,e:=a.Supervisor.Lookup(ctx,ref.Scope)
 if e!=nil||runtime.Client==nil||runtime.Intent.RuntimeID!=ref.RuntimeID||runtime.Intent.Generation!=ref.RuntimeGeneration{return agentengine.ErrScope}
 loc,_,e:=a.Dialect.Verify(ctx,ref.Scope,runtime)
 if e!=nil||loc.Directory!=ref.Scope.WorkspaceRoot||loc.ProjectID==""{return agentengine.ErrScope}
 if e=runtime.Client.Probe(ctx);e!=nil{return e}
 // Recheck binding and lease after the native probe, since the previous
 // admission may have settled while the probe was in flight.
 binding,e=a.Bindings.Get(ref.Scope,ref.ConversationID)
 if e!=nil||binding.Ref!=ref{return agentengine.ErrScope}
 return a.Gate.verifyMCPCaller(ctx,p)
}
