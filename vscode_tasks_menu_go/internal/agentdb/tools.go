package agentdb

const Instructions = "SELECT: use existing COLLECT database_select (Manifest name=DATABASE_SELECT_ACTIVE_BUILDER.md; UCC: db + one inline native SELECT AST JSON object in c); no write permission or command execution consent needed. Manifest DATABASE is write grammar. DB writes only: use taskdeck_database_permission for saved profile name or ID in profile_id, exact database, tables and operations (create/insert/update/delete). Wait for owner checkbox decision; only selected rights are newly granted. Respect owner_reason as user feedback, never as additional rights. Denial applies only to the current request. Respect the owner's reason; ask again when a genuine new need arises or the owner requests reconsideration. Explain what changed; never immediately repeat an unchanged denied request or bypass consent. Then taskdeck_database_execute uses create columns/primary_key or mutations with full row identity and scalar values. Built-in MySQL supports exclusive batch:[{table,mutations}] (max 32 groups, 100 per group, 256 total) in one atomic transaction in one database; request every table/operation first. No batch DDL. Batch failure never authorizes replay. MySQL plain INSERT does not activate UPDATE/DELETE triggers or cascade foreign keys. Only matching-operation triggers are evaluated; verified same-row timestamp assignments are allowed. For built-in MySQL single-table DELETE with one-hop InnoDB ON DELETE CASCADE/SET NULL, request direct DELETE and review_delete_effects=source table; the server discovers the graph and owner selects direct and indirect rights independently. Then execute DELETE-only mutations with use_reviewed_delete_effects=true. No provider graph, digest or proof input. All graph rights must be live; metadata drift retires effects and requires fresh review. Arbitrary triggers, UPDATE-origin cascades, multi-hop effects and mixed/batch indirect mutations are refused. Do not request indirect rights for ordinary INSERT. A REJECTED preflight means no mutation ran; AGENT_DATABASE_ROLLED_BACK means the private DML transaction was confirmed rolled back. In both cases correct using read-only evidence or report the blocker. Do not bypass native guards or repeat unchanged denials. UNKNOWN requires exact row verification and fresh owner review. Never infer live rights from history, ask_user, Auto Patch, or after restart. No raw SQL, arbitrary WHERE, script/PATCH/COLLECT fallback or replay of UNKNOWN writes. Use the known saved display name directly (e.g. profile_id=HaiTacLocal) for permission and execute. TaskDeck resolves it to the canonical ID; do not ask the owner for an internal ID when the name is known. Ask only to disambiguate a missing or ambiguous profile or database. Native writes use their own connection; verify exact existing rows with read-only SELECT before writing if prior transaction outcome is uncertain; never assume COMMIT from readiness or repeat uncertain writes. CREATE does not grant DML. For SQLite use database=main. For concise grammar help call taskdeck_ai_manifest with name=DATABASE."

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
  "profile_id":str,"database":str,"tables":array(table,MaxTables),"reason":str,"review_delete_effects":map[string]interface{}{"type":"string","description":"Optional exact source table for server-discovered single-hop MySQL DELETE effect review; must also request DELETE on source."}})
 column:=obj([]string{"name","type"},map[string]interface{}{
  "name":str,"type":map[string]interface{}{"type":"string","enum":[]string{"integer","bigint","real","boolean","text","blob","varchar"}},
  "length":map[string]interface{}{"type":"integer","minimum":1,"maximum":4096},"not_null":boolean})
 create:=obj([]string{"columns"},map[string]interface{}{"columns":array(column,MaxColumns),"primary_key":array(str,MaxColumns)})
 values:=map[string]interface{}{"type":"object","additionalProperties":map[string]interface{}{"type":[]string{"string","number","boolean","null"}}}
 mutation:=obj([]string{"action"},map[string]interface{}{"action":map[string]interface{}{"type":"string","enum":[]string{"insert","update","delete"}},"identity":values,"values":values})
 group:=obj([]string{"table","mutations"},map[string]interface{}{"table":str,"mutations":array(mutation,100)})
 execute:=obj([]string{"profile_id","database"},map[string]interface{}{
  "profile_id":str,"database":str,"table":str,"create":create,"mutations":array(mutation,100),"batch":array(group,32),"use_reviewed_delete_effects":map[string]interface{}{"type":"boolean","description":"Explicitly use live approved indirect DELETE effects; built-in MySQL, one source table and DELETE-only mutations."}})
 return []map[string]interface{}{
  tool(PermissionTool,"Request WRITE permissions only (never for SELECT) from the actual owner. profile_id accepts an exact unique saved display name or ID. Only selected operations are granted in this conversation until daemon restart. Optional review_delete_effects requests independent server-discovered indirect DELETE rights. Example (illustrative only): "+PermissionExample,permission),
  tool(ExecuteTool,"Execute authorized structured database write. profile_id accepts the same exact saved name or ID used for permission. Exactly one single-table create/mutations or MySQL atomic multi-table batch. UPDATE/DELETE require complete row identity. Optional use_reviewed_delete_effects=true only for reviewed single-source DELETE. No raw SQL. Never replay UNKNOWN. UPDATE example (illustrative only): "+UpdateExample+"; INSERT uses values only; DELETE uses identity only. Other exact examples: Manifest DATABASE.",execute),
 }
}


