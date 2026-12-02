package agentdb

import (
 "errors"
 "testing"
 "time"
)

func TestConversationPermissionLifecycle(t *testing.T){
 m:=NewManager()
 s:=Scope{"local","/workspace","p","c1"}
 t1:=Target{"db1","config_tool","fingerprint1"}
 req:=PermissionRequest{ProfileID:t1.ProfileID,Database:t1.Database,Reason:"test data",Tables:[]TablePermission{{"items",[]Operation{Insert,Update,Delete}},{"new_table",[]Operation{Create}}}}
 p,err:=m.Begin(s,t1,"call1",req);if err!=nil{t.Fatal(err)}
 if got,ok:=m.Pending(s);!ok||got.ID!=p.ID{t.Fatal("reload lost pending")}
 if _,err=m.Decide(s,t1,p.ID,"call1",[]Choice{{"other",Insert}});!errors.Is(err,ErrDenied){t.Fatal("unrequested grant accepted")}
 choices:=[]Choice{{"items",Insert},{"new_table",Create}}
 if _,err=m.Decide(s,t1,p.ID,"call1",choices);err!=nil{t.Fatal(err)}
 if _,err=m.Decide(s,t1,p.ID,"call1",choices);!errors.Is(err,ErrStale){t.Fatal("approval replay accepted")}
 calls:=0
 run:=func()error{calls++;return nil}
 if err=m.WithAuthorization(s,t1,choices,run);err!=nil{t.Fatal(err)}
 for _,c:=range []struct{s Scope;t Target;needed []Choice}{
  {Scope{"local","/workspace","p","c2"},t1,choices},
  {Scope{"other","/workspace","p","c1"},t1,choices},
  {Scope{"local","/workspace","p2","c1"},t1,choices},
  {s,Target{"db1","other_db","fingerprint1"},choices},
  {s,Target{"db1","config_tool","fingerprint2"},choices},
  {s,t1,[]Choice{{"items",Delete}}},
  {s,t1,[]Choice{{"new_table",Insert}}},
 }{if err=m.WithAuthorization(c.s,c.t,c.needed,run);!errors.Is(err,ErrDenied){t.Fatal("scope/operation escaped")}}
 if err=NewManager().WithAuthorization(s,t1,choices,run);!errors.Is(err,ErrDenied){t.Fatal("restart restored rights")}
 if calls!=1{t.Fatal("denied callback executed")}
 m.Revoke(s,Grant{"db1","config_tool","items",Insert})
 if err=m.WithAuthorization(s,t1,choices,run);!errors.Is(err,ErrDenied){t.Fatal("revocation ineffective")}
 m.InvalidateProfile("db1")
 if len(m.List(s))!=0{t.Fatal("profile invalidation ineffective")}
 p,err=m.Begin(s,t1,"call2",req);if err!=nil{t.Fatal(err)}
 if _,err=m.Decide(s,t1,p.ID,"call2",nil);err!=nil{t.Fatal(err)}
 if len(m.List(s))!=0{t.Fatal("empty selection granted rights")}
 m.Clear(s)
 if _,ok:=m.Pending(s);ok{t.Fatal("clear retained pending")}
}

func TestConcurrentRevokeLinearizesWithAdmittedDatabaseWrite(t *testing.T){
 m:=NewManager();s:=Scope{"local","/workspace","project","conversation"};target:=Target{"db","main","fingerprint"}
 req:=PermissionRequest{ProfileID:"db",Database:"main",Reason:"fixture",Tables:[]TablePermission{{"items",[]Operation{Insert}}}}
 p,e:=m.Begin(s,target,"call",req);if e!=nil{t.Fatal(e)}
 choices:=[]Choice{{"items",Insert}}
 if _,e=m.Decide(s,target,p.ID,"call",choices);e!=nil{t.Fatal(e)}
 entered,release,writeDone,revokeDone:=make(chan struct{}),make(chan struct{}),make(chan error,1),make(chan struct{})
 go func(){writeDone<-m.WithAuthorization(s,target,choices,func()error{close(entered);<-release;return nil})}()
 <-entered
 go func(){m.Revoke(s,Grant{"db","main","items",Insert});close(revokeDone)}()
 select{case <-revokeDone:close(release);t.Fatal("revoke returned before admitted operation completed");case <-time.After(20*time.Millisecond):}
 close(release)
 if e=<-writeDone;e!=nil{t.Fatal(e)}
 <-revokeDone
 if e=m.WithAuthorization(s,target,choices,func()error{t.Fatal("revoked callback admitted");return nil});!errors.Is(e,ErrDenied){t.Fatal(e)}
}

