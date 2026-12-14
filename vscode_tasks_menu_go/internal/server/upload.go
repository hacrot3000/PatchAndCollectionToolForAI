package server

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const maxWorkspaceUpload = int64(256 << 20)
const agentChatUploadDirectory = "taskdeck-chat-attachments"

func (s *Server) fileUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	attachment := r.URL.Query().Get("agent_attachment") == "1"
	if attachment && (s.restrictedPolicyForRequest(r) != nil || r.URL.Query().Get("overwrite") == "1") {
		http.Error(w, "attachment upload not permitted", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxWorkspaceUpload+(2<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		http.Error(w, "invalid multipart upload", http.StatusBadRequest)
		return
	}
	defer r.MultipartForm.RemoveAll()
	src, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "missing file", http.StatusBadRequest)
		return
	}
	defer src.Close()

	name := cleanUploadName(header.Filename)
	if name == "" || name == ".." || (attachment && (len(name) > 120 || strings.ContainsAny(name, "\r\n"))) {
		http.Error(w, "invalid filename", http.StatusBadRequest)
		return
	}
	var dir string
	if attachment {
		// The destination is server-selected; the client cannot supply a path
		// or overwrite an earlier attachment with the same filename.
		if r.FormValue("dir") != "" || (s.Config.SharedServerEnabled && isTaskDeckManagedProjectPath(name)) {
			http.Error(w, "invalid attachment destination or filename", http.StatusBadRequest)
			return
		}
		lease, ok := s.acquireSharedMutation(w, r, "file.upload", agentChatUploadDirectory)
		if !ok { return }
		defer s.releaseSharedMutation(lease)
		dir, err = s.createAgentChatUploadDir()
		if err != nil {
			http.Error(w, "cannot create project attachment directory", http.StatusInternalServerError)
			return
		}
		// Remove an unused unique directory after a rejected or failed upload.
		// Remove (not RemoveAll) cannot erase other project files.
		defer os.Remove(dir)
	} else {
		dir, err = s.resolveUploadDir(r.FormValue("dir"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	target := filepath.Join(dir, name)
    if s.Config.SharedServerEnabled {
        root,rootErr:=s.projectRoot()
        if rootErr!=nil || !pathWithin(root,target) ||
            sharedManagedResolvedPath(root,target) {
            // Upload is a separate write route from /api/project/file:
            // never permit creation or overwrite of TaskDeck's own state
            // using files.upload/files.write browser permissions.
            http.Error(w,"upload destination not permitted",http.StatusForbidden)
            return
        }
    }
	overwrite := r.URL.Query().Get("overwrite") == "1"
	if info, statErr := os.Lstat(target); statErr == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			http.Error(w, "target is not a regular file", http.StatusConflict)
			return
		}
		if !overwrite {
			http.Error(w, "file already exists", http.StatusConflict)
			return
		}
	} else if !os.IsNotExist(statErr) {
		http.Error(w, "target unavailable", http.StatusConflict)
		return
	}

	resourceID := name
	if root, rootErr := s.projectRoot(); rootErr == nil {
		if rel, relErr := filepath.Rel(root, target); relErr == nil {
			resourceID = filepath.ToSlash(rel)
		}
	}
	if !attachment {
		lease, ok := s.acquireSharedMutation(w, r, "file.upload", resourceID)
		if !ok { return }
		defer s.releaseSharedMutation(lease)
	}

	tmp, err := os.CreateTemp(dir, ".task-menu-upload-*")
	if err != nil {
		http.Error(w, "cannot create upload file", http.StatusInternalServerError)
		return
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	limited := io.LimitReader(src, maxWorkspaceUpload+1)
	n, copyErr := io.Copy(tmp, limited)
	if copyErr != nil || n > maxWorkspaceUpload {
		cleanup()
		if n > maxWorkspaceUpload {
			http.Error(w, "file too large", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "upload failed", http.StatusInternalServerError)
		}
		return
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		http.Error(w, "upload sync failed", http.StatusInternalServerError)
		return
	}
	mode := os.FileMode(0o644)
	if attachment { mode = 0o600 }
	if err := tmp.Chmod(mode); err != nil {
		cleanup()
		http.Error(w, "upload chmod failed", http.StatusInternalServerError)
		return
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		http.Error(w, "upload close failed", http.StatusInternalServerError)
		return
	}
	if !overwrite {
		if _, err := os.Lstat(target); err == nil {
			_ = os.Remove(tmpName)
			http.Error(w, "file already exists", http.StatusConflict)
			return
		}
	}
	if err := os.Rename(tmpName, target); err != nil {
		_ = os.Remove(tmpName)
		http.Error(w, "cannot finalize upload", http.StatusInternalServerError)
		return
	}
	s.auditSharedSuccess(r, "file.upload", "file", resourceID, map[string]any{
		"overwrite": overwrite,
		"size":      n,
	})

	if attachment {
		writeJSON(w, http.StatusCreated, map[string]any{"project_path": resourceID, "name": name, "size": n})
		return
	}
	writeJSON(w, http.StatusCreated, downloadableFile{
		Path: target,
		Name: name,
		URL:  "/api/files/download?path=" + url.QueryEscape(target),
	})
}

func cleanUploadName(value string) string {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\\", "/"))
	if value == "" {
		return ""
	}
	name := filepath.Base(value)
	if name == "." || name == string(filepath.Separator) || name == "" || strings.ContainsRune(name, '\x00') {
		return ""
	}
	return name
}

func (s *Server) resolveUploadDir(requested string) (string, error) {
	workspace, err := filepath.Abs(s.Workspace)
	if err != nil {
		return "", fmt.Errorf("invalid workspace")
	}
	workspace, err = filepath.EvalSymlinks(workspace)
	if err != nil {
		return "", fmt.Errorf("invalid workspace")
	}
	requested = strings.TrimSpace(requested)
	if requested == "" {
		requested = "."
	}
	if filepath.IsAbs(requested) || strings.ContainsRune(requested, '\x00') {
		return "", fmt.Errorf("upload directory must be inside workspace")
	}
	clean := filepath.Clean(requested)
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("upload directory must be inside workspace")
	}
	candidate := filepath.Join(workspace, clean)
	candidate, err = filepath.EvalSymlinks(candidate)
	if err != nil || !pathWithin(workspace, candidate) {
		return "", fmt.Errorf("upload directory not found")
	}
	info, err := os.Stat(candidate)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("upload directory not found")
	}
	return candidate, nil
}

 // Each upload has a unique directory beneath the primary project root.
 // Project files are deliberately not private conversation storage: native
 // COLLECT and project file APIs must resolve the same project-relative path.
func (s *Server) createAgentChatUploadDir() (string, error) {
	root, err := s.projectRoot()
	if err != nil { return "", err }
	base := filepath.Join(root, agentChatUploadDirectory)
	if err = os.Mkdir(base, 0o700); err != nil && !os.IsExist(err) { return "", err }
	info, err := os.Lstat(base)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("unsafe attachment directory")
	}
	resolved, err := filepath.EvalSymlinks(base)
	if err != nil || resolved != base || !pathWithin(root, resolved) {
		return "", fmt.Errorf("unsafe attachment directory")
	}
	// Avoid accidentally committing uploaded data to source control. Never
	// overwrite an existing project .gitignore or follow a symlink.
	ignore := filepath.Join(base, ".gitignore")
	f, err := os.OpenFile(ignore, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err == nil {
		_, err = f.WriteString("*\n")
		closeErr := f.Close()
		if err != nil { return "", err }
		if closeErr != nil { return "", closeErr }
	} else if !os.IsExist(err) {
		return "", err
	} else {
		info, err := os.Lstat(ignore)
		if err != nil || !info.Mode().IsRegular() {
			return "", fmt.Errorf("unsafe attachment ignore file")
		}
	}
	return os.MkdirTemp(base, "file-")
}
