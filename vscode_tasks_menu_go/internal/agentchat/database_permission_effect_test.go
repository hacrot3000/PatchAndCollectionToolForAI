package agentchat

import (
 "encoding/json"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentdb"
)

func TestDatabasePermissionCombinedReceipt(t *testing.T){
 raw:=`{"profile_id":"db","database":"fixture","reason":"review","tables":[{"table":"parent","operations":["delete"]}],"review_delete_effects":"parent"}`
 req,e:=agentdb.ParsePermission(raw);if e!=nil{t.Fatal(e)}
 direct:=[]agentdb.Choice{{Table:"parent",Operation:agentdb.Delete}}
 effects:=[]agentdb.EffectChoice{
  {Source:"parent",Event:agentdb.Delete,Target:"child",Operation:agentdb.Delete,Constraint:"fk_child",Rule:"CASCADE"},
  {Source:"parent",Event:agentdb.Delete,Target:"other",Operation:agentdb.Update,Constraint:"fk_other",Rule:"SET NULL"},
 }
 review:=agentdb.EffectReview{GraphDigest:strings.Repeat("a",64),Effects:effects}
 if _,e=EncodeDatabasePermissionResult(req,direct);e==nil{t.Fatal("direct-only receipt bypass")}
 denied,e:=EncodeDatabasePermissionResult(req,nil);if e!=nil||!strings.Contains(denied,`"status":"DENIED"`){t.Fatal("denial unavailable",e)}
 receipt,e:=EncodeCombinedDatabasePermissionResult(req,direct,review,[]agentdb.EffectChoice{effects[1]},"owner reason")
 if e!=nil{t.Fatal(e)}
 var result DatabasePermissionResult
 if e=json.Unmarshal([]byte(receipt),&result);e!=nil||result.EffectDecision==nil||len(result.EffectDecision.Selected)!=1||result.EffectDecision.Selected[0]!=1||result.Status!="GRANTED"{t.Fatalf("bad decision: %+v %v",result,e)}
 history:=[]HistoryItem{{Type:"function_call",Name:agentdb.PermissionTool,CallID:"call",Arguments:raw}}
 call:=ToolCallRecord{Name:agentdb.PermissionTool,CallID:"call",ArgumentsSHA256:BodyDigest([]byte(raw)),Status:"done",Result:receipt}
 if !ValidDatabasePermissionRecord(call,history){t.Fatal("combined record invalid")}
 result.EffectDecision.Selected=[]int{1,1}
 bad,_:=json.Marshal(result);call.Result=string(bad)
 if ValidDatabasePermissionRecord(call,history){t.Fatal("duplicate selection accepted")}
 result.EffectDecision.Selected=[]int{2}
 bad,_=json.Marshal(result);call.Result=string(bad)
 if ValidDatabasePermissionRecord(call,history){t.Fatal("out-of-range selection accepted")}
 if _,e=EncodeCombinedDatabasePermissionResult(req,direct,review,[]agentdb.EffectChoice{{Source:"other",Event:agentdb.Delete,Target:"child",Operation:agentdb.Delete,Constraint:"fk_child",Rule:"CASCADE"}});e==nil{t.Fatal("unreviewed effect accepted")}
}
