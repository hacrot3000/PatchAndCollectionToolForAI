package server

import "fmt"

// Runtime registries must follow the same tenant boundary as durable journals.
// Local mode preserves existing workspace keys. An unavailable shared scope
// never falls back to local or another verified tenant namespace. The isolated
// per-server quarantine namespace is not execution authority.
func (s *Server) agentRuntimeNamespace(localWorkspace string) string {
	if !s.Config.SharedServerEnabled { return localWorkspace }
	scope, err := s.agentProviderProjectScope()
	if err != nil || scope == "" {
		return fmt.Sprintf("taskdeck-runtime-unavailable:%p:%s",s,s.Config.SharedProjectID)
	}
	return "taskdeck-runtime:"+scope
}

func (s *Server) agentOwnerJournalRuntimeNamespace() string {
	return s.agentRuntimeNamespace(s.agentOwnerWorkspace())
}
