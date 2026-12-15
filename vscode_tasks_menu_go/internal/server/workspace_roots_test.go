package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/config"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

func callWorkspaceRoots(t *testing.T, s *Server, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	req:=httptest.NewRequest(method,target,strings.NewReader(body))
	if body!="" { req.Header.Set("Content-Type","application/json") }
	rr:=httptest.NewRecorder(); s.workspaceRoots(rr,req); return rr
}

func TestWorkspaceRootsCRUDAndResolve(t *testing.T) {
	base:=t.TempDir()
	primary:=filepath.Join(base,"main")
	attached:=filepath.Join(base,"client")
	if err:=os.MkdirAll(primary,0o755); err!=nil { t.Fatal(err) }
	if err:=os.MkdirAll(attached,0o755); err!=nil { t.Fatal(err) }
	s:=&Server{Workspace:primary}

	list:=callWorkspaceRoots(t,s,http.MethodGet,"/api/workspace-roots","")
	if list.Code!=http.StatusOK { t.Fatalf("list status=%d body=%s",list.Code,list.Body.String()) }
	var initial struct{ Roots []workspaceRootView `json:"roots"`; AttachedEnabled bool `json:"attached_enabled"` }
	if err:=json.Unmarshal(list.Body.Bytes(),&initial); err!=nil { t.Fatal(err) }
	if !initial.AttachedEnabled || len(initial.Roots)!=1 || !initial.Roots[0].Primary || initial.Roots[0].ID!=workspacePrimaryRootID { t.Fatalf("initial=%+v",initial) }

	create:=callWorkspaceRoots(t,s,http.MethodPost,"/api/workspace-roots",`{"path":"../client","name":"M3 Client"}`)
	if create.Code!=http.StatusCreated { t.Fatalf("create status=%d body=%s",create.Code,create.Body.String()) }
	var created workspaceRootView
	if err:=json.Unmarshal(create.Body.Bytes(),&created); err!=nil { t.Fatal(err) }
	if created.ID=="" || created.ID==workspacePrimaryRootID || created.Name!="M3 Client" || !created.Available || !created.Attached { t.Fatalf("created=%+v",created) }
	resolved,err:=s.resolveWorkspaceRoot(created.ID); if err!=nil { t.Fatal(err) }
	canonical,err:=canonicalWorkspaceRoot(attached); if err!=nil { t.Fatal(err) }
	if resolved.Path!=canonical { t.Fatalf("resolved=%+v want=%q",resolved,canonical) }

	rename:=callWorkspaceRoots(t,s,http.MethodPut,"/api/workspace-roots",`{"id":"`+created.ID+`","name":"Client App"}`)
	if rename.Code!=http.StatusOK || !strings.Contains(rename.Body.String(),`"name":"Client App"`) { t.Fatalf("rename status=%d body=%s",rename.Code,rename.Body.String()) }

	dup:=callWorkspaceRoots(t,s,http.MethodPost,"/api/workspace-roots",`{"path":"../client"}`)
	if dup.Code!=http.StatusConflict { t.Fatalf("duplicate status=%d body=%s",dup.Code,dup.Body.String()) }

	del:=callWorkspaceRoots(t,s,http.MethodDelete,"/api/workspace-roots?id="+created.ID,"")
	if del.Code!=http.StatusOK { t.Fatalf("delete status=%d body=%s",del.Code,del.Body.String()) }
	if _,err:=s.resolveWorkspaceRoot(created.ID); err==nil { t.Fatal("detached root still resolves") }

	path,err:=workspaceRootsPath(primary); if err!=nil { t.Fatal(err) }
	info,err:=os.Stat(path); if err!=nil { t.Fatal(err) }
	if info.Mode().Perm()&0o077!=0 { t.Fatalf("workspace root store permissions=%o",info.Mode().Perm()) }
}

func TestWorkspaceRootsCanonicalizesSymlinkAndRejectsDuplicate(t *testing.T) {
	if runtime.GOOS=="windows" { t.Skip("symlink test") }
	base:=t.TempDir(); primary:=filepath.Join(base,"main"); target:=filepath.Join(base,"target"); link:=filepath.Join(base,"link")
	if err:=os.MkdirAll(primary,0o755); err!=nil { t.Fatal(err) }
	if err:=os.MkdirAll(target,0o755); err!=nil { t.Fatal(err) }
	if err:=os.Symlink(target,link); err!=nil { t.Fatal(err) }
	s:=&Server{Workspace:primary}
	first:=callWorkspaceRoots(t,s,http.MethodPost,"/api/workspace-roots",`{"path":"../link"}`)
	if first.Code!=http.StatusCreated { t.Fatalf("first status=%d body=%s",first.Code,first.Body.String()) }
	second:=callWorkspaceRoots(t,s,http.MethodPost,"/api/workspace-roots",`{"path":"../target"}`)
	if second.Code!=http.StatusConflict { t.Fatalf("symlink duplicate status=%d body=%s",second.Code,second.Body.String()) }
}

