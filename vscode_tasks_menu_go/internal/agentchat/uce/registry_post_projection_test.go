package uce

import (
 "testing"
 "time"
)

func TestOMPPostProjectionRebindSurvivesReopen(t *testing.T){
 root:=t.TempDir();r,e:=NewRegistry(root,time.Hour,16);if e!=nil{t.Fatal(e)}
 scope:=RegistryScope{Owner:"o",SessionID:"s",Workspace:root,ProjectID:"p",Contract:ContractVersion}
 raw:=[]byte("old\nunchanged\nnew\n")
 receipt:="post:run:"+DigestString("pkg")
 ref,e:=r.Register(scope,RefFile,"a.txt",raw,Coverage{ProofVersion:1,Ranges:[]Span{{Start:2,End:2}}},"native_post_state",receipt,false,DigestString("parent"));if e!=nil{t.Fatal(e)}
 original:=ObservationBinding{ObservationSHA256:DigestString("verbose"),CatalogSHA256:DigestString("catalog")}
 projected:=ObservationBinding{ObservationSHA256:DigestString("compact"),CatalogSHA256:original.CatalogSHA256}
 if e=r.BindNativeObservation(scope,receipt,[]Ref{ref},original);e!=nil{t.Fatal(e)}
 other:=scope;other.SessionID="foreign"
 if n,e:=r.RebindPostStateProjection(other,receipt,original,projected);e!=nil||n!=0{t.Fatalf("foreign rebind: %d %v",n,e)}
 bad:=projected;bad.CatalogSHA256=DigestString("changed")
 if _,e=r.RebindPostStateProjection(scope,receipt,original,bad);e==nil{t.Fatal("changed catalog accepted")}
 if n,e:=r.RebindPostStateProjection(scope,receipt,original,projected);e!=nil||n!=1{t.Fatalf("rebind: %d %v",n,e)}
 reopened,e:=NewRegistry(root,time.Hour,16);if e!=nil{t.Fatal(e)}
 entry,_,e:=reopened.Lookup(scope,ref);if e!=nil||entry.HasHistoricalDelivery(){t.Fatal("pending became delivered")}
 proof:=DeliveryEvidence{ObservationBinding:projected,RunID:"next",Attempt:2,PayloadSHA256:DigestString("wire"),At:time.Now()}
 if n,e:=reopened.ConfirmHistoricalDelivery(scope,[]DeliveryEvidence{proof});e!=nil||n!=1{t.Fatalf("confirm: %d %v",n,e)}
 if n,e:=reopened.ConfirmHistoricalDelivery(scope,[]DeliveryEvidence{proof});e!=nil||n!=0{t.Fatalf("replay: %d %v",n,e)}
 entry,data,e:=reopened.Lookup(scope,ref);if e!=nil{t.Fatal(e)}
 if _,e=DeliveredSnapshot(entry,data);e!=nil{t.Fatal(e)}
 active,e:=reopened.CoverageForWire(scope,proof.RunID,proof.Attempt,proof.PayloadSHA256)
 if e!=nil||len(active)!=0{t.Fatal("post-state inferred active coverage")}
}
