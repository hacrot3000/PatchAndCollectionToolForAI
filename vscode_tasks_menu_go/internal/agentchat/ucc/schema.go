package ucc

import (
 "encoding/json"
 "fmt"
 "sort"
 "strings"
 "unicode/utf8"
)

// NativeActionFields mirrors allowed non-metadata fields from the installed
// COLLECT_ACTION_SCHEMA.json. Native validator remains authoritative; this
// table only prevents compact lowering from silently dropping or inventing
// action fields.
var NativeActionFields = map[string][]string{
	"pack":            {"paths"},
	"zip":             {"paths"},
	"overview":        {"path", "tree_depth"},
	"ls":              {"path", "max_entries"},
	"tree":            {"path", "max_depth", "max_entries"},
	"find":            {"paths", "patterns", "collect", "max_results"},
	"search":          searchFields,
	"search_files":    searchFields,
	"content":         searchFields,
	"research":        append(append([]string{}, searchFields...), "path", "tree_depth"),
	"file":            {"path", "start_line", "end_line"},
	"range":           {"path", "start_line", "end_line"},
	"head":            {"path", "lines"},
	"tail":            {"path", "lines"},
	"symbol":          {"path", "symbol", "context_lines", "max_blocks"},
	"references":      referenceFields(),
	"callgraph":       {"symbol", "paths", "path", "context_lines", "max_callers", "max_callees", "max_occurrences"},
	"dependencies":    {"paths", "path", "max_results", "dependency_depth"},
	"directory":       {"path", "include", "exclude", "max_results"},
	"symbol_graph":    {"paths", "symbols", "context_lines", "include_references", "include_callers", "include_callees", "include_dependencies", "dependency_depth", "max_occurrences", "max_callers", "max_callees", "max_dependency_files"},
	"decompile":       decompileFields,
	"ida":             decompileFields,
	"ghidra":          decompileFields,
	"database_select": {"profile", "select", "from", "joins", "where", "group_by", "having", "order_by", "distinct", "limit", "offset", "format", "max_rows", "max_bytes", "timeout_sec", "chunk_rows", "must_return_rows"},
	"git":             {"repo", "operations", "sections", "log_entries"},
	"command":         {"transport", "profile_name", "argv", "cwd", "timeout_seconds", "max_output_bytes", "execution", "tail_lines", "grep"},
}

var searchFields = []string{
	"query", "regex", "paths", "context_lines", "max_matches", "backend", "source_scope",
	"filesystem", "respect_gitignore", "follow_symlinks", "must_find", "diagnose_on_zero",
	"fallback_search", "verify_nonzero_with_fallback", "report_coverage", "report_skipped_dirs",
	"module_discovery", "anchor_paths", "expected_files",
}

// REFERENCES has its own native schema: symbol is literal; query/regex are SEARCH only.
func referenceFields() []string {
 fields:=[]string{"symbol"}
 for _,field:=range searchFields{if field!="query"&&field!="regex"{fields=append(fields,field)}}
 return fields
}

var decompileFields = []string{
	"path", "source", "address", "name", "symbol", "match", "case_sensitive",
	"neighbors_before", "neighbors_after", "max_matches", "include_references",
	"references", "reference_term", "reference_context_lines", "max_reference_hits",
}

var nativeLimits = map[string][2]int{
	"max_file_bytes":           {1, 67108864},
	"max_total_bytes":          {1, 536870912},
	"max_files":                {1, 20000},
	"max_report_bytes":         {1, 67108864},
	"max_search_files":         {1, 1000000},
	"max_search_file_bytes":    {1, 268435456},
	"max_decompile_file_bytes": {1, 2147483648},
}

