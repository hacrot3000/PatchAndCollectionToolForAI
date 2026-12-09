package server

import (
	"net/http"
 "strings"

	"bletonfc/vscode_tasks_menu/internal/identity"
	"bletonfc/vscode_tasks_menu/internal/session"
	"bletonfc/vscode_tasks_menu/internal/tasks"
)

func (s *Server) sharedSessionOwnershipReady(w http.ResponseWriter) bool {
	capability, ok := s.Sessions.(session.OwnershipCapability)
	if !ok || !capability.SupportsSessionOwnership() {
		http.Error(w, "session ownership is unavailable; restart the session broker", http.StatusServiceUnavailable)
		return false
	}
	return true
}

func sharedSessionCreatePermission(kind string) string {
	switch kind {
	case tasks.SessionKindTerminal:
		return identity.PermissionTerminalCreate
	case tasks.SessionKindPatch:
		return identity.PermissionPatchRun
	case tasks.SessionKindTask:
		return identity.PermissionTasksRun
	default:
		return ""
	}
}

func (s *Server) terminalCloneOptions(w http.ResponseWriter, r *http.Request) (session.TerminalCloneOptions, bool) {
	if !s.Config.SharedServerEnabled {
		return session.TerminalCloneOptions{}, true
	}
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		sharedAuthError(w, identity.ErrUnauthenticated)
		return session.TerminalCloneOptions{}, false
	}
	if !principal.Allowed(identity.PermissionTerminalCreate) {
		s.appendSharedAudit(r, &principal, nil, "authorization.denied", "session_create", tasks.SessionKindTerminal, "denied", map[string]any{
			"required_permission": identity.PermissionTerminalCreate,
			"source": "terminal_clone",
		})
		writePermissionDenied(w)
		return session.TerminalCloneOptions{}, false
	}
	return session.TerminalCloneOptions{
		OwnerUserID: string(principal.UserID),
		ProjectID: string(principal.ProjectID),
	}, true
}

func (s *Server) prepareSharedSession(w http.ResponseWriter, r *http.Request, spec *tasks.Execution, kind string) bool {
	if !s.Config.SharedServerEnabled {
		return true
	}
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		sharedAuthError(w, identity.ErrUnauthenticated)
		return false
	}
	permission := sharedSessionCreatePermission(kind)
	if permission == "" || !principal.Allowed(permission) {
		details := map[string]any{"kind": kind}
		if permission != "" {
			details["required_permission"] = permission
		}
		s.appendSharedAudit(r, &principal, nil, "authorization.denied", "session_create", kind, "denied", details)
		writePermissionDenied(w)
		return false
	}
	stampSharedSession(principal, spec, kind)
	return true
}

func stampSharedSession(principal identity.Principal, spec *tasks.Execution, kind string) {
	spec.SessionKind = kind
	spec.OwnerUserID = string(principal.UserID)
	spec.ProjectID = string(principal.ProjectID)
}

func (s *Server) auditSharedSessionStart(r *http.Request, meta session.Metadata, details map[string]any) {
	if !s.Config.SharedServerEnabled {
		return
	}
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		return
	}
	action := "session.create"
	switch meta.Kind {
	case tasks.SessionKindTerminal:
		action = "terminal.create"
	case tasks.SessionKindTask:
		action = "task.run"
	case tasks.SessionKindPatch:
		action = "patch.run"
	}
	if details == nil {
		details = map[string]any{}
	}
	details["kind"] = meta.Kind
	s.appendSharedAudit(r, &principal, nil, action, "session", meta.ID, "success", details)
}

// Label is stamped by the server when it launches an Agent worker; Title
// is user-editable and must never be used for this security decision.
func sharedAgentNativePatch(meta session.Metadata)bool{
 return meta.Kind==tasks.SessionKindPatch&&strings.HasSuffix(meta.Label,agentNativeRunLabelSuffix)
}
func sharedAgentNativeOwner(principal identity.Principal,meta session.Metadata)bool{
 return meta.ProjectID!=""&&meta.ProjectID==string(principal.ProjectID)&&meta.OwnerUserID!=""&&meta.OwnerUserID==string(principal.UserID)
}
func sharedSessionVisible(principal identity.Principal, meta session.Metadata) bool {
 if sharedAgentNativePatch(meta){
  return sharedAgentNativeOwner(principal,meta)&&(principal.Allowed(identity.PermissionPatchView)||principal.Allowed(identity.PermissionPatchHistory))
 }
	if meta.ProjectID == "" || meta.ProjectID != string(principal.ProjectID) {
		return false
	}
	if principal.Allowed(identity.PermissionSessionsManage) {
		return true
	}
	switch meta.Kind {
	case tasks.SessionKindTask:
		return principal.Allowed(identity.PermissionTasksView)
	case tasks.SessionKindPatch:
		return principal.Allowed(identity.PermissionPatchView) || principal.Allowed(identity.PermissionPatchHistory)
	case tasks.SessionKindTerminal:
		if principal.Allowed(identity.PermissionTerminalViewAll) {
			return true
		}
		return meta.OwnerUserID == string(principal.UserID) && principal.Allowed(identity.PermissionTerminalViewOwn)
	default:
		return false
	}
}

