package agentrun

import (
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"
 "reflect"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/commandrequest"
)

// A run proposal belongs to precisely one provider attempt and immutable
// input snapshot. Owner authorization and workspace/profile resolution are
// separate obligations of the server adapter.
type CommandReviewBinding struct {
 RunID string `json:"run_id"`
 AttemptID string `json:"attempt_id"`
 SnapshotID string `json:"snapshot_id"`
 ConversationID string `json:"conversation_id"`
 CallID string `json:"call_id"`
 ArgumentsSHA256 string `json:"arguments_sha256"`
}
var ErrCommandReview=errors.New("run command request requires exact owner review and sealed result")

func PendingCommandRequest(run Record)(agentchat.HistoryItem,bool){
 pending:=map[string]agentchat.HistoryItem{}
 seen:=map[string]bool{}
 for _,it:=range run.History{
  switch it.Type{
  case "function_call":
   if it.CallID==""||seen[it.CallID]{return agentchat.HistoryItem{},false}
   seen[it.CallID]=true
   pending[it.CallID]=it
  case "function_call_output":
   if _,ok:=pending[it.CallID];!ok{return agentchat.HistoryItem{},false}
   delete(pending,it.CallID)
  }
 }
 if len(pending)!=1{return agentchat.HistoryItem{},false}
 for _,c:=range pending{
  if c.Name==commandrequest.ToolName&&c.OriginRunID==run.Spec.RunID&&c.ProviderID==run.Spec.ProviderID&&c.ModelID==run.Spec.ModelID&&c.ParentTurnID==run.Spec.ParentTurnID{
   if _,err:=commandrequest.Parse(c.Arguments);err==nil{return c,true}
  }
 }
 return agentchat.HistoryItem{},false
}

func CommandRequestBinding(run Record)(CommandReviewBinding,error){
 c,ok:=PendingCommandRequest(run)
 if !ok||(run.Status!=WaitingTool&&run.Status!=Interrupted){return CommandReviewBinding{},ErrCommandReview}
 return CommandReviewBinding{run.Spec.RunID,run.Spec.AttemptID,run.Spec.ContextSnapshotID,run.Spec.ConversationID,c.CallID,agentchat.BodyDigest([]byte(c.Arguments))},nil
}

// Block generic retry even if the malformed tool cannot be displayed as a
// valid review. Unsupported tool denial may be handled without execution.
func hasPendingCommandRequest(run Record)bool{
 pending:=map[string]bool{}
 for _,it:=range run.History{
  if it.Type=="function_call"&&it.Name==commandrequest.ToolName{pending[it.CallID]=true}
  if it.Type=="function_call_output"{delete(pending,it.CallID)}
 }
 return len(pending)!=0
}

type CommandRequestJournal struct{
 Binding CommandReviewBinding `json:"binding"`
 Ledger commandrequest.Ledger `json:"ledger"`
 SealedResult json.RawMessage `json:"sealed_result,omitempty"`
}
const maxRunCommandJournalBytes=48<<20

