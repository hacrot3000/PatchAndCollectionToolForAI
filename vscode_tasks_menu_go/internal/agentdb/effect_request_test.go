package agentdb

import "testing"

func TestIndirectReviewRequestRequiresExactSourceDelete(t *testing.T){
 raw:=`{"profile_id":"db","database":"fixture","reason":"review","tables":[{"table":"parent","operations":["delete"]}],"review_delete_effects":"parent"}`
 req,e:=ParsePermission(raw)
 if e!=nil||req.ReviewDeleteEffects!="parent"{t.Fatal("valid review request rejected",e)}
 for _,bad:=range []string{
  `{"profile_id":"db","database":"fixture","reason":"review","tables":[{"table":"parent","operations":["update"]}],"review_delete_effects":"parent"}`,
  `{"profile_id":"db","database":"fixture","reason":"review","tables":[{"table":"parent","operations":["delete"]}],"review_delete_effects":"other"}`,
  `{"profile_id":"db","database":"fixture","reason":"review","tables":[{"table":"parent","operations":["delete"]}],"review_delete_effects":"parent","effect_graph":{}}`,
 }{if _,err:=ParsePermission(bad);err==nil{t.Fatal("unsafe review request accepted",bad)}}
 m:=NewManager()
 if _,e=m.Begin(Scope{"local","/w","p","c"},Target{"db","fixture","fp"},"call",req);e==nil{t.Fatal("flagged request downgraded to direct approval")}
}
