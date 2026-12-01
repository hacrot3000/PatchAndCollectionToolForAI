package agentrun

import (
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentdb"
)

// Independent, write-once sidecars survive run record rewrites, including
// interrupted manager recovery. Never delete an intent to enable a retry.
// They contain no credentials, grant tokens or raw SQL.
type databaseWriteIntent struct {
 RunID string `json:"run_id"`
 AttemptID string `json:"attempt_id"`
 SnapshotID string `json:"snapshot_id"`
 WorkerEpoch string `json:"worker_epoch"`
 CallID string `json:"call_id"`
 ArgumentsSHA256 string `json:"arguments_sha256"`
}
type databaseWriteReceipt struct {
 Intent databaseWriteIntent `json:"intent"`
 Output string `json:"output"`
}

var ErrDatabaseWriteReview = errors.New("database write requires exact durable receipt or explicit database-state reconciliation; do not replay")

func databaseWritePath(dir,runID,callID,suffix string)string{
 digest:=sha256.Sum256([]byte(runID+"\x00"+callID))
 return filepath.Join(dir,".database-write-"+hex.EncodeToString(digest[:])+"."+suffix)
}
func writeDatabaseSidecar(path string,value interface{})error{
 raw,err:=json.Marshal(value);if err!=nil{return err}
 if len(raw)>16<<10{return ErrDatabaseWriteReview}
 f,err:=os.OpenFile(path,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600)
 if err!=nil{return err}
 // Even an incomplete file is retained and blocks re-admission.
 if _,err=f.Write(raw);err==nil{err=f.Sync()}
 closeErr:=f.Close();if err==nil{err=closeErr}
 if err!=nil{return err}
 return syncRunDir(filepath.Dir(path))
}
func readDatabaseSidecar(path string,value interface{})(bool,error){
 info,err:=os.Lstat(path)
 if errors.Is(err,os.ErrNotExist){return false,nil}
 if err!=nil||!info.Mode().IsRegular()||info.Mode().Perm()&0077!=0||info.Size()>16<<10{return false,ErrDatabaseWriteReview}
 f,err:=os.Open(path);if err!=nil{return false,ErrDatabaseWriteReview};defer f.Close()
 actual,err:=f.Stat();if err!=nil||!os.SameFile(info,actual){return false,ErrDatabaseWriteReview}
 raw,err:=io.ReadAll(io.LimitReader(f,(16<<10)+1))
 if err!=nil||len(raw)>16<<10||json.Unmarshal(raw,value)!=nil{return false,ErrDatabaseWriteReview}
 return true,nil
}
func databaseOutputStatus(output string)string{
 var v struct{Status string `json:"status"`}
 if len(output)==0||len(output)>4096||json.Unmarshal([]byte(output),&v)!=nil{return ""}
 switch v.Status{case "PASS","REJECTED","UNKNOWN":return v.Status};return ""
}