func commandJournalValid(j CommandRequestJournal,run Record)bool{
 b,err:=CommandRequestBinding(run)
 if err!=nil||j.Binding!=b{return false}
 c,_:=PendingCommandRequest(run)
 req,err:=commandrequest.Parse(c.Arguments)
 l:=j.Ledger
 if err!=nil||l.Revision==0||l.Title!=req.Title||l.Reason!=req.Reason||len(l.Entries)!=len(req.Blocks){return false}
 for i,e:=range l.Entries{
  if e.Original!=req.Blocks[i]||e.Block.ID!=e.Original.ID||e.Block.Target!=e.Original.Target||e.Block.Validate()!=nil||e.Scope.Validate()!=nil||e.Scope.SessionID!=b.ConversationID||e.Scope.CallID!=b.CallID||e.Scope.RunID!=b.RunID||e.Scope.AttemptID!=b.AttemptID||e.Scope.SnapshotID!=b.SnapshotID{return false}
  if i>0{
   a,z:=l.Entries[0].Scope,e.Scope
   a.TargetRevision="";a.TargetLabel="";z.TargetRevision="";z.TargetLabel=""
   if a!=z{return false}
  }
  if e.Archive!=nil&&e.Archive.Validate()!=nil{return false}
  switch e.Status{
  case commandrequest.Pending,commandrequest.Rejected:
   if e.ApprovalDigest!=""||!e.StartedAt.IsZero(){return false}
  case commandrequest.Running,commandrequest.Success,commandrequest.Failed,commandrequest.Unknown,commandrequest.Cancelled,commandrequest.NotStarted:
   d,err:=commandrequest.ApprovalDigest(e.Scope,e.Block)
   if err!=nil||d!=e.ApprovalDigest||e.StartedAt.IsZero(){return false}
  default:return false
  }
 }
 if l.SubmissionDigest==""{return len(j.SealedResult)==0}
 if len(j.SealedResult)==0||agentchat.BodyDigest(j.SealedResult)!=l.SubmissionDigest{return false}
 var p commandrequest.Submission
 if json.Unmarshal(j.SealedResult,&p)!=nil||!commandrequest.ValidSubmission(req,p){return false}
 v,err:=l.Preview(p.UserNote);if err!=nil{return false}
 raw,_,err:=commandrequest.SubmissionBytes(v)
 return err==nil&&string(raw)==string(j.SealedResult)
}

func(m *Manager) commandJournalDir()(string,error){
 dir:=filepath.Join(m.dir,"command-requests")
 if err:=os.MkdirAll(dir,0700);err!=nil{return "",err}
 st,err:=os.Lstat(dir)
 if err!=nil||!st.IsDir()||st.Mode()&os.ModeSymlink!=0||st.Mode().Perm()&0077!=0{return "",ErrCommandReview}
 return dir,nil
}
func(m *Manager) commandJournalPath(b CommandReviewBinding)(string,error){
 dir,err:=m.commandJournalDir()
 if err!=nil{return "",err}
 raw,_:=json.Marshal(b)
 return filepath.Join(dir,agentchat.BodyDigest(raw)+".json"),nil
}
func readCommandJournal(path string)(CommandRequestJournal,error){
 var j CommandRequestJournal
 st,err:=os.Lstat(path)
 if err!=nil{return j,err}
 if !st.Mode().IsRegular()||st.Mode().Perm()&0077!=0||st.Size()>maxRunCommandJournalBytes{return j,ErrCommandReview}
 f,err:=os.Open(path);if err!=nil{return j,err};defer f.Close()
 d:=json.NewDecoder(io.LimitReader(f,maxRunCommandJournalBytes+1));d.DisallowUnknownFields()
 if err=d.Decode(&j);err!=nil{return j,err}
 var extra any
 if d.Decode(&extra)!=io.EOF{return j,ErrCommandReview}
 return j,nil
}
func writeCommandJournal(path string,j CommandRequestJournal)error{
 body,err:=json.Marshal(j);if err!=nil{return err}
 if len(body)>maxRunCommandJournalBytes{return ErrCommandReview}
 dir:=filepath.Dir(path)
 f,err:=os.CreateTemp(dir,".cer-*.tmp");if err!=nil{return err}
 defer os.Remove(f.Name());defer f.Close()
 if err=f.Chmod(0600);err!=nil{return err}
 if _,err=f.Write(body);err!=nil{return err}
 if err=f.Sync();err!=nil{return err}
 if err=f.Close();err!=nil{return err}
 if err=os.Rename(f.Name(),path);err!=nil{return err}
 return syncRunDir(dir)
}

