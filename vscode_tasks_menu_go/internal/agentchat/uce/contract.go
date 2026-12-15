// Package uce implements the TaskDeck Ultra-Compact Edit Protocol. It only
// parses, resolves and compiles proposals; every mutation stays in the native
// Patch Tool executor after the existing approval and queue gates.
package uce

import "errors"

const (
	// ContractVersion is pinned on every wire request. Legacy versions keep
	// their original parser and are never silently reinterpreted.
	ContractVersion = "uce-1"

	ToolName = "taskdeck_edit"

	MaxPayloadBytes = 128 << 10
	MaxOperations   = 256
	MaxContentLines = 20000
	MaxContentBytes = 4 << 20
	MaxPathBytes    = 512
	MaxStringBytes  = 64 << 10
	MaxRefIDBytes   = 32
	MaxExpansion    = 64 << 20
)

var (
	ErrInvalidPayload = errors.New("invalid UCE payload")
	ErrUnsupported    = errors.New("unsupported UCE operation")
	ErrRefExpired     = errors.New("UCE reference expired")
	ErrScopeDenied    = errors.New("UCE reference scope denied")
	ErrConflict       = errors.New("conflicting UCE operations")
)

// ErrorCode is a stable machine-readable diagnostic returned in compact tool
// feedback. It intentionally avoids embedding arbitrary model/source text.
type ErrorCode string

const (
	CodeSyntax           ErrorCode = "UCE_SYNTAX"
	CodeUnknownOp        ErrorCode = "UCE_UNKNOWN_OP"
	CodeLimit            ErrorCode = "UCE_LIMIT"
	CodeBadReference     ErrorCode = "UCE_BAD_REF"
	CodeScope            ErrorCode = "UCE_SCOPE"
	CodeDrift            ErrorCode = "UCE_DRIFT"
	CodeUnsupported      ErrorCode = "UCE_UNSUPPORTED"
	CodeConflict         ErrorCode = "UCE_CONFLICT"
	CodeRefExpired       ErrorCode = "UCE_REF_EXPIRED"
	CodeUnseen           ErrorCode = "UCE_UNSEEN"
	CodeCommandDenied    ErrorCode = "UCE_COMMAND_DENIED"
	CodeSyntaxRegression ErrorCode = "UCE_SYNTAX_REGRESSION"
	CodeNoChange ErrorCode = "UCE_NO_CHANGE"
	CodeBoundaryEcho ErrorCode = "UCE_BOUNDARY_ECHO"
	CodeStaleCandidate ErrorCode = "UCE_STALE_CANDIDATE"
	CodePredecessor ErrorCode = "UCE_PREDECESSOR"
)

// UCError carries an exact operation/line position without leaking file
// contents into model-visible feedback.
type UCError struct {
	Code ErrorCode `json:"code"`
	Line int       `json:"line,omitempty"`
	Op   string    `json:"op,omitempty"`
	Msg  string    `json:"msg"`
	// NoChangeSHA256 is a compiler-derived semantic identity, never a native receipt.
	NoChangeSHA256 string `json:"no_change_sha256,omitempty"`
	StaleMapping *StaleCandidate `json:"stale_mapping,omitempty"`
}

func (e *UCError) Error() string { return string(e.Code) + ": " + e.Msg }

func newError(code ErrorCode, line int, op, msg string) *UCError {
	return &UCError{Code: code, Line: line, Op: op, Msg: msg}
}

// OpKind enumerates every v1 operation. Unknown opcodes are rejected; there
// is deliberately no generic Python escape hatch.
type OpKind string

const (
	OpSelect     OpKind = "@"
	OpReplace    OpKind = "r"
	OpInsert     OpKind = "i"
	OpAfter      OpKind = "a"
	OpDelete     OpKind = "d"
	OpSubstitute OpKind = "s"
	OpCreate     OpKind = "c"
	OpWrite      OpKind = "w"
	OpRemove     OpKind = "rm"
	OpCopy       OpKind = "cp"
	OpMove       OpKind = "mv"
	OpCut        OpKind = "cut"
	OpPaste      OpKind = "paste"
	OpKeep       OpKind = "keep"
	OpUse        OpKind = "use"
	OpEnd        OpKind = "end"
	OpCompose    OpKind = "compose"
	OpWrap       OpKind = "wrap"
	OpUnwrap     OpKind = "unwrap"
	OpIndent     OpKind = "indent"
	OpComment    OpKind = "comment"
	OpUncomment  OpKind = "uncomment"
	OpBody       OpKind = "body"
	OpImport     OpKind = "import"
	OpFormat     OpKind = "format"
	OpSwap       OpKind = "swap"
	OpRestore    OpKind = "restore"
	OpRename     OpKind = "rename"
	OpBulk       OpKind = "sr"
	OpBulkRegex  OpKind = "srx"
	OpRev        OpKind = "rev"
	OpDrop       OpKind = "drop"
	OpSet        OpKind = "set"
	OpAdd        OpKind = "add"
	OpRun        OpKind = "run"
	OpCheck      OpKind = "check"
)

