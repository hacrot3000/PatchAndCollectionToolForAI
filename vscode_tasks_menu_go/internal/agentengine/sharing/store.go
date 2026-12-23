// Package sharing stores explicitly published inert settled text. It never
// grants access to a native session, credential, attachment or execution.
package sharing

import(
 "context"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"
 "regexp"
 "sort"
 "strings"
 "unicode/utf8"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/agentengine/operation"
)
const maxShares=256
const maxShareBytes=agentengine.MaxSettledTextBytes+(32<<10)
var sharePattern=regexp.MustCompile(`^share_[a-f0-9]{64}$`)
var conversationPattern=regexp.MustCompile(`^ext_[A-Za-z0-9_-]{16,96}$`)

// Principal must originate from authenticated host identity, never a request
// body. Member verifies current project/native namespace membership without
// impersonating the named recipient. Authorize checks the actual caller.
type Principal struct { ProjectID,NativeUUID,OwnerID string }
type Authority interface{
 Authorize(context.Context,Principal,bool)error
 Member(context.Context,Principal)error
}
func validToken(s string)bool{return s!=""&&len(s)<=256&&strings.TrimSpace(s)==s&&!strings.ContainsAny(s,"\x00\r\n")}
func (p Principal)valid()bool{return validToken(p.ProjectID)&&validToken(p.NativeUUID)&&validOwner(p.OwnerID)}
func validOwner(s string)bool{return validToken(s)&&strings.HasPrefix(s,"user:")&&strings.TrimSpace(strings.TrimPrefix(s,"user:"))!=""}
func(p Principal)member(owner string)Principal{return Principal{p.ProjectID,p.NativeUUID,owner}}
func(p Principal)sameProject(other Principal)bool{return p.ProjectID==other.ProjectID&&p.NativeUUID==other.NativeUUID}

