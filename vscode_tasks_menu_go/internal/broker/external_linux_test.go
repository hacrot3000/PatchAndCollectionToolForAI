//go:build linux

package broker

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bletonfc/vscode_tasks_menu/internal/tasks"
)

func TestExternalClientTrustAndFailure(t *testing.T) {
	for _, tc := range []struct {
		name string
		modify func(*Info)
		wrongUID bool
		wantError string
	}{
		{name: "ready"},
		{name: "wrong-uid", wrongUID: true, wantError: "peer UID mismatch"},
		{name: "wrong-workspace", modify: func(i *Info) { i.Workspace = "/other" }, wantError: "identity mismatch"},
		{name: "legacy", modify: func(i *Info) { i.Capabilities = nil }, wantError: "both Patch protocol"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, err := os.MkdirTemp("/tmp", "td-executor-")
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(root)
			localState := filepath.Join(root, "daemon")
			t.Setenv("XDG_RUNTIME_DIR", localState)
			socket := filepath.Join(root, "broker.sock")
			listener, err := net.Listen("unix", socket)
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			if err := os.Chmod(socket, 0o600); err != nil {
				t.Fatal(err)
			}
			info := Info{ProtocolVersion: ProtocolVersion, PID: os.Getpid(), Workspace: "/workspace", SocketPath: socket,
				Capabilities: []string{CapabilitySessionOwnership, CapabilityPatchProtocolEvents, CapabilityPatchProtocolCommands}}
			if tc.modify != nil {
				tc.modify(&info)
			}
			server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/v1/info" {
					http.NotFound(w, r)
					return
				}
				_ = json.NewEncoder(w).Encode(info)
			})}
			defer server.Close()
			go server.Serve(listener)
			uid := uint32(os.Getuid())
			if tc.wrongUID {
				uid++
			}
			client, err := NewExternalClient(context.Background(), "/workspace", socket, uid)
			if tc.wantError != "" {
				if client != nil || err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("expected %q, client=%v err=%v", tc.wantError, client, err)
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				defer client.Close()
				service := NewCompatibilityService(client)
				defer service.Close()
				if service.fallback != nil || len(service.List()) != 0 {
					t.Fatal("external client gained a daemon-local session manager")
				}
				if _, err := service.StartRemoteManagedProcess(tasks.Execution{
					SessionKind: tasks.SessionKindTask, TaskID: 1, OwnerUserID: "owner", ProjectID: "smoke",
				}); err == nil || !strings.Contains(err.Error(), "external executor") {
					t.Fatalf("expected an explicit external managed-process rejection: %v", err)
				}
				if err := server.Close(); err != nil {
					t.Fatal(err)
				}
				if _, err := service.Start(tasks.Execution{}); err == nil {
					t.Fatal("disconnected executor accepted a start")
				}
				client.info.Capabilities = nil
				if _, err := service.Start(tasks.Execution{ProtocolEvents: true}); err == nil || !strings.Contains(err.Error(), "local execution is disabled") {
					t.Fatalf("missing protocol must not fall back to the daemon: %v", err)
				}
				if _, err := client.Start(tasks.Execution{ProtocolEvents: true}); err == nil || !strings.Contains(err.Error(), "local execution is disabled") {
					t.Fatalf("external client must reject missing Patch capabilities before wire downgrade: %v", err)
				}
			}
			if _, err := os.Stat(localState); !os.IsNotExist(err) {
				t.Fatalf("touched daemon state: %v", err)
			}
		})
	}
}

func TestExternalClientRejectsMissingAndWorkspaceSocket(t *testing.T) {
	for _, tc := range []struct{ path, want string }{
		{"/workspace/broker.sock", "outside the workspace"},
		{filepath.Join(t.TempDir(), "missing.sock"), "external executor unavailable"},
	} {
		client, err := NewExternalClient(context.Background(), "/workspace", tc.path, uint32(os.Getuid()))
		if client != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("path %q: expected %q, client=%v err=%v", tc.path, tc.want, client, err)
		}
	}
}

func TestExternalClientRejectsSymlinkSocketAndWorldAccessibleSocket(t *testing.T) {
	root, err := os.MkdirTemp("/tmp", "td-socket-")
	if err != nil { t.Fatal(err) }
	defer os.RemoveAll(root)
	socket := filepath.Join(root, "broker.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil { t.Fatal(err) }
	defer listener.Close()
	if err := os.Chmod(socket, 0o666); err != nil { t.Fatal(err) }
	if client, err := NewExternalClient(context.Background(), "/workspace", socket, uint32(os.Getuid())); err == nil || client != nil || !strings.Contains(err.Error(), "without other-user permissions") {
		if client != nil { client.Close() }
		t.Fatalf("world-accessible socket accepted: %v", err)
	}
	if err := os.Chmod(socket, 0o600); err != nil { t.Fatal(err) }
	alias := filepath.Join(root, "alias.sock")
	if err := os.Symlink(socket, alias); err != nil { t.Fatal(err) }
	if client, err := NewExternalClient(context.Background(), "/workspace", alias, uint32(os.Getuid())); err == nil || client != nil || !strings.Contains(err.Error(), "must not traverse symlinks") {
		if client != nil { client.Close() }
		t.Fatalf("symlink socket accepted: %v", err)
	}
}
