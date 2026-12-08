//go:build linux

package session

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

// NewCredentialSeparatedManager is for a dedicated Linux broker, not the
// HTTPS daemon. The supervisor must provision inaccessible control paths
// and prevent privilege gains (e.g. no-new-privileges) in the workload.
// The kernel must apply these credentials at spawn; there is no retry under
// the broker's credentials if exec fails.
func NewCredentialSeparatedManager(maxScrollback int, uid, gid uint32) (*Manager, error) {
	if os.Geteuid() != 0 || uid == 0 || gid == 0 || uid == ^uint32(0) || gid == ^uint32(0) {
		return nil, fmt.Errorf("credential-separated broker requires root and a non-root workload UID/GID")
	}
	m := NewManager(maxScrollback)
	m.prepareCommand = func(cmd *exec.Cmd) {
		cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{
			Uid: uid, Gid: gid,
			// Do not carry any supplementary group from the broker.
			Groups: []uint32{},
		}}
	}
	return m, nil
}
