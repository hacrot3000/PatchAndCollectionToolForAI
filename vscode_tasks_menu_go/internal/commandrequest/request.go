// Package commandrequest contains the untrusted proposal protocol for manually
// reviewed shell requests. Parsing a proposal NEVER authorizes execution.
package commandrequest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	ToolName = "taskdeck_request_command_execution"
	MaxRequestBytes = 256 << 10
	MaxBlocks = 8
	MaxScriptBytes = 32 << 10
	MaxCaptureLines = 10000
	MaxTimeoutSeconds = 600
	MaxNoteBytes = 32 << 10
)

const Instructions = "Use taskdeck_request_command_execution for shell scripts outside the authorized native COLLECT/PATCH command lanes. Propose independent blocks with a reason, exact target and script, timeout and requested console capture. Use only an available target profile ID; never request credentials. A proposal is not permission to execute. Wait for the actual human-reviewed result; never infer approval or ask the user to paste output when this tool is available. Auto Continue and automatic feedback cannot approve or submit these requests. Format script as readable shell source with real newline characters (JSON \\n), one logical command per line, indentation, blank lines and short section comments. Do not compress independent commands onto one line with semicolons or && chains. Keep each dependent sequence, variables, exports, cd and shell functions in the same block. Set stop_on_error=true if subsequent commands require earlier commands to succeed; otherwise set stop_on_error=false to run sequentially in one shell even after ordinary nonzero exits. In stop_on_error mode TaskDeck enables shell errexit (-e); use explicit if/else or || for intentionally handled failures, and explicit pipefail for bash pipelines when required. For sequential diagnostic scripts, save $? immediately after the command and explicitly exit with the desired final status when needed. Do not use && solely to request stop-on-error; use the dedicated flag. Preserve necessary shell syntax (for example case terminators, loops, quoting, redirections and heredocs). Never split a block into per-line processes."

var identifier = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$")

type Target struct {
	Type string `json:"type"`
	ProfileID string `json:"profile_id,omitempty"`
}

type Capture struct {
	Mode string `json:"mode"`
	Lines int `json:"lines,omitempty"`
	HeadLines int `json:"head_lines,omitempty"`
	TailLines int `json:"tail_lines,omitempty"`
}

type Block struct {
	ID string `json:"id"`
	Title string `json:"title"`
	Target Target `json:"target"`
	Shell string `json:"shell"`
	Script string `json:"script"`
	// Omitted/false preserves legacy sequential shell semantics and digest.
	StopOnError bool `json:"stop_on_error,omitempty"`
	TimeoutSeconds int `json:"timeout_seconds"`
	Capture Capture `json:"capture"`
}

type Request struct {
	Title string `json:"title"`
	Reason string `json:"reason"`
	Blocks []Block `json:"blocks"`
}

func validText(s string, max int) bool {
	return len(s) <= max && utf8.ValidString(s) && !strings.ContainsRune(s, 0) && strings.TrimSpace(s) != ""
}

func validLines(n int) bool { return n > 0 && n <= MaxCaptureLines }

func (c Capture) Validate() error {
	switch c.Mode {
	case "full":
		if c.Lines == 0 && c.HeadLines == 0 && c.TailLines == 0 { return nil }
	case "head", "tail":
		if validLines(c.Lines) && c.HeadLines == 0 && c.TailLines == 0 { return nil }
	case "head_tail":
		if c.Lines == 0 && validLines(c.HeadLines) && validLines(c.TailLines) && c.HeadLines+c.TailLines <= MaxCaptureLines { return nil }
	}
	return errors.New("invalid console capture")
}

func (b Block) Validate() error {
	if !identifier.MatchString(b.ID) || !validText(b.Title, 500) || !validText(b.Script, MaxScriptBytes) {
		return errors.New("invalid block id, title or script")
	}
	switch b.Target.Type {
	case "local":
		if b.Target.ProfileID != "" { return errors.New("local target cannot specify SSH profile") }
	case "ssh":
		if !identifier.MatchString(b.Target.ProfileID) { return errors.New("SSH profile ID required") }
	default:
		return errors.New("unsupported target")
	}
	if b.Shell != "bash" && b.Shell != "sh" { return errors.New("unsupported shell") }
	if b.TimeoutSeconds < 1 || b.TimeoutSeconds > MaxTimeoutSeconds { return errors.New("invalid timeout") }
	return b.Capture.Validate()
}

