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
