package uce

import (
 "encoding/json"
 "strings"
)

// ScopedStaleRevisionCandidate recognizes only a mixed-version revision:
// retained original operations still target old F, while explicit revised
// operations reference a newly delivered native COLLECT F for the same path.
// Return an advisory, never a rewritten program. Other failures stay on
// the existing resolver/approval path. No new registry entry or pin.
func(r *Registry) ScopedStaleRevisionCandidate(scope RegistryScope,parent Ref,next *Proposal,expectedParent ...string)(*StaleCandidate,error){
 if len(expectedParent)>1{return nil,nil}
 if parent.Kind!=RefProposal||next==nil||next.Revision==nil||*next.Revision!=parent||len(next.Ops)>MaxOperations||len(next.Guards)!=0{return nil,nil}
 done,err:=r.begin();if err!=nil{return nil,err};defer done()
 pe,raw,err:=r.lookupLocked(scope,parent);if err!=nil{return nil,err}
 if len(expectedParent)==1&&digestBytes(raw)!=expectedParent[0]{return nil,nil}
 var stored StoredProposal
 if pe.Kind!="proposal"||json.Unmarshal(raw,&stored)!=nil||stored.ID!=parent.String()||stored.ValidateIdentity()!=nil||!validDigest(stored.PackageDigest)||stored.PackageDigest!=pe.PackageDigest{return nil,nil}
 // A candidate must not bypass unresolved or partially executed predecessor.
 // Stronger exact native receipt / queue retirement reconciliation is still
 // performed by the existing execution gateway; this is advisory only.
 if !stored.Terminal||!stored.EvidenceVerified||stored.NativeRunID==""||stored.MutationState!="UNCHANGED"||
  (stored.Status!="FAIL"&&stored.Status!="PREFLIGHT_FAIL")||
  (stored.Predecessor!=OutcomeNative&&stored.Predecessor!=OutcomeRetired&&stored.Predecessor!=OutcomeResolved){return nil,nil}
 original:=map[string]Operation{}
 for _,op:=range stored.Proposal.Ops{original[op.ID]=op}
 oldRefs,newRefs:=map[Ref]bool{},map[Ref]bool{}
 for _,op:=range next.Ops{
  if op.Target==nil||op.Target.Ref.Kind!=RefFile||op.Source!=nil||op.Path!=""{return nil,nil}
  if prior,ok:=original[op.ID];ok {
   if digestMustJSON(prior)!=digestMustJSON(op){return nil,nil}
   oldRefs[op.Target.Ref]=true
  }else{newRefs[op.Target.Ref]=true}
 }
 // Intentionally narrow: do not guess which old/new pair is intended.
 if len(oldRefs)!=1||len(newRefs)!=1{return nil,nil}
 var oldRef,newRef Ref
 for x:=range oldRefs{oldRef=x};for x:=range newRefs{newRef=x}
 if oldRef==newRef{return nil,nil}
 oe,ob,err:=r.lookupLocked(scope,oldRef);if err!=nil{return nil,err}
 ne,nb,err:=r.lookupLocked(scope,newRef);if err!=nil{return nil,err}
 if oe.Path!=ne.Path||oe.FullSHA256==ne.FullSHA256||ne.Origin!="native_collect"||ne.Receipt==""||oe.Receipt==""||
  !ne.CreatedAt.After(pe.CreatedAt)||!ne.HasHistoricalDelivery()||!oe.HasHistoricalDelivery()||
  !ne.Delivery.At.After(pe.CreatedAt)||ne.Receipt==oe.Receipt{return nil,nil}
 // Only full delivered proof is accepted by SuggestStaleCandidate.
 old:=&Snapshot{Ref:oldRef,Path:oe.Path,Bytes:ob,SHA256:oe.FullSHA256,Coverage:oe.Coverage}
 current:=&Snapshot{Ref:newRef,Path:ne.Path,Bytes:nb,SHA256:ne.FullSHA256,Coverage:ne.Coverage}
 retained:=&Proposal{Version:ContractVersion}
 for _,op:=range next.Ops{if op.Target.Ref==oldRef{retained.Ops=append(retained.Ops,op)}}
 c,err:=SuggestStaleCandidate(old,current,retained);if err!=nil{return nil,nil}
 // Validate all explicitly revised and mapped retained operations together
 // in a temporary virtual program. A collision suppresses the hint.
 spans:=map[string]Span{}
 for _,edit:=range c.Edits{spans[edit.OpID]=edit.NewSpan}
 virtual:=&Proposal{Version:ContractVersion}
 for _,op:=range next.Ops{
  if span,ok:=spans[op.ID];ok{
   t:=*op.Target;t.Ref=newRef;t.Span=span;op.Target=&t;op.Refs=[]Ref{newRef}
  }
  virtual.Ops=append(virtual.Ops,op)
 }
 resolver:=&Resolver{Files:map[Ref]*Snapshot{newRef:current}}
 if _,err=resolver.Resolve(virtual);err!=nil{return nil,nil}
 return c,nil
}

// Format only internally produced bounded coordinate hints. No authored
// source body, command, path, or raw file hash appears in model feedback.
func StaleCandidateRepairHint(c *StaleCandidate)string{
 if c==nil||len(c.Edits)==0||len(c.Edits)>maxRecoveryOps{return ""}
 var parts []string
 for _,e:=range c.Edits{
  if !repairOperationID.MatchString(e.OpID)||len(e.Header)>128{return ""}
  parts=append(parts,e.OpID+" -> "+strings.ReplaceAll(e.Header,"\n","; "))
 }
 return strings.Join(parts," | ")
}
