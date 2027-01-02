package agentchat

import (
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "io"
 "path"
 "regexp"
 "strings"
 "time"
 "unicode/utf8"
)

const (
 TurnInProgress = "IN_PROGRESS"
 TurnNeedsContinuation = "NEEDS_CONTINUATION"
 TurnWaitingTool = "WAITING_TOOL"
 TurnBlocked = "BLOCKED"
 TurnClaimedComplete = "CLAIMED_COMPLETE"
 TurnUnknown = "UNKNOWN"
 // Diagnostic warning threshold only; never use for scheduling or admission.
 // The old exported name is retained for source compatibility.
 MaxContinuationNoWorkTurns = 5
 // Bound persisted advisory text independently from the status enum.
 MaxTurnNextActionBytes = 4096
 maxTurnProgressBlockBytes = 16 << 10
 maxTurnEvidenceRefs = 8 // stored advisory sample, not a parser admission limit
)

// TurnContinuation is an untrusted provider-turn advisory and a trusted,
// server-owned scheduling ledger. Neither its metadata nor a model assertion
// grants a native tool permission or a task-plan acceptance.
type TurnContinuation struct {
 Disposition string `json:"disposition"`
 NextAction string `json:"next_action,omitempty"`
 CheckpointPath string `json:"checkpoint_path,omitempty"`
 EvidenceRefs []string `json:"evidence_refs,omitempty"`
 Reason string `json:"reason,omitempty"`
 ResponseDigest string `json:"response_digest,omitempty"`
 ProgressSignature string `json:"progress_signature,omitempty"`
 RepeatedTurns int `json:"repeated_turns,omitempty"`
 NoProgressTurns int `json:"no_progress_turns,omitempty"`
 LastWorkSignature string `json:"last_work_signature,omitempty"`
 LastWorkSignatureVersion int `json:"last_work_signature_version,omitempty"`
 LastContinuationKey string `json:"last_continuation_key,omitempty"`
 RetryStreak int `json:"retry_streak,omitempty"`
 NextRetryAt *time.Time `json:"next_retry_at,omitempty"`
}
type declaredTurnProgress struct {
 Status string `json:"status"`
 NextAction string `json:"next_action,omitempty"`
 CheckpointPath string `json:"checkpoint_path,omitempty"`
 EvidenceRefs []string `json:"evidence_refs,omitempty"`
 // Legacy model prose is display-only. Never copy it into evidence references
 // or the trusted continuation ledger. The bounded original stays in history.
 Evidence []string `json:"evidence,omitempty"`
}
var progressFence=regexp.MustCompile(`(?is)\x60{3}taskdeck-progress[ \t]*\r?\n([\s\S]+?)\r?\n\x60{3}`)
var progressWhitespace=regexp.MustCompile(`[[:space:]]+`)
var repeatedPunctuation=regexp.MustCompile(`[[:punct:]]+`)
var progressIncomplete=regexp.MustCompile(`(?i)(chưa hoàn tất|chưa hoàn thành|chưa xong|vẫn chưa|còn phải|cần kiểm tiếp|not (yet )?(finished|complete|done)|unfinished|incomplete|remaining (work|items|cases)|still (pending|working)|work remains)`)
var progressNext=regexp.MustCompile(`(?i)(bước tiếp theo|bước kế tiếp|tiếp theo|lần tiếp|next steps?|next action|continue with|sẽ tiếp tục)`)
var progressTaskLead=regexp.MustCompile(`(?i)^(?:tiếp tục|đang tiếp tục|continue|continuing(?: with)?)\s+[a-z][a-z0-9]*(?:[.-][a-z0-9]+)+\s*[:：—-]`)
var progressBlocked=regexp.MustCompile(`(?i)(bị chặn|không thể tiếp tục do|đang chờ phê duyệt|\bblocked\b|cannot proceed without|awaiting approval)`)
var progressComplete=regexp.MustCompile(`(?i)(đã hoàn (tất|thành) toàn bộ|đã hoàn thành tất cả|all (tasks|steps|work) (are )?(done|complete)|task (is )?complete|fully completed)`)

// Prose is advisory. Separate reported test/capability observations from
// the task's present disposition. Unrecognized mixed prose gets a bounded
// status check, never a native permission or an assumed completion.
var progressSentenceBoundary=regexp.MustCompile(`[.!?][ \t]+|\r?\n`)
var progressEvidenceLead=regexp.MustCompile(`(?i)^(?:[-* \t]*)(?:(?:các |những )?(?:ca kiểm(?: thử)?|bài kiểm thử|kiểm thử|test(?:s| cases?)?|regression tests?|assertions?|checks?)\b|(?:PASS|FAIL)[ :])`)
var progressEvidenceVerb=regexp.MustCompile(`(?i)(xác nhận|cho thấy|kiểm chứng|confirm(?:s|ed)?|verif(?:y|ies|ied)|show(?:s|ed)?|assert(?:s|ed)?|demonstrat(?:e|es|ed))`)
var progressCapabilityLead=regexp.MustCompile(`(?i)^(?:[-* \t]*)(?:(?:các |những )?(?:lệnh|chức năng|thao tác|commands?|operations?|features?|capabilities?)[ \t]+|(?:\x60?[a-z][a-z0-9_-]*\x60?[ \t]*,[ \t]*)+\x60?[a-z][a-z0-9_-]*\x60?)`)
var progressCapabilityCondition=regexp.MustCompile(`(?i)(trả mã|exit(?: code| status)?|return(?:s|ed)? (?:code|status)|khi |when |unless |by design|có chủ đích|intentionally)`)
var progressHardBlocker=regexp.MustCompile(`(?i)(không thể tiếp tục|đang chờ phê duyệt|đang chờ (?:người dùng|bạn)|awaiting approval|cannot proceed|can't proceed|waiting for (?:your|owner|user) (?:approval|decision|input)|(?:toàn bộ|công việc|nhiệm vụ|task|entire task|whole task|I am|I'm|tôi đang|tôi)\s+(?:(?:is|are|am|đang|vẫn)\s+)*(?:bị chặn|blocked)|^(?:[-* \t]*)(?:blocked by|bị chặn (?:do|bởi)))`)
var progressOwnerWait=regexp.MustCompile(`(?i)(?:cần|phải) (?:bạn|người dùng|chủ dự án) (?:phê duyệt|xác nhận|cung cấp|quyết định)|(?:need|require)(?:s)? (?:your|owner|user) (?:approval|decision|input|credentials)`)

func turnReportTail(text string)string{
 if len(text)>3500{return text[len(text)-3500:]}
 return text
}

// Only remove a complete observation sentence. A real owner wait or
// explicit task-wide blocker in that same sentence is never suppressed.
func withoutReportedBlockers(tail string)string{
 parts:=progressSentenceBoundary.Split(tail,-1)
 for i,part:=range parts{
  part=strings.TrimSpace(part)
  if !progressBlocked.MatchString(part)||progressHardBlocker.MatchString(part)||progressOwnerWait.MatchString(part){continue}
  if (progressEvidenceLead.MatchString(part)&&progressEvidenceVerb.MatchString(part))||
   (progressCapabilityLead.MatchString(part)&&progressCapabilityCondition.MatchString(part)){
   parts[i]=""
  }
 }
 return strings.Join(parts,"\n")
}

func hasHardTurnBlocker(text string)bool{
 for _,part:=range progressSentenceBoundary.Split(text,-1){
  if progressHardBlocker.MatchString(strings.TrimSpace(part))||progressOwnerWait.MatchString(part){return true}
 }
 return false
}

