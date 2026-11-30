package server

import (
	"os"
	"strings"
)

// UCE migration modes. "auto" is the shipped default after technical
// acceptance: UCE is advertised and legacy Python is opt-in only. "legacy"
// restores the old tool set explicitly; "off" disables both mutation lanes.
func agentMutationMode() string {
	mode := strings.ToLower(strings.TrimSpace(os.Getenv("TASKDECK_EDIT_MODE")))
	switch mode {
	case "legacy", "manual":
		return "legacy"
	case "off", "none", "disabled":
		return "off"
	default:
		return "uce"
	}
}

func agentUCEToolEnabled() bool         { return agentMutationMode() == "uce" }
func agentLegacyPatchToolEnabled() bool { return agentMutationMode() == "legacy" }
