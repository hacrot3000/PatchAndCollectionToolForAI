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