type Source struct { ConversationID string `json:"conversation_id"`; Engine agentengine.EngineID `json:"engine"` }
func(s Source)valid()bool{return conversationPattern.MatchString(s.ConversationID)&&validToken(string(s.Engine))&&s.Engine!=agentengine.NativeEngine}
type ACL struct{ Public bool `json:"public"`; Recipients []string `json:"recipients"` }
func(a ACL)published()bool{return a.Public||len(a.Recipients)!=0}
func normalizeACL(owner string,acl ACL)(ACL,error){
 if len(acl.Recipients)>64{return ACL{},agentengine.ErrScope}
 seen:=map[string]bool{};out:=ACL{Public:acl.Public,Recipients:[]string{}}
 for _,r:=range acl.Recipients{if !validOwner(r)||r==owner||seen[r]{return ACL{},agentengine.ErrScope};seen[r]=true;out.Recipients=append(out.Recipients,r)}
 sort.Strings(out.Recipients);return out,nil
}
type Summary struct {
 ID string `json:"id"`
 Source Source `json:"source"`
 Owner string `json:"owner"`
 Revision uint64 `json:"revision"`
 Public bool `json:"public"`
 Fingerprint string `json:"fingerprint"`
}
type OwnerView struct{ Summary; Recipients []string `json:"recipients"`; Published bool `json:"published"` }
type View struct{ Summary; History agentengine.SettledText `json:"history"`; ReadOnly bool `json:"read_only"` }
type record struct{
 Version int
 ID string
 Principal Principal
 Source Source
 Revision uint64
 ACL ACL
 History agentengine.SettledText
}
func(r record)summary()Summary{return Summary{ID:r.ID,Source:r.Source,Owner:r.Principal.OwnerID,Revision:r.Revision,Public:r.ACL.Public,Fingerprint:r.History.Fingerprint}}
func(r record)ownerView()OwnerView{return OwnerView{Summary:r.summary(),Recipients:r.ACL.Recipients,Published:r.ACL.published()}}
func(r record)view()View{return View{Summary:r.summary(),History:r.History,ReadOnly:true}}
func(r record)visible(p Principal)bool{
 if !p.sameProject(r.Principal)||!r.ACL.published(){return false}
 if p.OwnerID==r.Principal.OwnerID||r.ACL.Public{return true}
 for _,owner:=range r.ACL.Recipients{if p.OwnerID==owner{return true}};return false
}
func shareID(p Principal,s Source)(string,error){digest,e:=operation.Digest(struct{Principal Principal;Conversation string}{p,s.ConversationID});return "share_"+digest,e}
// ValidateText also protects external callers of the store. Sensitive-text
// rejection is performed at the host's settled-text admission, before this
// store; only trusted composition may pass a verified artifact to Publish.
func ValidateText(h agentengine.SettledText)error{
 if h.Coverage!=agentengine.SettledRootTextCoverage||len(h.Rows)==0||len(h.Rows)>4096||len(h.Fingerprint)!=64{return agentengine.ErrScope}
 total:=0
 for _,r:=range h.Rows{if (r.Role!="user"&&r.Role!="assistant")||!utf8.ValidString(r.Text)||len(r.Text)>agentengine.MaxSettledTextBytes-total{return agentengine.ErrScope};total+=len(r.Text)}
 raw,e:=json.Marshal(h.Rows);if e!=nil||len(raw)>agentengine.MaxSettledTextBytes{return agentengine.ErrScope}
 digest,e:=operation.Digest(h.Rows);if e!=nil||digest!=h.Fingerprint{return agentengine.ErrConflict};return nil
}
func validRecord(r record,id string)error{
 expected,e:=shareID(r.Principal,r.Source)
 if e!=nil||!sharePattern.MatchString(id)||r.ID!=id||expected!=id||r.Version!=1||!r.Principal.valid()||!r.Source.valid()||r.Revision==0{return operation.ErrStorage}
 acl,e:=normalizeACL(r.Principal.OwnerID,r.ACL);if e!=nil||strings.Join(acl.Recipients,"\x00")!=strings.Join(r.ACL.Recipients,"\x00"){return operation.ErrStorage}
 if r.ACL.published(){if ValidateText(r.History)!=nil{return operation.ErrStorage}}else if r.History.Coverage!=""||r.History.Fingerprint!=""||len(r.History.Rows)!=0{return operation.ErrStorage}
 return nil
}
type Store struct{root string;auth Authority}
func Open(root string,auth Authority)(*Store,error){
 if auth==nil||!filepath.IsAbs(root)||filepath.Clean(root)!=root{return nil,agentengine.ErrScope}
 real,e:=filepath.EvalSymlinks(root);if e!=nil||real!=root{return nil,agentengine.ErrScope}
 st,e:=os.Lstat(root);if e!=nil||!st.IsDir()||st.Mode().Perm()&0077!=0{return nil,agentengine.ErrScope}
 return &Store{root:root,auth:auth},nil
}
func(s *Store)authorize(ctx context.Context,p Principal,write bool)error{
 if s==nil||ctx==nil||ctx.Err()!=nil||!p.valid(){return agentengine.ErrScope}
 if e:=s.auth.Authorize(ctx,p,write);e!=nil{return e};return s.auth.Member(ctx,p)
}
func(s *Store)read(id string)(record,error){
 var zero record
 if !sharePattern.MatchString(id){return zero,agentengine.ErrScope}
 path:=filepath.Join(s.root,id+".json");st,e:=os.Lstat(path)
 if e!=nil{return zero,e};if !st.Mode().IsRegular()||st.Mode().Perm()&0077!=0||st.Size()>maxShareBytes{return zero,operation.ErrStorage}
 f,e:=os.Open(path);if e!=nil{return zero,e};defer f.Close();same,e:=f.Stat();if e!=nil||!os.SameFile(st,same){return zero,operation.ErrStorage}
 raw,e:=io.ReadAll(io.LimitReader(f,maxShareBytes+1));if e!=nil||len(raw)>maxShareBytes||json.Unmarshal(raw,&zero)!=nil||validRecord(zero,id)!=nil{return record{},operation.ErrStorage}
 return zero,nil
}
func(s *Store)ids()([]string,error){
 entries,e:=os.ReadDir(s.root);if e!=nil{return nil,e}
 out:=[]string{}
 for _,entry:=range entries{if !strings.HasSuffix(entry.Name(),".json"){continue};id:=strings.TrimSuffix(entry.Name(),".json");if !sharePattern.MatchString(id)||!entry.Type().IsRegular(){return nil,operation.ErrStorage};out=append(out,id);if len(out)>maxShares{return nil,operation.ErrStorage}}
 return out,nil
}
func(s *Store)write(r record)error{
 raw,e:=json.Marshal(r);if e!=nil||len(raw)>maxShareBytes||validRecord(r,r.ID)!=nil{return operation.ErrStorage}
 f,e:=os.CreateTemp(s.root,".share-");if e!=nil{return e};defer os.Remove(f.Name())
 if _,e=f.Write(raw);e!=nil{f.Close();return e};if e=f.Sync();e!=nil{f.Close();return e};if e=f.Close();e!=nil{return e}
 if e=os.Rename(f.Name(),filepath.Join(s.root,r.ID+".json"));e!=nil{return e}
 d,e:=os.Open(s.root);if e!=nil{return e};defer d.Close();return d.Sync()
}
func(s *Store)Owner(ctx context.Context,p Principal,source Source)(OwnerView,error){
 if e:=s.authorize(ctx,p,false);e!=nil||!source.valid(){return OwnerView{},agentengine.ErrScope}
 id,e:=shareID(p,source);if e!=nil{return OwnerView{},e}
 release,e:=lock(s.root);if e!=nil{return OwnerView{},e};defer release()
 r,e:=s.read(id)
 if errors.Is(e,os.ErrNotExist){r=record{ID:id,Principal:p,Source:source,ACL:ACL{Recipients:[]string{}}}}else if e!=nil{return OwnerView{},e}
 if r.Principal!=p||r.Source!=source{return OwnerView{},agentengine.ErrScope}
 if e=s.authorize(ctx,p,false);e!=nil{return OwnerView{},e};return r.ownerView(),nil
}
// Publish atomically replaces only the explicitly reviewed snapshot. Compare
// the exact text fingerprint and owner ACL revision, never trust recipient
// usernames or body-supplied source owner. Revoke is a separate operation.
func(s *Store)Publish(ctx context.Context,p Principal,source Source,expected uint64,acl ACL,confirmed string,history agentengine.SettledText)(OwnerView,error){
 if e:=s.authorize(ctx,p,true);e!=nil||!source.valid(){return OwnerView{},agentengine.ErrScope}
 normalized,e:=normalizeACL(p.OwnerID,acl);if e!=nil||!normalized.published()||confirmed!=history.Fingerprint{return OwnerView{},agentengine.ErrScope}
 if e=ValidateText(history);e!=nil{return OwnerView{},e}
 id,e:=shareID(p,source);if e!=nil{return OwnerView{},e}
 release,e:=lock(s.root);if e!=nil{return OwnerView{},e};defer release()
 old,e:=s.read(id)
 if errors.Is(e,os.ErrNotExist){
  ids,e:=s.ids();if e!=nil{return OwnerView{},e};if len(ids)>=maxShares{return OwnerView{},operation.ErrStorage}
  old=record{ID:id,Principal:p,Source:source}
 }else if e!=nil{return OwnerView{},e}
 if old.Principal!=p||old.Source!=source||old.Revision!=expected||expected==^uint64(0){return OwnerView{},agentengine.ErrConflict}
 if e=s.authorize(ctx,p,true);e!=nil{return OwnerView{},e}
 for _,recipient:=range normalized.Recipients{if e=s.auth.Member(ctx,p.member(recipient));e!=nil{return OwnerView{},agentengine.ErrScope}}
 next:=record{Version:1,ID:id,Principal:p,Source:source,Revision:expected+1,ACL:normalized,History:history}
 if e=s.write(next);e!=nil{return OwnerView{},e};return next.ownerView(),nil
}
// Revoke removes the published text atomically, retaining only revision
// tombstone to stop a stale browser from resurrecting a grant.
func(s *Store)Revoke(ctx context.Context,p Principal,source Source,expected uint64)(OwnerView,error){
 if e:=s.authorize(ctx,p,true);e!=nil||!source.valid(){return OwnerView{},agentengine.ErrScope}
 id,e:=shareID(p,source);if e!=nil{return OwnerView{},e}
 release,e:=lock(s.root);if e!=nil{return OwnerView{},e};defer release()
 old,e:=s.read(id);if e!=nil{return OwnerView{},e}
 if old.Principal!=p||old.Source!=source||old.Revision!=expected||expected==^uint64(0){return OwnerView{},agentengine.ErrConflict}
 if e=s.authorize(ctx,p,true);e!=nil{return OwnerView{},e}
 old.Revision++;old.ACL=ACL{Recipients:[]string{}};old.History=agentengine.SettledText{}
 if e=s.write(old);e!=nil{return OwnerView{},e};return old.ownerView(),nil
}
func(s *Store)Read(ctx context.Context,p Principal,id string)(View,error){
 if e:=s.authorize(ctx,p,false);e!=nil{return View{},e}
 release,e:=lock(s.root);if e!=nil{return View{},e};defer release()
 r,e:=s.read(id);if e!=nil{return View{},e}
 if !r.visible(p)||s.auth.Member(ctx,r.Principal)!=nil{return View{},agentengine.ErrScope}
 if e=s.authorize(ctx,p,false);e!=nil{return View{},e};return r.view(),nil
}
func(s *Store)List(ctx context.Context,p Principal)([]Summary,error){
 if e:=s.authorize(ctx,p,false);e!=nil{return nil,e}
 release,e:=lock(s.root);if e!=nil{return nil,e};defer release()
 ids,e:=s.ids();if e!=nil{return nil,e};out:=[]Summary{}
 for _,id:=range ids{if ctx.Err()!=nil{return nil,ctx.Err()};r,e:=s.read(id);if e!=nil{return nil,e};if r.visible(p)&&s.auth.Member(ctx,r.Principal)==nil{out=append(out,r.summary())}}
 if e=s.authorize(ctx,p,false);e!=nil{return nil,e};return out,nil
}

