package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"bletonfc/vscode_tasks_menu/internal/projectfiles"
)

const (
	workspaceRootsFile     = "vscode_tasks_menu.roots.json"
	workspaceRootsMaxBytes = 256 << 10
	workspaceRootsMaxCount = 32
	workspacePrimaryRootID = "primary"
)

type workspaceRootRecord struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	CreatedAt string `json:"created_at"`
}

type workspaceRootStore struct {
	Version int                   `json:"version"`
	Roots   []workspaceRootRecord `json:"roots"`
}

type workspaceRootView struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	Primary   bool   `json:"primary,omitempty"`
	Attached  bool   `json:"attached,omitempty"`
	Available bool   `json:"available"`
	CreatedAt string `json:"created_at,omitempty"`
}

type workspaceRootAttachRequest struct {
	Path string `json:"path"`
	Name string `json:"name,omitempty"`
}

type workspaceRootRenameRequest struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func workspaceRootsPath(workspace string) (string, error) {
	return projectfiles.Resolve(workspace, workspaceRootsFile)
}

func canonicalWorkspaceRoot(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || strings.ContainsRune(value, '\x00') {
		return "", fmt.Errorf("workspace root path is required")
	}
	absolute, err := filepath.Abs(value)
	if err != nil {
		return "", fmt.Errorf("invalid workspace root path")
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", fmt.Errorf("workspace root path does not exist")
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("workspace root path is not a directory")
	}
	return filepath.Clean(resolved), nil
}

func normalizeWorkspaceRootName(value, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" { value = strings.TrimSpace(fallback) }
	if len(value) > 120 { value = value[:120] }
	if strings.ContainsAny(value, "\r\n\x00") { return "" }
	return value
}

func normalizeWorkspaceRootID(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 80 || strings.ContainsAny(value, "\r\n\x00/\\") { return "" }
	return value
}

func newWorkspaceRootID() (string, error) {
	var raw [12]byte
	if _, err := rand.Read(raw[:]); err != nil { return "", err }
	return "root-" + hex.EncodeToString(raw[:]), nil
}

func readWorkspaceRootStore(workspace string) (workspaceRootStore, error) {
	out := workspaceRootStore{Version: 1, Roots: []workspaceRootRecord{}}
	path, err := workspaceRootsPath(workspace)
	if err != nil { return out, err }
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) { return out, nil }
	if err != nil { return out, fmt.Errorf("read workspace roots: %w", err) }
	if len(data) > workspaceRootsMaxBytes { return out, fmt.Errorf("workspace roots file is too large") }
	if strings.TrimSpace(string(data)) == "" { return out, nil }
	if err := json.Unmarshal(data, &out); err != nil { return workspaceRootStore{Version:1,Roots:[]workspaceRootRecord{}}, fmt.Errorf("parse workspace roots: %w", err) }
	if out.Version != 1 { return workspaceRootStore{Version:1,Roots:[]workspaceRootRecord{}}, fmt.Errorf("unsupported workspace roots version") }
	if len(out.Roots) > workspaceRootsMaxCount { return workspaceRootStore{}, fmt.Errorf("workspace roots exceed %d entries", workspaceRootsMaxCount) }
	seenIDs := map[string]bool{}
	for i := range out.Roots {
		item := &out.Roots[i]
		item.ID = normalizeWorkspaceRootID(item.ID)
		item.Name = normalizeWorkspaceRootName(item.Name, filepath.Base(item.Path))
		item.Path = filepath.Clean(strings.TrimSpace(item.Path))
		item.CreatedAt = strings.TrimSpace(item.CreatedAt)
		if item.ID == "" || item.ID == workspacePrimaryRootID || seenIDs[item.ID] || item.Name == "" || item.Path == "" || !filepath.IsAbs(item.Path) || strings.ContainsRune(item.Path, '\x00') {
			return workspaceRootStore{}, fmt.Errorf("workspace roots file contains an invalid root")
		}
		seenIDs[item.ID] = true
	}
	return out, nil
}

func writeWorkspaceRootStore(workspace string, store workspaceRootStore) error {
	store.Version = 1
	if len(store.Roots) > workspaceRootsMaxCount { return fmt.Errorf("workspace roots exceed %d entries", workspaceRootsMaxCount) }
	data, err := json.MarshalIndent(store, "", "  ")
	if err != nil { return fmt.Errorf("encode workspace roots: %w", err) }
	data = append(data, '\n')
	if len(data) > workspaceRootsMaxBytes { return fmt.Errorf("workspace roots exceed size limit") }
	target, err := workspaceRootsPath(workspace)
	if err != nil { return err }
	tmp, err := os.CreateTemp(filepath.Dir(target), ".vscode_tasks_menu.roots.*.tmp")
	if err != nil { return fmt.Errorf("create workspace roots temp file: %w", err) }
	name := tmp.Name(); defer os.Remove(name)
	if err := tmp.Chmod(0o600); err != nil { tmp.Close(); return err }
	if _, err := tmp.Write(data); err != nil { tmp.Close(); return fmt.Errorf("write workspace roots temp file: %w", err) }
	if err := tmp.Sync(); err != nil { tmp.Close(); return fmt.Errorf("sync workspace roots temp file: %w", err) }
	if err := tmp.Close(); err != nil { return fmt.Errorf("close workspace roots temp file: %w", err) }
	if err := os.Rename(name, target); err != nil { return fmt.Errorf("replace workspace roots: %w", err) }
	return os.Chmod(target, 0o600)
}

func (s *Server) primaryWorkspaceRoot() (workspaceRootView, error) {
	path, err := canonicalWorkspaceRoot(s.Workspace)
	if err != nil { return workspaceRootView{}, err }
	return workspaceRootView{ID:workspacePrimaryRootID,Name:normalizeWorkspaceRootName(filepath.Base(path),"Workspace"),Path:path,Primary:true,Available:true}, nil
}

func (s *Server) workspaceRootViews(includeAttached bool) ([]workspaceRootView, error) {
	primary, err := s.primaryWorkspaceRoot()
	if err != nil { return nil, err }
	rows := []workspaceRootView{primary}
	if !includeAttached { return rows, nil }
	store, err := readWorkspaceRootStore(s.Workspace)
	if err != nil { return nil, err }
	for _, item := range store.Roots {
		view := workspaceRootView{ID:item.ID,Name:item.Name,Path:item.Path,Attached:true,CreatedAt:item.CreatedAt}
		if canonical, resolveErr := canonicalWorkspaceRoot(item.Path); resolveErr == nil { view.Path=canonical; view.Available=true }
		rows = append(rows, view)
	}
	sort.SliceStable(rows[1:], func(i,j int) bool { return strings.ToLower(rows[i+1].Name) < strings.ToLower(rows[j+1].Name) })
	return rows, nil
}

func (s *Server) resolveWorkspaceRoot(id string) (workspaceRootView, error) {
	id = normalizeWorkspaceRootID(id)
	if id == "" || id == workspacePrimaryRootID { return s.primaryWorkspaceRoot() }
	if s.Config.SharedServerEnabled { return workspaceRootView{}, fmt.Errorf("attached workspace roots are disabled in shared-server mode") }
	store, err := readWorkspaceRootStore(s.Workspace)
	if err != nil { return workspaceRootView{}, err }
	for _, item := range store.Roots {
		if item.ID != id { continue }
		path, err := canonicalWorkspaceRoot(item.Path)
		if err != nil { return workspaceRootView{}, fmt.Errorf("workspace root %q is unavailable", item.Name) }
		return workspaceRootView{ID:item.ID,Name:item.Name,Path:path,Attached:true,Available:true,CreatedAt:item.CreatedAt}, nil
	}
	return workspaceRootView{}, fmt.Errorf("workspace root not found")
}

func (s *Server) projectRootForVirtualPath(requested string) (workspaceRootView, string, error) {
	requested = strings.TrimSpace(strings.ReplaceAll(requested, "\\", "/"))
	if requested == "" || requested == "." {
		root, err := s.primaryWorkspaceRoot()
		return root, "", err
	}
	const prefix = "@root/"
	if !strings.HasPrefix(requested, prefix) {
		root, err := s.primaryWorkspaceRoot()
		return root, requested, err
	}
	rest := strings.TrimPrefix(requested, prefix)
	index := strings.IndexByte(rest, '/')
	id := rest
	rel := ""
	if index >= 0 {
		id = rest[:index]
		rel = rest[index+1:]
	}
	id = normalizeWorkspaceRootID(id)
	if id == "" || id == workspacePrimaryRootID {
		return workspaceRootView{}, "", fmt.Errorf("attached workspace root id is invalid")
	}
	root, err := s.resolveWorkspaceRoot(id)
	if err != nil {
		return workspaceRootView{}, "", err
	}
	return root, rel, nil
}

func workspaceVirtualPath(rootID, rel string) string {
	rootID = normalizeWorkspaceRootID(rootID)
	rel = strings.Trim(strings.ReplaceAll(rel, "\\", "/"), "/")
	if rootID == "" || rootID == workspacePrimaryRootID {
		return rel
	}
	if rel == "" {
		return "@root/" + rootID
	}
	return "@root/" + rootID + "/" + rel
}

func (s *Server) workspaceRoots(w http.ResponseWriter, r *http.Request) {
	s.workspaceRootsMu.Lock()
	defer s.workspaceRootsMu.Unlock()
	if r.Method == http.MethodGet {
		rows, err := s.workspaceRootViews(!s.Config.SharedServerEnabled)
		if err != nil { http.Error(w, err.Error(), http.StatusInternalServerError); return }
		writeJSON(w,http.StatusOK,map[string]any{"roots":rows,"attached_enabled":!s.Config.SharedServerEnabled})
		return
	}
	if s.Config.SharedServerEnabled {
		http.Error(w,"attached workspace roots are disabled in shared-server mode",http.StatusForbidden)
		return
	}
	store, err := readWorkspaceRootStore(s.Workspace)
	if err != nil { http.Error(w,err.Error(),http.StatusInternalServerError); return }
	primary, err := s.primaryWorkspaceRoot()
	if err != nil { http.Error(w,err.Error(),http.StatusInternalServerError); return }
	switch r.Method {
	case http.MethodPost:
		var req workspaceRootAttachRequest
		dec:=json.NewDecoder(http.MaxBytesReader(w,r.Body,32<<10)); dec.DisallowUnknownFields()
		if err:=dec.Decode(&req); err!=nil { http.Error(w,"invalid JSON",http.StatusBadRequest); return }
		rawPath:=strings.TrimSpace(req.Path)
		if rawPath=="" { http.Error(w,"workspace root path is required",http.StatusBadRequest); return }
		if !filepath.IsAbs(rawPath) { rawPath=filepath.Join(primary.Path,filepath.FromSlash(rawPath)) }
		path, err:=canonicalWorkspaceRoot(rawPath)
		if err!=nil { http.Error(w,err.Error(),http.StatusBadRequest); return }
		if path==primary.Path { http.Error(w,"workspace root is already the primary root",http.StatusConflict); return }
		for _,item:=range store.Roots {
			if existing,resolveErr:=canonicalWorkspaceRoot(item.Path); resolveErr==nil && existing==path { http.Error(w,"workspace root is already attached",http.StatusConflict); return }
		}
		if len(store.Roots)>=workspaceRootsMaxCount { http.Error(w,"workspace root limit reached",http.StatusConflict); return }
		id,err:=newWorkspaceRootID(); if err!=nil { http.Error(w,"cannot allocate workspace root id",http.StatusInternalServerError); return }
		name:=normalizeWorkspaceRootName(req.Name,filepath.Base(path)); if name=="" { http.Error(w,"workspace root name is invalid",http.StatusBadRequest); return }
		item:=workspaceRootRecord{ID:id,Name:name,Path:path,CreatedAt:time.Now().UTC().Format(time.RFC3339Nano)}
		store.Roots=append(store.Roots,item)
		if err:=writeWorkspaceRootStore(s.Workspace,store); err!=nil { http.Error(w,err.Error(),http.StatusBadRequest); return }
		writeJSON(w,http.StatusCreated,workspaceRootView{ID:item.ID,Name:item.Name,Path:item.Path,Attached:true,Available:true,CreatedAt:item.CreatedAt})
	case http.MethodPut:
		var req workspaceRootRenameRequest
		dec:=json.NewDecoder(http.MaxBytesReader(w,r.Body,16<<10)); dec.DisallowUnknownFields()
		if err:=dec.Decode(&req); err!=nil { http.Error(w,"invalid JSON",http.StatusBadRequest); return }
		id:=normalizeWorkspaceRootID(req.ID); name:=normalizeWorkspaceRootName(req.Name,"")
		if id==""||id==workspacePrimaryRootID||name=="" { http.Error(w,"workspace root id and valid name are required",http.StatusBadRequest); return }
		found:=-1; for i:=range store.Roots { if store.Roots[i].ID==id { found=i; break } }
		if found<0 { http.Error(w,"workspace root not found",http.StatusNotFound); return }
		store.Roots[found].Name=name
		if err:=writeWorkspaceRootStore(s.Workspace,store); err!=nil { http.Error(w,err.Error(),http.StatusBadRequest); return }
		item:=store.Roots[found]; available:=false; path:=item.Path; if resolved,e:=canonicalWorkspaceRoot(item.Path); e==nil { path=resolved; available=true }
		writeJSON(w,http.StatusOK,workspaceRootView{ID:item.ID,Name:item.Name,Path:path,Attached:true,Available:available,CreatedAt:item.CreatedAt})
	case http.MethodDelete:
		id:=normalizeWorkspaceRootID(r.URL.Query().Get("id"))
		if id==""||id==workspacePrimaryRootID { http.Error(w,"attached workspace root id is required",http.StatusBadRequest); return }
		found:=false; next:=store.Roots[:0]; for _,item:=range store.Roots { if item.ID==id { found=true; continue }; next=append(next,item) }
		if !found { http.Error(w,"workspace root not found",http.StatusNotFound); return }
		store.Roots=next
		if err:=writeWorkspaceRootStore(s.Workspace,store); err!=nil { http.Error(w,err.Error(),http.StatusInternalServerError); return }
		writeJSON(w,http.StatusOK,map[string]any{"ok":true,"id":id})
	default:
		http.Error(w,"method not allowed",http.StatusMethodNotAllowed)
	}
}

const workspaceVirtualRootPrefix = "@root/"

type NonAIFileLane string

const (
	NonAIFileLaneList     NonAIFileLane = "list"
	NonAIFileLaneRead     NonAIFileLane = "read"
	NonAIFileLaneSearch   NonAIFileLane = "search"
	NonAIFileLaneDownload NonAIFileLane = "download"
	NonAIFileLaneArchive  NonAIFileLane = "archive"
	NonAIFileLaneUpload   NonAIFileLane = "upload"
	NonAIFileLanePaste    NonAIFileLane = "paste"
	NonAIFileLaneMkdir    NonAIFileLane = "mkdir"
	NonAIFileLaneRename   NonAIFileLane = "rename"
	NonAIFileLaneDelete   NonAIFileLane = "delete"
	NonAIFileLaneSave     NonAIFileLane = "save"
	NonAIFileLaneEditor   NonAIFileLane = "editor"
	NonAIFileLaneLSP      NonAIFileLane = "lsp"
)

type NonAIWorkspacePathBinding struct {
	VirtualPrefix    string
	PrimaryRootID    string
	ResolveSteps     []string
	NoFollowSymlinks bool
	ProtectedRule    string
	VersionCheck     string
}

type NonAIFileHTTPRoute struct {
	Lane             NonAIFileLane
	Method           string
	Route            string
	PathParam        string
	Handler          string
	VirtualPathAware bool
}

func NonAIWorkspacePathBindingContract() NonAIWorkspacePathBinding {
	return NonAIWorkspacePathBinding{
		VirtualPrefix: workspaceVirtualRootPrefix,
		PrimaryRootID: workspacePrimaryRootID,
		ResolveSteps: []string{
			"projectRootForVirtualPath",
			"cleanProjectRelativePath",
			"filepath.EvalSymlinks(candidate)",
			"pathWithin(workspaceRoot, resolved)",
		},
		NoFollowSymlinks: true,
		ProtectedRule:    "restrictedVisibleRelativePath + restrictedSourcePath canonical check",
		VersionCheck:     "projectMutate token and editor-session optimistic version checks",
	}
}

func ParseWorkspaceVirtualPathRequest(requested string) (rootID, rel string, primary bool, err error) {
	requested = strings.TrimSpace(strings.ReplaceAll(requested, "\\", "/"))
	if requested == "" || requested == "." {
		return workspacePrimaryRootID, "", true, nil
	}
	if !strings.HasPrefix(requested, workspaceVirtualRootPrefix) {
		return workspacePrimaryRootID, requested, true, nil
	}
	rest := strings.TrimPrefix(requested, workspaceVirtualRootPrefix)
	index := strings.IndexByte(rest, '/')
	id := rest
	rel = ""
	if index >= 0 {
		id = rest[:index]
		rel = rest[index+1:]
	}
	id = normalizeWorkspaceRootID(id)
	if id == "" || id == workspacePrimaryRootID {
		return "", "", false, fmt.Errorf("attached workspace root id is invalid")
	}
	return id, rel, false, nil
}

func RequiredNonAIFileLanes() []NonAIFileLane {
	return []NonAIFileLane{
		NonAIFileLaneList, NonAIFileLaneRead, NonAIFileLaneSearch, NonAIFileLaneDownload,
		NonAIFileLaneArchive, NonAIFileLaneUpload, NonAIFileLanePaste, NonAIFileLaneMkdir,
		NonAIFileLaneRename, NonAIFileLaneDelete, NonAIFileLaneSave, NonAIFileLaneEditor, NonAIFileLaneLSP,
	}
}

func NonAIFileHTTPRouteInventory() []NonAIFileHTTPRoute {
	return []NonAIFileHTTPRoute{
		{Lane: NonAIFileLaneList, Method: "GET", Route: "/api/project/tree", PathParam: "query:path", Handler: "projectTree", VirtualPathAware: true},
		{Lane: NonAIFileLaneRead, Method: "GET", Route: "/api/project/file", PathParam: "query:path", Handler: "projectFile", VirtualPathAware: true},
		{Lane: NonAIFileLaneSearch, Method: "GET", Route: "/api/project/files/search", PathParam: "query:q,scope", Handler: "projectFileSearch", VirtualPathAware: true},
		{Lane: NonAIFileLaneSearch, Method: "GET", Route: "/api/project/content/search", PathParam: "query:scope", Handler: "projectContentSearch", VirtualPathAware: true},
		{Lane: NonAIFileLaneDownload, Method: "GET", Route: "/api/project/download", PathParam: "query:path", Handler: "projectDownload", VirtualPathAware: true},
		{Lane: NonAIFileLaneDownload, Method: "GET", Route: "/api/files/download", PathParam: "query:path", Handler: "fileDownload", VirtualPathAware: true},
		{Lane: NonAIFileLaneArchive, Method: "GET", Route: "/api/project/archive/preview", PathParam: "query:path", Handler: "projectArchivePreview", VirtualPathAware: true},
		{Lane: NonAIFileLaneArchive, Method: "POST", Route: "/api/project/archive/create", PathParam: "json:path", Handler: "projectArchiveCreate", VirtualPathAware: true},
		{Lane: NonAIFileLaneArchive, Method: "POST", Route: "/api/project/archive/extract", PathParam: "json:path", Handler: "projectArchiveExtract", VirtualPathAware: true},
		{Lane: NonAIFileLaneUpload, Method: "POST", Route: "/api/files/upload", PathParam: "multipart:path", Handler: "fileUpload", VirtualPathAware: true},
		{Lane: NonAIFileLaneUpload, Method: "POST", Route: "/api/file-transfer/archive-upload", PathParam: "json:destination", Handler: "fileTransferArchiveUpload", VirtualPathAware: true},
		{Lane: NonAIFileLanePaste, Method: "POST", Route: "/api/project/mutate", PathParam: "json:action=copy", Handler: "projectMutate", VirtualPathAware: true},
		{Lane: NonAIFileLaneMkdir, Method: "POST", Route: "/api/project/mutate", PathParam: "json:action=mkdir", Handler: "projectMutate", VirtualPathAware: true},
		{Lane: NonAIFileLaneRename, Method: "POST", Route: "/api/project/mutate", PathParam: "json:action=rename", Handler: "projectMutate", VirtualPathAware: true},
		{Lane: NonAIFileLaneDelete, Method: "POST", Route: "/api/project/mutate", PathParam: "json:action=trash", Handler: "projectMutate", VirtualPathAware: true},
		{Lane: NonAIFileLaneSave, Method: "POST", Route: "/api/project/file-window/save", PathParam: "json:path", Handler: "projectLargeFileSave", VirtualPathAware: true},
		{Lane: NonAIFileLaneSave, Method: "POST", Route: "/api/project/editor-session", PathParam: "json:path", Handler: "projectEditorSession", VirtualPathAware: true},
		{Lane: NonAIFileLaneEditor, Method: "GET", Route: "/api/project/editor-session", PathParam: "query:path", Handler: "projectEditorSession", VirtualPathAware: true},
		{Lane: NonAIFileLaneEditor, Method: "GET", Route: "/api/project/file-window", PathParam: "query:path", Handler: "projectLargeFileWindow", VirtualPathAware: true},
		{Lane: NonAIFileLaneLSP, Method: "POST", Route: "/api/lsp", PathParam: "json:path", Handler: "lspAPI", VirtualPathAware: true},
	}
}

