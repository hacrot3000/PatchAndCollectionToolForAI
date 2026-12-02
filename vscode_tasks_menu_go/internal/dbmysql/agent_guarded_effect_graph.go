package dbmysql

// P4 discovery foundation. This is deliberately NOT wired to mutation
// admission or a public tool. A graph is evidence, never authority.
import (
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "sort"
 "strconv"
 "strings"

 "bletonfc/vscode_tasks_menu/internal/dbadapter"
)

const agentEffectGraphVersion = "mysql-delete-single-hop-v1"
const agentEffectMaxEdges = 16
const agentEffectMaxMappings = 64

type agentEffectColumn struct {
 Name, Type, Nullable, Extra, Generated string
}
type agentEffectTrigger struct {
 Name, Event, Timing, BodyDigest string
}
type agentEffectMapping struct {
 Parent, Child string
 Ordinal int
}
type agentEffectEdge struct {
 Catalog, Source, Target, Constraint, DeleteRule, UpdateRule string
 Mappings []agentEffectMapping
}
type agentEffectTable struct {
 Catalog, Table, Engine string
 Columns []agentEffectColumn
 Triggers []agentEffectTrigger
 Incoming []agentEffectEdge
}
type agentDeleteEffectGraph struct {
 Version string
 Source agentEffectTable
 Targets []agentEffectTable
}

// Use the same conservative identifier subset as native database tools.
func agentEffectIdentifier(s string) bool {
 if len(s)==0 || len(s)>64 { return false }
 for i,c := range s {
  if c=='_' || c>='A'&&c<='Z' || c>='a'&&c<='z' || i>0&&c>='0'&&c<='9' { continue }
  return false
 }
 return true
}

func agentEffectHash(b []byte) string {
 sum:=sha256.Sum256(b)
 return hex.EncodeToString(sum[:])
}

func agentEffectStrings(r dbadapter.ExecuteResult, width int) ([][]string,error) {
 if r.Truncated || len(r.Rows)>dbadapter.MaxRows {return nil,errors.New("incomplete effect metadata")}
 rows:=make([][]string,0,len(r.Rows))
 for _,row:=range r.Rows {
  if len(row)!=width {return nil,errors.New("invalid effect metadata width")}
  values:=make([]string,width)
  for i,v:=range row {
   if v==nil {return nil,errors.New("missing effect metadata")}
   values[i]=resultCellString(v)
  }
  rows=append(rows,values)
 }
 return rows,nil
}

type agentEffectQuery func(context.Context,string,int)(dbadapter.ExecuteResult,error)