// The marker is a canonical user-history item, not a model-controlled
// counter. One ambiguous-prose status check per latest user turn; any
// genuine new owner/continuation turn can establish a new checkpoint.
// The verified-no-work brake normally caps ambiguous recovery. For
// standalone continuation only, a just-acknowledged native success can
// support one advisory status check despite a stale no-work counter.
// This is not verified objective progress and never resets the counter.
const AmbiguousTurnStatusCheckPrefix="TaskDeck user-authorized ambiguous task status check for the ORIGINAL task."
const AmbiguousTurnStatusCheckMessage=AmbiguousTurnStatusCheckPrefix+" Do not execute tools or repeat native requests in this status check. Distinguish reported test results and local capability limits from a blocker of the whole task. Review the original goal and existing evidence. Return exactly one fenced taskdeck-progress JSON block with status and next_action only: NEEDS_CONTINUATION or IN_PROGRESS with a concrete independently feasible next action; CLAIMED_COMPLETE only if the original goal is satisfied; BLOCKED with the precise missing prerequisite if no permitted work remains. Never infer new approval."

const UnknownCollectionStatusCheckMessage="TaskDeck user-authorized task status check for the ORIGINAL conversation. The last native COLLECT result has already been delivered and the provider reply did not establish task completion or a next action. Do not repeat the COLLECT or execute any tool in this status check. Review the original user goal and existing evidence, then return exactly one fenced taskdeck-progress JSON block. If work remains, use IN_PROGRESS or NEEDS_CONTINUATION with a concrete next_action. If the goal is fully satisfied, use CLAIMED_COMPLETE. If genuinely blocked, use BLOCKED with the precise reason in next_action. Return only the two JSON keys status and next_action; omit evidence, evidence_refs and all other fields. Do not invent evidence or claim completion from transport success."

// Exact server-authored marker, durable in canonical user history, survives
// PREPARED recovery and provider switching. Matching it can only reduce
// authority; it never grants a tool or native execution permission.
func IsStandaloneStatusCheckMessage(text string)bool{
 return text==AmbiguousTurnStatusCheckMessage||text==UnknownCollectionStatusCheckMessage
}
func StandaloneStatusCheckTurn(x Session)bool{
 if x.Owner!="local"||x.TaskPlan!=nil||x.ProviderRun==nil||x.ProviderRun.Kind!="message"{return false}
 for i:=len(x.History)-1;i>=0;i--{
  if x.History[i].Type=="user"{return x.History[i].OriginRunID==""&&IsStandaloneStatusCheckMessage(x.History[i].Content)}
 }
 return false
}

// A status-only result cannot propose a tool or provide objective evidence.
// The Markdown label is presentation, not authority. Only an entire two-key
// object is accepted: raw JSON, or one taskdeck-progress/json/plain fence.
var statusOnlyFence=regexp.MustCompile(`(?is)^\x60{3}(?:taskdeck-progress|json)?[ \t]*\r?\n([\s\S]+?)\r?\n\x60{3}$`)

func parseStandaloneStatusCheckResponse(text string)(declaredTurnProgress,bool){
 raw:=strings.TrimSpace(text)
 if m:=statusOnlyFence.FindStringSubmatch(raw);m!=nil{raw=m[1]}
 if len(raw)>maxTurnProgressBlockBytes{return declaredTurnProgress{},false}
 dec:=json.NewDecoder(strings.NewReader(raw))
 start,err:=dec.Token();if err!=nil||start!=json.Delim('{'){return declaredTurnProgress{},false}
 var d declaredTurnProgress
 seen:=map[string]bool{}
 for dec.More(){
  tok,err:=dec.Token();key,ok:=tok.(string)
  if err!=nil||!ok||seen[key]||(key!="status"&&key!="next_action"){return declaredTurnProgress{},false}
  seen[key]=true
  var value *string
  if dec.Decode(&value)!=nil||value==nil{return declaredTurnProgress{},false}
  if key=="status"{d.Status=*value}else{d.NextAction=strings.TrimSpace(*value)}
 }
 if end,err:=dec.Token();err!=nil||end!=json.Delim('}')||!seen["status"]||!seen["next_action"]{return declaredTurnProgress{},false}
 var extra any
 if dec.Decode(&extra)!=io.EOF{return declaredTurnProgress{},false}
 if len(d.NextAction)>MaxTurnNextActionBytes{
  const suffix=" [next_action truncated; consult the original assistant response]"
  d.NextAction=truncateTurnUTF8(d.NextAction,MaxTurnNextActionBytes-len(suffix))+suffix
 }
 switch d.Status{
 case TurnInProgress,TurnNeedsContinuation,TurnBlocked:return d,d.NextAction!=""
 case TurnClaimedComplete,TurnUnknown:return d,true
 }
 return declaredTurnProgress{},false
}

// A provider may finish an explanatory report with an ordinary JSON fence
// rather than the advertised taskdeck-progress label. Accept only the strict
// two-key BLOCKED object at the end: this can pause scheduling, but cannot
// complete a task, authorize tools or promote arbitrary JSON to progress.
// Track outer Markdown fences so embedded code examples are not directives.
var terminalProgressFence=regexp.MustCompile("^ {0,3}(`{3,}|~{3,})([^\\r\\n]*)$")
var blockerExampleLead=regexp.MustCompile(`(?i)^(?:[-*# \t]*)(?:example|for example|sample|ví dụ|mẫu|e\.g\.)(?:[ :：]|$)`)

func parseTerminalBlockedProgress(text string)(declaredTurnProgress,bool){
 raw:=strings.TrimSpace(text)
 if d,ok:=parseStandaloneStatusCheckResponse(raw);ok&&d.Status==TurnBlocked{return d,true}
 lines:=strings.Split(raw,"\n")
 start:=-1
 marker:=""
 for i,line:=range lines{
  m:=terminalProgressFence.FindStringSubmatch(strings.TrimRight(line,"\r"))
  if m==nil{continue}
  if marker==""{
   marker=m[1];start=i
   continue
  }
  if m[1][0]!=marker[0]||len(m[1])<len(marker)||strings.TrimSpace(m[2])!=""{continue}
  if i==len(lines)-1&&marker=="```"{
   for j:=start-1;j>=0;j--{
    lead:=strings.TrimSpace(lines[j])
    if lead==""{continue}
    if blockerExampleLead.MatchString(lead){return declaredTurnProgress{},false}
    break
   }
   d,ok:=parseStandaloneStatusCheckResponse(strings.Join(lines[start:i+1],"\n"))
   if ok&&d.Status==TurnBlocked{return d,true}
  }
  marker="";start=-1
 }
 return declaredTurnProgress{},false
}

func ValidStandaloneStatusCheckResponse(text string)bool{
 _,ok:=parseStandaloneStatusCheckResponse(text);return ok
}

// Preserve exact canonical text/digest and the server counters. A mixed
// explanatory reply may only use the terminal BLOCKED compatibility path.
func RecordStandaloneStatusCheckDisposition(x *Session,text string)bool{
 d,ok:=parseStandaloneStatusCheckResponse(text)
 reason:="model_progress_metadata_unverified"
 if !ok{
  d,ok=parseTerminalBlockedProgress(text)
  reason="model_terminal_blocker_unverified"
 }
 if x==nil||!ok{return false}
 next:=&TurnContinuation{Disposition:d.Status,NextAction:d.NextAction,Reason:reason,ResponseDigest:turnHash(text)}
 next.ProgressSignature=turnHash(next.Disposition+"\n"+normalizedTurnAction(next.NextAction))
 recordTurnContinuation(x,next)
 return true
}

func AfterAmbiguousTurnStatusCheck(history []HistoryItem)bool{
 for i:=len(history)-1;i>=0;i--{
  if history[i].Type=="user"{return strings.HasPrefix(history[i].Content,AmbiguousTurnStatusCheckPrefix)||history[i].Content==UnknownCollectionStatusCheckMessage}
 }
 return false
}

func AmbiguousTurnStatusCheckAllowed(c *TurnContinuation,history []HistoryItem)bool{
 return c!=nil&&c.Disposition==TurnUnknown&&c.Reason=="ambiguous_blocker_report"&&
  !AfterAmbiguousTurnStatusCheck(history)
}