func VerifyNonAIFileRouteInventory(routes []NonAIFileHTTPRoute) error {
	covered := map[NonAIFileLane]int{}
	for _, route := range routes {
		covered[route.Lane]++
	}
	for _, lane := range RequiredNonAIFileLanes() {
		if covered[lane] == 0 {
			return fmt.Errorf("non-AI file lane %q has no HTTP inventory row", lane)
		}
	}
	return nil
}

// WS-04.02 — non-AI Git lane inventory and cleanliness vs presentation policy.

type NonAIGitLane string

const (
	NonAIGitLaneStatus         NonAIGitLane = "status"
	NonAIGitLaneDiff           NonAIGitLane = "diff"
	NonAIGitLaneLog            NonAIGitLane = "log"
	NonAIGitLaneBranch         NonAIGitLane = "branch"
	NonAIGitLaneStage          NonAIGitLane = "stage"
	NonAIGitLaneUnstage        NonAIGitLane = "unstage"
	NonAIGitLaneCommit         NonAIGitLane = "commit"
	NonAIGitLanePull           NonAIGitLane = "pull"
	NonAIGitLanePush           NonAIGitLane = "push"
	NonAIGitLaneSwitch         NonAIGitLane = "switch"
	NonAIGitLaneMerge          NonAIGitLane = "merge"
	NonAIGitLaneConflict       NonAIGitLane = "conflict"
	NonAIGitLaneJobs           NonAIGitLane = "jobs"
	NonAIGitLaneExplorerStatus NonAIGitLane = "explorer_status"
	NonAIGitLaneRemote         NonAIGitLane = "remote_workspace"
)

type GitStatusAudience string

const (
	GitStatusAudienceCleanliness   GitStatusAudience = "cleanliness"
	GitStatusAudiencePresentation GitStatusAudience = "presentation"
)

type NonAIGitWorkspaceBinding struct {
	RepositoryResolver string
	WorkingTreeRoot    string
	CleanlinessPolicy  string
	PresentationPolicy string
}

type NonAIGitHTTPRoute struct {
	Lane            NonAIGitLane
	Method          string
	Route           string
	Handler         string
	RepositoryBound bool
}

func NonAIGitWorkspaceBindingContract() NonAIGitWorkspaceBinding {
	return NonAIGitWorkspaceBinding{
		RepositoryResolver: "resolveGitRepository(repo query) then withGitRepository",
		WorkingTreeRoot:    "gitDirectory(ctx) -> repo.Root via context",
		CleanlinessPolicy:  "GitPorcelainArgsForAudience(cleanliness); no managed-path filter",
		PresentationPolicy: "GitPorcelainArgsForAudience(presentation); FilterGitChangesForPresentation when shared",
	}
}

func GitPorcelainArgsForAudience(audience GitStatusAudience) []string {
	switch audience {
	case GitStatusAudiencePresentation:
		return []string{"status", "--porcelain=v1", "-z", "--untracked-files=all"}
	default:
		return []string{"status", "--porcelain=v1", "--untracked-files=normal"}
	}
}

func GitWorktreeCleanFromPorcelain(out string) bool {
	return strings.TrimSpace(out) == ""
}

func FilterGitChangesForPresentation(changes []gitChange, sharedServer bool) []gitChange {
	if !sharedServer {
		return changes
	}
	return filterManagedGitStatusChanges(changes)
}

func parseGitStatusPorcelainV1(out string) []gitChange {
	lines := strings.Split(strings.TrimRight(out, "\r\n"), "\n")
	changes := make([]gitChange, 0, len(lines))
	for _, line := range lines {
		if line == "" || strings.HasPrefix(line, "## ") {
			continue
		}
		if len(line) < 4 || line[2] != ' ' {
			continue
		}
		x, y := line[0], line[1]
		changes = append(changes, gitChange{
			Path:           line[3:],
			IndexStatus:    string(x),
			WorktreeStatus: string(y),
			Staged:         x != ' ' && x != '?',
			Unstaged:       y != ' ' && y != '?',
			Untracked:      x == '?' && y == '?',
			Conflicted:     isGitUnmergedStatus(x, y),
		})
	}
	return changes
}

func CountGitChangesForPresentation(out string, sharedServer bool) int {
	return len(FilterGitChangesForPresentation(parseGitStatusPorcelainV1(out), sharedServer))
}

func RequiredNonAIGitLanes() []NonAIGitLane {
	return []NonAIGitLane{
		NonAIGitLaneStatus, NonAIGitLaneDiff, NonAIGitLaneLog, NonAIGitLaneBranch,
		NonAIGitLaneStage, NonAIGitLaneUnstage, NonAIGitLaneCommit, NonAIGitLanePull,
		NonAIGitLanePush, NonAIGitLaneSwitch, NonAIGitLaneMerge, NonAIGitLaneConflict,
		NonAIGitLaneJobs, NonAIGitLaneExplorerStatus, NonAIGitLaneRemote,
	}
}

func NonAIGitHTTPRouteInventory() []NonAIGitHTTPRoute {
	return []NonAIGitHTTPRoute{
		{Lane: NonAIGitLaneStatus, Method: "GET/POST", Route: "/api/git/status", Handler: "gitStatus", RepositoryBound: true},
		{Lane: NonAIGitLaneDiff, Method: "GET", Route: "/api/git/status?view=diff", Handler: "gitStatus", RepositoryBound: true},
		{Lane: NonAIGitLaneLog, Method: "GET", Route: "/api/git/status?view=log", Handler: "gitStatus", RepositoryBound: true},
		{Lane: NonAIGitLaneBranch, Method: "GET", Route: "/api/git/status?view=branches", Handler: "gitStatus", RepositoryBound: true},
		{Lane: NonAIGitLaneStage, Method: "POST", Route: "/api/git/status", Handler: "gitAction", RepositoryBound: true},
		{Lane: NonAIGitLaneUnstage, Method: "POST", Route: "/api/git/status", Handler: "gitAction", RepositoryBound: true},
		{Lane: NonAIGitLaneCommit, Method: "POST", Route: "/api/git/status", Handler: "gitAction", RepositoryBound: true},
		{Lane: NonAIGitLanePull, Method: "POST", Route: "/api/git/status", Handler: "gitAction", RepositoryBound: true},
		{Lane: NonAIGitLanePush, Method: "POST", Route: "/api/git/status", Handler: "gitAction", RepositoryBound: true},
		{Lane: NonAIGitLaneSwitch, Method: "POST", Route: "/api/git/status", Handler: "gitAction", RepositoryBound: true},
		{Lane: NonAIGitLaneMerge, Method: "GET/POST", Route: "/api/git/status", Handler: "gitStatus/gitAction", RepositoryBound: true},
		{Lane: NonAIGitLaneConflict, Method: "GET/POST", Route: "/api/git/conflict-file", Handler: "gitConflictFile", RepositoryBound: true},
		{Lane: NonAIGitLaneJobs, Method: "GET/POST", Route: "/api/git/jobs", Handler: "gitJobsAPI", RepositoryBound: true},
		{Lane: NonAIGitLaneExplorerStatus, Method: "GET", Route: "/api/project/git-status", Handler: "projectGitStatus", RepositoryBound: true},
		{Lane: NonAIGitLaneRemote, Method: "POST", Route: "/api/remote-workspace-git", Handler: "remoteWorkspaceGitAPI", RepositoryBound: true},
	}
}

func VerifyNonAIGitRouteInventory(routes []NonAIGitHTTPRoute) error {
	covered := map[NonAIGitLane]int{}
	for _, route := range routes {
		covered[route.Lane]++
	}
	for _, lane := range RequiredNonAIGitLanes() {
		if covered[lane] == 0 {
			return fmt.Errorf("non-AI git lane %q has no HTTP inventory row", lane)
		}
	}
	return nil
}
// WS-04.03 — non-AI terminal lane inventory and workspace-root binding policy.

type NonAITerminalLane string

const (
	NonAITerminalLaneCreate    NonAITerminalLane = "create"
	NonAITerminalLaneInput     NonAITerminalLane = "input"
	NonAITerminalLaneResize    NonAITerminalLane = "resize"
	NonAITerminalLaneStop      NonAITerminalLane = "stop"
	NonAITerminalLaneReconnect NonAITerminalLane = "reconnect"
	NonAITerminalLaneHistory   NonAITerminalLane = "history"
	NonAITerminalLaneLayout    NonAITerminalLane = "layout"
)

type NonAITerminalWorkspaceBinding struct {
	RootResolver string
	FreezePolicy string
	CwdPolicy    string
	OwnerPolicy  string
}

type NonAITerminalHTTPRoute struct {
	Lane           NonAITerminalLane
	Method         string
	Route          string
	Handler        string
	WorkspaceBound bool
}

func NonAITerminalWorkspaceBindingContract() NonAITerminalWorkspaceBinding {
	return NonAITerminalWorkspaceBinding{
		RootResolver: "projectRootForVirtualPath then workspaceTerminalExecutionAt",
		FreezePolicy: "WorkspaceRootID stamped at terminal create and kept on Metadata/terminalStateItem",
		CwdPolicy:    "cwd must resolve inside the bound workspace root only",
		OwnerPolicy:  "prepareSharedSession stamps OwnerUserID/ProjectID; controls checked per action",
	}
}

func normalizeTerminalWorkspaceRootID(id string) string {
	id = normalizeWorkspaceRootID(id)
	if id == "" {
		return workspacePrimaryRootID
	}
	return id
}

func TerminalWorkspaceRootsMatch(left, right string) bool {
	return normalizeTerminalWorkspaceRootID(left) == normalizeTerminalWorkspaceRootID(right)
}

func RequiredNonAITerminalLanes() []NonAITerminalLane {
	return []NonAITerminalLane{
		NonAITerminalLaneCreate, NonAITerminalLaneInput, NonAITerminalLaneResize,
		NonAITerminalLaneStop, NonAITerminalLaneReconnect, NonAITerminalLaneHistory,
		NonAITerminalLaneLayout,
	}
}

func NonAITerminalHTTPRouteInventory() []NonAITerminalHTTPRoute {
	return []NonAITerminalHTTPRoute{
		{Lane: NonAITerminalLaneCreate, Method: "POST", Route: "/api/sessions", Handler: "sessionsRoot", WorkspaceBound: true},
		{Lane: NonAITerminalLaneInput, Method: "POST", Route: "/api/sessions/{id}/input", Handler: "sessionItem", WorkspaceBound: true},
		{Lane: NonAITerminalLaneResize, Method: "POST", Route: "/api/sessions/{id}/resize", Handler: "sessionItem", WorkspaceBound: true},
		{Lane: NonAITerminalLaneStop, Method: "POST", Route: "/api/sessions/{id}/stop", Handler: "sessionItem", WorkspaceBound: true},
		{Lane: NonAITerminalLaneReconnect, Method: "GET", Route: "/api/sessions/{id}/ws", Handler: "sessionItem", WorkspaceBound: true},
		{Lane: NonAITerminalLaneHistory, Method: "GET/PUT", Route: "/api/terminal-history", Handler: "terminalHistory", WorkspaceBound: true},
		{Lane: NonAITerminalLaneLayout, Method: "GET/POST", Route: "/api/state/tasks?scope=terminals", Handler: "terminalState", WorkspaceBound: true},
	}
}

func VerifyNonAITerminalRouteInventory(routes []NonAITerminalHTTPRoute) error {
	covered := map[NonAITerminalLane]int{}
	for _, route := range routes {
		covered[route.Lane]++
	}
	for _, lane := range RequiredNonAITerminalLanes() {
		if covered[lane] == 0 {
			return fmt.Errorf("non-AI terminal lane %q has no HTTP inventory row", lane)
		}
	}
	return nil
}

// WS-04.04 — non-AI SSH / remote terminal / file-transfer lane inventory and explicit profile binding.
type NonAISSHLane string
const (
	NonAISSHLaneProfiles       NonAISSHLane = "profiles"
	NonAISSHLaneConnectionTest NonAISSHLane = "connection_test"
	NonAISSHLaneHostKey        NonAISSHLane = "host_key"
	NonAISSHLaneRemoteTerminal NonAISSHLane = "remote_terminal"
)
type NonAITransferLane string
const (
	NonAITransferLaneProfiles     NonAITransferLane = "profiles"
	NonAITransferLaneTest         NonAITransferLane = "connection_test"
	NonAITransferLaneBrowse       NonAITransferLane = "browse"
	NonAITransferLaneMutate       NonAITransferLane = "mutate"
	NonAITransferLaneUpload       NonAITransferLane = "upload"
	NonAITransferLaneDownload     NonAITransferLane = "download"
	NonAITransferLaneJobs         NonAITransferLane = "jobs"
	NonAITransferLaneQueueControl NonAITransferLane = "queue_control"
)
type NonAIRemoteConnectionBinding struct {
	SSHProfileResourcePrefix      string
	TransferProfileResourcePrefix string
	PermissionPolicy              string
	TargetFreezePolicy            string
	AuditPolicy                   string
	ExecutorDefaultPolicy         string
}
type NonAISSHHTTPRoute struct {
	Lane            NonAISSHLane
	Method          string
	Route           string
	Handler         string
	PermissionScope string
	ProfileBound    bool
}
type NonAITransferHTTPRoute struct {
	Lane            NonAITransferLane
	Method          string
	Route           string
	Handler         string
	PermissionScope string
	ProfileBound    bool
}
func NonAISSHRemoteBindingContract() NonAIRemoteConnectionBinding {
	return NonAIRemoteConnectionBinding{
		SSHProfileResourcePrefix:      "ssh_profile:",
		TransferProfileResourcePrefix: "file_transfer:",
		PermissionPolicy:              "route policy via sharedRoutePermissions; handler gates use requireSharedActionPermission with profile-scoped resources",
		TargetFreezePolicy:            "remote SSH terminals set TargetType=ssh and TargetProfileID; local cwd/env rejected for remote sessions",
		AuditPolicy:                   "auditConnection records profile-targeted ssh_profile, ssh_connection, and file_transfer events",
		ExecutorDefaultPolicy:         "shared CER omits SSH executor targets when PermissionSSHUse is denied; no default cross-host access",
	}
}
func NonAISSHProfileBindingResource(profileID string) string {
	profileID = strings.TrimSpace(profileID)
	if profileID == "" {
		return "ssh_profile:"
	}
	return "ssh_profile:" + profileID
}
func NonAIFileTransferProfileBindingResource(profileID string) string {
	profileID = strings.TrimSpace(profileID)
	if profileID == "" {
		return "file_transfer:"
	}
	return "file_transfer:" + profileID
}
func SSHProfileIDsMatch(left, right string) bool {
	return strings.TrimSpace(left) == strings.TrimSpace(right)
}
func RemoteTerminalSSHProfileMatches(sessionProfileID, requestProfileID string) bool {
	requestProfileID = strings.TrimSpace(requestProfileID)
	if requestProfileID == "" {
		return false
	}
	return SSHProfileIDsMatch(sessionProfileID, requestProfileID)
}
func RequiredNonAISSHLanes() []NonAISSHLane {
	return []NonAISSHLane{
		NonAISSHLaneProfiles, NonAISSHLaneConnectionTest, NonAISSHLaneHostKey, NonAISSHLaneRemoteTerminal,
	}
}
func NonAISSHHTTPRouteInventory() []NonAISSHHTTPRoute {
	return []NonAISSHHTTPRoute{
		{Lane: NonAISSHLaneProfiles, Method: "GET", Route: "/api/ssh/profiles", Handler: "sshProfiles", PermissionScope: "ssh.use", ProfileBound: false},
		{Lane: NonAISSHLaneProfiles, Method: "POST", Route: "/api/ssh/profiles", Handler: "sshProfiles", PermissionScope: "ssh.use+settings.write", ProfileBound: false},
		{Lane: NonAISSHLaneProfiles, Method: "GET/PUT/DELETE", Route: "/api/ssh/profiles/{id}", Handler: "sshProfileItem", PermissionScope: "ssh.use(+settings.write)", ProfileBound: true},
		{Lane: NonAISSHLaneConnectionTest, Method: "POST", Route: "/api/ssh/test", Handler: "sshTest", PermissionScope: "ssh.use", ProfileBound: true},
		{Lane: NonAISSHLaneHostKey, Method: "POST", Route: "/api/ssh/host-key", Handler: "sshHostKeyRecovery", PermissionScope: "ssh.use", ProfileBound: true},
		{Lane: NonAISSHLaneRemoteTerminal, Method: "POST", Route: "/api/sessions", Handler: "sessionsRoot", PermissionScope: "ssh.use", ProfileBound: true},
	}
}
func VerifyNonAISSHRouteInventory(routes []NonAISSHHTTPRoute) error {
	covered := map[NonAISSHLane]int{}
	for _, route := range routes {
		covered[route.Lane]++
	}
	for _, lane := range RequiredNonAISSHLanes() {
		if covered[lane] == 0 {
			return fmt.Errorf("non-AI ssh lane %q has no HTTP inventory row", lane)
		}
	}
	return nil
}
func RequiredNonAITransferLanes() []NonAITransferLane {
	return []NonAITransferLane{
		NonAITransferLaneProfiles, NonAITransferLaneTest, NonAITransferLaneBrowse, NonAITransferLaneMutate,
		NonAITransferLaneUpload, NonAITransferLaneDownload, NonAITransferLaneJobs, NonAITransferLaneQueueControl,
	}
}
func NonAITransferHTTPRouteInventory() []NonAITransferHTTPRoute {
	return []NonAITransferHTTPRoute{
		{Lane: NonAITransferLaneProfiles, Method: "GET", Route: "/api/file-transfer/profiles", Handler: "fileTransferProfiles", PermissionScope: "transfer.read", ProfileBound: false},
		{Lane: NonAITransferLaneProfiles, Method: "POST", Route: "/api/file-transfer/profiles", Handler: "fileTransferProfiles", PermissionScope: "transfer.read+settings.write", ProfileBound: false},
		{Lane: NonAITransferLaneProfiles, Method: "GET/PUT/DELETE", Route: "/api/file-transfer/profiles/{id}", Handler: "fileTransferProfileItem", PermissionScope: "transfer.read(+settings.write)", ProfileBound: true},
		{Lane: NonAITransferLaneTest, Method: "POST", Route: "/api/file-transfer/test", Handler: "fileTransferTest", PermissionScope: "transfer.read", ProfileBound: true},
		{Lane: NonAITransferLaneBrowse, Method: "POST", Route: "/api/file-transfer/list", Handler: "fileTransferList", PermissionScope: "transfer.read", ProfileBound: true},
		{Lane: NonAITransferLaneMutate, Method: "POST", Route: "/api/file-transfer/mutate", Handler: "fileTransferMutate", PermissionScope: "transfer.read+upload|delete", ProfileBound: true},
		{Lane: NonAITransferLaneUpload, Method: "POST", Route: "/api/file-transfer/upload", Handler: "fileTransferUpload", PermissionScope: "transfer.read+transfer.upload", ProfileBound: true},
		{Lane: NonAITransferLaneDownload, Method: "POST", Route: "/api/file-transfer/remote-to-host", Handler: "fileTransferRemoteToHost", PermissionScope: "transfer.read+files.write", ProfileBound: true},
		{Lane: NonAITransferLaneJobs, Method: "POST", Route: "/api/file-transfer/jobs", Handler: "fileTransferJobs", PermissionScope: "transfer.read(+files|ssh by kind)", ProfileBound: true},
		{Lane: NonAITransferLaneQueueControl, Method: "POST", Route: "/api/file-transfer/jobs/control", Handler: "fileTransferJobsControl", PermissionScope: "project.admin", ProfileBound: true},
	}
}
func VerifyNonAITransferRouteInventory(routes []NonAITransferHTTPRoute) error {
	covered := map[NonAITransferLane]int{}
	for _, route := range routes {
		covered[route.Lane]++
	}
	for _, lane := range RequiredNonAITransferLanes() {
		if covered[lane] == 0 {
			return fmt.Errorf("non-AI file-transfer lane %q has no HTTP inventory row", lane)
		}
	}
	return nil
}
// WS-04.05 — non-AI LSP/editor lane inventory and workspace-root binding policy.

type NonAILSPLane string

const (
	NonAILSPLaneProbe       NonAILSPLane = "probe"
	NonAILSPLaneHover       NonAILSPLane = "hover"
	NonAILSPLaneDefinition  NonAILSPLane = "definition"
	NonAILSPLaneReferences  NonAILSPLane = "references"
	NonAILSPLaneRename      NonAILSPLane = "rename"
	NonAILSPLaneDiagnostics NonAILSPLane = "diagnostics"
)

