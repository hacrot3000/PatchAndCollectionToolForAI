package ucm

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"sort"
	"strconv"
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
	nextIDs map[byte]uint64
}

func NewRegistry(scope Scope) *Registry {
	return &Registry{scope: scope, handles: map[string]Handle{}, files: map[string][]EvidenceFile{}, actions: map[string][]EvidenceAction{}, nextIDs: map[byte]uint64{}}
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
	var collectionHandle Handle
	for _, h := range r.handles {
		if h.Kind == RefCollection && h.CollectionID == e.CollectionID {
			if h.Scope != r.scope || h.SHA256 != e.ReceiptID {
				return nil, fmt.Errorf("%w: collection handle identity conflict", ErrScope)
			}
			collectionHandle = h
			break
		}
	}
	if collectionHandle.Ref == "" {
		ref := r.nextRef(RefCollection)
		collectionHandle = Handle{Ref: ref, Kind: RefCollection, CollectionID: e.CollectionID, Status: e.Status, Scope: r.scope, SHA256: e.ReceiptID, Verified: true, Complete: !e.ResourceIncomplete}
		r.handles[ref] = collectionHandle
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
	out := []Handle{collectionHandle}
	for _, dir := range names {
		var dirHandle Handle
		for _, h := range r.handles {
			if h.Kind == RefDirectory && h.Path == dir {
				if h.Scope != r.scope {
					return nil, fmt.Errorf("%w: directory handle scope conflict", ErrScope)
				}
				dirHandle = h
				break
			}
		}
		if dirHandle.Ref == "" {
			ref := r.nextRef(RefDirectory)
			digest := sha256.Sum256([]byte(r.scope.Workspace + "\x00" + dir))
			dirHandle = Handle{Ref: ref, Kind: RefDirectory, Path: dir, Scope: r.scope, SHA256: hex.EncodeToString(digest[:]), Verified: true}
			r.handles[ref] = dirHandle
		}
		r.files[dirHandle.Ref] = dirs[dir]
		r.actions[dirHandle.Ref] = e.Actions
		out = append(out, dirHandle)
	}
	for _, action := range e.Actions {
		if action.ArchivePath == "" {
			continue
		}
		var logHandle Handle
		for _, h := range r.handles {
			if h.Kind == RefLog && h.CollectionID == e.CollectionID && h.ActionIndex == action.Index {
				logHandle = h
				break
			}
		}
		if logHandle.Ref == "" {
			ref := r.nextRef(RefLog)
			logHandle = Handle{Ref: ref, Kind: RefLog, CollectionID: e.CollectionID, ActionIndex: action.Index, ArchivePath: action.ArchivePath, Status: e.Status, Scope: r.scope, SHA256: e.ReceiptID, Verified: true, Complete: !e.ResourceIncomplete && !action.Truncated}
			r.handles[ref] = logHandle
		}
		out = append(out, logHandle)
	}
	r.actions[collectionHandle.Ref] = e.Actions
	return out, nil
}

func (r *Registry) nextRef(kind byte) string {
	for {
		r.nextIDs[kind]++
		ref := string(kind) + strconv.FormatUint(r.nextIDs[kind], 10)
		if _, exists := r.handles[ref]; !exists {
			return ref
		}
	}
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
		if h.Kind == RefCollection {
			continue
		}
		part := h.Ref
		if h.Kind == RefDirectory && h.Path != "" {
			part += "=" + h.Path
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, " ")
}
