# Command Execution Request (CER) — implementation handoff

Date: 2026-12-11. Branch: main. Requested by owner: manually reviewed shell scripts, multiple local/SSH blocks, console full/head/tail, notes and a separate explicit Send after all blocks resolve.

## Current status — LOCAL NATIVE PATH WIRED; EXPERIMENTAL OPT-IN; NOT RELEASED

Local legacy Agent Chat now has native tool advertisement, actual-wire admission, the authenticated review route, executor and explicit result feedback wiring. Set TASKDECK_COMMAND_REQUEST=1 in the TaskDeck server process environment to opt in on Linux/macOS. Default is off pending verification. Shared Server and Run Manager execution remain denied. No existing COLLECT/PATCH/DB/automation/cache policy was changed. Do not mark the feature complete or infer execution permissions from the new package.

| ID | State | Evidence / remaining |
|---|---|---|
| CER-01 | LOCAL_WIRED | Native schema and actual-wire proof; project-bound standalone text fallback wired, text integration fixture passed on 033a291b |
| CER-02 | LOCAL_WIRED | Bounded credential-free local SSH ID/name catalog, immutable reviewed target label and workspace inode/host/uid generation; shared broker catalog pending |
| CER-03 | LOCAL_WIRED | Private CAS journal, old path migration, aggregate 12-slot/48 MiB per-request budget, cleanup with resolved conversation delete; retention improvement and tests pending |
| CER-04 | LOCAL_WIRED | Routed local review/edit/reject/execute/preview/send and batch handler; full verification pending |
| CER-05 | LOCAL_WIRED | Local adapter integrated under turn lease and generation; process-group timeout cleanup; integration fixture pending CI |
| CER-06 | LOCAL_WIRED | Profile revalidation/askpass/strict host key; actual SSH fixture and shared broker pending |
| CER-07 | LOCAL_WIRED | 128 KiB per prefix/suffix window; post-run selection, persistent literal masking, omission, notes and UI preview; tests pending |
| CER-08 | LOCAL_WIRED | Review/edit/execute/reject/refresh and batch controls; draft preservation/dirty guard; targeted browser regression pending |
| CER-09 | LOCAL_WIRED | Explicit Send and exact outbound preview, canonical feedback; integration fixture authored, pending CI |
| CER-10 | LOCAL_WIRED | 1–8 blocks, serialized execution, digest-bound batch actions and unknown fence; tests pending |
| CER-11 | LOCAL_WIRED | Active cancel route bound to exact durable running block, process-local cancellation handle, batch fence and live UI polling; revised cancellation test pending CI; shared/restart tests pending |
| CER-12 | PARTIAL | server scope and profile binding; shared-server authorization and broker isolation pending; do not expose direct OS-user executor to shared mode |
| CER-13 | LOCAL_WIRED | Native and synthetic text receipt routes, actual wire proof, provider hot switch, canonical feedback; shared Run Manager and full cache/recovery verification pending |
| CER-14 | PARTIAL_PASS | aa33d409 targeted step PASS; 033a291b core/native/text PASS, cancellation test failed to observe active handle; revised fixture and GET lease fix pending CI. Full Agent core failed three continuation tests; real SSH/shared/browser verification pending |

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

## Source checkpoint — native local path wired (2026-12-11)

Current local experimental invocation:
- Enable `TASKDECK_COMMAND_REQUEST=1` in TaskDeck daemon environment and restart only in a test environment after CI passes. Ordinary local native Agent Chat tool-capable sessions get the function; status-only/no-tool requests do not. Shared and run-managed conversations are not advertised. Removing opt-in denies new execution but preserves the ability to review/reject/send existing owner decisions.
- UI route `/api/agent/sessions/{id}/tools/{callID}/command-request` now registered. Exact local/SSH target snapshot and script digest required before durable Begin. No automatic Send; user must preview and confirm external egress. Unknown remote outcome never replayed.
- Archive: max 128 KiB each prefix/suffix window, 16 KiB retained line, 10k lines/window; projected result capped at canonical 512 KiB serialized bytes across request. UI exposes clipping. 12 private journal slots per store, 48 MiB each; resolved conversation delete removes scoped journals. Quota policy is an interim bound; improve resolved archive retention/cleanup without deleting unresolved evidence.
- Redaction literals remain private and persist on selection change. Explicit checkbox clears them; provider receives only selected/redacted console and review notes. UI keeps unsaved script drafts and blocks batch execution with dirty editors.
- Process group cancellation on local timeout includes shell/SSH client group; detached/remote process termination is not guaranteed, outcome UNKNOWN. Generic provider Stop does not claim to stop a shell. Explicit active-command Cancel remains to implement if desired.