// Only the exact latest completed canonical assistant turn may qualify.
// The scheduler still checks owner consent, unresolved work and egress.
func AmbiguousBlockerRecheck(x Session)bool{
 c:=EffectiveTurnContinuation(x)
 if c==nil||x.Status!="completed"||x.ProviderRun==nil||x.ProviderRun.Phase!="completed"||len(x.History)==0{return false}
 last:=x.History[len(x.History)-1]
 if last.Type!="assistant"||last.OriginRunID!=""||turnHash(last.Content)!=c.ResponseDigest{return false}
 return AmbiguousTurnStatusCheckAllowed(c,x.History)||AcknowledgedSuccessAmbiguousRecheck(x)||NativeObservationAmbiguousRecheck(x)
}

// A completed native COLLECT observation may be unsuccessful, partial or
// compact; it is still a delivered observation, not an objective-progress
// receipt. Permit one status-only clarification at the historical no-work
// limit even when the model omitted next_action. Require the exact current
// canonical pair and server journal transitions, never a model claim.
func NativeObservationAmbiguousRecheck(x Session)bool{
 c:=EffectiveTurnContinuation(x)
 if x.TaskPlan!=nil||x.Owner!="local"||x.Archived||x.Status!="completed"||
  c==nil||c.Disposition!=TurnUnknown||c.Reason!="ambiguous_blocker_report"{return false}
 return exactCompletedNativeCollectionObservation(x,c)
}

// The latest canonical native call/output and ordered server events bind
// the observation to this completed provider turn. No model prose or
// wrapper PASS alone can establish this proof.
func exactCompletedNativeCollectionObservation(x Session,c *TurnContinuation)bool{
 r:=x.ProviderRun
 if c==nil||x.Status!="completed"||AfterAmbiguousTurnStatusCheck(x.History)||
  r==nil||r.Kind!="collection"||r.Phase!="completed"||r.CallID==""||len(x.History)<3{return false}
 n:=len(x.History)
 last,out,source:=x.History[n-1],x.History[n-2],x.History[n-3]
 if last.Type!="assistant"||last.OriginRunID!=""||turnHash(last.Content)!=c.ResponseDigest||
  out.Type!="function_call_output"||out.OriginRunID!=""||out.CallID!=r.CallID||out.Content==""||
  source.Type!="function_call"||source.Name!="taskdeck_collect_workspace"||source.OriginRunID!=""||source.CallID!=r.CallID{return false}
 sources,outputs:=0,0
 for _,item:=range x.History{
  if item.CallID!=r.CallID{continue}
  if item.OriginRunID!=""{return false}
  switch item.Type{case "function_call":sources++;case "function_call_output":outputs++;default:return false}
 }
 if sources!=1||outputs!=1{return false}
 // The native observation event explicitly excludes recall, validation
 // denials and database writes. Do not treat its result as a successful read.
 var nativeSeq,observedSeq uint64
 for _,event:=range x.Events{
  if event.CallID!=r.CallID{continue}
  switch event.Kind{
  case "native_collect_observed": if nativeSeq!=0{return false};nativeSeq=event.Seq
  case "collect_observed": if observedSeq!=0{return false};observedSeq=event.Seq
  }
 }
 return nativeSeq>0&&observedSeq>nativeSeq
}

// A successful native operation does not prove that the original objective
// advanced (the CLP counters remain authoritative for that). It does prove
// that the latest ambiguous narration followed a delivered, terminal
// observation rather than five consecutive status-only responses. Admit a
// single fresh status-only question when a concrete next action is present.
// The canonical user marker prevents rearming on the answer; neither tool
// output nor native operation is replayed. No TaskPlan brake is relaxed.
func AcknowledgedSuccessAmbiguousRecheck(x Session)bool{
 c:=EffectiveTurnContinuation(x)
 r:=x.ProviderRun
 if x.TaskPlan!=nil||x.Owner!="local"||x.Archived||x.Status!="completed"||
  c==nil||c.Disposition!=TurnUnknown||c.Reason!="ambiguous_blocker_report"||
  AfterAmbiguousTurnStatusCheck(x.History)||r==nil||r.Phase!="completed"||r.CallID==""||
  len(x.History)<3{return false}
 n:=len(x.History)
 last,output:=x.History[n-1],x.History[n-2]
 if last.Type!="assistant"||last.OriginRunID!=""||turnHash(last.Content)!=c.ResponseDigest||
  output.Type!="function_call_output"||output.OriginRunID!=""||output.CallID!=r.CallID||output.Content==""{return false}
 source,receipts:=0,0
 sourceIsUCE:=false
 for _,item:=range x.History{
  if item.CallID!=r.CallID{continue}
  if item.OriginRunID!=""{return false}
  switch item.Type{
  case "function_call":
   if r.Kind=="feedback"&&(item.Name=="taskdeck_submit_patch"||item.Name=="taskdeck_edit")||
    r.Kind=="collection"&&item.Name=="taskdeck_collect_workspace"{source++;sourceIsUCE=item.Name=="taskdeck_edit"}else{return false}
  case "function_call_output":receipts++
  default:return false
  }
 }
 if source!=1||receipts!=1{return false}
 if r.Kind=="collection"{return c.NextAction!=""&&validateTaskCollectionObservation(output.Content,x.ProjectID)==nil}
 if r.Kind!="feedback"{return false}
 matches:=0
 for _,call:=range x.ToolCalls{
  if call.CallID!=r.CallID{continue}
  if call.Name!="taskdeck_submit_patch"||call.AgentRunID!=""||call.TextFallback||
   call.RunID==""||call.PatchSessionID==""||!validSHA256(call.PackageSHA256)||
   strings.TrimSpace(call.Result)!=output.Content||!statusCheckNativePatchSuccess(call,sourceIsUCE){return false}
  if c.NextAction==""&&!verifiedNativeSourceChangeEvent(x,call){return false}
  matches++
 }
 return matches==1
}

// This binding is emitted only by the local server after verified native
// before/after proof. It is not derived from provider text or wrapper PASS.
func NativeSourceChangeBinding(call ToolCallRecord)string{
 return ProviderPayloadDigest([]byte(call.RunID+"\n"+call.PackageSHA256))
}
func verifiedNativeSourceChangeEvent(x Session,call ToolCallRecord)bool{
 matches:=0
 digest:=NativeSourceChangeBinding(call)
 for _,ev:=range x.Events{
  if ev.Kind=="native_source_change_verified"&&ev.CallID==call.CallID&&ev.Detail==digest&&ev.Status=="done"&&ev.Seq>0{matches++}
 }
 return matches==1
}

// Successful UCE feedback can be durably stored in the compact s/m/j form.
// Interpret it only for this advisory check after an exact native ledger
// match. Never use the projection as proof of mutation, tests, or acceptance.
func statusCheckNativePatchSuccess(call ToolCallRecord,isUCE bool)bool{
 if validateTaskNativePatchSuccess(call)==nil{return true}
 if !isUCE||call.Status!="done"||!call.FeedbackSent||call.FeedbackStatus!="acknowledged"{return false}
 var compact struct{
  Status string `json:"s"`
  VerboseStatus string `json:"status"`
  NativeStatus string `json:"N"`
  Executed *bool `json:"x"`
  Check string `json:"j"`
  Failure json.RawMessage `json:"f"`
  Reason string `json:"r"`
  RC *int `json:"rc"`
 }
 if json.Unmarshal([]byte(call.Result),&compact)!=nil||compact.Status!="PASS"||
  compact.VerboseStatus!=""||compact.NativeStatus!=""&&compact.NativeStatus!="PASS"||
  compact.Executed!=nil&&!*compact.Executed||compact.Reason!=""||
  hasTaskEvidenceError(compact.Failure)||compact.RC!=nil&&*compact.RC!=0{return false}
 switch strings.ToUpper(compact.Check){
 case "FAIL","FAILED","ERROR","TIMEOUT","TIMED_OUT","CANCELLED","INCOMPLETE","PREFLIGHT_FAIL":return false
 }
 return true
}

func validTurnDisposition(s string) bool {
 switch s {case TurnInProgress,TurnNeedsContinuation,TurnWaitingTool,TurnBlocked,TurnClaimedComplete,TurnUnknown:return true}
 return false
}

