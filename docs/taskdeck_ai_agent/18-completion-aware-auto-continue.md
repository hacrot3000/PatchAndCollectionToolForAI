# HANDOFF 18 — Completion-aware Auto Continue

Date: 2026-11-23
Repository: hacrot3000/PatchAndCollectionToolForAI
Baseline main: 20eb828aecc783ceb50da0db80b9611c441cb342
Scope: TaskDeck Agent Chat; builds upon Handoffs 16 and 17.

## User problem

The provider frequently finishes one response with a report such as
"Audit chưa hoàn tất ... Bước tiếp theo: kiểm tra M03–M06, sau đó M07–M10".
A provider turn finishing does NOT imply the 37-case audit was accepted.
TaskDeck should continue automatically when the owner explicitly opted in,
without requiring manual "continue" after every intermediate report.

## Implemented design

- Added internal/agentchat/turn_disposition.go with a strict, bounded
  taskdeck-progress JSON fence parser and conservative bilingual fallback.
  Dispositions: IN_PROGRESS, NEEDS_CONTINUATION, WAITING_TOOL, BLOCKED,
  CLAIMED_COMPLETE and UNKNOWN. All model-derived values are UNTRUSTED.
- Appended server-owned scheduling state to the canonical Session journal:
  response SHA-256, normalized action signature, repeated text count, native
  verified work signature, no-verified-work count and durable admission delay.
  The text parser cannot override these machine counters.
- Existing owner-owned Task plan continues using acceptance and exact native
  receipts, not a model claim. Next prompt names the next unmet owner milestone.
  A model-proposed next action is only an explicitly unverified hint. After
  two no-work turns, the next instruction prioritizes a narrow read-only
  Collection; after five, Auto continue pauses rather than spending forever
  on text-only loops.
- Added an explicit LOCAL owner setting for continuing a conversation with
  NO Task plan. API: POST /api/agent/sessions/{id}/automation with
  option=continue, enabled=true, confirm_external=true and revision CAS.
  The new Automation menu item is "Auto continue (no plan)".
  It is OFF by default and cannot replace the plan's separate authorization.
- No-plan continuation reuses the existing revision-fenced message API,
  provider identity and native approval gates. It is eligible only when the
  actual session is completed, no tool work is unresolved, an explicit
  incomplete/progress advisory exists, and the latest provider run is not
  PREPARED/SENDING/UNKNOWN. Admission errors are backed off durably, but
  ambiguous provider requests and Patch runs are never replayed.
- Updated Task plan UI to show the last disposition, proposed next action and
  "Continuing", "Waiting for tool", "Needs review", "Stalled" or
  "Task completed". The handoff records only bounded provenance/advisory
  metadata, not the claimed contents of a checkpoint file.

## Proof boundaries

- A reported checkpoint path is NOT proof that a checkpoint exists. The
  continuation prompt requests native read-only Collection verification.
- A changed or rewritten progress message cannot reset the no-work guard.
- A native Patch PASS proves only its authorized wrapper result, never
  unexecuted application tests.
- No model metadata can mark a task step done, create an Auto-check rule,
  authorize Patch execution, or override an unknown provider acknowledgement.
- This feature does not guarantee completion without enough valid tools,
  resources or user permissions, and does not offer an unbounded text loop.

## Regression coverage added

- Vietnamese M03–M06 audit example; concrete next M07–M10 request.
- Valid and malformed taskdeck-progress metadata and unsafe checkpoint path.
- Missing consent, owner opt-in, unanswered model turns, text repetition,
  stall and no provider request after the stall.
- Pending Native Patch and ambiguous provider fences.
- Existing Task plan three-turn brake regression updated for the new bounded
  five-turn recovery policy.

## Validation / handoff requirements

Run the repository's real Agent Chat Go regression suite and JavaScript
bootstrap tests on the exact final commit. Verify CI results rather than
claiming a test run from code inspection. Do not complete this handoff or
declare production behavior proven without those checks. Review the
repository's existing CIs for other platforms separately.

