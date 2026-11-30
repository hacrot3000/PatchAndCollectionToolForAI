package ucc

import (
	"strconv"
	"strings"
)

func splitCommand(line string, lineNo int) ([]string, []bool, error) {
	var tokens []string
	var quoted []bool
	rest := line
	for len(rest) > 0 {
		rest = strings.TrimLeft(rest, " \t")
		if rest == "" {
			break
		}
		if rest[0] == '"' {
			end := strings.Index(rest[1:], `"`)
			if end < 0 {
				return nil, nil, newError(CodeSyntax, lineNo, 0, "unclosed quoted token")
			}
			tokens = append(tokens, rest[1:1+end])
			quoted = append(quoted, true)
			rest = rest[2+end:]
			continue
		}
		i := 0
		for i < len(rest) && rest[i] != ' ' && rest[i] != '\t' {
			i++
		}
		tokens = append(tokens, rest[:i])
		quoted = append(quoted, false)
		rest = rest[i:]
	}
	if len(tokens) == 0 {
		return nil, nil, newError(CodeSyntax, lineNo, 0, "empty command")
	}
	return tokens, quoted, nil
}

func parseOptions(tokens []string, quoted []bool, start int) (map[string]any, map[string]bool, int, error) {
	flags := map[string]bool{}
	opts := map[string]any{}
	i := start
	for i < len(tokens) {
		tok := tokens[i]
		if quoted[i] {
			break
		}
		if !strings.Contains(tok, "=") {
			switch tok {
			case "coverage", "must", "collect", "report_coverage", "must_find", "respect_gitignore", "follow_symlinks":
				flags[tok] = true
				i++
				continue
			}
			break
		}
		parts := strings.SplitN(tok, "=", 2)
		key, val := parts[0], parts[1]
		switch key {
		case "ctx", "context_lines", "max", "max_matches", "max_entries", "depth", "lines", "timeout", "bytes", "max_search_file_bytes":
			n, err := strconv.ParseInt(val, 10, 64)
			if err != nil || n < 0 {
				return nil, nil, 0, newError(CodeSyntax, 0, 0, "invalid integer option "+key)
			}
			opts[key] = n
		default:
			opts[key] = val
		}
		i++
	}
	return opts, flags, i, nil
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
	switch tok {
	case "coverage", "must", "collect", "report_coverage", "must_find", "respect_gitignore", "follow_symlinks":
		return true
	default:
		return false
	}
}
