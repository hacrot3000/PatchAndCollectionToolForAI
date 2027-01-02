package ucc

import "strings"

// Exact executable example, not optional-argument notation.
const RangeReadExample = "read src/a.go 1:40"

// A search/research header consumes the next nonempty line as its query.
const SearchExample = "search . ctx=2 max=20\nTaskDeck"
const SearchGuidance = "Search: first line search path [options], next nonempty line is the literal query (no query=, inline pattern, or surrounding quotes). search-r for regex. Example: search . ctx=2 max=20 followed by a real newline and TaskDeck. research also takes its query on the next line. Quote paths with spaces; all paths precede options. Use ext for exact query whitespace or advanced native options."
const RangeReadGuidance = "Read: read path or read path start:end (1-based inclusive; no brackets); e.g. " + RangeReadExample + ". Quote paths with spaces using JSON double quotes; ./ selects a literal directory rather than an alias or D handle."

// DatabaseSelectExample uses the native SELECT AST verbatim; UCC only wraps it.
// Placeholder profile/table/column names must be replaced with verified names.
const DatabaseSelectExample = `db {"profile":"known-profile","select":[{"expr":{"column":"h.id"}}],"from":{"table":"known_db.known_table","alias":"h"},"where":{"and":[{"compare":{"left":{"column":"h.id"},"op":"=","right":{"value":123}}},{"compare":{"left":{"column":"h.kind"},"op":"=","right":{"value":"example"}}}]},"limit":1}`

const DatabaseSelectGuidance = "SELECT: put db + one complete inline JSON AST on one LF-free line in c; use JSON double quotes, no SQL, no enclosing quotes/fences, no db key=value shorthand, no actions wrapper. Replace example names/values with verified ones. profile=exact saved name/ID (Unicode letters, digits, combining marks, internal spaces, _.-:; <=128 UTF-8 bytes; use ID for other punctuation); select=[{expr:{column:alias.column}}]; from={table:database.table,alias}; where={compare:{left:{column:...},op:\"=\",right:{value:...}}} or {and:[conditions]}. For advanced AST request taskdeck_ai_manifest name=DATABASE_SELECT_ACTIVE_BUILDER.md (exact part only if missing); DATABASE describes writes, not SELECT. Reuse a known valid AST from history by compacting it to one line, not guessing a new dialect. Example: " + DatabaseSelectExample

// Exact command shapes for the compact provider prompt and on-demand help.
const CommandReadExample = "cmd execution=read pwd"
const CommandRunExample = "cmd execution=run timeout=300 tail=80 go test ./..."
const CommandGuidance = "Command: " + CommandReadExample + " for allowlisted reads; " + CommandRunExample + " for eligible local argv with current execution consent. Replace illustrative argv with the actual verified command. Options precede the executable; quote whole spaced argv tokens with JSON double quotes, or use ext + one inline native action JSON object. No shell syntax, pipes, redirects, inline interpreter scripts or raw Git argv."

// Use ext for exact literal SSH profile names (including whitespace) and argv.
// The saved profile is a placeholder, not an available connection or grant.
const SSHReadExample = `ext {"type":"command","transport":"ssh","profile_name":"known saved SSH profile","execution":"read","argv":["grep","-nF","--","known literal","logs/app.log"],"timeout_seconds":30,"max_output_bytes":32768}`
const SSHReadGuidance = "SSH read: native command requires transport=ssh AND exact saved profile_name on the SAME action; execution=read (default). Prefer ext + one native JSON action in c, especially profile names with spaces. For simple names: cmd transport=ssh profile_name=KnownProfile execution=read grep -nF -- needle logs/app.log. All cmd key=value options must precede executable; JSON-quoted operands and key=\"value with spaces\" supported before executable. In argv quote the entire token, e.g. \"key=value with spaces\"; use ext for exact argv. Never put ssh itself in argv, mix local path aliases with remote operands, or use PATCH/shell as fallback. SSH uses the saved-profile read-only whitelist, not local command consent. If login directory is unknown, first read pwd via the SAME saved profile; only use a relative path when confirmed relative to that directory. Absolute SSH operands are limited to /data,/srv,/opt,/var/log,/var/www,/var/data,/mnt,/media,/app,/apps,/logs,/storage,/backup,/backups; /home is NOT an allowed absolute root. No traversal or policy bypass. A local command denied error is not proof of SSH execution: inspect original transport/argv, repair only a demonstrably misrouted read, never replay an UNKNOWN command. Ask owner for exact saved SSH profile if unknown. Example: " + SSHReadExample

// CapabilityEntry documents one native COLLECT action family in UCP mode.
type CapabilityEntry struct {
	NativeType string   `json:"native_type"`
	Verbs      []string `json:"ucc_verbs"`
	Notes      string   `json:"notes"`
}

