package opencode

import (
 "context"
 "crypto/sha256"
 "encoding/hex"
 "io"
 "mime"
 "net/url"
 "os"
 "path/filepath"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/api/v2"
 "bletonfc/vscode_tasks_menu/internal/agentengine/opencode/runtimehost"
)

const maxAttachmentBytes=20<<20
const maxAttachmentTotal=40<<20

// AttachmentPolicy resolves existing TaskDeck attachment refs through its
// existing pipeline. VerifyAttachments returns the canonical, dedicated
// attachment directory inside the granted workspace and verified MIME types.
// It MUST attest that the directory is protected against agent/user writes,
// links, mount replacement and deletion until native consumption/retention
// ends. Path and digest checks here are additional, not an OS boundary.
// No secondary upload pipeline or arbitrary filesystem reader is provided.
type AttachmentPolicy interface {
 VerifyAttachments(context.Context,agentengine.Scope,runtimehost.Runtime)(string,[]string,error)
 ResolveAttachment(context.Context,agentengine.Scope,agentengine.AttachmentRef)(agentengine.ResolvedAttachment,error)
}
// SessionAttachmentPolicy binds immutable refs to the exact conversation.
type SessionAttachmentPolicy interface{
 ResolveSessionAttachment(context.Context,agentengine.SessionRef,agentengine.AttachmentRef)(agentengine.ResolvedAttachment,error)
}
func(a *Adapter) attachmentTypes(ctx context.Context,s agentengine.Scope,r runtimehost.Runtime)[]string{
 if a.Attachments==nil{return nil};_,types,e:=a.Attachments.VerifyAttachments(ctx,s,r);if e!=nil{return nil};return append([]string(nil),types...)
}
func strictSubpath(root,p string)bool{
 if !filepath.IsAbs(root)||filepath.Clean(root)!=root||!filepath.IsAbs(p)||filepath.Clean(p)!=p||root==p{return false}
 rel,e:=filepath.Rel(root,p);return e==nil&&rel!=".."&&!strings.HasPrefix(rel,".."+string(filepath.Separator))
}
func canonicalPath(p string)bool{v,e:=filepath.EvalSymlinks(p);return e==nil&&v==p}
type preparedFile struct{ Resolved agentengine.ResolvedAttachment; Wire v2.NativeFile }

func(a *Adapter) prepareAttachments(ctx context.Context,s agentengine.Scope,r runtimehost.Runtime,refs []agentengine.AttachmentRef,session ...agentengine.SessionRef)([]preparedFile,error){
 if len(refs)==0{return nil,nil};if a.Attachments==nil{return nil,agentengine.ErrUnsupported};if len(refs)>16{return nil,agentengine.ErrScope}
 root,types,e:=a.Attachments.VerifyAttachments(ctx,s,r);if e!=nil{return nil,e};if !strictSubpath(s.WorkspaceRoot,root)||!canonicalPath(root){return nil,agentengine.ErrScope}
 allowed:=map[string]bool{};for _,m:=range types{allowed[m]=true};seen:=map[string]bool{};seenPaths:=map[string]bool{};out:=make([]preparedFile,0,len(refs));var total int64
 for _,ref:=range refs{
  if e=ctx.Err();e!=nil{return nil,e};media,params,e:=mime.ParseMediaType(ref.MediaType);if e!=nil||len(params)!=0||media!=ref.MediaType||!allowed[media]||ref.ID==""||len(ref.ID)>256||strings.ContainsAny(ref.ID,"/\\\x00\r\n")||seen[ref.ID]{return nil,agentengine.ErrScope};seen[ref.ID]=true
  var item agentengine.ResolvedAttachment
  if policy,ok:=a.Attachments.(SessionAttachmentPolicy);ok{
   if len(session)!=1||session[0].Scope!=s{return nil,agentengine.ErrScope}
   item,e=policy.ResolveSessionAttachment(ctx,session[0],ref)
  }else{item,e=a.Attachments.ResolveAttachment(ctx,s,ref)}
  if e!=nil{return nil,e}
  if item.Ref!=ref||item.Size<0||item.Size>maxAttachmentBytes||item.Name==""||len(item.Name)>256||filepath.Base(item.Name)!=item.Name||strings.ContainsAny(item.Name,"\\\x00\r\n")||!strictSubpath(root,item.NativePath)||!canonicalPath(item.NativePath)||seenPaths[item.NativePath]{return nil,agentengine.ErrScope};seenPaths[item.NativePath]=true
  total+=item.Size;if total>maxAttachmentTotal{return nil,agentengine.ErrScope}
  if e=checkAttachment(item);e!=nil{return nil,e}
  out=append(out,preparedFile{item,v2.NativeFile{URI:(&url.URL{Scheme:"file",Path:item.NativePath}).String(),Name:item.Name}})
 };return out,nil
}
func checkAttachment(item agentengine.ResolvedAttachment)error{
 st,e:=os.Lstat(item.NativePath);if e!=nil||!st.Mode().IsRegular()||st.Size()!=item.Size||!singleLink(st){return agentengine.ErrScope}
 f,e:=os.Open(item.NativePath);if e!=nil{return agentengine.ErrScope};defer f.Close();opened,e:=f.Stat();if e!=nil||!os.SameFile(st,opened)||!singleLink(opened){return agentengine.ErrScope}
 h:=sha256.New();n,e:=io.Copy(h,io.LimitReader(f,maxAttachmentBytes+1));if e!=nil||n!=item.Size||hex.EncodeToString(h.Sum(nil))!=item.SHA256{return agentengine.ErrScope};return nil
}
func wireFiles(items []preparedFile)[]v2.NativeFile{if len(items)==0{return nil};out:=make([]v2.NativeFile,0,len(items));for _,item:=range items{out=append(out,item.Wire)};return out}
