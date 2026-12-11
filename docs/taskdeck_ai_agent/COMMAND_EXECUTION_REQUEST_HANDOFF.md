# Command Execution Request (CER) — implementation handoff

Date: 2026-12-11. Branch: main. Requested by owner: manually reviewed shell scripts, multiple local/SSH blocks, console full/head/tail, notes and a separate explicit Send after all blocks resolve.

## Current status — PARTIAL SOURCE IMPLEMENTATION; NOT RELEASED

Native tool registration and public route are intentionally NOT enabled yet. Local review handler and browser card now exist; they are not reachable from ordinary AI chat until the remaining wiring and gates are complete. No existing COLLECT/PATCH/DB/automation/cache policy was changed. Do not mark the feature complete or infer execution permissions from the new package.

| ID | State | Evidence / remaining |
|---|---|---|
| CER-01 | SOURCE_CORE | internal/commandrequest/request.go, schema.go: parser, function metadata, digest; provider registration and fallback pending |
| CER-02 | PARTIAL | SSHProfileRevision and exact profile ID; owner-scoped target catalog and workspace generation resolver pending |
| CER-03 | SOURCE_CORE | Private sidecar, CAS, atomic rename/fsync; validated archive and exact sealed result admission into canonical Agent Store added; cleanup/aggregate quota and regression pending |
| CER-04 | HANDLER_AUTHORED | agent_command_request.go local review/edit/reject/execute/preview/send and batch handler; route registration and tests pending |
| CER-05 | HANDLER_AUTHORED | Local adapter integrated into local owner handler using turn lease and filesystem generation; not routed or verified |
| CER-06 | HANDLER_AUTHORED | Saved profile revalidation and existing askpass ticket bridge implemented; route, host enrollment/actual SSH regression and shared broker pending |
| CER-07 | SOURCE_AUTHORED | Private bounded archive persisted with receipt; head/tail reprojection, literal masking and omission, UI review authored; aggregate journal limits and tests pending |
| CER-08 | UI_AUTHORED | renderAgentCommandRequest in agentchat.js, edit/execute/reject/refresh and batch controls; route activation, integration and UI tests pending |
| CER-09 | SOURCE_AUTHORED | Preview and explicit Send with exact reviewed digest, canonical result admission, result view and notes; provider and UI end-to-end verification pending |
| CER-10 | SOURCE_AUTHORED | 1–8 blocks, serialized execution and digest-bound Execute all/Reject all; unknown stops batch; testing pending |
| CER-11 | PARTIAL | Turn lease covers execution, orphan recovery under lease, Auto Feedback fence for CER; remaining continuation/recovery/cancel/delete/activity gates and tests pending |
| CER-12 | PARTIAL | server scope and profile binding; shared-server authorization and broker isolation pending; do not expose direct OS-user executor to shared mode |
| CER-13 | PARTIAL | Canonical record/result validation and once-only feedback path wired; schema advertisement, actual advertisement proof at registration, status-only/recovery/archive/cache and fallback integration pending |
| CER-14 | TEST_AUTHORED | request_test.go, executor_test.go, console_review_test.go; no tests executed; full repository unavailable in container |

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

## Source checkpoint — continuation 2026-12-11

New source commits (all main; no activation):
- cdc4d7f3 / 899085a5: private console archive and executor receipt.
- 8698c7e4 / 0d9a8bd6: console selection/masking/omission and canonical 512 KiB submission cap.
- 2573c971 / 071b83a8 / c0d20864 / 3bb304f2: canonical record validation and exact sealed result admission under Agent Store CAS.
- ffe76bbd / 2828f613: local workspace generation bound to device/inode/host/OS uid; unsupported platforms fail closed.
- 43a66111: local owner handler using existing conversation turn lease, saved SSH profile revalidation, secret broker, per-block and batch actions, restart unknown reconciliation and explicit Send.
- d7bf17c8 / 8f02ca31 / 209849d4: owner decision recognition, automatic feedback fence, once-only provider result delivery with CER-specific size budget and no PATCH projection.
- 8a526d77: browser command review card and exact outbound preview.
- 929ee681: archive/reload/masking/omission/invalid result regressions authored.

### Immediate next code slice (supersedes already completed items above)

1. Audit handler and UI before routing. Fix immutable displayed target provenance (current label must not misrepresent historic target), prelaunch/no-start diagnostics, per-request aggregate archive budget, note/capture selection persistence, script draft/Execute-all dirty guard, poll/refresh lifecycle and orphan handling. Add lifecycle fences to cancellation/deletion/history archival/private-storage cleanup; never remove unresolved command evidence. Ensure the workspace generation guard uses authoritative owner scope, and non-local callers fail closed.
2. Connect native schema in responses.go with explicit RequestConfig flag. Build bounded credential-free profile ID/name catalog in server request composition, including provider hot-switch/recovery; no dynamic cache resets or speculative compaction. Verify exact actual advertised tool at response registration, only a single native call with valid arguments and no mixed batches. Keep status-only tool-free and shared mode denied until broker is ready. Register route in agent_chat_sessions.go, activity/input status, and ensure all text fallback/legacy paths either safely support structured proposals or reject without execution. Update exact advertised tool fixtures.
3. Add server/store tests for review/execute/reject/preview/send, wrong owner/profile, stale digest, duplicate Execute, orphan recovery and explicit-only egress. Add browser regression, including changed script not silently executed in batch. Verify provider mock canonical function_call_output and no automatic continuation while awaiting owner; no replay after delivery ambiguity.
4. Implement shared-mode broker path using actual principal/project/workspace permission checks and isolated execution. Do NOT relax local-only guard, impersonate the daemon user, or use the existing private local SSH catalog for shared owners. Then complete text fallback and cross-platform policy as appropriate.
5. Build/test before declaring complete. Git ls-remote rechecked in this turn: container DNS still fails for github.com; connector writes verified but no Go compile, JS parse or runtime test performed. Native tool remains unadvertised and route unregistered. Do not claim a working released feature or PASS.
