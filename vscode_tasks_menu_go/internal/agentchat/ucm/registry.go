package ucm

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"sort"
	"strings"
)

// Registry publishes UCM handles only from verified native evidence. It is
// scoped in memory by the caller-provided Scope; durable storage is supplied by
// the existing UCE registry lifecycle, so this registry never stores bytes.
type Registry struct {
	scope   Scope
	handles map[string]Handle
	files   map[string][]EvidenceFile
	actions map[string][]EvidenceAction
}

func NewRegistry(scope Scope) *Registry {
	return &Registry{scope: scope, handles: map[string]Handle{}, files: map[string][]EvidenceFile{}, actions: map[string][]EvidenceAction{}}
}

// Publish emits C (collection receipt) plus one D per distinct verified parent
// directory. D locates a path, not a subtree authorization; C records the
// exact action set/coverage of the native receipt.
func (r *Registry) Publish(e Evidence) ([]Handle, error) {
	if r == nil {
		return nil, fmt.Errorf("%w: registry unavailable", ErrExpired)
	}
	if err := Validate(e, r.scope); err != nil {
		return nil, err
	}
	collectionRef := "C" + shortID(e.CollectionID)
	if h, ok := r.handles[collectionRef]; ok {
		if h.CollectionID != e.CollectionID || h.Scope != r.scope {
			return nil, fmt.Errorf("%w: collection handle collision", ErrScope)
		}
	} else {
		r.handles[collectionRef] = Handle{Ref: collectionRef, Kind: RefCollection, CollectionID: e.CollectionID, Status: e.Status, Scope: r.scope, SHA256: e.ReceiptID, Verified: true, Complete: !e.ResourceIncomplete}
	}
	dirs := map[string][]EvidenceFile{}
	for _, f := range e.Files {
		dir := path.Dir(f.Path)
		if dir == "." || dir == "" {
			dir = "/"
		}
		dirs[dir] = append(dirs[dir], f)
	}
	names := make([]string, 0, len(dirs))
	for name := range dirs {
		names = append(names, name)
	}
	sort.Strings(names)
	out := []Handle{r.handles[collectionRef]}
	for _, dir := range names {
		ref := "D" + shortID(dir)
		if h, ok := r.handles[ref]; ok {
			if h.Path != dir || h.Scope != r.scope {
				return nil, fmt.Errorf("%w: directory handle collision", ErrScope)
			}
		} else {
			b := sha256.Sum256([]byte(r.scope.Workspace + "\x00" + dir))
			r.handles[ref] = Handle{Ref: ref, Kind: RefDirectory, Path: dir, Scope: r.scope, SHA256: hex.EncodeToString(b[:]), Verified: true}
		}
		r.files[ref] = dirs[dir]
		r.actions[ref] = e.Actions
		out = append(out, r.handles[ref])
	}
	r.actions[collectionRef] = e.Actions
	return out, nil
}

func (r *Registry) Lookup(ref string) (Handle, bool) {
	if r == nil {
		return Handle{}, false
	}
	h, ok := r.handles[ref]
	return h, ok
}

// Files returns only exact files published for one D handle. No filesystem
// access is performed and no implicit subtree expansion is allowed.
func (r *Registry) Files(ref string) ([]EvidenceFile, bool) {
	if r == nil {
		return nil, false
	}
	h, ok := r.handles[ref]
	if !ok || h.Kind != RefDirectory {
		return nil, false
	}
	files, ok := r.files[ref]
	out := append([]EvidenceFile(nil), files...)
	return out, ok
}

func (r *Registry) Actions(ref string) ([]EvidenceAction, bool) {
	if r == nil {
		return nil, false
	}
	h, ok := r.handles[ref]
	if !ok || (h.Kind != RefCollection && h.Kind != RefDirectory) {
		return nil, false
	}
	return append([]EvidenceAction(nil), r.actions[ref]...), true
}

// Project resolves model-facing D<id>/<relative> into an exact published file.
// A bare D handle expands to no files, preventing accidental whole-subtree reads.
func (r *Registry) Project(expr, scopeID string) ([]string, error) {
	if r == nil {
		return nil, fmt.Errorf("%w: registry unavailable", ErrExpired)
	}
	refExpr := expr
	if i := strings.IndexByte(expr, '/'); i >= 0 {
		refExpr = expr[:i]
	}
	kind, id, ok := ParseRef(refExpr)
	if !ok || kind != RefDirectory {
		return nil, fmt.Errorf("%w: expression requires D handle", ErrInvalid)
	}
	ref := string(kind) + id
	h, ok := r.handles[ref]
	if !ok || h.Kind != RefDirectory {
		return nil, fmt.Errorf("%w: unknown or expired %s", ErrExpired, ref)
	}
	if _scopeID(r.scope) != scopeID {
		return nil, fmt.Errorf("%w: %s belongs to another scope", ErrScope, ref)
	}
	files, ok := r.files[ref]
	if !ok {
		return nil, fmt.Errorf("%w: no verified files for %s", ErrExpired, ref)
	}
	idx := strings.IndexByte(expr, '/')
	if idx < 0 {
		return nil, fmt.Errorf("%w: bare D handle does not expand a subtree", ErrInvalid)
	}
	want := path.Join(h.Path, expr[idx+1:])
	out := []string{}
	for _, f := range files {
		if f.Path == want {
			out = append(out, f.Path)
		}
	}
	return out, nil
}

// ScopeID is the stable identity used to check that a model expression cannot
// reuse a handle from another owner/workspace/session/project/run.
func ScopeID(s Scope) string { return _scopeID(s) }

func _scopeID(s Scope) string {
	return strings.Join([]string{s.Owner, s.Workspace, s.SessionID, s.ProjectKey, s.ProjectID, s.RunID}, "\x00")
}

func shortID(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:8])
}

func sha256Hex(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func pathJoin(base, rel string) string {
	if base == "/" {
		return strings.TrimPrefix(rel, "/")
	}
	return strings.TrimSuffix(base, "/") + "/" + strings.TrimPrefix(rel, "/")
}

// Compact renders published handles for model-visible feedback. Only the
// handle, path and completeness are emitted; hashes remain in private storage.
func Compact(handles []Handle) string {
	if len(handles) == 0 {
		return ""
	}
	parts := make([]string, 0, len(handles))
	for _, h := range handles {
		part := h.Ref
		if h.Path != "" {
			part += "=" + h.Path
		}
		if h.Kind == RefCollection && h.Status != "" {
			part += " " + strings.ToUpper(h.Status)
		}
		if !h.Complete && h.Kind == RefCollection {
			part += " PARTIAL"
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, " ")
}
