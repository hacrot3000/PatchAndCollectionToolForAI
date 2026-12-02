package agentdb

import (
 "errors"
 "strings"
 "testing"
)

func TestCombinedPermissionDecisionAtomic(t *testing.T){
 m:=NewManager()
 s:=Scope{"local","/workspace","project","conversation"}
 target:=Target{"id","fixture","fingerprint"}
 callDigest:=strings.Repeat("a",64)
 effect:=EffectChoice{"parent",Delete,"child",Delete,"fk_child","CASCADE"}
 review:=EffectReview{strings.Repeat("b",64),[]EffectChoice{effect}}
 req:=PermissionRequest{ProfileID:"saved name",Database:"fixture",Reason:"test",ReviewDeleteEffects:"parent",Tables:[]TablePermission{{"parent",[]Operation{Delete}},{"other",[]Operation{Insert}}}}
 choices:=[]Choice{{"parent",Delete}}
 if _,e:=m.BeginCombinedReview(s,target,"call",callDigest,2,"wrong name",req,review);!errors.Is(e,ErrDenied){t.Fatal("unresolved profile",e)}
 p,e:=m.BeginCombinedReview(s,target,"call",callDigest,2,"saved name",req,review);if e!=nil{t.Fatal(e)}
 p.Review.Effects[0].Target="tampered"
 q,ok:=m.PendingCombinedReview(s);if !ok||q.ID!=p.ID||q.Review.Effects[0]!=effect{t.Fatal("mutable review")}
 if _,e=m.BeginResolvedAtRevision(s,target,"call",req,2,"saved name");!errors.Is(e,ErrDenied){t.Fatal("ordinary begin accepted combined challenge",e)}
 if m.MatchesPending(s,target,p.ID,"call",req,2){t.Fatal("ordinary match accepted combined challenge")}
 if _,e=m.DecideAtRevision(s,target,p.ID,"call",choices,2,nil);!errors.Is(e,ErrStale){t.Fatal("ordinary decision bypass",e)}
 if _,e=m.BeginEffectReview(s,target,"call",callDigest,2,review);!errors.Is(e,ErrStale){t.Fatal("separate pending allowed",e)}
 journalFailure:=errors.New("journal failure")
 if _,e=m.DecideCombinedReview(s,target,p.ID,"call",callDigest,2,req,review,choices,review.Effects,func(CombinedDecision)error{return journalFailure});!errors.Is(e,journalFailure){t.Fatal(e)}
 if len(m.List(s))!=0||len(m.ListEffectGrants(s))!=0{t.Fatal("partial authority before journal")}
 calls:=0
 journal:=func(d CombinedDecision)error{calls++;if len(d.Direct)!=1||len(d.Indirect)!=1{t.Fatal("wrong decision")};d.Direct[0].Table="tampered";d.Indirect[0].Effect.Target="tampered";return nil}
 if _,e=m.DecideCombinedReview(s,target,p.ID,"call",callDigest,3,req,review,choices,review.Effects,journal);!errors.Is(e,ErrStale){t.Fatal("revision bypass",e)}
 if _,e=m.DecideCombinedReview(s,target,p.ID,"call",callDigest,2,req,review,choices,[]EffectChoice{effect,effect},journal);!errors.Is(e,ErrDenied){t.Fatal("duplicate effect accepted",e)}
 if _,e=m.DecideCombinedReview(s,target,p.ID,"call",callDigest,2,req,review,choices,review.Effects,journal);e!=nil{t.Fatal(e)}
 if calls!=1{t.Fatal("journal not exactly once")}
 if e=m.WithEffectAuthorization(s,target,choices,review,func()error{return nil});e!=nil{t.Fatal("combined grant denied",e)}
 if _,e=m.DecideCombinedReview(s,target,p.ID,"call",callDigest,2,req,review,choices,review.Effects,journal);!errors.Is(e,ErrStale){t.Fatal("replay accepted",e)}
 m.RetireSourceEffects(s,target,"parent")
 if len(m.List(s))!=1||len(m.ListEffectGrants(s))!=0{t.Fatal("source retirement affected wrong authority")}
 if e=m.WithEffectAuthorization(s,target,choices,review,func()error{t.Fatal("effect revived");return nil});!errors.Is(e,ErrDenied){t.Fatal(e)}
}

func TestCombinedPermissionPartialAndInvalidation(t *testing.T){
 m:=NewManager()
 s:=Scope{"local","/w","p","c"}
 target:=Target{"db","fixture","fp"}
 callDigest:=strings.Repeat("a",64)
 a:=EffectChoice{"parent",Delete,"child",Delete,"fk_child","CASCADE"}
 b:=EffectChoice{"parent",Delete,"other",Update,"fk_other","SET NULL"}
 r:=EffectReview{strings.Repeat("b",64),[]EffectChoice{a,b}}
 req:=PermissionRequest{ProfileID:"db",Database:"fixture",Reason:"test",ReviewDeleteEffects:"parent",Tables:[]TablePermission{{"parent",[]Operation{Delete}}}}
 direct:=[]Choice{{"parent",Delete}}
 journal:=func(CombinedDecision)error{return nil}
 p,e:=m.BeginCombinedReview(s,target,"first",callDigest,1,"",req,r);if e!=nil{t.Fatal(e)}
 if _,e=m.DecideCombinedReview(s,target,p.ID,p.CallID,callDigest,1,req,r,direct,[]EffectChoice{a},journal);e!=nil{t.Fatal(e)}
 if e=m.WithEffectAuthorization(s,target,direct,r,func()error{t.Fatal("partial graph executed");return nil});!errors.Is(e,ErrDenied){t.Fatal(e)}
 p,e=m.BeginCombinedReview(s,target,"second",callDigest,2,"",req,r);if e!=nil{t.Fatal(e)}
 m.Revoke(s,Grant{"db","fixture","parent",Delete})
 if _,e=m.DecideCombinedReview(s,target,p.ID,p.CallID,callDigest,2,req,r,direct,r.Effects,journal);!errors.Is(e,ErrStale){t.Fatal("revoked pending revived",e)}
 if len(m.ListEffectGrants(s))!=0{t.Fatal("revoked indirect rights retained")}
 p,e=m.BeginCombinedReview(s,target,"third",callDigest,3,"",req,r);if e!=nil{t.Fatal(e)}
 if _,e=NewManager().DecideCombinedReview(s,target,p.ID,p.CallID,callDigest,3,req,r,direct,r.Effects,journal);!errors.Is(e,ErrStale){t.Fatal("restart challenge replay",e)}
 m.InvalidateProfile("db")
 if _,ok:=m.PendingCombinedReview(s);ok{t.Fatal("profile retained combined review")}
}