func TestWorkspaceRootsReportUnavailableAttachedRoot(t *testing.T) {
	base:=t.TempDir(); primary:=filepath.Join(base,"main"); attached:=filepath.Join(base,"gone")
	if err:=os.MkdirAll(primary,0o755); err!=nil { t.Fatal(err) }
	if err:=os.MkdirAll(attached,0o755); err!=nil { t.Fatal(err) }
	s:=&Server{Workspace:primary}
	create:=callWorkspaceRoots(t,s,http.MethodPost,"/api/workspace-roots",`{"path":"../gone","name":"Gone"}`)
	if create.Code!=http.StatusCreated { t.Fatalf("create status=%d body=%s",create.Code,create.Body.String()) }
	var item workspaceRootView; if err:=json.Unmarshal(create.Body.Bytes(),&item); err!=nil { t.Fatal(err) }
	if err:=os.RemoveAll(attached); err!=nil { t.Fatal(err) }
	list:=callWorkspaceRoots(t,s,http.MethodGet,"/api/workspace-roots","")
	if list.Code!=http.StatusOK { t.Fatalf("list status=%d body=%s",list.Code,list.Body.String()) }
	if !strings.Contains(list.Body.String(),`"name":"Gone"`) || !strings.Contains(list.Body.String(),`"available":false`) { t.Fatalf("list=%s",list.Body.String()) }
	if _,err:=s.resolveWorkspaceRoot(item.ID); err==nil { t.Fatal("unavailable root resolved") }
}

func TestWorkspaceRootsSharedModeIsPrimaryOnlyAndReadOnly(t *testing.T) {
	base:=t.TempDir(); primary:=filepath.Join(base,"main"); other:=filepath.Join(base,"other")
	if err:=os.MkdirAll(primary,0o755); err!=nil { t.Fatal(err) }
	if err:=os.MkdirAll(other,0o755); err!=nil { t.Fatal(err) }
	local:=&Server{Workspace:primary}
	created:=callWorkspaceRoots(t,local,http.MethodPost,"/api/workspace-roots",`{"path":"../other"}`)
	if created.Code!=http.StatusCreated { t.Fatalf("seed status=%d body=%s",created.Code,created.Body.String()) }

	shared:=&Server{Workspace:primary,Config:config.Config{SharedServerEnabled:true}}
	list:=callWorkspaceRoots(t,shared,http.MethodGet,"/api/workspace-roots","")
	if list.Code!=http.StatusOK { t.Fatalf("shared list status=%d body=%s",list.Code,list.Body.String()) }
	var payload struct{ Roots []workspaceRootView `json:"roots"`; AttachedEnabled bool `json:"attached_enabled"` }
	if err:=json.Unmarshal(list.Body.Bytes(),&payload); err!=nil { t.Fatal(err) }
	if payload.AttachedEnabled || len(payload.Roots)!=1 || !payload.Roots[0].Primary { t.Fatalf("shared payload=%+v",payload) }
	mutate:=callWorkspaceRoots(t,shared,http.MethodPost,"/api/workspace-roots",`{"path":"../other"}`)
	if mutate.Code!=http.StatusForbidden { t.Fatalf("shared mutation status=%d body=%s",mutate.Code,mutate.Body.String()) }
}

func TestWorkspaceRootsRejectPrimaryAndInvalidName(t *testing.T) {
	workspace:=t.TempDir(); s:=&Server{Workspace:workspace}
	primary:=callWorkspaceRoots(t,s,http.MethodPost,"/api/workspace-roots",`{"path":"."}`)
	if primary.Code!=http.StatusConflict { t.Fatalf("primary status=%d body=%s",primary.Code,primary.Body.String()) }
	child:=filepath.Join(workspace,"child"); if err:=os.MkdirAll(child,0o755); err!=nil { t.Fatal(err) }
	bad:=callWorkspaceRoots(t,s,http.MethodPost,"/api/workspace-roots",`{"path":"child","name":"bad\nname"}`)
	if bad.Code!=http.StatusBadRequest { t.Fatalf("bad name status=%d body=%s",bad.Code,bad.Body.String()) }
}

