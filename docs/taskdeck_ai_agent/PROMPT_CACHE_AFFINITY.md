# Legacy Agent prompt cache and gateway affinity

## Behavior

- Stable opaque 64-hex affinity ID derived from the canonical conversation, owner/project/workspace, provider ID, endpoint/API type and selected model. It is not a provider conversation reference or an idempotency/authorization token. Different models/providers/conversations intentionally use independent namespaces. No raw local path, owner identity or API key is sent.
- All Legacy SENDING-journal provider attempts use the same key across user messages, tool feedback, auto-continuation, retry and restart recovery. Request correlation remains distinct. Probes have no conversation affinity.
- Custom HTTPS gateways default to session headers `X-Session-Id`, `X-Session-Affinity`, `Session_id`. Official OpenAI hosts retain previous default behavior.
- Provider JSON supports `cache_affinity`: `headers`, `prompt_cache_key`, `both`, or `off`. Optional `cache_session_header` selects exactly one of `X-Session-Id`, `X-Session-Affinity`, `session_id`, `x-opencode-session`. Use the gateway's documented contract. Unknown arbitrary headers are rejected. No impersonating client User-Agent.
- Body key is explicitly opt-in: serialized into the canonical request before PREPARED and carried through Chat Completions conversion, retries and SSE. No mutation of old PREPARED bytes. Explicit settings participate in provider version fingerprints.
- Full-history policy: retain valid active history until an actual serializer/item limit or explicit provider context-limit rejection. No early compaction solely for cache hit or token estimates. Summarize acknowledged failed historical PATCH pairs only when uniquely matched to the ledger's receipt digest; preserve exact current feedback, canonical history and trusted instructions.
- Metadata-only cache epochs persist digests/counts, scope and epoch ID, not duplicate source or receipts. They never authorize replay. Changed authority, provider/config, archive, source or actual compaction may reset epoch. Rewritten retries invalidate the derived checkpoint.
- Optional provider JSON: `prompt_cache_retention` = `in_memory` or `24h`; alternatively compatible Responses gateways may support `prompt_cache_ttl` = `30m` or `12h`. Never set both. Confirm gateway/model capability, cost and retention policy first.
- Token learning is diagnostic under full-history policy. Dynamic trusted Task Plan instructions may still invalidate the prefix; never retain stale authority to improve cache.
- AI Debug: `affinity.header`, `affinity.cache_key`, `cache.usage`, `cache.backend`. Fingerprints are diagnostic only. Cache Read/Write/Hit distinguish absent from explicit zero. Hit percentage is calculated only with known comparable inclusive input totals. Backend fingerprint is available only if gateway exposes an allowlisted response header. No cost estimates or cache-write inference.

## Verify gateway

1. Keep Stateless. Self-update and open the same conversation. Use 10–20 normal turns including COLLECT/PATCH feedback. Inspect gateway logs for a stable affinity value; use a second conversation to prove isolation.
2. Compare backend routing, provider-reported cached tokens, total input, latency and errors. Verify headers are forwarded through the proxy. A routing hint cannot itself guarantee backend affinity/cache; cache expiration, prefix drift and upstream model routing still matter.
3. If gateway supports the JSON key, set `"cache_affinity":"both"` on the provider. If gateway needs one header, set `"cache_session_header":"session_id"` (or its documented supported header). Set off if an endpoint rejects headers. Do not change configuration during an active prepared/requesting turn.
4. Reuse provider-supported stateful modes only if capability verified; no change to rebase/safety behavior. No automatic switch or failover retry introduced.

## References

- OpenCode session headers: https://github.com/anomalyco/opencode/issues/42694 (reported regression in v2; not a claim that all versions forward the headers).
- VS Code cache prefix stability and extended caching: https://code.visualstudio.com/blogs/2026/06/17/improving-token-efficiency-in-github-copilot
- OpenAI prompt caching: https://platform.openai.com/docs/guides/prompt-caching

## Implementation evidence

