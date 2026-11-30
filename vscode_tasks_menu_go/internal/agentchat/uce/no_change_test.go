package uce

import (
 "testing"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestOMPNoChangeSemanticFingerprint(t *testing.T){
 proof:=func(id,raw,program,project string)string{
  ref:=Ref{Kind:RefFile,ID:id};s,r:=testSnapshot(ref,raw);r.Files[ref]=s
  p,e:=Parse(program);if e!=nil{t.Fatal(e)}
  res,e:=r.Resolve(p);if e!=nil{t.Fatal(e)}
  pkg,e:=Compile(CompileOptions{Identity:patchtool.ProjectIdentity{Key:"k",ID:project},PatchID:"test-"+id,CallID:id,Resolved:res})
  ue,ok:=e.(*UCError);if pkg!=nil||!ok||ue.Code!=CodeNoChange||len(ue.NoChangeSHA256)!=64{t.Fatalf("not a proven no-change: %v",e)}
  return ue.NoChangeSHA256
 }
 a:=proof("1","alpha\n","r F1:1\n+alpha","p")
 b:=proof("2","alpha\n","@F2\ns 1 \"alpha\" \"alpha\"","p")
 if a!=b{t.Fatal("semantic identity differs by opcode/reference")}
 if a==proof("3","beta\n","r F3:1\n+beta","p"){t.Fatal("changed baseline reused fingerprint")}
 if a==proof("4","alpha\n","r F4:1\n+alpha","other"){t.Fatal("project boundary omitted")}
}
