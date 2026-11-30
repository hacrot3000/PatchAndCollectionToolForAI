package uce

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"
)

// RegistryScope isolates references by owner, conversation/run, workspace and
// provider binding. Handles are never global and never cross conversations.
type RegistryScope struct {
	Owner      string `json:"owner"`
	SessionID  string `json:"session_id"`
	Workspace  string `json:"workspace"`
	RunID      string `json:"run_id,omitempty"`
	ProviderID string `json:"provider_id,omitempty"`
	Contract   string `json:"contract"`
}

// RegisteredRef is immutable metadata for one short handle. The source bytes
// are stored separately in a CAS artifact under the TaskDeck workspace.
type RegisteredRef struct {
	Ref           Ref               `json:"ref"`
	Scope         RegistryScope     `json:"scope"`
	Kind          string            `json:"kind"`
	Path          string            `json:"path,omitempty"`
	FullSHA256    string            `json:"full_sha256"`
	Bytes         int               `json:"bytes"`
	Coverage      Coverage          `json:"coverage"`
	Origin        string            `json:"origin"`
	Receipt       string            `json:"receipt,omitempty"`
	CreatedAt     time.Time         `json:"created_at"`
	ExpiresAt     time.Time         `json:"expires_at"`
	Pinned        bool              `json:"pinned"`
	Counters      int               `json:"counters,omitempty"`
	SymbolName    string            `json:"symbol_name,omitempty"`
	Language      string            `json:"language,omitempty"`
	SearchLiteral string            `json:"search_literal,omitempty"`
	SearchPattern string            `json:"search_pattern,omitempty"`
	SearchRegex   bool              `json:"search_regex,omitempty"`
	Matches       map[string][]Span `json:"matches,omitempty"`
	SourceRefs map[string]Ref `json:"source_refs,omitempty"`
	Complete      bool              `json:"complete,omitempty"`
	ProfileID     string            `json:"profile_id,omitempty"`
	Argv          []string          `json:"argv,omitempty"`
}

type registryFile struct {
	Version int             `json:"version"`
	Refs    []RegisteredRef `json:"refs"`
	NextID  uint64          `json:"next_id,omitempty"`
}

// Registry persists compact reference metadata and immutable CAS artifacts.
// It is intentionally not a source reader: producers must already have native
// COLLECT evidence for every registered file.
type Registry struct {
	mu      sync.Mutex
	root    string
	ttl     time.Duration
	maxRefs int
	refs    map[Ref]RegisteredRef
	nextID uint64
}

