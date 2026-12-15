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
	// A single transport BOM at the beginning is framing, not a source row.
	lines := strings.Split(strings.TrimPrefix(raw, "\ufeff"), "\n")
	p := &Proposal{Version: ContractVersion, Original: raw}
	var current *Operation
	var selectRef Ref
	var selectSpan Span
	var nested *Operation
	var composeOpen bool
	opCount := 0
	contentLines := 0
	contentBytes := 0

	finishContent := func() error {
		if current == nil {
			return nil
		}
		if len(current.Strings) == 0 {
			switch current.Kind {
			case OpReplace, OpInsert, OpAfter, OpWrite, OpBody:
				return newError(CodeSyntax, current.Line, current.ID, "missing + content body; use d for deletion")
			}
		}
		current.Content = strings.Join(current.Strings, "\n")
		current.Strings = nil
		current = nil
		return nil
	}

	for i, rawLine := range lines {
		lineNo := i + 1
		line := rawLine
		if i < len(lines)-1 {
			line = strings.TrimSuffix(line, "\r")
		}
		// Only CR immediately before an actual LF is framing. Never
		// discard a bare CR from literal content at EOF or inside a row.
		if strings.ContainsRune(line,'\r'){
			return nil,newError(CodeSyntax,lineNo,"","bare carriage return; use LF or CRLF framing")
		}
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
		if quoted[0] {
			return nil, newError(CodeSyntax, lineNo, "", "opcode must be unquoted")
		}
		if tokens[0] == "@" || strings.HasPrefix(tokens[0], "@F") || strings.HasPrefix(tokens[0], "@H") {
			if len(tokens[0]) > 1 && !quoted[0] {
				tokens = append([]string{"@", tokens[0][1:]}, tokens[1:]...)
				quoted = append([]bool{false, quoted[0]}, quoted[1:]...)
			}
		}
		if tokens[0] == "guard" {
			if nested!=nil||composeOpen{return nil,newError(CodeSyntax,lineNo,"guard","guard must be outside operation blocks")}
			if len(tokens) < 2 {
				return nil, newError(CodeSyntax, lineNo, "guard", "guard requires at least one reference")
			}
			if len(tokens)-1>MaxOperations-len(p.Guards){return nil,newError(CodeLimit,lineNo,"guard","guard budget exceeded")}
			for j := 1; j < len(tokens); j++ {
				tok := tokens[j]
				if quoted[j] {
					return nil, newError(CodeSyntax, lineNo, tok, "guard references must be unquoted handles")
				}
				if ref, ok := parseRef(tok); ok && (ref.Kind == RefFile || ref.Kind == RefHandle || ref.Kind == RefSearch) {
					p.Guards = append(p.Guards, tok)
					continue
				}
				if len(tok) >= 2 && tok[0] == 'C' {
					p.Guards = append(p.Guards, tok)
					continue
				}
				return nil, newError(CodeBadReference, lineNo, tok, "guard accepts F/H/Q or C handles only")
			}
			continue
		}
		if tokens[0] == "batch" {
			if nested != nil || composeOpen || p.Revision != nil || p.Command != nil {
				return nil, newError(CodeSyntax, lineNo, "batch", "batch metadata must be outside operation blocks")
			}
			if p.PreviousFailure != nil {
				return nil, newError(CodeSyntax, lineNo, "batch", "duplicate batch declaration")
			}
			decl, err := parseBatchPreviousFailure(tokens[1:], quoted[1:], lineNo)
			if err != nil {
				return nil, err
			}
			p.PreviousFailure = decl
			continue
		}
		kind := OpKind(tokens[0])
		if isTerminator(kind) {
			if nested == nil && !composeOpen {
				return nil, newError(CodeSyntax, lineNo, tokens[0], "end without set/add/compose block")
			}
			if len(tokens) != 1 {
				return nil, newError(CodeSyntax, lineNo, tokens[0], "end takes no arguments")
			}
			if composeOpen {
				composeOpen = false
			} else {
				if len(nested.Ops)==0{return nil,newError(CodeSyntax,nested.Line,nested.ID,"empty revision block")}
				nested = nil
			}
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
			if ue, ok := err.(*UCError); ok {
				return nil, newError(ue.Code, ue.Line, op.ID, ue.Msg)
			}
			return nil, err
		}
		if composeOpen && kind != OpUse {
			return nil, newError(CodeSyntax, lineNo, tokens[0], "compose accepts use or end")
		}
		if kind == OpCompose {
			if nested != nil {
				return nil, newError(CodeSyntax, lineNo, tokens[0], "compose inside revision block is unsupported")
			}
			composeOpen = true
		}
		if nested != nil {
			if kind == OpSet || kind == OpAdd || kind == OpDrop || kind == OpRev || kind == OpRun || kind == OpCheck {
				return nil, newError(CodeSyntax, lineNo, tokens[0], "nested revision/control operation")
			}
			if kind != OpSelect {
				nested.Ops = append(nested.Ops, op)
				if contentCapable(kind) {
					current = &nested.Ops[len(nested.Ops)-1]
				}
			}
		} else if kind == OpRev {
			if p.Revision != nil || len(p.Ops) != 0 || p.Command != nil {
				return nil, newError(CodeSyntax, lineNo, tokens[0], "rev must be first and unique")
			}
			ref, ok := parseRef(op.Strings[0])
			if !ok || ref.Kind != RefProposal {
				return nil, newError(CodeBadReference, lineNo, tokens[0], "rev requires a P reference")
			}
			p.Revision = &ref
		} else if kind == OpRun {
			if p.Command != nil || len(p.Ops) != 0 || p.Revision != nil {
				return nil, newError(CodeSyntax, lineNo, tokens[0], "run must be a separate proposal")
			}
			p.Command = &op
		} else if kind == OpCheck {
			if p.Check != nil || p.Command != nil || len(p.Ops) == 0 {
				return nil, newError(CodeSyntax, lineNo, tokens[0], "check requires an edit proposal and one X profile")
			}
			p.Check = &op
		} else if kind != OpSelect {
			if p.Command != nil {
				return nil, newError(CodeSyntax, lineNo, tokens[0], "run must be a separate proposal")
			}
			if kind == OpSet || kind == OpAdd || kind == OpDrop {
				if p.Revision == nil {
					return nil, newError(CodeSyntax, lineNo, tokens[0], "revision operation requires rev")
				}
			} else if p.Revision != nil {
				return nil, newError(CodeSyntax, lineNo, tokens[0], "revision edits require set/add block")
			}
			p.Ops = append(p.Ops, op)
			slot := &p.Ops[len(p.Ops)-1]
			if contentCapable(kind) {
				current = slot
			}
			if kind == OpSet || kind == OpAdd {
				nested = slot
			}
		}
	}
	if err := finishContent(); err != nil {
		return nil, err
	}
	if composeOpen {
		return nil, newError(CodeSyntax, 0, "compose", "unterminated compose block")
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
		OpWrap, OpIndent, OpComment, OpUncomment, OpBody:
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

// Explicit F opener expansion keeps the existing operation IR.
func parseCommand(op *Operation, tokens []string, quoted []bool, selected *Ref, selectedSpan *Span, lineNo int) error {
	source, destination := 0, 0
	switch op.Kind {
	case OpReplace, OpInsert, OpAfter, OpDelete, OpBody, OpUse, OpCut:
		source = 1
	case OpCopy, OpMove:
		source, destination = 1, 2
	case OpPaste:
		destination = len(tokens) - 1
	}
	blockSource, blockDestination := false, false
	args := append([]string(nil), tokens...)
	for i := 1; i < len(args); i++ {
		if quoted[i] || !strings.HasSuffix(args[i], ":block") || (i != source && i != destination) {
			continue
		}
		raw := strings.TrimSuffix(args[i], ":block")
		parts := strings.Split(raw, ":")
		ref, ok := parseRef(parts[0])
		if !ok || ref.Kind != RefFile {
			return newError(CodeSyntax, lineNo, string(op.Kind), "block requires explicit F opener; use explicit F range otherwise")
		}
		switch {
		case i == source && source != 0:
			if len(parts) != 2 {
				return newError(CodeSyntax, lineNo, string(op.Kind), "block source requires F:line:block")
			}
			blockSource = true
		case i == destination && destination != 0:
			if len(parts) != 3 || (parts[1] != "after" && parts[1] != "before") {
				return newError(CodeSyntax, lineNo, string(op.Kind), "block destination requires F:after:line:block or F:before:line:block")
			}
			blockDestination = true
		default:
			return newError(CodeUnsupported, lineNo, string(op.Kind), "block suffix not supported for this operand")
		}
		args[i] = raw
	}
	if err := parseCommandBase(op, args, quoted, selected, selectedSpan, lineNo); err != nil {
		return err
	}
	if blockSource {
		target := op.Target
		if op.Kind == OpCopy || op.Kind == OpMove || op.Kind == OpCut {
			target = op.Source
		}
		if target == nil || target.Ref.Kind != RefFile || target.Whole || target.Span.Start < 1 || target.Span.Start != target.Span.End {
			return newError(CodeSyntax, lineNo, string(op.Kind), "invalid block opener")
		}
		target.Block = true
	}
	if blockDestination {
		if op.Target == nil || op.Target.Ref.Kind != RefFile || op.Target.Whole || op.Target.Span.Start < 1 || op.Target.Span.Start != op.Target.Span.End || op.Target.After == op.Target.Before {
			return newError(CodeSyntax, lineNo, string(op.Kind), "invalid block destination")
		}
		op.Target.Block = true
	}
	if op.Kind == OpBody && !blockSource {
		return newError(CodeUnsupported, lineNo, string(op.Kind), "body requires F:line:block; use explicit F range otherwise")
	}
	return nil
}

func parseCommandBase(op *Operation, tokens []string, quoted []bool, selected *Ref, selectedSpan *Span, lineNo int) error {
	args := tokens[1:]
	q := quoted[1:]
	switch op.Kind {
	case OpSelect:
		if err := needArgs(tokens, 1, 2, lineNo, "@"); err != nil {
			return err
		}
		for _,quoted:=range q{if quoted{return newError(CodeSyntax,lineNo,"@","reference and range must be unquoted")}}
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
		if err := needArgs(tokens, 1, 1, lineNo, string(op.Kind)); err != nil {
			return err
		}
		if q[0]{return newError(CodeSyntax,lineNo,string(op.Kind),"reference and range must be unquoted")}
		ref, span, whole, err := parseTargetToken(args[0], lineNo)
		if err != nil {
			ref = *selected
			if ref.ID == "" {
				return newError(CodeBadReference, lineNo, string(op.Kind), "no active @F/@H selection")
			}
			span, whole, err = parseSpanTokenWithWhole(args[0], lineNo)
			if err != nil {
				return err
			}
		}
		if ref.Kind != RefFile && ref.Kind != RefHandle {
			return newError(CodeBadReference, lineNo, string(op.Kind), "requires F/H reference")
		}
		if whole && op.Kind != OpDelete && ref.Kind != RefHandle {
			return newError(CodeScope, lineNo, string(op.Kind), "whole-file target requires w or delete")
		}
		op.Target = &Target{Ref: ref, Span: span, Whole: whole}
		op.Refs = []Ref{ref}
	case OpSubstitute:
		if err := needArgs(tokens, 3, 3, lineNo, "s"); err != nil {
			return err
		}
		if q[0]{return newError(CodeSyntax,lineNo,"s","reference and range must be unquoted")}
		ref, span, whole, err := parseTargetToken(args[0], lineNo)
		if err != nil {
			ref = *selected
			if ref.ID == "" {
				return newError(CodeBadReference, lineNo, "s", "no active @F/@H selection")
			}
			span, whole, err = parseSpanTokenWithWhole(args[0], lineNo)
			if err != nil {
				return err
			}
		}
		if whole {
			return newError(CodeSyntax, lineNo, "s", "s requires a line range")
		}
		if ref.Kind != RefFile && ref.Kind != RefHandle {
			return newError(CodeBadReference, lineNo, "s", "requires F/H reference")
		}
		if err := requireQuoted(q, 1, lineNo, "s"); err != nil {
			return err
		}
		if err := requireQuoted(q, 2, lineNo, "s"); err != nil {
			return err
		}
		op.Target = &Target{Ref: ref, Span: span}
		op.Strings = []string{args[1], args[2]}
		op.Refs = []Ref{ref}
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
		if err != nil || ref.Kind != RefFile || !whole {
			return newError(CodeBadReference, lineNo, string(op.Kind), "requires a whole F reference")
		}
		op.Target = &Target{Ref: ref, Span: span, Whole: true}
		op.Refs = []Ref{ref}
	case OpCopy, OpMove:
		if err := needArgs(tokens, 2, 2, lineNo, string(op.Kind)); err != nil {
			return err
		}
		srcRef, srcSpan, srcWhole, err := parseTargetToken(args[0], lineNo)
		if err != nil || (srcRef.Kind != RefFile && srcRef.Kind != RefHandle) {
			return newError(CodeBadReference, lineNo, string(op.Kind), "invalid source reference")
		}
		op.Refs = []Ref{srcRef}
		op.Source = &Target{Ref: srcRef, Span: srcSpan, Whole: srcWhole}
		if q[1] {
			if op.Path, err = validateRelativePath(args[1], lineNo); err != nil {
				return err
			}
			op.Target = op.Source // preserve persisted v1 quoted destination shape
		} else {
			dstRef, dstSpan, dstWhole, err := parseDestination(args[1], lineNo)
			if err != nil || dstWhole || dstRef.Kind != RefFile {
				return newError(CodeBadReference, lineNo, string(op.Kind), "destination needs F:before:N, F:after:N or F:end")
			}
			op.Refs = append(op.Refs, dstRef)
			op.Target = &Target{Ref: dstRef, Span: dstSpan, After: strings.Contains(args[1], ":after:"), Before: strings.Contains(args[1], ":before:"), End: strings.HasSuffix(args[1], ":end")}
			if !op.Target.After && !op.Target.Before && !op.Target.End {
				return newError(CodeSyntax, lineNo, string(op.Kind), "explicit destination placement required")
			}
			op.Strings = []string{srcRef.String() + rangeSuffix(srcSpan, srcWhole)}
		}
	case OpCut:
		if err := needArgs(tokens, 2, 2, lineNo, "cut"); err != nil {
			return err
		}
		ref, span, whole, err := parseTargetToken(args[0], lineNo)
		if err != nil || q[0] || q[1] || (ref.Kind != RefFile && ref.Kind != RefHandle) || (whole && ref.Kind == RefFile) || !validRegisterName(args[1]) {
			return newError(CodeSyntax, lineNo, "cut", "use cut F:line:line @name or cut H @name; whole file use mv")
		}
		op.Source = &Target{Ref: ref, Span: span, Whole: whole}
		op.Refs = []Ref{ref}
		op.Strings = []string{args[1]}
	case OpKeep:
		if err := needArgs(tokens, 1, 1, lineNo, "keep"); err != nil {
			return err
		}
		if q[0] || !validRegisterName(args[0]) {
			return newError(CodeSyntax, lineNo, "keep", "requires named @register from earlier cut")
		}
		op.Strings = []string{args[0]}
	case OpPaste:
		if err := needArgs(tokens, 2, 3, lineNo, "paste"); err != nil {
			return err
		}
		if len(args) == 3 {
			ref, ok := parseRef(args[0])
			if !ok || ref.Kind != RefProposal || q[0] {
				return newError(CodeSyntax, lineNo, "paste", "persistent paste requires P reference, @name and destination")
			}
			op.Refs = []Ref{ref}
			args = args[1:]
			q = q[1:]
		}
		if q[0] || !validRegisterName(args[0]) {
			return newError(CodeSyntax, lineNo, "paste", "requires named @register")
		}
		op.Strings = []string{args[0]}
		if q[1] {
			path, err := validateRelativePath(args[1], lineNo)
			if err != nil {
				return err
			}
			op.Path = path
		} else {
			ref, span, whole, err := parseDestination(args[1], lineNo)
			if err != nil || whole || ref.Kind != RefFile {
				return newError(CodeSyntax, lineNo, "paste", "requires explicit F:before:N, F:after:N, F:end or quoted new path")
			}
			op.Target = &Target{Ref: ref, Span: span, After: strings.Contains(args[1], ":after:"), Before: strings.Contains(args[1], ":before:"), End: strings.HasSuffix(args[1], ":end")}
			if !op.Target.After && !op.Target.Before && !op.Target.End {
				return newError(CodeSyntax, lineNo, "paste", "explicit destination placement required")
			}
			op.Refs = append(op.Refs, ref)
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
		// Both sr and srx accept replacement text, not a new pattern.
		// The resolver validates the immutable Q regex before matching.
		// Keep quoted-string and payload limits; do not parse replacement as RE2.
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
		minArgs := 1
		if op.Kind == OpAdd {
			minArgs = 0
		}
		if err := needArgs(tokens, minArgs, 1, lineNo, string(op.Kind)); err != nil {
			return err
		}
		if len(args) == 0 {
			return nil
		}
		ref, ok := parseRef(args[0])
		if !ok || ref.Kind != RefOp {
			return newError(CodeBadReference, lineNo, string(op.Kind), "requires an O reference")
		}
		op.Strings = []string{ref.String()}
		op.Refs = []Ref{ref}
	case OpRun, OpCheck:
		label := string(op.Kind)
		if err := needArgs(tokens, 1, 65, lineNo, label); err != nil {
			return err
		}
		ref, ok := parseRef(args[0])
		if !ok || ref.Kind != RefCommand {
			return newError(CodeBadReference, lineNo, label, "requires an X profile reference")
		}
		for _, arg := range args[1:] {
			if !utf8.ValidString(arg) || strings.ContainsRune(arg, 0) || len(arg) > MaxStringBytes {
				return newError(CodeLimit, lineNo, label, "invalid argument")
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
		return Span{}, false, newError(CodeSyntax, lineNo, "", "placement is valid only for a destination")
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
func parseBatchPreviousFailure(tokens []string, quoted []bool, lineNo int) (*PreviousFailureDecl, error) {
	if len(tokens) < 2 || tokens[0] != "previous_failure" {
		return nil, newError(CodeSyntax, lineNo, "batch", "batch requires previous_failure declaration")
	}
	if len(tokens) < 3 {
		return nil, newError(CodeSyntax, lineNo, "batch", "previous_failure requires action")
	}
	switch tokens[1] {
	case "delete", "retry_before", "run_after", "block":
	default:
		return nil, newError(CodeSyntax, lineNo, "batch", "invalid previous_failure action")
	}
	decl := &PreviousFailureDecl{Action: tokens[1]}
	for i := 2; i < len(tokens); i++ {
		if i+1 >= len(tokens) {
			return nil, newError(CodeSyntax, lineNo, "batch", "previous_failure field requires quoted value")
		}
		if !quoted[i+1] {
			return nil, newError(CodeSyntax, lineNo, "batch", "previous_failure values must be quoted")
		}
		switch tokens[i] {
		case "patch_file":
			decl.PatchFile = tokens[i+1]
		case "patch_id":
			decl.PatchID = tokens[i+1]
		case "reason":
			decl.Reason = strings.TrimSpace(tokens[i+1])
		default:
			return nil, newError(CodeSyntax, lineNo, "batch", "unknown previous_failure field")
		}
		i++
	}
	if decl.Reason == "" {
		return nil, newError(CodeSyntax, lineNo, "batch", "previous_failure reason is required")
	}
	if decl.PatchFile == "" && decl.PatchID == "" {
		return nil, newError(CodeSyntax, lineNo, "batch", "previous_failure requires patch_file and/or patch_id")
	}
	return decl, nil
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
	if p.Command != nil && p.Check != nil {
		return newError(CodeConflict, p.Check.Line, "check", "run and check cannot share one proposal")
	}
	if p.Check != nil && len(p.Ops) == 0 {
		return newError(CodeSyntax, p.Check.Line, "check", "check requires an edit proposal")
	}
	// Snapshot aliases, original coordinates and insertion gaps are checked
	// in Resolve, after H references have been mapped to their actual F source.

	return nil
}

var _ = errors.New
