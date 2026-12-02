package dbadapter

import (
 "encoding/json"
 "strings"
 "testing"
)
func TestAgentEffectDiscoveryWire(t *testing.T){
 p:=AgentEffectDiscoveryPayload{"fixture","parent"}
 req,e:=NewRequest("discover",OpAgentDiscoverDeleteEffects,p);if e!=nil{t.Fatal(e)}
 if _,e=DecodeAgentEffectRequest(req.Payload);e!=nil{t.Fatal(e)}
 if _,e=DecodeAgentEffectRequest([]byte(`{"catalog":"fixture","source":"parent","sql":"DELETE"}`));e==nil{t.Fatal("raw SQL accepted")}
 r:=AgentEffectDiscoveryResult{Version:AgentEffectDiscoveryVersion,Catalog:"fixture",Source:"parent",Event:"delete",GraphDigest:strings.Repeat("a",64),Effects:[]AgentEffectDescriptor{{Target:"child",Constraint:"fk_child",Rule:"CASCADE",Operation:"delete",Mappings:[]AgentEffectColumnMapping{{"id","parent_id",1}}}}}
 env,e:=NewResponse(req,r);if e!=nil||ValidateResponsePayload(env)!=nil{t.Fatal("valid response rejected",e)}
 for _,change:=range []func(*AgentEffectDiscoveryResult){
  func(r *AgentEffectDiscoveryResult){r.Effects=nil},
  func(r *AgentEffectDiscoveryResult){r.GraphDigest="bad"},
  func(r *AgentEffectDiscoveryResult){r.Event="update"},
  func(r *AgentEffectDiscoveryResult){r.Effects[0].Target="parent"},
  func(r *AgentEffectDiscoveryResult){r.Effects[0].Rule="SET NULL"},
  func(r *AgentEffectDiscoveryResult){r.Effects[0].Mappings[0].Ordinal=2},
 }{
  var copy AgentEffectDiscoveryResult
  data,_:=json.Marshal(r);_ = json.Unmarshal(data,&copy);change(&copy)
  if ValidateAgentEffectResult(copy)==nil{t.Fatal("invalid result accepted")}
 }
 r.Effects=[]AgentEffectDescriptor{}
 if ValidateAgentEffectResult(r)!=nil{t.Fatal("empty graph must be representable")}
}
