package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/agentrun"
	"bletonfc/vscode_tasks_menu/internal/identity"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

const maxAgentRunRequestBytes = 1 << 20

type ownerBoundRunExecutor struct {
	server *Server
	owner string
	base  agentrun.Executor
}

func (e ownerBoundRunExecutor) Execute(ctx context.Context, spec agentchat.RunSpec, history []agentchat.HistoryItem, sink agentchat.EventSink) error {
	if e.server != nil && e.server.Config.SharedServerEnabled {
		var err error
		ctx, err = e.server.agentRunExecutionContext(ctx, e.owner)
		if err != nil {
			return err
		}
		registry, err := e.server.agentWorkspaceRegistryForOwner(e.owner)
		if err != nil {
			return err
		}
		if _, err := e.server.agentResolveLiveWorkspaceBinding(ctx, spec, e.owner, registry); err != nil {
			return err
		}
	}
	return e.base.Execute(agentrun.WithPrincipalOwner(ctx, e.owner), spec, history, sink)
}

func (e ownerBoundRunExecutor) Cancel(ctx context.Context, spec agentchat.RunSpec) error {
	return e.base.Cancel(agentrun.WithPrincipalOwner(ctx, e.owner), spec)
}

var safeAgentRunID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)

func (s *Server) agentRunJournalDir(owner string) (string, error) {
    if s.Config.SharedServerEnabled{
        if id,ok:=strings.CutPrefix(owner,"user:");!ok||strings.TrimSpace(id)==""{return "",errors.New("authenticated run owner required")}
    }
	ownerWorkspace := s.agentOwnerWorkspace()
	privatePath, err := aiPrivatePath(ownerWorkspace)
	if err != nil {
		return "", err
	}
	scope, err := s.agentProviderProjectScope()
	if err != nil { return "",err }
	ownerHash := scope + "-" + aiOwnerHash(owner)
	return filepath.Join(filepath.Dir(privatePath), "agent-runs-"+ownerHash), nil
}

func (s *Server) agentRunManagerKey(owner string)(string,error){
	if !s.Config.SharedServerEnabled{return owner,nil}
    if id,ok:=strings.CutPrefix(owner,"user:");!ok||strings.TrimSpace(id)==""{return "",errors.New("authenticated run owner required")}
	scope,err:=s.agentProviderProjectScope();if err!=nil{return "",err}
	return scope+":"+owner,nil
}

func (s *Server) agentRunManager(owner string) (*agentrun.Manager, error) {
	key, err := s.agentRunManagerKey(owner);if err!=nil{return nil,err}
	s.agentRunManagersMu.Lock()
	defer s.agentRunManagersMu.Unlock()
	if s.agentRunManagers == nil {
		s.agentRunManagers = map[string]*agentrun.Manager{}
	}
	if manager := s.agentRunManagers[key]; manager != nil {
		return manager, nil
	}
	runDir, err := s.agentRunJournalDir(owner)
	if err != nil {
		return nil, err
	}
	executor := s.AgentRunExecutor
	if executor == nil {
		executor, err = s.NewAgentRunProviderExecutor(owner)
		if err != nil {
			return nil, err
		}
	} else {
		executor = ownerBoundRunExecutor{server:s,owner: owner, base: executor}
	}
	newManager:=agentrun.NewManager
 if s.Config.SharedServerEnabled{newManager=agentrun.NewManagerWithRequiredAdmission}
 manager, err := newManager(runDir, agentrun.MaxConcurrentRuns, executor)
	if err != nil {
		return nil, err
	}
	s.agentRunManagers[key] = manager
	return manager, nil
}

func aiOwnerHash(owner string) string {
	sum := sha256.Sum256([]byte(owner))
	return hex.EncodeToString(sum[:12])
}

func (s *Server) agentRunAPI(w http.ResponseWriter, r *http.Request) {
	s.agentRunAPIWithCreationPolicy(w,r,false)
}