- f3f00e8d: affinity headers, optional body key and provider JSON.
- bc845984: cache usage JSON/SSE, backend fingerprints and bounded prefix placement.
- Added provider version binding and regression source for isolation, target binding, both API formats, zero/missing usage and current native receipt pairing.
- Initial isolated execution lacked full checkout (DNS failure); subsequent integrated CI below supersedes that initial limitation. Run `go test ./internal/agentchat/... ./internal/server` from vscode_tasks_menu_go and UI bootstrap tests. No PASS claimed without actual execution.

- Independent execution: exact Git blobs `eba773a92fb707537aaaac29a72640414352406f` (affinity) and `f562e895354f6addebee532feb6e917d2bd9234a` (cache usage) copied to an isolated Go 1.23.2 harness, verified with git hash-object before execution; TestStableScope, TestPolicy and TestUsage PASS (3/3), go vet PASS. Session/provider endpoint/diagnostic dependencies were stubbed, so this verifies helper logic only, not full TaskDeck integration or real gateway behavior. Initial isolated full repository test was unavailable (DNS failure); see integrated CI below. Extended prompt cache retention and WebSocket transport are intentionally not enabled: require explicit compatible provider support and separate verification.


## Phase 2 acceptance — 2026-11-26

Local baseline `3f89d068afdbdf0612c24aeb19d086217dc162c9`: [CI 45786794008](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/45786794008) SUCCESS (agentchat-core 139795471293 and agent-failed-queue 139795470928). Prior fixes `f698eb29` ([CI](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/45786563066)) and `ad506dab` ([CI](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/45786648516)) also SUCCESS. Full workflow includes all agentchat packages with race detection, all TestAgent server tests, targeted CLP20, UI, canonical schema and macOS cross-compilation. Includes 80-turn old/new concurrent local context/store regression (20 turns per conversation across two API types, store reopen every five turns). Native 150 MiB read: 157286400-byte source unchanged, receipt 12558 bytes, UNKNOWN restart/resume exactly once with simulated provider. These tests do not call R2D or prove deployed daemon restarts. Local acceptance PASS at the cited commit; external gateway acceptance OPEN.

### Live acceptance procedure

1. Self-update to a passing revision containing `ad506dab`; record the installed revision. Keep existing provider/model/credential/effort, Stateless and affinity configuration. Never change config mid-request or benchmark with destructive PATCH. Capture default redacted AI Debug before any optional Debug Clear. Clear is a trace watermark, not necessarily a reset of durable cumulative counters. Do not enable raw capture or share secrets/full prompts.
2. Collect at least 20 successful completed attempts per old/new conversation, including normal COLLECT/PATCH feedback, naturally occurring retry, concurrent sessions, and restart/self-update continuity when no native PATCH is active. Observe archive/actual-limit boundaries when naturally encountered. Export before retention overwrites traces; deduplicate by trace ID across exports. Truncated windows are not complete sessions.
3. Inspect `affinity.header`, `affinity.cache_key` if enabled, `cache.epoch`, `cache.prefix`, `cache.last_success_prefix`, `cache.token_learning`, `cache.usage`, `cache.session_stats`, `cache.near_zero`, `cache.backend` if exposed and `cache.observation_unavailable`. Include HTTP status, duration, wire bytes, history items and API type. Failed/pending attempts separate.
4. Per unchanged scope/window: weighted hit = sum(cache read)/sum(comparable inclusive input); uncached input = sum(input - read) over those same eligible attempts. Use exact provider_input_tokens from cache.prefix and valid reported cache.read; never reconstruct exact token totals from rounded hit percentages. Near-zero = count(read*100 < input)/count(comparable attempts). Exclude missing/incomparable usage. Report arithmetic mean of old rounded hit percentages separately. Report median/p95 HTTP duration and error counts. Compare similar workloads, not mixed models/effort. Missing cache-write/read is unreported, not zero. Use same-scope cumulative deltas or deduplicated per-trace data, never mix cumulative totals with truncated windows. Twenty samples are a smoke test, not reliable proof of <1% near-zero.
5. Compare current with last successful request, not just failed retry. Changed instructions/tools/history suggests local prefix drift. Matching local prefix with changed backend suggests routing; matching prefix after long idle suggests expiration. Local common segment bytes are not actual upstream tokenizer bytes. Missing backend data cannot distinguish eviction/failover. These are diagnostic signals, not causal proof.
6. Ask R2D to confirm accepted exact header/name format, forwarding and sticky routing, allowlisted backend response fingerprint, prompt_cache_key and lifetime capability. Only opt in after confirmation; test one config change at a time. No WebSocket enabled.
7. Verify no lost/duplicate current receipts, stable scoped affinity and independent conversations, no checkpoint replay, restart recovery, complete diagnostic coverage and improved absolute uncached tokens/latency/near-zero rate. Historical baseline 72.6% arithmetic mean, 3/62 near-zero; aspirational 85–95% hit and <1% near-zero are targets, not guarantees. Do not claim live acceptance before real evidence.


