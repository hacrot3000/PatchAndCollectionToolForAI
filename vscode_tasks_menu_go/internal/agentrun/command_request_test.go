package agentrun

import (
 "encoding/json"
 "errors"
 "os"
 "path/filepath"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/commandrequest"
)

func runCommandFixture(t *testing.T)(*Manager,Record,CommandReviewBinding,commandrequest.Scope){
 t.Helper()
 m,r:=databaseJournalFixture(t)
 r.History[0].Name=commandrequest.ToolName
 r.History[0].Arguments=`{"title":"Review","reason":"Fixture","blocks":[{"id":"one","title":"Inspect","target":{"type":"local"},"shell":"sh","script":"printf 'fixture\\n'","timeout_seconds":10,"capture":{"mode":"full"}}]}`
 m.runs[r.Spec.RunID]=r
 if err:=m.saveLocked(r);err!=nil{t.Fatal(err)}
 b,err:=CommandRequestBinding(r);if err!=nil{t.Fatal(err)}
 s:=commandrequest.Scope{Owner:"local",ProjectID:"project",Workspace:"/fixture",Generation:"fixture-generation",SessionID:r.Spec.ConversationID,CallID:b.CallID,TargetRevision:"local",RunID:b.RunID,AttemptID:b.AttemptID,SnapshotID:b.SnapshotID}
 return m,r,b,s
}
func TestRunCommandRequestSealedContinuation(t *testing.T){
 m,r,b,s:=runCommandFixture(t)
 j,err:=m.InitRunCommandRequest(b,[]commandrequest.Scope{s});if err!=nil{t.Fatal(err)}
 wrong:=b;wrong.AttemptID="other"
 if _,err=m.InitRunCommandRequest(wrong,[]commandrequest.Scope{s});err==nil{t.Fatal("stale attempt created a journal")}
 if _,err=m.ReadRunCommandResult(b,"anything");err==nil{t.Fatal("unsealed result exposed")}
 j,err=m.MutateRunCommandRequest(b,j.Ledger.Revision,func(l *commandrequest.Ledger)([]byte,error){return nil,l.Reject("one",s,l.Revision,"not needed",time.Now())})
 if err!=nil{t.Fatal(err)}
 p,err:=j.Ledger.Preview("owner");if err!=nil{t.Fatal(err)}
 raw,d,err:=commandrequest.SubmissionBytes(p);if err!=nil{t.Fatal(err)}
 fabricated:=agentchat.HistoryItem{Type:"function_call_output",CallID:b.CallID,Content:string(raw),OriginRunID:b.RunID,ProviderID:r.Spec.ProviderID,ModelID:r.Spec.ModelID,ParentTurnID:r.Spec.ParentTurnID}
 if _,err=m.ContinueWithToolResults(b.RunID,[]agentchat.HistoryItem{fabricated},"next");!errors.Is(err,ErrCommandReview){t.Fatal("generic result accepted",err)}
 j,err=m.MutateRunCommandRequest(b,j.Ledger.Revision,func(l *commandrequest.Ledger)([]byte,error){return l.SealSubmission(s,l.Revision,"owner",d)})
 if err!=nil{t.Fatal(err)}
 if _,err=m.ContinueWithToolResults(b.RunID,[]agentchat.HistoryItem{fabricated},"next");!errors.Is(err,ErrCommandReview){t.Fatal("generic sealed result accepted",err)}
 if _,err=m.ContinueWithCommandRequestResult(b,"wrong","next",nil);err==nil{t.Fatal("wrong digest admitted")}
 result,err:=m.ReadRunCommandResult(b,d);if err!=nil||result!=fabricated{t.Fatal("wrong sealed result",err)}
 updated,err:=m.ContinueWithCommandRequestResult(b,d,"next",nil)
 if err!=nil||updated.Status!=Queued{t.Fatal(updated.Status,err)}
 disk,err:=readRunRecord(m.file(b.RunID));if err!=nil||disk.History[len(disk.History)-1]!=result{t.Fatal("sealed result not durable",err)}
 if _,err=m.ContinueWithCommandRequestResult(b,d,"next",nil);err==nil{t.Fatal("duplicate continuation")}
 path,err:=m.commandJournalPath(b);if err!=nil{t.Fatal(err)}
 if _,err=os.Stat(path);!errors.Is(err,os.ErrNotExist){t.Fatal("admitted raw journal not cleaned",err)}
}

