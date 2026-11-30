package uce

import (
 "errors"
 "time"
)

// CarryHistoricalCoverage derives a conservative candidate only from scoped,
// exact, historically delivered parent snapshots. No source read and no
// automatic promotion from a proposal or normalized text hash. The server
// must independently verify the native receipt before calling this method.
func(r *Registry) CarryHistoricalCoverage(scope RegistryScope,path,parentDigest string,parentSize int,child []byte)(Coverage,error){
 none:=Coverage{Digest:digestBytes(child)}
 if !validDigest(parentDigest)||parentSize<0||parentSize>maxRegistryArtifact||len(child)>maxRegistryArtifact{return none,errors.New("invalid UCE carry lineage")}
 done,err:=r.begin();if err!=nil{return none,err};defer done()
 var old []byte
 found:=false
 merged:=Coverage{ProofVersion:1,Digest:parentDigest}
 protected:=r.protectedLocked(nil)
 now:=time.Now()
 for k,entry:=range r.refs{
  if !sameScope(scope,entry.Scope)||entry.Ref.Kind!=RefFile||entry.Path!=path||entry.FullSHA256!=parentDigest||entry.Bytes!=parentSize||entry.Coverage.ProofVersion!=1||entry.Coverage.Digest!=parentDigest||!entry.HasHistoricalDelivery()||(!now.Before(entry.ExpiresAt)&&!protected[k]){continue}
  if !found{
   old,err=r.readArtifactLocked(parentDigest);if err!=nil{return none,err}
   if len(old)!=parentSize{return none,errors.New("UCE parent artifact size mismatch")}
   found=true
  }
  if entry.Coverage.Full{merged.Full=true;merged.Ranges=nil;break}
  if len(merged.Ranges)+len(entry.Coverage.Ranges)>8192{return none,errors.New("UCE parent coverage range budget exceeded")}
  merged.Ranges=append(merged.Ranges,entry.Coverage.Ranges...)
 }
 if !found{return none,nil}
 return CandidateCarryCoverage(old,child,merged)
}
