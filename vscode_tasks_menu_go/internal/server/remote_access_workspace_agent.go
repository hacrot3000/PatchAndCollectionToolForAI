package server

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"sort"
	"strings"
	"sync"

	"bletonfc/vscode_tasks_menu/internal/remoteportal"
	"bletonfc/vscode_tasks_menu/internal/remotetransport"
)

// remoteWorkspaceAgentMatches prevents cross-workspace confused-deputy
// authorization. The Portal and Relay can be completely malicious: neither
// can provide a replacement for the owner-only Agent identity on this host.
//
// Fail closed if the identity has been removed. Never silently generate a
// fresh private key during login authorization, and never use a Device ID
// from PHP, a ticket or an untrusted browser message as the trust anchor.
func (s *Server) remoteWorkspaceAgentMatches(
 agent *remoteportal.Agent, channel *remotetransport.Channel,
) bool {
 if s==nil || agent==nil || channel==nil || !channel.Established() ||
  s.Workspace=="" || s.Config.RemotePortalURL=="" {
  return false
 }
 if agent.PortalOrigin()!=strings.TrimSuffix(s.Config.RemotePortalURL,"/") {
  return false
 }
 path,err:=remoteportal.DefaultIdentityPath(s.Workspace)
 if err!=nil{return false}
 trusted,err:=remoteportal.LoadExistingIdentity(path)
 if err!=nil{return false}
 deviceID:=trusted.DeviceID()
 return agent.DeviceID()==deviceID && channel.BoundDeviceID()==deviceID
}

type remoteE2EESessionScope struct {
	rootID       string
	generation   uint64
	digest       [32]byte
	multiSource  bool
	acknowledged bool
}

var (
	remoteE2EEScopeMu        sync.Mutex
	remoteE2EEScopeBySession = map[*remoteTaskDeckSession]*remoteE2EESessionScope{}
)

func remoteE2EEPurgeSessionScope(session *remoteTaskDeckSession) {
	if session == nil {
		return
	}
	remoteE2EEScopeMu.Lock()
	delete(remoteE2EEScopeBySession, session)
	remoteE2EEScopeMu.Unlock()
}

func lookupRemoteE2EESessionScope(session *remoteTaskDeckSession) *remoteE2EESessionScope {
	if session == nil {
		return nil
	}
	remoteE2EEScopeMu.Lock()
	defer remoteE2EEScopeMu.Unlock()
	state := remoteE2EEScopeBySession[session]
	if state == nil {
		state = &remoteE2EESessionScope{rootID: workspacePrimaryRootID}
		remoteE2EEScopeBySession[session] = state
	}
	return state
}

func remoteE2EEWorkspaceCatalogDigest(views []workspaceRootView) (generation uint64, digest [32]byte, multiSource bool) {
	sorted := append([]workspaceRootView(nil), views...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })
	h := sha256.New()
	attached := 0
	for _, view := range sorted {
		if !view.Available {
			continue
		}
		if view.Attached {
			attached++
		}
		_, _ = h.Write([]byte(view.ID))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(view.Name))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(view.Path))
		_, _ = h.Write([]byte{0})
	}
	sum := h.Sum(nil)
	copy(digest[:], sum)
	generation = binary.BigEndian.Uint64(sum[:8])
	multiSource = attached > 0
	return generation, digest, multiSource
}

func (s *Server) refreshRemoteE2EEWorkspaceBinding(session *remoteTaskDeckSession) (*remoteE2EESessionScope, error) {
	denied := remotetransport.ErrRemoteActionDenied
	if s == nil || session == nil || s.Workspace == "" {
		return nil, denied
	}
	views, err := s.workspaceRootViews(true)
	if err != nil {
		return nil, denied
	}
	generation, digest, multiSource := remoteE2EEWorkspaceCatalogDigest(views)
state := lookupRemoteE2EESessionScope(session)
	if state == nil {
		return nil, denied
	}
	if state.digest != ([32]byte{}) && state.digest != digest {
		session.Close()
		remoteE2EEPurgeSessionScope(session)
		return nil, denied
	}
	state.rootID = workspacePrimaryRootID
	state.generation = generation
	state.digest = digest
	state.multiSource = multiSource
	if !multiSource {
		state.acknowledged = true
	}
	return state, nil
}

func (s *Server) bindRemoteE2EESessionWorkspaceScope(session *remoteTaskDeckSession) error {
	_, err := s.refreshRemoteE2EEWorkspaceBinding(session)
	return err
}

func remoteE2EEBindingDigestHex(digest [32]byte) string {
	return hex.EncodeToString(digest[:])
}

func validRemoteE2EEBindingDigestHex(value string) bool {
	value = strings.TrimSpace(strings.ToLower(value))
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func (s *Server) remoteE2EEFeaturesScopeBinding(session *remoteTaskDeckSession) remotetransport.RemoteWorkspaceScope {
	var out remotetransport.RemoteWorkspaceScope
	state, err := s.refreshRemoteE2EEWorkspaceBinding(session)
	if err != nil || state == nil {
		return out
	}
	out.WorkspaceRootID = state.rootID
	out.BindingGeneration = state.generation
	out.BindingDigest = remoteE2EEBindingDigestHex(state.digest)
	out.MultiSource = state.multiSource
	return out
}

func (s *Server) acknowledgeRemoteE2EEScopeNegotiation(
	session *remoteTaskDeckSession, operation, bindingDigest string,
) {
	if session == nil || operation != remotetransport.RemoteActionSessionFeatures {
		return
	}
	bindingDigest = strings.TrimSpace(strings.ToLower(bindingDigest))
	if !validRemoteE2EEBindingDigestHex(bindingDigest) {
		return
	}
	state, err := s.refreshRemoteE2EEWorkspaceBinding(session)
	if err != nil || state == nil {
		return
	}
	if bindingDigest == remoteE2EEBindingDigestHex(state.digest) {
		state.acknowledged = true
	}
}

func remoteE2EEScopeNegotiationAllowed(operation string) bool {
	return operation == remotetransport.RemoteActionSessionPing ||
		operation == remotetransport.RemoteActionSessionFeatures ||
		operation == remotetransport.RemoteActionProjectInfo
}

func (s *Server) enforceRemoteE2EESessionScope(
	session *remoteTaskDeckSession, operation, bindingDigest string,
) error {
	denied := remotetransport.ErrRemoteActionDenied
	if session == nil {
		return denied
	}
	if session.closed.Load() {
		remoteE2EEPurgeSessionScope(session)
		return denied
	}
	state, err := s.refreshRemoteE2EEWorkspaceBinding(session)
	if err != nil || state == nil {
		return denied
	}
	s.acknowledgeRemoteE2EEScopeNegotiation(session, operation, bindingDigest)
	if state.multiSource && !state.acknowledged && !remoteE2EEScopeNegotiationAllowed(operation) {
		return denied
	}
	return nil
}
