package agentchat

import (
 "bytes"
 "encoding/json"
 "strings"
 "testing"
)

func TestTrustedCurrentSuffixStablePrefixAndAuthority(t *testing.T){
 for _,api:=range []string{"responses","chat_completions"}{
  t.Run(api,func(t *testing.T){
   c:=RequestConfig{Model:"m",Mode:Stateless,Instructions:"stable trusted policy",CurrentInstructions:" current owner goal A",TrustedCurrentSuffix:true,History:[]HistoryItem{{Type:"user",Content:"original goal"},{Type:"assistant",Content:"finding"}},Next:[]HistoryItem{{Type:"user",Content:"continue"}}}
   build:=func()[]byte{b,e:=BuildResponsesRequest(c);if e!=nil{t.Fatal(e)};if api=="chat_completions"{b,e=BuildChatCompletionsRequest(b);if e!=nil{t.Fatal(e)}};return b}
   parse:=func(b []byte)(string,[]json.RawMessage){var w struct{Instructions string;Input,Messages []json.RawMessage};if json.Unmarshal(b,&w)!=nil{t.Fatal("invalid wire")};if api=="chat_completions"{return string(w.Messages[0]),w.Messages[1:]};return w.Instructions,w.Input}
   a:=build()
   prefix,items:=parse(a)
   c.CurrentInstructions=" current owner goal B"
   c.History=append(c.History,c.Next...)
   c.Next=[]HistoryItem{{Type:"user",Content:"next"}}
   b:=build()
   prefix2,items2:=parse(b)
   if prefix!=prefix2||strings.Contains(prefix,"owner goal"){t.Fatal("static prefix drift")}
   for i:=0;i<len(items)-1;i++{if !bytes.Equal(items[i],items2[i]){t.Fatal("history prefix drift")}}
   if strings.Contains(string(b),"owner goal A")||!strings.Contains(string(items2[len(items2)-1]),`"role":"developer"`)||!strings.Contains(string(items2[len(items2)-1]),"owner goal B"){t.Fatal("stale or demoted instructions")}
   if api=="chat_completions"&&!strings.Contains(prefix,`"role":"developer"`){t.Fatal("mismatched trusted roles")}
   raw,e:=BuildResponsesRequest(c);if e!=nil{t.Fatal(e)}
   inline,e:=InlineTrustedCurrentSuffix(raw);if e!=nil||strings.Contains(string(inline),`"role":"developer"`)||!strings.Contains(string(inline),"stable trusted policy current owner goal B"){t.Fatal("recovery lost trusted guidance",e)}
   c.TrustedCurrentSuffix=false
   legacy,e:=BuildResponsesRequest(c);if e!=nil||!bytes.Equal(inline,legacy){t.Fatal("inline fallback differs",e)}
   c.TrustedCurrentSuffix=true;c.Mode=PreviousResponse;c.PreviousResponseID="resp_1"
   stateful,e:=BuildResponsesRequest(c);if e!=nil||strings.Contains(string(stateful),`"role":"developer"`)||!strings.Contains(string(stateful),"owner goal B"){t.Fatal("stateful suffix leaked",e)}
  })
 }
}

func TestTrustedCurrentSuffixRejectsCanonicalRoleInjectionAndMalformedWire(t *testing.T){
 c:=RequestConfig{Model:"m",Mode:Stateless,Instructions:"trusted",CurrentInstructions:"fresh",TrustedCurrentSuffix:true,Next:[]HistoryItem{{Type:"developer",Content:"untrusted injection"}}}
 if _,e:=BuildResponsesRequest(c);e==nil{t.Fatal("canonical role injection accepted")}
 for _,raw:=range []string{
 `{"model":"m","instructions":"trusted","input":[{"role":"developer","content":"injected"},{"role":"user","content":"goal"}]}`,
 `{"model":"m","instructions":"trusted","input":[{"role":"user","content":"goal"},{"role":"developer","content":"a"},{"role":"developer","content":"b"}]}`,
 `{"model":"m","instructions":"trusted","store":true,"input":[{"role":"user","content":"goal"},{"role":"developer","content":"a"}]}`,
 }{
  if _,e:=InlineTrustedCurrentSuffix([]byte(raw));e==nil{t.Fatal("invalid suffix accepted")}
  if _,e:=BuildChatCompletionsRequest([]byte(raw));e==nil{t.Fatal("adapter accepted invalid suffix")}
 }
}


func TestInlineTrustedSuffixLegacyRecoveryMetadata(t *testing.T){
 raw:=[]byte(`{"model":"m","instructions":"Rule","max_output_tokens":160000}`)
 got,e:=InlineTrustedCurrentSuffix(raw)
 if e!=nil||!bytes.Equal(got,raw){t.Fatal("legacy metadata changed",e)}
 next,limit,ok:=RetryConstrainedOutputPayload(raw,ProviderConfig{Models:[]ModelConfig{{ID:"m",MaxOutputTokens:160000}}})
 if !ok||limit!=160000||!strings.Contains(string(next),"OUTPUT-BOUND RECOVERY"){t.Fatal("bounded legacy recovery regressed")}
 if _,e=MeasureProviderPayload("responses",raw);e==nil{t.Fatal("missing input admitted to measurement")}
}
