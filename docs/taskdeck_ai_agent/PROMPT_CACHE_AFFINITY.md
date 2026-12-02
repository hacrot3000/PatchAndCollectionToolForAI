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


### Batch 7 — experimental trusted developer suffix (default OFF)

- Baseline `cce3fdf4576ddf2d49506d63043c4754a3708d10`. Introduce opt-in provider JSON `"cache_trusted_suffix":true` for legacy stateless requests only. CurrentInstructions is emitted once as final wire-only developer message; static instructions, tool schema, canonical history and exact current tool pair remain. Chat Completions uses developer for both static and dynamic instructions in this mode. Canonical HistoryItem validation still rejects developer/system, no new journal role, stateful mode stays inline. Native capability denial remains current. No automatic enabling or assumption that R2D preserves role/ordering.
- On hot switch, bounded context recovery and incomplete-output recovery, fold the suffix back into inline trusted instructions before rebuilding; preserve original ordinary input, never discard current guidance. Item/byte limits fall back to inline without new rejection. Config fingerprints include opt-in. No automatic retry for incompatible role or implicit downgrade to user/assistant.
- Tests authored for stable prior history across plan changes, developer roles, canonical injection rejection, malformed/stateful suffix rejection and inline equivalence. Need integrated CI, actual gateway authorization/ordering probe and real A/B; default OFF. Unified Run Manager not enabled. Static owner consent remains inline and changes immediately. No live cache claim. Historical lifecycle evidence remains transient and current; do not freeze stale admission metadata.


### Batch 8 — gate trusted suffix on recent credential-bound behavioral probes

- Baseline `8e3aaa4ee73bd5b177fba4debd30df701d43eac6`. New optional `trusted_suffix` capability in existing explicitly consented Probe capabilities endpoint/UI. No probe automatically on send. Two independent random synthetic conflict challenges for non-streaming and, when configured, two for streaming. No workspace/source/plan/receipt, no advertised tool, no provider-side store; exact current developer label required. Wrong output or transport failure is inconclusive, not authorization. Provider default OFF unchanged.
- Require owner-scoped capability evidence for exact provider/model fingerprint, same credential digest and proof age <=24 hours before a new legacy stateless request may use the suffix. Missing/expired/rotated proof falls back to trusted inline. Private proof fingerprint/time not exported in probe HTTP response. Existing capability replacement behavior retained (a later subset probe may conservatively clear prior evidence). Current in-flight/pinned retries unchanged; no forced replay. No actual R2D call here.
- Behavioral probe is necessary but not an attestation of upstream developer authority or message ordering; gateway may transform prompts. Do not infer caching benefit from probe PASS. Test source covers explicit consent, two challenges, inline before verification, credential rotation, expiry and wrong label. Integrated CI pending.

- Batch 7 CI 46797956358: all agentchat packages PASS, server failed TestAgentIncompleteRecoveryPreservesCanonicalInputsAndToolPolicy (legacy at-cap fixture omits input) plus existing UI assertion. Fix suffix inline helper to return unchanged when input is absent (no possible suffix); actual measurement still requires input, and malformed present input remains rejected. Add focused regression. Batch 8 CI 46798725858 and follow-up pending.


### Batch 9 — Unified Run Manager affinity and attempt measurement

- Baseline `04b2ec416b08f0b956103793dfcc6442fbe485c8`. Follow-up CI 46798820800: all AgentChat packages PASS; server's only logged failure is independent UI attachment assertion, bootstrap failure remains. Batch 8 trusted suffix admission and output recovery tests reached server suite without reported failures.
- Unified resolver derives advisory opaque affinity only after verifying the pinned owner/project/conversation and execution workspace. Separate namespace from Legacy, stable across run/attempt/snapshot IDs, bound to provider/model version and credential fingerprint. Missing binding leaves existing one-shot behavior. Existing per-run admission checks remain authoritative. All real attempts now use the same hardened affinity/pool selector; connection reuse remains explicit opt-in.
- Apply explicit cache key/lifetime fields to stateless payload only when valid and within existing Unified conservative byte budget. Do not reject an otherwise valid request for optional hints. Existing pinned retry and recovery semantics preserved. No Unified trusted-suffix enablement in this batch.
- Per-attempt Unified safe trace carries exact request metadata, cache sample, routing/connection diagnostics and existing budget/outcome. No raw capture, no secret, no delivery ACK. Keep legacy measurement observer compatibility. A/B script includes Unified traces in a separate pipeline stratum, never combines them with Legacy. No durable prefix baseline for Unified yet.
- Tests authored for affinity stability and isolation, optional budget fallback, exact trace attribution and cache usage. Integrated CI pending, no live provider call. Historical lifecycle catalogs remain current and pending-pair-safe; moving them requires further evidence of equivalent semantics.


