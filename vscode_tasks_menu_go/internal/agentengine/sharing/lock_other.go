//go:build !linux

package sharing
import "bletonfc/vscode_tasks_menu/internal/agentengine"
func lock(string)(func(),error){return nil,agentengine.ErrUnsupported}