## Cache regression recovery — 2026-12-02 (batch 1)

Baseline: `dd2aa4684138c0afd04ba098858caffbb9ac790b`. User-reported incident: 32/37 zero-read attempts, weighted hit 11.6%; old baseline 3/62 near-zero, 72.6% arithmetic mean. Not a controlled A/B. Stable local prefix and headers alone cannot establish R2D routing.

- [x] Fix full replay projection across History/Next boundary. UCE, UCC diagnostic and AI Manifest outputs now use matching projection when current output becomes historical. Canonical journal and native authority unchanged; verified stateful chain behavior unchanged. Technical size limits retained.
- [x] Add cache.prefix_quality event: previous-success and current coverage of matching complete JSON segments. Cold/stateful baseline unavailable. Explicit comparable zero read with >=95% previous coverage and >=4096 local bytes flagged as a signal, not a provider token measurement or causal proof. Missing/incomparable usage is not a miss. Separate event below redaction cap.
- [x] Regression source for boundary stability in both API types, coverage/missing/zero distinctions, event visibility.
- [ ] Run targeted Go tests and integrated CI; no execution claimed at authoring.
- [ ] P0 gateway: confirm accepted/forwarded affinity header, sticky backend/account/model routing, upstream transformation, allowlisted backend response fingerprint and body key support. Use existing provider JSON cache_affinity=both only after support confirmed; no default change. A/B one variable at a time with comparable workload and isolated conversation keys. No actual R2D request made here.
- [ ] P1 audit dynamic CurrentInstructions, historical catalog/archive placement, failed PATCH summarization. Preserve current authoritative policy, exact native evidence and pending pairs; never demote trusted guidance into an untrusted role just for cache.
- [ ] P2 investigate guarded transport reuse; retain DNS/SSRF/redirect checks and endpoint/credential isolation. Cache retention is opt-in after capability/privacy confirmation.
- [ ] Live acceptance: separate warm-up, >=20 comparable successful attempts per arm for smoke test, larger sample (>=300 zero near-zero events for approximately 1% upper 95% bound) for <1% goal. Compare weighted hit, near-zero, uncached tokens, latency, errors. Goal 85–95% weighted hit and <1% near-zero is aspirational, not guaranteed.

Continue from this checklist. Do not reset conversations/cache or change PATCH/COLLECT execution to improve the benchmark.


### Batch 2 — immutable historical pack marker and routing visibility

- [x] Historical first-turn projection no longer includes the changing installed schema digest or same/stale status. Retains immutable historical SHA, owner context and warning; invalid/missing current contract still fails closed (no projection), current schema authority and stale stateful rebase unchanged. This may incur a one-time prefix change on update; subsequent valid schema changes cannot independently rewrite this marker. Regression source verifies upgrade/rollback and unchanged canonical history.
- [x] Affinity diagnostic includes actual allowlisted outgoing header names (not values). Existing cache.backend fingerprint preserved. New cache.backend_hints logs independent allowlisted response hint fingerprints, or explicitly unreported when absent/invalid. Stable gateway hint with changed upstream hint is observable; neither is proof of sticky routing, account identity or cache residency. All four existing HTTP transport paths share the helper. No new network requests or provider headers.
- [x] Audit CurrentInstructions: owner plan, consent, revocation and recovery instructions must remain current/trusted. CLP20 per-decision advisory has exact counters as part of its tested contract; do not silently remove or demote them. A future optional trusted-suffix experiment needs a verified gateway contract and both adapter/authority regressions. No change to this contract in batch 2.
- [ ] Batch 1 CI 46792761389 was in progress at initial review; batch 2 tests not executed locally. Verify integrated CI before rollout.
- [ ] R2D support remains unverified: compare cache.prefix_quality with cache.backend_hints, affinity.header and cache.usage; if hints unreported, ask gateway operator for correlation. Never infer failover from missing headers. Keep existing provider settings until explicit compatibility confirmation.