type NonAILSPWorkspaceBinding struct {
	RootResolver        string
	ProcessPolicy       string
	URIMappingPolicy    string
	WorkspaceEditPolicy string
	VersionCheckPolicy  string
}

type NonAILSPHTTPRoute struct {
	Lane             NonAILSPLane
	Method           string
	Route            string
	Handler          string
	VirtualPathAware bool
}

func NonAILSPWorkspaceBindingContract() NonAILSPWorkspaceBinding {
	return NonAILSPWorkspaceBinding{
		RootResolver:        "projectRootForVirtualPath then resolveProjectPath for each request path",
		ProcessPolicy:       "ephemeral per-action subprocess from host PATH (exec.LookPath); no persistent LSP daemon in TaskDeck",
		URIMappingPolicy:    "initialize rootUri/workspaceFolders use bound root; API paths returned as virtual workspace paths",
		WorkspaceEditPolicy: "normalizeLSPWorkspaceEdit rejects documentChanges with create/rename/delete kinds; text edits only",
		VersionCheckPolicy:  "lsp.rename requires files.write; applied edits follow editor-session and projectMutate optimistic versioning",
	}
}

func RequiredNonAILSPLanes() []NonAILSPLane {
	return []NonAILSPLane{
		NonAILSPLaneProbe, NonAILSPLaneHover, NonAILSPLaneDefinition,
		NonAILSPLaneReferences, NonAILSPLaneRename, NonAILSPLaneDiagnostics,
	}
}

func NonAILSPHTTPRouteInventory() []NonAILSPHTTPRoute {
	return []NonAILSPHTTPRoute{
		{Lane: NonAILSPLaneProbe, Method: "GET", Route: "/api/lsp", Handler: "lspAPI", VirtualPathAware: true},
		{Lane: NonAILSPLaneHover, Method: "POST", Route: "/api/lsp", Handler: "lspAPI", VirtualPathAware: true},
		{Lane: NonAILSPLaneDefinition, Method: "POST", Route: "/api/lsp", Handler: "lspAPI", VirtualPathAware: true},
		{Lane: NonAILSPLaneReferences, Method: "POST", Route: "/api/lsp", Handler: "lspAPI", VirtualPathAware: true},
		{Lane: NonAILSPLaneRename, Method: "POST", Route: "/api/lsp", Handler: "lspAPI", VirtualPathAware: true},
		{Lane: NonAILSPLaneDiagnostics, Method: "POST", Route: "/api/lsp", Handler: "lspAPI", VirtualPathAware: true},
	}
}

func VerifyNonAILSPRouteInventory(routes []NonAILSPHTTPRoute) error {
	covered := map[NonAILSPLane]int{}
	for _, route := range routes {
		covered[route.Lane]++
	}
	for _, lane := range RequiredNonAILSPLanes() {
		if covered[lane] == 0 {
			return fmt.Errorf("non-AI lsp lane %q has no HTTP inventory row", lane)
		}
	}
	return nil
}

// WS-04.06 — scoped mutation leases, shell writer policy, cross-workspace copy/import.

type NonAIMutationScopedLeaseBinding struct {
	FileLeasePolicy      string
	GitLeasePolicy       string
	ShellWriterPolicy    string
	CrossWorkspacePolicy string
}

func NonAIMutationScopedLeaseBindingContract() NonAIMutationScopedLeaseBinding {
	return NonAIMutationScopedLeaseBinding{
		FileLeasePolicy:      "acquireSharedMutation(operation, resourceID) on projectMutate, editor save, uploads, archives, patch lanes",
		GitLeasePolicy:       "acquireSharedMutation(git.<action>, repository) in gitAction for shared-server workspace exclusion",
		ShellWriterPolicy:    "sharedPatchRawInputAllowed gates Patch terminal raw PTY writes to the active patch.run lock holder",
		CrossWorkspacePolicy: "copy/archive-import across distinct workspace roots requires explicit confirmed action and audit provenance",
	}
}

func WorkspaceBindingRootIDForRequest(requested string) string {
	requested = strings.TrimSpace(strings.ReplaceAll(requested, "\\", "/"))
	if requested == "" || requested == "." {
		return workspacePrimaryRootID
	}
	if !strings.HasPrefix(requested, workspaceVirtualRootPrefix) {
		return workspacePrimaryRootID
	}
	rootID, _, primary, err := ParseWorkspaceVirtualPathRequest(requested)
	if err != nil || primary {
		return workspacePrimaryRootID
	}
	return rootID
}

func WorkspaceMutationPathsCrossAttachedRoots(sourcePath, destPath string) bool {
	return WorkspaceBindingRootIDForRequest(sourcePath) != WorkspaceBindingRootIDForRequest(destPath)
}

func NonAIGitScopedLeaseOperation(action string) string {
	return "git." + strings.TrimSpace(action)
}

func NonAIGitActionRequiresScopedLease(action string) bool {
	return strings.TrimSpace(action) != ""
}

func RequiredNonAIMutationFileLeaseOperations() []string {
	return []string{
		"file.create", "file.mkdir", "file.copy", "file.trash", "file.restore", "file.rename",
		"file.write", "file.upload", "file.archive.create", "file.archive.extract",
		"patch.upload", "patch.run",
	}
}

func NonAIShellWriterPolicyContract() string {
	return "shared server Patch terminal websocket rejects raw input unless sharedPatchRawInputAllowed(sessionID,userID) for patch.run lock holder"
}

type NonAIMutationLeaseLane string

const (
	NonAIMutationLaneFileMutate     NonAIMutationLeaseLane = "file_mutate"
	NonAIMutationLaneGitMutate      NonAIMutationLeaseLane = "git_mutate"
	NonAIMutationLaneShellWriter    NonAIMutationLeaseLane = "shell_writer"
	NonAIMutationLaneCrossWorkspace NonAIMutationLeaseLane = "cross_workspace_import"
)

type NonAIMutationLeaseHTTPRoute struct {
	Lane    NonAIMutationLeaseLane
	Method  string
	Route   string
	Handler string
}

func RequiredNonAIMutationLeaseLanes() []NonAIMutationLeaseLane {
	return []NonAIMutationLeaseLane{
		NonAIMutationLaneFileMutate, NonAIMutationLaneGitMutate,
		NonAIMutationLaneShellWriter, NonAIMutationLaneCrossWorkspace,
	}
}

func NonAIMutationLeaseHTTPRouteInventory() []NonAIMutationLeaseHTTPRoute {
	return []NonAIMutationLeaseHTTPRoute{
		{Lane: NonAIMutationLaneFileMutate, Method: "POST", Route: "/api/project/mutate", Handler: "projectMutate"},
		{Lane: NonAIMutationLaneGitMutate, Method: "POST", Route: "/api/git/status", Handler: "gitAction"},
		{Lane: NonAIMutationLaneShellWriter, Method: "WS", Route: "/api/sessions/{id}", Handler: "sessionWebSocket"},
		{Lane: NonAIMutationLaneCrossWorkspace, Method: "POST", Route: "/api/project/archive/extract", Handler: "projectArchiveExtract"},
	}
}

func VerifyNonAIMutationLeaseRouteInventory(routes []NonAIMutationLeaseHTTPRoute) error {
	covered := map[NonAIMutationLeaseLane]int{}
	for _, route := range routes {
		covered[route.Lane]++
	}
	for _, lane := range RequiredNonAIMutationLeaseLanes() {
		if covered[lane] == 0 {
			return fmt.Errorf("non-AI mutation lease lane %q has no HTTP inventory row", lane)
		}
	}
	return nil
}

// WS-04.07 — Remote Access E2EE scope negotiation, live binding revocation, legacy client policy.

type NonAIE2EELane string

const (
	NonAIE2EELaneNegotiate NonAIE2EELane = "negotiate"
	NonAIE2EELaneList      NonAIE2EELane = "list"
	NonAIE2EELanePreview   NonAIE2EELane = "preview"
	NonAIE2EELanePaging    NonAIE2EELane = "paging"
	NonAIE2EELaneExecute   NonAIE2EELane = "execute"
	NonAIE2EELaneStream    NonAIE2EELane = "stream"
	NonAIE2EELaneUpdate    NonAIE2EELane = "update"
)

type NonAIE2EEActionRoute struct {
	Lane       NonAIE2EELane
	Operation  string
	ScopeBound bool
}

type NonAIE2EEWorkspaceBinding struct {
	NegotiationPolicy   string
	RevocationPolicy    string
	LegacyClientPolicy  string
	BindingDigestPolicy string
}

func NonAIE2EEWorkspaceBindingContract() NonAIE2EEWorkspaceBinding {
return NonAIE2EEWorkspaceBinding{
		NegotiationPolicy:   "session.features returns workspace_root_id, binding_generation and binding_digest; client echoes binding_digest on session.features to acknowledge",
		RevocationPolicy:    "attached-root catalog digest mismatch closes E2EE session; portal grant and password checks remain uncached per action",
		LegacyClientPolicy:  "single-source primary-only workspaces allow implicit binding; multi-source denies non-negotiation operations until digest acknowledged",
		BindingDigestPolicy: "SHA-256 over sorted available workspace roots (id, name, canonical path)",
	}
}

func RequiredNonAIE2EELanes() []NonAIE2EELane {
	return []NonAIE2EELane{
		NonAIE2EELaneNegotiate, NonAIE2EELaneList, NonAIE2EELanePreview,
		NonAIE2EELanePaging, NonAIE2EELaneExecute, NonAIE2EELaneStream, NonAIE2EELaneUpdate,
	}
}

func NonAIE2EEActionRouteInventory() []NonAIE2EEActionRoute {
	return []NonAIE2EEActionRoute{
		{Lane: NonAIE2EELaneNegotiate, Operation: "session.features", ScopeBound: true},
		{Lane: NonAIE2EELaneList, Operation: "files.root", ScopeBound: true},
		{Lane: NonAIE2EELaneList, Operation: "tasks.preview", ScopeBound: true},
		{Lane: NonAIE2EELanePreview, Operation: "project.info", ScopeBound: true},
		{Lane: NonAIE2EELanePreview, Operation: "tasks.inspect", ScopeBound: true},
		{Lane: NonAIE2EELanePaging, Operation: "tasks.preview.next", ScopeBound: true},
		{Lane: NonAIE2EELanePaging, Operation: "files.root.next", ScopeBound: true},
		{Lane: NonAIE2EELaneExecute, Operation: "tasks.run", ScopeBound: true},
		{Lane: NonAIE2EELaneStream, Operation: "terminal.poll", ScopeBound: true},
		{Lane: NonAIE2EELaneUpdate, Operation: "git.commit", ScopeBound: true},
	}
}

func VerifyNonAIE2EEActionRouteInventory(routes []NonAIE2EEActionRoute) error {
	covered := map[NonAIE2EELane]int{}
	for _, route := range routes {
		covered[route.Lane]++
	}
	for _, lane := range RequiredNonAIE2EELanes() {
		if covered[lane] == 0 {
			return fmt.Errorf("non-AI e2ee lane %q has no action inventory row", lane)
		}
	}
	return nil
}

// WS-04.08 — non-AI task/workflow/schedule delegation (WS-T); route matrix §16.

type NonAITaskTransport string

const (
	NonAITaskTransportHTTP   NonAITaskTransport = "http"
	NonAITaskTransportWebSocket NonAITaskTransport = "websocket"
	NonAITaskTransportWorker NonAITaskTransport = "worker"
	NonAITaskTransportCLI     NonAITaskTransport = "cli"
)

type NonAITaskRouteStatus string

const (
	NonAITaskRouteRouted     NonAITaskRouteStatus = "ROUTED_AND_VERIFIED"
	NonAITaskRouteLegacyOnly NonAITaskRouteStatus = "LEGACY_ONLY"
	NonAITaskRouteDenied     NonAITaskRouteStatus = "BACKEND_DENIED"
)

type NonAITaskLane string

const (
	NonAITaskLaneCatalog  NonAITaskLane = "catalog"
	NonAITaskLaneWorkflow NonAITaskLane = "workflow"
	NonAITaskLaneRun      NonAITaskLane = "run"
	NonAITaskLaneHistory  NonAITaskLane = "history"
	NonAITaskLaneUIState  NonAITaskLane = "ui_state"
	NonAITaskLaneSchedule NonAITaskLane = "schedule"
	NonAITaskLaneWorker   NonAITaskLane = "worker"
	NonAITaskLaneRemote   NonAITaskLane = "remote"
)

type NonAITaskRoute struct {
	Lane           NonAITaskLane
	Transport      NonAITaskTransport
	Method         string
	Route          string
	Handler        string
	WorkspaceBound bool
	Status         NonAITaskRouteStatus
}

type NonAITaskWorkspaceBinding struct {
	CatalogPolicy         string
	WorkflowPolicy        string
	ExecutionPolicy       string
	SchedulePolicy        string
	DisabledBackendPolicy string
}

func NonAITaskWorkspaceBindingContract() NonAITaskWorkspaceBinding {
	return NonAITaskWorkspaceBinding{
		CatalogPolicy:         "loadWorkspaceTasks merges attached roots; workspaceTaskByID resolves scoped identity",
		WorkflowPolicy:        "workspaceWorkflowByTaskID compiles dependsOn against the bound root catalog only",
		ExecutionPolicy:       "sessions kind=task and /api/task-runs stay workspace-bound; stale cards fail closed",
		SchedulePolicy:        "task target uses workspaceWorkflowByTaskID; command target disabled under multi-source",
		DisabledBackendPolicy: "BACKEND_DENIED inventory rows must not fall back to primary s.Workspace",
	}
}

func NonAIMultiSourceWorkspaceCatalog(views []workspaceRootView) bool {
	for _, view := range views {
		if view.Available && !view.Primary {
			return true
		}
	}
	return false
}

func (s *Server) nonAITaskMultiSourceCatalog() (bool, error) {
	views, err := s.workspaceRootViews(!s.Config.SharedServerEnabled)
	if err != nil {
		return false, err
	}
	return NonAIMultiSourceWorkspaceCatalog(views), nil
}

func (s *Server) NonAITaskScheduleCommandBackendDenied() (bool, error) {
	return s.nonAITaskMultiSourceCatalog()
}

func RequiredNonAITaskLanes() []NonAITaskLane {
	return []NonAITaskLane{
		NonAITaskLaneCatalog, NonAITaskLaneWorkflow, NonAITaskLaneRun, NonAITaskLaneHistory,
		NonAITaskLaneUIState, NonAITaskLaneSchedule, NonAITaskLaneWorker, NonAITaskLaneRemote,
	}
}

func NonAITaskRouteInventory() []NonAITaskRoute {
	return []NonAITaskRoute{
		{Lane: NonAITaskLaneCatalog, Transport: NonAITaskTransportHTTP, Method: "GET", Route: "/api/tasks", Handler: "tasks", WorkspaceBound: true, Status: NonAITaskRouteRouted},
		{Lane: NonAITaskLaneWorkflow, Transport: NonAITaskTransportHTTP, Method: "GET", Route: "/api/tasks", Handler: "loadWorkspaceTasks", WorkspaceBound: true, Status: NonAITaskRouteRouted},
		{Lane: NonAITaskLaneRun, Transport: NonAITaskTransportHTTP, Method: "POST", Route: "/api/sessions", Handler: "sessionsRoot", WorkspaceBound: true, Status: NonAITaskRouteRouted},
		{Lane: NonAITaskLaneRun, Transport: NonAITaskTransportWebSocket, Method: "GET", Route: "/api/sessions/{id}/ws", Handler: "sessionWebSocket", WorkspaceBound: true, Status: NonAITaskRouteRouted},
		{Lane: NonAITaskLaneRun, Transport: NonAITaskTransportHTTP, Method: "POST", Route: "/api/task-runs", Handler: "taskRuns", WorkspaceBound: true, Status: NonAITaskRouteRouted},
		{Lane: NonAITaskLaneHistory, Transport: NonAITaskTransportHTTP, Method: "GET", Route: "/api/task-runs", Handler: "taskRuns", WorkspaceBound: true, Status: NonAITaskRouteRouted},
		{Lane: NonAITaskLaneHistory, Transport: NonAITaskTransportHTTP, Method: "GET", Route: "/api/task-runs/log", Handler: "taskRunLog", WorkspaceBound: true, Status: NonAITaskRouteRouted},
		{Lane: NonAITaskLaneUIState, Transport: NonAITaskTransportHTTP, Method: "GET/PUT", Route: "/api/state/tasks", Handler: "taskState", WorkspaceBound: false, Status: NonAITaskRouteLegacyOnly},
		{Lane: NonAITaskLaneSchedule, Transport: NonAITaskTransportHTTP, Method: "GET/POST", Route: "/api/schedules", Handler: "schedulesAPI", WorkspaceBound: true, Status: NonAITaskRouteRouted},
		{Lane: NonAITaskLaneSchedule, Transport: NonAITaskTransportHTTP, Method: "GET", Route: "/api/schedules/log", Handler: "scheduleLogAPI", WorkspaceBound: true, Status: NonAITaskRouteRouted},
		{Lane: NonAITaskLaneSchedule, Transport: NonAITaskTransportHTTP, Method: "GET", Route: "/api/schedules/repositories", Handler: "scheduleRepositoriesAPI", WorkspaceBound: true, Status: NonAITaskRouteRouted},
		{Lane: NonAITaskLaneWorker, Transport: NonAITaskTransportWorker, Method: "INTERNAL", Route: "scheduleDequeue", Handler: "scheduleExecuteAttempt", WorkspaceBound: true, Status: NonAITaskRouteRouted},
		{Lane: NonAITaskLaneRemote, Transport: NonAITaskTransportHTTP, Method: "E2EE", Route: "tasks.preview|tasks.run|tasks.inspect", Handler: "remote_access_dispatch", WorkspaceBound: true, Status: NonAITaskRouteRouted},
		{Lane: NonAITaskLaneRun, Transport: NonAITaskTransportCLI, Method: "N/A", Route: "cmd/vscode_tasks_menu", Handler: "bootstrapWorkspaceTasks", WorkspaceBound: false, Status: NonAITaskRouteDenied},
	}
}

func VerifyNonAITaskRouteInventory(routes []NonAITaskRoute) error {
	covered := map[NonAITaskLane]int{}
	for _, route := range routes {
		covered[route.Lane]++
	}
	for _, lane := range RequiredNonAITaskLanes() {
		if covered[lane] == 0 {
			return fmt.Errorf("non-AI task lane %q has no route inventory row", lane)
		}
	}
	return nil
}

// WS-05.01 — conversation journal scope vs execution source (WS-AI01 slice).

type NonAIAgentLane string

const (
	NonAIAgentLaneConversation NonAIAgentLane = "conversation_journal"
	NonAIAgentLaneSession      NonAIAgentLane = "session_journal"
	NonAIAgentLaneRunSnapshot  NonAIAgentLane = "run_snapshot"
	NonAIAgentLaneRunChild     NonAIAgentLane = "run_child"
	NonAIAgentLaneRunResolve   NonAIAgentLane = "run_resolve"
)

type NonAIAgentHTTPRoute struct {
	Lane              NonAIAgentLane
	Method            string
	Route             string
	Handler           string
	JournalOwnerBound bool
	ExecutionBound    bool
}

type NonAIAgentWorkspaceBinding struct {
	JournalScopePolicy        string
	ConversationBindingPolicy string
	RunChildBindingPolicy     string
	ExecutionSourcePolicy     string
}

func NonAIAgentOwnerJournalWorkspace(s *Server) string {
	if s == nil {
		return ""
	}
	return s.agentOwnerWorkspace()
}

func NonAIAgentWorkspaceBindingContract() NonAIAgentWorkspaceBinding {
	return NonAIAgentWorkspaceBinding{
		JournalScopePolicy:        "agentchat.NewProjectStore(privateState, agentOwnerWorkspace(), projectID); matchesProject rejects foreign workspace/project journals",
		ConversationBindingPolicy: "agentchat.NewSession pins owner journal workspace + project_id; durable conversation_id equals session id",
		RunChildBindingPolicy:     "agentrun.WorkspaceRegistry.ResolveRun validates immutable RunSpec.ExecutionWorkspaceID child bindings",
		ExecutionSourcePolicy:     "ResolveAgentRunInputs and BuildAgentRunWorkspacePack read files from binding.WorktreePath, not UI s.Workspace",
	}
}

func RequiredNonAIAgentLanes() []NonAIAgentLane {
	return []NonAIAgentLane{
		NonAIAgentLaneConversation, NonAIAgentLaneSession,
		NonAIAgentLaneRunSnapshot, NonAIAgentLaneRunChild, NonAIAgentLaneRunResolve,
	}
}

