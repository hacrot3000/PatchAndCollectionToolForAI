package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/config"
	"bletonfc/vscode_tasks_menu/internal/identity"
	"bletonfc/vscode_tasks_menu/internal/session"
)

// Opaque namespace for internal reference lookups; do not alter the real
// owner used by journals, provider credentials, or browser authentication.
func(s *Server) agentArtifactOwnerScope(owner string)(string,error){
 if !s.Config.SharedServerEnabled{return owner,nil}
 if id,ok:=strings.CutPrefix(owner,"user:");!ok||id==""{return "",errors.New("shared artifact owner unavailable")}
 scope,err:=s.agentProviderProjectScope();if err!=nil{return "",err}
 raw,_:=json.Marshal([]string{"taskdeck-artifact-owner-v1",scope,owner})
 return "shared-artifact:"+agentchat.BodyDigest(raw),nil
}

// Broker metadata uses RBAC project identity, not the native project UUID.
// Shared filesystem history alone cannot prove which tenant ran a package.
func(s *Server) agentNativePatchEvidenceMetadataAllowed(owner,id string,meta session.Metadata)bool{
 if !s.Config.SharedServerEnabled{return true}
 user,ok:=strings.CutPrefix(owner,"user:")
 if !ok||user==""||id==""||meta.ID!=id||meta.OwnerUserID!=user||!strings.EqualFold(meta.Kind,"patch")||meta.Cwd==""||filepath.Clean(meta.Cwd)!=filepath.Clean(s.agentOwnerWorkspace()){return false}
 project,err:=s.agentSharedIdentityProjectID()
 return err==nil&&project!=""&&meta.ProjectID==project
}

// agentCanonicalRemoteAPI registers, lists and retires the canonical Git
// remotes of a project. Only a project administrator may call it, and the
// registry lives in the shared identity database, so a workspace user can
// never edit the source of authority for a canonical remote. The remote URL
// is validated against an allowlisted transport before it is stored: a local
// file path, an arbitrary URL scheme, a Git transport helper and a
// credential-bearing URL are all refused, and no credential is ever stored
// or returned.
func (s *Server) agentCanonicalRemoteAPI(w http.ResponseWriter, r *http.Request) {
	if s.Identity == nil {
		http.Error(w, "identity store unavailable", http.StatusServiceUnavailable)
		return
	}
	projectID, err := s.agentSharedIdentityProjectID()
	if err != nil {
		http.Error(w, "shared identity project unavailable", http.StatusServiceUnavailable)
		return
	}
	remotes, err := s.Identity.ListCanonicalRemotes(r.Context(), identity.ID(projectID))
	if err != nil {
		http.Error(w, "canonical remote registry unavailable", http.StatusServiceUnavailable)
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"remotes": remotes})
		return
	case http.MethodPost:
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var request struct {
		ID       string `json:"id"`
		URL      string `json:"url"`
		Remove   bool   `json:"remove,omitempty"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		http.Error(w, "invalid canonical remote request", http.StatusBadRequest)
		return
	}
	id := strings.TrimSpace(request.ID)
	if id == "" || len(id) > 128 || strings.ContainsAny(id, " \t\r\n\x00") {
		http.Error(w, "invalid canonical remote id", http.StatusBadRequest)
		return
	}
	if request.Remove {
		if err := s.Identity.DeleteCanonicalRemote(r.Context(), identity.ID(projectID), id); err != nil {
			s.auditSharedResult(r, "agent.canonical_remote.mutate", "agent_canonical_remote", id, "denied", map[string]any{"reason": "remove_rejected"})
			http.Error(w, "canonical remote could not be retired", http.StatusConflict)
			return
		}
		s.auditSharedResult(r, "agent.canonical_remote.mutate", "agent_canonical_remote", id, "success", map[string]any{"kind": "remove"})
		writeJSON(w, http.StatusOK, map[string]any{"removed": id})
		return
	}
	remoteURL := strings.TrimSpace(request.URL)
	if err := config.ValidateCanonicalRemoteURL(remoteURL); err != nil {
		s.auditSharedResult(r, "agent.canonical_remote.mutate", "agent_canonical_remote", id, "denied", map[string]any{"reason": "transport_not_allowlisted"})
		http.Error(w, "canonical remote transport is not allowlisted", http.StatusBadRequest)
		return
	}
	if err := s.Identity.UpsertCanonicalRemote(r.Context(), identity.CanonicalRemote{
		ProjectID: identity.ID(projectID),
		ID:        id,
		URL:       remoteURL,
	}); err != nil {
		s.auditSharedResult(r, "agent.canonical_remote.mutate", "agent_canonical_remote", id, "denied", map[string]any{"reason": "register_rejected"})
		http.Error(w, "canonical remote could not be registered", http.StatusConflict)
		return
	}
	s.auditSharedResult(r, "agent.canonical_remote.mutate", "agent_canonical_remote", id, "success", map[string]any{"kind": "register"})
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "url": remoteURL})
}

// agentRegisteredCanonicalRemoteURL returns the administrator-registered URL
// of one project remote. A shared project remote is never taken from the
// request, so a workspace user cannot repoint the remote of the project to a
// local directory or to a transport helper of their own.
func (s *Server) agentRegisteredCanonicalRemoteURL(ctx context.Context, remote string) (string, error) {
	if s == nil || s.Identity == nil {
		return "", errors.New("identity store unavailable")
	}
	remote = strings.TrimSpace(remote)
	if remote == "" {
		return "", errors.New("Git remote name is required")
	}
	projectID, err := s.agentSharedIdentityProjectID()
	if err != nil {
		return "", err
	}
	remotes, err := s.Identity.ListCanonicalRemotes(ctx, identity.ID(projectID))
	if err != nil {
		return "", errors.New("canonical remote registry unavailable")
	}
	for _, registered := range remotes {
		if registered.ID != remote {
			continue
		}
		if err := config.ValidateCanonicalRemoteURL(registered.URL); err != nil {
			return "", errors.New("registered canonical remote is not allowlisted")
		}
		return registered.URL, nil
	}
	return "", fmt.Errorf("Git remote %q is not a registered canonical remote of this project", remote)
}
