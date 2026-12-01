package agentrun

import (
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentdb"
)
func TestDatabasePermissionDecisionCommitsBeforeWake(t *testing.T){
 m,r:=databaseJournalFixture(t)
 r.History[0].Name=agentdb.PermissionTool
 r.History[0].Arguments=`{"profile_id":"db","database":"main","reason":"fixture","tables":[{"table":"items","operations":["insert","delete"]}]}`
 m.runs[r.Spec.RunID]=r
 if e:=m.saveLocked(r);e!=nil{t.Fatal(e)}
 grants:=agentdb.NewManager()
 scope:=agentdb.Scope{Owner:"local",Workspace:"/fixture",ProjectID:"project",ConversationID:r.Spec.ConversationID}
 target:=agentdb.Target{ProfileID:"db",Database:"main",Fingerprint:"fixture"}
 permission,e:=agentdb.ParsePermission(r.History[0].Arguments);if e!=nil{t.Fatal(e)}
 pending,e:=grants.BeginAtRevision(scope,target,DatabasePermissionChallengeKey(r,"write"),permission,7);if e!=nil{t.Fatal(e)}
 otherRun:=r;otherRun.Spec.RunID="other-run"
 if DatabasePermissionChallengeKey(otherRun,"write")==DatabasePermissionChallengeKey(r,"write"){t.Fatal("challenge reused across runs")}
 otherAttempt:=r;otherAttempt.Spec.AttemptID="other-attempt"
 if DatabasePermissionChallengeKey(otherAttempt,"write")==DatabasePermissionChallengeKey(r,"write"){t.Fatal("challenge reused across attempts")}
 req:=DatabasePermissionDecision{AttemptID:r.Spec.AttemptID,InputSnapshotID:r.Spec.ContextSnapshotID,CallID:"write",ArgumentsSHA256:agentchat.BodyDigest([]byte(r.History[0].Arguments)),Challenge:pending.ID,Revision:7,Selected:[]agentdb.Choice{{Table:"items",Operation:agentdb.Insert}}}
 result,e:=DatabasePermissionResult(r,req.Selected);if e!=nil{t.Fatal(e)}
 if _,e=m.ContinueWithToolResults(r.Spec.RunID,[]agentchat.HistoryItem{result},"next");e==nil{t.Fatal("generic continuation fabricated approval")}
 wrong:=req;wrong.InputSnapshotID="old"
 if _,e=m.ContinueWithDatabasePermissionDecision(r.Spec.RunID,"next",wrong,grants,scope,target);e==nil{t.Fatal("stale snapshot approved")}
 wrong=req;wrong.Revision++
 if _,e=m.ContinueWithDatabasePermissionDecision(r.Spec.RunID,"next",wrong,grants,scope,target);e==nil{t.Fatal("stale review revision approved")}
 if len(grants.List(scope))!=0{t.Fatal("stale review installed grant")}
 updated,e:=m.ContinueWithDatabasePermissionDecision(r.Spec.RunID,"next",req,grants,scope,target)
 if e!=nil||updated.Status!=Queued{t.Fatal(updated.Status,e)}
 select{case <-m.waiting[r.Spec.RunID]:default:t.Fatal("missing wake")}
 durable,e:=readRunRecord(m.file(r.Spec.RunID));if e!=nil||durable.History[len(durable.History)-1]!=result{t.Fatal("decision missing from journal",e)}
 if e=grants.WithAuthorization(scope,target,req.Selected,func()error{return nil});e!=nil{t.Fatal("worker awakened without grant",e)}
 if e=grants.WithAuthorization(scope,target,[]agentdb.Choice{{Table:"items",Operation:agentdb.Delete}},func()error{return nil});e==nil{t.Fatal("unchecked right granted")}
 if _,e=m.ContinueWithDatabasePermissionDecision(r.Spec.RunID,"other",req,grants,scope,target);e==nil{t.Fatal("old decision replayed")}
 if e=agentdb.NewManager().WithAuthorization(scope,target,req.Selected,func()error{return nil});e==nil{t.Fatal("restart restored historical approval")}
}

func TestDatabasePermissionDenialWithoutLiveProfile(t *testing.T) {
 m,r:=databaseJournalFixture(t)
 r.History[0].Name=agentdb.PermissionTool
 r.History[0].Arguments=`{"profile_id":"db","database":"main","reason":"fixture","tables":[{"table":"items","operations":["insert"]}]}`
 m.runs[r.Spec.RunID]=r
 if err:=m.saveLocked(r);err!=nil{t.Fatal(err)}
 grants:=agentdb.NewManager()
 scope:=agentdb.Scope{Owner:"local",Workspace:"/fixture",ProjectID:"project",ConversationID:r.Spec.ConversationID}
 target:=agentdb.Target{ProfileID:"db",Database:"main"}
 req:=DatabasePermissionDecision{AttemptID:r.Spec.AttemptID,InputSnapshotID:r.Spec.ContextSnapshotID,CallID:"write",ArgumentsSHA256:agentchat.BodyDigest([]byte(r.History[0].Arguments)),Revision:7}
 req.OwnerReason="Read-only SELECT only; no writes."
 result,err:=DatabasePermissionResult(r,nil,req.OwnerReason)
 if err!=nil{t.Fatal(err)}
 wrong:=req;wrong.AttemptID="stale"
 if _,err=m.ContinueWithDatabasePermissionDecision(r.Spec.RunID,"next",wrong,grants,scope,target);err==nil{t.Fatal("stale denial accepted")}
 updated,err:=m.ContinueWithDatabasePermissionDecision(r.Spec.RunID,"next",req,grants,scope,target)
 if err!=nil||updated.Status!=Queued{t.Fatal(updated.Status,err)}
 durable,err:=readRunRecord(m.file(r.Spec.RunID))
 if err!=nil||durable.History[len(durable.History)-1]!=result{t.Fatal("denial not persisted",err)}
 if len(grants.List(scope))!=0{t.Fatal("denial installed grant")}
 if _,err=m.ContinueWithDatabasePermissionDecision(r.Spec.RunID,"next",req,grants,scope,target);err==nil{t.Fatal("denial replayed")}
}