func ValidTurnContinuation(c *TurnContinuation)bool{
 if c==nil{return true}
 if !validTurnDisposition(c.Disposition)||len(c.NextAction)>MaxTurnNextActionBytes||!utf8.ValidString(c.NextAction)||len(c.CheckpointPath)>240||
  len(c.EvidenceRefs)>maxTurnEvidenceRefs||len(c.Reason)>120||len(c.ResponseDigest)>64||len(c.ProgressSignature)>64||
  c.RepeatedTurns<0||c.RepeatedTurns>100||c.NoProgressTurns<0||c.NoProgressTurns>100||
  c.LastWorkSignatureVersion<0||c.LastWorkSignatureVersion>1||len(c.LastWorkSignature)>64||len(c.LastContinuationKey)>128||
  c.RetryStreak<0||c.RetryStreak>100{return false}
 for _,s:=range []string{c.ResponseDigest,c.ProgressSignature,c.LastWorkSignature}{
  if s!=""&&!validSHA256(s){return false}
 }
 for _,ref:=range c.EvidenceRefs{if ref==""||len(ref)>128||strings.ContainsAny(ref,"\r\n\x00"){return false}}
 if c.CheckpointPath!=""&&!safeCheckpointPath(c.CheckpointPath){return false}
 if c.NextRetryAt!=nil&&c.NextRetryAt.IsZero(){return false}
 return true
}
func validSHA256(s string)bool{
 if len(s)!=64{return false}
 _,err:=hex.DecodeString(s);return err==nil&&strings.ToLower(s)==s
}
func safeCheckpointPath(s string)bool{
 if strings.TrimSpace(s)!=s||strings.ContainsAny(s,"\\:\x00\r\n")||strings.HasPrefix(s,"/"){return false}
 clean:=path.Clean(s)
 return clean==s&&clean!="."&&clean!=".."&&!strings.HasPrefix(clean,"../")
}
func turnHash(s string)string{
 sum:=sha256.Sum256([]byte(s));return hex.EncodeToString(sum[:])
}
func normalizedTurnAction(s string)string{
 s=strings.ToLower(strings.TrimSpace(s))
 s=progressWhitespace.ReplaceAllString(s," ")
 s=repeatedPunctuation.ReplaceAllString(s," ")
 return s
}
func parseDeclaredTurnProgress(text string)(declaredTurnProgress,bool){
 matches:=progressFence.FindAllStringSubmatch(text,-1)
 if len(matches)!=1||len(matches[0][1])>maxTurnProgressBlockBytes{return declaredTurnProgress{},false}
 // A duplicate top-level key can otherwise overwrite a nonterminal
 // status with a completion claim. Reject ambiguous directives.
 tokens:=json.NewDecoder(strings.NewReader(matches[0][1]))
 if tok,err:=tokens.Token();err!=nil||tok!=json.Delim('{'){return declaredTurnProgress{},false}
 seen:=map[string]bool{}
 for tokens.More(){
  tok,err:=tokens.Token();key,ok:=tok.(string)
  if err!=nil||!ok||seen[key]{return declaredTurnProgress{},false}
  seen[key]=true
  var value json.RawMessage
  if tokens.Decode(&value)!=nil{return declaredTurnProgress{},false}
 }
 var declared declaredTurnProgress
 dec:=json.NewDecoder(strings.NewReader(matches[0][1]))
 dec.DisallowUnknownFields()
 if dec.Decode(&declared)!=nil{return declaredTurnProgress{},false}
 var extra any
 if dec.Decode(&extra)!=io.EOF{return declaredTurnProgress{},false}
 if !validTurnDisposition(declared.Status)||
  len(declared.CheckpointPath)>240{return declaredTurnProgress{},false}
 declared.NextAction=strings.TrimSpace(declared.NextAction)
 // An overlong advisory is not an invalid task disposition. Retain the
 // exact status and a UTF-8-safe prefix; the original stays in history.
 if len(declared.NextAction)>MaxTurnNextActionBytes{
  const suffix=" [next_action truncated; consult the original assistant response]"
  declared.NextAction=truncateTurnUTF8(declared.NextAction,MaxTurnNextActionBytes-len(suffix))+suffix
 }
 if declared.CheckpointPath!=""&&!safeCheckpointPath(declared.CheckpointPath){return declaredTurnProgress{},false}
 for _,note:=range declared.Evidence{if strings.TrimSpace(note)==""{return declaredTurnProgress{},false}}
 for _,ref:=range declared.EvidenceRefs{if ref==""||len(ref)>128||strings.ContainsAny(ref,"\r\n\x00"){return declaredTurnProgress{},false}}
 // All refs remain untrusted. Validate the entire bounded block, but do
 // not discard an explicit disposition because its advisory evidence list
 // exceeds the durable journal sample. Canonical text retains every ref.
 if len(declared.EvidenceRefs)>maxTurnEvidenceRefs{declared.EvidenceRefs=declared.EvidenceRefs[:maxTurnEvidenceRefs]}
 return declared,true
}
func truncateTurnUTF8(s string,n int)string{
 if len(s)<=n{return s}
 s=s[:n]
 for !utf8.ValidString(s)&&len(s)>0{s=s[:len(s)-1]}
 return s
}
// A terminal NEXT label is an explicit report convention used by providers
// that omit the progress fence. Require a concrete work action, not a
// bare label, an example inside a code block or a request to wait.
var nextReportLabel=regexp.MustCompile("(?i)^(?:[-+*][ \t]+)?(?:\\*\\*|__)?next(?:\\*\\*|__)?[ \t]*[:：](?:\\*\\*|__)?[ \t]*(.+)$")
var nextReportWork=regexp.MustCompile("(?i)^(?:[a-z][a-z0-9]*(?:[.-][a-z0-9]+)+[ \t]*[:：—–-][ \t]*)?(?:collect|read|inspect|review|audit|verify|implement|fix|update|check|test|build|refactor|investigate|continue|đọc|kiểm tra|rà soát|thu thập|triển khai|sửa|cập nhật|xác minh|tiếp tục)[ \t]+\\S")

func terminalNextReportAction(text string)string{
 lines:=strings.Split(strings.TrimSpace(text),"\n")
 fence:=""
 for _,line:=range lines{
  line=strings.TrimSpace(line)
  for _,marker:=range []string{"```","~~~"}{
   if strings.HasPrefix(line,marker){
    if fence==""{fence=marker}else if fence==marker{fence=""}
    break
   }
  }
 }
 if fence!=""{return ""}
 last:=strings.TrimSpace(lines[len(lines)-1])
 match:=nextReportLabel.FindStringSubmatch(last)
 if len(match)!=2{return ""}
 action:=strings.TrimSpace(match[1])
 if !nextReportWork.MatchString(action){return ""}
 return truncateTurnUTF8(action,500)
}

func boundedNextAction(text string)string{
 lines:=strings.Split(text,"\n")
 for i:=len(lines)-1;i>=0;i--{
  line:=strings.TrimSpace(lines[i])
  if !progressNext.MatchString(line){continue}
  if len(line)>500{line=truncateTurnUTF8(line,500)}
  if idx:=strings.Index(line,":");idx>=0&&idx+1<len(line){return strings.TrimSpace(line[idx+1:])}
  if idx:=strings.Index(line,"：");idx>=0{return strings.TrimSpace(line[idx+len("："):])}
  return line
 }
 return ""
}

// A short action announcement beginning with a concrete milestone is not
// a completion report. Providers sometimes return a clipped sentence with
// no progress fence or tool call, yet mark the transport response completed.
// This is advisory only; the existing scheduler still requires owner opt-in
// and an unambiguous terminal provider state with no unresolved native work.
func leadingTaskAction(text string)string{
 line:=strings.TrimSpace(strings.SplitN(strings.TrimSpace(text),"\n",2)[0])
 if !progressTaskLead.MatchString(line){return ""}
 if len(line)>500{
  line=line[:500]
  for !utf8.ValidString(line)&&len(line)>0{line=line[:len(line)-1]}
 }
 return strings.TrimSpace(line)
}

