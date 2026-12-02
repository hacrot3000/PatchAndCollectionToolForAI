// Package agentdb defines the Agent Chat-only database write protocol.
// No browser SQL, PATCH, COLLECT or tool output is an authorization.
package agentdb

import (
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "regexp"
 "strings"
 "unicode"
 "unicode/utf8"

 "bletonfc/vscode_tasks_menu/internal/dbadapter"
)

const (
 // Local legacy Agent Chat lane has passed focused end-to-end regression.
 // Server availability still excludes unsupported owners and Run Manager.
 ToolsEnabled = true
 PermissionTool = "taskdeck_database_permission"
 ExecuteTool = "taskdeck_database_execute"
 MaxTables = 32
 MaxColumns = 64
 MaxRequestBytes = 64 << 10
)

type Operation string
const (
 Create Operation = "create"
 Insert Operation = "insert"
 Update Operation = "update"
 Delete Operation = "delete"
)

func (o Operation) Valid() bool {
 switch o {case Create,Insert,Update,Delete:return true};return false
}

// Conservative identifiers avoid dialect-dependent aliases, escaping and
// qualified-name ambiguity. Never normalize case: MySQL may be case-sensitive.
var identifier = regexp.MustCompile("^[A-Za-z_][A-Za-z0-9_]{0,63}$")
func ValidIdentifier(s string) bool { return identifier.MatchString(s) }
func ValidDatabase(s string) bool {
 if !ValidIdentifier(s){return false}
 switch strings.ToLower(s){case "mysql","information_schema","performance_schema","sys","temp":return false}
 return true
}
func ValidTable(s string) bool {
 return ValidIdentifier(s)&&!strings.HasPrefix(strings.ToLower(s),"sqlite_")
}
var opaqueID = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$")

// Selectors are exact saved names or IDs, not SQL identifiers. Only the
// backend resolves them; canonical Target still requires an opaque ID.
func validProfileSelector(s string)bool{
 if s==""||len(s)>128||!utf8.ValidString(s)||strings.TrimSpace(s)!=s{return false}
 for _,r:=range s{if unicode.IsControl(r){return false}}
 return true
}

type TablePermission struct {
 Table string `json:"table"`
 Operations []Operation `json:"operations"`
}
type PermissionRequest struct {
 ProfileID string `json:"profile_id"`
 Database string `json:"database"`
 Tables []TablePermission `json:"tables"`
 Reason string `json:"reason"`
 // Optional single source for server-owned DELETE effect discovery.
 // Not advertised until both owner lanes and transaction enforcement pass.
 ReviewDeleteEffects string `json:"review_delete_effects,omitempty"`
}
type Choice struct {
 Table string `json:"table"`
 Operation Operation `json:"operation"`
}

func (r PermissionRequest) Validate() error {
 if !validProfileSelector(r.ProfileID)||!ValidDatabase(r.Database){return errors.New("exact saved profile name or ID and database required")}
 if len(r.Tables)==0||len(r.Tables)>MaxTables||len(r.Reason)>1000||strings.TrimSpace(r.Reason)==""||strings.ContainsRune(r.Reason,0){return errors.New("provide 1..32 tables and a bounded reason")}
 seen:=map[string]bool{}
 for _,t:=range r.Tables{
  if !ValidTable(t.Table)||seen[t.Table]||len(t.Operations)==0||len(t.Operations)>4{return errors.New("invalid or repeated table permission")}
  seen[t.Table]=true
  ops:=map[Operation]bool{}
  for _,op:=range t.Operations{if !op.Valid()||ops[op]{return errors.New("invalid or repeated operation")};ops[op]=true}
 }
 if r.ReviewDeleteEffects!=""{
  if !ValidTable(r.ReviewDeleteEffects){return errors.New("invalid effect review source")}
  found:=false
  for _,t:=range r.Tables{if t.Table==r.ReviewDeleteEffects{for _,op:=range t.Operations{if op==Delete{found=true}}}}
  if !found{return errors.New("effect review requires exact source DELETE permission")}
 }
 return nil
}
func ParsePermission(raw string)(PermissionRequest,error){
 var r PermissionRequest
 if err:=decode(raw,&r);err!=nil{return r,err}
 return r,r.Validate()
}

