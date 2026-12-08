//go:build linux

package broker

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// NewExternalClient connects to a supervisor-provisioned executor socket.
// The caller must provision a per-project socket directory not writable by
// workloads and use a peer UID reserved for the trusted broker. This client
// does not start or discover a local broker, read daemon state, or provide
// workload isolation by itself. The compatibility wrapper disables its local
// fallback when given an external client.
func NewExternalClient(ctx context.Context, workspace, socketPath string, peerUID uint32) (*Client, error) {
	if !filepath.IsAbs(workspace) || filepath.Clean(workspace) != workspace || workspace == "/" {
		return nil, fmt.Errorf("executor workspace must be a clean absolute project path")
	}
	if !filepath.IsAbs(socketPath) || filepath.Clean(socketPath) != socketPath || len(socketPath) > 107 {
		return nil, fmt.Errorf("executor socket must be a clean absolute Unix socket path")
	}
	if rel, err := filepath.Rel(workspace, socketPath); err != nil || (rel != ".." && (len(rel) < 3 || rel[:3] != "../")) {
		return nil, fmt.Errorf("executor socket must be outside the workspace")
	}
	dialer := net.Dialer{Timeout: time.Second}
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return dialExternalSocket(ctx, &dialer, socketPath, peerUID)
	}}
	client := &Client{workspace: workspace, transport: transport, external: true, http: &http.Client{
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}
	if err := client.probeExternal(ctx, socketPath); err != nil {
		client.Close()
		return nil, fmt.Errorf("external executor unavailable: %w", err)
	}
	return client, nil
}

func dialExternalSocket(ctx context.Context, dialer *net.Dialer, path string, wantUID uint32) (net.Conn, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	if resolved != path {
		return nil, fmt.Errorf("executor socket path must not traverse symlinks")
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSocket == 0 || info.Mode().Perm()&0o007 != 0 {
		return nil, fmt.Errorf("executor endpoint must be a Unix socket without other-user permissions")
	}
	conn, err := dialer.DialContext(ctx, "unix", path)
	if err != nil {
		return nil, err
	}
	if err := checkExternalPeer(conn.(*net.UnixConn), wantUID); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}

func checkExternalPeer(conn *net.UnixConn, wantUID uint32) error {
	raw, err := conn.SyscallConn()
	if err != nil {
		return err
	}
	var peer *syscall.Ucred
	var peerErr error
	if err := raw.Control(func(fd uintptr) {
		peer, peerErr = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	}); err != nil {
		return err
	}
	if peerErr != nil {
		return peerErr
	}
	if peer == nil || peer.Uid != wantUID {
		return fmt.Errorf("executor peer UID mismatch")
	}
	return nil
}

func (c *Client) probeExternal(ctx context.Context, socketPath string) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoint("/v1/info"), nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("executor info returned %s", resp.Status)
	}
	var live Info
	if err := json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 64<<10)).Decode(&live); err != nil {
		return fmt.Errorf("decode executor info: %w", err)
	}
	if live.ProtocolVersion != ProtocolVersion || live.Workspace != c.workspace || live.SocketPath != socketPath || live.PID < 1 {
		return fmt.Errorf("executor protocol, workspace or socket identity mismatch")
	}
	c.info = live
	if !c.SupportsSessionOwnership() || !c.SupportsPatchProtocolEvents() || !c.SupportsPatchProtocolCommands() {
		return fmt.Errorf("executor must support session ownership and both Patch protocol capabilities")
	}
	return nil
}
