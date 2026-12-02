package agentdb

import (
 "crypto/rand"
 "encoding/hex"
 "errors"
 "reflect"
 "strings"
)

// Private server-side P4 foundation. Never decode this review from model
// arguments or a generic browser request. Discovery produces it from verified
// database metadata; a digest alone is not authorization.
type EffectChoice struct {
 Source string `json:"source"`
 Event Operation `json:"event"`
 Target string `json:"target"`
 Operation Operation `json:"operation"`
 Constraint string `json:"constraint"`
 Rule string `json:"rule"`
}
type EffectReview struct {
 GraphDigest string `json:"graph_digest"`
 Effects []EffectChoice `json:"effects"`
}
type EffectGrant struct {
 ProfileID string `json:"profile_id"`
 Database string `json:"database"`
 GraphDigest string `json:"graph_digest"`
 Effect EffectChoice `json:"effect"`
}
type effectGrantKey struct {Target; Digest string; Effect EffectChoice}
type EffectPending struct {
 ID string `json:"id"`
 CallID string `json:"call_id"`
 Review EffectReview `json:"review"`
}
type effectPendingState struct {
 EffectPending
 target Target
 callDigest string
 revision uint64
}
func validEffectDigest(s string)bool{
 if len(s)!=64||s!=strings.ToLower(s){return false}
 _,err:=hex.DecodeString(s);return err==nil
}
func (r EffectReview) valid()bool{
 if !validEffectDigest(r.GraphDigest)||len(r.Effects)==0||len(r.Effects)>16{return false}
 seen:=map[EffectChoice]bool{}
 targets:=map[string]bool{}
 source:=r.Effects[0].Source
 for _,e:=range r.Effects{
  if !ValidTable(e.Source)||!ValidTable(e.Target)||!ValidIdentifier(e.Constraint)||e.Source!=source||strings.EqualFold(e.Source,e.Target)||e.Event!=Delete||seen[e]||targets[strings.ToLower(e.Target)]{return false}
  if !(e.Rule=="CASCADE"&&e.Operation==Delete||e.Rule=="SET NULL"&&e.Operation==Update){return false}
  seen[e]=true;targets[strings.ToLower(e.Target)]=true
 }
 return true
}
func cloneEffectReview(r EffectReview)EffectReview{
 r.Effects=append([]EffectChoice(nil),r.Effects...);return r
}
// Observed graph drift retires old authority for this source. Returning to a
// previously observed schema does not revive that authority.
func retireEffectDrift(st *state,t Target,r EffectReview){
 source:=r.Effects[0].Source
 for k:=range st.effectGrants{
  if k.Target==t&&k.Effect.Source==source&&k.Digest!=r.GraphDigest{delete(st.effectGrants,k)}
 }
 if p:=st.effectPending;p!=nil&&p.target==t&&p.Review.Effects[0].Source==source&&p.Review.GraphDigest!=r.GraphDigest{st.effectPending=nil}
 if p:=st.pending;p!=nil&&p.combined!=nil&&p.target==t&&p.combined.review.Effects[0].Source==source&&p.combined.review.GraphDigest!=r.GraphDigest{st.pending=nil}
}
// BeginEffectReview is server-owned, not reachable from either tool yet.
// Call digest and revision bind the authenticated durable request.
func(m *Manager)BeginEffectReview(s Scope,t Target,callID,callDigest string,revision uint64,r EffectReview)(EffectPending,error){
 if !t.valid()||callID==""||len(callID)>256||!validEffectDigest(callDigest)||!r.valid(){return EffectPending{},ErrDenied}
 st,err:=m.get(s,true);if err!=nil{return EffectPending{},err}
 st.mu.Lock();defer st.mu.Unlock()
 if st.retired||st.pending!=nil{return EffectPending{},ErrStale}
 retireEffectDrift(st,t,r)
 if p:=st.effectPending;p!=nil{
  if p.target!=t||p.CallID!=callID||p.callDigest!=callDigest||p.revision!=revision||!reflect.DeepEqual(p.Review,r){return EffectPending{},ErrStale}
  out:=p.EffectPending;out.Review=cloneEffectReview(out.Review);return out,nil
 }
 var id [24]byte
 if _,err:=rand.Read(id[:]);err!=nil{return EffectPending{},err}
 p:=EffectPending{ID:hex.EncodeToString(id[:]),CallID:callID,Review:cloneEffectReview(r)}
 st.effectPending=&effectPendingState{EffectPending:p,target:t,callDigest:callDigest,revision:revision}
 p.Review=cloneEffectReview(p.Review)
 return p,nil
}
// The owner decision must be persisted successfully before any new grant
// exists. The caller must re-discover the current graph before invoking this.
func(m *Manager)DecideEffectReview(s Scope,t Target,id,callID,callDigest string,revision uint64,r EffectReview,selected []EffectChoice,commit func([]EffectGrant)error)([]EffectGrant,error){
 if !r.valid()||commit==nil{return nil,ErrDenied}
 st,err:=m.get(s,false);if err!=nil{return nil,ErrStale}
 st.mu.Lock();defer st.mu.Unlock()
 if st.retired{return nil,ErrStale}
 retireEffectDrift(st,t,r)
 p:=st.effectPending
 if p==nil||p.target!=t||p.ID!=id||p.CallID!=callID||p.callDigest!=callDigest||p.revision!=revision||!reflect.DeepEqual(p.Review,r){return nil,ErrStale}
 allowed,seen:=map[EffectChoice]bool{},map[EffectChoice]bool{}
 for _,e:=range p.Review.Effects{allowed[e]=true}
 added:=0
 out:=make([]EffectGrant,0,len(selected))
 for _,e:=range selected{
  if !allowed[e]||seen[e]{return nil,ErrDenied};seen[e]=true
  if !st.effectGrants[effectGrantKey{t,r.GraphDigest,e}]{added++}
  out=append(out,EffectGrant{t.ProfileID,t.Database,r.GraphDigest,e})
 }
 if len(st.grants)+len(st.effectGrants)+added>maxGrants{return nil,errors.New("database grant limit reached")}
 if err:=commit(append([]EffectGrant(nil),out...));err!=nil{return nil,err}
 for _,e:=range selected{st.effectGrants[effectGrantKey{t,r.GraphDigest,e}]=true}
 st.effectPending=nil
 return out,nil
}
func(m *Manager)CancelEffectReview(s Scope,id,callID string)bool{
 st,err:=m.get(s,false);if err!=nil{return false}
 st.mu.Lock();defer st.mu.Unlock()
 if p:=st.effectPending;p==nil||p.ID!=id||p.CallID!=callID{return false}
 st.effectPending=nil;return true
}
// Both sets are checked under the SAME scope mutex. Callers must not invoke
// WithAuthorization recursively. A future adapter must recompute the graph
// under transaction metadata locks before any DML. This method does not
// perform that check by itself and is not wired to execution.
func(m *Manager)WithEffectAuthorization(s Scope,t Target,needed []Choice,r EffectReview,fn func()error)error{
 if !t.valid()||len(needed)==0||!r.valid()||fn==nil{return ErrDenied}
 st,err:=m.get(s,false);if err!=nil{return ErrDenied}
 st.mu.Lock();defer st.mu.Unlock()
 if st.retired{return ErrDenied}
 retireEffectDrift(st,t,r)
 direct:=map[Choice]bool{}
 for _,c:=range needed{
  if !st.grants[grantKey{t,c}]{return ErrDenied};direct[c]=true
 }
 for _,e:=range r.Effects{
  if !direct[Choice{e.Source,e.Event}]||!st.effectGrants[effectGrantKey{t,r.GraphDigest,e}]{return ErrDenied}
 }
 return fn()
}
func(m *Manager)ListEffectGrants(s Scope)[]EffectGrant{
 out:=[]EffectGrant{}
 st,err:=m.get(s,false);if err!=nil{return out}
 st.mu.Lock();defer st.mu.Unlock()
 if st.retired{return out}
 for k:=range st.effectGrants{out=append(out,EffectGrant{k.ProfileID,k.Database,k.Digest,k.Effect})}
 return out
}
func(m *Manager)RevokeEffect(s Scope,g EffectGrant){
 st,err:=m.get(s,false);if err!=nil{return}
 st.mu.Lock();defer st.mu.Unlock()
 for k:=range st.effectGrants{
  if k.ProfileID==g.ProfileID&&k.Database==g.Database&&k.Digest==g.GraphDigest&&k.Effect==g.Effect{delete(st.effectGrants,k)}
 }
 if p:=st.effectPending;p!=nil&&p.target.ProfileID==g.ProfileID&&p.target.Database==g.Database&&p.Review.GraphDigest==g.GraphDigest{st.effectPending=nil}
 if p:=st.pending;p!=nil&&p.combined!=nil&&p.target.ProfileID==g.ProfileID&&p.target.Database==g.Database&&p.combined.review.GraphDigest==g.GraphDigest{st.pending=nil}
}
