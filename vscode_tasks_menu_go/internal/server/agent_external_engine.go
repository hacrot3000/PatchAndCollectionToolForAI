package server

import (
 "net/http"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
 "bletonfc/vscode_tasks_menu/internal/identity"
)

// Keep external execution fail-closed in shared/restricted mode until WP04
// provides an effective OS boundary and live tenant/credential revocation.
// Discovery is read-only and never starts an external process.
func(s *Server) agentEnginesAPI(w http.ResponseWriter,r *http.Request){
 if r.Method!=http.MethodGet{http.Error(w,"method not allowed",http.StatusMethodNotAllowed);return}
 if !s.agentSharedChatPrincipalAllowed(w,r)||!s.requireSharedActionPermission(w,r,identity.PermissionSettingsRead,"agent.engine.discovery","engines"){return}
 w.Header().Set("Cache-Control","no-store")
 writeJSON(w,http.StatusOK,map[string]any{"default_engine":agentengine.NativeEngine,"engines":s.ExternalAgentAPI.Discovery(s.Config.SharedServerEnabled||s.Config.Restricted!=nil)})
}
func(s *Server) agentExternalConversationAPI(w http.ResponseWriter,r *http.Request){
 if !s.agentSharedChatPrincipalAllowed(w,r){return}
 if s.Config.SharedServerEnabled||s.Config.Restricted!=nil{http.Error(w,"external engine security boundary unavailable",http.StatusServiceUnavailable);return}
 s.ExternalAgentAPI.ServeHTTP(w,r)
}
