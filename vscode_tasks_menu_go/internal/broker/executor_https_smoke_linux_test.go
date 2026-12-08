//go:build linux && executor_smoke

package broker

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bletonfc/vscode_tasks_menu/internal/config"
	"bletonfc/vscode_tasks_menu/internal/identity"
	"bletonfc/vscode_tasks_menu/internal/server"
	"bletonfc/vscode_tasks_menu/internal/session"
)

func smokeExecutorHTTPS(t *testing.T, ctx context.Context, workspace string, client *Client, service *CompatibilityService) {
	t.Helper()
	store, err := identity.OpenSQLiteStore(ctx, "/private/taskdeck/https-identity.db")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	var seed [32]byte
	if _, err := rand.Read(seed[:]); err != nil {
		t.Fatal(err)
	}
	secret := hex.EncodeToString(seed[:])
	hash, err := identity.HashPassword(ctx, secret)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	admin, err := store.BootstrapFirstAdmin(ctx, "executor-smoke", "smoke-admin", hash, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SeedSystemRoles(ctx); err != nil {
		t.Fatal(err)
	}
	viewer, err := identity.NewID()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.CreateProjectUser(ctx, identity.User{
		ID: viewer, Username: "smoke-viewer", PasswordHash: hash, Enabled: true, CreatedAt: now, UpdatedAt: now,
	}, identity.ProjectMember{
		ProjectID: admin.ProjectID, UserID: viewer, RoleID: "system:viewer", Enabled: true, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Protocol = config.ProtocolHTTPS
	cfg.SharedServerEnabled = true
	cfg.SharedProjectID = "executor-smoke"
	srv := &server.Server{Workspace: workspace, Config: cfg, Sessions: service, Identity: store}
	tls := httptest.NewTLSServer(srv.ExecutorSmokeHandler())
	defer tls.Close()
	httpClient := tls.Client()
	httpClient.Timeout = 5 * time.Second
	call := func(method, path string, payload any, cookie *http.Cookie) (int, []byte, []*http.Cookie) {
		t.Helper()
		body, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		r, err := http.NewRequestWithContext(ctx, method, tls.URL+path, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if method == http.MethodPost {
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Origin", tls.URL)
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		resp, err := httpClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, data, resp.Cookies()
	}
	login := func(username string) *http.Cookie {
		t.Helper()
		status, _, cookies := call(http.MethodPost, "/api/auth/login", map[string]string{"username": username, "password": secret}, nil)
		if status != http.StatusOK || len(cookies) != 1 || !cookies[0].Secure || !cookies[0].HttpOnly {
			t.Fatalf("HTTPS login for %s failed: status=%d", username, status)
		}
		return cookies[0]
	}
	adminCookie, viewerCookie := login("smoke-admin"), login("smoke-viewer")
	status, data, _ := call(http.MethodGet, "/api/tasks", nil, adminCookie)
	var catalog struct {
		Tasks []struct { ID int `json:"id"` } `json:"tasks"`
	}
	if status != http.StatusOK || json.Unmarshal(data, &catalog) != nil || len(catalog.Tasks) != 1 || catalog.Tasks[0].ID < 1 {
		t.Fatalf("expected exactly one fixture task: status=%d body=%s", status, data)
	}
	request := map[string]any{"kind": "task", "task_id": catalog.Tasks[0].ID}
	if code, _, _ := call(http.MethodPost, "/api/sessions", request, nil); code != http.StatusUnauthorized {
		t.Fatalf("anonymous task creation: %d", code)
	}
	if code, _, _ := call(http.MethodPost, "/api/sessions", request, viewerCookie); code != http.StatusForbidden {
		t.Fatalf("viewer task creation: %d", code)
	}
	for _, path := range []string{"/api/schedules", "/api/remote-workspaces", "/api/remote-workspace-git"} {
		if code, _, _ := call(http.MethodPost, path, request, adminCookie); code != http.StatusForbidden {
			t.Fatalf("unsupported execution surface %s: %d", path, code)
		}
	}
	status, data, _ = call(http.MethodPost, "/api/sessions", request, adminCookie)
	var meta session.Metadata
	if status != http.StatusCreated || json.Unmarshal(data, &meta) != nil || meta.ID == "" || meta.OwnerUserID != string(admin.UserID) || meta.ProjectID != string(admin.ProjectID) {
		t.Fatalf("expected an owned broker task: status=%d body=%s", status, data)
	}
	ready := false
	for until := time.Now().Add(5 * time.Second); time.Now().Before(until); {
		status, data, _ = call(http.MethodGet, "/api/sessions/"+meta.ID, nil, adminCookie)
		if status == http.StatusOK && json.Unmarshal(data, &meta) == nil && meta.ExitCode != nil {
			if *meta.ExitCode != 0 {
				t.Fatalf("HTTPS fixture task exited %d", *meta.ExitCode)
			}
			ready = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !ready {
		t.Fatal("HTTPS fixture task did not terminate")
	}
	if marker, err := os.ReadFile(filepath.Join(workspace, "https-executor-marker.txt")); err != nil || string(marker) != "2000\n" {
		t.Fatalf("HTTPS task was not observed as executor UID 2000: %q, %v", marker, err)
	}
	t.Log("HTTPS: Shared Server auth and role checks passed; approved task ran as UID 2000 in the executor")
	if err := client.ShutdownBroker(); err != nil {
		t.Fatal(err)
	}
	for until := time.Now().Add(5 * time.Second); time.Now().Before(until); {
		if _, err := client.ListWithError(); err != nil {
			status, data, _ := call(http.MethodPost, "/api/sessions", request, adminCookie)
			if status != http.StatusInternalServerError || !strings.Contains(string(data), "session broker") || service.fallback != nil {
				t.Fatalf("HTTPS did not fail closed after broker stop: status=%d body=%s", status, data)
			}
			t.Log("HTTPS: authenticated task start failed after broker shutdown; no daemon-local fallback")
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("broker did not stop")
}