// AnalyzeTurnText parses ONLY provider-produced assistant text. Input file,
// Collection and tool output content MUST NOT be passed to this function.
// The result is advisory for scheduling, never acceptance or execution.
func AnalyzeTurnText(text string)*TurnContinuation{
 c:=&TurnContinuation{Disposition:TurnUnknown,ResponseDigest:turnHash(text)}
 if metadata,ok:=parseDeclaredTurnProgress(text);ok{
  c.Disposition=metadata.Status
  c.NextAction=metadata.NextAction
  c.CheckpointPath=metadata.CheckpointPath
  c.EvidenceRefs=append([]string(nil),metadata.EvidenceRefs...)
  c.Reason="model_progress_metadata_unverified"
 }else if metadata,ok:=parseTerminalBlockedProgress(text);ok{
  c.Disposition=TurnBlocked
  c.NextAction=metadata.NextAction
  c.Reason="model_terminal_blocker_unverified"
 }else{
  // Conservative bilingual fallback: explicit incomplete work takes
  // precedence over a closing claim inside a progress report.
  tail:=turnReportTail(text)
  remaining:=withoutReportedBlockers(tail)
  labeledNext:=terminalNextReportAction(text)
  switch {
  case hasHardTurnBlocker(remaining):
   c.Disposition=TurnBlocked
   c.Reason="model_blocker_unverified"
  case progressBlocked.MatchString(remaining):
   c.Disposition=TurnUnknown
   c.Reason="ambiguous_blocker_report"
  case progressBlocked.MatchString(tail)&&boundedNextAction(remaining)!=""&&!progressComplete.MatchString(remaining):
   c.Disposition=TurnNeedsContinuation
   c.Reason="next_action_in_report"
  case progressBlocked.MatchString(tail):
   // Reported limitation alone does not establish completion or a blocker.
   c.Disposition=TurnUnknown
   c.Reason="ambiguous_blocker_report"
  case progressIncomplete.MatchString(tail):
   c.Disposition=TurnNeedsContinuation
   c.Reason="incomplete_progress_report"
  case labeledNext!=""&&!progressComplete.MatchString(remaining):
   c.Disposition=TurnNeedsContinuation
   c.Reason="next_action_in_report"
  case progressNext.MatchString(tail):
   c.Disposition=TurnInProgress
   c.Reason="next_action_in_report"
  case progressComplete.MatchString(tail):
   c.Disposition=TurnClaimedComplete
   c.Reason="model_completion_claim_unverified"
  case leadingTaskAction(text)!="":
   c.Disposition=TurnNeedsContinuation
   c.Reason="unfinished_action_announcement"
  default:
   c.Reason="unknown_model_turn"
  }
  c.NextAction=boundedNextAction(tail)
  if labeledNext!=""{c.NextAction=labeledNext}
  if c.NextAction==""&&c.Reason=="unfinished_action_announcement"{
   c.NextAction=leadingTaskAction(text)
  }
 }
 c.ProgressSignature=turnHash(c.Disposition+"\n"+normalizedTurnAction(c.NextAction))
 return c
}

// RecordTurnDisposition preserves the independent server counters. The
// model controls only bounded advisory fields; it cannot reset no-work
// counters by rewording a response or naming a fabricated receipt.
func RecordTurnDisposition(x *Session,text string){
 if x==nil||strings.TrimSpace(text)==""{return}
 recordTurnContinuation(x,AnalyzeTurnText(text))
}

func recordTurnContinuation(x *Session,next *TurnContinuation){
 old:=x.Continuation
 if old!=nil{
  next.NoProgressTurns=old.NoProgressTurns
  next.LastWorkSignature=old.LastWorkSignature
  next.LastWorkSignatureVersion=old.LastWorkSignatureVersion
  next.LastContinuationKey=old.LastContinuationKey
  next.RetryStreak=old.RetryStreak
  next.NextRetryAt=old.NextRetryAt
  if old.ProgressSignature==next.ProgressSignature{
   next.RepeatedTurns=old.RepeatedTurns+1
   if next.RepeatedTurns>100{next.RepeatedTurns=100}
  }
 }
 x.Continuation=next
}

// EffectiveTurnContinuation repairs old UNKNOWN metadata and prose-only
// blocker false positives without rewriting history or resetting counters.
// Explicit metadata, stopped turns, ambiguous egress and stale text remain fenced.
func EffectiveTurnContinuation(x Session)*TurnContinuation{
 old:=x.Continuation
 if old==nil||x.Status!="completed"||len(x.History)==0{return old}
 unknown:=old.Disposition==TurnUnknown&&old.Reason=="unknown_model_turn"
 scoped:=old.Disposition==TurnBlocked&&old.Reason=="model_blocker_unverified"
 last:=x.History[len(x.History)-1]
 if last.Type!="assistant"||last.OriginRunID!=""||turnHash(last.Content)!=old.ResponseDigest{return old}
 // Repair older sessions whose exact completed ordinary JSON blocker was
 // classified as unfinished. Do not reinterpret a stale or in-flight turn.
 if old.Disposition!=TurnBlocked&&x.ProviderRun!=nil&&x.ProviderRun.Phase=="completed"{
  corrected:=AnalyzeTurnText(last.Content)
  if corrected.Reason=="model_terminal_blocker_unverified"{
   recordTurnContinuation(&x,corrected)
   x.Continuation.RepeatedTurns=old.RepeatedTurns
   return x.Continuation
  }
 }
 if !unknown&&!scoped{return old}
 _,declared:=parseDeclaredTurnProgress(last.Content)
 if unknown&&!declared{
  // Recover only the exact canonical latest report with an explicit
  // actionable NEXT label; never reinterpret arbitrary UNKNOWN prose.
  if terminalNextReportAction(last.Content)==""||x.ProviderRun!=nil&&x.ProviderRun.Phase!="completed"{return old}
  corrected:=AnalyzeTurnText(last.Content)
  if corrected.Disposition!=TurnNeedsContinuation||corrected.Reason!="next_action_in_report"{return old}
 }
 if scoped{
  if declared||x.ProviderRun!=nil&&x.ProviderRun.Phase!="completed"{return old}
  corrected:=AnalyzeTurnText(last.Content)
  if corrected.Disposition!=TurnNeedsContinuation&&corrected.Disposition!=TurnInProgress&&corrected.Reason!="ambiguous_blocker_report"{return old}
 }
 RecordTurnDisposition(&x,last.Content)
 // Reclassification is not another provider turn.
 x.Continuation.RepeatedTurns=old.RepeatedTurns
 return x.Continuation
}

// UnknownCollectionProgressRecheck permits a fresh status-only question
// after an exact, completed native COLLECT round, not a replay.
// A new ordinary message changes ProviderRun.Kind, so an UNKNOWN response
// to the status check cannot itself schedule another status check.
func UnknownCollectionProgressRecheck(x Session)bool{
 c:=EffectiveTurnContinuation(x)
 r:=x.ProviderRun
 if c==nil||c.Disposition!=TurnUnknown||c.Reason!="unknown_model_turn"||
  r==nil||r.Kind!="collection"||r.Phase!="completed"||r.CallID==""||
  len(x.History)<3||AfterAmbiguousTurnStatusCheck(x.History){return false}
 n:=len(x.History)
 last,output,call:=x.History[n-1],x.History[n-2],x.History[n-3]
 if last.Type!="assistant"||last.OriginRunID!=""||turnHash(last.Content)!=c.ResponseDigest||
  output.Type!="function_call_output"||output.OriginRunID!=""||output.CallID!=r.CallID||output.Content==""||
  call.Type!="function_call"||call.OriginRunID!=""||call.Name!="taskdeck_collect_workspace"||call.CallID!=r.CallID{return false}
 sources,outputs:=0,0
 for _,item:=range x.History{
  if item.CallID!=r.CallID{continue}
  if item.OriginRunID!=""{return false}
  switch item.Type{case "function_call":sources++;case "function_call_output":outputs++;default:return false}
 }
 return sources==1&&outputs==1
}

