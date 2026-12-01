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
 outputs:=map[string]string{}
 for _,it:=range record.History{if it.Type=="function_call_output"{outputs[it.CallID]=it.Content}}
 for _,it:=range results{if it.Type=="function_call_output"{outputs[it.CallID]=it.Content}}
 for _,it:=range record.History{
  if it.Type!="function_call"||it.Name!=agentdb.ExecuteTool{continue}
  exists,output,e:=m.databaseSidecars(record,it)
  if e!=nil{return e}
  if exists&&(output==""||outputs[it.CallID]!=output||(!terminal&&databaseOutputStatus(output)=="UNKNOWN")){return ErrDatabaseWriteReview}
 }
 return nil
}
