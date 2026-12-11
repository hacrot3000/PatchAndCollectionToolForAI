package server

import (
 "time"
 "bletonfc/vscode_tasks_menu/internal/agentchat"
 "bletonfc/vscode_tasks_menu/internal/agentchat/contextcompact"
)

// Measure the serialized request, not the mutable conversation selection.
// RequestAt is the local admission/start timestamp, not provider completion.
func agentRequestDisplay(p agentchat.ProviderConfig,payload []byte,at time.Time) agentchat.RequestDisplay{
 meta:=agentRequestDiagnosticMetadata(payload)
 model:=modelFromAgentPayload(payload)
 if model==""||p.ID==""{return agentchat.RequestDisplay{}}
 effort:=meta.Reasoning
 if effort==""{effort="default"}
 mode:=meta.ContextMode
 if p.APIType=="chat_completions"{mode="stateless"}
 d:=agentchat.RequestDisplay{ProviderID:p.ID,ModelID:model,RequestEffort:effort,RequestContext:mode,RequestAt:at.UTC().Format(time.RFC3339Nano)}
 d.CommandRequestAdvertised=commandRequestAdvertised(payload)
 if measurement,e:=agentchat.MeasureProviderPayload(p.APIType,payload);e==nil{d.RequestInputTokens=measurement.EstimatedInputTokens}
 return d
}

// The provider's completed response usage includes tool arguments and may
// include reasoning. Use the same marked fallback as cumulative accounting
// only if usage is absent. Never estimate failed or still-streaming replies.
func agentResponseOutputTokens(result agentchat.ResponsesResult)(int,bool){
 if result.OutputTokens>0{return result.OutputTokens,false}
 out:=contextcompact.Tokens(result.Text)
 for _,call:=range result.Calls{out+=contextcompact.Tokens(call.Arguments)}
 return out,true
}

 // Replace only the display estimate with positive provider-reported usage.
 // Keep the conservative admission estimate and all provider payloads unchanged.
func agentCompletedRequestDisplay(d agentchat.RequestDisplay,result agentchat.ResponsesResult) agentchat.RequestDisplay {
 if result.InputTokens>0{
  d.RequestInputTokens=result.InputTokens
  d.RequestInputReported=true
 }
 d.RequestOutputTokens,d.RequestOutputEstimated=agentResponseOutputTokens(result)
 // Use the existing normalized provider cache usage, never estimate a hit
 // from local history or divide a separate cache count by an unrelated total.
 d.RequestCacheStatus="unreported"
 d.RequestCacheReadTokens=0
 if read:=result.CacheUsage.ReadTokens;read!=nil&&*read>=0&&*read<=1000000000{
  d.RequestCacheStatus="read_only"
  d.RequestCacheReadTokens=*read
  if result.CacheUsage.ComparableTotal&&result.InputTokens>0&&*read<=result.InputTokens{
   d.RequestCacheStatus="comparable"
  }
 }
 return d
}
