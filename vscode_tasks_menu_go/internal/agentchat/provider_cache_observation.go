package agentchat

import (
 "encoding/json"
 "fmt"
 "os"
 "path/filepath"
 "time"
)

type cachePrefixPart struct{
 Digest string `json:"digest"`
 Bytes int `json:"bytes"`
}
type cachePrefixSnapshot struct{
 Instructions cachePrefixPart `json:"instructions"`
 InstructionBlocks []string `json:"instruction_blocks,omitempty"`
 Tools cachePrefixPart `json:"tools"`
 Input []cachePrefixPart `json:"input"`
 Stateful bool `json:"stateful"`
}
func cachePart(raw []byte)cachePrefixPart{return cachePrefixPart{Digest:BodyDigest(raw),Bytes:len(raw)}}

// Fixed 1 KiB complete blocks, capped at 64 KiB of decoded instruction
// text. Hashes alone are retained; the last partial block is not counted.
// This measures a lower bound on a local text prefix, NOT provider tokens.
const cacheInstructionBlockBytes=1024
const maxCacheInstructionBlocks=64
func instructionBlockDigests(text string)[]string{
 n:=len(text)/cacheInstructionBlockBytes
 if n>maxCacheInstructionBlocks{n=maxCacheInstructionBlocks}
 var out []string
 for i:=0;i<n;i++{out=append(out,BodyDigest([]byte(text[i*cacheInstructionBlockBytes:(i+1)*cacheInstructionBlockBytes])))}
 return out
}
func commonInstructionBlockBytes(a,b cachePrefixSnapshot)int{
 n:=0
 for n<len(a.InstructionBlocks)&&n<len(b.InstructionBlocks)&&n<maxCacheInstructionBlocks&&validAffinityKey(a.InstructionBlocks[n])&&a.InstructionBlocks[n]==b.InstructionBlocks[n]{n++}
 return n*cacheInstructionBlockBytes
}