// RefKind distinguishes immutable snapshot (F), verified symbol/range (H),
// exact search result (Q), stored proposal (P) and command profile (X).
type RefKind byte

const (
	RefFile     RefKind = 'F'
	RefHandle   RefKind = 'H'
	RefSearch   RefKind = 'Q'
	RefProposal RefKind = 'P'
	RefCommand  RefKind = 'X'
	RefOp       RefKind = 'O'
)

// Ref is a short namespace-local handle. Full identity and provenance live in
// the server-side registry; a model-supplied ID is never trusted as a hash.
type Ref struct {
	Kind RefKind `json:"kind"`
	ID   string  `json:"id"`
}

func (r Ref) String() string { return string(r.Kind) + r.ID }

// ParseRef validates and parses a short handle such as F7, Pabc123 or X1.
func ParseRef(raw string) (Ref, bool) {
	return parseRef(raw)
}

func parseRef(raw string) (Ref, bool) {
	if len(raw) < 2 || len(raw) > 1+MaxRefIDBytes {
		return Ref{}, false
	}
	switch raw[0] {
	case 'F', 'H', 'Q', 'P', 'X', 'O':
	default:
		return Ref{}, false
	}
	for i := 1; i < len(raw); i++ {
		c := raw[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
			return Ref{}, false
		}
	}
	return Ref{Kind: RefKind(raw[0]), ID: raw[1:]}, true
}

// Span is a 1-based inclusive immutable snapshot coordinate. All coordinates
// in one proposal refer to the original snapshot; earlier edits never shift
// later coordinates.
type Span struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// Target identifies a snapshot and a range within it. F7:100:299 is explicit;
// F7:100 is a single line; F7 alone means the whole verified file.
type Target struct {
	Ref    Ref  `json:"ref"`
	Span   Span `json:"span"`
	Whole  bool `json:"whole,omitempty"`
	After  bool `json:"after,omitempty"`
	Before bool `json:"before,omitempty"`
	End    bool `json:"end,omitempty"`
	Block  bool `json:"block,omitempty"`
}

// Operation is the canonical, immutable IR record produced by Parse. Args are
// typed by OpKind; Content is literal UTF-8 text with framing stripped.
type Operation struct {
	ID      string      `json:"id"`
	Kind    OpKind      `json:"kind"`
	Line    int         `json:"line"`
	Target  *Target     `json:"target,omitempty"`
	Source  *Target     `json:"source,omitempty"`
	Path    string      `json:"path,omitempty"`
	Strings []string    `json:"strings,omitempty"`
	Refs    []Ref       `json:"refs,omitempty"`
	Content string      `json:"content,omitempty"`
	Ops     []Operation `json:"ops,omitempty"`
	Profile string      `json:"profile,omitempty"`
	Argv    []string    `json:"argv,omitempty"`
}

// Proposal is a parsed but not yet resolved edit. Original is preserved for
// digest binding; resolution requires the server-side reference registry.
type Proposal struct {
	Version  string      `json:"version"`
	Original string      `json:"original,omitempty"`
	Ops      []Operation `json:"ops"`
	Guards   []string    `json:"guards,omitempty"`
	Revision *Ref        `json:"revision,omitempty"`
	Command  *Operation  `json:"command,omitempty"`
	Check           *Operation          `json:"check,omitempty"`
	PreviousFailure *PreviousFailureDecl `json:"previous_failure,omitempty"`
}

// PreviousFailureDecl declares how a successor handles an unresolved failed PATCH.
type PreviousFailureDecl struct {
	Action    string `json:"action"`
	PatchFile string `json:"patch_file,omitempty"`
	PatchID   string `json:"patch_id,omitempty"`
	Reason    string `json:"reason"`
}

// CommandSpec is the server-resolved, owner-approved profile used for a native
// post_patch command. The fingerprint binds the exact profile+argv at compile
// time; the native executor still owns execution and failure semantics.
type CommandSpec struct {
	Argv      []string `json:"argv"`
	Cwd       string   `json:"cwd"`
	Timeout   int      `json:"timeout_seconds"`
	Fingerprint string `json:"fingerprint"`
}