// The public route always supplies false while Unified creation is suspended.
// The underlying admission contract remains independently regression-testable;
// this parameter is never read from an HTTP request, config or model output.
func (s *Server) agentRunAPIWithCreationPolicy(w http.ResponseWriter,r *http.Request,creationEnabled bool) {
	owner := aiPlanOwner(r)
	if !s.requireSharedActionPermission(w, r, identity.PermissionSettingsRead, "agent.run", "agent_runs") {
		return
	}
	if r.Method == http.MethodPost && !creationEnabled {
		http.Error(w, "Agent Run creation is temporarily disabled.\nUse Legacy Agent Chat.", http.StatusConflict)
		return
	}
	manager, err := s.agentRunManager(owner)
	if err != nil {
		http.Error(w, "Agent Run Manager unavailable", http.StatusServiceUnavailable)
		return
	}
	if r.Method == http.MethodGet {
		w.Header().Set("Cache-Control", "no-store")
		records:=manager.List()
		previews:=map[string]any{}
		for _,record:=range records{
			if string(record.Status)!="running"{continue}
			if v:=uceRunPreviewViews(s.agentRuntimeNamespace(s.agentOwnerWorkspace()),owner,record.Spec.RunID);len(v)>0{previews[record.Spec.RunID]=v}
		}
		databaseEnabled := agentRunDatabaseToolsEnabled && owner == "local" && !s.Config.SharedServerEnabled && s.DBAdapters != nil
		writeJSON(w, http.StatusOK, map[string]any{"runs": records, "max_concurrent": agentrun.MaxConcurrentRuns,"uce_previews":previews,"database_tools_enabled":databaseEnabled,"database_review_bindings":agentRunDBReviewBindings(records,databaseEnabled)})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxAgentRunRequestBytes)
	var request struct {
		Spec            agentchat.RunSpec `json:"spec"`
		ConfirmExternal bool              `json:"confirm_external"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&request); err != nil {
		http.Error(w, "invalid Agent Run request", 400)
		return
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		http.Error(w, "exactly one Agent Run object required", 400)
		return
	}
	if !request.ConfirmExternal {
		http.Error(w, "external provider consent required", http.StatusForbidden)
		return
	}
	if err := request.Spec.Validate(); err != nil {
		http.Error(w, "invalid immutable run binding", 400)
		return
	}
	ownerWorkspaceID, err := agentrun.WorkspaceID(s.agentOwnerWorkspace())
	if err != nil || request.Spec.OwnerWorkspaceID != ownerWorkspaceID {
		http.Error(w, "run owner workspace mismatch", 403)
		return
	}
	store, err := s.agentChatStore()
	if err != nil {
		http.Error(w, "Agent conversation store unavailable", 500)
		return
	}
	session, err := store.Get(request.Spec.ConversationID, owner)
	if err != nil {
		http.Error(w, "conversation not found for owner workspace", 404)
		return
	}
	project, err := patchtool.ReadProjectIdentity(s.agentOwnerWorkspace())
	if err != nil || project.ID != session.ProjectID {
		http.Error(w, "conversation project identity mismatch", 409)
		return
	}
	providerStore, err := s.agentChatProviders()
	if err != nil {
		http.Error(w, "owner provider registry unavailable", 503)
		return
	}
	provider, err := providerStore.Get(owner, request.Spec.ProviderID)
	if err != nil {
		http.Error(w, "provider is not configured in owner workspace", 400)
		return
	}
	model, ok := provider.FindModel(request.Spec.ModelID)
	if !ok {
		http.Error(w, "model is not configured for provider", 400)
		return
	}
	if agentchat.RunProviderConfigVersion(provider, model) != request.Spec.ProviderConfigVersion {
		http.Error(w, "provider configuration changed since run creation", 409)
		return
	}
	if request.Spec.ExecutionWorkspaceID != ownerWorkspaceID {
		registry, err := s.agentWorkspaceRegistryForOwner(owner)
		if err != nil {
			http.Error(w, "workspace registry unavailable", 500)
			return
		}
		binding, err := registry.Resolve(r.Context(), request.Spec.ExecutionWorkspaceID, request.Spec.ConversationID, request.Spec.RunID, project.ID)
		if err != nil || binding.ProviderConfigurationReference != request.Spec.ProviderID+"@"+request.Spec.ProviderConfigVersion {
			http.Error(w, "execution workspace is not authorized for this provider-bound run", 403)
			return
		}
	}
	snapshots, err := s.agentContextSnapshotStore(owner)
	if err != nil {
		http.Error(w, "context snapshot store unavailable", 500)
		return
	}
	snapshot, err := snapshots.Get(request.Spec.ContextSnapshotID, ownerWorkspaceID, request.Spec.ConversationID, session.ProjectID)
	if err != nil {
		http.Error(w, "context snapshot is missing, changed, or belongs to another conversation", 409)
		return
	}
	if request.Spec.CredentialFingerprint != "" || snapshot.Policy != nil && snapshot.Policy.RunBinding != nil {
		if err := verifyAgentRunSnapshotBinding(request.Spec, snapshot); err != nil {
			http.Error(w, "run binding does not match its immutable context snapshot", 409)
			return
		}
	}
	history := append([]agentchat.HistoryItem(nil), snapshot.History...)
	admission,err:=s.agentRunRequestAdmission(r.Context(),owner);if err!=nil{http.Error(w,"fresh authenticated run admission required",403);return}
 record, err := manager.SubmitWithAdmission(request.Spec, history,admission)
	if err != nil {
		http.Error(w, "Agent Run was not admitted: "+err.Error(), 409)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusAccepted, map[string]any{"run": record, "execution_enabled": true})
}

func (s *Server) agentWorkspaceRegistryForOwner(owner string) (*agentrun.WorkspaceRegistry, error) {
	ownerWorkspace := s.agentOwnerWorkspace()
	privatePath, err := aiPrivatePath(ownerWorkspace)
	if err != nil {
		return nil, err
	}
	scope,err:=s.agentProviderProjectScope();if err!=nil{return nil,err}
	path := filepath.Join(filepath.Dir(privatePath), "agent-workspaces-"+scope+"-"+aiOwnerHash(owner)+".json")
	if s.Config.SharedServerEnabled {
		// A shared multi-source registry never falls back to the owner root,
		// so a missing execution workspace is refused instead of silently
		// resolving to the primary workspace.
		return agentrun.NewStrictWorkspaceRegistry(path, ownerWorkspace)
	}
	return agentrun.NewWorkspaceRegistry(path, ownerWorkspace)
}

func (s *Server) agentRunItemAPI(w http.ResponseWriter, r *http.Request) {
	owner := aiPlanOwner(r)
	path := strings.TrimPrefix(r.URL.Path, "/api/agent/runs/")
	if path == "worktrees" {
		s.agentRunWorktreeAPI(w, r, owner)
		return
	}
	if path == "canonical-remotes" {
		s.agentCanonicalRemoteAPI(w, r)
		return
	}
	if path == "workspaces" {
		s.agentWorkspaceListAPI(w, r)
		return
	}
	if strings.HasPrefix(path, "workspaces/") {
		r.URL.Path = "/api/agent/workspaces/" + strings.TrimPrefix(path, "workspaces/")
		s.agentWorkspaceItemAPI(w, r)
		return
	}
	segments := strings.Split(path, "/")
	if len(segments) == 0 || !safeAgentRunID.MatchString(segments[0]) {
		http.Error(w, "invalid run ID", 400)
		return
	}
	if len(segments) == 4 && segments[1] == "tools" {
		if segments[2] == "" {
			http.Error(w, "invalid tool call ID", 400)
			return
		}
		switch segments[3] {
		case "command-request","command-request-cancel":
			s.agentRunCommandRequestAPI(w,r,owner,segments[0],segments[2],segments[3]=="command-request-cancel");return
		case "database-permission":
			s.agentRunDatabasePermissionAPI(w, r, owner, segments[0], segments[2], agentRunDatabaseToolsEnabled)
			return
		case "decision":
			s.agentRunToolDecisionAPI(w, r, owner, segments[0], segments[2])
			return
		case "continue":
			s.agentRunToolContinueAPI(w, r, owner, segments[0])
			return
		}
	}
	if !s.requireSharedActionPermission(w, r, identity.PermissionSettingsRead, "agent.run.inspect", segments[0]) {
		return
	}
	manager, err := s.agentRunManager(owner)
	if err != nil {
		http.Error(w, "Agent Run Manager unavailable", 503)
		return
	}
	if len(segments) == 2 && segments[1] == "integration-report" && r.Method == http.MethodGet {
		record, ok := manager.Get(segments[0])
		if !ok {
			http.Error(w, "Agent Run not found", 404)
			return
		}
		registry, err := s.agentWorkspaceRegistryForOwner(owner)
		if err != nil {
			http.Error(w, "workspace registry unavailable", 500)
			return
		}
		report, err := registry.IntegrationReport(r.Context(), record.Spec)
		if err != nil {
			http.Error(w, "worktree integration report unavailable", 409)
			return
		}
		report.DiffPreview = scrubAIContext(report.DiffPreview, 64<<10)
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, 200, map[string]any{"report": report})
		return
	}
	if len(segments) == 1 && r.Method == http.MethodGet {
		record, ok := manager.Get(segments[0])
		if !ok {
			http.Error(w, "Agent Run not found", 404)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, 200, map[string]any{"run": record})
		return
	}
	if len(segments) != 2 || r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	switch segments[1] {
	case "stop":
		if current,ok:=manager.Get(segments[0]);ok{s.cerStandingClear(owner,current.Spec.ConversationID)}
		if err := manager.Stop(r.Context(), segments[0]); err != nil {
			http.Error(w, "cannot stop Agent Run", 409)
			return
		}
	case "retry", "resume":
		if !s.requireSharedActionPermission(w, r, identity.PermissionSettingsWrite, "agent.run.retry", segments[0]) {
			return
		}
		admission,admissionErr:=s.agentRunRequestAdmission(r.Context(),owner);if admissionErr!=nil{http.Error(w,"fresh authenticated run admission required",403);return}
 var record agentrun.Record
		if segments[1] == "retry" {
			record, err = manager.RetryWithAdmission(segments[0],admission)
		} else {
			current, ok := manager.Get(segments[0])
			if !ok {
				http.Error(w, "Agent Run not found", 404)
				return
			}
			if current.Status == agentrun.Queued {
				record, err = manager.ResumeQueuedWithAdmission(segments[0],admission)
			} else {
				r.Body = http.MaxBytesReader(w, r.Body, 2048)
				var confirmation struct {
					ConfirmNoSideEffect bool `json:"confirm_no_side_effect"`
				}
				dec := json.NewDecoder(r.Body)
				dec.DisallowUnknownFields()
				if dec.Decode(&confirmation) != nil {
					http.Error(w, "explicit resume confirmation required", 400)
					return
				}
				var extra any
				if !errors.Is(dec.Decode(&extra), io.EOF) {
					http.Error(w, "exactly one resume object required", 400)
					return
				}
				record, err = manager.ResumeAfterReviewWithAdmission(segments[0], confirmation.ConfirmNoSideEffect,admission)
			}
		}
		if err != nil {
			http.Error(w, "run cannot be retried/resumed safely", 409)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusAccepted, map[string]any{"run": record})
		return
	default:
		http.Error(w, "unknown Agent Run action", 404)
		return
	}
	if record, ok := manager.Get(segments[0]); ok {
		writeJSON(w, 200, map[string]any{"run": record})
		return
	}
	http.Error(w, "Agent Run not found", 404)
}

func (s *Server) agentRunWorktreeAPI(w http.ResponseWriter, r *http.Request, owner string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	if !s.requireSharedActionPermission(w, r, identity.PermissionSettingsRead, "agent.run.worktree.create", "agent_worktrees") {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var request struct {
		ConversationID        string   `json:"conversation_id"`
		RunID                 string   `json:"run_id"`
		ProviderID            string   `json:"provider_id"`
		ModelID               string   `json:"model_id"`
		ProviderConfigVersion string   `json:"provider_config_version"`
		PermissionScope       []string `json:"permission_scope"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&request); err != nil {
		http.Error(w, "invalid worktree request", 400)
		return
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		http.Error(w, "exactly one worktree object required", 400)
		return
	}
	if !safeAgentRunID.MatchString(request.RunID) || request.ConversationID == "" || request.ProviderID == "" || request.ModelID == "" || request.ProviderConfigVersion == "" || len(request.PermissionScope) == 0 || len(request.PermissionScope) > 4 {
		http.Error(w, "worktree binding is incomplete", 400)
		return
	}
	allowedScope := map[string]bool{"files.read": true, "patch.propose": true, "patch.execute.approval_required": true, "collection.execute.approval_required": true, "command.execute.review_required": true}
	seenScope := map[string]bool{}
	for _, permission := range request.PermissionScope {
		if !allowedScope[permission] || seenScope[permission] {
			http.Error(w, "worktree permission scope is unsupported", 400)
			return
		}
		seenScope[permission] = true
	}
	for _, required := range []string{"files.read", "patch.propose", "patch.execute.approval_required"} {
		if !seenScope[required] {
			http.Error(w, "worktree permission scope omits a required run permission", 400)
			return
		}
	}
	store, err := s.agentChatStore()
	if err != nil {
		http.Error(w, "Agent conversation store unavailable", 500)
		return
	}
	session, err := store.Get(request.ConversationID, owner)
	if err != nil {
		http.Error(w, "conversation not found for owner", 404)
		return
	}
	providers, err := s.agentChatProviders()
	if err != nil {
		http.Error(w, "owner provider registry unavailable", 503)
		return
	}
	provider, err := providers.Get(owner, request.ProviderID)
	if err != nil {
		http.Error(w, "provider is not configured in owner workspace", 400)
		return
	}
	model, ok := provider.FindModel(request.ModelID)
	if !ok || agentchat.RunProviderConfigVersion(provider, model) != request.ProviderConfigVersion {
		http.Error(w, "provider model/config version is unavailable", 409)
		return
	}
	ownerWorkspace := s.agentOwnerWorkspace()
	privatePath, err := aiPrivatePath(ownerWorkspace)
	if err != nil {
		http.Error(w, "private state directory unavailable", 500)
		return
	}
	scope,err:=s.agentProviderProjectScope();if err!=nil{http.Error(w,"project scope unavailable",503);return}
	worktreeRoot := filepath.Join(filepath.Dir(privatePath), "agent-worktrees-"+scope+"-"+aiOwnerHash(owner))
	if err := os.MkdirAll(worktreeRoot, 0700); err != nil {
		http.Error(w, "worktree storage unavailable", 500)
		return
	}
	registry, err := s.agentWorkspaceRegistryForOwner(owner)
	if err != nil {
		http.Error(w, "workspace registry unavailable", 500)
		return
	}
	project, err := patchtool.ReadProjectIdentity(ownerWorkspace)
	if err != nil || project.ID != session.ProjectID {
		http.Error(w, "owner project identity unavailable", 409)
		return
	}
	target := filepath.Join(worktreeRoot, request.RunID)
	// The create intent is persisted with the binding row in one write, so a
	// recorded create intent always matches a registered worktree.
	createIntent := agentrun.IntentRecord{
		IntentID: request.RunID, WorkspaceID: "", IdempotencyKey: request.RunID,
		Kind: "create", State: "recorded",
	}
	binding, err := registry.CreateDetached(r.Context(), target, project.ID, request.ConversationID, request.RunID, request.ProviderID+"@"+request.ProviderConfigVersion, request.PermissionScope, createIntent)
	if err == nil && s.Config.SharedServerEnabled {
		principal, ok := PrincipalFromContext(r.Context())
		if !ok || owner != agentrun.OwnerScopeForPrincipal(principal) {
			err = errors.New("authenticated worktree owner mismatch")
		} else {
			_, err = registry.BindIdentityProject(project.ID, principal.ProjectID, owner)
		}
	}
	if err != nil {
		http.Error(w, "cannot create authorized detached worktree", 409)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, map[string]any{"workspace_id": binding.ExecutionWorkspaceID, "run_id": binding.RunID, "base_head": binding.BaseHEAD, "lifecycle_status": binding.LifecycleStatus})
}


