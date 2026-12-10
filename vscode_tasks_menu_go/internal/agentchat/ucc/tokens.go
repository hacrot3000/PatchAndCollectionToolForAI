package ucc

import (
	"encoding/json"
	"strconv"
	"strings"
)

func splitCommand(line string, lineNo int) ([]string, []bool, error) {
	var tokens []string
	var quoted []bool
	commandMode, argvStarted := false, false
	appendToken := func(token string, literal bool) {
		if len(tokens)==0 {
			verb:=strings.ToLower(token)
			commandMode=verb=="cmd"||verb=="command"
		} else if commandMode&&!argvStarted {
			argvStarted=literal||(!strings.Contains(token,"=")&&!isOptionFlag(token))
		}
		tokens=append(tokens,token)
		quoted=append(quoted,literal)
	}
	rest := line
	for len(rest) > 0 {
		rest = strings.TrimLeft(rest, " \t")
		if rest == "" {
			break
		}
		// Whole quoted operands and known key="value" options use JSON
		// string syntax, never shell expansion or token concatenation.
		prefix := ""
		literal := rest[0] == '"'
		if !literal && !argvStarted {
			if eq := strings.IndexByte(rest, '='); eq > 0 && eq+1 < len(rest) &&
				rest[eq+1] == '"' && canonicalOption(rest[:eq]) != "" {
				prefix, rest = rest[:eq+1], rest[eq+1:]
			}
		}
		if literal || prefix != "" {
			end := 1
			for end < len(rest) && rest[end] != '"' {
				if rest[end] == '\\' { end++ }
				end++
			}
			if end >= len(rest) {
				return nil, nil, newError(CodeSyntax, lineNo, 0, "unclosed quoted token")
			}
			var value string
			if err := json.Unmarshal([]byte(rest[:end+1]), &value); err != nil || strings.ContainsAny(value, "\x00\r\n") {
				return nil, nil, newError(CodeSyntax, lineNo, 0, "invalid JSON-quoted token; use ext for exact native literals")
			}
			if end+1 < len(rest) && rest[end+1] != ' ' && rest[end+1] != '\t' {
				return nil, nil, newError(CodeSyntax, lineNo, 0, "quoted token requires whitespace separator")
			}
			appendToken(prefix+value, literal)
			rest = rest[end+1:]
			continue
		}
		i := 0
		for i < len(rest) && rest[i] != ' ' && rest[i] != '\t' {
			i++
		}
		if commandMode && argvStarted && strings.ContainsRune(rest[:i], '"') {
			return nil,nil,newError(CodeSyntax,lineNo,0,"quote the entire argv token as a JSON string; key=\"value\" is only an option before the executable, or use ext JSON for exact argv")
		}
		appendToken(rest[:i],false)
		rest = rest[i:]
	}
	if len(tokens) == 0 {
		return nil, nil, newError(CodeSyntax, lineNo, 0, "empty command")
	}
	return tokens, quoted, nil
}

// canonicalOptions maps short UCC spellings to authoritative native fields.
var canonicalOptions = map[string]string{
	"ctx": "context_lines", "context": "context_lines", "max": "max_matches",
	"entries": "max_entries", "depth": "max_depth", "lines": "lines",
	"timeout": "timeout_seconds", "bytes": "max_output_bytes", "tail": "tail_lines",
	"must": "must_find", "coverage": "report_coverage",
	"addr": "address", "callers": "max_callers", "callees": "max_callees", "hits": "max_occurrences",
}

var integerOptions = map[string]bool{
	"context_lines": true, "max_matches": true, "max_entries": true, "max_depth": true,
	"max_results": true, "lines": true, "timeout_seconds": true, "max_output_bytes": true, "tail_lines": true,
	"tree_depth": true, "max_callers": true, "max_callees": true, "max_occurrences": true,
	"max_blocks": true, "dependency_depth": true, "neighbors_before": true, "neighbors_after": true,
	"max_reference_hits": true, "reference_context_lines": true,
}

