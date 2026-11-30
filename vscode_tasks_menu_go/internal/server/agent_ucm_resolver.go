package server

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/agentchat/ucc"
	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
	"bletonfc/vscode_tasks_menu/internal/agentchat/ucm"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

// agentUCMScope builds the immutable registry scope from server-owned context.
// The model supplies none of these fields in the compact wire format.
func agentUCMScope(root string, identity patchtool.ProjectIdentity, owner, conversation, runID string) ucm.Scope {
	return ucm.Scope{
		Owner:      owner,
		Workspace:  root,
		SessionID:  conversation,
		ProjectKey: identity.Key,
		ProjectID:  identity.ID,
		RunID:      runID,
	}
}

// agentUCMPathResolver resolves D handles from the persisted metadata-only UCM
// store. It performs no filesystem reads and never accepts a bare D directory.
func agentUCMPathResolver(root string, scope ucm.Scope) ucc.PathResolver {
	return func(expr string) (string, error) {
		store, err := ucm.OpenStore(root)
		if err != nil {
			return "", err
		}
		paths, err := store.Project(scope, expr)
		if err != nil {
			return "", err
		}
		if len(paths) != 1 {
			return "", fmt.Errorf("%w: D expression must resolve to exactly one verified file", ucm.ErrInvalid)
		}
		if paths[0] == "" || len(paths) > 512 {
			return "", errors.New("invalid UCM resolved path")
		}
		return paths[0], nil
	}
}

// agentUCCurrentResolver resolves explicit current:F read requests to the
// verified path in the UCE registry. It never reads a file, follows a
// symlink, or rebinds an immutable snapshot; native COLLECT remains the reader.
func (s *Server) agentUCCurrentResolver(owner, sessionID string) ucc.PathResolver {
	return func(ref string) (string, error) {
		reg, scope, err := s.agentUCERegistry(owner, sessionID)
		if err != nil {
			return "", err
		}
		parsed, ok := uce.ParseRef(ref)
		if !ok || parsed.Kind != uce.RefFile {
			return "", fmt.Errorf("%w: current requires F reference", ucm.ErrInvalid)
		}
		entry, _, err := reg.Lookup(scope, parsed)
		if err != nil {
			return "", err
		}
		p := entry.Path
		if p == "" || filepath.IsAbs(p) || strings.Contains(p, "..") || strings.Contains(p, "\\") {
			return "", fmt.Errorf("%w: verified path is not project-relative", ucm.ErrScope)
		}
		return p, nil
	}
}
