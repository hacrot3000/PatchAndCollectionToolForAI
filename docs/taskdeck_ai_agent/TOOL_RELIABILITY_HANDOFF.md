# HANDOFF — Native Tool Reliability Hardening

Date: 2026-12-02. Repository: hacrot3000/PatchAndCollectionToolForAI / main.

## Owner direction
Quality first: valid native calls should succeed on first attempt. Give an exact reason and corrective action for every rejected call. Keep UCE/UCC/UCR, no model-generated Python PATCH or shell bypass. Do not proactively compact conversation history; only on actual provider context-limit error. Preserve existing evidence, approval scopes, and uncertain native/DB/provider states.

## TR-01 source implementation
- UCC repair guidance follows active compact mode, with full tool envelopes and action-specific examples (command, pack, git, recall, manifest, compact envelope); existing legacy compatibility preserved.
- UCR accepts JSON-quoted collection paths with exact whitespace; rejects unquoted multiword or unsafe paths. Both Legacy and Unified share bounded actionable recall-failure feedback. Never replay completed/unknown command for historical output. Unified J/pin currently explicit unavailable rather than misleading UCM lookup.
- Manifest DATABASE unavailable is a nonrepairable observation, not an internal repair error. Other manifest failures guide exact name/part and catalog rather than unrelated UCC.
- Focused regression tests authored; runtime/CI not yet verified.

## Remaining acceptance
- TR-02 audit canonical/compact tool diagnostics, including DB transaction outcome, native execution preflight vs failure vs UNKNOWN; preserve exact side-effect states.
- TR-03 safe per-tool reliability counts from retained canonical call/output pairs (not invented lifetime metrics); validate Clear behavior, no source/credential export.
- TR-04 contract examples through real parser/validator, both Legacy/Unified lifecycle; avoid repeated equivalent denials while allowing genuinely changed repair inputs. No arbitrary limit increase, no automatic permission widening.
- TR-05 focused integration and real provider acceptance, including long-context UCE F/H/Q delivery and resume/restart; track first attempt, repair success, unnecessary collection and token overhead with actual evidence.

## TR-02/03/04 partial source implementation
- DB argument/profile/connection/mode rejections now explain no dispatch and distinct correction; transaction/UNKNOWN semantics unchanged.
- Safe AI Debug per-session retained canonical pair counts by tool with explicit unknown/unclassified and ambiguous counts; no raw content, no fabricated first-attempt/lifetime rates. Clear tail stays the same.
- Focused tests exercise actual compact compiler on generated examples, Recall dispatcher, unavailable Manifest nonretryable state, and telemetry pairing. Not yet executed. Remaining: full contract catalog coverage, UI presentation, equivalent denial-loop integration, Unified J/pin implementation, measured first-attempt/repair/token statistics and live acceptance.

## TR-02/03/04 continuation (2026-12-03)
- Fixed a retry-budget loophole: nonretryable admission/capability/recall denials previously reset repair counts. Both Legacy and Unified now count fixed known refusal codes in the existing consecutive budget without converting them to repairable or blocking a genuinely corrected call before validation. Manifest help does not reset a prior denial. Native transport errors/UNKNOWN are not classified as preflight.
- Canonical denial receipts for known non-executed native refusals now explicitly carry status/queued/executed; compact projection retains them. Journal pin failure remains metadata-uncertain, no false execution flags. Manifest denial event no longer reports prepared on unavailable DATABASE.
- Safe per-tool diagnostic reason buckets (allowlist only), partial recalls counted incomplete rather than pass. DB permission argument denial now includes correction.
- Regression tests added; corrected earlier compact pack example assertion to support both lanes. Build/CI still pending. Remaining Unified J/pin support requires snapshot/journal provenance audit, do not copy Legacy store mutations blindly; full first-attempt/repair metrics and provider acceptance pending.

## TR-04 continuation (2026-12-07)
- Unified J recall implemented against the exact verified immutable provider input, with snapshot binding, prefix and pending call checks. Canonical/compact digest and UTF-8 byte excerpt rules reused from Legacy. No session-wide fallback, new native read, UCE authority or pin mutation. C/L/F/H artifact recall in Unified no longer counts as a fresh native read.
- Journal evidence matching refuses duplicate call IDs, duplicate outputs, missing/out-of-order call and mutation receipts; added exact UTF-8 and Unified end-to-end fixtures. Unified pin/unpin/pins still explicitly unavailable; implementing them requires run-owned persistence plus limit-recovery retention, not merely a Legacy sidecar write. Global prompt unchanged for cache stability; targeted repair hints identify the lane limitation.
- Source/test additions only; build/CI and live provider verification pending. Next: validate fixture execution and snapshot provenance, improve pin lane support and observed repair-window metrics.

