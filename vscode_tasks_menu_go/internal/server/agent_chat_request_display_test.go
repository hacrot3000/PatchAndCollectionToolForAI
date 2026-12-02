package server

import (
 "bytes"
 "encoding/json"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

func TestAgentRequestDisplayUsesSerializedRequestAndPreservesWire(t *testing.T){
 at:=time.Date(2026,11,26,2,37,0,0,time.UTC)
 p:=agentchat.ProviderConfig{ID:"custom-r2d",APIType:"responses"}
 for _,tc:=range []struct{mode agentchat.ContextMode;prev,conv,effort,want string}{
  {agentchat.Stateless,"","","xhigh","stateless"},
  {agentchat.PreviousResponse,"resp-1","","high","previous_response"},
  {agentchat.Conversation,"","conv-1","medium","conversation"},
 }{
  item:=agentchat.HistoryItem{Type:"user",Content:"Run test"}
  cfg:=agentchat.RequestConfig{Model:"gpt-6.1-sol",Instructions:"stable",Mode:tc.mode,PreviousResponseID:tc.prev,ConversationID:tc.conv,ReasoningEffort:tc.effort,Next:[]agentchat.HistoryItem{item}}
  raw,err:=agentchat.BuildResponsesRequest(cfg);if err!=nil{t.Fatal(err)}
  d:=agentRequestDisplay(p,raw,at)
  if d.ProviderID!=p.ID||d.ModelID!=cfg.Model||d.RequestContext!=tc.want||d.RequestEffort!=tc.effort||d.RequestAt!="2026-11-26T02:37:00Z"||d.RequestInputTokens<=0{t.Fatalf("wrong metadata: %+v",d)}
  if d.RequestInputReported{t.Fatal("pre-send estimate marked reported")}
  estimated:=d.RequestInputTokens
  cached:=43
  d=agentCompletedRequestDisplay(d,agentchat.ResponsesResult{InputTokens:86,Text:"fallback output",CacheUsage:agentchat.ProviderCacheUsage{ReadTokens:&cached,ComparableTotal:true}})
  if d.RequestCacheStatus!="comparable"||d.RequestCacheReadTokens!=43{t.Fatal("cache usage lost")}
  if !d.RequestInputReported||d.RequestInputTokens!=86||!d.RequestOutputEstimated{t.Fatal("independent usage provenance lost")}
  fallback:=agentCompletedRequestDisplay(agentchat.RequestDisplay{RequestInputTokens:estimated},agentchat.ResponsesResult{OutputTokens:127})
  if fallback.RequestInputReported||fallback.RequestInputTokens!=estimated||fallback.RequestOutputEstimated||fallback.RequestOutputTokens!=127{t.Fatal("input fallback lost")}
  d.RequestOutputTokens=127;d.RequestOutputEstimated=true
  stamped:=d.WithHistoryItem(item)
  encoded,err:=json.Marshal(stamped);if err!=nil{t.Fatal(err)}
  var restored agentchat.HistoryItem
  if err=json.Unmarshal(encoded,&restored);err!=nil||restored!=stamped{t.Fatal("metadata failed persistence roundtrip")}
  cfg.Next=[]agentchat.HistoryItem{restored}
  wire,err:=agentchat.BuildResponsesRequest(cfg);if err!=nil||!bytes.Equal(wire,raw){t.Fatalf("display metadata modified provider payload: %v",err)}
  x:=agentchat.Session{}
  appendAgentProviderResult(&x,agentchat.ResponsesResult{Text:"done",RequestDisplay:d},false)
  if len(x.History)!=1||x.History[0].RequestAt!=d.RequestAt||x.History[0].RequestEffort!=d.RequestEffort||!x.History[0].RequestInputReported||x.History[0].RequestInputTokens!=86||x.History[0].RequestOutputTokens!=127||!x.History[0].RequestOutputEstimated||x.History[0].RequestCacheStatus!="comparable"||x.History[0].RequestCacheReadTokens!=43{t.Fatal("assistant lost pinned request display")}
 }
}

func TestAgentCompletedRequestDisplayCacheProvenance(t *testing.T){
 zero,read,tooLarge,invalid:=0,50,101,-1
 for _,tc:=range []struct{name string;input int;read *int;comparable bool;status string;count int}{
  {"missing",100,nil,false,"unreported",0},
  {"actual miss",100,&zero,true,"comparable",0},
  {"actual hit",100,&read,true,"comparable",50},
  {"separate count",100,&read,false,"read_only",50},
  {"estimated denominator",0,&read,true,"read_only",50},
  {"inconsistent total",100,&tooLarge,true,"read_only",101},
  {"invalid",100,&invalid,true,"unreported",0},
 }{
  t.Run(tc.name,func(t *testing.T){
   d:=agentCompletedRequestDisplay(agentchat.RequestDisplay{RequestInputTokens:200},agentchat.ResponsesResult{InputTokens:tc.input,CacheUsage:agentchat.ProviderCacheUsage{ReadTokens:tc.read,ComparableTotal:tc.comparable}})
   if d.RequestCacheStatus!=tc.status||d.RequestCacheReadTokens!=tc.count{t.Fatalf("bad cache metadata: %+v",d)}
  })
 }
}