func TestWorkspaceVirtualPathResolution(t *testing.T) {
	base := t.TempDir()
	primary := filepath.Join(base, "main")
	attached := filepath.Join(base, "client")
	if err := os.MkdirAll(primary, 0o755); err != nil { t.Fatal(err) }
	if err := os.MkdirAll(attached, 0o755); err != nil { t.Fatal(err) }
	s := &Server{Workspace: primary}
	create := callWorkspaceRoots(t, s, http.MethodPost, "/api/workspace-roots", `{"path":"../client","name":"Client"}`)
	if create.Code != http.StatusCreated { t.Fatalf("create status=%d body=%s", create.Code, create.Body.String()) }
	var item workspaceRootView
	if err := json.Unmarshal(create.Body.Bytes(), &item); err != nil { t.Fatal(err) }

	virtual := workspaceVirtualPath(item.ID, "src/main.go")
	root, rel, err := s.projectRootForVirtualPath(virtual)
	if err != nil { t.Fatal(err) }
	if root.ID != item.ID || root.Path != item.Path || rel != "src/main.go" {
		t.Fatalf("root=%+v rel=%q virtual=%q", root, rel, virtual)
	}
	primaryRoot, primaryRel, err := s.projectRootForVirtualPath("src/main.go")
	if err != nil { t.Fatal(err) }
	if !primaryRoot.Primary || primaryRel != "src/main.go" {
		t.Fatalf("primary root=%+v rel=%q", primaryRoot, primaryRel)
	}
	if _, _, err := s.projectRootForVirtualPath("@root/unknown/file.txt"); err == nil {
		t.Fatal("unknown attached root resolved")
	}
}

func TestParseWorkspaceVirtualPathRequestWS0401(t *testing.T) {
	rootID, rel, primary, err := ParseWorkspaceVirtualPathRequest("src/a.go")
	if err != nil || !primary || rootID != workspacePrimaryRootID || rel != "src/a.go" {
		t.Fatalf("primary parse rootID=%q rel=%q primary=%v err=%v", rootID, rel, primary, err)
	}
	id, rel, primary, err := ParseWorkspaceVirtualPathRequest("@root/root-abc123/src/a.go")
	if err != nil || primary || id != "root-abc123" || rel != "src/a.go" {
		t.Fatalf("attached parse id=%q rel=%q primary=%v err=%v", id, rel, primary, err)
	}
	if _, _, _, err := ParseWorkspaceVirtualPathRequest("@root/primary/x"); err == nil {
		t.Fatal("primary id via @root must be rejected")
	}
}

func TestVerifyNonAIFileRouteInventoryWS0401(t *testing.T) {
	if err := VerifyNonAIFileRouteInventory(NonAIFileHTTPRouteInventory()); err != nil {
		t.Fatal(err)
	}
	c := NonAIWorkspacePathBindingContract()
	if !c.NoFollowSymlinks || c.VirtualPrefix != workspaceVirtualRootPrefix {
		t.Fatalf("binding=%+v", c)
	}
}

func TestVerifyNonAIGitRouteInventoryWS0402(t *testing.T) {
	if err := VerifyNonAIGitRouteInventory(NonAIGitHTTPRouteInventory()); err != nil {
		t.Fatal(err)
	}
	b := NonAIGitWorkspaceBindingContract()
	if b.CleanlinessPolicy == "" || b.PresentationPolicy == "" {
		t.Fatalf("binding=%+v", b)
	}
}

func TestGitCleanlinessIgnoresPresentationFilterWS0402(t *testing.T) {
	raw := "?? .vscode/vscode_tasks_menu.ini\x00"
	changes := parseGitStatusZ(raw)
	if len(changes) != 1 {
		t.Fatalf("parse failed: %+v", changes)
	}
	if len(FilterGitChangesForPresentation(changes, true)) != 0 {
		t.Fatal("presentation must filter managed path")
	}
	if GitWorktreeCleanFromPorcelain("?? .vscode/vscode_tasks_menu.ini\n") {
		t.Fatal("cleanliness must treat managed path as dirty")
	}
}

func TestCountGitChangesForPresentationWS0402(t *testing.T) {
	out := "## main\n M src/a.go\n?? .vscode/vscode_tasks_menu.ini\n"
	if got := CountGitChangesForPresentation(out, true); got != 1 {
		t.Fatalf("shared count=%d want 1", got)
	}
	if got := CountGitChangesForPresentation(out, false); got != 2 {
		t.Fatalf("private count=%d want 2", got)
	}
}

