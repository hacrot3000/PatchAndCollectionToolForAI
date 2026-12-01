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

func TestOMPBlockAdapterLoweringParity(t *testing.T){
 ref:=Ref{Kind:RefFile,ID:"1"}
 data:=[]byte("\ufeffpackage p\r\n//line imaginary.go:1000\r\nfunc A() {\r\n println(1)\r\n}\r\n")
 s:=&Snapshot{Ref:ref,Path:"a.GO",Bytes:data,SHA256:digestBytes(data),Coverage:Coverage{ProofVersion:1,Digest:digestBytes(data),Full:true}}
 r:=&Resolver{Files:map[Ref]*Snapshot{ref:s}}
 op:=Operation{ID:"OP1",Line:1,Kind:OpCut}
 target:=&Target{Ref:ref,Span:Span{3,3},Block:true}
 cache:=map[Ref][]SyntaxBlock{}
 full,e:=r.lowerVerifiedBlock(target,op,false,cache);if e!=nil{t.Fatal(e)}
 if full.Span.Start>3||full.Span.End!=5||full.Block||!target.Block{t.Fatalf("physical block: %+v",full)}
 uncached,e:=r.lowerVerifiedBlock(target,op,false,nil);if e!=nil||*uncached!=*full{t.Fatal("staging divergence",e)}
 body,e:=r.lowerVerifiedBlock(target,op,true,cache);if e!=nil||body.Span!=(Span{4,4}){t.Fatal("body mismatch",body,e)}
 after:=*target;after.After=true
 dest,e:=r.lowerVerifiedBlock(&after,op,false,cache);if e!=nil||dest.Span!=(Span{5,5}){t.Fatal("placement mismatch",dest,e)}
 s.Path="a.nim"
 if _,e=r.lowerVerifiedBlock(target,op,false,nil);e==nil{t.Fatal("Nim block accepted")}
 p,e:=Parse("d F1:4");if e!=nil{t.Fatal(e)}
 if _,e=r.Resolve(p);e!=nil{t.Fatal("numeric fallback denied",e)}
 caps:=DefaultCapabilities().Languages
 if len(caps)!=2||len(caps["go"])!=3||len(caps["markdown"])!=1||len(caps["nim"])!=0{t.Fatal(caps)}
}

func TestOMPMarkdownVerifiedFenceAndPartialCoverage(t *testing.T){
 data:=[]byte("# A\ntext\n~~~go\n# not a heading\n~~~\n## Child\nchild\n# B\nlast\n")
 s:=&Snapshot{Path:"a.markdown",Bytes:data,SHA256:digestBytes(data),Coverage:Coverage{ProofVersion:1,Digest:digestBytes(data),Full:true}}
 blocks,e:=VerifiedSyntaxBlocks(s);if e!=nil{t.Fatal(e)}
 a,e:=BlockAtOpener(blocks,1);if e!=nil||a.Span!=(Span{1,7}){t.Fatal(a,e)}
 if _,e=BlockAtOpener(blocks,4);e==nil{t.Fatal("fenced heading exposed")}
 s.Coverage.Full=false;s.Coverage.Ranges=[]Span{{Start:6,End:7}}
 blocks,e=VerifiedSyntaxBlocks(s);if e!=nil||len(blocks)!=1||blocks[0].Opener!=6{t.Fatal(blocks,e)}
}
