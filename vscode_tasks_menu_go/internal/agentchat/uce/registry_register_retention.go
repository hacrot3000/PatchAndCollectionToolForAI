package uce

import "time"

// Recheck every explicitly qualified saved paste at the durable child
// registration boundary. A previously resolved child cannot resurrect an
// evicted/expired P or pin a foreign or unpublished register. This is not
// an approval or mutation path.
func(r *Registry) validateSavedRegisterUsesLocked(scope RegistryScope,p *StoredProposal)error{
 protected:=r.protectedLocked(nil)
 now:=time.Now()
 loaded:=map[Ref]map[string]SavedRegister{}
 var walk func([]Operation)error
 walk=func(ops []Operation)error{
  for _,op:=range ops{
   if op.Kind==OpPaste{
    for _,ref:=range op.Refs{
     if ref.Kind!=RefProposal{continue}
     values,ok:=loaded[ref]
     if !ok{
      k:=keyFor(scope,ref)
      entry,exists:=r.refs[k]
      if !exists||(!now.Before(entry.ExpiresAt)&&!protected[k]){
       return newError(CodeRefExpired,op.Line,ref.String(),"saved register expired; targeted COLLECT required")
      }
      raw,err:=r.readArtifactLocked(entry.FullSHA256);if err!=nil{return err}
      if len(raw)!=entry.Bytes{return newError(CodeDrift,op.Line,ref.String(),"saved register artifact size mismatch")}
      values,err=publishedRegisters(entry,raw);if err!=nil{return err}
      loaded[ref]=values
     }
     if len(op.Strings)!=1{return newError(CodeSyntax,op.Line,op.ID,"invalid saved paste")}
     if v,ok:=values[op.Strings[0]];!ok||!v.valid(){return newError(CodeRefExpired,op.Line,ref.String(),"saved register name unavailable; targeted COLLECT required")}
    }
   }
   if err:=walk(op.Ops);err!=nil{return err}
  }
  return nil
 }
 return walk(p.Proposal.Ops)
}
