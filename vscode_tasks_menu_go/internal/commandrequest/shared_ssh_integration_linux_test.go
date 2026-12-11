//go:build linux

package commandrequest

import (
 "context"
 "fmt"
 "net"
 "os"
 "os/exec"
 "os/user"
 "path/filepath"
 "strconv"
 "strings"
 "testing"
 "time"
)

// This test is opt-in only on the ephemeral CI machine. It launches a
// dedicated loopback sshd, with a newly generated host key and exactly one
// authorized fixture key. It neither reads nor changes existing SSH keys
// or any production SSH configuration.
func TestSharedExecutorRealSSHFixture(t *testing.T){
 if os.Getenv("TASKDECK_CER_SSH_FIXTURE")!="1"{t.Skip("ephemeral loopback SSH fixture only")}
 if os.Geteuid()!=0||!noNewPrivileges(){t.Fatal("root fixture with no-new-privileges required")}
 u,err:=user.Lookup(os.Getenv("CER_SSH_FIXTURE_USER"))
 if err!=nil||u.Username=="root"||strings.ContainsAny(u.Username," \t\r\n"){t.Fatal("unprivileged fixture account required",err)}
 uid,err:=strconv.ParseUint(u.Uid,10,32);if err!=nil||uid<1000{t.Fatal("invalid fixture uid",err)}
 gid,err:=strconv.ParseUint(u.Gid,10,32);if err!=nil||gid<1000{t.Fatal("invalid fixture gid",err)}
 root,err:=os.MkdirTemp("/var/lib","cer-ssh-fixture-");if err!=nil{t.Fatal(err)};defer os.RemoveAll(root)
 if err=os.Chmod(root,0755);err!=nil{t.Fatal(err)}
 work:=filepath.Join(root,"work")
 home:=filepath.Join(root,"home")
 intents:=filepath.Join(root,"intents")
 for _,p:=range []string{work,home,intents}{if err=os.Mkdir(p,0700);err!=nil{t.Fatal(err)}}
 if err=os.Chmod(work,0755);err!=nil{t.Fatal(err)}
 if err=os.Chown(home,int(uid),int(gid));err!=nil{t.Fatal(err)}
 hostKey:=filepath.Join(root,"host_key")
 key:=filepath.Join(root,"client_key")
 for _,p:=range []string{hostKey,key}{
  cmd:=exec.Command("/usr/bin/ssh-keygen","-q","-t","ed25519","-N","","-f",p)
  if out,err:=cmd.CombinedOutput();err!=nil{t.Fatalf("fixture keygen: %v %s",err,out)}
 }
 if err=os.Chown(key,0,int(gid));err!=nil{t.Fatal(err)}
 if err=os.Chmod(key,0440);err!=nil{t.Fatal(err)}
 clientPub,err:=os.ReadFile(key+".pub");if err!=nil{t.Fatal(err)}
 auth:=filepath.Join(root,"authorized_keys")
 if err=os.WriteFile(auth,append([]byte("restrict "),clientPub...),0644);err!=nil{t.Fatal(err)}
 hostPub,err:=os.ReadFile(hostKey+".pub");if err!=nil{t.Fatal(err)}
 listener,err:=net.Listen("tcp4","127.0.0.1:0");if err!=nil{t.Fatal(err)}
 port:=listener.Addr().(*net.TCPAddr).Port;_ = listener.Close()
 hostPort:=fmt.Sprintf("[127.0.0.1]:%d ",port)
 known:=filepath.Join(root,"known_hosts")
 if err=os.WriteFile(known,append([]byte(hostPort),hostPub...),0644);err!=nil{t.Fatal(err)}
 configPath:=filepath.Join(root,"sshd_config")
 cfg:=fmt.Sprintf("Port %d\nListenAddress 127.0.0.1\nHostKey %s\nPidFile %s\nAuthorizedKeysFile %s\nAllowUsers %s\nPermitRootLogin no\nPasswordAuthentication no\nKbdInteractiveAuthentication no\nPubkeyAuthentication yes\nAuthenticationMethods publickey\nUsePAM yes\nStrictModes yes\nDisableForwarding yes\nPermitTTY no\nPermitUserEnvironment no\nLogLevel ERROR\n",port,hostKey,filepath.Join(root,"sshd.pid"),auth,u.Username)
 if err=os.WriteFile(configPath,[]byte(cfg),0600);err!=nil{t.Fatal(err)}
 // CI creates the privilege-separation directory separately. No system sshd
 // service is started, stopped or edited by this test.
 sshd:="/usr/sbin/sshd"
 if out,err:=exec.Command(sshd,"-t","-f",configPath).CombinedOutput();err!=nil{t.Fatalf("fixture sshd config: %v %s",err,out)}
 logPath:=filepath.Join(root,"sshd.log")
 logFile,err:=os.OpenFile(logPath,os.O_CREATE|os.O_WRONLY,0600);if err!=nil{t.Fatal(err)};defer logFile.Close()
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 server:=exec.CommandContext(ctx,sshd,"-D","-e","-f",configPath)
 server.Stdout=logFile;server.Stderr=logFile
 if err=server.Start();err!=nil{t.Fatal(err)}
 defer func(){cancel();_ = server.Wait()}()
 deadline:=time.Now().Add(5*time.Second)
 for{
  conn,err:=net.DialTimeout("tcp4",fmt.Sprintf("127.0.0.1:%d",port),100*time.Millisecond)
  if err==nil{conn.Close();break}
  if time.Now().After(deadline){raw,_:=os.ReadFile(logPath);t.Fatalf("loopback sshd not ready: %s",raw)}
  time.Sleep(30*time.Millisecond)
 }
 account:=SharedAccount{Binding:SharedBinding{"user:ssh-fixture","rbac-fixture","native-fixture",work},UID:uint32(uid),GID:uint32(gid),Home:home,SSH:[]SharedSSHProfile{{ID:"loopback",Name:"Loopback fixture",Host:"127.0.0.1",Port:port,Username:u.Username,IdentityFile:key,KnownHostsFile:known}}}
 config:=SharedExecutorConfig{ClientUID:22100,ClientGID:22100,Socket:filepath.Join(root,"executor.sock"),StateDir:intents,Accounts:[]SharedAccount{account}}
 if err=config.Validate();err!=nil{t.Fatal(err)}
 prepare:=func(id,script string,timeout int)(SharedAccount,SharedResolution,SharedExecution){
  t.Helper()
  a,r,err:=config.resolve(account.Binding);if err!=nil{t.Fatal(err)}
  target,ok:=r.Target(Target{Type:"ssh",ProfileID:"loopback"});if !ok{t.Fatal("SSH fixture profile unavailable")}
  b:=Block{ID:id,Title:"Loopback fixture",Target:target.Target,Shell:"sh",Script:script,TimeoutSeconds:timeout,Capture:Capture{Mode:"full"}}
  s:=Scope{Owner:account.Binding.Owner,SharedProjectID:account.Binding.SharedProjectID,ProjectID:account.Binding.ProjectID,Workspace:work,Generation:r.Generation,SessionID:"fixture-session",CallID:"fixture-call",TargetRevision:target.Revision,TargetLabel:target.Label}
  d,err:=ApprovalDigest(s,b);if err!=nil{t.Fatal(err)}
  return a,r,SharedExecution{Scope:s,Block:b,ApprovalDigest:d}
 }
 a,r,e:=prepare("one","id -u; printf 'loopback-ok\\n'; printf 'stderr-ok\\n' >&2; exit 7",10)
 got,err:=runSharedApproved(ctx,a,r,e)
 if err!=nil||got.Status!=Failed||got.ExitCode==nil||*got.ExitCode!=7||!strings.Contains(got.Console.Console,u.Uid+"\n")||!strings.Contains(got.Console.Console,"loopback-ok\n")||!strings.Contains(got.Console.Console,"stderr-ok\n"){
  logs,_:=os.ReadFile(logPath);t.Fatalf("real SSH receipt %+v, err=%v, sshd=%s",got,err,logs)
 }
 if ValidateSharedReceipt(got,e.Block)!=nil{t.Fatal("invalid real SSH receipt")}
 // Verify the same multiline script in both policies over real SSH.
 for _,stop:=range []bool{false,true}{
  aa,rr,ee:=prepare("policy","localvar=shared\nexport CER_MODE=exported\nfalse\nrc=$?\nprintf '%s:%s:%s\\n' \"$localvar\" \"$CER_MODE\" \"$rc\"\nexit \"$rc\"\n",10)
  ee.Block.StopOnError=stop
  ee.ApprovalDigest,err=ApprovalDigest(ee.Scope,ee.Block);if err!=nil{t.Fatal(err)}
  got,err:=runSharedApproved(ctx,aa,rr,ee)
  want:="shared:exported:1\n";if stop{want=""}
  if err!=nil||got.Status!=Failed||got.ExitCode==nil||*got.ExitCode!=1||got.Console.Console!=want{t.Fatalf("remote stop_on_error=%v: %+v %v",stop,got,err)}
 }
 // Change the pin, first prove the original approval is stale, then prove
 // even a newly reviewed wrong host pin does not execute the script.
 if err=os.WriteFile(known,append([]byte(hostPort),clientPub...),0644);err!=nil{t.Fatal(err)}
 _,changed,err:=config.resolve(account.Binding);if err!=nil||e.Validate(changed)==nil{t.Fatal("changed host pin accepted",err)}
 a,r,e=prepare("wrong-host","printf 'must-not-execute\\n'",10)
 got,err=runSharedApproved(ctx,a,r,e)
 if err!=nil||got.Status!=Unknown||strings.Contains(got.Console.Console,"must-not-execute"){t.Fatalf("wrong host key not refused: %+v %v",got,err)}
 if err=os.WriteFile(known,append([]byte(hostPort),hostPub...),0644);err!=nil{t.Fatal(err)}
 a,r,e=prepare("timeout","printf 'started\\n'; sleep 2; printf 'finished\\n'",1)
 got,err=runSharedApproved(ctx,a,r,e)
 if err!=nil||got.Status!=Unknown||got.ExitCode!=nil{t.Fatalf("timeout incorrectly established remote outcome: %+v %v",got,err)}
}