func NonAIAgentHTTPRouteInventory() []NonAIAgentHTTPRoute {
	return []NonAIAgentHTTPRoute{
		{Lane: NonAIAgentLaneConversation, Method: "GET/POST", Route: "/api/agent/conversations", Handler: "agentConversationsAPI", JournalOwnerBound: true},
		{Lane: NonAIAgentLaneConversation, Method: "GET", Route: "/api/agent/conversations/{id}", Handler: "agentConversationItemAPI", JournalOwnerBound: true},
		{Lane: NonAIAgentLaneSession, Method: "GET/POST", Route: "/api/agent/sessions", Handler: "agentChatSessionsAPI", JournalOwnerBound: true},
		{Lane: NonAIAgentLaneRunSnapshot, Method: "POST", Route: "/api/agent/context-snapshots", Handler: "agentContextSnapshotAPI", JournalOwnerBound: true, ExecutionBound: true},
		{Lane: NonAIAgentLaneRunChild, Method: "POST", Route: "/api/agent/runs/worktrees", Handler: "agentRunWorktreeAPI", JournalOwnerBound: true, ExecutionBound: true},
		{Lane: NonAIAgentLaneRunResolve, Method: "INTERNAL", Route: "ResolveAgentRunInputs", Handler: "ResolveAgentRunInputs", JournalOwnerBound: true, ExecutionBound: true},
	}
}

func VerifyNonAIAgentHTTPRouteInventory(routes []NonAIAgentHTTPRoute) error {
	covered := map[NonAIAgentLane]int{}
	for _, route := range routes {
		covered[route.Lane]++
	}
	for _, lane := range RequiredNonAIAgentLanes() {
		if covered[lane] == 0 {
			return fmt.Errorf("non-AI agent lane %q has no HTTP inventory row", lane)
		}
	}
	return nil
}

// WS-05.02 — shared execution workspace resolver adapter.

type NonAIAgentExecutionMode string

const (
	NonAIAgentExecutionLegacy        NonAIAgentExecutionMode = "legacy"
	NonAIAgentExecutionUnifiedRun    NonAIAgentExecutionMode = "unified_run"
	NonAIAgentExecutionTaskPlan      NonAIAgentExecutionMode = "task_plan"
	NonAIAgentExecutionCoordination  NonAIAgentExecutionMode = "coordination"
)

type NonAIAgentExecutionResolver struct {
	LegacyPolicy         string
	UnifiedRunPolicy     string
	TaskPlanPolicy       string
	CoordinationPolicy   string
	NoUIFallbackPolicy string
}

func NonAIAgentExecutionResolverContract() NonAIAgentExecutionResolver {
	return NonAIAgentExecutionResolver{
		LegacyPolicy:         "agentLegacyExecutionScope pins owner journal; legacy tool lanes execute on owner journal until a run child exists",
		UnifiedRunPolicy:     "agentUnifiedExecutionScope and agentExecutionServer bind Unified Run tools to ResolveAgentRunInputs.ExecutionWorkspacePath",
		TaskPlanPolicy:       "agentTaskPlanExecutionScope reuses owner journal metadata; bound task commands verify cwd against execution scope not UI s.Workspace",
		CoordinationPolicy:   "agentCoordinationExecutionScope is journal-only; peer coordination never reads UI-selected execution roots",
		NoUIFallbackPolicy:   "agentOwnerJournalProjectIdentity and agentExecutionAdmissionRejectsUIFallback deny tool admission when only s.Workspace differs",
	}
}

func RequiredNonAIAgentExecutionModes() []NonAIAgentExecutionMode {
	return []NonAIAgentExecutionMode{
		NonAIAgentExecutionLegacy, NonAIAgentExecutionUnifiedRun,
		NonAIAgentExecutionTaskPlan, NonAIAgentExecutionCoordination,
	}
}

func VerifyNonAIAgentExecutionResolverContract(contract NonAIAgentExecutionResolver) error {
	if contract.LegacyPolicy == "" || contract.UnifiedRunPolicy == "" || contract.TaskPlanPolicy == "" ||
		contract.CoordinationPolicy == "" || contract.NoUIFallbackPolicy == "" {
		return fmt.Errorf("non-AI agent execution resolver contract incomplete: %+v", contract)
	}
	return nil
}

// WS-05.03 — transition/runtime lanes pinned to owner journal binding.

type NonAIAgentRuntimeLane string

const (
	NonAIAgentRuntimeRetry         NonAIAgentRuntimeLane = "retry"
	NonAIAgentRuntimeCancel          NonAIAgentRuntimeLane = "cancel"
	NonAIAgentRuntimeAutoContinue    NonAIAgentRuntimeLane = "auto_continue"
	NonAIAgentRuntimeAutoFeedback    NonAIAgentRuntimeLane = "auto_feedback"
	NonAIAgentRuntimeProviderSelect  NonAIAgentRuntimeLane = "provider_select"
	NonAIAgentRuntimeContextSnapshot NonAIAgentRuntimeLane = "context_snapshot"
)

type NonAIAgentRuntimeBinding struct {
	RetryNamespacePolicy          string
	CancelNamespacePolicy         string
	AutoContinueNamespacePolicy   string
	AutoFeedbackNamespacePolicy   string
	ProviderScopePolicy           string
	ContextSnapshotIdentityPolicy string
	UCEPostFeedbackIdentityPolicy string
}

func NonAIAgentRuntimeBindingContract() NonAIAgentRuntimeBinding {
	return NonAIAgentRuntimeBinding{
		RetryNamespacePolicy:          "agentOwnerJournalRuntimeNamespace keys agentRetrySnapshot and registerAgentRequest; never s.Workspace UI selection",
		CancelNamespacePolicy:         "session cancel/stop uses agentOwnerJournalRuntimeNamespace so in-flight provider turns match durable journal scope",
		AutoContinueNamespacePolicy:   "continue-from and Auto Patch admission consult agentOwnerJournalRuntimeNamespace before reusing request handles",
		AutoFeedbackNamespacePolicy:   "auto feedback backoff keys use owner journal runtime namespace",
		ProviderScopePolicy:           "agentProviderProjectScope reads identity from agentOwnerWorkspace; scheduler discovery inherits the same scope digest",
		ContextSnapshotIdentityPolicy: "agent_context_group_api and context snapshots resolve project via agentOwnerWorkspace",
		UCEPostFeedbackIdentityPolicy: "agentPrepareUCEPostState resolves project via agentOwnerJournalProjectIdentity not UI workspace",
	}
}

func RequiredNonAIAgentRuntimeLanes() []NonAIAgentRuntimeLane {
	return []NonAIAgentRuntimeLane{
		NonAIAgentRuntimeRetry, NonAIAgentRuntimeCancel, NonAIAgentRuntimeAutoContinue,
		NonAIAgentRuntimeAutoFeedback, NonAIAgentRuntimeProviderSelect, NonAIAgentRuntimeContextSnapshot,
	}
}

func VerifyNonAIAgentRuntimeBindingContract(contract NonAIAgentRuntimeBinding) error {
	if contract.RetryNamespacePolicy == "" || contract.CancelNamespacePolicy == "" || contract.AutoContinueNamespacePolicy == "" ||
		contract.AutoFeedbackNamespacePolicy == "" || contract.ProviderScopePolicy == "" || contract.ContextSnapshotIdentityPolicy == "" ||
		contract.UCEPostFeedbackIdentityPolicy == "" {
		return fmt.Errorf("non-AI agent runtime binding contract incomplete: %+v", contract)
	}
	return nil
}
// WS-05.04 — native tools, registry/evidence and physical storage (WS-AI03/04/12 umbrella).

type NonAIAgentNativeScopeSurface string

const (
	NonAIAgentNativeSurfaceCollect     NonAIAgentNativeScopeSurface = "collect_flow"
	NonAIAgentNativeSurfaceUCERegistry NonAIAgentNativeScopeSurface = "uce_registry"
	NonAIAgentNativeSurfaceUCMRecall   NonAIAgentNativeScopeSurface = "ucm_recall"
	NonAIAgentNativeSurfaceEvidence    NonAIAgentNativeScopeSurface = "native_evidence"
)

type NonAIAgentNativeScopeBinding struct {
	CollectPhysicalRootPolicy     string
	UCERegistryRootPolicy         string
	UCEProjectIdentityPolicy      string
	UCMScopeRootPolicy            string
	NativeEvidenceCwdPolicy       string
	SharedHistoryEvidencePolicy   string
	ReceiptIdentityPreservePolicy string
}

func NonAIAgentNativeScopeBindingContract() NonAIAgentNativeScopeBinding {
	return NonAIAgentNativeScopeBinding{
		CollectPhysicalRootPolicy:     "agentChatRunCollection binds UCM/UCR/Manifest and installed-contract roots to agentOwnerWorkspace not UI s.Workspace",
		UCERegistryRootPolicy:         "agentUCERegistry and agentUCERegistryLookupScope canonicalize owner journal symlinks for sharedUCERegistries",
		UCEProjectIdentityPolicy:      "UCE registry scope resolves project via agentOwnerJournalProjectIdentity",
		UCMScopeRootPolicy:            "agentUCMScope physical root uses owner journal; artifact owner stays agentArtifactOwnerScope",
		NativeEvidenceCwdPolicy:       "agentNativePatchEvidenceMetadataAllowed compares patch broker Cwd to agentOwnerWorkspace",
		SharedHistoryEvidencePolicy:   "shared native history reconcile reads patch_tool history under agentOwnerWorkspace",
		ReceiptIdentityPreservePolicy: "Task/native receipt MAC and scope fields unchanged; only storage roots follow owner journal",
	}
}

func RequiredNonAIAgentNativeScopeSurfaces() []NonAIAgentNativeScopeSurface {
	return []NonAIAgentNativeScopeSurface{
		NonAIAgentNativeSurfaceCollect, NonAIAgentNativeSurfaceUCERegistry,
		NonAIAgentNativeSurfaceUCMRecall, NonAIAgentNativeSurfaceEvidence,
	}
}

func VerifyNonAIAgentNativeScopeBindingContract(contract NonAIAgentNativeScopeBinding) error {
	if contract.CollectPhysicalRootPolicy == "" || contract.UCERegistryRootPolicy == "" ||
		contract.UCEProjectIdentityPolicy == "" || contract.UCMScopeRootPolicy == "" ||
		contract.NativeEvidenceCwdPolicy == "" || contract.SharedHistoryEvidencePolicy == "" ||
		contract.ReceiptIdentityPreservePolicy == "" {
		return fmt.Errorf("non-AI agent native scope binding contract incomplete: %+v", contract)
	}
	return nil
}



// WS-05.05 — workspace management UI hooks (B13 umbrella).

type NonAIAgentWorkspaceUIOperation string

const (
	NonAIAgentWorkspaceUIOpList    NonAIAgentWorkspaceUIOperation = "list"
	NonAIAgentWorkspaceUIOpInspect NonAIAgentWorkspaceUIOperation = "inspect"
	NonAIAgentWorkspaceUIOpReconcile NonAIAgentWorkspaceUIOperation = "reconcile"
	NonAIAgentWorkspaceUIOpCreate  NonAIAgentWorkspaceUIOperation = "create_worktree"
	NonAIAgentWorkspaceUIOpMutate  NonAIAgentWorkspaceUIOperation = "mutate_intent"
	NonAIAgentWorkspaceUIOpPending NonAIAgentWorkspaceUIOperation = "pending_intents"
)

type NonAIAgentWorkspaceUIBinding struct {
	ListInspectPolicy          string
	PendingIntentPolicy        string
	CreateWorktreePolicy       string
	MutationCASPolicy          string
	UIRenamePolicy             string
	ImportApprovalPolicy       string
	MigrationReadOnlyPolicy    string
	GrantInheritanceDenyPolicy string
}

func NonAIAgentWorkspaceUIBindingContract() NonAIAgentWorkspaceUIBinding {
	return NonAIAgentWorkspaceUIBinding{
		ListInspectPolicy:          "agentWorkspaceListAPI and agentWorkspaceItemAPI return WorkspaceView only; owner scope from authenticated context",
		PendingIntentPolicy:        "GET /api/agent/runs/workspaces returns scope-filtered recorded intents without filesystem paths",
		CreateWorktreePolicy:       "POST /api/agent/runs/worktrees persists create intent with detached binding",
		MutationCASPolicy:          "POST /api/agent/runs/workspaces records rebind/archive/import intents with expected_revision CAS",
		UIRenamePolicy:             "Browser display labels are local-only aliases keyed by workspace_id",
		ImportApprovalPolicy:       "import mutation requires approved_attach and owner-relative execution_path via RegisterExisting",
		MigrationReadOnlyPolicy:    "Ambiguous legacy sessions stay read-only until explicit bind in UI",
		GrantInheritanceDenyPolicy: "Workspace UI never copies automation grants across conversations or rebinds",
	}
}

func RequiredNonAIAgentWorkspaceUIOperations() []NonAIAgentWorkspaceUIOperation {
	return []NonAIAgentWorkspaceUIOperation{
		NonAIAgentWorkspaceUIOpList, NonAIAgentWorkspaceUIOpInspect, NonAIAgentWorkspaceUIOpReconcile,
		NonAIAgentWorkspaceUIOpCreate, NonAIAgentWorkspaceUIOpMutate, NonAIAgentWorkspaceUIOpPending,
	}
}

func VerifyNonAIAgentWorkspaceUIBindingContract(contract NonAIAgentWorkspaceUIBinding) error {
	if contract.ListInspectPolicy == "" || contract.PendingIntentPolicy == "" || contract.CreateWorktreePolicy == "" ||
		contract.MutationCASPolicy == "" || contract.UIRenamePolicy == "" || contract.ImportApprovalPolicy == "" ||
		contract.MigrationReadOnlyPolicy == "" || contract.GrantInheritanceDenyPolicy == "" {
		return fmt.Errorf("non-AI agent workspace UI binding contract incomplete: %+v", contract)
	}
	return nil
}

func NonAIAgentWorkspaceManagementHTTPRoutes() []NonAIAgentHTTPRoute {
	return []NonAIAgentHTTPRoute{
		{Lane: NonAIAgentLaneRunChild, Method: "GET/POST", Route: "/api/agent/runs/workspaces", Handler: "agentWorkspaceListAPI", JournalOwnerBound: true},
		{Lane: NonAIAgentLaneRunChild, Method: "GET/POST", Route: "/api/agent/runs/workspaces/{id}", Handler: "agentWorkspaceItemAPI", JournalOwnerBound: true},
		{Lane: NonAIAgentLaneRunChild, Method: "POST", Route: "/api/agent/runs/worktrees", Handler: "agentRunWorktreeAPI", JournalOwnerBound: true, ExecutionBound: true},
	}
}

func VerifyNonAIAgentWorkspaceManagementRoutes(routes []NonAIAgentHTTPRoute) error {
	want := map[string]bool{"agentWorkspaceListAPI": false, "agentWorkspaceItemAPI": false, "agentRunWorktreeAPI": false}
	for _, route := range routes {
		if _, ok := want[route.Handler]; ok {
			want[route.Handler] = true
		}
	}
	for handler, ok := range want {
		if !ok {
			return fmt.Errorf("workspace management route missing handler %q", handler)
		}
	}
	return nil
}

// WS-05.06 — B15 umbrella integration with WS-AI14 acceptance surfaces.

type NonAIAgentAIRuntimeIntegrationSurface string

const (
	NonAIAgentAISurfaceToolReceiptRouting  NonAIAgentAIRuntimeIntegrationSurface = "tool_receipt_routing"
	NonAIAgentAISurfaceProviderHotSwitch   NonAIAgentAIRuntimeIntegrationSurface = "provider_hot_switch"
	NonAIAgentAISurfaceSharedRoleRevocation NonAIAgentAIRuntimeIntegrationSurface = "shared_role_revocation"
	NonAIAgentAISurfaceModelRepair         NonAIAgentAIRuntimeIntegrationSurface = "model_repair"
	NonAIAgentAISurfaceLongContextPrefix   NonAIAgentAIRuntimeIntegrationSurface = "long_context_prefix"
)

type NonAIAgentAIRuntimeIntegration struct {
	ToolReceiptRoutingPolicy   string
	ProviderHotSwitchPolicy    string
	SharedRoleRevocationPolicy string
	ModelRepairPolicy          string
	LongContextPrefixPolicy    string
	UCECrossRunRegistryPolicy  string
}

func NonAIAgentAIRuntimeIntegrationContract() NonAIAgentAIRuntimeIntegration {
	return NonAIAgentAIRuntimeIntegration{
		ToolReceiptRoutingPolicy: "GET /api/agent/conversations/{id}/tools/{call_id}/uce-receipt via agentUCEReceiptAPI; journal owner workspace, unique tool call binding, and agentUCEReceiptCallMatches digest/run provenance",
		ProviderHotSwitchPolicy:  "agentContextSnapshotAPI pins ParentTurnID and ExcludedPendingRunIDs so overlapping runs keep independent provider/model binding; retry preserves ProviderConfigVersion and AttemptID",
		SharedRoleRevocationPolicy: "shared identity cross-project cookies denied; sharedCERAdmission and shared transcript/import APIs return 403 when settings permissions revoked",
		ModelRepairPolicy: "ownerAgentRunProviderResolver resolves pinned provider config on run retry and rejects rotated credentials; agentRepairableDenialOutput limits tool/UCE repair to retryable native denials",
		LongContextPrefixPolicy: "agentchat unifiedPrefixBaselines keys provider cache prefix by request body digest; identical successful payloads report zero_read_stable_local_prefix without cross-scope leakage",
		UCECrossRunRegistryPolicy: "agentUCERegistry and agentUCERegistryLookupScope reuse owner-journal registry; RunID/ProviderID are provenance only for delivered F handles across hot-switch",
	}
}

func RequiredNonAIAgentAIRuntimeIntegrationSurfaces() []NonAIAgentAIRuntimeIntegrationSurface {
	return []NonAIAgentAIRuntimeIntegrationSurface{
		NonAIAgentAISurfaceToolReceiptRouting, NonAIAgentAISurfaceProviderHotSwitch,
		NonAIAgentAISurfaceSharedRoleRevocation, NonAIAgentAISurfaceModelRepair,
		NonAIAgentAISurfaceLongContextPrefix,
	}
}

func VerifyNonAIAgentAIRuntimeIntegrationContract(contract NonAIAgentAIRuntimeIntegration) error {
	if contract.ToolReceiptRoutingPolicy == "" || contract.ProviderHotSwitchPolicy == "" ||
		contract.SharedRoleRevocationPolicy == "" || contract.ModelRepairPolicy == "" ||
		contract.LongContextPrefixPolicy == "" || contract.UCECrossRunRegistryPolicy == "" {
		return fmt.Errorf("non-AI agent AI runtime integration contract incomplete: %+v", contract)
	}
	return nil
}

type NonAIAgentAIRuntimeRegression struct {
	Surface  NonAIAgentAIRuntimeIntegrationSurface
	TestName string
}

func NonAIAgentAIRuntimeIntegrationRegressions() []NonAIAgentAIRuntimeRegression {
	return []NonAIAgentAIRuntimeRegression{
		{NonAIAgentAISurfaceToolReceiptRouting, "TestOMPUCEReceiptProjection"},
		{NonAIAgentAISurfaceProviderHotSwitch, "TestComposerRunCanOverlapGPTRunRetryAndStopIndependently"},
		{NonAIAgentAISurfaceSharedRoleRevocation, "TestSharedReleaseAcceptanceTwoDaemonsOneIdentityDB"},
		{NonAIAgentAISurfaceModelRepair, "TestOwnerRunRetryResolvesPinnedConfigAndRejectsRotatedCredential"},
		{NonAIAgentAISurfaceLongContextPrefix, "TestUnifiedPrefixBaselineSuccessfulAndOrdered"},
	}
}

func VerifyNonAIAgentAIRuntimeIntegrationRegressions(rows []NonAIAgentAIRuntimeRegression) error {
	covered := map[NonAIAgentAIRuntimeIntegrationSurface]bool{}
	for _, row := range rows {
		if row.TestName == "" {
			return fmt.Errorf("missing regression test for surface %q", row.Surface)
		}
		covered[row.Surface] = true
	}
	for _, surface := range RequiredNonAIAgentAIRuntimeIntegrationSurfaces() {
		if !covered[surface] {
			return fmt.Errorf("surface %q has no WS-AI14 regression mapping", surface)
		}
	}
	return nil
}

func NonAIAgentAIRuntimeIntegrationHTTPRoutes() []NonAIAgentHTTPRoute {
	return []NonAIAgentHTTPRoute{
		{Lane: NonAIAgentLaneSession, Method: "GET", Route: "/api/agent/conversations/{id}/tools/{call_id}/uce-receipt", Handler: "agentUCEReceiptAPI", JournalOwnerBound: true},
	}
}

func VerifyNonAIAgentAIRuntimeIntegrationRoutes(routes []NonAIAgentHTTPRoute) error {
	for _, route := range routes {
		if route.Handler == "agentUCEReceiptAPI" && route.JournalOwnerBound {
			return nil
		}
	}
	return fmt.Errorf("uce-receipt route missing journal-bound agentUCEReceiptAPI handler")
}

// WS-06.01 — physical runtime path inventory (B05).

type NonAIPhysicalRuntimePathKind string

type NonAIPhysicalStorageClass string

