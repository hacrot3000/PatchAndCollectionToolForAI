package agentdb

import (
 "crypto/rand"
 "encoding/hex"
 "errors"
 "reflect"
)

// Combined review shares the existing single conversation pending slot.
// It is a private server API: no native tool or HTTP handler calls it until
// both lane bindings and transaction enforcement are integrated.
type combinedReviewBinding struct {
 callDigest string
 review EffectReview
}

type CombinedPending struct {
 Pending
 Review EffectReview `json:"effect_review"`
}
type CombinedDecision struct {
 Direct []Grant `json:"direct"`
 Indirect []EffectGrant `json:"indirect"`
}
func cloneCombinedDecision(d CombinedDecision)CombinedDecision{
 return CombinedDecision{append([]Grant(nil),d.Direct...),append([]EffectGrant(nil),d.Indirect...)}
}
func requestedDirectChoices(r PermissionRequest)map[Choice]bool{
 allowed:=map[Choice]bool{}
 for _,table:=range r.Tables{for _,op:=range table.Operations{allowed[Choice{table.Table,op}]=true}}
 return allowed
}
func combinedReviewMatchesRequest(r PermissionRequest,effect EffectReview)bool{
 if r.Validate()!=nil||!effect.valid()||r.ReviewDeleteEffects==""||r.ReviewDeleteEffects!=effect.Effects[0].Source{return false}
 allowed:=requestedDirectChoices(r)
 for _,e:=range effect.Effects{if !allowed[Choice{e.Source,e.Event}]{return false}}
 return true
}
// ValidateCombinedEffectReview validates the shape of historical decisions.
// It is not a proof of database metadata or a live permission.
func ValidateCombinedEffectReview(r PermissionRequest,effect EffectReview)bool{return combinedReviewMatchesRequest(r,effect)}
func combinedProjection(p *pendingState)CombinedPending{
 return CombinedPending{Pending:Pending{ID:p.ID,CallID:p.CallID,Request:cloneRequest(p.Request)},Review:cloneEffectReview(p.combined.review)}
}
func(m *Manager)BeginCombinedReview(s Scope,t Target,callID,callDigest string,revision uint64,resolvedName string,r PermissionRequest,review EffectReview)(CombinedPending,error){
 if !t.valid()||callID==""||len(callID)>256||!validEffectDigest(callDigest)||r.Database!=t.Database||
 (r.ProfileID!=t.ProfileID&&(resolvedName==""||r.ProfileID!=resolvedName))||!combinedReviewMatchesRequest(r,review){return CombinedPending{},ErrDenied}
 st,err:=m.get(s,true);if err!=nil{return CombinedPending{},err}
 st.mu.Lock();defer st.mu.Unlock()
 if st.retired||st.effectPending!=nil{return CombinedPending{},ErrStale}
 retireEffectDrift(st,t,review)
 if p:=st.pending;p!=nil{
  if p.combined==nil||p.target!=t||p.CallID!=callID||p.revision!=revision||p.combined.callDigest!=callDigest||!reflect.DeepEqual(p.Request,r)||!reflect.DeepEqual(p.combined.review,review){return CombinedPending{},ErrStale}
  return combinedProjection(p),nil
 }
 var id [24]byte
 if _,err:=rand.Read(id[:]);err!=nil{return CombinedPending{},err}
 p:=&pendingState{Pending:Pending{ID:hex.EncodeToString(id[:]),CallID:callID,Request:cloneRequest(r)},target:t,revision:revision,combined:&combinedReviewBinding{callDigest:callDigest,review:cloneEffectReview(review)}}
 st.pending=p
 return combinedProjection(p),nil
}
func(m *Manager)PendingCombinedReview(s Scope)(CombinedPending,bool){
 st,err:=m.get(s,false);if err!=nil{return CombinedPending{},false}
 st.mu.Lock();defer st.mu.Unlock()
 if st.retired||st.pending==nil||st.pending.combined==nil{return CombinedPending{},false}
 return combinedProjection(st.pending),true
}

