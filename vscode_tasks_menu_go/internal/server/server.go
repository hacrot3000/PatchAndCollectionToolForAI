package server

import (
	"context"
	cryptorand "crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/agentengine/taskdeckbridge"
	"bletonfc/vscode_tasks_menu/internal/agentrun"
	"bletonfc/vscode_tasks_menu/internal/approval"
	"bletonfc/vscode_tasks_menu/internal/config"
	"bletonfc/vscode_tasks_menu/internal/dbadapter"
	"bletonfc/vscode_tasks_menu/internal/dbprofile"
	"bletonfc/vscode_tasks_menu/internal/dbsession"
	"bletonfc/vscode_tasks_menu/internal/filetransferprofile"
	"bletonfc/vscode_tasks_menu/internal/identity"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
	"bletonfc/vscode_tasks_menu/internal/secretstore"
	"bletonfc/vscode_tasks_menu/internal/session"
	"bletonfc/vscode_tasks_menu/internal/sshprofile"
	"bletonfc/vscode_tasks_menu/internal/sshtunnel"
	"bletonfc/vscode_tasks_menu/internal/tasks"
	"github.com/coder/websocket"
)

type Server struct {
	// External agents are opt-in through trusted startup composition. Nil keeps Native unchanged.
	ExternalAgentAPI *taskdeckbridge.API
	ExternalAgentStartup ExternalAgentStartup
	agentRunMu             sync.Mutex
	agentRunCtx            context.Context
	agentRunCancel         context.CancelFunc
	AgentChatCall          func(context.Context, agentchat.ProviderConfig, string, []byte) (agentchat.ResponsesResult, error) // optional test adapter; nil = production HTTPS
	AgentCollectionCall    func(string, patchtool.ProjectIdentity, []byte) string // optional TEST adapter only; production always uses native Patch Tool COLLECT
	AgentChatPack          func(string, string) (patchtool.AIPackResult, error)                                               // optional test builder; nil = current AI Pack
	AgentRunExecutor       agentrun.Executor
	agentRunManagersMu     sync.Mutex
	agentRunManagers       map[string]*agentrun.Manager
	agentDebugMu           sync.Mutex
	agentDebug             *agentDebugStore
	Workspace              string
	OwnerWorkspace         string
	Config                 config.Config
	Log                    *log.Logger
	Sessions               session.Service
	Identity               identity.Store
	InternalControlToken   string
	SSHProfiles            *sshprofile.Store
	FileTransferProfiles   *filetransferprofile.Store
	DBProfiles             *dbprofile.Store
	DBAdapters             *dbadapter.Registry
	DBSessions             *dbsession.Manager
	SSHTunnels             *sshtunnel.Manager
	ConnectionSecrets      secretstore.Store
	ConnectionAudit        ConnectionAuditFunc
	SFTPExecutable         string
	OpenWorkspace          func(string) error
	GitRebaseEditorCommand string // internal/test override; production defaults to the TaskDeck executable

	projectIndexMu         sync.Mutex
	projectIndex           *projectFileIndex
	projectIndexRefreshing bool

	projectSymbolIndexMu         sync.Mutex
	projectSymbolIndex           *projectSymbolIndex
	projectSymbolIndexRefreshing bool

	gitReposMu      sync.Mutex
	gitRepos        []gitRepository
	gitReposAt      time.Time
	gitSettings     config.GitSettings
	gitDefaultRepo  string
	gitScanWarnings []string
	gitJobsMu       sync.Mutex
	gitJobs         map[string]*gitJob

	aiUsageMu        sync.Mutex
	aiRecentRequests map[string][]time.Time
	aiInFlight       map[string]bool

	authMu        sync.Mutex
	authFailures  map[string]authFailureState
	sharedLoginMu sync.Mutex
	sharedLogins  int

	browserLeaseMu sync.Mutex
	browserLease   *browserLease

	fileTransferDownloadMu       sync.Mutex
	fileTransferDownloads        map[string]fileTransferDownloadTicket
	fileTransferDownloadProgress map[string]*fileTransferBrowserProgress

	fileTransferJobsMu       sync.Mutex
	fileTransferJobQueues    map[string]*fileTransferServerQueue
	fileTransferJobsLoaded   bool
	fileTransferPersistMu    sync.Mutex
	fileTransferPersistTimer *time.Timer

	terminalStateMu      sync.RWMutex
	terminalStateFrozen  bool
	workspaceSnapshotsMu sync.Mutex
	projectNotesMu       sync.Mutex
	projectProfilesMu    sync.Mutex
	workspaceRootsMu     sync.Mutex
	taskRunHistoryMu     sync.Mutex
	approvalStoreMu      sync.Mutex
	approvalStore        *approval.Store

	scheduleMu       sync.Mutex
	scheduleState    *scheduleEngine
	restrictedEditMu sync.Mutex
	sharedMutation   sharedMutationLock
}

func (s *Server) FreezeTerminalStatePersistence() {
	s.terminalStateMu.Lock()
	s.terminalStateFrozen = true
	s.terminalStateMu.Unlock()
}

func (s *Server) terminalStatePersistenceFrozen() bool {
	s.terminalStateMu.RLock()
	frozen := s.terminalStateFrozen
	s.terminalStateMu.RUnlock()
	return frozen
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", s.health)
	mux.HandleFunc("/api/restricted/command", s.restrictedCommandAPI)
	mux.HandleFunc("/api/restricted/file-window", s.restrictedFileWindowAPI)
	mux.HandleFunc("/api/restricted/file-edit", s.restrictedFileEditAPI)
	mux.HandleFunc("/api/restricted/compare", s.restrictedCompareAPI)
	mux.HandleFunc("/api/restricted/diff", s.restrictedDiffAPI)
	mux.HandleFunc("/api/restricted/search", s.restrictedSearchAPI)
	mux.HandleFunc("/api/browser/lease", s.browserLeaseAPI)
	mux.HandleFunc("/api/mutation-lock", s.sharedMutationStatus)
	mux.HandleFunc("/api/tasks", s.tasks)
	mux.HandleFunc("/api/task-runs", s.taskRuns)
	mux.HandleFunc("/api/task-runs/log", s.taskRunLog)
	mux.HandleFunc("/api/schedules", s.schedulesAPI)
	mux.HandleFunc("/api/schedules/log", s.scheduleLogAPI)
	mux.HandleFunc("/api/schedules/repositories", s.scheduleRepositoriesAPI)
	mux.HandleFunc("/api/state/tasks", s.taskState)
	mux.HandleFunc("/api/workspace-snapshots", s.workspaceSnapshots)
	mux.HandleFunc("/api/project-notes", s.projectNotes)
	mux.HandleFunc("/api/project-profiles", s.projectProfiles)
	mux.HandleFunc("/api/workspace-roots", s.workspaceRoots)
	mux.HandleFunc("/api/config/page-title", s.pageTitle)
	mux.HandleFunc("/api/config/terminal-cwds", s.terminalCWDConfig)
	mux.HandleFunc("/api/config/running-indicator", s.runningIndicatorConfig)
	mux.HandleFunc("/api/config/self-update", s.selfUpdateConfig)
	mux.HandleFunc("/api/system/project-launcher", s.projectLauncherAPI)
	mux.HandleFunc("/api/config-backup", s.configBackup)
	mux.HandleFunc("/api/addons", s.addonsAPI)
	mux.HandleFunc("/api/addons/", s.addonActionAPI)
	mux.HandleFunc("/api/lsp", s.lspAPI)
	mux.HandleFunc("/api/remote-workspaces", s.remoteWorkspacesAPI)
	mux.HandleFunc("/api/remote-workspaces/", s.remoteWorkspaceItemAPI)
	mux.HandleFunc("/api/remote-workspace-files", s.remoteWorkspaceFilesAPI)
	mux.HandleFunc("/api/remote-workspace-git", s.remoteWorkspaceGitAPI)
	mux.HandleFunc("/api/config/auth-mode", s.authModeConfig)
	mux.HandleFunc("/api/config/remote-access", s.remoteAccessConfig)
	mux.HandleFunc("/api/secrets", s.secretsAPI)
	mux.HandleFunc("/api/ssh/profiles", s.sshProfiles)
	mux.HandleFunc("/api/ssh/profiles/", s.sshProfileItem)
	mux.HandleFunc("/api/ssh/test", s.sshTest)
	mux.HandleFunc("/api/ssh/host-key", s.sshHostKeyRecovery)
	mux.HandleFunc("/api/file-transfer/profiles", s.fileTransferProfiles)
	mux.HandleFunc("/api/file-transfer/profiles/", s.fileTransferProfileItem)
	mux.HandleFunc("/api/file-transfer/test", s.fileTransferTest)
	mux.HandleFunc("/api/file-transfer/list", s.fileTransferList)
	mux.HandleFunc("/api/file-transfer/mutate", s.fileTransferMutate)
	mux.HandleFunc("/api/file-transfer/download-ticket", s.fileTransferDownloadTicket)
	mux.HandleFunc("/api/file-transfer/download", s.fileTransferDownload)
	mux.HandleFunc("/api/file-transfer/download-progress", s.fileTransferDownloadProgressAPI)
	mux.HandleFunc("/api/file-transfer/text", s.fileTransferText)
	mux.HandleFunc("/api/file-transfer/upload", s.fileTransferUpload)
	mux.HandleFunc("/api/file-transfer/hash", s.fileTransferRemoteHash)
	mux.HandleFunc("/api/directory-compare/project-hash", s.directoryCompareHash)
	mux.HandleFunc("/api/directory-compare/remote-hash", s.directoryCompareHash)
	mux.HandleFunc("/api/file-transfer/host-hash", s.fileTransferHostHash)
	mux.HandleFunc("/api/file-transfer/hash-upload", s.fileTransferUploadedHash)
	mux.HandleFunc("/api/file-transfer/host-to-remote", s.fileTransferHostToRemote)
	mux.HandleFunc("/api/file-transfer/remote-to-host", s.fileTransferRemoteToHost)
	mux.HandleFunc("/api/file-transfer/jobs", s.fileTransferJobs)
	mux.HandleFunc("/api/file-transfer/jobs/control", s.fileTransferJobsControl)
	mux.HandleFunc("/api/file-transfer/host-mutate", s.fileTransferHostMutate)
	mux.HandleFunc("/api/db/adapters", s.dbAdapters)
	mux.HandleFunc("/api/db/profiles", s.dbProfiles)
	mux.HandleFunc("/api/db/profiles/", s.dbProfileItem)
	mux.HandleFunc("/api/db/test", s.dbTest)
	mux.HandleFunc("/api/db/sessions", s.dbSessions)
	mux.HandleFunc("/api/db/sessions/", s.dbSessionItem)
	mux.HandleFunc("/api/broadcast", s.broadcastStateAPI)
	mux.HandleFunc("/api/terminal-history", s.terminalHistory)
	mux.HandleFunc("/api/agent/debug/state", s.agentChatDebugStateAPI)
	mux.HandleFunc("/api/agent/debug/report", s.agentChatDebugReportAPI)
	mux.HandleFunc("/api/agent/debug/traces", s.agentChatDebugTracesAPI)
	mux.HandleFunc("/api/agent/debug/traces/", s.agentChatDebugTraceAPI)
	mux.HandleFunc("/api/agent/debug/clear", s.agentChatDebugClearAPI)
	mux.HandleFunc("/api/agent/providers", s.agentChatProvidersAPI)
	mux.HandleFunc("/api/agent/providers/test", s.agentChatProviderTestAPI)
	mux.HandleFunc("/api/agent/providers/probe", s.agentChatProviderProbeAPI)
	mux.HandleFunc("/api/agent/task-manifests/validate", s.agentTaskManifestValidateAPI)
	mux.HandleFunc("/api/agent/conversations", s.agentConversationsAPI)
	mux.HandleFunc("/api/agent/conversations/", s.agentConversationItemAPI)
	mux.HandleFunc("/api/agent/conversation-groups", s.agentConversationGroupsAPI)
	mux.HandleFunc("/api/agent/conversation-groups/", s.agentConversationGroupItemAPI)
	mux.HandleFunc("/api/agent/coordination", s.agentCoordinationAPI)
	mux.HandleFunc("/api/agent/task-manifests/runs", s.agentTaskManifestRunsAPI)
	mux.HandleFunc("/api/agent/task-manifests/runs/", s.agentTaskManifestRunItemAPI)
	mux.HandleFunc("/api/agent/context-snapshots", s.agentContextSnapshotAPI)
	mux.HandleFunc("/api/agent/context-groups", s.agentContextGroupsAPI)
	mux.HandleFunc("/api/agent/context-groups/", s.agentContextGroupItemAPI)
	mux.HandleFunc("/api/agent/runs", s.agentRunAPI)
	mux.HandleFunc("/api/agent/runs/", s.agentRunItemAPI)
	mux.HandleFunc("/api/agent/shares", s.agentConversationSharesAPI)
	mux.HandleFunc("/api/agent/shares/", s.agentConversationSharesAPI)
	mux.HandleFunc("/api/agent/engines", s.agentEnginesAPI)
	mux.HandleFunc(taskdeckbridge.ExternalPrefix, s.agentExternalConversationAPI)
	mux.HandleFunc("/api/agent/sessions", s.agentChatSessionsAPI)
	mux.HandleFunc("/api/agent/sessions/", s.agentChatSessionItemAPI)
	mux.HandleFunc("/api/ai/settings", s.aiSettingsAPI)
	mux.HandleFunc("/api/ai/assist", s.aiAssistAPI)
	mux.HandleFunc("/api/ai/session-context", s.aiSessionContextAPI)
	mux.HandleFunc("/api/ai/plans", s.aiPlansAPI)
	mux.HandleFunc("/api/ai/plans/decision", s.aiPlanDecisionAPI)
	mux.HandleFunc("/api/ai/plans/validate", s.aiPlanValidateAPI)
	mux.HandleFunc("/api/command-presets", s.commandPresets)
	mux.HandleFunc("/api/git/status", s.gitStatus)
	mux.HandleFunc("/api/git/conflict-file", s.gitConflictFile)
	mux.HandleFunc("/api/git/jobs", s.gitJobsAPI)
	mux.HandleFunc("/api/git/jobs/control", s.gitJobsControl)
	mux.HandleFunc("/api/patch/ai-pack", s.patchAIPack)
	mux.HandleFunc("/api/patch/nim-gateway", s.patchNimGateway)
	mux.HandleFunc("/api/patch/project-identity", s.patchProjectIdentity)
	mux.HandleFunc("/api/patch/project-rules", s.patchProjectRules)
	mux.HandleFunc("/api/patch/upload", s.patchUpload)
	mux.HandleFunc("/api/patch/paste", s.patchPaste)
	mux.HandleFunc("/api/files/selection", s.filesSelection)
	mux.HandleFunc("/api/files/preview", s.filePreview)
	mux.HandleFunc("/api/files/download", s.fileDownload)
	mux.HandleFunc("/api/files/upload", s.fileUpload)
	mux.HandleFunc("/api/project/tree", s.projectTree)
	mux.HandleFunc("/api/project/health", s.projectHealth)
	mux.HandleFunc("/api/project/file", s.projectFile)
	mux.HandleFunc("/api/project/file-window", s.projectLargeFileWindow)
	mux.HandleFunc("/api/project/file-window/save", s.projectLargeFileSave)
	mux.HandleFunc("/api/project/file-window/search", s.projectLargeFileSearch)
	mux.HandleFunc("/api/project/file-window/replace", s.projectLargeFileReplace)
	mux.HandleFunc("/api/project/editor-session", s.projectEditorSession)
	mux.HandleFunc("/api/project/file-history", s.projectFileHistory)
	mux.HandleFunc("/api/project/bytes", s.projectBytes)
	mux.HandleFunc("/api/project/integrity", s.projectIntegrity)
	mux.HandleFunc("/api/project/preview", s.projectPreview)
	mux.HandleFunc("/api/project/attachment-summary", s.agentAttachmentSummaryAPI)
	mux.HandleFunc("/api/project/download", s.projectDownload)
	mux.HandleFunc("/api/project/open-host", s.projectOpenHostApplication)
	mux.HandleFunc("/api/project/archive/preview", s.projectArchivePreview)
	mux.HandleFunc("/api/project/archive/create", s.projectArchiveCreate)
	mux.HandleFunc("/api/project/archive/extract", s.projectArchiveExtract)
	mux.HandleFunc("/api/project/archive/download", s.projectArchiveDownload)
	mux.HandleFunc("/api/file-transfer/archive-upload-extract", s.projectArchiveRemoteExtract)
	mux.HandleFunc("/api/file-transfer/upload-scan", s.fileTransferUploadQuickScan)
	mux.HandleFunc("/api/file-transfer/archive-upload", s.fileTransferArchiveUpload)
	mux.HandleFunc("/api/file-transfer/archive-extract", s.fileTransferArchiveExtract)
	mux.HandleFunc("/api/project/mutate", s.projectMutate)
	mux.HandleFunc("/api/project/git-status", s.projectGitStatus)
	mux.HandleFunc("/api/project/files/search", s.projectFileSearch)
	mux.HandleFunc("/api/project/content/search", s.projectContentSearch)
	mux.HandleFunc("/api/project/symbols", s.projectSymbols)
	mux.HandleFunc("/api/project/completions", s.projectCompletions)
	mux.HandleFunc("/api/project/content/replace", s.projectContentReplace)
	mux.HandleFunc("/api/admin/users", s.sharedAdminUsers)
	mux.HandleFunc("/api/admin/users/access", s.sharedAdminUserAccess)
	mux.HandleFunc("/api/admin/users/permission", s.sharedAdminUserPermission)
	mux.HandleFunc("/api/admin/roles", s.sharedAdminRoles)
	mux.HandleFunc("/api/admin/permissions", s.sharedAdminPermissions)
	mux.HandleFunc("/api/admin/sessions", s.sharedAdminSessions)
	mux.HandleFunc("/api/admin/audit", s.sharedAdminAudit)
	mux.HandleFunc("/api/approvals", s.approvalsAPI)
	mux.HandleFunc("/api/approvals/policy", s.approvalPolicyAPI)
	mux.HandleFunc("/api/approvals/request", s.approvalRequestAPI)
	mux.HandleFunc("/api/approvals/resolve", s.approvalResolveAPI)
	mux.HandleFunc("/admin/access", s.sharedAdminUI)
	mux.HandleFunc("/admin/access.css", s.sharedAdminUI)
	mux.HandleFunc("/admin/access.js", s.sharedAdminUI)
	mux.HandleFunc("/api/sessions/terminate", s.sessionTerminate)
	mux.HandleFunc("/api/sessions/process-tree", s.sessionProcessTree)
	mux.HandleFunc("/api/sessions/force-kill", s.sessionForceKill)
	mux.HandleFunc("/api/sessions/clear-console", s.sessionClearConsole)
	mux.HandleFunc("/api/sessions", s.sessionsRoot)
	mux.HandleFunc("/api/sessions/", s.sessionItem)
	mux.HandleFunc("/", staticUI)

	var handler http.Handler = mux
	// Deny unreviewed dynamic capabilities before any legacy route reaches
	// the handlers. Shared-server and single-user authenticate as before.
	handler = s.restrictedGate(handler)
	handler = s.requireBrowserLease(handler)
	handler = s.sameOriginMutations(handler)
	if s.Config.SharedServerEnabled {
		handler = s.sharedAuthorize(handler)
		handler = s.sharedAuth(handler)
	} else if s.Config.AuthEnabled {
		handler = s.basicAuth(handler)
	}
	return securityHeaders(handler, s.Config.TLS())
}

