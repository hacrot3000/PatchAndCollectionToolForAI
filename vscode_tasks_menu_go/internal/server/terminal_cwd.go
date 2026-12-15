package server

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/tasks"
)

func (s *Server) workspaceTerminalExecutionAtProjectPath(requested string) (tasks.Execution, error) {
	root, rootRelative, err := s.projectRootForVirtualPath(requested)
	if err != nil {
		return tasks.Execution{}, err
	}
	if strings.TrimSpace(rootRelative) == "" {
		rootRelative = "."
	}
	spec, err := workspaceTerminalExecutionAt(root.Path, rootRelative)
	if err != nil {
		return tasks.Execution{}, err
	}
	if root.ID != "" && root.ID != workspacePrimaryRootID {
		spec.Detail = "Shell tương tác tại " + workspaceVirtualPath(root.ID, rootRelative)
	}
	spec.WorkspaceRootID = normalizeTerminalWorkspaceRootID(root.ID)
	return spec, nil
}

func workspaceTerminalExecutionAt(workspace, requested string) (tasks.Execution, error) {
	spec, err := workspaceTerminalExecution(workspace)
	if err != nil {
		return tasks.Execution{}, err
	}
	spec.TargetType = "local"
	requested = strings.TrimSpace(requested)
	if requested == "" || requested == "." {
		return spec, nil
	}
	if filepath.IsAbs(requested) || strings.ContainsRune(requested, '\x00') {
		return tasks.Execution{}, fmt.Errorf("terminal cwd phải là thư mục tương đối bên trong workspace")
	}
	clean := filepath.Clean(requested)
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return tasks.Execution{}, fmt.Errorf("terminal cwd phải nằm trong workspace")
	}
	root, err := filepath.Abs(workspace)
	if err != nil {
		return tasks.Execution{}, fmt.Errorf("workspace không hợp lệ")
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return tasks.Execution{}, fmt.Errorf("workspace không hợp lệ")
	}
	candidate, err := filepath.EvalSymlinks(filepath.Join(root, clean))
	if err != nil || !pathWithin(root, candidate) {
		return tasks.Execution{}, fmt.Errorf("terminal cwd không tồn tại hoặc nằm ngoài workspace")
	}
	info, err := os.Stat(candidate)
	if err != nil || !info.IsDir() {
		return tasks.Execution{}, fmt.Errorf("terminal cwd không phải thư mục")
	}
	spec.Cwd = candidate
	spec.Detail = "Shell tương tác tại " + clean
	return spec, nil
}

type terminalRestoreSkipError struct{}

func (terminalRestoreSkipError) Error() string { return "terminal restore skipped" }

func (s *Server) terminalRestoreProjectPath(saved terminalStateItem) (projectPath string, warning string, err error) {
	cwd := strings.TrimSpace(saved.Cwd)
	if cwd == "" {
		return ".", "terminal cwd invalid; using project root", nil
	}
	rootID := normalizeTerminalWorkspaceRootID(saved.WorkspaceRootID)
	if rootID != "" && rootID != workspacePrimaryRootID {
		root, resolveErr := s.resolveWorkspaceRoot(rootID)
		if resolveErr != nil {
			return ".", "workspace root unavailable; using project root", nil
		}
		rel, relErr := filepath.Rel(root.Path, cwd)
		if relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "", "saved terminal outside bound workspace root was skipped", terminalRestoreSkipError{}
		}
		if rel == "." {
			rel = ""
		}
		return workspaceVirtualPath(rootID, rel), "", nil
	}
	rel, relErr := filepath.Rel(s.Workspace, cwd)
	if relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", "saved terminal outside project workspace was skipped", terminalRestoreSkipError{}
	}
	return rel, "", nil
}