// Caller holds the OS run fence and manager mutex. Verify durable record,
// not only a stale in-memory view left by another manager/process.
func(m *Manager) commandRunLocked(b CommandReviewBinding)(Record,error){
 r,ok:=m.runs[b.RunID]
 if !ok{return Record{},ErrCommandReview}
 actual,err:=CommandRequestBinding(r)
 if err!=nil||actual!=b{return Record{},ErrCommandReview}
 disk,err:=readRunRecord(m.file(b.RunID))
 if err!=nil||disk.Status!=r.Status||disk.WorkerEpoch!=r.WorkerEpoch||!reflect.DeepEqual(disk.History,r.History){return Record{},ErrCommandReview}
 if actual,err=CommandRequestBinding(disk);err!=nil||actual!=b{return Record{},ErrCommandReview}
 if r.Status==WaitingTool&&(r.WorkerEpoch!=m.epoch||m.waiting[b.RunID]==nil){return Record{},ErrCommandReview}
 if r.Status==Interrupted&&(m.scheduled[b.RunID]||m.waiting[b.RunID]!=nil){return Record{},ErrCommandReview}
 return r,nil
}

// InitRunCommandRequest never spawns. The authenticated server must resolve
// the scopes from the exact run input and owner permission before calling.
func(m *Manager) InitRunCommandRequest(b CommandReviewBinding,scopes []commandrequest.Scope)(CommandRequestJournal,error){
 release,err:=AcquireRunFence(m.dir,b.RunID);if err!=nil{return CommandRequestJournal{},err};defer release()
 m.mu.Lock();defer m.mu.Unlock()
 r,err:=m.commandRunLocked(b);if err!=nil{return CommandRequestJournal{},err}
 path,err:=m.commandJournalPath(b);if err!=nil{return CommandRequestJournal{},err}
 j,err:=readCommandJournal(path)
 if err==nil{
  if !commandJournalValid(j,r){return CommandRequestJournal{},ErrCommandReview}
  return j,nil
 }
 if !errors.Is(err,os.ErrNotExist){return CommandRequestJournal{},err}
 // Serialize new journals across manager processes. Never remove the
 // durable run fence inode. Reclamation is limited to exact admitted
 // evidence, not age or an unverified terminal status.
 quota,err:=AcquireRunFence(filepath.Dir(path),"cer-journal-capacity")
 if err!=nil{return CommandRequestJournal{},err};defer quota()
 count,err:=m.reclaimRunCommandJournalsLocked(filepath.Dir(path))
 if err!=nil{return CommandRequestJournal{},err}
 if count>=12{return CommandRequestJournal{},errors.New("run command journal quota reached")}
 c,_:=PendingCommandRequest(r)
 req,err:=commandrequest.Parse(c.Arguments);if err!=nil{return CommandRequestJournal{},err}
 l,err:=commandrequest.NewLedger(req,scopes);if err!=nil{return CommandRequestJournal{},err}
 j=CommandRequestJournal{Binding:b,Ledger:*l}
 if !commandJournalValid(j,r){return CommandRequestJournal{},ErrCommandReview}
 if err=writeCommandJournal(path,j);err!=nil{return CommandRequestJournal{},err}
 return j,nil
}

// Mutate is an internal pure state transition, never a shell invocation or
// provider request. A durable Begin receipt is required before spawning.
func(m *Manager) MutateRunCommandRequest(b CommandReviewBinding,revision uint64,mutate func(*commandrequest.Ledger)([]byte,error))(CommandRequestJournal,error){
 release,err:=AcquireRunFence(m.dir,b.RunID);if err!=nil{return CommandRequestJournal{},err};defer release()
 m.mu.Lock();defer m.mu.Unlock()
 r,err:=m.commandRunLocked(b);if err!=nil{return CommandRequestJournal{},err}
 path,err:=m.commandJournalPath(b);if err!=nil{return CommandRequestJournal{},err}
 j,err:=readCommandJournal(path)
 if err!=nil||!commandJournalValid(j,r)||j.Ledger.Revision!=revision||j.Ledger.SubmissionDigest!=""{return CommandRequestJournal{},ErrCommandReview}
 scopes:=make([]commandrequest.Scope,len(j.Ledger.Entries))
 for i,e:=range j.Ledger.Entries{scopes[i]=e.Scope}
 payload,err:=mutate(&j.Ledger);if err!=nil{return CommandRequestJournal{},err}
 if j.Ledger.Revision!=revision+1||len(scopes)!=len(j.Ledger.Entries){return CommandRequestJournal{},ErrCommandReview}
 for i,e:=range j.Ledger.Entries{if e.Scope!=scopes[i]{return CommandRequestJournal{},ErrCommandReview}}
 if len(payload)>0{j.SealedResult=append(json.RawMessage(nil),payload...)}
 if !commandJournalValid(j,r){return CommandRequestJournal{},ErrCommandReview}
 if err=writeCommandJournal(path,j);err!=nil{return CommandRequestJournal{},err}
 return j,nil
}