Commit groups (all main):
- 846ca7f4, 06659dbe, 526340e3: schema/catalog/capability.
- e946c9c6, 46c25aca, 80e7002f, bf6fcdff, c27d61a3, 5a993914: composition/hot-switch/response/route/input/recovery.
- 60519cb3, 1235f6f1, 49a92315: transient exact-wire proof; RequestDisplay remains unchanged.
- 7303ee8e, 1bb67a10, b93caaf8: immutable target, diagnostic/capture persistence, live opt-in.
- 7c14cfa7, 3a921557, 07c6ae5a, a7296d9f: bounded archive and persisted masking.
- e0f8b419, 0797d0e8, da0dacd5: unresolved evidence deletion/archive/Stop fences.
- a930667e: UI draft and masking persistence.
- 65e4db76, fe1b4478: native integration fixture and targeted CI.
- 61569c98, 5d54a3eb, 292bea84: backward-compatible digest, migration fence, historical receipt label.
- 66583139, 96cd5374, aa33d409: platform-specific process group cancellation.

Verification: container git ls-remote still fails DNS. GitHub Actions push workflow 48712053357 (aa33d409) is in progress at checkpoint; earlier 48711928465 (fe1b4478) also in progress. No CER PASS claimed. Check exact latest push CI and targeted step first, fix actual failures. Do not run real scripts against production.

Remaining source work, in priority order:
1. Inspect targeted CI failures, fix compiler/test regressions and verify local integration from mock provider to real harmless fixture shell to explicit Send. Add focused UI and journal migration/quota/recovery tests. Verify SSH via controlled fixture (no production host).
2. Finish shared-server and Run Manager capability via actual owner-scoped, identity-bound executor and credential authorization. Existing shared terminal metadata ownership alone is not proof of OS isolation; do not bypass local-only gate. Do not leak local SSH profile catalog or raw unsubmitted console. Use actual permission/lease/ACL/broker architecture; no generic unrestricted shared shell.
3. Structured text fallback: explicit project identity and dedicated schema, no free-form Markdown inference. Keep status-only tool-free, tool-unavailable proposals reject safely, same manual approval and exact egress. No Python PATCH fallback.
4. Finish active Cancel/progress, privacy retention/cleanup and explicit scope drift reconciliation. Final regression and release default enable only after evidence; no changes to UCE/UCC/UCR/cache/compaction policy.

Continue code implementation, not planning. Do not count authored tests as verified; stop when requested feature code is complete.

### Verified CI receipt

Push workflow [48712053357](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/48712053357) at source SHA `aa33d409361f10648ad1ff6e4f99d57f864843ba`: step **Verify reviewed command execution (local fixture only)** completed with conclusion **success**. Commands in that step: `go test -v -race -count=1 ./internal/commandrequest`, `go test -v -race -count=1 ./internal/server -run '^TestCommandRequest'`, and `node --check web/featuremods/agentchat.js`. Earlier push workflow 48711928465 at fe1b4478 also reported the same targeted step success. Full jobs still in progress when inspected. This supersedes earlier statements about unexecuted CER tests, but does not establish full release, browser behavior or actual SSH/shared execution PASS. Subsequent changes are documentation only.

## Source checkpoint — cancel and structured text fallback (2026-12-11)

Source changes committed on main:
- 2e45a87a, 221fb75b, b5ff2f254, 6aef4a51, 7e44f1ba, 790c8fe7: owner-bound active cancellation handles, separate authenticated cancel route, exact ledger revision/digest, process-group signal, serialized handle closure, stop subsequent batch dispatch, UI polling/cancel. A cancellation signal is NOT proof that remote/detached processes stopped. Unknown outcome must be explicitly acknowledged.
- 69773fd5, bc4d4ad6, 26bd1d91, a9f78287, f259779e, 5cdf49b9, a4c1d8f5, 5708ff1e, 9a93e2ad, e3cb5d85, ea95afe9, 7698fe0a, 3ed1e31e, 4899dbde: structured text proposal/receipt. Local opt-in only, only when the outgoing no-tool payload contains generated CER guidance and is not a status check. Envelope is a strict standalone JSON object with type taskdeck_command_request, exact project key/id and request object. No Markdown/prose shell recognition. Synthetic call binds adjacent assistant envelope; synthetic call excluded from provider wire, explicit reviewed result travels as text receipt. Shared and run-managed paths remain disabled. No change to compaction thresholds, UCE/UCC/UCR or automatic execution grants.
- 033a291b: cancellation and text fallback integration fixtures.
- be902250: offline SSH client stand-in test checks actual argv flags, profile drift rejection and script on stdin; not a real SSH login.
- e7cf67c0: revised cancellation fixture observes active registration without racing initial GET for nonblocking turn lease and reports early execution response.
- 9a22655a: routine GET now reads existing private journal without competing for turn lease; only initialization or orphan recovery acquires it.

