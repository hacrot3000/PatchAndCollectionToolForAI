package dbmysql

import (
 "context"
 "encoding/json"
 "os"
 "testing"
 "time"

 "bletonfc/vscode_tasks_menu/internal/dbadapter"
)

// CI supplies a disposable MariaDB service with this exact fixture database
// and dedicated loopback port. Never execute this test against saved profiles.
func TestAgentGuardedLiveMariaDB(t *testing.T){
 if os.Getenv("TASKDECK_TEST_DISPOSABLE_MARIADB")!="1"{t.Skip("disposable MariaDB CI service not requested")}
 ctx,cancel:=context.WithTimeout(context.Background(),90*time.Second);defer cancel()
 h,err:=NewHandler(os.Args[0]);if err!=nil{t.Fatal(err)}
 _,pe:=h.Handle(ctx,adapterRequest(t,"connect",dbadapter.OpConnect,dbadapter.ConnectPayload{Host:"127.0.0.1",Port:33316,Username:"root",Secret:"taskdeck-fixture-only",Database:"taskdeck_agentdb_fixture"}))
 if pe!=nil{t.Fatalf("connect: %s",pe.Code)}
 defer h.disconnect()
 query:=func(sql string)dbadapter.ExecuteResult{
  t.Helper();r,e:=h.query(ctx,sql,20);if e!=nil{t.Fatal(e)};return r
 }
 query("CREATE TABLE items(id BIGINT PRIMARY KEY, label VARCHAR(100)) ENGINE=InnoDB")
 query("CREATE TABLE other(id BIGINT PRIMARY KEY) ENGINE=InnoDB")
 mutate:=func(name string,ops ...dbadapter.RowMutation)*dbadapter.ProtocolError{
  t.Helper()
  result,pe:=h.Handle(ctx,adapterRequest(t,"mutate",dbadapter.OpMutateRows,dbadapter.MutateRowsPayload{Catalog:"taskdeck_agentdb_fixture",Kind:"table",Name:name,AgentGuarded:true,Mutations:ops}))
  if pe==nil{
   out,ok:=result.(dbadapter.MutateRowsResult)
   if !ok||len(out.Results)!=len(ops){t.Fatalf("invalid mutation result: %#v",result)}
  }
  return pe
 }
 id:=json.Number("9007199254740993")
 identity:=map[string]interface{}{"id":id}
 insert:=dbadapter.RowMutation{Action:"insert",Values:map[string]interface{}{"id":id,"label":"original"}}
 if pe:=mutate("items",insert);pe!=nil{t.Fatalf("insert: %s %s",pe.Code,pe.Message)}
 if pe:=mutate("items",dbadapter.RowMutation{Action:"update",Identity:identity,Values:map[string]interface{}{"label":"updated"}});pe!=nil{t.Fatalf("update: %s",pe.Code)}
 if r:=query("SELECT id,label FROM items");len(r.Rows)!=1||resultCellString(r.Rows[0][0])!="9007199254740993"||resultCellString(r.Rows[0][1])!="updated"{t.Fatalf("precision/state: %+v",r)}
 if pe:=mutate("items",dbadapter.RowMutation{Action:"insert",Values:map[string]interface{}{"id":2,"label":"rollback"}},dbadapter.RowMutation{Action:"delete",Identity:map[string]interface{}{"id":999}});pe==nil{t.Fatal("invalid batch committed")}
 if r:=query("SELECT COUNT(*) FROM items");resultCellString(r.Rows[0][0])!="1"{t.Fatal("partial transaction committed")}
 query("CREATE TRIGGER items_insert AFTER INSERT ON items FOR EACH ROW INSERT INTO other VALUES (NEW.id)")
 if pe:=mutate("items",dbadapter.RowMutation{Action:"insert",Values:map[string]interface{}{"id":3,"label":"trigger"}});pe==nil||pe.Code!="AGENT_DATABASE_TRIGGER_UNSAFE"{t.Fatalf("trigger not denied: %+v",pe)}
 if r:=query("SELECT COUNT(*) FROM other");resultCellString(r.Rows[0][0])!="0"{t.Fatal("indirect write")}
 query("DROP TRIGGER items_insert")
 query("ALTER TABLE items ADD updated_at TIMESTAMP NULL")
 query("CREATE TRIGGER items_update BEFORE UPDATE ON items FOR EACH ROW SET NEW.updated_at = CURRENT_TIMESTAMP")
 if pe:=mutate("items",dbadapter.RowMutation{Action:"insert",Values:map[string]interface{}{"id":3,"label":"nonmatching trigger"}});pe!=nil{t.Fatalf("INSERT with UPDATE trigger: %s",pe.Code)}
 if pe:=mutate("items",dbadapter.RowMutation{Action:"update",Identity:identity,Values:map[string]interface{}{"label":"timestamp"}});pe!=nil{t.Fatalf("safe timestamp trigger: %s",pe.Code)}
 if r:=query("SELECT COUNT(*) FROM items WHERE id=9007199254740993 AND updated_at IS NOT NULL");resultCellString(r.Rows[0][0])!="1"{t.Fatal("timestamp trigger did not run")}
 query("DROP TRIGGER items_update")
 query("DELETE FROM items WHERE id=3")
 query("CREATE TABLE child(id BIGINT PRIMARY KEY REFERENCES items(id) ON DELETE CASCADE) ENGINE=InnoDB")
 if pe:=mutate("items",dbadapter.RowMutation{Action:"delete",Identity:identity});pe==nil||pe.Code!="AGENT_DATABASE_FK_CASCADE"{t.Fatalf("FK not denied: %+v",pe)}
 if pe:=mutate("child",dbadapter.RowMutation{Action:"insert",Values:map[string]interface{}{"id":id}});pe!=nil{t.Fatalf("child insert: %s",pe.Code)}
 if pe:=mutate("items",dbadapter.RowMutation{Action:"update",Identity:identity,Values:map[string]interface{}{"label":"FK unrelated column"}});pe!=nil{t.Fatalf("unrelated update: %s",pe.Code)}
 query("DROP TABLE child")
 query("CREATE TABLE child(id BIGINT PRIMARY KEY REFERENCES items(id) ON DELETE RESTRICT)")
 if pe:=mutate("items",dbadapter.RowMutation{Action:"delete",Identity:identity});pe!=nil{t.Fatalf("delete: %s",pe.Code)}
 if r:=query("SELECT COUNT(*) FROM items");resultCellString(r.Rows[0][0])!="0"{t.Fatal("delete failed")}
}