type commandContinuationDecision struct{
 Binding CommandReviewBinding
 Digest string
}

// ReadRunCommandResult returns only the exact sealed output. The server
// must independently authorize owner egress, create a successor snapshot
// with this item and call the dedicated continuation method.
func(m *Manager) ReadRunCommandResult(b CommandReviewBinding,digest string)(agentchat.HistoryItem,error){
 release,err:=AcquireRunFence(m.dir,b.RunID);if err!=nil{return agentchat.HistoryItem{},err};defer release()
 m.mu.Lock();defer m.mu.Unlock()
 r,err:=m.commandRunLocked(b);if err!=nil{return agentchat.HistoryItem{},err}
 return m.commandResultLocked(r,b,digest)
}
func(m *Manager) commandResultLocked(r Record,b CommandReviewBinding,digest string)(agentchat.HistoryItem,error){
 path,err:=m.commandJournalPath(b);if err!=nil{return agentchat.HistoryItem{},err}
 j,err:=readCommandJournal(path)
 if err!=nil||!commandJournalValid(j,r)||digest==""||j.Ledger.SubmissionDigest!=digest{return agentchat.HistoryItem{},ErrCommandReview}
 return agentchat.HistoryItem{Type:"function_call_output",CallID:b.CallID,Content:string(j.SealedResult),OriginRunID:b.RunID,ProviderID:r.Spec.ProviderID,ModelID:r.Spec.ModelID,ParentTurnID:r.Spec.ParentTurnID},nil
}

// Only the dedicated owner route may invoke this admission. An authenticated
// admission object is still required by a shared manager, independently of
// the result digest. Neither this method nor a retry launches a command.
func(m *Manager) ContinueWithCommandRequestResult(b CommandReviewBinding,digest,snapshotID string,admission any)(Record,error){
 release,err:=AcquireRunFence(m.dir,b.RunID);if err!=nil{return Record{},err};defer release()
 m.mu.Lock()
 r,err:=m.commandRunLocked(b)
 var result agentchat.HistoryItem
 if err==nil{result,err=m.commandResultLocked(r,b,digest)}
 m.mu.Unlock()
 if err!=nil{return Record{},err}
 next,err:=m.continueWithToolResultsCommandAdmission(b.RunID,[]agentchat.HistoryItem{result},snapshotID,"",nil,admission,&commandContinuationDecision{b,digest})
 // Even a queue-full error can follow a durable canonical admission.
 // Verify disk before removing the private journal; never launch again.
 if err!=nil{
  if next.Spec.RunID==b.RunID{_ = m.reclaimRunCommandJournal(b)}
  return next,err
 }
 // Exact result now belongs to the durable run record. Raw unsubmitted
 // console and masks need not remain in the private sidecar.
 if path,e:=m.commandJournalPath(b);e==nil{
  if os.Remove(path)==nil{_ = syncRunDir(filepath.Dir(path))}
 }
 return next,nil
}

