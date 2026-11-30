# HANDOFF 21 — Autonomous lifecycle recovery + task plan

Status: IN_PROGRESS / external verification pending
Baseline: fbcd887080bd7402c1fbc36ce68e58dc7c771536 (2026-11-27)
Working branch: main
Goal: TaskDeck owns execution lifecycle and recovery; AI owns analysis, source changes and tests. A normal failed test or missing internal metadata must not require the owner to manage the native queue.

## Rules for continuation

Read this file before each implementation turn; reconcile current main, choose the first feasible unfinished item, implement and test, then update this same file with exact commits, evidence, remaining work and blockers. Do not create a separate handoff for each turn. Never mark runtime verification done based only on authored tests. Do not re-run ambiguous native executions or replay unknown provider egress; preserve user approval and verified acceptance. No unattended destructive queue cleanup. Source repair and queue retirement are distinct.

## Task plan (three levels)

- [ ] P1. Authoritative lifecycle state
  - [ ] P1.1 Reconcile terminal outcomes from durable native History, archive, registry and exact owner/session/project/run/package binding.
    - [x] P1.1.a Recover archive/unlink interruption; exclude proven retired LAST_RUN predecessor from native planning (baseline fbcd8870, source authored).
    - [ ] P1.1.b Cover aged History, multiple attempts, requeued bytes, archived calls and malformed registry; run native regression matrix. SOURCE_IMPLEMENTED / TEST_AUTHORED through turn 4 for exact-run selection, multiple attempts, bounded archive diagnostics and targeted acknowledged archived-call retirement. Isolated selector tests 7/7 PASS; full Go/Python/native/archive integration VERIFY_PENDING.
  - [ ] P1.2 Make failed test vs source-changing failure explicit.
    - [x] P1.2.a SHA-bound strict manifest classification and transient evidence projection (baseline).
    - [ ] P1.2.b Consolidate decision/diagnosis into typed lifecycle projection and verify native planner refusal reasons. Turn 3: SOURCE_IMPLEMENTED for local historical evidence lifecycle advisory and single-item planner refusal SHA binding; isolated Go decision tests 10/10 PASS. Native planner regression and complete server integration VERIFY_PENDING.
- [ ] P2. Autonomous continuation
  - [ ] P2.1 Recover a model-only BLOCKED or UNKNOWN response after exact acknowledged terminal PATCH evidence.
    - [x] P2.1.a Bounded fresh recheck, exact canonical source/output and retirement evidence; never retry old native command. SOURCE_IMPLEMENTED (1c9eac36, 03080c07).
    - [x] P2.1.b Preserve explicit Auto continue preference. SOURCE_IMPLEMENTED (ee5fb42e and subsequent owner updates); no-progress count is diagnostic only for explicit IN_PROGRESS/NEEDS_CONTINUATION in no-plan mode. Retain actual unresolved work and bounded status-only rechecks.
    - [ ] P2.1.c Test scheduler admission, owner revocation, restart, repeated blocker and genuine user question. TEST_AUTHORED for consent/ambiguity/no-progress, immediate failure and post-COLLECT, unrelated blocker, and retained preference (a36523e6, 6dbff386, 4fbaaf67); execution and restart integration pending.
  - [ ] P2.2 Carry lifecycle evidence across provider requests, context compaction, COLLECT, Ask User, and Run Manager.
    - [x] P2.2.a Local legacy COLLECT/Ask User evidence continuity (baseline).
    - [ ] P2.2.b Audit all provider request modes, prepared payload immutability, archive compaction and Run Manager parity.