// ValidateNativeActions rejects unknown native action types/fields before
// queueing and verifies required fields. It does not replace native schema
// validation; it protects UCC lowering from option-name drift and typos.
func ValidateNativeActions(actions []map[string]any) error {
	for i, action := range actions {
		typ, _ := action["type"].(string)
		fields, ok := NativeActionFields[typ]
		if !ok {
			return newError(CodeUnknown, 0, i+1, "native action type "+typ+" is not in the installed schema")
		}
		allowed := make(map[string]bool, len(fields)+3)
		for _, key := range fields {
			allowed[key] = true
		}
		allowed["id"], allowed["title"], allowed["type"] = true, true, true
		for key := range action {
			if !allowed[key] {
				return newError(CodeUnsupported, 0, i+1, "unsupported native field "+key+" for "+typ)
			}
		}
		if err := validateRequired(action, typ, i); err != nil {
			return err
		}
		if err:=validateRequiredShapes(action,typ,i);err!=nil{return err}
		if err:=validateOptionalShapes(action,typ,i);err!=nil{return err}
		if typ=="git"{if err:=validateGitShape(action,i);err!=nil{return err}}
		if typ == "command" {if err:=validateCommandRoute(action,0,i);err!=nil{return err}}
		if typ == "database_select" {
			if err := validateDatabaseAST(action, i); err != nil {
				return err
			}
		}
	}
	return nil
}

// validateCompactAction gives an immediate typed diagnostic with source line
// for a single compact command. CompileRequest repeats schema validation so
// raw ext actions follow the same path.
func validateCompactAction(action map[string]any, line int) error {
	return validateCompactActionFields(action, line, false)
}

func validateCompactActionPendingQuery(action map[string]any, line int) error {
	return validateCompactActionFields(action, line, true)
}

func validateCompactActionFields(action map[string]any, line int, pendingQuery bool) error {
	typ, _ := action["type"].(string)
	fields, ok := NativeActionFields[typ]
	if !ok {
		return newError(CodeUnknown, line, 0, "native action type "+typ+" is not in the installed schema")
	}
	allowed := make(map[string]bool, len(fields)+3)
	for _, key := range fields {
		allowed[key] = true
	}
	allowed["id"], allowed["title"], allowed["type"] = true, true, true
	for key := range action {
		if !allowed[key] {
			return newError(CodeUnsupported, line, 0, "unsupported native field "+key+" for "+typ)
		}
	}
	required := requiredFields(typ)
	if pendingQuery && (typ == "search" || typ == "search_files" || typ == "content" || typ == "research") {
		filtered := make([]string, 0, len(required))
		for _, key := range required {
			if key != "query" {
				filtered = append(filtered, key)
			}
		}
		required = filtered
	}
	for _, key := range required {
		value, ok := action[key]
		if !ok || value == nil || value == "" {
			return newError(CodeSyntax, line, 0, typ+" requires "+key)
		}
	}
	if typ=="command"{return validateCommandRoute(action,line,0)}
	return nil
}

// Keep transport admission explicit. Native schema and SSH bridge still own
// command and path validation; this layer does not grant authority.
func validateCommandRoute(action map[string]any,line,index int)error{
 transport:="local"
 if value,ok:=action["transport"];ok{
  var valid bool;transport,valid=value.(string)
  if !valid||(transport!="local"&&transport!="ssh"){return newError(CodeSyntax,line,index,"command transport must be local or ssh")}
 }
 profile,hasProfile:=action["profile_name"]
 if transport=="ssh"{
  name,ok:=profile.(string)
  if !ok||name==""||strings.TrimSpace(name)!=name||len(name)>128{return newError(CodeSyntax,line,index,"SSH transport requires exact saved profile_name; use ext JSON for names with spaces")}
  if execution,ok:=action["execution"];ok&&execution!="read"{return newError(CodeSyntax,line,index,"SSH transport requires execution=read")}
  if cwd,ok:=action["cwd"];ok&&cwd!=nil&&cwd!="."{return newError(CodeSyntax,line,index,"SSH transport does not accept cwd; use login-relative paths")}
 }else if hasProfile&&profile!=nil{return newError(CodeSyntax,line,index,"SSH profile_name requires explicit transport=ssh; no implicit local fallback")}
 return nil
}