### Verification

- Workflow 48713256797 at 033a291b: core commandrequest package PASS, TestCommandRequestTextAdmissionAndFeedback PASS, TestCommandRequestActualWireAdmission PASS, TestCommandRequestLocalReviewExecuteRejectSend PASS. TestCommandRequestCancelExactActiveBlock FAIL ("active handle missing"). Revised fixture and read-only GET fix have NOT yet been confirmed by a successful run.
- Full Agent Chat workflow 48712053357 at aa33d409: dedicated CER step PASS, agent-failed-queue PASS, agentchat-core FAIL at broad server tests: TestAgentUnknownCollectionAutoResumeAfterRestart (recovered checkpoint dispatched twice), TestAgentUnknownCollectionAutoResumeLargeFullHistory (recovery repeated), TestAgentRunAmbiguousBlockerClarification (both subcases, expected 2 requests got 3). Same failures also observed at 49a92315 and fe1b4478. No evidence yet that they predate CER or that CER caused them. Do not change continuation/cache policy to make tests pass without root-cause evidence.
- No real SSH server or interactive browser was tested. Local opt-in remains default off.

### Next source work

1. Check latest targeted workflow for e7cf67c0/9a22655a and resolve actual cancellation/SSH fixture failures before declaring local complete. Add focused browser behavioral coverage and bounded poll failure/reload handling. Preserve exact signed scope and no replay. Verify full CI failures against pre-CER baseline and fix only proven regressions.
2. Shared Server / Run Manager: inspection of broker/external_linux.go and session/service.go confirms current external executor attests project socket/peer UID, not per-user OS isolation; OwnershipCapability also implemented by local Manager, so metadata ownership is not an isolation boundary. Shared SSH profiles are project-wide, with PermissionSSHUse. Do NOT expose unrestricted daemon-local shell or silently assume profile/credential owner isolation. Need actual per-user scoped trusted execution broker and authenticated SSH authority, then route CER through existing Run Manager journal/lease. This is still the primary unfinished feature, not a completed or released path.
3. Finish private retention/quota cleanup, scope drift reconciliation, actual SSH fixture and browser acceptance. Do not expand beyond requested CER. Keep TASKDECK_COMMAND_REQUEST default off until the targeted and full verification evidence supports activation.

## Source checkpoint — run review journal and local reconciliation (2026-12-11)

- e1b9d53e: reclaim private console/masking journal only when the canonical session contains the exact valid sealed result. Recover admission/cleanup crash leftovers at quota check; never evict pending or unmatched evidence.
- bce6e3a0, 4e4ed9c5, aef7305c: Run Manager pending CER recognizer, private attempt/snapshot-bound ledger, durable CAS transitions, dedicated exact sealed result continuation and generic retry/continuation fence. Existing unsupported tool resolver may return a proven no-execution denial before a review ledger exists. No Run Manager CER advertisement or execution route is enabled yet.
- ee981deb, 4bf7fd27, 21de5c34: same owner/project/path workspace-generation drift: deny edit/execute, preserve historical receipts and allow reject/preview/send only with additional explicit historical scope confirmation. Cancellation still matches the exact running handle. No implicit rebinding to a new workspace.
- 5b1a2a36, 44348530, fabc1808, 9f15f1fe, 0119937f, 82ad48b3: immutable run/attempt/snapshot IDs included in approval digest (omitted in legacy scope for compatibility), provider Stop fence, run-specific journal tests for stale attempt, generic continuation denial, exact seal, cleanup and restart UNKNOWN/no replay.
- 81b1ba98: run CER tests included in dedicated CI step.

### Verified CI

- 48713755502 (9a22655a): dedicated CER step PASS, including revised Cancel, native/text local fixture, offline SSH argv/stdin fixture. Full agentchat-core failed broad server tests; not a release pass.
- [48715246805](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/48715246805) (81b1ba98): dedicated CER step PASS, including go test -race ./internal/commandrequest, go test -race ./internal/agentrun -run '^TestRunCommandRequest', go test -race ./internal/server -run '^TestCommandRequest', and JS syntax check. Broad job still in progress when inspected. No real SSH server or interactive browser test. The current local experimental flag remains OFF by default.

### Next implementation (supersedes previous next-work lists)