func(m *Manager) guardRunCommandContinuationLocked(r Record,results []agentchat.HistoryItem,decision *commandContinuationDecision,expectedAttempt string)error{
 if decision!=nil{
  live,err:=m.commandRunLocked(decision.Binding)
  if err!=nil||live.Spec.RunID!=r.Spec.RunID||len(results)!=1{return ErrCommandReview}
  expected,err:=m.commandResultLocked(live,decision.Binding,decision.Digest)
  if err!=nil||expected!=results[0]{return ErrCommandReview}
  return nil
 }
 if !hasPendingCommandRequest(r){return nil}
 // Only the existing live unsupported-tool resolver can report a refusal
 // for an unadvertised/mixed call, and only before a review ledger exists.
 if expectedAttempt==""||expectedAttempt!=r.Spec.AttemptID{return ErrCommandReview}
 if b,err:=CommandRequestBinding(r);err==nil{
  p,err:=m.commandJournalPath(b);if err!=nil{return err}
  if _,err=os.Lstat(p);!errors.Is(err,os.ErrNotExist){return ErrCommandReview}
 }
 pending:=map[string]bool{}
 for _,h:=range r.History{
  if h.Type=="function_call"&&h.Name==commandrequest.ToolName{pending[h.CallID]=true}
  if h.Type=="function_call_output"{delete(pending,h.CallID)}
 }
 for _,result:=range results{
  if !pending[result.CallID]{continue}
  var refusal struct{
   Status string `json:"status"`
   Reason string `json:"reason_code"`
   Queued *bool `json:"patch_queued"`
   Executed *bool `json:"patch_executed"`
  }
  if json.Unmarshal([]byte(result.Content),&refusal)!=nil||refusal.Status!="REJECTED"||
   (refusal.Reason!="UNSUPPORTED_TOOL"&&refusal.Reason!="MULTIPLE_TOOL_CALLS")||
   refusal.Queued==nil||*refusal.Queued||refusal.Executed==nil||*refusal.Executed{return ErrCommandReview}
  delete(pending,result.CallID)
 }
 if len(pending)!=0{return ErrCommandReview}
 return nil
}

// A provider Stop is not a CER cancellation signal. Do not remove the
// waiting state required to durably finish an already reviewed request.
func(m *Manager) hasRunCommandJournal(r Record)bool{
 b,err:=CommandRequestBinding(r);if err!=nil{return false}
 path,err:=m.commandJournalPath(b);if err!=nil{return true}
 _,err=os.Lstat(path)
 return !errors.Is(err,os.ErrNotExist)
}


// RunCommandRequestAdvertised is durable evidence generated only by the
// configured provider adapter after a successful complete response. A
// streamed fragment or bare function_call history is not sufficient.
func RunCommandRequestAdvertised(run Record)bool{
 c,ok:=PendingCommandRequest(run);if !ok{return false}
 count:=0
 for _,event:=range run.Events{
  if event.Type!=agentchat.RunEventToolCall||event.RunID!=run.Spec.RunID||event.AttemptID!=run.Spec.AttemptID||event.ProviderID!=run.Spec.ProviderID{continue}
  var proof struct{
   agentchat.FunctionCall
   Advertised bool `json:"command_request_advertised"`
   TextEnvelope string `json:"command_request_text_envelope"`
  }
  if json.Unmarshal(event.Payload,&proof)!=nil||proof.CallID!=c.CallID{continue}
  if !proof.Advertised||proof.Name!=c.Name||proof.Arguments!=c.Arguments{return false}
  if strings.HasPrefix(c.CallID,agentchat.RunCommandTextPrefix){
   p:=agentchat.RunCommandTextProposal{FunctionCall:proof.FunctionCall,CommandRequestAdvertised:proof.Advertised,TextEnvelope:proof.TextEnvelope}
   if !p.Valid(run.Spec){return false}
   matched:=false
   for i,h:=range run.History{if h==c&&i>0{before:=run.History[i-1];matched=before.Type=="assistant"&&before.Content==p.TextEnvelope&&before.OriginRunID==c.OriginRunID&&before.ProviderID==c.ProviderID&&before.ModelID==c.ModelID&&before.ParentTurnID==c.ParentTurnID}}
   if !matched{return false}
  }else if proof.TextEnvelope!=""{return false}
  count++
 }
 return count==1
}

// Read-only polling never creates or rebinds a ledger.
func(m *Manager) ReadRunCommandRequest(b CommandReviewBinding)(CommandRequestJournal,error){
 release,err:=AcquireRunFence(m.dir,b.RunID);if err!=nil{return CommandRequestJournal{},err};defer release()
 m.mu.Lock();defer m.mu.Unlock()
 r,err:=m.commandRunLocked(b);if err!=nil{return CommandRequestJournal{},err}
 path,err:=m.commandJournalPath(b);if err!=nil{return CommandRequestJournal{},err}
 j,err:=readCommandJournal(path);if err!=nil{return j,err}
 if !commandJournalValid(j,r){return CommandRequestJournal{},ErrCommandReview}
 return j,nil
}