func sharedSessionViewAllowed(principal identity.Principal, meta session.Metadata) bool {
	return sharedSessionVisible(principal, meta)
}

func sharedTerminalControlAllowed(principal identity.Principal, meta session.Metadata) bool {
	if principal.Allowed(identity.PermissionTerminalControlAll) {
		return true
	}
	return meta.OwnerUserID == string(principal.UserID) && principal.Allowed(identity.PermissionTerminalControlOwn)
}

func sharedSessionControlAllowed(principal identity.Principal, meta session.Metadata) bool {
 if sharedAgentNativePatch(meta){return false} // no raw PTY control; use the exact Agent ledger
	if meta.ProjectID == "" || meta.ProjectID != string(principal.ProjectID) {
		return false
	}
	if principal.Allowed(identity.PermissionSessionsManage) {
		return true
	}
	switch meta.Kind {
	case tasks.SessionKindTerminal:
		return sharedTerminalControlAllowed(principal, meta)
	case tasks.SessionKindTask:
		return principal.Allowed(identity.PermissionTasksRun)
	case tasks.SessionKindPatch:
		return principal.Allowed(identity.PermissionPatchRun)
	default:
		return false
	}
}

func sharedSessionActionAllowed(principal identity.Principal, meta session.Metadata, method, action string) bool {
 if sharedAgentNativePatch(meta){
  // Raw protocol/PTY may include the global native queue and History.
  // The conversation execution endpoint exposes only bound evidence.
  return method==http.MethodGet&&action==""&&sharedSessionVisible(principal,meta)
 }
	if meta.ProjectID == "" || meta.ProjectID != string(principal.ProjectID) {
		return false
	}
	if principal.Allowed(identity.PermissionSessionsManage) {
		return true
	}
	view := (action == "" && method == http.MethodGet) || action == "protocol" || action == "ws" || (action == "cwd" && method == http.MethodGet) || (action == "process-tree" && method == http.MethodGet)
	switch meta.Kind {
	case tasks.SessionKindTerminal:
		if view || action == "history" {
			return sharedSessionViewAllowed(principal, meta)
		}
		switch action {
		case "", "stop", "terminate", "kill", "clear", "title", "resize", "clone", "history-write", "completion-paths":
			return sharedTerminalControlAllowed(principal, meta)
		default:
			return false
		}
	case tasks.SessionKindTask:
		if view {
			return principal.Allowed(identity.PermissionTasksView)
		}
		switch action {
		case "", "stop", "terminate", "kill", "clear", "title", "resize":
			return principal.Allowed(identity.PermissionTasksRun)
		default:
			return false
		}
	case tasks.SessionKindPatch:
		switch action {
		case "", "protocol", "ws":
			if action == "" && method != http.MethodGet {
				return principal.Allowed(identity.PermissionPatchRun)
			}
			return principal.Allowed(identity.PermissionPatchView) || principal.Allowed(identity.PermissionPatchHistory)
		case "stop", "terminate", "kill", "clear", "title", "resize", "mutation-lock", "prompt-response", "item-action", "queue-delete", "resume-action":
			return principal.Allowed(identity.PermissionPatchRun)
		case "parallel-collect":
			return principal.Allowed(identity.PermissionPatchCollect)
		case "history-detail", "history-support":
			return principal.Allowed(identity.PermissionPatchHistory)
		case "history-cleanup", "history-manage":
			return principal.Allowed(identity.PermissionPatchCleanup)
		default:
			return false
		}
	default:
		return false
	}
}

func (s *Server) authorizeSharedSessionItem(w http.ResponseWriter, r *http.Request, id, action string) bool {
	if !s.Config.SharedServerEnabled {
		return true
	}
	if !s.sharedSessionOwnershipReady(w) {
		return false
	}
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		sharedAuthError(w, identity.ErrUnauthenticated)
		return false
	}
	meta, ok := s.Sessions.Metadata(id)
	if !ok || meta.ProjectID == "" || meta.ProjectID != string(principal.ProjectID) {
		http.NotFound(w, r)
		return false
	}
	if sharedAgentNativePatch(meta){
  if !sharedAgentNativeOwner(principal,meta){http.NotFound(w,r);return false}
  // Only a server-owned exact selection, not a browser POST, can dispatch
  // the previously approved package. Keep existing mutation/resource gates.
  if r.Method==http.MethodPost&&action=="prompt-response"&&r.Context().Value(agentNativeSelectionOriginKey{})==true {
   if !principal.Allowed(identity.PermissionPatchRun)||s.agentLivePatchAdmission(r.Context(),"user:"+string(principal.UserID))!=nil{writePermissionDenied(w);return false}
   return true
  }
 }
 if !sharedSessionActionAllowed(principal, meta, r.Method, action) {
		s.appendSharedAudit(r, &principal, nil, "authorization.denied", "session", id, "denied", map[string]any{
			"method": r.Method,
			"action": action,
			"kind":   meta.Kind,
		})
		writePermissionDenied(w)
		return false
	}
	return true
}

func filterSharedSessions(principal identity.Principal, items []session.Metadata) []session.Metadata {
	filtered := make([]session.Metadata, 0, len(items))
	for _, item := range items {
		if sharedSessionVisible(principal, item) {
			filtered = append(filtered, item)
		}
	}
	return filtered
}
