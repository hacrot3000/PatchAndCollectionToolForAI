//go:build linux && (amd64 || arm64)

package server

import(
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"
 "bletonfc/vscode_tasks_menu/internal/agentengine"
)
func TestExternalAttachmentSourceUsesExistingTextLimits(t *testing.T){
 if m,e:=externalAttachmentSourceText("a.json",[]byte("{\"a\":1}"));e!=nil||m!="application/json"{t.Fatal(m,e)}
 for _,name:=range []string{"../a","a/b","a\\b",""}{if _,e:=externalAttachmentSourceText(name,[]byte("a"));e==nil{t.Fatal(name)}}
 if _,e:=externalAttachmentSourceText("a.txt",make([]byte,agentMaxAttachmentBytes+1));e==nil{t.Fatal("oversized")}
 if _,e:=externalAttachmentSourceText("a.json",[]byte("bad"));e==nil{t.Fatal("invalid JSON")}
 root:=t.TempDir();if e:=os.WriteFile(filepath.Join(root,"ok.txt"),[]byte("ok"),0600);e!=nil{t.Fatal(e)}
 f,e:=openExternalAttachmentSource(root,"ok.txt");if e!=nil{t.Fatal(e)};f.Close()
 if e=os.Symlink("ok.txt",filepath.Join(root,"link.txt"));e!=nil{t.Fatal(e)}
 for _,p:=range []string{"link.txt","../outside","@root/other","./ok.txt"}{if f,e:=openExternalAttachmentSource(root,p);e==nil{f.Close();t.Fatal("unsafe source",p)}}
 ref:=agentengine.SessionRef{ConversationID:"one"};first,e:=externalAttachmentRecordID(ref,"a.txt","text/plain","sha");if e!=nil{t.Fatal(e)}
 ref.ConversationID="two";second,e:=externalAttachmentRecordID(ref,"a.txt","text/plain","sha");if e!=nil||first==second{t.Fatal("cross-session ref",e)}
}

func TestExternalAttachmentStagingCleanupOnlyOldUnpublishedAndLock(t *testing.T){
 root:=t.TempDir();now:=time.Now();old:=now.Add(-2*externalAttachmentStageTTL)
 create:=func(name string,stale bool)string{
  path:=filepath.Join(root,name);if e:=os.Mkdir(path,0700);e!=nil{t.Fatal(e)};if e:=os.WriteFile(filepath.Join(path,"content"),[]byte("fixture"),0600);e!=nil{t.Fatal(e)}
  if stale{for _,p:=range []string{path,filepath.Join(path,"content")}{if e:=os.Chtimes(p,old,old);e!=nil{t.Fatal(e)}}};return path
 }
 abandoned:=create(".stage-123",true);fresh:=create(".stage-456",false)
 published:=create("att_"+strings.Repeat("a",64),true);foreign:=create(".stage-not-created-by-host",true)
 suspicious:=create(".stage-789",true);if e:=os.Symlink(filepath.Join(published,"content"),filepath.Join(suspicious,"record.json"));e!=nil{t.Fatal(e)};if e:=os.Chtimes(suspicious,old,old);e!=nil{t.Fatal(e)}
 unlock,e:=lockExternalAttachmentStaging(root);if e!=nil{t.Fatal(e)};defer unlock()
 if another,e:=lockExternalAttachmentStaging(root);e==nil{another();t.Fatal("parallel staging lock granted")}
 if e=cleanupExternalAttachmentStaging(root,now);e!=nil{t.Fatal(e)}
 if _,e=os.Lstat(abandoned);!os.IsNotExist(e){t.Fatal("orphan staging survived",e)}
 for _,p:=range []string{fresh,published,foreign,suspicious}{if _,e=os.Stat(filepath.Join(p,"content"));e!=nil{t.Fatal("protected attachment/staging removed",p,e)}}
}
