package dbmysql

import ("testing";"bletonfc/vscode_tasks_menu/internal/dbadapter")
func TestAgentGuardMetadataVisibility(t *testing.T){
 for _,tc:=range []struct{rows [][]interface{}; truncated,want bool}{
  {[][]interface{}{{"GRANT SELECT, TRIGGER ON *.* TO 'u'@'localhost'"}},false,true},
  {[][]interface{}{{"GRANT ALL PRIVILEGES ON *.* TO 'u'@'localhost'"}},false,true},
  {[][]interface{}{{"GRANT ALL PRIVILEGES ON db.* TO 'u'@'localhost'"}},false,false},
  {[][]interface{}{{"GRANT SELECT ON *.* TO 'u'@'localhost'"}},false,false},
  {[][]interface{}{{"GRANT ALL PRIVILEGES ON *.* TO 'u'@'localhost'"},{"REVOKE SELECT ON db.* FROM 'u'@'localhost'"}},false,false},
  {[][]interface{}{{"GRANT ALL PRIVILEGES ON *.* TO 'u'@'localhost'"}},true,false},
 }{
 if agentGuardMetadataVisible(dbadapter.ExecuteResult{Rows:tc.rows,Truncated:tc.truncated})!=tc.want{t.Fatalf("visibility mismatch: %#v",tc)}
 }
}

func TestAgentTimestampTriggerStrictGrammar(t *testing.T){
 cols:=map[string]mysqlBrowseColumn{"updated_at":{Name:"updated_at",Type:"timestamp(6)"},"created_at":{Name:"created_at",Type:"varchar(50)"}}
 for _,body:=range []string{"SET NEW.updated_at = CURRENT_TIMESTAMP","set NEW.`updated_at` = NOW(6);","SET NEW.updated_at = CURRENT_TIMESTAMP()"}{
  if name,ok:=agentTimestampTrigger(body,"BEFORE","UPDATE",cols);!ok||name!="updated_at"{t.Fatalf("safe trigger rejected: %s",body)}
 }
 for _,body:=range []string{"BEGIN SET NEW.updated_at=NOW(); END","SET NEW.updated_at=NOW(); INSERT INTO other VALUES (1)","SET NEW.updated_at=custom_function()","SET NEW.created_at=NOW()","SET NEW.updated_at=NOW(), NEW.id=1","SET NEW.updated_at=NOW(9)","SET NEW.updated_at=NOW() /*comment*/"}{
  if _,ok:=agentTimestampTrigger(body,"BEFORE","UPDATE",cols);ok{t.Fatalf("unsafe trigger accepted: %s",body)}
 }
 if _,ok:=agentTimestampTrigger("SET NEW.updated_at=NOW()","AFTER","UPDATE",cols);ok{t.Fatal("AFTER accepted")}
 if _,ok:=agentTimestampTrigger("SET NEW.updated_at=NOW()","BEFORE","DELETE",cols);ok{t.Fatal("DELETE accepted")}
}
func TestAgentForeignKeyEffectRules(t *testing.T){
 changed:=map[string]bool{"id":true,"updated_at":true}
 for _,tc:=range []struct{rule,event,col,extra string;want bool}{
  {"RESTRICT","DELETE","id","",false},{"NO ACTION","UPDATE","id","",false},
  {"CASCADE","DELETE","id","",true},{"SET NULL","DELETE","id","",true},
  {"CASCADE","UPDATE","id","",true},{"CASCADE","UPDATE","other_id","",false},
  {"CASCADE","UPDATE","other_id","STORED GENERATED",true},
  {"SET NULL","UPDATE","modified","on update CURRENT_TIMESTAMP",true},
  {"CASCADE","UPDATE","updated_at","",true},{"UNKNOWN","DELETE","id","",true},
 }{if agentFKCanWrite(tc.rule,tc.event,tc.col,tc.extra,changed)!=tc.want{t.Fatalf("FK classification: %+v",tc)}}
}