func (s *Server) agentWorkspacePendingIntents(registry *agentrun.WorkspaceRegistry, owner string) ([]agentrun.IntentRecord, error) {
	if registry == nil {
		return nil, errors.New("workspace registry unavailable")
	}
	state, err := registry.State()
	if err != nil {
		return nil, err
	}
	pending := make([]agentrun.IntentRecord, 0, len(state.Intents))
	for _, intent := range state.Intents {
		if intent.Tombstoned || intent.State != "recorded" {
			continue
		}
		if _, inspectErr := registry.InspectWorkspace(intent.WorkspaceID, owner); inspectErr != nil {
			continue
		}
		pending = append(pending, intent)
	}
	return pending, nil
}

// agentWorkspaceListAPI serves the bounded, scope-filtered workspace listing
// and records the workspace create, rebind or archive intents. The owner scope
// comes from the authenticated request context, never from a query parameter
// or a request body, so a caller cannot widen the scope it may see.
func (s *Server) agentWorkspaceListAPI(w http.ResponseWriter, r *http.Request) {
	owner := aiPlanOwner(r)
	if r.Method == http.MethodPost {
		s.agentWorkspaceMutationAPI(w, r, owner)
		return
	}
	if !s.requireSharedActionPermission(w, r, identity.PermissionSettingsRead, "agent.workspace.list", "agent_workspaces") {
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", 405)
		return
	}
	registry, err := s.agentWorkspaceRegistryForOwner(owner)
	if err != nil {
		http.Error(w, "workspace registry unavailable", 503)
		return
	}
	request := agentrun.WorkspaceListRequest{}
	if raw := r.URL.Query().Get("offset"); raw != "" {
		offset, parseErr := strconv.Atoi(raw)
		if parseErr != nil {
			http.Error(w, "invalid workspace list offset", 400)
			return
		}
		request.Offset = offset
	}
	if raw := r.URL.Query().Get("limit"); raw != "" {
		limit, parseErr := strconv.Atoi(raw)
		if parseErr != nil {
			http.Error(w, "invalid workspace list limit", 400)
			return
		}
		request.Limit = limit
	}
	page, err := registry.ListWorkspaces(request, owner)
	if err != nil {
		http.Error(w, "invalid workspace list request", 400)
		return
	}
	pending, pendingErr := s.agentWorkspacePendingIntents(registry, owner)
	if pendingErr != nil {
		http.Error(w, "workspace registry unavailable", 503)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"workspaces": page.Workspaces, "offset": page.Offset, "limit": page.Limit, "total": page.Total, "has_more": page.HasMore, "revision": page.Revision, "pending_intents": pending})
}

