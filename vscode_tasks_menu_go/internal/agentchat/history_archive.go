package agentchat

import (
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "os"
 "path/filepath"
 "sort"
 "strconv"
 "strings"
)

// An unlimited number of read-only Collection rounds cannot fit inside a
// single 4 MiB session JSON or a provider's 256-item request. Store completed
// older observations in append-only, private segments and keep a bounded
// active window. The initial user goal and all Patch commitments stay live.
const (
 archiveHistoryWindow = 96
 archiveHistoryThreshold = maxItems
)

// Storage admission is independent of provider-visible archive notes.
// The serializer has separate wire-only headroom for those notes. Do not
// archive actual evidence before reaching the journal's own hard limit.
func CollectionHistoryArchiveBoundary(_ Session) int {
 return archiveHistoryThreshold
}

type historyArchiveSegment struct {
 Format string `json:"format"`
 SessionID string `json:"session_id"`
 Sequence uint64 `json:"sequence"`
 ItemCount int `json:"item_count"`
 SHA256 string `json:"sha256"`
 Items []HistoryItem `json:"items"`
 // Optional ordered reconstruction metadata. Old readers still verify
 // the original Items checksum. New readers never guess a v1 order.
 Order *historyArchiveOrder `json:"order,omitempty"`
 OrderSHA256 string `json:"order_sha256,omitempty"`
}

type historyArchiveOrder struct {
 PrefixCount int `json:"prefix_count"`
 Positions []int `json:"positions"`
 RetainedSHA256 string `json:"retained_sha256"`
 // Number of committed segments of the other archive kind at removal.
 // Pointer distinguishes legacy order records from a verified zero.
 OtherParts *uint64 `json:"other_parts,omitempty"`
}

// Bind only immutable message fields (not request display statistics).
func collectionHistoryOrderDigest(items []HistoryItem) string {
 rows:=make([][8]string,0,len(items))
 for _,it:=range items {
  rows=append(rows,[8]string{it.Type,it.Content,it.CallID,it.Name,it.Arguments,it.OriginRunID,it.UserRequestID,it.ParentTurnID})
 }
 raw,_:=json.Marshal(rows)
 return BodyDigest(raw)
}

func collectionArchiveOrderChecksum(rec historyArchiveSegment) string {
 return archiveOrderChecksum(rec.SessionID,rec.Sequence,rec.SHA256,rec.Order)
}

func archiveOrderChecksum(session string,sequence uint64,payloadSHA string,order *historyArchiveOrder)string{
 raw,_:=json.Marshal(struct{Session string;Sequence uint64;ItemsSHA256 string;Order *historyArchiveOrder}{session,sequence,payloadSHA,order})
 return BodyDigest(raw)
}

func (s *Store) historyArchivePath(id string, sequence uint64) string {
 return filepath.Join(s.dir,id+".history."+strconv.FormatUint(sequence,10)+".json")
}

// Standalone Auto Continue historically stored this redundant boilerplate as
// user messages, saturating the active history even after archiving reads.
// Recognize only the complete generated template; this is a storage
// classification, never evidence of owner consent. Preserve exact bytes
// in the existing verified archive, and retain the original goal and recent
// history.
// RedundantStandaloneContinuation identifies the complete generated scheduler
// template for storage/compaction only. It grants no owner authorization.
func RedundantStandaloneContinuation(it HistoryItem) bool {
 if it.Type!="user"||it.CallID!=""{return false}
 const prefix="TaskDeck user-authorized continuation of the ORIGINAL unfinished conversation, NOT a new task. The previous provider turn is "
 const middle=" (advisory only). Its proposed next step is "
 const suffix=". Verify this against the ORIGINAL user goal and actual native receipts; inspect the claimed checkpoint with read-only Collection before relying on it. Do not repeat a generic progress report. Do the next feasible concrete action and report actual evidence. Never claim success without independent proof; never bypass native Patch approval or reissue an ambiguous tool request."
 const noProgress=" No independently verified work has been recorded in the last two automatic turns. Prioritize a specific read-only Collection now; if one is impossible, report the precise blocker. Do not recycle the same advice or a newly worded status update."
 if !strings.HasPrefix(it.Content,prefix){return false}
 body:=strings.TrimSuffix(strings.TrimPrefix(it.Content,prefix),noProgress)
 if !strings.HasSuffix(body,suffix){return false}
 status,action,ok:=strings.Cut(strings.TrimSuffix(body,suffix),middle)
 if !ok||(status!="NEEDS_CONTINUATION"&&status!="IN_PROGRESS"){return false}
 _,err:=strconv.Unquote(action)
 return err==nil&&strings.HasPrefix(action,"\"")
}

