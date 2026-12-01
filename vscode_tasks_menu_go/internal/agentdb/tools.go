package agentdb

const Instructions = "SELECT: use existing COLLECT database_select (Manifest name=DATABASE_SELECT_ACTIVE_BUILDER.md; UCC: db + one inline native SELECT AST JSON object in c); no write permission or command execution consent needed. Manifest DATABASE is write grammar. DB writes only: use taskdeck_database_permission for exact saved profile_id, database, tables and operations (create/insert/update/delete). Wait for owner checkbox decision; only selected rights are newly granted. Respect owner_reason as user feedback, never as additional rights. Denial applies only to the current request. Respect the owner's reason; ask again when a genuine new need arises or the owner requests reconsideration. Explain what changed; never immediately repeat an unchanged denied request or bypass consent. Then taskdeck_database_execute uses create columns/primary_key or mutations with full row identity and scalar values. Never infer live rights from history, ask_user, Auto Patch, or after restart. No raw SQL, arbitrary WHERE, script/PATCH/COLLECT fallback or replay of UNKNOWN writes. Use the exact saved profile ID from existing database discovery or ask the owner if unknown; CREATE does not grant DML. For SQLite use database=main. For concise grammar help call taskdeck_ai_manifest with name=DATABASE."

func ToolSchemas()[]map[string]interface{}{
 str:=map[string]interface{}{"type":"string"}
 boolean:=map[string]interface{}{"type":"boolean"}
 op:=map[string]interface{}{"type":"string","enum":[]string{"create","insert","update","delete"}}
 obj:=func(required []string,props map[string]interface{})map[string]interface{}{
  return map[string]interface{}{"type":"object","additionalProperties":false,"required":required,"properties":props}
 }
 array:=func(items interface{},max int)map[string]interface{}{
  return map[string]interface{}{"type":"array","items":items,"minItems":1,"maxItems":max}
 }
 tool:=func(name,description string,params map[string]interface{})map[string]interface{}{
  return map[string]interface{}{"type":"function","name":name,"description":description,"strict":false,"parameters":params}
 }
 table:=obj([]string{"table","operations"},map[string]interface{}{"table":str,"operations":array(op,4)})
 permission:=obj([]string{"profile_id","database","tables","reason"},map[string]interface{}{
  "profile_id":str,"database":str,"tables":array(table,MaxTables),"reason":str})
 column:=obj([]string{"name","type"},map[string]interface{}{
  "name":str,"type":map[string]interface{}{"type":"string","enum":[]string{"integer","bigint","real","boolean","text","blob","varchar"}},
  "length":map[string]interface{}{"type":"integer","minimum":1,"maximum":4096},"not_null":boolean})
 create:=obj([]string{"columns"},map[string]interface{}{"columns":array(column,MaxColumns),"primary_key":array(str,MaxColumns)})
 values:=map[string]interface{}{"type":"object","additionalProperties":map[string]interface{}{"type":[]string{"string","number","boolean","null"}}}
 mutation:=obj([]string{"action"},map[string]interface{}{"action":map[string]interface{}{"type":"string","enum":[]string{"insert","update","delete"}},"identity":values,"values":values})
 execute:=obj([]string{"profile_id","database","table"},map[string]interface{}{
  "profile_id":str,"database":str,"table":str,"create":create,"mutations":array(mutation,100)})
 return []map[string]interface{}{
  tool(PermissionTool,"Request WRITE permissions only (never for SELECT) from the actual owner. Only selected operations are granted in this conversation until daemon restart.",permission),
  tool(ExecuteTool,"Execute authorized structured database write. Exactly one create or mutations. UPDATE/DELETE require complete row identity. No raw SQL. Never replay UNKNOWN.",execute),
 }
}


// Help contains only static grammar, never profile names, credentials,
// current permissions or a claim that a historical approval is still live.
const Help = Instructions + "\npermission: {profile_id,database,reason,tables:[{table,operations:[create|insert|update|delete]}]}\nexecute: {profile_id,database,table,create:{columns:[{name,type,length?,not_null?}],primary_key?}} OR {profile_id,database,table,mutations:[{action,identity?,values?}]}. types: integer,bigint,real,boolean,text,blob,varchar. identity: exact full row key for update/delete. values: JSON scalars. Do not send both create and mutations."
