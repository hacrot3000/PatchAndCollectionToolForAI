//go:build linux && (amd64 || arm64)

package sandbox

import (
 "fmt"
 "net"
 "os"
 "os/exec"
 "path/filepath"
 "strconv"
 "testing"
)

func TestPolicyRejectsBroadAndSpecialPaths(t *testing.T){
 p:=Policy{ReadOnly:[]string{"/usr/bin"},Writable:[]string{"/workspace"},BindPort:18000}
 encoded,e:=Encode(p);if e!=nil{t.Fatal(e)};if _,e=Decode(encoded);e!=nil{t.Fatal(e)}
 for _,path:=range []string{"/","/proc","/proc/1/fd","/sys","/dev","/run","/var/run","relative","/a/../b"}{q:=p;q.ReadOnly=[]string{path};if Validate(q)==nil{t.Fatal(path)}}
 q:=p;q.ConnectPorts=[]uint16{18000};if Validate(q)==nil{t.Fatal("runtime API port granted for connect")}
}

func TestKernelLandlockExecFixture(t *testing.T){
 if len(os.Args)>3&&os.Args[len(os.Args)-3]=="--landlock-test"{
  mode,token:=os.Args[len(os.Args)-2],os.Args[len(os.Args)-1]
  if mode=="launch"{
   p,e:=Decode(token);if e!=nil{t.Fatal(e)}
   bin,e:=os.Executable();if e!=nil{t.Fatal(e)}
   e=Exec(p,bin,[]string{bin,"-test.run=^TestKernelLandlockExecFixture$","--landlock-test","child",token},os.Environ());t.Fatal(e)
  }
  if mode!="child"{t.Fatal(mode)}
  p,e:=Decode(token);if e!=nil{t.Fatal(e)}
  if _,e=os.ReadFile(filepath.Join(p.Writable[0],"allowed"));e!=nil{t.Fatal(e)}
  if e=os.WriteFile(filepath.Join(p.Writable[0],"new"),[]byte("ok"),0600);e!=nil{t.Fatal(e)}
  if _,e=os.ReadFile(os.Getenv("TD_TEST_OUTSIDE"));e==nil{t.Fatal("outside read")}
  if _,e=os.OpenFile(p.ReadOnly[1],os.O_WRONLY|os.O_TRUNC,0);e==nil{t.Fatal("readonly truncate")}
  if _,e=os.ReadFile(filepath.Join(p.Writable[0],"escape"));e==nil{t.Fatal("symlink escape")}
  if e=os.Link(os.Getenv("TD_TEST_OUTSIDE"),filepath.Join(p.Writable[0],"hardlink"));e==nil{t.Fatal("cross-boundary link")}
  l,e:=net.Listen("tcp4","127.0.0.1:"+strconv.Itoa(int(p.BindPort)));if e!=nil{t.Fatal(e)};l.Close()
  if l,e=net.Listen("tcp4","127.0.0.1:0");e==nil{l.Close();t.Fatal("unexpected bind")}
  if c,e:=net.Dial("tcp4",os.Getenv("TD_TEST_TCP"));e==nil{c.Close();t.Fatal("unexpected outbound TCP")}
  fmt.Println("LANDLOCK_FIXTURE_PASS");return
 }
 if os.Geteuid()==0{t.Skip("requires unprivileged runner")}
 if _,e:=ABI();e!=nil{t.Skip("Landlock ABI 6 unavailable on runner")}
 dir:=t.TempDir();work:=filepath.Join(dir,"work");if e:=os.Mkdir(work,0700);e!=nil{t.Fatal(e)}
 outside:=filepath.Join(dir,"outside");readonly:=filepath.Join(dir,"readonly")
 for _,path:=range []string{outside,readonly,filepath.Join(work,"allowed")}{if e:=os.WriteFile(path,[]byte("fixture"),0600);e!=nil{t.Fatal(e)}}
 if e:=os.Symlink(outside,filepath.Join(work,"escape"));e!=nil{t.Fatal(e)}
 listener,e:=net.Listen("tcp4","127.0.0.1:0");if e!=nil{t.Fatal(e)};defer listener.Close()
 bind,e:=net.Listen("tcp4","127.0.0.1:0");if e!=nil{t.Fatal(e)};port:=bind.Addr().(*net.TCPAddr).Port;bind.Close()
 bin,e:=os.Executable();if e!=nil{t.Fatal(e)};bin,e=filepath.EvalSymlinks(bin);if e!=nil{t.Fatal(e)}
 p:=Policy{ReadOnly:[]string{bin,readonly},Writable:[]string{work},Devices:[]string{"/dev/null","/dev/urandom"},BindPort:uint16(port)}
 // Go fixture is normally static. Permit canonical dynamic loader roots for
 // race-enabled builds; never grant /etc or /proc wholesale.
 for _,path:=range []string{"/usr/lib","/usr/lib64","/etc/ld.so.cache"}{if real,e:=filepath.EvalSymlinks(path);e==nil{exists:=false;for _,old:=range p.ReadOnly{exists=exists||old==real};if !exists{p.ReadOnly=append(p.ReadOnly,real)}}}
 token,e:=Encode(p);if e!=nil{t.Fatal(e)};cmd:=exec.Command(bin,"-test.run=^TestKernelLandlockExecFixture$","--landlock-test","launch",token)
 cmd.Env=append(os.Environ(),"TD_TEST_OUTSIDE="+outside,"TD_TEST_TCP="+listener.Addr().String())
 raw,e:=cmd.CombinedOutput();if e!=nil{t.Fatal(e,string(raw))};t.Log(string(raw))
}
