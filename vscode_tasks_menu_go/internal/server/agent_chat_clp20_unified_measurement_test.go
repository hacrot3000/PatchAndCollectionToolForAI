package server

import (
 "context"
 "encoding/json"
 "time"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentchat"
)

func TestAgentCLP20UnifiedAttemptDebugTraceIsolation(t *testing.T){
 s,id:=newAgentConversationFixture(t,"stateless")
 r:=ownerAgentRunProviderResolver{server:s,owner:"local"}
 body,err:=agentchat.BuildResponsesRequest(agentchat.RequestConfig{Model:"m",Mode:agentchat.Stateless,Instructions:"private policy text",Next:[]agentchat.HistoryItem{{Type:"user",Content:"private objective text"}},MaxOutputTokens:8192})
 if err!=nil{t.Fatal(err)}
 m,err:=agentchat.MeasureProviderPayload("responses",body);if err!=nil{t.Fatal(err)}
 digest:=agentchat.BodyDigest(body)
 for _,run:=range []string{"run-one","run-two"}{
  r.ObserveProviderAttempt(agentchat.RunSpec{RunID:run,ConversationID:id,ProviderID:"p",ModelID:"m"},1,m,digest,agentchat.AttemptResponse)
 }
 d:=s.debugStore()
 d.mu.Lock();defer d.mu.Unlock()
 o:=d.owner("local")
 traces:=[]*agentDebugTrace{}
 for _,trace:=range o.Traces{if trace.Action=="unified_provider_attempt"{traces=append(traces,trace)}}
 if len(traces)!=2||traces[0].ID==traces[1].ID{t.Fatal("concurrent run trace identities merged")}
 for i,trace:=range traces{
  if trace.SessionID!=id||len(trace.Events)!=2{t.Fatalf("unexpected trace %+v",trace)}
  ev:=trace.Events[1]
  run:=[]string{"run-one","run-two"}[i]
  if ev.Event!="payload.budget"||ev.RequestSHA256!=digest||ev.RequestBytes!=len(body)||!strings.Contains(ev.SafeMessage,"run="+run)||!strings.Contains(ev.SafeMessage,"output_budget=8192")||!ev.Redacted{t.Fatalf("wrong attempt diagnostic %+v",ev)}
  raw,e:=json.Marshal(trace);if e!=nil{t.Fatal(e)}
  if strings.Contains(string(raw),"private policy text")||strings.Contains(string(raw),"private objective text")||len(trace.payload.Request)!=0||len(trace.payload.Response)!=0{t.Fatal("trace leaked raw content")}
 }
 if len(d.owner("another-owner").Traces)!=0{t.Fatal("owner trace leaked")}
}


func TestUnifiedCacheAttemptTraceHasExactUsageAndNoRawPayload(t *testing.T){
 s,id:=newAgentConversationFixture(t,"stateless")
 r:=ownerAgentRunProviderResolver{server:s,owner:"local"}
 spec:=agentchat.RunSpec{RunID:"run",ConversationID:id,ProviderID:"p",ModelID:"m"}
 meta:=agentchat.DiagnosticEvent{Event:"request.built",Stage:"request_build",ProviderID:"p",ModelID:"m",APIType:"responses",ContextMode:"stateless",RequestBytes:100,RequestSHA256:agentchat.BodyDigest([]byte("private fixture"))}
 m:=agentchat.ProviderPayloadMeasurement{CanonicalBytes:100,WireBytes:100}
 ctx,finish:=r.BeginProviderAttemptCacheDiagnostics(context.Background(),spec,1,m,meta,"")
 agentchat.RecordProviderDiagnostic(ctx,agentchat.DiagnosticEvent{Event:"cache.connection",Stage:"provider_cache",SafeMessage:"http1_connection=reused"})
 read:=80
 finish(agentchat.AttemptResponse,agentchat.ProviderCacheUsage{ReadTokens:&read,ComparableTotal:true},100,time.Second)
 d:=s.debugStore();d.mu.Lock();defer d.mu.Unlock()
 found:=0
 for _,trace:=range d.owner("local").Traces{
  if trace.Action!="unified_provider_attempt"{continue}
  found++
  events:=map[string]agentDebugEvent{}
  for _,ev:=range trace.Events{events[ev.Event]=ev}
  if events["cache.sample"].SafeMessage!="success=true; input=100; read=80; comparable=true"||events["cache.connection"].SafeMessage!="http1_connection=reused"||events["request.built"].APIType!="responses"||events["payload.budget"].RequestSHA256!=meta.RequestSHA256{t.Fatal("incomplete attempt trace",events)}
  if len(trace.payload.Request)!=0||len(trace.payload.Response)!=0{t.Fatal("raw capture")}
 }
 if found!=1{t.Fatal("expected one attempt trace",found)}
}
