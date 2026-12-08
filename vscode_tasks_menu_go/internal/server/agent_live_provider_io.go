package server

import (
	"context"
	"errors"
	"sync"
	"time"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/identity"
)

const agentLivePermissionPoll = 2 * time.Second

// The guard is best-effort cancellation, not a distributed revocation lock.
// It checks before transport, periodically during I/O, and before accepting
// the final response. A cancelled request may already have reached upstream.
func (s *Server) beginAgentLiveIO(parent context.Context, owner string, permissions ...string) (context.Context, func() error, error) {
	if !s.Config.SharedServerEnabled {
		return parent, func() error { return nil }, nil
	}
	return s.beginAgentLiveIOWithInterval(parent, owner, agentLivePermissionPoll, permissions...)
}

func (s *Server) beginAgentLiveIOWithInterval(parent context.Context, owner string, interval time.Duration, permissions ...string) (context.Context, func() error, error) {
	check := func(ctx context.Context) error { return s.agentLivePermissionAdmission(ctx, owner, permissions...) }
	if err := check(parent); err != nil { return nil, nil, err }
	ctx, cancel := context.WithCancelCause(parent)
	pollCtx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-pollCtx.Done():
				return
			case <-ticker.C:
				if err := check(pollCtx); err != nil {
					if pollCtx.Err() == nil { cancel(err) }
					return
				}
			}
		}
	}()
	var once sync.Once
	var finalErr error
	finish := func() error {
		once.Do(func() {
			stop()
			<-done
			finalErr = context.Cause(ctx)
			cancel(nil)
			if finalErr == nil { finalErr = check(parent) }
		})
		return finalErr
	}
	return ctx, finish, nil
}

func (s *Server) guardedAgentProviderCall(ctx context.Context, owner string, permissions []string, call func(context.Context) (agentchat.ResponsesResult, error)) (agentchat.ResponsesResult, error) {
	guarded, finish, err := s.beginAgentLiveIO(ctx, owner, permissions...)
	if err != nil { return agentchat.ResponsesResult{}, err }
	defer finish()
	result, err := call(guarded)
	if liveErr := finish(); liveErr != nil {
		var pe *agentchat.ProviderError
		if errors.As(liveErr, &pe) && pe.Code == "SHARED_AGENT_ACCESS_REVOKED" {
			return agentchat.ResponsesResult{}, &agentchat.ProviderError{
				Code:"SHARED_AGENT_ACCESS_REVOKED", Stage:"provider_admission",
				Message:"Project access was revoked or could not be verified during provider I/O; response withheld and delivery may require reconciliation.",
				Ambiguous:true,
			}
		}
		if err == nil { return agentchat.ResponsesResult{}, liveErr }
	}
	return result, err
}

func agentMessageIOPermissions() []string {
	return []string{identity.PermissionSettingsRead, identity.PermissionFilesRead}
}

func agentProbeIOPermissions() []string {
	return []string{identity.PermissionSettingsWrite}
}