// Exactly one unresolved canonical call, from this run and provider turn.
func databaseWriteCall(record Record,callID string)(agentchat.HistoryItem,bool){
 calls:=map[string]agentchat.HistoryItem{}
 seen:=map[string]bool{}
 for _,it:=range record.History{
  switch it.Type{
  case "function_call":
   if it.CallID==""||seen[it.CallID]{return agentchat.HistoryItem{},false}
   seen[it.CallID]=true;calls[it.CallID]=it
  case "function_call_output":
   if _,ok:=calls[it.CallID];!ok{return agentchat.HistoryItem{},false}
   delete(calls,it.CallID)
  }
 }
 c,ok:=calls[callID]
 return c,ok&&len(calls)==1&&c.Name==agentdb.ExecuteTool&&c.OriginRunID==record.Spec.RunID&&
  c.ProviderID==record.Spec.ProviderID&&c.ModelID==record.Spec.ModelID&&c.ParentTurnID==record.Spec.ParentTurnID
}
func (m *Manager) databaseSidecars(record Record,c agentchat.HistoryItem)(bool,string,error){
 var intent databaseWriteIntent
 var receipt databaseWriteReceipt
 exists,err:=readDatabaseSidecar(databaseWritePath(m.dir,record.Spec.RunID,c.CallID,"intent"),&intent)
 if err!=nil{return true,"",err}
 done,err:=readDatabaseSidecar(databaseWritePath(m.dir,record.Spec.RunID,c.CallID,"receipt"),&receipt)
 if err!=nil{return true,"",err}
 if !exists{
  if done{return true,"",ErrDatabaseWriteReview}
  return false,"",nil
 }
 if intent.RunID!=record.Spec.RunID||intent.CallID!=c.CallID||intent.ArgumentsSHA256!=agentchat.BodyDigest([]byte(c.Arguments))||
  intent.AttemptID==""||intent.SnapshotID==""||intent.WorkerEpoch==""{return true,"",ErrDatabaseWriteReview}
 if !done{return true,"",nil}
 if receipt.Intent!=intent||databaseOutputStatus(receipt.Output)==""{return true,"",ErrDatabaseWriteReview}
 return true,receipt.Output,nil
}

// ExecuteDatabaseWrite is a native-worker primitive, not an HTTP or model
// API. Caller must already hold the owner-conversation lease, validate live
// profile/grants and use the active worker context. No provider request is
// sent here. A permanent per-call intent is flushed BEFORE invoking fn;
// an error, cancellation or crash never grants permission to invoke fn again.
// The exact receipt is flushed before it may become a provider tool output.
func(m *Manager) ExecuteDatabaseWrite(ctx context.Context,runID,attemptID,snapshotID,callID string,fn func(context.Context,agentchat.HistoryItem)string)(string,error){
 if ctx.Err()!=nil{return "",ctx.Err()}
 if fn==nil{return "",ErrDatabaseWriteReview}
 release,err:=AcquireRunFence(m.dir,runID);if err!=nil{return "",err};defer release()
 m.mu.Lock()
 record,ok:=m.runs[runID]
 c,valid:=databaseWriteCall(record,callID)
 if !ok||!valid||record.Status!=WaitingTool||record.WorkerEpoch!=m.epoch||m.waiting[runID]==nil||
   record.Spec.AttemptID!=attemptID||record.Spec.ContextSnapshotID!=snapshotID||ctx.Err()!=nil||m.ctx.Err()!=nil{
  m.mu.Unlock();return "",ErrDatabaseWriteReview
 }
 // Cross-check the on-disk run, not merely a stale Manager's memory.
 disk,e:=readRunRecord(m.file(runID))
 if e!=nil||disk.Status!=WaitingTool||disk.WorkerEpoch!=m.epoch||disk.Spec.AttemptID!=attemptID||disk.Spec.ContextSnapshotID!=snapshotID{
  m.mu.Unlock();return "",ErrDatabaseWriteReview
 }
 diskCall,valid:=databaseWriteCall(disk,callID)
 if !valid||diskCall!=c{m.mu.Unlock();return "",ErrDatabaseWriteReview}
 exists,_,e:=m.databaseSidecars(record,c)
 if e!=nil||exists{m.mu.Unlock();return "",ErrDatabaseWriteReview}
 // A different unresolved or uncertain native write in the same run also
 // prevents another mutation (even with a new call ID).
 if e=m.guardDatabaseWriteRetry(record);e!=nil{m.mu.Unlock();return "",e}
 intent:=databaseWriteIntent{runID,attemptID,snapshotID,m.epoch,callID,agentchat.BodyDigest([]byte(c.Arguments))}
 e=writeDatabaseSidecar(databaseWritePath(m.dir,runID,callID,"intent"),intent)
 m.mu.Unlock()
 if e!=nil{return "",e}
 if ctx.Err()!=nil||m.ctx.Err()!=nil{return "",ErrDatabaseWriteReview}
 output:=fn(ctx,c)
 if databaseOutputStatus(output)==""{return "",ErrDatabaseWriteReview}
 if e=writeDatabaseSidecar(databaseWritePath(m.dir,runID,callID,"receipt"),databaseWriteReceipt{intent,output});e!=nil{return "",ErrDatabaseWriteReview}
 return output,nil
}

