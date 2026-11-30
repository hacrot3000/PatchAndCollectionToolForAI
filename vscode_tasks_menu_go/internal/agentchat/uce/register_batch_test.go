package uce

import "testing"

func TestNamedRegisterRepeatedPasteAndUnsafeSequence(t *testing.T){
 a,b,c:=Ref{Kind:RefFile,ID:"1"},Ref{Kind:RefFile,ID:"2"},Ref{Kind:RefFile,ID:"3"}
 snapshots:=map[Ref]*Snapshot{}
 for ref,raw:=range map[Ref]string{a:"one\r\nkeep\r\nlast\r\n",b:"B\n",c:"C\n"}{
  snapshots[ref]=&Snapshot{Ref:ref,Path:ref.ID+".go",Bytes:[]byte(raw),SHA256:DigestString(raw),Coverage:Coverage{Full:true}}
 }
 r:=&Resolver{Files:snapshots}
 p,err:=Parse("cut F1:2 @h\npaste @h F2:end\npaste @h F3:end")
 if err!=nil{t.Fatal(err)}
 out,err:=r.Resolve(p)
 if err!=nil{t.Fatal(err)}
 for path,want:=range map[string]string{"1.go":"one\r\nlast\r\n","2.go":"B\nkeep\r\n","3.go":"C\nkeep\r\n"}{
  if got:=string(out.Files[path].Bytes);got!=want{t.Fatalf("%s=%q want %q",path,got,want)}
 }
 for _,raw:=range []string{"cut F1:2 @h","paste @h F2:end\ncut F1:2 @h","cut F1:2 @h\ncut F1:3 @h\npaste @h F2:end","cut F1:2 @h\npaste @h F1:before:2","cut F1:2 @h\npaste @h F2:end\npaste @h F2:end"}{
  p,e:=Parse(raw);if e==nil{_,e=r.Resolve(p)};if e==nil{t.Fatalf("unsafe sequence accepted %q",raw)}
 }
}
