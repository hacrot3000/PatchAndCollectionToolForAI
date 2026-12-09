package server

import (
 "crypto/sha256"
 "encoding/hex"
 "os"
 "path/filepath"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

func TestAgentPackageDownloadExactBytesAndLocations(t *testing.T){
 root:=t.TempDir();s:=&Server{Workspace:root}
 raw:=[]byte("fixture immutable package");digest:=sha256.Sum256(raw)
 c:=agentchat.ToolCallRecord{Name:"taskdeck_submit_patch",Status:"done",QueuePath:"patchs/approved.zip",PackageSize:int64(len(raw)),PackageSHA256:hex.EncodeToString(digest[:])}
 dir:=filepath.Join(root,"patchs","patched")
 if e:=os.MkdirAll(dir,0700);e!=nil{t.Fatal(e)}
 file:=filepath.Join(dir,"approved.zip")
 if e:=os.WriteFile(file,raw,0600);e!=nil{t.Fatal(e)}
 got,name,e:=s.agentReadDownloadPackage(c)
 if e!=nil||string(got)!=string(raw)||name!="approved.zip"{t.Fatalf("archive read failed: %v",e)}
 if e=os.Remove(file);e!=nil{t.Fatal(e)}
 outside:=filepath.Join(root,"outside.zip")
 if e=os.WriteFile(outside,raw,0600);e!=nil{t.Fatal(e)}
 if e=os.Symlink(outside,file);e==nil{
  if _,_,e=s.agentReadDownloadPackage(c);e==nil{t.Fatal("symlink accepted")}
 }
 c.QueuePath="patchs/../outside.zip"
 if _,_,e=s.agentReadDownloadPackage(c);e==nil{t.Fatal("traversal accepted")}
}