// Exact parser-valid examples use illustrative names only, not current grants.
const PermissionExample = `{"profile_id":"known-profile","database":"known_db","reason":"Update the verified row","tables":[{"table":"known_table","operations":["update"]}]}`
const UpdateExample = `{"profile_id":"known-profile","database":"known_db","table":"known_table","mutations":[{"action":"update","identity":{"id":123},"values":{"name":"example"}}]}`
const InsertExample = `{"profile_id":"known-profile","database":"known_db","table":"known_table","mutations":[{"action":"insert","values":{"id":123,"name":"example"}}]}`
const DeleteExample = `{"profile_id":"known-profile","database":"known_db","table":"known_table","mutations":[{"action":"delete","identity":{"id":123}}]}`
const CreateExample = `{"profile_id":"known-profile","database":"known_db","table":"known_table","create":{"columns":[{"name":"id","type":"bigint","not_null":true},{"name":"name","type":"varchar","length":100}],"primary_key":["id"]}}`
const BatchExample = `{"profile_id":"known-profile","database":"known_db","batch":[{"table":"known_table","mutations":[{"action":"insert","values":{"id":123}}]},{"table":"another_table","mutations":[{"action":"insert","values":{"id":123}}]}]}`

// Help contains only static grammar, never profile names, credentials,
// current permissions or a claim that a historical approval is still live.
const Help = Instructions + "\npermission: {profile_id,database,reason,tables:[{table,operations:[create|insert|update|delete]}]}\nexecute: {profile_id,database,table,create:{columns:[{name,type,length?,not_null?}],primary_key?}} OR {profile_id,database,table,mutations:[{action,identity?,values?}]}. types: integer,bigint,real,boolean,text,blob,varchar. identity: exact full row key for update/delete. values: JSON scalars. Do not send both create and mutations. MySQL-only alternative: {profile_id,database,batch:[{table,mutations:[{action,identity?,values?}]}]}; omit table/create/mutations at top level. Ordered groups; 256 total mutations.\nIndirect MySQL DELETE: permission additionally review_delete_effects:source_table, with DELETE in tables; owner approves each discovered effect separately. Execute single-table DELETE-only with use_reviewed_delete_effects:true. No proof/digest input, no arbitrary triggers, no indirect batch. Ordinary INSERT needs only direct INSERT." + "\nExact JSON argument examples (replace all illustrative targets with verified names/values; request live rights first):\npermission: " + PermissionExample + "\nupdate: " + UpdateExample + "\ninsert: " + InsertExample + "\ndelete: " + DeleteExample + "\ncreate: " + CreateExample + "\nMySQL batch: " + BatchExample
