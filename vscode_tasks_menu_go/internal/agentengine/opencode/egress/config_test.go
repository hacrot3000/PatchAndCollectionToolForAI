package egress

import (
 "context"
 "encoding/json"
 "strings"
 "testing"
)
func TestManagedConfigPinsCatalogAndSyntheticCredential(t *testing.T){
 _,inner,g:=fixture(t);token,e:=NewRuntimeToken();if e!=nil{t.Fatal(e)}
 m:=ManagedProvider{ProviderID:g.ProviderID,DefaultModel:"coder",Models:[]ModelConfig{{ID:"coder",Name:"Coder",Context:200000,Input:160000,Output:32000,Tools:true,Images:true,ReasoningEfforts:[]string{"low","high"}}}}
 raw,e:=m.ManagedJSON(g,18081,token);if e!=nil{t.Fatal(e)}
 var cfg struct{Model,Update string;Providers map[string]struct{Package string;Settings map[string]string;Models map[string]json.RawMessage};Policies []map[string]string}
 if e=json.Unmarshal(raw,&cfg);e!=nil{t.Fatal(e)}
 provider:=cfg.Providers[g.ProviderID]
 if cfg.Model!=g.ProviderID+"/coder"||cfg.Update!="disable"||len(cfg.Providers)!=1||provider.Package!="@opencode/ai/providers/openai-compatible"||provider.Settings["baseURL"]!="http://127.0.0.1:18081/v1"||provider.Settings["apiKey"]!=token||len(provider.Models)!=1||strings.Contains(string(raw),g.Upstream)||strings.Contains(string(raw),"synthetic-provider-key"){t.Fatal("invalid managed config")}
 p,e:=m.RestrictedPolicy(g,18081,token,inner);if e!=nil{t.Fatal(e)}
 ctx:=context.Background()
 for _,bad:=range []string{`{}`,`{"model":"other"}`,`{"model":"coder","model":"other"}`,`{"model":null}`}{if e=p.Inspect(ctx,g,[]byte(bad));e==nil{t.Fatal("unauthorized model",bad)}}
 good:=[]byte(`{"model":"coder","messages":[{"role":"user","content":"fresh"}]}`)
 if e=p.Inspect(ctx,g,good);e!=nil||string(inner.inspected)!=string(good){t.Fatal(e)}
 other:=g;other.RuntimeID="other";if e=p.Inspect(ctx,other,good);e==nil{t.Fatal("foreign grant")}
 inner.revoked.Store(true);if e=p.CheckLive(ctx,g);e==nil{t.Fatal("revocation bypass")}
 bad:=m;bad.DefaultModel="other";if _,e=bad.ManagedJSON(g,18081,token);e==nil{t.Fatal("unknown default")}
 bad=m;bad.Models=append(append([]ModelConfig{},m.Models...),m.Models[0]);if _,e=bad.ManagedJSON(g,18081,token);e==nil{t.Fatal("duplicate model")}
 if _,e=m.ManagedJSON(g,18081,"actual-key");e==nil{t.Fatal("invalid synthetic token")}
}
