package uce

import "testing"

func TestOMPBlockPhysicalCoverageAndFallback(t *testing.T) {
 data:=[]byte("package p\n// Doc.\nfunc A() {\n if true {\n  println(1)\n }\n}\nfunc B() {}\n")
 s:=&Snapshot{Path:"a.go",Bytes:data,SHA256:digestBytes(data),Coverage:Coverage{ProofVersion:1,Digest:digestBytes(data),Full:true}}
 blocks,err:=VerifiedSyntaxBlocks(s)
 if err!=nil {t.Fatal(err)}
 a,err:=BlockAtOpener(blocks,3)
 if err!=nil||a.Span!=(Span{2,7})||a.Body!=(Span{4,6}) {t.Fatalf("declaration: %+v %v",a,err)}
 b,err:=BlockAtOpener(blocks,4)
 if err!=nil||b.Span!=(Span{4,6})||b.Body!=(Span{5,5}) {t.Fatalf("nested statement: %+v %v",b,err)}
 if _,err=BlockAtOpener(blocks,8);err==nil {t.Fatal("single line accepted")}
 s.Coverage.Full=false
 s.Coverage.Ranges=[]Span{{3,7}}
 blocks,err=VerifiedSyntaxBlocks(s)
 if err!=nil {t.Fatal(err)}
 if _,err=BlockAtOpener(blocks,3);err==nil {t.Fatal("unseen doc accepted")}
 s.Path="a.nim"
 if _,err=VerifiedSyntaxBlocks(s);err==nil {t.Fatal("unsupported language accepted")}
}
func TestOMPMarkdownBlockAmbiguity(t *testing.T) {
 for _,bad:=range []string{"# A\ntext <!--\n# B\n-->\n","# A\n  \t# B\n","# A\n> # B\n"} {
  data:=[]byte(bad)
  s:=&Snapshot{Path:"a.md",Bytes:data,SHA256:digestBytes(data),Coverage:Coverage{ProofVersion:1,Digest:digestBytes(data),Full:true}}
  if _,err:=VerifiedSyntaxBlocks(s);err==nil {t.Fatalf("ambiguous Markdown accepted: %q",bad)}
 }
 e:=blockOperationError(Operation{ID:"OP9",Line:2},newError(CodeUnsupported,42,"block","range fallback"))
 v,ok:=e.(*UCError)
 if !ok||v.Line!=2||v.Op!="OP9"||v.Code!=CodeUnsupported {t.Fatalf("diagnostic: %+v",e)}
}
