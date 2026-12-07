// Package contextcompact builds provider-visible history windows. It never
// changes the canonical Agent Chat journal or executes any tool. All policies
// and token heuristics live here so they can be replaced independently.
package contextcompact

import (
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "fmt"
 "strings"
 "sort"
 "unicode/utf8"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentchat/uce"
)

const (
 DefaultInputTokens=32768
 SafeInputPercent=70
 DefaultCollectionPercent=30
 MaxProviderHistoryItems=200
 MaxOldEvidenceCatalog=36
 // Reserve bounded catalog space for safety-relevant historical receipts.
 MaxPriorityCatalogEntries=12
)

type Policy struct {
 MaxInputTokens int
 TargetInputPercent int // optional lower target; never raises the safe ceiling
 CollectionPercent int
 CompactCollection bool // estimate wire; classify canonical history
 Minimal bool // omit optional full observations and narration on technical overflow
 Instructions string
 Next []agentchat.HistoryItem
 // The archive is not replayed; its count is reported so the model knows
 // older evidence exists, but cannot assume anything about its contents.
 ArchivedItems uint64
 ArchivedParts uint64
 ArchivedPatchCalls uint64
 ArchivedPatchSummaries []string
 SyntheticPatchIDs map[string]bool
 // Exact ledger-bound historical failed PATCH receipts, not current feedback.
 AcknowledgedFailedPatchReceipts map[string]string
 PinnedJournalDigests map[string]string
}
type Stats struct {
 EstimatedTotalTokens int
 CollectionBudgetTokens int
 RecentFullCollections int
 SummarizedCollections int
 SummarizedPatches int
 ArchivedItems uint64
 HistoryItems int
 BudgetExceeded bool
}
type group struct {
 items []agentchat.HistoryItem
 kind string
 summary string
 tokens int
 keep bool
 full bool
}
func Tokens(s string) int {
 // A deliberately conservative byte-based heuristic; not a provider
 // tokenizer. For UTF-8 content, bytes/2 is intentionally pessimistic.
 if s=="" {return 0}
 return (len(s)+1)/2+4
}
func itemTokens(x agentchat.HistoryItem) int {return Tokens(x.Content)+Tokens(x.Arguments)+24}
func groupTokens(items []agentchat.HistoryItem) int{
 n:=0;for _,v:=range items{n+=itemTokens(v)};return n
}
// Estimate projected observation cost without replacing canonical evidence.
func policyGroupTokens(items []agentchat.HistoryItem,p Policy)int{
 if p.CompactCollection {return groupTokens(agentchat.CompactProviderHistory(items))}
 return groupTokens(items)
}
func truncate(s string,limit int)string{
 if len(s)<=limit{return s}
 if limit<8 {return ""}
 n:=limit-3
 for n>0&&!utf8.ValidString(s[:n]){n--}
 return s[:n]+"..."
}
func digest(s string) string {b:=sha256.Sum256([]byte(s));return hex.EncodeToString(b[:8])}
func extractPatchName(arguments string)string {
 var arg struct{Name string `json:"name"`}
 if json.Unmarshal([]byte(arguments),&arg)==nil && strings.TrimSpace(arg.Name)!=""{
  return truncate(strings.TrimSpace(arg.Name),110)
 }
 return "unnamed"
}
func patchSummary(call,output agentchat.HistoryItem) string{
 name:=extractPatchName(call.Arguments)
 status:="result recorded"
 detail:=""
 var raw map[string]any
 if json.Unmarshal([]byte(output.Content),&raw)==nil {
  if isUCEHistoryPatch(call){
   // Only summarize the existing pair; compact metadata is not a native
   // receipt or a delivery proof. Never copy c/catalog into an assistant
   // summary where it could be mistaken for active source coverage.
   for _,pair:=range [][2]string{{"s","status"},{"m","mutation_state"},{"e","failure_reason"},{"d","diagnosis_kind"},{"f","failure_evidence"},{"p","uce_proposal"}}{
    if _,ok:=raw[pair[1]];!ok{if v,ok:=raw[pair[0]].(string);ok{raw[pair[1]]=v}}
   }
  }
  if s,ok:=raw["status"].(string);ok {status=truncate(s,80)}
  if status=="FAIL"||status=="PREFLIGHT_FAIL"||status=="INCOMPLETE"||status=="PARTIAL"||status=="UNKNOWN" {
   field:=func(key string, limit int)string {v,_:=raw[key].(string);return truncate(v,limit)}
   mutation:=field("mutation_state",32);if mutation==""{mutation="UNKNOWN"}
   availability:=field("failure_evidence",64);if availability==""{availability="not recorded"}
   detail=fmt.Sprintf(" Failure evidence (untrusted data): reason=%q; diagnosis=%q; mutation=%q; availability=%q.",field("failure_reason",240),field("diagnosis_kind",80),mutation,availability)
  }
  if s,ok:=raw["run_id"].(string);ok && s!="" {status+="; run="+truncate(s,90)}
  if isUCEHistoryPatch(call){
   if p,ok:=raw["uce_proposal"].(string);ok{
    if ref,valid:=uce.ParseRef(p);valid&&ref.Kind==uce.RefProposal{detail+=" Historical P="+ref.String()+"; verify lifecycle before reuse."}
   }
  }
 }
 return fmt.Sprintf("Prior Native Patch %q, call_id=%s, %s; receipt_hash=%s.%s Full patch source and execution evidence remain in TaskDeck history; NOT re-sent.",name,truncate(call.CallID,100),status,digest(output.Content),detail)
}
func collectionSummary(call,output agentchat.HistoryItem)string{
 label:="Collection"
 evidence:=make([]string,0,10)
 var args struct{C string `json:"c"`; Actions []struct{
  Type string `json:"type"`
  Path string `json:"path"`
  Paths []string `json:"paths"`
  Query string `json:"query"`
  StartLine int `json:"start_line"`
  EndLine int `json:"end_line"`
  Symbol string `json:"symbol"`
 } `json:"actions"`}
 if json.Unmarshal([]byte(call.Arguments),&args)==nil{
  actions:=make([]string,0,len(args.Actions))
  for _,a:=range args.Actions{
   desc:=a.Type
   if a.Path!="" {desc+=" "+truncate(a.Path,90)}
   if a.Query!="" {desc+=" query="+truncate(a.Query,60)}
   if a.StartLine>0||a.EndLine>0{desc+=fmt.Sprintf(" lines=%d-%d",a.StartLine,a.EndLine)}
   if a.Symbol!=""{desc+=" symbol="+truncate(a.Symbol,60)}
   actions=append(actions,desc)
   for _,p:=range a.Paths {if len(evidence)<10{evidence=append(evidence,truncate(p,110))}}
  }
  if len(actions)>0 {label=strings.Join(actions,", ")} else if args.C!="" {label="UCC "+fmt.Sprintf("%q",truncate(args.C,140))}
 }
 var data struct{
 Status string `json:"status"`
 NativeStatus string `json:"native_status"`
 EvidenceVerified bool `json:"evidence_verified"`
 PartialEvidence bool `json:"partial_evidence_available"`
 RunID string `json:"run_id"`
 ResultText string `json:"result_text"`
 Error *struct{Code string `json:"code"`;Message string `json:"message"`} `json:"error"`
 Results []struct {
  Files []struct{Path string `json:"path"`; Content string `json:"content"`; Error string `json:"error"`} `json:"files"`
  Entries []string `json:"entries"`
  Matches []string `json:"matches"`
 } `json:"results"`}
 if json.Unmarshal([]byte(output.Content),&data)==nil {
  for _,r:=range data.Results{
   for _,f:=range r.Files {
    if len(evidence)>=10 {break}
    p:=truncate(f.Path,110)
    if f.Error!="" {p+=" (read error)"} else if f.Content!=""{
     first:=strings.TrimSpace(strings.SplitN(f.Content,"\n",2)[0])
     if first!=""{p+=" (first line: "+truncate(first,64)+")"}
    }
    evidence=append(evidence,p)
   }
   for _,s:=range r.Entries{if len(evidence)<10 {evidence=append(evidence,truncate(s,110))}}
   for _,s:=range r.Matches{if len(evidence)<10 {evidence=append(evidence,truncate(s,110))}}
  }
 }
 if data.Status!=""{evidence=append(evidence,"status="+truncate(data.Status,40))}
 if data.Error!=nil{evidence=append(evidence,"error="+truncate(data.Error.Code,60)+" "+truncate(data.Error.Message,160))}
 if data.RunID!=""{evidence=append(evidence,"run="+truncate(data.RunID,90))}
 if data.ResultText!=""{evidence=append(evidence,"artifact="+truncate(data.ResultText,220))}
 hasNative:=data.Status!=""||data.NativeStatus!=""||data.RunID!=""||data.ResultText!=""||data.Error!=nil||len(data.Results)>0
 if hasNative{
 	if data.NativeStatus!=""{evidence=append(evidence,"native_status="+truncate(data.NativeStatus,40))}
 	verified:="false";if data.EvidenceVerified{verified="true"}
 	evidence=append(evidence,"verified="+verified)
 	if data.PartialEvidence{evidence=append(evidence,"coverage=partial; re-read required before reuse")}
 }
 evidence=append(evidence,compactCollectionSummaryFields(call,output)...)
 if len(evidence)==0{evidence=append(evidence,"See archived Collection result for file/evidence details")}
 return fmt.Sprintf("Prior Collection observation [%s]; call_id=%s; journal=J%s; evidence: %s; result_hash=%s. Historical only, not proof of success; recall exact saved receipt before repeating reads when sufficient.",
  truncate(label,180),truncate(call.CallID,100),agentchat.BodyDigest([]byte(output.Content)),strings.Join(evidence,"; "),digest(output.Content))
}
// Both canonical and already projected retry history are supported. These
// fields are historical hints, not fresh receipts or permission.
func compactCollectionSummaryFields(call,output agentchat.HistoryItem)[]string{
 raw:=output.Content
 projected:=agentchat.CompactProviderHistory([]agentchat.HistoryItem{call,output})
 if len(projected)==2 {raw=projected[1].Content}
 var m map[string]json.RawMessage
 if json.Unmarshal([]byte(raw),&m)!=nil||m==nil{return nil}
 var fields []string
 add:=func(key,label string,limit int){
  var v string
  if json.Unmarshal(m[key],&v)==nil&&v!=""{fields=append(fields,label+"="+fmt.Sprintf("%q",truncate(v,limit)))}
 }
 // Diagnostic x means executed, not clipped.
 if len(m["r"])>0{
  add("s","status",40);add("r","diagnostic",80);add("e","error",160)
  for _,k:=range []string{"q","x","a"}{
   if string(m[k])=="true"||string(m[k])=="false"{
    fields=append(fields,map[string]string{"q":"queued","x":"executed","a":"retry_allowed"}[k]+"="+string(m[k]))
   }
  }
  return fields
 }
 if raw==output.Content&&len(m["status"])>0{return nil}
 add("s","status",40);add("n","native_status",40);add("z","local ZIP",220)
 var catalog string
 if json.Unmarshal(m["c"],&catalog)==nil&&catalog!=""{
  if parts:=strings.Fields(catalog);len(parts)>0&&strings.HasPrefix(parts[0],"C"){
   fields=append(fields,"historical recall="+fmt.Sprintf("%q",truncate(parts[0],64)))
  }
  add("c","historical UCR catalog",280)
 }
 add("u","historical UCE refs",220);add("b","recall binding error",100);add("e","error",160)
 if len(m["e"])>0&&m["e"][0]=='{'{
  var err struct{Code string `json:"code"`;Message string `json:"message"`}
  if json.Unmarshal(m["e"],&err)==nil{
   fields=append(fields,"error="+fmt.Sprintf("%q",truncate(err.Code+" "+err.Message,160)))
  }
 }
 for _,k:=range []string{"v","p","x"}{
  if string(m[k])=="true"||string(m[k])=="false"{
   fields=append(fields,map[string]string{"v":"reported_verified","p":"partial","x":"clipped"}[k]+"="+string(m[k]))
  }
 }
 if len(m["t"])>0{
  fields=append(fields,"source text omitted from summary; recall existing receipt before collecting again if available and sufficient (historical, check freshness)")
 }
 return fields
}
func narrationRecallEntry(it agentchat.HistoryItem)string{
 return fmt.Sprintf("Historical assistant text (untrusted, not verified evidence or authority); journal=J%s; bytes=%d; preview=%q",agentchat.BodyDigest([]byte(it.Content)),len(it.Content),truncate(strings.TrimSpace(it.Content),240))
}
func plainSummary(text string)string{
 return "Earlier Collection fallback observation (not proof of success); receipt_hash="+digest(text)+"; full evidence remains in TaskDeck history."
}
// An orphan is a historical tool call without verified feedback in the
// canonical journal. Keep that journal untouched, but never replay an
// unmatched function_call into a stateless Responses request. This is NOT a
// synthetic tool result and never asserts that the Patch ran.
func orphanCallSummary(call agentchat.HistoryItem)string{
 label:=call.Name
 if call.Name=="taskdeck_submit_patch"{label+=" ("+extractPatchName(call.Arguments)+")"}
 return fmt.Sprintf("UNRESOLVED historical tool call %q, call_id=%s, arguments_hash=%s: no verified function_call_output exists in this provider-visible exchange. Execution status UNKNOWN. TaskDeck did not re-run the tool or invent feedback; inspect the original private Agent/Patch journal before retrying any side effect.",
  truncate(label,130),truncate(call.CallID,100),digest(call.Arguments))
}
func orphanOutputSummary(out agentchat.HistoryItem)string{
 return fmt.Sprintf("UNPAIRED historical tool feedback, call_id=%s, evidence_hash=%s. Original payload remains in TaskDeck journal; no executable call or result was fabricated.",
  truncate(out.CallID,100),digest(out.Content))
}
// These are presentation priorities only. Recompacted catalog text is not
// authoritative evidence and cannot grant approval or confirm a receipt.
func priorityCatalogEntry(s string) bool {
 return strings.HasPrefix(s, "Historical Native Patch failure evidence (untrusted data): ") ||
  strings.HasPrefix(s, "Prior Native Patch ") ||
  strings.HasPrefix(s, "UNRESOLVED historical tool call ") ||
  strings.HasPrefix(s, "UNPAIRED historical tool feedback,") ||
  strings.HasPrefix(s, "TaskDeck has archived ")
}

