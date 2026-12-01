package server

import "bletonfc/vscode_tasks_menu/internal/agentchat"

const compactProviderPack = "TaskDeck UCP. Authoritative documents are available on demand via taskdeck_ai_manifest (catalog, full_sync, or exact document name and part)."

func agentCompactProviderPack() string { return compactProviderPack }

// agentCompactProviderSession changes only the provider projection. The
// canonical journal, native ZIP/TXT, and full receipts remain untouched.
func agentCompactProviderSession(x agentchat.Session) agentchat.Session {
	x.History = agentCompactProviderHistory(x.History)
	return x
}

func agentCompactProviderHistory(history []agentchat.HistoryItem) []agentchat.HistoryItem {
	return agentchat.CompactProviderHistory(history)
}

func agentCompactNativeCollectionObservation(raw string) (string, bool) {
	return agentchat.CompactNativeCollectionObservation(raw)
}
