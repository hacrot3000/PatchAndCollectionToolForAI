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
	"sync/atomic"
	"testing"

	"bletonfc/vscode_tasks_menu/internal/tasks"
)

// Verify the guard while the broker is reachable. A disconnected broker would
// also return an error and therefore cannot prove that no downgrade was sent.
func TestExternalProtocolGuardBeforeWire(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "td-guard-")
	if err != nil { t.Fatal(err) }
	defer os.RemoveAll(dir)
	socket := filepath.Join(dir, "broker.sock")
	ln, err := net.Listen("unix", socket)
	if err != nil { t.Fatal(err) }
	defer ln.Close()
	if err := os.Chmod(socket, 0o600); err != nil { t.Fatal(err) }
	var launches int32
	info := Info{ProtocolVersion: ProtocolVersion, PID: os.Getpid(), Workspace: "/workspace", SocketPath: socket,
		Capabilities: []string{CapabilitySessionOwnership, CapabilityPatchProtocolEvents, CapabilityPatchProtocolCommands}}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/v1/info" {
			_ = json.NewEncoder(w).Encode(info)
			return
		}
		if r.Method == http.MethodPost && r.URL.Path == "/v1/sessions" {
			atomic.AddInt32(&launches, 1)
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"fixture"}`))
			return
		}
		http.NotFound(w, r)
	})}
	defer server.Close()
	go server.Serve(ln)
	client, err := NewExternalClient(context.Background(), "/workspace", socket, uint32(os.Getuid()))
	if err != nil { t.Fatal(err) }
	defer client.Close()
	client.info.Capabilities = []string{CapabilitySessionOwnership, CapabilityPatchProtocolEvents}
	if _, err := client.Start(tasks.Execution{ProtocolEvents: true, ProtocolCommands: true}); err == nil || !strings.Contains(err.Error(), "local execution is disabled") {
		t.Fatalf("missing command capability must be rejected: %v", err)
	}
	client.info.Capabilities = []string{CapabilitySessionOwnership}
	if _, err := client.Start(tasks.Execution{ProtocolEvents: true}); err == nil || !strings.Contains(err.Error(), "local execution is disabled") {
		t.Fatalf("missing events capability must be rejected: %v", err)
	}
	if got := atomic.LoadInt32(&launches); got != 0 { t.Fatalf("guard sent %d launch requests", got) }
	if _, err := client.Start(tasks.Execution{}); err != nil { t.Fatalf("reachable broker control failed: %v", err) }
	if got := atomic.LoadInt32(&launches); got != 1 { t.Fatalf("expected one control request, got %d", got) }
}