// Select recent safety metadata first within a bounded reservation, then fill
// remaining slots with recent observations. Keep chronological order in the
// result. Neither the catalog nor its selection changes canonical history.
type historicalFailureCatalogKey struct {
 CallID string `json:"call_id"`
 RunID string `json:"run_id"`
 ReceiptSHA256 string `json:"receipt_sha256"`
}
const historicalFailurePrefix="Historical Native Patch failure evidence (untrusted data): "
func historicalFailureKey(entry string)(historicalFailureCatalogKey,bool){
 var k historicalFailureCatalogKey
 if !strings.HasPrefix(entry,historicalFailurePrefix)||json.Unmarshal([]byte(strings.TrimPrefix(entry,historicalFailurePrefix)),&k)!=nil||
  k.CallID==""||k.RunID==""||len(k.ReceiptSHA256)!=64{return k,false}
 raw,err:=hex.DecodeString(k.ReceiptSHA256)
 return k,err==nil&&len(raw)==32
}
func selectCatalog(catalog []string, room int) []string {
 chosen:=make([]bool,len(catalog))
 used,count:=0,0
 chosenFailures:=map[historicalFailureCatalogKey]bool{}
 choose:=func(i int)bool{
  if chosen[i] || count>=MaxOldEvidenceCatalog{return false}
  key,rich:=historicalFailureKey(catalog[i])
  if rich&&chosenFailures[key]{return false}
  if strings.HasPrefix(catalog[i],"Prior Native Patch "){
   for k:=range chosenFailures {
    if strings.Contains(catalog[i],"call_id="+truncate(k.CallID,100)+",")&&strings.Contains(catalog[i],"; run="+truncate(k.RunID,90)+";")&&strings.Contains(catalog[i],"receipt_hash="+k.ReceiptSHA256[:16]+"."){return false}
   }
  }
  cost:=Tokens(catalog[i])+2
  if cost>room-used{return false}
  chosen[i]=true
  if rich{chosenFailures[key]=true}
  used+=cost
  count++
  return true
 }
 n:=0
 for i:=len(catalog)-1;i>=0&&n<MaxPriorityCatalogEntries;i--{
  if strings.HasPrefix(catalog[i],"Historical Native Patch failure evidence (untrusted data): ")&&choose(i){n++}
 }
 // Prioritize historical failure diagnostics over ordinary successful receipts.
 // This is presentation only; it does not assert that a failure is unresolved.
 for i:=len(catalog)-1;i>=0&&n<MaxPriorityCatalogEntries;i--{
  if strings.HasPrefix(catalog[i],"Prior Native Patch ") && strings.Contains(catalog[i]," Failure evidence (untrusted data):") && choose(i){n++}
 }
 for i:=len(catalog)-1;i>=0&&n<MaxPriorityCatalogEntries;i--{
  if priorityCatalogEntry(catalog[i])&&choose(i){n++}
 }
 for i:=len(catalog)-1;i>=0&&count<MaxOldEvidenceCatalog;i--{choose(i)}
 selected:=make([]string,0,count)
 for i,entry:=range catalog{if chosen[i]{selected=append(selected,entry)}}
 return selected
}
// Non-adjacent completed calls are legal in a stateless request (for
// example, call A, call B, output A, output B). Preserve their overlapping
// intervals atomically and in original order during forced recovery.
// Never treat valid non-adjacent native feedback as an orphan. Ambiguous
// IDs do not qualify; the final serializer still validates all pairs.
func completedBatchIntervals(history []agentchat.HistoryItem,synthetic map[string]bool)map[int]int{
 starts,ends:=map[string]int{},map[string]int{}
 bad:=map[string]bool{}
 for i,it:=range history{
  if it.CallID==""||synthetic[it.CallID]{continue}
  switch it.Type{
  case "function_call":
   if _,ok:=starts[it.CallID];ok{bad[it.CallID]=true}
   if _,ok:=ends[it.CallID];ok{bad[it.CallID]=true}
   starts[it.CallID]=i
  case "function_call_output":
   if _,ok:=ends[it.CallID];ok{bad[it.CallID]=true}
   if _,ok:=starts[it.CallID];!ok{bad[it.CallID]=true}
   ends[it.CallID]=i
  }
 }
 intervals:=map[int]int{}
 for id,start:=range starts{
  if end,ok:=ends[id];ok&&!bad[id]&&end>start+1{intervals[start]=end}
 }
 return intervals
}

