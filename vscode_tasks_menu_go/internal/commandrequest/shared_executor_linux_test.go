//go:build linux

package commandrequest

import (
 "context"
 "os"
 "os/exec"
 "path/filepath"
 "syscall"
 "testing"
)

func sharedConfigFixture()SharedExecutorConfig{
 a:=SharedAccount{Binding:SharedBinding{"user:alice","rbac-project","native-project","/srv/project"},UID:22001,GID:22001,Home:"/srv/cer-homes/alice"}
 z:=a;z.Binding.Owner="user:bob";z.UID=22002;z.GID=22002;z.Home="/srv/cer-homes/bob"
 return SharedExecutorConfig{ClientUID:21000,ClientGID:21000,Socket:"/run/taskdeck-cer/supervisor.sock",StateDir:"/var/lib/taskdeck-cer/intents",Accounts:[]SharedAccount{a,z}}
}
func TestSharedExecutorConfigIsolation(t *testing.T){
 if err:=sharedConfigFixture().Validate();err!=nil{t.Fatal(err)}
 for _,mutate:=range []func(*SharedExecutorConfig){
  func(c *SharedExecutorConfig){c.Accounts[1].UID=c.Accounts[0].UID},
  func(c *SharedExecutorConfig){c.Accounts[1].GID=c.Accounts[0].GID},
  func(c *SharedExecutorConfig){c.Accounts[1].Home=c.Accounts[0].Home},
  func(c *SharedExecutorConfig){c.Accounts[0].UID=c.ClientUID},
  func(c *SharedExecutorConfig){c.Accounts[0].GID=c.ClientGID},
  func(c *SharedExecutorConfig){c.Accounts[0].UID=0},
  func(c *SharedExecutorConfig){c.Accounts[0].UID=^uint32(0)},
  func(c *SharedExecutorConfig){c.ClientUID=0},
  func(c *SharedExecutorConfig){c.StateDir="/srv/project/private-intents"},
  func(c *SharedExecutorConfig){c.Socket="/srv/cer-homes/alice/executor.sock"},
  func(c *SharedExecutorConfig){c.Accounts[1].Binding=c.Accounts[0].Binding},
 }{
  c:=sharedConfigFixture();mutate(&c);if c.Validate()==nil{t.Fatalf("unsafe config accepted: %+v",c)}
 }
}
func TestSharedExecutorPreservesCredentialDrop(t *testing.T){
 cmd:=exec.CommandContext(context.Background(),"/bin/sh","-s")
 cred:=&syscall.Credential{Uid:22001,Gid:22001,Groups:[]uint32{}}
 cmd.SysProcAttr=&syscall.SysProcAttr{Credential:cred,Pdeathsig:syscall.SIGKILL}
 configureProcessGroup(cmd)
 if cmd.SysProcAttr.Credential!=cred||!cmd.SysProcAttr.Setpgid||cmd.SysProcAttr.Pdeathsig!=syscall.SIGKILL||cmd.Cancel==nil{t.Fatal("credential drop lost during process group configuration")}
}
func TestSharedSupervisorDurableOneShot(t *testing.T){
 c:=sharedConfigFixture();c.StateDir=t.TempDir()
 s:=&sharedSupervisor{config:c,active:map[string]bool{}}
 a:=c.Accounts[0];r,scope:=fixture()
 scope.Owner=a.Binding.Owner;scope.ProjectID=a.Binding.ProjectID;scope.SharedProjectID=a.Binding.SharedProjectID;scope.Workspace=a.Binding.Workspace
 e:=SharedExecution{Scope:scope,Block:r.Blocks[0],ApprovalDigest:"fixture"}
 if err:=s.reserve(e);err!=nil{t.Fatal(err)}
 if err:=s.reserve(e);err==nil{t.Fatal("same execution replayed")}
 restarted:=&sharedSupervisor{config:c,active:map[string]bool{}}
 e.Block.Script="printf 'different script'";e.ApprovalDigest="different"
 if err:=restarted.reserve(e);err==nil{t.Fatal("edited intent replayed after restart")}
 e.Scope.AttemptID="retry-attempt";e.Scope.SnapshotID="new-snapshot"
 if err:=restarted.reserve(e);err==nil{t.Fatal("new provider attempt replayed logical block")}
 e.Scope.Owner=c.Accounts[1].Binding.Owner
 if err:=restarted.reserve(e);err!=nil{t.Fatal("distinct owner incorrectly blocked",err)}
 files,err:=os.ReadDir(c.StateDir);if err!=nil||len(files)!=2{t.Fatal("wrong intent count",err)}
 for _,f:=range files{st,err:=os.Stat(filepath.Join(c.StateDir,f.Name()));if err!=nil||st.Mode().Perm()!=0600{t.Fatal("intent not private",err)}}
}
func TestSharedExecutorExactTargetAndProject(t *testing.T){
 c:=sharedConfigFixture();a:=c.Accounts[0];req,scope:=fixture()
 scope.Owner=a.Binding.Owner;scope.ProjectID=a.Binding.ProjectID;scope.SharedProjectID=a.Binding.SharedProjectID;scope.Workspace=a.Binding.Workspace
 scope.Generation="generation";scope.TargetRevision="target";scope.TargetLabel="Isolated local"
 r:=SharedResolution{Version:SharedProtocolVersion,Binding:a.Binding,Generation:scope.Generation,Local:SharedTarget{Target:Target{Type:"local"},Label:scope.TargetLabel,Revision:scope.TargetRevision}}
 d,err:=ApprovalDigest(scope,req.Blocks[0]);if err!=nil{t.Fatal(err)}
 e:=SharedExecution{Scope:scope,Block:req.Blocks[0],ApprovalDigest:d}
 if r.Validate(a.Binding)!=nil||e.Validate(r)!=nil{t.Fatal("exact binding rejected")}
 e.Scope.Owner=c.Accounts[1].Binding.Owner
 if e.Validate(r)==nil{t.Fatal("foreign owner accepted")}
 e.Scope=scope;e.Scope.SharedProjectID="foreign"
 if e.Validate(r)==nil{t.Fatal("foreign project accepted")}
 e.Scope=scope;e.Block.Script+="\n:"
 if e.Validate(r)==nil{t.Fatal("unreviewed script accepted")}
}
