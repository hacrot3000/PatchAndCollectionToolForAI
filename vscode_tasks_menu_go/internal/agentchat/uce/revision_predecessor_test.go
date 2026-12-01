package uce

import "testing"

func TestOMPRevisionRequiresUnchangedRetiredPredecessor(t *testing.T){
 p,e:=Parse("r F1:1\n+new");if e!=nil{t.Fatal(e)}
 stored,e:=StoreBoundProposal(p,DigestString("pkg"),"","inv",DigestString("raw"),DigestString("normalized"));if e!=nil{t.Fatal(e)}
 stored.Terminal=true;stored.EvidenceVerified=true;stored.NativeRunID="native"
 stored.Status="PREFLIGHT_FAIL";stored.MutationState="UNCHANGED";stored.Predecessor=OutcomeRetired
 rev,e:=Parse("rev "+stored.ID+"\nset OP1\nr F1:1\n+fixed\nend");if e!=nil{t.Fatal(e)}
 if _,e=ReviseWithOutcome(stored,rev,stored.ID,stored.Outcome());e!=nil{t.Fatal(e)}
 for _,tc:=range []struct{status,mutation,disposition string}{
  {"PASS","COMPLETE",OutcomeNative},
  {"PARTIAL","UNCHANGED",OutcomeRetired},
  {"FAIL","NO_PARTIAL_MODIFICATION_REPORTED",OutcomeRetired},
  {"FAIL","UNKNOWN",OutcomeRetired},
  {"PREFLIGHT_FAIL","UNCHANGED",OutcomeNative},
 }{
  x:=*stored;x.Status=tc.status;x.MutationState=tc.mutation;x.Predecessor=tc.disposition
  if _,e=ReviseWithOutcome(&x,rev,x.ID,x.Outcome());e==nil{t.Fatal("unsafe replay",tc)}
 }
 outcome:=stored.Outcome();outcome.ArgumentsSHA256=""
 if _,e=ReviseWithOutcome(stored,rev,stored.ID,outcome);e==nil{t.Fatal("missing exact invocation binding accepted")}
}
