package uce

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// RegisterProposal persists an immutable accepted proposal as a P handle.
func (r *Registry) RegisterProposal(scope RegistryScope, stored *StoredProposal, pin bool) (Ref, error) {
	if stored == nil || stored.ID == "" || len(stored.ID) < 2 || stored.ID[0] != 'P' {
		return Ref{}, errors.New("invalid stored proposal id")
	}
	if scope.Contract != ContractVersion {
		return Ref{}, errors.New("invalid UCE registry scope")
	}
	b, err := json.Marshal(stored)
	if err != nil {
		return Ref{}, err
	}
	digest := digestBytes(b)
	ref := Ref{Kind: RefProposal, ID: stored.ID[1:]}

	r.mu.Lock()
	defer r.mu.Unlock()
	r.evictLocked(time.Now())
	storedPath := r.artifactPath(digest)
	if _, err := os.Stat(storedPath); errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(storedPath), 0o755); err != nil {
			return Ref{}, err
		}
		tmp, err := os.CreateTemp(filepath.Dir(storedPath), ".uce-prop-*")
		if err != nil {
			return Ref{}, err
		}
		if _, err = tmp.Write(b); err != nil {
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
		if err = os.Rename(tmp.Name(), storedPath); err != nil {
			os.Remove(tmp.Name())
			return Ref{}, err
		}
	}
	now := time.Now().UTC()
	entry := RegisteredRef{
		Ref:        ref,
		Scope:      scope,
		Kind:       "proposal",
		FullSHA256: digest,
		Bytes:      len(b),
		Coverage:   Coverage{Full: true, Digest: stored.Digest},
		Origin:     "uce_proposal",
		CreatedAt:  now,
		ExpiresAt:  now.Add(r.ttl),
		Pinned:     pin,
	}
	r.refs[ref] = entry
	if err := r.saveLocked(); err != nil {
		delete(r.refs, ref)
		return Ref{}, err
	}
	return ref, nil
}

// LoadProposal reads a stored proposal artifact bound to a P handle.
func (r *Registry) LoadProposal(scope RegistryScope, ref Ref) (*StoredProposal, error) {
	if ref.Kind != RefProposal || ref.ID == "" {
		return nil, newError(CodeBadReference, 0, ref.String(), "requires a P reference")
	}
	entry, _, err := r.Lookup(scope, ref)
	if err != nil {
		return nil, err
	}
	if entry.Kind != "proposal" || entry.FullSHA256 == "" {
		return nil, newError(CodeBadReference, 0, ref.String(), "proposal record unavailable")
	}
	b, err := os.ReadFile(r.artifactPath(entry.FullSHA256))
	if err != nil {
		return nil, newError(CodeRefExpired, 0, ref.String(), "proposal artifact unavailable")
	}
	if digestBytes(b) != entry.FullSHA256 {
		return nil, newError(CodeDrift, 0, ref.String(), "proposal artifact digest mismatch")
	}
	var stored StoredProposal
	if err := json.Unmarshal(b, &stored); err != nil {
		return nil, newError(CodeBadReference, 0, ref.String(), "proposal artifact corrupt")
	}
	if stored.ID != ref.String() {
		return nil, newError(CodeDrift, 0, ref.String(), "proposal id mismatch")
	}
	return &stored, nil
}
