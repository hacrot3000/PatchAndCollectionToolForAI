package agentdb

import (
 "strings"
 "testing"
)

func TestStrictDatabaseContract(t *testing.T){
 for _,raw:=range []string{
  `{"profile_id":"p","database":"config_tool","table":"items","mutations":[{"action":"delete"}]}`,
  `{"profile_id":"p","database":"config_tool","table":"items","mutations":[{"action":"update","identity":{"id":1},"values":{"name":{"sql":"now()"}}}]}`,
  `{"profile_id":"p","database":"config_tool","table":"items","Table":"other","mutations":[{"action":"delete","identity":{"id":1}}]}`,
  `{"profile_id":"p","database":"mysql","table":"user","mutations":[{"action":"delete","identity":{"id":1}}]}`,
  `{"profile_id":"p","database":"config_tool","table":"x;DROP TABLE y","create":{"columns":[{"name":"id","type":"integer"}]}}`,
  `{"profile_id":"p","database":"config_tool","table":"items","create":{"columns":[{"name":"id","type":"INTEGER);DROP TABLE x;--"}]}}`,
  `{"profile_id":"p","database":"config_tool","table":"items","statement":"DELETE FROM items"}`,
 }{if _,err:=ParseExecute(raw);err==nil{t.Fatalf("accepted invalid request: %s",raw)}}
 r,err:=ParseExecute(`{"profile_id":"p","database":"config_tool","table":"items","mutations":[{"action":"update","identity":{"id":9007199254740993},"values":{"name":"ok"}},{"action":"delete","identity":{"id":2}}]}`)
 if err!=nil{t.Fatal(err)}
 if len(r.Required())!=2||r.Required()[0].Operation!=Update||r.Required()[1].Operation!=Delete{t.Fatal("wrong required grants")}
 if got:=r.Mutations[0].Identity["id"];got.(interface{String()string}).String()!="9007199254740993"{t.Fatal("integer precision lost")}
 r,err=ParseExecute(`{"profile_id":"p","database":"config_tool","table":"new_table","create":{"columns":[{"name":"id","type":"bigint","not_null":true},{"name":"label","type":"varchar","length":128}],"primary_key":["id"]}}`)
 if err!=nil{t.Fatal(err)}
 sql,err:=r.CreateSQL("mysql")
 if err!=nil||!strings.HasPrefix(sql,"CREATE TABLE `config_tool`.`new_table`")||strings.Contains(sql,";"){t.Fatalf("%s: %v",sql,err)}
 if _,err=r.CreateSQL("sqlite");err==nil{t.Fatal("invalid SQLite catalog accepted")}
 r.Database="main"
 if sql,err=r.CreateSQL("sqlite");err!=nil||!strings.HasPrefix(sql,"CREATE TABLE \"main\".\"new_table\""){t.Fatalf("%s: %v",sql,err)}
}

func TestAgentAtomicBatchRequiresAllTableRights(t *testing.T){
 raw:=`{"profile_id":"HaiTacLocal","database":"config_tool","batch":[{"table":"parent","mutations":[{"action":"insert","values":{"id":1}}]},{"table":"child","mutations":[{"action":"insert","values":{"id":1}},{"action":"update","identity":{"id":1},"values":{"v":"x"}}]},{"table":"parent","mutations":[{"action":"insert","values":{"id":2}}]}]}`
 req,err:=ParseExecute(raw);if err!=nil{t.Fatal(err)}
 rights:=req.Required()
 if len(rights)!=3||rights[0]!=(Choice{"parent",Insert})||rights[1]!=(Choice{"child",Insert})||rights[2]!=(Choice{"child",Update}){t.Fatalf("wrong batch rights: %+v",rights)}
 if !req.MutatePayload().AgentGuarded||len(req.MutatePayload().AgentBatch)!=3{t.Fatal("batch projection lost")}
 for _,bad:=range []string{
 `{"profile_id":"p","database":"main","table":"x","batch":[{"table":"x","mutations":[{"action":"insert","values":{"id":1}}]}]}`,
 `{"profile_id":"p","database":"main","batch":[]}`,
 `{"profile_id":"p","database":"main","batch":[{"table":"x","mutations":[{"action":"delete","identity":{}}]}]}`,
 `{"profile_id":"p","database":"main","batch":[{"table":"x","mutations":[{"action":"insert","values":{"id":{"sql":"NOW()"}}}]}]}`,
 }{if _,err:=ParseExecute(bad);err==nil{t.Fatalf("accepted invalid batch: %s",bad)}}
}

func TestReviewedDeleteIntentContract(t *testing.T){
 good:=`{"profile_id":"HaiTacLocal","database":"config_tool","table":"parent","use_reviewed_delete_effects":true,"mutations":[{"action":"delete","identity":{"id":1}}]}`
 r,err:=ParseExecute(good);if err!=nil||!r.UseReviewedDeleteEffects{t.Fatal("valid intent",err)}
 for _,bad:=range []string{
  strings.Replace(good,`"delete","identity":{"id":1}`,`"insert","values":{"id":1}`,1),
  strings.Replace(good,`"use_reviewed_delete_effects":true`,`"use_reviewed_delete_effects":true,"proof":{}`,1),
  strings.Replace(good,`"use_reviewed_delete_effects":true`,`"use_reviewed_delete_effects":true,"graph_digest":"fake"`,1),
  `{"profile_id":"p","database":"fixture","use_reviewed_delete_effects":true,"batch":[{"table":"parent","mutations":[{"action":"delete","identity":{"id":1}}]}]}`,
 }{if _,err:=ParseExecute(bad);err==nil{t.Fatal("accepted unsafe reviewed intent",bad)}}
}
