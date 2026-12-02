package agentchat

import (
 "strings"
 "testing"
 "time"
)

func TestUnifiedPrefixBaselineSuccessfulAndOrdered(t *testing.T){
 b:=&unifiedPrefixBaselines{}
 now:=time.Now()
 scope:=BodyDigest([]byte("scope"))
 build:=func(tail string)[]byte{
  raw,e:=BuildResponsesRequest(RequestConfig{Model:"m",Mode:Stateless,Instructions:strings.Repeat("stable ",1000),History:[]HistoryItem{{Type:"user",Content:"goal"}},Next:[]HistoryItem{{Type:"user",Content:tail}}})
  if e!=nil{t.Fatal(e)};return raw
 }
 zero:=0;u:=ProviderCacheUsage{ReadTokens:&zero,ComparableTotal:true}
 a:=b.begin(scope,"responses",build("one"),now)
 if a==nil||!strings.Contains(b.finish(a,now,100,u,true),"baseline_unavailable"){t.Fatal("initial baseline")}
 old:=b.begin(scope,"responses",build("old"),now.Add(time.Second))
 newer:=b.begin(scope,"responses",build("new"),now.Add(2*time.Second))
 b.finish(newer,now.Add(3*time.Second),100,u,true)
 b.finish(old,now.Add(4*time.Second),100,u,true)
 current:=b.begin(scope,"responses",build("new"),now.Add(5*time.Second))
 if current.previous==nil||!strings.Contains(b.finish(current,now.Add(6*time.Second),100,u,false),"attempt_failed"){t.Fatal("missing previous or failure")}
 next:=b.begin(scope,"responses",build("new"),now.Add(7*time.Second))
 q:=b.finish(next,now.Add(8*time.Second),100,u,true)
 if !strings.Contains(q,"reason=identical")||!strings.Contains(q,"zero_read_stable_local_prefix"){t.Fatal(q)}
 other:=b.begin(BodyDigest([]byte("other")),"responses",build("new"),now.Add(9*time.Second))
 if other.previous!=nil{t.Fatal("scope leak")}
 expired:=b.begin(scope,"responses",build("new"),now.Add(time.Hour))
 if expired.previous!=nil{t.Fatal("expired baseline used")}
}