### Batch 2 follow-up — repair wire compatibility

Batch 1 core CI 46792761389 FAILED: server TestAgentCollectionRepairBudgetChangingRequests still expected verbose repair_attempt/error_fingerprint on wire; compact boundary fix exposed this. Agentchat packages passed that job; UI separate failure: bootstrap regex flags nested update/decide names (lines 1490/1601, 1504/1608); leave UI ownership to its existing integration lane. Audit found compact repair e lost actionable action and validation.expected; now retain both in e without restoring local fingerprint or changing retry budget. Update integration assertion to parse exact current receipt, verify attempt/code/action/example/flags and canonical fingerprint; support verbose and compact. AI Debug recognizes compact i/r/a repair. New tests authored; integrated execution pending.


### Batch 3 — compare final serialized context, not pre-projection

- Baseline `97271982998d79b03e98538f22d0999f4f9b27a9`; previous follow-up CI 46793663751 core log: agentchat and server Go test groups completed PASS; workflow failed at UI bootstrap duplicate-name assertion (independent UI lane; newer HEAD includes bootstrap-test modification, not yet certified).
- [x] Production cache epoch visible digest now uses the validated serialized target-format history (Responses input / Chat Completions messages excluding system prefix); scope includes exact local serialized instructions/tools. Previously it hashed pre-serializer History+Next, which could report misleading append-only when final UCP projection changed. Source binding remains intact; no persistence of prompt text, no replay, no change to request or cache routing. New namespace means one-time diagnostic checkpoint reset, not clearing provider cache.
- [x] Add regression fixtures for UCP receipt boundary, wire-only drift despite unchanged source, trusted instruction changes and tool changes; local source authored, CI pending.
- [x] Audit historical lifecycle/catalog and archive boundaries: current FullHistory deliberately replaces only ledger-bound acknowledged failed PATCH pairs and keeps current exact output; moving current catalog before pending calls prevents splitting a pair. Archive count changes and first acknowledgement of a previously sent failure legitimately change history. Do not freeze stale lifecycle/admission evidence or keep verbose failed PATCH solely for cache. Further opt-in experiments may use immutable append-only evidence frames but must bound growth and verify no stale authority.
- [x] HTTP reuse design review: all four adapters currently create a fresh hardened client per request and close idle connections; changing DisableKeepAlives alone would not achieve reuse. Shared pooling requires exact provider/endpoint/API/credential/conversation/network-policy scope, finite idle lifetime and cap, fresh full-answer DNS validation per request plus pinned validated addresses, immediate invalidation on trust/config/credential change, no proxy/redirect bypass, no unintended POST replay, and cancellation/SSE tests. Do not enable until this design and R2D benefit are verified.
- [ ] Implement/verify controlled reuse only if these conditions can be met. P0 R2D live routing and prompt_cache_key confirmation still external. Dynamic trusted guidance remains current; do not downgrade authority to improve cache. No real provider call in batch 3.


### Batch 4 — experimental scoped HTTP connection reuse

