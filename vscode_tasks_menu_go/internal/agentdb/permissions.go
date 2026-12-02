package agentdb

import (
 "crypto/rand"
 "encoding/hex"
 "errors"
 "reflect"
 "sync"
)

var (
 ErrDenied = errors.New("database operation not granted for this conversation")
 ErrStale = errors.New("database permission request expired or changed")
)
const maxScopes = 1024
const maxGrants = 512

// Scope is derived from the authenticated session, never model arguments.
type Scope struct{
 Owner,Workspace,ProjectID,ConversationID string
}
func (s Scope) valid()bool{return s.Owner!=""&&s.Workspace!=""&&s.ProjectID!=""&&s.ConversationID!=""}

// Target includes a server-derived configuration/credential fingerprint.
// A different profile, database, or connection configuration cannot borrow
// permission. Never return Fingerprint to a model or browser.
type Target struct{
 ProfileID,Database,Fingerprint string
}
func (t Target)valid()bool{return opaqueID.MatchString(t.ProfileID)&&ValidDatabase(t.Database)&&t.Fingerprint!=""}
type Grant struct{
 ProfileID string `json:"profile_id"`
 Database string `json:"database"`
 Table string `json:"table"`
 Operation Operation `json:"operation"`
}
type grantKey struct{Target;Choice}
type Pending struct{
 ID string `json:"id"`
 CallID string `json:"call_id"`
 Request PermissionRequest `json:"request"`
}
type pendingState struct{Pending;target Target;revision uint64;combined *combinedReviewBinding}
type state struct{
 mu sync.Mutex
 retired bool
 pending *pendingState
 grants map[grantKey]bool
 effectPending *effectPendingState
 effectGrants map[effectGrantKey]bool
}

// Manager has no persistence API. It must be instantiated once per daemon;
// neither a history item nor a restored tool result can reconstruct grants.
type Manager struct{
 mu sync.Mutex
 scopes map[Scope]*state
}
func NewManager()*Manager{return &Manager{scopes:map[Scope]*state{}}}
func(m *Manager)get(s Scope,create bool)(*state,error){
 if !s.valid(){return nil,ErrDenied}
 m.mu.Lock();defer m.mu.Unlock()
 st:=m.scopes[s]
 if st==nil&&create{
  if len(m.scopes)>=maxScopes{return nil,errors.New("database permission scope limit reached")}
  st=&state{grants:map[grantKey]bool{},effectGrants:map[effectGrantKey]bool{}}
  m.scopes[s]=st
 }
 if st==nil{return nil,ErrDenied}
 return st,nil
}
func cloneRequest(r PermissionRequest)PermissionRequest{
 out:=r;out.Tables=make([]TablePermission,len(r.Tables))
 for i,t:=range r.Tables{out.Tables[i]=TablePermission{Table:t.Table,Operations:append([]Operation(nil),t.Operations...)}}
 return out
}

// Begin is called only by native tool admission, not by a general browser
// endpoint. The browser receives an opaque per-process challenge. Same call
// can be rendered after reload, but never swapped to different arguments.
func(m *Manager)Begin(s Scope,t Target,callID string,r PermissionRequest)(Pending,error){
 return m.BeginAtRevision(s,t,callID,r,0)
}
func(m *Manager)BeginAtRevision(s Scope,t Target,callID string,r PermissionRequest,revision uint64)(Pending,error){
 return m.BeginResolvedAtRevision(s,t,callID,r,revision,"")
}

