package server

import (
	"bytes"
	"context"
	"net/http/httptest"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/agentrun"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
	"bletonfc/vscode_tasks_menu/internal/identity"
)

type fakeAgentRunExecutor struct {
	started chan agentchat.RunSpec
	owners  chan string
}

func (e *fakeAgentRunExecutor) Execute(ctx context.Context, spec agentchat.RunSpec, _ []agentchat.HistoryItem, _ agentchat.EventSink) error {
	e.started <- spec
	if e.owners != nil {
		owner, _ := agentrun.PrincipalOwner(ctx)
		e.owners <- owner
	}
	return nil
}
func (*fakeAgentRunExecutor) Cancel(context.Context, agentchat.RunSpec) error { return nil }

func prepareRunAPIServer(t *testing.T, gitRepo bool) (*Server, agentchat.Session, agentchat.ProviderConfig) {
	t.Helper()
	s := newAIServerForTest(t)
	if err := os.MkdirAll(s.Workspace, 0700); err != nil {
		t.Fatal(err)
	}
	identity, err := patchtool.EnsureProjectIdentity(s.Workspace)
	if err != nil {
		t.Fatal(err)
	}
	if gitRepo {
		commands := [][]string{{"init", "-q"}, {"config", "user.email", "test@example.invalid"}, {"config", "user.name", "TaskDeck Test"}}
		for _, args := range commands {
			cmd := exec.Command("git", append([]string{"-C", s.Workspace}, args...)...)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v %s", args, err, out)
			}
		}
		if err := os.WriteFile(filepath.Join(s.Workspace, "source.txt"), []byte("source\n"), 0600); err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{{"add", "."}, {"commit", "-qm", "initial"}} {
			cmd := exec.Command("git", append([]string{"-C", s.Workspace}, args...)...)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v %s", args, err, out)
			}
		}
	}
	provider := agentchat.ProviderConfig{ID: "test-provider", Name: "Test", APIType: "responses", BaseURL: "https://api.example.test", Models: []agentchat.ModelConfig{{ID: "model-a", Name: "Model A"}}}
	providers, err := s.agentChatProviders()
	if err != nil {
		t.Fatal(err)
	}
	if err := providers.Put("local", provider); err != nil {
		t.Fatal(err)
	}
	if err := s.ConnectionSecrets.Put(agentProviderSecretID(s.Workspace, "local", provider.ID), []byte("TEST-API-KEY")); err != nil {
		t.Fatal(err)
	}
	store, err := s.agentChatStore()
	if err != nil {
		t.Fatal(err)
	}
	session, err := agentchat.NewSession("local", s.Workspace, identity.ID, provider.ID, provider.Models[0].ID, agentchat.Stateless)
	if err != nil {
		t.Fatal(err)
	}
	session, err = store.Save(session, 0)
	if err != nil {
		t.Fatal(err)
	}
	s.AgentRunExecutor = &fakeAgentRunExecutor{started: make(chan agentchat.RunSpec, 4), owners: make(chan string, 4)}
	return s, session, provider
}

func assertWorktreeDoesNotContainSecret(t *testing.T, root, secret string) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != root && entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
			return nil
		}
		contents, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(contents), secret) {
			t.Errorf("secret was copied into worktree file %s", filepath.Base(path))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func runSpecFor(s *Server, session agentchat.Session, provider agentchat.ProviderConfig) agentchat.RunSpec {
	ownerID, _ := agentrun.WorkspaceID(s.Workspace)
	return agentchat.RunSpec{RunID: "run-1", ConversationID: session.ID, OwnerWorkspaceID: ownerID,
		ExecutionWorkspaceID: ownerID, ProviderID: provider.ID, ModelID: provider.Models[0].ID,
		ProviderConfigVersion: agentchat.RunProviderConfigVersion(provider, provider.Models[0]), ContextSnapshotID: "ctx-1", AttemptID: "attempt-1", IdempotencyKey: "idem-1"}
}

func waitForAgentRunStatus(t *testing.T, manager *agentrun.Manager, runID string, want agentrun.Status) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if record, ok := manager.Get(runID); ok && record.Status == want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	record, _ := manager.Get(runID)
	t.Fatalf("Agent Run status=%s, want %s", record.Status, want)
}

