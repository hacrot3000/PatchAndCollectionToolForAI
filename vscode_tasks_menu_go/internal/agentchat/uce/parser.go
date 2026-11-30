package uce

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Parse accepts a complete UCE envelope. It never reads the workspace and
// never mutates anything. Unknown opcodes, extra tokens and trailing content
// are rejected before any reference resolution.
func Parse(raw string) (*Proposal, error) {
	if raw == "" || len(raw) > MaxPayloadBytes || !utf8.ValidString(raw) || strings.ContainsRune(raw, 0) {
		return nil, newError(CodeLimit, 0, "", "payload must be valid UTF-8 within the configured limit")
	}
	lines := strings.Split(raw, "\n")
	p := &Proposal{Version: ContractVersion, Original: raw}
	var current *Operation
	var selectRef Ref
	var selectSpan Span
	var nested *Operation
	opCount := 0
	contentLines := 0
	contentBytes := 0

	finishContent := func() error {
		if current == nil {
			return nil
		}
		current.Content = strings.Join(current.Strings, "\n")
		current.Strings = nil
		current = nil
		return nil
	}

	for i, rawLine := range lines {
		lineNo := i + 1
		line := strings.TrimSuffix(rawLine, "\r")
		if line == "" {
			continue
		}
		if line[0] == '+' {
			if current == nil {
				return nil, newError(CodeSyntax, lineNo, "", "content block has no owning operation")
			}
			contentLines++
			if contentLines > MaxContentLines {
				return nil, newError(CodeLimit, lineNo, string(current.Kind), "content line limit exceeded")
			}
			content := line[1:]
			contentBytes += len(content) + 1
			if contentBytes > MaxContentBytes {
				return nil, newError(CodeLimit, lineNo, string(current.Kind), "content byte limit exceeded")
			}
			current.Strings = append(current.Strings, content)
			continue
		}
		if line[0] == ' ' || line[0] == '\t' {
			return nil, newError(CodeSyntax, lineNo, "", "operation must start at column 1")
		}
		if err := finishContent(); err != nil {
			return nil, err
		}
		tokens, quoted, err := splitCommand(line, lineNo)
		if err != nil {
			return nil, err
		}
		if len(tokens) == 0 {
			continue
		}
		if tokens[0] == "@" || strings.HasPrefix(tokens[0], "@F") || strings.HasPrefix(tokens[0], "@H") {
			if len(tokens[0]) > 1 && !quoted[0] {
				tokens = append([]string{"@", tokens[0][1:]}, tokens[1:]...)
				quoted = append([]bool{false}, quoted[1:]...)
			}
		}
		kind := OpKind(tokens[0])
		if isTerminator(kind) {
			if nested == nil {
				return nil, newError(CodeSyntax, lineNo, tokens[0], "end without set/add block")
			}
			if len(tokens) != 1 {
				return nil, newError(CodeSyntax, lineNo, tokens[0], "end takes no arguments")
			}
			nested = nil
			continue
		}
		opCount++
		if opCount > MaxOperations {
			return nil, newError(CodeLimit, lineNo, tokens[0], "operation limit exceeded")
		}
		op := Operation{ID: "OP" + strconv.Itoa(opCount), Kind: kind, Line: lineNo}
		if nested != nil {
			op.ID = nested.ID + "." + strconv.Itoa(len(nested.Ops)+1)
		}
		if err := parseCommand(&op, tokens, quoted, &selectRef, &selectSpan, lineNo); err != nil {
			return nil, err
		}
		if contentCapable(kind) {
			current = &op
		}
		if nested != nil {
			nested.Ops = append(nested.Ops, op)
		} else if kind == OpRev {
			ref, ok := parseRef(op.Strings[0])
			if !ok || ref.Kind != RefProposal {
				return nil, newError(CodeBadReference, lineNo, tokens[0], "rev requires a P reference")
			}
			p.Revision = &ref
		} else if kind == OpRun {
			p.Command = &op
		} else if kind != OpSelect {
			p.Ops = append(p.Ops, op)
		}
		if kind == OpSet || kind == OpAdd {
			if nested != nil {
				return nil, newError(CodeSyntax, lineNo, tokens[0], "nested set/add is not allowed")
			}
			nested = &op
			p.Ops = append(p.Ops, op)
		}
	}
	if err := finishContent(); err != nil {
		return nil, err
	}
	if nested != nil {
		return nil, newError(CodeSyntax, nested.Line, string(nested.Kind), "unterminated set/add block")
	}
	if len(p.Ops) == 0 && p.Command == nil && p.Revision == nil {
		return nil, newError(CodeSyntax, 0, "", "empty UCE proposal")
	}
	return p, nil
}