// agentWorkspaceItemAPI serves one workspace record in the client-safe view
// and reconciles it against the current registry state. A record outside the
// caller's scope is reported as unknown so the caller cannot probe for
// another owner's workspace identifiers.
func (s *Server) agentWorkspaceItemAPI(w http.ResponseWriter, r *http.Request) {
	owner := aiPlanOwner(r)
	id := strings.TrimPrefix(r.URL.Path, "/api/agent/workspaces/")
	id = strings.TrimPrefix(id, "/api/agent/runs/workspaces/")
	if id == "" || strings.Contains(id, "/") {
		http.Error(w, "invalid workspace ID", 400)
		return
	}
	if r.Method == http.MethodPost {
		s.agentWorkspaceReconcileAPI(w, r, owner, id)
		return
	}
	if !s.requireSharedActionPermission(w, r, identity.PermissionSettingsRead, "agent.workspace.inspect", id) {
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", 405)
		return
	}
	registry, err := s.agentWorkspaceRegistryForOwner(owner)
	if err != nil {
		http.Error(w, "workspace registry unavailable", 503)
		return
	}
	view, err := registry.InspectWorkspace(id, owner)
	if err != nil {
		http.Error(w, "workspace not found", 404)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"workspace": view})
}

// agentWorkspaceReconcileAPI re-reads the registry and reports whether one
// workspace record is still consistent with its repository and project. A
// drifted record is reported, never silently repaired.
func (s *Server) agentWorkspaceReconcileAPI(w http.ResponseWriter, r *http.Request, owner, workspaceID string) {
	if !s.requireSharedActionPermission(w, r, identity.PermissionSettingsRead, "agent.workspace.reconcile", workspaceID) {
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	registry, err := s.agentWorkspaceRegistryForOwner(owner)
	if err != nil {
		http.Error(w, "workspace registry unavailable", 503)
		return
	}
	state, err := registry.State()
	if err != nil {
		http.Error(w, "workspace registry unavailable", 503)
		return
	}
	view, err := registry.InspectWorkspace(workspaceID, owner)
	if err != nil {
		s.auditSharedResult(r, "agent.workspace.reconcile", "agent_workspace", workspaceID, "denied", map[string]any{"reason": "unknown_workspace"})
		http.Error(w, "workspace not found", 404)
		return
	}
	repositoryFound := false
	for _, repository := range state.Repositories {
		if repository.RepositoryID == view.RepositoryID && !repository.Tombstoned {
			repositoryFound = true
			break
		}
	}
	if !repositoryFound {
		s.auditSharedResult(r, "agent.workspace.reconcile", "agent_workspace", workspaceID, "denied", map[string]any{"reason": "repository_missing"})
		http.Error(w, "workspace record is inconsistent with its repository", 409)
		return
	}
	s.auditSharedResult(r, "agent.workspace.reconcile", "agent_workspace", workspaceID, "success", map[string]any{"lifecycle_status": view.LifecycleStatus, "revision": view.Revision})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"workspace": view, "registry_revision": state.Revision})
}