// archiveCollectionHistory is called ONLY under Store.withLock, after the
// revision/project fences have passed and before the new session is written.
// Referencing the segment happens in the primary session's atomic rename.
// An interrupted pre-commit archive is unreferenced and can be overwritten
// on a subsequent identical CAS attempt; no verified evidence is lost.
// Select only unique completed read pairs whose two endpoints are in the
// archivable prefix. Match over the entire history so a duplicate ID or a
// pending output beyond the cutoff cannot strand half a pair. Positions,
// not ledger order or adjacency, determine the serialized archive order.
func markCompletedArchiveReads(history []HistoryItem,until int,protected map[string]bool,removed []bool){
 calls,outputs:=map[string]int{},map[string]int{}
 bad:=map[string]bool{}
 for i,it:=range history{
  if it.CallID==""{continue}
  switch it.Type{
  case "function_call":
   if _,ok:=calls[it.CallID];ok{bad[it.CallID]=true}
   if _,ok:=outputs[it.CallID];ok{bad[it.CallID]=true}
   calls[it.CallID]=i
  case "function_call_output":
   if _,ok:=outputs[it.CallID];ok{bad[it.CallID]=true}
   if _,ok:=calls[it.CallID];!ok{bad[it.CallID]=true}
   outputs[it.CallID]=i
  }
 }
 for id,start:=range calls{
  end,ok:=outputs[id]
  if !ok||bad[id]||protected[id]||start<1||end<=start||end>=until{continue}
  if name:=history[start].Name;name!="taskdeck_collect_workspace"&&name!=AIManifestToolName{continue}
  removed[start],removed[end]=true,true
 }
}

