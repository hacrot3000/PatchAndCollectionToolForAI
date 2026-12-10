package ucc

import (
	"encoding/json"
	"fmt"
	"strings"
)

// PathResolver maps a model-facing D<id>/<relative> expression to one exact
// verified project-relative path. It never reads the filesystem; the caller
// supplies the scoped UCM store backed by verified native evidence.
type PathResolver func(expr string) (string, error)

var pathFields = map[string]bool{
	"path": true, "paths": true, "anchor_paths": true, "expected_files": true,
}

type ResolveOptions struct {
	Dir     PathResolver
	Current PathResolver
}

// ResolveActionPaths replaces D handles and explicit current:F locators inside
// compiled native action paths. Non-handle paths are preserved byte-for-byte.
func ResolveActionPaths(compiled []byte, resolve PathResolver) ([]byte, error) {
	return ResolveActionPathsWithOptions(compiled, ResolveOptions{Dir: resolve})
}

// ResolveActionPathsWithOptions is the full UCM/UCE-backed resolver. Recall is
// never lowered to a current native file read.
func ResolveActionPathsWithOptions(compiled []byte, opts ResolveOptions) ([]byte, error) {
	if opts.Dir == nil && opts.Current == nil {
		return compiled, nil
	}
	resolve := func(expr string) (string, error) {
		if strings.HasPrefix(expr, "current:") {
			if opts.Current == nil {
				return "", fmt.Errorf("current F reference requires UCE registry")
			}
			return opts.Current(strings.TrimPrefix(expr, "current:"))
		}
		if opts.Dir == nil {
			return "", fmt.Errorf("D reference requires UCM registry")
		}
		return opts.Dir(expr)
	}
	var root map[string]any
	if err := parseInlineJSON(string(compiled), &root); err != nil {
		return nil, err
	}
	actions, ok := root["actions"].([]any)
	if !ok {
		return nil, fmt.Errorf("compiled UCC has no actions array")
	}
	for i, raw := range actions {
		action, ok := raw.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("compiled action %d is not an object", i)
		}
		if action["type"] != "database_select" {
			if err := resolveValue(action, resolve, i); err != nil { return nil, err }
		}
		actions[i] = action
	}
	root["actions"] = actions
	return json.Marshal(root)
}

func resolveValue(node any, resolve PathResolver, action int) error {
	switch v := node.(type) {
	case map[string]any:
		for key, value := range v {
			if pathFields[key] {
				replacement, err := resolveField(value, resolve, action)
				if err != nil {
					return err
				}
				v[key] = replacement
				continue
			}
			if err := resolveValue(value, resolve, action); err != nil {
				return err
			}
		}
	case []any:
		for i, value := range v {
			if err := resolveValue(value, resolve, action); err != nil {
				return err
			}
			v[i] = value
		}
	}
	return nil
}

func resolveField(value any, resolve PathResolver, action int) (any, error) {
	switch v := value.(type) {
	case string:
		return resolveExpr(v, resolve, action)
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			s, ok := item.(string)
			if !ok {
				return nil, newError(CodeBadRef, 0, action, "path field contains non-string")
			}
			resolved, err := resolveExpr(s, resolve, action)
			if err != nil {
				return nil, err
			}
			out[i] = resolved
		}
		return out, nil
	default:
		return value, nil
	}
}

func resolveExpr(expr string, resolve PathResolver, action int) (string, error) {
	isCurrent := strings.HasPrefix(expr, "current:")
	if !isCurrent && !directoryHandleExpr(expr) {
		return expr, nil
	}
	resolved, err := resolve(expr)
	if err != nil {
		return "", newError(CodeBadRef, 0, action, err.Error())
	}
	if resolved == "" || strings.HasPrefix(resolved, "/") || strings.Contains(resolved, "..") {
		return "", newError(CodeBadRef, 0, action, "resolver returned unsafe path")
	}
	return resolved, nil
}

// UCM publishes decimal IDs; persisted legacy handles use 16 lowercase hex
// digits. A normal directory such as Docs is not a handle. Explicit ./D1
// addresses the literal project path; actual D handles never fall back.
func directoryHandleExpr(expr string) bool {
 head, _, ok := strings.Cut(expr, "/")
 if !ok || len(head)<2 || head[0]!='D' {return false}
 id:=head[1:]
 decimal:=len(id)<=32
 hexID:=len(id)==16
 for _, c:=range id {
  if c<'0'||c>'9' {decimal=false}
  if !((c>='0'&&c<='9')||(c>='a'&&c<='f')){hexID=false}
 }
 return decimal||hexID
}