// Compare serialized semantic segments, not raw JSON field ordering. This
// is a local diagnostic, not the upstream token prefix or actual cache hit.
func cacheSnapshot(api string,payload []byte)(cachePrefixSnapshot,error){
 var out cachePrefixSnapshot
 if len(payload)>maxRequestBytes{return out,ErrInvalidSession}
 var m struct{
  Instructions json.RawMessage `json:"instructions"`
  Tools json.RawMessage `json:"tools"`
  Input []json.RawMessage `json:"input"`
  Previous string `json:"previous_response_id"`
  Conversation json.RawMessage `json:"conversation"`
  Store bool `json:"store"`
 }
 if json.Unmarshal(payload,&m)!=nil||len(m.Input)>MaxArchiveProjectionItems||len(m.Instructions)==0{return out,ErrInvalidSession}
 var instructionText string
 if json.Unmarshal(m.Instructions,&instructionText)!=nil{return out,ErrInvalidSession}
 out.InstructionBlocks=instructionBlockDigests(instructionText)
 out.Stateful=m.Previous!=""||(len(m.Conversation)>0&&string(m.Conversation)!="null"&&string(m.Conversation)!=`""`)||m.Store
 if api=="chat_completions"{
  wire,e:=BuildChatCompletionsRequest(payload);if e!=nil{return out,e}
  var chat struct{Messages []json.RawMessage `json:"messages"`;Tools json.RawMessage `json:"tools"`}
  if json.Unmarshal(wire,&chat)!=nil||len(chat.Messages)==0{return out,ErrInvalidSession}
  m.Instructions=chat.Messages[0];m.Tools=chat.Tools;m.Input=chat.Messages[1:]
 }
 out.Instructions=cachePart(m.Instructions);out.Tools=cachePart(m.Tools)
 for _,raw:=range m.Input{out.Input=append(out.Input,cachePart(raw))}
 return out,nil
}
func compareCacheSnapshots(a,b cachePrefixSnapshot)(int,int,string){
 if a.Stateful||b.Stateful{return 0,0,"stateful_server_context_unobservable"}
 if a.Tools!=b.Tools{return 0,0,"tool_schema_changed"}
 if a.Instructions!=b.Instructions{return 0,0,"instructions_changed"}
 bytes:=a.Tools.Bytes+a.Instructions.Bytes
 n:=0
 for n<len(a.Input)&&n<len(b.Input)&&a.Input[n]==b.Input[n]{bytes+=a.Input[n].Bytes;n++}
 reason:="append_only"
 if n<len(a.Input){reason="history_prefix_changed"}else if n==len(b.Input){reason="identical"}
 return bytes,n,reason
}
// Percentages cover matching complete local JSON segments, not provider tokens.
// Report both denominators: append-only can retain all old input and add much more.
func cacheSegmentBytes(p cachePrefixSnapshot) int {
 total:=p.Instructions.Bytes+p.Tools.Bytes
 for _,part:=range p.Input {total+=part.Bytes}
 return total
}
func cachePrefixQuality(previous,current *cachePrefixSnapshot, common int,reason string, input int,usage ProviderCacheUsage,success bool) string {
 if previous==nil||current==nil||previous.Stateful||current.Stateful{return "previous_coverage=unreported; current_coverage=unreported; signal=baseline_unavailable"}
 a,b:=cacheSegmentBytes(*previous),cacheSegmentBytes(*current)
 if a<=0||b<=0||common<0||common>a||common>b{return "previous_coverage=unreported; current_coverage=unreported; signal=baseline_unavailable"}
 oldPct,newPct:=100*float64(common)/float64(a),100*float64(common)/float64(b)
 signal:="none"
 if !success{signal="attempt_failed"}else if !usage.ComparableTotal||!validReportedTokenCount(usage.ReadTokens)||input<=0||input>1000000000||*usage.ReadTokens>input{signal="usage_unreported_or_incomparable"}else if *usage.ReadTokens==0 {
  if oldPct>=95&&common>=4096{signal="zero_read_stable_local_prefix"}else{signal="zero_read_local_prefix_changed_or_short"}
 }
 return fmt.Sprintf("previous_coverage=%.2f%%; current_coverage=%.2f%%; common_segment_bytes=%d; reason=%s; signal=%s",oldPct,newPct,common,reason,signal)
}

