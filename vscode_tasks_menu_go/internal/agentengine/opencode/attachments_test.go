//go:build linux

package opencode

import (
 "context"
 "crypto/sha256"
 "encoding/hex"
 "errors"
 "os"
 "path/filepath"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/runtimehost"
)

type attachmentFixture struct{root string;item agentengine.ResolvedAttachment}
func(f *attachmentFixture)VerifyAttachments(context.Context,agentengine.Scope,runtimehost.Runtime)(string,[]string,error){return f.root,[]string{"text/plain"},nil}
func(f *attachmentFixture)ResolveAttachment(_ context.Context,_ agentengine.Scope,ref agentengine.AttachmentRef)(agentengine.ResolvedAttachment,error){if ref!=f.item.Ref{return agentengine.ResolvedAttachment{},agentengine.ErrScope};return f.item,nil}
func TestNativeAttachmentUsesURIAndFreshInput(t *testing.T){
 a,_,_,state,scope:=adapterFixture(t);ctx:=context.Background();ref,e:=a.CreateSession(ctx,agentengine.SessionSpec{Scope:scope,ConversationID:"conv"});if e!=nil{t.Fatal(e)}
 root:=filepath.Join(scope.WorkspaceRoot,"attachments");if e=os.Mkdir(root,0700);e!=nil{t.Fatal(e)};path:=filepath.Join(root,"hello #.txt");content:=[]byte("attachment bytes, not prompt");if e=os.WriteFile(path,content,0400);e!=nil{t.Fatal(e)};sum:=sha256.Sum256(content);ar:=agentengine.AttachmentRef{ID:"att1",MediaType:"text/plain"}
 f:=&attachmentFixture{root:root,item:agentengine.ResolvedAttachment{Ref:ar,NativePath:path,Name:"hello.txt",SHA256:hex.EncodeToString(sum[:]),Size:int64(len(content))}}
 a.Attachments=f;req:=agentengine.SubmitRequest{MessageID:"m1",Text:"fresh",Attachments:[]agentengine.AttachmentRef{ar}}
 receipt,e:=a.Submit(ctx,ref,req);if e!=nil||receipt.Certainty!=agentengine.Accepted{t.Fatal(receipt,e)}
 if again,e:=a.Submit(ctx,ref,req);e!=nil||again!=receipt{t.Fatal(again,e)}
 state.mu.Lock();if len(state.prompts)!=1||state.prompts[0]["text"]!="fresh"{t.Fatal(state.prompts)};items,ok:=state.prompts[0]["files"].([]any);if !ok||len(items)!=1{t.Fatal(state.prompts)};file,ok:=items[0].(map[string]any);if !ok||file["name"]!="hello.txt"||file["uri"]!="file://"+filepath.ToSlash(root)+"/hello%20%23.txt"{t.Fatal(file)};state.mu.Unlock()
 link:=filepath.Join(root,"linked");if e=os.Link(path,link);e!=nil{t.Fatal(e)};req.MessageID="m2";if _,e=a.Submit(ctx,ref,req);!errors.Is(e,agentengine.ErrScope){t.Fatal("hardlink accepted",e)};if e=os.Remove(link);e!=nil{t.Fatal(e)}
 outside:=filepath.Join(scope.WorkspaceRoot,"outside");if e=os.Symlink(path,outside);e!=nil{t.Fatal(e)};f.item.NativePath=outside;if _,e=a.Submit(ctx,ref,req);!errors.Is(e,agentengine.ErrScope){t.Fatal("outside path accepted",e)}
 f.item.NativePath=path;f.item.SHA256=hex.EncodeToString(make([]byte,32));if _,e=a.Submit(ctx,ref,req);!errors.Is(e,agentengine.ErrScope){t.Fatal("digest mismatch accepted",e)}
}
