package dbmysql

import (
 "context"
 "errors"
 "regexp"
 "strconv"
 "strings"
 "time"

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

// Only a complete single assignment to NEW.created_at/updated_at using a
// native timestamp expression is admitted. No comments, BEGIN/END, additional
// statements, dynamic SQL, user variables, stored routines or arbitrary
// expressions. The name of the trigger is never an authorization.
var agentTimestampAssignment = regexp.MustCompile("(?i)^SET[ \\t\\r\\n]+NEW[ \\t]*\\.[ \\t]*(updated_at|created_at|\x60updated_at\x60|\x60created_at\x60)[ \\t]*=[ \\t]*(CURRENT_TIMESTAMP(?:[ \\t]*\\([ \\t]*[0-6]?[ \\t]*\\))?|NOW[ \\t]*\\([ \\t]*[0-6]?[ \\t]*\\))[ \\t\\r\\n]*;?$")

func agentTimestampTrigger(body,timing,event string,columns map[string]mysqlBrowseColumn)(string,bool){
 if !strings.EqualFold(timing,"BEFORE")||(event!="INSERT"&&event!="UPDATE"){return "",false}
 match:=agentTimestampAssignment.FindStringSubmatch(strings.TrimSpace(body))
 if len(match)==0{return "",false}
 name:=strings.ToLower(strings.Trim(match[1],"`"))
 col,ok:=columns[name]
 if !ok{return "",false}
 typ:=strings.ToLower(col.Type)
 if typ!="timestamp"&&typ!="datetime"&&!strings.HasPrefix(typ,"timestamp(")&&!strings.HasPrefix(typ,"datetime("){return "",false}
 return name,true
}

// Only incoming FK actions can modify other rows as a consequence of
// ordinary INSERT/UPDATE/DELETE. INSERT never cascades. For UPDATE, an
// incoming cascade is harmless only if the referenced column is proven
// unchanged, including generated/ON UPDATE columns and allowed triggers.
func agentFKCanWrite(rule,event,column,extra string,changed map[string]bool)bool{
 switch strings.ToUpper(strings.TrimSpace(rule)){
 case "RESTRICT","NO ACTION":return false
 case "CASCADE","SET NULL","SET DEFAULT":
  if event=="DELETE"{return true}
  if event=="UPDATE"{
   extra=strings.ToLower(strings.TrimSpace(extra))
   return column==""||changed[strings.ToLower(column)]||(extra!=""&&extra!="auto_increment")
  }
 }
 return true
}

func(h *Handler)agentGuardEffects(ctx context.Context,p dbadapter.MutateRowsPayload,columns map[string]mysqlBrowseColumn,query func(context.Context,string,int)(dbadapter.ExecuteResult,error))string{
 actions:=map[string]bool{}
 changed:=map[string]bool{}
 for _,m:=range p.Mutations{
  actions[strings.ToUpper(m.Action)]=true
  if m.Action=="update"{for k:=range m.Values{changed[strings.ToLower(strings.TrimSpace(k))]=true}}
 }
 // Use case-insensitive metadata predicates conservatively: on a
 // case-sensitive server similarly named objects can cause refusal, not
 // an unsafe omission. The actual write target was verified exactly.
 cat,name:=mysqlTextExpression(p.Catalog,h.config.Charset),mysqlTextExpression(p.Name,h.config.Charset)
 triggers,err:=query(ctx,"SELECT EVENT_MANIPULATION, ACTION_TIMING, ACTION_STATEMENT FROM information_schema.TRIGGERS WHERE EVENT_OBJECT_SCHEMA = "+cat+" AND EVENT_OBJECT_TABLE = "+name,dbadapter.MaxRows)
 if err!=nil||triggers.Truncated{return "AGENT_DATABASE_METADATA_UNVERIFIED"}
 for _,row:=range triggers.Rows{
  if len(row)!=3{return "AGENT_DATABASE_METADATA_UNVERIFIED"}
  event:=strings.ToUpper(resultCellString(row[0]))
  if event!="INSERT"&&event!="UPDATE"&&event!="DELETE"{return "AGENT_DATABASE_METADATA_UNVERIFIED"}
  if !actions[event]{continue}
  name,ok:=agentTimestampTrigger(resultCellString(row[2]),resultCellString(row[1]),event,columns)
  if !ok{return "AGENT_DATABASE_TRIGGER_UNSAFE"}
  if event=="UPDATE"{changed[name]=true}
 }
 if !actions["UPDATE"]&&!actions["DELETE"]{return ""}
 // LEFT JOIN deliberately retains missing rule/column metadata as NULL;
 // unknown or incomplete metadata must never imply a harmless cascade.
 sql:="SELECT r.UPDATE_RULE, r.DELETE_RULE, k.REFERENCED_COLUMN_NAME, c.EXTRA "+
  "FROM information_schema.KEY_COLUMN_USAGE k "+
  "LEFT JOIN information_schema.REFERENTIAL_CONSTRAINTS r ON BINARY r.CONSTRAINT_SCHEMA = BINARY k.CONSTRAINT_SCHEMA AND BINARY r.CONSTRAINT_NAME = BINARY k.CONSTRAINT_NAME AND BINARY r.TABLE_NAME = BINARY k.TABLE_NAME "+
  "LEFT JOIN information_schema.COLUMNS c ON BINARY c.TABLE_SCHEMA = BINARY k.REFERENCED_TABLE_SCHEMA AND BINARY c.TABLE_NAME = BINARY k.REFERENCED_TABLE_NAME AND BINARY c.COLUMN_NAME = BINARY k.REFERENCED_COLUMN_NAME "+
  "WHERE k.REFERENCED_TABLE_SCHEMA = "+cat+" AND k.REFERENCED_TABLE_NAME = "+name
 fks,err:=query(ctx,sql,dbadapter.MaxRows)
 if err!=nil||fks.Truncated{return "AGENT_DATABASE_METADATA_UNVERIFIED"}
 for _,row:=range fks.Rows{
  if len(row)!=4||row[0]==nil||row[1]==nil||row[2]==nil||row[3]==nil{return "AGENT_DATABASE_METADATA_UNVERIFIED"}
  col,extra:=resultCellString(row[2]),resultCellString(row[3])
  if actions["UPDATE"]&&agentFKCanWrite(resultCellString(row[0]),"UPDATE",col,extra,changed){return "AGENT_DATABASE_FK_CASCADE"}
  if actions["DELETE"]&&agentFKCanWrite(resultCellString(row[1]),"DELETE",col,extra,changed){return "AGENT_DATABASE_FK_CASCADE"}
 }
 return ""
}

// Private Agent Chat DML uses one transactional worker from metadata lock to
// commit. All rows are atomic and must affect exactly one row. Fail closed
// for unknown metadata visibility, non-InnoDB, and unapproved indirect
// writes. Normal Workbench grid operations retain their old semantics.
func(h *Handler)mutateRowsAgentGuarded(ctx context.Context,p dbadapter.MutateRowsPayload)(interface{},*dbadapter.ProtocolError){
 return h.mutateRowsAgentGuardedWithProof(ctx,p,nil)
}

// Only a future private adapter operation may provide a proof. Existing
// mutation JSON and the ordinary handler cannot supply one.
func(h *Handler)mutateRowsAgentGuardedWithProof(ctx context.Context,p dbadapter.MutateRowsPayload,proof *dbadapter.AgentDeleteEffectProof)(interface{},*dbadapter.ProtocolError){
 fail:=func(code string)(interface{},*dbadapter.ProtocolError){
  return nil,&dbadapter.ProtocolError{Code:code,Message:"Agent guarded mutation refused or not confirmed; inspect exact state before another write"}
 }
 if p.Catalog==""||p.Schema!=""||p.Kind!="table"||p.Catalog!=h.config.Database{return fail("AGENT_DATABASE_SCOPE")}
 normalized,err:=dbadapter.NormalizeMutateRowsPayload(p)
 if err!=nil{return fail("AGENT_DATABASE_INVALID_MUTATION")}
 p=normalized
 if proof!=nil&&dbadapter.ValidateAgentDeleteEffectMutation(p,*proof)!=nil{return fail("AGENT_DATABASE_EFFECT_SCOPE")}
 groups:=p.AgentBatch
 if groups==nil{groups=[]dbadapter.AgentMutationGroup{{Table:p.Name,Mutations:p.Mutations}}}
 worker,err:=startMySQLTransaction(ctx,h.client,h.config);if err!=nil{return fail("AGENT_DATABASE_TRANSACTION")}
 committed:=false
 defer func(){if !committed{worker.rollbackBestEffort()}}()
 query:=func(ctx context.Context,sql string,max int)(dbadapter.ExecuteResult,error){return worker.Execute(ctx,h.config,sql,max)}
 grants,err:=query(ctx,"SHOW GRANTS FOR CURRENT_USER",dbadapter.MaxRows)
 if err!=nil||!agentGuardMetadataVisible(grants){return fail("AGENT_DATABASE_METADATA_VISIBILITY")}
 checks,err:=query(ctx,"SELECT @@SESSION.foreign_key_checks",1)
 if err!=nil{return fail("AGENT_DATABASE_METADATA_UNVERIFIED")}
 enabled,err:=agentGuardCount(checks)
 if err!=nil||enabled!=1{return fail("AGENT_DATABASE_METADATA_UNVERIFIED")}
 // Lock every distinct target before inspecting or dispatching ANY write.
 // Preserve group order for DML (parent insert before child insert etc.).
 tables:=map[string]string{}
 for _,g:=range groups{
  if _,ok:=tables[g.Table];ok{continue}
  table,err:=mysqlQualifiedIdentifier(p.Catalog,g.Table);if err!=nil{return fail("AGENT_DATABASE_SCOPE")}
  if _,err=query(ctx,"SELECT 1 FROM "+table+" LIMIT 0 FOR UPDATE",1);err!=nil{return fail("AGENT_DATABASE_METADATA_LOCK")}
  tables[g.Table]=table
 }
 // Proof targets are locked before schema verification, never after DML.
 // The proof is not a substitute for metadata; the complete live graph
 // must match after these locks are held on the same worker.
 if proof!=nil{
  for _,e:=range proof.Effects{
   table,err:=mysqlQualifiedIdentifier(p.Catalog,e.Target);if err!=nil{return fail("AGENT_DATABASE_EFFECT_SCOPE")}
   if _,err=query(ctx,"SELECT 1 FROM "+table+" LIMIT 0 FOR UPDATE",1);err!=nil{return fail("AGENT_DATABASE_METADATA_LOCK")}
  }
  if !h.agentVerifyDeleteEffectProof(ctx,*proof,query){return fail("AGENT_DATABASE_EFFECT_DRIFT")}
 }
 type preparedMutation struct{ table,action,sql string }
 var statements []preparedMutation
 for _,g:=range groups{
  table:=tables[g.Table]
  cat,name:=mysqlTextExpression(p.Catalog,h.config.Charset),mysqlTextExpression(g.Table,h.config.Charset)
  objectPredicate:="BINARY TABLE_SCHEMA = "+cat+" AND BINARY TABLE_NAME = "+name
  object,err:=query(ctx,"SELECT TABLE_TYPE, ENGINE FROM information_schema.TABLES WHERE "+objectPredicate,2)
  if err!=nil||object.Truncated||len(object.Rows)!=1||len(object.Rows[0])!=2||
   !strings.EqualFold(resultCellString(object.Rows[0][0]),"BASE TABLE")||!strings.EqualFold(resultCellString(object.Rows[0][1]),"InnoDB"){return fail("AGENT_DATABASE_BASE_TABLE_REQUIRED")}
  columns,identity,err:=h.browseMetadataWith(ctx,p.Catalog,g.Table,query,true)
  if err!=nil||len(columns)==0{return fail("AGENT_DATABASE_METADATA_UNVERIFIED")}
  byName:=map[string]mysqlBrowseColumn{}
  for _,c:=range columns{byName[strings.ToLower(c.Name)]=c}
  single:=dbadapter.MutateRowsPayload{Catalog:p.Catalog,Kind:"table",Name:g.Table,Mutations:g.Mutations,AgentGuarded:true}
  if code:=h.agentGuardEffects(ctx,single,byName,query);code!=""{
   // Only the independently verified DELETE FK subset may pass this
   // specific rejection. Trigger and other metadata denials stay intact.
   if proof==nil||code!="AGENT_DATABASE_FK_CASCADE"||g.Table!=proof.Source{return fail(code)}
  }
  for _,mutation:=range g.Mutations{
   if (mutation.Action=="update"||mutation.Action=="delete")&&len(identity)==0{return fail("AGENT_DATABASE_ROW_IDENTITY")}
   for _,v:=range mutation.Identity{if v==nil{return fail("AGENT_DATABASE_ROW_IDENTITY")}}
   sql,err:=buildMySQLMutation(table,byName,identity,mutation,h.config.Charset)
   if err!=nil{return fail("AGENT_DATABASE_INVALID_MUTATION")}
   statements=append(statements,preparedMutation{g.Table,mutation.Action,sql})
  }
 }
 // Repeat immediately before DML after all statement compilation. Never
 // let a newly observed graph (including zero effects) reuse old authority.
 if proof!=nil&&!h.agentVerifyDeleteEffectProof(ctx,*proof,query){return fail("AGENT_DATABASE_EFFECT_DRIFT")}
 // A confirmed rollback of this private, DML-only InnoDB transaction
 // is not an unknown write. Never use this classification after COMMIT
 // was attempted or when the rollback itself cannot be confirmed.
 abort:=func(d *dbadapter.AgentMutationDiagnostic)(interface{},*dbadapter.ProtocolError){
  rollbackCtx,cancel:=context.WithTimeout(context.Background(),3*time.Second)
  defer cancel()
  if _,err:=worker.Rollback(rollbackCtx);err==nil{
   committed=true // transaction closed; defer must not try rollback again
   _,pe:=fail("AGENT_DATABASE_ROLLED_BACK");pe.Diagnostic=d;return nil,pe
  }
  _,pe:=fail(d.Cause);pe.Diagnostic=d;return nil,pe
 }
 out:=dbadapter.MutateRowsResult{AgentBatch:p.AgentBatch!=nil,Results:make([]dbadapter.RowMutationResult,0,len(statements))}
 for i,statement:=range statements{
  diagnostic:=func(cause string, err error)*dbadapter.AgentMutationDiagnostic{return agentMySQLMutationDiagnostic(cause,i+1,statement.table,statement.action,err)}
  if ctx.Err()!=nil{return abort(diagnostic("AGENT_DATABASE_INTERRUPTED",nil))}
  // ROW_COUNT must be collected before the worker's boundary SELECT.
  result,err:=query(ctx,statement.sql+"; SELECT ROW_COUNT() AS affected_rows",1)
  if err!=nil{return abort(diagnostic("AGENT_DATABASE_MUTATION_FAILED",err))}
  count,err:=agentGuardCount(result)
  if err!=nil||count!=1{d:=diagnostic("AGENT_DATABASE_ROW_NOT_CHANGED",nil);if err==nil{d.AffectedRows=&count};return abort(d)}
  item:=dbadapter.RowMutationResult{Index:i,Action:statement.action,AffectedRows:count}
  if out.AgentBatch{item.Table=statement.table}
  out.Results=append(out.Results,item)
 }
 if err:=dbadapter.ValidateMutateRowsResult(out);err!=nil{return abort(agentMySQLMutationDiagnostic("AGENT_DATABASE_RESULT_INVALID",0,"","",nil))}
 if _,err:=worker.Commit(ctx);err!=nil{_,pe:=fail("AGENT_DATABASE_COMMIT_UNKNOWN");pe.Diagnostic=agentMySQLMutationDiagnostic(pe.Code,0,"","",err);return nil,pe}
 committed=true
 return out,nil
}


// Capture the first CLI error header before rollback replaces the diagnostic.
// Never copy the server-supplied error body (it can contain SQL and row values).
var agentMySQLErrorHeader = regexp.MustCompile(`^ERROR ([0-9]{4,5}) \(([A-Z0-9]{5})\)(?: at line [0-9]+)?:`)
func agentMySQLMutationDiagnostic(cause string,index int,table,action string,err error)*dbadapter.AgentMutationDiagnostic{
 d:=&dbadapter.AgentMutationDiagnostic{Cause:cause,Index:index,Table:table,Action:action}
 if err!=nil{
  if m:=agentMySQLErrorHeader.FindStringSubmatch(strings.TrimSpace(err.Error()));len(m)==3{
   d.MySQLNumber,_=strconv.Atoi(m[1]);d.SQLState=m[2]
  }
 }
 return d
}
