package uce

import (
 "testing"
 "time"
)

func TestOMPWireCheckpointRecoveryWithoutReplay(t *testing.T){
 root:=t.TempDir();r,e:=NewRegistry(root,time.Hour,16);if e!=nil{t.Fatal(e)}
 scope:=RegistryScope{Owner:"o",SessionID:"s",Workspace:root,ProjectID:"p",ProjectKey:"k",Contract:ContractVersion}
 raw:=[]byte("one\nkeep\nthree\n")
 ref,e:=r.Register(scope,RefFile,"a.txt",raw,Coverage{ProofVersion:1,Ranges:[]Span{{Start:2,End:2}}},"native_post_state","post:run",false,DigestString("parent"));if e!=nil{t.Fatal(e)}
 binding:=ObservationBinding{ObservationSHA256:DigestString("compact"),CatalogSHA256:DigestString("cat")}
 if e=r.BindNativeObservation(scope,"post:run",[]Ref{ref},binding);e!=nil{t.Fatal(e)}
 proof:=DeliveryEvidence{ObservationBinding:binding,RunID:"run",Attempt:2,PayloadSHA256:DigestString("wire"),At:time.Now()}
 // Simulate exit after the first durable metadata replacement, before promotion.
 c:=&wireDeliveryCheckpoint{Scope:scope,ExecutionAttemptID:"outer-attempt",Evidence:[]DeliveryEvidence{proof}}
 c.SHA256=wireCheckpointDigest(*c)
 done,e:=r.begin();if e!=nil{t.Fatal(e)}
 r.pendingDelivery=c
 e=r.saveLocked();done();if e!=nil{t.Fatal(e)}
 reopened,e:=NewRegistry(root,time.Hour,16);if e!=nil{t.Fatal(e)}
 switched:=scope;switched.ProviderID="different";switched.RunID="next"
 entry,data,e:=reopened.Lookup(switched,ref);if e!=nil{t.Fatal(e)}
 if _,e=DeliveredSnapshot(entry,data);e!=nil{t.Fatal(e)}
 if len(entry.WireDeliveries)!=1{t.Fatal("delivery missing or duplicated")}
 if e=reopened.RecordSuccessfulWireDelivery(scope,"outer-attempt",[]DeliveryEvidence{proof});e!=nil{t.Fatal(e)}
 entry,_,e=reopened.Lookup(scope,ref);if e!=nil||len(entry.WireDeliveries)!=1{t.Fatal("replay changed proof",e)}
 if active,e:=reopened.CoverageForWire(scope,proof.RunID,proof.Attempt,proof.PayloadSHA256);e!=nil||len(active)!=0{t.Fatal("post-state counted as active source",e)}
 other:=scope;other.SessionID="foreign"
 if _,_,e=reopened.Lookup(other,ref);e==nil{t.Fatal("foreign scope accepted")}
}

func TestOMPWireCheckpointRejectsInvalidOrUnboundEvidence(t *testing.T){
 root:=t.TempDir();r,e:=NewRegistry(root,time.Hour,16);if e!=nil{t.Fatal(e)}
 scope:=RegistryScope{Owner:"o",SessionID:"s",Workspace:root,ProjectID:"p",Contract:ContractVersion}
 ref,e:=r.Register(scope,RefFile,"a.txt",[]byte("row\n"),Coverage{ProofVersion:1,Full:true},"native_collect","r",false);if e!=nil{t.Fatal(e)}
 binding:=ObservationBinding{ObservationSHA256:DigestString("obs"),CatalogSHA256:DigestString("cat")}
 if e=r.BindNativeObservation(scope,"r",[]Ref{ref},binding);e!=nil{t.Fatal(e)}
 p:=DeliveryEvidence{ObservationBinding:binding,RunID:"run",Attempt:1,PayloadSHA256:DigestString("wire"),At:time.Now()}
 c:=&wireDeliveryCheckpoint{Scope:scope,ExecutionAttemptID:"attempt",Evidence:[]DeliveryEvidence{p},SHA256:DigestString("invalid")}
 done,e:=r.begin();if e!=nil{t.Fatal(e)}
 r.pendingDelivery=c;e=r.saveLocked();done();if e!=nil{t.Fatal(e)}
 p.ObservationSHA256=DigestString("unbound")
 if e=r.RecordSuccessfulWireDelivery(scope,"attempt",[]DeliveryEvidence{p});e!=nil{t.Fatal(e)}
 entry,_,e:=r.Lookup(scope,ref);if e!=nil||entry.HasHistoricalDelivery(){t.Fatal("invalid checkpoint authorized ref",e)}
}

func TestUCEWireDeliveryLargeBatchPromotesFreshRef(t *testing.T){
 root:=t.TempDir();r,e:=NewRegistry(root,time.Hour,64);if e!=nil{t.Fatal(e)}
 scope:=RegistryScope{Owner:"o",SessionID:"s",Workspace:root,ProjectID:"p",Contract:ContractVersion}
 ref,e:=r.Register(scope,RefFile,"a.txt",[]byte("row\n"),Coverage{ProofVersion:1,Full:true},"native_collect","r",false);if e!=nil{t.Fatal(e)}
 binding:=ObservationBinding{ObservationSHA256:DigestString("fresh"),CatalogSHA256:DigestString("cat")}
 if e=r.BindNativeObservation(scope,"r",[]Ref{ref},binding);e!=nil{t.Fatal(e)}
 rows:=make([]DeliveryEvidence,33)
 for i:=range rows{rows[i]=DeliveryEvidence{ObservationBinding:ObservationBinding{ObservationSHA256:DigestString(string(rune(i+65))),CatalogSHA256:binding.CatalogSHA256},RunID:"run",Attempt:1,PayloadSHA256:DigestString("wire"),At:time.Now()}}
 rows[32].ObservationBinding=binding
 if e=r.RecordSuccessfulWireDelivery(scope,"attempt",rows);e!=nil{t.Fatal(e)}
 entry,data,e:=r.Lookup(scope,ref);if e!=nil{t.Fatal(e)}
 if _,e=DeliveredSnapshot(entry,data);e!=nil{t.Fatal("fresh ref remained unseen",e)}
 rows[32].RunID="next"
 // The ordinary legacy confirmation path accepts the same bound.
 for i:=range rows{rows[i].RunID="next"}
 if n,e:=r.ConfirmHistoricalDelivery(scope,rows);e!=nil||n!=1{t.Fatalf("legacy confirmation: %d %v",n,e)}
}
