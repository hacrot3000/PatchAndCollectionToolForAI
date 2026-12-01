package uce

import (
 "testing"
 "time"
)

func TestOMPLiveDerivedRefRetainsBackingUntilEvicted(t *testing.T){
 root:=t.TempDir()
 r,e:=NewRegistry(root,time.Hour,2);if e!=nil{t.Fatal(e)}
 scope:=RegistryScope{Owner:"o",SessionID:"s",Workspace:root,Contract:ContractVersion}
 raw:=[]byte("a\nb\n")
 f,e:=r.Register(scope,RefFile,"a.go",raw,Coverage{Full:true,ProofVersion:1},"native_collect","r",false);if e!=nil{t.Fatal(e)}
 h,e:=r.AllocateRecord(scope,RefHandle,RegisteredRef{Kind:"symbol",Path:"a.go",FullSHA256:digestBytes(raw),Origin:"native_collect_symbol",Receipt:"r",ProfileID:f.String(),Matches:map[string][]Span{"a.go":{{Start:1,End:1}}}});if e!=nil{t.Fatal(e)}
 // Parent TTL elapsed, but the newer derived handle still needs it.
 done,e:=r.begin();if e!=nil{t.Fatal(e)}
 entry:=r.refs[keyFor(scope,f)];entry.ExpiresAt=time.Now().Add(-time.Minute);r.refs[keyFor(scope,f)]=entry
 e=r.saveLocked();done();if e!=nil{t.Fatal(e)}
 reopened,e:=NewRegistry(root,time.Hour,2);if e!=nil{t.Fatal(e)}
 if _,_,e=reopened.Lookup(scope,f);e!=nil{t.Fatal("live H lost F:",e)}
 if got,e:=reopened.Register(scope,RefFile,"a.go",raw,Coverage{Full:true,ProofVersion:1},"native_collect","r",false);e!=nil||got!=f{t.Fatalf("retained snapshot dedup: %v %v",got,e)}
 if _,e=reopened.Register(scope,RefFile,"b.go",[]byte("c\n"),Coverage{Full:true},"native_collect","r2",false);e!=nil{t.Fatal(e)}
 if _,_,e=reopened.Lookup(scope,h);e==nil{t.Fatal("dependent H not evicted")}
 if _,_,e=reopened.Lookup(scope,f);e==nil{t.Fatal("expired F stayed usable without live dependent")}
}

func TestOMPCarryUnionUsesOnlyDeliveredExactVersion(t *testing.T){
 root:=t.TempDir();r,e:=NewRegistry(root,time.Hour,32);if e!=nil{t.Fatal(e)}
 scope:=RegistryScope{Owner:"o",SessionID:"s",Workspace:root,Contract:ContractVersion}
 old:=[]byte("one\ntwo\nthree\nfour\nfive\n")
 add:=func(scope RegistryScope,raw []byte,span Span,receipt string,delivered bool){
  t.Helper()
  f,e:=r.Register(scope,RefFile,"a.txt",raw,Coverage{ProofVersion:1,Ranges:[]Span{span}},"native_collect",receipt,false);if e!=nil{t.Fatal(e)}
  if !delivered{return}
  b:=ObservationBinding{ObservationSHA256:DigestString(receipt),CatalogSHA256:DigestString(receipt+"cat")}
  if e=r.BindNativeObservation(scope,receipt,[]Ref{f},b);e!=nil{t.Fatal(e)}
  if _,e=r.ConfirmHistoricalDelivery(scope,[]DeliveryEvidence{{ObservationBinding:b,RunID:receipt,Attempt:1,PayloadSHA256:DigestString(receipt+"wire"),At:time.Now()}});e!=nil{t.Fatal(e)}
 }
 add(scope,old,Span{1,2},"r1",true)
 add(scope,old,Span{2,3},"r2",true)
 add(scope,old,Span{4,5},"pending",false)
 other:=scope;other.SessionID="foreign"
 add(other,old,Span{4,5},"other",true)
 add(scope,[]byte("one\ntwo\nthree\nfour\nFIVE\n"),Span{4,5},"newversion",true)
 cov,e:=r.CarryHistoricalCoverage(scope,"a.txt",digestBytes(old),len(old),[]byte("one\ntwo\nthree\nfour\nchanged\n"))
 if e!=nil||cov.ProofVersion!=0||cov.Full||len(cov.Ranges)!=1||cov.Ranges[0]!=(Span{1,3}){t.Fatalf("bad union: %+v %v",cov,e)}
}
