// Package ucm implements the UCP metadata/reference layer shared by UCC
// collection and UCR result projection. D is a current directory locator, C is
// an immutable collection receipt. Neither grants reading a whole subtree or
// proves full file coverage. All handles are derived from verified native
// evidence and stay scoped to one owner/workspace/session/project/run.
package ucm

import (
	"errors"
	"fmt"
	"path"
	"strings"
)

const ContractVersion = "ucm-1"

const (
	RefDirectory  = 'D'
	RefCollection = 'C'
	RefReceipt    = 'R'
	RefLog        = 'L'
	MaxRefIDBytes = 32
	MaxPaths      = 4096
	MaxPathBytes  = 512
)

var (
	ErrInvalid = errors.New("invalid UCM evidence")
	ErrScope   = errors.New("UCM reference scope mismatch")
	ErrExpired = errors.New("UCM reference expired")
)

// Scope is the immutable identity attached to every emitted reference. It is
// captured from the trusted server request, never from model-supplied text.
type Scope struct {
	Owner      string `json:"owner,omitempty"`
	Workspace  string `json:"workspace,omitempty"`
	SessionID  string `json:"session_id,omitempty"`
	ProjectKey string `json:"project_key,omitempty"`
	ProjectID  string `json:"project_id,omitempty"`
	RunID      string `json:"run_id,omitempty"`
	ProviderID string `json:"provider_id,omitempty"`
}

// Evidence is the verified native COLLECTION_MANIFEST projection used to
// publish handles. Empty identity fields are rejected so no handle can be
// created from an unverified or unscoped observation.
type Evidence struct {
	CollectionID       string           `json:"collection_id"`
	ReceiptID          string           `json:"receipt_id"`
	ArtifactPath       string           `json:"artifact_path,omitempty"`
	Status             string           `json:"status"`
	ProjectKey         string           `json:"project_key,omitempty"`
	ProjectID          string           `json:"project_id,omitempty"`
	Files              []EvidenceFile   `json:"files,omitempty"`
	Actions            []EvidenceAction `json:"actions,omitempty"`
	ResourceIncomplete bool             `json:"resource_incomplete,omitempty"`
}

type EvidenceFile struct {
	Path         string `json:"path"`
	SHA256       string `json:"sha256"`
	Size         int64  `json:"size"`
	SourceAction int    `json:"source_action"`
}

type EvidenceAction struct {
	Index        int      `json:"index"`
	Type         string   `json:"type"`
	Title        string   `json:"title,omitempty"`
	ArchivePath  string   `json:"archive_path,omitempty"`
	Truncated    bool     `json:"truncated,omitempty"`
	LineProof    bool     `json:"line_proof,omitempty"`
	UCELocalOnly bool     `json:"uce_local_only,omitempty"`
	Lineage      []string `json:"lineage,omitempty"`
}

// Handle is a short lookup key. Full identity, digest and scope stay in the
// private registry; the model never supplies or validates the digest itself.
type Handle struct {
	Ref          string `json:"ref"`
	Kind         byte   `json:"kind"`
	Path         string `json:"path,omitempty"`
	CollectionID string `json:"collection_id,omitempty"`
	ActionIndex  int    `json:"action_index,omitempty"`
	ArchivePath  string `json:"archive_path,omitempty"`
	ArtifactPath string `json:"artifact_path,omitempty"`
	Status       string `json:"status,omitempty"`
	Scope        Scope  `json:"scope"`
	SHA256       string `json:"sha256,omitempty"`
	Verified     bool   `json:"verified"`
	Complete     bool   `json:"complete,omitempty"`
}

func (h Handle) String() string { return h.Ref }

func ParseRef(raw string) (byte, string, bool) {
	if len(raw) < 2 || len(raw) > 1+MaxRefIDBytes {
		return 0, "", false
	}
	switch raw[0] {
	case RefDirectory, RefCollection, RefReceipt, RefLog:
	default:
		return 0, "", false
	}
	for i := 1; i < len(raw); i++ {
		c := raw[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
			return 0, "", false
		}
	}
	return raw[0], raw[1:], true
}

func validatePath(p string) error {
	if p == "" || len(p) > MaxPathBytes || strings.ContainsRune(p, 0) {
		return fmt.Errorf("%w: invalid path", ErrInvalid)
	}
	if strings.HasPrefix(p, "/") || strings.Contains(p, "..") || strings.Contains(p, "\\") {
		return fmt.Errorf("%w: path must be project-relative", ErrScope)
	}
	return nil
}

func validDigest(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// Validate rejects evidence that cannot safely back a handle. Directory
// handles require at least one exact file path; collection handles require an
// exact receipt and collection identity.
func Validate(e Evidence, scope Scope) error {
	if strings.TrimSpace(e.CollectionID) == "" || strings.TrimSpace(e.ReceiptID) == "" || strings.TrimSpace(e.Status) == "" {
		return fmt.Errorf("%w: collection, receipt and status required", ErrInvalid)
	}
	if len(e.Files) == 0 && len(e.Actions) == 0 {
		return fmt.Errorf("%w: no verified file or action evidence", ErrInvalid)
	}
	if scope.Workspace == "" && scope.SessionID == "" {
		return fmt.Errorf("%w: registry scope required", ErrScope)
	}
	if e.ArtifactPath != "" && (!validDigest(e.ReceiptID) || scope.Owner == "" || scope.Workspace == "" || scope.SessionID == "") {
		return fmt.Errorf("%w: exact receipt requires digest and conversation scope", ErrInvalid)
	}
	if e.ProjectKey != "" && scope.ProjectKey != "" && e.ProjectKey != scope.ProjectKey {
		return fmt.Errorf("%w: project key", ErrScope)
	}
	if e.ProjectID != "" && scope.ProjectID != "" && e.ProjectID != scope.ProjectID {
		return fmt.Errorf("%w: project id", ErrScope)
	}
	if len(e.Files) > MaxPaths {
		return fmt.Errorf("%w: too many evidence files", ErrInvalid)
	}
	for _, f := range e.Files {
		if err := validatePath(f.Path); err != nil {
			return err
		}
		if !validDigest(f.SHA256) {
			return fmt.Errorf("%w: file digest required", ErrInvalid)
		}
	}
	seenActions := map[int]bool{}
	seenReports := map[string]bool{}
	for _, a := range e.Actions {
		if a.Index < 1 || seenActions[a.Index] || strings.ContainsAny(a.Type, "\x00\r\n") {
			return fmt.Errorf("%w: invalid or duplicate action evidence", ErrInvalid)
		}
		seenActions[a.Index] = true
		if a.ArchivePath == "" {
			continue
		}
		clean := path.Clean(a.ArchivePath)
		if clean != a.ArchivePath || !strings.HasPrefix(clean, "reports/") || strings.ContainsAny(clean, "\\\x00\r\n") || seenReports[clean] {
			return fmt.Errorf("%w: unsafe or duplicate native report member", ErrScope)
		}
		seenReports[clean] = true
	}
	return nil
}