// NativeObservationUnknownRecheck permits the existing one-shot status
// question at the historical no-work threshold, but only after a fresh,
// journal-proven native COLLECT observation. Repeated UNKNOWN metadata
// describes model narration, not duplicate native execution. The status
// question consumes the eligibility by adding its canonical user marker.
// Preserve objective-progress counters and all owner/admission fences.
func NativeObservationUnknownRecheck(x Session)bool{
 if x.Owner!="local"||x.Archived||x.TaskPlan!=nil||!UnknownCollectionProgressRecheck(x){return false}
 c:=EffectiveTurnContinuation(x)
 return c!=nil&&exactCompletedNativeCollectionObservation(x,c)
}

// PatchCorrectionRequired classifies verified, terminal feedback that asks
// the model for a corrected proposal, not a native retry. A generic
// patch_payload_failed is not proof of a syntax error or unchanged files.
func PatchCorrectionRequired(call ToolCallRecord)bool{
 if call.Name!="taskdeck_submit_patch"||strings.TrimSpace(call.Result)==""{return false}
 var receipt struct{
  Status string `json:"status"`
  Reason string `json:"reason_code"`
  Diagnosis string `json:"diagnosis_kind"`
  RC *int `json:"rc"`
  RunID string `json:"run_id"`
  Retryable bool `json:"retryable_by_ai"`
  Queued bool `json:"patch_queued"`
  Executed bool `json:"patch_executed"`
 }
 if json.Unmarshal([]byte(call.Result),&receipt)!=nil{return false}
 if call.Status=="rejected"{
  return receipt.Status=="REJECTED"&&receipt.Reason=="INVALID_PATCH_ARGUMENTS"&&receipt.Retryable&&!receipt.Queued&&!receipt.Executed
 }
 if call.Status!="error"||receipt.Status!="FAIL"||receipt.RC==nil||*receipt.RC==0||
  call.RunID==""||receipt.RunID!=call.RunID{return false}
 switch receipt.Diagnosis{
 case "patch_payload_failed","python_exception","python_syntax_error","syntax_error","anchor_mismatch","source_drift":
  return true
 }
 return false
}

// A completed, acknowledged PATCH failure followed by UNKNOWN narration
// is not a completed task. Ask for a corrected proposal once per exact
// feedback turn, without replaying the failed native operation. A fresh
// message changes the run kind and cannot itself satisfy this predicate.
func UnknownPatchCorrectionRecheck(x Session)bool{
 c:=EffectiveTurnContinuation(x)
 return c!=nil&&c.Disposition==TurnUnknown&&c.Reason=="unknown_model_turn"&&exactPatchCorrectionFeedback(x,false)
}

// A model-only blocker after an exact acknowledged terminal failure with
// durable retirement may receive one fresh recovery turn. This grants no
// native execution and cannot replay a prior tool result. A subsequent
// ordinary message is not feedback, so repeated narration cannot rearm it.
func RetiredPatchBlockerRecheck(x Session)bool{
 c:=EffectiveTurnContinuation(x)
 if c==nil||c.Disposition!=TurnBlocked||
  (c.Reason!="model_progress_metadata_unverified"&&c.Reason!="model_blocker_unverified"){return false}
 if len(x.History)==0{return false}
 lastText:=x.History[len(x.History)-1].Content
 if !retiredBlockerText(lastText){return false}
 if exactPatchCorrectionFeedback(x,true){return true}
 // The model may ask COLLECT to inspect a failure and then declare BLOCKED.
 // Require the exact final Collection pair and a specific earlier retired
 // native run reference from this conversation's canonical assistant turn.
 r:=x.ProviderRun
 if r==nil||r.Kind!="collection"||r.Phase!="completed"||r.CallID==""||len(x.History)<3{return false}
 n:=len(x.History)
 last,output,source:=x.History[n-1],x.History[n-2],x.History[n-3]
 if last.Type!="assistant"||last.OriginRunID!=""||turnHash(last.Content)!=c.ResponseDigest||
  source.Type!="function_call"||source.Name!="taskdeck_collect_workspace"||source.CallID!=r.CallID||source.OriginRunID!=""||
  output.Type!="function_call_output"||output.CallID!=r.CallID||output.OriginRunID!=""||output.Content==""{return false}
 count:=0
 for _,call:=range x.ToolCalls{
  if len(call.RunID)<8||!retiredBlockerRunReference(last.Content,call.RunID)||!exactRetiredFailureRecord(call){continue}
  if exactRetiredFailureHistory(x,call){count++}
 }
 return count==1
}

// A status-only recovery should address a lifecycle blocker rather than
// any arbitrary owner decision in the first response after failed feedback.
func retiredBlockerText(text string)bool{
 lower:=strings.ToLower(text)
 for _,term:=range []string{"predecessor","retirement","retired","disposition","patch trước","gói trước","trạng thái xử lý"}{
  if strings.Contains(lower,term){return true}
 }
 return false
}

var retiredBlockerRunToken=regexp.MustCompile(`[A-Za-z0-9_-]+(?:\.[A-Za-z0-9_-]+)*`)

func retiredBlockerRunReference(text,run string)bool{
 for _,token:=range retiredBlockerRunToken.FindAllString(text,-1){
  if token==run{return true}
 }
 return false
}

func exactRetiredFailureRecord(call ToolCallRecord)bool{
 receipt:=call.FailedQueueRetirement
 if call.Name!="taskdeck_submit_patch"||call.Status!="error"||call.RunID==""||
  call.AgentRunID!=""||call.TextFallback||!call.FeedbackSent||call.FeedbackStatus!="acknowledged"||
  receipt==nil||receipt.Status!="retired"||receipt.RunID!=call.RunID||!validSHA256(call.PackageSHA256)||
  receipt.PackageSHA256!=call.PackageSHA256||receipt.Archive!="patchs/ignore/agent-failed-"+call.PackageSHA256+".zip"{return false}
 var native struct{
  Status string `json:"status"`
  CompactStatus string `json:"s"`
  NativeStatus string `json:"native_status"`
  CompactNativeStatus string `json:"N"`
  RunID string `json:"run_id"`
 }
 if json.Unmarshal([]byte(call.Result),&native)!=nil{return false}
 status:=native.Status
 if status==""{status=native.CompactStatus}
 if status!="FAIL"&&status!="PREFLIGHT_FAIL"&&status!="INCOMPLETE"{return false}
 for _,other:=range []string{native.Status,native.CompactStatus,native.NativeStatus,native.CompactNativeStatus}{
  if other!=""&&other!=status{return false}
 }
 // UCE compact projections omit native run IDs by design. The exact
 // retired ledger receipt carries the run identity; this is scheduling
 // advice only, not native successor admission.
 if native.RunID!=""{return native.RunID==call.RunID}
 return native.Status==""&&native.CompactStatus==status
}

func exactRetiredFailureHistory(x Session,call ToolCallRecord)bool{
 source,output:=0,0
 for _,item:=range x.History{
  if item.CallID!=call.CallID{continue}
  switch{
  case exactRetiredFailureSource(item,call):source++
  case item.Type=="function_call_output"&&item.OriginRunID==""&&item.Content==strings.TrimSpace(call.Result):output++
  default:return false
  }
 }
 return source==1&&output==1
}

// The canonical UCE source uses raw arguments while the native call ledger
// stores normalized arguments. Reuse the strict shared normalizer rather
// than comparing different digests or accepting merely nonempty UCE text.
func exactRetiredFailureSource(item HistoryItem,call ToolCallRecord)bool{
 if item.Type!="function_call"||item.CallID!=call.CallID||item.OriginRunID!=""{return false}
 if item.Name==call.Name{return turnHash(item.Arguments)==call.ArgumentsSHA256}
 if item.Name!="taskdeck_edit"||call.Name!="taskdeck_submit_patch"||!validSHA256(call.ArgumentsSHA256){return false}
 _,normalized,err:=NormalizeUCEApprovalArguments(item.Arguments)
 return err==nil&&ProviderPayloadDigest(normalized)==call.ArgumentsSHA256
}

