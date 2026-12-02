package uce

import (
 "os"
 "strings"
 "testing"
 "time"
)

func TestOMPDeliveredSnapshotAndWireIntegrity(t *testing.T){
 root:=t.TempDir();r,e:=NewRegistry(root,time.Hour,16);if e!=nil{t.Fatal(e)}
 scope:=RegistryScope{Owner:"o",SessionID:"s",Workspace:root,ProjectID:"p",Contract:ContractVersion}
 raw:=[]byte("one\r\nkeep\nlast\n")
 f,e:=r.Register(scope,RefFile,"a.go",raw,Coverage{ProofVersion:1,Ranges:[]Span{{Start:2,End:2}}},"native_collect","zip",false);if e!=nil{t.Fatal(e)}
 b:=ObservationBinding{ObservationSHA256:DigestString("obs"),CatalogSHA256:DigestString("cat")}
 if e=r.BindNativeObservation(scope,"zip",[]Ref{f},b);e!=nil{t.Fatal(e)}
 entry,data,e:=r.Lookup(scope,f);if e!=nil{t.Fatal(e)}
 if _,e=DeliveredSnapshot(entry,data);e==nil{t.Fatal("pending delivery accepted")}
 d:=DeliveryEvidence{ObservationBinding:b,RunID:"run",Attempt:1,PayloadSHA256:DigestString("wire"),At:time.Now()}
 if _,e=r.ConfirmHistoricalDelivery(scope,[]DeliveryEvidence{d});e!=nil{t.Fatal(e)}
 entry,data,e=r.Lookup(scope,f);if e!=nil{t.Fatal(e)}
 s,e:=DeliveredSnapshot(entry,data);if e!=nil||s.Coverage.Full||!derivedCoverageValid(s,[]Span{{Start:2,End:2}})||derivedCoverageValid(s,[]Span{{Start:1,End:2}}){t.Fatalf("coverage: %+v %v",s,e)}
 bad:=entry;bad.Coverage.Digest=DigestString("other")
 if _,e=DeliveredSnapshot(bad,data);e==nil{t.Fatal("mismatched proof accepted")}
 active,e:=r.CoverageForWire(scope,d.RunID,d.Attempt,d.PayloadSHA256);if e!=nil||len(active)!=1{t.Fatalf("exact input: %v %v",active,e)}
 if e=os.WriteFile(r.artifactPath(entry.FullSHA256),[]byte("corrupt"),0600);e!=nil{t.Fatal(e)}
 active,e=r.CoverageForWire(scope,d.RunID,d.Attempt,d.PayloadSHA256);if e!=nil||len(active)!=0{t.Fatalf("corrupt artifact active: %v %v",active,e)}
}

func TestOMPTargetedUnseenDiagnostic(t *testing.T){
 e:=&UCError{Code:CodeUnseen,Op:"Fn123",Msg:"private path/source"}
 out:=RepairDiagnostic(e)
 if !strings.HasPrefix(out,"code=UCE_UNSEEN ref=Fn123 why=")||!strings.Contains(out,"next=native COLLECT")||!strings.Contains(out,"newly returned F/H/Q")||strings.Contains(out,"private path/source"){t.Fatal(out)}
}
