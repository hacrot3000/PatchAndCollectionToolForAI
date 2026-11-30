package ucp

import (
	"errors"
	"fmt"
	"path/filepath"

	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
	"bletonfc/vscode_tasks_menu/internal/agentchat/ucm"
)

// ApplyGuards expands compact guard F/H/C handles into read-only preflight
// sources on an already-resolved UCE plan. Guarded paths never become mutation
// targets unless the resolution already bound the same digest.
func ApplyGuards(res *uce.Resolution, reg *uce.Registry, scope uce.RegistryScope, store *ucm.Store, ucmScope ucm.Scope, guards []string) error {
	if res == nil || len(guards) == 0 {
		return nil
	}
	if res.ReadSources == nil {
		res.ReadSources = map[string]string{}
	}
	for _, raw := range guards {
		if len(raw) >= 2 && raw[0] == 'C' {
			files, complete, err := store.CollectionFiles(ucmScope, raw)
			if err != nil {
				return err
			}
			if !complete {
				return fmt.Errorf("guard %s: partial collection cannot guard dependencies", raw)
			}
			for _, f := range files {
				if err := mergeReadSource(res, f.Path, f.SHA256); err != nil {
					return fmt.Errorf("guard %s: %w", raw, err)
				}
			}
			continue
		}
		ref, ok := uce.ParseRef(raw)
		if !ok {
			return fmt.Errorf("guard %s: invalid reference", raw)
		}
		entry, _, err := reg.Lookup(scope, ref)
		if err != nil {
			return err
		}
		switch ref.Kind {
		case uce.RefFile:
			if entry.Path == "" || entry.FullSHA256 == "" || !entry.HasHistoricalDelivery() {
				return fmt.Errorf("guard %s: unseen or incomplete F snapshot", raw)
			}
			if err := mergeReadSource(res, entry.Path, entry.FullSHA256); err != nil {
				return fmt.Errorf("guard %s: %w", raw, err)
			}
		case uce.RefHandle:
			if entry.Path == "" || entry.FullSHA256 == "" || !entry.HasHistoricalDelivery() {
				return fmt.Errorf("guard %s: unseen or incomplete H range", raw)
			}
			if err := mergeReadSource(res, entry.Path, entry.FullSHA256); err != nil {
				return fmt.Errorf("guard %s: %w", raw, err)
			}
		case uce.RefSearch:
			if !entry.Complete || !entry.HasHistoricalDelivery() {
				return fmt.Errorf("guard %s: incomplete Q search evidence", raw)
			}
			for path, sourceRef := range entry.SourceRefs {
				backing, _, lookupErr := reg.Lookup(scope, sourceRef)
				if lookupErr != nil || backing.Path != path || backing.FullSHA256 == "" {
					return fmt.Errorf("guard %s: Q backing snapshot unavailable", raw)
				}
				if err := mergeReadSource(res, path, backing.FullSHA256); err != nil {
					return fmt.Errorf("guard %s: %w", raw, err)
				}
			}
		default:
			return fmt.Errorf("guard %s: unsupported handle kind", raw)
		}
	}
	return nil
}

func mergeReadSource(res *uce.Resolution, path, digest string) error {
	clean := filepath.ToSlash(path)
	if clean == "" || len(digest) != 64 {
		return errors.New("invalid guarded file record")
	}
	if prior, ok := res.ReadSources[clean]; ok && prior != digest {
		return errors.New("conflicting guard digest for " + clean)
	}
	if f := res.Files[clean]; f != nil && f.SHA256 != "" && f.SHA256 != digest {
		return errors.New("guard digest conflicts with mutation target " + clean)
	}
	res.ReadSources[clean] = digest
	return nil
}