func NewRegistry(root string, ttl time.Duration, maxRefs int) (*Registry, error) {
	if root == "" || ttl <= 0 {
		return nil, errors.New("invalid UCE registry configuration")
	}
	if maxRefs <= 0 || maxRefs > 8192 {
		maxRefs = 1024
	}
	r := &Registry{root: root, ttl: ttl, maxRefs: maxRefs, refs: map[Ref]RegisteredRef{}}
	if err := os.MkdirAll(filepath.Join(root, "uce", "artifacts"), 0o755); err != nil {
		return nil, err
	}
	path := r.metadataPath()
	b, err := os.ReadFile(path)
	if err == nil {
		var stored registryFile
		if json.Unmarshal(b, &stored) != nil || stored.Version != 1 {
			return nil, errors.New("UCE registry unreadable; refusing to reuse reference namespace")
		}
		r.nextID = stored.NextID
		for _, ref := range stored.Refs {
			if _, exists := r.refs[ref.Ref]; exists { return nil, errors.New("duplicate durable UCE reference") }
			r.refs[ref.Ref] = ref
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return r, nil
}

func (r *Registry) metadataPath() string {
	return filepath.Join(r.root, "uce", "registry.json")
}

func (r *Registry) artifactPath(digest string) string {
	return filepath.Join(r.root, "uce", "artifacts", digest[:2], digest)
}

// Register stores a snapshot with its exact full digest and delivered
// coverage. Only authoritative COLLECT producers may call this method.
func (r *Registry) Register(scope RegistryScope, kind RefKind, path string, data []byte, coverage Coverage, origin, receipt string, pin bool) (Ref, error) {
	if scope.Contract != ContractVersion || origin == "" {
		return Ref{}, errors.New("invalid UCE reference origin")
	}
	if !utf8Valid(data) {
		return Ref{}, errors.New("UCE snapshot is not UTF-8 text")
	}
	digest := digestBytes(data)
	if coverage.Digest != "" && coverage.Digest != digest {return Ref{},errors.New("UCE coverage digest mismatch")}
	coverage.Digest=digest
	if len(coverage.Ranges)>8192{return Ref{},errors.New("UCE coverage range limit exceeded")}
	lineCount:=len(rawLines(data))
	for _,span:=range coverage.Ranges {
		if span.Start<1||span.End<span.Start||span.End>lineCount{return Ref{},errors.New("invalid UCE coverage range")}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.evictLocked(time.Now())
	for ref,prior:=range r.refs{
		if ref.Kind==kind&&sameScope(prior.Scope,scope)&&prior.Path==filepath.ToSlash(path)&&prior.FullSHA256==digest&&prior.Origin==origin&&prior.Receipt==receipt&&prior.Coverage.ProofVersion==coverage.ProofVersion&&prior.Coverage.Full==coverage.Full&&equalSpans(prior.Coverage.Ranges,coverage.Ranges)&&time.Now().Before(prior.ExpiresAt){return ref,nil}
	}
	if !r.makeRoomLocked(){return Ref{},errors.New("UCE registry capacity exhausted by pinned references")}
	id := r.allocateLocked(kind)
	if id == "" { return Ref{}, errors.New("UCE reference namespace exhausted") }
	ref := Ref{Kind: kind, ID: id}
	now := time.Now().UTC()
	entry := RegisteredRef{
		Ref: ref, Scope: scope, Kind: "snapshot", Path: filepath.ToSlash(path),
		FullSHA256: digest, Bytes: len(data), Coverage: coverage, Origin: origin,
		Receipt: receipt, CreatedAt: now, ExpiresAt: now.Add(r.ttl), Pinned: pin,
	}
	stored := r.artifactPath(digest)
	if _, err := os.Stat(stored); errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(stored), 0o755); err != nil {
			return Ref{}, err
		}
		tmp, err := os.CreateTemp(filepath.Dir(stored), ".uce-*")
		if err != nil {
			return Ref{}, err
		}
		if _, err = tmp.Write(data); err != nil {
			tmp.Close()
			os.Remove(tmp.Name())
			return Ref{}, err
		}
		if err = tmp.Sync(); err != nil {
			tmp.Close()
			os.Remove(tmp.Name())
			return Ref{}, err
		}
		if err = tmp.Close(); err != nil {
			os.Remove(tmp.Name())
			return Ref{}, err
		}
		if err = os.Rename(tmp.Name(), stored); err != nil {
			os.Remove(tmp.Name())
			return Ref{}, err
		}
	}
	r.refs[ref] = entry
	if err := r.saveLocked(); err != nil {
		delete(r.refs, ref)
		return Ref{}, err
	}
	return ref, nil
}

// RegisterRecord stores search/symbol/profile metadata without source bytes.
func (r *Registry) RegisterRecord(scope RegistryScope, ref Ref, entry RegisteredRef) error {
	if ref.ID == "" || scope.Contract != ContractVersion {
		return errors.New("invalid UCE record")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now().UTC()
	if _,exists:=r.refs[ref];exists { return errors.New("UCE record identity already allocated") }
	entry.Ref = ref
	entry.Scope = scope
	entry.CreatedAt = now
	entry.ExpiresAt = now.Add(r.ttl)
	r.refs[ref] = entry
	return r.saveLocked()
}

func equalSpans(a,b []Span)bool{
	if len(a)!=len(b){return false};for i:=range a{if a[i]!=b[i]{return false}};return true
}

func (r *Registry) makeRoomLocked() bool {
	r.evictLocked(time.Now())
	if len(r.refs)<r.maxRefs{return true}
	var oldest Ref
	var stamp time.Time
	for ref,entry:=range r.refs{
		if entry.Pinned{continue}
		if stamp.IsZero()||entry.CreatedAt.Before(stamp)||(entry.CreatedAt.Equal(stamp)&&ref.String()<oldest.String()){oldest=ref;stamp=entry.CreatedAt}
	}
	if oldest.ID==""{return false}
	delete(r.refs,oldest);return true
}

func (r *Registry) allocateLocked(kind RefKind) string {
	// All historical allocator IDs were decimal and could be reused after
	// eviction. The new namespace starts with n; persist the high-water mark
	// alongside metadata so expired handles can never name a newer snapshot.
	for r.nextID < ^uint64(0) {
		r.nextID++
		id := "n" + strconv.FormatUint(r.nextID,36)
		if _,exists:=r.refs[Ref{Kind:kind,ID:id}];!exists{return id}
	}
	return ""
}

// AllocateRecord atomically assigns a short ID and stores metadata-only
// search/symbol/profile records. Their CAS artifact is registered separately
// by the authoritative producer before this call.
func (r *Registry) AllocateRecord(scope RegistryScope, kind RefKind, entry RegisteredRef) (Ref, error) {
	if scope.Contract != ContractVersion || entry.Origin == "" || entry.FullSHA256 == "" {
		return Ref{}, errors.New("invalid UCE record")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.makeRoomLocked(){return Ref{},errors.New("UCE registry capacity exhausted by pinned references")}
	id := r.allocateLocked(kind)
	if id == "" {
		return Ref{}, errors.New("UCE reference namespace exhausted")
	}
	ref := Ref{Kind: kind, ID: id}
	entry.Ref = ref
	entry.Scope = scope
	now := time.Now().UTC()
	entry.CreatedAt = now
	entry.ExpiresAt = now.Add(r.ttl)
	r.refs[ref] = entry
	if err := r.saveLocked(); err != nil {
		delete(r.refs, ref)
		return Ref{}, err
	}
	return ref, nil
}

func validDigest(s string) bool { _,err:=hex.DecodeString(s);return err==nil&&len(s)==64 }

func utf8Valid(b []byte) bool {
	return utf8.Valid(b) && !bytes.ContainsRune(b, 0)
}

// Lookup enforces scope, contract and expiry. Pinned refs survive eviction but
// still expire explicitly with a targeted re-COLLECT suggestion.
func (r *Registry) Lookup(scope RegistryScope, ref Ref) (RegisteredRef, []byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	entry, ok := r.refs[ref]
	if !ok {
		return RegisteredRef{}, nil, newError(CodeRefExpired, 0, ref.String(), "unknown or expired reference; targeted native COLLECT required")
	}
	if !sameScope(entry.Scope, scope) {
		return RegisteredRef{}, nil, newError(CodeScope, 0, ref.String(), "reference belongs to another owner/session/workspace")
	}
	if time.Now().After(entry.ExpiresAt) {
		delete(r.refs, ref)
		_ = r.saveLocked()
		return RegisteredRef{}, nil, newError(CodeRefExpired, 0, ref.String(), "reference expired; collect the target again")
	}
	entry.Counters++
	r.refs[ref] = entry
	if entry.Kind != "" && entry.Kind != "snapshot" {
		if entry.FullSHA256 == "" {
			return RegisteredRef{}, nil, newError(CodeBadReference, 0, ref.String(), "record digest unavailable")
		}
		_ = r.saveLocked()
		return entry, nil, nil
	}
	if len(entry.FullSHA256)!=64 || !validDigest(entry.FullSHA256) { return RegisteredRef{}, nil, newError(CodeDrift,0,ref.String(),"invalid artifact digest") }
	data, err := os.ReadFile(r.artifactPath(entry.FullSHA256))
	if err != nil {
		return RegisteredRef{}, nil, newError(CodeRefExpired, 0, ref.String(), "snapshot artifact unavailable")
	}
	if digestBytes(data) != entry.FullSHA256 {
		return RegisteredRef{}, nil, newError(CodeDrift, 0, ref.String(), "snapshot artifact digest mismatch")
	}
	_ = r.saveLocked()
	return entry, data, nil
}

func sameScope(a, b RegistryScope) bool {
	// Provider/run provenance does not split an owner/session/workspace snapshot (D13).
	return a.Owner == b.Owner && a.SessionID == b.SessionID && a.Workspace == b.Workspace && a.Contract == b.Contract
}

func (r *Registry) evictLocked(now time.Time) {
	type pair struct {
		ref  Ref
		date time.Time
	}
	expired := []pair{}
	for ref, entry := range r.refs {
		if now.After(entry.ExpiresAt) && !entry.Pinned {
			expired = append(expired, pair{ref, entry.ExpiresAt})
		}
	}
	for _, item := range expired {
		delete(r.refs, item.ref)
	}
	if len(r.refs) <= r.maxRefs {
		return
	}
	all := make([]pair, 0, len(r.refs))
	for ref, entry := range r.refs {
		if !entry.Pinned {
			all = append(all, pair{ref, entry.CreatedAt})
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].date.Before(all[j].date) })
	for _, item := range all {
		if len(r.refs) <= r.maxRefs {
			break
		}
		delete(r.refs, item.ref)
	}
}

func (r *Registry) saveLocked() error {
	refs := make([]RegisteredRef, 0, len(r.refs))
	for _, entry := range r.refs {
		refs = append(refs, entry)
	}
	sort.Slice(refs, func(i, j int) bool { return refs[i].Ref.String() < refs[j].Ref.String() })
	b, err := json.MarshalIndent(registryFile{Version: 1, Refs: refs, NextID: r.nextID}, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Join(r.root, "uce"), ".registry-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(append(b, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), r.metadataPath())
}

// Pin keeps a reference used by a pending proposal/revision through compaction
// and provider switches. Unpin happens only after terminal disposition.
func (r *Registry) Pin(scope RegistryScope, ref Ref, pinned bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	entry, ok := r.refs[ref]
	if !ok || !sameScope(entry.Scope, scope) {
		return errors.New("unknown or out-of-scope UCE reference")
	}
	entry.Pinned = pinned
	r.refs[ref] = entry
	return r.saveLocked()
}

// Catalog returns a bounded, truthful set of handles for provider context.
func (r *Registry) Catalog(scope RegistryScope, limit int) []RegisteredRef {
	r.mu.Lock()
	defer r.mu.Unlock()
	if limit <= 0 || limit > 128 {
		limit = 128
	}
	r.evictLocked(time.Now())
	entries := []RegisteredRef{}
	for _, entry := range r.refs {
		if !sameScope(entry.Scope, scope) {
			continue
		}
		entry.Coverage.Ranges = nil
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Ref.String() < entries[j].Ref.String() })
	if len(entries) > limit {
		entries = entries[:limit]
	}
	return entries
}

func DigestString(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