func allowedGitOperation(op string) bool {
	switch op {
	case "status", "current_branch", "branches", "log", "show", "diff_worktree",
		"diff_staged", "diff_refs", "diff_ref_worktree", "switch",
		"tags", "remote_branches", "rev_parse", "ls_files", "merge_base":
		return true
	default:
		return false
	}
}

func validateRequired(action map[string]any, typ string, index int) error {
	for _, key := range requiredFields(typ) {
		value, ok := action[key]
		if !ok || value == nil || value == "" {
			return newError(CodeSyntax, 0, index+1, typ+" requires "+key)
		}
	}
	return nil
}

func requiredFields(typ string) []string {
	switch typ {
	case "pack", "zip":
		return []string{"paths"}
	case "find":
		return []string{"patterns"}
	case "search", "search_files", "content", "research":
		return []string{"query"}
	case "file", "head", "tail":
		return []string{"path"}
	case "range":
		return []string{"path", "start_line", "end_line"}
	case "symbol":
		return []string{"path", "symbol"}
	case "references", "callgraph":
		return []string{"symbol"}
	case "directory":
		return []string{"path"}
	case "symbol_graph":
		return []string{"symbols"}
	case "database_select":
		return []string{"profile", "select", "from"}
	case "command":
		return []string{"argv"}
	default:
		return nil
	}
}

func validateDatabaseAST(action map[string]any, index int) error {
	for _, key := range []string{"sql", "raw_sql", "query", "statement"} {
		if _, ok := action[key]; ok {
			return newError(CodeUnsupported, 0, index, "raw SQL is not accepted by database_select")
		}
	}
	bad:=func(field,shape string)error{return newError(CodeSyntax,0,index+1,"database_select."+field+" "+shape)}
	for _,field:=range []string{"where","having"}{
		if value,ok:=action[field];ok{if _,valid:=value.(map[string]any);!valid{return bad(field,"must be a condition object")}}
	}
	for _,spec:=range []struct{field string;max int}{{"select",256},{"joins",64},{"group_by",128},{"order_by",128}}{
		if value,ok:=action[spec.field];ok{
			items,valid:=value.([]any)
			if !valid||len(items)>spec.max{return bad(spec.field,fmt.Sprintf("must be an array of at most %d objects",spec.max))}
			for _,item:=range items{if _,ok:=item.(map[string]any);!ok{return bad(spec.field,"must contain objects")}}
		}
	}
	if _,ok:=action["having"];ok{group,_:=action["group_by"].([]any);if len(group)==0{return bad("having","requires group_by")}}
	if _,ok:=action["offset"];ok{if _,present:=action["limit"];!present{return bad("offset","requires limit")}}
	for _,field:=range []string{"distinct","must_return_rows"}{
		if v,ok:=action[field];ok{if _,valid:=v.(bool);!valid{return bad(field,"must be boolean")}}
	}
	for _,bound:=range []struct{field string;lo,hi int}{{"limit",1,1000000},{"offset",0,2147483647},{"max_rows",1,1000000},{"max_bytes",1024,268435456},{"timeout_sec",1,600},{"chunk_rows",1,100000}}{
		if v,ok:=action[bound.field];ok{n,valid:=asInt(v);if !valid||n<bound.lo||n>bound.hi{return bad(bound.field,fmt.Sprintf("must be an integer %d..%d",bound.lo,bound.hi))}}
	}
	if v,ok:=action["format"];ok{s,valid:=v.(string);if !valid||(strings.ToLower(s)!="csv"&&strings.ToLower(s)!="jsonl"){return bad("format","must be csv or jsonl")}}
	if depth := jsonDepth(action); depth > 32 {
		return newError(CodeLimit, 0, index, "database_select AST is too deeply nested")
	}
	return nil
}

func isJSONStructure(value any) bool {
	switch value.(type) {
	case map[string]any, []any:
		return true
	default:
		return false
	}
}

func jsonDepth(value any) int {
	switch v := value.(type) {
	case map[string]any:
		max := 1
		for _, item := range v {
			if d := 1 + jsonDepth(item); d > max {
				max = d
			}
		}
		return max
	case []any:
		max := 1
		for _, item := range v {
			if d := 1 + jsonDepth(item); d > max {
				max = d
			}
		}
		return max
	default:
		return 0
	}
}

