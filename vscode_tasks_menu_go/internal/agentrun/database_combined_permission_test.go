package agentrun

import (
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentdb"
)

func TestDatabaseCombinedPermissionDecisionFence(t *testing.T){
 m,r:=databaseJournalFixture(t)
 r.History[0].Name=agentdb.PermissionTool
 r.History[0].Arguments=`{"profile_id":"db","database":"fixture","reason":"fixture","tables":[{"table":"parent","operations":["delete"]}],"review_delete_effects":"parent"}`
 m.runs[r.Spec.RunID]=r
 if e:=m.saveLocked(r);e!=nil{t.Fatal(e)}
 grants:=agentdb.NewManager()
 scope:=agentdb.Scope{Owner:"local",Workspace:"/fixture",ProjectID:"project",ConversationID:r.Spec.ConversationID}
 target:=agentdb.Target{ProfileID:"db",Database:"fixture",Fingerprint:"fp"}
 permission,e:=agentdb.ParsePermission(r.History[0].Arguments);if e!=nil{t.Fatal(e)}
 digest:=agentchat.BodyDigest([]byte(r.History[0].Arguments))
 review:=agentdb.EffectReview{GraphDigest:strings.Repeat("a",64),Effects:[]agentdb.EffectChoice{{Source:"parent",Event:agentdb.Delete,Target:"child",Operation:agentdb.Delete,Constraint:"fk_child",Rule:"CASCADE"}}}
 p,e:=grants.BeginCombinedReview(scope,target,DatabasePermissionChallengeKey(r,"write"),digest,7,"",permission,review);if e!=nil{t.Fatal(e)}
 req:=DatabasePermissionDecision{AttemptID:r.Spec.AttemptID,InputSnapshotID:r.Spec.ContextSnapshotID,CallID:"write",ArgumentsSHA256:digest,Challenge:p.ID,Revision:7,Selected:[]agentdb.Choice{{Table:"parent",Operation:agentdb.Delete}},EffectReview:&review,SelectedEffects:review.Effects}
 result,e:=DatabaseCombinedPermissionResult(r,req.Selected,review,req.SelectedEffects);if e!=nil{t.Fatal(e)}
 if _,e=m.ContinueWithToolResults(r.Spec.RunID,[]agentchat.HistoryItem{result},"next");e==nil{t.Fatal("generic combined approval")}
 wrong:=req;wrong.InputSnapshotID="stale"
 if _,e=m.ContinueWithDatabasePermissionDecision(r.Spec.RunID,"next",wrong,grants,scope,target);e==nil{t.Fatal("stale snapshot")}
 wrong=req;wrong.Revision++
 if _,e=m.ContinueWithDatabasePermissionDecision(r.Spec.RunID,"next",wrong,grants,scope,target);e==nil{t.Fatal("stale revision")}
 wrong=req;wrong.EffectReview=nil
 if _,e=m.ContinueWithDatabasePermissionDecision(r.Spec.RunID,"next",wrong,grants,scope,target);e==nil{t.Fatal("direct downgrade")}
 if len(grants.List(scope))!=0||len(grants.ListEffectGrants(scope))!=0{t.Fatal("stale decision granted")}
 updated,e:=m.ContinueWithDatabasePermissionDecision(r.Spec.RunID,"next",req,grants,scope,target)
 if e!=nil||updated.Status!=Queued{t.Fatal(updated.Status,e)}
 durable,e:=readRunRecord(m.file(r.Spec.RunID));if e!=nil||durable.History[len(durable.History)-1]!=result{t.Fatal("combined receipt missing",e)}
 select{case <-m.waiting[r.Spec.RunID]:default:t.Fatal("missing wake")}
 if e=grants.WithEffectAuthorization(scope,target,req.Selected,review,func()error{return nil});e!=nil{t.Fatal("grant unavailable after wake",e)}
 if _,e=m.ContinueWithDatabasePermissionDecision(r.Spec.RunID,"next",req,grants,scope,target);e==nil{t.Fatal("replay")}
 if e=agentdb.NewManager().WithEffectAuthorization(scope,target,req.Selected,review,func()error{return nil});e==nil{t.Fatal("restart revived grant")}
}
