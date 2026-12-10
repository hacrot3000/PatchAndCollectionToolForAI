package ucc

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
	"unicode"
)

type Program struct {
	Version string           `json:"version"`
	Actions []map[string]any `json:"actions"`
	Limits  map[string]any   `json:"limits,omitempty"`
	Digest  string           `json:"digest"`
}

func Parse(raw string) (*Program, error) {
	if raw == "" || len(raw) > MaxPayloadBytes || !utf8.ValidString(raw) || strings.ContainsRune(raw, 0) {
		return nil, newError(CodeLimit, 0, 0, "payload must be valid UTF-8 within limit")
	}
	aliases := map[string]string{}
	paths := []string{}
	actions := []map[string]any{}
	packOpen := false
	packType := "pack"
	pendingSearch := -1
	lines := strings.Split(raw, "\n")
	actionCount := 0

	resolvePath := func(p string, lineNo int) (string, error) {
		p = strings.TrimSpace(p)
		if p == "" {
			return "", newError(CodeSyntax, lineNo, 0, "empty path")
		}
		if len(p) > MaxPathBytes {
			return "", newError(CodeLimit, lineNo, 0, "path too long")
		}
		if strings.HasPrefix(p, "/") || strings.Contains(p, "..") || strings.Contains(p, "\\") {
			return "", newError(CodeSyntax, lineNo, 0, "path must be project-relative")
		}
		if len(p) >= 2 && p[1] == '/' {
			k := strings.ToUpper(string(p[0]))
			if base, ok := aliases[k]; ok {
				p = strings.TrimRight(base, "/") + "/" + strings.TrimPrefix(p[2:], "/")
			} else if p[0] >= 'A' && p[0] <= 'Z' {
				return "", newError(CodeBadRef, lineNo, 0, "unknown directory alias "+k+"; use ./ for a literal directory")
			}
		} else if len(p) == 1 {
			if base, ok := aliases[strings.ToUpper(p)]; ok {
				return base, nil
			}
		}
		return p, nil
	}

	flushPack := func(lineNo int) error {
		if !packOpen {
			return nil
		}
		if len(paths) == 0 {
			return newError(CodeSyntax, lineNo, actionCount, packType+" block has no paths")
		}
		actions = append(actions, map[string]any{"type": packType, "paths": append([]string(nil), paths...)})
		actionCount++
		paths = nil
		packOpen = false
		return nil
	}

	for i, rawLine := range lines {
		lineNo := i + 1
		line := strings.TrimSuffix(rawLine, "\r")
		trim := strings.TrimSpace(line)
		if trim == "" {
			continue
		}
		if pendingSearch >= 0 {
			query := strings.TrimSpace(line)
			if query == "" || len(query) > MaxQueryBytes {
				return nil, newError(CodeSyntax, lineNo, pendingSearch, "search query missing or too large")
			}
			act := actions[pendingSearch]
			act["query"] = query
			actions[pendingSearch] = act
			pendingSearch = -1
			continue
		}
		if packOpen {
			if trim == "end" {
				if err := flushPack(lineNo); err != nil {
					return nil, err
				}
				continue
			}
			// A block has one path per line. Preserve historical unquoted
			// paths with spaces; quoted paths use the same JSON grammar as read.
			pathToken := trim
			if strings.HasPrefix(trim, "\"") {
				items, _, err := splitCommand(trim, lineNo)
				if err != nil { return nil, err }
				if len(items)!=1 {return nil,newError(CodeSyntax,lineNo,0,"pack block requires one path per line")}
				pathToken=items[0]
			}
			p, err := resolvePath(pathToken, lineNo)
			if err != nil {
				return nil, err
			}
			paths = append(paths, p)
			if len(paths) > MaxPackPaths {
				return nil, newError(CodeLimit, lineNo, 0, "pack path limit exceeded")
			}
			continue
		}
		// Inline JSON belongs to the native AST decoder, not the token lexer.
		// Preserve escaped strings, whitespace and nested literals exactly.
		header := trim
		if i := strings.IndexAny(trim, " \t"); i >= 0 { header = trim[:i] }
		verb := strings.ToLower(header)
		var tokens []string
		var quoted []bool
		if verb=="db"||verb=="database_select"||verb=="graph"||verb=="ext" {
			tokens=[]string{header}
			if rest:=strings.TrimSpace(strings.TrimPrefix(trim,header));rest!=""{tokens=append(tokens,rest)}
		} else {
			var err error
			tokens,quoted,err=splitCommand(trim,lineNo)
			if err!=nil{return nil,err}
			verb=strings.ToLower(tokens[0])
		}
		switch verb {
		case "dir":
			if len(tokens) != 3 {
				return nil, newError(CodeSyntax, lineNo, 0, "dir requires alias and path")
			}
			alias := strings.ToUpper(tokens[1])
			if len(alias) != 1 || alias[0] < 'A' || alias[0] > 'Z' {
				return nil, newError(CodeSyntax, lineNo, 0, "directory alias must be one letter A-Z")
			}
			if _, exists := aliases[alias]; exists {
				return nil, newError(CodeSyntax, lineNo, 0, "duplicate directory alias")
			}
			base, err := resolvePath(tokens[2], lineNo)
			if err != nil {
				return nil, err
			}
			aliases[alias] = base
		case "pack", "zip":
			if err := flushPack(lineNo); err != nil {
				return nil, err
			}
			packType = verb
			packOpen = true
			if len(tokens) > 1 {
				for _, token := range tokens[1:] {
					p, err := resolvePath(token, lineNo)
					if err != nil {
						return nil, err
					}
					paths = append(paths, p)
					if len(paths) > MaxPackPaths {
						return nil, newError(CodeLimit, lineNo, actionCount, "too many pack paths")
					}
				}
				if err := flushPack(lineNo); err != nil {
					return nil, err
				}
			}
		case "end":
			return nil, newError(CodeSyntax, lineNo, 0, "end without open pack block")
		case "read", "file":
			if len(tokens)<2 || len(tokens)>4 {return nil,newError(CodeSyntax,lineNo,0,"read requires path and optional separate start:end; e.g. "+RangeReadExample)}
			if actionCount >= MaxActions {
				return nil, newError(CodeLimit, lineNo, 0, "action limit exceeded")
			}
			p, err := resolvePath(tokens[1], lineNo)
			if err != nil {
				return nil, err
			}
			act := map[string]any{"type": "file", "path": p}
			if len(tokens) >= 3 {
				if start, end, ok := atoiLineRange(tokens[2]); ok && len(tokens)==3 {
					act = map[string]any{"type": "range", "path": p, "start_line": start, "end_line": end}
				} else if len(tokens) >= 4 {
					start, e1 := strconv.Atoi(tokens[2])
					end, e2 := strconv.Atoi(tokens[3])
					if e1 != nil || e2 != nil || start < 1 || end < start {
						return nil, newError(CodeSyntax, lineNo, 0, "invalid read range; "+RangeReadGuidance)
					}
					act = map[string]any{"type": "range", "path": p, "start_line": start, "end_line": end}
				} else if len(tokens) != 2 {
					return nil, newError(CodeSyntax, lineNo, 0, "invalid read range; "+RangeReadGuidance)
				}
			}
			actions = append(actions, act)
			actionCount++
		case "ls", "tree", "overview", "head", "tail", "directory":
			if len(tokens) < 2 {
				return nil, newError(CodeSyntax, lineNo, 0, verb+" requires path")
			}
			p, err := resolvePath(tokens[1], lineNo)
			if err != nil {
				return nil, err
			}
			opts, flags, next, err := parseOptions(tokens, quoted, 2, lineNo)
			if err != nil {
				return nil, err
			}
			if next != len(tokens) {
				return nil, newError(CodeSyntax, lineNo, 0, verb+" unexpected trailing operand; use path then key=value options")
			}
			act := map[string]any{"type": verb, "path": p}
			for k, v := range opts {
				act[k] = v
			}
			for k, v := range flags {
				if v {
					act[k] = true
				}
			}
			if verb == "overview" {
				if v, ok := act["max_depth"]; ok {
					if _, exists := act["tree_depth"]; exists { return nil, newError(CodeSyntax, lineNo, 0, "duplicate overview depth") }
					act["tree_depth"] = v
					delete(act, "max_depth")
				}
			}
			if err := validateCompactAction(act, lineNo); err != nil {
				return nil, err
			}
			actions = append(actions, act)
			actionCount++
		case "find":
			if len(tokens) < 2 {
				return nil, newError(CodeSyntax, lineNo, 0, "find requires path")
			}
			p, err := resolvePath(tokens[1], lineNo)
			if err != nil {
				return nil, err
			}
			opts, flags, next, err := parseOptions(tokens, quoted, 2, lineNo)
			if err != nil {
				return nil, err
			}
			var patterns []string
			for j := next; j < len(tokens); j++ {
				patterns = append(patterns, tokens[j])
			}
			act := map[string]any{"type": "find", "paths": []string{p}}
			if len(patterns) > 0 {
				act["patterns"] = patterns
			}
			for k, v := range opts {
				if k == "max_matches" {
					if _, exists := opts["max_results"]; exists { return nil, newError(CodeSyntax, lineNo, 0, "duplicate find result limit") }
					act["max_results"] = v
				} else {
					act[k] = v
				}
			}
			for k, v := range flags {
				if v { act[k] = true }
			}
			if err := validateCompactAction(act, lineNo); err != nil {
				return nil, err
			}
			actions = append(actions, act)
			actionCount++
		case "search", "search-r", "search_files", "content":
			pathEnd := 1
			for pathEnd < len(tokens) {
				tok := tokens[pathEnd]
				if !quoted[pathEnd] && (strings.Contains(tok, "=") || isOptionFlag(tok)) {
					break
				}
				pathEnd++
			}
			var searchPaths []string
			for j := 1; j < pathEnd; j++ {
				p, perr := resolvePath(tokens[j], lineNo)
				if perr != nil {
					return nil, perr
				}
				searchPaths = append(searchPaths, p)
			}
			opts, flags, next, err := parseOptions(tokens, quoted, pathEnd, lineNo)
			if err != nil {
				return nil, err
			}
			if next != len(tokens) {
				return nil, newError(CodeSyntax, lineNo, 0, "search/research unexpected trailing operand; paths before options, query on next line")
			}
			if len(searchPaths) == 0 {
				return nil, newError(CodeSyntax, lineNo, 0, "search requires at least one path")
			}
			act := map[string]any{"type": "search", "paths": searchPaths}
			for k, v := range opts {
				switch k {
				case "ctx":
					act["context_lines"] = v
				case "max":
					act["max_matches"] = v
				case "coverage":
					act["report_coverage"] = v
				case "must":
					act["must_find"] = v
				default:
					act[k] = v
				}
			}
			for k, v := range flags {
				if !v { continue }
				switch k { case "coverage": k = "report_coverage"; case "must": k = "must_find" }
				if _, exists := act[k]; exists {
					return nil, newError(CodeSyntax, lineNo, 0, "duplicate search option "+k)
				}
				act[k] = true
			}
			if _, explicit := opts["regex"]; !explicit && (verb == "search-r" || flags["regex"]) {
				act["regex"] = true
			}
			if err := validateCompactActionPendingQuery(act, lineNo); err != nil {
				return nil, err
			}
			actions = append(actions, act)
			pendingSearch = len(actions) - 1
			actionCount++
		case "cmd", "command":
			opts, flags, next, err := parseOptions(tokens, quoted, 1, lineNo)
			if err != nil {
				return nil, err
			}
			if len(tokens) <= next {
				return nil, newError(CodeSyntax, lineNo, 0, "cmd requires argv tokens")
			}
			argv := make([]string, 0, len(tokens)-next)
			for j := next; j < len(tokens); j++ {
				arg := tokens[j]
				// A bare misplaced SSH routing option is ambiguous, not a
				// request to run locally. Never silently move or infer it.
				// Quoted literals (e.g. a grep pattern) remain argv.
				if !quoted[j] && (strings.HasPrefix(arg,"transport=") || strings.HasPrefix(arg,"profile_name=")) {
					return nil,newError(CodeSyntax,lineNo,0,"SSH transport/profile_name options must precede command argv; use ext JSON for exact literals")
				}
				// Remote argv belongs to the selected host, not local aliases.
				if opts["transport"] != "ssh" && !quoted[j] {
					if r, perr := resolvePath(arg, lineNo); perr == nil && strings.Contains(arg, "/") {
						arg = r
					}
				}
				argv = append(argv, arg)
			}
			act := map[string]any{"type": "command", "argv": argv}
			for k, v := range opts {
				act[k] = v
			}
			for k, v := range flags {
				if v { act[k] = true }
			}
			if err := validateCompactAction(act, lineNo); err != nil {
				return nil, err
			}
			actions = append(actions, act)
			actionCount++
		case "git":
			if len(tokens) < 2 {
				return nil, newError(CodeSyntax, lineNo, 0, "git requires operation")
			}
			ops := make([]map[string]any, 0, len(tokens)-1)
			for _, rawOp := range tokens[1:] {
				op := strings.ToLower(rawOp)
				if !allowedGitOperation(op) {
					return nil, newError(CodeUnsupported, lineNo, 0, "git operation "+rawOp+" is not read-only allowlisted")
				}
				ops = append(ops, map[string]any{"op": op})
			}
			actions = append(actions, map[string]any{"type": "git", "operations": ops})
			actionCount++
		case "db", "database_select":
			// Structured AST only: one inline JSON object or one JSON line.
			rest := strings.TrimSpace(strings.TrimPrefix(trim, tokens[0]))
			if rest == "" {
				return nil, newError(CodeSyntax, lineNo, 0, "db requires inline JSON AST")
			}
			var ast map[string]any
			if err := parseInlineJSON(rest, &ast); err != nil {
				return nil, newError(CodeSyntax, lineNo, 0, "invalid database_select AST: "+err.Error())
			}
			if ast["profile"] == nil || ast["select"] == nil || ast["from"] == nil {
				return nil, newError(CodeSyntax, lineNo, 0, "database_select requires profile, select and from")
			}
			if ast["sql"] != nil || ast["raw_sql"] != nil || ast["query"] != nil {
				return nil, newError(CodeUnsupported, lineNo, 0, "raw SQL is not accepted")
			}
			ast["type"] = "database_select"
			actions = append(actions, ast)
			actionCount++
		case "research":
			pathEnd := 1
			for pathEnd < len(tokens) {
				tok := tokens[pathEnd]
				if !quoted[pathEnd] && (strings.Contains(tok, "=") || isOptionFlag(tok)) {
					break
				}
				pathEnd++
			}
			var researchPaths []string
			for j := 1; j < pathEnd; j++ {
				p, perr := resolvePath(tokens[j], lineNo)
				if perr != nil {
					return nil, perr
				}
				researchPaths = append(researchPaths, p)
			}
			opts, flags, next, err := parseOptions(tokens, quoted, pathEnd, lineNo)
			if err != nil {
				return nil, err
			}
			if next != len(tokens) {
				return nil, newError(CodeSyntax, lineNo, 0, "search/research unexpected trailing operand; paths before options, query on next line")
			}
			act := map[string]any{"type": "research"}
			if len(researchPaths) > 0 {
				act["paths"] = researchPaths
			}
			for k, v := range opts {
				act[k] = v
			}
			for k, v := range flags {
				if v {
					act[k] = true
				}
			}
			if err := validateCompactActionPendingQuery(act, lineNo); err != nil {
				return nil, err
			}
			actions = append(actions, act)
			pendingSearch = len(actions) - 1
			actionCount++
		case "callgraph", "cg":
			if len(tokens) < 2 {
				return nil, newError(CodeSyntax, lineNo, 0, "callgraph requires symbol")
			}
			opts, flags, next, err := parseOptions(tokens, quoted, 2, lineNo)
			if err != nil {
				return nil, err
			}
			act := map[string]any{"type": "callgraph", "symbol": tokens[1]}
			var cgPaths []string
			for j := next; j < len(tokens); j++ {
				p, perr := resolvePath(tokens[j], lineNo)
				if perr != nil {
					return nil, perr
				}
				cgPaths = append(cgPaths, p)
			}
			if len(cgPaths) > 0 {
				act["paths"] = cgPaths
			}
			for k, v := range opts {
				act[k] = v
			}
			for k, v := range flags {
				if v { act[k] = true }
			}
			if err := validateCompactAction(act, lineNo); err != nil {
				return nil, err
			}
			actions = append(actions, act)
			actionCount++
		case "graph":
			rest := strings.TrimSpace(strings.TrimPrefix(trim, tokens[0]))
			if rest == "" {
				return nil, newError(CodeSyntax, lineNo, 0, "graph requires inline JSON AST")
			}
			var graph map[string]any
			if err := parseInlineJSON(rest, &graph); err != nil {return nil,newError(CodeSyntax,lineNo,0,"invalid symbol_graph AST: "+err.Error())}
			if graph==nil{return nil,newError(CodeSyntax,lineNo,0,"invalid symbol_graph AST: expected object")}
			graph["type"] = "symbol_graph"
			actions = append(actions, graph)
			actionCount++
		case "sym", "symbol":
			if len(tokens) < 3 {
				return nil, newError(CodeSyntax, lineNo, 0, "sym requires path and name")
			}
			p, err := resolvePath(tokens[1], lineNo)
			if err != nil {
				return nil, err
			}
			opts, flags, next, err := parseOptions(tokens, quoted, 3, lineNo)
			if err != nil {
				return nil, err
			}
			if next != len(tokens) || len(flags) != 0 {
				return nil, newError(CodeSyntax, lineNo, 0, "symbol unexpected trailing operand or flag; use sym path name then key=value options")
			}
			act := map[string]any{"type": "symbol", "path": p, "symbol": tokens[2]}
			for k, v := range opts {
				act[k] = v
			}
			if err := validateCompactAction(act, lineNo); err != nil {
				return nil, err
			}
			actions = append(actions, act)
			actionCount++
		case "refs", "references":
			if len(tokens) < 2 {
				return nil, newError(CodeSyntax, lineNo, 0, "refs requires symbol name")
			}
			opts, flags, next, err := parseOptions(tokens, quoted, 2, lineNo)
			if err != nil {
				return nil, err
			}
			act := map[string]any{"type": "references", "symbol": tokens[1]}
			var refPaths []string
			for j := next; j < len(tokens); j++ {
				p, perr := resolvePath(tokens[j], lineNo)
				if perr != nil {
					return nil, perr
				}
				refPaths = append(refPaths, p)
			}
			if len(refPaths) > 0 {
				act["paths"] = refPaths
			}
			for k, v := range opts {
				act[k] = v
			}
			for k, v := range flags {
				if v { act[k] = true }
			}
			if err := validateCompactAction(act, lineNo); err != nil {
				return nil, err
			}
			actions = append(actions, act)
			actionCount++
		case "deps", "dependencies":
			var depPaths []string
			for _, tok := range tokens[1:] {
				p, perr := resolvePath(tok, lineNo)
				if perr != nil {
					return nil, perr
				}
				depPaths = append(depPaths, p)
			}
			act:=map[string]any{"type":"dependencies"}
			if len(depPaths)>0{act["paths"]=depPaths}
			actions=append(actions,act)
			actionCount++
		case "current":
			if len(tokens) != 2 {
				return nil, newError(CodeSyntax, lineNo, 0, "current requires one F reference")
			}
			ref := strings.ToUpper(tokens[1])
			if len(ref) < 2 || ref[0] != 'F' {
				return nil, newError(CodeBadRef, lineNo, 0, "current requires an F reference")
			}
			actions = append(actions, map[string]any{"type": "file", "path": "current:" + ref})
			actionCount++
		case "recall":
			return nil, newError(CodeUnsupported, lineNo, 0, "recall must be a separate taskdeck_collect_workspace call with only c; use recall F1 1:40 or recall C1 path 1:40; never taskdeck_edit")
		case "ext":
			if len(tokens) < 2 {
				return nil, newError(CodeSyntax, lineNo, 0, "ext requires native action JSON")
			}
			rest := strings.TrimSpace(strings.TrimPrefix(trim, tokens[0]))
			var act map[string]any
			if err := parseInlineJSON(rest, &act); err != nil {return nil,newError(CodeSyntax,lineNo,0,"invalid ext native action: "+err.Error())}
			if act["type"]==nil{return nil,newError(CodeSyntax,lineNo,0,"invalid ext native action: requires type")}
			actions = append(actions, act)
			actionCount++
		case "dec", "decompile", "ida", "ghidra":
			if len(tokens) < 2 {
				return nil, newError(CodeSyntax, lineNo, 0, verb+" requires path")
			}
			p, err := resolvePath(tokens[1], lineNo)
			if err != nil {
				return nil, err
			}
			opts, flags, next, err := parseOptions(tokens, quoted, 2, lineNo)
			if err != nil {
				return nil, err
			}
			native := "decompile"
			if verb == "ida" {
				native = "ida"
			} else if verb == "ghidra" {
				native = "ghidra"
			}
			act := map[string]any{"type": native, "path": p}
			for k, v := range opts {
				act[k] = v
			}
			for k, v := range flags {
				if v { act[k] = true }
			}
			if len(tokens) > next+1 {
				return nil, newError(CodeSyntax, lineNo, 0, verb+" unexpected trailing operand; at most one name after options")
			}
			if len(tokens) > next {
				if _, exists := act["name"]; exists { return nil, newError(CodeSyntax, lineNo, 0, "duplicate decompile name") }
				act["name"] = tokens[next]
			}
			if err := validateCompactAction(act, lineNo); err != nil {
				return nil, err
			}
			actions = append(actions, act)
			actionCount++
		default:
			// Only a single file-like token may lower to a native file read.
			// No shell inference, directory expansion, or bypass of native preflight.
			if len(tokens)==1 && bareFilePath(tokens[0]) {
				path,err:=resolvePath(tokens[0],lineNo);if err!=nil{return nil,err}
				actions=append(actions,map[string]any{"type":"file","path":path});actionCount++
			} else {return nil,newError(CodeUnknown,lineNo,0,"unknown UCC verb; consult taskdeck_ai_manifest name=UCC for the intended action")}

		}
		_ = quoted
	}
	if pendingSearch >= 0 {
		return nil, newError(CodeSyntax, len(lines), pendingSearch+1, "search missing query line")
	}
	if packOpen {
		return nil, newError(CodeSyntax, len(lines), 0, "unclosed pack block")
	}
	if len(actions)>MaxActions{return nil,newError(CodeLimit,len(lines),0,"action limit exceeded")}
	if len(actions) == 0 {
		return nil, newError(CodeSyntax, 0, 0, "UCC program has no actions")
	}
	sum := sha256.Sum256([]byte(raw))
	return &Program{Version: ContractVersion, Actions: actions, Digest: hex.EncodeToString(sum[:])}, nil
}