// These guards apply to generic Run Manager retry and result continuation,
// not the legacy Agent Chat lane. Unsupported DB calls with no intent may
// still receive normal machine denials; a real native attempt cannot be
// reconciled by a fabricated/different result or blind retry.
func(m *Manager) guardDatabaseWriteRetry(record Record)error{
 outputs:=map[string]string{}
 for _,it:=range record.History{if it.Type=="function_call_output"{outputs[it.CallID]=it.Content}}
 for _,it:=range record.History{
  if it.Type!="function_call"||it.Name!=agentdb.ExecuteTool{continue}
  exists,output,e:=m.databaseSidecars(record,it)
  if e!=nil{return e}
  if exists&&(output==""||databaseOutputStatus(output)=="UNKNOWN"||outputs[it.CallID]!=output){return ErrDatabaseWriteReview}
 }
 return nil
}
func(m *Manager) guardDatabaseWriteContinuation(record Record,results []agentchat.HistoryItem,terminal bool)error{
 newOutputs:=map[string]string{}
 for _,it:=range results{if it.Type=="function_call_output"{newOutputs[it.CallID]=it.Content}}
 outputs:=map[string]string{}
 for _,it:=range record.History{if it.Type=="function_call_output"{outputs[it.CallID]=it.Content}}
 for _,it:=range results{if it.Type=="function_call_output"{outputs[it.CallID]=it.Content}}
 for _,it:=range record.History{
  if it.Type!="function_call"||it.Name!=agentdb.ExecuteTool{continue}
  exists,output,e:=m.databaseSidecars(record,it)
  if e!=nil{return e}
  if exists&&(output==""||outputs[it.CallID]!=output||(!terminal&&databaseOutputStatus(output)=="UNKNOWN")){return ErrDatabaseWriteReview}
  // Machine denials for an unadvertised tool have no native intent. A
  // generic continuation must never synthesize an actual write receipt.
  if !exists{if out,ok:=newOutputs[it.CallID];ok&&(databaseOutputStatus(out)=="PASS"||databaseOutputStatus(out)=="UNKNOWN"){return ErrDatabaseWriteReview}}
 }
 return nil
}

// PendingDatabaseWrite returns a single unclosed write call with exact run
// provenance, never a mixed batch or a historical provider call.
func PendingDatabaseWrite(record Record)(agentchat.HistoryItem,bool){
 for i:=len(record.History)-1;i>=0;i--{
  it:=record.History[i]
  if it.Type=="function_call"&&it.Name==agentdb.ExecuteTool{
   if c,ok:=databaseWriteCall(record,it.CallID);ok{return c,true}
  }
 }
 return agentchat.HistoryItem{},false
}

// DatabaseWriteReviewRequired checks conversation-wide native write evidence.
// A different run may only move on after a terminal uncertain predecessor and
// a new owner-originated turn created after its finish. A sibling of the same
// parent turn, or an already-existing concurrent run, cannot bypass the fence.
// The caller verifies ownerTurn against the immutable snapshot, holds the
// conversation lease and still needs a fresh live grant.
func(m *Manager) DatabaseWriteReviewRequired(current Record, ownerTurn bool)bool{
 m.mu.Lock();defer m.mu.Unlock()
 for _,other:=range m.runs{
  if other.Spec.ConversationID!=current.Spec.ConversationID{continue}
  if ownerTurn&&other.Spec.RunID!=current.Spec.RunID&&other.Spec.ParentTurnID!=current.Spec.ParentTurnID&&other.FinishedAt!=nil&&
   current.CreatedAt.After(*other.FinishedAt)&&(other.Status==Completed||other.Status==Failed||other.Status==Stopped||other.Status==Interrupted){continue}
  outputs:=map[string]string{}
  for _,it:=range other.History{if it.Type=="function_call_output"{outputs[it.CallID]=it.Content}}
  for _,it:=range other.History{
   if it.Type!="function_call"||it.Name!=agentdb.ExecuteTool||it.OriginRunID!=other.Spec.RunID{continue}
   exists,out,err:=m.databaseSidecars(other,it)
   if err!=nil||exists&&(out==""||databaseOutputStatus(out)=="UNKNOWN"||outputs[it.CallID]!=out){return true}
  }
 }
 return false
}

