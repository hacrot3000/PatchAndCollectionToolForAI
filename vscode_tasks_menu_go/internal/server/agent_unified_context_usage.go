package server

import (
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

// Diagnostic-only terminal observation. Pointer counts preserve explicit
// zero versus absent/invalid usage. Never serialize ProviderCacheUsage
// itself or copy provider-controlled text into this record.
type agentUnifiedUsageSample struct{
 At time.Time `json:"at"`
 Success bool `json:"success"`
 Input *int `json:"input"`
 Output *int `json:"output"`
 Reasoning *int `json:"reasoning_subset"`
 CacheRead *int `json:"cache_read"`
 CacheWrite *int `json:"cache_write"`
 Comparable bool `json:"comparable"`
}
func agentExactUsageCount(v *int)*int{
 if v==nil||*v<0||*v>1000000000{return nil}
 n:=*v
 return &n
}
func agentMakeUnifiedUsageSample(u agentchat.ProviderCacheUsage,success bool,at time.Time)*agentUnifiedUsageSample{
 s:=&agentUnifiedUsageSample{At:at,Success:success}
 if !success{return s}
 s.Input=agentExactUsageCount(u.InputTotal)
 s.Output=agentExactUsageCount(u.OutputTotal)
 s.Reasoning=agentExactUsageCount(u.ReasoningTotal)
 if s.Reasoning!=nil&&s.Output!=nil&&*s.Reasoning>*s.Output{s.Reasoning=nil}
 s.CacheRead=agentExactUsageCount(u.ReadTokens)
 s.CacheWrite=agentExactUsageCount(u.WriteTokens)
 s.Comparable=u.ComparableTotal&&s.Input!=nil&&*s.Input>0&&s.CacheRead!=nil&&*s.CacheRead<=*s.Input
 return s
}

// The resolver creates one owner-scoped trace per actual Unified attempt.
// Record the first terminal callback only; a late duplicate cannot count
// twice or overwrite it. Do not recreate traces removed by Clear/retention.
func(r *agentDebugRecorder)recordUnifiedContextUsage(u agentchat.ProviderCacheUsage,success bool){
 if r==nil||r.store==nil{return}
 now:=time.Now().UTC()
 sample:=agentMakeUnifiedUsageSample(u,success,now)
 r.store.mu.Lock();defer r.store.mu.Unlock()
 o:=r.store.owner(r.owner)
 r.store.pruneLocked(o,now)
 for _,tr:=range o.Traces{
  if tr.ID==r.traceID&&tr.Action=="unified_provider_attempt"{
   if tr.UnifiedContextUsage==nil{
    tr.UnifiedContextUsage=sample
    tr.UpdatedAt=now
   }
   return
  }
 }
}
type agentUsageCounter struct{
 Samples int `json:"samples"`
 Total uint64 `json:"total"`
}
func(c *agentUsageCounter)add(v *int){
 if n:=agentExactUsageCount(v);n!=nil{c.Samples++;c.Total+=uint64(*n)}
}
type agentUnifiedUsageView struct{
 Scope string `json:"scope"`
 Attempts int `json:"attempts"`
 Successes int `json:"successes"`
 Input agentUsageCounter `json:"input"`
 Output agentUsageCounter `json:"output"`
 Reasoning agentUsageCounter `json:"reasoning_subset"`
 CacheRead agentUsageCounter `json:"cache_read"`
 CacheWrite agentUsageCounter `json:"cache_write"`
 ComparableSamples int `json:"comparable_samples"`
 ComparableInput uint64 `json:"comparable_input"`
 ComparableCached uint64 `json:"comparable_cached"`
 ComparableUncached *uint64 `json:"comparable_uncached"`
 WeightedHitPercent *float64 `json:"weighted_hit_percent"`
}

// Use only the already owner-filtered bounded trace snapshot. Different
// provider scopes may be represented; do not combine this window with
// Legacy durable aggregates or present it as billing/lifetime usage.
func agentUnifiedContextUsage(sessionID string,traces []agentDebugTrace,after time.Time)*agentUnifiedUsageView{
 out:=&agentUnifiedUsageView{Scope:"retained Unified terminal attempt traces in visible debug window; may span provider scopes; not lifetime or billing"}
 seen:=map[string]bool{}
 for _,tr:=range traces{
  if tr.SessionID!=sessionID||tr.Action!="unified_provider_attempt"||tr.ID==""||seen[tr.ID]||tr.UnifiedContextUsage==nil{continue}
  u:=tr.UnifiedContextUsage
  if u.At.IsZero()||(!after.IsZero()&&(!tr.CreatedAt.After(after)||!u.At.After(after))){continue}
  seen[tr.ID]=true
  out.Attempts++
  if !u.Success{continue}
  out.Successes++
  out.Input.add(u.Input)
  out.Output.add(u.Output)
  out.Reasoning.add(u.Reasoning)
  out.CacheRead.add(u.CacheRead)
  out.CacheWrite.add(u.CacheWrite)
  if u.Comparable&&u.Input!=nil&&u.CacheRead!=nil&&*u.Input>0&&*u.Input<=1000000000&&*u.CacheRead>=0&&*u.CacheRead<=*u.Input{
   out.ComparableSamples++
   out.ComparableInput+=uint64(*u.Input)
   out.ComparableCached+=uint64(*u.CacheRead)
  }
 }
 if out.Attempts==0{return nil}
 if out.ComparableSamples>0{
  uncached:=out.ComparableInput-out.ComparableCached
  pct:=100*float64(out.ComparableCached)/float64(out.ComparableInput)
  out.ComparableUncached=&uncached
  out.WeightedHitPercent=&pct
 }
 return out
}
