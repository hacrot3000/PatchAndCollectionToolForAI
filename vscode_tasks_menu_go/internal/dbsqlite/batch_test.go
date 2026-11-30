package dbsqlite

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"bletonfc/vscode_tasks_menu/internal/dbadapter"
)

func TestSQLiteSQLBlockSessionTransactionAndErrorRecovery(t *testing.T) {
	python,err:=FindPython()
	if err!=nil{t.Skip(err)}
	config:=Config{File:filepath.Join(t.TempDir(),"batch.sqlite")}
	ctx:=context.Background()
	run:=func(statements ...string) dbadapter.ExecuteBatchResult {
		t.Helper()
		var result dbadapter.ExecuteBatchResult
		p:=dbadapter.ExecuteBatchPayload{Statements:statements,MaxRows:10}
		if err:=runHelper(ctx,python,config,"execute_batch",p,&result);err!=nil{t.Fatal(err)}
		return result
	}
	r:=run("CREATE TABLE persistent(v INTEGER)","CREATE TEMP TABLE tmp(v INTEGER)","INSERT INTO tmp VALUES(42)","SELECT v FROM tmp")
	if r.Error!="" || len(r.Results)!=4 || fmt.Sprint(r.Results[3].Result.Rows[0][0])!="42"{t.Fatalf("unexpected result: %#v",r)}
	r=run("BEGIN","INSERT INTO persistent VALUES(1)","SELECT FROM","COMMIT")
	if r.Error=="" || r.ErrorIndex!=3 || len(r.Results)!=2{t.Fatalf("unexpected error: %#v",r)}
	r=run("SELECT COUNT(*) FROM persistent","BEGIN","INSERT INTO persistent VALUES(2)","COMMIT","SELECT v FROM persistent")
	if r.Error!="" || len(r.Results)!=5 || fmt.Sprint(r.Results[0].Result.Rows[0][0])!="0" || fmt.Sprint(r.Results[4].Result.Rows[0][0])!="2"{t.Fatalf("unexpected recovery: %#v",r)}
}