func TestVerifyNonAITerminalRouteInventoryWS0403(t *testing.T) {
	if err := VerifyNonAITerminalRouteInventory(NonAITerminalHTTPRouteInventory()); err != nil {
		t.Fatal(err)
	}
	b := NonAITerminalWorkspaceBindingContract()
	if b.RootResolver == "" || b.FreezePolicy == "" || b.CwdPolicy == "" {
		t.Fatalf("binding=%+v", b)
	}
}

func TestTerminalWorkspaceRootsMatchWS0403(t *testing.T) {
	if !TerminalWorkspaceRootsMatch("", workspacePrimaryRootID) {
		t.Fatal("empty root id should normalize to primary")
	}
	if TerminalWorkspaceRootsMatch("root-a", "root-b") {
		t.Fatal("distinct roots must not match")
	}
}

func TestTerminalRestoreProjectPathAttachedRootWS0403(t *testing.T) {
	base := t.TempDir()
	primary := filepath.Join(base, "main")
	attached := filepath.Join(base, "client")
	if err := os.MkdirAll(filepath.Join(attached, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(primary, 0o755); err != nil {
		t.Fatal(err)
	}
	s := &Server{Workspace: primary}
	create := callWorkspaceRoots(t, s, http.MethodPost, "/api/workspace-roots", `{"path":"../client","name":"Client"}`)
	if create.Code != http.StatusCreated {
		t.Fatal(create.Body.String())
	}
	var root workspaceRootView
	if err := json.Unmarshal(create.Body.Bytes(), &root); err != nil {
		t.Fatal(err)
	}
	cwd := filepath.Join(attached, "pkg")
	path, warning, err := s.terminalRestoreProjectPath(terminalStateItem{Cwd: cwd, WorkspaceRootID: root.ID})
	if err != nil {
		t.Fatalf("restore path: %v warning=%q", err, warning)
	}
	want := workspaceVirtualPath(root.ID, "pkg")
	if path != want {
		t.Fatalf("path=%q want=%q", path, want)
	}
}

func TestVerifyNonAISSHRouteInventoryWS0404(t *testing.T) {
	if err := VerifyNonAISSHRouteInventory(NonAISSHHTTPRouteInventory()); err != nil {
		t.Fatal(err)
	}
	b := NonAISSHRemoteBindingContract()
	if b.SSHProfileResourcePrefix == "" || b.ExecutorDefaultPolicy == "" {
		t.Fatalf("binding=%+v", b)
	}
}

func TestVerifyNonAITransferRouteInventoryWS0404(t *testing.T) {
	if err := VerifyNonAITransferRouteInventory(NonAITransferHTTPRouteInventory()); err != nil {
		t.Fatal(err)
	}
}

func TestRemoteConnectionProfileBindingResourcesWS0404(t *testing.T) {
	if got := NonAISSHProfileBindingResource("prod"); got != "ssh_profile:prod" {
		t.Fatalf("ssh resource=%q", got)
	}
	if got := NonAIFileTransferProfileBindingResource("xfer"); got != "file_transfer:xfer" {
		t.Fatalf("transfer resource=%q", got)
	}
	if !RemoteTerminalSSHProfileMatches("prod", "prod") || RemoteTerminalSSHProfileMatches("prod", "staging") {
		t.Fatal("profile match policy")
	}
}
func TestVerifyNonAILSPRouteInventoryWS0405(t *testing.T) {
	if err := VerifyNonAILSPRouteInventory(NonAILSPHTTPRouteInventory()); err != nil {
		t.Fatal(err)
	}
	b := NonAILSPWorkspaceBindingContract()
	if b.RootResolver == "" || b.ProcessPolicy == "" || b.WorkspaceEditPolicy == "" {
		t.Fatalf("binding=%+v", b)
	}
}

func TestLSPVirtualProjectPathAttachedRootWS0405(t *testing.T) {
	base := t.TempDir()
	primary := filepath.Join(base, "main")
	attached := filepath.Join(base, "client")
	if err := os.MkdirAll(filepath.Join(attached, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(primary, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(attached, "pkg", "item.go")
	if err := os.WriteFile(target, []byte("package pkg\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := &Server{Workspace: primary}
	create := callWorkspaceRoots(t, s, http.MethodPost, "/api/workspace-roots", `{"path":"../client","name":"Client"}`)
	if create.Code != http.StatusCreated {
		t.Fatal(create.Body.String())
	}
	var root workspaceRootView
	if err := json.Unmarshal(create.Body.Bytes(), &root); err != nil {
		t.Fatal(err)
	}
	virtual, err := lspVirtualProjectPath(root, root.Path, pathToFileURI(target))
	if err != nil {
		t.Fatal(err)
	}
	want := workspaceVirtualPath(root.ID, "pkg/item.go")
	if virtual != want {
		t.Fatalf("virtual=%q want=%q", virtual, want)
	}
}

func TestVerifyNonAIMutationLeaseRouteInventoryWS0406(t *testing.T) {
	if err := VerifyNonAIMutationLeaseRouteInventory(NonAIMutationLeaseHTTPRouteInventory()); err != nil {
		t.Fatal(err)
	}
	b := NonAIMutationScopedLeaseBindingContract()
	if b.FileLeasePolicy == "" || b.GitLeasePolicy == "" || b.ShellWriterPolicy == "" || b.CrossWorkspacePolicy == "" {
		t.Fatalf("binding=%+v", b)
	}
	if NonAIShellWriterPolicyContract() == "" {
		t.Fatal("shell writer policy contract required")
	}
}

func TestWorkspaceMutationPathsCrossAttachedRootsWS0406(t *testing.T) {
	attached := workspaceVirtualPath("root-b", "docs")
	if !WorkspaceMutationPathsCrossAttachedRoots(attached, "notes.txt") {
		t.Fatal("attached source to primary dest must be cross-root")
	}
	if WorkspaceMutationPathsCrossAttachedRoots("src/a.go", "dst/b.go") {
		t.Fatal("same primary root paths must not be cross-root")
	}
	if WorkspaceBindingRootIDForRequest(attached) == workspacePrimaryRootID {
		t.Fatal("attached virtual path must resolve to attached root id")
	}
}

func TestNonAIGitScopedLeaseOperationWS0406(t *testing.T) {
	if got := NonAIGitScopedLeaseOperation("commit"); got != "git.commit" {
		t.Fatalf("lease op=%q", got)
	}
	if !NonAIGitActionRequiresScopedLease("stage") || NonAIGitActionRequiresScopedLease("") {
		t.Fatal("git lease action classifier mismatch")
	}
	ops := RequiredNonAIMutationFileLeaseOperations()
	if len(ops) < 8 {
		t.Fatalf("file lease inventory too small: %v", ops)
	}
}

func TestVerifyNonAIE2EEActionRouteInventoryWS0407(t *testing.T) {
	if err := VerifyNonAIE2EEActionRouteInventory(NonAIE2EEActionRouteInventory()); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyNonAITaskRouteInventoryWS0408(t *testing.T) {
	if err := VerifyNonAITaskRouteInventory(NonAITaskRouteInventory()); err != nil {
		t.Fatal(err)
	}
	b := NonAITaskWorkspaceBindingContract()
	if b.CatalogPolicy == "" || b.SchedulePolicy == "" || b.DisabledBackendPolicy == "" {
			t.Fatalf("binding=%+v", b)
	}
	if !NonAIMultiSourceWorkspaceCatalog([]workspaceRootView{{ID: "attached", Available: true, Primary: false}}) {
		t.Fatal("expected multi-source detection")
	}
}

func TestVerifyNonAIAgentConversationBindingWS0501(t *testing.T) {
	if err := VerifyNonAIAgentHTTPRouteInventory(NonAIAgentHTTPRouteInventory()); err != nil {
		t.Fatal(err)
	}
	b := NonAIAgentWorkspaceBindingContract()
	if b.JournalScopePolicy == "" || b.ConversationBindingPolicy == "" || b.RunChildBindingPolicy == "" || b.ExecutionSourcePolicy == "" {
		t.Fatalf("binding=%+v", b)
	}
	s := &Server{Workspace: t.TempDir()}
	if NonAIAgentOwnerJournalWorkspace(s) == "" {
		t.Fatal("owner journal workspace required")
	}
}

func TestVerifyNonAIAgentExecutionResolverWS0502(t *testing.T) {
	contract := NonAIAgentExecutionResolverContract()
	if err := VerifyNonAIAgentExecutionResolverContract(contract); err != nil {
		t.Fatal(err)
	}
	if len(RequiredNonAIAgentExecutionModes()) != 4 {
		t.Fatalf("modes=%v", RequiredNonAIAgentExecutionModes())
	}
	owner := t.TempDir()
	ui := filepath.Join(t.TempDir(), "ui-selection")
	s := &Server{Workspace: ui, OwnerWorkspace: owner}
	session := agentchat.Session{Workspace: owner}
	if agentExecutionAdmissionRejectsUIFallback(s, session) {
		t.Fatal("owner journal session should not be rejected when UI differs")
	}
	session.Workspace = ui
	if !agentExecutionAdmissionRejectsUIFallback(s, session) {
		t.Fatal("foreign journal workspace must be rejected")
	}
}
func TestVerifyNonAIAgentRuntimeBindingWS0503(t *testing.T) {
	if err := VerifyNonAIAgentRuntimeBindingContract(NonAIAgentRuntimeBindingContract()); err != nil {
		t.Fatal(err)
	}
	if len(RequiredNonAIAgentRuntimeLanes()) != 6 {
		t.Fatalf("lanes=%v", RequiredNonAIAgentRuntimeLanes())
	}
	owner := t.TempDir()
	ui := filepath.Join(t.TempDir(), "ui-selection")
	s := &Server{Workspace: ui, OwnerWorkspace: owner}
	if got := s.agentOwnerJournalRuntimeNamespace(); got == ui || got == "" {
		t.Fatalf("runtime namespace must not follow UI workspace: %q", got)
	}
	if s.agentOwnerJournalRuntimeNamespace() != s.agentRuntimeNamespace(owner) {
		t.Fatal("owner journal runtime namespace must match bound journal workspace")
	}
}
func TestVerifyNonAIAgentNativeScopeBindingWS0504(t *testing.T) {
	if err := VerifyNonAIAgentNativeScopeBindingContract(NonAIAgentNativeScopeBindingContract()); err != nil {
		t.Fatal(err)
	}
	if len(RequiredNonAIAgentNativeScopeSurfaces()) != 4 {
		t.Fatalf("surfaces=%v", RequiredNonAIAgentNativeScopeSurfaces())
	}
	owner := t.TempDir()
	ui := filepath.Join(t.TempDir(), "ui-selection")
	s := &Server{Workspace: ui, OwnerWorkspace: owner}
	if _, err := patchtool.EnsureProjectIdentity(owner); err != nil {
		t.Fatal(err)
	}
	scope, err := s.agentUCERegistryLookupScope("local", "sess-native")
	if err != nil {
		t.Fatal(err)
	}
	if scope.Workspace == ui {
		t.Fatalf("UCE registry must not bind to UI workspace %q", ui)
	}
}

func TestVerifyNonAIAgentWorkspaceUIBindingWS0505(t *testing.T) {
	if err := VerifyNonAIAgentWorkspaceUIBindingContract(NonAIAgentWorkspaceUIBindingContract()); err != nil {
		t.Fatal(err)
	}
	if len(RequiredNonAIAgentWorkspaceUIOperations()) != 6 {
		t.Fatalf("ops=%v", RequiredNonAIAgentWorkspaceUIOperations())
	}
	if err := VerifyNonAIAgentWorkspaceManagementRoutes(NonAIAgentWorkspaceManagementHTTPRoutes()); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyNonAIAgentAIRuntimeIntegrationWS0506(t *testing.T) {
	if err := VerifyNonAIAgentAIRuntimeIntegrationContract(NonAIAgentAIRuntimeIntegrationContract()); err != nil {
		t.Fatal(err)
	}
	if len(RequiredNonAIAgentAIRuntimeIntegrationSurfaces()) != 5 {
		t.Fatalf("surfaces=%v", RequiredNonAIAgentAIRuntimeIntegrationSurfaces())
	}
	if err := VerifyNonAIAgentAIRuntimeIntegrationRegressions(NonAIAgentAIRuntimeIntegrationRegressions()); err != nil {
		t.Fatal(err)
	}
	if err := VerifyNonAIAgentAIRuntimeIntegrationRoutes(NonAIAgentAIRuntimeIntegrationHTTPRoutes()); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyNonAIPhysicalRuntimePathInventoryWS0601(t *testing.T) {
	if err := VerifyNonAIPhysicalRuntimePathInventory(NonAIPhysicalRuntimePathInventory()); err != nil {
		t.Fatal(err)
	}
	if len(RequiredNonAIPhysicalRuntimePathKinds()) != 12 {
		t.Fatalf("kinds=%v", RequiredNonAIPhysicalRuntimePathKinds())
	}
	managed := TaskDeckManagedRuntimeRoots()
	if len(managed) != 5 {
		t.Fatalf("managed roots=%v", managed)
	}
}

func TestVerifyNonAIPhysicalServerOwnedNamespaceWS0602(t *testing.T) {
	if err := VerifyNonAIPhysicalServerOwnedNamespaceInventory(NonAIPhysicalServerOwnedNamespaceInventory()); err != nil {
		t.Fatal(err)
	}
	if len(RequiredNonAIPhysicalNamespaceDimensions()) != 6 {
		t.Fatalf("dimensions=%v", RequiredNonAIPhysicalNamespaceDimensions())
	}
	if len(NonAIPhysicalServerOwnedNamespaceInventory()) < 6 {
		t.Fatalf("inventory=%d", len(NonAIPhysicalServerOwnedNamespaceInventory()))
	}
}

func TestVerifyNonAIPhysicalMountWS0603(t *testing.T) {
	if err := VerifyNonAIPhysicalMountConsumerInventory(NonAIPhysicalMountConsumerInventory()); err != nil {
		t.Fatal(err)
	}
	if err := VerifyNonAIPhysicalMountRegressions(NonAIPhysicalMountRegressions()); err != nil {
		t.Fatal(err)
	}
	if len(RequiredNonAIPhysicalMountSurfaces()) != 5 {
		t.Fatalf("surfaces=%v", RequiredNonAIPhysicalMountSurfaces())
	}
	for _, row := range NonAIPhysicalMountConsumerInventory() {
		if row.MarkerIsAuthority {
			t.Fatalf("mount consumer must not treat marker as authority: %+v", row)
		}
	}
}

func TestPrivateDispatchMarkerMatchesReceiptJournalBound(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "package.zip.dispatch")
	call := agentchat.ToolCallRecord{
		CallID:        "journal-bound-call",
		PackageSHA256: "abc123packagedigest",
	}
	at := time.Now().UTC().Truncate(time.Millisecond)
	raw, err := json.Marshal(struct {
		Version       int
		CallID        string
		PackageSHA256 string
		Revision      uint64
		At            time.Time
	}{1, call.CallID, call.PackageSHA256, 1, at})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if !privateDispatchMarkerMatchesReceipt(path, call) {
		t.Fatal("expected journal-bound dispatch marker to match receipt")
	}
	mismatch := call
	mismatch.CallID = "other-call"
	if privateDispatchMarkerMatchesReceipt(path, mismatch) {
		t.Fatal("marker must not match mismatched journal call id")
	}
	if privateDispatchMarkerMatchesReceipt(filepath.Join(dir, "absent.dispatch"), call) {
		t.Fatal("missing marker must not match")
	}
}

func TestVerifyNonAIPhysicalPublicationWS0604(t *testing.T) {
	if err := VerifyNonAIPhysicalPublicationConsumerInventory(NonAIPhysicalPublicationConsumerInventory()); err != nil {
		t.Fatal(err)
	}
	if err := VerifyNonAIPhysicalPublicationRouteInventory(NonAIPhysicalPublicationRouteInventory()); err != nil {
		t.Fatal(err)
	}
	if err := VerifyNonAIPhysicalPublicationRegressions(NonAIPhysicalPublicationRegressions()); err != nil {
		t.Fatal(err)
	}
	if len(RequiredNonAIPhysicalPublicationSurfaces()) != 6 {
		t.Fatalf("surfaces=%v", RequiredNonAIPhysicalPublicationSurfaces())
	}
}

func TestVerifyNonAIPhysicalDependencyLedgerWS0605(t *testing.T) {
	if err := VerifyNonAIPhysicalDependencyLedgerContract(NonAIPhysicalDependencyLedgerContract()); err != nil {
		t.Fatal(err)
	}
	if err := VerifyNonAIPhysicalDependencyConsumerInventory(NonAIPhysicalDependencyConsumerInventory()); err != nil {
		t.Fatal(err)
	}
	if err := VerifyNonAIPhysicalDependencyRegressions(NonAIPhysicalDependencyRegressions()); err != nil {
		t.Fatal(err)
	}
	if len(RequiredNonAIPhysicalDependencySurfaces()) != 5 {
		t.Fatalf("surfaces=%v", RequiredNonAIPhysicalDependencySurfaces())
	}
}

func TestVerifyNonAIPhysicalDurableReceiptMapsWS0606(t *testing.T) {
	if err := VerifyNonAIPhysicalDurableReceiptMapContract(NonAIPhysicalDurableReceiptMapContract()); err != nil {
		t.Fatal(err)
	}
	if err := VerifyNonAIPhysicalReceiptMapConsumerInventory(NonAIPhysicalReceiptMapConsumerInventory()); err != nil {
		t.Fatal(err)
	}
	if err := VerifyNonAIPhysicalReceiptMapRegressions(NonAIPhysicalReceiptMapRegressions()); err != nil {
		t.Fatal(err)
	}
	if len(RequiredNonAIPhysicalReceiptMapSurfaces()) != 6 {
		t.Fatalf("surfaces=%v", RequiredNonAIPhysicalReceiptMapSurfaces())
	}
}

func TestVerifyNonAIPhysicalSharedStateMigrationWS0607(t *testing.T) {
	if err := VerifyNonAIPhysicalSharedStateMigrationContract(NonAIPhysicalSharedStateMigrationContract()); err != nil {
		t.Fatal(err)
	}
	if err := VerifyNonAIPhysicalMigrationConsumerInventory(NonAIPhysicalMigrationConsumerInventory()); err != nil {
		t.Fatal(err)
	}
	if err := VerifyNonAIPhysicalMigrationRegressions(NonAIPhysicalMigrationRegressions()); err != nil {
		t.Fatal(err)
	}
	if len(RequiredNonAIPhysicalMigrationSurfaces()) != 5 {
		t.Fatalf("surfaces=%v", RequiredNonAIPhysicalMigrationSurfaces())
	}
}

func TestVerifyNonAIPhysicalNativeFoundationWS0608(t *testing.T) {
	if err := VerifyNonAIPhysicalNativeFoundationContract(NonAIPhysicalNativeFoundationContract()); err != nil {
		t.Fatal(err)
	}
	if err := VerifyNonAIPhysicalNativeFoundationConsumerInventory(NonAIPhysicalNativeFoundationConsumerInventory()); err != nil {
		t.Fatal(err)
	}
	if err := VerifyNonAIPhysicalNativeFoundationRegressions(NonAIPhysicalNativeFoundationRegressions()); err != nil {
		t.Fatal(err)
	}
	if len(RequiredNonAIPhysicalNativeFoundationSurfaces()) != 6 {
		t.Fatalf("surfaces=%v", RequiredNonAIPhysicalNativeFoundationSurfaces())
	}
}

func TestVerifyNonAIMutationLockMatrixWS0701(t *testing.T) {
	if err := VerifyNonAIMutationLockMatrixContract(NonAIMutationLockMatrixContract()); err != nil {
		t.Fatal(err)
	}
	if err := VerifyNonAIMutationLockConsumerInventory(NonAIMutationLockConsumerInventory()); err != nil {
		t.Fatal(err)
	}
	if err := VerifyNonAIMutationLockRegressions(NonAIMutationLockRegressions()); err != nil {
		t.Fatal(err)
	}
	if len(RequiredNonAIMutationLockSurfaces()) != 5 {
		t.Fatalf("surfaces=%v", RequiredNonAIMutationLockSurfaces())
	}
}

func TestVerifyNonAIMutationAdmissionTransactionWS0702(t *testing.T) {
	if err := VerifyNonAIMutationAdmissionTransactionContract(NonAIMutationAdmissionTransactionContract()); err != nil {
		t.Fatal(err)
	}
	if err := VerifyNonAIMutationAdmissionConsumerInventory(NonAIMutationAdmissionConsumerInventory()); err != nil {
		t.Fatal(err)
	}
	if err := VerifyNonAIMutationAdmissionRegressions(NonAIMutationAdmissionRegressions()); err != nil {
		t.Fatal(err)
	}
	if len(RequiredNonAIMutationAdmissionSurfaces()) != 5 {
		t.Fatalf("surfaces=%v", RequiredNonAIMutationAdmissionSurfaces())
	}
}

func TestVerifyNonAIGitWorkflowMutationWS0703(t *testing.T) {
	if err := VerifyNonAIGitWorkflowMutationContract(NonAIGitWorkflowMutationContract()); err != nil {
		t.Fatal(err)
	}
	if err := VerifyNonAIGitWorkflowConsumerInventory(NonAIGitWorkflowConsumerInventory()); err != nil {
		t.Fatal(err)
	}
	if err := VerifyNonAIGitWorkflowRegressions(NonAIGitWorkflowRegressions()); err != nil {
		t.Fatal(err)
	}
	if len(RequiredNonAIGitWorkflowSurfaces()) != 5 {
		t.Fatalf("surfaces=%v", RequiredNonAIGitWorkflowSurfaces())
	}
}