func isTerminator(k OpKind) bool { return k == OpEnd }

func contentCapable(k OpKind) bool {
	switch k {
	case OpReplace, OpInsert, OpAfter, OpCreate, OpWrite, OpCompose,
		OpSet, OpAdd, OpWrap, OpIndent, OpComment, OpUncomment, OpBody:
		return true
	}
	return false
}

// Digest binds the exact original model bytes. Canonical serialization gives
// a separate digest for normalized intent, so retries can be detected even
// when whitespace differs.
func Digest(p *Proposal) (string, error) {
	b, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

// Serialize produces the canonical, deterministic representation persisted
// with the proposal. It is never sent to a provider as executable source.
func Serialize(p *Proposal) (string, error) {
	b, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func splitCommand(line string, lineNo int) ([]string, []bool, error) {
	var tokens []string
	var quoted []bool
	i := 0
	for i < len(line) {
		if line[i] == ' ' {
			i++
			continue
		}
		if i > 0 && line[i-1] != ' ' {
			return nil, nil, newError(CodeSyntax, lineNo, "", "tokens must be separated by one space")
		}
		if line[i] == '"' {
			start := i
			i++
			escaped := false
			for i < len(line) {
				switch {
				case escaped:
					escaped = false
				case line[i] == '\\':
					escaped = true
				case line[i] == '"':
					i++
					goto doneQuoted
				}
				i++
			}
			return nil, nil, newError(CodeSyntax, lineNo, "", "unterminated quoted string")
		doneQuoted:
			tok := line[start:i]
			var value string
			if err := json.Unmarshal([]byte(tok), &value); err != nil || !utf8.ValidString(value) || strings.ContainsRune(value, 0) {
				return nil, nil, newError(CodeSyntax, lineNo, "", "invalid JSON quoted string")
			}
			if len(value) > MaxStringBytes {
				return nil, nil, newError(CodeLimit, lineNo, "", "quoted string too large")
			}
			tokens = append(tokens, value)
			quoted = append(quoted, true)
			continue
		}
		start := i
		for i < len(line) && line[i] != ' ' {
			i++
		}
		tok := line[start:i]
		for j := 0; j < len(tok); j++ {
			if tok[j] == '"' {
				return nil, nil, newError(CodeSyntax, lineNo, "", "quotes must enclose a complete JSON string")
			}
		}
		tokens = append(tokens, tok)
		quoted = append(quoted, false)
	}
	return tokens, quoted, nil
}

func needArgs(tokens []string, min, max int, lineNo int, op string) error {
	if len(tokens)-1 < min || len(tokens)-1 > max {
		return newError(CodeSyntax, lineNo, op, "wrong argument count")
	}
	return nil
}

func requireQuoted(q []bool, index int, lineNo int, op string) error {
	if index >= len(q) || !q[index] {
		return newError(CodeSyntax, lineNo, op, "argument must be a quoted JSON string")
	}
	return nil
}

func parseCommand(op *Operation, tokens []string, quoted []bool, selected *Ref, selectedSpan *Span, lineNo int) error {
	args := tokens[1:]
	q := quoted[1:]
	switch op.Kind {
	case OpSelect:
		if err := needArgs(tokens, 1, 2, lineNo, "@"); err != nil {
			return err
		}
		ref, span, whole, err := parseTargetToken(args[0], lineNo)
		if err != nil || (ref.Kind != RefFile && ref.Kind != RefHandle) {
			return newError(CodeBadReference, lineNo, "@", "selection requires an F or H reference")
		}
		if len(args) == 2 {
			s, err := parseSpanToken(args[1], lineNo)
			if err != nil {
				return err
			}
			span, whole = s, false
		}
		*selected, *selectedSpan = ref, span
		op.Refs = []Ref{ref}
		op.Target = &Target{Ref: ref, Span: span, Whole: whole}
	case OpReplace, OpInsert, OpAfter, OpDelete:
		if err := needArgs(tokens, 1, 2, lineNo, string(op.Kind)); err != nil {
			return err
		}
		ref := *selected
		if ref.ID == "" {
			return newError(CodeBadReference, lineNo, string(op.Kind), "no active @F/@H selection")
		}
		span, whole := *selectedSpan, selectedSpan.Start == 0
		if len(args) == 1 && args[0] != "d" {
			refArg, s, w, err := parseTargetToken(args[0], lineNo)
			if err == nil && (refArg.Kind == RefFile || refArg.Kind == RefHandle) {
				ref, span, whole = refArg, s, w
			} else {
				var err2 error
				span, whole, err2 = parseSpanTokenWithWhole(args[0], lineNo)
				if err2 != nil {
					return newError(CodeSyntax, lineNo, string(op.Kind), "invalid line range")
				}
			}
		}
		if op.Kind == OpDelete && len(args) == 1 {
			if r, s, w, err := parseTargetToken(args[0], lineNo); err == nil {
				ref, span, whole = r, s, w
			}
		}
		if whole && op.Kind != OpDelete {
			return newError(CodeScope, lineNo, string(op.Kind), "whole-file target requires w or delete")
		}
		op.Target = &Target{Ref: ref, Span: span, Whole: whole}
		op.Refs = []Ref{ref}
	case OpSubstitute:
		if err := needArgs(tokens, 3, 3, lineNo, "s"); err != nil {
			return err
		}
		span, whole, err := parseSpanTokenWithWhole(args[0], lineNo)
		if err != nil || whole {
			return newError(CodeSyntax, lineNo, "s", "s requires a line range")
		}
		if err := requireQuoted(q, 1, lineNo, "s"); err != nil {
			return err
		}
		if err := requireQuoted(q, 2, lineNo, "s"); err != nil {
			return err
		}
		if *selected == (Ref{}) {
			return newError(CodeBadReference, lineNo, "s", "no active @F/@H selection")
		}
		op.Target = &Target{Ref: *selected, Span: span}
		op.Strings = []string{args[1], args[2]}
		op.Refs = []Ref{*selected}
	case OpCreate:
		if err := needArgs(tokens, 1, 1, lineNo, "c"); err != nil {
			return err
		}
		if err := requireQuoted(q, 0, lineNo, "c"); err != nil {
			return err
		}
		path, pathErr := validateRelativePath(args[0], lineNo)
		if pathErr != nil {
			return pathErr
		}
		op.Path = path
	case OpWrite, OpRemove:
		if err := needArgs(tokens, 1, 1, lineNo, string(op.Kind)); err != nil {
			return err
		}
		ref, span, whole, err := parseTargetToken(args[0], lineNo)
		if err != nil || (ref.Kind != RefFile && ref.Kind != RefHandle) || !whole {
			return newError(CodeBadReference, lineNo, string(op.Kind), "requires a whole F/H reference")
		}
		op.Target = &Target{Ref: ref, Span: span, Whole: true}
		op.Refs = []Ref{ref}
	case OpCopy, OpMove:
		if err := needArgs(tokens, 2, 2, lineNo, string(op.Kind)); err != nil {
			return err
		}
		srcRef, srcSpan, srcWhole, err := parseTargetToken(args[0], lineNo)
		if err != nil {
			return newError(CodeBadReference, lineNo, string(op.Kind), "invalid source reference")
		}
		op.Refs = []Ref{srcRef}
		if q[1] {
			if op.Path, err = validateRelativePath(args[1], lineNo); err != nil {
				return err
			}
			op.Target = &Target{Ref: srcRef, Span: srcSpan, Whole: srcWhole}
		} else {
			dstRef, dstSpan, dstWhole, err := parseDestination(args[1], lineNo)
			if err != nil {
				return err
			}
			op.Refs = append(op.Refs, dstRef)
			op.Target = &Target{Ref: dstRef, Span: dstSpan, Whole: dstWhole}
			op.Strings = []string{fmt.Sprintf("F%d:%d:%d", 0, srcSpan.Start, srcSpan.End)}
			op.Strings[0] = srcRef.String() + rangeSuffix(srcSpan, srcWhole)
		}
	case OpCompose:
		if err := needArgs(tokens, 1, 1, lineNo, "compose"); err != nil {
			return err
		}
		if err := requireQuoted(q, 0, lineNo, "compose"); err != nil {
			return err
		}
		path, pathErr := validateRelativePath(args[0], lineNo)
		if pathErr != nil {
			return pathErr
		}
		op.Path = path
	case OpUse:
		if err := needArgs(tokens, 1, 1, lineNo, "use"); err != nil {
			return err
		}
		ref, span, whole, err := parseTargetToken(args[0], lineNo)
		if err != nil {
			return newError(CodeBadReference, lineNo, "use", "invalid source reference")
		}
		op.Refs = []Ref{ref}
		op.Target = &Target{Ref: ref, Span: span, Whole: whole}
	case OpBulk, OpBulkRegex:
		if err := needArgs(tokens, 2, 2, lineNo, string(op.Kind)); err != nil {
			return err
		}
		ref, ok := parseRef(args[0])
		if !ok || ref.Kind != RefSearch {
			return newError(CodeBadReference, lineNo, string(op.Kind), "requires a Q reference")
		}
		if err := requireQuoted(q, 1, lineNo, string(op.Kind)); err != nil {
			return err
		}
		if op.Kind == OpBulkRegex {
			if err := ValidateRegex(args[1]); err != nil {
				return err
			}
		}
		op.Refs = []Ref{ref}
		op.Strings = []string{args[1]}
	case OpRename:
		if err := needArgs(tokens, 2, 2, lineNo, "rename"); err != nil {
			return err
		}
		ref, ok := parseRef(args[0])
		if !ok || ref.Kind != RefHandle {
			return newError(CodeBadReference, lineNo, "rename", "requires an H symbol reference")
		}
		if err := requireQuoted(q, 1, lineNo, "rename"); err != nil {
			return err
		}
		op.Refs = []Ref{ref}
		op.Strings = []string{args[1]}
	case OpWrap, OpUnwrap, OpIndent, OpComment, OpUncomment, OpBody:
		if err := needArgs(tokens, 1, 1, lineNo, string(op.Kind)); err != nil {
			return err
		}
		ref, span, whole, err := parseTargetToken(args[0], lineNo)
		if err != nil || !whole && span.Start == 0 {
			return newError(CodeBadReference, lineNo, string(op.Kind), "invalid target")
		}
		op.Refs = []Ref{ref}
		op.Target = &Target{Ref: ref, Span: span, Whole: whole}
	case OpSwap, OpRestore:
		if err := needArgs(tokens, 2, 2, lineNo, string(op.Kind)); err != nil {
			return err
		}
		first, ok1 := parseRef(args[0])
		second, ok2 := parseRef(args[1])
		if !ok1 || !ok2 {
			return newError(CodeBadReference, lineNo, string(op.Kind), "requires two references")
		}
		op.Refs = []Ref{first, second}
	case OpImport, OpFormat:
		if err := needArgs(tokens, 1, 2, lineNo, string(op.Kind)); err != nil {
			return err
		}
		ref, span, whole, err := parseTargetToken(args[0], lineNo)
		if err != nil {
			return newError(CodeBadReference, lineNo, string(op.Kind), "invalid target")
		}
		op.Refs = []Ref{ref}
		op.Target = &Target{Ref: ref, Span: span, Whole: whole}
		if len(args) == 2 {
			if !q[1] {
				return newError(CodeSyntax, lineNo, string(op.Kind), "profile must be quoted")
			}
			op.Profile = args[1]
		}
	case OpRev:
		if err := needArgs(tokens, 1, 1, lineNo, "rev"); err != nil {
			return err
		}
		ref, ok := parseRef(args[0])
		if !ok || ref.Kind != RefProposal {
			return newError(CodeBadReference, lineNo, "rev", "requires a P reference")
		}
		op.Strings = []string{ref.String()}
		op.Refs = []Ref{ref}
	case OpDrop:
		if err := needArgs(tokens, 1, 1, lineNo, "drop"); err != nil {
			return err
		}
		ref, ok := parseRef(args[0])
		if !ok || ref.Kind != RefOp {
			return newError(CodeBadReference, lineNo, "drop", "requires an O reference")
		}
		op.Strings = []string{ref.String()}
		op.Refs = []Ref{ref}
	case OpSet, OpAdd:
		if err := needArgs(tokens, 1, 1, lineNo, string(op.Kind)); err != nil {
			return err
		}
		ref, ok := parseRef(args[0])
		if !ok || ref.Kind != RefOp {
			return newError(CodeBadReference, lineNo, string(op.Kind), "requires an O reference")
		}
		op.Strings = []string{ref.String()}
		op.Refs = []Ref{ref}
	case OpRun:
		if err := needArgs(tokens, 1, 65, lineNo, "run"); err != nil {
			return err
		}
		ref, ok := parseRef(args[0])
		if !ok || ref.Kind != RefCommand {
			return newError(CodeBadReference, lineNo, "run", "requires an X profile reference")
		}
		for _, arg := range args[1:] {
			if !utf8.ValidString(arg) || strings.ContainsRune(arg, 0) || len(arg) > MaxStringBytes {
				return newError(CodeLimit, lineNo, "run", "invalid argument")
			}
		}
		op.Profile = ref.String()
		op.Argv = append([]string(nil), args[1:]...)
		op.Refs = []Ref{ref}
	default:
		return newError(CodeUnknownOp, lineNo, string(op.Kind), "unknown opcode")
	}
	return nil
}

func rangeSuffix(s Span, whole bool) string {
	if whole || s.Start == 0 {
		return ""
	}
	if s.End > s.Start {
		return fmt.Sprintf(":%d:%d", s.Start, s.End)
	}
	return fmt.Sprintf(":%d", s.Start)
}

func parseTargetToken(raw string, lineNo int) (Ref, Span, bool, error) {
	if ref, ok := parseRef(raw); ok {
		return ref, Span{}, true, nil
	}
	parts := strings.Split(raw, ":")
	ref, ok := parseRef(parts[0])
	if !ok {
		return Ref{}, Span{}, false, newError(CodeBadReference, lineNo, "", "invalid reference")
	}
	if len(parts) == 1 {
		return ref, Span{}, true, nil
	}
	if len(parts) > 3 {
		return Ref{}, Span{}, false, newError(CodeSyntax, lineNo, "", "invalid range")
	}
	s, err := parseSpanToken(raw[len(parts[0]):], lineNo)
	if err != nil {
		return Ref{}, Span{}, false, err
	}
	return ref, s, s.Start == 0, nil
}

func parseSpanToken(raw string, lineNo int) (Span, error) {
	s, whole, err := parseSpanTokenWithWhole(raw, lineNo)
	if err != nil {
		return Span{}, err
	}
	if whole {
		return Span{}, newError(CodeSyntax, lineNo, "", "whole target is not a line range")
	}
	return s, nil
}

func parseSpanTokenWithWhole(raw string, lineNo int) (Span, bool, error) {
	if raw == "" {
		return Span{}, true, nil
	}
	if strings.HasPrefix(raw, ":after:") || strings.HasPrefix(raw, ":before:") || raw == ":end" {
		return Span{}, false, nil
	}
	parts := strings.Split(strings.TrimPrefix(raw, ":"), ":")
	if len(parts) < 1 || len(parts) > 2 {
		return Span{}, false, newError(CodeSyntax, lineNo, "", "invalid line range")
	}
	start, err := strconv.Atoi(parts[0])
	if err != nil || start < 1 {
		return Span{}, false, newError(CodeSyntax, lineNo, "", "line numbers are 1-based")
	}
	end := start
	if len(parts) == 2 {
		end, err = strconv.Atoi(parts[1])
		if err != nil || end < start {
			return Span{}, false, newError(CodeSyntax, lineNo, "", "invalid line range")
		}
	}
	return Span{Start: start, End: end}, false, nil
}

func parseDestination(raw string, lineNo int) (Ref, Span, bool, error) {
	ref, ok := parseRef(raw)
	if ok {
		return ref, Span{}, true, nil
	}
	parts := strings.Split(raw, ":")
	ref, ok = parseRef(parts[0])
	if !ok {
		return Ref{}, Span{}, false, newError(CodeBadReference, lineNo, "", "invalid destination")
	}
	if len(parts) == 2 && parts[1] == "end" {
		return ref, Span{}, false, nil
	}
	if len(parts) == 3 && (parts[1] == "after" || parts[1] == "before") {
		n, err := strconv.Atoi(parts[2])
		if err != nil || n < 1 {
			return Ref{}, Span{}, false, newError(CodeSyntax, lineNo, "", "invalid destination line")
		}
		return ref, Span{Start: n, End: n}, false, nil
	}
	return parseTargetToken(raw, lineNo)
}

func validateRelativePath(raw string, lineNo int) (string, error) {
	if raw == "" || len(raw) > MaxPathBytes || strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "-") || strings.ContainsAny(raw, "\\\x00") {
		return "", newError(CodeSyntax, lineNo, "", "invalid relative path")
	}
	for _, part := range strings.Split(raw, "/") {
		if part == "" || part == "." || part == ".." || strings.Contains(part, ":") {
			return "", newError(CodeSyntax, lineNo, "", "invalid relative path")
		}
	}
	return raw, nil
}

// Validate rejects structurally ambiguous proposals that parsed successfully,
// including overlapping edits in the same immutable snapshot.
func Validate(p *Proposal) error {
	if p == nil || p.Version != ContractVersion {
		return newError(CodeSyntax, 0, "", "invalid contract version")
	}
	seen := map[string]bool{}
	var walk func([]Operation) error
	walk = func(ops []Operation) error {
		for _, op := range ops {
			if seen[op.ID] {
				return newError(CodeConflict, op.Line, string(op.Kind), "duplicate operation ID")
			}
			seen[op.ID] = true
			if len(op.Ops) > 0 {
				if err := walk(op.Ops); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := walk(p.Ops); err != nil {
		return err
	}
	type spanKey struct {
		ref  string
		line int
	}
	claimed := map[spanKey]string{}
	for _, op := range p.Ops {
		if op.Target == nil || op.Target.Whole || op.Target.Span.Start == 0 {
			continue
		}
		for n := op.Target.Span.Start; n <= op.Target.Span.End && n <= op.Target.Span.Start+MaxOperations; n++ {
			key := spanKey{op.Target.Ref.String(), n}
			if prior, ok := claimed[key]; ok {
				return newError(CodeConflict, op.Line, string(op.Kind), "overlapping original-coordinate range: "+prior)
			}
			claimed[key] = op.ID
		}
	}
	return nil
}

var _ = errors.New
