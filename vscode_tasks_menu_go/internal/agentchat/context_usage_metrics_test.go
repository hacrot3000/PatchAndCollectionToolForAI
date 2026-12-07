package agentchat

import (
 "encoding/json"
 "strings"
 "testing"
 "time"
)

func TestContextUsageReportedZeroMissingAndReasoning(t *testing.T){
 var fields CacheUsageFields
 if e:=json.Unmarshal([]byte(`{"output_tokens_details":{"reasoning_tokens":0}}`),&fields);e!=nil{t.Fatal(e)}
 zero,output:=0,20
 u:=fields.normalizedReported(nil,&output)
 if u.InputTotal!=nil||u.OutputTotal==nil||*u.OutputTotal!=20||u.ReasoningTotal==nil||*u.ReasoningTotal!=0{t.Fatal("presence lost")}
 var totals contextUsageTotals
 totals.add(u);totals.add(fields.normalizedReported(&zero,nil))
 if got:=totals.summary();!strings.Contains(got,"input=0; input_samples=1; output=20; output_samples=1; reasoning_subset=0; reasoning_samples=2"){t.Fatal(got)}
 if e:=json.Unmarshal([]byte(`{"completion_tokens_details":{"reasoning_tokens":3}}`),&fields);e!=nil{t.Fatal(e)}
 if u=fields.normalizedReported(nil,&output);u.ReasoningTotal!=nil{t.Fatal("conflicting reasoning accepted")}
 if !strings.Contains((contextUsageTotals{}).summary(),"reasoning_subset=unreported"){t.Fatal("missing counted as zero")}
}

func TestContextUsageParsersAndStreaming(t *testing.T){
 a,e:=ParseResponsesResult([]byte(`{"id":"r","status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":100,"output_tokens":0,"output_tokens_details":{"reasoning_tokens":0},"input_tokens_details":{"cached_tokens":80}}}`))
 if e!=nil||a.CacheUsage.InputTotal==nil||*a.CacheUsage.InputTotal!=100||a.CacheUsage.OutputTotal==nil||*a.CacheUsage.OutputTotal!=0||a.CacheUsage.ReasoningTotal==nil{t.Fatal("Responses usage",e)}
 ev,e:=parseSSEEvent([]byte(`{"type":"response.completed","response":{"id":"r","status":"completed","usage":{"input_tokens":100,"output_tokens":10,"output_tokens_details":{"reasoning_tokens":5}}}}`))
 if e!=nil||ev.CacheUsage.ReasoningTotal==nil||*ev.CacheUsage.ReasoningTotal!=5{t.Fatal("Responses SSE usage",e)}
 acc:=newStreamAccumulator()
 if e=acc.apply(StreamEvent{TextDelta:"ok"});e!=nil{t.Fatal(e)}
 if e=acc.apply(ev);e!=nil{t.Fatal(e)}
 a,e=acc.result()
 if e!=nil||a.CacheUsage.OutputTotal==nil||*a.CacheUsage.OutputTotal!=10{t.Fatal("Responses accumulator lost totals",e)}
 chat:=newChatStreamAccumulator()
 for _,chunk:=range []string{`{"id":"c","choices":[{"delta":{"content":"ok"},"finish_reason":"stop"}]}`,`{"id":"c","choices":[],"usage":{"prompt_tokens":100,"completion_tokens":10,"completion_tokens_details":{"reasoning_tokens":3}}}`,"[DONE]"}{
  if e=chat.apply([]byte(chunk));e!=nil{t.Fatal(e)}
 }
 a,e=chat.result()
 if e!=nil||a.CacheUsage.ReasoningTotal==nil||*a.CacheUsage.ReasoningTotal!=3{t.Fatal("Chat SSE usage",e)}
}