Remaining risks: semantic completion remains under the owner-owned Task plan;
a plain no-plan chat only has a conservative continuation signal and never
automatically establishes verified acceptance. Existing authoritative provider
SENDING/UNKNOWN reconciliation limitations remain unchanged.

## Validation record — 2026-11-23

Final functional code commit: ef1fe6d913580c42e570601689849ddc79a96254
(preceded by implementation 021b145c2d0e55714f4f2c110cb4d3330ba19101
and two explicit regression-fixture corrections).

- Agent Chat protocol core: PASS, push workflow 45219398959,
  https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/45219398959
  This workflow ran Go race tests for agentchat, server TestAgent tests,
  taskmanifest tests, go vet, Node JavaScript syntax/bootstrap regression,
  Python Collection preflight and macOS agentchat cross-compilation.
- Remote Portal PHP: PASS, push workflow 45219399018,
  https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/45219399018
- Remote Agent Go: still in progress at the time this validation record was
  created. Do not claim a successful conclusion without a final workflow check.

Earlier failures were fixed, not ignored: Go regexp repeat limit/Go fixture
concatenation, a neutral text fixture accidentally containing "unfinished",
and a synthetic final Native Patch record that canonical Store rightly rejected.
The final core workflow validated the corrected code.


## Owner preference is durable — 2026-11-27

`Auto continue (no plan)` is an explicit per-conversation owner preference, not scheduler status. Previous code in `autoContinueConversationOne` and `deferStandaloneAdmission` silently wrote false after the no-work brake or a nonretryable admission failure. Those paths now persist only a scheduling pause/reason, leaving ON/OFF unchanged. `StandaloneContinuationGranted` checks the brake independently across automatic continuation/recovery admission; explicit AutoFeedback permission remains separate. `ContinuePreferenceRevision` protects both owner ON and owner OFF against same-generation journal saves; existing ContinueResetRevision and legacy saved ON are preserved. Explicit opt-in rearms the bounded scheduler; no automatic reenable of historically OFF conversations because prior manual revocation is indistinguishable from legacy automatic OFF. UI renders ON · paused with reason, and allows explicit OFF then ON to rearm after review. Ordinary Stop, unresolved native work and UNKNOWN provider delivery remain fenced; no change to default OFF for new conversations or TaskPlan authorization.

Regression source: TestAgentStandaloneUnfinishedAuditAutomaticallyContinuesThenStalls now asserts ON is preserved and no sixth request occurs before explicit rearm; TestAgentStandaloneAdmissionFailurePausesWithoutRevokingPreference; TestAgentStandalonePreferenceSurvivesSameGenerationJournalWrites; web/agentchat_bootstrap_test.cjs checks ON · paused and explicit OFF. Source commits 0eec717e through 2fe16d6e; current combined CI pending. No runtime/deployment claim.


## Policy update — Unlimited no-plan continuation (2026-11-27)
Owner explicitly requests no automatic OFF or no-progress pause: when Auto continue (no plan) is ON and the model indicates IN_PROGRESS/NEEDS_CONTINUATION, continue without a turn-count/no-work limit. This supersedes previous five-turn stall/paused/rearm instructions for that mode. The persisted diagnostic count saturates at 100 without disabling scheduling. Pre-egress admission errors are retried with capped backoff and fresh live authorization; old nonretryable admission pause reasons do not disable the setting. Exact verified duplicate COLLECT continues under live no-plan consent after the bounded replan reservation is spent, with advisory and canonical new receipt, not replay; replan budget itself is not reset. Keep actual terminal model completion/blocker, unanswered user questions, explicit OFF/Stop, owner/lease/approval/UNKNOWN and invalid/unresolved native work fences. Status-only rechecks without explicit unfinished disposition remain bounded. TaskPlan policy and Unified drain-only creation/history capacity are unchanged. New policy tests include TestAgentStandaloneUnfinishedAuditContinuesBeyondNoWorkThreshold, TestAgentStandaloneAdmissionFailureRetriesAutomaticallyWithoutRevokingPreference, TestAgentRunContinuationBeyondNoWorkThreshold and updated CLP20 verified-stall receipt regression. Current runtime CI pending; no PASS claimed. Unlimited continuation can consume additional provider credits. No old explicit OFF is auto-enabled.


