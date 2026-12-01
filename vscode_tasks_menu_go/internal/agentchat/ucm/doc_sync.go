package ucm

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// DocSyncState tracks whether an authoritative document was actually delivered
// into provider-visible context for one scope. Metadata only; bodies stay local.
type DocSyncState struct {
	Name          string    `json:"name"`
	Status        string    `json:"status"`
	Part          int       `json:"part,omitempty"`
	Parts         int       `json:"parts,omitempty"`
	SyncPart      int       `json:"sync_part,omitempty"`
	SyncParts     int       `json:"sync_parts,omitempty"`
	Fingerprint   string    `json:"fingerprint,omitempty"`
	ContentSHA256 string    `json:"content_sha256,omitempty"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type DocSyncLedger struct {
	mu   sync.Mutex
	path string
	data map[string]map[string]DocSyncState // scope -> name -> state
}

type docSyncFile struct {
	Version int                                `json:"version"`
	Scopes  map[string]map[string]DocSyncState `json:"scopes"`
}

const docSyncVersion = 1

func docSyncScopeID(scope Scope) string {
	return ScopeID(scope) + "\x00" + scope.ProviderID
}

var openDocSync sync.Map

func OpenDocSync(root string) (*DocSyncLedger, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if cached, ok := openDocSync.Load(abs); ok {
		return cached.(*DocSyncLedger), nil
	}
	dir := filepath.Join(abs, "ucm")
	if err := privateDir(dir); err != nil {
		return nil, err
	}
	l := &DocSyncLedger{path: filepath.Join(dir, "doc_sync.json"), data: map[string]map[string]DocSyncState{}}
	if err := l.load(); err != nil {
		return nil, err
	}
	actual, _ := openDocSync.LoadOrStore(abs, l)
	return actual.(*DocSyncLedger), nil
}

func (l *DocSyncLedger) load() error {
	raw, err := os.ReadFile(l.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var f docSyncFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return err
	}
	if f.Version != docSyncVersion || f.Scopes == nil {
		return errors.New("unsupported doc sync ledger version")
	}
	l.data = f.Scopes
	return nil
}

func (l *DocSyncLedger) saveLocked() error {
	f := docSyncFile{Version: docSyncVersion, Scopes: l.data}
	raw, err := json.Marshal(f)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(l.path), ".docsync-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, l.path)
}

func (l *DocSyncLedger) Note(scope Scope, st DocSyncState) error {
	if l == nil || st.Name == "" {
		return nil
	}
	if st.UpdatedAt.IsZero() {
		st.UpdatedAt = time.Now().UTC()
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	key := docSyncScopeID(scope)
	rec, ok := l.data[key]
	if !ok {
		rec = map[string]DocSyncState{}
	}
	rec[st.Name] = st
	l.data[key] = rec
	return l.saveLocked()
}

func (l *DocSyncLedger) Last(scope Scope, name string) (DocSyncState, bool) {
	if l == nil || name == "" {
		return DocSyncState{}, false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	rec := l.data[docSyncScopeID(scope)]
	if rec == nil {
		return DocSyncState{}, false
	}
	st, ok := rec[name]
	return st, ok
}