func exactPatchCorrectionFeedback(x Session,retired bool)bool{
 c:=EffectiveTurnContinuation(x)
 r:=x.ProviderRun
 if c==nil||r==nil||r.Kind!="feedback"||r.Phase!="completed"||r.CallID==""||len(x.History)<3{return false}
 n:=len(x.History)
 last,output:=x.History[n-1],x.History[n-2]
 if last.Type!="assistant"||last.OriginRunID!=""||turnHash(last.Content)!=c.ResponseDigest||
  output.Type!="function_call_output"||output.OriginRunID!=""||output.CallID!=r.CallID{return false}
 var record *ToolCallRecord
 for i:=range x.ToolCalls{
  call:=&x.ToolCalls[i]
  if call.CallID!=r.CallID{continue}
  if record!=nil||call.AgentRunID!=""||call.TextFallback||!call.FeedbackSent||call.FeedbackStatus!="acknowledged"||
   strings.TrimSpace(call.Result)!=output.Content{return false}
  if retired{
   if !exactRetiredFailureRecord(*call){return false}
  }else if !PatchCorrectionRequired(*call){return false}
  record=call
 }
 if record==nil{return false}
 if retired{return exactRetiredFailureHistory(x,*record)}
 // Require a unique source and output in canonical history. No arbitrary
 // assistant text or older failed call can authorize correction.
 source,receipts:=0,0
 for _,item:=range x.History{
  if item.CallID!=r.CallID{continue}
  if item.Type=="function_call"&&item.Name==record.Name&&item.OriginRunID==""&&turnHash(item.Arguments)==record.ArgumentsSHA256{source++}else if item.Type=="function_call_output"&&item.OriginRunID==""{receipts++}else{return false}
 }
 return source==1&&receipts==1
}

// StandaloneContinuationGranted is the persistent owner's grant. No-progress
// counters and historical admission-pause reasons must not disable it.
func StandaloneContinuationGranted(x Session)bool{
 return x.AutoContinueText
}

func StandaloneAutoContinueCandidate(x Session)bool{
 // A copy exposes recoverability to the worker/UI without journal writes.
 // The scheduler commits the same repair under its normal turn lock.
 if x.Status=="failed"{RecoverRejectedStatusCheck(&x)}
 c:=EffectiveTurnContinuation(x)
 if !StandaloneContinuationGranted(x)||x.TaskPlan!=nil||x.Owner!="local"||x.Archived||
  x.Status!="completed"||c==nil||
  (c.Disposition!=TurnNeedsContinuation&&c.Disposition!=TurnInProgress&&!UnconfirmedTurnContinuation(x)&&!UnknownCollectionProgressRecheck(x)&&!UnknownPatchCorrectionRecheck(x)&&!RetiredPatchBlockerRecheck(x)&&!AmbiguousBlockerRecheck(x)&&!StatusCheckCollectionRecovery(x))||
  x.PendingUserTurn!=nil||HasUnresolvedWork(x){return false}
 // Progress counters are diagnostic only. Eligibility depends on current
 // disposition, canonical receipt identity, consent and unresolved work.
 if c.NextRetryAt!=nil&&time.Now().UTC().Before(*c.NextRetryAt){return false}
 if x.ProviderRun!=nil{
  switch x.ProviderRun.Phase{case "prepared","sending","unknown","blocked":return false}
 }
 for _,call:=range x.ToolCalls{
  if (call.Status=="done"||call.Status=="error"||call.Status=="rejected")&&
   (!call.FeedbackSent||call.FeedbackStatus!="acknowledged")&&!HistoricalUnconfirmedFeedback(x,call){return false}
 }
 return true
}

// StatusCheckCollectionRecovery allows one normal, consented continuation
// when an intentionally tool-free status question itself reports COLLECT
// unavailable. A recent exact native call/output and ordered native events
// establish that this was an advisory check, not a real capability denial.
// This is scheduling advice, never a permission grant or proof of progress.
func StatusCheckCollectionRecovery(x Session)bool{
 if x.Owner!="local"||x.Archived||x.TaskPlan!=nil||!x.AutoContinueText||
  x.Status!="completed"||x.PendingUserTurn!=nil||HasUnresolvedWork(x)||
  (x.AutoCollection!=nil&&!*x.AutoCollection)||!StandaloneStatusCheckTurn(x)||
  x.ProviderRun==nil||x.ProviderRun.Phase!="completed"||len(x.History)<5{return false}
 c:=EffectiveTurnContinuation(x)
 last:=x.History[len(x.History)-1]
 if c==nil||c.Disposition!=TurnBlocked||last.Type!="assistant"||last.OriginRunID!=""||
  turnHash(last.Content)!=c.ResponseDigest||!ValidStandaloneStatusCheckResponse(last.Content){return false}
 // Never treat arbitrary BLOCKED narration or an owner permission request
 // as recoverable. Only an explicit tool-availability claim in the
 // server-authored tool-free check qualifies for a fresh normal turn.
 claim:=strings.ToLower(c.NextAction)
 if strings.Contains(claim,"invalid ucp tool binding")||strings.Contains(claim,"collection_binding_failed")||strings.Contains(claim,"native_collection_failed"){return false}
 if !strings.Contains(claim,"taskdeck_collect_workspace")&&!strings.Contains(claim,"collect"){return false}
 unavailable:=false
 for _,term:=range []string{"unavailable","not available","not accessible","not exposed","missing tool","restore","không khả dụng","không có tool","không có quyền gọi tool","khôi phục","mất tool"}{
  if strings.Contains(claim,term){unavailable=true;break}
 }
 if !unavailable{return false}
 n:=len(x.History)
 check:=x.History[n-2]
 if check.Type!="user"||check.OriginRunID!=""||!IsStandaloneStatusCheckMessage(check.Content){return false}
 // Search only the immediately preceding normal turn; do not recover
 // based on an old unrelated receipt or re-arm from another status check.
 for i:=n-3;i>=1;i--{
  out:=x.History[i]
  if out.Type=="user"{break}
  if out.Type!="function_call_output"||out.OriginRunID!=""||out.Content==""||out.CallID==""{continue}
  call:=x.History[i-1]
  if call.Type!="function_call"||call.Name!="taskdeck_collect_workspace"||call.OriginRunID!=""||call.CallID!=out.CallID{continue}
  sources,outputs:=0,0
  for _,item:=range x.History{
   if item.CallID!=call.CallID{continue}
   if item.OriginRunID!=""{return false}
   switch item.Type{case "function_call":sources++;case "function_call_output":outputs++;default:return false}
  }
  if sources!=1||outputs!=1{return false}
  var native,observed,checked uint64
  for _,event:=range x.Events{
   if event.Kind=="status_check_completed"&&event.Seq>checked{checked=event.Seq}
   if event.CallID!=call.CallID{continue}
   switch event.Kind{
   case "native_collect_observed":if native!=0{return false};native=event.Seq
   case "collect_observed":if observed!=0{return false};observed=event.Seq
   }
  }
  // The latest COLLECT pair must itself have an observed native result.
  // Never skip a failed latest binding/dispatch to find an older success.
  var receipt struct{
   Error struct{Code string `json:"code"`;RetryAllowed *bool `json:"retry_allowed"`} `json:"error"`
   Reason string `json:"r"`
   RetryAllowed *bool `json:"a"`
  }
  if json.Unmarshal([]byte(out.Content),&receipt)==nil{
   if receipt.Error.Code=="NATIVE_COLLECTION_FAILED"||receipt.Error.Code=="COLLECTION_BINDING_FAILED"||
    receipt.Reason=="NATIVE_COLLECTION_FAILED"||receipt.Reason=="COLLECTION_BINDING_FAILED"||
    receipt.Error.RetryAllowed!=nil&&!*receipt.Error.RetryAllowed||receipt.RetryAllowed!=nil&&!*receipt.RetryAllowed{return false}
  }
  return native>0&&observed>native&&checked>observed
 }
 return false
}

 // RecoverRejectedStatusCheck repairs an old local formatting rejection.
 // The old finalizer persisted the raw response but left stale continuation
 // metadata. Only a completed provider turn with a durable zero-call
 // rejection marker may be repaired; a real tool call or later failure
 // must never be inferred away. No provider or native execution occurs.
