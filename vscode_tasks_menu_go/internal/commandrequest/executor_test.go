package commandrequest

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestLocalExecutorRequiresExactAdmission(t *testing.T){
	if runtime.GOOS=="windows"{t.Skip("POSIX shell adapter")}
	if _,err:=os.Stat("/bin/bash");err!=nil{t.Skip("bash not installed")}
	root,err:=filepath.EvalSymlinks(t.TempDir());if err!=nil{t.Fatal(err)}
	r,s:=fixture()
 s.Owner="local"
	s.Workspace=root
	r.Blocks[0].Script="printf 'out\\n'; printf 'err\\n' >&2; exit 7"
	l,err:=NewLedger(r,[]Scope{s});if err!=nil{t.Fatal(err)}
	if _,err=RunLocal(context.Background(),l.Entries[0],s);err==nil{t.Fatal("pending block ran")}
	digest,_:=ApprovalDigest(s,r.Blocks[0])
	if _,err=l.Begin("cmd1",s,l.Revision,digest,time.Now());err!=nil{t.Fatal(err)}
	other:=s;other.Generation="changed"
	if _,err=RunLocal(context.Background(),l.Entries[0],other);err==nil{t.Fatal("foreign generation ran")}
	got,err:=RunLocal(context.Background(),l.Entries[0],s)
	if err!=nil||got.Status!=Failed||got.ExitCode==nil||*got.ExitCode!=7||got.Console.Console!="out\nerr\n"{t.Fatalf("unexpected receipt: %+v %v",got,err)}
}


func TestCERExecutionPolicyPreservesSingleShell(t *testing.T){
 if runtime.GOOS=="windows"{t.Skip("POSIX shell")}
 for _,shell:=range []string{"sh","bash"}{
  if _,err:=os.Stat("/bin/"+shell);err!=nil{continue}
  for _,stop:=range []bool{false,true}{
   t.Run(shell+map[bool]string{false:"/sequential",true:"/stop"}[stop],func(t *testing.T){
    root,err:=filepath.EvalSymlinks(t.TempDir());if err!=nil{t.Fatal(err)}
    r,s:=fixture();s.Owner="local";s.Workspace=root
    b:=r.Blocks[0];b.Shell=shell
    b.Script="name=shared\nexport CER_SHARED=exported\nmkdir subdir\ncd subdir\nprintf '%s\\n' \"$name\"\nfalse\nrc=$?\nprintf 'rc=%s env=%s cwd=%s\\n' \"$rc\" \"$CER_SHARED\" \"${PWD##*/}\"\nexit \"$rc\"\n"
    b.StopOnError=stop;r.Blocks[0]=b
    l,err:=NewLedger(r,[]Scope{s});if err!=nil{t.Fatal(err)}
    old:=b;old.StopOnError=!b.StopOnError
    stale,_:=ApprovalDigest(s,old)
    if _,err=l.Begin(b.ID,s,l.Revision,stale,time.Now());err==nil{t.Fatal("stale execution policy approved")}
    d,_:=ApprovalDigest(s,b)
    if _,err=l.Begin(b.ID,s,l.Revision,d,time.Now());err!=nil{t.Fatal(err)}
    got,err:=RunLocal(context.Background(),l.Entries[0],s)
    want:="shared\nrc=1 env=exported cwd=subdir\n";if stop{want="shared\n"}
    if err!=nil||got.Status!=Failed||got.ExitCode==nil||*got.ExitCode!=1||got.Console.Console!=want{t.Fatalf("wrong mode receipt: %+v %v",got,err)}
    if err=l.FinishReceipt(b.ID,s,l.Revision,got);err!=nil{t.Fatal(err)}
    p,err:=l.Preview("");if err!=nil||p.Results[0].StopOnError!=stop||!ValidSubmission(r,p){t.Fatal("execution mode lost in result",err)}
   })
  }
 }
}
