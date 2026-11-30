package uce

import (
 "testing"
 "time"
)

func TestRegistryDeliveryAndCarryExactWireScope(t *testing.T){
 root:=t.TempDir()
 r,err:=NewRegistry(root,time.Hour,16);if err!=nil{t.Fatal(err)}
 scope:=RegistryScope{Owner:"o",SessionID:"s",Workspace:root,ProjectID:"p",ProjectKey:"k",Contract:ContractVersion}
 other:=scope;other.SessionID="other"
 old:=[]byte("one\nkeep\nlast\n")
 child:=[]byte("one\nkeep\nchanged\n")
 f,err:=r.Register(scope,RefFile,"a.go",old,Coverage{Full:true,ProofVersion:1},"native_collect","zip",false);if err!=nil{t.Fatal(err)}
 binding:=ObservationBinding{ObservationSHA256:DigestString("receipt"),CatalogSHA256:DigestString("catalog")}
 if err=r.BindNativeObservation(scope,"zip",[]Ref{f},binding);err!=nil{t.Fatal(err)}
 entry,_,err:=r.Lookup(scope,f);if err!=nil||entry.HasHistoricalDelivery(){t.Fatalf("pre-egress binding became authority: %v %v",entry,err)}
 candidate,err:=r.CarryHistoricalCoverage(scope,"a.go",digestBytes(old),len(old),child)
 if err!=nil||candidate.Full||len(candidate.Ranges)!=0{t.Fatalf("undelivered parent used: %+v %v",candidate,err)}
 proof:=DeliveryEvidence{ObservationBinding:binding,RunID:"run",Attempt:1,PayloadSHA256:DigestString("wire"),At:time.Now()}
 if n,e:=r.ConfirmHistoricalDelivery(other,[]DeliveryEvidence{proof});e!=nil||n!=0{t.Fatalf("cross-scope confirmation: %d %v",n,e)}
 if n,e:=r.ConfirmHistoricalDelivery(scope,[]DeliveryEvidence{proof});e!=nil||n!=1{t.Fatalf("confirmation: %d %v",n,e)}
 reopened,err:=NewRegistry(root,time.Hour,16);if err!=nil{t.Fatal(err)}
 entry,_,err=reopened.Lookup(scope,f);if err!=nil||!entry.HasHistoricalDelivery(){t.Fatalf("historical proof lost on reopen: %v",err)}
 exact,err:=reopened.CoverageForWire(scope,"run",1,proof.PayloadSHA256);if err!=nil||len(exact)!=1{t.Fatalf("exact input proof: %v %v",exact,err)}
 for _,digest:=range []string{DigestString("compacted"),DigestString("switched")}{
  active,e:=reopened.CoverageForWire(scope,"run",1,digest);if e!=nil||len(active)!=0{t.Fatalf("old coverage treated as active: %v %v",active,e)}
 }
 candidate,err=reopened.CarryHistoricalCoverage(scope,"a.go",digestBytes(old),len(old),child)
 if err!=nil||candidate.ProofVersion!=0||candidate.Full||len(candidate.Ranges)!=1||candidate.Ranges[0]!=(Span{Start:1,End:2}){t.Fatalf("invalid carry %+v %v",candidate,err)}
}


func TestUCEPostStateCatalogIsNotActiveSource(t *testing.T){
 root:=t.TempDir()
 r,err:=NewRegistry(root,time.Hour,16);if err!=nil{t.Fatal(err)}
 scope:=RegistryScope{Owner:"o",SessionID:"s",Workspace:root,Contract:ContractVersion}
 f,err:=r.Register(scope,RefFile,"a.go",[]byte("new\n"),Coverage{Full:true,ProofVersion:1},"native_post_state","post:run",false,DigestString("old\n"));if err!=nil{t.Fatal(err)}
 binding:=ObservationBinding{ObservationSHA256:DigestString("post receipt"),CatalogSHA256:DigestString("coordinates only")}
 if err=r.BindNativeObservation(scope,"post:run",[]Ref{f},binding);err!=nil{t.Fatal(err)}
 proof:=DeliveryEvidence{ObservationBinding:binding,RunID:"run",Attempt:1,PayloadSHA256:DigestString("payload"),At:time.Now()}
 if _,err=r.ConfirmHistoricalDelivery(scope,[]DeliveryEvidence{proof});err!=nil{t.Fatal(err)}
 e,_,err:=r.Lookup(scope,f);if err!=nil||!e.HasHistoricalDelivery(){t.Fatalf("historical delivery missing: %v",err)}
 active,err:=r.CoverageForWire(scope,proof.RunID,proof.Attempt,proof.PayloadSHA256)
 if err!=nil||len(active)!=0{t.Fatalf("post-state coordinates became active source: %v %v",active,err)}
}
