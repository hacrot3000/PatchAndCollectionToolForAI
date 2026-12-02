package dbmysql

import (
 "strings"
 "testing"
 "bletonfc/vscode_tasks_menu/internal/dbadapter"
)

func TestAgentGuardDeleteEffectProofExact(t *testing.T){
 p:=dbadapter.AgentDeleteEffectProof{Version:agentEffectGraphVersion,Catalog:"fixture",Source:"parent",GraphDigest:strings.Repeat("a",64),Effects:[]dbadapter.AgentDeleteEffectRight{{Target:"child",Constraint:"fk_child",Rule:"CASCADE",Operation:"delete"}}}
 g:=agentDeleteEffectGraph{Version:p.Version,Source:agentEffectTable{Catalog:p.Catalog,Table:p.Source,Incoming:[]agentEffectEdge{{Catalog:p.Catalog,Source:p.Source,Target:"child",Constraint:"fk_child",DeleteRule:"CASCADE"}}},Targets:[]agentEffectTable{{Catalog:p.Catalog,Table:"child"}}}
 if !agentMatchDeleteEffectProof(g,p.GraphDigest,p){t.Fatal("valid exact proof rejected")}
 if agentMatchDeleteEffectProof(g,strings.Repeat("b",64),p){t.Fatal("changed graph accepted")}
 wrong:=p;wrong.Effects=[]dbadapter.AgentDeleteEffectRight{{Target:"child",Constraint:"wrong",Rule:"CASCADE",Operation:"delete"}}
 if agentMatchDeleteEffectProof(g,p.GraphDigest,wrong){t.Fatal("wrong constraint accepted")}
 g.Source.Incoming=append(g.Source.Incoming,agentEffectEdge{Target:"other",Constraint:"fk_other",DeleteRule:"SET NULL"})
 g.Targets=append(g.Targets,agentEffectTable{Table:"other"})
 if agentMatchDeleteEffectProof(g,p.GraphDigest,p){t.Fatal("extra effect accepted")}
}
