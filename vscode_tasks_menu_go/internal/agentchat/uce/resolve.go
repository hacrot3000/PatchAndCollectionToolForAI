package uce

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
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
	ProofVersion int `json:"proof_version,omitempty"` // native delivered-content proof schema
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
	SourceRefs map[string]Ref
}

// Resolver validates every reference and computes virtual results without
// writing any real file. All coordinates stay in the original snapshot.
type Resolver struct {
	Files    map[Ref]*Snapshot
	Searches map[Ref]*SearchResult
	Handles  map[Ref]Target
	PublishedRegisters map[Ref]map[string]SavedRegister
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
	// Framing warnings are informational only, never source authority.
	FramingWarnings []string
	Files   map[string]*VirtualFile
	// ReadSources binds exact immutable reuse inputs, including unmodified files.
	ReadSources map[string]string
	// RegisterExports are staged bytes, inaccessible until exact native success.
	RegisterExports map[string]SavedRegister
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
	if s := r.Files[ref]; s != nil && s.Ref == ref && digestBytes(s.Bytes) == s.SHA256 {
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
	if ref.Kind == RefHandle {
		h, ok := r.Handles[ref]
		if !ok || h.Ref.Kind != RefFile || h.Whole || h.Span.Start < 1 || h.Span.End < h.Span.Start {
			return "", Span{}, false, nil, newError(CodeBadReference, line, string(op), "invalid H reference")
		}
		if t.Whole || t.Span.Start == 0 {
			t = &h
		} else {
			if t.Span.Start < 1 || t.Span.End < t.Span.Start || t.Span.End > h.Span.End-h.Span.Start+1 {
				return "", Span{}, false, nil, newError(CodeScope, line, string(op), "range escapes H reference")
			}
			t = &Target{Ref:h.Ref, Span:Span{Start:h.Span.Start+t.Span.Start-1, End:h.Span.Start+t.Span.End-1}}
		}
		ref = t.Ref
	}
	if ref.Kind != RefFile { return "", Span{}, false, nil, newError(CodeBadReference,line,string(op),"requires F reference") }
	s, err := r.snapshot(ref)
	if err != nil { return "", Span{}, false, nil, err }
	if s.Binaries || !utf8Valid(s.Bytes) { return "", Span{}, false, nil, newError(CodeUnsupported,line,string(op),"binary/unsupported source") }
	if _, err := validateRelativePath(s.Path,line); err != nil { return "", Span{}, false, nil, err }
	lines := rawLines(s.Bytes)
	if t.Whole {
		if !s.Coverage.Full { return "", Span{}, false, nil, newError(CodeScope,line,string(op),"whole-file edit needs full verified coverage") }
		return s.Path, Span{Start:1, End:len(lines)},true,s,nil
	}
	if t.Span.Start < 1 || t.Span.End < t.Span.Start || t.Span.End > len(lines) {
		return "", Span{}, false, nil, newError(CodeScope,line,string(op),"line range is outside verified snapshot")
	}
	if !covered(s.Coverage,t.Span) { return "", Span{}, false, nil, newError(CodeScope,line,string(op),"unseen line range; targeted native COLLECT required") }
	return s.Path,t.Span,false,s,nil
}

func covered(c Coverage,s Span) bool {
	if s.Start < 1 || s.End < s.Start { return false }
	if c.Full { return true }
	ranges := append([]Span(nil), c.Ranges...)
	sort.Slice(ranges,func(i,j int)bool{return ranges[i].Start<ranges[j].Start})
	next:=s.Start
	for _, span:=range ranges {
		if span.Start<1 || span.End<span.Start || span.End<next {continue}
		if span.Start>next {return false}
		if span.End>=s.End {return true}
		next=span.End+1
	}
	return false
}

// Resolve validates references and computes all virtual files. It refuses any
// proposal that would mutate the same original lines twice or create the same
// destination twice.
func (r *Resolver) Resolve(p *Proposal) (*Resolution, error) {
	if err:=Validate(p);err!=nil{return nil,err}
	if r==nil||r.Files==nil{return nil,newError(CodeRefExpired,0,"","reference registry unavailable")}
	res, err := r.resolveOriginal(p)
	if err != nil { return nil, err }
	res.FramingWarnings = p.FramingWarnings()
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