// A single durable owner-decision callback precedes both RAM updates.
// Neither ordinary direct decision nor the isolated indirect-review API
// can consume this challenge. Partial choices remain independent and do
// not authorize a mutation that requires an unselected effect.
func(m *Manager)DecideCombinedReview(s Scope,t Target,id,callID,callDigest string,revision uint64,r PermissionRequest,review EffectReview,direct []Choice,indirect []EffectChoice,commit func(CombinedDecision)error)(CombinedDecision,error){
 var empty CombinedDecision
 if !t.valid()||!combinedReviewMatchesRequest(r,review)||commit==nil{return empty,ErrDenied}
 st,err:=m.get(s,false);if err!=nil{return empty,ErrStale}
 st.mu.Lock();defer st.mu.Unlock()
 if st.retired{return empty,ErrStale}
 retireEffectDrift(st,t,review)
 p:=st.pending
 if p==nil||p.combined==nil||p.target!=t||p.ID!=id||p.CallID!=callID||p.revision!=revision||p.combined.callDigest!=callDigest||!reflect.DeepEqual(p.Request,r)||!reflect.DeepEqual(p.combined.review,review){return empty,ErrStale}
 allowed:=requestedDirectChoices(p.Request)
 seen:=map[Choice]bool{}
 effectAllowed,effectSeen:=map[EffectChoice]bool{},map[EffectChoice]bool{}
 for _,e:=range p.combined.review.Effects{effectAllowed[e]=true}
 out:=CombinedDecision{Direct:[]Grant{},Indirect:[]EffectGrant{}}
 added:=0
 for _,c:=range direct{
  if !allowed[c]||seen[c]{return empty,ErrDenied};seen[c]=true
  if !st.grants[grantKey{t,c}]{added++}
  out.Direct=append(out.Direct,Grant{t.ProfileID,t.Database,c.Table,c.Operation})
 }
 for _,e:=range indirect{
  if !effectAllowed[e]||effectSeen[e]{return empty,ErrDenied};effectSeen[e]=true
  if !st.effectGrants[effectGrantKey{t,review.GraphDigest,e}]{added++}
  out.Indirect=append(out.Indirect,EffectGrant{t.ProfileID,t.Database,review.GraphDigest,e})
 }
 if len(st.grants)+len(st.effectGrants)+added>maxGrants{return empty,errors.New("database grant limit reached")}
 if err:=commit(cloneCombinedDecision(out));err!=nil{return empty,err}
 for _,c:=range direct{st.grants[grantKey{t,c}]=true}
 for _,e:=range indirect{st.effectGrants[effectGrantKey{t,review.GraphDigest,e}]=true}
 st.pending=nil
 return out,nil
}

// An observed absent, unsupported or changed graph must not leave a grant
// that can resurrect if the schema later returns to its old shape. Caller
// supplies the authenticated target and source, never a model digest.
func(m *Manager)RetireSourceEffects(s Scope,t Target,source string){
 if !t.valid()||!ValidTable(source){return}
 st,err:=m.get(s,false);if err!=nil{return}
 st.mu.Lock();defer st.mu.Unlock()
 for k:=range st.effectGrants{if k.Target==t&&k.Effect.Source==source{delete(st.effectGrants,k)}}
 if p:=st.effectPending;p!=nil&&p.target==t&&p.Review.Effects[0].Source==source{st.effectPending=nil}
 if p:=st.pending;p!=nil&&p.target==t&&p.combined!=nil&&p.combined.review.Effects[0].Source==source{st.pending=nil}
}

 // Exact positive review binding for fenced Run Manager continuation.
func(m *Manager)MatchesCombinedPending(s Scope,t Target,id,callID,callDigest string,revision uint64,r PermissionRequest,review EffectReview)bool{
 if !t.valid()||!combinedReviewMatchesRequest(r,review){return false}
 st,err:=m.get(s,false);if err!=nil{return false}
 st.mu.Lock();defer st.mu.Unlock()
 p:=st.pending
 return !st.retired&&p!=nil&&p.combined!=nil&&p.target==t&&p.ID==id&&p.CallID==callID&&p.revision==revision&&p.combined.callDigest==callDigest&&reflect.DeepEqual(p.Request,r)&&reflect.DeepEqual(p.combined.review,review)
}
