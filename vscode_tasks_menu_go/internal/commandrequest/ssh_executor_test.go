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
 t.Setenv("SSH_AUTH_SOCK",filepath.Join(dir,"agent.sock"))
 p:=sshprofile.Profile{ID:"fixture-ssh",Name:"SSH fixture",Host:"127.0.0.1",Port:2222,Username:"fixture",AuthMethod:sshprofile.AuthAgent}
 revision,err:=SSHProfileRevision(p);if err!=nil{t.Fatal(err)}
 r,s:=fixture()
 s.Owner="local"
 s.Workspace=dir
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
 if strings.Contains(out,"arg=-F\n"){t.Fatal("local authentication config discarded")}
 for _,want:=range []string{"arg=HostName=127.0.0.1\n","arg=ProxyCommand=none\n","arg=RemoteCommand=none\n"}{if !strings.Contains(out,want){t.Fatal("missing destination/command guard",want)}}
 if strings.Contains(out,"arg="+r.Blocks[0].Script){t.Fatal("script leaked into SSH argv")}
 // Mode changes require a fresh reviewed block and are applied to the remote interpreter.
 r.Blocks[0].StopOnError=true
 l,err=NewLedger(r,[]Scope{s});if err!=nil{t.Fatal(err)}
 d,_=ApprovalDigest(s,r.Blocks[0]);if _,err=l.Begin("cmd1",s,l.Revision,d,time.Now());err!=nil{t.Fatal(err)}
 receipt,err=RunSSH(context.Background(),l.Entries[0],s,p,nil)
 if err!=nil||!strings.Contains(receipt.Console.Console,"arg=/bin/bash --noprofile --norc -e -s\n")||!strings.Contains(receipt.Console.Console,"STDIN\n"+r.Blocks[0].Script){t.Fatalf("remote mode or stdin incorrect: %+v %v",receipt,err)}
}


func TestSSHExecutorAuthFailureCanBeReviewed(t *testing.T){
 if runtime.GOOS=="windows"{t.Skip("POSIX fixture")}
 dir:=t.TempDir()
 fake:=filepath.Join(dir,"ssh")
 if err:=os.WriteFile(fake,[]byte("#!/bin/sh\nprintf 'root@fixture: Permission denied (publickey,gssapi-keyex,gssapi-with-mic,password).\\n' >&2\nexit 255\n"),0700);err!=nil{t.Fatal(err)}
 t.Setenv("PATH",dir+string(os.PathListSeparator)+os.Getenv("PATH"))
 p:=sshprofile.Profile{ID:"fixture-ssh",Name:"SSH fixture",Host:"fixture",Username:"root",AuthMethod:sshprofile.AuthAgent}
 rev,err:=SSHProfileRevision(p);if err!=nil{t.Fatal(err)}
 r,s:=fixture();s.Owner="local";s.Workspace=dir;s.TargetRevision=rev
 r.Blocks[0].Target=Target{Type:"ssh",ProfileID:p.ID}
 second:=r.Blocks[0];second.ID="cmd2";r.Blocks=append(r.Blocks,second)
 l,err:=NewLedger(r,[]Scope{s,s});if err!=nil{t.Fatal(err)}
 d,_:=ApprovalDigest(s,r.Blocks[0])
 if _,err=l.Begin("cmd1",s,l.Revision,d,time.Now());err!=nil{t.Fatal(err)}
 if err=l.FinalizeForReview(l.Revision,time.Now());err==nil{t.Fatal("running request finalized")}
 result,err:=RunSSH(context.Background(),l.Entries[0],s,p,nil)
 if err!=nil||result.Status!=Unknown||result.ExitCode!=nil||result.Diagnostic!="ssh_exit_255_outcome_unknown"{t.Fatalf("wrong auth failure outcome: %+v %v",result,err)}
 if err=l.FinishReceipt("cmd1",s,l.Revision,result);err!=nil{t.Fatal(err)}
 if _,err=l.Preview("");err==nil{t.Fatal("unacknowledged result admitted")}
 if err=l.FinalizeForReview(l.Revision,time.Now());err!=nil{t.Fatal(err)}
 preview,err:=l.Preview("SSH failed")
 if err!=nil||len(preview.Results)!=2{t.Fatalf("cannot review error: %+v %v",preview,err)}
 a,b:=preview.Results[0],preview.Results[1]
 if a.Status!=Unknown||a.ExecutedScript!=""||a.ReviewedScript==""||a.Console==nil||!strings.Contains(a.Console.Console,"Permission denied")||b.Status!=Rejected||b.ExecutedScript!=""{t.Fatalf("wrong evidence %+v",preview)}
 if _,err=l.Begin("cmd2",s,l.Revision,d,time.Now());err==nil{t.Fatal("skipped block executed")}
}