var booleanOptions = map[string]bool{
	"filesystem": true, "collect": true, "must": true, "coverage": true, "report_coverage": true,
	"must_find": true, "regex": true, "respect_gitignore": true, "follow_symlinks": true,
	"diagnose_on_zero": true, "fallback_search": true, "verify_nonzero_with_fallback": true,
	"report_skipped_dirs": true, "module_discovery": true, "case_sensitive": true,
	"include_references": true, "references": true, "include_callers": true, "include_callees": true,
	"include_dependencies": true, "distinct": true, "must_return_rows": true,
}

// parseOptions accepts only canonical/canonicalized allowlisted options and
// rejects duplicates, unknown names and invalid typed values before lowering.
func parseOptions(tokens []string, quoted []bool, start, line int) (map[string]any, map[string]bool, int, error) {
	flags := map[string]bool{}
	opts := map[string]any{}
	i := start
	for i < len(tokens) {
		tok := tokens[i]
		if quoted[i] {
			break
		}
		if !strings.Contains(tok, "=") {
			key, ok := canonicalFlag(tok)
			if !ok {
				break
			}
			if _, dup := opts[key]; dup || flags[key] {
				return nil, nil, 0, newError(CodeSyntax, line, 0, "duplicate option "+key)
			}
			flags[key] = true
			i++
			continue
		}
		parts := strings.SplitN(tok, "=", 2)
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return nil, nil, 0, newError(CodeSyntax, line, 0, "malformed key=value option")
		}
		key := canonicalOption(parts[0])
		if key == "" {
			return nil, nil, 0, newError(CodeUnsupported, line, 0, "unknown option "+parts[0])
		}
		if _, dup := opts[key]; dup || flags[key] {
			return nil, nil, 0, newError(CodeSyntax, line, 0, "duplicate option "+key)
		}
		value, err := parseOptionValue(key, parts[1])
		if err != nil {
			if ue, ok := err.(*UCError); ok {
				ue.Line = line
			}
			return nil, nil, 0, err
		}
		opts[key] = value
		i++
	}
	return opts, flags, i, nil
}

func canonicalOption(key string) string {
	if canonical, ok := canonicalOptions[key]; ok {
		return canonical
	}
	if integerOptions[key] || booleanOptions[key] || knownStringOption(key) {
		return key
	}
	return ""
}

func canonicalFlag(key string) (string, bool) {
	if canonical, ok := canonicalOptions[key]; ok && booleanOptions[canonical] {
		return canonical, true
	}
	if booleanOptions[key] {
		return key, true
	}
	return "", false
}

func knownStringOption(key string) bool {
	switch key {
	case "backend", "source_scope", "profile_name", "source", "format",
		"include", "exclude", "transport", "match", "reference_term", "name", "symbol", "address", "repo", "execution", "grep", "cwd":
		return true
	default:
		return false
	}
}

func parseOptionValue(key, raw string) (any, error) {
	// One glob per compact option; multi-glob arrays use native ext JSON.
	if key=="include"||key=="exclude"{return []string{raw},nil}
	if booleanOptions[key] {
		v, err := strconv.ParseBool(raw)
		if err != nil {
			return nil, newError(CodeSyntax, 0, 0, "option "+key+" requires boolean")
		}
		return v, nil
	}
	if integerOptions[key] {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 0 {
			return nil, newError(CodeSyntax, 0, 0, "option "+key+" requires nonnegative integer")
		}
		return n, nil
	}
	return raw, nil
}

func atoiLineRange(part string) (int, int, bool) {
	chunks := strings.Split(part, ":")
	if len(chunks) != 2 {
		return 0, 0, false
	}
	start, e1 := strconv.Atoi(chunks[0])
	end, e2 := strconv.Atoi(chunks[1])
	if e1 != nil || e2 != nil || start < 1 || end < start {
		return 0, 0, false
	}
	return start, end, true
}

func isOptionFlag(tok string) bool {
	_, ok := canonicalFlag(tok)
	return ok
}
