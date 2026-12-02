package dbadapter

import (
 "encoding/hex"
 "encoding/json"
 "io"
 "errors"
 "strings"
)

// AgentDeleteEffectProof is an internal, process-owned authorization
// projection. It must never be accepted in model/browser mutation JSON.
// The receiving MySQL transaction independently verifies the entire graph.
// This first execution subset is single-table DELETE-only, no mixed batches.
type AgentDeleteEffectProof struct {
 Version string `json:"version"`
 Catalog string `json:"catalog"`
 Source string `json:"source"`
 GraphDigest string `json:"graph_digest"`
 Effects []AgentDeleteEffectRight `json:"effects"`
}
type AgentDeleteEffectRight struct{
 Target string `json:"target"`
 Constraint string `json:"constraint"`
 Rule string `json:"rule"`
 Operation string `json:"operation"`
}
func ValidateAgentDeleteEffectProof(p AgentDeleteEffectProof)error{
 if p.Version!=AgentEffectDiscoveryVersion||ValidateAgentEffectRequest(AgentEffectDiscoveryPayload{Catalog:p.Catalog,Source:p.Source})!=nil||len(p.GraphDigest)!=64||strings.ToLower(p.GraphDigest)!=p.GraphDigest||len(p.Effects)==0||len(p.Effects)>16{return errors.New("invalid effect proof")}
 if _,e:=hex.DecodeString(p.GraphDigest);e!=nil{return errors.New("invalid effect digest")}
 seen:=map[string]bool{}
 for _,e:=range p.Effects{
  k:=strings.ToLower(e.Target)
  if !agentEffectIdent.MatchString(e.Target)||!agentEffectIdent.MatchString(e.Constraint)||strings.EqualFold(e.Target,p.Source)||seen[k]||!((e.Rule=="CASCADE"&&e.Operation=="delete")||(e.Rule=="SET NULL"&&e.Operation=="update")){return errors.New("invalid effect proof right")}
  seen[k]=true
 }
 return nil
}
func ValidateAgentDeleteEffectMutation(p MutateRowsPayload,proof AgentDeleteEffectProof)error{
 if ValidateAgentDeleteEffectProof(proof)!=nil||!p.AgentGuarded||p.AgentBatch!=nil||p.Kind!="table"||p.Schema!=""||p.Catalog!=proof.Catalog||p.Name!=proof.Source||len(p.Mutations)==0{return errors.New("effect proof outside supported DELETE scope")}
 for _,m:=range p.Mutations{if m.Action!="delete"{return errors.New("indirect effects require DELETE-only mutation")}}
 return nil
}

type AgentDeleteEffectMutationPayload struct{
 Mutation MutateRowsPayload `json:"mutation"`
 Proof AgentDeleteEffectProof `json:"proof"`
}
func DecodeAgentDeleteEffectMutation(raw []byte)(AgentDeleteEffectMutationPayload,error){
 var p AgentDeleteEffectMutationPayload
 if len(raw)==0||len(raw)>MaxMessageBytes{return p,errors.New("invalid effect mutation length")}
 d:=json.NewDecoder(strings.NewReader(string(raw)));d.UseNumber();d.DisallowUnknownFields()
 if err:=d.Decode(&p);err!=nil{return p,errors.New("invalid effect mutation")}
 var extra interface{};if d.Decode(&extra)!=io.EOF{return p,errors.New("trailing effect mutation")}
 if err:=ValidateAgentDeleteEffectMutation(p.Mutation,p.Proof);err!=nil{return p,err}
 normalized,err:=NormalizeMutateRowsPayload(p.Mutation);if err!=nil{return p,err}
 p.Mutation=normalized
 return p,nil
}
