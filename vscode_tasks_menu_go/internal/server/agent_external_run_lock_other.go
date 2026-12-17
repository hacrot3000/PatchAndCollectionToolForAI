//go:build !linux

package server

import "bletonfc/vscode_tasks_menu/internal/agentengine"

func lockExternalRunLedger(string)(func(),error){return nil,agentengine.ErrUnsupported}