func TestAgentRunCreationTemporarilyDisabled(t *testing.T) {
	s, session, provider := prepareRunAPIServer(t, false)
	w := invokeAI(t, s.agentRunAPI, http.MethodPost, "/api/agent/runs", map[string]any{
		"spec": runSpecFor(s, session, provider), "confirm_external": true,
	})
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "Agent Run creation is temporarily disabled.\nUse Legacy Agent Chat.") {
		t.Fatalf("unexpected response: %d %s", w.Code, w.Body)
	}
	if s.agentRunManagers["local"] != nil {
		t.Fatal("disabled creation initialized the run manager")
	}
}

func TestAgentRunAPIUsesOwnerConversationAndImmutableRunBinding(t *testing.T) {
	s, session, provider := prepareRunAPIServer(t, false)
	spec := runSpecFor(s, session, provider)
	snapshotResponse := invokeAI(t, s.agentContextSnapshotAPI, http.MethodPost, "/api/agent/context-snapshots", map[string]any{"conversation_id": session.ID, "prompt": "inspect this task"})
	if snapshotResponse.Code != http.StatusCreated {
		t.Fatalf("snapshot create: %d %s", snapshotResponse.Code, snapshotResponse.Body)
	}
	var snapshot struct {
		ID string `json:"context_snapshot_id"`
	}
	if err := json.Unmarshal(snapshotResponse.Body.Bytes(), &snapshot); err != nil {
		t.Fatal(err)
	}
	spec.ContextSnapshotID = snapshot.ID
	w := invokeAI(t, func(w http.ResponseWriter,r *http.Request){s.agentRunAPIWithCreationPolicy(w,r,true)}, http.MethodPost, "/api/agent/runs", map[string]any{"spec": spec, "confirm_external": true})
	if w.Code != http.StatusAccepted {
		t.Fatalf("run submit: %d %s", w.Code, w.Body)
	}
	select {
	case started := <-s.AgentRunExecutor.(*fakeAgentRunExecutor).started:
		if started != spec {
			t.Fatalf("executor binding changed: %+v", started)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("run executor was not invoked")
	}
	select {
	case owner := <-s.AgentRunExecutor.(*fakeAgentRunExecutor).owners:
		if owner != "local" {
			t.Fatalf("provider owner context=%q, want local", owner)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("principal owner was not bound to provider context")
	}
	manager := s.agentRunManagers["local"]
	if manager == nil {
		t.Fatal("run manager was not created")
	}
	defer manager.Close()
	waitForAgentRunStatus(t, manager, spec.RunID, agentrun.Completed)
	if _, ok := manager.Get(spec.RunID); !ok {
		t.Fatal("run was not persisted")
	}
	inputs, err := s.ResolveAgentRunInputs(agentrun.WithPrincipalOwner(context.Background(), "local"), spec)
	if err != nil || inputs.ExecutionWorkspacePath != s.Workspace || inputs.Snapshot.ID != spec.ContextSnapshotID {
		t.Fatalf("owner workspace binding did not resolve: %+v %v", inputs, err)
	}
	badSpec := spec
	badSpec.RunID = "run-foreign"
	badSpec.ExecutionWorkspaceID = "unregistered"
	w = invokeAI(t, func(w http.ResponseWriter,r *http.Request){s.agentRunAPIWithCreationPolicy(w,r,true)}, http.MethodPost, "/api/agent/runs", map[string]any{"spec": badSpec, "confirm_external": true})
	if w.Code != http.StatusForbidden {
		t.Fatalf("unregistered execution workspace accepted: %d %s", w.Code, w.Body)
	}
}

func TestAgentRunRequiresExternalConsentAndOwnerSession(t *testing.T) {
	s, session, provider := prepareRunAPIServer(t, false)
	spec := runSpecFor(s, session, provider)
	w := invokeAI(t, func(w http.ResponseWriter,r *http.Request){s.agentRunAPIWithCreationPolicy(w,r,true)}, http.MethodPost, "/api/agent/runs", map[string]any{"spec": spec})
	if w.Code != http.StatusForbidden {
		t.Fatalf("missing consent accepted: %d", w.Code)
	}
	spec.ConversationID = "missing-conversation"
	w = invokeAI(t, func(w http.ResponseWriter,r *http.Request){s.agentRunAPIWithCreationPolicy(w,r,true)}, http.MethodPost, "/api/agent/runs", map[string]any{"spec": spec, "confirm_external": true})
	if w.Code != http.StatusNotFound {
		t.Fatalf("unknown owner conversation accepted: %d", w.Code)
	}
}

func TestAgentRunWorktreeEndpointRegistersDetachedWorkspace(t *testing.T) {
	s, session, provider := prepareRunAPIServer(t, true)
	w := invokeAI(t, func(w http.ResponseWriter, r *http.Request) { s.agentRunWorktreeAPI(w, r, "local") }, http.MethodPost, "/api/agent/runs/worktrees", map[string]any{
		"conversation_id": session.ID, "run_id": "task-one", "provider_id": provider.ID,
		"model_id": provider.Models[0].ID, "provider_config_version": agentchat.RunProviderConfigVersion(provider, provider.Models[0]),
		"permission_scope": []string{"files.read", "patch.propose", "patch.execute.approval_required"},
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("worktree creation: %d %s", w.Code, w.Body)
	}
	var result struct {
		WorkspaceID string `json:"workspace_id"`
		BaseHEAD    string `json:"base_head"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.WorkspaceID == "" || result.BaseHEAD == "" {
		t.Fatalf("incomplete worktree response: %+v", result)
	}
	registry, err := s.agentWorkspaceRegistryForOwner("local")
	if err != nil {
		t.Fatal(err)
	}
	binding, err := registry.Resolve(context.Background(), result.WorkspaceID, session.ID, "task-one", session.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	if binding.WorktreePath == s.Workspace {
		t.Fatal("task worktree resolved to owner source directory")
	}
	if _, err := os.Stat(filepath.Join(binding.WorktreePath, ".python_patch_tool.json")); err != nil {
		t.Fatal("owner project identity was not bound to child worktree")
	}
	assertWorktreeDoesNotContainSecret(t, binding.WorktreePath, "TEST-API-KEY")
	snapshotResponse := invokeAI(t, s.agentContextSnapshotAPI, http.MethodPost, "/api/agent/context-snapshots", map[string]any{"conversation_id": session.ID, "prompt": "work in the child worktree"})
	if snapshotResponse.Code != http.StatusCreated {
		t.Fatalf("snapshot create: %d %s", snapshotResponse.Code, snapshotResponse.Body)
	}
	var snapshot struct {
		ID string `json:"context_snapshot_id"`
	}
	if err := json.Unmarshal(snapshotResponse.Body.Bytes(), &snapshot); err != nil {
		t.Fatal(err)
	}
	spec := runSpecFor(s, session, provider)
	spec.RunID, spec.ExecutionWorkspaceID, spec.ContextSnapshotID = "task-one", result.WorkspaceID, snapshot.ID
	inputs, err := s.ResolveAgentRunInputs(agentrun.WithPrincipalOwner(context.Background(), "local"), spec)
	if err != nil || inputs.ExecutionWorkspacePath != binding.WorktreePath || inputs.OwnerWorkspacePath != s.Workspace {
		t.Fatalf("child worktree binding did not resolve: %+v %v", inputs, err)
	}
	var packPath string
	s.AgentChatPack = func(workspace, _ string) (patchtool.AIPackResult, error) {
		packPath = workspace
		identity, err := patchtool.ReadProjectIdentity(workspace)
		return patchtool.AIPackResult{ProjectIdentity: identity, TextContent: "child context"}, err
	}
	if _, err := s.BuildAgentRunWorkspacePack(agentrun.WithPrincipalOwner(context.Background(), "local"), spec); err != nil {
		t.Fatal(err)
	}
	if packPath != binding.WorktreePath {
		t.Fatalf("AI Pack read %q; want execution worktree %q", packPath, binding.WorktreePath)
	}
	if err := os.WriteFile(filepath.Join(binding.WorktreePath, "source.txt"), []byte("worktree-only change\\n"), 0600); err != nil {
		t.Fatal(err)
	}
	manager, err := s.agentRunManager("local")
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	if _, err := manager.Submit(spec, inputs.Snapshot.History); err != nil {
		t.Fatal(err)
	}
	waitForAgentRunStatus(t, manager, spec.RunID, agentrun.Completed)
	reportResponse := invokeAI(t, s.agentRunItemAPI, http.MethodGet, "/api/agent/runs/task-one/integration-report", nil)
	if reportResponse.Code != http.StatusOK || !strings.Contains(reportResponse.Body.String(), `"approval_required":true`) || !strings.Contains(reportResponse.Body.String(), `"branch_mutation_performed":false`) || !strings.Contains(reportResponse.Body.String(), `source.txt`) {
		t.Fatalf("integration report response: %d %s", reportResponse.Code, reportResponse.Body)
	}
}

func TestOwnerBoundSharedExecutorRejectsMissingLiveAdmissionBeforeDispatch(t *testing.T) {
	s := sharedLoginTestServer(t)
	base := &fakeAgentRunExecutor{started: make(chan agentchat.RunSpec, 1), owners: make(chan string, 1)}
	executor := ownerBoundRunExecutor{server: s, owner: "user:alice", base: base}
	ctx := agentrun.WithPrincipalOwner(context.Background(), "user:alice")
	if err := executor.Execute(ctx, agentchat.RunSpec{}, nil, nil); err == nil {
		t.Fatal("shared executor accepted a run without the server-verified browser session")
	}
	select {
	case <-base.started:
		t.Fatal("base provider executor was invoked without live admission")
	default:
	}
}

func TestOwnerBoundSharedExecutorRunsWhenLiveBindingIsValid(t *testing.T) {
	s := sharedLoginTestServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	user, err := s.Identity.UserByUsername(ctx, "alice")
	if err != nil { t.Fatal(err) }
	project, err := s.Identity.ProjectByKey(ctx, s.Config.SharedProjectID)
	if err != nil { t.Fatal(err) }
	owner := "user:" + string(user.ID)
	native, err := patchtool.EnsureProjectIdentity(s.Workspace)
	if err != nil { t.Fatal(err) }
	registry, err := s.agentWorkspaceRegistryForOwner(owner)
	if err != nil { t.Fatal(err) }
	gitCommands := [][]string{{"init", "-q"}, {"config", "user.email", "test@example.invalid"}, {"config", "user.name", "TaskDeck Test"}}
	for _, args := range gitCommands {
		cmd := exec.Command("git", append([]string{"-C", s.Workspace}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(s.Workspace, "source.txt"), []byte("source\n"), 0600); err != nil { t.Fatal(err) }
	for _, args := range [][]string{{"add", "."}, {"commit", "-qm", "initial"}} {
		cmd := exec.Command("git", append([]string{"-C", s.Workspace}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	child := filepath.Join(t.TempDir(), "child")
	binding, err := registry.CreateDetached(ctx, child, native.ID, "conversation-1", "run-1", "provider@version", []string{"files.read"})
	if err != nil { t.Fatal(err) }
	if _, err := registry.BindIdentityProject(native.ID, project.ID, owner); err != nil { t.Fatal(err) }
	_, browserSession, err := identity.CreateBrowserSession(ctx, s.Identity, project.ID, user.ID, time.Now())
	if err != nil { t.Fatal(err) }
	principal := identity.Principal{UserID: user.ID, Username: user.Username, ProjectID: project.ID}
	runCtx := context.WithValue(ctx, sharedPrincipalContextKey{}, principal)
	runCtx = context.WithValue(runCtx, agentBrowserSessionContextKey{}, agentBrowserSessionBinding{browserSession.ID, browserSession.ProjectID, browserSession.UserID})
	base := &fakeAgentRunExecutor{started: make(chan agentchat.RunSpec, 1), owners: make(chan string, 1)}
	s.AgentRunExecutor = base
	spec := agentchat.RunSpec{RunID: "run-1", ConversationID: "conversation-1", OwnerWorkspaceID: binding.OwnerWorkspaceID, ExecutionWorkspaceID: binding.ExecutionWorkspaceID, ProviderID: "provider", ModelID: "model", ProviderConfigVersion: "version", ContextSnapshotID: "snapshot", AttemptID: "attempt", IdempotencyKey: "key"}
	admission, err := s.agentRunRequestAdmission(runCtx, owner)
	if err != nil { t.Fatalf("live admission was refused: %v", err) }
	manager, err := s.agentRunManager(owner)
	if err != nil { t.Fatal(err) }
	defer manager.Close()
	if _, err := manager.SubmitWithAdmission(spec, nil, admission); err != nil { t.Fatal(err) }
	waitForAgentRunStatus(t, manager, spec.RunID, agentrun.Completed)
	select {
	case <-base.started:
	default:
		t.Fatal("base provider executor was not invoked for a valid live binding")
	}
}

func TestOwnerBoundSharedExecutorResolvesOwnerRootAfterLiveMapping(t *testing.T) {
	s := sharedLoginTestServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	user, err := s.Identity.UserByUsername(ctx, "alice")
	if err != nil { t.Fatal(err) }
	project, err := s.Identity.ProjectByKey(ctx, s.Config.SharedProjectID)
	if err != nil { t.Fatal(err) }
	owner := "user:" + string(user.ID)
	native, err := patchtool.EnsureProjectIdentity(s.Workspace)
	if err != nil { t.Fatal(err) }
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.email", "test@example.invalid"}, {"config", "user.name", "TaskDeck Test"}} {
		cmd := exec.Command("git", append([]string{"-C", s.Workspace}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil { t.Fatalf("git %v: %v %s", args, err, out) }
	}
	if err := os.WriteFile(filepath.Join(s.Workspace, "source.txt"), []byte("source\n"), 0600); err != nil { t.Fatal(err) }
	for _, args := range [][]string{{"add", "."}, {"commit", "-qm", "initial"}} {
		cmd := exec.Command("git", append([]string{"-C", s.Workspace}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil { t.Fatalf("git %v: %v %s", args, err, out) }
	}
	registry, err := s.agentWorkspaceRegistryForOwner(owner)
	if err != nil { t.Fatal(err) }
	_, browserSession, err := identity.CreateBrowserSession(ctx, s.Identity, project.ID, user.ID, time.Now())
	if err != nil { t.Fatal(err) }
	principal := identity.Principal{UserID: user.ID, Username: user.Username, ProjectID: project.ID}
	runCtx := context.WithValue(ctx, sharedPrincipalContextKey{}, principal)
	runCtx = context.WithValue(runCtx, agentBrowserSessionContextKey{}, agentBrowserSessionBinding{browserSession.ID, browserSession.ProjectID, browserSession.UserID})
	ownerWorkspaceID, err := agentrun.WorkspaceID(s.Workspace)
	if err != nil { t.Fatal(err) }
	spec := agentchat.RunSpec{RunID: "run-owner-root", ConversationID: "conversation-1", OwnerWorkspaceID: ownerWorkspaceID, ExecutionWorkspaceID: ownerWorkspaceID, ProviderID: "provider", ModelID: "model", ProviderConfigVersion: "version", ContextSnapshotID: "snapshot", AttemptID: "attempt", IdempotencyKey: "key"}
	outcome, err := s.agentResolveLiveWorkspaceBinding(runCtx, spec, owner, registry)
	if err != nil { t.Fatalf("owner-root live resolve failed: %v", err) }
	if outcome.Executor.ExecutionRoot != s.Workspace {
		t.Fatalf("owner-root executor mismatch: %+v", outcome.Executor)
	}
	state, err := registry.State()
	if err != nil { t.Fatal(err) }
	mapped := false
	for _, record := range state.Projects {
		if record.ProjectID == native.ID && record.IdentityProjectID == string(project.ID) && record.OwnerScopeKey == owner {
			mapped = true
		}
	}
	if !mapped { t.Fatalf("live mapping was not recorded: %+v", state.Projects) }
}

func TestAgentWorkspaceAPIListIsPaginatedAndScoped(t *testing.T) {
	s, session, provider := prepareRunAPIServer(t, true)
	created := invokeAI(t, func(w http.ResponseWriter, r *http.Request) { s.agentRunWorktreeAPI(w, r, "local") }, http.MethodPost, "/api/agent/runs/worktrees", map[string]any{
		"conversation_id": session.ID, "run_id": "task-one", "provider_id": provider.ID,
		"model_id": provider.Models[0].ID, "provider_config_version": agentchat.RunProviderConfigVersion(provider, provider.Models[0]),
		"permission_scope": []string{"files.read", "patch.propose", "patch.execute.approval_required"},
	})
	if created.Code != http.StatusCreated {
		t.Fatalf("worktree creation: %d %s", created.Code, created.Body)
	}
	var result struct {
		WorkspaceID string `json:"workspace_id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	listed := invokeAI(t, s.agentWorkspaceListAPI, http.MethodGet, "/api/agent/runs/workspaces", nil)
	if listed.Code != http.StatusOK {
		t.Fatalf("workspace list: %d %s", listed.Code, listed.Body)
	}
	var page struct {
		Workspaces []struct {
			WorkspaceID string `json:"workspace_id"`
			Path        string `json:"path"`
		} `json:"workspaces"`
		Total   int  `json:"total"`
		HasMore bool `json:"has_more"`
	}
	if err := json.Unmarshal(listed.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if page.Total == 0 {
		t.Fatalf("workspace list returned no records: %s", listed.Body)
	}
	if strings.Contains(listed.Body.String(), s.Workspace) {
		t.Fatalf("workspace list leaked an owner path: %s", listed.Body)
	}
	// A bounded page request is accepted and stays bounded.
	bounded := invokeAI(t, s.agentWorkspaceListAPI, http.MethodGet, "/api/agent/runs/workspaces?limit=1", nil)
	if bounded.Code != http.StatusOK {
		t.Fatalf("bounded workspace list: %d %s", bounded.Code, bounded.Body)
	}
	// An unbounded page size is refused.
	unbounded := invokeAI(t, s.agentWorkspaceListAPI, http.MethodGet, "/api/agent/runs/workspaces?limit=100000", nil)
	if unbounded.Code != http.StatusBadRequest {
		t.Fatalf("oversized page size was accepted: %d %s", unbounded.Code, unbounded.Body)
	}
	// A malformed pagination value is refused.
	malformed := invokeAI(t, s.agentWorkspaceListAPI, http.MethodGet, "/api/agent/runs/workspaces?offset=abc", nil)
	if malformed.Code != http.StatusBadRequest {
		t.Fatalf("malformed offset was accepted: %d %s", malformed.Code, malformed.Body)
	}
	// The item view returns the record without a path.
	item := invokeAI(t, s.agentWorkspaceItemAPI, http.MethodGet, "/api/agent/runs/workspaces/"+result.WorkspaceID, nil)
	if item.Code != http.StatusOK {
		t.Fatalf("workspace inspect: %d %s", item.Code, item.Body)
	}
	if strings.Contains(item.Body.String(), s.Workspace) {
		t.Fatalf("workspace inspect leaked an owner path: %s", item.Body)
	}
	// An unknown workspace is reported as not found.
	missing := invokeAI(t, s.agentWorkspaceItemAPI, http.MethodGet, "/api/agent/runs/workspaces/unknown-workspace", nil)
	if missing.Code != http.StatusNotFound {
		t.Fatalf("unknown workspace was accepted: %d %s", missing.Code, missing.Body)
	}
}

func TestAgentWorkspaceMutationRecordsIntentAndAuditsDecision(t *testing.T) {
	s, session, provider := prepareRunAPIServer(t, true)
	created := invokeAI(t, func(w http.ResponseWriter, r *http.Request) { s.agentRunWorktreeAPI(w, r, "local") }, http.MethodPost, "/api/agent/runs/worktrees", map[string]any{
		"conversation_id": session.ID, "run_id": "task-one", "provider_id": provider.ID,
		"model_id": provider.Models[0].ID, "provider_config_version": agentchat.RunProviderConfigVersion(provider, provider.Models[0]),
		"permission_scope": []string{"files.read", "patch.propose", "patch.execute.approval_required"},
	})
	if created.Code != http.StatusCreated {
		t.Fatalf("worktree creation: %d %s", created.Code, created.Body)
	}
	var result struct {
		WorkspaceID string `json:"workspace_id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	mutated := invokeAI(t, s.agentWorkspaceListAPI, http.MethodPost, "/api/agent/runs/workspaces", map[string]any{
		"intent_id": "intent-archive-1", "workspace_id": result.WorkspaceID,
		"idempotency_key": "key-archive-1", "kind": "archive",
	})
	if mutated.Code != http.StatusCreated {
		t.Fatalf("workspace archive intent: %d %s", mutated.Code, mutated.Body)
	}
	registry, err := s.agentWorkspaceRegistryForOwner("local")
	if err != nil {
		t.Fatal(err)
	}
	state, err := registry.State()
	if err != nil {
		t.Fatal(err)
	}
	recorded := false
	for _, intent := range state.Intents {
		if intent.IntentID == "intent-archive-1" && intent.Kind == "archive" {
			recorded = true
		}
	}
	if !recorded {
		t.Fatalf("workspace intent was not persisted: %+v", state.Intents)
	}
	// The same idempotency key is refused as a repeated request.
	repeated := invokeAI(t, s.agentWorkspaceListAPI, http.MethodPost, "/api/agent/runs/workspaces", map[string]any{
		"intent_id": "intent-archive-2", "workspace_id": result.WorkspaceID,
		"idempotency_key": "key-archive-1", "kind": "archive",
	})
	if repeated.Code != http.StatusConflict {
		t.Fatalf("repeated idempotency key was accepted: %d %s", repeated.Code, repeated.Body)
	}
	// An unsupported kind is refused.
	unsupported := invokeAI(t, s.agentWorkspaceListAPI, http.MethodPost, "/api/agent/runs/workspaces", map[string]any{
		"intent_id": "intent-archive-3", "workspace_id": result.WorkspaceID,
		"idempotency_key": "key-archive-3", "kind": "delete_everything",
	})
	if unsupported.Code != http.StatusBadRequest {
		t.Fatalf("unsupported mutation kind was accepted: %d %s", unsupported.Code, unsupported.Body)
	}
}

func TestAgentWorkspaceMutationAuditsRequestAndDecision(t *testing.T) {
	s := sharedLoginTestServer(t)
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.email", "test@example.invalid"}, {"config", "user.name", "TaskDeck Test"}} {
		cmd := exec.Command("git", append([]string{"-C", s.Workspace}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil { t.Fatalf("git %v: %v %s", args, err, out) }
	}
	if err := os.WriteFile(filepath.Join(s.Workspace, "source.txt"), []byte("source\n"), 0600); err != nil { t.Fatal(err) }
	for _, args := range [][]string{{"add", "."}, {"commit", "-qm", "initial"}} {
		cmd := exec.Command("git", append([]string{"-C", s.Workspace}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil { t.Fatalf("git %v: %v %s", args, err, out) }
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	user, err := s.Identity.UserByUsername(ctx, "alice")
	if err != nil {
		t.Fatal(err)
	}
	project, err := s.Identity.ProjectByKey(ctx, s.Config.SharedProjectID)
	if err != nil {
		t.Fatal(err)
	}
	owner := "user:" + string(user.ID)
	principal := identity.Principal{UserID: user.ID, Username: user.Username, ProjectID: project.ID,
		Permissions: map[string]bool{identity.PermissionSettingsRead: true, identity.PermissionSettingsWrite: true}}
	// The local registry has no owner project yet, so bind one for this owner.
	native, err := patchtool.EnsureProjectIdentity(s.Workspace)
	if err != nil {
		t.Fatal(err)
	}
	registry, err := s.agentWorkspaceRegistryForOwner(owner)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := registry.EnsureIdentityProject(ctx, native.ID, project.ID, owner); err != nil {
		t.Fatal(err)
	}
	post := func(body map[string]any) *httptest.ResponseRecorder {
		t.Helper()
		raw, marshalErr := json.Marshal(body)
		if marshalErr != nil {
			t.Fatal(marshalErr)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/agent/runs/workspaces", bytes.NewReader(raw))
		req = req.WithContext(context.WithValue(req.Context(), sharedPrincipalContextKey{}, principal))
		rec := httptest.NewRecorder()
		s.agentWorkspaceListAPI(rec, req)
		return rec
	}
	denied := post(map[string]any{"intent_id": "intent-audit-1", "workspace_id": "unknown-workspace",
		"idempotency_key": "key-audit-1", "kind": "archive"})
	if denied.Code == http.StatusCreated {
		t.Fatalf("archive of an unknown workspace was accepted: %s", denied.Body)
	}
	events, err := s.Identity.ListAudit(ctx, identity.AuditQuery{ResourceType: "agent_workspace", Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	requested, decision := false, false
	for _, event := range events {
		if event.Action == "agent.workspace.mutate.requested" && event.Result == "attempted" {
			requested = true
		}
		if event.Action == "agent.workspace.mutate" && event.Result == "denied" {
			decision = true
		}
	}
	if !requested {
		t.Fatalf("the mutation attempt was not audited: %+v", events)
	}
	if !decision {
		t.Fatalf("the mutation decision was not audited: %+v", events)
	}
}

func TestAgentWorkspaceMutationRebindsAndPersistsIntent(t *testing.T) {
	s, session, provider := prepareRunAPIServer(t, true)
	created := invokeAI(t, func(w http.ResponseWriter, r *http.Request) { s.agentRunWorktreeAPI(w, r, "local") }, http.MethodPost, "/api/agent/runs/worktrees", map[string]any{
		"conversation_id": session.ID, "run_id": "task-rebind", "provider_id": provider.ID,
		"model_id": provider.Models[0].ID, "provider_config_version": agentchat.RunProviderConfigVersion(provider, provider.Models[0]),
		"permission_scope": []string{"files.read", "patch.propose", "patch.execute.approval_required"},
	})
	if created.Code != http.StatusCreated {
		t.Fatalf("worktree creation: %d %s", created.Code, created.Body)
	}
	var initial struct {
		WorkspaceID string `json:"workspace_id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &initial); err != nil {
		t.Fatal(err)
	}
	registry, err := s.agentWorkspaceRegistryForOwner("local")
	if err != nil {
		t.Fatal(err)
	}
	state, err := registry.State()
	if err != nil {
		t.Fatal(err)
	}
	rebound := invokeAI(t, s.agentWorkspaceListAPI, http.MethodPost, "/api/agent/runs/workspaces", map[string]any{
		"intent_id": "intent-rebind-1", "workspace_id": initial.WorkspaceID,
		"idempotency_key": "key-rebind-1", "kind": "rebind",
		"expected_revision": state.Revision,
		"run_id": "task-rebind-2", "conversation_id": session.ID,
		"provider_id": provider.ID, "model_id": provider.Models[0].ID,
		"provider_config_version": agentchat.RunProviderConfigVersion(provider, provider.Models[0]),
		"permission_scope": []string{"files.read", "patch.propose", "patch.execute.approval_required"},
	})
	if rebound.Code != http.StatusCreated {
		t.Fatalf("workspace rebind: %d %s", rebound.Code, rebound.Body)
	}
	var result struct {
		WorkspaceID string `json:"workspace_id"`
		Revision uint64 `json:"revision"`
	}
	if err := json.Unmarshal(rebound.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.WorkspaceID == "" || result.WorkspaceID == initial.WorkspaceID || result.Revision <= state.Revision {
		t.Fatalf("rebind response did not identify the new generation: %+v", result)
	}
	final, err := registry.State()
	if err != nil {
		t.Fatal(err)
	}
	intentFound, oldRetired, newActive := false, false, false
	for _, intent := range final.Intents {
		if intent.IntentID == "intent-rebind-1" && intent.Kind == "rebind" && intent.WorkspaceID == initial.WorkspaceID {
			intentFound = true
		}
	}
	for _, workspace := range final.Workspaces {
		if workspace.WorkspaceID == initial.WorkspaceID {
			oldRetired = workspace.Tombstoned && workspace.LifecycleStatus == "rebound"
		}
		if workspace.WorkspaceID == result.WorkspaceID {
			newActive = !workspace.Tombstoned && workspace.LifecycleStatus == "active"
		}
	}
	if !intentFound || !oldRetired || !newActive {
		t.Fatalf("atomic rebind result incomplete: intent=%t old_retired=%t new_active=%t", intentFound, oldRetired, newActive)
	}
}

func TestAgentWorkspaceRegistryIsStrictInSharedModeAndLegacyLocally(t *testing.T) {
	local, _, _ := prepareRunAPIServer(t, true)
	localRegistry, err := local.agentWorkspaceRegistryForOwner("local")
	if err != nil {
		t.Fatal(err)
	}
	ownerWorkspaceID, err := agentrun.WorkspaceID(local.agentOwnerWorkspace())
	if err != nil {
		t.Fatal(err)
	}
	// Local single-root mode keeps the legacy owner-root resolution.
	localBinding, err := localRegistry.ResolveRun(context.Background(), agentchat.RunSpec{
		RunID: "run-local", ConversationID: "conversation-local", OwnerWorkspaceID: ownerWorkspaceID,
		ExecutionWorkspaceID: ownerWorkspaceID, ProviderID: "provider", ModelID: "model",
		ProviderConfigVersion: "version", ContextSnapshotID: "snapshot", AttemptID: "attempt", IdempotencyKey: "key",
	})
	if err != nil {
		t.Fatalf("legacy owner-root resolution was refused: %v", err)
	}
	if localBinding.WorktreePath != local.agentOwnerWorkspace() {
		t.Fatalf("legacy owner-root resolution used another path: %+v", localBinding)
	}
	// A shared server registry must never fall back to the owner root.
	shared := sharedLoginTestServer(t)
	sharedRegistry, err := shared.agentWorkspaceRegistryForOwner("user:alice")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sharedRegistry.ResolveRun(context.Background(), agentchat.RunSpec{
		RunID: "run-shared", ConversationID: "conversation-shared", OwnerWorkspaceID: ownerWorkspaceID,
		ExecutionWorkspaceID: ownerWorkspaceID, ProviderID: "provider", ModelID: "model",
		ProviderConfigVersion: "version", ContextSnapshotID: "snapshot", AttemptID: "attempt", IdempotencyKey: "key",
	}); err == nil {
		t.Fatal("shared registry fell back to the owner root")
	}
}
