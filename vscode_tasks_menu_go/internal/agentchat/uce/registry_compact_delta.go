package uce

import "time"

// DeliveredDeltaBase is a read-only lookup of a fully delivered immutable
// base in the exact registry scope. No live source, pins, coverage grants,
// active-context claims or fallback to another project's identical digest.
func(r *Registry) DeliveredDeltaBase(scope RegistryScope,path,sha string,size int)([]byte,bool){
 if size<0||size>MaxCompactDeltaBytes||!validDigest(sha){return nil,false}
 done,err:=r.begin();if err!=nil{return nil,false};defer done()
 protected:=r.protectedLocked(nil);now:=time.Now()
 for k,e:=range r.refs{
  if !sameScope(scope,e.Scope)||e.Ref.Kind!=RefFile||e.Path!=path||e.FullSHA256!=sha||e.Bytes!=size||
   e.Coverage.ProofVersion!=1||!e.Coverage.Full||e.Coverage.Digest!=sha||!e.HasHistoricalDelivery()||
   (!now.Before(e.ExpiresAt)&&!protected[k]){continue}
  raw,err:=r.readArtifactLocked(sha)
  if err!=nil||len(raw)!=size||digestBytes(raw)!=sha{return nil,false}
  snapshot,err:=DeliveredSnapshot(e,raw)
  if err!=nil||!snapshot.Coverage.Full{return nil,false}
  return snapshot.Bytes,true
 }
 return nil,false
}
