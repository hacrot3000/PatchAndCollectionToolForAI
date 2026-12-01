package uce

import "testing"

func TestRegisterRevisionRebuildsAndRejectsOrphanCut(t *testing.T){
 p,e:=Parse("cut F1:1 @h\npaste @h F2:end\nkeep @h");if e!=nil{t.Fatal(e)}
 stored,e:=StoreProposal(p,"pkg","");if e!=nil{t.Fatal(e)}
 f1,f2:=Ref{Kind:RefFile,ID:"1"},Ref{Kind:RefFile,ID:"2"}
 r:=&Resolver{Files:map[Ref]*Snapshot{
  f1:{Ref:f1,Path:"a.go",Bytes:[]byte("a\nb\n"),SHA256:DigestString("a\nb\n"),Coverage:Coverage{Full:true}},
  f2:{Ref:f2,Path:"b.go",Bytes:[]byte("c\n"),SHA256:DigestString("c\n"),Coverage:Coverage{Full:true}},
 }}
 original,e:=r.Resolve(p);if e!=nil{t.Fatal(e)}
 stored.Registers=original.RegisterExports
 rev,e:=Parse("rev "+stored.ID+"\ndrop OP3");if e!=nil{t.Fatal(e)}
 next,e:=Revise(stored,rev,stored.ID);if e!=nil{t.Fatal(e)}
 resolved,e:=r.Resolve(next);if e!=nil||len(resolved.RegisterExports)!=0{t.Fatalf("removed keep inherited exports: %v",e)}
 if len(stored.Registers)!=1||len(stored.Proposal.Ops)!=3{t.Fatal("immutable predecessor changed")}
 rev,e=Parse("rev "+stored.ID+"\ndrop OP2");if e!=nil{t.Fatal(e)}
 next,e=Revise(stored,rev,stored.ID);if e==nil{t.Fatal("orphan cut accepted by revision")}
 for _,raw:=range []string{"drop OP999","drop OP1\ndrop OP1","set OP2\nend"}{
  rev,e:=Parse("rev "+stored.ID+"\n"+raw);if e==nil{_,e=Revise(stored,rev,stored.ID)};if e==nil{t.Fatalf("invalid revision accepted: %s",raw)}
 }
 rev,e=Parse("rev "+stored.ID+"\nadd\npaste @h \"copy.go\"\nend");if e!=nil{t.Fatal(e)}
 next,e=Revise(stored,rev,stored.ID);if e!=nil{t.Fatal(e)}
 resolved,e=r.Resolve(next);if e!=nil||string(resolved.Files["copy.go"].Bytes)!="a\n"{t.Fatalf("revised repeated paste: %v",e)}
}

func TestOMPRegisterRevisionDetachedAndPreservesChecks(t *testing.T){
 p,e:=Parse("cut F1:1 @h\npaste @h F2:end\nkeep @h\nguard F1\ncheck X1");if e!=nil{t.Fatal(e)}
 stored,e:=StoreProposal(p,"pkg","");if e!=nil{t.Fatal(e)}
 before,_:=Digest(&stored.Proposal)
 revision,e:=Parse("rev "+stored.ID+"\nadd\npaste @h \"copy.txt\"\nend\nguard F2");if e!=nil{t.Fatal(e)}
 next,e:=Revise(stored,revision,stored.ID);if e!=nil{t.Fatal(e)}
 if len(next.Guards)!=2||next.Guards[0]!="F1"||next.Guards[1]!="F2"||next.Check==nil{t.Fatal("lost guard/check")}
 next.Ops[0].Source.Span.Start=99
 next.Ops[0].Strings[0]="@different"
 next.Check.Refs[0].ID="9"
 next.Guards[0]="F9"
 after,_:=Digest(&stored.Proposal)
 if before!=after{t.Fatal("child mutated parent")}
 for _,raw:=range []string{
  "drop OP1",
  "set OP2\npaste Pabc @h F2:end\nend",
  "add\ncut F1:2 @h\nend",
  "add\nkeep @h\nend",
 }{
  rev,e:=Parse("rev "+stored.ID+"\n"+raw);if e==nil{_,e=Revise(stored,rev,stored.ID)};if e==nil{t.Fatal("invalid register revision accepted",raw)}
 }
}