const (
	NonAIPhysicalClassInternalState   NonAIPhysicalStorageClass = "internal_runtime_state"
	NonAIPhysicalClassTrustedReceipt  NonAIPhysicalStorageClass = "trusted_native_receipt"
	NonAIPhysicalClassPrivateOffTree  NonAIPhysicalStorageClass = "private_off_tree"
)

const (
	NonAIPhysicalPathNativeQueue         NonAIPhysicalRuntimePathKind = "native_manual_queue"
	NonAIPhysicalPathQueueRetryAlias   NonAIPhysicalRuntimePathKind = "queue_retry_alias"
	NonAIPhysicalPathPatchedArchive    NonAIPhysicalRuntimePathKind = "patched_archive"
	NonAIPhysicalPathCollectArchive    NonAIPhysicalRuntimePathKind = "collect_result_archive"
	NonAIPhysicalPathPatchToolHistory  NonAIPhysicalRuntimePathKind = "patch_tool_history_report"
	NonAIPhysicalPathPatchToolLastRun  NonAIPhysicalRuntimePathKind = "patch_tool_last_run_state"
	NonAIPhysicalPathUCERegistry       NonAIPhysicalRuntimePathKind = "uce_registry"
	NonAIPhysicalPathUCMRegistry       NonAIPhysicalRuntimePathKind = "ucm_registry_artifact"
	NonAIPhysicalPathPrivateVault      NonAIPhysicalRuntimePathKind = "private_package_vault"
	NonAIPhysicalPathPrivateRuntime    NonAIPhysicalRuntimePathKind = "private_native_runtime_dir"
	NonAIPhysicalPathJournalLedger     NonAIPhysicalRuntimePathKind = "conversation_tool_ledger"
	NonAIPhysicalPathDispatchMarker    NonAIPhysicalRuntimePathKind = "dispatch_claim_marker"
)

type NonAIPhysicalRuntimePathEntry struct {
	Kind              NonAIPhysicalRuntimePathKind
	RelativePattern   string
	Class             NonAIPhysicalStorageClass
	ConsumerPolicy    string
	MarkerIsAuthority bool
}

func NonAIPhysicalRuntimePathInventory() []NonAIPhysicalRuntimePathEntry {
	return []NonAIPhysicalRuntimePathEntry{
		{Kind: NonAIPhysicalPathNativeQueue, RelativePattern: "patchs/", Class: NonAIPhysicalClassInternalState,
			ConsumerPolicy: "native Python queue under patchtool.Resolve; agentPrivateQueueName stamps conversation-scoped items; never ordinary project source via resolveProjectPath",
			MarkerIsAuthority: false},
		{Kind: NonAIPhysicalPathQueueRetryAlias, RelativePattern: "patchs/RETRY-*", Class: NonAIPhysicalClassInternalState,
			ConsumerPolicy: "agentPrivateQueueRetryPrefix strips rollback aliases; reserved package identity survives collisions",
			MarkerIsAuthority: false},
		{Kind: NonAIPhysicalPathPatchedArchive, RelativePattern: "patchs/patched/", Class: NonAIPhysicalClassTrustedReceipt,
			ConsumerPolicy: "completed native PATCH/COLLECT archives; generic file APIs deny via isTaskDeckManagedProjectPath",
			MarkerIsAuthority: false},
		{Kind: NonAIPhysicalPathCollectArchive, RelativePattern: "artifacts/patch_tool_code_collections/", Class: NonAIPhysicalClassTrustedReceipt,
			ConsumerPolicy: "native COLLECT clear-text/ZIP receipts; UCR recall pins journal hashes, not filenames alone",
			MarkerIsAuthority: false},
		{Kind: NonAIPhysicalPathPatchToolHistory, RelativePattern: "artifacts/patch_tool/history/", Class: NonAIPhysicalClassTrustedReceipt,
			ConsumerPolicy: "manual queue/history reports and native dependency evidence; shared native history reconcile under agentOwnerWorkspace",
			MarkerIsAuthority: false},
		{Kind: NonAIPhysicalPathPatchToolLastRun, RelativePattern: "artifacts/patch_tool/LAST_RUN.json", Class: NonAIPhysicalClassInternalState,
			ConsumerPolicy: "operator UI may surface existence only; patch panel forbids leaking LAST_RUN into generic downloads",
			MarkerIsAuthority: false},
		{Kind: NonAIPhysicalPathUCERegistry, RelativePattern: "uce/registry.json;uce/artifacts/**;.uce-registry.lock;.uce-txn-*", Class: NonAIPhysicalClassInternalState,
			ConsumerPolicy: "uce.NewRegistry under owner journal root; sharedUCERegistries caches canonical workspace; lockRegistryDir guards metadata",
			MarkerIsAuthority: false},
		{Kind: NonAIPhysicalPathUCMRegistry, RelativePattern: "ucm/registry.json", Class: NonAIPhysicalClassInternalState,
			ConsumerPolicy: "UCM handle publication rides UCE durable lifecycle; bytes are not user source",
			MarkerIsAuthority: false},
		{Kind: NonAIPhysicalPathPrivateVault, RelativePattern: "../agent-package-vault-* (off-tree)", Class: NonAIPhysicalClassPrivateOffTree,
			ConsumerPolicy: "agentPrivatePackageDirectory stores vault/staged/runtime zips outside project roots; owner bound via conversation prefix hash",
			MarkerIsAuthority: false},
		{Kind: NonAIPhysicalPathPrivateRuntime, RelativePattern: "session.PrivateNativeRuntimeDir (off-tree)", Class: NonAIPhysicalClassPrivateOffTree,
			ConsumerPolicy: "VerifyPrivateNativeRuntimePackage and PrivateNativeRetirementState; legacy patchs/ v1/v2 copies are not scanned for ownership",
			MarkerIsAuthority: false},
		{Kind: NonAIPhysicalPathJournalLedger, RelativePattern: "agentchat store journal (in-memory+durable)", Class: NonAIPhysicalClassTrustedReceipt,
			ConsumerPolicy: "ToolCalls ledger binds native receipts; agentFindUCEReceiptCall requires unique CallID across archive segments",
			MarkerIsAuthority: false},
		{Kind: NonAIPhysicalPathDispatchMarker, RelativePattern: "*.dispatch beside vault package", Class: NonAIPhysicalClassInternalState,
			ConsumerPolicy: "privateEvidenceInventory.dispatch counts marker only after matching conversation receipt; marker never proves execution started",
			MarkerIsAuthority: false},
	}
}

func RequiredNonAIPhysicalRuntimePathKinds() []NonAIPhysicalRuntimePathKind {
	return []NonAIPhysicalRuntimePathKind{
		NonAIPhysicalPathNativeQueue, NonAIPhysicalPathQueueRetryAlias, NonAIPhysicalPathPatchedArchive,
		NonAIPhysicalPathCollectArchive, NonAIPhysicalPathPatchToolHistory, NonAIPhysicalPathPatchToolLastRun,
		NonAIPhysicalPathUCERegistry, NonAIPhysicalPathUCMRegistry, NonAIPhysicalPathPrivateVault,
		NonAIPhysicalPathPrivateRuntime, NonAIPhysicalPathJournalLedger, NonAIPhysicalPathDispatchMarker,
	}
}

func VerifyNonAIPhysicalRuntimePathInventory(entries []NonAIPhysicalRuntimePathEntry) error {
	covered := map[NonAIPhysicalRuntimePathKind]bool{}
	for _, row := range entries {
		if row.Kind == "" || row.RelativePattern == "" || row.Class == "" || row.ConsumerPolicy == "" {
			return fmt.Errorf("physical runtime inventory row incomplete: %+v", row)
		}
		if row.MarkerIsAuthority {
			return fmt.Errorf("workload marker must not be authority for %q", row.Kind)
		}
		covered[row.Kind] = true
	}
	for _, kind := range RequiredNonAIPhysicalRuntimePathKinds() {
		if !covered[kind] {
			return fmt.Errorf("physical runtime kind %q missing from inventory", kind)
		}
	}
	return VerifyNonAIPhysicalRuntimeInventoryCoversManagedRoots(entries, TaskDeckManagedRuntimeRoots())
}

