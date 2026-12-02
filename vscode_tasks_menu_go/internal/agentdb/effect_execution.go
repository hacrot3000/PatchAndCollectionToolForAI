package agentdb

import (
 "errors"
 "sort"
 "bletonfc/vscode_tasks_menu/internal/dbadapter"
)

// ErrEffectGraphDrift is only produced by trusted server observation of a
// pre-DML adapter refusal. Retire under the same scope lock, not recursively.
var ErrEffectGraphDrift=errors.New("reviewed database effect graph changed")

// WithDeleteEffectProof holds the per-conversation lock through dispatch.
// It projects only current in-memory grants for the exact resolved target,
// never a model-selected proof or historical receipt. A partial set is not
// sufficient for execution: the adapter requires exact full graph coverage.
func(m *Manager)WithDeleteEffectProof(s Scope,t Target,source string,fn func(dbadapter.AgentDeleteEffectProof)error)error{
 if !t.valid()||!ValidTable(source)||fn==nil{return ErrDenied}
 st,err:=m.get(s,false);if err!=nil{return ErrDenied}
 st.mu.Lock();defer st.mu.Unlock()
 if st.retired||!st.grants[grantKey{t,Choice{source,Delete}}]{return ErrDenied}
 p:=dbadapter.AgentDeleteEffectProof{Version:dbadapter.AgentEffectDiscoveryVersion,Catalog:t.Database,Source:source}
 for k:=range st.effectGrants{
  if k.Target!=t||k.Effect.Source!=source{continue}
  if p.GraphDigest!=""&&p.GraphDigest!=k.Digest{return ErrDenied}
  if k.Effect.Event!=Delete{return ErrDenied}
  p.GraphDigest=k.Digest
  p.Effects=append(p.Effects,dbadapter.AgentDeleteEffectRight{Target:k.Effect.Target,Constraint:k.Effect.Constraint,Rule:k.Effect.Rule,Operation:string(k.Effect.Operation)})
 }
 if dbadapter.ValidateAgentDeleteEffectProof(p)!=nil{return ErrDenied}
 sort.Slice(p.Effects,func(i,j int)bool{return p.Effects[i].Target<p.Effects[j].Target})
 err=fn(p)
 if errors.Is(err,ErrEffectGraphDrift){
  for k:=range st.effectGrants{if k.Target==t&&k.Effect.Source==source{delete(st.effectGrants,k)}}
  if p:=st.effectPending;p!=nil&&p.target==t&&p.Review.Effects[0].Source==source{st.effectPending=nil}
  if p:=st.pending;p!=nil&&p.combined!=nil&&p.target==t&&p.combined.review.Effects[0].Source==source{st.pending=nil}
 }
 return err
}