- [ ] P3. Recovery visibility and handoff
  - [ ] P3.1 Extend existing journal-derived per-session handoff, including TaskPlan.
    - [x] P3.1.a Record native run, feedback, retirement and actual vs advisory blocker; don't expose raw source or secrets. SOURCE_IMPLEMENTED (4adef771, 8094d23b); existing handoff now exposes lifecycle candidate and journal retirement, not source rollback.
    - [ ] P3.1.b Verify automatic refresh per committed revision and restart regeneration. Existing Save/Handoff regeneration path retained; TEST_AUTHORED for plan + retirement semantics (b42ddf66), full execution pending.
  - [ ] P3.2 Expose precise lifecycle status in UI/debug (automatic recovery vs needs owner, not misleading BLOCKED).
    - [x] P3.2.a Add diagnostic and UI presentation, no new authorization controls. SOURCE_IMPLEMENTED (e579f803, f90c2d16); JavaScript syntax check PASS (V8), actual Firefox pending.
- [ ] P4. Verification and rollout
  - [ ] P4.1 Go/Python regressions including interrupted retirement, stale LAST_RUN, failed Nim test → source correction → retest, no-progress loop and ambiguous native/provider execution.
  - [ ] P4.2 Real local Agent Chat, old and new sessions, provider modes and independent Run Manager; test reported run 1795779890654600_1055702 if still available.
  - [ ] P4.3 Confirm clean self-update, report CI/real execution evidence and close only verified milestones.

## Invariants and acceptance

* Exact bound terminal receipt before lifecycle mutation; no filename-only assumptions; retirement is not rollback.
* Failed compile/test is useful evidence; native planner decides successor eligibility, not speculative model narration.
* Fresh continuation uses existing approval and consent, no duplicate provider output or PATCH run; unknown/active work remains fenced.
* Superseding owner policy (reconciled 2026-11-30): explicit IN_PROGRESS/NEEDS_CONTINUATION with Auto continue (no plan) ON has no turn-count/no-work stop. Never change the owner's preference automatically. Status-only recovery without an explicit unfinished disposition remains bounded; real blocker/completion, unanswered user question, Stop/OFF and unresolved or ambiguous execution remain fences. TaskPlan policy is unchanged.
* Handoff is a derivative of committed canonical state; failure to write it must not create duplicate work; no API credentials or full code bodies.
* Distinguish SOURCE_IMPLEMENTED, TEST_AUTHORED, TEST_EXECUTED_PASS and EXTERNAL_VERIFICATION_PENDING.

## Progress journal

### Turn 1 — 2026-11-27
- Baseline verified on main. Existing `HandoffMarkdown` already combines TaskPlan + session, and Store writes it after committed Save; improve rather than introduce a second runtime store.
- Confirmed source: `StandaloneAutoContinueCandidate` accepts specific UNKNOWN recovery but excludes BLOCKED; standalone scheduler turns AutoContinueText off for model-reported BLOCKED. Next implement narrowly evidence-bound fresh correction and handoff enrichment.
- Actual user run and full native/runtime CI are not accessible in this environment.

### Turn 1 — implementation checkpoint (continued)
- Handoff plan created 31496c75. Latest implementation checkpoint 4fbaaf6764b546acbfffddf50ea1f44cd5fc24ba.
- P2.1: new `RetiredPatchBlockerRecheck` accepts one fresh no-plan recovery message after exact acknowledged terminal PATCH feedback with durable retirement; also after exact native COLLECT feedback when latest assistant references exactly one retired run in the active canonical ledger. The recheck does not re-execute the failed package or replay its result. The next ordinary provider message cannot rearm it. Existing owner opt-in, unresolved work, provider ambiguity and no-progress guards remain.
- A model BLOCKED without matching recovery evidence pauses scheduling but no longer flips the user's AutoContinueText setting OFF. No-progress and nonretryable admission brakes retain existing behavior. This does not enable formerly disabled preferences.
- P3: handoff remains one derivative per session revision and includes TaskPlan, lifecycle observation, disposition and next action. Changed label from "Recent verified progress" to distinguish model narration. Debug reports a recheck flag; UI distinguishes ON/review-recovery.
- Regression source authored; only V8 JavaScript parse check executed PASS. Go/Python full suites, actual Firefox/provider/Nim, run-specific reproduction and restart tests not verified. A model-only recovery is deliberately limited to local no-plan Agent Chat; Run Manager and plan-mode parity remain P2.2.b.
- Next turn: P1.1.b/P1.2.b, audit native failure evidence when registry/History are missing/pruned and retirement archive exists; add deterministic lifecycle resolution and precise native refusal classification without broadening queue authorization. Then P2.2.b (Run Manager, plan mode, context compaction). Preserve this file and append the next turn's exact evidence.

