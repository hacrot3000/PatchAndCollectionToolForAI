package uce

import (
 "testing"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestOMPGoSyntaxRegression(t *testing.T){
 f:=Ref{Kind:RefFile,ID:"1"}
 s,r:=testSnapshot(f,"package p\nfunc A() {\n println(1)\n}\n")
 s.Coverage.ProofVersion=1;s.Coverage.Digest=s.SHA256;r.Files[f]=s
 p,e:=Parse("d F1:4");if e!=nil{t.Fatal(e)}
 _,e=r.Resolve(p)
 ue,ok:=e.(*UCError);if !ok||ue.Code!=CodeSyntaxRegression||ue.Op!="OP1"{t.Fatalf("expected syntax regression: %v",e)}
 p,e=Parse("r F1:3\n+ println(2)");if e!=nil{t.Fatal(e)}
 if _,e=r.Resolve(p);e!=nil{t.Fatal(e)}
 // No parser gate for incomplete visibility, even if stored bytes are full.
 s.Coverage.Full=false;s.Coverage.Ranges=[]Span{{4,4}}
 p,e=Parse("d F1:4");if e!=nil{t.Fatal(e)}
 if _,e=r.Resolve(p);e!=nil{t.Fatal(e)}
}

func TestOMPCompilerRejectsInconsistentResolution(t *testing.T){
 f:=Ref{Kind:RefFile,ID:"1"}
 s,r:=testSnapshot(f,"alpha\n");r.Files[f]=s
 p,e:=Parse("r F1:1\n+beta");if e!=nil{t.Fatal(e)}
 for _,kind:=range []string{"duplicate","digest","baseline","action","unlisted"} {
  res,e:=r.Resolve(p);if e!=nil{t.Fatal(e)}
  v:=res.Files[s.Path]
  switch kind {
  case "duplicate":res.Changes=append(res.Changes,res.Changes[0])
  case "digest":v.NewSHA=digestBytes([]byte("wrong"))
  case "baseline":v.SHA256=digestBytes([]byte("wrong"))
  case "action":res.Changes[0].Action="unchanged"
  case "unlisted":res.Files["other"]=v
  }
  if _,e=Compile(CompileOptions{Identity:patchtool.ProjectIdentity{Key:"k",ID:"id"},PatchID:"test",Resolved:res});e==nil{t.Fatalf("accepted %s",kind)}
 }
}