func TestContextUsageAggregateDoesNotDoubleCountOrInventUsage(t *testing.T){
 s,x,original:=sendingAttemptFixture(t)
 p:=ProviderConfig{ID:"provider",APIType:"responses",BaseURL:"https://gateway.example/v1",Models:[]ModelConfig{{ID:"model"}}}
 cfg:=RequestConfig{Model:"model",Mode:Stateless,Instructions:"policy",Next:[]HistoryItem{{Type:"user",Content:"goal"}},MaxOutputTokens:32768}
 body,e:=BuildResponsesRequest(cfg);if e!=nil{t.Fatal(e)}
 reduced,ok:=RetryReducedOutputReservation(body);if !ok{t.Fatal("fixture")}
 if _,e=s.RecordProviderAttempt(x.ID,x.Owner,x.ProviderRun.ID,1,original,false);e!=nil{t.Fatal(e)}
 now:=time.Now().UTC()
 record:=func(attempt uint64,payload []byte,usage ProviderCacheUsage,success bool)string{
  _,stats,e:=s.RecordCacheObservation(x.ID,x.Owner,x.ProviderRun.ID,attempt,p,"key",payload,now.Add(time.Duration(attempt)*time.Second),100,usage,success)
  if e!=nil{t.Fatal(e)};return stats
 }
 if _,e=s.RecordProviderAttempt(x.ID,x.Owner,x.ProviderRun.ID,2,body,false,ProviderAttemptPolicy{Mode:RetryUnlimited});e!=nil{t.Fatal(e)}
 record(2,body,ProviderCacheUsage{},false)
 if e=s.RecordProviderAttemptHTTPOutcome(x.ID,x.Owner,x.ProviderRun.ID,2,ProviderPayloadDigest(body),AttemptContextRejected,400,true);e!=nil{t.Fatal(e)}
 if _,e=s.RecordProviderAttempt(x.ID,x.Owner,x.ProviderRun.ID,3,reduced,false,ProviderAttemptPolicy{Mode:RetryUnlimited,RecoveryGeneration:1});e!=nil{t.Fatal(e)}
 input,output,read,reason:=100,10,80,3
 usage:=ProviderCacheUsage{InputTotal:&input,OutputTotal:&output,ReasoningTotal:&reason,ReadTokens:&read,ComparableTotal:true}
 stats:=record(3,reduced,usage,true)
 if !strings.Contains(stats,"input=100; input_samples=1; output=10; output_samples=1; reasoning_subset=3; reasoning_samples=1")||!strings.Contains(stats,"comparable_uncached=20; recovery_same_input=1; recovery_changed_input=0"){t.Fatal(stats)}
 if _,_,e=s.RecordCacheObservation(x.ID,x.Owner,x.ProviderRun.ID,3,p,"key",reduced,now.Add(4*time.Second),100,usage,true);e==nil{t.Fatal("duplicate counted")}
 s,e=NewStore(s.dir);if e!=nil{t.Fatal(e)}
 if _,e=s.RecordProviderAttempt(x.ID,x.Owner,x.ProviderRun.ID,4,reduced,false,ProviderAttemptPolicy{Mode:RetryUnlimited,RecoveryGeneration:1});e!=nil{t.Fatal(e)}
 stats=record(4,reduced,ProviderCacheUsage{},true)
 if !strings.Contains(stats,"input=100; input_samples=1")||!strings.Contains(stats,"recovery_same_input=1; recovery_changed_input=0"){t.Fatal(stats)}
 view,e:=s.ReadContextUsageView(x.ID,x.Owner,x.Revision)
 if e!=nil||view==nil||view.Input.Samples!=1||view.Input.Total!=100||view.Output.Total!=10||view.Reasoning.Total!=3||view.ComparableUncached==nil||*view.ComparableUncached!=20||view.RecoverySameInput!=1{t.Fatal("structured usage",view,e)}
 if _,e=s.ReadContextUsageView(x.ID,"foreign",x.Revision);e==nil{t.Fatal("foreign usage")}
 if _,e=s.ReadContextUsageView(x.ID,x.Owner,x.Revision+1);e==nil{t.Fatal("stale usage")}
}

func TestContextUsageViewMissingSidecarIsUnavailableNotFailure(t *testing.T){
 s,x,_:=sendingAttemptFixture(t)
 view,e:=s.ReadContextUsageView(x.ID,x.Owner,x.Revision)
 if e!=nil||view!=nil{t.Fatal("missing observation must be unavailable",view,e)}
 if _,e=s.ReadContextUsageView(x.ID,"foreign",x.Revision);e==nil{t.Fatal("missing sidecar bypassed owner fence")}
}