type cacheObservation struct{
 Version int `json:"version"`
 Binding string `json:"binding"`
 Scope string `json:"scope"`
 At time.Time `json:"at"`
 Prefix cachePrefixSnapshot `json:"prefix"`
 LastSuccessAt *time.Time `json:"last_success_at,omitempty"`
 LastSuccessPrefix *cachePrefixSnapshot `json:"last_success_prefix,omitempty"`
 Attempts uint64 `json:"attempts"`
 Successes uint64 `json:"successes"`
 Reported uint64 `json:"reported"`
 Misses uint64 `json:"misses"`
 // Additive counters: old records have no samples for this metric.
 NearZeroSamples uint64 `json:"near_zero_samples,omitempty"`
 NearZeroHits uint64 `json:"near_zero_hits,omitempty"`
 // Only successful comparable requests with an observable last-success prefix.
 StablePrefixSamples uint64 `json:"stable_prefix_samples,omitempty"`
 StablePrefixZero uint64 `json:"stable_prefix_zero,omitempty"`
 ChangedPrefixSamples uint64 `json:"changed_prefix_samples,omitempty"`
 ChangedPrefixZero uint64 `json:"changed_prefix_zero,omitempty"`
 ReadTokens uint64 `json:"read_tokens"`
 WriteTokens uint64 `json:"write_tokens"`
 WriteReported uint64 `json:"write_reported"`
 TokenSamples []cacheTokenSample `json:"token_samples,omitempty"`
 LastRunID string `json:"last_run_id,omitempty"`
 LastAttempt uint64 `json:"last_attempt,omitempty"`
 ComparableRead uint64 `json:"comparable_read"`
 ComparableInput uint64 `json:"comparable_input"`
 // Additive fields: zero samples in an older record means unavailable.
 UsageTotals contextUsageTotals `json:"usage_totals,omitempty"`
 RecoverySameInput uint64 `json:"recovery_same_input,omitempty"`
 RecoveryChangedInput uint64 `json:"recovery_changed_input,omitempty"`
}
type contextUsageCounter struct{
 Samples uint64 `json:"samples"`
 Total uint64 `json:"total"`
}
func(c *contextUsageCounter)add(v *int){
 if validReportedTokenCount(v){c.Samples++;c.Total+=uint64(*v)}
}
func(c contextUsageCounter)valid(success uint64)bool{
 return c.Samples<=success&&c.Total<=c.Samples*1000000000
}
func(c contextUsageCounter)display()string{
 if c.Samples==0{return "unreported"}
 return fmt.Sprint(c.Total)
}
type contextUsageTotals struct{
 Input contextUsageCounter `json:"input"`
 Output contextUsageCounter `json:"output"`
 Reasoning contextUsageCounter `json:"reasoning"`
}
func(u contextUsageTotals)valid(success uint64)bool{
 return u.Input.valid(success)&&u.Output.valid(success)&&u.Reasoning.valid(success)
}
func(u *contextUsageTotals)add(v ProviderCacheUsage){
 u.Input.add(v.InputTotal);u.Output.add(v.OutputTotal);u.Reasoning.add(v.ReasoningTotal)
}
func(u contextUsageTotals)summary()string{
 return fmt.Sprintf("input=%s; input_samples=%d; output=%s; output_samples=%d; reasoning_subset=%s; reasoning_samples=%d",u.Input.display(),u.Input.Samples,u.Output.display(),u.Output.Samples,u.Reasoning.display(),u.Reasoning.Samples)
}
func(s *Store)cacheObservationPath(id string)string{return filepath.Join(s.dir,id+".cache-observation.json")}
// Two bounded snapshots (each <=1024 input digests and <=64 instruction blocks).
const maxCacheObservationBytes=256<<10

