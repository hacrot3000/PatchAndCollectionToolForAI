package uce

import "testing"

func TestCandidateCarryCoverageConservative(t *testing.T){
	old:=[]byte("one\nkeep\nsame\nsame\nlast\n")
	newer:=[]byte("one\nkeep\nsame\nsame\nchanged\n")
	cov:=Coverage{ProofVersion:1,Digest:digestBytes(old),Full:true}
	got,err:=CandidateCarryCoverage(old,newer,cov)
	if err!=nil{t.Fatal(err)}
	if got.ProofVersion!=0||got.Full||len(got.Ranges)!=1||got.Ranges[0]!=(Span{Start:1,End:2}){t.Fatalf("unexpected candidate %+v",got)}
	cov.Full=false;cov.Ranges=[]Span{{Start:2,End:2}}
	got,err=CandidateCarryCoverage(old,newer,cov)
	if err!=nil||len(got.Ranges)!=1||got.Ranges[0]!=(Span{Start:2,End:2}){t.Fatalf("coverage widened: %+v %v",got,err)}
	cov.Digest=digestBytes(newer)
	if _,err=CandidateCarryCoverage(old,newer,cov);err==nil{t.Fatal("unbound proof accepted")}
}