func (s *Store) archiveCollectionHistory(x *Session) error {
 count:=len(x.History)
 // Archive only at the actual journal item/serialized-size limit.
 // Account for JSON escaping and session metadata, not raw text bytes.
 manifest:=*x
 if len(x.TaskPlanSegments)>0&&x.TaskPlan!=nil{
  plan:=*x.TaskPlan;plan.Steps=nil;manifest.TaskPlan=&plan
 }
 raw,err:=json.Marshal(manifest)
 if err!=nil{return err}
 sizeExceeded:=len(raw)>maxSessionBytes
 if count<=CollectionHistoryArchiveBoundary(*x)&&!sizeExceeded{return nil}
 until:=count-archiveHistoryWindow
 if sizeExceeded&&until<=1{until=count/2}
 if until<=1{return nil}
 removed:=make([]bool,count)
 archived:=make([]HistoryItem,0,until)
 // A live tool record must retain its exact canonical source call. Manifest
 // reads normally have no tool record; never archive an exceptional one.
 protected:=make(map[string]bool,len(x.ToolCalls))
 for _,call:=range x.ToolCalls{protected[call.CallID]=true}
 markCompletedArchiveReads(x.History,until,protected,removed)
 // Remove only completed read-only tool pairs, generated Collection fallback
 // observations, old assistant narration and redundant coordinator messages.
 // Never remove other human messages,
 // unresolved tool calls or a Patch proposal/result with provenance.
 for i:=1;i<until;i++{
  item:=x.History[i]
  if removed[i]{continue}
  if RedundantStandaloneContinuation(item) {
   removed[i]=true;continue
  }
  // A text request/receipt is one logical read. Do not archive the
  // assistant half at the active-window boundary and strand its output.
  if item.Type=="assistant" && CollectionTextObservation(x.History,i+1) {
   if i+1>=until{continue}
   removed[i],removed[i+1]=true,true
   i++
   continue
  }
  if item.Type=="assistant" {
   removed[i]=true;continue
  }
  if CollectionTextObservation(x.History,i) {
   removed[i]=true
  }
 }
 // Serialize marked items in original chronological order, even when
 // multiple completed calls overlap. The existing ordered metadata
 // restores the exact original prefix; no new archive format needed.
 for i:=1;i<until;i++{if removed[i]{archived=append(archived,x.History[i])}}
 if len(archived)==0 {return nil}
 for _,it:=range archived{
  if err:=validHistoryItem(it);err!=nil{return fmt.Errorf("invalid archived observation: %w",err)}
 }
 payload,err:=json.Marshal(archived)
 if err!=nil{return err}
 sum:=sha256.Sum256(payload)
 seq:=x.HistoryArchiveParts+1
 record:=historyArchiveSegment{Format:"taskdeck-agent-collection-history-v1",
  SessionID:x.ID,Sequence:seq,ItemCount:len(archived),
  SHA256:hex.EncodeToString(sum[:]),Items:archived}
 // Record the exact removed positions within the old prefix and bind
 // its surviving items. Reverse each archive in descending sequence.
 retainedPrefix:=make([]HistoryItem,0,until)
 positions:=make([]int,0,len(archived))
 for i:=0;i<until;i++ {
  if removed[i]{positions=append(positions,i)}else{retainedPrefix=append(retainedPrefix,x.History[i])}
 }
 patchParts:=x.PatchArchiveParts
 record.Order=&historyArchiveOrder{PrefixCount:until,Positions:positions,RetainedSHA256:collectionHistoryOrderDigest(retainedPrefix),OtherParts:&patchParts}
 record.OrderSHA256=collectionArchiveOrderChecksum(record)
 encoded,err:=json.Marshal(record)
 if err!=nil{return err}
 if len(encoded)>4<<20{return errors.New("Collection archive batch is unexpectedly oversized")}
 // A private, synced temporary file precedes the archive rename; no
 // symlinks or workspace paths are ever used to write these records.
 tmp,err:=os.CreateTemp(s.dir,".agent-collection-archive-*")
 if err!=nil{return err}
 defer os.Remove(tmp.Name())
 if err=tmp.Chmod(0600);err!=nil{tmp.Close();return err}
 if _,err=tmp.Write(encoded);err!=nil{tmp.Close();return err}
 if err=tmp.Sync();err!=nil{tmp.Close();return err}
 if err=tmp.Close();err!=nil{return err}
 if err=os.Rename(tmp.Name(),s.historyArchivePath(x.ID,seq));err!=nil{return err}

 before:=make([]int,count+1)
 keep:=make([]HistoryItem,0,count-len(archived))
 for i,it:=range x.History {
  before[i+1]=before[i]
  if removed[i] {before[i+1]++;continue}
  keep=append(keep,it)
 }
 for i:=range x.Events{
  n:=x.Events[i].HistoryIndex
  if n<0{n=0};if n>count{n=count}
  x.Events[i].HistoryIndex=n-before[n]
 }
 x.History=keep
 x.HistoryArchiveParts=seq
 x.ArchivedHistoryItems+=uint64(len(archived))
 return nil
}

