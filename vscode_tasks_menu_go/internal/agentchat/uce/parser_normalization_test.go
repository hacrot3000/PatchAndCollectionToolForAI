package uce

import (
 "reflect"
 "strings"
 "testing"
 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

func TestOMPFramingNormalization(t *testing.T){
 plain:="r F1:2\n+  literal\t "
 raw:="\ufeff"+strings.ReplaceAll(plain,"\n","\r\n")
 a,e:=Parse(plain);if e!=nil{t.Fatal(e)}
 b,e:=Parse(raw);if e!=nil{t.Fatal(e)}
 if !reflect.DeepEqual(a.Ops,b.Ops)||b.Original!=raw||b.RawProgramDigest()==a.RawProgramDigest(){t.Fatal("lost raw framing or changed IR")}
 if !reflect.DeepEqual(b.FramingWarnings(),[]string{"UCE_FRAME_BOM","UCE_FRAME_CRLF"}){t.Fatal(b.FramingWarnings())}
 for _,bad:=range []string{"\"d\" F1:1","r F1:2","r F1:2\n- old","r F1:2\n unframed","compose \"x\"\nuse F1:1","rev P1\nset OP1\nr F1:1\n+x","\ufeff\ufeffd F1:1"}{
  if _,e=Parse(bad);e==nil{t.Fatalf("accepted invalid framing: %q",bad)}
 }
}
func TestOMPNoChangeAndRepairDiagnostic(t *testing.T){
 ref:=Ref{Kind:RefFile,ID:"1"}
 s,r:=testSnapshot(ref,"alpha\n");r.Files[ref]=s
 p,e:=Parse("\ufeffr F1:1\n+alpha");if e!=nil{t.Fatal(e)}
 res,e:=r.Resolve(p);if e!=nil{t.Fatal(e)}
 if !strings.Contains(Preview(res),"warning=UCE_FRAME_BOM"){t.Fatal("missing preview warning")}
 _,e=Compile(CompileOptions{Identity:patchtool.ProjectIdentity{Key:"k",ID:"id"},PatchID:"test",Resolved:res})
 ue,ok:=e.(*UCError);if !ok||ue.Code!=CodeNoChange{t.Fatalf("no-op: %v",e)}
 msg:=RepairDiagnostic(newError(CodeSyntax,3,"OP2","secret source text"))
 if !strings.Contains(msg,"op=OP2")||!strings.Contains(msg,"line=3")||strings.Contains(msg,"secret"){t.Fatal(msg)}
}

func TestOMPAmbiguousFramingAndBoundedSlipClasses(t *testing.T){
 for _,tc:=range []struct{raw,class string}{
  {"r F1:1\n+x\r","line_ending"},
  {"r F1:1\n+x\ry","line_ending"},
  {" d F1:1","indent_header"},
  {"r F1:1","body_frame"},
  {"d \"F1:1\"","quoted_control"},
  {"@\"F1\"",""},
  {"rev P1\nadd\ncheck X1\nend","control_block"},
  {"rev P1\nadd\nend","control_block"},
  {"compose \"x\"\nguard F1\nend","control_block"},
  {"rev P1\nadd\nr F1:1\n+x","control_block"},
  {"PUT 1:","unknown_op"},
 }{
  _,err:=Parse(tc.raw);if err==nil{t.Fatal("ambiguous framing accepted",tc.raw)}
  e,ok:=err.(*UCError);if !ok{t.Fatal(err)}
  if tc.class!=""&&!strings.Contains(RepairDiagnostic(e),"slip="+tc.class){t.Fatal(tc.class,RepairDiagnostic(e))}
 }
 p,e:=Parse("r F1:1\r\n++literal\t \r\n");if e!=nil{t.Fatal(e)}
 if p.Ops[0].Content!="+literal\t "{t.Fatal("literal bytes changed")}
}
