package broker

import (
	"fmt"
	"time"

	"bletonfc/vscode_tasks_menu/internal/session"
	"bletonfc/vscode_tasks_menu/internal/tasks"
)

// CompatibilityService preserves sessions owned by an older long-lived broker
// while routing only executions that need newer Patch protocol capabilities to
// a daemon-local Manager. This avoids killing user terminals during an update.
type CompatibilityService struct {
	primary  *Client
	fallback *session.Manager
}

var _ session.Service = (*CompatibilityService)(nil)
var _ session.ProtocolStateProvider = (*CompatibilityService)(nil)
var _ session.ProtocolCommandWriter = (*CompatibilityService)(nil)
var _ session.TerminalCloner = (*CompatibilityService)(nil)

func NewCompatibilityService(primary *Client) *CompatibilityService {
	s := &CompatibilityService{primary: primary}
	if primary == nil || !primary.external {
		s.fallback = session.NewManager(4 << 20)
	}
	return s
}

// Keep remote-managed short tasks on the daemon's local session manager:
 // the broker output API cannot attest monotonically increasing byte offsets.
 // Never send this operation through a broker HTTP process launch.
func (s *CompatibilityService) StartRemoteManagedProcess(spec tasks.Execution)(session.Metadata,error){
	if s != nil && s.primary != nil && s.primary.external {
		return session.Metadata{}, fmt.Errorf("remote managed task unavailable: external executor does not implement its output protocol")
	}
 if s==nil||s.fallback==nil||spec.SessionKind!=tasks.SessionKindTask||
  spec.TaskID<1||spec.OwnerUserID==""||spec.ProjectID==""{
  return session.Metadata{},fmt.Errorf("remote managed task requires local owner")
 }
 return s.fallback.StartRemoteManagedProcess(spec)
}
func (s *CompatibilityService) ReadOutputWindow(id string,offset int64,limit int)(session.OutputWindow,error){
 if s==nil||!s.local(id){
  return session.OutputWindow{},fmt.Errorf("offset reader supports daemon-local task only")
 }
 return s.fallback.ReadOutputWindow(id,offset,limit)
}

func (s *CompatibilityService) NeedsPatchProtocolFallback() bool {
	if s == nil || s.primary == nil {
		return true
	}
	return !s.primary.SupportsPatchProtocolEvents() || !s.primary.SupportsPatchProtocolCommands()
}

func (s *CompatibilityService) SupportsSessionOwnership() bool {
	return s != nil && s.primary != nil && s.primary.SupportsSessionOwnership()
}

// Private execution must remain broker-owned, never silently fall back
// to the daemon-local manager when an old broker is still running.
func (s *CompatibilityService) SupportsPrivateNativeRuntime() bool {
    return s!=nil && s.primary!=nil && s.primary.SupportsPrivateNativeRuntime()
}

func (s *CompatibilityService) SupportsTerminalClone() bool {
	if s == nil {
		return false
	}
	if s.fallback != nil {
		return true
	}
	return s.primary != nil && s.primary.SupportsTerminalClone()
}


func (s *CompatibilityService) useFallback(spec tasks.Execution) bool {
	if s == nil || s.primary == nil || !spec.ProtocolEvents {
		return s == nil || s.primary == nil
	}
	if !s.primary.SupportsPatchProtocolEvents() {
		return true
	}
	return spec.ProtocolCommands && !s.primary.SupportsPatchProtocolCommands()
}

func (s *CompatibilityService) local(id string) bool {
	if s == nil || s.fallback == nil {
		return false
	}
	_, ok := s.fallback.Metadata(id)
	return ok
}

func (s *CompatibilityService) Close() {
	if s != nil && s.fallback != nil {
		s.fallback.Shutdown(2 * time.Second)
	}
}

func (s *CompatibilityService) List() []session.Metadata {
	out := append([]session.Metadata(nil), s.primary.List()...)
	if s.fallback != nil {
		out = append(out, s.fallback.List()...)
	}
	return out
}

