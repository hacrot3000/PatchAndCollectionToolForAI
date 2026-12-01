package agentdb

import ("errors";"testing")

func TestDecisionCommitFailureAndReload(t *testing.T){
 m:=NewManager()
 s:=Scope{"local","/w","p","c"}
 target:=Target{"db","main","fp"}
 r:=PermissionRequest{ProfileID:"db",Database:"main",Reason:"test",Tables:[]TablePermission{{"items",[]Operation{Insert,Update}}}}
 p,err:=m.Begin(s,target,"call",r);if err!=nil{t.Fatal(err)}
 again,err:=m.Begin(s,target,"call",r);if err!=nil||again.ID!=p.ID{t.Fatal("reload changed challenge",err)}
 chosen:=[]Choice{{"items",Insert}}
 failure:=errors.New("journal unavailable")
 if _,err=m.DecideWithCommit(s,target,p.ID,"call",chosen,func([]Grant)error{return failure});!errors.Is(err,failure){t.Fatal(err)}
 if len(m.List(s))!=0{t.Fatal("grant installed before durable decision")}
 if _,err=NewManager().Decide(s,target,p.ID,"call",chosen);!errors.Is(err,ErrStale){t.Fatal("restart accepted old challenge")}
 if _,err=m.Decide(s,target,p.ID,"call",chosen);err!=nil{t.Fatal(err)}
}