// readArchivedCollectionHistoryLocked uses the same verified immutable
// archive decoder as the owner-scoped public API, while the caller already
// holds Store.withLock. Never invoke the public API under that lock.
func (s *Store) readArchivedCollectionSegmentLocked(x Session,part uint64)(*historyArchiveSegment,error){
 if !validID(x.ID)||part==0||part>x.HistoryArchiveParts{return nil,ErrNotFound}
 path:=s.historyArchivePath(x.ID,part)
 fi,e:=os.Lstat(path);if e!=nil{return nil,e}
 if !fi.Mode().IsRegular()||fi.Mode().Perm()&0077!=0||fi.Size()>4<<20{return nil,ErrInvalidSession}
 raw,e:=os.ReadFile(path);if e!=nil{return nil,e}
 var rec historyArchiveSegment
 if json.Unmarshal(raw,&rec)!=nil||rec.Format!="taskdeck-agent-collection-history-v1"||
  rec.SessionID!=x.ID||rec.Sequence!=part||len(rec.Items)!=rec.ItemCount{return nil,ErrInvalidSession}
 payload,e:=json.Marshal(rec.Items);if e!=nil{return nil,e}
 digest:=sha256.Sum256(payload)
 if rec.SHA256!=hex.EncodeToString(digest[:]){return nil,ErrInvalidSession}
 return &rec,nil
}

func (s *Store) readArchivedCollectionHistoryLocked(x Session,part uint64)([]HistoryItem,error){
 rec,e:=s.readArchivedCollectionSegmentLocked(x,part)
 if e!=nil{return nil,e}
 return rec.Items,nil
}

// RestoreOrderedCollectionHistory retains the older read-only API for
// callers that only need Collection history. The provider builder uses the
// mixed-kind projection below, which also supplies historical policy records.
func(s *Store) RestoreOrderedCollectionHistory(x Session)(Session,int,string,error){
 result,_,restored,reason,err:=s.restoreOrderedHistory(x,false)
 return result,restored,reason,err
}

// RestoreOrderedHistory reverses the verified cross-kind archive chain.
// Historical Patch ledger records are returned separately for projection
// classification only; never add them to the active execution ledger.
func(s *Store) RestoreOrderedHistory(x Session)(Session,[]ToolCallRecord,int,string,error){
 return s.restoreOrderedHistory(x,true)
}

func restoreArchivePrefix(history,items []HistoryItem,o *historyArchiveOrder)([]HistoryItem,string){
 return restoreArchivePrefixBounded(history,items,o,MaxArchiveProjectionItems,16<<20)
}

// Context continuation is a local journal operation, not a provider request.
// Its separate reconstruction budget must not change provider wire limits.
func restoreArchivePrefixBounded(history,items []HistoryItem,o *historyArchiveOrder,itemLimit,byteLimit int)([]HistoryItem,string){
 if o==nil||len(o.Positions)!=len(items)||len(items)==0||o.PrefixCount<=len(items)||o.PrefixCount>maxItems+256{return nil,"archive_order_invalid"}
 keep:=o.PrefixCount-len(items)
 if keep>len(history)||collectionHistoryOrderDigest(history[:keep])!=o.RetainedSHA256{return nil,"retained_prefix_changed"}
 positions:=make(map[int]HistoryItem,len(items))
 for i,pos:=range o.Positions{
  if pos<0||pos>=o.PrefixCount||validHistoryItem(items[i])!=nil{return nil,"archive_order_invalid"}
  if _,ok:=positions[pos];ok{return nil,"archive_order_invalid"}
  positions[pos]=items[i]
 }
 if len(history)+len(items)>itemLimit{return nil,"archive_projection_item_limit"}
 merged:=make([]HistoryItem,0,len(history)+len(items))
 ki:=0
 for i:=0;i<o.PrefixCount;i++{
  if it,ok:=positions[i];ok{merged=append(merged,it)}else{merged=append(merged,history[ki]);ki++}
 }
 merged=append(merged,history[keep:]...)
 raw,e:=json.Marshal(merged)
 if e!=nil{return nil,"archive_order_invalid"}
 if len(raw)>byteLimit{return nil,"archive_projection_byte_limit"}
 // Never introduce duplicated historical call/output IDs. Existing orphan
 // repair and final wire validation still handle pending and legacy gaps.
 calls,outputs:=map[string]bool{},map[string]bool{}
 for _,it:=range merged{
  if it.Type=="function_call"{
   if calls[it.CallID]{return nil,"archive_duplicate_call"}
   calls[it.CallID]=true
  }else if it.Type=="function_call_output"{
   if outputs[it.CallID]{return nil,"archive_duplicate_output"}
   outputs[it.CallID]=true
  }
 }
 return merged,"complete"
}