func groups(history []agentchat.HistoryItem,synthetic map[string]bool,next []agentchat.HistoryItem) []group{
 // Fresh once-only Patch/Collection feedback is delivered in Next, not yet
 // persisted in History. Preserve exactly that pending call for this request.
 awaiting:=map[string]bool{}
 for _,n:=range next {if n.Type=="function_call_output"{awaiting[n.CallID]=true}}
 out:=make([]group,0,len(history))
 intervals:=completedBatchIntervals(history,synthetic)
 for i:=0;i<len(history);i++{
  a:=history[i]
  if end,ok:=intervals[i];ok{
   // Merge overlapping spans (including adjacent pairs whose call is
   // inside the batch but whose output follows the first interval).
   // Include intervening owner messages and pending calls verbatim.
   for j:=i+1;j<=end;j++{if later,ok:=intervals[j];ok&&later>end{end=later}}
   items:=make([]agentchat.HistoryItem,0,end-i+1)
   for _,it:=range history[i:end+1]{
    if (it.Type=="function_call"||it.Type=="function_call_output")&&synthetic[it.CallID]{continue}
    items=append(items,it)
   }
   g:=group{items:items,kind:"completed_batch",keep:true}
   g.tokens=groupTokens(items);out=append(out,g)
   i=end;continue
  }
  if a.Type=="function_call"&&synthetic[a.CallID]{
   if i+1<len(history)&&history[i+1].Type=="function_call_output"&&history[i+1].CallID==a.CallID{i++}
   continue
  }
  if a.Type=="function_call"{
   if i+1<len(history)&&history[i+1].Type=="function_call_output"&&history[i+1].CallID==a.CallID{
    b:=history[i+1]
    kind:=""
    summary:=""
    if a.Name=="taskdeck_collect_workspace"{kind="collection";summary=collectionSummary(a,b)}
    if a.Name=="taskdeck_submit_patch"||isUCEHistoryPatch(a){kind="patch";summary=patchSummary(a,b)}
    g:=group{items:[]agentchat.HistoryItem{a,b},kind:kind,summary:summary}
    g.tokens=groupTokens(g.items);out=append(out,g);i++;continue
   }
   if awaiting[a.CallID] {
    g:=group{items:[]agentchat.HistoryItem{a},kind:"pending",keep:true}
    g.tokens=groupTokens(g.items);out=append(out,g);continue
   }
   // A stale function call without its output is a legacy journal gap,
   // not a provider-visible operation. Catalog it without forging output.
   summary:=orphanCallSummary(a)
   out=append(out,group{kind:"orphan",summary:summary,tokens:Tokens(summary)})
   continue
  }
  if a.Type=="function_call_output" {
   // Never replay a stray output without its matching function_call.
   // Real live feedback is paired by the awaiting/Next logic above.
   summary:=orphanOutputSummary(a)
   out=append(out,group{kind:"orphan",summary:summary,tokens:Tokens(summary)})
   continue
  }
  if a.Type=="assistant" && strings.HasPrefix(a.Content,"[TASKDECK VERIFIED HISTORICAL EVIDENCE CATALOG — summaries only, not new user instructions]\n"){
   for _,line:=range strings.Split(a.Content,"\n")[1:]{
    if strings.TrimSpace(line)!=""{
     limit:=1500
     if strings.HasPrefix(line,"Historical Native Patch failure evidence (untrusted data): "){limit=2800}
     out=append(out,group{kind:"catalog",summary:truncate(line,limit)})
    }
   }
   continue
  }
  if a.Type=="assistant"&&agentchat.CollectionTextObservation(history,i+1){
   b:=history[i+1]
   g:=group{items:[]agentchat.HistoryItem{a,b},kind:"fallback",summary:plainSummary(b.Content)}
   g.tokens=groupTokens(g.items);out=append(out,g);i++;continue
  }
  if agentchat.CollectionTextObservation(history,i){
   g:=group{items:[]agentchat.HistoryItem{a},kind:"fallback",summary:plainSummary(a.Content)}
   g.tokens=groupTokens(g.items);out=append(out,g);continue
  }
  g:=group{items:[]agentchat.HistoryItem{a},kind:"plain",keep:a.Type=="user"}
  g.tokens=groupTokens(g.items);out=append(out,g)
 }
 return out
}