1. Wire local Run Manager CER into actual provider advertisement/response admission and waiting resolver. Require exact outgoing wire proof, pinned workspace and dedicated manual review capability. Build authenticated run-specific API and reuse the existing CER card/ledger/executors. Resolve actual execution worktree and SSH profile from owner authority, not browser arguments. Hold the existing conversation lease through durable Begin/Finish, and use the new run journal/continuation rather than the legacy session path. Explicit Send must construct exact successor snapshot and wake only the bound run. Add controlled integration regression. Do not enable public Unified creation, modify COLLECT/PATCH permissions, or broaden generic retry/auto continuation.
2. Shared Server: existing project broker/session ownership is not sufficient proof of per-user OS isolation. Add a real identity-bound executor/SSH authorization mechanism and provisioned isolation boundary; do not simply remove the local-only gate or expose daemon credentials. Keep Shared Server fail closed until implementation and tests establish this boundary.
3. Finish run journal cleanup after interrupted admission/queue-full, controlled SSH server fixture, scope drift and browser behavioral regressions. Investigate the three broad continuation failures with baseline evidence before changing unrelated logic. No speculative cache/compaction changes. Stop when requested code is complete.

Status: Legacy native/text local path is wired and targeted tests pass. Run Manager core review persistence/continuation is implemented and targeted tests pass, but provider/API/UI execution integration is incomplete. Shared execution is not implemented. Do not mark CER as released or complete.

## Source checkpoint — local Run Manager CER integration (2026-12-11)

All source changes are committed directly to main.

- 9120a92d, 4781a8b1, 89214c96, 9a33dccd: run provider schema flag, actual successful outgoing wire proof persisted in the canonical final call event, no streamed-fragment-only admission, exact attempt/call provenance.
- f8d4cad6, c38d2cca: reuse common approved executor, cancellation and review view; local owner SSH catalog.
- ef45fce9, 347bd4a3: independent command.execute.review_required workspace permission. Owner workspace gets the explicit manual-only scope; detached worktrees require that scope in their binding. Existing COLLECT/PATCH rights do not confer CER. No change to public Unified run creation suspension.
- 949e37b8, 1827de34, f6d989c9, adc1bd18, 038b6775, beab58dc: run-specific authenticated owner API, live execution-worktree validation, exact durable Begin/Finish, individual and batch execution/rejection, cancel, console review, explicit Send via canonical successor snapshot, waiting-tool resolver and input notification.
- 7bfefd6b, 6233d6fe, 4756108e, 9e5908c3: reuse existing browser CER card with run/attempt/snapshot endpoint/draft isolation, preserve review DOM node during run polling, keep legacy questionnaires unchanged, suppress generic Stop/Retry controls during CER.
- f7cd39d1: end-to-end Run Manager fixture with actual harmless local script, provider mock, wrong digest denial, console masking, second block rejected, explicit provider consent and exactly one continuation.
- f44bcd0e, e7ecddb3, ad4c47a6: status-only CER advertisement fence, explicit manual run instructions and final-event proof regression.

### Verified CI

[48717087114](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/48717087114), source f7cd39d1: dedicated CER step **PASS**, including TestCommandRequestRunManagerLifecycle and prior CER tests. Full agentchat-core still in progress at check. Newer UI polling/status-only changes are in [48717269419](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/48717269419), not yet verified. Previous full workflow 48715246805 failed broad Agent Chat step; no full CI pass claimed. No actual remote SSH login or interactive browser acceptance test.

### Remaining source work

1. Shared Server execution remains disabled. Implement an explicitly provisioned trusted per-principal executor boundary and owner-authorized SSH profile/credential resolution; do not treat existing project-wide metadata ownership as per-user OS isolation or run arbitrary shared scripts with the daemon UID. Integrate with the same scoped CER journal and review/egress flow. Verify owner, project, workspace, profile, approval, cancellation and receipt bindings.
2. Run Manager native local path is wired and integration fixture passed at f7cd39d1. Verify latest CI, remaining restart/cross-daemon behavior, detached worktree binding and browser acceptance. Run Manager no-function-calling fallback is not yet implemented (Legacy structured text fallback remains supported). Keep public Unified creation suspended.
3. Verify controlled real SSH login/timeout/cancel, privacy retention including run admission crash leftovers, full CI regression and release default only after evidence. Keep TASKDECK_COMMAND_REQUEST opt-in. Do not change unrelated Auto Continue, UCE/UCC/UCR or cache/compaction policy without evidence.

This checkpoint supersedes previous "Run Manager API/UI not wired" statements. It is not a completed/released CER feature.

## Source checkpoint — provisioned Shared Server executor (2026-12-11)

All changes committed directly to main. This supersedes the previous Shared Server "not implemented" checkpoint; **experimental, not released or deployed**.

### Implemented

