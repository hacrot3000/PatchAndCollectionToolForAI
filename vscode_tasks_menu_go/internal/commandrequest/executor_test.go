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
