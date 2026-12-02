package agentchat

import(
 "strings"
 "testing"
 "time"
)

func TestCacheObservationInstructionBlockPrefix(t *testing.T){
 for _,api:=range []string{"responses","chat_completions"}{
  c:=RequestConfig{Model:"model",Mode:Stateless,Instructions:strings.Repeat("a",3500)+" old plan",Next:[]HistoryItem{{Type:"user",Content:"goal"}}}
  raw,e:=BuildResponsesRequest(c);if e!=nil{t.Fatal(e)}
  a,e:=cacheSnapshot(api,raw);if e!=nil{t.Fatal(e)}
  c.Instructions=strings.Repeat("a",3500)+" updated plan"
  raw,e=BuildResponsesRequest(c);if e!=nil{t.Fatal(e)}
  b,e:=cacheSnapshot(api,raw);if e!=nil{t.Fatal(e)}
  if _,_,why:=compareCacheSnapshots(a,b);why!="instructions_changed"{t.Fatal(why)}
  if n:=commonInstructionBlockBytes(a,b);n!=3072{t.Fatalf("%s: %d",api,n)}
  if n:=len(instructionBlockDigests(strings.Repeat("x",1<<20)));n!=maxCacheInstructionBlocks{t.Fatal("unbounded instruction hashes")}
 }
}

func TestCacheObservationSuccessBaselineSurvivesFailedRetryAndRestart(t *testing.T){
 s,x,original:=sendingAttemptFixture(t)
 p:=ProviderConfig{ID:"provider",APIType:"responses",BaseURL:"https://gateway.example/v1",Models:[]ModelConfig{{ID:"model"}}}
 cfg:=RequestConfig{Model:"model",Mode:Stateless,Instructions:"stable policy",Next:[]HistoryItem{{Type:"user",Content:"original task"}}}
 a,e:=BuildResponsesRequest(cfg);if e!=nil{t.Fatal(e)}
 cfg.Next=[]HistoryItem{{Type:"user",Content:"unrelated reduced retry"}}
 b,e:=BuildResponsesRequest(cfg);if e!=nil{t.Fatal(e)}
 cfg.History=[]HistoryItem{{Type:"user",Content:"original task"}}
 cfg.Next=[]HistoryItem{{Type:"user",Content:"continue"}}
 c,e:=BuildResponsesRequest(cfg);if e!=nil{t.Fatal(e)}
 if _,e=s.RecordProviderAttempt(x.ID,x.Owner,x.ProviderRun.ID,1,original,false);e!=nil{t.Fatal(e)}
 now:=time.Now().UTC()
 read:=100;u:=ProviderCacheUsage{ReadTokens:&read,ComparableTotal:true}
 for i,v:=range []struct{body []byte;success bool}{{a,true},{b,false},{c,true}}{
  if _,e=s.RecordProviderAttempt(x.ID,x.Owner,x.ProviderRun.ID,uint64(i+2),v.body,false);e!=nil{t.Fatal(e)}
  detail,_,e:=s.RecordCacheObservation(x.ID,x.Owner,x.ProviderRun.ID,uint64(i+2),p,"credential",v.body,now.Add(time.Duration(i)*time.Minute),200,u,v.success)
  if e!=nil{t.Fatal(e)}
  if i==2&&(!strings.Contains(detail,"reason=history_prefix_changed")||!strings.Contains(detail,"last_success_reason=append_only")||!strings.Contains(detail,"last_success_common_items=1")){t.Fatalf("lost success baseline: %s",detail)}
  s,e=NewStore(s.dir);if e!=nil{t.Fatal(e)}
 }
}


func TestCacheObservationNearZeroUsesComparableSamplesOnly(t *testing.T){
 s,x,original:=sendingAttemptFixture(t)
 p:=ProviderConfig{ID:"provider",APIType:"responses",BaseURL:"https://gateway.example/v1",Models:[]ModelConfig{{ID:"model"}}}
 body,e:=BuildResponsesRequest(RequestConfig{Model:"model",Mode:Stateless,Instructions:"policy",Next:[]HistoryItem{{Type:"user",Content:"goal"}}});if e!=nil{t.Fatal(e)}
 if _,e=s.RecordProviderAttempt(x.ID,x.Owner,x.ProviderRun.ID,1,original,false);e!=nil{t.Fatal(e)}
 now:=time.Now().UTC()
 zero,below,boundary,above:=0,9,10,800
 usages:=[]ProviderCacheUsage{{},{ReadTokens:&zero,ComparableTotal:true},{ReadTokens:&below,ComparableTotal:true},{ReadTokens:&boundary,ComparableTotal:true},{ReadTokens:&above,ComparableTotal:true},{ReadTokens:&zero}}
 for i,u:=range usages{
  attempt:=uint64(i+2)
  if _,e=s.RecordProviderAttempt(x.ID,x.Owner,x.ProviderRun.ID,attempt,body,false);e!=nil{t.Fatal(e)}
  _,stats,e:=s.RecordCacheObservation(x.ID,x.Owner,x.ProviderRun.ID,attempt,p,"credential",body,now.Add(time.Duration(i)*time.Second),1000,u,true)
  if e!=nil{t.Fatal(e)}
  if i==0&&!strings.Contains(stats,"reported_cache_read_total=unreported"){t.Fatal(stats)}
  if i==len(usages)-1&&(!strings.Contains(stats,"near_zero_samples=4; near_zero_hits=2; near_zero_rate=50.0%")||!strings.Contains(stats,"zero_read=2")){t.Fatal(stats)}
 }
}

