package agentchat

import "bletonfc/vscode_tasks_menu/internal/agentchat/ucc"

// compactCollectionToolContract is the default Agent Chat COLLECT schema when UCP
// mode is active. The native Python schema remains authoritative at execution.
func compactCollectionToolContract(nativeLimits map[string]any) (map[string]any, string) {
	props := map[string]any{
		"c": map[string]any{
			"type":        "string",
			"description": "UCC v1 compact collection program; one line per command, LF separated",
		},
	}
	required := []string{"c"}
	if len(nativeLimits) > 0 {
		props["limits"] = map[string]any{"type": "object", "additionalProperties": true}
	}
	guidance := "UCC COLLECT MODE: call taskdeck_collect_workspace with exactly one compact string c. TaskDeck binds verified project identity; never send project, id, title or agent metadata. Use dir ALIAS base for batch path aliases, pack/end blocks, read/range/head/tail, ls/tree/overview/directory/find, search/search-r with regex query on the next line, cmd for approved argv, git ops, db {AST} for database_select, and ext {native action} for installed advanced fields. Reuse short F/H/Q/D/C refs from native receipts when advertised. Native COLLECT validates every action before execution. On rejection repair the exact UCC line reported. Contract " + ucc.ContractVersion + ". CAPABILITIES: " + ucc.CompactCatalog() + ". Authoritative docs: taskdeck_ai_manifest name=catalog or exact doc name."
	return map[string]any{
		"type":                 "object",
		"properties":           props,
		"required":             required,
		"additionalProperties": false,
	}, guidance
}
