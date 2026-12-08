package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"bletonfc/vscode_tasks_menu/internal/identity"
)

type sharedPrincipalContextKey struct{}

const sharedBrowserBindingHeader = "X-TaskDeck-Browser-Binding"

// A non-bearer page binding prevents a stale UI tab from using a newly
// selected cookie. It does not grant access or replace cookie authentication.
func sharedBrowserBinding(session identity.AuthSession) string {
	digest := sha256.Sum256([]byte("taskdeck-browser-page-v1\x00"+string(session.ProjectID)+"\x00"+string(session.UserID)+"\x00"+string(session.ID)))
	return hex.EncodeToString(digest[:])
}

func checkSharedBrowserBinding(w http.ResponseWriter,r *http.Request,session identity.AuthSession) bool {
	actual:=sharedBrowserBinding(session)
	w.Header().Set(sharedBrowserBindingHeader,actual)
	if supplied:=r.Header.Get(sharedBrowserBindingHeader);supplied!=""&&supplied!=actual{
		w.Header().Set("X-TaskDeck-Browser-Binding-Changed","1")
		http.Error(w,"browser login changed; reload the page",http.StatusConflict)
		return false
	}
	return true
}

func PrincipalFromContext(ctx context.Context) (identity.Principal, bool) {
	p, ok := ctx.Value(sharedPrincipalContextKey{}).(identity.Principal)
	return p, ok
}

func (s *Server) validateSharedIdentity(ctx context.Context) error {
	if s.Identity == nil {
		return fmt.Errorf("shared identity store is unavailable")
	}
	project, err := s.Identity.ProjectByKey(ctx, s.Config.SharedProjectID)
	if err != nil {
		return fmt.Errorf("shared project is unavailable; provision the first admin with --shared-admin-bootstrap: %w", err)
	}
	if !project.Enabled {
		return fmt.Errorf("shared project is disabled")
	}
	if err := s.Identity.SeedSystemRoles(ctx); err != nil {
		return fmt.Errorf("seed shared identity roles for project %q: %w", s.Config.SharedProjectID, err)
	}
	return nil
}

func sharedSameOrigin(r *http.Request) bool {
	if origin := r.Header.Get("Origin"); origin != "" {
		parsed, err := url.Parse(origin)
		if err != nil || parsed.Scheme != "https" || !strings.EqualFold(parsed.Host, r.Host) || parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
			return false
		}
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead || strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		switch r.Header.Get("Sec-Fetch-Site") {
		case "cross-site", "same-site":
			return false
		}
	}
	return true
}

// Authentication precedes every project route, including WebSocket upgrades.
// Auth routes bypass the legacy single-browser lease. Project operations are
// opened only after shared authorization and session ownership checks.
func (s *Server) sharedAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/api/health" && loopbackRemote(r.RemoteAddr) {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if s.Identity == nil || !s.Config.TLS() || r.TLS == nil {
			http.Error(w, "shared authentication unavailable; HTTPS and identity store required", http.StatusServiceUnavailable)
			return
		}
		if !sharedSameOrigin(r) {
			http.Error(w, "cross-origin request rejected", http.StatusForbidden)
			return
		}
		// Internal daemon replacement is not a browser session. Only its
		// private-token + loopback control requests bypass cookie auth.
		// Shared authorization independently checks the same boundary.
		if s.internalSelfUpdateControl(r) {
			next.ServeHTTP(w, r)
			return
		}
		switch r.URL.Path {
		case "/login", "/login.js":
			sharedLoginPage(w, r)
			return
		case "/api/auth/login":
			s.sharedLogin(w, r)
			return
		case "/api/auth/logout":
			s.sharedLogout(w, r)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		principal, session, err := identity.AuthenticateBrowserSession(ctx, s.Identity, s.Config.SharedProjectID, s.sharedCookieToken(r), time.Now())
		if err != nil {
			if (r.URL.Path == "/" || r.URL.Path == "/index.html") && errors.Is(err, identity.ErrUnauthenticated) {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}
			sharedAuthError(w, err)
			return
		}
		if !checkSharedBrowserBinding(w,r,session){return}
		requestCtx:=context.WithValue(r.Context(), sharedPrincipalContextKey{}, principal)
		requestCtx=context.WithValue(requestCtx,agentBrowserSessionContextKey{},agentBrowserSessionBinding{session.ID,session.ProjectID,session.UserID})
		r = r.WithContext(requestCtx)
		if r.URL.Path == "/api/auth/me" {
			s.sharedCurrentUser(w, r)
			return
		}
		if r.URL.Path == "/api/auth/password" {
			s.sharedPasswordChange(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) sharedCurrentUser(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	principal, ok := PrincipalFromContext(r.Context())
	if !ok {
		sharedAuthError(w, identity.ErrUnauthenticated)
		return
	}
	writeJSON(w, http.StatusOK, sharedPrincipalView(principal))
}