func TestDeniedPermissionCanBeRequestedAgain(t *testing.T){
 m:=NewManager()
 s:=Scope{"local","/workspace","project","conversation"}
 target:=Target{"db","main","fingerprint"}
 req:=PermissionRequest{ProfileID:"db",Database:"main",Reason:"first request",Tables:[]TablePermission{{"items",[]Operation{Update}}}}
 choices:=[]Choice{{"items",Update}}
 first,e:=m.BeginAtRevision(s,target,"first",req,7);if e!=nil{t.Fatal(e)}
 if _,e=m.DecideAtRevision(s,target,first.ID,first.CallID,nil,7,nil);e!=nil{t.Fatal(e)}
 if e=m.WithAuthorization(s,target,choices,func()error{t.Fatal("denied request admitted write");return nil});!errors.Is(e,ErrDenied){t.Fatal(e)}
 req.Reason="new write needed after inspection"
 next,e:=m.BeginAtRevision(s,target,"next",req,8);if e!=nil||next.ID==first.ID{t.Fatal("new request did not get independent challenge",e)}
 if _,e=m.DecideAtRevision(s,target,first.ID,first.CallID,choices,7,nil);!errors.Is(e,ErrStale){t.Fatal("denied challenge replay accepted",e)}
 if _,e=m.DecideAtRevision(s,target,next.ID,next.CallID,choices,8,nil);e!=nil{t.Fatal("new approval blocked",e)}
 if e=m.WithAuthorization(s,target,choices,func()error{return nil});e!=nil{t.Fatal(e)}
}

func TestResolvedNamePermissionBindsCanonicalTarget(t *testing.T){
 m:=NewManager();scope:=Scope{"local","/workspace","project","conversation"}
 target:=Target{"id-a","main","fingerprint-a"}
 req:=PermissionRequest{ProfileID:"HaiTacLocal",Database:"main",Reason:"fixture",Tables:[]TablePermission{{"items",[]Operation{Insert}}}}
 choice:=[]Choice{{"items",Insert}}
 if _,e:=m.BeginAtRevision(scope,target,"call",req,7);e==nil{t.Fatal("unresolved name accepted")}
 p,e:=m.BeginResolvedAtRevision(scope,target,"call",req,7,"HaiTacLocal");if e!=nil{t.Fatal(e)}
 if !m.MatchesPending(scope,target,p.ID,"call",req,7){t.Fatal("original request not bound")}
 changed:=req;changed.Reason="different"
 if m.MatchesPending(scope,target,p.ID,"call",changed,7){t.Fatal("different arguments matched")}
 other:=Target{"id-b","main","fingerprint-b"}
 if _,e=m.DecideAtRevision(scope,other,p.ID,"call",choice,7,nil);e==nil{t.Fatal("different resolved target approved")}
 if _,e=m.DecideAtRevision(scope,target,p.ID,"call",choice,7,nil);e!=nil{t.Fatal(e)}
 if len(m.List(scope))!=1||m.List(scope)[0].ProfileID!=target.ProfileID{t.Fatal("canonical target not stored")}
 if e=m.WithAuthorization(scope,other,choice,func()error{t.Fatal("alias leaked authority");return nil});e==nil{t.Fatal("other target authorized")}
}