- Baseline `6e36d0061f2a8013535324321888f972493055d3`. Batch 3 CI 46794442814: contextcompact PASS; agentchat failed the independent UCC regex equivalence fixture; UI bootstrap also failed. Concurrent UCP changes touch both; do not overwrite their fixes.
- Opt-in provider JSON `"cache_connection_reuse":true` (default omitted/false). Applies only to owner/session-bound legacy attempts with an exact local affinity scope, even when outgoing affinity headers are off. Unbound probes and Unified paths retain one-shot transport.
- All four legacy HTTP adapters share the scoped client selector. Maximum 32 idle transport scopes, one idle connection per scope, 20-second idle timeout; fresh whole-answer DNS validation every request and immutable canonical validated address set in binding. Exact provider config, endpoint, API, credential digest and conversation scope isolate reuse. Config/DNS/credential binding changes on next request replace the prior same-scope transport; disabled setting evicts that scope. Other stale entries expire and cannot be selected by a different binding. In-flight requests remain governed by existing pinned policy.
- HTTPS, TLS verification, no proxy/redirect, bounded deadlines preserved. HTTP/1.1 only for experimental reuse; no GetBody recreation or idempotency headers, existing audited retry loop remains responsible. No provider wire field added. `cache.connection` reports actual new/reused/unobserved, not IPs or credentials. No evidence of improved cache hit until live A/B.
- Regression source covers isolation, DNS rejection, off/unbound behavior, endpoint fence, expiry and cap. No local execution or live TLS/SSE/POST replay validation claimed; opt-in must remain off for rollout until CI and dedicated live/transport acceptance. Immediate config/credential revocation across concurrent in-flight requests follows the existing pinned-request rule; do not treat transport closure as cancellation.


### Batch 5 — connection completion boundary and exact cache samples

- Batch 4 CI 46795782921 core initially in progress; UI bootstrap remains failed. No runtime PASS claimed for batch 5.
- Fix idle age: pool tracks active responses, starts idle clock on response body Close, and ignores late completion/error from a replaced transport. Eviction still bounded; it does not cancel in-flight requests. Test-only injected resolver/transport/clock exercises real HTTP/1.1 TLS and SSE body reuse after a simulated long response, fresh mixed DNS denial, response-loss POST not replayed, and stale completion fencing. Production has no injectable resolver via configuration; default off.
- New safe `cache.sample` event for exact bound legacy provider attempts: success, provider input/read counts, explicit comparability, and elapsed duration. Failed/unreported/incomparable samples are excluded from weighted hit; no inference from rounded percentages. Event independent of optional cache-observation sidecar. No prompt or credential values.
- Add offline `scripts/cache_ab_report.py` for two groups of redacted AI Debug exports. Deduplicate trace IDs, discard ambiguous/conflicting/incomplete samples, stratify provider/model/API/effort/context/stream, exclude explicit warmup per session, flag overlapping sessions/trace IDs and truncated windows. Report exact weighted hit, uncached tokens, near-zero, zero-read stable local prefix, connection reuse, errors, median/p95 and sample sizes. No provider request and no raw log export. Manual A/B controls still required.


### Batch 6 — stop moving unchanged archive checkpoints; canonical ledger first

- Baseline `6d6ef8dbd7bcfea8c4b29f551e27e0f0bbc39699`. Batch 5 CI 46796338062 reached server tests and failed the separate UI attachment assertion; core agentchat packages did not fail. UI bootstrap remains an independent integration failure.
- FullHistory now anchors unchanged archived PATCH and archived history metadata immediately after the first retained owner item, instead of moving those notes to the current tail on every ordinary turn. Current archive counts/summaries are regenerated, no stale copy. Unusual history without first owner item uses old pending-safe insertion. Bounded fallback Build and transient lifecycle catalogs retain existing placement and mandatory pair rules. One-time projection shift expected; actual archive events legitimately reset prefix.
- Stateless cached request builder no longer runs independent early UCP projections over History and Next: canonical receipt digest is evaluated by FullHistory before the final combined serializer projection. Stateful behavior unchanged; actual local-limit fallback still compacts history for budget estimation. No canonical writes or changes to native authority. This removes one avoidable source of projection drift and restores canonical ledger matching before summarization.
- Regression source: two API types with archive counts held constant across append, changed counts refresh, no pending pair split, canonical failed receipt summary. CI pending; no live cache improvement claimed.
- Dynamic trusted guidance (owner plan, consent, recovery) remains trusted and current; no stale caching or untrusted-role demotion. A trusted suffix protocol would require gateway compatibility and authority/replay tests. This is not completed yet.
