package dbmysql

import (
 "errors"
 "strings"
 "testing"
)
func TestAgentMySQLMutationDiagnostic(t *testing.T){
 d:=agentMySQLMutationDiagnostic("AGENT_DATABASE_MUTATION_FAILED",31,"child","insert",errors.New("ERROR 1452 (23000) at line 55: secret row value"))
 if !d.Valid()||d.MySQLNumber!=1452||d.SQLState!="23000"||d.Index!=31||!strings.Contains(d.Summary(true),"missing referenced parent row")||strings.Contains(d.Summary(true),"secret"){t.Fatalf("unexpected diagnostic: %+v",d)}
 d=agentMySQLMutationDiagnostic("AGENT_DATABASE_MUTATION_FAILED",1,"child","insert",errors.New("transport: unknown outcome"))
 if !d.Valid()||d.MySQLNumber!=0||!strings.Contains(d.Summary(true),"unavailable"){t.Fatal(d)}
}
