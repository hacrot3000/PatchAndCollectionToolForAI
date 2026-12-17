package server

import("context";"testing";"strings")

func TestExternalRedactionUsesNativeScrubberWithoutRewriting(t *testing.T){
 ctx:=context.Background()
 for _,safe:=range []string{
  `{"model":"coder","messages":[{"role":"user","content":"inspect source"}]}`,
  `{"messages":[{"role":"tool","content":"password=[REDACTED]"}]}`,
  `{"tools":[{"function":{"parameters":{"properties":{"password":{"type":"string"}}}}}]}`,
  `{"arguments":"{\"name\":\"file.go\"}"}`,
 }{raw:=[]byte(safe);if e:=inspectExternalJSON(ctx,raw);e!=nil||string(raw)!=safe{t.Fatal(safe,e)}}
 for _,bad:=range []string{
  `{"messages":[{"role":"tool","content":"password=fixture-secret"}]}`,
  `{"messages":[{"role":"user","content":"Authorization: Bearer fixture-token"}]}`,
  `{"arguments":"{\"api_key\":\"fixture-secret\"}"}`,
  `{"api\u005fkey":"fixture-secret"}`,
  `{"messages":[{"role":"tool","content":"-----BEGIN RSA PRIVATE KEY-----\nfixture\n-----END RSA PRIVATE KEY-----"}]}`,
  `{"content":[{"type":"image_url","image_url":{"url":"https://example.com/image"}}]}`,
  `{"content":"data:image/png;base64,fixture"}`,
  `{"x":1,"x":2}`,
  `{} {}`,
  strings.Repeat("[",100)+strings.Repeat("]",100),
 }{if e:=inspectExternalJSON(ctx,[]byte(bad));e==nil{t.Fatal("unsafe fixture accepted",bad)}}
 canceled,stop:=context.WithCancel(ctx);stop();if e:=inspectExternalJSON(canceled,[]byte("{}"));e==nil{t.Fatal("canceled inspection accepted")}
}
