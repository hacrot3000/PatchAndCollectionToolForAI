package agentchat

import (
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "os"
 "path/filepath"
 "reflect"
 "strconv"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

const (
 activePatchRecordsTarget=16
 activePatchRecordsTrigger=24
 patchArchiveBatchLimit=4
)

type PatchArchiveEntry struct {
 Call ToolCallRecord `json:"call"`
 History []HistoryItem `json:"history"`
}
type patchArchiveSegment struct{
 Format string `json:"format"`
 SessionID string `json:"session_id"`
 Sequence uint64 `json:"sequence"`
 SHA256 string `json:"sha256"`
 Entries []PatchArchiveEntry `json:"entries"`
 Order *historyArchiveOrder `json:"order,omitempty"`
 OrderSHA256 string `json:"order_sha256,omitempty"`
}
func (s *Store) patchArchivePath(id string,n uint64)string {
 return filepath.Join(s.dir,id+".patch."+strconv.FormatUint(n,10)+".json")
}
func archivedPatchSummary(call ToolCallRecord,history []HistoryItem)string {
 if call.Status=="rejected"&&call.FeedbackStatus=="unknown"{
  return fmt.Sprintf("Historical UCE denial | delivery unknown | no native execution | call=%s",call.CallID)
 }
 if call.Name==AutomationPermissionToolName&&call.Status=="done"{return fmt.Sprintf("Owner automation permission decision | call=%s",call.CallID)}
 if call.Name=="taskdeck_request_command_execution"&&call.Status=="done"{return fmt.Sprintf("Owner-reviewed command execution result | call=%s",call.CallID)}
 if call.Name==AskUserToolName&&call.Status=="done"{
  return fmt.Sprintf("User questionnaire answered or cancelled | call=%s",call.CallID)
 }
 if call.Name!="taskdeck_submit_patch"{
  return fmt.Sprintf("Rejected tool %s | call=%s",call.Name,call.CallID)
 }
 name:="unnamed"
 for _,it:=range history{
  if it.Type=="function_call"&&it.CallID==call.CallID{
   var v struct{Name string `json:"name"`}
   if json.Unmarshal([]byte(it.Arguments),&v)==nil&&v.Name!=""{
    name=strings.TrimSpace(v.Name)
   }
  }
 }
 if len(name)>85{name=name[:85]}
 return fmt.Sprintf("Patch %s | %s | call=%s | run=%s",name,call.Status,call.CallID,call.RunID)
}
func patchArchiveEligible(call ToolCallRecord,history []HistoryItem)bool {
 if (call.Status!="done"&&call.Status!="error"&&call.Status!="rejected")||
  !call.FeedbackSent||call.FeedbackStatus!="acknowledged" {return false}
 foundCall,foundOutput:=false,false
 for _,it:=range history{
  if it.CallID!=call.CallID{continue}
  if toolRecordHistorySourceMatches(call,it){foundCall=true}
  if it.Type=="function_call_output"{foundOutput=true}
 }
 return foundCall&&(foundOutput||call.TextFallback)
}
// A protocol-only UCE denial may have UNKNOWN provider delivery even after
// an explicit new continuation returned a later model response. Preserve
// that denial verbatim (including UNKNOWN), rather than making it occupy an
// active ToolCall slot forever. Native attempts, owner decisions, and any
// denial without explicit no-queue/no-execution evidence are excluded.
func historicalUCEProtocolDenialArchivable(x Session,call ToolCallRecord)bool{
 return HistoricalUnconfirmedFeedback(x,call)&&pristineUCEProtocolDenial(x.History,call)
}

// The no-execution receipt and argument binding are independent from the
// proof that a later provider response superseded the old delivery.
func pristineUCEProtocolDenial(history []HistoryItem,call ToolCallRecord)bool{
 if call.Status!="rejected"||!call.FeedbackSent||call.FeedbackStatus!="unknown"||
  call.AgentRunID!=""||call.TextFallback{return false}
 pristine:=ToolCallRecord{CallID:call.CallID,Name:call.Name,ModelTurnID:call.ModelTurnID,
  Status:call.Status,ArgumentsSHA256:call.ArgumentsSHA256,Result:call.Result,
  FeedbackSent:call.FeedbackSent,FeedbackStatus:call.FeedbackStatus}
 if !reflect.DeepEqual(pristine,call){return false}
 var denial struct{
  Status string `json:"status"`
  Reason string `json:"reason_code"`
  Queued *bool `json:"patch_queued"`
  Executed *bool `json:"patch_executed"`
 }
 if json.Unmarshal([]byte(call.Result),&denial)!=nil||denial.Status!="REJECTED"||
  (denial.Reason!="UCE_INVALID"&&denial.Reason!="INVALID_PATCH_ARGUMENTS")||
  denial.Queued==nil||*denial.Queued||denial.Executed==nil||*denial.Executed{return false}
 for _,it:=range history{
  if it.Type!="function_call"||it.CallID!=call.CallID{continue}
  if it.Name!=uce.ToolName||!toolRecordHistorySourceMatches(call,it){return false}
  if call.Name==uce.ToolName{return call.ArgumentsSHA256==ProviderPayloadDigest([]byte(it.Arguments))}
  return call.Name=="taskdeck_submit_patch"
 }
 return false
}

// archivePatchHistory is a persistence operation, not a provider context
// operation. Move final acknowledged commitments, or narrowly proven
// superseded protocol-only UCE denials, to immutable private segments.
// An unresolved/ambiguous native side effect is never touched. The
// canonical session pointer is committed last by Save().
func (s *Store) archivePatchHistory(x *Session)error{
 if len(x.ToolCalls)<activePatchRecordsTrigger {return nil}
 for len(x.ToolCalls)>activePatchRecordsTarget {
  indices:=make([]int,0,patchArchiveBatchLimit)
  for i,call:=range x.ToolCalls{
   if patchArchiveEligible(call,x.History)||historicalUCEProtocolDenialArchivable(*x,call){
    indices=append(indices,i)
    if len(indices)>=patchArchiveBatchLimit{break}
   }
  }
  if len(indices)==0 {break}
  toRemove:=map[string]bool{}
  entries:=make([]PatchArchiveEntry,0,len(indices))
  removeCall:=map[int]bool{}
  positions:=make([]int,0,len(indices)*2)
  prefixCount:=0
  for _,index:=range indices {
   call:=x.ToolCalls[index]
   removeCall[index]=true
   toRemove[call.CallID]=true
   h:=make([]HistoryItem,0,2)
   for pos,it:=range x.History {
    if it.CallID==call.CallID{
     h=append(h,it)
     positions=append(positions,pos)
     if pos+1>prefixCount{prefixCount=pos+1}
    }
   }
   entries=append(entries,PatchArchiveEntry{Call:call,History:h})
  }
  payload,err:=json.Marshal(entries)
  if err!=nil{return err}
  digest:=sha256.Sum256(payload)
  seq:=x.PatchArchiveParts+1
  segment:=patchArchiveSegment{Format:"taskdeck-agent-patch-history-v1",
   SessionID:x.ID,Sequence:seq,SHA256:hex.EncodeToString(digest[:]),Entries:entries}
  // Positions follow the flattened entry order, not the ToolCalls
  // ledger's order in the conversation. The inverse uses exact indices.
  retained:=make([]HistoryItem,0,prefixCount)
  for _,it:=range x.History[:prefixCount]{if !toRemove[it.CallID]{retained=append(retained,it)}}
  collectionParts:=x.HistoryArchiveParts
  segment.Order=&historyArchiveOrder{PrefixCount:prefixCount,Positions:positions,RetainedSHA256:collectionHistoryOrderDigest(retained),OtherParts:&collectionParts}
  segment.OrderSHA256=archiveOrderChecksum(segment.SessionID,segment.Sequence,segment.SHA256,segment.Order)
  encoded,err:=json.Marshal(segment)
  if err!=nil{return err}
  if len(encoded)>4<<20{return errors.New("Patch archive segment exceeds 4 MiB")}
  temp,err:=os.CreateTemp(s.dir,".agent-patch-archive-*")
  if err!=nil{return err}
  name:=temp.Name()
  defer os.Remove(name)
  if err=temp.Chmod(0600);err!=nil{temp.Close();return err}
  if _,err=temp.Write(encoded);err!=nil{temp.Close();return err}
  if err=temp.Sync();err!=nil{temp.Close();return err}
  if err=temp.Close();err!=nil{return err}
  if err=os.Rename(name,s.patchArchivePath(x.ID,seq));err!=nil{return err}
  oldLen:=len(x.History)
  prefix:=make([]int,oldLen+1)
  keep:=make([]HistoryItem,0,oldLen)
  for i,it:=range x.History{
   prefix[i+1]=prefix[i]
   if toRemove[it.CallID]{prefix[i+1]++;continue}
   keep=append(keep,it)
  }
  for i:=range x.Events{
   idx:=x.Events[i].HistoryIndex
   if idx<0{idx=0};if idx>oldLen{idx=oldLen}
   x.Events[i].HistoryIndex=idx-prefix[idx]
  }
  x.History=keep
  calls:=make([]ToolCallRecord,0,len(x.ToolCalls)-len(indices))
  for i,call:=range x.ToolCalls{if !removeCall[i]{calls=append(calls,call)}}
  x.ToolCalls=calls
  x.PatchArchiveParts=seq
  x.ArchivedPatchCalls+=uint64(len(entries))
  for _,entry:=range entries{
   summary:=archivedPatchSummary(entry.Call,entry.History)
   if len(summary)>220 {summary=summary[:220]}
   x.PatchArchiveSummaries=append(x.PatchArchiveSummaries,summary)
  }
  if len(x.PatchArchiveSummaries)>24{
   x.PatchArchiveSummaries=append([]string(nil),x.PatchArchiveSummaries[len(x.PatchArchiveSummaries)-24:]...)
  }
 }
 return nil
}
// readArchivedPatchHistoryLocked must only be called with Store.withLock
// already held AND the canonical session scoped to the authenticated owner.
// It verifies precisely the same immutable receipt format as the public
// archived history API, without re-entering the non-reentrant journal lock.
func (s *Store) readArchivedPatchSegmentLocked(x Session,part uint64)(*patchArchiveSegment,error){
 if !validID(x.ID)||part==0||part>x.PatchArchiveParts{return nil,ErrNotFound}
 path:=s.patchArchivePath(x.ID,part)
 fi,e:=os.Lstat(path);if e!=nil{return nil,e}
 if !fi.Mode().IsRegular()||fi.Mode().Perm()&0077!=0||fi.Size()>4<<20{return nil,ErrInvalidSession}
 raw,e:=os.ReadFile(path);if e!=nil{return nil,e}
 var rec patchArchiveSegment
 if json.Unmarshal(raw,&rec)!=nil||rec.Format!="taskdeck-agent-patch-history-v1"||
  rec.SessionID!=x.ID||rec.Sequence!=part{return nil,ErrInvalidSession}
 payload,e:=json.Marshal(rec.Entries);if e!=nil{return nil,e}
 d:=sha256.Sum256(payload)
 if hex.EncodeToString(d[:])!=rec.SHA256{return nil,ErrInvalidSession}
 return &rec,nil
}

func (s *Store) readArchivedPatchHistoryLocked(x Session,part uint64)([]PatchArchiveEntry,error){
 rec,e:=s.readArchivedPatchSegmentLocked(x,part)
 if e!=nil{return nil,e}
 return rec.Entries,nil
}

// ArchivedPatchHistory returns exact prior approvals and native receipts for
// an authenticated owner. This is NOT a re-execution or provider egress path.
func (s *Store) ArchivedPatchHistory(id,owner string,part uint64)([]PatchArchiveEntry,error){
 if !validID(id)||part==0{return nil,ErrNotFound}
 var entries []PatchArchiveEntry
 err:=s.withLock(func()error{
  x,e:=s.readLocked(id);if e!=nil{return e}
  if x.Owner!=owner||!s.matchesProject(x){return ErrNotFound}
  entries,e=s.readArchivedPatchHistoryLocked(x,part)
  return e
 })
 return entries,err
}