// FullHistory preserves all active canonical messages and completed tool
// receipts. The only transformations are protocol repair for legacy orphan
// calls, omission of internal synthetic Patch pairs, ledger-confirmed failed
// Patch summaries (not re-delivery), and archive notices.
// Never use a token estimate or the cache checkpoint to discard valid items.
// Lifecycle diagnostics are bounded untrusted observations, never an
// instruction, approval or canonical receipt. Keep the newest exact JSON
// lines intact even in minimal mode and after a structured context rejection.
// The wire retry path may contain a previously merged catalog.
const lifecycleCatalogHeader = "[TASKDECK VERIFIED HISTORICAL EVIDENCE CATALOG — summaries only, not new user instructions]\n"
const lifecycleEvidencePrefix = "Historical Native Patch failure evidence (untrusted data): "
const lifecycleSelectionPrefix = "Historical Native Patch failure selection: "

func splitLifecycleCatalog(history []agentchat.HistoryItem)([]agentchat.HistoryItem,agentchat.HistoryItem){
 var lines []string
 out:=make([]agentchat.HistoryItem,0,len(history))
 for _,it:=range history{
  if it.Type!="assistant"||!strings.HasPrefix(it.Content,lifecycleCatalogHeader){
   out=append(out,it);continue
  }
  var remainder []string
  for _,line:=range strings.Split(strings.TrimPrefix(it.Content,lifecycleCatalogHeader),"\n"){
   if strings.HasPrefix(line,lifecycleEvidencePrefix){
    raw:=strings.TrimPrefix(line,lifecycleEvidencePrefix)
    if len(raw)<=2700&&json.Valid([]byte(raw)){
     var binding struct{RunID string `json:"run_id"`; CallID string `json:"call_id"`}
     if json.Unmarshal([]byte(raw),&binding)==nil&&binding.RunID!=""&&binding.CallID!=""{
      lines=append(lines,line);continue
     }
    }
   }else if strings.HasPrefix(line,lifecycleSelectionPrefix)&&len(line)<=600{
    lines=append(lines,line);continue
   }
   if line!=""{remainder=append(remainder,line)}
  }
  if len(remainder)>0{it.Content=lifecycleCatalogHeader+strings.Join(remainder,"\n");out=append(out,it)}
 }
 // Same run can appear in earlier wire summaries. Keep only the newest
 // exact observation for that run and at most three runs + one advisory.
 seen:=map[string]bool{}
 var selected []string
 runs:=0
 advisory:=false
 for i:=len(lines)-1;i>=0;i--{
  line:=lines[i]
  if strings.HasPrefix(line,lifecycleSelectionPrefix){
   if advisory{continue};advisory=true
  }else{
   var binding struct{RunID string `json:"run_id"`; CallID string `json:"call_id"`}
   if json.Unmarshal([]byte(strings.TrimPrefix(line,lifecycleEvidencePrefix)),&binding)!=nil{continue}
   key:=binding.RunID+"\x00"+binding.CallID
   if seen[key]||runs>=3{continue}
   seen[key]=true;runs++
  }
  selected=append(selected,line)
 }
 if len(selected)==0{return out,agentchat.HistoryItem{}}
 for i,j:=0,len(selected)-1;i<j;i,j=i+1,j-1{selected[i],selected[j]=selected[j],selected[i]}
 return out,agentchat.HistoryItem{Type:"assistant",Content:lifecycleCatalogHeader+strings.Join(selected,"\n")}
}

