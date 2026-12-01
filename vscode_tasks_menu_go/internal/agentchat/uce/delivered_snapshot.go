package uce

import "bytes"

// DeliveredSnapshot accepts only an exact immutable F artifact and its
// historical delivery evidence. It does not certify active provider context
// or current live workspace state. Both native preflight and approval remain
// mandatory. No additional source reader is introduced.
func DeliveredSnapshot(entry RegisteredRef, raw []byte)(*Snapshot,error){
 ref:=entry.Ref.String()
 if entry.Ref.Kind!=RefFile||(entry.Origin!="native_collect"&&entry.Origin!="native_post_state")||entry.Receipt==""||
  entry.Coverage.ProofVersion!=1||!entry.HasHistoricalDelivery(){
  return nil,newError(CodeUnseen,0,ref,"historical delivery proof missing; targeted native COLLECT required")
 }
 if len(raw)>maxRegistryArtifact||len(raw)!=entry.Bytes||!utf8Valid(raw)||
  !validDigest(entry.FullSHA256)||digestBytes(raw)!=entry.FullSHA256||entry.Coverage.Digest!=entry.FullSHA256{
  return nil,newError(CodeDrift,0,ref,"immutable snapshot proof mismatch")
 }
 if _,err:=validateRelativePath(entry.Path,0);err!=nil{return nil,newError(CodeScope,0,ref,"invalid snapshot path")}
 cov,err:=NormalizeCoverage(entry.Coverage,len(rawLines(raw)))
 if err!=nil||(!cov.Full&&len(cov.Ranges)==0){
  return nil,newError(CodeUnseen,0,ref,"no valid delivered range; targeted native COLLECT required")
 }
 return &Snapshot{Ref:entry.Ref,Path:entry.Path,Bytes:raw,SHA256:entry.FullSHA256,Coverage:cov,EOL:"\n",Trailing:bytes.HasSuffix(raw,[]byte("\n"))},nil
}

// Derived H/Q rows must be covered by their exact F snapshot. Bounds are
// independent of a Full bit and are checked against raw line coordinates.
func derivedCoverageValid(s *Snapshot,ranges []Span)bool{
 if s==nil||len(ranges)==0||len(ranges)>8192{return false}
 n:=len(rawLines(s.Bytes))
 for _,v:=range ranges{
  if v.Start<1||v.End<v.Start||v.End>n||!covered(s.Coverage,v){return false}
 }
 return true
}
