# Command Execution Request (CER) — implementation handoff

Date: 2026-12-11. Branch: main. Requested by owner: manually reviewed shell scripts, multiple local/SSH blocks, console full/head/tail, notes and a separate explicit Send after all blocks resolve.

## Current status — PARTIAL SOURCE IMPLEMENTATION; NOT RELEASED

Native tool registration and public API are intentionally NOT enabled yet. No existing COLLECT/PATCH/DB/automation/cache policy was changed. Do not mark the feature complete or infer execution permissions from the new package.

| ID | State | Evidence / remaining |
|---|---|---|
| CER-01 | SOURCE_CORE | internal/commandrequest/request.go, schema.go: parser, function metadata, digest; provider registration and fallback pending |
| CER-02 | PARTIAL | SSHProfileRevision and exact profile ID; owner-scoped target catalog and workspace generation resolver pending |
| CER-03 | SOURCE_CORE | ledger.go and internal/agentchat/command_request_journal.go: private sidecar, same Agent Store cross-process lock, CAS, atomic rename/fsync; cleanup/retention and integration regression pending |
| CER-04 | PARTIAL | ledger transitions implemented; authenticated review/edit/reject/execute endpoints and batch operations pending |
| CER-05 | SOURCE_CORE | executor.go local adapter; owner admission and lifecycle integration pending |
| CER-06 | SOURCE_CORE | SSH adapter; existing secret broker ticket preparation, permission revalidation, host enrollment and integration pending |
| CER-07 | SOURCE_CORE | bounded combined console projection; persistent head/tail archive, reprojection and redaction UI pending |
| CER-08 | NOT_STARTED | execution request review card |
| CER-09 | PARTIAL | explicit submission digest and notes; result review, redaction, edit, Send UI/API and canonical admission pending |
| CER-10 | PARTIAL | 1–8 distinct blocks, serialized ledger Begin; multi-block UI/batch orchestration pending |
| CER-11 | PARTIAL | durable unknown state and no replay; active execution ownership, recovery and Auto Continue gates pending |
| CER-12 | PARTIAL | server scope and profile binding; shared-server authorization and broker isolation pending; do not expose direct OS-user executor to shared mode |
| CER-13 | NOT_STARTED | provider egress, result validation, history and cache compatibility |
| CER-14 | TEST_AUTHORED | request_test.go, executor_test.go; not executed; full repository not available in the container |

## Commit references

- 2865e716: request parser and binding
- 07d23b7f: console capture
- d1b41fc9: state machine
- 1534338d: core regressions
- 66e8c08b: failed launch vs unknown
- c67f9d15: tool schema, not advertised
- 6f5f517b: private journal under Store lock
- 0a975399: Local/SSH executor adapters
- 94eb6c45: unterminated clipped line
- c26508ae: offline executor regression

## Required next implementation (source first)

1. Finish private console archive and safe result projection. Preserve original and reviewed script, requested/returned lines, loss flags, redaction and user notes. Never copy raw unsubmitted console/secret refs/owner scope to transcript, provider payload or shared views. Bound per-request and aggregate journal storage. Implement cleanup tied to session deletion/archive while keeping unresolved execution evidence.
2. Add authenticated server route in agent_chat_sessions.go and dedicated handler. Resolve current session/owner/project/workspace generation and approved local/SSH profile (ID, fingerprint, real host/account); no profile credentials in AI catalog. Existing ask_user local-only restriction must not be relaxed. For shared mode require verified principal, project/workspace capability and identity-bound broker; otherwise fail closed. No fallback from SSH to local. Reject unknown/unavailable profile. Local means actual approved executor host, not browser machine.
3. Use canonical Agent Store private journal. Begin is one-shot durable CAS before spawning; no process on persistence ambiguity. Recheck live target and rights immediately before launch. Prepare SSH askpass through existing sshaskpass/secretstore bridge, close ticket, strict host-key verification. Handle timeout, process tree, transport ambiguity and restart without automatic replay. Do not infer that a remote process stopped from an SSH disconnect. Recovery requires authoritative evidence or explicit unknown acknowledgment; no automatic retries. Implement server-owned active execution tracking across reload.
4. Complete explicit result admission: owner preview/redaction, review hash, SealSubmission; re-read exact sealed bytes after failure/restart; atomically mark matching canonical call done with exact result only after explicit Send; then use agentDeliverToolResult. Bound result payload consistent with provider and agentchat store; do not indiscriminately expand global limits. Ensure automatic feedback, automatic execution, continuation, tool decision, generic retry, status-only and shared conversation paths cannot run/send a pending CER. Provider unknown egress follows existing reconciliation, never shell replay.
5. Integrate ToolSchema into responses.go only once all gates are ready. Match agent_chat_response_helpers.go registration and validation in store.go (reject all unrecognized/malformed/non-advertised calls); update provider_response_checkpoint, tool_feedback, auto_feedback, activity/UI projection, history/archive and supported text fallback without changing UCE/UCC/UCR. Keep instructions stable; no proactive compaction or cache resets. Use one native call with multiple blocks. Reject multiple mixed calls safely.
6. Implement agentchat.js review card: per-block target, immutable review digest, syntax display/copy/edit, execute/reject, batch Execute all/Reject all, live progress and terminal states, stdout/stderr combined view, capture selection and additional notes, preview/redaction and explicit Send results. Refresh/reload must recover existing request and never relaunch. Buttons must be real authenticated actions; send enabled only after all blocks resolved. No interpretation of free-form Markdown as execution.
7. Run targeted tests first after source complete: cd vscode_tasks_menu_go && GOPROXY=off GOSUMDB=off go test ./internal/commandrequest ./internal/agentchat ./internal/server. Add provider mock, journal CAS/durability/foreign-owner, auto gates, reloaded request, profile mutation, partial rejects, no double spawn/send, secret redaction and JS renderer tests. Run full CI/integration and verify exact main commit. Real SSH/production execution requires operator-authorized fixture; do not execute examples on production during tests.

## Verification and limits

The connector could read/write GitHub, but container git ls-remote failed DNS resolution. No repository checkout, compilation or runtime tests were performed. CI workflow lookup for 0a975399 returned no runs. Do not claim PASS. Code is committed incrementally directly to main, not deployed. Current executor is an internal adapter only and cannot be invoked via AI chat because no tool advertisement/routes were enabled. Full/head/tail is bounded by line and byte budgets; disclose clipping. Known work: persistent re-projection and output budget, actual shared broker identity, lifecycle/egress, UI.

## Continuation prompt

Continue CER from this handoff on main. Implement remaining source, not more planning. Keep the existing permission/cache/compaction/native lanes unchanged. Finish actual provider/API/UI path and shared isolation; run targeted regressions and report precise evidence. Stop when code is complete; no scope expansion.