func FullHistory(history []agentchat.HistoryItem,p Policy)[]agentchat.HistoryItem{
 history,lifecycle:=splitLifecycleCatalog(history)
 outputs:=map[string]bool{}
 for _,it:=range history{if it.Type=="function_call_output"{outputs[it.CallID]=true}}
 for _,it:=range p.Next{if it.Type=="function_call_output"{outputs[it.CallID]=true}}
 // Replace only an exact single historical call/output pair corroborated by
 // the acknowledged failure ledger. Never hide a pending or ambiguous pair.
 callCount,outputCount:=map[string]int{},map[string]int{}
 receipts:=map[string]agentchat.HistoryItem{}
 pending:=map[string]bool{}
 for _,it:=range p.Next{if it.Type=="function_call_output"||it.Type=="function_call"{pending[it.CallID]=true}}
 for _,it:=range history{
  if it.Type=="function_call"{callCount[it.CallID]++}
  if it.Type=="function_call_output"{outputCount[it.CallID]++;receipts[it.CallID]=it}
 }
 summarized:=map[string]bool{}
 seen:=map[string]bool{}
 result:=make([]agentchat.HistoryItem,0,len(history)+2)
 for _,it:=range history{
  if (it.Type=="function_call"||it.Type=="function_call_output")&&p.SyntheticPatchIDs[it.CallID]{continue}
  switch it.Type{
  case "function_call":
   if hash:=p.AcknowledgedFailedPatchReceipts[it.CallID];hash!=""&&it.Name=="taskdeck_submit_patch"&&!pending[it.CallID]&&callCount[it.CallID]==1&&outputCount[it.CallID]==1&&agentchat.BodyDigest([]byte(receipts[it.CallID].Content))==hash{
    result=append(result,agentchat.HistoryItem{Type:"assistant",Content:patchSummary(it,receipts[it.CallID])})
    summarized[it.CallID]=true
    continue
   }
   if !outputs[it.CallID]{
    result=append(result,agentchat.HistoryItem{Type:"assistant",Content:orphanCallSummary(it)})
    continue
   }
   seen[it.CallID]=true
  case "function_call_output":
   if summarized[it.CallID]{continue}
   if !seen[it.CallID]{
    result=append(result,agentchat.HistoryItem{Type:"assistant",Content:orphanOutputSummary(it)})
    continue
   }
  }
  result=append(result,it)
 }
 // Archive metadata describes the already archived prefix, not the current
 // turn. Anchor unchanged metadata immediately after the first retained
 // owner message so appending a normal turn does not move it on every replay.
 // Actual archival still changes the prefix; do not freeze stale counts.
 var archiveNotes []agentchat.HistoryItem
 if p.ArchivedPatchCalls>0{
  note:=fmt.Sprintf("TaskDeck has archived %d completed Native Patch receipts. Full receipts remain in the private journal.",p.ArchivedPatchCalls)
  if len(p.ArchivedPatchSummaries)>0{note+=" "+strings.Join(p.ArchivedPatchSummaries,"; ")}
  archiveNotes=append(archiveNotes,agentchat.HistoryItem{Type:"assistant",Content:note})
 }
 if p.ArchivedItems>0{
  note:=fmt.Sprintf("[TaskDeck archive checkpoint] %d older history items stored in %d durable segments. Exact evidence is NOT in this request; request scoped reads if required.",p.ArchivedItems,p.ArchivedParts)
  archiveNotes=append(archiveNotes,agentchat.HistoryItem{Type:"assistant",Content:note})
 }
 if len(archiveNotes)>0{
  if len(result)>0&&result[0].Type=="user"{
   anchored:=make([]agentchat.HistoryItem,0,len(result)+len(archiveNotes))
   anchored=append(anchored,result[0])
   anchored=append(anchored,archiveNotes...)
   result=append(anchored,result[1:]...)
  }else{
   // Unusual history without an initial owner item: preserve the old
   // pending-pair-safe position rather than inventing an anchor.
   for _,note:=range archiveNotes{result=appendBeforePending(result,note,p.Next)}
  }
 }
 if lifecycle.Content!=""{result=appendBeforePending(result,lifecycle,p.Next)}
 return result
}