func TestDatabasePermissionInterruptedRequiresNewChallenge(t *testing.T){
 m,r:=databaseJournalFixture(t)
 r.History[0].Name=agentdb.PermissionTool
 r.History[0].Arguments=`{"profile_id":"db","database":"main","reason":"fixture","tables":[{"table":"items","operations":["insert"]}]}`
 r.Status=Interrupted;m.epoch="new";m.waiting=map[string]chan struct{}{};m.scheduled=map[string]bool{};m.queue=make(chan string,1)
 m.runs[r.Spec.RunID]=r;if e:=m.saveLocked(r);e!=nil{t.Fatal(e)}
 scope:=agentdb.Scope{Owner:"local",Workspace:"/fixture",ProjectID:"project",ConversationID:r.Spec.ConversationID}
 target:=agentdb.Target{ProfileID:"db",Database:"main",Fingerprint:"fixture"}
 permission,e:=agentdb.ParsePermission(r.History[0].Arguments);if e!=nil{t.Fatal(e)}
 key:=DatabasePermissionChallengeKey(r,"write")
 old,e:=agentdb.NewManager().BeginAtRevision(scope,target,key,permission,7);if e!=nil{t.Fatal(e)}
 grants:=agentdb.NewManager()
 req:=DatabasePermissionDecision{AttemptID:r.Spec.AttemptID,InputSnapshotID:r.Spec.ContextSnapshotID,CallID:"write",ArgumentsSHA256:agentchat.BodyDigest([]byte(r.History[0].Arguments)),Challenge:old.ID,Revision:7,Selected:[]agentdb.Choice{{Table:"items",Operation:agentdb.Insert}}}
 if _,e=m.retry(r.Spec.RunID,true);e==nil{t.Fatal("generic retry allowed pending approval")}
 if _,e=m.ContinueWithDatabasePermissionDecision(r.Spec.RunID,"next",req,grants,scope,target);e==nil{t.Fatal("old challenge approved")}
 pending,e:=grants.BeginAtRevision(scope,target,key,permission,7);if e!=nil{t.Fatal(e)}
 req.Challenge=pending.ID
 updated,e:=m.ContinueWithDatabasePermissionDecision(r.Spec.RunID,"next",req,grants,scope,target)
 if e!=nil||updated.Status!=Queued||len(grants.List(scope))!=1{t.Fatal(updated.Status,e)}
 select{case <-m.queue:default:t.Fatal("missing recovery queue admission")}
}

func TestDatabasePermissionStoppedCannotInstallGrant(t *testing.T){
 m,r:=databaseJournalFixture(t)
 r.History[0].Name=agentdb.PermissionTool
 r.History[0].Arguments=`{"profile_id":"db","database":"main","reason":"fixture","tables":[{"table":"items","operations":["insert"]}]}`
 grants:=agentdb.NewManager()
 scope:=agentdb.Scope{Owner:"local",Workspace:"/fixture",ProjectID:"project",ConversationID:r.Spec.ConversationID}
 target:=agentdb.Target{ProfileID:"db",Database:"main",Fingerprint:"fixture"}
 permission,e:=agentdb.ParsePermission(r.History[0].Arguments);if e!=nil{t.Fatal(e)}
 pending,e:=grants.BeginAtRevision(scope,target,DatabasePermissionChallengeKey(r,"write"),permission,7);if e!=nil{t.Fatal(e)}
 r.Status=Stopped;m.runs[r.Spec.RunID]=r;if e=m.saveLocked(r);e!=nil{t.Fatal(e)}
 req:=DatabasePermissionDecision{AttemptID:r.Spec.AttemptID,InputSnapshotID:r.Spec.ContextSnapshotID,CallID:"write",ArgumentsSHA256:agentchat.BodyDigest([]byte(r.History[0].Arguments)),Challenge:pending.ID,Revision:7,Selected:[]agentdb.Choice{{Table:"items",Operation:agentdb.Insert}}}
 if _,e=m.ContinueWithDatabasePermissionDecision(r.Spec.RunID,"next",req,grants,scope,target);e==nil||len(grants.List(scope))!=0{t.Fatal("stopped approval installed grant")}
}