func (s *Server) Serve(listener net.Listener) error {
	if err := s.Config.Validate(); err != nil {
		_ = listener.Close()
		return fmt.Errorf("server config validation: %w", err)
	}
	if addr := listener.Addr(); addr != nil && strings.HasPrefix(addr.Network(), "tcp") {
		if err := s.Config.ValidateListenerAddress(addr.String()); err != nil {
			_ = listener.Close()
			return fmt.Errorf("listener security validation: %w", err)
		}
	}
	if s.Config.TLS() && !s.Config.CustomTLS() {
		_ = listener.Close()
		return fmt.Errorf("HTTPS certificate/key chưa được resolve trước khi serve")
	}
	if s.Config.SharedServerEnabled {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err := s.validateSharedIdentity(ctx)
		cancel()
		if err != nil {
			_ = listener.Close()
			return err
		}
		// Relocate legacy private queue state before opening the shared HTTP
		// listener; stale .vscode state must not remain browser-readable.
		if _, err := s.fileTransferQueueStatePath(); err != nil {
			_ = listener.Close()
			return fmt.Errorf("private transfer queue migration: %w", err)
		}
	}
	// External reservations must be restored before any Native admission or
	// background worker. Default nil startup leaves Native unchanged.
	externalLife, externalCancel := context.WithCancel(context.Background())
	defer externalCancel()
	stopExternal, err := s.startExternalAgent(externalLife)
	if err != nil {
		_ = listener.Close()
		return fmt.Errorf("external agent startup: %w", err)
	}
	defer stopExternal()
	// Best-effort Agent Patch reconciliation BEFORE serving. It only reads
	// native protocol evidence and never re-queues or re-executes anything.
	go s.agentReconcilePendingOnStartup(context.Background())
	// Provider turns and opt-in continuation are server-owned, not children of
	// an HTTP request. Browser disconnect does not cancel a turn; explicit
	// /cancel and daemon shutdown still do.
	autoCtx, autoCancel := context.WithCancel(context.Background())
	s.agentRunMu.Lock()
	s.agentRunCtx = autoCtx
	s.agentRunCancel = autoCancel
	s.agentRunMu.Unlock()
	defer func() {
		autoCancel()
		s.agentRunMu.Lock()
		s.agentRunCtx = nil
		s.agentRunCancel = nil
		s.agentRunMu.Unlock()
	}()
	defer autoCancel()
	go s.startAgentAutoFeedback(autoCtx)
	go s.recoverSharedAgentPatchWatches(autoCtx)
	// Local OS delivery is independent of browser lifetime and provider work.
	go s.startAgentHostNotifications(autoCtx)
	scheduleCtx, scheduleCancel := context.WithCancel(context.Background())
	defer scheduleCancel()
	defer s.scheduleStopAll()
	go s.scheduleLoop(scheduleCtx)
	httpServer := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
		TLSConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
		},
	}
	if s.Config.SharedServerEnabled {
		// Bound slow login bodies while shared mode only exposes auth APIs.
		httpServer.ReadTimeout = 15 * time.Second
	}
	if s.Config.TLS() {
		return httpServer.ServeTLS(listener, s.Config.TLSCert, s.Config.TLSKey)
	}
	return httpServer.Serve(listener)
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) tasks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	items, err := s.loadWorkspaceTasks()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"workspace": s.Workspace, "tasks": visibleTasks(items)})
}