func (s *CompatibilityService) Start(spec tasks.Execution) (session.Metadata, error) {
    if session.PrivateNativeRuntimeRequested(spec) {
        if !s.SupportsPrivateNativeRuntime(){return session.Metadata{},fmt.Errorf("private native runtime requires upgraded local broker")}
        return s.primary.Start(spec)
    }
	if s.useFallback(spec) {
		if s.fallback == nil {
			return session.Metadata{}, fmt.Errorf("external executor lacks requested Patch protocol; local execution is disabled")
		}
		return s.fallback.Start(spec)
	}
	return s.primary.Start(spec)
}

func (s *CompatibilityService) Metadata(id string) (session.Metadata, bool) {
	if s.local(id) {
		return s.fallback.Metadata(id)
	}
	return s.primary.Metadata(id)
}

func (s *CompatibilityService) SetTitle(id, title string) (session.Metadata, error) {
	if s.local(id) {
		return s.fallback.SetTitle(id, title)
	}
	return s.primary.SetTitle(id, title)
}

func (s *CompatibilityService) Input(id string, data []byte) error {
	if s.local(id) {
		return s.fallback.Input(id, data)
	}
	return s.primary.Input(id, data)
}

func (s *CompatibilityService) Resize(id string, rows, cols uint16) error {
	if s.local(id) {
		return s.fallback.Resize(id, rows, cols)
	}
	return s.primary.Resize(id, rows, cols)
}

func (s *CompatibilityService) Stop(id string) error {
	if s.local(id) {
		return s.fallback.Stop(id)
	}
	return s.primary.Stop(id)
}

func (s *CompatibilityService) Terminate(id string) error {
	if s.local(id) {
		return s.fallback.Terminate(id)
	}
	return s.primary.Terminate(id)
}

func (s *CompatibilityService) ProcessTree(id string) ([]session.ProcessInfo, error) {
	if s.local(id) {
		return s.fallback.ProcessTree(id)
	}
	return s.primary.ProcessTree(id)
}

func (s *CompatibilityService) Kill(id string) error {
	if s.local(id) {
		return s.fallback.Kill(id)
	}
	return s.primary.Kill(id)
}

func (s *CompatibilityService) Clear(id string) error {
	if s.local(id) {
		return s.fallback.Clear(id)
	}
	return s.primary.Clear(id)
}

func (s *CompatibilityService) Remove(id string) error {
	if s.local(id) {
		return s.fallback.Remove(id)
	}
	return s.primary.Remove(id)
}

func (s *CompatibilityService) Subscribe(id string) ([]byte, <-chan []byte, func(), error) {
	if s.local(id) {
		return s.fallback.Subscribe(id)
	}
	return s.primary.Subscribe(id)
}

func (s *CompatibilityService) CurrentCwd(id string) (string, error) {
	if s.local(id) {
		return s.fallback.CurrentCwd(id)
	}
	return s.primary.CurrentCwd(id)
}

func (s *CompatibilityService) CloneTerminal(id string, options session.TerminalCloneOptions) (session.Metadata, error) {
	if s.local(id) {
		return s.fallback.CloneTerminal(id, options)
	}
	if s == nil || s.primary == nil || !s.primary.SupportsTerminalClone() {
		return session.Metadata{}, fmt.Errorf("session broker does not support %s capability; restart TaskDeck to enable terminal cloning", CapabilityTerminalClone)
	}
	return s.primary.CloneTerminal(id, options)
}

func (s *CompatibilityService) ProtocolState(id string) (session.ProtocolState, error) {
	if s.local(id) {
		return s.fallback.ProtocolState(id)
	}
	return s.primary.ProtocolState(id)
}

func (s *CompatibilityService) ProtocolCommand(id string, data []byte) error {
	if s.local(id) {
		return s.fallback.ProtocolCommand(id, data)
	}
	return s.primary.ProtocolCommand(id, data)
}