// agentWorkspaceMutationAPI records a workspace create, rebind or archive
// intent through the versioned registry path. The request is audited before
// the mutation and the decision is audited after it, so a denied or failed
// mutation still leaves an auditable trail.
func (s *Server) agentWorkspaceMutationAPI(w http.ResponseWriter, r *http.Request, owner string) {
	// Record the authenticated request attempt before permission or payload
	// decisions; a denied mutation must not disappear from the audit trail.
	s.auditSharedResult(r, "agent.workspace.mutate.requested", "agent_workspace", "", "attempted", map[string]any{"owner_scope": owner})
	if !s.requireSharedActionPermission(w, r, identity.PermissionSettingsWrite, "agent.workspace.mutate", "agent_workspaces") {
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", 405)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var request struct {
		IntentID         string   `json:"intent_id"`
		WorkspaceID      string   `json:"workspace_id"`
		IdempotencyKey   string   `json:"idempotency_key"`
		Kind             string   `json:"kind"`
		ExpectedRevision uint64   `json:"expected_revision"`
		RunID            string   `json:"run_id"`
		ConversationID   string   `json:"conversation_id"`
		ProviderID       string   `json:"provider_id"`
		ModelID          string   `json:"model_id"`
		ProviderVersion  string   `json:"provider_config_version"`
		PermissionScope  []string `json:"permission_scope"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&request); err != nil {
		http.Error(w, "invalid workspace mutation", 400)
		return
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		http.Error(w, "exactly one workspace mutation object required", 400)
		return
	}
	switch request.Kind {
	case "rebind", "archive":
	default:
		http.Error(w, "unsupported workspace mutation kind", 400)
		return
	}
	if request.IntentID == "" || request.IdempotencyKey == "" || len(request.IntentID) > 64 || len(request.IdempotencyKey) > 64 {
		http.Error(w, "workspace mutation identifiers are incomplete", 400)
		return
	}
	registry, err := s.agentWorkspaceRegistryForOwner(owner)
	if err != nil {
		http.Error(w, "workspace registry unavailable", 503)
		return
	}
	s.auditSharedResult(r, "agent.workspace.mutate.requested", "agent_workspace", request.IntentID, "attempted", map[string]any{"kind": request.Kind, "workspace_id": request.WorkspaceID})
	state, err := registry.State()
	if err != nil {
		s.auditSharedResult(r, "agent.workspace.mutate", "agent_workspace", request.IntentID, "denied", map[string]any{"reason": "registry_unavailable"})
		http.Error(w, "workspace registry unavailable", 503)
		return
	}
	if request.ExpectedRevision != 0 && request.ExpectedRevision != state.Revision {
		s.auditSharedResult(r, "agent.workspace.mutate", "agent_workspace", request.IntentID, "denied", map[string]any{"reason": "revision_mismatch"})
		http.Error(w, "workspace registry revision changed", 409)
		return
	}
	var updated agentrun.RegistryState
	workspaceID := request.WorkspaceID
	if workspaceID == "" {
		workspaceID = request.IntentID
	}
	if request.Kind == "archive" {
		updated, err = registry.ArchiveWorkspace(state.Revision, workspaceID, agentrun.IntentRecord{
			IntentID: request.IntentID, WorkspaceID: workspaceID,
			IdempotencyKey: request.IdempotencyKey, Kind: "archive", State: "recorded",
		})
		if err != nil {
			s.auditSharedResult(r, "agent.workspace.mutate", "agent_workspace", request.IntentID, "denied", map[string]any{"reason": "archive_rejected"})
			http.Error(w, "workspace archive rejected", 409)
			return
		}
	}
	if request.Kind == "rebind" {
		// A rebind re-points the workspace at a new detached worktree of the
		// same owner repository. The provider and model come from the
		// authenticated owner registry, never from the request body.
		if request.RunID == "" || request.ConversationID == "" || request.ProviderID == "" || request.ModelID == "" || request.ProviderVersion == "" || len(request.PermissionScope) == 0 {
			s.auditSharedResult(r, "agent.workspace.mutate", "agent_workspace", request.IntentID, "denied", map[string]any{"reason": "rebind_binding_incomplete"})
			http.Error(w, "workspace rebind binding is incomplete", 400)
			return
		}
		// The workspace being rebound must belong to this owner scope.
		if _, targetErr := registry.RebindTarget(workspaceID, owner); targetErr != nil {
			s.auditSharedResult(r, "agent.workspace.mutate", "agent_workspace", request.IntentID, "denied", map[string]any{"reason": "workspace_not_owned"})
			http.Error(w, "workspace not found for owner", 404)
			return
		}
		store, storeErr := s.agentChatStore()
		if storeErr != nil {
			http.Error(w, "Agent conversation store unavailable", 500)
			return
		}
		session, sessionErr := store.Get(request.ConversationID, owner)
		if sessionErr != nil {
			s.auditSharedResult(r, "agent.workspace.mutate", "agent_workspace", request.IntentID, "denied", map[string]any{"reason": "conversation_not_owned"})
			http.Error(w, "conversation not found for owner", 404)
			return
		}
		providers, providersErr := s.agentChatProviders()
		if providersErr != nil {
			http.Error(w, "owner provider registry unavailable", 503)
			return
		}
		provider, providerErr := providers.Get(owner, request.ProviderID)
		if providerErr != nil {
			s.auditSharedResult(r, "agent.workspace.mutate", "agent_workspace", request.IntentID, "denied", map[string]any{"reason": "provider_not_configured"})
			http.Error(w, "provider is not configured in owner workspace", 400)
			return
		}
		model, modelOk := provider.FindModel(request.ModelID)
		if !modelOk || agentchat.RunProviderConfigVersion(provider, model) != request.ProviderVersion {
			s.auditSharedResult(r, "agent.workspace.mutate", "agent_workspace", request.IntentID, "denied", map[string]any{"reason": "provider_model_unavailable"})
			http.Error(w, "provider model/config version is unavailable", 409)
			return
		}
		ownerWorkspace := s.agentOwnerWorkspace()
		privatePath, privateErr := aiPrivatePath(ownerWorkspace)
		if privateErr != nil {
			http.Error(w, "private state directory unavailable", 500)
			return
		}
		scope, scopeErr := s.agentProviderProjectScope()
		if scopeErr != nil {
			http.Error(w, "project scope unavailable", 503)
			return
		}
		worktreeRoot := filepath.Join(filepath.Dir(privatePath), "agent-worktrees-"+scope+"-"+aiOwnerHash(owner))
		if err := os.MkdirAll(worktreeRoot, 0700); err != nil {
			http.Error(w, "worktree storage unavailable", 500)
			return
		}
		project, projectErr := patchtool.ReadProjectIdentity(ownerWorkspace)
		if projectErr != nil || project.ID != session.ProjectID {
			s.auditSharedResult(r, "agent.workspace.mutate", "agent_workspace", request.IntentID, "denied", map[string]any{"reason": "owner_project_identity_unavailable"})
			http.Error(w, "owner project identity unavailable", 409)
			return
		}
		target := filepath.Join(worktreeRoot, request.RunID+"-rebind-"+request.IntentID)
		// The intent is persisted in the same compare-and-swap mutation as the
		// binding change, so a rejected rebind never leaves a recorded intent.
		rebindIntent := agentrun.IntentRecord{
			IntentID: request.IntentID, WorkspaceID: workspaceID,
			IdempotencyKey: request.IdempotencyKey, Kind: request.Kind, State: "recorded",
		}
		rebound, rebindState, rebindErr := registry.RebindDetached(r.Context(), state.Revision, workspaceID, target, project.ID, request.ConversationID, request.RunID, request.ProviderID+"@"+request.ProviderVersion, request.PermissionScope, rebindIntent)
		if rebindErr != nil {
			s.auditSharedResult(r, "agent.workspace.mutate", "agent_workspace", request.IntentID, "denied", map[string]any{"reason": "rebind_rejected"})
			http.Error(w, "workspace rebind rejected", 409)
			return
		}
		updated = rebindState
		workspaceID = rebound.ExecutionWorkspaceID
	}
	s.auditSharedResult(r, "agent.workspace.mutate", "agent_workspace", request.IntentID, "success", map[string]any{"kind": request.Kind, "workspace_id": workspaceID, "revision": updated.Revision})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, map[string]any{"intent_id": request.IntentID, "workspace_id": workspaceID, "kind": request.Kind, "revision": updated.Revision})
}
