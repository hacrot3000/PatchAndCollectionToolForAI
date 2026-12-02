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
 for _,it:=range rows{
  if it.Type=="assistant"&&BodyDigest([]byte(it.Content))==digest{return it.Content,digest,true}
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
  if !utf8.ValidString(text)||start>len(text)||!utf8.RuneStart(text[start-1]){return errors.New("receipt byte range starts outside a UTF-8 character boundary")}
  if end>len(text){end=len(text)}
  // Do not return a broken character or silently skip bytes. The caller
  // receives the actual end offset and can continue at end+1.
  for end<len(text)&&!utf8.RuneStart(text[end]){end--}
  if end<start{return errors.New("receipt range too short for UTF-8 character")}
  result=JournalRecall{Text:text[start-1:end],Start:start,End:end,Total:len(text),Partial:start!=1||end!=len(text)}
  return nil
 })
 return result,err
}