// WithReviewedRecipient serializes explicit recipient import with the source
// sharing revision. Callback may create/stage only a separate recipient
// session; it MUST use deterministic IDs and never submit a native prompt.
// Keeping the ACL lock through the bounded callback makes revocation or
// republish win before import or after it, never between review and staging.
// Independent copies already admitted are not deleted by later revocation.
func(s *Store)WithReviewedRecipient(ctx context.Context,p Principal,id string,revision uint64,fingerprint string,importText func(View,func()error)error)error{
 if importText==nil||revision==0||len(fingerprint)!=64{return agentengine.ErrScope}
 if e:=s.authorize(ctx,p,true);e!=nil{return e}
 release,e:=lock(s.root);if e!=nil{return e};defer release()
 r,e:=s.read(id);if e!=nil{return e}
 check:=func()error{
  if p.OwnerID==r.Principal.OwnerID||!r.visible(p)||s.auth.Member(ctx,r.Principal)!=nil{return agentengine.ErrScope}
  if e:=s.authorize(ctx,p,false);e!=nil{return e};return s.authorize(ctx,p,true)
 }
 if e=check();e!=nil{return e}
 if r.Revision!=revision||r.History.Fingerprint!=fingerprint{return agentengine.ErrConflict}
 if e=importText(r.view(),check);e!=nil{return e};return check()
}
