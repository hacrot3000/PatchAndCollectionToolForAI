package uce

import "testing"

func TestOMPProposalDependencyParity(t *testing.T){
 p,err:=Parse("r F1:2\n+new\nguard F2 H3 Q4 C5 F1\ncheck X6")
 if err!=nil{t.Fatal(err)}
 refs:=ProposalRefs(p)
 deps:=proposalDependencies(p)
 seen:=map[string]int{}
 for _,ref:=range deps{seen[ref.String()]++}
 for _,id:=range []string{"F1","F2","H3","Q4","X6"}{if seen[id]!=1{t.Fatalf("missing or duplicate %s: %v",id,deps)}}
 if len(refs)!=2||seen["C5"]!=0{t.Fatal("guard ownership changed",refs,deps)}
}
