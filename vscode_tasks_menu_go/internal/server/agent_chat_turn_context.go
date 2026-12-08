package server

import "context"

// agentServerContext returns the daemon lifecycle context. Provider turns are
// deliberately detached from HTTP request cancellation, but remain bounded by
// their own timeout and are cancelled when the daemon shuts down.
func (s *Server) agentServerContext() context.Context {
	if s == nil {
		return context.Background()
	}
	s.agentRunMu.Lock()
	ctx := s.agentRunCtx
	s.agentRunMu.Unlock()
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

// Preserve the verified login identity, not the cookie or request lifetime.
// Closing a browser tab must not cancel a submitted turn; revoking that
// specific login session does. Other browser sessions are independent.
func(s *Server) agentServerContextForRequest(request context.Context) context.Context {
 ctx:=s.agentServerContext()
 if binding,ok:=request.Value(agentBrowserSessionContextKey{}).(agentBrowserSessionBinding);ok{
  ctx=context.WithValue(ctx,agentBrowserSessionContextKey{},binding)
 }
 return ctx
}
