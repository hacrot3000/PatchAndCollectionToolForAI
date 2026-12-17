//go:build linux && (amd64 || arm64)

package server

import (
 "context"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/api/v2"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/runtimehost"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)

// localExternalTerminal is restricted to the initial managed local profile
// with no external capability bridges. Built-in, evidence-gated local
// controls are fenced by the same primary reservation.
// The pinned host attestation must establish native terminal means no
// deferred dispatch. Kernel no-descendant observation alone is insufficient.
// A future MCP-enabled profile requires its own durable effect receipt fence.
type localExternalTerminal struct{
 dialect *pinnedExternalDialect
 gate *ExternalRunGate
 supervisor *runtimehost.Supervisor
 children *localExternalChildren
}
var _ opencode.TerminalPolicy=(*localExternalTerminal)(nil)
var _ opencode.TerminalSealVerifier=(*localExternalTerminal)(nil)

func(p *localExternalTerminal) VerifyTerminalDialect(ctx context.Context,ref agentengine.SessionRef,r runtimehost.Runtime)error{
 if p==nil||p.dialect==nil||p.gate==nil||p.supervisor==nil||ref.Engine!=agentengine.OpenCodeEngine||
  ref.Validate(ref.Scope,ref.Engine)!=nil||ref.RuntimeID!=r.Intent.RuntimeID||ref.RuntimeGeneration!=r.Intent.Generation{return operation.ErrUnknown}
 if e:=p.dialect.terminalEvidence();e!=nil{return e}
 _,_,e:=p.dialect.Verify(ctx,ref.Scope,r);return e
}
func validateLocalTerminalWitness(ref agentengine.SessionRef,receipt agentengine.SubmitReceipt,w []v2.TerminalWitness)error{
 // The restricted profile has no child capability policy. Never infer
 // child settlement or allow a different session's outcome as evidence.
 if receipt.Certainty!=agentengine.Accepted||len(w)!=1||w[0].SessionID!=ref.ExternalID||
  w[0].UserMessageID!=receipt.ExternalMessageID||w[0].IdleMessageID==""||
  w[0].IdleMessageID==w[0].UserMessageID||w[0].Created<=0{return operation.ErrUnknown}
 switch w[0].Outcome{case "succeeded","failed","interrupted":return nil;default:return operation.ErrUnknown}
}
func(p *localExternalTerminal) SealEffects(ctx context.Context,ref agentengine.SessionRef,id string,w []v2.TerminalWitness)(string,error){
 if p==nil||p.supervisor==nil||p.gate==nil||ctx==nil||ctx.Err()!=nil{return "",operation.ErrUnknown}
 receipt,e:=p.gate.terminalReservation(ctx,ref,id);if e!=nil{return "",e}
 if len(w)==0{return "",operation.ErrUnknown}
 if e=validateLocalTerminalWitness(ref,receipt,w[:1]);e!=nil{return "",e}
 r,e:=p.supervisor.Lookup(ctx,ref.Scope);if e!=nil{return "",e}
 if e=p.VerifyTerminalDialect(ctx,ref,r);e!=nil{return "",e}
 if p.children==nil{
  if len(w)!=1{return "",operation.ErrUnknown}
 }else{
  if e=p.children.VerifyChildren(ctx,ref.Scope,r);e!=nil{return "",e}
  loc,_,e:=p.dialect.Verify(ctx,ref.Scope,r);if e!=nil{return "",e}
  tree,e:=r.Client.Children(ctx,ref.ExternalID,loc);if e!=nil{return "",e}
  if e=p.children.AuthorizeChildTree(ctx,ref,tree);e!=nil{return "",e}
  if e=validateLocalChildWitnesses(ref,w,tree);e!=nil{return "",e}
 }
 if e=r.Client.RuntimeQuiescent(ctx);e!=nil{return "",e}
 if e=p.supervisor.VerifyNoDescendants(ctx,ref.Scope,r);e!=nil{return "",e}
 current,e:=p.gate.terminalReservation(ctx,ref,id);if e!=nil||current!=receipt{return "",operation.ErrUnknown}
 digest,e:=operation.Digest(struct{
  Ref agentengine.SessionRef
  MessageID string
  Receipt agentengine.SubmitReceipt
  Witnesses []v2.TerminalWitness
  Launch runtimehost.LaunchIntent
  Process runtimehost.ProcessIdentity
  EvidencePin string
 }{ref,id,receipt,w,r.Intent,r.Process,p.dialect.profile.DialectReportSHA256})
 if e!=nil{return "",e};return "local-terminal:"+digest,nil
}
func(p *localExternalTerminal) VerifySeal(ctx context.Context,ref agentengine.SessionRef,id string,w []v2.TerminalWitness,seal string)error{
 actual,e:=p.SealEffects(ctx,ref,id,w);if e!=nil||actual!=seal{return operation.ErrUnknown};return nil
}
