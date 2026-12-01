package ucc

import "strings"

// CapabilityEntry documents one native COLLECT action family in UCP mode.
type CapabilityEntry struct {
	NativeType string   `json:"native_type"`
	Verbs      []string `json:"ucc_verbs"`
	Notes      string   `json:"notes"`
}

// DefaultCapabilities pins the normative UCC v1 mapping baseline for prompts/help.
func DefaultCapabilities() []CapabilityEntry {
	return []CapabilityEntry{
		{NativeType: "pack", Verbs: []string{"pack", "zip"}, Notes: "pack/end path block; dir aliases"},
		{NativeType: "file", Verbs: []string{"read", "file"}, Notes: "optional path:start:end range"},
		{NativeType: "range", Verbs: []string{"read"}, Notes: "start_line/end_line"},
		{NativeType: "search", Verbs: []string{"search", "search-r", "search_files", "content"}, Notes: "query on next line"},
		{NativeType: "find", Verbs: []string{"find"}, Notes: "patterns and collect flag"},
		{NativeType: "command", Verbs: []string{"cmd", "command"}, Notes: "argv tail; execution=run for local command (script for strict existing script) with native execution grant; tail=N and grep=literal filter console; transport/profile_name/cwd/timeout/bytes options; native authority"},
		{NativeType: "git", Verbs: []string{"git"}, Notes: "read-only allowlisted operation tokens only"},
		{NativeType: "database_select", Verbs: []string{"db", "database_select"}, Notes: "structured AST JSON only"},
		{NativeType: "overview", Verbs: []string{"overview"}},
		{NativeType: "ls", Verbs: []string{"ls"}},
		{NativeType: "tree", Verbs: []string{"tree"}},
		{NativeType: "directory", Verbs: []string{"directory"}},
		{NativeType: "head", Verbs: []string{"head"}},
		{NativeType: "tail", Verbs: []string{"tail"}},
		{NativeType: "research", Verbs: []string{"research"}, Notes: "query on next line"},
		{NativeType: "callgraph", Verbs: []string{"cg", "callgraph"}, Notes: "symbol and optional paths"},
		{NativeType: "symbol_graph", Verbs: []string{"graph"}, Notes: "structured AST JSON only"},
		{NativeType: "symbol", Verbs: []string{"sym", "symbol"}},
		{NativeType: "references", Verbs: []string{"refs", "references"}},
		{NativeType: "dependencies", Verbs: []string{"deps", "dependencies"}},
		{NativeType: "ext", Verbs: []string{"ext"}, Notes: "lossless native action JSON per installed schema"},
	}
}

func CompactCatalog() string {
	entries := DefaultCapabilities()
	parts := make([]string, 0, len(entries))
	for _, e := range entries {
		parts = append(parts, e.NativeType+"="+strings.Join(e.Verbs, ","))
	}
	return "UCC " + ContractVersion + " " + strings.Join(parts, "; ") + ". COLLECT FIRST: dedicated actions before cmd; never substitute PATCH/UCE for supported reads."
}