func(s *Store) restoreOrderedHistory(x Session,includePatch bool)(Session,[]ToolCallRecord,int,string,error){
 result:=x
 var records []ToolCallRecord
 restored:=0
 reason:="complete"
 err:=s.withLock(func()error{
  current,e:=s.readLocked(x.ID);if e!=nil{return e}
  if current.Owner!=x.Owner||current.Workspace!=x.Workspace||current.ProjectID!=x.ProjectID||!s.matchesProject(current){return ErrNotFound}
  if current.Revision!=x.Revision||current.HistoryArchiveParts!=x.HistoryArchiveParts||current.ArchivedHistoryItems!=x.ArchivedHistoryItems||current.PatchArchiveParts!=x.PatchArchiveParts||current.ArchivedPatchCalls!=x.ArchivedPatchCalls{return ErrStaleRevision}
  result,records,restored,reason=s.restoreOrderedHistoryLocked(current,x,includePatch)
  return nil
 })
 if err!=nil{return x,nil,0,"archive_projection_unavailable",err}
 return result,records,restored,reason,nil
}

// Caller must hold Store.withLock and verify the canonical session identity.
// Reuse the existing checksum/order/size fences for provider attempt evidence.
// The returned history is a private projection; never write it to the journal.
func(s *Store) restoreOrderedHistoryLocked(current,x Session,includePatch bool)(Session,[]ToolCallRecord,int,string){
 return s.restoreOrderedHistoryBoundedLocked(current,x,includePatch,MaxArchiveProjectionItems,16<<20,nil)
}