func StatusCheckFormatRecoveryReason(x Session)string{
 if x.Status!="failed"{return "not_failed"}
 if x.Owner!="local"||x.Archived||x.TaskPlan!=nil{return "wrong_owner_or_plan"}
 if !x.AutoContinueText{return "auto_continue_off"}
 if x.PendingUserTurn!=nil||HasUnresolvedWork(x){return "unresolved_work"}
 if x.ProviderRun==nil||x.ProviderRun.Kind!="message"||x.ProviderRun.Phase!="completed"{return "provider_not_completed"}
 if len(x.History)<2||!StandaloneStatusCheckTurn(x){return "missing_status_marker"}
 n:=len(x.History)
 marker,last:=x.History[n-2],x.History[n-1]
 if marker.Type!="user"||marker.OriginRunID!=""||!IsStandaloneStatusCheckMessage(marker.Content)||
  last.Type!="assistant"||last.OriginRunID!=""{return "noncanonical_status_tail"}
 d,ok:=parseStandaloneStatusCheckResponse(last.Content)
 if !ok{return "invalid_status_response"}
 if d.Status!=TurnInProgress&&d.Status!=TurnNeedsContinuation{return "not_unfinished"}
 for _,call:=range x.ToolCalls{
  if (call.Status=="done"||call.Status=="error"||call.Status=="rejected")&&
   (!call.FeedbackSent||call.FeedbackStatus!="acknowledged"){return "unacknowledged_feedback"}
 }
 // The event belongs to the current completed provider run. Later
 // telemetry is allowed; later lifecycle transitions are not.
 for i:=len(x.Events)-1;i>=0;i--{
  ev:=x.Events[i]
  if ev.Kind=="clp_http_attempt"{continue}
  if ev.Kind!="status_check_rejected"||ev.Status!="failed"||ev.CallID!=""{return "different_latest_transition"}
  if ev.At.Before(x.ProviderRun.CreatedAt)||ev.At.After(x.ProviderRun.UpdatedAt){return "rejection_outside_current_run"}
  if ev.Detail!="calls=0;sha256="+turnHash("null")&&ev.Detail!="calls=0;sha256="+turnHash("[]"){return "zero_call_proof_missing"}
  return "ready"
 }
 return "rejection_event_missing"
}

func RecoverRejectedStatusCheck(x *Session)bool{
 if x==nil||StatusCheckFormatRecoveryReason(*x)!="ready"{return false}
 last:=x.History[len(x.History)-1]
 oldRepeated:=0
 if x.Continuation!=nil{oldRepeated=x.Continuation.RepeatedTurns}
 if !RecordStandaloneStatusCheckDisposition(x,last.Content){return false}
 x.Continuation.RepeatedTurns=oldRepeated
 x.Status="completed"
 return true
}


// ExplicitTurnCompletion recognizes the completion directive, not a prose
// claim or a transport status. For a normal turn the progress fence must
// be the final block. Status-only JSON is accepted only in that lane.
func ExplicitTurnCompletion(text string,statusOnly bool)bool{
 if statusOnly{
  d,ok:=parseStandaloneStatusCheckResponse(text)
  return ok&&d.Status==TurnClaimedComplete
 }
 d,ok:=parseDeclaredTurnProgress(text)
 if !ok||d.Status!=TurnClaimedComplete{return false}
 trimmed:=strings.TrimSpace(text)
 match:=progressFence.FindStringIndex(trimmed)
 return match!=nil&&match[1]==len(trimmed)
}

// UnconfirmedTurnContinuation is a fresh inference request after a
// completed canonical reply, never replay of that reply or a native tool.
// UNKNOWN is nonterminal regardless of the producing tool or prose. A
// prose completion claim also needs the explicit completion directive.
// Keep exact current message/receipt identity separate from permission.
func UnconfirmedTurnContinuation(x Session)bool{
 c:=EffectiveTurnContinuation(x)
 r:=x.ProviderRun
 if x.Status!="completed"||c==nil||r==nil||r.Phase!="completed"||len(x.History)<2{return false}
 if c.Disposition!=TurnUnknown&&c.Disposition!=TurnClaimedComplete&&c.Disposition!=TurnWaitingTool{return false}
 n:=len(x.History)
 last:=x.History[n-1]
 if last.Type!="assistant"||last.OriginRunID!=""||turnHash(last.Content)!=c.ResponseDigest{return false}
 if c.Disposition==TurnClaimedComplete&&ExplicitTurnCompletion(last.Content,StandaloneStatusCheckTurn(x)){return false}
 if r.Kind=="message"{
  prior:=x.History[n-2]
  return prior.Type=="user"&&prior.OriginRunID==""&&r.CallID==""
 }
 if r.Kind!="collection"&&r.Kind!="ai_manifest"&&r.Kind!="feedback"&&r.Kind!="database_write"{return false}
 if n<3||r.CallID==""||AfterAmbiguousTurnStatusCheck(x.History){return false}
 source,out:=x.History[n-3],x.History[n-2]
 if source.Type!="function_call"||source.OriginRunID!=""||source.CallID!=r.CallID||source.Name==""||
  out.Type!="function_call_output"||out.OriginRunID!=""||out.CallID!=r.CallID||out.Content==""{return false}
 if r.Kind=="collection"&&source.Name!="taskdeck_collect_workspace"||r.Kind=="ai_manifest"&&source.Name!=AIManifestToolName{return false}
 sources,outputs:=0,0
 for _,item:=range x.History{
  if item.CallID!=r.CallID{continue}
  if item.OriginRunID!=""{return false}
  switch item.Type{case "function_call":sources++;case "function_call_output":outputs++;default:return false}
 }
 if sources!=1||outputs!=1{return false}
 if r.Kind=="feedback"{
  matches:=0
  for _,call:=range x.ToolCalls{
   if call.CallID!=r.CallID{continue}
   if call.AgentRunID!=""||call.TextFallback||!call.FeedbackSent||call.FeedbackStatus!="acknowledged"||strings.TrimSpace(call.Result)!=out.Content{return false}
   if call.ArgumentsSHA256!=""{
    args:=[]byte(source.Arguments)
    if source.Name=="taskdeck_edit"{
     _,normalized,err:=NormalizeUCEApprovalArguments(source.Arguments)
     if err!=nil{return false}
     args=normalized
    }
    if ProviderPayloadDigest(args)!=call.ArgumentsSHA256{return false}
   }
   // A verbose native run ID must agree with the bound record. Compact
   // receipts may omit it; never invent a native success from absence.
   var receipt struct{RunID string `json:"run_id"`}
   if json.Unmarshal([]byte(out.Content),&receipt)==nil&&receipt.RunID!=""&&receipt.RunID!=call.RunID{return false}
   matches++
  }
  return matches==1
 }
 return true
}

 // A malformed zero-call advisory response is not a task failure. Keep
 // the exact text/digest and return to a normal tool-enabled turn.
func RecordUnconfirmedStatusCheck(x *Session,text string){
 if x==nil{return}
 c:=&TurnContinuation{Disposition:TurnUnknown,Reason:"unknown_model_turn",ResponseDigest:turnHash(text)}
 c.ProgressSignature=turnHash(c.Disposition+"\n")
 recordTurnContinuation(x,c)
}


// Keep this fixed instruction shared by every automatic task prompt. The
// compact UCE grammar budget remains unchanged.
const AutoContinueCompletionPolicy = " AUTOMATIC TASK CONTINUATION: UNKNOWN is unfinished; a completed provider reply or local blocker does not complete the original task. Continue independent permitted work. End explanatory replies with one terminal fenced taskdeck-progress JSON object: IN_PROGRESS or NEEDS_CONTINUATION and concrete next_action while work remains, CLAIMED_COMPLETE only when the original goal is fully satisfied. BLOCKED only when no permitted work remains and a precise owner prerequisite is required; then stop and wait for actual owner input, without repeating failed tools or requesting another automatic turn. A terminal ordinary JSON object with exactly status=BLOCKED and nonempty next_action also pauses scheduling. WAITING_TOOL only for actual outstanding work. Never invent permission, replay an executed/uncertain operation, or claim native acceptance."