- f0ebf497, cfe7b662, 65594de3, b8294271, 1574a4c3, 97485c54, e729dedd: shared executor protocol, immutable RBAC project ID in approval digest, trusted Linux supervisor and peer-authenticated Unix client. Corrected process-group setup to preserve explicit UID/GID credential drop. Non-Linux client fails closed.
- 930df000, 8526d1d1, 63678786, afd967c9, 372dc098, c3ece8d1: standalone supervisor executable, config/identity/replay tests, reject shared scopes at daemon-local runners, provisioned SSH metadata only.
- 83b732bd, 27a5df09, 37448daf, 139a0688, 2d948a0a, a6301478, ae87ea67, cd29cc19: connect Shared Legacy review, native and existing strict text fallback, actual-wire admission, live browser binding, owner/project-scoped review and provider Send. Shared local/SSH execution only via supervisor; no fallback to daemon credentials.
- 9ddd83bf, 121bbfd1, cc17e803, 2cedd92f, 504bb8f8: Shared Run Manager native path, fresh browser admission on successor Send, route RBAC mapping, verified model hot-switch capability, stable root-controlled workspace parents and no private-home overlap.
- b4cdb9c9, 253679dc, dbde2ac1, 315db036, 1c281bd6: real privileged ephemeral Linux fixture and dedicated CI step, executable build, zero ambient/effective capabilities, securebits/NoNewPrivileges guard. Initial CI YAML replacement was malformed; fixed in 1c281bd6.
- 43997ad4, 4ff191a0: sample restricted systemd unit and explicit administrator deployment documentation.
- 87e742de, 7cd19e94, 35515b5b: malformed shared scope and missing supervisor fail-closed, no daemon SSH catalog, actual shared browser/terminal/SSH permission-revocation fixtures.
- 3e23374b, 6eb86814, c461a220: one-shot intent key is stable logical owner/project/conversation/run/call/block, excluding attempt/snapshot/script; even new provider attempts cannot replay the same logical block. Approval digest still binds attempt/snapshot/script. Latest change awaiting CI.

### Verification

- Previous source ad4c47a6, workflow 48717269419: dedicated CER step PASS, broad Agent Chat step FAIL.
- [48720418936](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/48720418936), source 1c281bd6: dedicated CER step PASS; **Verify shared CER supervisor UID and peer isolation (ephemeral Linux fixture)** PASS. This compiles the executable and uses a real root supervisor under inherited NoNewPrivileges, a non-root daemon-client UID, two distinct workload UIDs/GIDs, zero child effective/ambient capabilities, private synthetic files, wrong-peer denial, and duplicate intent rejection. No production host or real SSH was used.
- [48720650692](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/48720650692), source 35515b5b: both dedicated CER and privileged supervisor steps PASS, including new shared live owner/SSH permission/no-fallback tests. Broad job still in progress at check. Final stable replay key changes after this source are not yet verified.
- No full CI/release pass claimed, no deployment performed, no real browser end-to-end or actual SSH login acceptance.

### Provisioning choices and limits

See [COMMAND_EXECUTION_SHARED_DEPLOYMENT.md](COMMAND_EXECUTION_SHARED_DEPLOYMENT.md) and vscode_tasks_menu_go/deploy/taskdeck-cer-executor.service. Separate opt-ins TASKDECK_COMMAND_REQUEST=1, TASKDECK_SHARED_COMMAND_REQUEST=1, explicit TASKDECK_SHARED_CER_SOCKET. Daemon must be non-root. Administrator must provision root-controlled supervisor/config/intent state, exclusive workload UID/GID/private home per principal and exact RBAC project/native project/workspace binding. No existing global SSH secrets copied. Shared SSH is initial provisioned noninteractive private-key mode only (no password/passphrase/daemon agent). Scope is OS UID/GID/ACL isolation, not a full per-user filesystem/network/container sandbox. Shared project files remain shared; deployment must protect daemon/private/service data. Neither supervisor nor daemon should be enabled by default yet.

### Remaining work (priority)

1. Complete native-unavailable Run Manager structured text fallback through the same exact run journal/approval/explicit successor Send. Do not parse free-form shell snippets; prove actual outgoing no-tools guidance and project binding; keep synthetic calls off provider wire. Keep public Unified creation suspended.
2. Verify actual Shared browser/API-to-supervisor integration (Legacy and Run Manager, wrong principal/project, revoked login, exact cancel, no replay), controlled actual SSH server fixture/strict known_hosts, detached workspace and browser behavior. Decide whether additional shared SSH auth methods are required; never inherit daemon password/agent credentials.
3. Verify latest stable replay-key CI. Handle run journal crash/retention and root intent quota without allowing replays. Investigate broad existing continuation failures against pre-CER baseline and fix only proven regressions. Do not change UCE/UCC/UCR or cache/compaction policy. Do not mark feature complete until requested code and evidence are sufficient. No deployment or release activation in this checkpoint.

