package uce

import "testing"

func TestVerifiedGoBlocksPhysicalCoverage(t *testing.T){
 data:=[]byte("package p\n//line fake.go:200\n// Doc.\nfunc A() {\n}\nfunc B() {} // trailing comment\n")
 cov:=Coverage{ProofVersion:1,Digest:digestBytes(data),Full:true}
 blocks,err:=VerifiedGoBlocks("a.go",data,cov,32)
 if err!=nil||len(blocks)!=1||blocks[0].Name!="A"||blocks[0].Span.End!=5{t.Fatalf("unexpected physical blocks: %+v %v",blocks,err)}
 cov.Full=false;cov.Ranges=[]Span{{Start:4,End:4}}
 blocks,err=VerifiedGoBlocks("a.go",data,cov,32)
 if err!=nil||len(blocks)!=0{t.Fatalf("partial declaration exposed: %+v %v",blocks,err)}
}
