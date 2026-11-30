package uce

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// Snapshot is the immutable, verified source artifact backing an F/H/Q ref.
// The server registry supplies it; the compiler never reads live files to
// decide whether a reference is valid.
type Snapshot struct {
	Ref      Ref
	Path     string
	Bytes    []byte
	SHA256   string
	Coverage Coverage
	EOL      string
	Trailing bool
	Binaries bool
}

// Coverage records exactly what the model was allowed to see. A truncated or
// unknown range must never authorize a whole-file operation.
type Coverage struct {
	Full   bool
	Ranges []Span
	Digest string
}

// SearchResult is an exact, immutable native search projection. Known=false
// means the result was truncated/incomplete and cannot authorize bulk edits.
type SearchResult struct {
	Ref      Ref
	Files    map[string][]Span
	Complete bool
	Literal  string
	Pattern  string
	Regex    bool
}

// Resolver validates every reference and computes virtual results without
// writing any real file. All coordinates stay in the original snapshot.
type Resolver struct {
	Files    map[Ref]*Snapshot
	Searches map[Ref]*SearchResult
	Handles  map[Ref]Target
}

// VirtualFile is a deterministic, in-memory edit result used for preview and
// native package construction only.
type VirtualFile struct {
	Path     string
	Original []byte
	Bytes    []byte
	SHA256   string
	NewSHA   string
	EOL      string
	Trailing bool
	Local    bool
}

// Resolution is the complete plan derived from a proposal.
type Resolution struct {
	Files   map[string]*VirtualFile
	Changes []FileChange
	Ops     []ResolvedOp
}

type FileChange struct {
	Path   string `json:"path"`
	Action string `json:"action"`
	Lines  int    `json:"lines,omitempty"`
}

type ResolvedOp struct {
	ID     string `json:"id"`
	Kind   OpKind `json:"kind"`
	Path   string `json:"path,omitempty"`
	Target string `json:"target,omitempty"`
	State  string `json:"state"`
}

func (r *Resolver) snapshot(ref Ref) (*Snapshot, error) {
	if s := r.Files[ref]; s != nil && digestBytes(s.Bytes) == s.SHA256 {
		return s, nil
	}
	return nil, newError(CodeRefExpired, 0, ref.String(), "snapshot reference is unavailable or changed")
}

func digestBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func splitLines(data []byte) ([][]byte, string, bool) {
	eol := "\n"
	if bytes.Contains(data, []byte("\r\n")) {
		eol = "\r\n"
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	trailing := strings.HasSuffix(text, "\n")
	parts := strings.Split(text, "\n")
	if trailing {
		parts = parts[:len(parts)-1]
	}
	out := make([][]byte, len(parts))
	for i, part := range parts {
		out[i] = []byte(part)
	}
	return out, eol, trailing
}

func joinLines(lines [][]byte, eol string, trailing bool) []byte {
	var b bytes.Buffer
	for i, line := range lines {
		if i > 0 {
			b.WriteString(eol)
		}
		b.Write(line)
	}
	if trailing && len(lines) > 0 {
		b.WriteString(eol)
	}
	return b.Bytes()
}

func contentLines(content string, eol string) [][]byte {
	text := strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	out := make([][]byte, len(lines))
	for i, line := range lines {
		out[i] = []byte(line)
	}
	return out
}

func (r *Resolver) targetPath(ref Ref) (string, error) {
	if t, ok := r.Handles[ref]; ok {
		ref = t.Ref
	}
	s, err := r.snapshot(ref)
	if err != nil {
		return "", err
	}
	return s.Path, nil
}

func (r *Resolver) resolveTarget(t *Target, line int, op OpKind) (string, Span, bool, *Snapshot, error) {
	if t == nil {
		return "", Span{}, false, nil, newError(CodeBadReference, line, string(op), "missing target")
	}
	ref := t.Ref
	if h, ok := r.Handles[ref]; ok {
		if t.Whole || t.Span.Start == 0 {
			t = &h
		} else {
			merged := Span{Start: h.Span.Start + t.Span.Start - 1, End: h.Span.Start + t.Span.End - 1}
			t = &Target{Ref: h.Ref, Span: merged}
		}
		ref = t.Ref
	}
	s, err := r.snapshot(ref)
	if err != nil {
		return "", Span{}, false, nil, err
	}
	lines, _, _ := splitLines(s.Bytes)
	if t.Whole {
		if !s.Coverage.Full {
			return "", Span{}, false, nil, newError(CodeScope, line, string(op), "whole-file edit needs full verified coverage")
		}
		return s.Path, Span{Start: 1, End: len(lines)}, true, s, nil
	}
	if t.Span.Start < 1 || t.Span.Start > len(lines) || t.Span.End > len(lines) {
		return "", Span{}, false, nil, newError(CodeScope, line, string(op), "line range is outside verified snapshot")
	}
	if !covered(s.Coverage, t.Span) {
		return "", Span{}, false, nil, newError(CodeScope, line, string(op), "line range was not delivered to model context")
	}
	if s.Binaries {
		return "", Span{}, false, nil, newError(CodeUnsupported, line, string(op), "binary/unsupported source refuses UCE edit")
	}
	return s.Path, t.Span, false, s, nil
}

func covered(c Coverage, s Span) bool {
	if c.Full {
		return true
	}
	for _, r := range c.Ranges {
		if s.Start >= r.Start && s.End <= r.End {
			return true
		}
	}
	return false
}

// Resolve validates references and computes all virtual files. It refuses any
// proposal that would mutate the same original lines twice or create the same
// destination twice.
func (r *Resolver) Resolve(p *Proposal) (*Resolution, error) {
	if p == nil {
		return nil, newError(CodeSyntax, 0, "", "missing proposal")
	}
	if err := Validate(p); err != nil {
		return nil, err
	}
	if r == nil || r.Files == nil {
		return nil, newError(CodeRefExpired, 0, "", "reference registry unavailable")
	}
	res := &Resolution{Files: map[string]*VirtualFile{}}
	created := map[string]bool{}
	removed := map[string]bool{}
	claimed := map[string]bool{}

	get := func(path string, snap *Snapshot) (*VirtualFile, error) {
		if f := res.Files[path]; f != nil {
			return f, nil
		}
		f := &VirtualFile{Path: path, Original: append([]byte(nil), snap.Bytes...), EOL: snap.EOL, Trailing: snap.Trailing, SHA256: digestBytes(snap.Bytes)}
		f.Bytes = append([]byte(nil), snap.Bytes...)
		f.NewSHA = f.SHA256
		res.Files[path] = f
		return f, nil
	}
	markLines := func(op Operation, path string, span Span) error {
		for n := span.Start; n <= span.End; n++ {
			key := fmt.Sprintf("%s:%d", path, n)
			if claimed[key] {
				return newError(CodeConflict, op.Line, string(op.Kind), "overlapping edit in immutable snapshot")
			}
			claimed[key] = true
		}
		return nil
	}

	for _, op := range p.Ops {
		switch op.Kind {
		case OpSelect, OpRev, OpDrop, OpSet, OpAdd:
			continue
		case OpCreate, OpCompose:
			if op.Path == "" || created[op.Path] {
				return nil, newError(CodeConflict, op.Line, string(op.Kind), "invalid or duplicate create target")
			}
			created[op.Path] = true
			snap := &Snapshot{Ref: Ref{Kind: RefFile, ID: "new:" + op.Path}, Path: op.Path, Bytes: []byte{}, SHA256: digestBytes(nil), Coverage: Coverage{Full: true}, EOL: "\n"}
			f, err := get(op.Path, snap)
			if err != nil {
				return nil, err
			}
			f.Local = true
			f.Trailing = true
			lines, _, _ := splitLines(f.Bytes)
			lines = append(lines, contentLines(op.Content, f.EOL)...)
			f.Bytes = joinLines(lines, f.EOL, f.Trailing)
			f.NewSHA = digestBytes(f.Bytes)
			res.Ops = append(res.Ops, ResolvedOp{ID: op.ID, Kind: op.Kind, Path: op.Path, State: "created"})
		case OpReplace, OpInsert, OpAfter, OpDelete, OpSubstitute, OpWrap, OpUnwrap, OpIndent, OpComment, OpUncomment, OpBody, OpWrite, OpRemove:
			path, span, whole, snap, err := r.resolveTarget(op.Target, op.Line, op.Kind)
			if err != nil {
				return nil, err
			}
			if removed[path] {
				return nil, newError(CodeConflict, op.Line, string(op.Kind), "operation after file removal")
			}
			f, err := get(path, snap)
			if err != nil {
				return nil, err
			}
			lines, eol, trailing := splitLines(f.Bytes)
			var replacement [][]byte
			switch op.Kind {
			case OpInsert, OpAfter, OpCreate:
				replacement = append(append([][]byte{}, lines[:min(span.Start, len(lines))]...), contentLines(op.Content, eol)...)
				replacement = append(replacement, lines[min(span.Start, len(lines)):]...)
				if op.Kind == OpAfter {
					replacement = append(append([][]byte{}, lines[:min(span.End, len(lines))]...), contentLines(op.Content, eol)...)
					replacement = append(replacement, lines[min(span.End, len(lines)):]...)
				}
			case OpReplace:
				replacement = append(append([][]byte{}, lines[:span.Start-1]...), contentLines(op.Content, eol)...)
				replacement = append(replacement, lines[span.End:]...)
			case OpDelete:
				replacement = append(append([][]byte{}, lines[:span.Start-1]...), lines[span.End:]...)
			case OpSubstitute:
				old, new := op.Strings[0], op.Strings[1]
				found := false
				for n := span.Start - 1; n < span.End && n < len(lines); n++ {
					if bytes.Contains(lines[n], []byte(old)) {
						found = true
						lines[n] = []byte(strings.Replace(string(lines[n]), old, new, 1))
					}
				}
				if !found {
					return nil, newError(CodeDrift, op.Line, string(op.Kind), "substitution literal not found")
				}
				replacement = lines
			case OpWrite:
				replacement = contentLines(op.Content, eol)
				whole = true
			case OpRemove:
				removed[path] = true
				replacement = nil
			default:
				// Transforms are intentionally capability-gated in the compiler;
				// the resolver keeps their original bytes for now.
				if err := markLines(op, path, span); err != nil {
					return nil, err
				}
				replacement = lines
			}
			if op.Kind != OpDelete && op.Kind != OpSubstitute && !whole && spansOverlapClaim(path, span, claimed) {
				return nil, newError(CodeConflict, op.Line, string(op.Kind), "overlapping edit in immutable snapshot")
			}
			if err := markLines(op, path, span); err != nil {
				return nil, err
			}
			f.Bytes = joinLines(replacement, eol, trailing)
			f.NewSHA = digestBytes(f.Bytes)
			res.Ops = append(res.Ops, ResolvedOp{ID: op.ID, Kind: op.Kind, Path: path, State: "resolved"})
		case OpCopy, OpMove:
			if len(op.Strings) == 0 {
				return nil, newError(CodeBadReference, op.Line, string(op.Kind), "missing source span")
			}
			srcRef, _ := parseRef(op.Strings[0])
			src := &Target{Ref: srcRef}
			if parts := strings.Split(op.Strings[0], ":"); len(parts) > 1 {
				span, err := parseSpanToken(op.Strings[0][len(srcRef.String()):], op.Line)
				if err != nil {
					return nil, err
				}
				src.Span = span
			} else {
				src.Whole = true
			}
			srcPath, span, srcWhole, snap, err := r.resolveTarget(src, op.Line, op.Kind)
			if err != nil {
				return nil, err
			}
			lines, _, _ := splitLines(snap.Bytes)
			var selected []byte
			if srcWhole {
				selected = append([]byte(nil), snap.Bytes...)
			} else {
				selected = []byte(strings.Join(lineStrings(lines[span.Start-1:span.End]), snap.EOL))
			}
			dstPath := op.Path
			if dstPath == "" && op.Target != nil {
				dstPath, err = r.targetPath(op.Target.Ref)
				if err != nil {
					return nil, err
				}
			}
			if dstPath == "" || created[dstPath] {
				return nil, newError(CodeConflict, op.Line, string(op.Kind), "invalid or duplicate destination")
			}
			created[dstPath] = true
			dstSnap := &Snapshot{Ref: Ref{Kind: RefFile, ID: "new:" + dstPath}, Path: dstPath, Bytes: selected, SHA256: digestBytes(selected), Coverage: Coverage{Full: true}, EOL: snap.EOL}
			dst, err := get(dstPath, dstSnap)
			if err != nil {
				return nil, err
			}
			dst.Bytes = append([]byte(nil), selected...)
			dst.NewSHA = digestBytes(dst.Bytes)
			if op.Kind == OpMove {
				removed[srcPath] = true
			}
			res.Ops = append(res.Ops, ResolvedOp{ID: op.ID, Kind: op.Kind, Path: dstPath, State: "resolved"})
		case OpUse:
			path, span, whole, snap, err := r.resolveTarget(op.Target, op.Line, op.Kind)
			if err != nil {
				return nil, err
			}
			if len(res.Files) == 0 {
				return nil, newError(CodeSyntax, op.Line, "use", "use requires an active compose/create target")
			}
			var target *VirtualFile
			for _, f := range res.Files {
				if f.Local {
					target = f
					break
				}
			}
			if target == nil {
				return nil, newError(CodeSyntax, op.Line, "use", "use requires an active compose/create target")
			}
			lines, _, _ := splitLines(snap.Bytes)
			var selected []byte
			if whole {
				selected = append([]byte(nil), snap.Bytes...)
			} else {
				selected = []byte(strings.Join(lineStrings(lines[span.Start-1:span.End]), snap.EOL))
			}
			target.Bytes = append(target.Bytes, selected...)
			target.NewSHA = digestBytes(target.Bytes)
			_ = path
			res.Ops = append(res.Ops, ResolvedOp{ID: op.ID, Kind: op.Kind, Path: target.Path, State: "resolved"})
		case OpBulk, OpBulkRegex:
			result := r.Searches[op.Refs[0]]
			if result == nil || !result.Complete {
				return nil, newError(CodeScope, op.Line, string(op.Kind), "search handle is incomplete or unavailable")
			}
			replacement := op.Strings[0]
			count := 0
			for path, spans := range result.Files {
				snap := &Snapshot{Ref: Ref{Kind: RefFile, ID: "bulk:" + path}, Path: path, Bytes: nil, Coverage: Coverage{Full: true}}
				for _, candidate := range r.Files {
					if candidate.Path == path {
						snap = candidate
						break
					}
				}
				if len(snap.Bytes) == 0 && snap.SHA256 != digestBytes(nil) {
					return nil, newError(CodeScope, op.Line, string(op.Kind), "bulk target has no verified snapshot")
				}
				f, err := get(path, snap)
				if err != nil {
					return nil, err
				}
				lines, eol, trailing := splitLines(f.Bytes)
				for _, span := range spans {
					for n := span.Start - 1; n < span.End && n < len(lines); n++ {
						line := string(lines[n])
						if op.Kind == OpBulk {
							updated := strings.ReplaceAll(line, result.Literal, replacement)
							count += strings.Count(line, result.Literal)
							lines[n] = []byte(updated)
						} else if op.Kind == OpBulkRegex {
							re, reErr := regexp.Compile(result.Pattern)
							if reErr != nil {
								return nil, newError(CodeUnsupported, op.Line, string(op.Kind), "invalid pinned regex")
							}
							matches := re.FindAllStringIndex(line, -1)
							if len(matches) == 0 {
								return nil, newError(CodeDrift, op.Line, string(op.Kind), "regex match disappeared from snapshot")
							}
							count += len(matches)
							lines[n] = re.ReplaceAll([]byte(line), []byte(replacement))
						}
					}
				}
				f.Bytes = joinLines(lines, eol, trailing)
				f.NewSHA = digestBytes(f.Bytes)
				res.Ops = append(res.Ops, ResolvedOp{ID: op.ID, Kind: op.Kind, Path: path, State: "resolved"})
			}
			if count == 0 {
				return nil, newError(CodeDrift, op.Line, string(op.Kind), "search result no longer matches snapshot")
			}
		default:
			return nil, newError(CodeUnsupported, op.Line, string(op.Kind), "operation is not implemented in UCE v1")
		}
		if err := boundedExpansion(res, op.Line); err != nil {
			return nil, err
		}
	}

	paths := make([]string, 0, len(res.Files))
	for path := range res.Files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		f := res.Files[path]
		action := "modify"
		if bytes.Equal(f.Bytes, f.Original) {
			action = "unchanged"
		}
		if removed[path] {
			f.Bytes = nil
			f.NewSHA = ""
			action = "delete"
		} else if created[path] {
			action = "create"
		}
		if !utf8.Valid(f.Bytes) {
			return nil, newError(CodeUnsupported, 0, "", "UCE refuses non-UTF-8 result")
		}
		res.Changes = append(res.Changes, FileChange{Path: path, Action: action})
	}
	return res, nil
}

func spansOverlapClaim(path string, span Span, claimed map[string]bool) bool {
	for n := span.Start; n <= span.End; n++ {
		if claimed[fmt.Sprintf("%s:%d", path, n)] {
			return true
		}
	}
	return false
}

func lineStrings(lines [][]byte) []string {
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = string(line)
	}
	return out
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func boundedExpansion(res *Resolution, line int) error {
	total := 0
	for _, f := range res.Files {
		total += len(f.Bytes) + len(f.Original)
	}
	if total > MaxExpansion {
		return newError(CodeLimit, line, "", "virtual expansion limit exceeded")
	}
	return nil
}
