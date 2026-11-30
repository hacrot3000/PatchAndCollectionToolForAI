package dbsqlite

import (
	"context"
	"fmt"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/dbadapter"
)

func sqliteBatchKeyword(s string) string {
	for {
		s=strings.TrimSpace(s)
		if strings.HasPrefix(s,"--") {
			i:=strings.IndexByte(s,'\n')
			if i<0{return ""}
			s=s[i+1:];continue
		}
		if strings.HasPrefix(s,"/*") {
			i:=strings.Index(s[2:],"*/")
			if i<0{return ""}
			s=s[i+4:];continue
		}
		break
	}
	i:=0
	for i<len(s) && ((s[i]>='a' && s[i]<='z')||(s[i]>='A' && s[i]<='Z')||s[i]=='_'){i++}
	return strings.ToUpper(s[:i])
}

func (h *Handler) executeBatch(ctx context.Context, request dbadapter.Envelope) (interface{}, *dbadapter.ProtocolError) {
	if e:=h.requireConnected();e!=nil{return nil,e}
	var p dbadapter.ExecuteBatchPayload
	if err:=decodeSQLitePayload(request.Payload,&p);err!=nil{return nil,sqliteProtocolError("INVALID_PAYLOAD",err)}
	p,err:=dbadapter.NormalizeExecuteBatchPayload(p)
	if err!=nil{return nil,sqliteProtocolError("INVALID_QUERY",err)}
	var result dbadapter.ExecuteBatchResult
	if h.transaction!=nil {
		// The workbench transaction owns its lifetime.
		for _,statement:=range p.Statements {
			switch sqliteBatchKeyword(statement){
			case "BEGIN","COMMIT","END","ROLLBACK","SAVEPOINT","RELEASE":
				return nil,sqliteProtocolError("TRANSACTION_ACTIVE",fmt.Errorf("use the workbench commit/rollback controls for the active transaction"))
			}
		}
		result.Results=[]dbadapter.BatchResultSet{}
		for i,statement:=range p.Statements {
			r,err:=h.transaction.Execute(ctx,dbadapter.ExecutePayload{Statement:statement,MaxRows:p.MaxRows,Catalog:p.Catalog,Schema:p.Schema})
			if err!=nil {
				if h.transaction.broken.Load(){h.transaction.forceClose();h.transaction=nil}
				result.Error=dbadapter.NormalizeErrorMessage(err.Error());result.ErrorIndex=i+1;break
			}
			result.Results=append(result.Results,dbadapter.BatchResultSet{Statement:statement,Index:i+1,Result:r})
		}
		return result,nil
	}
	if err:=runHelper(ctx,h.python,h.config,"execute_batch",p,&result);err!=nil{return nil,sqliteProtocolError("QUERY_FAILED",err)}
	if result.Error!=""{result.Error=dbadapter.NormalizeErrorMessage(result.Error)}
	if err:=dbadapter.ValidateExecuteBatchResult(result);err!=nil{return nil,sqliteProtocolError("RESULT_FAILED",err)}
	return result,nil
}