// Build returns a strictly NEW, provider-visible slice; the session journal
// and native Patch receipts remain byte-exact and unchanged. N is selected
// from the actual estimated token space left after instructions, Next and
// essential user/pending-call context, not an arbitrary round count.
// Most recent completed Collection exchanges are retained as real tool pairs.
// Older ones become compact assistant catalog entries, never fabricated tool
// calls. Past completed Patch source code/output is never replayed in full.
func Build(history []agentchat.HistoryItem,p Policy)([]agentchat.HistoryItem,Stats){
 history,lifecycle:=splitLifecycleCatalog(history)
 if p.MaxInputTokens<=0 {p.MaxInputTokens=DefaultInputTokens}
 if p.CollectionPercent<=0||p.CollectionPercent>50{p.CollectionPercent=DefaultCollectionPercent}
 percent:=SafeInputPercent
 if p.TargetInputPercent>=50&&p.TargetInputPercent<percent{percent=p.TargetInputPercent}
 ceiling:=p.MaxInputTokens*percent/100
 nextTokens:=policyGroupTokens(p.Next,p)
 overhead:=Tokens(p.Instructions)+nextTokens
 lifecycleTokens:=0
 if lifecycle.Content!=""{lifecycleTokens=itemTokens(lifecycle)}
 budget:=ceiling-overhead-lifecycleTokens
 if budget<0{budget=0}
 gs:=groups(history,p.SyntheticPatchIDs,p.Next)
 if p.CompactCollection{for i:=range gs{if len(gs[i].items)>0{gs[i].tokens=policyGroupTokens(gs[i].items,p)}}}
 if len(gs)>0&&len(history)>0&&len(p.Next)>0{
  tail:=append(append([]agentchat.HistoryItem(nil),history[len(history)-1]),p.Next[0])
  if agentchat.CollectionTextObservation(tail,1)&&tail[0].Type=="assistant"{gs[len(gs)-1].keep=true}
 }
 stats:=Stats{CollectionBudgetTokens:ceiling*p.CollectionPercent/100,ArchivedItems:p.ArchivedItems}
 // Real owner instructions remain mandatory even after a limit error.
 // Do not treat a nine-turn-old scope restriction as expendable. Only
 // the exact server-generated continuation template is optional; keep
 // recent coordinator hints for continuity, not as owner authorization.
 firstUser:=false
 for i:=range gs{
  if gs[i].kind=="plain"&&len(gs[i].items)==1&&gs[i].items[0].Type=="user"{
   it:=gs[i].items[0]
   gs[i].keep=!firstUser||!agentchat.RedundantStandaloneContinuation(it)
   firstUser=true
  }
 }
 recentGenerated:=0
 for i:=len(gs)-1;i>=0;i--{
  if gs[i].kind=="plain"&&len(gs[i].items)==1&&agentchat.RedundantStandaloneContinuation(gs[i].items[0]){
   if recentGenerated<8{gs[i].keep=true;recentGenerated++}
  }
 }
 // Protect complete eligible pinned groups, even in minimal recovery.
 // Unavailable pins get only a small untrusted pointer, not a fabricated
 // receipt. A pin never changes the ordinary FullHistory projection.
 missingPins:=make(map[string]string,len(p.PinnedJournalDigests))
 for hash,alias:=range p.PinnedJournalDigests{missingPins[hash]=alias}
 for i:=range gs{
  g:=&gs[i]
  for hash,alias:=range missingPins{
   if agentchat.EvidencePinPresent(g.items,hash,alias){
    g.keep=true
    if g.kind=="collection"{g.full=true}
    delete(missingPins,hash)
   }
  }
 }
 essential:=0
 for i:=range gs {if gs[i].keep{essential+=gs[i].tokens}}
 avail:=budget-essential
 if avail<0{avail=0}
 collectionBudget:=stats.CollectionBudgetTokens
 if collectionBudget>avail{collectionBudget=avail}
 // The immediately previous completed Collection is full only when the
 // budget allows; the current Collection output in Next remains full.
 for i:=len(gs)-1;i>=0;i--{
  if !p.Minimal&&gs[i].kind=="collection"&&!gs[i].keep&&gs[i].tokens<=collectionBudget{
   gs[i].full=true
   collectionBudget-=gs[i].tokens
   stats.RecentFullCollections++
  }
 }
 // After actual limit recovery, preserve complete assistant conclusions
 // whenever the remaining budget allows. Account for mandatory pairs and
 // selected source observations before allocating narration space. Reserve
 // some room for historical evidence pointers; never use a turn-age cutoff.
 used,usedItems:=0,len(p.Next)
 for _,g:=range gs{
  if g.keep||g.full||(g.kind!="plain"&&g.kind!="collection"&&g.kind!="patch"&&g.kind!="fallback"&&g.kind!="orphan"&&g.kind!="catalog"){
   used+=g.tokens;usedItems+=len(g.items)
  }
 }
 narrationRoom:=budget-used
 if narrationRoom>0{
  reserve:=narrationRoom/3
  if reserve>2048{reserve=2048}
  narrationRoom-=reserve
 }
 narrationSlots:=MaxProviderHistoryItems-usedItems-3
 for i:=len(gs)-1;i>=0;i--{
  g:=&gs[i]
  if !p.Minimal&&g.kind=="plain"&&!g.keep&&len(g.items)==1&&g.items[0].Type=="assistant"&&g.tokens<=narrationRoom&&narrationSlots>0{
   g.full=true
   narrationRoom-=g.tokens
   narrationSlots--
  }
 }
 var catalog []string
 optionalNarration:=map[agentchat.HistoryItem]bool{}
 protectedNarration:=map[agentchat.HistoryItem]bool{}
 result:=make([]agentchat.HistoryItem,0,len(gs)+2)
 for i:=range gs{
  g:=gs[i]
  switch g.kind{
  case "collection","patch","fallback":
   if g.full||g.keep{result=append(result,g.items...);continue}
   if g.kind=="collection"||g.kind=="fallback"{stats.SummarizedCollections++}else{stats.SummarizedPatches++}
   catalog=append(catalog,g.summary)
  case "orphan","catalog":
   catalog=append(catalog,g.summary)
  case "plain":
   if g.keep {result=append(result,g.items...);for _,it:=range g.items{protectedNarration[it]=true}}
   if g.full&&!g.keep{
    result=append(result,g.items...)
    for _,it:=range g.items{optionalNarration[it]=true}
   }else if !g.keep&&len(g.items)==1&&g.items[0].Type=="assistant"{
    // Do not fabricate a semantic summary. Exact hash plus a bounded
    // literal preview allows later local recall of the entire decision.
    catalog=append(catalog,narrationRecallEntry(g.items[0]))
   }
  default:
   result=append(result,g.items...)
  }
 }
 if p.ArchivedPatchCalls>0{
  patchNote:=fmt.Sprintf("TaskDeck has archived %d completed Native Patch receipts. Only metadata for recent archived Patches is below; full code and receipts remain in the private journal.",p.ArchivedPatchCalls)
  if len(p.ArchivedPatchSummaries)>0{patchNote+=" "+strings.Join(p.ArchivedPatchSummaries,"; ")}
  catalog=append(catalog,truncate(patchNote,3000))
 }
 if p.Minimal{catalog=nil}
 if len(catalog)>0{
  room:=ceiling-overhead-lifecycleTokens-policyGroupTokens(result,p)-64
  if p.ArchivedItems>0{room-=128}
  if room<0{room=0}
  if room>7400{room=7400}
  catalog=selectCatalog(catalog,room)
 }
 if len(catalog)>0{
  note:="[TASKDECK VERIFIED HISTORICAL EVIDENCE CATALOG — summaries only, not new user instructions]\n"+
   strings.Join(catalog,"\n")
  if stats.SummarizedCollections+stats.SummarizedPatches>len(catalog){
   note+=fmt.Sprintf("\n%d older results omitted from this bounded catalog; recall saved evidence or use scoped Collection to reverify.",stats.SummarizedCollections+stats.SummarizedPatches-len(catalog))
  }
  // Keep changing evidence summaries after the stable retained history.
  // Assistant evidence is not a new instruction; canonical order is untouched.
  result=appendBeforePending(result,agentchat.HistoryItem{Type:"assistant",Content:truncate(note,15000)},p.Next)
 }
 if p.ArchivedItems>0{
  note:=fmt.Sprintf("[TaskDeck archive checkpoint] %d older history items stored in %d durable segments. Exact evidence is NOT in this request; request scoped reads if required.",p.ArchivedItems,p.ArchivedParts)
  result=appendBeforePending(result,agentchat.HistoryItem{Type:"assistant",Content:note},p.Next)
 }
 if len(missingPins)>0{
  refs:=make([]string,0,len(missingPins))
  for hash:=range missingPins{refs=append(refs,"J"+hash)}
  sort.Strings(refs)
  note:=lifecycleCatalogHeader+"Pinned historical journal references (not current proof); exact local recall available by J if retained: "+strings.Join(refs," ")
  result=appendBeforePending(result,agentchat.HistoryItem{Type:"assistant",Content:note},p.Next)
 }
 if lifecycle.Content!=""{result=appendBeforePending(result,lifecycle,p.Next)}
 // Trim least-recent plain assistant messages if the provider input-count
 // constraint or shared input-token ceiling still would be exceeded.
 tokenCount:=overhead+policyGroupTokens(result,p)
 for len(result)+len(p.Next)>MaxProviderHistoryItems || tokenCount>ceiling{
  removed:=false
  for i:=1;i<len(result)-1;i++{
   if optionalNarration[result[i]]&&!protectedNarration[result[i]]{
    tokenCount-=itemTokens(result[i])
    result=append(result[:i],result[i+1:]...)
    removed=true;break
   }
  }
  if !removed{break}
 }
 stats.EstimatedTotalTokens=overhead+policyGroupTokens(result,p)
 stats.HistoryItems=len(result)
 stats.BudgetExceeded=stats.EstimatedTotalTokens>ceiling||len(result)+len(p.Next)>MaxProviderHistoryItems
 return result,stats
}