func TestRunCommandRequestInterruptedNeverReplays(t *testing.T){
 m,r,b,s:=runCommandFixture(t)
 j,err:=m.InitRunCommandRequest(b,[]commandrequest.Scope{s});if err!=nil{t.Fatal(err)}
 d,_:=commandrequest.ApprovalDigest(s,j.Ledger.Entries[0].Block)
 j,err=m.MutateRunCommandRequest(b,j.Ledger.Revision,func(l *commandrequest.Ledger)([]byte,error){
  _,e:=l.Begin("one",s,l.Revision,d,time.Now());return nil,e
 })
 if err!=nil{t.Fatal(err)}
 r.Status=Interrupted
 m.epoch="restarted";m.waiting=map[string]chan struct{}{};m.scheduled=map[string]bool{};m.queue=make(chan string,1)
 m.runs[b.RunID]=r;if err=m.saveLocked(r);err!=nil{t.Fatal(err)}
 if _,err=m.retry(b.RunID,true);!errors.Is(err,ErrCommandReview){t.Fatal("generic retry accepted",err)}
 j,err=m.InitRunCommandRequest(b,[]commandrequest.Scope{s})
 if err!=nil||j.Ledger.Entries[0].Status!=commandrequest.Running{t.Fatal("intent lost on restart",err)}
 j,err=m.MutateRunCommandRequest(b,j.Ledger.Revision,func(l *commandrequest.Ledger)([]byte,error){
  if !l.Recover(time.Now()){return nil,errors.New("missing recovery intent")};return nil,nil
 })
 if err!=nil||j.Ledger.Entries[0].Status!=commandrequest.Unknown{t.Fatal("unknown outcome not preserved",err)}
 if _,err=m.MutateRunCommandRequest(b,j.Ledger.Revision,func(l *commandrequest.Ledger)([]byte,error){
  _,e:=l.Begin("one",s,l.Revision,d,time.Now());return nil,e
 });err==nil{t.Fatal("unknown execution replayed")}
 if _,err=j.Ledger.Preview("");err==nil{t.Fatal("unacknowledged result accepted")}
 j,err=m.MutateRunCommandRequest(b,j.Ledger.Revision,func(l *commandrequest.Ledger)([]byte,error){return nil,l.AcknowledgeUnknown("one",s,l.Revision,"checked manually")})
 if err!=nil{t.Fatal(err)}
 p,err:=j.Ledger.Preview("");if err!=nil{t.Fatal(err)}
 _,digest,err:=commandrequest.SubmissionBytes(p);if err!=nil{t.Fatal(err)}
 _,err=m.MutateRunCommandRequest(b,j.Ledger.Revision,func(l *commandrequest.Ledger)([]byte,error){return l.SealSubmission(s,l.Revision,"",digest)})
 if err!=nil{t.Fatal(err)}
 out,err:=m.ReadRunCommandResult(b,digest);if err!=nil{t.Fatal(err)}
 var submitted commandrequest.Submission
 if json.Unmarshal([]byte(out.Content),&submitted)!=nil||submitted.Results[0].Status!=commandrequest.Unknown||submitted.Results[0].ExecutedScript!=""{t.Fatal("invalid unknown receipt")}
 if _,err=m.ContinueWithCommandRequestResult(b,digest,"next",nil);err!=nil{t.Fatal(err)}
}


func TestRunCommandRequestActualWireProof(t *testing.T){
 _,r,b,_:=runCommandFixture(t)
 if RunCommandRequestAdvertised(r){t.Fatal("bare history is not advertisement")}
 c,_:=PendingCommandRequest(r)
 payload,_:=json.Marshal(map[string]any{"call_id":c.CallID,"name":c.Name,"arguments":c.Arguments,"command_request_advertised":true})
 event:=Event{RunID:b.RunID,AttemptID:b.AttemptID,ProviderID:r.Spec.ProviderID,Type:agentchat.RunEventToolCall,Payload:payload}
 r.Events=[]Event{event}
 if !RunCommandRequestAdvertised(r){t.Fatal("exact final event refused")}
 r.Events[0].AttemptID="old"
 if RunCommandRequestAdvertised(r){t.Fatal("stale attempt accepted")}
 r.Events[0]=event
 r.Events=append(r.Events,event)
 if RunCommandRequestAdvertised(r){t.Fatal("ambiguous repeated proof accepted")}
}


