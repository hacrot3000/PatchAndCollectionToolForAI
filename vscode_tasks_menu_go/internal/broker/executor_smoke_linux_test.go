//go:build linux && executor_smoke

package broker

import (
	"context"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"bletonfc/vscode_tasks_menu/internal/session"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/config"
	"bletonfc/vscode_tasks_menu/internal/identity"
	"bletonfc/vscode_tasks_menu/internal/server"
	"bletonfc/vscode_tasks_menu/internal/tasks"
)

// This fixture is opt-in and uses disposable Docker mounts. It never starts a
// production daemon, exposes a listener on the network, or runs project code.
func TestExecutorContainerSmoke(t *testing.T) {
	const workspace = "/workspace"
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	switch os.Getenv("TASKDECK_EXECUTOR_SMOKE_ROLE") {
	case "broker":
		if os.Getenv("XDG_RUNTIME_DIR") != "/broker-link" {
			t.Fatal("unexpected broker state mount")
		}
		manager, err := session.NewCredentialSeparatedManager(4<<20, 2000, 2000)
		if err != nil {
			t.Fatal(err)
		}
		if err := runWithManager(ctx, workspace, log.New(os.Stdout, "", 0), manager); err != nil {
			t.Fatal(err)
		}
	case "probe":
		var client *Client
		var err error
		for until := time.Now().Add(15 * time.Second); time.Now().Before(until); {
			client, err = NewExternalClient(ctx, workspace, filepath.Join("/broker-link", "vscode_tasks_menu", "c52ddf65534b7b46", "session-broker.sock"), 0)
			if err == nil {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if err != nil || client == nil {
			t.Fatalf("executor not reachable: %v", err)
		}
		defer client.Close()
		if err := os.WriteFile("/private/taskdeck/identity.db", []byte("test fixture only\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile("/private/taskdeck/tls.key", []byte("test fixture only\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		service := NewCompatibilityService(client)
		defer service.Close()
		if service.fallback != nil {
			t.Fatal("executor probe must not have a local fallback")
		}
		meta, err := service.Start(tasks.Execution{
			TaskID: 1, Label: "Executor Docker isolation probe", SessionKind: tasks.SessionKindTask,
			OwnerUserID: "fixture-user", ProjectID: "fixture-project", Command: "/bin/sh", Cwd: workspace,
			Env: []string{"PATH=/usr/bin:/bin"}, Args: []string{"-ec", `
test "$(id -u)" = 2000
test "$(id -g)" = 2000
test "$(id -G)" = 2000
grep -Eq '^NoNewPrivs:[[:space:]]+1$' /proc/self/status
grep -Eq '^CapEff:[[:space:]]+0+$' /proc/self/status
grep -Eq '^CapPrm:[[:space:]]+0+$' /proc/self/status
test ! -x /broker-link
if (cd /broker-link) 2>/dev/null; then
    echo 'workload can enter broker control directory' >&2
    exit 20
fi

test ! -e /private/taskdeck/identity.db
test ! -e /private/taskdeck/tls.key
test ! -e /etc/taskdeck/server.ini
test ! -e /var/lib/taskdeck
test ! -e /var/run/docker.sock
test ! -e /data/projects
printf '%s\n' executor-marker > /workspace/executor-marker.txt
`},
		})
		if err != nil {
			t.Fatal(err)
		}
		if meta.OwnerUserID != "fixture-user" || meta.ProjectID != "fixture-project" {
			t.Fatalf("broker lost session ownership: %+v", meta)
		}
		for until := time.Now().Add(12 * time.Second); time.Now().Before(until); {
			current, ok := service.Metadata(meta.ID)
			if ok && current.ExitCode != nil {
				if *current.ExitCode != 0 {
					backlog, _, stopStream, err := service.Subscribe(meta.ID)
					if err == nil {
						stopStream()
					}
					t.Fatalf("container workload failed: exit=%d; probe output=%q; stream error=%v", *current.ExitCode, backlog, err)
				}
				if body, err := os.ReadFile(filepath.Join(workspace, "executor-marker.txt")); err != nil || string(body) != "executor-marker\n" {
					t.Fatalf("workspace marker not visible from probe container: %q, %v", body, err)
				}
				for _, name := range []string{"identity.db", "tls.key"} {
					f, err := os.Open(filepath.Join("/private/taskdeck", name))
					if err != nil {
						t.Fatal(err)
					}
					body, err := io.ReadAll(f)
					_ = f.Close()
					if err != nil || string(body) != "test fixture only\n" {
						t.Fatalf("private fixture changed: %s: %v", name, err)
					}
				}
				t.Log("broker launched the owned workload in the executor container; its private-fixture absence checks and workspace write passed")
				checkTerminalUnavailable := smokeExecutorTerminal(t, ctx, workspace, service)
				smokeExecutorHTTPS(t, ctx, workspace, client, service)
				checkTerminalUnavailable()
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatal("executor workload did not exit")
	default:
		t.Skip("run only in the disposable executor Docker smoke project")
	}
}

// smokeExecutorTerminal exercises Shared Server terminal sessions through the external broker.
func smokeExecutorTerminal(t *testing.T, ctx context.Context, workspace string, service *CompatibilityService) func() {
	t.Helper()
	if service.fallback != nil {
		t.Fatal("executor probe must not have a local fallback")
	}
	store, err := identity.OpenSQLiteStore(ctx, "/private/taskdeck/https-terminal-identity.db")
	if err != nil {
		t.Fatal(err)
	}
	var seed [32]byte
	if _, err := rand.Read(seed[:]); err != nil {
		store.Close()
		t.Fatal(err)
	}
	secret := hex.EncodeToString(seed[:])
	hash, err := identity.HashPassword(ctx, secret)
	if err != nil {
		store.Close()
		t.Fatal(err)
	}
	now := time.Now().UTC()
	admin, err := store.BootstrapFirstAdmin(ctx, "executor-terminal-smoke", "terminal-admin", hash, now)
	if err != nil {
		store.Close()
		t.Fatal(err)
	}
	if err := store.SeedSystemRoles(ctx); err != nil {
		store.Close()
		t.Fatal(err)
	}
	viewer, err := identity.NewID()
	if err != nil {
		store.Close()
		t.Fatal(err)
	}
	if err := store.CreateProjectUser(ctx, identity.User{
		ID: viewer, Username: "terminal-viewer", PasswordHash: hash, Enabled: true, CreatedAt: now, UpdatedAt: now,
	}, identity.ProjectMember{
		ProjectID: admin.ProjectID, UserID: viewer, RoleID: "system:viewer", Enabled: true, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		store.Close()
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Protocol = config.ProtocolHTTPS
	cfg.SharedServerEnabled = true
	cfg.SharedProjectID = "executor-terminal-smoke"
	srv := &server.Server{Workspace: workspace, Config: cfg, Sessions: service, Identity: store}
	tls := httptest.NewTLSServer(srv.ExecutorSmokeHandler())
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
		resp, err := tls.Client().Do(r)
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
	status, _, cookies := call(http.MethodPost, "/api/auth/login", map[string]string{"username": "terminal-admin", "password": secret}, nil)
	if status != http.StatusOK || len(cookies) != 1 {
		t.Fatalf("HTTPS login for terminal smoke failed: status=%d", status)
	}
	adminCookie := cookies[0]
	status, _, cookies = call(http.MethodPost, "/api/auth/login", map[string]string{"username": "terminal-viewer", "password": secret}, nil)
	if status != http.StatusOK || len(cookies) != 1 {
		tls.Close()
		store.Close()
		t.Fatalf("HTTPS login for terminal viewer failed: status=%d", status)
	}
	viewerCookie := cookies[0]
	terminalReq := map[string]any{"kind": "terminal"}
	if code, _, _ := call(http.MethodPost, "/api/sessions", terminalReq, nil); code != http.StatusUnauthorized {
		tls.Close()
		store.Close()
		t.Fatalf("anonymous terminal creation: %d", code)
	}
	if code, _, _ := call(http.MethodPost, "/api/sessions", terminalReq, viewerCookie); code != http.StatusForbidden {
		tls.Close()
		store.Close()
		t.Fatalf("viewer terminal creation: %d", code)
	}
	status, data, _ := call(http.MethodPost, "/api/sessions", terminalReq, adminCookie)
	var meta session.Metadata
	if status != http.StatusCreated || json.Unmarshal(data, &meta) != nil || meta.ID == "" || len(meta.ID) != 24 {
		tls.Close()
		store.Close()
		t.Fatalf("expected owned HTTPS terminal: status=%d body=%s", status, data)
	}
	if meta.OwnerUserID != string(admin.UserID) || meta.ProjectID != string(admin.ProjectID) || meta.Kind != tasks.SessionKindTerminal {
		tls.Close()
		store.Close()
		t.Fatalf("unexpected terminal ownership: %+v", meta)
	}
	t.Log("HTTPS: Shared Server auth passed; admin terminal session created via broker while connected")
	return func() {
		t.Helper()
		if service.fallback != nil {
			t.Fatal("executor probe must not have a local fallback after broker shutdown")
		}
		status, data, _ := call(http.MethodPost, "/api/sessions", terminalReq, adminCookie)
		if status != http.StatusInternalServerError || !strings.Contains(string(data), "session broker") {
			t.Fatalf("HTTPS did not fail closed for terminal after broker stop: status=%d body=%s", status, data)
		}
		tls.Close()
		store.Close()
		t.Log("HTTPS: terminal start failed after broker shutdown; no daemon-local fallback")
	}
}
