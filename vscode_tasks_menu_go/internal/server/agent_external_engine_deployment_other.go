//go:build !linux || (!amd64 && !arm64)

package server

import "bletonfc/vscode_tasks_menu/internal/config"

// The managed local OpenCode runtime currently supports Linux amd64/arm64
// only. Other builds retain the existing Native entrypoint.
func LoadLocalExternalStartup(string,config.Config)(ExternalAgentStartup,error){return nil,nil}