// Load only schema metadata, never table data or model-provided SQL.
// A later admission path MUST hold all affected table metadata locks and
// repeat discovery before accepting the digest; this helper does not lock.
func (h *Handler) agentLoadEffectTable(ctx context.Context,catalog,table string,q agentEffectQuery)(agentEffectTable,error) {
 out:=agentEffectTable{Catalog:catalog,Table:table}
 if !agentEffectIdentifier(catalog)||!agentEffectIdentifier(table) {return out,errors.New("unsupported effect identifier")}
 cat,name:=mysqlTextExpression(catalog,h.config.Charset),mysqlTextExpression(table,h.config.Charset)
 read:=func(sql string,width int)([][]string,error){
  r,e:=q(ctx,sql,dbadapter.MaxRows);if e!=nil{return nil,e}
  return agentEffectStrings(r,width)
 }
 predicate:="TABLE_SCHEMA = "+cat+" AND TABLE_NAME = "+name
 rows,e:=read("SELECT TABLE_SCHEMA,TABLE_NAME,TABLE_TYPE,ENGINE FROM information_schema.TABLES WHERE "+predicate,4)
 if e!=nil||len(rows)!=1||rows[0][0]!=catalog||rows[0][1]!=table||!strings.EqualFold(rows[0][2],"BASE TABLE")||!strings.EqualFold(rows[0][3],"InnoDB"){return out,errors.New("unverified exact InnoDB effect table")}
 out.Engine="InnoDB"
 rows,e=read("SELECT COLUMN_NAME,COLUMN_TYPE,IS_NULLABLE,EXTRA,COALESCE(GENERATION_EXPRESSION,'') FROM information_schema.COLUMNS WHERE BINARY TABLE_SCHEMA = "+cat+" AND BINARY TABLE_NAME = "+name+" ORDER BY ORDINAL_POSITION",5)
 if e!=nil||len(rows)==0{return out,errors.New("unverified effect columns")}
 for _,r:=range rows {out.Columns=append(out.Columns,agentEffectColumn{r[0],r[1],r[2],r[3],r[4]})}
 rows,e=read("SELECT TRIGGER_NAME,EVENT_MANIPULATION,ACTION_TIMING,ACTION_STATEMENT FROM information_schema.TRIGGERS WHERE EVENT_OBJECT_SCHEMA = "+cat+" AND EVENT_OBJECT_TABLE = "+name,4)
 if e!=nil{return out,e}
 for _,r:=range rows {out.Triggers=append(out.Triggers,agentEffectTrigger{r[0],strings.ToUpper(r[1]),strings.ToUpper(r[2]),agentEffectHash([]byte(r[3]))})}
 // LEFT JOIN ensures an invisible/missing referential constraint cannot
 // silently disappear from the graph.
 rows,e=read("SELECT k.REFERENCED_TABLE_SCHEMA,k.REFERENCED_TABLE_NAME,k.TABLE_SCHEMA,k.TABLE_NAME,k.CONSTRAINT_NAME,r.DELETE_RULE,r.UPDATE_RULE,k.REFERENCED_COLUMN_NAME,k.COLUMN_NAME,k.ORDINAL_POSITION FROM information_schema.KEY_COLUMN_USAGE k LEFT JOIN information_schema.REFERENTIAL_CONSTRAINTS r ON BINARY r.CONSTRAINT_SCHEMA = BINARY k.CONSTRAINT_SCHEMA AND BINARY r.CONSTRAINT_NAME = BINARY k.CONSTRAINT_NAME AND BINARY r.TABLE_NAME = BINARY k.TABLE_NAME WHERE k.REFERENCED_TABLE_SCHEMA = "+cat+" AND k.REFERENCED_TABLE_NAME = "+name,10)
 if e!=nil{return out,e}
 if len(rows)>agentEffectMaxMappings{return out,errors.New("effect mapping limit exceeded")}
 index:=map[[3]string]int{}
 for _,r:=range rows {
  if r[0]!=catalog||r[1]!=table||r[2]!=catalog{return out,errors.New("cross-catalog or ambiguous effect")}
  key:=[3]string{r[2],r[3],r[4]}
  i,exists:=index[key]
  if !exists {
   if len(out.Incoming)>=agentEffectMaxEdges{return out,errors.New("effect edge limit exceeded")}
   i=len(out.Incoming);index[key]=i
   out.Incoming=append(out.Incoming,agentEffectEdge{Catalog:r[2],Source:table,Target:r[3],Constraint:r[4],DeleteRule:strings.ToUpper(r[5]),UpdateRule:strings.ToUpper(r[6])})
  }
  edge:=&out.Incoming[i]
  n,err:=strconv.Atoi(r[9])
  if err!=nil||n<1||n>agentEffectMaxMappings||edge.DeleteRule!=strings.ToUpper(r[5])||edge.UpdateRule!=strings.ToUpper(r[6]){return out,errors.New("inconsistent FK mapping")}
  edge.Mappings=append(edge.Mappings,agentEffectMapping{r[7],r[8],n})
 }
 return out,nil
}

func agentEffectRule(rule string)bool{
 switch rule{case "CASCADE","SET NULL","RESTRICT","NO ACTION":return true};return false
}