// Non-authoritative, owner/project/credential/endpoint scoped metadata.
// One bounded record per conversation. No raw prompts or responses saved.
func(s *Store)RecordCacheObservation(id,owner,runID string,attempt uint64,p ProviderConfig,credential string,payload []byte,at time.Time,input int,usage ProviderCacheUsage,success bool)(string,string,error){
 if !validID(id)||runID==""||attempt==0||at.IsZero(){return "","",ErrInvalidSession}
 snapshot,e:=cacheSnapshot(p.APIType,payload);if e!=nil{return "","",e}
 measurement,e:=MeasureProviderPayload(p.APIType,payload);if e!=nil{return "","",e}
 var wire struct{Model string `json:"model"`}
 if json.Unmarshal(payload,&wire)!=nil||wire.Model==""{return "","",ErrInvalidSession}
 var detail,stats string
 err:=s.withLock(func()error{
  x,e:=s.readLocked(id);if e!=nil{return e}
  if x.Owner!=owner||!s.matchesProject(x){return ErrNotFound}
  if x.ProviderRun==nil||x.ProviderRun.Phase!="sending"||x.Status!="requesting_ai"{return ErrInvalidSession}
  // Only the exact latest pre-egress attempt can contribute usage. A
  // callback from an older run cannot contaminate a new checkpoint.
  audit,e:=s.readProviderAttemptsLocked(id)
  if e!=nil||audit.RunID!=runID||audit.RunID!=x.ProviderRun.ID||len(audit.Attempts)==0{return ErrInvalidSession}
  last:=audit.Attempts[len(audit.Attempts)-1]
  if last.Attempt!=attempt||last.PayloadSHA256!=ProviderPayloadDigest(payload){return ErrInvalidSession}
  model,ok:=p.FindModel(wire.Model);if !ok{return ErrInvalidSession}
  scope:=cacheObservationScope(x,p,model,credential)
  binding:=cacheEpochBinding(x)
  cur:=cacheObservation{Version:2,Binding:binding,Scope:scope}
  path:=s.cacheObservationPath(id)
  if fi,e:=os.Lstat(path);e==nil{
   if !fi.Mode().IsRegular()||fi.Mode().Perm()&0077!=0||fi.Size()>maxCacheObservationBytes{return ErrInvalidSession}
   raw,e:=os.ReadFile(path);if e!=nil{return e}
   var old cacheObservation
   if len(raw)<=maxCacheObservationBytes&&json.Unmarshal(raw,&old)==nil&&old.Version==2&&old.Binding==binding&&old.Scope==scope&&validCacheObservationSnapshots(old,at)&&old.Attempts<1000000000&&old.Successes<=old.Attempts&&old.Reported<=old.Successes&&old.WriteReported<=old.Successes&&len(old.TokenSamples)<=maxCacheTokenSamples&&old.Misses<=old.Reported&&old.NearZeroHits<=old.NearZeroSamples&&old.NearZeroSamples<=old.Reported&&old.StablePrefixSamples<=old.Reported&&old.ChangedPrefixSamples<=old.Reported-old.StablePrefixSamples&&old.StablePrefixZero<=old.StablePrefixSamples&&old.ChangedPrefixZero<=old.ChangedPrefixSamples&&old.ComparableRead<=old.ComparableInput&&old.ComparableInput<=1000000000000000000&&old.ReadTokens<=1000000000000000000&&old.WriteTokens<=1000000000000000000&&old.UsageTotals.valid(old.Successes)&&old.RecoverySameInput<=old.Attempts&&old.RecoveryChangedInput<=old.Attempts-old.RecoverySameInput&&!old.At.After(at){cur=old}
  }else if !os.IsNotExist(e){return e}
  if cur.LastRunID==audit.RunID&&cur.LastAttempt>=last.Attempt{return ErrStaleRevision}
  // Count only the immediate changed request after an audited definite
  // length rejection, with the previous observed attempt in this scope.
  // Generic transport retries, including repeats of a reduced request, do
  // not increment these counters. Same-input is not a claim about cost.
  if len(audit.Attempts)>=2&&cur.LastRunID==audit.RunID&&cur.LastAttempt+1==last.Attempt{
   prior:=audit.Attempts[len(audit.Attempts)-2]
   if prior.Attempt==cur.LastAttempt&&prior.Outcome==AttemptContextRejected&&prior.HTTPStatus==400&&prior.DefiniteRejection&&last.RecoveryGeneration>prior.RecoveryGeneration&&last.PayloadSHA256!=prior.PayloadSHA256{
    if _,_,why:=compareCacheSnapshots(cur.Prefix,snapshot);why=="identical"{cur.RecoverySameInput++}else{cur.RecoveryChangedInput++}
   }
  }
  cur.LastRunID=audit.RunID;cur.LastAttempt=last.Attempt
  reason:="cold_or_scope_changed";bytes,n:=0,0;gap:="unreported"
  if cur.Attempts>0{
   bytes,n,reason=compareCacheSnapshots(cur.Prefix,snapshot)
   gap=fmt.Sprintf("%.1fs",at.Sub(cur.At).Seconds())
  }
  successComparison:="unreported";successGap:="unreported";successBytes,successItems,successInstructionBytes:=0,0,0
  if cur.LastSuccessAt!=nil&&cur.LastSuccessPrefix!=nil{
   successBytes,successItems,successComparison=compareCacheSnapshots(*cur.LastSuccessPrefix,snapshot)
   successGap=fmt.Sprintf("%.1fs",at.Sub(*cur.LastSuccessAt).Seconds())
   if !cur.LastSuccessPrefix.Stateful&&!snapshot.Stateful{successInstructionBytes=commonInstructionBlockBytes(*cur.LastSuccessPrefix,snapshot)}
  }
  quality:=cachePrefixQuality(cur.LastSuccessPrefix,&snapshot,successBytes,successComparison,input,usage,success)
  if success&&usage.ComparableTotal&&validReportedTokenCount(usage.ReadTokens)&&input>0&&input<=1000000000&&*usage.ReadTokens<=input&&cur.LastSuccessPrefix!=nil&&!cur.LastSuccessPrefix.Stateful&&!snapshot.Stateful{
   oldBytes:=cacheSegmentBytes(*cur.LastSuccessPrefix)
   if oldBytes>0&&successBytes>=0&&successBytes<=oldBytes&&successBytes<=cacheSegmentBytes(snapshot){
    if successBytes>=4096&&int64(successBytes)*100>=int64(oldBytes)*95{
     cur.StablePrefixSamples++;if *usage.ReadTokens==0{cur.StablePrefixZero++}
    }else{cur.ChangedPrefixSamples++;if *usage.ReadTokens==0{cur.ChangedPrefixZero++}}
   }
  }
  cur.TokenSamples=updateCacheTokenSamples(cur.TokenSamples,cur.Prefix,snapshot,measurement.WireBytes,input,usage,success,at)
  cur.At=at;cur.Prefix=snapshot;cur.Attempts++
  if success{
   cur.Successes++
   cur.UsageTotals.add(usage)
   successAt:=at;successPrefix:=snapshot
   cur.LastSuccessAt=&successAt;cur.LastSuccessPrefix=&successPrefix
   if validReportedTokenCount(usage.ReadTokens){
    cur.Reported++;cur.ReadTokens+=uint64(*usage.ReadTokens);if *usage.ReadTokens==0{cur.Misses++}
    if usage.ComparableTotal&&input>0&&input<=1000000000&&*usage.ReadTokens<=input{
     cur.ComparableRead+=uint64(*usage.ReadTokens);cur.ComparableInput+=uint64(input)
     cur.NearZeroSamples++
     if int64(*usage.ReadTokens)*100<int64(input){cur.NearZeroHits++}
    }
   }
   if validReportedTokenCount(usage.WriteTokens){cur.WriteReported++;cur.WriteTokens+=uint64(*usage.WriteTokens)}
  }
  hit:="unreported";if cur.ComparableInput>0{hit=fmt.Sprintf("%.1f%%",100*float64(cur.ComparableRead)/float64(cur.ComparableInput))}
  ratio:="unreported";if input>0&&input<=1000000000&&success&&!snapshot.Stateful{ratio=fmt.Sprintf("%.2f",float64(measurement.WireBytes)/float64(input))}
  detail=fmt.Sprintf("reason=%s; instructions_digest=%s; tools_digest=%s; common_prefix_segment_bytes=%d; common_input_items=%d; previous_attempt_gap=%s; provider_input_tokens=%d; measured_wire_bytes_per_input_token=%s",reason,snapshot.Instructions.Digest,snapshot.Tools.Digest,bytes,n,gap,input,ratio)
  writeTotal:="unreported";if cur.WriteReported>0{writeTotal=fmt.Sprint(cur.WriteTokens)}
  readTotal:="unreported";if cur.Reported>0{readTotal=fmt.Sprint(cur.ReadTokens)}
  stats=fmt.Sprintf("scope attempts=%d; success=%d; read_reported=%d; zero_read=%d; reported_cache_read_total=%s; write_reported=%d; reported_cache_write_total=%s; comparable_weighted_hit=%s",cur.Attempts,cur.Successes,cur.Reported,cur.Misses,readTotal,cur.WriteReported,writeTotal,hit)
  nearZeroRate:="unreported";if cur.NearZeroSamples>0{nearZeroRate=fmt.Sprintf("%.1f%%",100*float64(cur.NearZeroHits)/float64(cur.NearZeroSamples))}
  stats+=fmt.Sprintf("; near_zero_samples=%d; near_zero_hits=%d; near_zero_rate=%s",cur.NearZeroSamples,cur.NearZeroHits,nearZeroRate)
  rate:=func(n,d uint64)string{if d==0{return "unreported"};return fmt.Sprintf("%.1f%%",100*float64(n)/float64(d))}
  stats+=fmt.Sprintf("; stable_prefix_samples=%d; stable_prefix_zero=%d; stable_prefix_zero_rate=%s; changed_or_short_prefix_samples=%d; changed_or_short_prefix_zero=%d; changed_or_short_prefix_zero_rate=%s",cur.StablePrefixSamples,cur.StablePrefixZero,rate(cur.StablePrefixZero,cur.StablePrefixSamples),cur.ChangedPrefixSamples,cur.ChangedPrefixZero,rate(cur.ChangedPrefixZero,cur.ChangedPrefixSamples))
  uncached:="unreported"
  if cur.ComparableInput>0{uncached=fmt.Sprint(cur.ComparableInput-cur.ComparableRead)}
  stats+="; usage_totals="+cur.UsageTotals.summary()+fmt.Sprintf("; comparable_input=%d; comparable_cached=%d; comparable_uncached=%s; recovery_same_input=%d; recovery_changed_input=%d",cur.ComparableInput,cur.ComparableRead,uncached,cur.RecoverySameInput,cur.RecoveryChangedInput)
  detail+=fmt.Sprintf("; last_success_reason=%s; last_success_gap=%s; last_success_common_segment_bytes=%d; last_success_common_items=%d; last_success_common_instruction_block_bytes=%d; token_samples=%d",successComparison,successGap,successBytes,successItems,successInstructionBytes,len(cur.TokenSamples))
  if estimate,ok:=learnedCacheEstimate(cur.TokenSamples,measurement.WireBytes,at);ok{detail+=fmt.Sprintf("; learned_input_estimate=%d",estimate)}
  detail+="; prefix_quality="+quality
  data,e:=json.Marshal(cur);if e!=nil{return e};if len(data)>maxCacheObservationBytes{return ErrInvalidSession}
  tmp,e:=os.CreateTemp(s.dir,".agent-cache-observation-*");if e!=nil{return e}
  defer os.Remove(tmp.Name());defer tmp.Close()
  if e=tmp.Chmod(0600);e!=nil{return e}
  if _,e=tmp.Write(data);e!=nil{return e}
  if e=tmp.Sync();e!=nil{return e}
  if e=tmp.Close();e!=nil{return e}
  if e=os.Rename(tmp.Name(),path);e!=nil{return e}
  return s.syncDirectory()
 })
 return detail,stats,err
}


