package dbadapter

import (
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "regexp"
 "strings"
)

const AgentEffectDiscoveryVersion = "mysql-delete-single-hop-v1"

type AgentEffectDiscoveryPayload struct {
 Catalog string `json:"catalog"`
 Source string `json:"source"`
}
type AgentEffectColumnMapping struct {
 Parent string `json:"parent"`
 Child string `json:"child"`
 Ordinal int `json:"ordinal"`
}
type AgentEffectDescriptor struct {
 Target string `json:"target"`
 Constraint string `json:"constraint"`
 Rule string `json:"rule"`
 Operation string `json:"operation"`
 Mappings []AgentEffectColumnMapping `json:"mappings"`
}
type AgentEffectDiscoveryResult struct {
 Version string `json:"version"`
 Catalog string `json:"catalog"`
 Source string `json:"source"`
 Event string `json:"event"`
 GraphDigest string `json:"graph_digest"`
 Effects []AgentEffectDescriptor `json:"effects"`
}

var agentEffectIdent=regexp.MustCompile("^[A-Za-z_][A-Za-z0-9_]{0,63}$")
func ValidateAgentEffectRequest(p AgentEffectDiscoveryPayload)error{
 if !agentEffectIdent.MatchString(p.Catalog)||!agentEffectIdent.MatchString(p.Source){return errors.New("invalid effect discovery target")}
 switch strings.ToLower(p.Catalog){case "mysql","information_schema","performance_schema","sys","temp":return errors.New("system catalog is not supported")}
 return nil
}
func ValidateAgentEffectResult(r AgentEffectDiscoveryResult)error{
 if ValidateAgentEffectRequest(AgentEffectDiscoveryPayload{r.Catalog,r.Source})!=nil||r.Version!=AgentEffectDiscoveryVersion||r.Event!="delete"||len(r.GraphDigest)!=64||strings.ToLower(r.GraphDigest)!=r.GraphDigest||r.Effects==nil||len(r.Effects)>16{return errors.New("invalid effect discovery result")}
 if _,e:=hex.DecodeString(r.GraphDigest);e!=nil{return errors.New("invalid effect graph digest")}
 seen:=map[string]bool{}
 total:=0
 for _,effect:=range r.Effects{
  if !agentEffectIdent.MatchString(effect.Target)||!agentEffectIdent.MatchString(effect.Constraint)||strings.EqualFold(effect.Target,r.Source)||seen[strings.ToLower(effect.Target)]||len(effect.Mappings)==0{return errors.New("invalid indirect effect")}
  seen[strings.ToLower(effect.Target)]=true
  if !(effect.Rule=="CASCADE"&&effect.Operation=="delete"||effect.Rule=="SET NULL"&&effect.Operation=="update"){return errors.New("unsupported indirect effect")}
  total+=len(effect.Mappings);if total>64{return errors.New("effect mapping limit")}
  parents,children:=map[string]bool{},map[string]bool{}
  for i,m:=range effect.Mappings{
   parent,child:=strings.ToLower(m.Parent),strings.ToLower(m.Child)
   if m.Ordinal!=i+1||!agentEffectIdent.MatchString(m.Parent)||!agentEffectIdent.MatchString(m.Child)||parents[parent]||children[child]{return errors.New("invalid effect column mapping")}
   parents[parent]=true;children[child]=true
  }
 }
 return nil
}
func decodeAgentEffect(raw []byte,dst interface{})error{
 if len(raw)==0||len(raw)>64<<10{return errors.New("invalid effect message length")}
 d:=json.NewDecoder(strings.NewReader(string(raw)));d.DisallowUnknownFields()
 if err:=d.Decode(dst);err!=nil{return errors.New("invalid effect message")}
 var extra interface{};if d.Decode(&extra)!=io.EOF{return errors.New("trailing effect message")}
 return nil
}
func DecodeAgentEffectRequest(raw []byte)(AgentEffectDiscoveryPayload,error){
 var p AgentEffectDiscoveryPayload
 if e:=decodeAgentEffect(raw,&p);e!=nil{return p,e}
 return p,ValidateAgentEffectRequest(p)
}
func DecodeAgentEffectResult(raw []byte)(AgentEffectDiscoveryResult,error){
 var r AgentEffectDiscoveryResult
 if e:=decodeAgentEffect(raw,&r);e!=nil{return r,e}
 return r,ValidateAgentEffectResult(r)
}