## TR-04 run-scoped pin implementation (2026-12-07)
- Unified pin/unpin/pins now pure transformations of verified immutable run input. Metadata commits in derived snapshot policy with canonical output, never mutates Legacy sidecar. Max 8 pins, each exact historical representation <=32 KiB. New snapshot creation rejects missing/mismatched pinned history; policy clone preserves pins. Unified structured context-limit recovery already reduces only output reservation, preserving full input; no new proactive compaction. No source duplication, prompt or wire schema change. Scope explicitly same run, not cross-run/Legacy; no promise of cross-run retention.
- Added integrated pin/list/unpin/list fixture checking one native source read and persistent state over derived snapshots. Existing J recall and native permission fences reused. Tests not run. Remaining: cross-run persistence semantics (if required), compile/CI validation, safe first-attempt/repair metrics and live acceptance.

## TR-03 ordered observed reliability metrics (2026-12-07)
- Add first observed result per tool within a visible owner turn, immediate same-tool followup after verified repairable no-dispatch denial, followup PASS and exact repeated denial counts. Explicit proxies, not logical-task first attempt/repair success; no new protocol or tracking ID, no prompt/wire token overhead. Unmatched/ambiguous outputs and intervening tools break repair adjacency. No inherited calls counted in Unified; older pre-Clear run totals suppressed. Pin separate from recall. Manifest compact numeric part no longer misparsed as boolean partial. Existing context_metrics repeated shape remains advisory, not proof of unnecessary COLLECT.
- Added focused regression fixture. Build/CI pending; next verify tests, contract examples and UI diagnostics. Exact first-attempt semantics require explicit operation identity or observed human assessment; do not infer from tool name alone.

## TR-04 contract corrections (2026-12-07)
- Correct literal UCC read range example in tool schema and on-demand catalog: separate start:end operand, no square brackets. Reuse one exact example in parser rejection and repair receipt; invalid range no longer reports missing path. No new grammar or execution capability. Minimal one-time schema text correction is necessary for first-attempt accuracy; no system policy change.
- SSH/SELECT repair examples now follow active legacy/compact envelope. Legacy JSON actions derived by the same UCC compiler from canonical examples, not a second hand-maintained dialect; no compact-only repair instructions for legacy. Existing runtime/permission guards remain.
- Added parser/compiler and both-mode regression tests. No local build/CI or live provider verification yet. Next: run one focused integration suite, fix failures, then check remaining catalog examples and actual diagnostic metrics. No claim of complete contract coverage.

## TR-05 integrated verification (2026-12-07)
- Verified actual push CI for `97d8690b573e1d8135cdb277637f99fdfc7a9ff1`: [Agent Chat protocol core 47735764041](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/47735764041), both jobs completed successfully; full agentchat/agentrun race tests, server TestAgent suite, native Python schema preflight, local UCP corpus, integrated build/AI Pack and macOS cross-compilation passed. Log explicitly confirms TestAgentRunJournalRecallFromVerifiedInput and TestAgentRunJournalPinsPersistInDerivedSnapshot PASS. PHP portal 47735764037 PASS; Remote Agent Go 47735764074 was in progress at observation, not counted as PASS. Earlier ecb5fca CI failure was provider_cache_observation.go:320 too many return values in parallel cache changes; no longer present in verified checkpoint. No manual CI rerun needed.
- Follow-up source correction: reliability distinguishes clipped read receipt from successful mutation (compact x has different meanings), requires actual Manifest text/catalog before PASS, retains generic UCE_INVALID reason. Added regression tests, pending normal push CI. No provider/runtime execution change, no additional prompt tokens.
- TR-05 automated baseline verified; actual live-provider acceptance and measured token/call quality from a fresh real workload remain open. Do not claim first-attempt logical-operation success from proxies; no synthetic measurements. Next: inspect automatic CI for follow-up and real AI Debug sample if available, close only supported acceptance criteria.

## TR-04 Composer syntax follow-up (2026-12-09)
- `f1b054083`: exposed UCC envelope/search query line and repair receipt semantics, specific search/git/cmd repair hints; fixed unused UCC import in `960623723` after owner reported candidate go build failure. Candidate activation was refused; no claim of installed update.
- `5336e06fc`: srx operand is replacement text, not a new regex. Remove incorrect RE2 validation of the replacement in parser; retain quoted-string/payload bounds, immutable Q pattern validation in resolver, match/coverage/approval checks. Correct system prompt and expose shared UCE basic grammar in tool description and UCE Manifest, plus exact Manifest envelope examples. Regression tests cover replacement "(" / empty / capture expansion, invalid Q regex refusal, and basic syntax examples.
- SOURCE_IMPLEMENTED / BUILD_AND_TEST_PENDING. Local checkout unavailable (container GitHub DNS resolution failed); connector confirmed main commits, no push workflow runs visible for code commits at observation. Next: verify `go build ./...` and focused `go test ./internal/agentchat/ucc ./internal/agentchat/uce ./internal/agentchat`, plus server `TestAgent(SearchRepair|CompactRepairExamples|DatabaseSelectRepair|SSHRouteRepair)`; then fresh same-workload Composer sample. No proactive context compaction, permission bypass, legacy protocol fallback, or repeated execution. Debug metadata alone does not reveal exact rejected arguments, so do not attribute all Composer denials to these issues.