func (r Request) Validate() error {
	if !validText(r.Title, 500) || !validText(r.Reason, 4000) || len(r.Blocks) < 1 || len(r.Blocks) > MaxBlocks {
		return errors.New("invalid request title, reason or block count")
	}
	seen := map[string]bool{}
	for i, b := range r.Blocks {
		if err := b.Validate(); err != nil { return fmt.Errorf("block %d: %w", i+1, err) }
		if seen[b.ID] { return errors.New("duplicate block ID") }
		seen[b.ID] = true
	}
	return nil
}

// Parse rejects unknown fields and trailing objects, and preserves exact script
// bytes after JSON decoding. No command, target or shell is ever inferred.
func Parse(raw string) (Request, error) {
	var r Request
	if len(raw) > MaxRequestBytes || !utf8.ValidString(raw) || strings.ContainsRune(raw, 0) {
		return r, errors.New("invalid or oversized proposal")
	}
	// encoding/json otherwise silently accepts duplicate object keys. Reject
	// them even if a later key would overwrite an earlier reviewed target.
	if err := uniqueKeys(raw); err != nil { return r, err }
	d := json.NewDecoder(strings.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&r); err != nil { return r, err }
	var extra any
	if d.Decode(&extra) != io.EOF { return r, errors.New("exactly one proposal required") }
	return r, r.Validate()
}

func uniqueKeys(raw string) error {
	d := json.NewDecoder(strings.NewReader(raw))
	var value func(int) error
	value = func(depth int) error {
		if depth > 16 { return errors.New("proposal nesting too deep") }
		t, err := d.Token()
		if err != nil { return err }
		switch t {
		case json.Delim('{'):
			seen := map[string]bool{}
			for d.More() {
				k, err := d.Token()
				if err != nil { return err }
				s, ok := k.(string)
				if !ok { return errors.New("invalid object key") }
				// Go JSON fields are matched case-insensitively.
				s = strings.ToLower(s)
				if seen[s] { return errors.New("duplicate object key") }
				seen[s] = true
				if err := value(depth+1); err != nil { return err }
			}
			_, err = d.Token()
			return err
		case json.Delim('['):
			for d.More() { if err := value(depth+1); err != nil { return err } }
			_, err = d.Token()
			return err
		default:
			return nil
		}
	}
	return value(0)
}

// Scope must be populated by trusted server-side identity resolution, not by
// the model. TargetRevision fingerprints the resolved executor/profile (not a
// secret or a mutable display name). Approval must be invalidated on changes.
type Scope struct {
	Owner string
	ProjectID string
	Workspace string
	Generation string
	SessionID string
	CallID string
	TargetRevision string
	TargetLabel string `json:",omitempty"` // private immutable human-reviewed executor label
	RunID string `json:",omitempty"`
	AttemptID string `json:",omitempty"`
	SnapshotID string `json:",omitempty"`
	SharedProjectID string `json:",omitempty"`
}

func (s Scope) Validate() error {
	for _, v := range []string{s.Owner,s.ProjectID,s.Workspace,s.Generation,s.SessionID,s.CallID,s.TargetRevision} {
		if !validText(v, 4096) { return errors.New("incomplete execution scope") }
	}
	if s.TargetLabel!=""&&!validText(s.TargetLabel,4096){return errors.New("invalid target label")}
	if s.SharedProjectID!=""&&!identifier.MatchString(s.SharedProjectID){return errors.New("invalid shared project binding")}
	if s.RunID!=""||s.AttemptID!=""||s.SnapshotID!=""{
		for _,v:=range []string{s.RunID,s.AttemptID,s.SnapshotID}{if !validText(v,256){return errors.New("incomplete run execution scope")}}
	}
	return nil
}

// ApprovalDigest binds the exact reviewed script and target to the live scope.
// It is not an authorization token. Only an authenticated owner action can
// store an approval; the server must re-resolve the scope before execution.
func ApprovalDigest(s Scope, b Block) (string, error) {
	if err := s.Validate(); err != nil { return "", err }
	if err := b.Validate(); err != nil { return "", err }
	p, err := json.Marshal(struct{ Version int; Scope Scope; Block Block }{1,s,b})
	if err != nil { return "", err }
	h := sha256.Sum256(p)
	return hex.EncodeToString(h[:]), nil
}
