package server

import (
 "context"
 "crypto/rand"
 "encoding/hex"
 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/egress"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)

const maxExternalProviderAttempts=16384
type externalProviderAttempt struct {
 RunKey, PayloadSHA256, State string
 HTTPStatus int
}
func validAttemptHex(s string,n int)bool{
 if len(s)!=n*2{return false};b,e:=hex.DecodeString(s);return e==nil&&len(b)==n&&hex.EncodeToString(b)==s
}
func validateExternalAttempts(state externalRunLedger)error{
 if len(state.Attempts)>maxExternalProviderAttempts{return operation.ErrStorage}
 for id,a:=range state.Attempts{
  r,ok:=state.Records[a.RunKey]
  if !ok||!validAttemptHex(id,16)||!validAttemptHex(a.PayloadSHA256,32)||r.Receipt.Certainty==agentengine.NotAccepted{return operation.ErrStorage}
  switch a.State{
  case "sending":if a.HTTPStatus!=0||r.Settled{return operation.ErrStorage}
  case "response_complete":if a.HTTPStatus<200||a.HTTPStatus>=300{return operation.ErrStorage}
  case "rejected":if !agentchat.DefiniteProviderHTTPRejection(a.HTTPStatus){return operation.ErrStorage}
  default:return operation.ErrStorage
  }
 };return nil
}
func(g *ExternalRunGate) hasProviderAttempt(key string)bool{for _,a:=range g.attempts{if a.RunKey==key{return true}};return false}
func(g *ExternalRunGate) unresolvedProviderAttempt(key string)bool{for _,a:=range g.attempts{if a.RunKey==key&&a.State=="sending"{return true}};return false}

// Sending is durable before RoundTrip. Never replay or infer rejection
// from timeout, disconnect or native idle.
func(g *ExternalRunGate) beginProviderAttempt(ctx context.Context,grant egress.Grant,digest string)(func(egress.AttemptOutcome)error,error){
 if !validAttemptHex(digest,32){return nil,egress.ErrDenied}
 if _,e:=g.pinnedProviderRef(ctx,grant);e!=nil{return nil,e}
 lease,_:=ctx.Value(externalEgressContextKey{}).(*externalEgressLease)
 var random [16]byte;if _,e:=rand.Read(random[:]);e!=nil{return nil,egress.ErrDenied};id:=hex.EncodeToString(random[:])
 g.mu.Lock()
 if g.poisoned||g.closed||!lease.active||g.holds[lease.key]!=lease.hold||lease.hold.settling||len(g.attempts)>=maxExternalProviderAttempts{g.mu.Unlock();return nil,egress.ErrDenied}
 if _,exists:=g.attempts[id];exists{g.mu.Unlock();return nil,egress.ErrDenied}
 if lease.attemptStarted{g.mu.Unlock();return nil,egress.ErrDenied}
 lease.attemptStarted=true
 a:=externalProviderAttempt{RunKey:lease.key,PayloadSHA256:digest,State:"sending"};g.attempts[id]=a
 if e:=g.persist();e!=nil{g.poisoned=true;g.mu.Unlock();return nil,operation.ErrStorage};g.mu.Unlock()
 return func(outcome egress.AttemptOutcome)error{
  g.mu.Lock();defer g.mu.Unlock()
  current,ok:=g.attempts[id];if g.poisoned||g.closed||!ok||current!=a||!lease.active||g.holds[lease.key]!=lease.hold{return operation.ErrUnknown}
  if outcome.Complete&&outcome.HTTPStatus>=200&&outcome.HTTPStatus<300{current.State="response_complete"}else if !outcome.Complete&&agentchat.DefiniteProviderHTTPRejection(outcome.HTTPStatus){current.State="rejected"}else{return nil}
  current.HTTPStatus=outcome.HTTPStatus;g.attempts[id]=current
  if e:=g.persist();e!=nil{g.poisoned=true;return operation.ErrStorage};return nil
 },nil
}
var _ egress.AttemptJournal=(*ExternalProviderAccess)(nil)
func(a *ExternalProviderAccess) BeginAttempt(ctx context.Context,g egress.Grant,digest string)(func(egress.AttemptOutcome)error,error){
 if e:=a.CheckLive(ctx,g);e!=nil{return nil,e}
 return a.Runs.beginProviderAttempt(ctx,g,digest)
}