### Turn 2 — 2026-11-30: reconcile owner changes and harden P1
- Starting HEAD `6fd6244c553064dc9db9c1b404a5d976ada36a4a`, ahead of turn 1 HANDOFF `e6e8a9ec` by 61 commits, behind by zero. Compared changed-file list and reviewed relevant current continuation, History reconciliation, failure recovery and HANDOFF 20 policy. Do not revert owner/provider/collection changes. HANDOFF 20 records source-only verification of many additional tests, not runtime PASS.
- Reconciled owner policy: explicit unfinished no-plan turns continue without five-turn brake; count saturates at 100. Pre-egress admission retries use capped backoff, live consent remains authoritative. Actual terminal blocker/completion and unknown native/provider execution stay fenced. Do not auto-enable old OFF sessions. No changes to these new scheduler rules in turn 2.
- P1.1.b/P1.2.b source changes:
  - `ed0060db`, `50ec4ece`, `6f64549e`, `3fd75094`: Go exact-run failure resolver distinguishes invalid/conflicting registry from absent/pruned state; old journal retirement cannot override a current unresolved/newer/transaction-bound attempt, changed queue or archive. Allow distinct previously cleanly retired attempts when exact run is unique. Read exact History filenames with 20,000-entry bound, not old 1,000-file cutoff; existing report lacking its expected row is a contradiction, not History pruning. Requeued/batch rollback History retains native transaction constraints. No change to canonical receipt or source.
  - `afebbe6b`, `5cc1a929`: native retirement validates registry version/row structure, refuses rollback/requeue rather than retiring a transaction predecessor, resolves only matched logical identity, allows a separately failed current attempt alongside prior cleanly retired attempts. Native planning excludes only unique run-bound clean retirement with absent queue and exact archive. No execution of old package.
  - `76f13a0f`, `afab99c1`, `90e4bd04`, `5dacc07f`: regression source for malformed registry, newer unresolved run, rollback/requeue in native History/registry, changed archive/queue, missing row vs pruned History, >1,000 unrelated History names, multiple clean attempts and exact old-run rejection.
- Verification: GitHub connector confirmed source writes on main; container `git ls-remote` failed DNS (Could not resolve host: github.com). Full Go/Python/native tests and CI acceptance remain VERIFY_PENDING. No assertion that user's original Nim run has recovered. This is a bounded source checkpoint, not FULL_HANDOFF_COMPLETE.
- Next implementation: finish P1.2.b (typed successor readiness/refusal reasons and explicit current-state vs historical retirement presentation; archived-attempt reconciliation and exact native planner regression). Then P2.2.b (all fresh provider request paths, compaction, plan and drain-only Run Manager parity) and P3.1.b. Preserve owner unlimited explicit-continuation policy. Run focused Go/Python suites and live regression when repository/runtime access is available. Continue updating this file only.

