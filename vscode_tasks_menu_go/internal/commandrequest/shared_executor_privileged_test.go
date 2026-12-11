//go:build linux

package commandrequest

import (
 "context"
 "encoding/json"
 "fmt"
 "os"
 "os/exec"
 "os/user"
 "path/filepath"
 "strconv"
 "strings"
 "syscall"
 "testing"
 "time"
)

// Opt-in fixture only, on an isolated ephemeral Linux runner. It performs
// actual credential dropping and peer authentication with harmless scripts
// and synthetic files, never a production connection or existing user.
func TestSharedExecutorPrivilegedFixture(t *testing.T){
 if os.Getenv("TASKDECK_CER_PRIVILEGED_FIXTURE")!="1"{t.Skip("privileged ephemeral runner fixture only")}
 if os.Geteuid()!=0||!noNewPrivileges(){t.Fatal("fixture requires root and NoNewPrivileges")}
 for _,id:=range []string{"22100","22101","22102","22103"}{
  if _,err:=user.LookupId(id);err==nil{t.Fatalf("fixture UID %s already exists",id)}
  if _,err:=user.LookupGroupId(id);err==nil{t.Fatalf("fixture GID %s already exists",id)}
 }
 root,err:=os.MkdirTemp("/var/lib","taskdeck-cer-fixture-");if err!=nil{t.Fatal(err)};defer os.RemoveAll(root)
 if err=os.Chmod(root,0755);err!=nil{t.Fatal(err)}
 mkdir:=func(name string,mode os.FileMode,uid,gid int)string{
  t.Helper();p:=filepath.Join(root,name)
  if err:=os.Mkdir(p,mode);err!=nil{t.Fatal(err)}
  if err:=os.Chown(p,uid,gid);err!=nil{t.Fatal(err)}
  return p
 }
 file:=func(path,text string,mode os.FileMode,uid,gid int){
  t.Helper();if err:=os.WriteFile(path,[]byte(text),mode);err!=nil{t.Fatal(err)}
  if err:=os.Chown(path,uid,gid);err!=nil{t.Fatal(err)}
 }
 work:=mkdir("work",0755,0,0)
 state:=mkdir("intents",0700,0,0)
 aliceHome:=mkdir("alice",0700,22101,22101)
 bobHome:=mkdir("bob",0700,22102,22102)
 rootSecret:=filepath.Join(root,"root-private");file(rootSecret,"root-fixture",0600,0,0)
 daemonSecret:=filepath.Join(root,"daemon-private");file(daemonSecret,"daemon-fixture",0600,22100,22100)
 bobSecret:=filepath.Join(bobHome,"private");file(bobSecret,"bob-fixture",0600,22102,22102)
 aliceSecret:=filepath.Join(aliceHome,"private");file(aliceSecret,"alice-fixture",0600,22101,22101)
 executable,err:=os.Executable();if err!=nil{t.Fatal(err)}
 binary,err:=os.ReadFile(executable);if err!=nil{t.Fatal(err)}
 clientBinary:=filepath.Join(root,"fixture-client")
 if err=os.WriteFile(clientBinary,binary,0755);err!=nil{t.Fatal(err)}
 a:=SharedAccount{Binding:SharedBinding{"user:alice","rbac-fixture","native-fixture",work},UID:22101,GID:22101,Home:aliceHome}
 b:=a;b.Binding.Owner="user:bob";b.UID=22102;b.GID=22102;b.Home=bobHome
 config:=SharedExecutorConfig{ClientUID:22100,ClientGID:22100,Socket:filepath.Join(root,"executor.sock"),StateDir:state,Accounts:[]SharedAccount{a,b}}
 if err=config.Validate();err!=nil{t.Fatal(err)}
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 done:=make(chan error,1)
 go func(){done<-ServeSharedExecutor(ctx,config)}()
 deadline:=time.Now().Add(5*time.Second)
 for{
  select{case err:=<-done:t.Fatalf("supervisor exited: %v",err);default:}
  st,err:=os.Lstat(config.Socket)
  if err==nil&&st.Mode()&os.ModeSocket!=0&&st.Mode().Perm()==0660{break}
  if time.Now().After(deadline){t.Fatal("supervisor socket unavailable")}
  time.Sleep(20*time.Millisecond)
 }
 run:=func(uid int,owner,script,expect string)string{
  t.Helper()
  binding:=a.Binding;binding.Owner=owner
  raw,_:=json.Marshal(binding)
  cmd:=exec.Command(clientBinary,"-test.run=^TestSharedExecutorClientHelper$")
  cmd.Env=[]string{"PATH=/usr/bin:/bin","TASKDECK_CER_FIXTURE_CLIENT=1","CER_SOCKET="+config.Socket,"CER_BINDING="+string(raw),"CER_SCRIPT="+script,"CER_EXPECT="+expect}
  // A foreign UID is intentionally given the socket group; SO_PEERCRED
  // must still deny it independently of filesystem group permissions.
  cmd.SysProcAttr=&syscall.SysProcAttr{Credential:&syscall.Credential{Uid:uint32(uid),Gid:22100,Groups:[]uint32{}}}
  out,err:=cmd.CombinedOutput();if err!=nil{t.Fatalf("client UID %d: %v %s",uid,err,out)}
  return string(out)
 }
 run(22103,a.Binding.Owner,"printf 'must not execute\\n'","peer-denied")
 script:=func(own,other string)string{
  return fmt.Sprintf("id -u; id -g; id -G; grep -E '^(NoNewPrivs|CapEff|CapAmb):' /proc/self/status; cat %q; for p in %q %q %q; do if cat \"$p\" >/dev/null 2>&1; then echo LEAK; exit 91; else echo DENIED; fi; done",own,other,rootSecret,daemonSecret)
 }
 out:=run(22100,a.Binding.Owner,script(aliceSecret,bobSecret),"success")
 for _,s:=range []string{"22101\\n22101\\n22101\\n","NoNewPrivs:\\t1","CapEff:\\t0000000000000000","CapAmb:\\t0000000000000000","alice-fixture","DENIED\\nDENIED\\nDENIED"}{if !strings.Contains(out,s){t.Fatalf("wrong Alice receipt: %s",out)}}
 if strings.Contains(out,"LEAK")||strings.Contains(out,"bob-fixture"){t.Fatal("cross-owner secret exposed")}
 out=run(22100,b.Binding.Owner,script(bobSecret,aliceSecret),"success")
 for _,s:=range []string{"22102\\n22102\\n22102\\n","bob-fixture","DENIED\\nDENIED\\nDENIED"}{if !strings.Contains(out,s){t.Fatalf("wrong Bob receipt: %s",out)}}
 if strings.Contains(out,"LEAK")||strings.Contains(out,"alice-fixture"){t.Fatal("cross-owner secret exposed")}
 run(22100,a.Binding.Owner,"printf 'must not replay\\n'","unknown")
 entries,err:=os.ReadDir(state);if err!=nil||len(entries)!=2{t.Fatalf("wrong durable intent count %d %v",len(entries),err)}
 cancel()
 select{case err:=<-done:if err!=nil{t.Fatal(err)};case <-time.After(5*time.Second):t.Fatal("supervisor did not stop")}
}

