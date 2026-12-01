package uce

import (
 "strings"
 "testing"
 "time"
)

func TestOMPScopedStaleRevisionCandidate(t *testing.T){
 dir:=t.TempDir();reg,err:=NewRegistry(dir,time.Hour,32);if err!=nil{t.Fatal(err)}
 scope:=RegistryScope{Owner:"o",SessionID:"s",Workspace:dir,ProjectKey:"k",ProjectID:"p",Contract:ContractVersion}
 register:=func(raw,receipt string,deliver bool)Ref{
  data:=[]byte(raw)
  ref,e:=reg.Register(scope,RefFile,"a.txt",data,Coverage{ProofVersion:1,Full:true,Digest:digestBytes(data)},"native_collect",receipt,false);if e!=nil{t.Fatal(e)}
  if deliver{
   b:=ObservationBinding{ObservationSHA256:DigestString(receipt),CatalogSHA256:DigestString(receipt+"catalog")}
   if e=reg.BindNativeObservation(scope,receipt,[]Ref{ref},b);e!=nil{t.Fatal(e)}
   if _,e=reg.ConfirmHistoricalDelivery(scope,[]DeliveryEvidence{{ObservationBinding:b,RunID:receipt,Attempt:1,PayloadSHA256:DigestString(receipt+"wire"),At:time.Now().UTC()}});e!=nil{t.Fatal(e)}
  }
  return ref
 }
 old:=register("head\nalpha\nbeta\ntail\n","collect1",true)
 p,e:=Parse("r "+old.String()+":2\n+newalpha");if e!=nil{t.Fatal(e)}
 stored,e:=StoreBoundProposal(p,strings.Repeat("a",64),"","inv",strings.Repeat("b",64),strings.Repeat("c",64));if e!=nil{t.Fatal(e)}
 stored.Terminal=true;stored.EvidenceVerified=true;stored.Status="PREFLIGHT_FAIL";stored.MutationState="UNCHANGED";stored.NativeRunID="native1";stored.Predecessor=OutcomeRetired
 parent,e:=reg.RegisterProposal(scope,stored,true);if e!=nil{t.Fatal(e)}
 current:=register("inserted\nhead\nalpha\nbeta\ntail\n","collect2",true)
 rev,e:=Parse("rev "+parent.String()+"\nadd\nr "+current.String()+":5\n+newtail\nend");if e!=nil{t.Fatal(e)}
 next,e:=ReviseWithOutcome(stored,rev,stored.ID,stored.Outcome());if e!=nil{t.Fatal(e)}
 c,e:=reg.ScopedStaleRevisionCandidate(scope,parent,next)
 if e!=nil||c==nil||c.Edits[0].NewSpan.Start!=3{t.Fatalf("missing advisory: %+v %v",c,e)}
 if next.Ops[0].Target.Ref!=old{t.Fatal("revision silently changed")}
 other:=scope;other.SessionID="foreign"
 if c,e=reg.ScopedStaleRevisionCandidate(other,parent,next);c!=nil||e==nil{t.Fatal("foreign scope accepted")}
 unseen:=register("other\nhead\nalpha\nbeta\ntail\n","collect3",false)
 rev,e=Parse("rev "+parent.String()+"\nadd\nr "+unseen.String()+":5\n+tail2\nend");if e!=nil{t.Fatal(e)}
 next,e=ReviseWithOutcome(stored,rev,stored.ID,stored.Outcome());if e!=nil{t.Fatal(e)}
 if c,_=reg.ScopedStaleRevisionCandidate(scope,parent,next);c!=nil{t.Fatal("undelivered F accepted")}
}