### Turn 3 — 2026-11-30: typed lifecycle advice and native planner refusal evidence
- Starting HEAD `c980382a05b2d905a4c38fdd83b8b5a47760b09e` matches the previous HANDOFF. Preserved the owner unlimited explicit-continuation policy and existing approval/transaction fences.
- P1.2.b: `81a7ef28` records the single selected PATCH metadata actually observed by `_build_batch_plan` when the planner refuses before execution. Bind a preflight failure History/registry row to observed SHA-256, logical patch ID, effective targets and stage=batch_plan only when current bytes still match. No SHA fabricated for an unreadable or replaced package, no multi-item attribution change, no execution or source mutation by this helper. This addresses planner-refused packages whose old History lacked the package SHA and therefore could not be reconciled by exact retirement.
- `4f29af9e`, `590685a2`, `3b6c6038`: typed lifecycle next_action and reason_code accompany bounded local historical failure evidence; separate actual historical native planner refusal from future successor admission. Actions cover current-source inspection then fresh proposal, correction after preflight, predecessor reconciliation, transaction recovery, native refusal, missing exact evidence and resource prerequisites. successor_admission is always native_planning_required, never approval, execution permission or proof of a future planning outcome. Current queue observation survives pruned History without upgrading integrity or claiming rollback.
- `af80e957`, `8e7256bc`: tests authored for all 10 lifecycle decisions, real server resolver fixture, direct native planner refusal with overlapping target, exact pre-execution SHA binding, retirement allowing fresh successor planning, and changed bytes refusal. Direct planner tests do not run payload code. Native Python suite and server integration still unexecuted.
- Verification executed: copied exact Go lifecycle source (Git blob abb05d6eb22f6b32ba3b3d6147fe7a56d78cb903) and test source (Git blob de7496871a91ab8df3c7c66dfc1f7d7b3b9a1b53) into an isolated harness and verified both blob hashes. Ran GO111MODULE=off go test -v with a minimal agentFailureEvidence type stub and the unchanged table test only (omitted the server integration fixture): PASS, 10/10 subtests. This verifies the pure classifier, NOT compilation/integration of the full server package. Container git ls-remote still fails DNS for github.com. No native/Python/full Go suite PASS or original Nim run recovery claimed.
- Next: P1.1.b archived-attempt reconciliation and exact run selection (ambiguous run references, requeued packages, archived receipt retention); review legacy preflight failures without SHA without fabricating binding. Finish P1.2.b end-to-end native planner/retirement verification and carry lifecycle projection to P2.2.b plan and Run Manager paths without changing drain-only policy. P3.1.b restart verification and P4 remain open. Update this same HANDOFF after each turn.

### Turn 4 — 2026-11-30: archived predecessor and exact run selection
- Starting HEAD `c031e113357fc15dcb246b76ff13228f632d654e` matches the prior HANDOFF.
- `5ce4c592`, `af3d6843`: exact run-token matching instead of substring/first-match; explicit references include current and earlier attempts even after a later command-only PASS, and scan authenticated immutable archive segments within the existing 64-part bound. Distinct uniquely bound runs receive up to three separate transient evidence catalog entries; ambiguous duplicate runs or incomplete scans produce a bounded advisory, not an invented native refusal. Repeated references to one run do not duplicate evidence. Implicit selection may skip strictly parsed command-only successes in archived history. Prior attempts do not inherit a later attempt's provider ACK.
- `6b41b99c`, `51e977c7`: fresh admitted message path may reconcile one uniquely referenced archived terminal call with acknowledged feedback and exact SHA-bound native History. It invokes existing locked native retirement, not the old PATCH payload. No archive rewrite, fabricated delivery acknowledgement or new approval. Skip transaction recovery, active native work, shared scope, prepared/recovery receipt paths and already retired calls. A previous attempt without individual ACK stays read-only. Native registry/archive remains authoritative; no new durable archive overlay is introduced in this turn.
- `b503df56`, `03ff2504`: regression source covers prefix collision, repeated and multiple Run IDs, passing current attempt, duplicated identities, archived exact call versus older attempt, multi-run catalog and canonical history immutability.
- Verification: local isolated Go selector harness using copied decision functions with minimal stand-in record types and equivalent test cases (not the full server or native runtime): `GO111MODULE=off go test -v` PASS, 7/7 subtests. GitHub clone still fails DNS in container; full Go/Python/native and archive-retirement integration unexecuted. No proof that the user's original Nim run has recovered.
- Legacy preflight records lacking SHA remain unverified; never synthesize historical binding from a current queue file alone. The new single-item planner binding from turn 3 applies to future failures. To recover old cases, require independently verified native selection/package evidence; otherwise preserve the unresolved constraint and allow independent work.
- Next: P2.2.b audit fresh provider requests, context compaction, TaskPlan and existing drain-only Run Manager. Finish P1/P3 integration verification, including archive registry pruning and restart. Keep no-plan unlimited explicit continuation policy unchanged. No full completion claim.
