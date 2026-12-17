//go:build linux && (amd64 || arm64)

package server

import(
 "os"
 "path/filepath"
 "testing"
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