// Only trusted server resolution may supply the exact saved display name.
// Keep the original request for review, but bind authority to the immutable
// canonical target, configuration fingerprint and conversation revision.
func(m *Manager)BeginResolvedAtRevision(s Scope,t Target,callID string,r PermissionRequest,revision uint64,resolvedName string)(Pending,error){
 if !t.valid()||callID==""||len(callID)>256||(r.ProfileID!=t.ProfileID&&(resolvedName==""||r.ProfileID!=resolvedName))||r.Database!=t.Database{return Pending{},ErrDenied}
 if err:=r.Validate();err!=nil{return Pending{},err}
 if r.ReviewDeleteEffects!=""{return Pending{},ErrDenied}
 st,err:=m.get(s,true);if err!=nil{return Pending{},err}
 st.mu.Lock();defer st.mu.Unlock()
 if st.retired||st.effectPending!=nil{return Pending{},ErrStale}
 if st.pending!=nil{
  if st.pending.combined!=nil||st.pending.CallID!=callID||st.pending.target!=t||st.pending.revision!=revision||!reflect.DeepEqual(st.pending.Request,r){return Pending{},ErrStale}
  p:=st.pending.Pending;p.Request=cloneRequest(p.Request);return p,nil
 }
 var id [24]byte
 if _,err:=rand.Read(id[:]);err!=nil{return Pending{},err}
 p:=Pending{ID:hex.EncodeToString(id[:]),CallID:callID,Request:cloneRequest(r)}
 st.pending=&pendingState{Pending:p,target:t,revision:revision}
 p.Request=cloneRequest(p.Request)
 return p,nil
}
func(m *Manager)Pending(s Scope)(Pending,bool){
 st,err:=m.get(s,false);if err!=nil{return Pending{},false}
 st.mu.Lock();defer st.mu.Unlock()
 if st.retired||st.pending==nil{return Pending{},false}
 p:=st.pending.Pending;p.Request=cloneRequest(p.Request);return p,true
}

// Verify the exact reviewed request, including its original name selector.
// The eventual DecideAtRevision still checks the same target/challenge under
// lock and atomically commits the receipt before installing rights.
func(m *Manager)MatchesPending(s Scope,t Target,id,callID string,r PermissionRequest,revision uint64)bool{
 st,err:=m.get(s,false);if err!=nil{return false}
 st.mu.Lock();defer st.mu.Unlock()
 p:=st.pending
 return !st.retired&&p!=nil&&p.combined==nil&&p.ID==id&&p.CallID==callID&&p.target==t&&p.revision==revision&&reflect.DeepEqual(p.Request,r)
}

// Decide consumes exactly one pending request. The caller re-resolves the
// current profile and authenticates the actual browser owner + call binding.
// Unchecked boxes grant nothing; an empty selection is a rejection.
func(m *Manager)Decide(s Scope,t Target,id,callID string,selected []Choice)([]Grant,error){
 return m.DecideWithCommit(s,t,id,callID,selected,nil)
}

// Commit records the owner's exact decision before authority changes.
// Failed local persistence grants nothing and permits a fresh owner review.
func(m *Manager)DecideWithCommit(s Scope,t Target,id,callID string,selected []Choice,commit func([]Grant)error)([]Grant,error){
 return m.DecideAtRevision(s,t,id,callID,selected,0,commit)
}
func(m *Manager)DecideAtRevision(s Scope,t Target,id,callID string,selected []Choice,revision uint64,commit func([]Grant)error)([]Grant,error){
 st,err:=m.get(s,false);if err!=nil{return nil,ErrStale}
 st.mu.Lock();defer st.mu.Unlock()
 p:=st.pending
 if st.retired||p==nil||p.combined!=nil||p.ID!=id||p.CallID!=callID||p.target!=t||p.revision!=revision{return nil,ErrStale}
 allowed:=map[Choice]bool{}
 for _,table:=range p.Request.Tables{for _,op:=range table.Operations{allowed[Choice{table.Table,op}]=true}}
 seen:=map[Choice]bool{}
 added:=0
 for _,c:=range selected{
  if !allowed[c]||seen[c]{return nil,ErrDenied}
  seen[c]=true
  if !st.grants[grantKey{t,c}]{added++}
 }
 if len(st.grants)+len(st.effectGrants)+added>maxGrants{return nil,errors.New("database grant limit reached")}
 out:=make([]Grant,0,len(selected))
 for _,c:=range selected{out=append(out,Grant{t.ProfileID,t.Database,c.Table,c.Operation})}
 if commit!=nil{if err:=commit(append([]Grant(nil),out...));err!=nil{return nil,err}}
 for _,c:=range selected{st.grants[grantKey{t,c}]=true}
 st.pending=nil
 return out,nil
}
func(m *Manager)Cancel(s Scope,id,callID string)bool{
 st,err:=m.get(s,false);if err!=nil{return false}
 st.mu.Lock();defer st.mu.Unlock()
 if st.pending==nil||st.pending.ID!=id||st.pending.CallID!=callID{return false}
 st.pending=nil;return true
}

