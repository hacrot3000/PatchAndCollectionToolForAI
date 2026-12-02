package agentchat

import (
 "strings"
 "testing"
)

func TestProviderCacheUsageConflictingAliases(t *testing.T){
 for _,tc:=range []struct{name,usage,want string;comparable bool}{
  {"zero_only",`"input_tokens_details":{"cached_tokens":0}`,"Cache Read: 0 · Cache Write: unreported · Cache Hit: 0.0%",true},
  {"equal_aliases",`"input_tokens_details":{"cached_tokens":80},"prompt_cache_hit_tokens":80,"cache_read_input_tokens":80`,"Cache Read: 80 · Cache Write: unreported · Cache Hit: 80.0%",true},
  {"conflicting_comparable",`"input_tokens_details":{"cached_tokens":0},"prompt_cache_hit_tokens":80`,"Cache Read: unreported · Cache Write: unreported · Cache Hit: unreported",false},
  {"conflicting_legacy",`"input_tokens_details":{"cached_tokens":0},"cache_read_input_tokens":80`,"Cache Read: unreported · Cache Write: unreported · Cache Hit: unreported",false},
  {"legacy_only",`"cache_read_input_tokens":80`,"Cache Read: 80 · Cache Write: unreported · Cache Hit: unreported",false},
  {"write_conflict",`"input_tokens_details":{"cached_tokens":80,"cache_write_tokens":0},"cache_creation_input_tokens":10`,"Cache Read: 80 · Cache Write: unreported · Cache Hit: 80.0%",true},
 }{
  t.Run(tc.name,func(t *testing.T){
   body:=[]byte(`{"id":"r","status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":100,`+tc.usage+`}}`)
   r,e:=ParseResponsesResult(body)
   if e!=nil||r.Text!="ok"||r.CacheUsage.Summary(r.InputTokens)!=tc.want||r.CacheUsage.ComparableTotal!=tc.comparable{t.Fatalf("usage: %+v %v",r,e)}
   if strings.Contains(tc.name,"conflicting"){
    if !strings.Contains(r.CacheUsage.FieldEvidence(),"read_conflict=true")||r.CacheUsage.ExperimentSample(100,true)!="success=true; input=100; read=unreported; comparable=false"{t.Fatal("conflict treated as real miss",r.CacheUsage.FieldEvidence())}
   }
  })
 }
}

func TestProviderCacheUsageConflictSurvivesStreamCompletion(t *testing.T){
 ev,e:=parseSSEEvent([]byte(`{"type":"response.completed","response":{"id":"r","status":"completed","usage":{"input_tokens":100,"input_tokens_details":{"cached_tokens":0},"cache_read_input_tokens":80}}}`))
 if e!=nil||ev.CacheUsage.ReadTokens!=nil||!strings.Contains(ev.CacheUsage.FieldEvidence(),"read_conflict=true"){t.Fatal("Responses SSE conflict lost",e)}
 a:=newChatStreamAccumulator()
 if e=a.apply([]byte(`{"id":"c","choices":[{"finish_reason":"stop","delta":{"content":"ok"}}]}`));e!=nil{t.Fatal(e)}
 if e=a.apply([]byte(`{"id":"c","choices":[],"usage":{"prompt_tokens":100,"completion_tokens":3,"prompt_tokens_details":{"cached_tokens":90}}}`));e!=nil{t.Fatal(e)}
 if e=a.apply([]byte(`{"id":"c","choices":[],"usage":{"prompt_tokens":100,"completion_tokens":3,"prompt_tokens_details":{"cached_tokens":0},"prompt_cache_hit_tokens":90}}`));e!=nil{t.Fatal(e)}
 if e=a.apply([]byte("[DONE]"));e!=nil{t.Fatal(e)}
 r,e:=a.result()
 if e!=nil||r.CacheUsage.ReadTokens!=nil||!strings.Contains(r.CacheUsage.FieldEvidence(),"read_conflict=true"){t.Fatal("Chat SSE conflict hidden by stale earlier sample",e)}
}
