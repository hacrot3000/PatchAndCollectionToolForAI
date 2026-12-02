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

func TestAgentDatabasePrivateEffectMutationBoundary(t *testing.T){
 for _,op:=range []dbadapter.Operation{dbadapter.OpAgentDiscoverDeleteEffects,dbadapter.OpAgentMutateDeleteEffects}{
  if _,err:=normalizeBrowserDBOperation(op,json.RawMessage(`{}`));err==nil{t.Fatal("private operation exposed",op)}
 }
 for _,raw:=range []string{
  `{"catalog":"fixture","kind":"table","name":"parent","mutations":[{"action":"delete","identity":{"id":1}}],"proof":{}}`,
  `{"catalog":"fixture","kind":"table","name":"parent","mutations":[{"action":"delete","identity":{"id":1}}],"use_reviewed_delete_effects":true}`,
 }{if _,err:=normalizeBrowserDBOperation(dbadapter.OpMutateRows,json.RawMessage(raw));err==nil{t.Fatal("private intent/proof exposed")}}
 manifest:=dbadapter.Manifest{ID:"mysql-cli",Kind:"mysql",Args:[]string{"--db-adapter","mysql"}}
 for _,tc:=range []struct{code,status string}{{"AGENT_DATABASE_EFFECT_SCOPE","REJECTED"},{"AGENT_DATABASE_EFFECT_DRIFT","REJECTED"},{"AGENT_DATABASE_ROLLED_BACK","REJECTED"},{"AGENT_DATABASE_COMMIT_UNKNOWN","UNKNOWN"}}{
  r:=agentDBReceipt{Status:"UNKNOWN",Code:"DB_WRITE_UNCONFIRMED"}
  agentDBApplyAdapterFailure(&r,manifest,dbadapter.OpAgentMutateDeleteEffects,&dbadapter.ProtocolError{Code:tc.code})
  if r.Status!=tc.status||r.Code!=tc.code{t.Fatalf("wrong private receipt: %+v",r)}
 }
 if !agentDBIndirectReviewEnabled{t.Fatal("bounded reviewed effect gate not activated")}
}
