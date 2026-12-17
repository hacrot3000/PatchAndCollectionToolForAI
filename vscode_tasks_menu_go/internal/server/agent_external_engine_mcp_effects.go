package server

import (
 "context"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/mcpbridge"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)

const maxExternalMCPEffects=8192
type externalMCPEffect struct{
 RunKey,Tool,Digest string
 Receipt agentengine.SubmitReceipt
}
var _ mcpbridge.EffectAdmission=(*ExternalRunGate)(nil)
func validExternalEffectID(id string)bool{return strings.HasPrefix(id,"tdmcp_")&&validAttemptHex(strings.TrimPrefix(id,"tdmcp_"),32)}
func validateExternalMCPEffects(state externalRunLedger)error{
 if len(state.Effects)>maxExternalMCPEffects{return operation.ErrStorage}
 for id,v:=range state.Effects{
  r,ok:=state.Records[v.RunKey]
  if !ok||!validExternalEffectID(id)||!validAttemptHex(v.Digest,32)||v.Tool==""||len(v.Tool)>64||r.Receipt.Certainty==agentengine.NotAccepted{return operation.ErrStorage}
  switch v.Receipt.Certainty{
  case agentengine.Unknown:if r.Settled||v.Receipt.ExternalMessageID!=""||v.Receipt.Correlation!=""{return operation.ErrStorage}
  case agentengine.NotAccepted:if v.Receipt.ExternalMessageID!=""||v.Receipt.Correlation!=""{return operation.ErrStorage}
  case agentengine.Accepted:if !validAttemptHex(v.Receipt.ExternalMessageID,32)||v.Receipt.Correlation!=id{return operation.ErrStorage}
  default:return operation.ErrStorage
  }
 }
 return nil
}
func(g *ExternalRunGate) hasMCPEffect(key string)bool{for _,v:=range g.effects{if v.RunKey==key{return true}};return false}
func(g *ExternalRunGate) unresolvedMCPEffect(key string)bool{for _,v:=range g.effects{if v.RunKey==key&&v.Receipt.Certainty==agentengine.Unknown{return true}};return false}
func(g *ExternalRunGate) authorizeEffect(ctx context.Context,ref agentengine.SessionRef)error{
 if g==nil||ctx==nil||ctx.Err()!=nil||ref.Validate(ref.Scope,agentengine.OpenCodeEngine)!=nil||ref.ConversationID==""{return agentengine.ErrScope}
 return g.auth.Authorize(ctx,ref.Scope,agentengine.ActionMCP,ref.ConversationID)
}
// BeginEffect is invoked inside the MCP operation journal dispatch callback,
// before any real service call. Unknown is persisted in the same durable
// run ledger as the primary lease, so restart cannot forget pending effects.
func(g *ExternalRunGate) BeginEffect(ctx context.Context,ref agentengine.SessionRef,req agentengine.MCPRequest)error{
 if e:=g.authorizeEffect(ctx,ref);e!=nil{return e}
 if !validExternalEffectID(req.OperationID)||req.Tool==""||len(req.Tool)>64||len(req.Arguments)>256<<10{return agentengine.ErrScope}
 digest,e:=operation.Digest(req);if e!=nil{return e}
 g.mu.Lock();defer g.mu.Unlock()
 if g.poisoned||g.closed{return operation.ErrStorage}
 if _,ok:=g.effects[req.OperationID];ok{return operation.ErrUnknown}
 key:=""
 for id,r:=range g.records{
  if r.Settled||r.Ref!=ref{continue}
  h:=g.holds[id];if key!=""||h==nil||h.settling||g.unresolvedMCPEffect(id){return operation.ErrUnknown}
  key=id
 }
 if key==""||!externalMCPCallerMatches(ctx,ref,key)||len(g.effects)>=maxExternalMCPEffects{return operation.ErrUnknown}
 g.effects[req.OperationID]=externalMCPEffect{RunKey:key,Tool:req.Tool,Digest:digest,Receipt:agentengine.SubmitReceipt{Certainty:agentengine.Unknown}}
 if e=g.persist();e!=nil{g.poisoned=true;return operation.ErrStorage};return nil
}
// FinishEffect accepts only evidence from the trusted bridge after its own
// operation journal and result receipt are durable. Never uses the model's
// reported success or an idle native session. A missing record is safe only
// for a positively rejected operation which never reached BeginEffect.
func(g *ExternalRunGate) FinishEffect(ctx context.Context,ref agentengine.SessionRef,id,tool string,receipt agentengine.SubmitReceipt)error{
 if e:=g.authorizeEffect(ctx,ref);e!=nil{return e}
 if !validExternalEffectID(id)||tool==""||len(tool)>64{return agentengine.ErrScope}
 switch receipt.Certainty{
 case agentengine.NotAccepted:if receipt.ExternalMessageID!=""||receipt.Correlation!=""{return agentengine.ErrScope}
 case agentengine.Accepted:if !validAttemptHex(receipt.ExternalMessageID,32)||receipt.Correlation!=id{return agentengine.ErrScope}
 default:return operation.ErrUnknown
 }
 g.mu.Lock();defer g.mu.Unlock()
 if g.poisoned||g.closed{return operation.ErrStorage}
 effect,ok:=g.effects[id];if !ok{if receipt.Certainty==agentengine.NotAccepted{return nil};return operation.ErrUnknown}
 r,ok:=g.records[effect.RunKey];if !ok||r.Ref!=ref||effect.Tool!=tool||!externalMCPCallerMatches(ctx,ref,effect.RunKey){return agentengine.ErrScope}
 if effect.Receipt.Certainty!=agentengine.Unknown{if effect.Receipt==receipt{return nil};return agentengine.ErrConflict}
 h:=g.holds[effect.RunKey];if r.Settled||h==nil||h.settling{return operation.ErrUnknown}
 effect.Receipt=receipt;g.effects[id]=effect
 if e:=g.persist();e!=nil{g.poisoned=true;return operation.ErrStorage};return nil
}