func TestSharedExecutorClientHelper(t *testing.T){
 if os.Getenv("TASKDECK_CER_FIXTURE_CLIENT")!="1"{t.Skip("fixture subprocess only")}
 if os.Geteuid()==0{t.Fatal("client must never be root")}
 var b SharedBinding
 if err:=json.Unmarshal([]byte(os.Getenv("CER_BINDING")),&b);err!=nil{t.Fatal(err)}
 client,err:=NewSharedExecutorClient(os.Getenv("CER_SOCKET"));if err!=nil{t.Fatal(err)}
 r,err:=client.Resolve(context.Background(),b)
 expect:=os.Getenv("CER_EXPECT")
 if expect=="peer-denied"{if err==nil{t.Fatal("foreign UID accepted")};return}
 if err!=nil{t.Fatal(err)}
 block:=Block{ID:"fixture-block",Title:"Fixture",Target:Target{Type:"local"},Shell:"sh",Script:os.Getenv("CER_SCRIPT"),TimeoutSeconds:10,Capture:Capture{Mode:"full"}}
 scope:=Scope{Owner:b.Owner,SharedProjectID:b.SharedProjectID,ProjectID:b.ProjectID,Workspace:b.Workspace,Generation:r.Generation,SessionID:"fixture-session",CallID:"fixture-call",TargetRevision:r.Local.Revision,TargetLabel:r.Local.Label}
 digest,err:=ApprovalDigest(scope,block);if err!=nil{t.Fatal(err)}
 entry:=Entry{Block:block,Original:block,Scope:scope,Status:Running,ApprovalDigest:digest,StartedAt:time.Now().UTC()}
 receipt,err:=client.Execute(context.Background(),entry,scope);if err!=nil{t.Fatal(err)}
 if string(receipt.Status)!=expect{t.Fatalf("expected %s got %+v",expect,receipt)}
 fmt.Printf("CER_UID=%s CER_CONSOLE=%s\n",strconv.Itoa(os.Geteuid()),strconv.Quote(receipt.Console.Console))
}