// WithAuthorization serializes approval/revocation and the admitted operation
// within one conversation. The callback MUST revalidate the live profile,
// target base table, permissions and adapter, then execute at most once.
// Different conversations have independent locks.
func(m *Manager)WithAuthorization(s Scope,t Target,needed []Choice,fn func()error)error{
 if !t.valid()||len(needed)==0||fn==nil{return ErrDenied}
 st,err:=m.get(s,false);if err!=nil{return ErrDenied}
 st.mu.Lock();defer st.mu.Unlock()
 if st.retired{return ErrDenied}
 for _,c:=range needed{if !st.grants[grantKey{t,c}]{return ErrDenied}}
 return fn()
}
func(m *Manager)List(s Scope)[]Grant{
 out:=[]Grant{}
 st,err:=m.get(s,false);if err!=nil{return out}
 st.mu.Lock();defer st.mu.Unlock()
 if st.retired{return out}
 for g:=range st.grants{out=append(out,Grant{g.ProfileID,g.Database,g.Table,g.Operation})}
 return out
}
func(m *Manager)Revoke(s Scope,g Grant){
 st,err:=m.get(s,false);if err!=nil{return}
 st.mu.Lock();defer st.mu.Unlock()
 for k:=range st.grants{if k.ProfileID==g.ProfileID&&k.Database==g.Database&&k.Table==g.Table&&k.Operation==g.Operation{delete(st.grants,k)}}
 // Conservative: revoking a direct right also retires indirect authority
 // and pending review on that profile/catalog.
 for k:=range st.effectGrants{if k.ProfileID==g.ProfileID&&k.Database==g.Database{delete(st.effectGrants,k)}}
 if p:=st.effectPending;p!=nil&&p.target.ProfileID==g.ProfileID&&p.target.Database==g.Database{st.effectPending=nil}
 if p:=st.pending;p!=nil&&p.combined!=nil&&p.target.ProfileID==g.ProfileID&&p.target.Database==g.Database{st.pending=nil}
}
// Clear retires the old scope even if a caller had already obtained its
// pointer. A stale request can never authorize on a retired state.
func(m *Manager)Clear(s Scope){
 st,err:=m.get(s,false);if err!=nil{return}
 st.mu.Lock()
 st.retired=true;st.pending=nil;st.grants=nil;st.effectPending=nil;st.effectGrants=nil
 st.mu.Unlock()
 m.mu.Lock();if m.scopes[s]==st{delete(m.scopes,s)};m.mu.Unlock()
}
// InvalidateProfile is required on profile/credential/transport changes,
// including delete and recreate, so a reverted configuration cannot revive
// an earlier grant.
func(m *Manager)InvalidateProfile(profileID string){
 m.mu.Lock();states:=make([]*state,0,len(m.scopes));for _,st:=range m.scopes{states=append(states,st)};m.mu.Unlock()
 for _,st:=range states{
  st.mu.Lock()
  if st.pending!=nil&&st.pending.target.ProfileID==profileID{st.pending=nil}
  if st.effectPending!=nil&&st.effectPending.target.ProfileID==profileID{st.effectPending=nil}
  for k:=range st.effectGrants{if k.ProfileID==profileID{delete(st.effectGrants,k)}}
  for k:=range st.grants{if k.ProfileID==profileID{delete(st.grants,k)}}
  st.mu.Unlock()
 }
}
