package uct

import (
	"strings"
	"testing"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
)

func TestCompactTaskPlan(t *testing.T) {
	p, err := agentchat.NewTaskPlan("Ship UCP", []agentchat.TaskPlanStep{
		{ID: "a", Title: "Parse", Acceptance: "grammar frozen"},
		{ID: "b", Title: "Wire", Acceptance: "native queue"},
	})
	if err != nil {
		t.Fatal(err)
	}
	out := Compact(p)
	if !strings.Contains(out, "T 0/2") || !strings.Contains(out, "a Parse") || !strings.Contains(out, "accept: grammar frozen") {
		t.Fatalf("unexpected compact plan: %q", out)
	}
}