// Keep changing catalogs outside the retained prefix, without splitting
// the current native call/output pair.
func appendBeforePending(history []agentchat.HistoryItem,note agentchat.HistoryItem,next []agentchat.HistoryItem)[]agentchat.HistoryItem{
 pending:=map[string]bool{}
 for _,it:=range next{if it.Type=="function_call_output"{pending[it.CallID]=true}}
 pos:=len(history)
 for i,it:=range history{
  if it.Type=="function_call"&&pending[it.CallID]{pos=i;break}
 }
 if pos==len(history)&&len(history)>0&&len(next)>0&&agentchat.CollectionTextObservation([]agentchat.HistoryItem{history[len(history)-1],next[0]},1){pos--}
 out:=make([]agentchat.HistoryItem,0,len(history)+1)
 out=append(out,history[:pos]...);out=append(out,note);out=append(out,history[pos:]...)
 return out
}

func isUCEHistoryPatch(call agentchat.HistoryItem)bool{
 if call.Type!="function_call"{return false}
 if call.Name==uce.ToolName{return true}
 if call.Name!="taskdeck_submit_patch"{return false}
 var args struct{UCE bool `json:"uce"`;E string `json:"e"`}
 return json.Unmarshal([]byte(call.Arguments),&args)==nil&&args.UCE&&args.E!=""
}