### Batch 10 — Unified current advisory suffix and concurrent-safe prefix observation

- Baseline `b7c79b21a7dd49847946aa965d4fec034b1f04b9`. Batch 9 CI 46800798051: all AgentChat packages PASS, server only logged existing unrelated UI attachment assertion; bootstrap still failed.
- Unified prompt builder now separates only current server-generated Collection Progress Advisory into a developer suffix when the exact pinned provider/model configuration and resolver-verified credential fingerprint match fresh opted-in probe evidence. Preserve existing inline layout when disabled/unverified, static capability/consent and immutable snapshot, exact counters, no change to Run Manager admission/drain policy. Advisory explicitly cannot override capability or authorization. If optional suffix exceeds existing wire budget, rebuild inline without dropping guidance.
- Unified transport now compares local wire hashes against the last successful same-scope prefix visible at attempt start. Bounded process-local 32 scopes/30 min, no raw payload or disk storage; separate namespace from Legacy. Failed or late older attempts cannot replace a newer retained success. Emit cache.prefix_quality in exact attempt trace. This is transport evidence, not an execution ACK or upstream cache proof. Restart loses baseline; concurrent overlap may still have several possible upstream cache entries.
- Historical failure catalog audit: current legacy code already selects newest exact run/call observations, bounds to three plus advisory and inserts before pending call; Unified keeps optional untrusted notes outside the mandatory run suffix. Do not elevate these untrusted observations to developer role or freeze current lifecycle state. No unsafe relocation in this batch. Additional optimization needs a compatible distinct untrusted-data tail protocol or evidence that placing notes later preserves model and tool semantics.
- Tests authored for optional suffix wire-budget fallback, baseline scope/expiry/failure/late-completion and explicit zero reads. CI pending. No real provider call or cache-rate claim.


### Batch 11 — bounded SSE tail reuse and offline experiment verification

- Baseline `7783617cf2c1ca8b9078de6e7a4e05acf98faf3d`. Batch 10 CI 46802233937: AgentChat/contextcompact/UCP family PASS; only logged server failure is existing UI attachment assertion and bootstrap remains failed.
- Both SSE adapters previously returned immediately at validated terminal event, potentially before HTTP chunk framing EOF. For explicitly pooled responses only, read at most 4097 additional underlying bytes and allow at most 100 ms using cancellation of the request-specific context (never a shared socket deadline). Do not parse tail as model output; preserve the already validated result and existing terminal semantics. Timeout/size/read error closes instead of forcing reuse. Invalid/incomplete results never drain. No default change, unbounded drain or automatic POST replay. Emit safe cache.stream_tail state. Close request body on preflight rejection per RoundTripper contract.
- A/B offline report now refuses cross-arm trace/session overlap even for discarded samples, bounds numeric fields, tracks known backend-fingerprint transitions per successful session (missing hint breaks comparison), and stream tail states. Never infer sticky routing from absent headers. Four synthetic unittest cases added to existing Python CI job before UI bootstrap (no additional job). Tests authored, pending CI.
- Real R2D measurements remain external. First compare headers vs both with independent fresh sessions and same workload/model/effort/stream/context; only one option differs. Then test connection reuse independently (tail timeout and latency counts). Backend hints are optional provider assertions, not attestation. Require adequate complete samples; 20 per arm is smoke only, not evidence of <1% near-zero. Do not enable all options at once.


### Batch 12 — connection lifetime and configuration invalidation; source-only progress

- Baseline `4e6eab2ff94a65ef39702a2dc777eb0f20783103`. User explicitly separates real R2D validation from source completion; external provider/gateway/A-B acceptance is NOT part of implementation progress. Keep the external evidence queue separate, do not wait for live testing to finish code.
- Batch 11 offline A/B tests: 4 PASS (job 143193883256); independent UI bootstrap still failed. Core CI was still running at inspection.
- Fix pooled SSE body recognition through actual http.Client.Do: http.Client.Timeout wraps response bodies and can hide the pooled concrete type; pooled transport now owns a request-scoped 600s deadline (including DNS), canceled on preflight rejection/error/response close. Existing DNS timeout, pinned TLS, no proxy/redirect, no replay unchanged. Non-pooled client unchanged. Real local TLS test now passes through Client.Do and asserts the terminal helper is reached; not live R2D.
- On successful provider metadata mutation/delete or credential write/delete, flush local connection pools and advance a process-local generation. Exact metadata no-op does not flush; credential mutation invalidates even if subsequent metadata write fails. A pre-mutation constructed client cannot repopulate shared pool; it may finish its already admitted request with fresh DNS/pinned one-shot transport. Old error/close cannot evict newer generation. No active request cancellation, no provider authorization change. Conservative process-wide idle flush avoids retaining reversible endpoint/config bindings; occasional unrelated connection warmup is acceptable.
- Focused generation and HTTP client integration tests authored. CI pending. Remaining implementation: review cache hot-switch/retry and diagnostics consistency, finish safe Historical Evidence Catalog projection where semantics can be preserved, close source-only checklist; actual R2D hit rates and affinity/retention support stay external.


