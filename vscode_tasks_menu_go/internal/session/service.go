package session

import (
    "runtime"
    "bletonfc/vscode_tasks_menu/internal/tasks"
)

// Service is the session capability surface consumed by the HTTP/WebSocket
// server. Manager implements it directly. A broker-backed client can implement
// the same contract without changing public browser APIs.
type Service interface {
	List() []Metadata
	Start(tasks.Execution) (Metadata, error)
	Metadata(string) (Metadata, bool)
	SetTitle(string, string) (Metadata, error)
	Input(string, []byte) error
	Resize(string, uint16, uint16) error
	Stop(string) error
	Kill(string) error
	Clear(string) error
	Remove(string) error
	Subscribe(string) ([]byte, <-chan []byte, func(), error)
	CurrentCwd(string) (string, error)
}

// OwnershipCapability marks services that preserve the authenticated owner and
// project on every session. Shared-server routes fail closed without it.
type OwnershipCapability interface {
	SupportsSessionOwnership() bool
}

type TerminalCloneOptions struct {
	OwnerUserID string
	ProjectID   string
}

// TerminalCloner is optional so a daemon can keep using an older long-lived
// broker after self-update. Callers must fail clearly when the active service
// cannot clone terminals instead of breaking the base Service contract.
type TerminalCloner interface {
	SupportsTerminalClone() bool
	CloneTerminal(string, TerminalCloneOptions) (Metadata, error)
}

var _ Service = (*Manager)(nil)

func (m *Manager) SupportsSessionOwnership() bool { return true }

// Optional capability avoids breaking the base Service contract for old
// brokers and remote executors.
type PrivateNativeRuntimeCapability interface {
    SupportsPrivateNativeRuntime() bool
}

func(m *Manager) SupportsPrivateNativeRuntime() bool { return m!=nil && runtime.GOOS!="windows" }
