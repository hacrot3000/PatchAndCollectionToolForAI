package dbmysql

import (
 "testing"
 "errors"
 "bletonfc/vscode_tasks_menu/internal/dbadapter"
)

func TestAgentGuardDeleteEffectGraph(t *testing.T){
 table:=func(name string)agentEffectTable{return agentEffectTable{Catalog:"fixture",Table:name,Engine:"InnoDB",Columns:[]agentEffectColumn{{Name:"id",Type:"bigint",Nullable:"NO"},{Name:"parent_id",Type:"bigint",Nullable:"YES"}}}}
 root:=func()agentEffectTable{r:=table("parent");r.Incoming=[]agentEffectEdge{{Catalog:"fixture",Source:"parent",Target:"child",Constraint:"fk_child",DeleteRule:"CASCADE",UpdateRule:"RESTRICT",Mappings:[]agentEffectMapping{{Parent:"id",Child:"parent_id",Ordinal:1}}}};return r}
 load:=func(name string)(agentEffectTable,error){return table(name),nil}
 g,d,err:=agentCanonicalDeleteEffects(root(),load)
 if err!=nil||len(d)!=64||len(g.Targets)!=1{t.Fatalf("valid graph: %v %s",err,d)}
 r:=root()
 r.Columns[0],r.Columns[1]=r.Columns[1],r.Columns[0]
 _,d2,err:=agentCanonicalDeleteEffects(r,load)
 if err!=nil||d2!=d{t.Fatal("unstable canonical digest")}
 r=root();r.Incoming[0].DeleteRule="SET NULL"
 _,d2,err=agentCanonicalDeleteEffects(r,load)
 if err!=nil||d2==d{t.Fatal("rule drift not bound")}
 r=root();r.Incoming[0].Constraint="fk_changed"
 _,d2,err=agentCanonicalDeleteEffects(r,load)
 if err!=nil||d2==d{t.Fatal("constraint drift not bound")}
 for _,tc:=range []struct{name string; change func(*agentEffectTable); target func(*agentEffectTable)}{
  {"cross catalog",func(r *agentEffectTable){r.Incoming[0].Catalog="other"},nil},
  {"cycle",func(r *agentEffectTable){r.Incoming[0].Target="parent"},nil},
  {"unknown rule",func(r *agentEffectTable){r.Incoming[0].DeleteRule="SET DEFAULT"},nil},
  {"invalid mapping",func(r *agentEffectTable){r.Incoming[0].Mappings[0].Ordinal=2},nil},
  {"target missing column",func(r *agentEffectTable){r.Incoming[0].Mappings[0].Child="missing"},nil},
  {"root delete trigger",func(r *agentEffectTable){r.Triggers=[]agentEffectTrigger{{"tr","DELETE","BEFORE",agentEffectHash([]byte("body"))}}},nil},
  {"target trigger",nil,func(r *agentEffectTable){r.Triggers=[]agentEffectTrigger{{"tr","UPDATE","BEFORE",agentEffectHash([]byte("body"))}}}},
  {"non transactional",nil,func(r *agentEffectTable){r.Engine="MyISAM"}},
  {"transitive",nil,func(r *agentEffectTable){r.Incoming=[]agentEffectEdge{{Catalog:"fixture",Source:"child",Target:"grandchild",Constraint:"fk_grandchild",DeleteRule:"CASCADE",UpdateRule:"RESTRICT",Mappings:[]agentEffectMapping{{"id","parent_id",1}}}}}},
  {"implicit update",nil,func(r *agentEffectTable){r.Columns[1].Extra="on update CURRENT_TIMESTAMP"}},
  {"set null not nullable",func(r *agentEffectTable){r.Incoming[0].DeleteRule="SET NULL"},func(r *agentEffectTable){r.Columns[1].Nullable="NO"}},
 }{
  t.Run(tc.name,func(t *testing.T){r:=root();if tc.change!=nil{tc.change(&r)}
   _,digest,e:=agentCanonicalDeleteEffects(r,func(name string)(agentEffectTable,error){s:=table(name);if tc.target!=nil{tc.target(&s)};return s,nil})
   if e==nil||digest!=""{t.Fatal("unsupported graph accepted")}
  })
 }
 if _,digest,e:=agentCanonicalDeleteEffects(root(),func(string)(agentEffectTable,error){return agentEffectTable{},errors.New("metadata unavailable")});e==nil||digest!=""{t.Fatal("missing target accepted")}
}

func TestAgentGuardEffectMetadataRowsFailClosed(t *testing.T){
 for _,r:=range []dbadapter.ExecuteResult{
  {Truncated:true},
  {Rows:[][]interface{}{{"one"}}},
  {Rows:[][]interface{}{{"one",nil}}},
 }{if _,err:=agentEffectStrings(r,2);err==nil{t.Fatal("invalid metadata accepted")}}
}
