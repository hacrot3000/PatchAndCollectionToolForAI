package uce

import (
 "bytes"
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
 var counts []int
 found:=false
 merged:=Coverage{ProofVersion:1,Digest:parentDigest}
 protected:=r.protectedLocked(nil)
 now:=time.Now()
 for k,entry:=range r.refs{
  if !sameScope(scope,entry.Scope)||entry.Ref.Kind!=RefFile||entry.Path!=path||entry.FullSHA256!=parentDigest||entry.Bytes!=parentSize||
   (entry.Origin!="native_collect"&&entry.Origin!="native_post_state")||entry.Receipt==""||
   entry.Coverage.ProofVersion!=1||entry.Coverage.Digest!=parentDigest||!entry.HasHistoricalDelivery()||(!now.Before(entry.ExpiresAt)&&!protected[k]){continue}
  if old==nil{
   old,err=r.readArtifactLocked(parentDigest);if err!=nil{return none,err}
   if len(old)!=parentSize||!utf8Valid(old)||bytes.Count(old,[]byte{'\n'})>=maxCarryLines{return none,errors.New("UCE parent artifact exceeds carry bounds")}
   // Difference array: repeated observations of the same row cost one
   // final range, not one range per receipt. No cross-version union.
   counts=make([]int,len(rawLines(old))+1)
  }
  cov,e:=NormalizeCoverage(entry.Coverage,len(counts)-1)
  if e!=nil||(!cov.Full&&len(cov.Ranges)==0){continue}
  found=true
  if cov.Full{merged.Full=true;merged.Ranges=nil;break}
  for _,span:=range cov.Ranges{counts[span.Start-1]++;counts[span.End]--}
 }
 if !found{return none,nil}
 if !merged.Full{
  active:=0
  for i:=0;i<len(counts)-1;i++{
   active+=counts[i]
   if active<=0{continue}
   line:=i+1
   n:=len(merged.Ranges)
   if n>0&&merged.Ranges[n-1].End==line-1{merged.Ranges[n-1].End=line}else{
    merged.Ranges=append(merged.Ranges,Span{Start:line,End:line})
    if len(merged.Ranges)>8192{return none,errors.New("UCE parent coverage union exceeds range budget")}
   }
  }
 }
 return CandidateCarryCoverage(old,child,merged)
}