## Source checkpoint — Run Manager structured text fallback (2026-12-11)

- a6f06c74, 4aadade9, bff0c753, 5f29b2d4, d5b1c04f, d99609b0, fa1a6e91: strict project-bound standalone JSON fallback when native function calling is unavailable; final actual no-tools guidance proof; reserved synthetic call identity bound to run and attempt; exact assistant envelope persisted with canonical synthetic review call. Provider payload projection preserves the envelope and converts only the exact sealed matching output to a text receipt, never emitting a synthetic function call. Immutable snapshot verification precedes projection. Status-only requests remove fallback guidance. Live review checks the native project key/UUID. Native and text share the existing journal, executor, approval, cancellation and separate explicit Send.
- 31b735c5, 8ef53c27: existing Run Manager lifecycle fixture also exercises a pinned model without tool calling: actual outgoing no-tool guidance, harmless local script, stale digest refusal, console redaction, second block rejection, explicit Send and no synthetic function call on outgoing wire. Corrected missing strings import.

### Verified

- Workflow [48720865803](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/48720865803), source 6eb86814: both targeted CER and privileged shared supervisor steps PASS, including stable logical replay key across attempt/snapshot changes.
- Workflow [48730201595](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/48730201595), source 8ef53c27: targeted CER step PASS, including new Run Manager text lifecycle. Privileged supervisor and broad steps were not yet complete when inspected.
- Earlier broad CI at 6eb86814 still fails the same three pre-existing-in-this-feature-series continuation cases: TestAgentUnknownCollectionAutoResumeAfterRestart, TestAgentUnknownCollectionAutoResumeLargeFullHistory and TestAgentRunAmbiguousBlockerClarification. Whether these predate the first CER commit is not established. No changes to unrelated continuation/cache/compaction policy to force a green result.
- No actual SSH login or deployed Shared browser-to-supervisor acceptance performed.

### Remaining work — source-first, bounded to CER

Run Manager native and no-function-calling fallback are now wired and targeted integration verified. Finish controlled SSH server and browser acceptance; actual shared owner API-to-supervisor integration; journal crash recovery/retention (including supervisor durable intent quota); isolate the known broad regression against pre-CER baseline if possible. Do not add unrelated features or change permissions/cache/compaction/UCE/UCC/UCR. Keep the experimental flags disabled by default and public Unified run creation suspended. The shared supervisor needs operator provisioning. Stop when requested code is complete; do not count operator-only production acceptance as code implementation.

## Source checkpoint — crash retention, real SSH, shared review UI (2026-12-11)

- 58920885, e9f21825: Run Manager private journal capacity serialized with a nonblocking cross-process quota lease. Reclaim only when the exact sealed receipt, original proposal and matching old-attempt reconciliation event exist in durable successor history. Preserve unadmitted/pending/corrupt evidence, including interrupted execution. Queue-full after durable Send retains the canonical receipt, removes the redundant raw sidecar and does not relaunch. Tests cover restart-style orphan cleanup, mismatched receipt/event and queue saturation.
- a05635a2, 206dfbf4: opt-in real SSH loopback fixture on ephemeral Linux CI. A separate sshd with freshly generated host and authorized fixture keys, no production connection, validates actual shared private-key authentication, remote UID, stdout/stderr and exit status, changed host pin invalidation, refusal of a newly reviewed incorrect pin and timeout reported as UNKNOWN.
- be098381: fixed remaining hard-coded Shared-mode UI denial in the actual CER card. Server endpoint and per-block can_execute decide authority. Owner/project/workspace/browser scope keys prevent draft reuse across identities. Preserve unsaved console capture/masks/notes and unknown acknowledgment notes through refresh/polling; prevent preview/Send until console edits are applied. Bound failed polling and provide manual reconciliation; no auto-reexecution.
- 47aaa20e, f005eee9, dae56532: actual renderer DOM fixture, dirty script and console review guards, explicit Send. First DOM fixture failed on undefined vs false HTML boolean property; fixture corrected, latest CI awaiting verification.

### Verified evidence

