package commandrequest

import (
 "context"
 "os"
 "path/filepath"
 "runtime"
 "strings"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/sshprofile"
)

// A harmless local OpenSSH stand-in verifies argument/stdio boundaries with
// no network. It is not a real host-key/authentication integration test.
func TestSSHExecutorReviewedProfileAndStdin(t *testing.T){
 if runtime.GOOS=="windows"{t.Skip("POSIX fixture")}
 dir:=t.TempDir()
 fake:=filepath.Join(dir,"ssh")
 if err:=os.WriteFile(fake,[]byte("#!/bin/sh\nprintf 'arg=%s\\n' \"$@\"\nprintf 'STDIN\\n'\n/bin/cat\nexit 7\n"),0700);err!=nil{t.Fatal(err)}
 t.Setenv("PATH",dir+string(os.PathListSeparator)+os.Getenv("PATH"))
 p:=sshprofile.Profile{ID:"fixture-ssh",Name:"SSH fixture",Host:"127.0.0.1",Port:2222,Username:"fixture",AuthMethod:sshprofile.AuthAgent}
 revision,err:=SSHProfileRevision(p);if err!=nil{t.Fatal(err)}
 r,s:=fixture()
 s.Owner="local"
 r.Blocks[0].Target=Target{Type:"ssh",ProfileID:p.ID}
 r.Blocks[0].Script="printf 'not executed by fixture\\n'"
 s.TargetRevision=revision
 l,err:=NewLedger(r,[]Scope{s});if err!=nil{t.Fatal(err)}
 d,_:=ApprovalDigest(s,r.Blocks[0])
 if _,err=l.Begin("cmd1",s,l.Revision,d,time.Now());err!=nil{t.Fatal(err)}
 changed:=p;changed.Port++
 if _,err=RunSSH(context.Background(),l.Entries[0],s,changed,nil);err==nil{t.Fatal("changed profile admitted")}
 receipt,err:=RunSSH(context.Background(),l.Entries[0],s,p,nil)
 if err!=nil||receipt.Status!=Failed||receipt.ExitCode==nil||*receipt.ExitCode!=7{t.Fatalf("unexpected SSH receipt: %+v %v",receipt,err)}
 out:=receipt.Console.Console
 for _,want:=range []string{"arg=StrictHostKeyChecking=yes\n","arg=ClearAllForwardings=yes\n","arg=ForwardAgent=no\n","arg=fixture@127.0.0.1\n","arg=/bin/bash --noprofile --norc -s\n","STDIN\n"+r.Blocks[0].Script}{
  if !strings.Contains(out,want){t.Fatalf("missing %q in %q",want,out)}
 }
 if strings.Contains(out,"arg="+r.Blocks[0].Script){t.Fatal("script leaked into SSH argv")}
}
