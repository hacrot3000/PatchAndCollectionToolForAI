package server

import (
 "strings"
 "testing"
 "bletonfc/vscode_tasks_menu/internal/sftpclient"
 "bletonfc/vscode_tasks_menu/internal/sshprofile"
)
func TestExternalMCPFileExactPathsAndStrictSFTP(t *testing.T){
 id:="att_"+strings.Repeat("a",64)
 args,e:=parseExternalMCPFileArgs("ssh_transfer",[]byte(`{"profile_id":"p","source_ref":"`+id+`","destination":"/srv/data.txt"}`));if e!=nil||args.SourceRef!=id{t.Fatal(args,e)}
 for _,p:=range []string{"relative","/a/../b","/a/*","/a/[b]","/a\nb","/"}{if externalRemoteLiteral(p){t.Fatal(p)}}
 for _,raw:=range []string{`{"profile_id":"p","source_ref":"/etc/passwd","destination":"/a"}`,`{"profile_id":"p","path":"/a","path":"/b"}`}{if _,e=parseExternalMCPFileArgs("ssh_transfer",[]byte(raw));e==nil{t.Fatal(raw)}}
 profile:=sshprofile.Profile{ID:"p",Name:"fixture",Host:"host",Username:"reader",AuthMethod:sshprofile.AuthPrivateKey,IdentityFile:"/keys/id"}
 c,e:=sftpclient.BuildStrictFileCommand("/usr/bin/sftp",profile,"/keys/known_hosts");if e!=nil{t.Fatal(e)}
 joined:=strings.Join(c.Args," ");for _,expected:=range []string{"StrictHostKeyChecking=yes","-F /dev/null","IdentityAgent=none","ClearAllForwardings=yes","UpdateHostKeys=no"}{if !strings.Contains(joined,expected){t.Fatal(joined)}}
 if strings.Contains(joined,"accept-new")||strings.Contains(joined,"StrictHostKeyChecking=ask"){t.Fatal(joined)}
 profile.ProxyJump="other";if _,e=sftpclient.BuildStrictFileCommand("/usr/bin/sftp",profile,"/keys/known_hosts");e==nil{t.Fatal("proxy admitted")}
}