func (s *Server) sessionsRoot(w http.ResponseWriter, r *http.Request) {
	if s.Config.SharedServerEnabled && !s.sharedSessionOwnershipReady(w) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		items := s.Sessions.List()
		if s.Config.SharedServerEnabled {
			principal, ok := PrincipalFromContext(r.Context())
			if !ok {
				sharedAuthError(w, identity.ErrUnauthenticated)
				return
			}
			items = filterSharedSessions(principal, items)
		}
		writeJSON(w, http.StatusOK, map[string]any{"sessions": s.withStoredTitles(items)})
	case http.MethodPost:
		var req struct {
			Kind         string                     `json:"kind"`
			TaskID       int                        `json:"task_id"`
			Inputs       map[string]string          `json:"inputs,omitempty"`
			Editor       *taskEditorVariableRequest `json:"editor,omitempty"`
			Env          map[string]string          `json:"env,omitempty"`
			Cwd          string                     `json:"cwd,omitempty"`
			RemoteCwd    string                     `json:"remote_cwd,omitempty"`
			SSHProfileID string                     `json:"ssh_profile_id,omitempty"`
			PatchMode    string                     `json:"patch_mode,omitempty"`
			PatchUI      string                     `json:"patch_ui,omitempty"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&req); err != nil {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		switch strings.TrimSpace(req.Kind) {
		case "terminal":
			var spec tasks.Execution
			var err error
			remoteSSH := strings.TrimSpace(req.SSHProfileID) != ""
			if remoteSSH && !s.requireSharedActionPermission(w, r, identity.PermissionSSHUse, "open_terminal", "ssh_profile:"+strings.TrimSpace(req.SSHProfileID)) {
				return
			}
			if remoteSSH {
				if strings.TrimSpace(req.Cwd) != "" {
					http.Error(w, "cwd is only valid for local terminals; use remote_cwd for SSH", http.StatusBadRequest)
					return
				}
				if len(req.Env) != 0 {
					http.Error(w, "environment overrides are not accepted for remote SSH terminals", http.StatusBadRequest)
					return
				}
				if strings.TrimSpace(req.RemoteCwd) != "" {
					spec, err = s.sshTerminalExecutionAt(req.SSHProfileID, req.RemoteCwd)
				} else {
					spec, err = s.sshTerminalExecution(req.SSHProfileID)
				}
			} else {
				if strings.TrimSpace(req.RemoteCwd) != "" {
					http.Error(w, "remote_cwd is only valid for SSH terminals", http.StatusBadRequest)
					return
				}
				spec, err = s.workspaceTerminalExecutionAtProjectPath(req.Cwd)
			}
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if !remoteSSH {
				if err := tasks.ApplyEnvironmentOverrides(&spec, req.Env); err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
			}
			if !remoteSSH {
				if err := configureTerminalGitTextconv(s.Workspace, &spec); err != nil && s.Log != nil {
					s.Log.Printf("terminal git textconv warning: %v", err)
				}
			}
			if !s.prepareSharedSession(w, r, &spec, tasks.SessionKindTerminal) {
				return
			}
			meta, err := s.Sessions.Start(spec)
			if err != nil {
				if remoteSSH {
					s.auditConnection(r, ConnectionAuditEvent{Kind: "ssh_connection", Action: "open_terminal", ProfileID: strings.TrimSpace(req.SSHProfileID), Success: false})
				}
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			s.auditSharedSessionStart(r, meta, map[string]any{"cwd": strings.TrimSpace(req.Cwd), "remote_cwd": strings.TrimSpace(req.RemoteCwd)})
			if remoteSSH {
				s.auditConnection(r, ConnectionAuditEvent{Kind: "ssh_connection", Action: "open_terminal", ProfileID: strings.TrimSpace(req.SSHProfileID), SessionID: meta.ID, Success: true})
			}
			writeJSON(w, http.StatusCreated, meta)
			return
		case "patch":
            fromAgent,_:=r.Context().Value(agentNativeRunOriginKey{}).(bool)
            exactEnv:=map[string]string{"TASKDECK_PATCH_AGENT_EXACT_NAME":"","TASKDECK_PATCH_AGENT_EXACT_SHA256":"","TASKDECK_PATCH_AGENT_RUNTIME_QUEUE":""}
            if s.Config.SharedServerEnabled {
                if err:=requireAgentExactNativeRuntime(s.Workspace);err!=nil{http.Error(w,"upgrade bundled Patch Tool: private Agent queue mode required",503);return}
            }
            if s.Config.SharedServerEnabled&&fromAgent {
                receipt,ok:=r.Context().Value(agentNativeExactReceiptKey{}).(patchUploadResult)
                if !ok||s.agentVerifyQueuedPackage(receipt)!=nil{http.Error(w,"verified Agent queue receipt required",409);return}
                exactEnv["TASKDECK_PATCH_AGENT_EXACT_NAME"]=receipt.Name
                exactEnv["TASKDECK_PATCH_AGENT_EXACT_SHA256"]=receipt.SHA256
                if agentPrivatePackageRuntimeName(receipt.Name){
                    b,ok:=r.Context().Value(agentBrowserSessionContextKey{}).(agentBrowserSessionBinding)
                    if !ok||receipt.runtimeProject!=string(b.projectID)||receipt.runtimeOwner!=string(b.userID)||s.requirePrivateNativeRuntimeAdmission()!=nil{
                        http.Error(w,"private runtime admission refused",409);return
                    }
                    dir,e:=session.PrivateNativeRuntimeDir(s.Workspace,receipt.runtimeProject,receipt.runtimeOwner,receipt.Name,false)
                    if e!=nil{http.Error(w,"private runtime unavailable",409);return}
                    exactEnv["TASKDECK_PATCH_AGENT_RUNTIME_QUEUE"]=dir
                }
            }
            if s.Config.SharedServerEnabled{exactEnv["TASKDECK_PATCH_PRESERVE_QUEUE_INPUTS"]="1"}
			spec, err := patchToolExecutionForUI(s.Workspace, req.PatchMode, req.PatchUI)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if err := tasks.ApplyEnvironmentOverrides(&spec, req.Env); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			// Explicitly override the caller's environment: the registered Nim receipt
			// reader is local-only. Shared sessions cannot opt in with req.Env.
			nimLocal := "0"
			if !s.Config.SharedServerEnabled {nimLocal = "1"}
			if err := tasks.ApplyEnvironmentOverrides(&spec,map[string]string{"TASKDECK_NIM_GATEWAY_LOCAL":nimLocal});err!=nil{http.Error(w,err.Error(),500);return}
			if err:=tasks.ApplyEnvironmentOverrides(&spec,exactEnv);err!=nil{http.Error(w,"cannot bind native queue environment",500);return}
            if s.Config.SharedServerEnabled{spec.Label+=agentPrivateQueueRuntimeLabelSuffix}
            if fromAgent {
				spec.Label += agentNativeRunLabelSuffix
			}
			// Queue discovery must never move/delete inputs while another Patch
			// Tool process may be using them. Enforce after user env overrides.
			if strings.EqualFold(strings.TrimSpace(req.PatchMode), "queue") {
				for _, existing := range s.Sessions.List() {
					if !strings.EqualFold(existing.Status, "running") ||
						filepath.Clean(existing.Cwd) != filepath.Clean(s.Workspace) ||
						!strings.HasPrefix(existing.Label, "Patch Tool") {
						continue
					}
					if err := tasks.ApplyEnvironmentOverrides(&spec, map[string]string{
						"TASKDECK_PATCH_PRESERVE_QUEUE_INPUTS": "1",
					}); err != nil {
						http.Error(w, err.Error(), http.StatusInternalServerError)
						return
					}
					break
				}
			}
			if !s.prepareSharedSession(w, r, &spec, tasks.SessionKindPatch) {
				return
			}
			var mutationLease sharedMutationLease
			if sharedPatchMutationRequired(req.PatchMode, req.PatchUI) {
				var ok bool
				mutationLease, ok = s.acquireSharedMutation(w, r, "patch.run", "")
				if !ok {
					return
				}
			}
			meta, err := s.Sessions.Start(spec)
			if err != nil {
				s.releaseSharedMutation(mutationLease)
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			if mutationLease.token != "" && !s.sharedMutation.bindResource(mutationLease.token, meta.ID) {
				_ = s.Sessions.Stop(meta.ID)
				s.releaseSharedMutation(mutationLease)
				http.Error(w, "workspace mutation lock lost while starting Patch session", http.StatusServiceUnavailable)
				return
			}
			s.auditSharedSessionStart(r, meta, map[string]any{"patch_mode": strings.TrimSpace(req.PatchMode)})
			writeJSON(w, http.StatusCreated, meta)
			return
		case "", "task":
			// Existing task execution path below.
		default:
			http.Error(w, "unknown session kind", http.StatusBadRequest)
			return
		}

		selected, workflowTasks, taskRoot, err := s.workspaceWorkflowByTaskID(req.TaskID)
		if err != nil {
			http.Error(w, "task not found; reload tasks.json", http.StatusNotFound)
			return
		}
		if marker, _ := selected.Raw["taskdeckApproval"].(string); strings.EqualFold(strings.TrimSpace(marker), "deploy") {
			if !s.requireDangerousApproval(w, r, "task.deploy", selected.Label) {
				return
			}
		}
		if req.Editor != nil && s.Config.SharedServerEnabled &&
			!s.requireSharedActionPermission(w, r, identity.PermissionFilesRead, "task_editor_context", req.Editor.Path) {
			return
		}
		variables, err := s.resolveTaskEditorVariables(taskRoot, req.Editor, taskWorkflowNeedsVSCodeSettings(workflowTasks))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		spec, err := tasks.ResolveWorkflowExecutionWithContext(workflowTasks, selected.Label, taskRoot.Path, req.Inputs, variables)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		// Preserve the browser-visible task ID for attached workspace roots. The
		// workflow compiler works from that root's original tasks.json IDs.
		spec.TaskID = req.TaskID
		if err := tasks.ApplyEnvironmentOverrides(&spec, req.Env); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		secretRefs, err := taskWorkflowSecretRefs(workflowTasks, selected.Label)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if !s.authorizeTaskSecretUse(w, r, secretRefs, selected.Label) {
			return
		}
		if err := s.injectTaskSecrets(&spec, secretRefs); err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		if !s.prepareSharedSession(w, r, &spec, tasks.SessionKindTask) {
			return
		}
		meta, err := s.Sessions.Start(spec)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		s.auditSharedSessionStart(r, meta, map[string]any{"task_id": req.TaskID})
		if len(secretRefs) > 0 {
			s.auditSharedSuccess(r, "secret.use", "task", selected.Label, map[string]any{"secret_count": len(secretRefs)})
		}
		writeJSON(w, http.StatusCreated, meta)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func patchModeArguments(mode string) ([]string, string, error) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", "queue":
		return nil, "Queue", nil
	case "resume":
		return []string{"resume"}, "Resume", nil
	case "history":
		return []string{"report"}, "History", nil
	case "plan":
		return []string{"plan"}, "Plan", nil
	case "health":
		return []string{"health"}, "Health", nil
	default:
		return nil, "", fmt.Errorf("unknown Patch Tool mode %q", mode)
	}
}

func patchToolExecution(workspace, mode string) (tasks.Execution, error) {
	return patchToolExecutionForUI(workspace, mode, "native")
}

const maxParallelCollectRuns = 16

type patchParallelCollectRequest struct {
	PromptID string `json:"prompt_id"`
	Indexes  []int  `json:"indexes"`
}

type patchParallelCollectItem struct {
	Index int
	Name  string
}

type patchParallelCollectLaunch struct {
	Index   int               `json:"index"`
	Name    string            `json:"name"`
	Session *session.Metadata `json:"session,omitempty"`
	Error   string            `json:"error,omitempty"`
}

func patchParallelCollectItems(state session.ProtocolState, req patchParallelCollectRequest) ([]patchParallelCollectItem, error) {
	if !state.CommandsEnabled || len(state.Prompt) == 0 {
		return nil, fmt.Errorf("Patch queue command channel is unavailable")
	}
	var prompt struct {
		Protocol   string `json:"protocol"`
		Version    int    `json:"version"`
		Type       string `json:"type"`
		PromptID   string `json:"prompt_id"`
		PromptKind string `json:"prompt_kind"`
		Items      []struct {
			Index int    `json:"index"`
			Name  string `json:"name"`
			Kind  string `json:"kind"`
		} `json:"items"`
		Constraints struct {
			ParallelCollectProcesses *struct {
				Strategy string `json:"strategy"`
				Max      int    `json:"max"`
			} `json:"parallel_collect_processes"`
		} `json:"constraints"`
	}
	if err := json.Unmarshal(state.Prompt, &prompt); err != nil {
		return nil, fmt.Errorf("invalid active Patch queue prompt: %w", err)
	}
	if prompt.Protocol != "taskdeck.patch" || prompt.Version != 1 || prompt.Type != "prompt" || prompt.PromptKind != "queue_selection" {
		return nil, fmt.Errorf("unsupported active Patch queue prompt")
	}
	req.PromptID = strings.TrimSpace(req.PromptID)
	if req.PromptID == "" || req.PromptID != prompt.PromptID {
		return nil, fmt.Errorf("parallel COLLECT request does not match the active prompt")
	}
	capability := prompt.Constraints.ParallelCollectProcesses
	if capability == nil || capability.Strategy != "independent_processes" || capability.Max < 2 || capability.Max > maxParallelCollectRuns {
		return nil, fmt.Errorf("parallel COLLECT is not safely advertised by Python")
	}
	if len(req.Indexes) < 1 || len(req.Indexes) > capability.Max {
		return nil, fmt.Errorf("independent COLLECT worker request requires 1..%d selected requests", capability.Max)
	}
	byIndex := make(map[int]patchParallelCollectItem, len(prompt.Items))
	for _, item := range prompt.Items {
		name := strings.TrimSpace(item.Name)
		if item.Index < 1 || name == "" {
			continue
		}
		if strings.ToUpper(strings.TrimSpace(item.Kind)) == "COLLECT" {
			byIndex[item.Index] = patchParallelCollectItem{Index: item.Index, Name: name}
		}
	}
	seen := make(map[int]bool, len(req.Indexes))
	out := make([]patchParallelCollectItem, 0, len(req.Indexes))
	for _, index := range req.Indexes {
		if seen[index] {
			return nil, fmt.Errorf("parallel COLLECT index is duplicated: %d", index)
		}
		seen[index] = true
		item, ok := byIndex[index]
		if !ok {
			return nil, fmt.Errorf("parallel COLLECT index is not an advertised COLLECT item: %d", index)
		}
		out = append(out, item)
	}
	return out, nil
}

// pinPatchToolTaskDeckExecutable ensures that COLLECT's internal native DB
// bridge uses the exact TaskDeck binary serving this workspace. The global
// taskdeck found in PATH may be an older release after a daemon handoff.
// This value is process-local; it is not stored in any project or ZIP.
func pinPatchToolTaskDeckExecutable(spec *tasks.Execution, executable string) error {
	if spec == nil || !filepath.IsAbs(executable) {
		return fmt.Errorf("TaskDeck Patch requires an absolute running executable path")
	}
	return tasks.ApplyEnvironmentOverrides(spec, map[string]string{
		"PTV_TASKDECK_EXECUTABLE": executable,
	})
}

func patchCollectExecution(workspace, requestName string) (tasks.Execution, error) {
	requestName = strings.TrimSpace(requestName)
	if requestName == "" || len(requestName) > 1024 || strings.ContainsAny(requestName, "/\\") ||
		requestName == "." || requestName == ".." || !strings.HasSuffix(strings.ToLower(requestName), ".zip") {
		return tasks.Execution{}, fmt.Errorf("invalid COLLECT request name")
	}
	exe, err := os.Executable()
	if err != nil {
		return tasks.Execution{}, fmt.Errorf("resolve TaskDeck executable: %w", err)
	}
	runtimeSpec, err := patchtool.Resolve(workspace, exe)
	if err != nil {
		return tasks.Execution{}, err
	}
	command, commandArgs, err := runtimeSpec.Command(workspace, []string{"collect", "request", "patchs/" + requestName})
	if err != nil {
		return tasks.Execution{}, err
	}
	rawArgs := make([]any, len(commandArgs))
	for i, arg := range commandArgs {
		rawArgs[i] = arg
	}
	labelName := requestName
	if len(labelName) > 80 {
		labelName = labelName[:80] + "…"
	}
	spec, err := tasks.ResolveExecution(tasks.Task{
		ID:        -1,
		Label:     "Patch Tool · COLLECT · " + labelName,
		MenuLabel: "Patch Tool",
		Detail:    "TaskDeck native parallel COLLECT worker",
		Type:      "process",
		Command:   command,
		Args:      rawArgs,
	}, workspace)
	if err != nil {
		return tasks.Execution{}, err
	}
	spec.ProtocolEvents = true
	spec.ProtocolCommands = false
	if err := pinPatchToolTaskDeckExecutable(&spec, exe); err != nil {
		return tasks.Execution{}, err
	}
	if err := tasks.ApplyEnvironmentOverrides(&spec, map[string]string{
		"TASKDECK_PATCH_DIRECT_COLLECT":     "1",
		"TASKDECK_PATCH_PROGRESS_INDEX":     "1",
		"TASKDECK_PATCH_PROGRESS_TOTAL":     "1",
		"TASKDECK_PATCH_PROGRESS_ITEM_NAME": requestName,
		"TASKDECK_PATCH_PROGRESS_ITEM_KIND": "COLLECT",
	}); err != nil {
		return tasks.Execution{}, err
	}
	return spec, nil
}

func patchToolExecutionForUI(workspace, mode, uiMode string) (tasks.Execution, error) {
	uiMode = strings.ToLower(strings.TrimSpace(uiMode))
	if uiMode == "" {
		uiMode = "native"
	}
	if uiMode != "native" && uiMode != "terminal" {
		return tasks.Execution{}, fmt.Errorf("unknown Patch Tool UI mode %q", uiMode)
	}

	exe, err := os.Executable()
	if err != nil {
		return tasks.Execution{}, fmt.Errorf("resolve TaskDeck executable: %w", err)
	}
	runtimeSpec, err := patchtool.Resolve(workspace, exe)
	if err != nil {
		return tasks.Execution{}, err
	}
	patchArgs, modeLabel, err := patchModeArguments(mode)
	if err != nil {
		return tasks.Execution{}, err
	}
	if uiMode == "terminal" && strings.EqualFold(strings.TrimSpace(mode), "history") {
		patchArgs = []string{"history"}
	}
	command, commandArgs, err := runtimeSpec.Command(workspace, patchArgs)
	if err != nil {
		return tasks.Execution{}, err
	}
	rawArgs := make([]any, len(commandArgs))
	for i, arg := range commandArgs {
		rawArgs[i] = arg
	}
	spec, err := tasks.ResolveExecution(tasks.Task{
		ID:        -1,
		Label:     "Patch Tool · " + modeLabel,
		MenuLabel: "Patch Tool",
		Detail:    "TaskDeck built-in Python Patch Tool add-on",
		Type:      "process",
		Command:   command,
		Args:      rawArgs,
	}, workspace)
	if err != nil {
		return tasks.Execution{}, err
	}
	if err := pinPatchToolTaskDeckExecutable(&spec, exe); err != nil {
		return tasks.Execution{}, err
	}
	if uiMode == "terminal" {
		return spec, nil
	}
	spec.ProtocolEvents = true
	spec.ProtocolCommands = !strings.EqualFold(strings.TrimSpace(mode), "health")
	if strings.EqualFold(strings.TrimSpace(mode), "resume") {
		if err := tasks.ApplyEnvironmentOverrides(&spec, map[string]string{"TASKDECK_PATCH_NATIVE_RESUME": "1"}); err != nil {
			return tasks.Execution{}, err
		}
	}
	if strings.EqualFold(strings.TrimSpace(mode), "history") {
		if err := tasks.ApplyEnvironmentOverrides(&spec, map[string]string{"TASKDECK_PATCH_NATIVE_HISTORY": "1"}); err != nil {
			return tasks.Execution{}, err
		}
	}
	return spec, nil
}

type patchPromptPriorityRequest struct {
	Index    int `json:"index"`
	Priority int `json:"priority"`
}

type patchPromptResponseRequest struct {
	PromptID   string                       `json:"prompt_id"`
	Action     string                       `json:"action"`
	Indexes    []int                        `json:"indexes,omitempty"`
	Priorities []patchPromptPriorityRequest `json:"priorities,omitempty"`
}

func buildPatchPromptResponseCommand(state session.ProtocolState, req patchPromptResponseRequest) ([]byte, error) {
	if !state.CommandsEnabled {
		return nil, fmt.Errorf("Patch protocol command channel is not enabled")
	}
	if len(state.Prompt) == 0 {
		return nil, fmt.Errorf("Patch session has no active prompt")
	}
	var prompt struct {
		Protocol   string   `json:"protocol"`
		Version    int      `json:"version"`
		Type       string   `json:"type"`
		PromptID   string   `json:"prompt_id"`
		PromptKind string   `json:"prompt_kind"`
		Actions    []string `json:"actions"`
		Items      []struct {
			Index int    `json:"index"`
			Kind  string `json:"kind"`
		} `json:"items"`
		Constraints struct {
			PatchPriority *struct {
				Min                int    `json:"min"`
				Max                int    `json:"max"`
				UnprioritizedOrder int    `json:"unprioritized_order"`
				ResponseField      string `json:"response_field"`
			} `json:"patch_priority"`
		} `json:"constraints"`
	}
	if err := json.Unmarshal(state.Prompt, &prompt); err != nil {
		return nil, fmt.Errorf("invalid active Patch prompt: %w", err)
	}
	if prompt.Protocol != "taskdeck.patch" || prompt.Version != 1 || prompt.Type != "prompt" || prompt.PromptKind != "queue_selection" {
		return nil, fmt.Errorf("unsupported active Patch prompt")
	}
	req.PromptID = strings.TrimSpace(req.PromptID)
	if req.PromptID == "" || req.PromptID != prompt.PromptID {
		return nil, fmt.Errorf("prompt response does not match the active prompt")
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	allowed := false
	for _, value := range prompt.Actions {
		if action == value {
			allowed = true
			break
		}
	}
	if !allowed {
		return nil, fmt.Errorf("unsupported prompt action %q", action)
	}
	payload := map[string]any{"prompt_id": req.PromptID, "action": action}
	switch action {
	case "cancel":
		if len(req.Indexes) != 0 || len(req.Priorities) != 0 {
			return nil, fmt.Errorf("cancel prompt response must not include indexes or priorities")
		}
	case "select":
		if len(req.Indexes) == 0 || len(req.Indexes) > 4096 {
			return nil, fmt.Errorf("select prompt response requires a bounded non-empty indexes array")
		}
		valid := make(map[int]string, len(prompt.Items))
		for _, item := range prompt.Items {
			if item.Index > 0 {
				valid[item.Index] = strings.ToUpper(strings.TrimSpace(item.Kind))
			}
		}
		selected := make(map[int]bool, len(req.Indexes))
		for _, index := range req.Indexes {
			if _, ok := valid[index]; !ok {
				return nil, fmt.Errorf("prompt response index out of range: %d", index)
			}
			selected[index] = true
		}
		payload["indexes"] = req.Indexes
		if len(req.Priorities) != 0 {
			capability := prompt.Constraints.PatchPriority
			if capability == nil || capability.ResponseField != "priorities" ||
				capability.Min < 0 || capability.Max > 9 || capability.Min > capability.Max {
				return nil, fmt.Errorf("Patch priority is not safely advertised by the active prompt")
			}
			if len(req.Priorities) > len(prompt.Items) || len(req.Priorities) > 4096 {
				return nil, fmt.Errorf("Patch priorities must be a bounded array")
			}
			seenPriorityIndex := make(map[int]bool, len(req.Priorities))
			for _, priority := range req.Priorities {
				kind, exists := valid[priority.Index]
				if !exists || !selected[priority.Index] {
					return nil, fmt.Errorf("Patch priority index must also be selected: %d", priority.Index)
				}
				if kind != "PATCH" {
					return nil, fmt.Errorf("Patch priorities apply only to PATCH items")
				}
				if priority.Priority < capability.Min || priority.Priority > capability.Max ||
					priority.Priority < 0 || priority.Priority > 9 {
					return nil, fmt.Errorf("Patch priority out of advertised range: %d", priority.Priority)
				}
				if seenPriorityIndex[priority.Index] {
					return nil, fmt.Errorf("Patch priority index is duplicated: %d", priority.Index)
				}
				seenPriorityIndex[priority.Index] = true
			}
			payload["priorities"] = req.Priorities
		}
	default:
		return nil, fmt.Errorf("unsupported prompt action %q", action)
	}
	seq := time.Now().UnixNano()
	if seq < 1 {
		seq = 1
	}
	return json.Marshal(map[string]any{
		"protocol": "taskdeck.patch",
		"version":  1,
		"type":     "command",
		"seq":      seq,
		"command":  "prompt_response",
		"payload":  payload,
	})
}

func patchPromptResponseRequiresWorkspaceMutation(state session.ProtocolState, req patchPromptResponseRequest) bool {
	if !strings.EqualFold(strings.TrimSpace(req.Action), "select") || len(req.Indexes) == 0 || len(state.Prompt) == 0 {
		return false
	}
	var prompt struct {
		Items []struct {
			Index int    `json:"index"`
			Kind  string `json:"kind"`
		} `json:"items"`
	}
	if err := json.Unmarshal(state.Prompt, &prompt); err != nil {
		return false
	}
	selected := make(map[int]bool, len(req.Indexes))
	for _, index := range req.Indexes {
		selected[index] = true
	}
	for _, item := range prompt.Items {
		if selected[item.Index] && strings.EqualFold(strings.TrimSpace(item.Kind), "PATCH") {
			return true
		}
	}
	return false
}

func patchResumeActionRequiresWorkspaceMutation(req patchResumeActionRequest) bool {
	switch strings.ToLower(strings.TrimSpace(req.Action)) {
	case "all", "failed", "remaining":
		return true
	default:
		return false
	}
}

type patchItemActionRequest struct {
	PromptID string `json:"prompt_id"`
	Action   string `json:"action"`
	Index    int    `json:"index"`
}

func newPatchItemActionID() (string, error) {
	var raw [12]byte
	if _, err := cryptorand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate Patch item action id: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}

func buildPatchItemActionCommand(state session.ProtocolState, req patchItemActionRequest) ([]byte, string, error) {
	if !state.CommandsEnabled {
		return nil, "", fmt.Errorf("Patch protocol command channel is not enabled")
	}
	if len(state.Prompt) == 0 {
		return nil, "", fmt.Errorf("Patch session has no active prompt")
	}
	var prompt struct {
		Protocol    string   `json:"protocol"`
		Version     int      `json:"version"`
		Type        string   `json:"type"`
		PromptID    string   `json:"prompt_id"`
		PromptKind  string   `json:"prompt_kind"`
		ItemActions []string `json:"item_actions"`
		Items       []struct {
			Index int    `json:"index"`
			Kind  string `json:"kind"`
		} `json:"items"`
	}
	if err := json.Unmarshal(state.Prompt, &prompt); err != nil {
		return nil, "", fmt.Errorf("invalid active Patch prompt: %w", err)
	}
	if prompt.Protocol != "taskdeck.patch" || prompt.Version != 1 || prompt.Type != "prompt" || prompt.PromptKind != "queue_selection" {
		return nil, "", fmt.Errorf("unsupported active Patch prompt")
	}
	req.PromptID = strings.TrimSpace(req.PromptID)
	if req.PromptID == "" || req.PromptID != prompt.PromptID {
		return nil, "", fmt.Errorf("item action does not match the active prompt")
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	allowed := false
	for _, value := range prompt.ItemActions {
		if action == strings.ToLower(strings.TrimSpace(value)) {
			allowed = true
			break
		}
	}
	if !allowed {
		return nil, "", fmt.Errorf("unsupported Patch item action %q", action)
	}
	if req.Index < 1 {
		return nil, "", fmt.Errorf("Patch item action index is invalid")
	}
	selectedKind := ""
	for _, item := range prompt.Items {
		if item.Index == req.Index {
			selectedKind = strings.ToUpper(strings.TrimSpace(item.Kind))
			break
		}
	}
	if selectedKind == "" {
		return nil, "", fmt.Errorf("Patch item action index out of range: %d", req.Index)
	}
	if selectedKind != "PATCH" {
		return nil, "", fmt.Errorf("native inspect/preview/validate applies only to PATCH items")
	}
	actionID, err := newPatchItemActionID()
	if err != nil {
		return nil, "", err
	}
	seq := time.Now().UnixNano()
	if seq < 1 {
		seq = 1
	}
	command, err := json.Marshal(map[string]any{
		"protocol": "taskdeck.patch", "version": 1, "type": "command", "seq": seq, "command": "item_action",
		"payload": map[string]any{"prompt_id": req.PromptID, "action_id": actionID, "action": action, "index": req.Index},
	})
	if err != nil {
		return nil, "", err
	}
	return command, actionID, nil
}

type patchQueueDeleteRequest struct {
	PromptID string `json:"prompt_id"`
	Index    int    `json:"index"`
}

func newPatchQueueMutationID() (string, error) {
	var raw [12]byte
	if _, err := cryptorand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate Patch queue mutation id: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}

func buildPatchQueueDeleteCommand(state session.ProtocolState, req patchQueueDeleteRequest) ([]byte, string, error) {
	if !state.CommandsEnabled {
		return nil, "", fmt.Errorf("Patch protocol command channel is not enabled")
	}
	if len(state.Prompt) == 0 {
		return nil, "", fmt.Errorf("Patch session has no active prompt")
	}
	var prompt struct {
		Protocol     string   `json:"protocol"`
		Version      int      `json:"version"`
		Type         string   `json:"type"`
		PromptID     string   `json:"prompt_id"`
		PromptKind   string   `json:"prompt_kind"`
		QueueActions []string `json:"queue_actions"`
		Items        []struct {
			Index int    `json:"index"`
			Name  string `json:"name"`
			Kind  string `json:"kind"`
		} `json:"items"`
	}
	if err := json.Unmarshal(state.Prompt, &prompt); err != nil {
		return nil, "", fmt.Errorf("invalid active Patch queue prompt: %w", err)
	}
	if prompt.Protocol != "taskdeck.patch" || prompt.Version != 1 || prompt.Type != "prompt" || prompt.PromptKind != "queue_selection" {
		return nil, "", fmt.Errorf("unsupported active Patch queue prompt")
	}
	req.PromptID = strings.TrimSpace(req.PromptID)
	if req.PromptID == "" || req.PromptID != prompt.PromptID {
		return nil, "", fmt.Errorf("Queue delete does not match the active prompt")
	}
	deleteAdvertised := false
	for _, value := range prompt.QueueActions {
		if strings.EqualFold(strings.TrimSpace(value), "delete") {
			deleteAdvertised = true
			break
		}
	}
	if !deleteAdvertised {
		return nil, "", fmt.Errorf("Patch Queue delete is not available")
	}
	if req.Index < 1 {
		return nil, "", fmt.Errorf("Patch Queue delete index is invalid")
	}
	itemAvailable := false
	for _, item := range prompt.Items {
		if item.Index == req.Index && strings.TrimSpace(item.Name) != "" && strings.TrimSpace(item.Kind) != "" {
			itemAvailable = true
			break
		}
	}
	if !itemAvailable {
		return nil, "", fmt.Errorf("Patch Queue delete index is unavailable: %d", req.Index)
	}
	mutationID, err := newPatchQueueMutationID()
	if err != nil {
		return nil, "", err
	}
	seq := time.Now().UnixNano()
	if seq < 1 {
		seq = 1
	}
	command, err := json.Marshal(map[string]any{
		"protocol": "taskdeck.patch",
		"version":  1,
		"type":     "command",
		"seq":      seq,
		"command":  "queue_delete",
		"payload": map[string]any{
			"prompt_id":   req.PromptID,
			"mutation_id": mutationID,
			"index":       req.Index,
		},
	})
	if err != nil {
		return nil, "", err
	}
	return command, mutationID, nil
}

type patchResumeActionRequest struct {
	PromptID      string `json:"prompt_id"`
	Action        string `json:"action"`
	FailedIndexes []int  `json:"failed_indexes,omitempty"`
}

func buildPatchResumeActionCommand(state session.ProtocolState, req patchResumeActionRequest) ([]byte, error) {
	if !state.CommandsEnabled {
		return nil, fmt.Errorf("Patch protocol command channel is not enabled")
	}
	if len(state.Prompt) == 0 {
		return nil, fmt.Errorf("Patch session has no active prompt")
	}
	var prompt struct {
		Protocol    string   `json:"protocol"`
		Version     int      `json:"version"`
		Type        string   `json:"type"`
		PromptID    string   `json:"prompt_id"`
		PromptKind  string   `json:"prompt_kind"`
		Actions     []string `json:"actions"`
		FailedItems []struct {
			Index      int  `json:"index"`
			CanRetry   bool `json:"can_retry"`
			CanCollect bool `json:"can_collect"`
			CanDelete  bool `json:"can_delete"`
		} `json:"failed_items"`
		Constraints struct {
			SelectionActions []string `json:"selection_actions"`
		} `json:"constraints"`
	}
	if err := json.Unmarshal(state.Prompt, &prompt); err != nil {
		return nil, fmt.Errorf("invalid active Patch Resume prompt: %w", err)
	}
	if prompt.Protocol != "taskdeck.patch" || prompt.Version != 1 || prompt.Type != "prompt" || prompt.PromptKind != "resume_action" {
		return nil, fmt.Errorf("unsupported active Patch Resume prompt")
	}
	req.PromptID = strings.TrimSpace(req.PromptID)
	if req.PromptID == "" || req.PromptID != prompt.PromptID {
		return nil, fmt.Errorf("Resume action does not match the active prompt")
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	switch action {
	case "all", "failed", "remaining", "collect_failed", "delete_failed", "history", "normal":
	default:
		return nil, fmt.Errorf("unsupported Patch Resume action %q", action)
	}
	advertised := false
	for _, value := range prompt.Actions {
		if action == strings.ToLower(strings.TrimSpace(value)) {
			advertised = true
			break
		}
	}
	if !advertised {
		return nil, fmt.Errorf("Patch Resume action %q is not available", action)
	}
	selectionAction := false
	for _, value := range prompt.Constraints.SelectionActions {
		if action == strings.ToLower(strings.TrimSpace(value)) {
			selectionAction = true
			break
		}
	}
	payload := map[string]any{"prompt_id": req.PromptID, "action": action}
	if selectionAction {
		if len(req.FailedIndexes) == 0 || len(req.FailedIndexes) > 4096 {
			return nil, fmt.Errorf("Patch Resume action %q requires a bounded non-empty failed_indexes array", action)
		}
		valid := make(map[int]bool, len(prompt.FailedItems))
		for _, item := range prompt.FailedItems {
			allowed := false
			switch action {
			case "failed":
				allowed = item.CanRetry
			case "collect_failed":
				allowed = item.CanCollect
			case "delete_failed":
				allowed = item.CanDelete
			}
			if item.Index > 0 && allowed {
				valid[item.Index] = true
			}
		}
		seen := make(map[int]bool, len(req.FailedIndexes))
		indexes := make([]int, 0, len(req.FailedIndexes))
		for _, index := range req.FailedIndexes {
			if !valid[index] {
				return nil, fmt.Errorf("Patch Resume failed index is unavailable for %s: %d", action, index)
			}
			if !seen[index] {
				seen[index] = true
				indexes = append(indexes, index)
			}
		}
		payload["failed_indexes"] = indexes
	} else if len(req.FailedIndexes) != 0 {
		return nil, fmt.Errorf("Patch Resume action %q must not include failed_indexes", action)
	}
	seq := time.Now().UnixNano()
	if seq < 1 {
		seq = 1
	}
	return json.Marshal(map[string]any{
		"protocol": "taskdeck.patch",
		"version":  1,
		"type":     "command",
		"seq":      seq,
		"command":  "resume_action",
		"payload":  payload,
	})
}

type patchHistoryDetailRequest struct {
	PromptID string `json:"prompt_id"`
	RunID    string `json:"run_id"`
}

func buildPatchHistoryDetailCommand(state session.ProtocolState, req patchHistoryDetailRequest) ([]byte, error) {
	if !state.CommandsEnabled {
		return nil, fmt.Errorf("Patch protocol command channel is not enabled")
	}
	if len(state.Prompt) == 0 {
		return nil, fmt.Errorf("Patch session has no active prompt")
	}
	var prompt struct {
		Protocol   string   `json:"protocol"`
		Version    int      `json:"version"`
		Type       string   `json:"type"`
		PromptID   string   `json:"prompt_id"`
		PromptKind string   `json:"prompt_kind"`
		Actions    []string `json:"actions"`
		Runs       []struct {
			RunID string `json:"run_id"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(state.Prompt, &prompt); err != nil {
		return nil, fmt.Errorf("invalid active Patch History prompt: %w", err)
	}
	if prompt.Protocol != "taskdeck.patch" || prompt.Version != 1 || prompt.Type != "prompt" || prompt.PromptKind != "history_action" {
		return nil, fmt.Errorf("unsupported active Patch History prompt")
	}
	req.PromptID = strings.TrimSpace(req.PromptID)
	if req.PromptID == "" || req.PromptID != prompt.PromptID {
		return nil, fmt.Errorf("History detail does not match the active prompt")
	}
	detailAdvertised := false
	for _, value := range prompt.Actions {
		if strings.EqualFold(strings.TrimSpace(value), "detail") {
			detailAdvertised = true
			break
		}
	}
	if !detailAdvertised {
		return nil, fmt.Errorf("Patch History detail is not available")
	}
	req.RunID = strings.TrimSpace(req.RunID)
	if req.RunID == "" || len(req.RunID) > 128 {
		return nil, fmt.Errorf("Patch History run_id is invalid")
	}
	runAvailable := false
	for _, row := range prompt.Runs {
		if strings.TrimSpace(row.RunID) == req.RunID {
			runAvailable = true
			break
		}
	}
	if !runAvailable {
		return nil, fmt.Errorf("Patch History run_id is not available in the active prompt")
	}
	seq := time.Now().UnixNano()
	if seq < 1 {
		seq = 1
	}
	return json.Marshal(map[string]any{
		"protocol": "taskdeck.patch", "version": 1, "type": "command", "seq": seq,
		"command": "history_detail",
		"payload": map[string]any{"prompt_id": req.PromptID, "run_id": req.RunID},
	})
}

type patchHistoryManageRequest struct {
	PromptID  string `json:"prompt_id"`
	Action    string `json:"action"`
	RunID     string `json:"run_id"`
	Confirmed bool   `json:"confirmed,omitempty"`
}

func newPatchHistoryManagementID() (string, error) {
	var raw [12]byte
	if _, err := cryptorand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate Patch History management id: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}

func buildPatchHistoryManageCommand(state session.ProtocolState, req patchHistoryManageRequest) ([]byte, string, error) {
	if !state.CommandsEnabled {
		return nil, "", fmt.Errorf("Patch protocol command channel is not enabled")
	}
	if len(state.Prompt) == 0 {
		return nil, "", fmt.Errorf("Patch session has no active prompt")
	}
	var prompt struct {
		Protocol   string   `json:"protocol"`
		Version    int      `json:"version"`
		Type       string   `json:"type"`
		PromptID   string   `json:"prompt_id"`
		PromptKind string   `json:"prompt_kind"`
		Actions    []string `json:"actions"`
		Runs       []struct {
			RunID   string   `json:"run_id"`
			Actions []string `json:"actions"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(state.Prompt, &prompt); err != nil {
		return nil, "", fmt.Errorf("invalid active Patch History prompt: %w", err)
	}
	if prompt.Protocol != "taskdeck.patch" || prompt.Version != 1 || prompt.Type != "prompt" || prompt.PromptKind != "history_action" {
		return nil, "", fmt.Errorf("unsupported active Patch History prompt")
	}
	req.PromptID = strings.TrimSpace(req.PromptID)
	if req.PromptID == "" || req.PromptID != prompt.PromptID {
		return nil, "", fmt.Errorf("History management does not match the active prompt")
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	switch action {
	case "pin", "unpin", "delete", "export":
	default:
		return nil, "", fmt.Errorf("unsupported Patch History management action %q", action)
	}
	topLevel := false
	for _, value := range prompt.Actions {
		if strings.EqualFold(strings.TrimSpace(value), action) {
			topLevel = true
			break
		}
	}
	if !topLevel {
		return nil, "", fmt.Errorf("Patch History management action %q is not advertised", action)
	}
	req.RunID = strings.TrimSpace(req.RunID)
	if req.RunID == "" || len(req.RunID) > 128 {
		return nil, "", fmt.Errorf("Patch History run_id is invalid")
	}
	runAllowed := false
	for _, row := range prompt.Runs {
		if strings.TrimSpace(row.RunID) != req.RunID {
			continue
		}
		for _, value := range row.Actions {
			if strings.EqualFold(strings.TrimSpace(value), action) {
				runAllowed = true
				break
			}
		}
		break
	}
	if !runAllowed {
		return nil, "", fmt.Errorf("Patch History action %q is unavailable for run %s", action, req.RunID)
	}
	if action == "delete" && !req.Confirmed {
		return nil, "", fmt.Errorf("Patch History delete requires explicit confirmation")
	}
	managementID, err := newPatchHistoryManagementID()
	if err != nil {
		return nil, "", err
	}
	seq := time.Now().UnixNano()
	if seq < 1 {
		seq = 1
	}
	command, err := json.Marshal(map[string]any{
		"protocol": "taskdeck.patch", "version": 1, "type": "command", "seq": seq,
		"command": "history_manage",
		"payload": map[string]any{
			"prompt_id":     req.PromptID,
			"management_id": managementID,
			"action":        action,
			"run_id":        req.RunID,
		},
	})
	if err != nil {
		return nil, "", err
	}
	return command, managementID, nil
}

type patchHistoryCleanupRequest struct {
	PromptID         string `json:"prompt_id"`
	OlderThanDays    int    `json:"older_than_days"`
	Confirmed        bool   `json:"confirmed"`
	PreviewCleanupID string `json:"preview_cleanup_id,omitempty"`
}

func newPatchHistoryCleanupID() (string, error) {
	var raw [12]byte
	if _, err := cryptorand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate Patch History cleanup id: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}

func buildPatchHistoryCleanupCommand(state session.ProtocolState, req patchHistoryCleanupRequest) ([]byte, string, error) {
	if !state.CommandsEnabled {
		return nil, "", fmt.Errorf("Patch protocol command channel is not enabled")
	}
	if len(state.Prompt) == 0 {
		return nil, "", fmt.Errorf("Patch session has no active prompt")
	}
	var prompt struct {
		Protocol    string   `json:"protocol"`
		Version     int      `json:"version"`
		Type        string   `json:"type"`
		PromptID    string   `json:"prompt_id"`
		PromptKind  string   `json:"prompt_kind"`
		Actions     []string `json:"actions"`
		Constraints struct {
			DestructiveActions []string `json:"destructive_actions"`
			Cleanup            struct {
				AgePolicy string `json:"age_policy"`
				MinDays   int    `json:"min_days"`
				MaxDays   int    `json:"max_days"`
			} `json:"cleanup"`
		} `json:"constraints"`
	}
	if err := json.Unmarshal(state.Prompt, &prompt); err != nil {
		return nil, "", fmt.Errorf("invalid active Patch History prompt: %w", err)
	}
	if prompt.Protocol != "taskdeck.patch" || prompt.Version != 1 || prompt.Type != "prompt" || prompt.PromptKind != "history_action" {
		return nil, "", fmt.Errorf("unsupported active Patch History prompt")
	}
	req.PromptID = strings.TrimSpace(req.PromptID)
	if req.PromptID == "" || req.PromptID != prompt.PromptID {
		return nil, "", fmt.Errorf("History cleanup does not match the active prompt")
	}
	cleanupAdvertised := false
	for _, value := range prompt.Actions {
		if strings.EqualFold(strings.TrimSpace(value), "cleanup") {
			cleanupAdvertised = true
			break
		}
	}
	if !cleanupAdvertised {
		return nil, "", fmt.Errorf("Patch History cleanup is not advertised")
	}
	destructiveAdvertised := false
	for _, value := range prompt.Constraints.DestructiveActions {
		if strings.EqualFold(strings.TrimSpace(value), "cleanup") {
			destructiveAdvertised = true
			break
		}
	}
	if !destructiveAdvertised {
		return nil, "", fmt.Errorf("Patch History cleanup destructive capability is not advertised")
	}
	if strings.TrimSpace(prompt.Constraints.Cleanup.AgePolicy) != "remove_unpinned_older_than_days" ||
		prompt.Constraints.Cleanup.MinDays < 1 || prompt.Constraints.Cleanup.MaxDays < prompt.Constraints.Cleanup.MinDays {
		return nil, "", fmt.Errorf("Patch History age cleanup policy is invalid")
	}
	if req.OlderThanDays < prompt.Constraints.Cleanup.MinDays || req.OlderThanDays > prompt.Constraints.Cleanup.MaxDays {
		return nil, "", fmt.Errorf("Patch History older_than_days is outside the advertised range")
	}

	payload := map[string]any{
		"prompt_id":       req.PromptID,
		"confirmed":       req.Confirmed,
		"older_than_days": req.OlderThanDays,
	}
	if req.Confirmed {
		req.PreviewCleanupID = strings.TrimSpace(req.PreviewCleanupID)
		preview := state.HistoryCleanup
		if req.PreviewCleanupID == "" || preview == nil ||
			preview.Mode != "preview" ||
			preview.Policy != "remove_unpinned_older_than_days" ||
			preview.PromptID != req.PromptID ||
			preview.CleanupID != req.PreviewCleanupID ||
			preview.OlderThanDays != req.OlderThanDays ||
			preview.CutoffAt == "" || preview.CandidateDigest == "" {
			return nil, "", fmt.Errorf("Patch History cleanup confirmation requires the current matching preview")
		}
		payload["preview_cleanup_id"] = preview.CleanupID
		payload["cutoff_at"] = preview.CutoffAt
		payload["candidate_digest"] = preview.CandidateDigest
	} else if strings.TrimSpace(req.PreviewCleanupID) != "" {
		return nil, "", fmt.Errorf("Patch History cleanup preview must not include preview_cleanup_id")
	}

	cleanupID, err := newPatchHistoryCleanupID()
	if err != nil {
		return nil, "", err
	}
	payload["cleanup_id"] = cleanupID
	seq := time.Now().UnixNano()
	if seq < 1 {
		seq = 1
	}
	command, err := json.Marshal(map[string]any{
		"protocol": "taskdeck.patch", "version": 1, "type": "command", "seq": seq,
		"command": "history_cleanup",
		"payload": payload,
	})
	if err != nil {
		return nil, "", err
	}
	return command, cleanupID, nil
}

type patchHistorySupportRequest struct {
	PromptID  string `json:"prompt_id"`
	RunID     string `json:"run_id"`
	ItemIndex int    `json:"item_index"`
}

func newPatchHistorySupportID() (string, error) {
	var raw [12]byte
	if _, err := cryptorand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate Patch History support id: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}

func buildPatchHistorySupportCommand(state session.ProtocolState, req patchHistorySupportRequest) ([]byte, string, error) {
	if !state.CommandsEnabled {
		return nil, "", fmt.Errorf("Patch protocol command channel is not enabled")
	}
	if len(state.Prompt) == 0 {
		return nil, "", fmt.Errorf("Patch session has no active prompt")
	}
	var prompt struct {
		Protocol   string `json:"protocol"`
		Version    int    `json:"version"`
		Type       string `json:"type"`
		PromptID   string `json:"prompt_id"`
		PromptKind string `json:"prompt_kind"`
		Runs       []struct {
			RunID string `json:"run_id"`
		} `json:"runs"`
		Constraints struct {
			ItemActions []string `json:"item_actions"`
		} `json:"constraints"`
	}
	if err := json.Unmarshal(state.Prompt, &prompt); err != nil {
		return nil, "", fmt.Errorf("invalid active Patch History prompt: %w", err)
	}
	if prompt.Protocol != "taskdeck.patch" || prompt.Version != 1 || prompt.Type != "prompt" || prompt.PromptKind != "history_action" {
		return nil, "", fmt.Errorf("unsupported active Patch History prompt")
	}
	req.PromptID = strings.TrimSpace(req.PromptID)
	if req.PromptID == "" || req.PromptID != prompt.PromptID {
		return nil, "", fmt.Errorf("History support does not match the active prompt")
	}
	supportAdvertised := false
	for _, action := range prompt.Constraints.ItemActions {
		if strings.EqualFold(strings.TrimSpace(action), "support") {
			supportAdvertised = true
			break
		}
	}
	if !supportAdvertised {
		return nil, "", fmt.Errorf("Patch History support is not advertised by the active prompt")
	}
	req.RunID = strings.TrimSpace(req.RunID)
	if req.RunID == "" || len(req.RunID) > 128 {
		return nil, "", fmt.Errorf("Patch History support run_id is invalid")
	}
	runAvailable := false
	for _, row := range prompt.Runs {
		if strings.TrimSpace(row.RunID) == req.RunID {
			runAvailable = true
			break
		}
	}
	if !runAvailable {
		return nil, "", fmt.Errorf("Patch History support run_id is not available in the active prompt")
	}
	if req.ItemIndex < 1 || req.ItemIndex > 512 {
		return nil, "", fmt.Errorf("Patch History support item_index is invalid")
	}
	if len(state.HistoryReport) == 0 {
		return nil, "", fmt.Errorf("Patch History support requires the current History report")
	}
	var report struct {
		Protocol string `json:"protocol"`
		Version  int    `json:"version"`
		Type     string `json:"type"`
		PromptID string `json:"prompt_id"`
		Status   string `json:"status"`
		Run      struct {
			RunID string `json:"run_id"`
		} `json:"run"`
		Items []struct {
			Index   int      `json:"index"`
			Actions []string `json:"actions"`
		} `json:"items"`
	}
	if err := json.Unmarshal(state.HistoryReport, &report); err != nil {
		return nil, "", fmt.Errorf("invalid current Patch History report: %w", err)
	}
	if report.Protocol != "taskdeck.patch" || report.Version != 1 || report.Type != "history_report" ||
		strings.TrimSpace(report.PromptID) != req.PromptID ||
		strings.ToLower(strings.TrimSpace(report.Status)) != "available" ||
		strings.TrimSpace(report.Run.RunID) != req.RunID {
		return nil, "", fmt.Errorf("Patch History support requires the current report for the requested run")
	}
	itemAllowed := false
	for _, item := range report.Items {
		if item.Index != req.ItemIndex {
			continue
		}
		for _, action := range item.Actions {
			if strings.EqualFold(strings.TrimSpace(action), "support") {
				itemAllowed = true
				break
			}
		}
		break
	}
	if !itemAllowed {
		return nil, "", fmt.Errorf("Patch History support item is not available in the current report")
	}
	supportID, err := newPatchHistorySupportID()
	if err != nil {
		return nil, "", err
	}
	seq := time.Now().UnixNano()
	if seq < 1 {
		seq = 1
	}
	command, err := json.Marshal(map[string]any{
		"protocol": "taskdeck.patch", "version": 1, "type": "command", "seq": seq,
		"command": "history_support",
		"payload": map[string]any{
			"prompt_id":  req.PromptID,
			"support_id": supportID,
			"run_id":     req.RunID,
			"item_index": req.ItemIndex,
		},
	})
	if err != nil {
		return nil, "", err
	}
	return command, supportID, nil
}

func workspaceTerminalExecution(workspace string) (tasks.Execution, error) {
	candidates := []string{strings.TrimSpace(os.Getenv("SHELL")), "/bin/bash", "/bin/sh"}
	seen := make(map[string]bool, len(candidates))
	for _, candidate := range candidates {
		if candidate == "" || seen[candidate] {
			continue
		}
		seen[candidate] = true
		shell, err := exec.LookPath(candidate)
		if err != nil {
			continue
		}
		spec, err := tasks.ResolveExecution(tasks.Task{
			Label:   "Terminal",
			Detail:  "Shell tương tác tại thư mục gốc project",
			Type:    "process",
			Command: shell,
		}, workspace)
		if err != nil {
			return tasks.Execution{}, err
		}
		spec.TargetType = "local"
		_ = configureTerminalShellIntegration(&spec)
		return spec, nil
	}
	return tasks.Execution{}, fmt.Errorf("không tìm thấy shell tương tác ($SHELL, /bin/bash hoặc /bin/sh)")
}

func (s *Server) sessionItem(w http.ResponseWriter, r *http.Request) {
	tail := strings.TrimPrefix(r.URL.Path, "/api/sessions/")
	parts := strings.Split(strings.Trim(tail, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	id := parts[0]
	if len(parts) > 2 {
		http.NotFound(w, r)
		return
	}
	action := ""
	if len(parts) == 2 {
		action = parts[1]
	}
	if !s.authorizeSharedSessionItem(w, r, id, action) {
		return
	}
	if len(parts) == 1 {
		switch r.Method {
		case http.MethodGet:
			meta, ok := s.Sessions.Metadata(id)
			if !ok {
				http.NotFound(w, r)
				return
			}
			writeJSON(w, http.StatusOK, s.withStoredTitle(meta))
		case http.MethodDelete:
			if err := s.Sessions.Remove(id); err != nil {
				http.Error(w, err.Error(), http.StatusConflict)
				return
			}
			s.releaseSharedMutationForSession(id)
			s.auditSharedSuccess(r, "session.delete", "session", id, nil)
			if err := removeStoredSessionTitle(s.Workspace, id); err != nil && s.Log != nil {
				s.Log.Printf("session title cleanup warning: %v", err)
			}
			if err := removeBroadcastSession(s.Workspace, id); err != nil && s.Log != nil {
				s.Log.Printf("broadcast assignment cleanup warning: %v", err)
			}
			if err := removeTerminalHistorySession(s.Workspace, id); err != nil && s.Log != nil {
				s.Log.Printf("terminal history cleanup warning: %v", err)
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
		return
	}

	switch parts[1] {
	case "cwd":
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		meta, ok := s.Sessions.Metadata(id)
		if !ok {
			http.NotFound(w, r)
			return
		}
		localTerminal := meta.Kind == tasks.SessionKindTerminal && meta.TaskID == 0 && !strings.EqualFold(strings.TrimSpace(meta.TargetType), "ssh") && strings.TrimSpace(meta.TargetProfileID) == ""
		if !localTerminal {
			writeJSON(w, http.StatusOK, map[string]any{"local": false, "cwd": ""})
			return
		}
		cwd, err := s.Sessions.CurrentCwd(id)
		if err != nil || strings.TrimSpace(cwd) == "" {
			cwd = meta.Cwd
		}
		cwd = strings.TrimSpace(cwd)
		if cwd != "" {
			cwd = filepath.Clean(cwd)
		}
		writeJSON(w, http.StatusOK, map[string]any{"local": true, "cwd": cwd})
	case "completion-paths":
		s.sessionCompletionPaths(w, r, id)
	case "clone":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		cloner, ok := s.Sessions.(session.TerminalCloner)
		if !ok || !cloner.SupportsTerminalClone() {
			http.Error(w, "terminal cloning is unavailable; restart TaskDeck/session broker", http.StatusServiceUnavailable)
			return
		}
		options, ok := s.terminalCloneOptions(w, r)
		if !ok {
			return
		}
		meta, err := cloner.CloneTerminal(id, options)
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		s.auditSharedSessionStart(r, meta, map[string]any{
			"cloned_from": id,
			"cwd":         meta.Cwd,
		})
		writeJSON(w, http.StatusCreated, s.withStoredTitle(meta))
	case "stop":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if err := s.Sessions.Stop(id); err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		meta, _ := s.Sessions.Metadata(id)
		s.releaseSharedMutationForSession(id)
		s.auditSharedSuccess(r, "session.stop", "session", id, map[string]any{"kind": meta.Kind})
		writeJSON(w, http.StatusOK, s.withStoredTitle(meta))
	case "title":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Title string `json:"title"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		meta, ok := s.Sessions.Metadata(id)
		if !ok {
			http.NotFound(w, r)
			return
		}
		title := session.NormalizeTitle(req.Title)
		if err := setStoredSessionTitle(s.Workspace, id, title); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		syncToSession := true
		if capability, ok := s.Sessions.(interface{ SupportsSessionTitle() bool }); ok && !capability.SupportsSessionTitle() {
			syncToSession = false
		}
		if syncToSession {
			if updated, err := s.Sessions.SetTitle(id, title); err != nil {
				if s.Log != nil {
					s.Log.Printf("session title broker sync warning id=%s: %v", id, err)
				}
			} else {
				meta = updated
			}
		}
		meta.Title = title
		s.auditSharedSuccess(r, "session.title", "session", id, map[string]any{"kind": meta.Kind})
		writeJSON(w, http.StatusOK, meta)
	case "mutation-lock":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		meta, ok := s.Sessions.Metadata(id)
		if !ok || meta.Kind != tasks.SessionKindPatch {
			http.Error(w, "Patch session not found", http.StatusNotFound)
			return
		}
		_, ok = s.ensureSharedPatchMutationForSession(w, r, id)
		if !ok {
			return
		}
		s.auditSharedSuccess(r, "patch.mutation_lock", "session", id, map[string]any{"reason": "interactive_terminal_fallback"})
		writeJSON(w, http.StatusOK, map[string]bool{"locked": true})
	case "prompt-response":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		provider, ok := s.Sessions.(session.ProtocolStateProvider)
		if !ok {
			http.Error(w, "Patch protocol state is unavailable", http.StatusConflict)
			return
		}
		writer, ok := s.Sessions.(session.ProtocolCommandWriter)
		if !ok {
			http.Error(w, "Patch protocol commands are unavailable", http.StatusConflict)
			return
		}
		state, err := provider.ProtocolState(id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		if !state.CommandsEnabled {
			http.Error(w, "Patch protocol command channel is not enabled", http.StatusConflict)
			return
		}
		var req patchPromptResponseRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			http.Error(w, "invalid prompt response JSON", http.StatusBadRequest)
			return
		}
		command, err := buildPatchPromptResponseCommand(state, req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		var releaseWorkGate func()
		if strings.EqualFold(req.Action, "select") {
			workKind, kindErr := patchSelectedWorkKind(state, req.Indexes)
			if kindErr != nil {
				http.Error(w, kindErr.Error(), http.StatusConflict)
				return
			}
			releaseWorkGate, kindErr = s.reservePatchWorkKind(id, workKind)
			if kindErr != nil {
				http.Error(w, kindErr.Error(), http.StatusConflict)
				return
			}
			defer releaseWorkGate()
		}
		var mutationLease sharedMutationLease
		if patchPromptResponseRequiresWorkspaceMutation(state, req) {
			var ok bool
			mutationLease, ok = s.ensureSharedPatchMutationForSession(w, r, id)
			if !ok {
				if releaseWorkGate != nil {
					delete(patchWorkReserved, id)
				}
				return
			}
		}
		if err := writer.ProtocolCommand(id, command); err != nil {
			if releaseWorkGate != nil {
				delete(patchWorkReserved, id)
			}
			s.releaseSharedMutation(mutationLease)
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		s.auditSharedSuccess(r, "patch.prompt_response", "session", id, map[string]any{
			"workspace_mutation_lock": mutationLease.token != "",
		})
		writeJSON(w, http.StatusOK, map[string]bool{"accepted": true})
	case "parallel-collect":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		provider, ok := s.Sessions.(session.ProtocolStateProvider)
		if !ok {
			http.Error(w, "Patch protocol state is unavailable", http.StatusConflict)
			return
		}
		writer, ok := s.Sessions.(session.ProtocolCommandWriter)
		if !ok {
			http.Error(w, "Patch protocol commands are unavailable", http.StatusConflict)
			return
		}
		state, err := provider.ProtocolState(id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		var req patchParallelCollectRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			http.Error(w, "invalid parallel COLLECT JSON", http.StatusBadRequest)
			return
		}
		items, err := patchParallelCollectItems(state, req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		type collectPlan struct {
			item patchParallelCollectItem
			spec tasks.Execution
		}
		plans := make([]collectPlan, 0, len(items))
		principal, _ := PrincipalFromContext(r.Context())
		for _, item := range items {
			spec, err := patchCollectExecution(s.Workspace, item.Name)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			nimLocal:="0";if !s.Config.SharedServerEnabled{nimLocal="1"}
			if err:=tasks.ApplyEnvironmentOverrides(&spec,map[string]string{"TASKDECK_NIM_GATEWAY_LOCAL":nimLocal});err!=nil{http.Error(w,err.Error(),500);return}
			if s.Config.SharedServerEnabled {
				stampSharedSession(principal, &spec, tasks.SessionKindPatch)
			}
			plans = append(plans, collectPlan{item: item, spec: spec})
		}
		cancel, err := buildPatchPromptResponseCommand(state, patchPromptResponseRequest{PromptID: req.PromptID, Action: "cancel"})
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		releaseWorkGate, gateErr := s.reservePatchWorkKind(id, "COLLECT")
		if gateErr != nil {
			http.Error(w, gateErr.Error(), http.StatusConflict)
			return
		}
		defer releaseWorkGate()
		if err := writer.ProtocolCommand(id, cancel); err != nil {
			delete(patchWorkReserved, id)
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		results := make([]patchParallelCollectLaunch, 0, len(plans))
		for _, plan := range plans {
			meta, startErr := s.Sessions.Start(plan.spec)
			if startErr != nil {
				results = append(results, patchParallelCollectLaunch{Index: plan.item.Index, Name: plan.item.Name, Error: startErr.Error()})
				continue
			}
			metaCopy := meta
			s.auditSharedSessionStart(r, metaCopy, map[string]any{"parent_session_id": id, "parallel_collect": true})
			results = append(results, patchParallelCollectLaunch{Index: plan.item.Index, Name: plan.item.Name, Session: &metaCopy})
		}
		s.auditSharedSuccess(r, "patch.parallel_collect", "session", id, map[string]any{"run_count": len(results)})
		writeJSON(w, http.StatusCreated, map[string]any{"accepted": true, "runs": results})
	case "item-action":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		provider, ok := s.Sessions.(session.ProtocolStateProvider)
		if !ok {
			http.Error(w, "Patch protocol state is unavailable", http.StatusConflict)
			return
		}
		writer, ok := s.Sessions.(session.ProtocolCommandWriter)
		if !ok {
			http.Error(w, "Patch protocol commands are unavailable", http.StatusConflict)
			return
		}
		state, err := provider.ProtocolState(id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		var req patchItemActionRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			http.Error(w, "invalid Patch item action JSON", http.StatusBadRequest)
			return
		}
		command, actionID, err := buildPatchItemActionCommand(state, req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		if err := writer.ProtocolCommand(id, command); err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		s.auditSharedSuccess(r, "patch.item_action", "session", id, map[string]any{"action_id": actionID})
		writeJSON(w, http.StatusOK, map[string]any{"accepted": true, "action_id": actionID})
	case "queue-delete":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		provider, ok := s.Sessions.(session.ProtocolStateProvider)
		if !ok {
			http.Error(w, "Patch protocol state is unavailable", http.StatusConflict)
			return
		}
		writer, ok := s.Sessions.(session.ProtocolCommandWriter)
		if !ok {
			http.Error(w, "Patch protocol commands are unavailable", http.StatusConflict)
			return
		}
		state, err := provider.ProtocolState(id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		var req patchQueueDeleteRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			http.Error(w, "invalid Patch Queue delete JSON", http.StatusBadRequest)
			return
		}
		command, mutationID, err := buildPatchQueueDeleteCommand(state, req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		if err := writer.ProtocolCommand(id, command); err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		s.auditSharedSuccess(r, "patch.queue_delete", "session", id, map[string]any{"mutation_id": mutationID})
		writeJSON(w, http.StatusOK, map[string]any{"accepted": true, "mutation_id": mutationID})
	case "resume-action":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		provider, ok := s.Sessions.(session.ProtocolStateProvider)
		if !ok {
			http.Error(w, "Patch protocol state is unavailable", http.StatusConflict)
			return
		}
		writer, ok := s.Sessions.(session.ProtocolCommandWriter)
		if !ok {
			http.Error(w, "Patch protocol commands are unavailable", http.StatusConflict)
			return
		}
		state, err := provider.ProtocolState(id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		var req patchResumeActionRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			http.Error(w, "invalid Patch Resume action JSON", http.StatusBadRequest)
			return
		}
		command, err := buildPatchResumeActionCommand(state, req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		var mutationLease sharedMutationLease
		if patchResumeActionRequiresWorkspaceMutation(req) {
			var ok bool
			mutationLease, ok = s.ensureSharedPatchMutationForSession(w, r, id)
			if !ok {
				return
			}
		}
		if err := writer.ProtocolCommand(id, command); err != nil {
			s.releaseSharedMutation(mutationLease)
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		s.auditSharedSuccess(r, "patch.resume_action", "session", id, map[string]any{
			"workspace_mutation_lock": mutationLease.token != "",
		})
		writeJSON(w, http.StatusOK, map[string]bool{"accepted": true})
	case "history-cleanup":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		provider, ok := s.Sessions.(session.ProtocolStateProvider)
		if !ok {
			http.Error(w, "Patch protocol state is unavailable", http.StatusConflict)
			return
		}
		writer, ok := s.Sessions.(session.ProtocolCommandWriter)
		if !ok {
			http.Error(w, "Patch protocol commands are unavailable", http.StatusConflict)
			return
		}
		state, err := provider.ProtocolState(id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		var req patchHistoryCleanupRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			http.Error(w, "invalid Patch History cleanup JSON", http.StatusBadRequest)
			return
		}
		command, cleanupID, err := buildPatchHistoryCleanupCommand(state, req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		if err := writer.ProtocolCommand(id, command); err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		s.auditSharedSuccess(r, "patch.history_cleanup", "session", id, map[string]any{"cleanup_id": cleanupID})
		writeJSON(w, http.StatusOK, map[string]any{"accepted": true, "cleanup_id": cleanupID})
	case "history-support":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		provider, ok := s.Sessions.(session.ProtocolStateProvider)
		if !ok {
			http.Error(w, "Patch protocol state is unavailable", http.StatusConflict)
			return
		}
		writer, ok := s.Sessions.(session.ProtocolCommandWriter)
		if !ok {
			http.Error(w, "Patch protocol commands are unavailable", http.StatusConflict)
			return
		}
		state, err := provider.ProtocolState(id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		var req patchHistorySupportRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			http.Error(w, "invalid Patch History support JSON", http.StatusBadRequest)
			return
		}
		command, supportID, err := buildPatchHistorySupportCommand(state, req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		if err := writer.ProtocolCommand(id, command); err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		s.auditSharedSuccess(r, "patch.history_support", "session", id, map[string]any{"support_id": supportID})
		writeJSON(w, http.StatusOK, map[string]any{"accepted": true, "support_id": supportID})
	case "history-manage":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		provider, ok := s.Sessions.(session.ProtocolStateProvider)
		if !ok {
			http.Error(w, "Patch protocol state is unavailable", http.StatusConflict)
			return
		}
		writer, ok := s.Sessions.(session.ProtocolCommandWriter)
		if !ok {
			http.Error(w, "Patch protocol commands are unavailable", http.StatusConflict)
			return
		}
		state, err := provider.ProtocolState(id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		var req patchHistoryManageRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			http.Error(w, "invalid Patch History management JSON", http.StatusBadRequest)
			return
		}
		command, managementID, err := buildPatchHistoryManageCommand(state, req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		if err := writer.ProtocolCommand(id, command); err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		s.auditSharedSuccess(r, "patch.history_manage", "session", id, map[string]any{"management_id": managementID})
		writeJSON(w, http.StatusOK, map[string]any{"accepted": true, "management_id": managementID})
	case "history-detail":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		provider, ok := s.Sessions.(session.ProtocolStateProvider)
		if !ok {
			http.Error(w, "Patch protocol state is unavailable", http.StatusConflict)
			return
		}
		writer, ok := s.Sessions.(session.ProtocolCommandWriter)
		if !ok {
			http.Error(w, "Patch protocol commands are unavailable", http.StatusConflict)
			return
		}
		state, err := provider.ProtocolState(id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		var req patchHistoryDetailRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			http.Error(w, "invalid Patch History detail JSON", http.StatusBadRequest)
			return
		}
		command, err := buildPatchHistoryDetailCommand(state, req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		if err := writer.ProtocolCommand(id, command); err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"accepted": true})
	case "protocol":
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		provider, ok := s.Sessions.(session.ProtocolStateProvider)
		if !ok {
			writeJSON(w, http.StatusOK, session.ProtocolState{Available: false})
			return
		}
		state, err := provider.ProtocolState(id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		writeJSON(w, http.StatusOK, state)
	case "resize":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Rows uint16 `json:"rows"`
			Cols uint16 `json:"cols"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}
		if err := s.Sessions.Resize(id, req.Rows, req.Cols); err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case "ws":
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		s.sessionWebSocket(w, r, id)
	default:
		http.NotFound(w, r)
	}
}

// Only opted-in browser clients receive the text marker; legacy WebSocket
// consumers retain the exact binary-only backlog/stream protocol.
func writeTerminalWebSocketBacklog(ctx context.Context, conn *websocket.Conn, r *http.Request, backlog []byte) error {
	if len(backlog) == 0 {
		return nil
	}
	if r.URL.Query().Get("terminal_replay") == "1" {
		if err := conn.Write(ctx, websocket.MessageText, []byte("taskdeck:terminal-backlog-v1")); err != nil {
			return err
		}
	}
	return conn.Write(ctx, websocket.MessageBinary, backlog)
}

func (s *Server) sessionWebSocket(w http.ResponseWriter, r *http.Request, id string) {
	if s.Config.SharedServerEnabled {
		s.sharedSessionWebSocket(w, r, id)
		return
	}
	leaseToken := strings.TrimSpace(r.URL.Query().Get("lease"))
	revoked, ok := s.browserLeaseState().watch(leaseToken)
	if !ok {
		writeLeaseRevoked(w)
		return
	}
	backlog, stream, unsubscribe, err := s.Sessions.Subscribe(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	defer unsubscribe()
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	conn.SetReadLimit(32 << 10)
	defer conn.Close(websocket.StatusNormalClosure, "session closed")
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	if err := writeTerminalWebSocketBacklog(ctx, conn, r, backlog); err != nil {
		return
	}
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		for {
			_, data, err := conn.Read(ctx)
			if err != nil {
				return
			}
			if !s.browserLeaseState().valid(leaseToken) {
				return
			}
			_ = s.Sessions.Input(id, data)
		}
	}()
	for {
		select {
		case <-revoked:
			_ = conn.Close(websocket.StatusPolicyViolation, "browser control lease revoked")
			return
		case <-readDone:
			return
		case data, ok := <-stream:
			if !ok {
				return
			}
			if err := conn.Write(ctx, websocket.MessageBinary, data); err != nil {
				return
			}
		}
	}
}

func (s *Server) sharedSessionWebSocket(w http.ResponseWriter, r *http.Request, id string) {
 principal, ok := PrincipalFromContext(r.Context())
 binding, bound := r.Context().Value(agentBrowserSessionContextKey{}).(agentBrowserSessionBinding)
 if !ok || !bound || binding.userID != principal.UserID || binding.projectID != principal.ProjectID {
  sharedAuthError(w, identity.ErrUnauthenticated)
  return
 }
 s.serveSharedSessionWebSocket(w, r, id, func(ctx context.Context) (identity.Principal, bool) {
  return s.sharedSocketPrincipal(ctx, binding)
 })
}

func (s *Server) serveSharedSessionWebSocket(w http.ResponseWriter, r *http.Request, id string, resolve func(context.Context) (identity.Principal, bool)) {
 principal, ok := resolve(r.Context())
 if !ok {
  sharedAuthError(w, identity.ErrUnauthenticated)
  return
 }
 meta, ok := s.Sessions.Metadata(id)
 if !ok || sharedAgentNativePatch(meta) || !sharedSessionVisible(principal, meta) {
  writePermissionDenied(w)
  return
 }
 // Never silently upgrade an existing read-only connection to controller.
 canControl := sharedSessionControlAllowed(principal, meta)
 authorize := func(ctx context.Context, control bool) (identity.Principal, bool) {
  current, valid := resolve(ctx)
  if !valid || current.UserID != principal.UserID || current.ProjectID != principal.ProjectID {
   return identity.Principal{}, false
  }
  target, exists := s.Sessions.Metadata(id)
  if !exists || target.ID != meta.ID || target.ProjectID != meta.ProjectID ||
   target.OwnerUserID != meta.OwnerUserID || target.Kind != meta.Kind ||
   sharedAgentNativePatch(target) || !sharedSessionVisible(current, target) {
   return identity.Principal{}, false
  }
  return current, !control || (canControl && sharedSessionControlAllowed(current, target))
 }
 backlog, stream, unsubscribe, err := s.Sessions.Subscribe(id)
 if err != nil {
  http.Error(w, err.Error(), http.StatusNotFound)
  return
 }
 defer unsubscribe()
 if _, allowed := authorize(r.Context(), false); !allowed {
  writePermissionDenied(w)
  return
 }
 conn, err := websocket.Accept(w, r, nil)
 if err != nil {
  return
 }
 conn.SetReadLimit(32 << 10)
 defer conn.Close(websocket.StatusNormalClosure, "session closed")
 ctx, cancel := context.WithCancel(r.Context())
 defer cancel()

 // Poll independently of terminal output, including idle connections and
 // blocked writes. Revocation cancels I/O; it never stops a shared process.
 go func() {
  ticker := time.NewTicker(2 * time.Second)
  defer ticker.Stop()
  for {
   select {
   case <-ctx.Done():
    return
   case <-ticker.C:
    if _, allowed := authorize(ctx, false); !allowed {
     cancel()
     return
    }
   }
  }
 }()
 if _, allowed := authorize(ctx, false); !allowed {
  return
 }
 if err := writeTerminalWebSocketBacklog(ctx, conn, r, backlog); err != nil {
  return
 }
 readDone := make(chan bool, 1)
 go func() {
  for {
   _, data, err := conn.Read(ctx)
   if err != nil {
    readDone <- false
    return
   }
   current, allowed := authorize(ctx, true)
   if !allowed {
    readDone <- true
    return
   }
   if meta.Kind == tasks.SessionKindPatch && !s.sharedPatchRawInputAllowed(id, current.UserID) {
    s.appendSharedAudit(r, &current, nil, "patch.raw_input", "session", id, "denied", map[string]any{
     "reason": "workspace_mutation_lock_required",
    })
    readDone <- true
    return
   }
   if ctx.Err() != nil || s.Sessions.Input(id, data) != nil {
    readDone <- false
    return
   }
  }
 }()
 for {
  select {
  case <-ctx.Done():
   return
  case controlDenied := <-readDone:
   if controlDenied {
    _ = conn.Close(websocket.StatusPolicyViolation, "session control denied")
   }
   return
  case data, ok := <-stream:
   if !ok || ctx.Err() != nil {
    return
   }
   if err := conn.Write(ctx, websocket.MessageBinary, data); err != nil {
    return
   }
  }
 }
}

func (s *Server) basicAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/health" && loopbackRemote(r.RemoteAddr) {
			next.ServeHTTP(w, r)
			return
		}
		if blocked, retry := s.authBlocked(r.RemoteAddr, time.Now()); blocked {
			writeAuthRateLimit(w, retry)
			return
		}
		user, pass, ok := r.BasicAuth()
		userMatch := constantTimeCredentialEqual(user, s.Config.Username)
		passMatch := constantTimeCredentialEqual(pass, s.Config.Password)
		if !ok || !userMatch || !passMatch {
			s.authRecordFailure(r.RemoteAddr, time.Now())
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("WWW-Authenticate", `Basic realm="VSCode Tasks Menu", charset="UTF-8"`)
			http.Error(w, "authentication required", http.StatusUnauthorized)
			return
		}
		s.authRecordSuccess(r.RemoteAddr)
		next.ServeHTTP(w, r)
	})
}

func (s *Server) sameOriginMutations(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			origin := strings.TrimSpace(r.Header.Get("Origin"))
			if origin != "" {
				parsed, err := url.Parse(origin)
				if err != nil || !strings.EqualFold(parsed.Host, r.Host) {
					http.Error(w, "cross-origin mutation rejected", http.StatusForbidden)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func securityHeaders(next http.Handler, tlsEnabled bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; connect-src 'self' ws: wss:; font-src 'self' data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		if tlsEnabled {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func RemoteWarning(cfg config.Config) string {
	if strings.HasPrefix(cfg.Bind, "127.") || cfg.Bind == "localhost" || cfg.Bind == "::1" {
		return ""
	}
	if !cfg.TLS() {
		return "SECURITY WARNING: remote access đang dùng protocol=http; Basic Auth chỉ base64 nên username/password và dữ liệu phiên có thể bị chặn đọc trên mạng. Khuyến nghị đổi server.protocol=https; nếu không cấu hình tls_cert/tls_key thì tool sẽ tự tạo self-signed certificate. Nếu dùng HTTPS reverse proxy, hãy bind tool vào loopback và vẫn giữ auth.enabled=true, hoặc cấu hình proxy tự enforce authentication."
	}
	return ""
}