type Column struct {
 Name string `json:"name"`
 Type string `json:"type"`
 Length int `json:"length,omitempty"`
 NotNull bool `json:"not_null,omitempty"`
}
type CreateTable struct{
 Columns []Column `json:"columns"`
 PrimaryKey []string `json:"primary_key,omitempty"`
}
type ExecuteRequest struct{
 ProfileID string `json:"profile_id"`
 Database string `json:"database"`
 Table string `json:"table,omitempty"`
 Batch []dbadapter.AgentMutationGroup `json:"batch,omitempty"`
 Create *CreateTable `json:"create,omitempty"`
 Mutations []dbadapter.RowMutation `json:"mutations,omitempty"`
 // Explicit intent only; never accepts a graph, digest or proof from AI.
 UseReviewedDeleteEffects bool `json:"use_reviewed_delete_effects,omitempty"`
}
func ParseExecute(raw string)(ExecuteRequest,error){
 var r ExecuteRequest
 if err:=decode(raw,&r);err!=nil{return r,err}
 return r,r.Validate()
}
func (r ExecuteRequest) Validate()error{
 if !validProfileSelector(r.ProfileID)||!ValidDatabase(r.Database){return errors.New("exact saved profile name or ID and database required")}
 if r.UseReviewedDeleteEffects{
  if r.Batch!=nil||r.Create!=nil||!ValidTable(r.Table)||len(r.Mutations)==0{return errors.New("reviewed effects require single-table DELETE-only mutation")}
  for _,m:=range r.Mutations{if m.Action!="delete"{return errors.New("reviewed effects require DELETE-only mutation")}}
 }
 if r.Batch!=nil{
  if r.Table!=""||r.Create!=nil||r.Mutations!=nil||len(r.Batch)==0||len(r.Batch)>dbadapter.MaxAgentBatchGroups{return errors.New("batch is exclusive with table/create/mutations")}
  total:=0
  for _,g:=range r.Batch{
   single:=ExecuteRequest{ProfileID:r.ProfileID,Database:r.Database,Table:g.Table,Mutations:g.Mutations}
   if err:=single.Validate();err!=nil{return err}
   total+=len(g.Mutations)
   if total>dbadapter.MaxAgentBatchRows{return errors.New("batch exceeds 256 mutations")}
  }
  return nil
 }
 if !ValidTable(r.Table){return errors.New("exact table required")}
 if (r.Create!=nil)==(len(r.Mutations)>0){return errors.New("choose exactly one create or mutations")}
 if r.Create!=nil{
  _,err:=r.CreateSQL("mysql")
  return err
 }
 if len(r.Mutations)>dbadapter.MaxMutations{return errors.New("too many mutations")}
 for _,m:=range r.Mutations{
  if op:=Operation(m.Action);op!=Insert&&op!=Update&&op!=Delete{return errors.New("unsupported mutation")}
  for _,v:=range m.Identity{if v==nil{return errors.New("row identity cannot be null")}}
  for _,values:=range []map[string]interface{}{m.Identity,m.Values}{
   for k,v:=range values{
    if !ValidIdentifier(k){return errors.New("invalid column identifier")}
    switch v.(type){case nil,bool,string,json.Number,int,int64,float64:default:return errors.New("values must be JSON scalars")}
   }
  }
 }
 _,err:=dbadapter.NormalizeMutateRowsPayload(r.MutatePayload())
 return err
}
func (r ExecuteRequest) MutatePayload() dbadapter.MutateRowsPayload {
 return dbadapter.MutateRowsPayload{Catalog:r.Database,Kind:"table",Name:r.Table,Mutations:r.Mutations,AgentGuarded:true,AgentBatch:r.Batch}
}
func (r ExecuteRequest) Required() []Choice{
 if r.Batch!=nil{
  var out []Choice
  seen:=map[Choice]bool{}
  for _,g:=range r.Batch{for _,c:=range (ExecuteRequest{Table:g.Table,Mutations:g.Mutations}).Required(){if !seen[c]{seen[c]=true;out=append(out,c)}}}
  return out
 }
 if r.Create!=nil{return []Choice{{r.Table,Create}}}
 var out []Choice
 seen:=map[Operation]bool{}
 for _,m:=range r.Mutations{op:=Operation(m.Action);if !seen[op]{out=append(out,Choice{r.Table,op});seen[op]=true}}
 return out
}