### Batch 13 — hot-switch trusted guidance fence and final catalog boundary audit

- Baseline `185f959c31eb135e38184164db3f109c739d8b38`. Batch 11 core CI logged only the existing UI attachment assertion; offline A/B 4 PASS. Batch 12 CI not complete at inspection.
- Hot-switch used to inline the old developer suffix into the prior base, then UCE builder could discard that base while normalizing incompatible legacy policy. Extract and validate the old suffix before folding; keep it plus selection guidance in CurrentInstructions until after normalization, use standard inline layout for the new target. Preserve the original ordinary wire input. Append refreshed current automation/plan guidance so older permission hints cannot override current consent; existing native admission and pinned request gates remain authoritative. No automatic provider-side role adoption.
- Share parsed-envelope suffix validation with payload measurement; do not marshal a second full body merely to validate diagnostics. Actual recovery still validates and inlines.
- Historical Evidence Catalog: selected bounded latest exact lifecycle observations already occupy the latest safe position before the mandatory pending call/output. Added a regression proving a changed lifecycle observation cannot move to the stable prefix, freeze a stale disposition, or split the current receipt in either API. Do not force a new untrusted-data-tail protocol solely to improve cache hit; that would require a new provider semantic contract and could change mandatory receipt ordering. This is the supported source design boundary, not a live provider test dependency.
- Source progress excludes live validation. Remaining: integrated CI for 12/13, final diagnostics/epoch audit, documentation/checklist and source regression cleanup. R2D hit rate, backend stickiness, provider cache key/lifetime compatibility and actual A/B measurements are external acceptance only.


### Batch 14 — final source audit: serialized stable-prefix epochs

- Baseline `e2522f2758d976a20be83cb2b394f3650595feec`. Batch 12 core CI 46803376491: all AgentChat packages PASS; only logged server failure was pre-existing UI attachment assertion. Batch 13 core CI 46804077953: only logged server failure was the same assertion. Independent UI bootstrap remains red; full repository CI is not claimed green.
- Fixed diagnostic epoch scope hashing pre-serialization budget instructions (including mutable developer suffix). Scope now excludes this redundant budget text and binds actual wire instructions/tools. Full budget text still used for all compaction calculations. Actual validated final developer suffix remains in request and per-attempt whole-wire prefix comparison; prefix-only epoch omits just that final item, in separate versioned layout namespace, with explicit stable_prefix_identical/stable_prefix_append_only reasons. Inline/static authority changes still reset epoch. Metadata cannot authorize replay. Regression source covers both APIs, latest objective, layout/static changes and no replay. Integrated CI pending.

## Source delivery checklist (excludes live R2D validation)

Implementation scope is the TaskDeck side of the cache recovery plan. All following source workstreams have an implementation or a documented conservative design boundary; automated verification of the final revision is tracked separately. This is not a claim of zero remaining bugs or of measured cache improvement.

- [x] Stable combined History+Next projection (UCE/UCC/UCP), historical pack and archive anchor, exact canonical failed receipt matching.
- [x] Historical Evidence Catalog: bounded latest observations, no stale lifecycle, latest pending-safe position, no promotion to developer. Preserve current mandatory call/output.
- [x] Exact wire metadata epoch, last-success prefix quality and comparable cache usage; distinguish stable-prefix epoch from full payload identity.
- [x] Legacy and Unified affinity headers/body key, explicit retention fields, owner/project/credential isolation, provider version binding.
- [x] Opt-in verified trusted suffix with recent credential-bound probe; inline fallback; hot-switch/recovery retain guidance and current native consent.
- [x] Opt-in HTTP/1 connection reuse, per-attempt fresh DNS, pinned TLS, no redirects/proxy/automatic POST replay, bounded SSE tail, configuration/credential invalidation.
- [x] Separate Unified attempt traces and bounded concurrent success baseline.
- [x] Redacted offline A/B tool, exact sample handling, arm isolation, backend/tail diagnostics, synthetic tests in existing CI.
- [x] Source audit, regression fixtures and operational handoff; no live test required to mark implementation delivered.

### Configuration and rollback reference

Default existing behavior is preserved: custom HTTPS gateway session headers; official API affinity off; no extra body key, retention, pooled transport or developer suffix unless explicitly selected. Provider settings are ordinary provider JSON in the existing UI. Do not include secrets in exported debug.