// Canonicalize a private snapshot; refuse unknown rules, cycles, repeated
// target writes, transitive effects and any target trigger/implicit column.
// This initial subset admits candidate DELETE -> DELETE/UPDATE edges only.
// No UPDATE-origin graph and no arbitrary trigger graph are claimed.
func agentCanonicalDeleteEffects(root agentEffectTable,load func(string)(agentEffectTable,error))(agentDeleteEffectGraph,string,error){
 graph:=agentDeleteEffectGraph{Version:agentEffectGraphVersion}
 reject:=func()(agentDeleteEffectGraph,string,error){return agentDeleteEffectGraph{},"",errors.New("unsupported or incomplete indirect effect graph")}
 normalize:=func(t *agentEffectTable)bool{
  if !agentEffectIdentifier(t.Catalog)||!agentEffectIdentifier(t.Table)||t.Engine!="InnoDB"||len(t.Columns)==0||len(t.Incoming)>agentEffectMaxEdges{return false}
  seen:=map[string]bool{}
  for _,c:=range t.Columns {
   if !agentEffectIdentifier(c.Name)||seen[strings.ToLower(c.Name)]||c.Type==""||(c.Nullable!="YES"&&c.Nullable!="NO"){return false}
   seen[strings.ToLower(c.Name)]=true
  }
  sort.Slice(t.Columns,func(i,j int)bool{return t.Columns[i].Name<t.Columns[j].Name})
  sort.Slice(t.Triggers,func(i,j int)bool{return t.Triggers[i].Name<t.Triggers[j].Name})
  for i,tr:=range t.Triggers{
   if tr.Name==""||len(tr.BodyDigest)!=64||(i>0&&t.Triggers[i-1].Name==tr.Name)||(tr.Event!="INSERT"&&tr.Event!="UPDATE"&&tr.Event!="DELETE")||(tr.Timing!="BEFORE"&&tr.Timing!="AFTER"){return false}
   if _,err:=hex.DecodeString(tr.BodyDigest);err!=nil{return false}
  }
  sort.Slice(t.Incoming,func(i,j int)bool{a,b:=t.Incoming[i],t.Incoming[j];if a.Target!=b.Target{return a.Target<b.Target};return a.Constraint<b.Constraint})
  total:=0
  for i:=range t.Incoming{
   e:=&t.Incoming[i]
   if e.Catalog!=t.Catalog||e.Source!=t.Table||!agentEffectIdentifier(e.Target)||!agentEffectIdentifier(e.Constraint)||!agentEffectRule(e.DeleteRule)||!agentEffectRule(e.UpdateRule)||len(e.Mappings)==0{return false}
   if i>0&&t.Incoming[i-1].Target==e.Target&&t.Incoming[i-1].Constraint==e.Constraint{return false}
   total+=len(e.Mappings);if total>agentEffectMaxMappings{return false}
   sort.Slice(e.Mappings,func(i,j int)bool{return e.Mappings[i].Ordinal<e.Mappings[j].Ordinal})
   parents,children:=map[string]bool{},map[string]bool{}
   for j,m:=range e.Mappings{
    if m.Ordinal!=j+1||!agentEffectIdentifier(m.Parent)||!agentEffectIdentifier(m.Child)||parents[m.Parent]||children[m.Child]{return false}
    parents[m.Parent]=true;children[m.Child]=true
   }
  }
  return true
 }
 if !normalize(&root){return reject()}
 for _,tr:=range root.Triggers{if tr.Event=="DELETE"{return reject()}}
 graph.Source=root
 seen:=map[string]bool{strings.ToLower(root.Table):true}
 col:=func(t agentEffectTable,name string)(agentEffectColumn,bool){for _,c:=range t.Columns{if c.Name==name{return c,true}};return agentEffectColumn{},false}
 for _,edge:=range root.Incoming{
  if edge.DeleteRule=="RESTRICT"||edge.DeleteRule=="NO ACTION"{continue}
  key:=strings.ToLower(edge.Target)
  if seen[key]{return reject()};seen[key]=true
  target,err:=load(edge.Target)
  if err!=nil{return agentDeleteEffectGraph{},"",err}
  if !normalize(&target)||target.Catalog!=root.Catalog||target.Table!=edge.Target||len(target.Incoming)!=0||len(target.Triggers)!=0{return reject()}
  for _,c:=range target.Columns{
   // Conservative even for CASCADE DELETE; no generated or implicit
   // update side effect is accepted in this first subset.
   if c.Generated!=""||(c.Extra!=""&&!strings.EqualFold(c.Extra,"auto_increment")){return reject()}
  }
  for _,m:=range edge.Mappings{
   if _,ok:=col(root,m.Parent);!ok{return reject()}
   c,ok:=col(target,m.Child)
   if !ok||edge.DeleteRule=="SET NULL"&&c.Nullable!="YES"{return reject()}
  }
  graph.Targets=append(graph.Targets,target)
 }
 data,err:=json.Marshal(graph)
 if err!=nil{return agentDeleteEffectGraph{},"",err}
 return graph,agentEffectHash(data),nil
}

func(h *Handler)agentDiscoverDeleteEffects(ctx context.Context,catalog,table string,q agentEffectQuery)(agentDeleteEffectGraph,string,error){
 var empty agentDeleteEffectGraph
 if catalog!=h.config.Database{return empty,"",errors.New("effect discovery outside pinned catalog")}
 grants,err:=q(ctx,"SHOW GRANTS FOR CURRENT_USER",dbadapter.MaxRows)
 if err!=nil||!agentGuardMetadataVisible(grants){return empty,"",errors.New("effect metadata visibility unavailable")}
 checks,err:=q(ctx,"SELECT @@SESSION.foreign_key_checks",1)
 if err!=nil{return empty,"",err}
 enabled,err:=agentGuardCount(checks)
 if err!=nil||enabled!=1{return empty,"",errors.New("FK checks unavailable")}
 root,err:=h.agentLoadEffectTable(ctx,catalog,table,q)
 if err!=nil{return empty,"",err}
 return agentCanonicalDeleteEffects(root,func(target string)(agentEffectTable,error){return h.agentLoadEffectTable(ctx,catalog,target,q)})
}