// CreateSQL compiles only a simple new base table. No raw SQL fragments,
// defaults/expressions, views, triggers, CREATE AS SELECT, or IF NOT EXISTS.
func (r ExecuteRequest) CreateSQL(dialect string)(string,error){
 if !ValidDatabase(r.Database)||!ValidTable(r.Table)||r.Create==nil{return "",errors.New("invalid create target")}
 quote:="`"
 if dialect=="sqlite"{quote="\"";if r.Database!="main"{return "",errors.New("SQLite supports main only")}}else if dialect!="mysql"{return "",errors.New("unsupported relational dialect")}
 q:=func(s string)string{return quote+s+quote}
 if len(r.Create.Columns)==0||len(r.Create.Columns)>MaxColumns{return "",errors.New("provide 1..64 columns")}
 var parts []string
 names:=map[string]bool{}
 for _,c:=range r.Create.Columns{
  key:=strings.ToLower(c.Name)
  if !ValidIdentifier(c.Name)||names[key]{return "",errors.New("invalid or duplicate column")}
  names[key]=true
  typ:=""
  switch c.Type{
  case "integer":typ="INTEGER"
  case "bigint":typ="BIGINT"
  case "real":typ="DOUBLE"
  case "boolean":typ="BOOLEAN"
  case "text":typ="TEXT"
  case "blob":typ="BLOB"
  case "varchar":
   if c.Length<1||c.Length>4096{return "",errors.New("varchar length must be 1..4096")}
   typ=fmt.Sprintf("VARCHAR(%d)",c.Length)
  default:return "",errors.New("unsupported column type")
  }
  if c.Type!="varchar"&&c.Length!=0{return "",errors.New("length only supported for varchar")}
  part:=q(c.Name)+" "+typ
  if c.NotNull{part+=" NOT NULL"}
  parts=append(parts,part)
 }
 keys:=map[string]bool{}
 var pk []string
 for _,k:=range r.Create.PrimaryKey{
  key:=strings.ToLower(k)
  if !ValidIdentifier(k)||!names[key]||keys[key]{return "",errors.New("invalid primary key")}
  keys[key]=true
  pk=append(pk,q(k))
 }
 if len(pk)>0{parts=append(parts,"PRIMARY KEY ("+strings.Join(pk,", ")+")")}
 suffix:=""
 if dialect=="mysql"{suffix=" ENGINE=InnoDB"}
 return "CREATE TABLE "+q(r.Database)+"."+q(r.Table)+" ("+strings.Join(parts,", ")+")"+suffix,nil
}

// Reject duplicate keys before typed decoding: user review and execution
// must never disagree about which profile, table, operation or value won.
func decode(raw string,dst interface{})error{
 if len(raw)==0||len(raw)>MaxRequestBytes{return errors.New("database request size invalid")}
 d:=json.NewDecoder(strings.NewReader(raw));d.UseNumber()
 if err:=scanValue(d,0);err!=nil{return err}
 if _,err:=d.Token();err!=io.EOF{return errors.New("exactly one JSON object required")}
 d=json.NewDecoder(strings.NewReader(raw));d.UseNumber();d.DisallowUnknownFields()
 if err:=d.Decode(dst);err!=nil{return fmt.Errorf("invalid database request: %w",err)}
 return nil
}
func scanValue(d *json.Decoder,depth int)error{
 if depth>32{return errors.New("database request nesting limit")}
 t,err:=d.Token();if err!=nil{return err}
 switch t{
 case json.Delim('{'):
  seen:=map[string]bool{}
  for d.More(){
   k,err:=d.Token();if err!=nil{return err}
   name,ok:=k.(string);if !ok||seen[strings.ToLower(name)]{return errors.New("duplicate or invalid JSON key")}
   seen[strings.ToLower(name)]=true
   if err:=scanValue(d,depth+1);err!=nil{return err}
  }
  end,err:=d.Token();if err!=nil||end!=json.Delim('}'){return errors.New("invalid JSON object")}
 case json.Delim('['):
  for d.More(){if err:=scanValue(d,depth+1);err!=nil{return err}}
  end,err:=d.Token();if err!=nil||end!=json.Delim(']'){return errors.New("invalid JSON array")}
 }
 return nil
}
