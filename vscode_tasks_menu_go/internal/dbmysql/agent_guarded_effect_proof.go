package dbmysql

import (
 "context"
 "bletonfc/vscode_tasks_menu/internal/dbadapter"
)

// Call only after source and every proof target have transaction metadata
// locks. An unknown, missing or additional edge is never covered by a grant.
// Digest binds full normalized metadata (including mappings and triggers),
// while exact rights prevent a partial selection from covering the graph.
func agentMatchDeleteEffectProof(g agentDeleteEffectGraph,digest string,p dbadapter.AgentDeleteEffectProof)bool{
 if dbadapter.ValidateAgentDeleteEffectProof(p)!=nil||g.Version!=p.Version||g.Source.Catalog!=p.Catalog||g.Source.Table!=p.Source||digest!=p.GraphDigest||len(g.Targets)!=len(p.Effects){return false}
 rights:=map[dbadapter.AgentDeleteEffectRight]bool{}
 for _,e:=range p.Effects{rights[e]=true}
 count:=0
 for _,edge:=range g.Source.Incoming{
  op:=""
  switch edge.DeleteRule{case "CASCADE":op="delete";case "SET NULL":op="update";case "RESTRICT","NO ACTION":continue;default:return false}
  right:=dbadapter.AgentDeleteEffectRight{Target:edge.Target,Constraint:edge.Constraint,Rule:edge.DeleteRule,Operation:op}
  if !rights[right]{return false};delete(rights,right);count++
 }
 return count==len(p.Effects)&&len(rights)==0
}

func(h *Handler)agentVerifyDeleteEffectProof(ctx context.Context,p dbadapter.AgentDeleteEffectProof,q agentEffectQuery)bool{
 g,digest,err:=h.agentDiscoverDeleteEffects(ctx,p.Catalog,p.Source,q)
 return err==nil&&agentMatchDeleteEffectProof(g,digest,p)
}