// Verify the historical proposal and exact sealed result against the durable
// successor history. The old attempt and snapshot remain in the journal and
// are cross-checked against the matching continuation event.
func admittedRunCommandJournal(j CommandRequestJournal,r Record)bool{
 b:=j.Binding
 if r.Spec.RunID!=b.RunID||r.Spec.ConversationID!=b.ConversationID||
  r.Spec.AttemptID==b.AttemptID||r.Spec.ContextSnapshotID==b.SnapshotID||
  j.Ledger.SubmissionDigest==""||agentchat.BodyDigest(j.SealedResult)!=j.Ledger.SubmissionDigest{return false}
 call,output:=-1,-1
 for i,h:=range r.History{
  if h.CallID!=b.CallID{continue}
  if h.OriginRunID!=b.RunID||h.ProviderID!=r.Spec.ProviderID||h.ModelID!=r.Spec.ModelID||h.ParentTurnID!=r.Spec.ParentTurnID{return false}
  switch h.Type{
  case "function_call":
   if call>=0||h.Name!=commandrequest.ToolName||agentchat.BodyDigest([]byte(h.Arguments))!=b.ArgumentsSHA256{return false}
   call=i
  case "function_call_output":
   if output>=0||h.Content!=string(j.SealedResult){return false}
   output=i
  default:return false
  }
 }
 if call<0||output!=call+1{return false}
 count:=0
 for _,e:=range r.Events{
  if e.Type!=agentchat.RunEventToolResult||e.RunID!=b.RunID||e.AttemptID!=b.AttemptID||e.ProviderID!=r.Spec.ProviderID{continue}
  var p struct{CallID string `json:"call_id"`;Status string `json:"status"`}
  if json.Unmarshal(e.Payload,&p)==nil&&p.CallID==b.CallID&&p.Status=="reconciled"{count++}
 }
 if count!=1{return false}
 before:=r
 before.Spec.AttemptID=b.AttemptID;before.Spec.ContextSnapshotID=b.SnapshotID
 before.Status=WaitingTool;before.History=r.History[:output]
 return commandJournalValid(j,before)
}
func(m *Manager) reclaimRunCommandJournal(b CommandReviewBinding)bool{
 path,err:=m.commandJournalPath(b);if err!=nil{return false}
 j,err:=readCommandJournal(path);if err!=nil||j.Binding!=b{return false}
 if len(b.RunID)>64||b.RunID==""||b.RunID=="."||b.RunID==".."||strings.Trim(b.RunID,"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_.-")!=""{return false}
 disk,err:=readRunRecord(m.file(b.RunID));if err!=nil||!admittedRunCommandJournal(j,disk){return false}
 if syncRunDir(m.dir)!=nil{return false}
 if os.Remove(path)!=nil{return false}
 _=syncRunDir(filepath.Dir(path))
 return true
}
// Called with manager mutex and quota lease. Other run fences are nonblocking
// to avoid lock inversions. A busy or corrupt journal is retained, never evicted.
func(m *Manager) reclaimRunCommandJournalsLocked(dir string)(int,error){
 entries,err:=os.ReadDir(dir);if err!=nil{return 0,err}
 count:=0
 for _,entry:=range entries{
  if !strings.HasSuffix(entry.Name(),".json"){continue}
  count++
  j,err:=readCommandJournal(filepath.Join(dir,entry.Name()));if err!=nil{continue}
  b:=j.Binding
  expected,err:=m.commandJournalPath(b);if err!=nil||filepath.Base(expected)!=entry.Name()||j.Ledger.SubmissionDigest==""{continue}
  release,err:=AcquireRunFence(m.dir,b.RunID);if err!=nil{continue}
  if m.reclaimRunCommandJournal(b){count--}
  release()
 }
 return count,nil
}
