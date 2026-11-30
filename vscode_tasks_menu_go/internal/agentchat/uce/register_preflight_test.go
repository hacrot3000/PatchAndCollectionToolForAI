package uce

import (
 "os"
 "os/exec"
 "path/filepath"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/patchtool"
)

// Verify the native preflight rather than a parallel Go implementation.
// A read-only source must not become a rollback target, yet drift must
// reject the exact approved package even when its destination is unchanged.
func TestNativeReuseSourcePreflight(t *testing.T){
 src, dst:="keep\r\n","target\n"
 f1,f2:=Ref{Kind:RefFile,ID:"1"},Ref{Kind:RefFile,ID:"2"}
 resolver:=&Resolver{Files:map[Ref]*Snapshot{
  f1:{Ref:f1,Path:"src/source.go",Bytes:[]byte(src),SHA256:DigestString(src),Coverage:Coverage{Full:true}},
  f2:{Ref:f2,Path:"src/target.go",Bytes:[]byte(dst),SHA256:DigestString(dst),Coverage:Coverage{Full:true}},
 }}
 proposal,err:=Parse("cp F1:1 F2:end");if err!=nil{t.Fatal(err)}
 res,err:=resolver.Resolve(proposal);if err!=nil{t.Fatal(err)}
 identity:=patchtool.ProjectIdentity{Key:"k",ID:"11111111-1111-1111-1111-111111111111"}
 pkg,err:=Compile(CompileOptions{Identity:identity,PatchID:"reuse-native-test",Resolved:res});if err!=nil{t.Fatal(err)}
 if len(pkg.Targets)!=1||pkg.Targets[0]!="src/target.go"{t.Fatalf("read source promoted to mutation: %v",pkg.Targets)}
 if res.ReadSources["src/source.go"]!=DigestString(src){t.Fatal("missing exact source precondition")}
 root:=t.TempDir()
 if err=os.MkdirAll(filepath.Join(root,"src"),0755);err!=nil{t.Fatal(err)}
 if err=os.MkdirAll(filepath.Join(root,"patchs"),0755);err!=nil{t.Fatal(err)}
 write:=func(path,text string){t.Helper();if err:=os.WriteFile(filepath.Join(root,path),[]byte(text),0644);err!=nil{t.Fatal(err)}}
 write("src/source.go",src);write("src/target.go",dst)
 write(".python_patch_tool.json",`{"project":{"key":"k","id":"11111111-1111-1111-1111-111111111111"}}`)
 pkgPath:=filepath.Join(t.TempDir(),"reuse.zip")
 if err=os.WriteFile(pkgPath,pkg.Bytes,0644);err!=nil{t.Fatal(err)}
 wd,err:=os.Getwd();if err!=nil{t.Fatal(err)}
 runner,err:=findRepoFile(wd,"_patch_lib/python_patch_runner.py");if err!=nil{t.Skipf("native runner unavailable: %v",err)}
 validate:=func()([]byte,error){cmd:=exec.Command("python3",runner,"validate","--patch",pkgPath,"--transaction","off");cmd.Dir=root;return cmd.CombinedOutput()}
 if out,e:=validate();e!=nil||!strings.Contains(string(out),"READY_TO_APPLY"){t.Fatalf("native source-only preflight: %v\n%s",e,out)}
 write("src/source.go","stale\n")
 if out,e:=validate();e==nil||!strings.Contains(string(out),"source_drift"){t.Fatalf("stale reuse accepted: %v\n%s",e,out)}
 if data,e:=os.ReadFile(filepath.Join(root,"src/target.go"));e!=nil||string(data)!=dst{t.Fatalf("preflight changed destination: %q %v",data,e)}
 // Native target alias protection must reject even before digest comparison.
 if err=os.Remove(filepath.Join(root,"src/source.go"));err!=nil{t.Fatal(err)}
 if err=os.Link(filepath.Join(root,"src/target.go"),filepath.Join(root,"src/source.go"));err!=nil{t.Logf("hard link unsupported: %v",err);return}
 if out,e:=validate();e==nil||!strings.Contains(string(out),"uce_read_source_invalid"){t.Fatalf("physical alias accepted: %v\n%s",e,out)}
}