- Pre-CER baseline exact parent 149a491bb69c037ee488617d56e64d601c1cbe42 follows source 0a4318fc55971c509439ea17186a920d9d99b8ff (only intervening change TOOL_RELIABILITY_HANDOFF.md). [Baseline CI 48692325376](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/48692325376), job 149670617276, already failed TestAgentUnknownCollectionAutoResumeAfterRestart (checkpoint dispatched twice), TestAgentUnknownCollectionAutoResumeLargeFullHistory (recovery repeated), TestAgentRunAmbiguousBlockerClarification (both cases 3 instead of 2 requests). **These are confirmed pre-CER failures**, not new regressions from this feature. Keep them in their existing workstream; do not alter unrelated continuation logic to force green CI.
- [48730201595](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/48730201595), 8ef53c27: targeted CER including Run Manager text PASS; privileged supervisor PASS; broad step fails known baseline cases.
- [48732256440](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/48732256440), e9f21825: targeted CER including crash and queue-full reclamation PASS, privileged supervisor PASS. Broad known failures remain.
- [48732523734](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/48732523734), 206dfbf4: targeted CER PASS, privileged supervisor PASS, **real SSH host pin and reviewed execution (loopback fixture) PASS**. This is real SSH but not a production-host deployment, password/passphrase or daemon-local real SSH fixture.
- [48732995769](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/48732995769), f005eee9: Go targeted tests succeeded, new DOM fixture failed HTML bool coercion assertion; corrected in dae56532. [48733305844](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/48733305844) not complete at initial check.

### Remaining bounded work

Confirm latest DOM fixture and shared card behavior. Actual Shared HTTP owner-to-supervisor end-to-end (both Legacy and Run Manager) and interactive browser acceptance are not yet demonstrated. Add only the integration/fixes required to establish the existing feature, not a new executor architecture. Supervisor root-owned no-replay intent cap remains 10,000; never delete markers by TTL or claim an uncertain execution was stopped. Operator provisioning remains explicit, shared SSH supports provisioned key authentication only. No production deployment or release activation. Do not change UCE/UCC/UCR, cache/compaction, public Unified run creation, or fix pre-existing continuation failures in this CER scope. Stop once remaining required CER code is complete; do not keep expanding tests or operator-only tasks.

## User-requested Automation toggle — replaces global CER opt-in

- 2661e3f0, 0c493edb, ae29b4f7, 1e6b180f, fffaa384, ed3bdb3d, 01210934, ff0081f8: persistent per-conversation command_request_enabled preference (default false), explicit owner /automation option command_request, no dependency on TASKDECK_COMMAND_REQUEST. Preserve preference through stale or same-revision session saves; revalidate current preference before each block and immediately before execution. Legacy, Run Manager and shared native/text advertising use the live preference; actual-wire proof, workspace scope, per-block review and separate Send remain required. OFF does not cancel admitted running work or prevent historical reconciliation.
- 171de31a: Automation menu Command execution request: ON/OFF, confirmation when enabling, same serialized preference writer as existing controls. No model-grant path added.
- 3a21d18b, 4a5bfce7, f9466711, 1109ca68, 301041e6: fixtures use actual Automation API; verify default OFF even with old env set, enable without env, independent preference, no cross-conversation leakage, same-generation stale Save cannot restore OFF grant, existing pending valid digest cannot execute while OFF.
- f124b5a2: shared deployment guide updated. Administrative TASKDECK_SHARED_COMMAND_REQUEST and TASKDECK_SHARED_CER_SOCKET remain required for the separately provisioned Shared supervisor. No daemon-local fallback.
- 3ec9c66c: actual menu toggle ON/OFF regression in browser bootstrap fixture (latest CI not yet verified at checkpoint).
- [CI 48734705246](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/48734705246), source 301041e6: targeted CER step PASS, privileged supervisor PASS, actual SSH loopback PASS. Full workflow not yet complete when checked.

This replaces all earlier instructions to export TASKDECK_COMMAND_REQUEST=1. Local use: update/rebuild TaskDeck, open the desired conversation, select Automation > Command execution request: ON, then send a substantive request. Existing conversations default OFF until explicitly enabled. The Shared HTTP-to-supervisor end-to-end acceptance remains outstanding from the prior checkpoint. No changes to existing COLLECT/PATCH consent, cache, compaction or UCE/UCC/UCR.

## User-requested direct Send and SSH failure reporting