| Setting | Supported values / gate | Rollback |
| --- | --- | --- |
| cache_affinity | headers, prompt_cache_key, both, off; default per endpoint | headers for a custom gateway or off |
| cache_session_header | X-Session-Id, X-Session-Affinity, session_id, x-opencode-session; omit for default headers | remove field |
| prompt_cache_retention | in_memory or 24h; explicit provider support | remove field |
| prompt_cache_ttl | 30m or 12h; Responses-compatible only, mutually exclusive with retention | remove field |
| cache_connection_reuse | true; opt-in bound HTTP/1 transport | false or remove |
| cache_trusted_suffix | true plus fresh successful consented probe, exact config/model/credential | false or remove; inline trusted policy |

Change one setting at a time. Existing immutable sending attempts are not retroactively rewritten. Legacy explicit selection can adopt a new binding for next eligible retry/turn; Unified pinned runs retain their immutable config. Idle pool invalidation does not cancel current requests. Never enable unsupported gateway fields on the assumption that a probe guarantees provider caching.

Offline verification: `python -m unittest discover -s scripts -p test_cache_ab_report.py`; compare independent redacted exports with `python scripts/cache_ab_report.py --a baseline.json --b experiment.json --warmup 1`. Source tests use Go fixtures and local TLS, not R2D. Report observed sample windows and missing/truncated data separately.

### External acceptance queue — excluded from source progress

R2D gateway forwarding/stickiness, supported cache body fields/lifetime, role serialization, actual token hit/near-zero rates and A/B latency/cost remain NOT_MEASURED. User will supply live reports later. Target 85–95% weighted hit and <1% near-zero remains a goal conditional on provider support; no guarantee. Keep experiments opt-in pending evidence. Existing unrelated UI bootstrap/attachment regression remains visible, not silently waived.


### Incident fix — 2026-12-02, canonical UCE rejection feedback admission

- User report: long HP 64 Legacy conversation stopped at malformed `taskdeck_edit`, status tool_rejected, no package queued. Redacted report retains 86 repeated AUTO_FEEDBACK_BLOCKED events, same call, every ~3s. Provider run completed before failure; no subsequent feedback egress in retained trace.
- Root cause: agentDeliverToolResult overwrote the canonical rejection record with agentUCEProviderFeedback's compact s/r/a/q/x JSON. validateSession requires full status/reason_code/no-execution fields for rejected non-Patch calls; once-only Save rejects the mutated record. Consecutive denial repair guard also expects full canonical format. The existing serializer already projects UCE call/output pairs compactly for stateless provider requests.
- Preserve rejected receipts byte-exact in ToolCallRecord and History; compact only at serialization (stateful delta/no edit tool may send full rejection). Do not weaken validation or execute malformed commands. Already stranded unattempted rejection remains eligible via existing manual/automatic feedback after update; no journal migration or native re-execution needed for this case.
- Safe persistence failure classification now includes bounded code/payload size, no raw error, paths or request body. Auto feedback backs off on unchanged local once-only persistence failures (10/20/40/80 seconds, bounded process-local 256 scopes; changed revision/call bypasses; manual attempt bypasses). Never turn off grants, never retry ambiguous egress.
- Added actual Legacy manual+auto rejection delivery regression asserting canonical full receipt before SENDING, compact wire denial and exactly-once acknowledgement; added deterministic local backoff test. Live installed-daemon recovery remains unverified.


### Consolidated FINAL-01–05 closure checkpoint (2026-12-02)
Baseline `832ab4092e6541f54536b85e75fe5ce1de5e5c27`; shared queue is HANDOFF 24 §18. Correct stale static attachment assertion (copy-on-switch/async-target/ACK checks), use recursive DOM text for badge/span-rendered live status in FakeElement, restore pending-send banner when starting from a prior failed/cancelled turn without new terminal evidence. Existing draft switching, admission and exact ACK tests retained. Raw unsent browser attachments remain memory-only by existing privacy boundary; admitted attachments are durable conversation evidence. No new browser storage of private source text. CI 46807478436 (job 143209026909) passed AgentChat packages and prior focused server gate; failed at old UI assertion, bootstrap job 143209027346 and DB focused job 143209026827 failed at stale textContent assertion. MariaDB job 143209027082 PASS. Existing OMP paired fixture run 46591559588 PASS reused. All 29 pinned source blob SHAs and MIT root match upstream; 10 primary local paths rechecked, 19 reference-only dispositions recorded. Add matched three-action exact-source report wire corpus in both APIs at 1/24 replay pairs, existing 23-path/5-action and executable 3-edit/13-guard corpus retained. Final integrated existing core workflow adds tokenizer corpus, build, AI Pack and SHA256SUMS gates; no provider contact. No pass claims for unexecuted new tests. FINAL-01/02/03/04/05 remain open until corresponding evidence is inspected; LIVE-01/02 excluded from technical workload. No architecture expansion, no upstream pin advancement, no aggressive token dialect. Final provider multi-action/constrained edit smoke and remaining provenance/packaging/CI disposition still pending.