func TestRunCommandRequestReclaimOnlyCanonicalAdmission(t *testing.T){
 m,r,b,s:=runCommandFixture(t)
 j,err:=m.InitRunCommandRequest(b,[]commandrequest.Scope{s});if err!=nil{t.Fatal(err)}
 path,err:=m.commandJournalPath(b);if err!=nil{t.Fatal(err)}
 if m.reclaimRunCommandJournal(b){t.Fatal("pending journal reclaimed")}
 j,err=m.MutateRunCommandRequest(b,j.Ledger.Revision,func(l *commandrequest.Ledger)([]byte,error){return nil,l.Reject("one",s,l.Revision,"not needed",time.Now())})
 if err!=nil{t.Fatal(err)}
 p,err:=j.Ledger.Preview("");if err!=nil{t.Fatal(err)}
 _,d,err:=commandrequest.SubmissionBytes(p);if err!=nil{t.Fatal(err)}
 j,err=m.MutateRunCommandRequest(b,j.Ledger.Revision,func(l *commandrequest.Ledger)([]byte,error){return l.SealSubmission(s,l.Revision,"",d)})
 if err!=nil{t.Fatal(err)}
 if m.reclaimRunCommandJournal(b){t.Fatal("sealed but unadmitted evidence reclaimed")}
 result,err:=m.ReadRunCommandResult(b,d);if err!=nil{t.Fatal(err)}
 next,err:=m.ContinueWithCommandRequestResult(b,d,"next",nil);if err!=nil{t.Fatal(err)}
 // Model a crash after the canonical record was fsynced but before unlink.
 if err=writeCommandJournal(path,j);err!=nil{t.Fatal(err)}
 bad:=next;bad.History=append([]agentchat.HistoryItem(nil),next.History...)
 bad.History[len(bad.History)-1].Content="different"
 if admittedRunCommandJournal(j,bad){t.Fatal("mismatched output reclaimed")}
 bad=next;bad.Events=nil
 if admittedRunCommandJournal(j,bad){t.Fatal("missing continuation event accepted")}
 if !admittedRunCommandJournal(j,next)||next.History[len(next.History)-1]!=result{t.Fatal("exact canonical admission not recognized")}
 count,err:=m.reclaimRunCommandJournalsLocked(filepath.Dir(path))
 if err!=nil||count!=0{t.Fatal("crash sidecar retained",count,err)}
 if _,err=os.Stat(path);!errors.Is(err,os.ErrNotExist){t.Fatal("raw sidecar remains",err)}
 // A subsequent cleanup must not need provider or worker activity.
 if _,err=m.ReadRunCommandResult(b,d);err==nil{t.Fatal("retired review reused")}
 _=r
}

func TestRunCommandRequestQueueFullKeepsCanonicalReceipt(t *testing.T){
 m,r,b,s:=runCommandFixture(t)
 j,err:=m.InitRunCommandRequest(b,[]commandrequest.Scope{s});if err!=nil{t.Fatal(err)}
 j,err=m.MutateRunCommandRequest(b,j.Ledger.Revision,func(l *commandrequest.Ledger)([]byte,error){return nil,l.Reject("one",s,l.Revision,"not needed",time.Now())})
 if err!=nil{t.Fatal(err)}
 p,err:=j.Ledger.Preview("");if err!=nil{t.Fatal(err)}
 _,d,err:=commandrequest.SubmissionBytes(p);if err!=nil{t.Fatal(err)}
 j,err=m.MutateRunCommandRequest(b,j.Ledger.Revision,func(l *commandrequest.Ledger)([]byte,error){return l.SealSubmission(s,l.Revision,"",d)})
 if err!=nil{t.Fatal(err)}
 r.Status=Interrupted
 m.waiting=map[string]chan struct{}{};m.scheduled=map[string]bool{}
 m.queue=make(chan string,1);m.queue<-"another-run"
 m.runs[b.RunID]=r;if err=m.saveLocked(r);err!=nil{t.Fatal(err)}
 next,err:=m.ContinueWithCommandRequestResult(b,d,"next",nil)
 if err==nil||next.Status!=Queued{t.Fatal("expected persisted queue-full result",next.Status,err)}
 disk,err:=readRunRecord(m.file(b.RunID))
 if err!=nil||!admittedRunCommandJournal(j,disk){t.Fatal("queue-full lost canonical receipt",err)}
 path,err:=m.commandJournalPath(b);if err!=nil{t.Fatal(err)}
 if _,err=os.Stat(path);!errors.Is(err,os.ErrNotExist){t.Fatal("queue-full retained raw journal",err)}
 if _,err=m.ContinueWithCommandRequestResult(b,d,"next",nil);err==nil{t.Fatal("duplicate Send accepted")}
}
