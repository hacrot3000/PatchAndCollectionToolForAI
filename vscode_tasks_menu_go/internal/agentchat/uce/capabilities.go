package uce

import (
	"fmt"
	"regexp/syntax"
	"sort"
	"strings"
)

// Capabilities is the versioned, compact catalog advertised with prompts.
// Only engines that are actually registered may be advertised as supported.
type Capabilities struct {
	Version       string              `json:"version"`
	Ops           []string            `json:"ops"`
	Languages     map[string][]string `json:"languages"`
	RegexDialect  string              `json:"regex_dialect"`
	MaxPayload    int                 `json:"max_payload"`
	MaxOperations int                 `json:"max_operations"`
	Command       bool                `json:"command"`
	Revision      bool                `json:"revision"`
}

func DefaultCapabilities() Capabilities {
	return Capabilities{
		Version:       ContractVersion,
		Ops:           []string{"@", "s", "r", "i", "a", "d", "c", "w", "rm", "cp", "mv", "body", "cut", "paste", "keep", "compose", "use", "sr", "srx", "rev", "drop", "set", "add", "run"},
		Languages:     verifiedBlockCapabilities(),
		RegexDialect:  "RE2",
		MaxPayload:    MaxPayloadBytes,
		MaxOperations: MaxOperations,
		Command:       true,
		Revision:      true,
	}
}

// BlockGuidance is shared by provider policy and tool schema.
const BlockGuidance = "Block shorthand: r/d/i/a F1:42:block uses a verified Go or root ATX Markdown opener; body F1:42:block replaces only an existing whole-line Go body with + content. cp/mv/cut/use reuse F:line:block; cp/mv/paste destinations use F:after:line:block or F:before:line:block. Unseen, ambiguous, shared/single-line or unsupported (including Nim) anchors require explicit numeric F ranges; no guessed relocation."

// ValidateRegex pins the dialect and rejects unbounded/dangerous patterns
// before any bulk operation is compiled.
func ValidateRegex(pattern string) error {
	if pattern == "" || len(pattern) > 4096 || strings.ContainsRune(pattern, 0) {
		return newError(CodeLimit, 0, "srx", "invalid regex size")
	}
	re, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil {
		return newError(CodeSyntax, 0, "srx", "invalid RE2 pattern")
	}
	if re.Op == syntax.OpEmptyMatch {
		return newError(CodeSyntax, 0, "srx", "empty regex match is not allowed")
	}
	return nil
}

// CompactCatalog is safe to include in prompts/context without repeating
// full manifests or docs.
func CompactCatalog(c Capabilities) string {
	ops := append([]string(nil), c.Ops...)
	sort.Strings(ops)
	langs := make([]string, 0, len(c.Languages))
	for lang, features := range c.Languages {
		langs = append(langs, lang+":"+strings.Join(features, ","))
	}
	sort.Strings(langs)
	return fmt.Sprintf("UCE %s ops=%s regex=%s lang=%s command=%t revision=%t; COLLECT FIRST: run only eligible non-COLLECT commands", c.Version, strings.Join(ops, ","), c.RegexDialect, strings.Join(langs, ";"), c.Command, c.Revision)
}

// Only the implemented Go AST and strict Markdown subset are advertised.
// Native symbol handles are verified separately by the existing COLLECT
// pipeline. No Tree-sitter or Nim capability is inferred from upstream.
func verifiedBlockCapabilities()map[string][]string{
 out:=map[string][]string{}
 if verifiedBlockLanguage("source.go")=="go"{out["go"]=[]string{"symbol","block","body"}}
 if verifiedBlockLanguage("source.md")=="markdown"{out["markdown"]=[]string{"atx_block"}}
 return out
}
