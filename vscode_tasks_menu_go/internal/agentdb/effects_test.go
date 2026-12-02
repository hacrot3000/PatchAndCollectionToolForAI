package agentdb

import (
 "errors"
 "strings"
 "testing"
)

func TestEffectPermissionLifecycle(t *testing.T){
 m:=NewManager()
 s:=Scope{"local","/w","p","c"}
 target:=Target{"db","fixture","fp"}
 digest:=strings.Repeat("a",64)
 callDigest:=strings.Repeat("b",64)
 a:=EffectChoice{"parent",Delete,"child",Delete,"fk_child","CASCADE"}
 b:=EffectChoice{"parent",Delete,"other",Update,"fk_other","SET NULL"}
 r:=EffectReview{digest,[]EffectChoice{a,b}}
 direct:=[]Choice{{"parent",Delete},{"child",Delete},{"other",Update}}
 req:=PermissionRequest{ProfileID:"db",Database:"fixture",Reason:"fixture",Tables:[]TablePermission{{"parent",[]Operation{Delete}},{"child",[]Operation{Delete}},{"other",[]Operation{Update}}}}
 p,e:=m.Begin(s,target,"direct",req);if e!=nil{t.Fatal(e)}
 if _,e=m.Decide(s,target,p.ID,p.CallID,direct);e!=nil{t.Fatal(e)}
 run:=func()error{return nil}
 deny:=func(manager *Manager,scope Scope,tar Target,review EffectReview){
  t.Helper();if e:=manager.WithEffectAuthorization(scope,tar,direct,review,func()error{t.Fatal("unauthorized effect");return nil});!errors.Is(e,ErrDenied){t.Fatal(e)}
 }
 deny(m,s,target,r)
 q,e:=m.BeginEffectReview(s,target,"effect",callDigest,7,r);if e!=nil{t.Fatal(e)}
 q.Review.Effects[0].Target="tampered"
 again,e:=m.BeginEffectReview(s,target,"effect",callDigest,7,r);if e!=nil||again.ID!=q.ID||again.Review.Effects[0]!=a{t.Fatal("reload or copy broken",e)}
 journal:=func([]EffectGrant)error{return nil}
 fail:=errors.New("journal failed")
 if _,e=m.DecideEffectReview(s,target,q.ID,q.CallID,callDigest,7,r,[]EffectChoice{a},func([]EffectGrant)error{return fail});!errors.Is(e,fail){t.Fatal(e)}
 if len(m.ListEffectGrants(s))!=0{t.Fatal("grant before journal")}
 if _,e=m.DecideEffectReview(s,target,q.ID,q.CallID,digest,7,r,[]EffectChoice{a},journal);!errors.Is(e,ErrStale){t.Fatal("wrong call digest accepted",e)}
 if _,e=m.DecideEffectReview(s,target,q.ID,q.CallID,callDigest,8,r,[]EffectChoice{a},journal);!errors.Is(e,ErrStale){t.Fatal("wrong revision accepted",e)}
 if _,e=m.DecideEffectReview(s,target,q.ID,q.CallID,callDigest,7,r,[]EffectChoice{a},journal);e!=nil{t.Fatal(e)}
 deny(m,s,target,r)
 if _,e=m.DecideEffectReview(s,target,q.ID,q.CallID,callDigest,7,r,[]EffectChoice{b},journal);!errors.Is(e,ErrStale){t.Fatal("replay accepted",e)}
 q,e=m.BeginEffectReview(s,target,"effect2",callDigest,9,r);if e!=nil{t.Fatal(e)}
 if _,e=m.DecideEffectReview(s,target,q.ID,q.CallID,callDigest,9,r,[]EffectChoice{b},journal);e!=nil{t.Fatal(e)}
 if e=m.WithEffectAuthorization(s,target,direct,r,run);e!=nil{t.Fatal(e)}
 deny(m,Scope{"local","/w","p","other"},target,r)
 deny(m,s,Target{"db","fixture","new-fp"},r)
 deny(NewManager(),s,target,r)
 changed:=EffectReview{strings.Repeat("c",64),r.Effects}
 deny(m,s,target,changed)
 deny(m,s,target,r)
 if len(m.ListEffectGrants(s))!=0{t.Fatal("drift did not retire grants")}
 q,e=m.BeginEffectReview(s,target,"effect3",callDigest,10,r);if e!=nil{t.Fatal(e)}
 if _,e=m.DecideEffectReview(s,target,q.ID,q.CallID,callDigest,10,r,r.Effects,journal);e!=nil{t.Fatal(e)}
 m.RevokeEffect(s,EffectGrant{"db","fixture",digest,a})
 deny(m,s,target,r)
 m.InvalidateProfile("db")
 if len(m.ListEffectGrants(s))!=0||len(m.List(s))!=0{t.Fatal("profile invalidation failed")}
 m.Clear(s)
}
