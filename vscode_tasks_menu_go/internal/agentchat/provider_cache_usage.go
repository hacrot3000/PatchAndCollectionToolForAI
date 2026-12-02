package agentchat

import (
 "context"
 "fmt"
 "net/http"
 "strings"
)

// nil is unreported; zero is an actual provider-reported cache miss.
type ProviderCacheUsage struct {
 ReadTokens *int
 WriteTokens *int
 ComparableTotal bool
 // Exact reported totals, including explicit zero. Kept separate from
 // legacy numeric fields and never synthesized from an estimate.
 InputTotal *int
 OutputTotal *int
 ReasoningTotal *int
 // Safe, bounded per-response field provenance. Not persisted or used as authority.
 fieldEvidence string
}
type CacheUsageFields struct {
 InputDetails struct{CachedTokens *int `json:"cached_tokens"`; CacheWriteTokens *int `json:"cache_write_tokens"`} `json:"input_tokens_details"`
 PromptDetails struct{CachedTokens *int `json:"cached_tokens"`; CacheWriteTokens *int `json:"cache_write_tokens"`} `json:"prompt_tokens_details"`
 PromptCacheHit *int `json:"prompt_cache_hit_tokens"`
 CacheRead *int `json:"cache_read_input_tokens"`
 CacheWrite *int `json:"cache_creation_input_tokens"`
 OutputDetails struct{ReasoningTokens *int `json:"reasoning_tokens"`} `json:"output_tokens_details"`
 CompletionDetails struct{ReasoningTokens *int `json:"reasoning_tokens"`} `json:"completion_tokens_details"`
}
func reportedTokenValue(v *int)int{if v==nil{return 0};return *v}
func(f CacheUsageFields)normalizedReported(input,output *int)ProviderCacheUsage{
 u:=f.normalized(reportedTokenValue(input))
 if validReportedTokenCount(input){u.InputTotal=input}
 if validReportedTokenCount(output){u.OutputTotal=output}
 a,b:=f.OutputDetails.ReasoningTokens,f.CompletionDetails.ReasoningTokens
 // Contradictory/invalid aliases or a reasoning count larger than the
 // reported output are unavailable, not zero. Reasoning is a subset.
 if a!=nil&&!validReportedTokenCount(a)||b!=nil&&!validReportedTokenCount(b)||a!=nil&&b!=nil&&*a!=*b{return u}
 if a==nil{a=b}
 if validReportedTokenCount(a)&&(u.OutputTotal==nil||*a<=*u.OutputTotal){u.ReasoningTotal=a}
 return u
}
func(u ProviderCacheUsage) usageTotalsReported()bool{return u.InputTotal!=nil||u.OutputTotal!=nil||u.ReasoningTotal!=nil}
func validReportedTokenCount(n *int)bool{return n!=nil&&*n>=0&&*n<=1000000000}
// A compatibility gateway may emit more than one alias. Equal aliases are
// harmless; contradictory aliases are not evidence of a hit OR a miss.
// Do not select the largest value or assume which upstream accounting is right.
func(f CacheUsageFields)normalized(total int)ProviderCacheUsage{
 var out ProviderCacheUsage
 type field struct{name string; value *int}
 reads:=[]field{{"input_cached",f.InputDetails.CachedTokens},{"prompt_cached",f.PromptDetails.CachedTokens},{"prompt_hit",f.PromptCacheHit},{"cache_read",f.CacheRead}}
 writes:=[]field{{"input_write",f.InputDetails.CacheWriteTokens},{"prompt_write",f.PromptDetails.CacheWriteTokens},{"cache_creation",f.CacheWrite}}
 var evidence []string
 record:=func(fields []field){
  for _,v:=range fields{
   if v.value==nil{continue}
   value:="invalid"
   if validReportedTokenCount(v.value){value=fmt.Sprint(*v.value)}
   evidence=append(evidence,v.name+"="+value)
  }
 }
 record(reads);record(writes)
 // Compare all reported bounded read aliases, even a legacy cache_read
 // field whose denominator is not independently comparable.
 conflict:=func(fields []field)bool{
  var first *int
  for _,v:=range fields{
   if !validReportedTokenCount(v.value){continue}
   if first!=nil&&*first!=*v.value{return true}
   first=v.value
  }
  return false
 }
 readConflict,writeConflict:=conflict(reads),conflict(writes)
 selectedRead,selectedWrite:="unreported","unreported"
 if !readConflict{
  for _,v:=range reads[:3]{
   if validReportedTokenCount(v.value)&&total>0&&total<=1000000000&&*v.value<=total{out.ReadTokens=v.value;out.ComparableTotal=true;selectedRead=v.name;break}
  }
  if out.ReadTokens==nil&&validReportedTokenCount(f.CacheRead){out.ReadTokens=f.CacheRead;selectedRead="cache_read"}
 }
 if !writeConflict{
  for _,v:=range writes{if validReportedTokenCount(v.value){out.WriteTokens=v.value;selectedWrite=v.name;break}}
 }
 if len(evidence)>0{
  out.fieldEvidence=fmt.Sprintf("read_conflict=%t; write_conflict=%t; selected_read=%s; selected_write=%s; %s",readConflict,writeConflict,selectedRead,selectedWrite,strings.Join(evidence,"; "))
 }
 return out
}
// FieldEvidence contains only fixed field names, bounded integer counts and
// fixed flags; no upstream identifiers, arbitrary strings or raw usage JSON.
func(u ProviderCacheUsage) FieldEvidence()string{return u.fieldEvidence}
func(u ProviderCacheUsage)Reported()bool{return u.ReadTokens!=nil||u.WriteTokens!=nil}
func(u ProviderCacheUsage)Summary(total int)string{
 read,write,hit:="unreported","unreported","unreported"
 if validReportedTokenCount(u.ReadTokens){read=fmt.Sprint(*u.ReadTokens);if u.ComparableTotal&&total>0&&*u.ReadTokens<=total{hit=fmt.Sprintf("%.1f%%",100*float64(*u.ReadTokens)/float64(total))}}
 if validReportedTokenCount(u.WriteTokens){write=fmt.Sprint(*u.WriteTokens)}
 return fmt.Sprintf("Cache Read: %s · Cache Write: %s · Cache Hit: %s",read,write,hit)
}
// Compare opaque backend hints without exporting arbitrary headers, hostnames,
// account identifiers or secrets. Absence is not proof of failover.
func recordProviderBackend(ctx context.Context,h http.Header){
 var hints []string
 for _,name:=range []string{"X-Backend-Id","X-Upstream-Id","X-Provider-Id"}{
  v:=strings.TrimSpace(h.Get(name))
  if v!=""&&len(v)<=256{
   fingerprint:=BodyDigest([]byte(name+"\x00"+v))[:16]
   // Preserve the legacy first-hint event and fingerprint format. Additional
   // independent hints may reveal upstream changes behind a stable gateway.
   if len(hints)==0{
    RecordProviderDiagnostic(ctx,DiagnosticEvent{Level:"info",Stage:"provider_cache",Event:"cache.backend",SafeMessage:"backend fingerprint="+fingerprint})
   }
   hints=append(hints,name+"="+fingerprint)
  }
 }
 if len(hints)==0{
  RecordProviderDiagnostic(ctx,DiagnosticEvent{Level:"info",Stage:"provider_cache",Event:"cache.backend_hints",SafeMessage:"unreported; no usable allowlisted response header"})
  return
 }
 RecordProviderDiagnostic(ctx,DiagnosticEvent{Level:"info",Stage:"provider_cache",Event:"cache.backend_hints",SafeMessage:strings.Join(hints,"; ")})
}


// Exact, bounded per-attempt sample independent of the optional observation
// sidecar. Comparable is explicit; never infer token totals from percentages.
func(u ProviderCacheUsage) ExperimentSample(total int,success bool)string{
 input,read:="unreported","unreported"
 if total>0&&total<=1000000000&&success{input=fmt.Sprint(total)}
 if validReportedTokenCount(u.ReadTokens)&&success{read=fmt.Sprint(*u.ReadTokens)}
 comparable:=success&&u.ComparableTotal&&input!="unreported"&&read!="unreported"&&*u.ReadTokens<=total
 return fmt.Sprintf("success=%t; input=%s; read=%s; comparable=%t",success,input,read,comparable)
}
