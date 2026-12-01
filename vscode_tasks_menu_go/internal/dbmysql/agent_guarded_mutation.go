package dbmysql

import (
 "context"
 "errors"
 "strconv"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/dbadapter"
)

// Require explicit global metadata visibility, NOT global write privilege.
// MySQL can hide trigger/FK metadata from restricted accounts. A zero count
// under an account that cannot see all relevant objects is not proof.
func agentGuardMetadataVisible(result dbadapter.ExecuteResult)bool{
 if result.Truncated||len(result.Rows)==0{return false}
 selectOK,triggerOK:=false,false
 for _,row:=range result.Rows{
  if len(row)!=1{return false}
  line:=strings.ToUpper(strings.TrimSpace(resultCellString(row[0])))
  if strings.HasPrefix(line,"REVOKE "){return false}
  prefix,_,ok:=strings.Cut(line," ON *.* TO ")
  if !ok||!strings.HasPrefix(prefix,"GRANT "){continue}
  for _,priv:=range strings.Split(strings.TrimPrefix(prefix,"GRANT "),","){
   switch strings.TrimSpace(priv){
   case "ALL PRIVILEGES","ALL":selectOK=true;triggerOK=true
   case "SELECT":selectOK=true
   case "TRIGGER":triggerOK=true
   }
  }
 }
 return selectOK&&triggerOK
}

func agentGuardCount(r dbadapter.ExecuteResult)(int64,error){
 if r.Truncated||len(r.Rows)!=1||len(r.Rows[0])!=1{return 0,errors.New("metadata count unavailable")}
 return strconv.ParseInt(strings.TrimSpace(resultCellString(r.Rows[0][0])),10,64)
}

// Private Agent Chat DML uses one transactional worker from metadata lock to
// commit. All rows are atomic and must affect exactly one row. Fail closed
// for unknown metadata visibility, views, non-InnoDB tables, trigger and FK
// participants. Normal Workbench grid operations retain their old semantics.
func(h *Handler)mutateRowsAgentGuarded(ctx context.Context,p dbadapter.MutateRowsPayload)(interface{},*dbadapter.ProtocolError){
 fail:=func(code string)(interface{},*dbadapter.ProtocolError){
  return nil,&dbadapter.ProtocolError{Code:code,Message:"Agent guarded mutation refused or not confirmed; inspect exact state before another write"}
 }
 if p.Catalog==""||p.Schema!=""||p.Kind!="table"||p.Catalog!=h.config.Database{return fail("AGENT_DATABASE_SCOPE")}
 table,err:=mysqlQualifiedIdentifier(p.Catalog,p.Name);if err!=nil{return fail("AGENT_DATABASE_SCOPE")}
 worker,err:=startMySQLTransaction(ctx,h.client,h.config);if err!=nil{return fail("AGENT_DATABASE_TRANSACTION")}
 committed:=false
 defer func(){if !committed{worker.rollbackBestEffort()}}()
 query:=func(ctx context.Context,sql string,max int)(dbadapter.ExecuteResult,error){return worker.Execute(ctx,h.config,sql,max)}
 grants,err:=query(ctx,"SHOW GRANTS FOR CURRENT_USER",dbadapter.MaxRows)
 if err!=nil||!agentGuardMetadataVisible(grants){return fail("AGENT_DATABASE_METADATA_VISIBILITY")}
 // Acquires transaction-duration metadata lock on the exact target.
 if _,err=query(ctx,"SELECT 1 FROM "+table+" LIMIT 0 FOR UPDATE",1);err!=nil{return fail("AGENT_DATABASE_METADATA_LOCK")}
 cat,name:=mysqlTextExpression(p.Catalog,h.config.Charset),mysqlTextExpression(p.Name,h.config.Charset)
 objectPredicate:="BINARY TABLE_SCHEMA = "+cat+" AND BINARY TABLE_NAME = "+name
 object,err:=query(ctx,"SELECT TABLE_TYPE, ENGINE FROM information_schema.TABLES WHERE "+objectPredicate,2)
 if err!=nil||object.Truncated||len(object.Rows)!=1||len(object.Rows[0])!=2||
  !strings.EqualFold(resultCellString(object.Rows[0][0]),"BASE TABLE")||!strings.EqualFold(resultCellString(object.Rows[0][1]),"InnoDB"){return fail("AGENT_DATABASE_BASE_TABLE_REQUIRED")}
 for _,sql:=range []string{
  "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE BINARY EVENT_OBJECT_SCHEMA = "+cat+" AND BINARY EVENT_OBJECT_TABLE = "+name,
  "SELECT COUNT(*) FROM information_schema.KEY_COLUMN_USAGE WHERE REFERENCED_TABLE_NAME IS NOT NULL AND (("+objectPredicate+") OR (BINARY REFERENCED_TABLE_SCHEMA = "+cat+" AND BINARY REFERENCED_TABLE_NAME = "+name+"))",
 }{
  result,err:=query(ctx,sql,1)
  if err!=nil{return fail("AGENT_DATABASE_METADATA_UNVERIFIED")}
  count,err:=agentGuardCount(result);if err!=nil||count!=0{return fail("AGENT_DATABASE_INDIRECT_WRITE")}
 }
 columns,identity,err:=h.browseMetadataWith(ctx,p.Catalog,p.Name,query,true)
 if err!=nil||len(columns)==0{return fail("AGENT_DATABASE_METADATA_UNVERIFIED")}
 byName:=map[string]mysqlBrowseColumn{}
 for _,c:=range columns{byName[strings.ToLower(c.Name)]=c}
 // Validate the complete batch before the first write.
 statements:=make([]string,0,len(p.Mutations))
 for _,mutation:=range p.Mutations{
  if (mutation.Action=="update"||mutation.Action=="delete")&&len(identity)==0{return fail("AGENT_DATABASE_ROW_IDENTITY")}
  for _,v:=range mutation.Identity{if v==nil{return fail("AGENT_DATABASE_ROW_IDENTITY")}}
  sql,err:=buildMySQLMutation(table,byName,identity,mutation,h.config.Charset)
  if err!=nil{return fail("AGENT_DATABASE_INVALID_MUTATION")}
  statements=append(statements,sql)
 }
 out:=dbadapter.MutateRowsResult{Results:make([]dbadapter.RowMutationResult,0,len(statements))}
 for i,sql:=range statements{
  if ctx.Err()!=nil{return fail("AGENT_DATABASE_INTERRUPTED")}
  // ROW_COUNT must be collected before the worker's boundary SELECT.
  result,err:=query(ctx,sql+"; SELECT ROW_COUNT() AS affected_rows",1)
  if err!=nil{return fail("AGENT_DATABASE_MUTATION_FAILED")}
  count,err:=agentGuardCount(result)
  if err!=nil||count!=1{return fail("AGENT_DATABASE_ROW_NOT_CHANGED")}
  out.Results=append(out.Results,dbadapter.RowMutationResult{Index:i,Action:p.Mutations[i].Action,AffectedRows:count})
 }
 if err:=dbadapter.ValidateMutateRowsResult(out);err!=nil{return fail("AGENT_DATABASE_RESULT_INVALID")}
 if _,err:=worker.Commit(ctx);err!=nil{return fail("AGENT_DATABASE_COMMIT_UNKNOWN")}
 committed=true
 return out,nil
}