func validCacheObservationSnapshots(v cacheObservation,at time.Time)bool{
 valid:=func(p cachePrefixSnapshot)bool{
  return len(p.Input)<=MaxArchiveProjectionItems&&len(p.InstructionBlocks)<=maxCacheInstructionBlocks
 }
 if !valid(v.Prefix)||(v.LastSuccessAt==nil)!=(v.LastSuccessPrefix==nil){return false}
 if v.LastSuccessAt!=nil{
  if v.Successes==0||v.LastSuccessAt.IsZero()||v.LastSuccessAt.After(v.At)||v.LastSuccessAt.After(at)||!valid(*v.LastSuccessPrefix){return false}
 }
 return true
}


// ContextUsageView exports numerical diagnostics only, never raw cache
// prefix digests, provider credentials, instructions or request content.
// It describes the last observed provider scope, not lifetime billing.
type ContextUsageView struct{
 Scope string `json:"scope"`
 ObservedAt time.Time `json:"observed_at"`
 Attempts uint64 `json:"attempts"`
 Successes uint64 `json:"successes"`
 Input contextUsageCounter `json:"input"`
 Output contextUsageCounter `json:"output"`
 Reasoning contextUsageCounter `json:"reasoning_subset"`
 CacheRead contextUsageCounter `json:"cache_read"`
 CacheWrite contextUsageCounter `json:"cache_write"`
 ComparableSamples uint64 `json:"comparable_samples"`
 ComparableInput uint64 `json:"comparable_input"`
 ComparableCached uint64 `json:"comparable_cached"`
 ComparableUncached *uint64 `json:"comparable_uncached"`
 WeightedHitPercent *float64 `json:"weighted_hit_percent"`
 ZeroRead uint64 `json:"zero_read"`
 StablePrefixSamples uint64 `json:"stable_prefix_samples"`
 StablePrefixZero uint64 `json:"stable_prefix_zero"`
 ChangedPrefixSamples uint64 `json:"changed_or_short_prefix_samples"`
 ChangedPrefixZero uint64 `json:"changed_or_short_prefix_zero"`
 RecoverySameInput uint64 `json:"recovery_same_input"`
 RecoveryChangedInput uint64 `json:"recovery_changed_input"`
}
func(s *Store)ReadContextUsageView(id,owner string,revision uint64)(*ContextUsageView,error){
 if !validID(id){return nil,ErrNotFound}
 var result *ContextUsageView
 err:=s.withLock(func()error{
  x,e:=s.readLocked(id);if e!=nil{return e}
  if x.Owner!=owner||!s.matchesProject(x){return ErrNotFound}
  if x.Revision!=revision{return ErrStaleRevision}
  path:=s.cacheObservationPath(id)
  fi,e:=os.Lstat(path);if os.IsNotExist(e){return nil,nil};if e!=nil{return e}
  if !fi.Mode().IsRegular()||fi.Mode().Perm()&0077!=0||fi.Size()>maxCacheObservationBytes{return ErrInvalidSession}
  raw,e:=os.ReadFile(path);if e!=nil{return e}
  var v cacheObservation
  if len(raw)>maxCacheObservationBytes||json.Unmarshal(raw,&v)!=nil||v.Version!=2||v.Binding!=cacheEpochBinding(x)||!validAffinityKey(v.Scope)||v.At.IsZero()||v.Attempts>1000000000||v.Successes>v.Attempts||v.Reported>v.Successes||v.WriteReported>v.Successes||v.Misses>v.Reported||!v.UsageTotals.valid(v.Successes)||v.ReadTokens>v.Reported*1000000000||v.WriteTokens>v.WriteReported*1000000000||v.NearZeroSamples>v.Reported||v.ComparableRead>v.ComparableInput||v.ComparableInput>1000000000000000000||v.StablePrefixSamples>v.Reported||v.ChangedPrefixSamples>v.Reported-v.StablePrefixSamples||v.StablePrefixZero>v.StablePrefixSamples||v.ChangedPrefixZero>v.ChangedPrefixSamples||v.RecoverySameInput>v.Attempts||v.RecoveryChangedInput>v.Attempts-v.RecoverySameInput{return ErrInvalidSession}
  out:=&ContextUsageView{Scope:"last observed provider scope; successful observed attempts only for token totals; not billing",ObservedAt:v.At,Attempts:v.Attempts,Successes:v.Successes,Input:v.UsageTotals.Input,Output:v.UsageTotals.Output,Reasoning:v.UsageTotals.Reasoning,CacheRead:contextUsageCounter{Samples:v.Reported,Total:v.ReadTokens},CacheWrite:contextUsageCounter{Samples:v.WriteReported,Total:v.WriteTokens},ComparableSamples:v.NearZeroSamples,ComparableInput:v.ComparableInput,ComparableCached:v.ComparableRead,ZeroRead:v.Misses,StablePrefixSamples:v.StablePrefixSamples,StablePrefixZero:v.StablePrefixZero,ChangedPrefixSamples:v.ChangedPrefixSamples,ChangedPrefixZero:v.ChangedPrefixZero,RecoverySameInput:v.RecoverySameInput,RecoveryChangedInput:v.RecoveryChangedInput}
  if v.ComparableInput>0{
   uncached:=v.ComparableInput-v.ComparableRead
   pct:=100*float64(v.ComparableRead)/float64(v.ComparableInput)
   out.ComparableUncached=&uncached;out.WeightedHitPercent=&pct
  }
  result=out
  return nil
 })
 return result,err
}
