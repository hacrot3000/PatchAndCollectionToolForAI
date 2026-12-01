package uce

import (
 "bytes"
 "errors"
 "time"
)

// Validate staged exports against the exact cut/keep program and delivered
// immutable source. No live source read, no register publication. Reuse the
// existing target resolver so relative H coordinates have the same meaning.
func(r *Registry) validateRegisterStageLocked(scope RegistryScope,p *StoredProposal)error{
 cuts:=map[string]Operation{}
 keeps:=map[string]bool{}
 for _,op:=range p.Proposal.Ops{
  if op.Kind!=OpCut&&op.Kind!=OpKeep{continue}
  if len(op.Strings)!=1||!validRegisterName(op.Strings[0]){return errors.New("invalid UCE register stage operation")}
  name:=op.Strings[0]
  if op.Kind==OpCut{
   if op.Source==nil||cuts[name].ID!=""{return errors.New("ambiguous UCE register cut")}
   cuts[name]=op
  }else{
   if cuts[name].ID==""||keeps[name]{return errors.New("invalid UCE register keep")}
   keeps[name]=true
  }
 }
 if len(keeps)!=len(p.Registers){return errors.New("UCE staged register set differs from keep operations")}
 if len(keeps)==0{return nil}
 if !validateSavedRegisters(p.Registers){return errors.New("invalid UCE staged register bytes")}
 canonical,err:=Serialize(&p.Proposal);if err!=nil||canonical!=p.Canonical{return errors.New("UCE staged program identity mismatch")}
 digest,err:=Digest(&p.Proposal);if err!=nil||digest!=p.Digest{return errors.New("UCE staged program digest mismatch")}
 protected:=r.protectedLocked(nil)
 now:=time.Now()
 read:=func(ref Ref)(RegisteredRef,[]byte,error){
  k:=keyFor(scope,ref);e,ok:=r.refs[k]
  if !ok||(!now.Before(e.ExpiresAt)&&!protected[k]){return RegisteredRef{},nil,newError(CodeRefExpired,0,ref.String(),"register backing expired; targeted COLLECT required")}
  if !entryHasArtifact(e){return e,nil,nil}
  raw,err:=r.readArtifactLocked(e.FullSHA256);return e,raw,err
 }
 resolver:=&Resolver{Files:map[Ref]*Snapshot{},Handles:map[Ref]Target{}}
 for name:=range keeps{
  saved,ok:=p.Registers[name];if !ok{return errors.New("missing staged UCE register")}
  op:=cuts[name]
  ref:=op.Source.Ref
  if ref.Kind==RefHandle{
   e,_,err:=read(ref);if err!=nil{return err}
   base,ok:=ParseRef(e.ProfileID)
   spans:=e.Matches[e.Path]
   if !ok||base.Kind!=RefFile||!e.HasHistoricalDelivery()||len(e.Matches)!=1||len(spans)!=1{return errors.New("invalid UCE register handle provenance")}
   parent,raw,err:=read(base);if err!=nil{return err}
   if parent.Path!=e.Path||parent.FullSHA256!=e.FullSHA256||parent.Receipt!=e.Receipt{return errors.New("UCE register handle backing mismatch")}
   snapshot,err:=DeliveredSnapshot(parent,raw);if err!=nil{return err}
   if !derivedCoverageValid(snapshot,spans){return errors.New("UCE register handle outside delivered coverage")}
   resolver.Files[base]=snapshot
   resolver.Handles[ref]=Target{Ref:base,Span:spans[0]}
  }else{
   entry,raw,err:=read(ref);if err!=nil{return err}
   snapshot,err:=DeliveredSnapshot(entry,raw);if err!=nil{return err}
   resolver.Files[ref]=snapshot
  }
  target:=op.Source
  // The normal resolver lowers a verified syntax block before capturing
  // raw rows. Stage verification must use that identical full span.
  if target.Block{
   snapshot:=resolver.Files[target.Ref]
   blocks,err:=VerifiedSyntaxBlocks(snapshot);if err!=nil{return err}
   block,err:=BlockAtOpener(blocks,target.Span.Start);if err!=nil{return err}
   lowered:=*target;lowered.Block=false;lowered.Span=block.Span;target=&lowered
  }
  _,span,whole,snapshot,err:=resolver.resolveTarget(target,op.Line,OpCut)
  if err!=nil{return err}
  if whole||saved.Source!=snapshot.Ref||saved.Path!=snapshot.Path||saved.SourceSHA256!=snapshot.SHA256||saved.Span!=span{return errors.New("UCE staged register source mismatch")}
  rows:=rawLines(snapshot.Bytes)
  if !bytes.Equal(saved.Data,snapshot.Bytes[rows[span.Start-1].start:rows[span.End-1].end]){return errors.New("UCE staged register bytes differ from delivered source")}
 }
 return nil
}