func VerifyNonAIPhysicalRuntimeInventoryCoversManagedRoots(entries []NonAIPhysicalRuntimePathEntry, managed []string) error {
	for _, root := range managed {
		found := false
		root = strings.TrimSuffix(strings.ToLower(root), "/")
		for _, row := range entries {
			pattern := strings.ToLower(row.RelativePattern)
			if pattern == root || strings.HasPrefix(pattern, root+"/") || strings.Contains(pattern, root) {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("managed runtime root %q not covered by WS-06.01 inventory", root)
		}
	}
	return nil
}

// WS-06.02 — server-owned physical runtime namespace (B05).

type NonAIPhysicalNamespaceDimension string

const (
	NonAIPhysicalNSProjectScope     NonAIPhysicalNamespaceDimension = "project_scope_digest"
	NonAIPhysicalNSOwnerDigest       NonAIPhysicalNamespaceDimension = "owner_digest"
	NonAIPhysicalNSWorkspaceDigest   NonAIPhysicalNamespaceDimension = "workspace_path_digest"
	NonAIPhysicalNSRuntimeTenant     NonAIPhysicalNamespaceDimension = "runtime_tenant_key"
	NonAIPhysicalNSExecutionRegistry NonAIPhysicalNamespaceDimension = "execution_workspace_registry"
	NonAIPhysicalNSReceiptLedger     NonAIPhysicalNamespaceDimension = "tool_receipt_ledger"
)

type NonAIPhysicalServerOwnedNamespaceEntry struct {
	Dimension        NonAIPhysicalNamespaceDimension
	NamingPattern    string
	Authority        string
	ConsumerAnchor   string
	GitTrackedState  bool
	OpaqueIDPolicy   string
}

type NonAIPhysicalServerOwnedNamespace struct {
	ProjectScopePolicy      string
	OwnerWorkspacePolicy    string
	ExecutionReceiptPolicy  string
	RelativeRuntimePolicy   string
	RegistryTrustPolicy     string
	UnavailableQuarantinePolicy string
}

func NonAIPhysicalServerOwnedNamespaceContract() NonAIPhysicalServerOwnedNamespace {
	return NonAIPhysicalServerOwnedNamespace{
		ProjectScopePolicy:        "agentProviderProjectScope binds shared-v2 digest to RBAC project plus native identity; local mode uses aiWorkspaceHash only",
		OwnerWorkspacePolicy:      "physical dirs derive from aiPrivatePath(agentOwnerWorkspace); UI s.Workspace never re-roots namespace bytes",
		ExecutionReceiptPolicy:    "agentOwnerJournalRuntimeNamespace and journal tool ledger scope retries/collect/UCE receipts to owner journal tenant",
		RelativeRuntimePolicy:     "WS-06.01 inventory patterns resolve under owner journal relative roots; adapters use patchtool.Resolve not arbitrary cwd",
		RegistryTrustPolicy:       "agent-workspaces JSON and agentrun.WorkspaceID opaque IDs are server-written registry metadata not workload markers",
		UnavailableQuarantinePolicy: "agentRuntimeNamespace returns taskdeck-runtime-unavailable when shared scope missing; no cross-tenant fallback",
	}
}

func NonAIPhysicalServerOwnedNamespaceInventory() []NonAIPhysicalServerOwnedNamespaceEntry {
	return []NonAIPhysicalServerOwnedNamespaceEntry{
		{Dimension: NonAIPhysicalNSProjectScope, NamingPattern: "shared-v2-{sha256(agent-shared-provider-v2,workspace,native,rbac)}|local:{aiWorkspaceHash}",
			Authority: "server", ConsumerAnchor: "agent_shared_provider_scope.go:agentProviderProjectScope",
			GitTrackedState: false, OpaqueIDPolicy: "scope digest never exposed as filesystem path alone"},
		{Dimension: NonAIPhysicalNSOwnerDigest, NamingPattern: "{aiOwnerHash(owner)} (12 hex)",
			Authority: "server", ConsumerAnchor: "agent_run_api.go:agentWorkspaceRegistryForOwner",
			GitTrackedState: false, OpaqueIDPolicy: "owner plan id hashed; raw owner not encoded in relative runtime filenames"},
		{Dimension: NonAIPhysicalNSWorkspaceDigest, NamingPattern: "{aiWorkspaceHash(path)} (12 hex)",
			Authority: "server", ConsumerAnchor: "ai_assistant.go:aiWorkspaceHash",
			GitTrackedState: false, OpaqueIDPolicy: "canonical directory path digest for session/aux dirs in local mode"},
		{Dimension: NonAIPhysicalNSRuntimeTenant, NamingPattern: "taskdeck-runtime:{scope}",
			Authority: "server", ConsumerAnchor: "agent_runtime_namespace.go:agentRuntimeNamespace",
			GitTrackedState: false, OpaqueIDPolicy: "in-memory registry partition key; not user source"},
		{Dimension: NonAIPhysicalNSExecutionRegistry, NamingPattern: "agent-workspaces-{scope}-{ownerHash}.json",
			Authority: "server", ConsumerAnchor: "agent_run_api.go:agentWorkspaceRegistryForOwner",
			GitTrackedState: false, OpaqueIDPolicy: "agentrun.WorkspaceBinding records use immutable workspace_id fields"},
		{Dimension: NonAIPhysicalNSExecutionRegistry, NamingPattern: "agent-context-groups-{scope}-{ownerHash}/",
			Authority: "server", ConsumerAnchor: "agent_context_group_api.go:agentContextGroupStore",
			GitTrackedState: false, OpaqueIDPolicy: "context group store directory keyed by scope and owner digest"},
		{Dimension: NonAIPhysicalNSReceiptLedger, NamingPattern: "agent-sessions-{scope|workspaceHash}/.agent-turn-{conversation}.lock",
			Authority: "server", ConsumerAnchor: "agent_chat_turn_lock_unix.go:agentTurnLockPath",
			GitTrackedState: false, OpaqueIDPolicy: "conversation id suffix; lease is server admission not workload proof"},
		{Dimension: NonAIPhysicalNSReceiptLedger, NamingPattern: "ai/agent/{scope}/{ownerHash}/{provider}",
			Authority: "server", ConsumerAnchor: "agent_shared_provider_scope.go:agentProviderCredentialID",
			GitTrackedState: false, OpaqueIDPolicy: "ConnectionSecrets id; credentials never written under project git tree"},
	}
}

func RequiredNonAIPhysicalNamespaceDimensions() []NonAIPhysicalNamespaceDimension {
	return []NonAIPhysicalNamespaceDimension{
		NonAIPhysicalNSProjectScope, NonAIPhysicalNSOwnerDigest, NonAIPhysicalNSWorkspaceDigest,
		NonAIPhysicalNSRuntimeTenant, NonAIPhysicalNSExecutionRegistry, NonAIPhysicalNSReceiptLedger,
	}
}

func VerifyNonAIPhysicalServerOwnedNamespaceContract(contract NonAIPhysicalServerOwnedNamespace) error {
	if contract.ProjectScopePolicy == "" || contract.OwnerWorkspacePolicy == "" || contract.ExecutionReceiptPolicy == "" ||
		contract.RelativeRuntimePolicy == "" || contract.RegistryTrustPolicy == "" || contract.UnavailableQuarantinePolicy == "" {
		return fmt.Errorf("server-owned namespace contract incomplete: %+v", contract)
	}
	return nil
}

func VerifyNonAIPhysicalServerOwnedNamespaceInventory(entries []NonAIPhysicalServerOwnedNamespaceEntry) error {
	covered := map[NonAIPhysicalNamespaceDimension]int{}
	for _, row := range entries {
		if row.Dimension == "" || row.NamingPattern == "" || row.Authority != "server" || row.ConsumerAnchor == "" || row.OpaqueIDPolicy == "" {
			return fmt.Errorf("server-owned namespace row incomplete: %+v", row)
		}
		if row.GitTrackedState {
			return fmt.Errorf("physical runtime namespace %q must not be git-tracked", row.Dimension)
		}
		covered[row.Dimension]++
	}
	for _, dim := range RequiredNonAIPhysicalNamespaceDimensions() {
		if covered[dim] == 0 {
			return fmt.Errorf("namespace dimension %q missing from WS-06.02 inventory", dim)
		}
	}
	contract := NonAIPhysicalServerOwnedNamespaceContract()
	return VerifyNonAIPhysicalServerOwnedNamespaceContract(contract)
}

// WS-06.03 — mount/permission: control evidence vs arbitrary shell (B05).

type NonAIPhysicalMountSurface string

const (
	NonAIPhysicalMountSurfaceTrustedWrapper         NonAIPhysicalMountSurface = "trusted_runtime_wrapper"
	NonAIPhysicalMountSurfaceQueueDigestVerify      NonAIPhysicalMountSurface = "queue_package_digest"
	NonAIPhysicalMountSurfaceDispatchMarkerJournal  NonAIPhysicalMountSurface = "dispatch_marker_journal_bound"
	NonAIPhysicalMountSurfacePrivateQueueReserve    NonAIPhysicalMountSurface = "private_queue_namespace"
	NonAIPhysicalMountSurfaceAdmissionPrincipal     NonAIPhysicalMountSurface = "staged_dispatch_principal"
)

type NonAIPhysicalMountPermission struct {
	ControlEvidencePolicy         string
	MinimalWorkloadIOPolicy       string
	TrustedDigestPolicy           string
	DispatchMarkerAuthorityPolicy string
	PrivateRuntimeMountPolicy     string
	ShellBypassDenyPolicy         string
}

func NonAIPhysicalMountPermissionContract() NonAIPhysicalMountPermission {
	return NonAIPhysicalMountPermission{
		ControlEvidencePolicy:         "native COLLECT/PATCH/UCE receipts and journal ToolCalls remain server-owned; Python runner invoked only via patchtool.Resolve bundled entry not arbitrary project shell",
		MinimalWorkloadIOPolicy:       "agentPrepareNativeQueue hard-links vault bytes into patchs/ or PrivateNativeRuntimeDir after O_EXCL .dispatch claim; workload receives the zip package not vault enumeration",
		TrustedDigestPolicy:           "agentVerifyQueuedPackage and session.VerifyPrivateNativeRuntimePackage re-read on-disk bytes and compare SHA-256 before queue admission or pass archive",
		DispatchMarkerAuthorityPolicy: "privateDispatchMarkerMatchesReceipt binds .dispatch to CallID and PackageSHA256; marker never proves execution started; WS-06.01 dispatch_claim_marker MarkerIsAuthority is false",
		PrivateRuntimeMountPolicy:     "requirePrivateNativeRuntimeAdmission gates private runtime package names; session.PrivateNativeRuntimeDir is off-tree and owner or principal bound",
		ShellBypassDenyPolicy:         "requireAgentExactNativeRuntime rejects non-bundled runtimes missing TASKDECK_AGENT_EXACT_QUEUE_V1 in dispatcher source",
	}
}

func RequiredNonAIPhysicalMountSurfaces() []NonAIPhysicalMountSurface {
	return []NonAIPhysicalMountSurface{
		NonAIPhysicalMountSurfaceTrustedWrapper, NonAIPhysicalMountSurfaceQueueDigestVerify,
		NonAIPhysicalMountSurfaceDispatchMarkerJournal, NonAIPhysicalMountSurfacePrivateQueueReserve,
		NonAIPhysicalMountSurfaceAdmissionPrincipal,
	}
}

func VerifyNonAIPhysicalMountPermissionContract(contract NonAIPhysicalMountPermission) error {
	if contract.ControlEvidencePolicy == "" || contract.MinimalWorkloadIOPolicy == "" ||
		contract.TrustedDigestPolicy == "" || contract.DispatchMarkerAuthorityPolicy == "" ||
		contract.PrivateRuntimeMountPolicy == "" || contract.ShellBypassDenyPolicy == "" {
		return fmt.Errorf("physical mount permission contract incomplete: %+v", contract)
	}
	return nil
}

type NonAIPhysicalMountConsumer struct {
	Surface           NonAIPhysicalMountSurface
	ConsumerAnchor    string
	MarkerIsAuthority bool
}

func NonAIPhysicalMountConsumerInventory() []NonAIPhysicalMountConsumer {
	return []NonAIPhysicalMountConsumer{
		{NonAIPhysicalMountSurfaceTrustedWrapper, "agent_native_exact_runtime.go:requireAgentPrivateRuntime", false},
		{NonAIPhysicalMountSurfaceQueueDigestVerify, "agent_chat_native.go:agentVerifyQueuedPackage", false},
		{NonAIPhysicalMountSurfaceDispatchMarkerJournal, "agent_private_evidence_inventory.go:privateDispatchMarkerMatchesReceipt", false},
		{NonAIPhysicalMountSurfacePrivateQueueReserve, "agent_private_queue_dispatch.go:agentPrepareNativeQueue", false},
		{NonAIPhysicalMountSurfaceAdmissionPrincipal, "agent_native_queue_admission_test.go:agentValidateUCEAdmission", false},
	}
}

func VerifyNonAIPhysicalMountConsumerInventory(rows []NonAIPhysicalMountConsumer) error {
	covered := map[NonAIPhysicalMountSurface]bool{}
	for _, row := range rows {
		if row.Surface == "" || row.ConsumerAnchor == "" {
			return fmt.Errorf("mount consumer row incomplete: %+v", row)
		}
		if row.MarkerIsAuthority {
			return fmt.Errorf("mount surface %q must not treat workload marker as authority", row.Surface)
		}
		covered[row.Surface] = true
	}
	for _, surface := range RequiredNonAIPhysicalMountSurfaces() {
		if !covered[surface] {
			return fmt.Errorf("mount surface %q missing from WS-06.03 inventory", surface)
		}
	}
	return VerifyNonAIPhysicalMountPermissionContract(NonAIPhysicalMountPermissionContract())
}

type NonAIPhysicalMountRegression struct {
	Surface  NonAIPhysicalMountSurface
	TestName string
}

func NonAIPhysicalMountRegressions() []NonAIPhysicalMountRegression {
	return []NonAIPhysicalMountRegression{
		{NonAIPhysicalMountSurfaceTrustedWrapper, "TestOMPUCEPredecessorExactNativeEvidence"},
		{NonAIPhysicalMountSurfaceQueueDigestVerify, "TestAgentOwnQueuedZipDoesNotInvalidateApprovalButOtherDriftDoes"},
		{NonAIPhysicalMountSurfaceDispatchMarkerJournal, "TestPrivateDispatchMarkerMatchesReceiptJournalBound"},
		{NonAIPhysicalMountSurfacePrivateQueueReserve, "TestAgentPrivateQueueRollbackAliases"},
		{NonAIPhysicalMountSurfaceAdmissionPrincipal, "TestSharedNativeUCEQueueRetainsAuthenticatedPrincipal"},
	}
}

func VerifyNonAIPhysicalMountRegressions(rows []NonAIPhysicalMountRegression) error {
	covered := map[NonAIPhysicalMountSurface]bool{}
	for _, row := range rows {
		if row.TestName == "" {
			return fmt.Errorf("missing regression test for mount surface %q", row.Surface)
		}
		covered[row.Surface] = true
	}
	for _, surface := range RequiredNonAIPhysicalMountSurfaces() {
		if !covered[surface] {
			return fmt.Errorf("mount surface %q has no WS-06.03 regression mapping", surface)
		}
	}
	return nil
}

// WS-06.04 — route manual queue/history and agent private publication surfaces (B05).

type NonAIPhysicalPublicationSurface string

const (
	NonAIPhysicalPublicationSurfaceManualMessageQueue NonAIPhysicalPublicationSurface = "manual_agent_message_queue"
	NonAIPhysicalPublicationSurfaceManualPatchHistory  NonAIPhysicalPublicationSurface = "manual_patch_tool_history"
	NonAIPhysicalPublicationSurfacePrivateDiscovery    NonAIPhysicalPublicationSurface = "agent_private_discovery"
	NonAIPhysicalPublicationSurfacePrivatePreviewExport NonAIPhysicalPublicationSurface = "agent_private_preview_export"
	NonAIPhysicalPublicationSurfacePrivateTempCleanup  NonAIPhysicalPublicationSurface = "agent_private_temp_cleanup"
	NonAIPhysicalPublicationSurfacePrivateTaskHistory  NonAIPhysicalPublicationSurface = "private_task_run_history"
)

type NonAIPhysicalPublicationRouting struct {
	ManualQueuePolicy       string
	ManualHistoryPolicy     string
	PrivateDiscoveryPolicy  string
	PreviewExportPolicy     string
	CleanupPolicy           string
	TaskHistoryPolicy       string
	RetryRollbackAliasPolicy string
	NoLeakagePolicy         string
}

func NonAIPhysicalPublicationRoutingContract() NonAIPhysicalPublicationRouting {
	return NonAIPhysicalPublicationRouting{
		ManualQueuePolicy:        "agentChatMessageQueueAPI serializes owner-bound session egress; no foreign credential or workspace leakage",
		ManualHistoryPolicy:      "agentHistoryResultFromHistory and agentFinalResultFromHistory reconcile native_patch_history_manual without re-executing approved packages",
		PrivateDiscoveryPolicy:   "agentPrivateRecoveryView and agentPrivateQueuePublicationReady expose state only after journal-bound vault verification; opaque queue names via agentPrivateQueuePrefix",
		PreviewExportPolicy:      "agentChatPackPreviewAPI and agentChatPackageDownloadAPI read owner-bound vault bytes; agentRetirePrivateRuntimeAPI via recover action retains digest claims",
		CleanupPolicy:            "agentPrivateStorageAPI previews then deletes only regex-matched temp files after confirm_cleanup and revision check; durable inventory preserved on GET",
		TaskHistoryPolicy:        "privateTaskHistoryGET serves digest-bound logs for authenticated project principal; workspace task-runs route delegates when SharedServerEnabled",
		RetryRollbackAliasPolicy: "agentPrivateQueueRetryPrefix strips RETRY aliases without changing reserved private identity; TestAgentPrivateQueueRollbackAliases",
		NoLeakagePolicy:          "private package export rejects patchs/ enumeration; staged packages must not leak to shared queue paths",
	}
}

func RequiredNonAIPhysicalPublicationSurfaces() []NonAIPhysicalPublicationSurface {
	return []NonAIPhysicalPublicationSurface{
		NonAIPhysicalPublicationSurfaceManualMessageQueue, NonAIPhysicalPublicationSurfaceManualPatchHistory,
		NonAIPhysicalPublicationSurfacePrivateDiscovery, NonAIPhysicalPublicationSurfacePrivatePreviewExport,
		NonAIPhysicalPublicationSurfacePrivateTempCleanup, NonAIPhysicalPublicationSurfacePrivateTaskHistory,
	}
}

func VerifyNonAIPhysicalPublicationRoutingContract(contract NonAIPhysicalPublicationRouting) error {
	if contract.ManualQueuePolicy == "" || contract.ManualHistoryPolicy == "" || contract.PrivateDiscoveryPolicy == "" ||
		contract.PreviewExportPolicy == "" || contract.CleanupPolicy == "" || contract.TaskHistoryPolicy == "" ||
		contract.RetryRollbackAliasPolicy == "" || contract.NoLeakagePolicy == "" {
		return fmt.Errorf("physical publication routing contract incomplete: %+v", contract)
	}
	return nil
}

type NonAIPhysicalPublicationRoute struct {
	Surface           NonAIPhysicalPublicationSurface
	Method            string
	Route             string
	Handler           string
	JournalOwnerBound bool
}

func NonAIPhysicalPublicationRouteInventory() []NonAIPhysicalPublicationRoute {
	return []NonAIPhysicalPublicationRoute{
		{NonAIPhysicalPublicationSurfaceManualMessageQueue, "GET/POST", "/api/agent/sessions/{id}/message-queue", "agentChatMessageQueueAPI", true},
		{NonAIPhysicalPublicationSurfaceManualPatchHistory, "INTERNAL", "agentHistoryResultFromHistory", "agent_chat_history_reconcile", true},
		{NonAIPhysicalPublicationSurfacePrivateDiscovery, "GET", "/api/agent/sessions/{id}/sync", "agentChatSyncAPI", true},
		{NonAIPhysicalPublicationSurfacePrivatePreviewExport, "GET", "/api/agent/sessions/{id}/pack-preview", "agentChatPackPreviewAPI", true},
		{NonAIPhysicalPublicationSurfacePrivatePreviewExport, "GET", "/api/agent/sessions/{id}/tools/{call_id}/package", "agentChatPackageDownloadAPI", true},
		{NonAIPhysicalPublicationSurfacePrivatePreviewExport, "POST", "/api/agent/sessions/{id}/tools/{call_id}/recover", "agentChatPatchRecoveryAPI", true},
		{NonAIPhysicalPublicationSurfacePrivateTempCleanup, "GET/POST", "/api/agent/sessions/{id}/private-storage", "agentPrivateStorageAPI", true},
		{NonAIPhysicalPublicationSurfacePrivateTaskHistory, "GET", "/api/task-runs", "privateTaskHistoryGET", true},
		{NonAIPhysicalPublicationSurfacePrivateTaskHistory, "GET", "/api/task-runs/log", "privateTaskHistoryGET", true},
	}
}

func VerifyNonAIPhysicalPublicationRouteInventory(rows []NonAIPhysicalPublicationRoute) error {
	covered := map[NonAIPhysicalPublicationSurface]bool{}
	for _, row := range rows {
		if row.Surface == "" || row.Handler == "" || row.Route == "" {
			return fmt.Errorf("publication route row incomplete: %+v", row)
		}
		if !row.JournalOwnerBound {
			return fmt.Errorf("publication surface %q must remain journal-owner bound", row.Surface)
		}
		covered[row.Surface] = true
	}
	for _, surface := range RequiredNonAIPhysicalPublicationSurfaces() {
		if !covered[surface] {
			return fmt.Errorf("publication surface %q missing from WS-06.04 route inventory", surface)
		}
	}
	return VerifyNonAIPhysicalPublicationRoutingContract(NonAIPhysicalPublicationRoutingContract())
}

type NonAIPhysicalPublicationConsumer struct {
	Surface         NonAIPhysicalPublicationSurface
	ConsumerAnchor  string
	LeaksVaultBytes bool
}

func NonAIPhysicalPublicationConsumerInventory() []NonAIPhysicalPublicationConsumer {
	return []NonAIPhysicalPublicationConsumer{
		{NonAIPhysicalPublicationSurfaceManualMessageQueue, "agent_chat_message_queue.go:agentChatMessageQueueAPI", false},
		{NonAIPhysicalPublicationSurfaceManualPatchHistory, "agent_chat_history_reconcile.go:agentHistoryResultFromHistory", false},
		{NonAIPhysicalPublicationSurfacePrivateDiscovery, "agent_private_runtime_recovery.go:agentPrivateRecoveryView", false},
		{NonAIPhysicalPublicationSurfacePrivatePreviewExport, "agent_chat_package_download.go:agentChatPackageDownloadAPI", false},
		{NonAIPhysicalPublicationSurfacePrivateTempCleanup, "agent_private_storage.go:agentPrivateStorageAPI", false},
		{NonAIPhysicalPublicationSurfacePrivateTaskHistory, "private_task_run_history.go:privateTaskHistoryGET", false},
	}
}

func VerifyNonAIPhysicalPublicationConsumerInventory(rows []NonAIPhysicalPublicationConsumer) error {
	covered := map[NonAIPhysicalPublicationSurface]bool{}
	for _, row := range rows {
		if row.Surface == "" || row.ConsumerAnchor == "" {
			return fmt.Errorf("publication consumer row incomplete: %+v", row)
		}
		if row.LeaksVaultBytes {
			return fmt.Errorf("publication surface %q must not leak vault bytes or opaque names", row.Surface)
		}
		covered[row.Surface] = true
	}
	for _, surface := range RequiredNonAIPhysicalPublicationSurfaces() {
		if !covered[surface] {
			return fmt.Errorf("publication surface %q missing from WS-06.04 consumer inventory", surface)
		}
	}
	return nil
}

type NonAIPhysicalPublicationRegression struct {
	Surface  NonAIPhysicalPublicationSurface
	TestName string
}

func NonAIPhysicalPublicationRegressions() []NonAIPhysicalPublicationRegression {
	return []NonAIPhysicalPublicationRegression{
		{NonAIPhysicalPublicationSurfaceManualMessageQueue, "TestAgentMessageQueueBusyPriorityFIFOAndAdmission"},
		{NonAIPhysicalPublicationSurfaceManualPatchHistory, "TestAgentManualPatchSuccessReconcilesWithoutReExecution"},
		{NonAIPhysicalPublicationSurfacePrivateDiscovery, "TestAgentPrivateQueueRollbackAliases"},
		{NonAIPhysicalPublicationSurfacePrivatePreviewExport, "TestAgentPackageDownloadExactBytesAndLocations"},
		{NonAIPhysicalPublicationSurfacePrivateTempCleanup, "TestPrivateTemporaryRetentionOnlyExactOldTemp"},
		{NonAIPhysicalPublicationSurfacePrivateTaskHistory, "TestSharedTaskRunHistoryRequiresProjectPrincipal"},
	}
}

func VerifyNonAIPhysicalPublicationRegressions(rows []NonAIPhysicalPublicationRegression) error {
	covered := map[NonAIPhysicalPublicationSurface]bool{}
	for _, row := range rows {
		if row.TestName == "" {
			return fmt.Errorf("missing regression test for publication surface %q", row.Surface)
		}
		covered[row.Surface] = true
	}
	for _, surface := range RequiredNonAIPhysicalPublicationSurfaces() {
		if !covered[surface] {
			return fmt.Errorf("publication surface %q has no WS-06.04 regression mapping", surface)
		}
	}
	return nil
}

// WS-06.05 — dependency ledger and failed-predecessor safety (B05).

type NonAIPhysicalDependencySurface string

const (
	NonAIPhysicalDependencySurfaceFailedQueueRetirement       NonAIPhysicalDependencySurface = "failed_queue_retirement"
	NonAIPhysicalDependencySurfaceUCEPredecessorAdmission     NonAIPhysicalDependencySurface = "uce_predecessor_admission"
	NonAIPhysicalDependencySurfacePredecessorRefusalCodes     NonAIPhysicalDependencySurface = "predecessor_refusal_codes"
	NonAIPhysicalDependencySurfaceFailureEvidenceProjection   NonAIPhysicalDependencySurface = "failure_evidence_projection"
	NonAIPhysicalDependencySurfaceExecutionWorkspaceIsolation NonAIPhysicalDependencySurface = "execution_workspace_isolation"
)

type NonAIPhysicalDependencyLedger struct {
	LineagePreservationPolicy      string
	FailedPredecessorSafetyPolicy  string
	TransactionRecoveryPolicy      string
	WorkspaceIsolationPolicy       string
	VerifiedCollectionBridgePolicy string
}

func NonAIPhysicalDependencyLedgerContract() NonAIPhysicalDependencyLedger {
	return NonAIPhysicalDependencyLedger{
		LineagePreservationPolicy:      "UCE predecessor admission and run retirement consult durable native history, exact ledger call identity, and retirement archive; registry cache never overrides verified evidence",
		FailedPredecessorSafetyPolicy:  "reconcileRunFailedPredecessors retires only SHA-bound final failures during WaitingTool reconciliation; native_transaction_recovery_required blocks retirement rather than dropping checks",
		TransactionRecoveryPolicy:      "ucePredecessorEvidenceRefusal returns native_transaction_recovery_required without queue replay; owner must recover transaction before revised predecessor admission",
		WorkspaceIsolationPolicy:       "OwnerWorkspacePath and ExecutionWorkspacePath must match session, project identity, and s.Workspace before predecessor observe or retire; cross-workspace inputs fail closed",
		VerifiedCollectionBridgePolicy: "runVerifiedCollectionBridge admits only adjacent PASS native COLLECT with evidence_verified; partial or model narration cannot substitute for predecessor ledger ACK",
	}
}

func RequiredNonAIPhysicalDependencySurfaces() []NonAIPhysicalDependencySurface {
	return []NonAIPhysicalDependencySurface{
		NonAIPhysicalDependencySurfaceFailedQueueRetirement, NonAIPhysicalDependencySurfaceUCEPredecessorAdmission,
		NonAIPhysicalDependencySurfacePredecessorRefusalCodes, NonAIPhysicalDependencySurfaceFailureEvidenceProjection,
		NonAIPhysicalDependencySurfaceExecutionWorkspaceIsolation,
	}
}

func VerifyNonAIPhysicalDependencyLedgerContract(contract NonAIPhysicalDependencyLedger) error {
	if contract.LineagePreservationPolicy == "" || contract.FailedPredecessorSafetyPolicy == "" ||
		contract.TransactionRecoveryPolicy == "" || contract.WorkspaceIsolationPolicy == "" ||
		contract.VerifiedCollectionBridgePolicy == "" {
		return fmt.Errorf("physical dependency ledger contract incomplete: %+v", contract)
	}
	return nil
}

type NonAIPhysicalDependencyConsumer struct {
	Surface               NonAIPhysicalDependencySurface
	ConsumerAnchor         string
	SkipsPredecessorCheck bool
}

func NonAIPhysicalDependencyConsumerInventory() []NonAIPhysicalDependencyConsumer {
	return []NonAIPhysicalDependencyConsumer{
		{NonAIPhysicalDependencySurfaceFailedQueueRetirement, "agent_run_failure_lifecycle.go:reconcileRunFailedPredecessors", false},
		{NonAIPhysicalDependencySurfaceUCEPredecessorAdmission, "agent_uce_predecessor.go:agentVerifiedUCEPredecessor", false},
		{NonAIPhysicalDependencySurfacePredecessorRefusalCodes, "agent_uce_predecessor.go:ucePredecessorEvidenceRefusal", false},
		{NonAIPhysicalDependencySurfaceFailureEvidenceProjection, "agent_chat_failure_evidence.go:agentObserveBoundNativeFailure", false},
		{NonAIPhysicalDependencySurfaceExecutionWorkspaceIsolation, "agent_run_context.go:AgentRunInputs", false},
	}
}

func VerifyNonAIPhysicalDependencyConsumerInventory(rows []NonAIPhysicalDependencyConsumer) error {
	covered := map[NonAIPhysicalDependencySurface]bool{}
	for _, row := range rows {
		if row.Surface == "" || row.ConsumerAnchor == "" {
			return fmt.Errorf("dependency consumer row incomplete: %+v", row)
		}
		if row.SkipsPredecessorCheck {
			return fmt.Errorf("dependency surface %q must not skip predecessor checks", row.Surface)
		}
		covered[row.Surface] = true
	}
	for _, surface := range RequiredNonAIPhysicalDependencySurfaces() {
		if !covered[surface] {
			return fmt.Errorf("dependency surface %q missing from WS-06.05 inventory", surface)
		}
	}
	return VerifyNonAIPhysicalDependencyLedgerContract(NonAIPhysicalDependencyLedgerContract())
}

type NonAIPhysicalDependencyRegression struct {
	Surface  NonAIPhysicalDependencySurface
	TestName string
}

func NonAIPhysicalDependencyRegressions() []NonAIPhysicalDependencyRegression {
	return []NonAIPhysicalDependencyRegression{
		{NonAIPhysicalDependencySurfaceFailedQueueRetirement, "TestAgentFailedQueueRetirementEligibility"},
		{NonAIPhysicalDependencySurfaceUCEPredecessorAdmission, "TestOMPUCEPredecessorExactNativeEvidence"},
		{NonAIPhysicalDependencySurfacePredecessorRefusalCodes, "TestUCEPredecessorEvidenceRefusalCodes"},
		{NonAIPhysicalDependencySurfaceFailureEvidenceProjection, "TestAgentCompactFailureReceiptForPredecessor"},
		{NonAIPhysicalDependencySurfaceExecutionWorkspaceIsolation, "TestRunPromptUsesPinnedSnapshotAndExecutionWorkspacePack"},
	}
}

func VerifyNonAIPhysicalDependencyRegressions(rows []NonAIPhysicalDependencyRegression) error {
	covered := map[NonAIPhysicalDependencySurface]bool{}
	for _, row := range rows {
		if row.TestName == "" {
			return fmt.Errorf("missing regression test for dependency surface %q", row.Surface)
		}
		covered[row.Surface] = true
	}
	for _, surface := range RequiredNonAIPhysicalDependencySurfaces() {
		if !covered[surface] {
			return fmt.Errorf("dependency surface %q has no WS-06.05 regression mapping", surface)
		}
	}
	return nil
}

// WS-06.06 — durable receipt maps and delivery safety (B05).

type NonAIPhysicalReceiptMapSurface string

const (
	NonAIPhysicalReceiptMapSurfaceLedgerCallIdentity      NonAIPhysicalReceiptMapSurface = "ledger_call_identity_map"
	NonAIPhysicalReceiptMapSurfaceReceiptProjection       NonAIPhysicalReceiptMapSurface = "receipt_projection"
	NonAIPhysicalReceiptMapSurfacePersistAroundSideEffect NonAIPhysicalReceiptMapSurface = "persist_before_after_side_effect"
	NonAIPhysicalReceiptMapSurfaceUnknownQuarantine       NonAIPhysicalReceiptMapSurface = "unknown_quarantine"
	NonAIPhysicalReceiptMapSurfaceExactAckDelivery        NonAIPhysicalReceiptMapSurface = "exact_ack_delivery"
	NonAIPhysicalReceiptMapSurfaceDuplicateRetryRefusal   NonAIPhysicalReceiptMapSurface = "duplicate_retry_refusal"
)

type NonAIPhysicalDurableReceiptMap struct {
	LedgerIdentityMapPolicy       string
	PersistAroundSideEffectPolicy string
	UnknownQuarantinePolicy       string
	ExactAckDeliveryPolicy        string
	DuplicateRetryRefusalPolicy   string
}

func NonAIPhysicalDurableReceiptMapContract() NonAIPhysicalDurableReceiptMap {
	return NonAIPhysicalDurableReceiptMap{
		LedgerIdentityMapPolicy:       "journal ToolCalls bind CallID, RunID, PackageSHA256, and native session identity; agentFindUCEReceiptCall rejects ambiguous duplicate CallID across archive segments",
		PersistAroundSideEffectPolicy: "agentReadUCEPostState serves trusted post-state only from durable native completion; registry filenames and dispatch markers never substitute for ledger-bound receipts",
		UnknownQuarantinePolicy:       "stranded UNKNOWN tool feedback and unacknowledged historical delivery do not become executable successors; HasUnresolvedWork blocks runNextPromptOrderStage",
		ExactAckDeliveryPolicy:        "runNextPromptOrderStage requires FeedbackSent and FeedbackStatus acknowledged before the next provider prompt when a canonical receipt is required",
		DuplicateRetryRefusalPolicy:   "idempotent chat requests replay saved outcomes without a second provider call; authorized receipt resend returns exact saved native evidence without PATCH/COLLECT replay",
	}
}

func RequiredNonAIPhysicalReceiptMapSurfaces() []NonAIPhysicalReceiptMapSurface {
	return []NonAIPhysicalReceiptMapSurface{
		NonAIPhysicalReceiptMapSurfaceLedgerCallIdentity, NonAIPhysicalReceiptMapSurfaceReceiptProjection,
		NonAIPhysicalReceiptMapSurfacePersistAroundSideEffect, NonAIPhysicalReceiptMapSurfaceUnknownQuarantine,
		NonAIPhysicalReceiptMapSurfaceExactAckDelivery, NonAIPhysicalReceiptMapSurfaceDuplicateRetryRefusal,
	}
}

func VerifyNonAIPhysicalDurableReceiptMapContract(contract NonAIPhysicalDurableReceiptMap) error {
	if contract.LedgerIdentityMapPolicy == "" || contract.PersistAroundSideEffectPolicy == "" ||
		contract.UnknownQuarantinePolicy == "" || contract.ExactAckDeliveryPolicy == "" ||
		contract.DuplicateRetryRefusalPolicy == "" {
		return fmt.Errorf("physical durable receipt map contract incomplete: %+v", contract)
	}
	return nil
}

type NonAIPhysicalReceiptMapConsumer struct {
	Surface           NonAIPhysicalReceiptMapSurface
	ConsumerAnchor    string
	BypassesLedgerMap bool
}

func NonAIPhysicalReceiptMapConsumerInventory() []NonAIPhysicalReceiptMapConsumer {
	return []NonAIPhysicalReceiptMapConsumer{
		{NonAIPhysicalReceiptMapSurfaceLedgerCallIdentity, "agent_uce_receipt.go:agentFindUCEReceiptCall", false},
		{NonAIPhysicalReceiptMapSurfaceReceiptProjection, "agent_uce_receipt.go:agentUCEReceiptAPI", false},
		{NonAIPhysicalReceiptMapSurfacePersistAroundSideEffect, "agent_uce_post_state.go:agentReadUCEPostState", false},
		{NonAIPhysicalReceiptMapSurfaceUnknownQuarantine, "agent_run_proof_order.go:runNextPromptOrderStage", false},
		{NonAIPhysicalReceiptMapSurfaceExactAckDelivery, "agent_run_proof_order.go:runNextPromptOrderStage", false},
		{NonAIPhysicalReceiptMapSurfaceDuplicateRetryRefusal, "agent_chat_receipt_resend.go:agentReceiptResendCandidate", false},
	}
}

func VerifyNonAIPhysicalReceiptMapConsumerInventory(rows []NonAIPhysicalReceiptMapConsumer) error {
	covered := map[NonAIPhysicalReceiptMapSurface]bool{}
	for _, row := range rows {
		if row.Surface == "" || row.ConsumerAnchor == "" {
			return fmt.Errorf("receipt map consumer row incomplete: %+v", row)
		}
		if row.BypassesLedgerMap {
			return fmt.Errorf("receipt map surface %q must not bypass ledger maps", row.Surface)
		}
		covered[row.Surface] = true
	}
	for _, surface := range RequiredNonAIPhysicalReceiptMapSurfaces() {
		if !covered[surface] {
			return fmt.Errorf("receipt map surface %q missing from WS-06.06 inventory", surface)
		}
	}
	return VerifyNonAIPhysicalDurableReceiptMapContract(NonAIPhysicalDurableReceiptMapContract())
}

type NonAIPhysicalReceiptMapRegression struct {
	Surface  NonAIPhysicalReceiptMapSurface
	TestName string
}

func NonAIPhysicalReceiptMapRegressions() []NonAIPhysicalReceiptMapRegression {
	return []NonAIPhysicalReceiptMapRegression{
		{NonAIPhysicalReceiptMapSurfaceLedgerCallIdentity, "TestOMPUCEReceiptProjection"},
		{NonAIPhysicalReceiptMapSurfaceReceiptProjection, "TestReceiptResendAPIUsesExactSavedCollectionWithoutNativeReplay"},
		{NonAIPhysicalReceiptMapSurfacePersistAroundSideEffect, "TestAgentPendingAutoPatchBlockIsDurableAndIdempotent"},
		{NonAIPhysicalReceiptMapSurfaceUnknownQuarantine, "TestStrandedUnknownDoesNotBecomeExecutable"},
		{NonAIPhysicalReceiptMapSurfaceExactAckDelivery, "TestRunNextPromptOrderStageRequiresAckAndReceipt"},
		{NonAIPhysicalReceiptMapSurfaceDuplicateRetryRefusal, "TestAgentChatIdempotentRequestReplaysWithoutSecondProviderCall"},
	}
}

func VerifyNonAIPhysicalReceiptMapRegressions(rows []NonAIPhysicalReceiptMapRegression) error {
	covered := map[NonAIPhysicalReceiptMapSurface]bool{}
	for _, row := range rows {
		if row.TestName == "" {
			return fmt.Errorf("missing regression test for receipt map surface %q", row.Surface)
		}
		covered[row.Surface] = true
	}
	for _, surface := range RequiredNonAIPhysicalReceiptMapSurfaces() {
		if !covered[surface] {
			return fmt.Errorf("receipt map surface %q has no WS-06.06 regression mapping", surface)
		}
	}
	return nil
}

// WS-06.07 — migration of old unmarked/shared state (B14).

type NonAIPhysicalMigrationSurface string

const (
	NonAIPhysicalMigrationSurfaceAdminInventoryMigration    NonAIPhysicalMigrationSurface = "admin_inventory_migration"
	NonAIPhysicalMigrationSurfaceProvenProvenance             NonAIPhysicalMigrationSurface = "proven_provenance"
	NonAIPhysicalMigrationSurfaceAmbiguousHistoricalReadOnly  NonAIPhysicalMigrationSurface = "ambiguous_historical_readonly"
	NonAIPhysicalMigrationSurfaceNoFilenameOwnerInference     NonAIPhysicalMigrationSurface = "no_filename_owner_inference"
	NonAIPhysicalMigrationSurfaceBackupChecksumRetention      NonAIPhysicalMigrationSurface = "backup_checksum_retention"
)

type NonAIPhysicalSharedStateMigration struct {
	AdminInventoryMigrationPolicy    string
	ProvenProvenancePolicy           string
	AmbiguousHistoricalReadOnlyPolicy string
	NoFilenameOwnerInferencePolicy   string
	BackupChecksumRetentionPolicy    string
}

func NonAIPhysicalSharedStateMigrationContract() NonAIPhysicalSharedStateMigration {
	return NonAIPhysicalSharedStateMigration{
		AdminInventoryMigrationPolicy:     "migrateLegacyCoordinationJournal inventories legacy bytes under migration.json preparing/complete markers; coordination alone never proves completion; legacy journal is retained for rollback",
		ProvenProvenancePolicy:            "only records the owner can cryptographically or structurally prove copy into owner-scoped journals; foreign peers stay out of adopted hub state",
		AmbiguousHistoricalReadOnlyPolicy: "agentCoordinationUnclaimed quarantines ambiguous legacy records for operator review; unclaimed bytes never execute as another owner's coordination",
		NoFilenameOwnerInferencePolicy:    "runtime path and vault consumers treat MarkerIsAuthority=false; migration markers carry LegacySHA256/HubSHA256/UnclaimedSHA256 rather than inferring tenant from filenames",
		BackupChecksumRetentionPolicy:     "migration state records SHA-256 digests of legacy, hub, unclaimed, and plan bytes; interrupted migrations recompute from untouched legacy sources",
	}
}

func RequiredNonAIPhysicalMigrationSurfaces() []NonAIPhysicalMigrationSurface {
	return []NonAIPhysicalMigrationSurface{
		NonAIPhysicalMigrationSurfaceAdminInventoryMigration, NonAIPhysicalMigrationSurfaceProvenProvenance,
		NonAIPhysicalMigrationSurfaceAmbiguousHistoricalReadOnly, NonAIPhysicalMigrationSurfaceNoFilenameOwnerInference,
		NonAIPhysicalMigrationSurfaceBackupChecksumRetention,
	}
}

func VerifyNonAIPhysicalSharedStateMigrationContract(contract NonAIPhysicalSharedStateMigration) error {
	if contract.AdminInventoryMigrationPolicy == "" || contract.ProvenProvenancePolicy == "" ||
		contract.AmbiguousHistoricalReadOnlyPolicy == "" || contract.NoFilenameOwnerInferencePolicy == "" ||
		contract.BackupChecksumRetentionPolicy == "" {
		return fmt.Errorf("physical shared-state migration contract incomplete: %+v", contract)
	}
	return nil
}

type NonAIPhysicalMigrationConsumer struct {
	Surface                NonAIPhysicalMigrationSurface
	ConsumerAnchor         string
	InfersOwnerFromFilename bool
}

func NonAIPhysicalMigrationConsumerInventory() []NonAIPhysicalMigrationConsumer {
	return []NonAIPhysicalMigrationConsumer{
		{NonAIPhysicalMigrationSurfaceAdminInventoryMigration, "agent_coordination_migration.go:migrateLegacyCoordinationJournal", false},
		{NonAIPhysicalMigrationSurfaceProvenProvenance, "agent_coordination_migration_scope_test.go:TestLegacyCoordinationMigrationIsolatesTwoOwnersAndQuarantinesUnscopedRecords", false},
		{NonAIPhysicalMigrationSurfaceAmbiguousHistoricalReadOnly, "agent_coordination_migration.go:agentCoordinationUnclaimedPath", false},
		{NonAIPhysicalMigrationSurfaceNoFilenameOwnerInference, "workspace_roots.go:NonAIPhysicalRuntimePathInventory", false},
		{NonAIPhysicalMigrationSurfaceBackupChecksumRetention, "agent_coordination_migration.go:agentCoordinationMigrationState", false},
	}
}

func VerifyNonAIPhysicalMigrationConsumerInventory(rows []NonAIPhysicalMigrationConsumer) error {
	covered := map[NonAIPhysicalMigrationSurface]bool{}
	for _, row := range rows {
		if row.Surface == "" || row.ConsumerAnchor == "" {
			return fmt.Errorf("migration consumer row incomplete: %+v", row)
		}
		if row.InfersOwnerFromFilename {
			return fmt.Errorf("migration surface %q must not infer owner from filename", row.Surface)
		}
		covered[row.Surface] = true
	}
	for _, surface := range RequiredNonAIPhysicalMigrationSurfaces() {
		if !covered[surface] {
			return fmt.Errorf("migration surface %q missing from WS-06.07 inventory", surface)
		}
	}
	return VerifyNonAIPhysicalSharedStateMigrationContract(NonAIPhysicalSharedStateMigrationContract())
}

type NonAIPhysicalMigrationRegression struct {
	Surface  NonAIPhysicalMigrationSurface
	TestName string
}

func NonAIPhysicalMigrationRegressions() []NonAIPhysicalMigrationRegression {
	return []NonAIPhysicalMigrationRegression{
		{NonAIPhysicalMigrationSurfaceAdminInventoryMigration, "TestCoordinationMigrationHelperProcess"},
		{NonAIPhysicalMigrationSurfaceProvenProvenance, "TestSharedGroupDoesNotTransferOwnershipInMigration"},
		{NonAIPhysicalMigrationSurfaceAmbiguousHistoricalReadOnly, "TestLegacyMigrationHelperQuarantinesForeignRecord"},
		{NonAIPhysicalMigrationSurfaceNoFilenameOwnerInference, "TestUnmarkedJournalIsRepairedRecordByRecord"},
		{NonAIPhysicalMigrationSurfaceBackupChecksumRetention, "TestCoordinationMigrationRecoversFromWriteFaults"},
	}
}

func VerifyNonAIPhysicalMigrationRegressions(rows []NonAIPhysicalMigrationRegression) error {
	covered := map[NonAIPhysicalMigrationSurface]bool{}
	for _, row := range rows {
		if row.TestName == "" {
			return fmt.Errorf("missing regression test for migration surface %q", row.Surface)
		}
		covered[row.Surface] = true
	}
	for _, surface := range RequiredNonAIPhysicalMigrationSurfaces() {
		if !covered[surface] {
			return fmt.Errorf("migration surface %q has no WS-06.07 regression mapping", surface)
		}
	}
	return nil
}

// WS-06.08 — native entrypoints, checksum/manifest wiring, and focused regressions (B05).

type NonAIPhysicalNativeFoundationSurface string

const (
	NonAIPhysicalNativeFoundationSurfaceGoPatchEntrypoint           NonAIPhysicalNativeFoundationSurface = "native_go_patch_entrypoint"
	NonAIPhysicalNativeFoundationSurfacePythonPatchEntrypoint       NonAIPhysicalNativeFoundationSurface = "native_python_patch_entrypoint"
	NonAIPhysicalNativeFoundationSurfaceInstalledSchemaChecksum     NonAIPhysicalNativeFoundationSurface = "installed_schema_checksum_manifest"
	NonAIPhysicalNativeFoundationSurfaceQueueArchiveAliases         NonAIPhysicalNativeFoundationSurface = "queue_archive_aliases"
	NonAIPhysicalNativeFoundationSurfaceFailedPredecessorRetirement NonAIPhysicalNativeFoundationSurface = "failed_predecessor_retirement"
	NonAIPhysicalNativeFoundationSurfaceForeignPackageDownloadDenial NonAIPhysicalNativeFoundationSurface = "foreign_package_download_denial"
)

type NonAIPhysicalNativeFoundation struct {
	GoPatchEntrypointPolicy           string
	PythonPatchEntrypointPolicy       string
	InstalledSchemaChecksumPolicy     string
	QueueArchiveAliasPolicy           string
	FailedPredecessorRetirementPolicy string
	ForeignPackageDownloadDenialPolicy string
}

func NonAIPhysicalNativeFoundationContract() NonAIPhysicalNativeFoundation {
	return NonAIPhysicalNativeFoundation{
		GoPatchEntrypointPolicy:            "patchToolExecution resolves bundled python_patch_entry.py via patchtool.Resolve and TASKDECK_PATCH_RUNTIME; reserved Patch session task IDs gate operator UI execution",
		PythonPatchEntrypointPolicy:        "patchtool.Resolve prefers executable-adjacent patchtool/python_patch_entry.py, then project tools/python_patch_entry.py, then legacy run_python_patches.sh; _patch_lib/python_patch_release_metadata.py backs release checksum self-tests when Python changes",
		InstalledSchemaChecksumPolicy:      "agentUCPCapabilityHelp fingerprints the installed UCC/UCE contract with sha256 native_schema_sha256= digest exposed to providers; CI runs self_test_package_checksums against managed_relpaths",
		QueueArchiveAliasPolicy:            "agentPrivateQueueRetryPrefix and RETRY-* rollback aliases preserve package identity without treating alias filenames as authority",
		FailedPredecessorRetirementPolicy:  "agentFailedQueueRetirement archives SHA-bound final failures to patchs/ignore/agent-failed-*; reconcileRunFailedPredecessors consumes retirement evidence",
		ForeignPackageDownloadDenialPolicy: "agentReadDownloadPackage serves only patched-archive bytes and rejects traversal, symlinks, and paths outside trusted archive locations",
	}
}

func RequiredNonAIPhysicalNativeFoundationSurfaces() []NonAIPhysicalNativeFoundationSurface {
	return []NonAIPhysicalNativeFoundationSurface{
		NonAIPhysicalNativeFoundationSurfaceGoPatchEntrypoint, NonAIPhysicalNativeFoundationSurfacePythonPatchEntrypoint,
		NonAIPhysicalNativeFoundationSurfaceInstalledSchemaChecksum, NonAIPhysicalNativeFoundationSurfaceQueueArchiveAliases,
		NonAIPhysicalNativeFoundationSurfaceFailedPredecessorRetirement, NonAIPhysicalNativeFoundationSurfaceForeignPackageDownloadDenial,
	}
}

func VerifyNonAIPhysicalNativeFoundationContract(contract NonAIPhysicalNativeFoundation) error {
	if contract.GoPatchEntrypointPolicy == "" || contract.PythonPatchEntrypointPolicy == "" ||
		contract.InstalledSchemaChecksumPolicy == "" || contract.QueueArchiveAliasPolicy == "" ||
		contract.FailedPredecessorRetirementPolicy == "" || contract.ForeignPackageDownloadDenialPolicy == "" {
		return fmt.Errorf("physical native foundation contract incomplete: %+v", contract)
	}
	return nil
}

type NonAIPhysicalNativeFoundationConsumer struct {
	Surface                    NonAIPhysicalNativeFoundationSurface
	ConsumerAnchor             string
	PermitsArbitraryProjectShell bool
}

func NonAIPhysicalNativeFoundationConsumerInventory() []NonAIPhysicalNativeFoundationConsumer {
	return []NonAIPhysicalNativeFoundationConsumer{
		{NonAIPhysicalNativeFoundationSurfaceGoPatchEntrypoint, "patch_session.go:patchToolExecution", false},
		{NonAIPhysicalNativeFoundationSurfacePythonPatchEntrypoint, "patchtool/runtime.go:Resolve", false},
		{NonAIPhysicalNativeFoundationSurfaceInstalledSchemaChecksum, "agent_chat_ai_manifest.go:agentUCPCapabilityHelp", false},
		{NonAIPhysicalNativeFoundationSurfaceQueueArchiveAliases, "agent_private_queue_dispatch.go:agentPrivateQueueRetryPrefix", false},
		{NonAIPhysicalNativeFoundationSurfaceFailedPredecessorRetirement, "agent_chat_failed_queue.go:agentRecordFailedQueueRetirement", false},
		{NonAIPhysicalNativeFoundationSurfaceForeignPackageDownloadDenial, "agent_chat_package_download.go:agentReadDownloadPackage", false},
	}
}

func VerifyNonAIPhysicalNativeFoundationConsumerInventory(rows []NonAIPhysicalNativeFoundationConsumer) error {
	covered := map[NonAIPhysicalNativeFoundationSurface]bool{}
	for _, row := range rows {
		if row.Surface == "" || row.ConsumerAnchor == "" {
			return fmt.Errorf("native foundation consumer row incomplete: %+v", row)
		}
		if row.PermitsArbitraryProjectShell {
			return fmt.Errorf("native foundation surface %q must not permit arbitrary project shell entry", row.Surface)
		}
		covered[row.Surface] = true
	}
	for _, surface := range RequiredNonAIPhysicalNativeFoundationSurfaces() {
		if !covered[surface] {
			return fmt.Errorf("native foundation surface %q missing from WS-06.08 inventory", surface)
		}
	}
	return VerifyNonAIPhysicalNativeFoundationContract(NonAIPhysicalNativeFoundationContract())
}

type NonAIPhysicalNativeFoundationRegression struct {
	Surface  NonAIPhysicalNativeFoundationSurface
	TestName string
}

func NonAIPhysicalNativeFoundationRegressions() []NonAIPhysicalNativeFoundationRegression {
	return []NonAIPhysicalNativeFoundationRegression{
		{NonAIPhysicalNativeFoundationSurfaceGoPatchEntrypoint, "TestPatchToolExecutionUsesBuiltinRuntimeAndReservedTaskID"},
		{NonAIPhysicalNativeFoundationSurfacePythonPatchEntrypoint, "TestResolvePrefersBundledRuntime"},
		{NonAIPhysicalNativeFoundationSurfaceInstalledSchemaChecksum, "TestCompactCapabilityHelpUsesInstalledSchemaFingerprint"},
		{NonAIPhysicalNativeFoundationSurfaceQueueArchiveAliases, "TestAgentPrivateQueueRollbackAliases"},
		{NonAIPhysicalNativeFoundationSurfaceFailedPredecessorRetirement, "TestAgentFailedQueueRetirementEligibility"},
		{NonAIPhysicalNativeFoundationSurfaceForeignPackageDownloadDenial, "TestAgentPackageDownloadExactBytesAndLocations"},
	}
}

func VerifyNonAIPhysicalNativeFoundationRegressions(rows []NonAIPhysicalNativeFoundationRegression) error {
	covered := map[NonAIPhysicalNativeFoundationSurface]bool{}
	for _, row := range rows {
		if row.TestName == "" {
			return fmt.Errorf("missing regression test for native foundation surface %q", row.Surface)
		}
		covered[row.Surface] = true
	}
	for _, surface := range RequiredNonAIPhysicalNativeFoundationSurfaces() {
		if !covered[surface] {
			return fmt.Errorf("native foundation surface %q has no WS-06.08 regression mapping", surface)
		}
	}
	return nil
}

// WS-07.01 — mutation lock matrix, cross-process storage, and release fencing (B03).

type NonAIMutationLockSurface string

const (
	NonAIMutationLockSurfaceExclusiveWorkspaceLease  NonAIMutationLockSurface = "exclusive_workspace_lease"
	NonAIMutationLockSurfaceOperationResourceMatrix  NonAIMutationLockSurface = "operation_resource_matrix"
	NonAIMutationLockSurfaceOwnerTokenReleaseFencing NonAIMutationLockSurface = "owner_token_release_fencing"
	NonAIMutationLockSurfaceSessionHeartbeatRefresh  NonAIMutationLockSurface = "session_heartbeat_refresh"
	NonAIMutationLockSurfaceAdminForceReleaseFencing NonAIMutationLockSurface = "admin_force_release_fencing"
)

type NonAIMutationLockMatrix struct {
	ExclusiveWorkspacePolicy       string
	OperationResourceMatrixPolicy  string
	OwnerTokenReleasePolicy        string
	SessionHeartbeatRefreshPolicy  string
	AdminForceReleasePolicy        string
	LeaseExpiryNotTerminationPolicy string
}

func NonAIMutationLockMatrixContract() NonAIMutationLockMatrix {
	return NonAIMutationLockMatrix{
		ExclusiveWorkspacePolicy:        "sharedMutationLock allows one workspace holder; acquireSharedMutation returns 409 conflict metadata rather than queueing writers",
		OperationResourceMatrixPolicy:   "RequiredNonAIMutationFileLeaseOperations and git.* scoped operations bind principal+operation+resource_id; sharedPatchMutationRequired keeps history/plan/health read surfaces off the global lock until execution",
		OwnerTokenReleasePolicy:         "releaseSharedMutation and sharedMutationLock.release require the exact lease token; wrong-token release is a no-op",
		SessionHeartbeatRefreshPolicy:   "refreshSharedMutationLock releases patch.run when session metadata is not running; refresh runs before acquire/status/shell-writer checks",
		AdminForceReleasePolicy:         "sharedMutationStatus DELETE requires project admin, confirm=1, and exact operation/resource_id match; only patch.run may be force-released after stopping an active session",
		LeaseExpiryNotTerminationPolicy: "lease expiry or admin force-release is not proof a client process terminated; never stash, reset, or replay unknown native actions because a lock slot cleared",
	}
}

func RequiredNonAIMutationLockSurfaces() []NonAIMutationLockSurface {
	return []NonAIMutationLockSurface{
		NonAIMutationLockSurfaceExclusiveWorkspaceLease, NonAIMutationLockSurfaceOperationResourceMatrix,
		NonAIMutationLockSurfaceOwnerTokenReleaseFencing, NonAIMutationLockSurfaceSessionHeartbeatRefresh,
		NonAIMutationLockSurfaceAdminForceReleaseFencing,
	}
}

func VerifyNonAIMutationLockMatrixContract(contract NonAIMutationLockMatrix) error {
	if contract.ExclusiveWorkspacePolicy == "" || contract.OperationResourceMatrixPolicy == "" ||
		contract.OwnerTokenReleasePolicy == "" || contract.SessionHeartbeatRefreshPolicy == "" ||
		contract.AdminForceReleasePolicy == "" || contract.LeaseExpiryNotTerminationPolicy == "" {
		return fmt.Errorf("mutation lock matrix contract incomplete: %+v", contract)
	}
	return nil
}

type NonAIMutationLockConsumer struct {
	Surface                      NonAIMutationLockSurface
	ConsumerAnchor               string
	TreatsLeaseExpiryAsProcessDeath bool
}

func NonAIMutationLockConsumerInventory() []NonAIMutationLockConsumer {
	return []NonAIMutationLockConsumer{
		{NonAIMutationLockSurfaceExclusiveWorkspaceLease, "shared_mutation_lock.go:acquireSharedMutation", false},
		{NonAIMutationLockSurfaceOperationResourceMatrix, "workspace_roots.go:RequiredNonAIMutationFileLeaseOperations", false},
		{NonAIMutationLockSurfaceOwnerTokenReleaseFencing, "shared_mutation_lock.go:releaseSharedMutation", false},
		{NonAIMutationLockSurfaceSessionHeartbeatRefresh, "shared_mutation_lock.go:refreshSharedMutationLock", false},
		{NonAIMutationLockSurfaceAdminForceReleaseFencing, "shared_mutation_lock.go:sharedMutationStatus", false},
	}
}

func VerifyNonAIMutationLockConsumerInventory(rows []NonAIMutationLockConsumer) error {
	covered := map[NonAIMutationLockSurface]bool{}
	for _, row := range rows {
		if row.Surface == "" || row.ConsumerAnchor == "" {
			return fmt.Errorf("mutation lock consumer row incomplete: %+v", row)
		}
		if row.TreatsLeaseExpiryAsProcessDeath {
			return fmt.Errorf("mutation lock surface %q must not treat lease expiry as process termination proof", row.Surface)
		}
		covered[row.Surface] = true
	}
	for _, surface := range RequiredNonAIMutationLockSurfaces() {
		if !covered[surface] {
			return fmt.Errorf("mutation lock surface %q missing from WS-07.01 inventory", surface)
		}
	}
	return VerifyNonAIMutationLockMatrixContract(NonAIMutationLockMatrixContract())
}

type NonAIMutationLockRegression struct {
	Surface  NonAIMutationLockSurface
	TestName string
}

func NonAIMutationLockRegressions() []NonAIMutationLockRegression {
	return []NonAIMutationLockRegression{
		{NonAIMutationLockSurfaceExclusiveWorkspaceLease, "TestSharedMutationLockExclusiveBindAndRelease"},
		{NonAIMutationLockSurfaceOperationResourceMatrix, "TestNonAIGitScopedLeaseOperationWS0406"},
		{NonAIMutationLockSurfaceOwnerTokenReleaseFencing, "TestSharedMutationLockExclusiveBindAndRelease"},
		{NonAIMutationLockSurfaceSessionHeartbeatRefresh, "TestSharedPatchMutationLockReleasesStoppedAndCompletedSession"},
		{NonAIMutationLockSurfaceAdminForceReleaseFencing, "TestMutationLockReleaseRequiresProjectAdminAndExactHolder"},
	}
}

func VerifyNonAIMutationLockRegressions(rows []NonAIMutationLockRegression) error {
	covered := map[NonAIMutationLockSurface]bool{}
	for _, row := range rows {
		if row.TestName == "" {
			return fmt.Errorf("missing regression test for mutation lock surface %q", row.Surface)
		}
		covered[row.Surface] = true
	}
	for _, surface := range RequiredNonAIMutationLockSurfaces() {
		if !covered[surface] {
			return fmt.Errorf("mutation lock surface %q has no WS-07.01 regression mapping", surface)
		}
	}
	return nil
}

// WS-07.02 — admission transaction, intent before dispatch, execution recheck (B03).

type NonAIMutationAdmissionSurface string

const (
	NonAIMutationAdmissionSurfaceLiveIdentityGeneration NonAIMutationAdmissionSurface = "live_identity_generation"
	NonAIMutationAdmissionSurfaceOperationLeaseAdmission  NonAIMutationAdmissionSurface = "operation_lease_admission"
	NonAIMutationAdmissionSurfaceIntentBeforeDispatch   NonAIMutationAdmissionSurface = "intent_before_dispatch"
	NonAIMutationAdmissionSurfaceNativeExecutionRecheck   NonAIMutationAdmissionSurface = "native_execution_recheck"
	NonAIMutationAdmissionSurfaceNoCrossNetworkLeaseAuth  NonAIMutationAdmissionSurface = "no_cross_network_lease_auth"
)

type NonAIMutationAdmissionTransaction struct {
	LiveIdentityGenerationPolicy  string
	OperationLeaseAdmissionPolicy string
	IntentBeforeDispatchPolicy    string
	NativeExecutionRecheckPolicy  string
	NoCrossNetworkLeaseAuthPolicy string
}

func NonAIMutationAdmissionTransactionContract() NonAIMutationAdmissionTransaction {
	return NonAIMutationAdmissionTransaction{
		LiveIdentityGenerationPolicy:  "agentLivePermissionAdmission resolves live principal generation via Identity.UserByID and ResolveUserPrincipal; agentNativeQueueAdmission rejects principal/browser mismatch",
		OperationLeaseAdmissionPolicy: "patch_work_exclusivity waitAgentNativeAdmission serializes native admission and waits only on proven pre-execution resource conflict",
		IntentBeforeDispatchPolicy:    "prepareSharedAgentPatchWatch persists sharedAgentPatchIntent with atomic link before monitorSharedAgentNativePatch goroutine starts",
		NativeExecutionRecheckPolicy:  "agentRunExecutionContext and agentLivePatchAdmission require fresh browser binding at execution boundary; stale admission returns RetrySafeError without provider side effects",
		NoCrossNetworkLeaseAuthPolicy: "sharedAgentPatchIntent records digest, call id and scoped identity only; never embed bearer tokens or durable lease secrets in broker-visible payloads",
	}
}

func RequiredNonAIMutationAdmissionSurfaces() []NonAIMutationAdmissionSurface {
	return []NonAIMutationAdmissionSurface{
		NonAIMutationAdmissionSurfaceLiveIdentityGeneration, NonAIMutationAdmissionSurfaceOperationLeaseAdmission,
		NonAIMutationAdmissionSurfaceIntentBeforeDispatch, NonAIMutationAdmissionSurfaceNativeExecutionRecheck,
		NonAIMutationAdmissionSurfaceNoCrossNetworkLeaseAuth,
	}
}

func VerifyNonAIMutationAdmissionTransactionContract(contract NonAIMutationAdmissionTransaction) error {
	if contract.LiveIdentityGenerationPolicy == "" || contract.OperationLeaseAdmissionPolicy == "" ||
		contract.IntentBeforeDispatchPolicy == "" || contract.NativeExecutionRecheckPolicy == "" ||
		contract.NoCrossNetworkLeaseAuthPolicy == "" {
		return fmt.Errorf("mutation admission transaction contract incomplete: %+v", contract)
	}
	return nil
}

type NonAIMutationAdmissionConsumer struct {
	Surface          NonAIMutationAdmissionSurface
	ConsumerAnchor   string
	SkipsLiveRecheck bool
}

func NonAIMutationAdmissionConsumerInventory() []NonAIMutationAdmissionConsumer {
	return []NonAIMutationAdmissionConsumer{
		{NonAIMutationAdmissionSurfaceLiveIdentityGeneration, "agent_live_provider_admission.go:agentLivePermissionAdmission", false},
		{NonAIMutationAdmissionSurfaceOperationLeaseAdmission, "patch_work_exclusivity.go:waitAgentNativeAdmission", false},
		{NonAIMutationAdmissionSurfaceIntentBeforeDispatch, "agent_shared_native_patch_intent.go:prepareSharedAgentPatchWatch", false},
		{NonAIMutationAdmissionSurfaceNativeExecutionRecheck, "agent_run_session_admission.go:agentRunExecutionContext", false},
		{NonAIMutationAdmissionSurfaceNoCrossNetworkLeaseAuth, "agent_shared_native_patch_intent.go:sharedAgentPatchIntent", false},
	}
}

func VerifyNonAIMutationAdmissionConsumerInventory(rows []NonAIMutationAdmissionConsumer) error {
	covered := map[NonAIMutationAdmissionSurface]bool{}
	for _, row := range rows {
		if row.Surface == "" || row.ConsumerAnchor == "" {
			return fmt.Errorf("mutation admission consumer row incomplete: %+v", row)
		}
		if row.SkipsLiveRecheck {
			return fmt.Errorf("mutation admission surface %q must not skip live recheck", row.Surface)
		}
		covered[row.Surface] = true
	}
	for _, surface := range RequiredNonAIMutationAdmissionSurfaces() {
		if !covered[surface] {
			return fmt.Errorf("mutation admission surface %q missing from WS-07.02 inventory", surface)
		}
	}
	return VerifyNonAIMutationAdmissionTransactionContract(NonAIMutationAdmissionTransactionContract())
}

type NonAIMutationAdmissionRegression struct {
	Surface  NonAIMutationAdmissionSurface
	TestName string
}

func NonAIMutationAdmissionRegressions() []NonAIMutationAdmissionRegression {
	return []NonAIMutationAdmissionRegression{
		{NonAIMutationAdmissionSurfaceLiveIdentityGeneration, "TestAgentLivePatchAdmissionRequiresExactLoginAndCurrentPermission"},
		{NonAIMutationAdmissionSurfaceOperationLeaseAdmission, "TestAgentNativeAdmissionWaitsOnlyOnProvenConflict"},
		{NonAIMutationAdmissionSurfaceIntentBeforeDispatch, "TestAgentApprovedPatchRunsExactlyOneNativeQueueEntry"},
		{NonAIMutationAdmissionSurfaceNativeExecutionRecheck, "TestAgentRestartResumeStopBeforeAdmission"},
		{NonAIMutationAdmissionSurfaceNoCrossNetworkLeaseAuth, "TestAgentLiveProviderAdmissionRevocation"},
	}
}

func VerifyNonAIMutationAdmissionRegressions(rows []NonAIMutationAdmissionRegression) error {
	covered := map[NonAIMutationAdmissionSurface]bool{}
	for _, row := range rows {
		if row.TestName == "" {
			return fmt.Errorf("missing regression test for mutation admission surface %q", row.Surface)
		}
		covered[row.Surface] = true
	}
	for _, surface := range RequiredNonAIMutationAdmissionSurfaces() {
		if !covered[surface] {
			return fmt.Errorf("mutation admission surface %q has no WS-07.02 regression mapping", surface)
		}
	}
	return nil
}

// WS-07.03 — Git workflow preview, explicit approval, no auto stash/reset/clean (B03).

type NonAIGitWorkflowSurface string

const (
	NonAIGitWorkflowSurfacePreviewRefIndexDirty   NonAIGitWorkflowSurface = "preview_ref_index_dirty_digest"
	NonAIGitWorkflowSurfaceExecuteHeadRecheck     NonAIGitWorkflowSurface = "execute_head_ref_recheck"
	NonAIGitWorkflowSurfaceExplicitApprovalGate   NonAIGitWorkflowSurface = "explicit_approval_gate"
	NonAIGitWorkflowSurfaceNoAutomaticStashReset  NonAIGitWorkflowSurface = "no_automatic_stash_reset_clean"
	NonAIGitWorkflowSurfaceIncompatibleLeaseDrain NonAIGitWorkflowSurface = "incompatible_active_process_drain"
)

type NonAIGitWorkflowMutation struct {
	PreviewRefIndexDirtyPolicy   string
	ExecuteHeadRecheckPolicy     string
	ExplicitApprovalGatePolicy   string
	NoAutomaticStashResetPolicy  string
	IncompatibleLeaseDrainPolicy string
}

func NonAIGitWorkflowMutationContract() NonAIGitWorkflowMutation {
	return NonAIGitWorkflowMutation{
		PreviewRefIndexDirtyPolicy:   "gitSemanticsPreview and gitRebasePlan expose exact head/target SHA, staged/unstaged/untracked/conflicted index counts and per-path state; merge/cherry preflight resolves merge_ref and expected_sha before execute",
		ExecuteHeadRecheckPolicy:     "gitCheckExpectedHead and gitActionRequest expected_sha/expected_current reject execute when previewed HEAD or merge source drifted",
		ExplicitApprovalGatePolicy:   "gitAction requires confirmed=true for reset, restore, cherry-pick revert paths and dangerous merges; unconfirmed calls return confirmation_required without mutation",
		NoAutomaticStashResetPolicy:  "interactive rebase uses --no-autostash; merge/cherry paths require clean tree or explicit allow_dirty; scheduled git pull never stash/reset/clean owner edits",
		IncompatibleLeaseDrainPolicy: "refreshSharedMutationLock releases stopped patch.run holders; git mutations acquire scoped git.* lease and 409 when patch.run/selfupdate still holds workspace",
	}
}

func RequiredNonAIGitWorkflowSurfaces() []NonAIGitWorkflowSurface {
	return []NonAIGitWorkflowSurface{
		NonAIGitWorkflowSurfacePreviewRefIndexDirty, NonAIGitWorkflowSurfaceExecuteHeadRecheck,
		NonAIGitWorkflowSurfaceExplicitApprovalGate, NonAIGitWorkflowSurfaceNoAutomaticStashReset,
		NonAIGitWorkflowSurfaceIncompatibleLeaseDrain,
	}
}

func VerifyNonAIGitWorkflowMutationContract(contract NonAIGitWorkflowMutation) error {
	if contract.PreviewRefIndexDirtyPolicy == "" || contract.ExecuteHeadRecheckPolicy == "" ||
		contract.ExplicitApprovalGatePolicy == "" || contract.NoAutomaticStashResetPolicy == "" ||
		contract.IncompatibleLeaseDrainPolicy == "" {
		return fmt.Errorf("git workflow mutation contract incomplete: %+v", contract)
	}
	return nil
}

type NonAIGitWorkflowConsumer struct {
	Surface                    NonAIGitWorkflowSurface
	ConsumerAnchor             string
	PermitsAutomaticStashReset bool
}

func NonAIGitWorkflowConsumerInventory() []NonAIGitWorkflowConsumer {
	return []NonAIGitWorkflowConsumer{
		{NonAIGitWorkflowSurfacePreviewRefIndexDirty, "gitsemantics.go:gitSemanticsPreview", false},
		{NonAIGitWorkflowSurfaceExecuteHeadRecheck, "gitsemantics.go:gitCheckExpectedHead", false},
		{NonAIGitWorkflowSurfaceExplicitApprovalGate, "gitquick.go:gitAction", false},
		{NonAIGitWorkflowSurfaceNoAutomaticStashReset, "gitrebase_execute.go:gitInteractiveRebaseExecute", false},
		{NonAIGitWorkflowSurfaceIncompatibleLeaseDrain, "shared_mutation_lock.go:refreshSharedMutationLock", false},
	}
}

func VerifyNonAIGitWorkflowConsumerInventory(rows []NonAIGitWorkflowConsumer) error {
	covered := map[NonAIGitWorkflowSurface]bool{}
	for _, row := range rows {
		if row.Surface == "" || row.ConsumerAnchor == "" {
			return fmt.Errorf("git workflow consumer row incomplete: %+v", row)
		}
		if row.PermitsAutomaticStashReset {
			return fmt.Errorf("git workflow surface %q must not permit automatic stash/reset/clean", row.Surface)
		}
		covered[row.Surface] = true
	}
	for _, surface := range RequiredNonAIGitWorkflowSurfaces() {
		if !covered[surface] {
			return fmt.Errorf("git workflow surface %q missing from WS-07.03 inventory", surface)
		}
	}
	return VerifyNonAIGitWorkflowMutationContract(NonAIGitWorkflowMutationContract())
}

type NonAIGitWorkflowRegression struct {
	Surface  NonAIGitWorkflowSurface
	TestName string
}

func NonAIGitWorkflowRegressions() []NonAIGitWorkflowRegression {
	return []NonAIGitWorkflowRegression{
		{NonAIGitWorkflowSurfacePreviewRefIndexDirty, "TestGitSemanticsPreviewReportsHeadTargetAndThreeStateChanges"},
		{NonAIGitWorkflowSurfaceExecuteHeadRecheck, "TestGitResetRejectsStaleHeadGuard"},
		{NonAIGitWorkflowSurfaceExplicitApprovalGate, "TestGitRestoreRequiresConfirmationAndRejectsUnsafePath"},
		{NonAIGitWorkflowSurfaceNoAutomaticStashReset, "TestGitRebasePlanReportsDirtyWithoutMutating"},
		{NonAIGitWorkflowSurfaceIncompatibleLeaseDrain, "TestSharedPatchMutationLockReleasesStoppedAndCompletedSession"},
	}
}

func VerifyNonAIGitWorkflowRegressions(rows []NonAIGitWorkflowRegression) error {
	covered := map[NonAIGitWorkflowSurface]bool{}
	for _, row := range rows {
		if row.TestName == "" {
			return fmt.Errorf("missing regression test for git workflow surface %q", row.Surface)
		}
		covered[row.Surface] = true
	}
	for _, surface := range RequiredNonAIGitWorkflowSurfaces() {
		if !covered[surface] {
			return fmt.Errorf("git workflow surface %q has no WS-07.03 regression mapping", surface)
		}
	}
	return nil
}