## 2026-11-30 — Explicit gateway HTTP 403 under Retry Unlimited
Incident f0176041: owner-selected unlimited, one HTTP 403 from custom-r2d (model not allowed for token), then failed/UNKNOWN. The shared transport classifier excluded 403 regardless of mode. Legacy and Unified now use `ProviderRetryAllowed` for mode-specific admission: a genuine nonambiguous `PROVIDER_HTTP_403` at `provider_http` retries indefinitely only in Unlimited, with the existing ten-second interval, unchanged provider/model/token/payload, and Stop/shutdown cancellation. No permission bypass or automatic credential/model switch. Off and Limited retain previous behavior; 401, invalid local payload, local permission denial, ambiguous 403 and bounded context/output recovery remain unchanged. Existing UNKNOWN from older versions still requires explicit recovery; do not automatically replay a prior run or native PATCH. `TestAgentCLP20CrossPipelineRetryMatrix` adds seven 403s then success, cancellation, local denial and ambiguous 403 for both API types/pipelines and all modes, checking exact receipt and provider binding. Source changes 98d14760, d937eff4, 7d5433a3, 75dff7ab; runtime CI pending.


## 2026-11-30 — Live provider/model/effort selection
Owner policy: selecting an Agent, model or reasoning effort while a conversation is running must not cancel or mutate an already-admitted HTTP attempt. Save the explicit selection independently of active journal revision, then resolve it at the next ordinary Legacy request/Collection feedback/Patch feedback or retry boundary. `POST /api/agent/sessions/{id}/selection` validates local owner, configured provider/model/effort and credential fingerprint; `NextSelection` is preserved by journal saves. A changed binding creates a fresh PREPARED/SENDING run, preserving canonical input/receipt, clearing foreign stateful references and revalidating destination tool capability; bounded previous attempt audit is retained. No native execution is repeated. Stop, UNKNOWN restart fencing, approval and provider authentication remain authoritative. Retry uses same logical attempt budget; new provider run has its own attempt IDs. Model default is a valid explicit selection. New selection during request construction wins before admission via metadata CAS. Existing active Unified Run Manager drain-only snapshots are not migrated by this implementation; context mode remains a new-conversation preference. Regression sources: TestAgentLiveProviderSelectionChangesNextRetry, TestAgentLiveProviderSelectionChangesNextCollectionRequest, web/agentchat_bootstrap_test.cjs. CI targeted step added independently of full core suite. Source changes committed, runtime evidence pending; existing full-core failure TestInvalidateForMutationBroadForInvalidProof/nil_coverage remains unrelated to this feature.


## 2026-12-02 — Excess advisory evidence references must not stop continuation
Incident d432453b, revision 3449: provider HTTP 200 and a valid NEEDS_CONTINUATION fence with 12 evidence_refs, but the parser rejected the entire block at the 8-reference journal limit. Effective disposition became UNKNOWN and no-plan continuation stopped despite explicit ON. Keep the 16 KiB block bound, strict status/schema/path/reference validation and all existing native/provider/consent gates. Validate the entire reference list and retain only the first eight in the derived scheduling record; canonical assistant text and Copy raw retain every reference. UI renders the first eight plus an overflow count. Existing exact latest UNKNOWN assistant records are reclassified by EffectiveTurnContinuation without replaying prior PATCH/COLLECT or resetting counters. Regression sources cover all dispositions, overflow validation, legacy scheduler recovery and raw copy. CI/live runtime acceptance pending.
