package server

import (
 "strings"
 "testing"
)

// Old protocol fixtures exercise the preserved historical native lifecycle
// with an internal policy dependency, never the release configuration.
// Setenv prohibits parallel use; atomic swap protects background readers.
func historicalAgentModeFixture(t *testing.T,mode string){
 t.Helper()
 t.Setenv("TASKDECK_EDIT_MODE",mode)
 resolve:=func(value string)string{
  switch strings.ToLower(strings.TrimSpace(value)){case "legacy","manual":return "legacy"}
  return configuredAgentMutationMode(value)
 }
 old:=agentMutationModeResolver.Swap(&resolve)
 t.Cleanup(func(){agentMutationModeResolver.Store(old)})
}