- 521cc95f: local owner CER uses trusted OpenSSH OS-account authentication configuration (instead of -F /dev/null), retains strict host checking, explicit destination and saved jump, no forwarding or connection reuse. Shared supervisor config remains unchanged. SSH exit 255 stays UNKNOWN, with diagnostic ssh_exit_255_outcome_unknown; do not infer that the remote script ran or stopped.
- 75bad36e, c93e4d95, 9febdeae5, dc83eee5: explicit finalization of pending blocks as rejected and UNKNOWN acknowledgment, without retry or false success; Legacy and Run Manager API support. bdb4ab7b and a1d7f0ed add permission-denied regression at executor and API levels.
- 260ed604: user requested removal of Review results to send. One Send results to AI button is available when all blocks are resolved, or when there is a completed result and the owner explicitly confirms skipping pending blocks/acknowledging UNKNOWN. No Send during running execution or unapplied console edits. Explicit confirmation, internal exact preview, revision/digest CAS and sealed Send remain. No automatic provider egress or reexecution.
- 7f7ff1f0: DOM regression covers direct Send after success or UNKNOWN, dirty console guard, current note, declined confirmation, skipped pending block and exactly one provider Send.
- CI [48737485127](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/48737485127) at a1d7f0ed: targeted CER, Shared UID/GID and actual SSH loopback steps PASS. Latest direct Send UI CI [48737870847](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/48737870847) in progress at checkpoint. No actual m3-prod-gs-01 login performed; SSH authentication cause is a code-level compatibility hypothesis, not verified against the operator's profile/host.

## Multiline scripts, explicit shell execution policy, automatic review scroll

- db9a28cb, 0ad8500d, 18ec017b: native schema and structured text instructions now require readable multiline shell source, one logical command per line, meaningful sections, and explicit boolean stop_on_error. Do not rewrite existing shell source or split by semicolons/newlines (quotes, heredocs, loops and conditions require original syntax). Missing/false preserves legacy wire encoding, approval digest and ordinary sequential semantics.
- f1ea5ddd, 3598fb00, a9fdf035: run each approved block in one shell process, retaining variables, exported environment, cwd and functions. true sets interpreter -e for unhandled command errors; false uses ordinary shell behavior. Shell conditionals/handled failures, explicit exit and pipeline semantics remain normal shell rules; bash pipefail is explicit if needed. Applies to local, SSH and shared supervisor. Mode is bound to the reviewed block digest and included in result when true. Blocks remain independent execution sessions.
- e4af5ccf: monospace multiline editor, editable Stop on error checkbox, Save and fresh digest required before Execute when mode or script changed; Execute all cannot bypass unsaved changes. Automatically mount newest history window for new legacy CER input and scroll to the asynchronously loaded card once; run card expands Agent status & Runs before scrolling. No repeated polling focus.
- ac40ff29, f9b04e17, 5b6da060, d3b3751d: actual sh/bash same-session tests, stale mode digest rejection, SSH argument and stdin fixture, DOM policy draft and one-shot scroll regression, actual loopback SSH both policies.
- Prior direct Send CI 48737870847 passed all CER/Shared/SSH steps; broad Agent Chat step still fails known baseline cases. New policy/UI CI 48739044294 was in progress at inspection. No production SSH or interactive browser acceptance claimed. Rebuild both daemon and provisioned Shared supervisor when updating the new protocol; older supervisors cannot parse true stop_on_error. No environment toggle changes or unrelated auto-continue/cache changes.

## Execute all & send after finish — one-shot batch

- 04ef981b, ea8cdd51, cc761856, 66809796, d5b18b7f, 76369256, 66aa8022: explicit combined execution + egress approval in one owner action; exact reviewed digest for every pending block, original proposal/revision CAS, server-side sequential execution and canonical sealed Send. No persistent auto-feedback permission. Cancellation is separate from process stop: serialized with durable Begin and send-admission boundary, never kills the current block. Cancel leaves unstarted blocks pending and results private; after Send admission begins it is too late. Unknown outcome stops further dispatch under the existing safety rule and reports the actual UNKNOWN/skipped results if auto-send was not cancelled.
- c8f29b0b, dd3079e6: UI switches the combined button to Cancel auto-send while active, no extra confirmation, freezes edits while running, preserves ordinary manual Execute/Send. Tests verify exact one-click action and cancellation.
- 75c34f3f, bfd3a144: actual Legacy and Run Manager API fixture with two blocks and a controlled first-block gate; validates cancellation leaves first running to completion and second pending, normal batch sends once, stale/late cancellation ignored. Initial Run Manager fixture used a history message inconsistent with pinned snapshot; corrected without changing runtime logic.
- d2128c31, 8384eda6, 690a9808, 2d26ee36, e080277d: bounded exact-token early cancellation fence, stop on revocation, late cancellation/UI binding hardening. Cancel registry is live process-local, matching existing command cancellation; server restart never automatically replays an unfinished batch. If deployed behind multiple daemon processes, cancellation must reach the daemon executing the batch.
- CI [48741239749](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/48741239749), bfd3a144: targeted CER (including both API paths and UI), shared UID/GID and real loopback SSH steps PASS. Later hardening CI [48741440756](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/48741440756) not yet verified. Full broad suite and production browser/SSH acceptance not claimed.
