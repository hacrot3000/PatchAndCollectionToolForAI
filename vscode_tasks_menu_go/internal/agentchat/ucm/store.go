package ucm

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Store persists UCM metadata only. Source bytes, full receipts and archives
// stay in the native TaskDeck artifact store; no model-supplied ref can add,
// rebind or widen an entry.
type Store struct {
	mu      sync.Mutex
	path    string
	records map[string]StoredScope
}

type StoredScope struct {
	Scope   Scope                       `json:"scope"`
	Handles []Handle                    `json:"handles"`
	Files   map[string][]EvidenceFile   `json:"files,omitempty"`
	Actions map[string][]EvidenceAction `json:"actions,omitempty"`
	NextIDs map[string]uint64           `json:"next_ids,omitempty"`
}

type storeFile struct {
	Version int                    `json:"version"`
	Scopes  map[string]StoredScope `json:"scopes"`
}

const storeVersion = 1

var openStores sync.Map

// OpenStore reuses one process-local Store per workspace so concurrent Agent
// Chat and run collectors share the same mutex and high-water metadata.
func OpenStore(root string) (*Store, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if cached, ok := openStores.Load(abs); ok {
		return cached.(*Store), nil
	}
	s, err := NewStore(abs)
	if err != nil {
		return nil, err
	}
	actual, _ := openStores.LoadOrStore(abs, s)
	return actual.(*Store), nil
}

