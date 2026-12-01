package uct

import (
	"fmt"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
)

// Compact projects durable task-plan metadata for model-facing instructions.
func Compact(p *agentchat.TaskPlan) string {
	if p == nil {
		return ""
	}
	done, total := agentchat.TaskPlanProgress(p)
	lines := []string{fmt.Sprintf("T %d/%d %s", done, total, trunc(strings.TrimSpace(p.Goal), 120))}
	if next := agentchat.TaskPlanNext(p); next != nil {
		lines = append(lines, next.ID+" "+trunc(next.Title, 72))
		if acceptance := strings.TrimSpace(next.Acceptance); acceptance != "" {
			lines = append(lines, "accept: "+trunc(acceptance, 160))
		}
	}
	return strings.Join(lines, "\n")
}

func trunc(s string, max int) string {
	if len(s) <= max {
		return s
	}
	if max < 4 {
		return s[:max]
	}
	return s[:max-3] + "..."
}