// DefaultCapabilities pins the normative UCC v1 mapping baseline for prompts/help.
func DefaultCapabilities() []CapabilityEntry {
	return []CapabilityEntry{
		{NativeType: "pack", Verbs: []string{"pack", "zip"}, Notes: "inline paths or pack/end block (one path per line, JSON quotes optional); dir aliases"},
		{NativeType: "file", Verbs: []string{"read", "file"}, Notes: "read path or read path start:end (no brackets)"},
		{NativeType: "range", Verbs: []string{"read"}, Notes: "start_line/end_line"},
		{NativeType: "search", Verbs: []string{"search", "search-r", "search_files", "content"}, Notes: "query on next line; search-r defaults to regex"},
		{NativeType: "find", Verbs: []string{"find"}, Notes: "patterns and collect flag"},
		{NativeType: "command", Verbs: []string{"cmd", "command"}, Notes: "argv tail; execution=run for local command (script for strict existing script) with native execution grant; tail=1..10000 and grep=literal filter console; timeout=1..120 read / 1..1800 run/script; bytes=1024..65536; transport/profile_name/cwd/timeout/bytes options; native authority"},
		{NativeType: "git", Verbs: []string{"git"}, Notes: "status/current_branch/branches/remote_branches/tags/rev_parse/ls_files/log/diff_worktree/diff_staged; merge_base and parameterized operations use ext native objects"},
		{NativeType: "database_select", Verbs: []string{"db", "database_select"}, Notes: "db + single-line native SELECT AST JSON; see DatabaseSelectExample"},
		{NativeType: "overview", Verbs: []string{"overview"}},
		{NativeType: "ls", Verbs: []string{"ls"}},
		{NativeType: "tree", Verbs: []string{"tree"}},
		{NativeType: "directory", Verbs: []string{"directory"}, Notes:"include/exclude single glob per option; ext for arrays"},
		{NativeType: "head", Verbs: []string{"head"}},
		{NativeType: "tail", Verbs: []string{"tail"}},
		{NativeType: "research", Verbs: []string{"research"}, Notes: "query on next line"},
		{NativeType: "callgraph", Verbs: []string{"cg", "callgraph"}, Notes: "symbol and optional paths"},
		{NativeType: "symbol_graph", Verbs: []string{"graph"}, Notes: "structured AST JSON only"},
		{NativeType: "symbol", Verbs: []string{"sym", "symbol"}},
		{NativeType: "references", Verbs: []string{"refs", "references"}, Notes:"literal symbol; use search-r for regex"},
		{NativeType: "dependencies", Verbs: []string{"deps", "dependencies"}},
		{NativeType: "decompile", Verbs: []string{"dec", "decompile"}, Notes: "source and address or name/symbol required"},
		{NativeType: "ida", Verbs: []string{"ida"}},
		{NativeType: "ghidra", Verbs: []string{"ghidra"}},
		{NativeType: "ext", Verbs: []string{"ext"}, Notes: "lossless native action JSON per installed schema"},
	}
}

func CompactCatalog() string {
	entries := DefaultCapabilities()
	parts := make([]string, 0, len(entries))
	for _, e := range entries {
		parts = append(parts, e.NativeType+"="+strings.Join(e.Verbs, ","))
	}
	return "UCC " + ContractVersion + " " + strings.Join(parts, "; ") + ". COLLECT FIRST: dedicated actions before cmd; never substitute PATCH/UCE for supported reads. " + RangeReadGuidance + " " + CommandGuidance + " " + GitGuidance + " PACK block: one path per line; JSON-quote paths when needed; end closes block. " + SearchGuidance + " " + DecompileGuidance + " " + DatabaseSelectGuidance + " " + SSHReadGuidance
}

const GitReadExample = "ext {\"type\":\"git\",\"operations\":[{\"op\":\"show\",\"ref\":\"HEAD\"},{\"op\":\"diff_refs\",\"from\":\"main\",\"to\":\"known-feature\"}]}"
const GitGuidance = "Git: git status log diff_worktree tags remote_branches rev_parse ls_files for simple local reads. rev_parse defaults to HEAD; ls_files lists tracked files. show/diff_ref_worktree require ref; diff_refs/merge_base require from and to. remote_branches reads local tracking refs only (no network). Use ext native git operations objects for these and nested repo/path filters. Example: " + GitReadExample + ". switch is state-changing; only explicit existing local branch and native approval/guards; never infer branch. No raw Git argv."

const DecompileExample = `ext {"type":"decompile","path":"known-binary","name":"known-symbol","match":"exact"}`
const DecompileGuidance = "Decompile/IDA/Ghidra: use dec path name, dec path addr=0x1234, or ext native action with source/path and name/symbol or address. match=exact|contains|regex. Preserve original action type, verified binary and selector; example: " + DecompileExample
