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
	goal := trunc(strings.TrimSpace(p.Goal), 160)
	lines := []string{fmt.Sprintf("T %s %d/%d %s", strings.TrimSpace(p.State), done, total, goal)}
	if next := agentchat.TaskPlanNext(p); next != nil {
		lines = append(lines, fmt.Sprintf("next %s %s", next.ID, trunc(next.Title, 80)))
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
