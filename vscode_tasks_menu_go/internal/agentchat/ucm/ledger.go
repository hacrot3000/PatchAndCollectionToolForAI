package ucm

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// Ledger records which exact source digests were already delivered into the
// active model context for one scope. It stores metadata only; bytes remain in
// native receipts. A miss means recall must send a targeted excerpt.
type Ledger struct {
	mu   sync.Mutex
	path string
	data map[string]ledgerScope
}

type ledgerScope struct {
	Delivered map[string]string `json:"delivered"` // path -> content sha256
}

type ledgerFile struct {
	Version int                    `json:"version"`
	Scopes  map[string]ledgerScope `json:"scopes"`
}

const ledgerVersion = 1

var openLedgers sync.Map

func OpenLedger(root string) (*Ledger, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if cached, ok := openLedgers.Load(abs); ok {
		return cached.(*Ledger), nil
	}
	dir := filepath.Join(abs, "ucm")
	if err := privateDir(dir); err != nil {
		return nil, err
	}
	l := &Ledger{path: filepath.Join(dir, "active_context.json"), data: map[string]ledgerScope{}}
	if err := l.load(); err != nil {
		return nil, err
	}
	actual, _ := openLedgers.LoadOrStore(abs, l)
	return actual.(*Ledger), nil
}

func (l *Ledger) load() error {
	raw, err := os.ReadFile(l.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var f ledgerFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return err
	}
	if f.Version != ledgerVersion || f.Scopes == nil {
		return errors.New("unsupported active context ledger version")
	}
	l.data = f.Scopes
	return nil
}

func (l *Ledger) saveLocked() error {
	f := ledgerFile{Version: ledgerVersion, Scopes: l.data}
	raw, err := json.Marshal(f)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(l.path), ".ledger-*")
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

// PriorDigest reports the last exact content digest delivered for path.
func (l *Ledger) PriorDigest(scope Scope, path string) (string, bool) {
	if l == nil || path == "" {
		return "", false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	rec := l.data[ScopeID(scope)]
	if rec.Delivered == nil {
		return "", false
	}
	prev, ok := rec.Delivered[path]
	return prev, ok
}

// NoteDelivered records that the exact bytes identified by digest were inlined
// to the model for path within scope.
func (l *Ledger) NoteDelivered(scope Scope, path, digest string) error {
	if l == nil || path == "" || digest == "" {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	key := ScopeID(scope)
	rec, ok := l.data[key]
	if !ok || rec.Delivered == nil {
		rec = ledgerScope{Delivered: map[string]string{}}
	}
	rec.Delivered[path] = digest
	l.data[key] = rec
	return l.saveLocked()
}

// DeltaAllowed is true only when the same path was already delivered with an
// identical digest — a cheap hint that a shorter recall may suffice.
func (l *Ledger) DeltaAllowed(scope Scope, path, digest string) bool {
	prev, ok := l.PriorDigest(scope, path)
	return ok && prev == digest
}
