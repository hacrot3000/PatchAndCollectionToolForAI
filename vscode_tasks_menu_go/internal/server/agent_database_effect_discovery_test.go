package server

import (
 "encoding/json"
 "strings"
 "testing"

 "bletonfc/vscode_tasks_menu/internal/agentdb"
 "bletonfc/vscode_tasks_menu/internal/dbadapter"
)
func TestAgentDatabaseEffectProjection(t *testing.T){
 result:=dbadapter.AgentEffectDiscoveryResult{Version:dbadapter.AgentEffectDiscoveryVersion,Catalog:"fixture",Source:"parent",Event:"delete",GraphDigest:strings.Repeat("a",64),Effects:[]dbadapter.AgentEffectDescriptor{{Target:"child",Constraint:"fk_child",Rule:"SET NULL",Operation:"update",Mappings:[]dbadapter.AgentEffectColumnMapping{{Parent:"id",Child:"parent_id",Ordinal:1}}}}}
 r,e:=agentDBProjectDeleteEffects(result,"fixture","parent")
 if e!=nil||len(r.Effects)!=1||r.Effects[0].Operation!=agentdb.Update||r.GraphDigest!=result.GraphDigest{t.Fatalf("bad effect review: %+v %v",r,e)}
 if _,e=agentDBProjectDeleteEffects(result,"other","parent");e==nil{t.Fatal("wrong catalog accepted")}
 if _,e=agentDBProjectDeleteEffects(result,"fixture","other");e==nil{t.Fatal("wrong source accepted")}
 if _,e=normalizeBrowserDBOperation(dbadapter.OpAgentDiscoverDeleteEffects,json.RawMessage(`{"catalog":"fixture","source":"parent"}`));e==nil{t.Fatal("private operation exposed to Workbench")}
}
