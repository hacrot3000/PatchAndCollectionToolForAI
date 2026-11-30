package uce

import "testing"

func recoverySnapshot(id,raw string)*Snapshot{
 ref:=Ref{Kind:RefFile,ID:id}
 s,_:=testSnapshot(ref,raw);s.Path="src/a.txt";s.Coverage.ProofVersion=1;s.Coverage.Digest=s.SHA256
 return s
}
func TestOMPStaleCandidateExactMapping(t *testing.T){
 old:=recoverySnapshot("1","head\r\nalpha\nbeta\r\ntail\n")
 next:=recoverySnapshot("2","inserted\nhead\r\nalpha\nbeta\r\ntail\n")
 p,e:=Parse("r F1:2:3\n+replacement");if e!=nil{t.Fatal(e)}
 c,e:=SuggestStaleCandidate(old,next,p)
 if e!=nil||c.Edits[0].NewSpan!=(Span{Start:3,End:4})||c.Edits[0].Header!="r F2:3:4"{t.Fatalf("candidate %+v %v",c,e)}
 if p.Ops[0].Target.Ref!=old.Ref||p.Ops[0].Target.Span.Start!=2{t.Fatal("original proposal changed")}
 for _,raw:=range []string{
  "head\r\nalpha\nchanged\r\ntail\n",
  "head\r\nalpha\nbeta\r\ntail\nalpha\nbeta\r\n",
  "head\r\nalpha\r\nbeta\r\ntail\n",
 }{
  if _,e=SuggestStaleCandidate(old,recoverySnapshot("2",raw),p);e==nil{t.Fatalf("unsafe candidate accepted: %q",raw)}
 }
 next.Coverage.Full=false
 if _,e=SuggestStaleCandidate(old,next,p);e==nil{t.Fatal("partial proof accepted")}
}
func TestOMPStaleCandidateRejectsCompoundOverlapAndGoRegression(t *testing.T){
 a:=recoverySnapshot("1","head\nalpha\nbeta\ntail\n")
 b:=recoverySnapshot("2","extra\nhead\nalpha\nbeta\ntail\n")
 for _,raw:=range []string{"d F1:2:3\nd F1:3","a F1:2\n+x","w F1\n+x"}{
  p,e:=Parse(raw);if e!=nil{t.Fatal(e)}
  if _,e=SuggestStaleCandidate(a,b,p);e==nil{t.Fatalf("unsupported/overlap: %s",raw)}
 }
 a=recoverySnapshot("1","package p\nfunc A() {\n println(1)\n}\n")
 b=recoverySnapshot("2","// comment\npackage p\nfunc A() {\n println(1)\n}\n")
 a.Path="a.go";b.Path="a.go"
 p,e:=Parse("d F1:4");if e!=nil{t.Fatal(e)}
 if _,e=SuggestStaleCandidate(a,b,p);e==nil{t.Fatal("Go parse regression accepted")}
}