func TestCachePrefixQualityDistinguishesStableMissFromMissingUsage(t *testing.T) {
 a:=cachePrefixSnapshot{Instructions:cachePrefixPart{Bytes:1000},Tools:cachePrefixPart{Bytes:1000},Input:[]cachePrefixPart{{Bytes:8000}}}
 b:=a
 b.Input=append(append([]cachePrefixPart(nil),a.Input...),cachePrefixPart{Bytes:10000})
 zero,hit:=0,900
 for _,tc:=range []struct{usage ProviderCacheUsage;success bool;common int;want string}{
  {ProviderCacheUsage{ReadTokens:&zero,ComparableTotal:true},true,10000,"zero_read_stable_local_prefix"},
  {ProviderCacheUsage{ReadTokens:&zero,ComparableTotal:true},true,2000,"zero_read_local_prefix_changed_or_short"},
  {ProviderCacheUsage{},true,10000,"usage_unreported_or_incomparable"},
  {ProviderCacheUsage{ReadTokens:&zero},true,10000,"usage_unreported_or_incomparable"},
  {ProviderCacheUsage{ReadTokens:&hit,ComparableTotal:true},true,10000,"signal=none"},
  {ProviderCacheUsage{ReadTokens:&zero,ComparableTotal:true},false,10000,"attempt_failed"},
 }{
  got:=cachePrefixQuality(&a,&b,tc.common,"append_only",1000,tc.usage,tc.success)
  if !strings.Contains(got,tc.want){t.Fatal(got)}
  if tc.common==10000&&!strings.Contains(got,"previous_coverage=100.00%; current_coverage=50.00%"){t.Fatal(got)}
 }
 if got:=cachePrefixQuality(nil,&b,0,"unreported",1000,ProviderCacheUsage{},true);!strings.Contains(got,"baseline_unavailable"){t.Fatal(got)}
 b.Stateful=true
 if got:=cachePrefixQuality(&a,&b,10000,"append_only",1000,ProviderCacheUsage{},true);!strings.Contains(got,"baseline_unavailable"){t.Fatal(got)}
}


func TestCacheObservationMissBreakdownUsesLastSuccessAndComparableUsage(t *testing.T){
 s,x,original:=sendingAttemptFixture(t)
 p:=ProviderConfig{ID:"provider",APIType:"responses",BaseURL:"https://gateway.example/v1",Models:[]ModelConfig{{ID:"model"}}}
 cfg:=RequestConfig{Model:"model",Mode:Stateless,Instructions:strings.Repeat("stable policy ",500),Next:[]HistoryItem{{Type:"user",Content:"goal"}}}
 a,e:=BuildResponsesRequest(cfg);if e!=nil{t.Fatal(e)}
 cfg.History=cfg.Next;cfg.Next=[]HistoryItem{{Type:"user",Content:"continue"}}
 b,e:=BuildResponsesRequest(cfg);if e!=nil{t.Fatal(e)}
 cfg.Instructions+=" revised trusted policy"
 c,e:=BuildResponsesRequest(cfg);if e!=nil{t.Fatal(e)}
 if _,e=s.RecordProviderAttempt(x.ID,x.Owner,x.ProviderRun.ID,1,original,false);e!=nil{t.Fatal(e)}
 zero,hit:=0,900
 z:=ProviderCacheUsage{ReadTokens:&zero,ComparableTotal:true}
 h:=ProviderCacheUsage{ReadTokens:&hit,ComparableTotal:true}
 now:=time.Now().UTC()
 for i,v:=range []struct{body []byte;usage ProviderCacheUsage;ok bool}{{a,z,true},{c,z,false},{b,z,true},{b,h,true},{c,z,true},{c,ProviderCacheUsage{},true}}{
  attempt:=uint64(i+2)
  if _,e=s.RecordProviderAttempt(x.ID,x.Owner,x.ProviderRun.ID,attempt,v.body,false);e!=nil{t.Fatal(e)}
  _,stats,e:=s.RecordCacheObservation(x.ID,x.Owner,x.ProviderRun.ID,attempt,p,"credential",v.body,now.Add(time.Duration(i)*time.Second),1000,v.usage,v.ok);if e!=nil{t.Fatal(e)}
  if i==5&&(!strings.Contains(stats,"stable_prefix_samples=2; stable_prefix_zero=1; stable_prefix_zero_rate=50.0%")||!strings.Contains(stats,"changed_or_short_prefix_samples=1; changed_or_short_prefix_zero=1")){t.Fatal(stats)}
  s,e=NewStore(s.dir);if e!=nil{t.Fatal(e)}
 }
}
