package agentdb
import ("errors";"testing")
func TestReviewChallengeBindsExactRevision(t *testing.T){
 m:=NewManager()
 s:=Scope{"local","/w","p","c"}
 target:=Target{"db","main","fp"}
 r:=PermissionRequest{ProfileID:"db",Database:"main",Reason:"test",Tables:[]TablePermission{{"items",[]Operation{Insert}}}}
 p,e:=m.BeginAtRevision(s,target,"call",r,7);if e!=nil{t.Fatal(e)}
 choices:=[]Choice{{"items",Insert}}
 if _,e=m.DecideAtRevision(s,target,p.ID,"call",choices,8,nil);!errors.Is(e,ErrStale){t.Fatal("challenge crossed revision")}
 if _,e=m.BeginAtRevision(s,target,"call",r,8);!errors.Is(e,ErrStale){t.Fatal("old review silently reused")}
 if !m.Cancel(s,p.ID,"call"){t.Fatal("cancel failed")}
 p2,e:=m.BeginAtRevision(s,target,"call",r,8);if e!=nil||p2.ID==p.ID{t.Fatal("fresh review missing",e)}
 if _,e=m.DecideAtRevision(s,target,p2.ID,"call",choices,8,nil);e!=nil{t.Fatal(e)}
}
