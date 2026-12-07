package server

import (
 "context"
 "encoding/json"
 "strings"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

func TestAgentUnifiedContextUsageExactWindow(t *testing.T){
 s,id:=newAgentConversationFixture(t,"stateless")
 r:=ownerAgentRunProviderResolver{server:s,owner:"local"}
 spec:=agentchat.RunSpec{RunID:"usage-run",ConversationID:id,ProviderID:"p",ModelID:"m"}
 meta:=agentchat.DiagnosticEvent{Event:"request.built",Stage:"request_build",ProviderID:"p",ModelID:"m",APIType:"responses",ContextMode:"stateless",RequestBytes:100,RequestSHA256:agentchat.BodyDigest([]byte("private source"))}
 m:=agentchat.ProviderPayloadMeasurement{CanonicalBytes:100,WireBytes:100}
 input,output,read,write,reason:=100,20,80,0,5
 exact:=agentchat.ProviderCacheUsage{InputTotal:&input,OutputTotal:&output,ReasoningTotal:&reason,ReadTokens:&read,WriteTokens:&write,ComparableTotal:true}
 _,finish:=r.BeginProviderAttemptCacheDiagnostics(context.Background(),spec,1,m,meta,"")
 if finish==nil{t.Fatal("missing callback")}
 finish(agentchat.AttemptResponse,exact,input,time.Second)
 // Duplicate terminal callback cannot inflate or replace the sample.
 finish(agentchat.AttemptResponse,agentchat.ProviderCacheUsage{},input,time.Second)
 _,finish=r.BeginProviderAttemptCacheDiagnostics(context.Background(),spec,2,m,meta,"")
 finish(agentchat.AttemptContextRejected,exact,input,time.Second)
 _,finish=r.BeginProviderAttemptCacheDiagnostics(context.Background(),spec,3,m,meta,"")
 finish(agentchat.AttemptResponse,agentchat.ProviderCacheUsage{},999,time.Second)
 d:=s.debugStore()
 d.mu.Lock()
 var traces []agentDebugTrace
 for _,tr:=range d.owner("local").Traces{if tr.Action=="unified_provider_attempt"{traces=append(traces,*tr)}}
 d.mu.Unlock()
 if len(traces)!=3{t.Fatal("expected separate attempts",len(traces))}
 view:=agentUnifiedContextUsage(id,append(append([]agentDebugTrace(nil),traces...),traces[0]),time.Time{})
 if view==nil||view.Attempts!=3||view.Successes!=2||view.Input.Samples!=1||view.Input.Total!=100||view.Output.Total!=20||view.Reasoning.Total!=5||view.CacheWrite.Samples!=1||view.CacheWrite.Total!=0||view.ComparableSamples!=1||view.ComparableUncached==nil||*view.ComparableUncached!=20||view.WeightedHitPercent==nil||*view.WeightedHitPercent!=80{t.Fatal("incorrect observed usage",view)}
 if got:=agentUnifiedContextUsage("other",traces,time.Time{});got!=nil{t.Fatal("foreign session exposed")}
 if got:=agentUnifiedContextUsage(id,traces,time.Now().Add(time.Second));got!=nil{t.Fatal("pre-clear usage exported")}
 // Provider usage pointers must not remain live after the callback.
 input=500
 if *traces[0].UnifiedContextUsage.Input!=100{t.Fatal("sample mutated")}
 raw,e:=json.Marshal(view)
 if e!=nil||strings.Contains(string(raw),"private source")||strings.Contains(string(raw),meta.RequestSHA256){t.Fatal("unsafe usage export",e)}
}
func TestAgentUnifiedContextUsageUnavailableAndIncomparable(t *testing.T){
 now:=time.Now().UTC()
 read,bad,output,reason:=0,-1,3,4
 u:=agentMakeUnifiedUsageSample(agentchat.ProviderCacheUsage{InputTotal:&bad,OutputTotal:&output,ReasoningTotal:&reason,ReadTokens:&read,ComparableTotal:true},true,now)
 tr:=agentDebugTrace{ID:"sample",SessionID:"s",Action:"unified_provider_attempt",CreatedAt:now,UnifiedContextUsage:u}
 v:=agentUnifiedContextUsage("s",[]agentDebugTrace{tr},time.Time{})
 if v==nil||v.Input.Samples!=0||v.CacheRead.Samples!=1||v.CacheRead.Total!=0||v.Reasoning.Samples!=0||v.ComparableUncached!=nil||v.WeightedHitPercent!=nil{t.Fatal("missing/invalid usage treated as comparable",v)}
}