// Track the exact retained row by position as verified archive segments are
// reversed. Identical user prompts or assistant responses are not ambiguous.
func restoreArchiveAnchor(index int,o *historyArchiveOrder)int{
 keep:=o.PrefixCount-len(o.Positions)
 if index>=keep{return index+len(o.Positions)}
 removed:=make(map[int]bool,len(o.Positions))
 for _,p:=range o.Positions{removed[p]=true}
 for p:=0;p<o.PrefixCount;p++{
  if removed[p]{continue}
  if index==0{return p}
  index--
 }
 return -1
}
func(s *Store) restoreOrderedHistoryBoundedLocked(current,x Session,includePatch bool,itemLimit,byteLimit int,anchor *int)(Session,[]ToolCallRecord,int,string){
 result:=x
 var records []ToolCallRecord
 restored:=0
 reason:="complete"
 for result.HistoryArchiveParts>0||(includePatch&&result.PatchArchiveParts>0){
  var c *historyArchiveSegment
  var p *patchArchiveSegment
  if result.HistoryArchiveParts>0{c,_=s.readArchivedCollectionSegmentLocked(current,result.HistoryArchiveParts)}
  if includePatch&&result.PatchArchiveParts>0{p,_=s.readArchivedPatchSegmentLocked(current,result.PatchArchiveParts)}
  cValid:=c!=nil&&c.Order!=nil&&c.OrderSHA256==collectionArchiveOrderChecksum(*c)
  pValid:=p!=nil&&p.Order!=nil&&p.OrderSHA256==archiveOrderChecksum(p.SessionID,p.Sequence,p.SHA256,p.Order)
  // The most recent segment must name the still-present counter of the
  // other kind. Do not order older files by timestamps or guess a merge.
  cLatest:=cValid&&((c.Order.OtherParts!=nil&&*c.Order.OtherParts==result.PatchArchiveParts)||(c.Order.OtherParts==nil&&result.PatchArchiveParts==0))
  pLatest:=pValid&&p.Order.OtherParts!=nil&&*p.Order.OtherParts==result.HistoryArchiveParts
  if cLatest&&pLatest{reason="archive_order_conflict";break}
  if !cLatest&&!pLatest{
   switch {
   case (result.HistoryArchiveParts>0&&c==nil)||(includePatch&&result.PatchArchiveParts>0&&p==nil):reason="archive_unavailable"
   case c!=nil&&c.Order==nil&&c.OrderSHA256=="":reason="legacy_order_unavailable"
   case p!=nil&&p.Order==nil&&p.OrderSHA256=="":reason="legacy_order_unavailable"
   default:reason="archive_cross_order_unavailable"
   }
   break
  }
  if cLatest{
   if uint64(len(c.Items))>result.ArchivedHistoryItems{reason="archive_order_invalid";break}
   merged,why:=restoreArchivePrefixBounded(result.History,c.Items,c.Order,itemLimit,byteLimit)
   if merged==nil{reason=why;break}
   if anchor!=nil{*anchor=restoreArchiveAnchor(*anchor,c.Order)}
   result.History=merged
   result.ArchivedHistoryItems-=uint64(len(c.Items))
   result.HistoryArchiveParts--
   restored+=len(c.Items)
   continue
  }
  if len(p.Entries)==0||uint64(len(p.Entries))>result.ArchivedPatchCalls{reason="archive_order_invalid";break}
  var items []HistoryItem
  var batch []ToolCallRecord
  valid:=true
  for _,entry:=range p.Entries{
   // Eligibility was verified when the private segment was written.
   // Recheck the exact historical call binding and allowed final state.
   if !patchArchiveEligible(entry.Call,entry.History)&&!pristineUCEProtocolDenial(entry.History,entry.Call){valid=false;break}
   items=append(items,entry.History...)
   batch=append(batch,entry.Call)
  }
  if !valid{reason="archive_patch_binding_invalid";break}
  merged,why:=restoreArchivePrefixBounded(result.History,items,p.Order,itemLimit,byteLimit)
  if merged==nil{reason=why;break}
  if anchor!=nil{*anchor=restoreArchiveAnchor(*anchor,p.Order)}
  result.History=merged
  result.ArchivedPatchCalls-=uint64(len(p.Entries))
  result.PatchArchiveParts--
  n:=len(result.PatchArchiveSummaries)-len(p.Entries)
  if n<=0{result.PatchArchiveSummaries=nil}else{result.PatchArchiveSummaries=result.PatchArchiveSummaries[:n]}
  records=append(records,batch...)
  restored+=len(items)
 }

 return result,records,restored,reason
}

// ArchivedCollectionHistory returns historical evidence for audit without
// bringing all older observations into the provider-visible context.
func (s *Store) ArchivedCollectionHistory(id,owner string,part uint64)([]HistoryItem,error){
 if !validID(id)||part==0{return nil,ErrNotFound}
 var result []HistoryItem
 err:=s.withLock(func()error{
  x,e:=s.readLocked(id);if e!=nil{return e}
  if x.Owner!=owner||!s.matchesProject(x){return ErrNotFound}
  result,e=s.readArchivedCollectionHistoryLocked(x,part)
  return e
 })
 return result,err
}

// HistoryArchiveSequence offers simple, stable browsing of completed
// segments. The ordering is append-only and does not depend on mtime.
func (s *Store) historyArchiveSequences(x Session) []uint64{
 out:=make([]uint64,0,x.HistoryArchiveParts)
 for n:=uint64(1);n<=x.HistoryArchiveParts;n++{out=append(out,n)}
 sort.Slice(out,func(i,j int)bool{return out[i]<out[j]})
 return out
}
