package server

import (
	"net/http"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/identity"
)

func requirePermission(permission string, next http.Handler) http.Handler {
	return requireAllPermissions([]string{permission}, next)
}

func (s *Server) requireSharedActionPermission(w http.ResponseWriter, r *http.Request, permission, action, resource string) bool {
	if !identity.KnownPermission(permission) {
		panic("unknown TaskDeck permission: " + permission)
	}
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		// Direct handler calls and future routes must not silently inherit
		// single-user privileges when shared mode is enabled. Middleware
		// remains the first line of defense, but every action gate also
		// fails closed without an authenticated project principal.
		if s.Config.SharedServerEnabled {
			sharedAuthError(w, identity.ErrUnauthenticated)
			return false
		}
		// Local single-user mode has no shared principal by design.
		return true
	}
	if principal.Allowed(permission) {
		return true
	}
	s.appendSharedAudit(r, &principal, nil, "authorization.denied", "action", resource, "denied", map[string]any{
		"action":              action,
		"required_permission": permission,
	})
	writePermissionDenied(w)
	return false
}

func requireAllPermissions(permissions []string, next http.Handler) http.Handler {
	if len(permissions) == 0 {
		panic("TaskDeck permission policy cannot be empty")
	}
	for _, permission := range permissions {
		if !identity.KnownPermission(permission) {
			panic("unknown TaskDeck permission: " + permission)
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		principal, ok := PrincipalFromContext(r.Context())
		if !ok {
			sharedAuthError(w, identity.ErrUnauthenticated)
			return
		}
		for _, permission := range permissions {
			if !principal.Allowed(permission) {
				writePermissionDenied(w)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) sharedAuthorize(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case s.internalSelfUpdateControl(r):
			// The CLI updater has no browser principal. Loopback + the private
			// daemon token authorize only handoff/detach, not update initiation.
			next.ServeHTTP(w, r)
		case sharedStaticPath(r.URL.Path):
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			next.ServeHTTP(w, r)
		case r.URL.Path == "/api/health" && r.Method == http.MethodGet && loopbackRemote(r.RemoteAddr):
			// sharedAuth deliberately permits only loopback health probes without
			// a browser session; preserve that exception through authorization.
			next.ServeHTTP(w, r)
		case r.URL.Path == "/api/browser/lease":
			next.ServeHTTP(w, r)
		case r.URL.Path == "/api/mutation-lock":
			if _, ok := PrincipalFromContext(r.Context()); !ok {
				sharedAuthError(w, identity.ErrUnauthenticated)
				return
			}
			next.ServeHTTP(w, r)
		case r.URL.Path == "/api/approvals/request":
			if _, ok := PrincipalFromContext(r.Context()); !ok {
				sharedAuthError(w, identity.ErrUnauthenticated)
				return
			}
			next.ServeHTTP(w, r)
		case r.URL.Path == "/api/state/tasks" && r.URL.Query().Get("scope") == "terminals":
			// Terminal layout is private per user; validate principal and
			// per-session ownership in terminalState, not through global tasks
			// or project settings permissions.
			if _, ok := PrincipalFromContext(r.Context()); !ok {
				sharedAuthError(w, identity.ErrUnauthenticated)
				return
			}
			next.ServeHTTP(w, r)
		case r.URL.Path == "/api/sessions":
			// Session list/create authorization depends on session metadata or
			// the requested kind and is enforced inside sessionsRoot.
			next.ServeHTTP(w, r)
		case r.URL.Path == "/api/schedules" || r.URL.Path == "/api/schedules/log" || r.URL.Path == "/api/schedules/repositories":
			// Schedule view grants only a redacted listing. Execution and
			// mutation require BOTH manage and run: there is no per-schedule
			// ownership or independent daemon privilege boundary yet.
			// Handlers enforce this after the shared login middleware.
			if _, ok := PrincipalFromContext(r.Context()); !ok {
				sharedAuthError(w, identity.ErrUnauthenticated)
				return
			}
			next.ServeHTTP(w, r)
		case r.URL.Path == "/api/terminal-history":
			// Terminal command history contains session output. Authorization
			// therefore follows the target session ownership/view/control rules
			// inside terminalHistory instead of project-wide settings permissions.
			next.ServeHTTP(w, r)
		case sharedSessionItemPath(r.URL.Path):
			// Item authorization depends on persisted ownership and is enforced
			// before sessionItem performs any operation.
			next.ServeHTTP(w, r)
		case r.URL.Path=="/api/agent/shares" || strings.HasPrefix(r.URL.Path,"/api/agent/shares/"):
			// Public conversation discovery is intentionally available to every
			// authenticated member of this project. Share mutations and import
			// have separate owner/revision and permission gates in the handler.
			if _,ok:=PrincipalFromContext(r.Context());!ok{sharedAuthError(w,identity.ErrUnauthenticated);return}
			next.ServeHTTP(w,r)
		case strings.HasPrefix(r.URL.Path, "/api/"):
			permissions := sharedRoutePermissions(r)
			principal, ok := PrincipalFromContext(r.Context())
			if !ok {
				sharedAuthError(w, identity.ErrUnauthenticated)
				return
			}
			if len(permissions) == 0 {
				s.appendSharedAudit(r, &principal, nil, "authorization.denied", "http_route", r.URL.Path, "denied", map[string]any{
					"method": r.Method,
					"reason": "unmapped_route",
				})
				writePermissionDenied(w)
				return
			}
			for _, permission := range permissions {
				if !principal.Allowed(permission) {
					s.appendSharedAudit(r, &principal, nil, "authorization.denied", "http_route", r.URL.Path, "denied", map[string]any{
						"method":              r.Method,
						"required_permission": permission,
					})
					writePermissionDenied(w)
					return
				}
			}
			next.ServeHTTP(w, r)
		default:
			next.ServeHTTP(w, r)
		}
	})
}

func sharedSessionItemPath(path string) bool {
	return strings.HasPrefix(path, "/api/sessions/")
}

func sharedRoutePermissions(r *http.Request) []string {
	path := r.URL.Path
	switch {
	case path == "/api/agent/engines":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionSettingsRead}
		}
		return nil
	case path == "/api/agent/conversations":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionSettingsRead}
		}
		if r.Method == http.MethodPost {
			return []string{identity.PermissionSettingsRead, identity.PermissionSettingsWrite}
		}
		return nil
	case strings.HasPrefix(path, "/api/agent/conversations/"):
		if r.Method == http.MethodGet {
			return []string{identity.PermissionSettingsRead}
		}
		if r.Method == http.MethodPost {
			return []string{identity.PermissionSettingsRead, identity.PermissionSettingsWrite}
		}
		return nil
	case path == "/api/agent/conversation-groups":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionSettingsRead}
		}
		if r.Method == http.MethodPost {
			return []string{identity.PermissionSettingsRead, identity.PermissionSettingsWrite}
		}
		return nil
	case strings.HasPrefix(path, "/api/agent/conversation-groups/"):
		if r.Method == http.MethodGet {
			return []string{identity.PermissionSettingsRead}
		}
		if r.Method == http.MethodPost {
			return []string{identity.PermissionSettingsRead, identity.PermissionSettingsWrite}
		}
		return nil
	case path == "/api/agent/coordination":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionSettingsRead}
		}
		if r.Method == http.MethodPost {
			return []string{identity.PermissionSettingsRead, identity.PermissionSettingsWrite}
		}
		return nil
	case strings.HasPrefix(path, "/api/agent/context-groups/"):
		if r.Method == http.MethodGet {
			return []string{identity.PermissionSettingsRead}
		}
		if r.Method == http.MethodPut {
			return []string{identity.PermissionSettingsRead, identity.PermissionSettingsWrite}
		}
		return nil
	case strings.HasPrefix(path, "/api/agent/task-manifests/runs/"):
		if r.Method == http.MethodGet {
			return []string{identity.PermissionSettingsRead}
		}
		if r.Method == http.MethodPost {
			return []string{identity.PermissionSettingsRead, identity.PermissionSettingsWrite, identity.PermissionFilesRead}
		}
		return nil
	case path == "/api/agent/runs/canonical-remotes":
		// Registering the canonical remote of a project is an administrator
		// action. The registry lives in the shared identity database, so no
		// workspace user can edit the source of authority.
		return []string{identity.PermissionProjectAdmin}
	case strings.HasPrefix(path, "/api/agent/runs/"):
		if strings.Contains(path,"/tools/")&&(strings.HasSuffix(path,"/command-request")||strings.HasSuffix(path,"/command-request-cancel"))&&(r.Method==http.MethodGet||r.Method==http.MethodPost){return []string{identity.PermissionSettingsRead,identity.PermissionFilesRead}}
		if r.Method == http.MethodPost && strings.Contains(path, "/tools/") && strings.HasSuffix(path, "/decision") {
			return []string{identity.PermissionSettingsRead, identity.PermissionPatchRun}
		}
		if r.Method == http.MethodPost && strings.Contains(path, "/tools/") && strings.HasSuffix(path, "/continue") {
			return []string{identity.PermissionSettingsRead, identity.PermissionPatchView}
		}
		if strings.HasSuffix(path, "/integration-report") && r.Method == http.MethodGet {
			return []string{identity.PermissionSettingsRead, identity.PermissionFilesRead}
		}
		if strings.HasSuffix(path, "/retry") || strings.HasSuffix(path, "/resume") {
			return []string{identity.PermissionSettingsWrite}
		}
		if r.Method == http.MethodGet {
			return []string{identity.PermissionSettingsRead}
		}
		if r.Method == http.MethodPost {
			return []string{identity.PermissionSettingsRead, identity.PermissionFilesRead}
		}
		return nil
	case strings.HasPrefix(path, "/api/agent/debug/traces/"):
		if r.Method == http.MethodGet {
			return []string{identity.PermissionSettingsRead}
		}
		return nil
	case strings.HasPrefix(path, "/api/agent/sessions/"):
		if strings.Contains(path,"/tools/")&&(strings.HasSuffix(path,"/command-request")||strings.HasSuffix(path,"/command-request-cancel"))&&(r.Method==http.MethodGet||r.Method==http.MethodPost){return []string{identity.PermissionSettingsRead,identity.PermissionFilesRead}}
        if r.Method==http.MethodGet&&strings.Contains(path,"/tools/")&&strings.HasSuffix(path,"/package"){return []string{identity.PermissionSettingsRead,identity.PermissionPatchView,identity.PermissionFilesRead}}
		if r.Method == http.MethodGet && (strings.HasSuffix(path, "/pack-preview") || strings.HasSuffix(path, "/execution")) {
			return []string{identity.PermissionSettingsRead, identity.PermissionPatchView}
		}
		if r.Method == http.MethodGet && strings.HasSuffix(path, "/events") {
			return []string{identity.PermissionSettingsRead}
		}
		if r.Method == http.MethodGet {
			return []string{identity.PermissionSettingsRead}
		}
		if r.Method == http.MethodPatch && strings.HasSuffix(path, "/metadata") {
			return []string{identity.PermissionSettingsWrite}
		}
		if r.Method == http.MethodDelete && !strings.Contains(strings.TrimPrefix(path, "/api/agent/sessions/"), "/") {
			return []string{identity.PermissionSettingsWrite}
		}
		if r.Method == http.MethodPost && strings.HasSuffix(path, "/retry") {
			return []string{identity.PermissionSettingsWrite, identity.PermissionFilesRead}
		}
		if r.Method == http.MethodPost && strings.HasSuffix(path, "/recover") && strings.Contains(path, "/tools/") {
			return []string{identity.PermissionSettingsRead, identity.PermissionPatchView, identity.PermissionFilesRead}
		}
		if r.Method == http.MethodPost && strings.HasSuffix(path, "/automation") {
			return []string{identity.PermissionSettingsWrite, identity.PermissionFilesRead}
		}
		if r.Method == http.MethodPost && strings.HasSuffix(path, "/cancel") {
			return []string{identity.PermissionSettingsRead}
		}
		if r.Method == http.MethodPost && strings.HasSuffix(path, "/auto-feedback") {
			return []string{identity.PermissionSettingsRead, identity.PermissionPatchView, identity.PermissionFilesRead}
		}
		if r.Method == http.MethodPost && strings.HasSuffix(path, "/messages") {
			return []string{identity.PermissionSettingsRead, identity.PermissionFilesRead}
		}
		if r.Method == http.MethodPost && strings.HasSuffix(path, "/sync") {
			return []string{identity.PermissionSettingsRead, identity.PermissionPatchView}
		}
		if r.Method == http.MethodPost && strings.HasSuffix(path, "/decision") && strings.Contains(path, "/tools/") {
			return []string{identity.PermissionSettingsRead, identity.PermissionPatchRun}
		}
		if r.Method == http.MethodPost && strings.HasSuffix(path, "/continue") && strings.Contains(path, "/tools/") {
			return []string{identity.PermissionSettingsRead, identity.PermissionPatchView, identity.PermissionFilesRead}
		}
		return nil
	case strings.HasPrefix(path, "/api/ssh/profiles/"):
		if r.Method == http.MethodGet {
			return []string{identity.PermissionSSHUse}
		}
		return []string{identity.PermissionSSHUse, identity.PermissionSettingsWrite}
	case strings.HasPrefix(path, "/api/db/profiles/"):
		if r.Method == http.MethodGet {
			return []string{identity.PermissionDBRead}
		}
		return []string{identity.PermissionDBRead, identity.PermissionSettingsWrite}
	case strings.HasPrefix(path, "/api/db/sessions/"):
		return []string{identity.PermissionDBRead}
	case strings.HasPrefix(path, "/api/file-transfer/profiles/"):
		if r.Method == http.MethodGet {
			return []string{identity.PermissionTransferRead}
		}
		return []string{identity.PermissionTransferRead, identity.PermissionSettingsWrite}
	case strings.HasPrefix(path, "/api/addons/"):
		return []string{identity.PermissionSettingsRead}
	case strings.HasPrefix(path, "/api/remote-workspaces/"):
		if r.Method == http.MethodGet {
			return []string{identity.PermissionSettingsRead}
		}
		return []string{identity.PermissionSettingsWrite}
	}
	switch path {
	case "/api/agent/debug/state":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionSettingsRead}
		}
		if r.Method == http.MethodPost {
			return []string{identity.PermissionSettingsWrite}
		}
		return nil
	case "/api/agent/debug/report":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionSettingsRead}
		}
		return nil
	case "/api/agent/debug/traces":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionSettingsRead}
		}
		return nil
	case "/api/agent/debug/clear":
		if r.Method == http.MethodPost {
			return []string{identity.PermissionSettingsWrite}
		}
		return nil
	case "/api/restricted/status":
		return []string{identity.PermissionFilesRead}
	case "/api/restricted/command":
		// Preserve existing shared-server RBAC and authenticated principals,
		// even though Git repository permissions remain the final Git authority.
		return []string{identity.PermissionGitStatus}
	case "/api/restricted/file-window", "/api/restricted/search", "/api/restricted/compare", "/api/restricted/diff":
		return []string{identity.PermissionFilesRead}
	case "/api/restricted/file-edit":
		if r.Method != http.MethodPost {
			return nil
		}
		return []string{identity.PermissionFilesWrite}
	case "/api/admin/users", "/api/admin/users/access", "/api/admin/users/permission":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionUsersView}
		}
		return []string{identity.PermissionUsersManage}
	case "/api/admin/roles", "/api/admin/permissions":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionRolesView}
		}
		return []string{identity.PermissionRolesManage}
	case "/api/admin/sessions":
		return []string{identity.PermissionSessionsManage}
	case "/api/admin/audit":
		return []string{identity.PermissionAuditView}
	case "/api/approvals":
		return []string{identity.PermissionApprovalsView}
	case "/api/approvals/policy":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionApprovalsView}
		}
		return []string{identity.PermissionApprovalsManage}
	case "/api/approvals/resolve":
		return []string{identity.PermissionApprovalsManage}
	case "/api/secrets":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionSecretsView}
		}
		return []string{identity.PermissionSecretsManage}
	case "/api/agent/task-manifests/runs":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionSettingsRead}
		}
		if r.Method == http.MethodPost {
			return []string{identity.PermissionSettingsRead, identity.PermissionFilesRead}
		}
		return nil
	case "/api/agent/context-groups":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionSettingsRead}
		}
		if r.Method == http.MethodPost {
			return []string{identity.PermissionSettingsRead, identity.PermissionSettingsWrite}
		}
		return nil
	case "/api/agent/context-snapshots":
		if r.Method == http.MethodPost {
			return []string{identity.PermissionSettingsRead, identity.PermissionFilesRead}
		}
		return nil
	case "/api/agent/runs":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionSettingsRead}
		}
		if r.Method == http.MethodPost {
			return []string{identity.PermissionSettingsRead, identity.PermissionFilesRead}
		}
		return nil
	case "/api/agent/providers":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionSettingsRead}
		}
		if r.Method == http.MethodPut || r.Method == http.MethodDelete {
			return []string{identity.PermissionSettingsWrite}
		}
		return nil
	case "/api/agent/task-manifests/validate":
		if r.Method == http.MethodPost {
			return []string{identity.PermissionSettingsRead}
		}
		return nil
	case "/api/agent/providers/test", "/api/agent/providers/probe":
		if r.Method == http.MethodPost {
			return []string{identity.PermissionSettingsWrite}
		}
		return nil
	case "/api/agent/sessions":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionSettingsRead}
		}
		if r.Method == http.MethodPost {
			return []string{identity.PermissionSettingsWrite}
		}
		return nil
	case "/api/ai/settings":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionSettingsRead}
		}
		return []string{identity.PermissionSettingsWrite}
	case "/api/ai/assist", "/api/ai/session-context":
		return []string{identity.PermissionTerminalViewOwn, identity.PermissionSettingsRead}
	case "/api/ai/plans", "/api/ai/plans/decision", "/api/ai/plans/validate":
		return []string{identity.PermissionTerminalViewOwn, identity.PermissionSettingsRead}
	case "/api/schedules", "/api/schedules/log", "/api/schedules/repositories":
		// The handler performs action-specific Schedule checks; route policy
		// describes the minimum capability for read-only requests.
		return []string{identity.PermissionSchedulesView}
	case "/api/tasks":
		return []string{identity.PermissionTasksView}
	case "/api/task-runs":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionTasksView}
		}
		if r.Method == http.MethodPost {
			return []string{identity.PermissionTasksRun}
		}
		return nil
	case "/api/task-runs/log":
		return []string{identity.PermissionTasksView}
	case "/api/ssh/profiles":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionSSHUse}
		}
		return []string{identity.PermissionSSHUse, identity.PermissionSettingsWrite}
	case "/api/ssh/test", "/api/ssh/host-key":
		return []string{identity.PermissionSSHUse}
	case "/api/db/adapters":
		return []string{identity.PermissionDBRead}
	case "/api/db/profiles":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionDBRead}
		}
		return []string{identity.PermissionDBRead, identity.PermissionSettingsWrite}
	case "/api/db/test", "/api/db/sessions":
		return []string{identity.PermissionDBRead}
	case "/api/file-transfer/profiles":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionTransferRead}
		}
		return []string{identity.PermissionTransferRead, identity.PermissionSettingsWrite}
	case "/api/file-transfer/test", "/api/file-transfer/list", "/api/file-transfer/download-ticket", "/api/file-transfer/download", "/api/file-transfer/download-progress", "/api/file-transfer/hash", "/api/directory-compare/remote-hash":
		return []string{identity.PermissionTransferRead}
	case "/api/file-transfer/upload", "/api/file-transfer/hash-upload", "/api/file-transfer/host-to-remote":
		return []string{identity.PermissionTransferRead, identity.PermissionTransferUpload}
	case "/api/file-transfer/remote-to-host":
		return []string{identity.PermissionTransferRead, identity.PermissionFilesWrite}
	case "/api/file-transfer/jobs":
		return []string{identity.PermissionTransferRead}
	case "/api/file-transfer/jobs/control":
		// This is a global queue for the saved profile, not a per-user job
		// queue. Shared-mode controls can affect other users' file writes
		// and remote deletes, so do not treat read permission as control.
		return []string{identity.PermissionProjectAdmin}
	case "/api/file-transfer/mutate":
		return []string{identity.PermissionTransferRead}
	case "/api/file-transfer/host-mutate":
		return []string{identity.PermissionFilesWrite}
	case "/api/config/remote-access":
		// Device identity, onboarding and presence details are administrative.
		return []string{identity.PermissionProjectAdmin}
	case "/api/config/auth-mode":
		// Authentication migration exposes global identity settings.
		return []string{identity.PermissionProjectAdmin}
	case "/api/workspace-snapshots":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionSettingsRead}
		}
		return []string{identity.PermissionSettingsWrite}
	case "/api/project-notes":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionSettingsRead}
		}
		return []string{identity.PermissionSettingsWrite}
	case "/api/project-profiles":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionSettingsRead}
		}
		return []string{identity.PermissionSettingsWrite}
	case "/api/workspace-roots":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionSettingsRead}
		}
		return []string{identity.PermissionProjectAdmin}
	case "/api/addons":
		return []string{identity.PermissionSettingsRead}
	case "/api/remote-workspaces":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionSettingsRead}
		}
		return []string{identity.PermissionSettingsWrite}
	case "/api/remote-workspace-files", "/api/remote-workspace-git":
		return []string{identity.PermissionSettingsRead, identity.PermissionSSHUse}
	case "/api/lsp":
		return []string{identity.PermissionFilesRead}
	case "/api/config/self-update", "/api/config-backup":
		// Global update source and portable backup can expose privileged
		// repository/configuration metadata even on GET requests.
		return []string{identity.PermissionSettingsWrite}
	case "/api/config/page-title", "/api/config/terminal-cwds", "/api/config/running-indicator", "/api/command-presets":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionSettingsRead}
		}
		return []string{identity.PermissionSettingsWrite}
	case "/api/git/jobs":
		return []string{identity.PermissionGitStatus}
	case "/api/git/jobs/control":
		return []string{identity.PermissionGitWrite}
	case "/api/git/conflict-file":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionGitDiff, identity.PermissionFilesRead}
		}
		if r.Method == http.MethodPut {
			return []string{identity.PermissionFilesWrite}
		}
		return nil
	case "/api/git/status":
		if r.Method == http.MethodPost {
			return []string{identity.PermissionGitWrite}
		}
		if r.Method != http.MethodGet {
			return nil
		}
		switch strings.TrimSpace(r.URL.Query().Get("view")) {
		// Historical revision information requires git.log, regardless
		// of whether the browser opens it from the history or graph panel.
		case "log", "graph", "reflog", "lost-commits", "rebase-plan", "file-history", "stashes":
			return []string{identity.PermissionGitLog}
			// These views can reveal source lines, blame text, object IDs and
			// changed-path metadata. A git.status-only role must not read them.
		case "diff", "blame", "compare", "compare-tree", "compare-tree-diff",
			"file-content", "commit-files", "graph-compare-head", "semantics-preview":
			return []string{identity.PermissionGitDiff}
		default:
			return []string{identity.PermissionGitStatus}
		}
	case "/api/patch/ai-pack", "/api/patch/project-identity":
		return []string{identity.PermissionPatchView}
	case "/api/patch/project-rules":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionPatchView}
		}
		if r.Method == http.MethodPut {
			return []string{identity.PermissionPatchRun}
		}
		return nil
	case "/api/patch/upload", "/api/patch/paste":
		return []string{identity.PermissionPatchRun}
	case "/api/files/selection":
		return []string{identity.PermissionFilesRead}
	case "/api/files/preview":
		return []string{identity.PermissionFilesRead}
	case "/api/files/download":
		return []string{identity.PermissionFilesDownload}
	case "/api/files/upload":
		permissions := []string{identity.PermissionFilesUpload}
		if r.URL.Query().Get("agent_attachment") == "1" {
			permissions = append(permissions, identity.PermissionFilesRead)
		}
		if r.URL.Query().Get("overwrite") == "1" {
			permissions = append(permissions, identity.PermissionFilesWrite)
		}
		return permissions
	case "/api/file-transfer/text":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionTransferRead, identity.PermissionFilesDownload}
		}
		if r.Method == http.MethodPut {
			return []string{identity.PermissionTransferUpload, identity.PermissionFilesUpload, identity.PermissionFilesWrite}
		}
		return nil
	case "/api/file-transfer/host-hash":
		return []string{identity.PermissionFilesRead}
	case "/api/file-transfer/upload-scan":
		return []string{identity.PermissionFilesRead}
	case "/api/file-transfer/archive-upload":
		return []string{identity.PermissionTransferRead, identity.PermissionTransferUpload, identity.PermissionFilesRead}
	case "/api/file-transfer/archive-extract":
		return []string{identity.PermissionTransferRead, identity.PermissionTransferUpload, identity.PermissionSSHUse}
	case "/api/file-transfer/archive-upload-extract":
		return []string{identity.PermissionTransferRead, identity.PermissionTransferUpload, identity.PermissionFilesRead, identity.PermissionFilesUpload, identity.PermissionFilesWrite, identity.PermissionSSHUse}
	case "/api/directory-compare/project-hash", "/api/project/tree", "/api/project/health", "/api/project/files/search", "/api/project/content/search", "/api/project/bytes", "/api/project/integrity", "/api/project/preview", "/api/project/attachment-summary", "/api/project/archive/preview", "/api/project/symbols", "/api/project/completions":
		return []string{identity.PermissionFilesRead}
	case "/api/project/download":
		return []string{identity.PermissionFilesDownload}
	case "/api/project/archive/create", "/api/project/archive/extract":
		return []string{identity.PermissionFilesWrite}
	case "/api/project/archive/download":
		return []string{identity.PermissionFilesRead, identity.PermissionFilesDownload}
	case "/api/project/content/replace":
		return []string{identity.PermissionFilesWrite}
	case "/api/project/file-window", "/api/project/file-window/search":
		return []string{identity.PermissionFilesRead}
	case "/api/project/file-window/save", "/api/project/file-window/replace":
		return []string{identity.PermissionFilesWrite}
	case "/api/project/file":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionFilesRead}
		}
		return []string{identity.PermissionFilesWrite}
	case "/api/project/editor-session":
		if r.Method == http.MethodGet {
			return []string{identity.PermissionFilesRead}
		}
		return []string{identity.PermissionFilesWrite}
	case "/api/project/file-history":
		return []string{identity.PermissionFilesRead}
	case "/api/project/mutate":
		return []string{identity.PermissionFilesWrite}
	case "/api/project/git-status":
		return []string{identity.PermissionFilesRead, identity.PermissionGitStatus}
	case "/api/state/tasks":
		switch r.URL.Query().Get("scope") {
		case "self-update":
			if r.Method == http.MethodGet {
				return []string{identity.PermissionSelfupdateCheck}
			}
			return []string{identity.PermissionSelfupdateRun}
		case "terminals":
			return nil // Session ownership is required before this shared state opens.
		default:
			if r.Method == http.MethodGet {
				return []string{identity.PermissionTasksView}
			}
			return []string{identity.PermissionSettingsWrite}
		}
	default:
		return nil
	}
}

func sharedStaticPath(path string) bool {
	switch path {
	case "/", "/index.html", "/app.css", "/app.js", "/features.js", "/vendor/xterm.js", "/vendor/codemirror6-all.min.js", "/vendor/addon-fit.js", "/vendor/xterm.css":
		return true
	default:
		return strings.HasPrefix(path, "/featuremods/")
	}
}

func writePermissionDenied(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	http.Error(w, "permission denied", http.StatusForbidden)
}
