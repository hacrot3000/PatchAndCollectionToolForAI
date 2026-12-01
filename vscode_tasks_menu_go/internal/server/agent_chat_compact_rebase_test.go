package server

import (
	"testing"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
)

func TestCompactModeRebasesLegacyRemotePackBeforeStatefulReuse(t *testing.T) {
	t.Setenv("TASKDECK_EDIT_MODE", "uce")
	legacy := agentchat.Session{History: []agentchat.HistoryItem{{Type: "user", Content: "TASKDECK AI PACK\nverbose docs and project identity"}}}
	if !agentContextNeedsRebase(legacy) {
		t.Fatal("legacy verbose AI Pack can remain in stateful provider context")
	}
	compact := agentchat.Session{History: []agentchat.HistoryItem{{Type: "user", Content: "TASKDECK AI PACK\n" + agentCompactProviderPack() + "\nUSER REQUEST"}}}
	if agentContextNeedsRebase(compact) {
		t.Fatal("already compact provider context should not force another migration rebase")
	}
}