func parseInlineJSON(raw string, out any) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fmt.Errorf("empty")
	}
	if err:=ValidateUniqueJSON(raw);err!=nil{return err}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber() // Preserve exact DB keys and numeric AST literals across lowering.
	if err := dec.Decode(out); err != nil { return err }
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF { return fmt.Errorf("expected exactly one JSON value") }
	return nil
}

// Deliberately conservative shorthand: a relative file with an explicit
// extension, no hidden/traversal segments, control or command punctuation.
// Paths with spaces can use the explicit read verb and quoted operand.
func bareFilePath(path string) bool {
 if path==""||len(path)>MaxPathBytes||strings.HasPrefix(path,"/")||strings.Contains(path,".."){return false}
 parts:=strings.Split(path,"/")
 for _,part:=range parts{
  if part==""||strings.HasPrefix(part,"."){return false}
  for _,r:=range part{if !unicode.IsLetter(r)&&!unicode.IsDigit(r)&&r!='_'&&r!='-'&&r!='.'{return false}}
 }
 last:=parts[len(parts)-1]
 i:=strings.LastIndexByte(last,'.')
 return i>0&&i<len(last)-1
}

 // ValidateUniqueJSON rejects duplicate object keys before decoding can erase
 // them. It does not validate a native action, grant authority, or rewrite
 // the input. Bound recursion and expose no model-controlled key/value text.
 func ValidateUniqueJSON(raw string) error {
  d:=json.NewDecoder(strings.NewReader(raw))
  d.UseNumber()
  if err:=scanUniqueJSON(d,0);err!=nil{return err}
  if _,err:=d.Token();err!=io.EOF{return fmt.Errorf("expected exactly one JSON value")}
  return nil
 }
 func scanUniqueJSON(d *json.Decoder, depth int) error {
  if depth>64{return fmt.Errorf("JSON nesting limit exceeded")}
  tok,err:=d.Token();if err!=nil{return fmt.Errorf("invalid JSON")}
  switch tok {
  case json.Delim('{'):
   seen:=map[string]bool{}
   for d.More(){
    key,err:=d.Token();s,ok:=key.(string)
    if err!=nil||!ok{return fmt.Errorf("invalid JSON object key")}
    if seen[s]{return fmt.Errorf("duplicate JSON key; keep exactly one value per field")}
    seen[s]=true
    if err:=scanUniqueJSON(d,depth+1);err!=nil{return err}
   }
   end,err:=d.Token();if err!=nil||end!=json.Delim('}') {return fmt.Errorf("invalid JSON object")}
  case json.Delim('['):
   for d.More(){if err:=scanUniqueJSON(d,depth+1);err!=nil{return err}}
   end,err:=d.Token();if err!=nil||end!=json.Delim(']'){return fmt.Errorf("invalid JSON array")}
  default:
   if _,ok:=tok.(json.Delim);ok{return fmt.Errorf("invalid JSON delimiter")}
  }
  return nil
 }