// Recovery only consumes a known receipt for the exact interrupted attempt.
// It never calls the adapter and never reconstructs a grant.
func(m *Manager) knownDatabaseWriteReceipt(record Record,callID string)(agentchat.HistoryItem,error){
 c,ok:=databaseWriteCall(record,callID);if !ok{return agentchat.HistoryItem{},ErrDatabaseWriteReview}
 var intent databaseWriteIntent
 found,err:=readDatabaseSidecar(databaseWritePath(m.dir,record.Spec.RunID,callID,"intent"),&intent)
 expected:=databaseWriteIntent{record.Spec.RunID,record.Spec.AttemptID,record.Spec.ContextSnapshotID,record.WorkerEpoch,callID,agentchat.BodyDigest([]byte(c.Arguments))}
 if err!=nil||!found||intent!=expected{return agentchat.HistoryItem{},ErrDatabaseWriteReview}
 _,out,err:=m.databaseSidecars(record,c)
 if err!=nil||(databaseOutputStatus(out)!="PASS"&&databaseOutputStatus(out)!="REJECTED"){return agentchat.HistoryItem{},ErrDatabaseWriteReview}
 return agentchat.HistoryItem{Type:"function_call_output",CallID:c.CallID,Content:out,OriginRunID:c.OriginRunID,ProviderID:c.ProviderID,ModelID:c.ModelID,ParentTurnID:c.ParentTurnID},nil
}
func(m *Manager) DatabaseWriteRecoveryResult(runID,attemptID,snapshotID,callID,digest string)(agentchat.HistoryItem,error){
 m.mu.Lock();defer m.mu.Unlock()
 r,ok:=m.runs[runID]
 if !ok||m.scheduled[runID]||m.waiting[runID]!=nil||(r.Status!=Stopped&&r.Status!=Interrupted&&r.Status!=Failed)||r.Spec.AttemptID!=attemptID||r.Spec.ContextSnapshotID!=snapshotID{return agentchat.HistoryItem{},ErrDatabaseWriteReview}
 c,ok:=databaseWriteCall(r,callID)
 if !ok||agentchat.BodyDigest([]byte(c.Arguments))!=digest{return agentchat.HistoryItem{},ErrDatabaseWriteReview}
 disk,e:=readRunRecord(m.file(runID))
 if e!=nil||disk.Status!=r.Status||disk.Spec.AttemptID!=attemptID||disk.Spec.ContextSnapshotID!=snapshotID||disk.WorkerEpoch!=r.WorkerEpoch{return agentchat.HistoryItem{},ErrDatabaseWriteReview}
 dc,ok:=databaseWriteCall(disk,callID);if !ok||dc!=c{return agentchat.HistoryItem{},ErrDatabaseWriteReview}
 return m.knownDatabaseWriteReceipt(r,callID)
}
func(m *Manager) ContinueWithDatabaseWriteReceipt(runID,attemptID,snapshotID,callID,digest,newSnapshotID string)(Record,error){
 release,e:=AcquireRunFence(m.dir,runID);if e!=nil{return Record{},e};defer release()
 result,e:=m.DatabaseWriteRecoveryResult(runID,attemptID,snapshotID,callID,digest);if e!=nil{return Record{},e}
 return m.continueWithToolResults(runID,[]agentchat.HistoryItem{result},newSnapshotID,"",nil)
}
