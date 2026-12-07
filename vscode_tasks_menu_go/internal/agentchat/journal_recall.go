package agentchat

import (
 "errors"
 "os"
 "unicode/utf8"
)

// JournalRecall is a historical receipt excerpt, not current workspace
// coverage, native execution, approval, or an editable snapshot handle.
const JournalRecallMaxBytes=16<<10
const maxJournalRecallParts=64
const maxJournalRecallScanBytes=32<<20

type JournalRecall struct {
 Text string
 Start int
 End int
 Total int
 Partial bool
}

// Historical assistant narration and paired read-only Collection/Manifest
// results are eligible. Narration is untrusted text, not verified evidence.
// Hash either the exact canonical receipt or its deterministic compact wire
// representation, so summaries produced during wire recovery are resolvable.
// No arbitrary file access, no Patch/DB-write ledger, no tool execution.
func journalRecallMatch(rows []HistoryItem,digest string)(string,bool){
 text,_,ok:=journalEvidenceMatch(rows,digest)
 return text,ok
}

func journalEvidenceMatch(rows []HistoryItem,digest string)(string,string,bool){
 calls:=map[string]HistoryItem{}
 seenCalls,seenOutputs,bad:=map[string]bool{},map[string]bool{},map[string]bool{}
 for _,it:=range rows{
  if it.CallID==""{continue}
  switch it.Type{
  case "function_call":if seenCalls[it.CallID]||seenOutputs[it.CallID]{bad[it.CallID]=true};seenCalls[it.CallID]=true
  case "function_call_output":if seenOutputs[it.CallID]||!seenCalls[it.CallID]{bad[it.CallID]=true};seenOutputs[it.CallID]=true
  }
 }
 for _,it:=range rows{
  if it.Type=="assistant"&&BodyDigest([]byte(it.Content))==digest{return it.Content,digest,true}
  if it.CallID==""||bad[it.CallID]{continue}
  if it.Type=="function_call"&&(it.Name=="taskdeck_collect_workspace"||it.Name==AIManifestToolName){
   calls[it.CallID]=it
   continue
  }
  if it.Type!="function_call_output"{continue}
  call,ok:=calls[it.CallID];if !ok{continue}
  delete(calls,it.CallID)
  canonical:=BodyDigest([]byte(it.Content))
  projected:=CompactProviderHistory([]HistoryItem{call,it})
  wire:=canonical
  if len(projected)==2{wire=BodyDigest([]byte(projected[1].Content))}
  if canonical==digest{return it.Content,wire,true}
  if wire==digest{return projected[1].Content,canonical,true}
 }
 return "","",false
}

func(s *Store)lookupJournalEvidenceLocked(x Session,digest string)(string,string,bool){
 text,alias,found:=journalEvidenceMatch(x.History,digest)
 scanned:=int64(0)
 for part,n:=x.HistoryArchiveParts,0;!found&&part>0&&n<maxJournalRecallParts;part,n=part-1,n+1{
  fi,e:=os.Lstat(s.historyArchivePath(x.ID,part))
  if e!=nil||!fi.Mode().IsRegular()||fi.Size()>4<<20{continue}
  if scanned+fi.Size()>maxJournalRecallScanBytes{break}
  scanned+=fi.Size()
  rec,e:=s.readArchivedCollectionSegmentLocked(x,part);if e!=nil{continue}
  text,alias,found=journalEvidenceMatch(rec.Items,digest)
 }
 return text,alias,found
}

// RecallJournalReceipt searches only the authenticated conversation's
// canonical journal and referenced, checksum-verified collection segments.
// The newest 64 segments / 32 MiB are a bounded search, not a completeness
// claim. Missing/corrupt/older data is unavailable, never evidence of absence.
func(s *Store)RecallJournalReceipt(id,owner,workspace,project string,revision uint64,digest string,start,end int)(JournalRecall,error){
 var result JournalRecall
 if !validID(id)||!validGuardDigest(digest)||start<1||end<start||end-start>=JournalRecallMaxBytes{return result,ErrInvalidSession}
 err:=s.withLock(func()error{
  x,e:=s.readLocked(id);if e!=nil{return e}
  if x.Owner!=owner||x.Workspace!=workspace||x.ProjectID!=project||!s.matchesProject(x){return ErrNotFound}
  if x.Revision!=revision{return ErrStaleRevision}
  text,_,found:=s.lookupJournalEvidenceLocked(x,digest)
  if !found{
   // Only the exact pinned representation can be returned by its hash.
   // Alias metadata is for retention matching, not byte reconstruction.
   if pins,e:=s.readEvidencePinsLocked(x);e==nil{
    for _,pin:=range pins{if pin.Digest==digest{text=pin.Text;found=true;break}}
   }
  }
  if !found{return errors.New("historical receipt unavailable in bounded journal search")}
  result,e=journalRecallExcerpt(text,start,end)
  return e
 })
 return result,err
}

 // RecallJournalHistory reads only the caller's already verified immutable
 // history. Authorization and snapshot binding are the caller's obligation.
 // It does not search global stores or create an editable reference.
func RecallJournalHistory(rows []HistoryItem,digest string,start,end int)(JournalRecall,error){
 if !validGuardDigest(digest)||start<1||end<start||end-start>=JournalRecallMaxBytes{return JournalRecall{},ErrInvalidSession}
 text,ok:=journalRecallMatch(rows,digest)
 if !ok{return JournalRecall{},errors.New("historical receipt unavailable in bound snapshot")}
 return journalRecallExcerpt(text,start,end)
}

func journalRecallExcerpt(text string,start,end int)(JournalRecall,error){
 if !utf8.ValidString(text)||start>len(text)||!utf8.RuneStart(text[start-1]){return JournalRecall{},errors.New("receipt byte range starts outside a UTF-8 character boundary")}
 if end>len(text){end=len(text)}
 // Return exact bytes and actual end, never a broken UTF-8 character.
 for end<len(text)&&!utf8.RuneStart(text[end]){end--}
 if end<start{return JournalRecall{},errors.New("receipt range too short for UTF-8 character")}
 return JournalRecall{Text:text[start-1:end],Start:start,End:end,Total:len(text),Partial:start!=1||end!=len(text)},nil
}

 // JournalPinReference validates a pin against exact eligible history. Only
 // metadata is returned; immutable input already holds the historical bytes.
func JournalPinReference(rows []HistoryItem,digest string)(EvidencePinRef,error){
 if !validGuardDigest(digest){return EvidencePinRef{},ErrInvalidSession}
 text,ok:=journalRecallMatch(rows,digest)
 if !ok{return EvidencePinRef{},errors.New("historical journal evidence unavailable")}
 if len(text)==0||len(text)>MaxEvidencePinBytes||!utf8.ValidString(text){return EvidencePinRef{},errors.New("pin requires exact text up to 32 KiB; use existing artifact recall for larger data")}
 return EvidencePinRef{Digest:"J"+digest,Bytes:len(text)},nil
}
