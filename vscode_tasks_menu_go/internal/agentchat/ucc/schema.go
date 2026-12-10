package ucc

import (
 "sort"
 "strings"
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
			return newError(CodeUnknown, i, i, "native action type "+typ+" is not in the installed schema")
		}
		allowed := make(map[string]bool, len(fields)+3)
		for _, key := range fields {
			allowed[key] = true
		}
		allowed["id"], allowed["title"], allowed["type"] = true, true, true
		for key := range action {
			if !allowed[key] {
				return newError(CodeUnsupported, i, i, "unsupported native field "+key+" for "+typ)
			}
		}
		if err := validateRequired(action, typ, i); err != nil {
			return err
		}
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
		"diff_staged", "diff_refs", "diff_ref_worktree", "switch":
		return true
	default:
		return false
	}
}

func validateRequired(action map[string]any, typ string, index int) error {
	for _, key := range requiredFields(typ) {
		value, ok := action[key]
		if !ok || value == nil || value == "" {
			return newError(CodeSyntax, 0, index, typ+" requires "+key)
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
	for _, key := range []string{"where", "joins", "group_by", "having", "order_by"} {
		if value, ok := action[key]; ok {
			if !isJSONStructure(value) {
				return newError(CodeSyntax, 0, index, key+" must be a structured AST object/array")
			}
		}
	}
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
		return int(v), true
	case float64:
		return int(v), float64(int(v)) == v
	default:
		return 0, false
	}
}