func NewStore(root string) (*Store, error) {
	if root == "" {
		return nil, errors.New("UCM store root is required")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(abs, "ucm")
	if err := privateDir(dir); err != nil {
		return nil, err
	}
	s := &Store{path: filepath.Join(dir, "registry.json"), records: map[string]StoredScope{}}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func privateDir(p string) error {
	if err := os.Mkdir(p, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	info, err := os.Lstat(p)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("unsafe UCM registry directory")
	}
	return nil
}

func (s *Store) load() error {
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var f storeFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return err
	}
	if f.Version != storeVersion || f.Scopes == nil {
		return errors.New("unsupported UCM registry version")
	}
	s.records = f.Scopes
	return nil
}

func (s *Store) saveLocked() error {
	f := storeFile{Version: storeVersion, Scopes: s.records}
	raw, err := json.Marshal(f)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".registry-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, s.path)
}

// Publish validates native evidence and stores immutable handles. Existing
// handles never change; a conflicting identity is rejected instead of rebinding.
func (s *Store) Publish(scope Scope, e Evidence) ([]Handle, error) {
	if s == nil {
		return nil, fmt.Errorf("%w: store unavailable", ErrExpired)
	}
	if err := Validate(e, scope); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := ScopeID(scope)
	rec, ok := s.records[key]
	if !ok {
		rec = StoredScope{Scope: scope, Files: map[string][]EvidenceFile{}, Actions: map[string][]EvidenceAction{}}
	}
	if rec.NextIDs == nil {
		rec.NextIDs = map[string]uint64{}
	}
	byRef := map[string]Handle{}
	for _, h := range rec.Handles {
		byRef[h.Ref] = h
	}
	put := func(h Handle) {
		byRef[h.Ref] = h
		rec.Handles = append(rec.Handles, h)
	}
	newRef := func(kind byte) string {
		counterKey := string([]byte{kind})
		for {
			rec.NextIDs[counterKey]++
			ref := counterKey + strconv.FormatUint(rec.NextIDs[counterKey], 10)
			if _, exists := byRef[ref]; !exists {
				return ref
			}
		}
	}
	var cHandle Handle
	for _, h := range rec.Handles {
		if h.Kind == RefCollection && h.CollectionID == e.CollectionID {
			if h.SHA256 != e.ReceiptID || h.Scope != scope || h.ArtifactPath != e.ArtifactPath {
				return nil, fmt.Errorf("%w: collection handle identity conflict", ErrScope)
			}
			cHandle = h
			break
		}
	}
	if cHandle.Ref == "" {
		cRef := newRef(RefCollection)
		cHandle = Handle{Ref: cRef, Kind: RefCollection, CollectionID: e.CollectionID, ArtifactPath: e.ArtifactPath, Status: e.Status, Scope: scope, SHA256: e.ReceiptID, Verified: true, Complete: !e.ResourceIncomplete}
		put(cHandle)
		rec.Actions[cRef] = e.Actions
		rec.Files[cRef] = append([]EvidenceFile(nil), e.Files...)
	}
	dirs := map[string][]EvidenceFile{}
	for _, f := range e.Files {
		dir := path.Dir(f.Path)
		if dir == "" || dir == "." {
			dir = "/"
		}
		dirs[dir] = append(dirs[dir], f)
	}
	names := make([]string, 0, len(dirs))
	for d := range dirs {
		names = append(names, d)
	}
	sort.Strings(names)
	out := []Handle{cHandle}
	for _, dir := range names {
		var dirHandle Handle
		for _, h := range rec.Handles {
			if h.Kind == RefDirectory && h.Path == dir {
				if h.Scope != scope {
					return nil, fmt.Errorf("%w: directory handle scope conflict", ErrScope)
				}
				dirHandle = h
				break
			}
		}
		if dirHandle.Ref == "" {
			ref := newRef(RefDirectory)
			dirHandle = Handle{Ref: ref, Kind: RefDirectory, Path: dir, Scope: scope, SHA256: sumScopeDir(scope, dir), Verified: true}
			put(dirHandle)
			rec.Files[ref] = dirs[dir]
			rec.Actions[ref] = e.Actions
		}
		out = append(out, dirHandle)
	}
	for _, action := range e.Actions {
		if action.ArchivePath == "" {
			continue
		}
		var logHandle Handle
		for _, h := range rec.Handles {
			if h.Kind == RefLog && h.CollectionID == e.CollectionID && h.ActionIndex == action.Index {
				logHandle = h
				break
			}
		}
		if logHandle.Ref == "" {
			ref := newRef(RefLog)
			logHandle = Handle{Ref: ref, Kind: RefLog, CollectionID: e.CollectionID, ActionIndex: action.Index, ArchivePath: action.ArchivePath, ArtifactPath: e.ArtifactPath, Status: e.Status, Scope: scope, SHA256: e.ReceiptID, Verified: true, Complete: !e.ResourceIncomplete && !action.Truncated}
			put(logHandle)
		}
		out = append(out, logHandle)
	}
	s.records[key] = rec
	if err := s.saveLocked(); err != nil {
		return nil, err
	}
	return out, nil
}

func sumScopeDir(scope Scope, dir string) string {
	return sha256Hex(scope.Workspace + "\x00" + scope.ProjectID + "\x00" + dir)
}

// Project resolves D<id>/<relative> to an exact stored file. A bare D handle
// never expands a whole directory: each read still needs an exact file path.
func (s *Store) Project(scope Scope, expr string) ([]string, error) {
	if s == nil {
		return nil, fmt.Errorf("%w: store unavailable", ErrExpired)
	}
	refExpr := expr
	if slash := strings.IndexByte(expr, '/'); slash >= 0 {
		refExpr = expr[:slash]
	}
	kind, id, ok := ParseRef(refExpr)
	if !ok || kind != RefDirectory {
		return nil, fmt.Errorf("%w: expression requires D handle", ErrInvalid)
	}
	ref := string(kind) + id
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.records[ScopeID(scope)]
	if !ok {
		return nil, fmt.Errorf("%w: unknown registry scope", ErrExpired)
	}
	var h Handle
	found := false
	for _, item := range rec.Handles {
		if item.Ref == ref {
			h, found = item, true
			break
		}
	}
	if !found || h.Kind != RefDirectory || h.Scope != scope {
		return nil, fmt.Errorf("%w: unknown or external %s", ErrExpired, ref)
	}
	files, ok := rec.Files[ref]
	if !ok {
		return nil, fmt.Errorf("%w: no verified files for %s", ErrExpired, ref)
	}
	i := strings.IndexByte(expr, '/')
	if i < 0 {
		return nil, fmt.Errorf("%w: bare D handle does not expand a subtree", ErrInvalid)
	}
	want := pathJoin(h.Path, expr[i+1:])
	out := []string{}
	for _, f := range files {
		if f.Path == want {
			out = append(out, f.Path)
		}
	}
	return out, nil
}

// LookupHandle returns one immutable handle only from its exact scope.
func (s *Store) LookupHandle(scope Scope, ref string) (Handle, error) {
	if s == nil {
		return Handle{}, fmt.Errorf("%w: store unavailable", ErrExpired)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.records[ScopeID(scope)]
	if !ok {
		return Handle{}, fmt.Errorf("%w: unknown registry scope", ErrExpired)
	}
	for _, h := range rec.Handles {
		if h.Ref == ref && h.Scope == scope {
			return h, nil
		}
	}
	return Handle{}, fmt.Errorf("%w: unknown or external handle", ErrExpired)
}

// CollectionFiles returns exact files bound to one C receipt. Partial or
// unknown collections fail closed so guard cannot imply full verification.
func (s *Store) CollectionFiles(scope Scope, ref string) ([]EvidenceFile, bool, error) {
	if s == nil {
		return nil, false, fmt.Errorf("%w: store unavailable", ErrExpired)
	}
	kind, _, ok := ParseRef(ref)
	if !ok || kind != RefCollection {
		return nil, false, fmt.Errorf("%w: guard requires a C collection handle", ErrInvalid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.records[ScopeID(scope)]
	if !ok {
		return nil, false, fmt.Errorf("%w: unknown registry scope", ErrExpired)
	}
	var handle Handle
	for _, h := range rec.Handles {
		if h.Ref == ref {
			handle = h
			break
		}
	}
	if handle.Ref == "" || handle.Kind != RefCollection || handle.Scope != scope {
		return nil, false, fmt.Errorf("%w: unknown collection handle %s", ErrExpired, ref)
	}
	files := append([]EvidenceFile(nil), rec.Files[ref]...)
	if len(files) == 0 {
		return nil, false, fmt.Errorf("%w: collection handle has no verified files", ErrInvalid)
	}
	return files, handle.Complete, nil
}

// CollectionActions returns the exact native action set bound to a C handle.
// A partial/incomplete receipt is returned with its flag intact and must never
// be interpreted as full verification.
func (s *Store) CollectionActions(scope Scope, ref string) ([]EvidenceAction, bool, error) {
	if s == nil {
		return nil, false, fmt.Errorf("%w: store unavailable", ErrExpired)
	}
	kind, _, ok := ParseRef(ref)
	if !ok || kind != RefCollection {
		return nil, false, fmt.Errorf("%w: action lookup requires a C handle", ErrInvalid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.records[ScopeID(scope)]
	if !ok {
		return nil, false, fmt.Errorf("%w: unknown registry scope", ErrExpired)
	}
	var handle Handle
	for _, h := range rec.Handles {
		if h.Ref == ref {
			handle = h
			break
		}
	}
	if handle.Ref == "" || handle.Kind != RefCollection || handle.Scope != scope {
		return nil, false, fmt.Errorf("%w: unknown collection handle %s", ErrExpired, ref)
	}
	return append([]EvidenceAction(nil), rec.Actions[ref]...), handle.Complete, nil
}

// Handles returns visible handles for one exact scope, newest publication
// first. No bytes or digests of source files are exposed.
func (s *Store) Handles(scope Scope) []Handle {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.records[ScopeID(scope)]
	if !ok {
		return nil
	}
	return append([]Handle(nil), rec.Handles...)
}
