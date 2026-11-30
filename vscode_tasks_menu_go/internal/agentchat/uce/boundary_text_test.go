package uce

import "testing"

func TestOMPBoundaryEchoAndLanding(t *testing.T){
 ref:=Ref{Kind:RefFile,ID:"1"}
 run:=func(src,edit string)(*Resolution,error){
  s,r:=testSnapshot(ref,src);s.Coverage.ProofVersion=1;s.Coverage.Digest=s.SHA256;r.Files[ref]=s
  p,e:=Parse(edit);if e!=nil{return nil,e};return r.Resolve(p)
 }
 _,err:=run("alpha()\nbeta()\ngamma()\n","r F1:3\n+alpha()\n+beta()\n+delta()")
 if e,ok:=err.(*UCError);!ok||e.Code!=CodeBoundaryEcho{t.Fatalf("echo not detected: %v",err)}
 if _,err=run("alpha()\nbeta()\ngamma()\n","cp F1:1:2 F1:end");err!=nil{t.Fatal(err)}
 _,err=run("package p\nfunc A() {\n}\nfunc B() {}\n","a F1:3\n+ println(1)")
 if e,ok:=err.(*UCError);!ok||e.Code!=CodeSyntaxRegression{t.Fatalf("landing: %v",err)}
}

func TestOMPMixedEOLAndCompose(t *testing.T){
 ref:=Ref{Kind:RefFile,ID:"1"}
 s,r:=testSnapshot(ref,"\ufeffone\r\ntwo\nthree");r.Files[ref]=s
 for _,edit:=range []string{"r F1:1:3\n+one\n+two\n+three","w F1\n+one\n+two\n+three"}{
  p,e:=Parse(edit);if e!=nil{t.Fatal(e)}
  res,e:=r.Resolve(p);if e!=nil{t.Fatal(e)}
  if string(res.Files[s.Path].Bytes)!=string(s.Bytes)||res.Changes[0].Action!="unchanged"{t.Fatalf("mixed EOL changed: %q",res.Files[s.Path].Bytes)}
 }
 p,e:=Parse("compose \"out.txt\"\nuse F1:3\nuse F1:2\nend");if e!=nil{t.Fatal(e)}
 if _,e=r.Resolve(p);e==nil{t.Fatal("unterminated fragments silently joined")}
 p,e=Parse("compose \"out.txt\"\nuse F1:1:2\nuse F1:3\nend");if e!=nil{t.Fatal(e)}
 res,e:=r.Resolve(p);if e!=nil{t.Fatal(e)}
 if got:=string(res.Files["out.txt"].Bytes);got!="one\r\ntwo\nthree"{t.Fatalf("compose: %q",got)}
}