// ValidateNativeLimits rejects unknown limits and values outside the installed
// hard maximums before native queueing.
func ValidateNativeLimits(limits map[string]any) error {
	keys := make([]string, 0, len(limits))
	for key := range limits {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		span, ok := nativeLimits[key]
		if !ok {
			return newError(CodeUnsupported, 0, 0, "unsupported native limit "+key)
		}
		n, ok := asInt(limits[key])
		if !ok || n < span[0] || n > span[1] {
			return newError(CodeLimit, 0, 0, "limit "+key+" outside native bounds")
		}
	}
	return nil
}

func asInt(value any) (int, bool) {
	switch v := value.(type) {
	case int:
		return v, true
	case int64:
		return int(v), int64(int(v))==v
	case json.Number:
		n,err:=v.Int64();return int(n),err==nil&&int64(int(n))==n
	case float64:
		return int(v), float64(int(v)) == v
	default:
		return 0, false
	}
}

 // Check only unambiguous required shapes. Optional compatibility defaults and
 // full value/path/permission checks belong to the authoritative native runtime.
 func validateRequiredShapes(a map[string]any,typ string,index int)error{
  bad:=func(field,shape string)error{return newError(CodeSyntax,0,index+1,typ+"."+field+" must be "+shape)}
  for _,field:=range requiredFields(typ){
   v:=a[field]
   switch field{
   case "paths","patterns","symbols","argv":
    if !nonemptyStringArray(v,field=="argv"){return bad(field,"a non-empty array of strings")}
   case "select":
    arr,ok:=v.([]any);if !ok||len(arr)==0{return bad(field,"a non-empty array of SELECT expression objects")}
    for _,item:=range arr{
     entry,ok:=item.(map[string]any);if !ok{return bad(field,"a non-empty array of SELECT expression objects")}
     if _,ok:=entry["expr"].(map[string]any);!ok{return bad(field,"an array of objects with expr object")}
    }
   case "from":
    if _,ok:=v.(map[string]any);!ok{return bad(field,"a structured table/subquery object")}
   case "start_line","end_line":
    n,ok:=asInt(v);if !ok||n<1{return bad(field,"a positive integer")}
   default:
    s,ok:=v.(string)
    if !ok||s==""||(field!="query"&&strings.TrimSpace(s)==""){return bad(field,"a non-empty string")}
   }
  }
  if typ=="range"{start,_:=asInt(a["start_line"]);end,_:=asInt(a["end_line"]);if end<start{return bad("end_line","greater than or equal to start_line")}}
  // Paths on optional native scopes, when present, are always nonempty arrays.
  if v,ok:=a["paths"];ok&&!nonemptyStringArray(v,false){return bad("paths","a non-empty array of project-relative strings")}
  return nil
 }
 func nonemptyStringArray(v any,argv bool)bool{
  valid:=func(s string)bool{if argv{return s!=""};return strings.TrimSpace(s)!=""}
  switch items:=v.(type){
  case []string:
   if len(items)==0{return false};for _,s:=range items{if !valid(s){return false}};return true
  case []any:
   if len(items)==0{return false};for _,item:=range items{s,ok:=item.(string);if !ok||!valid(s){return false}};return true
  }
  return false
 }
 // Mirror native Git operation shapes, not Git execution or ref validity.
 // Legacy sections remain native-owned; guarded switch still needs all existing
 // native approval and clean-worktree checks. No inferred refs or branch.
 func validateGitShape(a map[string]any,index int)error{
  bad:=func(message string)error{return newError(CodeSyntax,0,index+1,message+"; use ext with native git operations objects")}
  v:=a["operations"]
  if v==nil{
   if a["sections"]!=nil{return nil}
   return bad("git.operations must be a non-empty array")
  }
  var ops []map[string]any
  switch arr:=v.(type){
  case []map[string]any:ops=arr
  case []any:
   for _,item:=range arr{m,ok:=item.(map[string]any);if !ok{return bad("git.operations must contain objects")};ops=append(ops,m)}
  default:return bad("git.operations must be an array")
  }
  if len(ops)==0{return bad("git.operations must be a non-empty array")}
  allowed:=map[string][]string{
   "status":{},"current_branch":{},"branches":{},"tags":{},"remote_branches":{},
   "rev_parse":{"ref"},"ls_files":{"paths"},"merge_base":{"from","to"},
   "log":{"ref","max_entries","paths"},"show":{"ref","paths"},
   "diff_worktree":{"paths","stat_only"},"diff_staged":{"paths","stat_only"},
   "diff_refs":{"from","to","paths","stat_only"},"diff_ref_worktree":{"ref","paths","stat_only"},
   "switch":{"branch"},
  }
  required:=map[string][]string{"show":{"ref"},"diff_refs":{"from","to"},"diff_ref_worktree":{"ref"},"switch":{"branch"},"merge_base":{"from","to"}}
  for j,m:=range ops{
   label:=fmt.Sprintf("git.operations[%d]",j+1)
   raw,ok:=m["op"].(string);if !ok{return bad(label+".op must be a string")}
   op:=strings.ToLower(strings.TrimSpace(raw))
   fields,ok:=allowed[op];if !ok{return bad(label+".op not allowlisted")}
   keys:=map[string]bool{"op":true};for _,k:=range fields{keys[k]=true}
   for k:=range m{if !keys[k]{return bad(label+" contains unsupported field for operation "+op)}}
   for _,k:=range required[op]{s,ok:=m[k].(string);if !ok||strings.TrimSpace(s)==""{return bad(label+"."+k+" required for "+op)}}
   if v,ok:=m["stat_only"];ok{if _,valid:=v.(bool);!valid{return bad(label+".stat_only must be boolean")}}
   if v,ok:=m["max_entries"];ok{n,valid:=asInt(v);if !valid||n<1||n>500{return bad(label+".max_entries must be integer 1..500")}}
   if v,ok:=m["ref"];ok{s,valid:=v.(string);if !valid||strings.TrimSpace(s)==""{return bad(label+".ref must be a non-empty string")}}
  }
  return nil
 }

 // These checks mirror stable native shape rules, without copying command
 // authorization, path admission, backend runtime state or schema defaults.
 func validateOptionalShapes(a map[string]any,typ string,index int)error{
  bad:=func(field,shape string)error{return newError(CodeSyntax,0,index+1,typ+"."+field+" must be "+shape)}
  for _,field:=range []string{"id","title"}{
   if v,ok:=a[field];ok&&v!=nil{if _,valid:=v.(string);!valid{return bad(field,"a string")}}
  }
  switch typ{
  case "search","search_files","content","research","references":
   for _,field:=range []string{"regex","respect_gitignore","follow_symlinks","must_find","diagnose_on_zero","fallback_search","verify_nonzero_with_fallback","report_coverage","report_skipped_dirs","module_discovery"}{
    if v,ok:=a[field];ok{if _,valid:=v.(bool);!valid{return bad(field,"boolean")}}
   }
   scope,hasScope:=a["source_scope"]
   if hasScope&&scope!=nil&&scope!="filesystem"&&scope!="git_tracked"{return bad("source_scope","filesystem or git_tracked")}
   if v,ok:=a["backend"];ok&&v!="auto"&&v!="rg"&&v!="python"{return bad("backend","auto, rg or python")}
   if v,ok:=a["filesystem"];ok&&v!=nil{
    fs,valid:=v.(bool);if !valid{return bad("filesystem","boolean")}
    if scope!=nil&&((fs&&scope!="filesystem")||(!fs&&scope!="git_tracked")){return newError(CodeSyntax,0,index+1,typ+".filesystem conflicts with source_scope")}
   }
   for _,field:=range []string{"anchor_paths","expected_files"}{
    if v,ok:=a[field];ok&&!stringArrayAllowEmpty(v){return bad(field,"an array of project-relative strings")}
   }
  case "file","range":
   for _,field:=range []string{"start_line","end_line"}{
    if v:=a[field];v!=nil{n,ok:=asInt(v);if !ok||n<1{return bad(field,"a positive integer")}}
   }
   if start,ok:=asInt(a["start_line"]);ok{if end,valid:=asInt(a["end_line"]);valid&&end<start{return bad("end_line","greater than or equal to start_line")}}
  case "directory":
   for _,field:=range []string{"include","exclude"}{
    if v:=a[field];v!=nil&&!stringArrayAllowEmpty(v){return bad(field,"an array of non-empty glob strings")}
   }
  case "decompile","ida","ghidra":
   source:=a["path"];if v,ok:=a["source"];ok{source=v}
   if s,ok:=source.(string);!ok||strings.TrimSpace(s)==""{return bad("source","a non-empty project-relative path (source or path)")}
   name:=a["symbol"];if v,ok:=a["name"];ok{name=v}
   address:=a["address"]
   if address==nil&&name==nil{return newError(CodeSyntax,0,index+1,typ+" requires address or name/symbol")}
   if name!=nil{if s,ok:=name.(string);!ok||strings.TrimSpace(s)==""{return bad("name/symbol","a non-empty string")}}
   if address!=nil{if _,ok:=address.(string);!ok&&!isAddressInteger(address){return bad("address","a hexadecimal string or integer")}}
   if v,ok:=a["match"];ok&&v!="exact"&&v!="contains"&&v!="regex"{return bad("match","exact, contains or regex")}
   for _,field:=range []string{"case_sensitive","include_references","references"}{
    if v,ok:=a[field];ok{if _,valid:=v.(bool);!valid{return bad(field,"boolean")}}
   }
  case "command":
   argvCount:=0
   switch argv:=a["argv"].(type){
   case []string:argvCount=len(argv);for _,arg:=range argv{if utf8.RuneCountInString(arg)>512{return bad("argv","1..24 literal tokens, each at most 512 characters")}}
   case []any:argvCount=len(argv);for _,arg:=range argv{if s,ok:=arg.(string);!ok||utf8.RuneCountInString(s)>512{return bad("argv","1..24 literal tokens, each at most 512 characters")}}
   }
   if argvCount>24{return bad("argv","1..24 bounded literal tokens")}
   mode:=a["execution"]
   if v,ok:=a["execution"];ok&&v!="read"&&v!="run"&&v!="script"{return bad("execution","read, run or script")}
   maxTimeout:=120;if mode=="run"||mode=="script"{maxTimeout=1800}
   for _,bound:=range []struct{field string;lo,hi int}{{"timeout_seconds",1,maxTimeout},{"tail_lines",1,10000},{"max_output_bytes",1024,65536}}{
    if v,ok:=a[bound.field];ok{n,valid:=asInt(v);if !valid||n<bound.lo||n>bound.hi{return bad(bound.field,fmt.Sprintf("an integer %d..%d",bound.lo,bound.hi))}}
   }
   if v,ok:=a["grep"];ok{s,valid:=v.(string);if !valid||s==""||utf8.RuneCountInString(s)>512||strings.ContainsAny(s,"\r\n\x00"){return bad("grep","a non-empty single-line literal of at most 512 characters")}}
  }
  return nil
 }
 func stringArrayAllowEmpty(v any)bool{
  switch items:=v.(type){case []string:if len(items)==0{return true};case []any:if len(items)==0{return true}}
  return nonemptyStringArray(v,false)
 }

// Addresses are not machine-sized limits; do not narrow a native uint64
// address or round it through float64. Native decompile validates its range.
func isAddressInteger(value any)bool{
 if n,ok:=value.(json.Number);ok{
  raw:=strings.TrimPrefix(n.String(),"-");if raw==""{return false}
  for _,r:=range raw{if r<'0'||r>'9'{return false}}
  return true
 }
 _,ok:=asInt(value);return ok
}
