//go:build linux && (amd64 || arm64)

package runtimehost

import (
 "os"
 "os/exec"
 "path/filepath"
 "syscall"
 "strings"
 "testing"
)
func TestRootFSPlanRejectsOverlappingAndUntrustedTargets(t *testing.T){
 for _,p:=range []RootFSPlan{
  {Binds:[]RootBind{{"/","/host",true}}},
  {Binds:[]RootBind{{"/a","/proc",true}}},
  {Binds:[]RootBind{{"/a","/x",false}}},
  {Binds:[]RootBind{{"/a","/a",true},{"/b","/a/b",true}}},
 }{if p.validate()==nil{t.Fatal(p)}}
 if e:=(RootFSPlan{Binds:[]RootBind{{"/a","/a",false},{"/b","/bin/tool",true}}}).validate();e!=nil{t.Fatal(e)}
}
func TestKernelRootFSFixture(t *testing.T){
 if os.Getenv("TD_ROOTFS_CHILD")=="1"{
  if os.Geteuid()==0{t.Fatal("root child")}
  if b,e:=os.ReadFile(filepath.Join(os.Getenv("TD_ROOTFS_WORK"),"input"));e!=nil||string(b)!="fixture"{t.Fatal(string(b),e)}
  if e:=os.WriteFile(filepath.Join(os.Getenv("TD_ROOTFS_WORK"),"output"),[]byte("ok"),0600);e!=nil{t.Fatal(e)}
  if _,e:=os.ReadFile("/etc/passwd");e==nil{t.Fatal("host file exposed")}
  if e:=os.WriteFile("/etc/opencode/opencode.json",[]byte("bad"),0600);e==nil{t.Fatal("managed config writable")}
  if e:=os.WriteFile("/unexpected",[]byte("bad"),0600);e==nil{t.Fatal("root writable")}
  return
 }
 if os.Getenv("TD_REQUIRE_ROOTFS")!="1"{t.Skip("requires isolated privileged mount fixture")}
 if os.Geteuid()!=0{t.Fatal("root required")}
 parent:=t.TempDir();if e:=os.Chmod(parent,0700);e!=nil{t.Fatal(e)}
 workspace:=filepath.Join(parent,"work");if e:=os.Mkdir(workspace,0755);e!=nil{t.Fatal(e)};if e:=os.Chown(workspace,65534,65534);e!=nil{t.Fatal(e)}
 if e:=os.WriteFile(filepath.Join(workspace,"input"),[]byte("fixture"),0644);e!=nil{t.Fatal(e)}
 config:=filepath.Join(parent,"config.json");if e:=os.WriteFile(config,[]byte("{}"),0644);e!=nil{t.Fatal(e)}
 // The general provisioner forbids cross-path writable mounts; use the
 // same absolute path as target and let the child read it from its env.
 bin,e:=os.Executable();if e!=nil{t.Fatal(e)}
 root:=filepath.Join(parent,"root")
 plan:=RootFSPlan{Binds:[]RootBind{{Source:workspace,Target:workspace},{Source:config,Target:"/etc/opencode/opencode.json",ReadOnly:true},{Source:bin,Target:"/fixture",ReadOnly:true}}}
 view,e:=provisionRootFS(root,plan);if e!=nil{t.Fatal(e)};defer func(){if e=unmountRootFS(root,view);e!=nil{t.Error(e)}}()
 cmd:=exec.Command("/fixture","-test.run=^TestKernelRootFSFixture$")
 cmd.Dir=workspace;cmd.Env=[]string{"TD_ROOTFS_CHILD=1","TD_ROOTFS_WORK="+workspace}
 cmd.SysProcAttr=&syscall.SysProcAttr{Unshareflags:syscall.CLONE_NEWNS,Chroot:root,Credential:&syscall.Credential{Uid:65534,Gid:65534,Groups:[]uint32{}}}
 if b,e:=cmd.CombinedOutput();e!=nil{t.Fatal(e,string(b))}
 if b,e:=os.ReadFile(filepath.Join(workspace,"output"));e!=nil||string(b)!="ok"{t.Fatal(string(b),e)}
}

func TestHostMountSelectionRejectsOnlyRelevantStack(t *testing.T){
 raw:="1 0 0:1 / / rw - tmpfs tmpfs rw\n2 1 0:2 / /unrelated rw - tmpfs tmpfs rw\n3 1 0:3 / /unrelated rw - tmpfs tmpfs rw\n4 1 0:4 / /private/root ro,nosuid,nodev - tmpfs tmpfs ro\n"
 if _,e:=parseMounts(strings.NewReader(raw));e==nil{t.Fatal("strict child parser accepted duplicate")}
 selected,e:=selectMountLines(raw,"/private/root","");if e!=nil{t.Fatal(e)};m,e:=parseMounts(strings.NewReader(selected));if e!=nil||len(m)!=1||!m["/private/root"].rule.ReadOnly{t.Fatal(m,e)}
 selected,e=selectMountLines(raw,"","3");if e!=nil{t.Fatal(e)};m,e=parseMounts(strings.NewReader(selected));if e!=nil||m["/unrelated"].rule.Device!="0:3"{t.Fatal(m,e)}
 raw+="5 1 0:5 / /private/root rw - tmpfs tmpfs rw\n"
 selected,e=selectMountLines(raw,"/private/root","");if e!=nil{t.Fatal(e)};if _,e=parseMounts(strings.NewReader(selected));e==nil{t.Fatal("runtime stack accepted")}
}
