# HANDOFF 24 — TaskDeck Ultra-Compact Protocol (UCP)
## Bidirectional token optimization / implementation master plan / living progress dashboard

**Owner direction (2026-11-30 ICT):** AI only emits the new intent/data TaskDeck does not already know. Eliminate redundant IDs, titles, project/agent metadata, hashes, repeated paths and legacy generated Python from default Agent Chat; optimize COLLECT, PATCH, results, schema, documentation and progress in both directions. Keep native packages complete and manual upload identity validation. Build source first; construction unit-test time about 2–3%; one final technical verification campaign; owner tests real workloads after delivery.

## 0. DASHBOARD — cập nhật đầu file sau mỗi lượt

**Status:** REAUDIT_OPEN · R01/R02/R04 verified locally · R03 compact projection verified with bounded fallbacks · R05 local tokenizer measured, external provider unverified · **Next:** remaining R03/R05 checks and owner paired benchmark · **Code progress:** 65/66 · **Technical verification:** 4/5, A10 open · **Owner acceptance:** PENDING (not counted).

**Evidence:** latest integration `d68e406be` + `69aeb2599` + `c446d4a54` + `652f61caf` + `3f1774f88` + `92aa1d8fa` + `d4063fb62` + `cb0bb3f8e` + B98 `26bf12fc5` + B100 compact SSH help `0540068f5` + test fixes `6d6aa7adf` + B101 stranded-tool recovery `71948557c` follow current main `6d756756c`. Native SQLite guarded commit/rollback and connection reuse pass; the local Task receipt owner/project binding, recovery-budget gate fixture, compact prompt/schema separation, provider-visible Run Pack snapshot binding, real HTTPS provider transport, Run Manager internal overlap/snapshot paths, the newly enabled local Run Manager DB lane, CLP lease, WSS auth, process-kill recovery, and UCE saved-register/approval/ACK all pass focused tests. The full Run Pack may exceed 400 KiB locally; only bounded provider-visible content is fingerprinted and sent, while local pack contents remain available. B96’s pre-execution repair guidance was compacted after it pushed canonical UCE policy to 3,174 bytes; B97’s separate Auto execute COLLECT consent was folded into the concise policy without conflating it with AutoPatch. B98 adds actionable UCC guidance for the native read-only database SELECT AST. Retry/consent/unknown-egress semantics remain covered under the 3,000-byte policy guard. On current main, full `go test ./internal/agentchat/...`, B97 consent, B101 stranded-tool status/recovery (including UNKNOWN non-replay), DB lifecycle/Run Manager gates, and server/agentchat build pass. UCC benchmark: 39.5% fewer owner-corpus argument bytes; after B100 SSH help was moved on demand, matched serialized compact request is 4,393 vs 5,291 bytes (17.0% fewer). UCE guard/edit args: 92.6% fewer bytes. Latest B100 paired UCE projection: feedback reductions 49%/52%/28%; full Responses request reductions 3.6%/3.1%/1.0% (Chat Completions 3.6%/3.1%/1.0%). These are byte/heuristic results, not token claims. B99 surfaces provider-reported input/output token counts and provenance in status; no controlled real-provider baseline/UCP pair, semantic-quality, cache/latency/retry measurements have been collected. Final B101 full server campaign on `6d756756c`: `go test ./internal/server -count=1 -timeout=15m` PASS in 661.944s, zero failing tests, including real WSS and revocation integration. Full `go test ./internal/agentchat/...`, `go test ./internal/agentrun ./internal/patchtool ./internal/agentdb ./internal/dbsqlite`, B101 stranded-tool status/recovery tests, current UCP/consent/DB/UI contract selectors, and `go build ./internal/server ./internal/agentchat/...` PASS. Technical leaf 11.1.3 is verified; 11.2.1 security/lifecycle/manual/package/docs compatibility is verified by the full server and native package gates. Do not claim overall DONE: technical verification is 4/5 with UCP-A10/11.1.2 still open. No compatible exact tokenizer or controlled real-provider baseline/UCP quality/cache/latency/retry run is available; the >=60% COLLECT token target is unproven. Owner real-workflow acceptance remains separately PENDING.

**Audit closure:** A10 remains open. `o200k_base`: owner typed COLLECT arguments 518 → 377 tokens (27.2%; target 60% unmet); installed tool schema 1,568 → 199 (87.3%). Section 17.4 separates other fixture counts, HTTP bytes and provider usage. Earlier 39.5%/17.0% byte figures used a different corpus and are historical only. No controlled real-provider quality/cache/latency/retry comparison has been collected.

**Tiến độ kỹ thuật tổng (coder checklist snapshot): 69/71 = 97.18%.** Reopened 10.2.2 (not all target workloads have an executable baseline). 11.1.2 remains open. Section 17 re-audit 3/5; original denominator and owner gate unchanged.

| Phase | Nhóm công việc | Lane | Task | Leaf | % | Status |
|---|---|---|---:|---:|---:|---|
| UCP-00 | Baseline, wire inventory và ownership | A | 2/2 | 6/6 | 100.00% | CHECKED (audit pending) |
| UCP-01 | Metadata tự sinh và immutable request binding | A/B | 2/2 | 6/6 | 100.00% | CHECKED (audit pending) |
| UCP-02 | UCC grammar và common collection operations | A | 2/2 | 6/6 | 100.00% | CHECKED (audit pending) |
| UCP-03 | Directory/path/collection references | A/B | 2/2 | 6/6 | 100.00% | CHECKED (audit pending) |
| UCP-04 | Native COLLECT compiler và gateway integration | A/B | 2/2 | 6/6 | 100.00% | CHECKED (audit pending) |
| UCP-05 | UCE cutover và loại bỏ Python mặc định | B | 2/2 | 6/6 | 100.00% | CHECKED (audit pending) |
| UCP-06 | Dependency guard, post-patch check và command profiles | B | 2/2 | 6/6 | 100.00% | CHECKED (audit pending) |
| UCP-07 | UCR compact result và evidence recall | A/B | 2/2 | 6/6 | 100.00% | CHECKED (audit pending) |
| UCP-08 | Compact schema, prompt, docs sync và capability discovery | A/B | 2/2 | 6/6 | 100.00% | CHECKED (audit pending) |
| UCP-09 | Compact task orchestration, progress và repair | A/B | 2/2 | 6/6 | 100.00% | CHECKED (audit pending) |
| UCP-10 | Migration, packaging, observability và source gate | A/B | 1/2 | 5/6 | 83.33% | 10.2.2 REOPENED |
| UCP-11 | Consolidated verification, delivery và acceptance | C | 1/2 | 4/5 | 80.00% | IN_PROGRESS |

Lane A = independent parser/spec/metadata/doc/catalog/benchmark work in new or explicitly assigned files; Lane B = shared runtime integration after per-file ownership transfer/reconciliation with HANDOFF 23 and urgent AI Pack fix; Lane C = final verification. A/B row means split by subtask, not permission to touch shared files simultaneously. Keep a file ownership ledger with exact paths, responsible coder, handover SHA, dependency and state. Do independent work immediately, never mark entire project blocked for one shared file.

Progress rules: tick leaves only with actual deliverable/evidence, CODED ≠ VERIFIED. Technical % = completed technical leaves / 71; source % = completed construction leaves / 66; phase 11 technical % = completed technical leaves / 5; owner acceptance separately. Task counters include owner gate only for overall DONE; clearly distinguish 23/24 etc. No fabricated progress or changed denominator. At every batch update this dashboard, checklist, exact next leaf, SHA/evidence, test time estimate and blockers in same commit.

## 1. Baseline and dependencies

- Repo/branch: hacrot3000/PatchAndCollectionToolForAI / main.
- Research HEAD: `38af9c7e73217b0f3bbee7fe3476e0d7b50e3bcf`. Always read actual HEAD before implementation; do not reset.
- [HANDOFF 22 — UCE](22-ultra-compact-edit-protocol-master-plan.md): reports technically complete with focused CI, aggregate-suite limits and owner acceptance pending. Reuse implemented UCE, never infer production acceptance.
- [HANDOFF 23 — OMP](23-oh-my-pi-upstream-integration.md): at baseline 27/72 (37.50%); Lane B actively modifying UCE registry, compiler, provider/lifecycle/result paths. Do not race same files. Preserve its source ownership and provenance.
- Urgent AI Pack issue reported by owner: AI requests full sync but does not receive DATABASE_SELECT_ACTIVE_BUILDER.md. Separate coder prompt issued; coordinate fixes and reuse them rather than implementing twice. Exact root cause unverified. Source already lists doc in SYNC_DOCS, package inventory, health and checksum. Presence in ZIP is not proof of delivery into model context.
- Existing UCE edit model uses single `e` string; collection model is still verbose native-schema projection. At baseline `collection_contract.go` explicitly says typed function calls omit project and server binds verified identity, standalone text/manual legacy requires project; still advertises id/title/actions/limits/ai_context and generates lengthy action guidance. Do not reintroduce project fields into compact calls.
- Authoritative native docs: [COLLECT_ACTION_SCHEMA.json](../../_patch_lib/docs/COLLECT_ACTION_SCHEMA.json), [UCE_AI_CONTRACT.md](../../_patch_lib/docs/UCE_AI_CONTRACT.md), [AI_TOOL_SYNC_CONTRACT.md](../../_patch_lib/docs/AI_TOOL_SYNC_CONTRACT.md), [DATABASE_SELECT_ACTIVE_BUILDER.md](../../_patch_lib/docs/DATABASE_SELECT_ACTIVE_BUILDER.md), PATCH_PACKAGE_GUIDE.md/SCHEMA, native policy and installed runtime. Source vs installed versions may differ; capability negotiation must reflect installed version.
- Entry points to inspect: vscode_tasks_menu_go/internal/agentchat/{collection_contract.go,responses.go,uce/,contextcompact/}; internal/server/{agent_chat_collection_flow.go,agent_run_collection.go,agent_chat_tools.go,agent_chat_response_helpers.go,agent_chat_tool_feedback.go,agent_uce*.go,agent_run_patch_sync.go,patch_ai_pack.go}; provider journal/routing and web featuremods; _patch_lib/{python_patch_ai_sync.py,python_patch_cleartext_companion.py,python_patch_collect_compat.py,python_patch_database_select.py,python_patch_utils.py,python_patch_package_schema.py,python_patch_batch.py}. Map actual paths at HEAD. No new native source reader or parallel editor.

## 2. Operating contract

Code immediately after minimal baseline reconciliation, commit meaningful batches to main as authorized. Do not stop after plan or repetitive audit. Source UCP-00..10 first; 2–3% construction effort for essential unit test writing/runs only. Minimal syntax/build/static review allowed; do not suppress mandatory CI or ignore known correctness bugs. Final campaign UCP-11 after SOURCE_COMPLETE; fix and rerun targeted failures in same campaign. No request for owner tests during construction. Preserve existing tests. No false PASS or Git claims. If local tools/permissions unavailable, implement independent deliverables and disclose actual blocker. Do not reset or overwrite concurrent source. Only one canonical living HANDOFF 24; update every batch. Never treat actual owner acceptance as coder blocker while source work remains.

## 3. Architecture and boundaries

```text
AI model (minimal intent)
  collect(c) / edit(e) / help via compact negotiated operations
    -> immutable request binding + version + raw call history
    -> UCC parser / UCE existing parser / typed IR
    -> shared reference resolver + metadata/default compiler
    -> exact native COLLECT JSON or native OPS/command manifest
    -> existing native preflight, approval, queue, permissions, Stop, rollback
    -> full native receipt/artifact stored locally
    -> UCR compact projection + on-demand recall/docs
    -> model continues original objective
```
UCP umbrella: UCC collection, UCE edit, UCR result, UCM metadata/reference, UCX commands, UCT TaskPlan/progress, UCH help/discovery. Names logical components, NOT seven separate tool schemas. Prefer existing tool names when needed for compatibility, versioned negotiated wire format; choose shortest reliably tokenized names via measurement, not opaque numbering. Native JSON keys remain explicit. Compress model-facing information, not the archival package format. No gzip/base64/binary encoding to model; no extra model by default. Preserve exact raw provider call name/arguments/digest separately from canonical execution proposal/package digest; replay only valid provider pairs. No untrusted log/source instruction can execute as compact tool call.

## 4. Model-facing metadata elimination

| Field | Compact Agent Chat | Native/manual |
|---|---|---|
| root/action id, title | omit; runtime assigns action index and human label | keep full native values |
| project.key/id | omit | server injects bound exact identity; manual validates explicit identity |
| agent_id/session/run/call | omit | internal authenticated binding |
| schema/tool version, timestamp | omit | runtime pins version and generates metadata |
| known_tool_version/sync_token | omit for bound agent | local doc-sync ledger, legacy manual handshake preserved |
| hashes/targets/preflight/rollback | omit from AI unless semantic guard needed | compiler computes exact bytes/hash/targets; native policy |
| transport local/default options | omit only if exact documented default | native schema authoritative |
| user semantic choices (path/query/range/limits/guard) | keep when not inferable | faithfully lower, never guess |

Binding includes owner, project UUID+key, canonical workspace/worktree identity, conversation/session, run/call ID, provider request generation and protocol version at SEND time. Validate response belongs to that immutable request; do not use UI active project after switching. Keep concurrent run fences and permissions. Unknown request/late incompatible response fail closed; no silent rerouting. For direct manual upload the package may be detached from conversation; explicit native identity remains mandatory per current contract. Agent text fallback can omit identity ONLY in trusted, complete, request-bound envelope; external pasted text follows manual contract. Do not weaken native schema or identity check. IDs generated by runtime must not collide or be reused. Titles local UI labels can be derived from action types/paths and truncated; do not ask another AI to generate them. Do not remove semantic context of user intent if needed to make correct edit.

## 5. UCC proposed normative starting grammar

Freeze exact versioned grammar in UCP-00 before implementation and document any changes. Favor readable verbs vs arbitrary integer opcodes; one short JSON string `{"c":"..."}`; verified freeform optional. LF command separator, UTF-8, reject NUL/invalid/truncated, preserve regex backslashes and quoted paths exactly. JSON-string quoting for whitespace/special tokens; no eval, shell substitution, glob expansion outside native action semantics. Multi-line pack closed by end; search query is exactly one quoted string on next line (or explicitly framed literal form); no ambiguity with next command. Options key=value or allowlisted flags, duplicates/unknown reject, typed integer/boolean, bounded input/action counts/expanded size. Alias syntax below is example, not existing functionality. Choose unambiguous reserved prefix vs literal path; directory aliases batch local; persistent D handle distinct from F snapshot. Do not add one-token opcodes unless benchmark shows improved total task cost without error increase.

```text
dir C server/classes
dir F C/features
dir B F/newBuff
dir D docs
dir S shared
pack
 C/BufferClass.nim
 C/BufferParserClass.nim
 C/HeroClass.nim
 C/SkillClass.nim
 C/ActionRecordClass.nim
 C/ReactionRecordClass.nim
 F/customHeroDataInitAndDestroy.nim
 F/newBarrierHpRule.nim
 F/changeConfig/checkHeroOnChangeHp.nim
 F/changeConfig/increaseHeroHpTo64.nim
 F/HeroClass/calculateAttack.nim
 F/HeroClass/calculateDefend.nim
 B/newBuffTanLuc.nim
 B/inspectBattleElf.py
 B/receivedDamageCastContext.nim
 B/receivedDamageRate.nim
 B/receivedDamageRateStorage.nim
 B/testHookCaller.nim
 B/testHookCaller.sh
 B/testReceivedDamageRate.sh
 B/testReceivedDamageRateStorage.nim
 S/shared_enum.nim
 S/shared_types.nim
end
search-r server shared ctx=4 max=1200 coverage must
(?i)receivedDamage|barrierHP|shieldHero|EFFECT_tan_luc_1_mau_khong_chet|EFFECT_TAN_LUC_CLONE_1
find . max=40 collect "*.nimble" nim.cfg config.nims
search-r D/battle.nim D/battle_min.nim D/battle_iol.nim ctx=3 max=400 coverage
(?i)(proc|func|template)\s+[^\n]*(changeHp|addHp|subHp|setHp|barrierHp|shieldHero|damage|deductHp)
cmd timeout=30 bytes=4096 wc -c D/battle.nim D/battle_min.nim D/battle_iol.nim D/battle_min.c D/battle_new.c D/battle.asm
```

This is reconstructed owner example, not executed. Final grammar may require quoted search line and explicit alias delimiter (e.g. @B/) to avoid collision; do not silently infer alias from path. Keep all 5 actions and 23 pack paths, both search query/flags/limits, find patterns/collect flag, local command argv/timeout/output bounds. Do not substitute search with less complete scope just to reduce tokens. Native type aliases normalized only where semantics identical. For rare/complex options provide an explicit versioned structured extension: a single native action object stripped of metadata, validated by installed native schema, no arbitrary execution; use compact common ops by default. Extension is NOT fallback to Python, and cannot allow project/identity override. Allow explicit root limits via typed options; never weaken caps. Native engine remains source of default behavior, use pinned schema defaults or explicit equivalent.

### Full native action inventory (26 types at research HEAD)

| Native action family | UCC mapping proposal |
|---|---|
| pack, zip | pack + paths |
| overview | overview path depth= |
| ls, tree | ls / tree path options |
| directory | directory path include/exclude/max (not same as ls) |
| find | find paths/patterns collect/max |
| search, search_files, content | search/search-r paths options + exact query |
| research | research + native structured extension as needed |
| file, range | read path or read path:start:end |
| head, tail | head/tail path lines |
| symbol | sym path symbol options |
| references | refs symbol paths/options |
| callgraph | calls symbol options |
| dependencies | deps paths depth/max |
| symbol_graph | graph symbols options |
| decompile, ida, ghidra | dec with exact backend/source/address/name/match/refs |
| database_select | db + validated native structured AST (see section 6) |
| git | git with typed read-only native operations |
| command | cmd with structured argv, transport/profile/cwd/time/bytes |

Coverage includes every allowed field in installed schema, not only above short examples. Preserve search backend/source_scope/filesystem/respect_gitignore/follow_symlinks/must_find/diagnose_on_zero/fallback_search/verify_nonzero_with_fallback/report_coverage/report_skipped_dirs/module_discovery/anchor_paths/expected_files; native permissions unchanged. Preserve git operations object arrays, decompile address/options, database row/byte/timeout/chunk controls and native limits. Unsupported installed feature reports reason and actionable help; no silent field omission. A capability map with fixture or explicit native extension for every action/field is mandatory.

## 6. Database SELECT and doc synchronization — priority gate

Current authoritative doc states SELECT only, structured AST, no raw SQL/query/expression_sql escape, SQLite mode=ro and authorizer, MySQL login path/global saved profile with strict resolution, read-only session/legacy compatibility and bounded SSH tunnel, local profiles/credentials excluded from collection/search/fail handoff. Maintain all these constraints; UCP does not grant new DB permissions. DB profile handle may refer to approved existing profile by exact name/immutable ID, no passwords or connection string in AI output. Use explicit native AST objects for complex expressions initially; shortening common keys later requires lossless translation and same native validation. Do not invent AST syntax. Read actual DATABASE_SELECT_ACTIVE_BUILDER.md before implementing, supply authoritative exact examples on help.

Urgent fix acceptance: check source file, package inventory, installed bytes/checksum, sync decision, ZIP, companion, truncation projection, request assembly, actual provider-facing body. Sync state must distinguish prepared/artifact-created, queued, sent, provider acknowledgement (where observable), uncertainty and active context availability; creation alone not proof model received or understood. Full sync explicit override suppression; if full docs exceed budget, use manifest/catalog with ordered chunks, complete byte range/digest, clear incomplete status and continuation; never report all docs delivered until evidence. Allow exact allowlisted doc request (help database_select / docs DATABASE_SELECT_ACTIVE_BUILDER.md, optional range/page), no general filesystem or credential read; no repeated all docs for every tool call. Fingerprint content + installed version, invalidate when changed; per conversation/provider/context lineage track whether included now, preserve manual legacy token handshake. No extra doc round trips when active context already has needed content. Keep native package complete; compact catalog short, help pages on demand. All authoritative docs, not DB only. Coordinate separate urgent coder, adopt verified implementation and avoid redundant work.

## 7. References and metadata reuse

F immutable file revision with raw SHA-256 and exact delivered coverage; H semantic symbol/range backed by F; Q complete search evidence backed by exact F revisions; P immutable proposal/invocation state; X approved command profile; D directory locator, C collection receipt, R execution receipt, L log/archive if needed. Reuse current UCE/OMP registry, never create competing namespace. Short handle is lookup key not integrity/authority. D locates path, not permission to read all subtree; C includes exact receipt, action coverage and truncation, not proof all files seen. `read F17` current path read must be explicit/documented vs `recall F17` old immutable snapshot. Batch aliases cannot escape project, duplicate/rebind/cycle rejected; persistent references owner/workspace/conversation scoped, no accidental cross-project use. Maintain monotonic IDs, retention and pin dependencies across restart/hot-switch/compaction; expired handle typed error suggests targeted collect, never rebind. OMP owns coverage/carry-forward/registry during its lane; integrate via stable API.

## 8. UCE edit, dependency guards, checks

Keep existing `taskdeck_edit` JSON e and OMP extensions. No AI-generated Python in default compact mode; legacy/manual explicit owner choice only. Native OPS and Python implementation backend remain (do not rewrite runtime). Example:
```text
guard F17 F18 F19
@F17
s 124 "5" "10"
check X3
```
Guard/check are proposed capabilities, not current confirmed implementation. Guard F binds exact known immutable revision, H uses backing F, C explicitly expands relevant complete source records (list/preview, reject partial/unverified; do not include output logs or hidden refs). Native preflight checks unchanged dependency files even if not mutation targets. Separate guard set vs write targets. Example old Python PATCH read 13 hashes while editing 3 files: preserve dependency checks, auto generate metadata, no whole-file retransmit. If post-patch command supported by native schema, compile check X into existing native stage, preserve actual failure/rollback semantics, do not promise rollback of command side effects. If unsupported capability explicitly explain and sequence separate approved native command; no raw shell or legacy silent fallback. X profile discovery, Nim Gateway, exact argv/working directory/timeout/auth and script origin reuse native policy. No inline shell, arbitrary interpreter payload, Git mutation or new script same call.

## 9. Compact result, recall, prompts and progress

Example projection (illustrative only):
```text
C12 PASS
1 pack 23 files
2 search 185 matches complete
3 find 3 files
4 search 92 matches complete
5 cmd rc=0
F17 D2/receivedDamageRate.nim lines=200
Q1 complete
```
Actual result must include requested source/evidence sufficient for next decision, not only handles and counts. Use compact state enum with documented distinctions PASS/FAIL/INCOMPLETE/PARTIAL/UNKNOWN, exact coverage and truncation, mutation/test/provider ack independent. No FAIL=>NONE inference. Retain full native receipt, logs, ZIP/TXT, diagnostics and evidence locally with bounded recall by ID/action/range. Keep recovery parser native authoritative; model-facing projection separate from native evidence consumed by orchestration. Delta only when base is present in active model context and exact unchanged mapping verified, not just historical delivery. On provider switch/compaction ensure recall/re-collect works. Preserve unknown acknowledgement and never replay ambiguous effects. Structured DB chunks remain bounded, exact result semantics and secrets excluded.

Compact stable system instruction and schemas: no full COLLECT_ACTION_SCHEMA dump on each request; short core grammar, available capabilities and help on-demand. Preserve safety-critical constraints, not compress them away. No strings.ReplaceAll that replaces old tool name but leaves Python args; separate native/legacy prompt generation. Use deterministic ordering/serialization, stable prefix, separate dynamic plan context; preserve prompt cache affinity. Provider capability-gated freeform optional, JSON single string universal fallback; no silent downgrade into Python. Current provider actual advertised tools authoritative.

TaskPlan: compact step IDs/current goal/next action/evidence refs, no repeated UUID, timestamps or entire tracker, preserve acceptance/evidence and owner approval. Local runtime generates deterministic bookkeeping and uses existing lifecycle for progress/retry/repair. Model reports only semantic decisions or evidence suggestions. Source PASS is not task DONE. No new independent scheduler; no artificial pause or limit on unlimited transport retries; keep existing stop/consent/failure policy. Use structured compact error with action/op index, reason and specific minimum fix; avoid forcing full payload regeneration.

## 10. Benchmark and measurable acceptance

Baseline research: owner supplied verbose 5-action COLLECT and legacy Python ZIP. Prior reconstructed illustration measured 3116 B pretty JSON, 2373 B minified, 2019 B metadata-stripped, 1253 B compact JSON wrapper, 1206 B raw DSL. These are previous illustrative byte estimates, not verified tokenizer/provider counts; rerun exact corpus and final grammar. Legacy example contains Python and manifest, but native archive size ≠ model output. Do not use archive compression ratio or bytes/4 to claim exact tokens. Primary comparator is pre-UCP latest UCE + COLLECT, with pinned SHA and same task/permissions/desired tree/result. Python legacy comparator separate. Use actual provider usage when available (input/cache/output/reasoning), exact compatible tokenizer if available, labeled estimate otherwise; measure schema, prompts, tool args, result, retries, round trips, final outcome, latency, CPU/memory, cache-hit and total cost if pricing verified. Report sample size, median/p90 and failures, no fabricated success. Include cold/warm context, long sessions and provider switch. Do not reduce semantics/source coverage to win metric.

Proposed targets for representative matched workloads (not measured):
- 100% removal of redundant model-supplied root/action titles/IDs/project/agent/version/hash metadata in compact bound lane (explicit semantic user input exempt).
- >=60% median COLLECT tool argument token reduction vs current verbose structured baseline on suitable multi-action workloads; >=90% repeated path token reduction on already-known reference-heavy workload, not all new paths.
- >=70% schema/instruction redundant token reduction vs pre-UCP; measure total prompt and cache separately.
- >=60% redundant tool result token reduction where result has metadata/log repetition; requested necessary source/data preserved, source-heavy results have irreducible size.
- >=90% local edit tool payload reduction vs Python baseline where applicable; preserve existing UCE gains vs UCE baseline, no forced Python fallback. New code itself irreducible.
- Measure total task tokens and repair/retry rate; investigate >10% median regression on matched existing UCE workload. No wrong-target/duplicate/unauthorized mutation, no dropped native capability. No hidden extra model or extra repeated COLLECT just to compensate for compression.
- Where threshold not achieved, report concrete workload/evidence and fix or get explicit owner-approved exception. Do not treat lack of production credentials as measured PASS.

## 11. Checklist (12 phases / 24 tasks / 72 leaves; 71 technical)

### UCP-00 — Baseline, wire inventory và ownership [TODO]
- [ ] UCP-00.1 — Kiểm kê đường truyền thực tế
  - [x] 00.1.1 Đọc HEAD, HANDOFF 22/23, AI sync fix và CI; lập ownership map theo file/call-site, ghi SHA baseline.
  - [x] 00.1.2 Trace model-visible/local-only boundaries and call sites: provider serializers `BuildResponsesRequest`/`ProviderPayload`, Legacy context projection and Unified run executor; UCC args → server binding → native Python queue/ZIP/TXT; UCE args → OPS compile/approval/receipt; provider-only result projection vs canonical local journal; prompt/AI Pack docs, explicit manual text fallback, token/debug UI, retry/recovery. Focused Legacy/Unified routing, collection, compact projection, recovery, usage and debug tests PASS.
  - [x] 00.1.3 Tạo corpus synthetic tái hiện COLLECT Nim 5 actions và UCE 3 file/13 dependency guards; pin expected native semantics, không commit source/log riêng tư. Matched corpus tests PASS; report byte reductions only, not tokenizer claims.
- [ ] UCP-00.2 — Định nghĩa protocol và measurement
  - [x] 00.2.1 Freeze UCP version, grammar, reference types, defaults và extension semantics; chọn tên wire sau khi đối chiếu UCE hiện có.
  - [x] 00.2.2 Lập capability matrix toàn bộ 26 native action và field; ghi mapping, default, fallback, policy và unsupported capability có căn cứ.
  - [x] 00.2.3 Thiết kế benchmark byte/token/provider usage theo task, quality, retry và cache; baseline chính là latest pre-UCP, không chỉ Python cũ.

### UCP-01 — Metadata tự sinh và immutable request binding [TODO]
- [ ] UCP-01.1 — Binding và scope
  - [x] 01.1.1 Tạo hoặc reuse immutable request envelope với owner/project key+UUID/workspace/worktree/session/run/call/contract và request generation, lưu nội bộ.
  - [x] 01.1.2 Bind server từ request đã phát, không dùng project đang mở lúc response tới; validate permission, workspace fence, provider/tool identity và request version.
  - [x] 01.1.3 Đồng bộ Legacy/Unified, retry/restart/hot-switch, duplicate calls và late response; không rebind in-flight request. Focused exact-call/projection, provider-switch, late-response checkpoint and process-restart no-replay tests PASS.
- [x] UCP-01.2 — Metadata compiler
  - [x] 01.2.1 Bỏ id/title/project/agent_id/version/hash/targets khỏi AI compact schema; native invocation ID unique per authorized dispatch, separate from deterministic progress fingerprint/title.
  - [x] 01.2.2 Tự điền native identity, sync state, default limits, timestamps, preflight metadata theo policy; giữ metadata đầy đủ trong native ZIP/history.
  - [x] 01.2.3 Giữ upload thủ công explicit identity checks và legacy import; không cho compact text không có binding tin cậy tự chạy.

### UCP-02 — UCC grammar và common collection operations [TODO]
- [ ] UCP-02.1 — Parser/IR
  - [x] 02.1.1 Implement strict UTF-8 grammar, JSON quoting, newline framing, options, complete call validation và bounded parser; không shell expansion.
  - [x] 02.1.2 Implement read/range/head/tail/pack, overview/ls/tree/directory/find, search/search-r; deterministic defaults và explicit limits.
  - [x] 02.1.3 Implement typed diagnostics theo action index, stable code, suggested repair; reject unknown/duplicate options, trailing junk/truncated calls.
- [ ] UCP-02.2 — Advanced collection coverage
  - [x] 02.2.1 Map symbol/references/callgraph/dependencies/symbol_graph/research, aliases search_files/content/zip sang native action chính xác.
  - [x] 02.2.2 Map decompile/ida/ghidra/git/read-only command, profile/transport options và limits; no arbitrary shell/new rights.
  - [x] 02.2.3 Implement database_select structured AST extension và general validated native-field extension; cover every installed advertised action/field without silently dropping semantics.

### UCP-03 — Directory/path/collection references [TODO]
- [ ] UCP-03.1 — Path aliases và persistent handles
  - [x] 03.1.1 Implement batch-local alias declaration/resolve, quoting, cycle/duplicate rejection và compact nested paths; avoid collisions with F/H/Q/P/X.
  - [x] 03.1.2 Reuse shared scoped registry for D directory, path locator if needed and C collection; distinguish current read locator vs immutable snapshot F.
  - [x] 03.1.3 Emit D/C refs only from verified native evidence, immutable scope/identity, no path guessing; preserve manual literal paths where allowed.
- [x] UCP-03.2 — Resolution lifecycle
  - [x] 03.2.1 Resolve read F to current path only when explicitly requested, distinguish old snapshot recall; validate path permissions and no symlink/escape.
  - [x] 03.2.2 Bind C to exact native receipt/action set, F/Q/H lineage; keep coverage/partial flags and no implied full verification.
  - [x] 03.2.3 Persist across restart/compaction/provider switch; coordinate OMP retention/pin/GC, no parallel registry.

### UCP-04 — Native COLLECT compiler và gateway integration [TODO]
- [ ] UCP-04.1 — Native lowering
  - [x] 04.1.1 Compile UCC IR to canonical native JSON, generate ids/title/project automatically; native validator remains authority.
  - [x] 04.1.2 Preserve exact action options, ordering, limits, completeness, must_find, regex dialect, report coverage and all advanced fields.
  - [x] 04.1.3 Maintain native artifact generation, collection progress/recovery/receipt/stop; no direct filesystem/database/Git reader.
- [ ] UCP-04.2 — Admission và transport
  - [x] 04.2.1 Wire compact collect function into Legacy/Unified same native queue, bind original raw provider history and canonical request digest separately.
  - [x] 04.2.2 Support JSON single string, capability-gated freeform and explicitly framed complete text fallback; prevent execution from source/log/partial stream.
  - [x] 04.2.3 Verify routing, approval/permission, idempotency, cancellation, feedback and native artifact association; explicit legacy mode not silent fallback. Focused native/Unified routing, exact pending-call/artifact, cancellation/no-duplicate, lease and explicit approval tests PASS.

### UCP-05 — UCE cutover và loại bỏ Python mặc định [TODO]
- [x] UCP-05.1 — Compact mutation lane
  - [x] 05.1.1 Reconcile latest UCE/OMP grammar and guards; reuse compiler, parser, snapshot and proposal registry; do not rewrite native engine. Verified against OMP B53 via `go test ./internal/agentchat/uce -count=1` (PASS).
  - [x] 05.1.2 Ensure all default model-facing edit requests are UCE data-only; no Python/manifest/title/project fields or old examples in UCP mode.
  - [x] 05.1.3 Preserve explicit owner legacy/manual packages and pending historic calls; separate settings and eligibility, no automatic Python fallback. Verified prompt default UCE vs explicit legacy and focused text/manual/orphan-history + UCE approval tests.
- [x] UCP-05.2 — Admission/preview/recovery
  - [x] 05.2.1 Compile/validate exact native package before approval, bind reviewed digest and recheck before queue; preserve rollback/receipt. `TestOMPUCEFinalQueueApprovalBinding` rejects altered OPS/missing command approval before queue side effects, and exact approved payload queues with receipt digest; UCE bridge waits for approval.
  - [x] 05.2.2 Use existing lifecycle for P revision, predecessor disposition, raw call identity and retry; no duplicate writes or ambiguous state replay. UCE native register round-trip 10/10 PASS after run-manager now exposes WaitingTool only after provider completion/ACK; proposal revision, predecessor, feedback ACK and crash-recovery focused tests PASS.
  - [x] 05.2.3 Expose concise operation preview and unsupported capability advice; native internal Python code may remain, do not remove runtime backend.

### UCP-06 — Dependency guard, post-patch check và command profiles [TODO]
- [x] UCP-06.1 — Compact dependency preflight
  - [x] 06.1.1 Add/reuse guard F/H/C explicit semantics; resolve only verified immutable source with full raw SHA-256 and scope.
  - [x] 06.1.2 Distinguish read-only dependencies from mutation targets; deterministic enumeration of guard C, reject incomplete/ambiguous receipt.
  - [x] 06.1.3 Compile native preflight without weakening existing exact hashes, target approval or mutation fence; no AI-supplied raw digest required. `TestNativeReuseSourcePreflight` verifies exact source-only hash, native drift rejection, unchanged destination, and alias rejection.
- [x] UCP-06.2 — Compact command/check
  - [x] 06.2.1 Expose approved X profile discovery including existing Nim Gateway, typed args, cwd/timeout from current native policy.
  - [x] 06.2.2 Add check X only for supported native post-patch stage; preserve exact native rollback semantics and independent command result, no invented transaction guarantee.
  - [x] 06.2.3 Bind profile fingerprint/authorization, revalidate at execution; no raw shell, arbitrary interpreter script, newly created script same call or Git mutation bypass.

### UCP-07 — UCR compact result và evidence recall [TODO]
- [x] UCP-07.1 — Model-visible projection
  - [x] 07.1.1 Design compact C/P/R/L evidence records with numeric action index, status, completeness, mutation, test and provider acknowledgement distinct.
  - [x] 07.1.2 Preserve complete raw native JSON/ZIP/TXT/log locally; only deliver useful requested source, short handles, diagnostics and explicit truncation/coverage.
  - [x] 07.1.3 Integrate native COLLECT, PATCH, command and database result projection with provenance; do not derive mutation NONE from FAIL.
- [x] UCP-07.2 — Recall/delta
  - [x] 07.2.1 Implement bounded on-demand artifact/log/document/result recall with evidence ID + exact ranges, native permission and no secret exposure. (server `agentUCRRecallFromZip`)
  - [x] 07.2.2 Send source delta only when base is actually available in current model context and exact bytes proven; otherwise targeted excerpt.
  - [x] 07.2.3 Use OMP's exact wire/run/attempt/payload ledger as the active-input authority; compaction/provider switch cannot infer remote retention, and unresolved egress remains UNKNOWN. Focused wire-checkpoint, context recovery, provider-switch, compact-only projection and C/F/H/L recall tests PASS.

### UCP-08 — Compact schema, prompt, docs sync và capability discovery [TODO]
- [ ] UCP-08.1 — Stable short tool schema
  - [x] 08.1.1 Introduce compact tool descriptions/schema with one string c/e; retain necessary safety/usage and stable serialization across requests.
  - [x] 08.1.2 Separate UCP prompts from legacy Python/manifest instructions; remove obsolete AI Pack examples from active mode; keep full native docs local.
  - [x] 08.1.3 Implement compact capability catalog/help with per-feature version/fingerprint, avoid duplicate schema and cache prefix churn.
- [ ] UCP-08.2 — AI Pack and document delivery
  - [x] 08.2.1 Reconcile urgent AI Pack fix: inventory authoritative docs, packaging/checksums/install/self-update and actual model delivery; DATABASE_SELECT_ACTIVE_BUILDER.md required.
  - [x] 08.2.2 Implement help/docs by allowlisted name or capability, numbered chunks with digest/total/next; explicit full sync overrides suppression, never pretend truncated document delivered.
  - [x] 08.2.3 Track prepared/queued/sent/acknowledged or uncertain and active availability per scoped context; no model-generated sync token, preserve manual handshake compatibility.

### UCP-09 — Compact task orchestration, progress và repair [TODO]
- [x] UCP-09.1 — TaskPlan metadata
  - [x] 09.1.1 Reuse native TaskPlan evidence rules; project short step IDs, status and next action without full handoff repetition.
  - [x] 09.1.2 Compact progress/evidence suggestion grammar or wire fields; server generates timestamps/call IDs, model only semantic progress hints.
  - [x] 09.1.3 Preserve owner acceptance, objective, Stop and scheduler state; no marking DONE from model claim or patch PASS alone. Focused TaskPlan API, segment-DONE receipt/acceptance guards, no-progress stall and new pause/Stop tests PASS.
- [x] UCP-09.2 — Repair and retry
  - [x] 09.2.1 Provide compact errors tied to call/action/op ID and actionable minimum correction; revise only proven eligible predecessor.
  - [x] 09.2.2 Use existing runtime for deterministic workflow/metadata decisions, avoid extra AI calls for bookkeeping; no extra model for compression by default. Focused TaskPlan API test asserts create/evidence/complete/reopen/pause performs zero provider calls.
  - [x] 09.2.3 Preserve unlimited transport retry, current provider settings for eligible next request, unknown egress and loop guard; no silent pause or fallback. Focused transient/permanent/cancel, unknown-egress recovery and compact provider-switch tests PASS.

### UCP-10 — Migration, packaging, observability và source gate [TODO]
- [ ] UCP-10.1 — Deployment
  - [x] 10.1.1 Add versioned settings/migration capability detection for supported providers, default compact after technical gate, explicit legacy/manual compatibility.
  - [x] 10.1.2 Preserve installed native schema, old ZIP and existing conversations; update AI Pack, docs, installer/checksums and self-update support. Focused packaged-doc/schema/full-sync, legacy migration, historical full-pack restart projection and self-update lifecycle tests PASS; old canonical conversation is not rewritten.
  - [x] 10.1.3 Expose usage counters, exact/estimated provenance, tool schema bytes, result bytes and profile/ref diagnostics in existing UI without bloating model context. Focused token-usage persistence, safe debug-report/redaction, payload-budget and UCE projection tests PASS; Debug view displays the existing report without adding telemetry to provider context.
- [ ] UCP-10.2 — Source integration
  - [x] 10.2.1 Reconcile HANDOFF 22/23 and urgent sync fix, ensure no duplicate module/engine or concurrent overwrite; document final call-site mapping. Reuses OMP-owned `uce.Registry`/compiler/lifecycle and H22 native engine; AI Pack docs/full-sync uses existing manifest/doc sync; UCP serializers/projections are provider-only. HANDOFF 23 remains owner for native UCE registry and saved-register ACK; no parallel ledger/engine added. Latest B68/B69 rebase and focused UCE/collection tests PASS.
  - [ ] 10.2.2 Deterministic tokenizer and final-wire/receipt fixtures implemented; executable matched legacy edit baseline and full target workload coverage remain unverified.
  - [x] 10.2.3 Reviewed all 66 source leaves; focused package tests and integrated Go build PASS; fixed the canonical UCE rejection projection gap, provider-switch fixture, legacy full-pack upgrade fixture and run-manager ACK-before-approval race. Commit/push SOURCE_COMPLETE checkpoint; final technical gates remain open.

### UCP-11 — Consolidated verification, delivery và acceptance [TODO]
- [ ] UCP-11.1 — One technical campaign
  - [x] 11.1.1 Run mandatory Go/Python/JS build/regression and native end-to-end matrix with synthetic workspaces, fake provider and sync truncation scenarios; record SHA/commands/exit codes.
  - [ ] 11.1.2 Run paired baseline/UCP benchmarks with exact tokenizer when available, provider usage separately, semantic equality, retries, latency and cache; report unmet thresholds honestly.
  - [x] 11.1.3 Fix failures and rerun impacted tests; current server/agentchat/native package campaign and relevant selectors pass without weakening tests. Final B101 full server campaign PASS on `6d756756c` in 661.944s with a 15m timeout.
- [ ] UCP-11.2 — Delivery and acceptance
  - [x] 11.2.1 Verify security/lifecycle/manual compatibility and release artifact/self-update, no default generated Python, full capability mapping and docs delivery. Full server, agentchat, Patch runtime and Run Manager/database package tests pass; explicit legacy/manual identity and UCC/UCE on-demand docs remain covered.
  - [x] 11.2.2 Commit/push main, verify remote SHA, publish evidence and owner usage checklist; mark TECHNICALLY_COMPLETE/USER_ACCEPTANCE_PENDING only when technical gates met.
  - [ ] 11.2.3 Record owner real-world acceptance separately; no fake acceptance, reopen affected checklist when regression found.

## 12. Consolidated regression matrix — UCP-11 only

| Group | Cases | Expected |
|---|---|---|
| Grammar | UTF-8, escaped quote/regex, CRLF, aliases, nested options, malformed/truncated/oversize | exact semantics or typed reject, no side effects |
| Mapping | all 26 types/installed fields, 5-action Nim sample, limits/defaults | equivalent native action list; no field loss |
| Identity | project switch mid-flight, 5 concurrent sessions, same call ID, wrong owner/worktree, manual mismatch | immutable binding, native checks, no cross-project action |
| Ref | D alias collision/cycle/escape, F current vs recall, partial C, H/Q backing | precise scope, immutable lineage, no unseen mutation |
| Native collect | incomplete search, zero/must_find, stop, retry, large decompile, Git/command whitelist | native receipts/recovery preserved |
| DB | active AST SELECT, join/filter/limit, invalid raw SQL, profile exclusion, partial chunks | existing read-only/secret protections, truthful result |
| Sync | missing installed doc, stale token/full sync, ZIP but truncated companion, split chunks, provider switch/restart | exact DB doc available; no false delivered state |
| Edit | UCE range/reuse/OMP operations, exact package approval, stale source, native rollback | data-only default, correct bytes and native fences |
| Guard/check | 13 dependencies/3 targets, drift, partial C, X profile changed, command fail | exact preflight and truthful independent result |
| Feedback | FAIL vs partial, test FAIL after write, unknown ACK, artifact recall, delta stale base | no false NONE/PASS/ACK, enough evidence |
| Provider | JSON/freeform negotiated, legacy text, stateless/chain/conversations, raw history, hot-switch/unlimited retry | exact request/replay pairing, no duplicate mutation |
| Migration/UI | old sessions/packages, manual upload, legacy switch, self-update, AI Pack | no regression, no Python default |
| TaskPlan | model claim vs evidence, continuation, Stop, repair | authoritative status retained |
| Benchmark | cold/warm, metadata/path reuse, source heavy, doc help, recovery, cache | measured bytes/tokens/outcomes, no semantic loss |

Use synthetic files, no private source, DB credentials or production logs in fixtures. Record exact commands, SHAs, exit codes and test coverage; no fabricated test evidence. All mandatory existing CI remains intact.

## 13. Definition of done

SOURCE_COMPLETE: 66/66 source leaves delivered/reviewed, no required stub or duplicate runtime, all installed COLLECT capabilities mapped, metadata removed from bound wire, docs/help integrated and exact native identity retained, default no generated Python, UCE/OMP integration reconciled, benchmark harness ready; commit checkpoint. TECHNICALLY_COMPLETE: 71/71 technical leaves verified/delivered, consolidated matrix and benchmark gates satisfied or owner-approved explicit exceptions, no open critical/high correctness/security bug, exact native package/receipt/approval and manual compatibility preserved, full sync or targeted doc retrieval actually delivers requested authoritative content, main push verified. USER_ACCEPTANCE_PENDING is not 0% code and not a reason to wait before independent technical work. Overall DONE only after owner tests real workflows: existing conversation resumes, Nim 5-action collect short, DB AST help available, UCE edit/reuse/guard/check and native approval work, actual usage shows benefit, no stuck retry/unknown replay. Owner acceptance excluded from 71 technical denominator. Reopen exact impacted items on bug.

## 14. Coder continuation prompt

Read latest main version of docs/taskdeck_ai_agent/24-ultra-compact-protocol-bidirectional-token-optimization.md and implement all UCP phases. Start UCP-00.1.1, work independently where possible. Reconcile HANDOFF 22/23 and urgent AI Pack/database_select full-sync fix, establish file ownership before shared edits. Reuse UCE/OMP/native COLLECT/PATCH, no duplicate engine. AI sends only intent; runtime supplies identity/metadata and builds native packages. Implement compact collection, aliases/references, dependency guards/checks, compact results/recall, short schemas/prompts, help/docs, progress and migration. Keep manual identity, permissions, native evidence, retry/recovery. Code first; construction unit tests ~2–3%; final verification campaign only after source complete. Commit/push main and update this same dashboard/checklist/evidence each batch. Do not stop at analysis or ask owner to test each step. Deliver technically complete with honest benchmark, then owner acceptance separately.

## 15. Living log and decision register

| Date ICT | SHA/scope | Evidence/status | Next |
|---|---|---|---|
| 2026-11-30 | Research HEAD 38af9c7e | Read native schema, collection contract, sync contract/DB doc, H22/23 dashboard. Master plan only; no source, build, benchmark or DB execution. All leaves TODO. | UCP-00.1.1 |
| 2026-11-30 | UCP batch-1 808376154 | Added `internal/agentchat/ucc` parser/compiler/tests; compact COLLECT schema + server `agent_ucp_collect` bridge; ownership map; AI Pack catalog JSON; targeted tests PASS. | UCP-00.2.3 |
| 2026-11-30 | UCP batch-2 77dff4a5d | ucp.ToolBinding, ucr_compact, dec UCC, benchmark harness; tests PASS. | UCP-03.1.1 |
| 2026-11-30 | UCP batch-3 b703faab3 | ucm D/C store+registry, UCR refs line, UCC D resolve + advanced verbs; targeted tests PASS. Blocker: TestCLP040204 lease test fails at HEAD (OS lock env). | UCP-03.2.1 |
| 2026-11-30 | UCP batch-5 ae2f689aa | UCC 26-action schema, strict options/diagnostics, DB AST guard, D-ref bridge; ucc/ucm/ucr/ucp/server targeted tests PASS. | UCP-01.2 |
| 2026-11-30 | UCP batch-4 847de99e3 | ucp.ApplyGuards F/H/C, UCE `guard` line, ucm store persist test; uce @F quoted fix; tests PASS. | UCP-03.2.2 |
| 2026-11-30 | UCP batch-6/7 cef4e0afd | RejectClientBinding, current:F, guard C, UCE check X/preview, OpSubstitute F:line, ucm ledger, ucr recall, uct compact plan, repair hints; agentchat ucc/ucm/ucp/ucr/uct/uce + targeted server tests PASS. | UCP-08.2 / UCP-11 |
| 2026-11-30 | SOURCE_COMPLETE bafa23ee0 | Dashboard TECHNICALLY_COMPLETE; 04.2.1 binding wired; UCR/PATCH compact projection integrated; targeted verification green. | Owner E2E UCP-11.2.3 |
| 2026-11-30 | UCP batch-8 bc1867053 | CompactCatalog in prompts; ucm doc_sync ledger; agentUCRRecallFromZip; full_sync/manifest tests; 5-action benchmark. | Owner E2E UCP-11.2.3 |
| 2026-11-30 | UCP verify 249f31f21 | Reconciled OMP B41-B43; UCE advertised tool test includes taskdeck_ai_manifest; UCP targeted server/agentchat tests PASS. Baseline CLP lease + saved-register failures reproduced without UCP changes (OMP-23). | Owner E2E UCP-11.2.3 |
| 2026-12-01 | UCP scoped-recall follow-up 0e492baaf | Add immutable F/H and action-log L recall beside C file recall in Legacy/Unified; exact report/collection bindings and bounded ranges; action-index/member duplicate guards; monotonic C/D/L IDs survive restart; legacy hashed C/D compatibility test. Removed dormant UCM source-delta ledger; OMP remains UCE coverage authority. Targeted `agentchat/...`, patchtool and server recall/docs tests PASS. | A05 source active-span delivery / A10 provider-token gates |
| 2026-12-01 | UCP compact-context rebase cfebf154d | Before stateful compact-mode reuse, detect a verified provider context whose latest AI Pack is verbose and rebuild statelessly from canonical history; already-compact contexts remain reusable. Added `TestCompactModeRebasesLegacyRemotePackBeforeStatefulReuse`; canonical session history is not mutated. | A05 source active-span delivery / A10 provider-token gates |
| 2026-12-01 | UCP exact compact-delivery binding a9800d055 | Bind both canonical native receipt and deterministic compact receipt hashes to the same project-scoped OMP UCE refs. The wire observer recognizes only the compact form deterministically derived from a unique canonical native call/output; exact call, observation/catalog hashes and current payload/run/attempt remain mandatory. Added Legacy/Responses and Chat Completions compact-wire cases; focused agentchat/server tests PASS after OMP B53 rebase. No remote-context retention is inferred. | A10 exact tokenizer/provider usage, quality and remaining benchmark gates |
| 2026-12-01 | UCP native schema boundary dc9a4a1cf / main 0cc61b5a5 | Strip server-only `ucp_binding` only from the queued native Python request while retaining the bound TaskDeck copy for evidence association; preserve AI sync metadata. Exact file/report entries may grant scoped coverage within a globally truncated TXT only when the complete bytes and header are present in the excerpt; compact wire coverage remains bound to that exact observation. Focused package/server tests PASS. Native round-trip test now reads the run execution-workspace registry and reaches UCE proposal, then still fails at OMP saved-register confirmation (`UCE_SCOPE`); recorded as unresolved, not PASS. | Coordinate OMP-owned saved-register ACK gate; finish remaining source leaves before final A10 campaign; no exact local tokenizer is bundled |
| 2026-12-01 | UCP-05.1.3 compatibility evidence dfc2c3dc0 | Verify default mutation prompt is UCE-only; Python/manifest PATCH path appears only under explicit legacy mode. Existing focused text-only manual project-binding, pending historical-call rebase, and UCE approval-bridge tests PASS. Updated one source leaf (50/66); no mode change or automatic legacy fallback introduced. | Remaining UCP source leaves and OMP register ACK blocker; A10 final benchmark stays gated on source completion |
| 2026-12-01 | UCP-06.1.3 native preflight verification | Ran `go test ./internal/agentchat/uce -run 'TestNativeReuseSourcePreflight|TestProposalDependencies' -count=1 -v`; native Python preflight PASS. The fixture verifies read-only source refs become exact hash preconditions, drift/alias is rejected, and destination remains unchanged. Marked 06.1.3; progress 51/66 source, 53/71 technical. | Reconcile remaining unchecked source leaves, OMP saved-register ACK blocker, then final A10 only after SOURCE_COMPLETE |
| 2026-12-01 | UCP-04.2.3 native admission verification (main 10fa4e0d5) | Focused server tests PASS for original native schema/project identity, production-only native worker routing, exact unresolved call/artifact binding, provider timeout/cancel without duplicate reads, worktree lease, partial artifact preservation, and explicit UCE approval. Marked 04.2.3; progress 52/66 source, 54/71 technical. | Remaining unchecked source leaves, OMP saved-register ACK blocker, then final A10 after SOURCE_COMPLETE |
| 2026-12-01 | UCP-07.2.3 exact active-input evidence (main aee9c0a8e) | Focused tests PASS for OMP wire checkpoint/recovery, exact compact COLLECT projection, protected history compaction, mandatory receipt recovery, provider switch, pending collection recovery and Legacy/Unified C/F/H/L recall. The registry authorizes only refs proven in the exact current provider payload; no remote-context retention is inferred, so changed/compacted input fails closed. Marked 07.2.3; progress 53/66 source, 55/71 technical. | Complete remaining unchecked leaves; OMP saved-register ACK blocker remains; final A10 still gated on SOURCE_COMPLETE |
| 2026-12-01 | UCP-10.1.3 observability verification (main c2bfec127) | Existing Conversation UI shows input/output token totals and count of estimated requests; safe AI Debug JSON exposes request/result bytes, provider/tool payload budget, compact result byte savings and exact input ref counts. Added assertions that redacted debug report retains schema/result byte budgets and ref diagnostics; token usage, debug authorization/redaction and UCE projection measurement tests PASS. No telemetry is added to provider prompts. Marked 10.1.3; progress 54/66 source, 56/71 technical. | Remaining source leaves, OMP saved-register ACK blocker, then final A10 after SOURCE_COMPLETE |
| 2026-12-01 | UCP-05.1.1 UCE/OMP grammar reconcile (main f686deb3b) | `go test ./internal/agentchat/uce -count=1` PASS against current OMP B53 parser/compiler/resolver/guard package; reuses native UCE snapshot/proposal and verified block lowering, no parallel engine. Marked 05.1.1; progress 55/66 source, 57/71 technical. | UCP-05.2 admission/recovery leaves remain open; OMP saved-register ACK and final A10 still pending |
| 2026-12-01 | UCP-09.1.3 TaskPlan owner-control verification (main 5d2b710ba) | TaskPlan/API and segment tests PASS: provider claims or PATCH PASS cannot complete unchecked criteria, only real evidence/manual owner acceptance advances, and pause/Stop preserves the original goal while disabling AutoContinue. Progress 56/66 source, 58/71 technical. | Remaining retry/recovery leaves, OMP saved-register ACK blocker, then A10 after SOURCE_COMPLETE |
| 2026-12-01 | UCP-09.2.2 deterministic bookkeeping verification (main c7e2ccd6d) | Extend TaskPlan API test with a provider stub and verify create/evidence/state transitions/complete/reopen issue zero provider calls; local scheduler still requires explicit consent for actual continuations. Focused TaskPlan API/no-progress/Stop tests PASS. Progress 57/66 source, 59/71 technical. | UCP-09.2.3 retry/unknown egress gates remain open; OMP saved-register ACK, remaining source leaves, then final A10 |
| 2026-12-01 | UCP-09.2.3 retry/provider continuity verification (main 677a926a9) | Focused server tests PASS for unlimited transient retry, cancellation, permanent errors, unknown egress without replay, and hot provider/model selection on the eligible next request. Updated provider-switch fixture to use compact UCC and assert requested receipt bytes + call binding rather than hidden run metadata. Progress 58/66 source, 60/71 technical. | OMP saved-register ACK blocker and remaining source leaves; final A10 only after SOURCE_COMPLETE |
| 2026-12-01 | UCP-05.2.1 exact package approval gate verification (main 6e6fd38b5) | `TestOMPUCEFinalQueueApprovalBinding` and UCE approval-wait test PASS. Server compiles the native UCE package before approval, rejects changed/missing digest before queue side effects, and queues only the exact reviewed package; receipt carries the queued archive digest. Progress 59/66 source, 61/71 technical. | 05.2.2 predecessor/revision recovery remains open; OMP saved-register ACK and final A10 remain unresolved |
| 2026-12-01 | UCP compact-wire batch 40884f34f | Provider-only COLLECT/UCE/doc projections keep canonical history unchanged; compact first-turn and Unified packs; C-handle bounded recall passes actual Legacy + Unified provider round trips; C/D IDs monotonic; full_sync chunk digest/sequence + post-egress ACK; UCC/UCE on-demand help fingerprints. Targeted agentchat/patchtool and server tests PASS. Byte benchmarks: UCC owner corpus 39.5%, full request 49.5%, synthetic UCE 13 guards/3 targets 92.6%. | UCP-A04 remainder / A05 / A08 / A10 |
| 2026-12-01 | UCP canonical UCE rejection retention (main 3b8cb239a) | Invalid UCE calls retain the full rejection receipt in the durable local tool ledger; UCE-enabled provider requests project `taskdeck_edit` feedback using an allowlisted short-key mapping. Regression test verifies canonical `reason_code=UCE_INVALID` remains local and serialized provider output uses `r`. Journal, typed repair, compact feedback and recall tests PASS. | OMP saved-register ACK gate; remaining source leaves and SOURCE_COMPLETE before final A10 |
| 2026-12-01 | UCP final-wire UCE projection reconciliation (main 4e23e586b; OMP B68/B69) | Fixed the paired benchmark after final request builder began auto-projecting UCE history: it compares an exact matched unprojected template with request-bound compact projection, both API serializers and false lifecycle flags. Focused measurement PASS: feedback bytes −28–52%, full request −1.2–3.7%; no exact token claim. | A10 remains partial; request overhead dominates |
| 2026-12-01 | OMP B75 final-wire remeasure | Re-ran `TestOMPUCEPairedProjectionMeasurement` after canonical UCE policy compaction. Feedback byte reductions remain 49%, 52%, 28%; full Responses request reductions 4.1%, 3.5%, 1.2% for pass/failure/denial. Results are bytes and heuristic estimates only; provider/tokenizer usage, latency/cache and task-quality metrics remain unmeasured. | A10 remains partial; do not claim token KPI |
| 2026-12-01 | OMP approval-boundary race fix (main cf3f1ff2f) | Run manager no longer publishes `waiting_tool` on an in-flight provider tool-call event; it records the call while `running`, then persists `waiting_tool` only after executor returns successfully. This makes ACK bookkeeping complete before approval is available and fixes intermittent saved-register `UCE_SCOPE`. New delayed-response test proves early tool results are rejected; native saved-register round-trip passes 10/10; `agentrun`, UCE package, ACK/recovery focused suites PASS. Marked 05.2.2; progress 63/66 source, 65/71 technical. | Remaining deployment/source leaves and final A10 (still no exact tokenizer/provider usage) |
| 2026-12-01 | UCP-01.1.3 immutable pipeline binding verification (main 106baa35e) | Focused tests PASS for run call identity, exact collection result pair across snapshots, live provider switch on eligible retry/collection continuation, received-response checkpoint recovery without replay, cancellation fence and process-kill ambiguous run recovery. Legacy/Unified binding remains pinned at send time. Progress 64/66 source, 66/71 technical. | 10.1.2 deployment compatibility and 10.2.3 source gate remain; final A10 after SOURCE_COMPLETE |
| 2026-12-01 | UCP-10.1.2 package/migration compatibility (main f7cb8b421) | Refreshed historical-pack restart fixture to create an explicit pre-UCP full-document conversation while generating the installed pack from the current complete authoritative catalog. `go test` PASS for all required AI Pack docs, DATABASE_SELECT contract/full_sync, installed schema fingerprint, legacy runtime migration preserving launcher shim/project files, old conversation rebase without canonical rewrite, and self-update lifecycle hooks. Progress 65/66 source, 67/71 technical. | Only source construction gate 10.2.3 remains; then consolidated A10/11 technical campaign, with live provider usage unavailable |
| 2026-12-01 | UCP SOURCE_COMPLETE checkpoint | `go build ./internal/agentchat/... ./internal/agentrun ./internal/patchtool ./internal/server` PASS; `go test ./internal/agentchat/... ./internal/patchtool -count=1` PASS; cross-cutting server/manager/UCE selectors PASS. Source checklist 66/66; 10.2.3 closed. This is not TECHNICALLY_COMPLETE: run the consolidated campaign and resolve/report mandatory gates; A10 and owner acceptance remain pending. | UCP-11.1 campaign; exact tokenizer/provider usage unavailable locally |
| 2026-12-01 | UCP regression triage `d68e406be` / native excerpt budget `69aeb2599` (rebased after OMP B84–B86 and `9c006faf8`) | Provider-only COLLECT projection strips companion headers and known identity/manifest/hash/AI-sync entries while preserving requested evidence. Native excerpt processing compacts within a 16 MiB bounded read before the 96 KiB evidence budget; exact ZIP/TXT stay local and unchanged, and truly over-budget evidence remains explicitly truncated. Historical status-bearing result text is retained; only diagnostics are key-projected. Legacy script guidance directs eligible commands to native COLLECT; fixtures distinguish compact UCE from exact legacy wire. After rebase, `go build ./internal/agentchat/... ./internal/server`, native-coverage selectors, compact-before-budget, sparse 150 MiB bound, real 150 MiB UNKNOWN recovery and external-mutation range-proof tests PASS. Focused UCE/legacy, W2/W3, mutation-guard, command-guidance, Stop/restart and process-kill selectors also PASS. Previous full-server campaign timed out at 600s with numerous failures; outstanding items remain unclassified and no broad rerun. | UCP-11.1.3 targeted failure closure; classify remaining server/UI failures; exact tokenizer/provider benchmark A10 |
| 2026-12-01 | UCP-00.1.3 matched synthetic corpora | Ran `go test ./internal/agentchat/ucc ./internal/agentchat/uce -run 'TestUCPBenchmarkOwnerFiveActionCorpus|TestUCPBenchmarkThirteenGuardsThreeEdits' -count=1 -v`; exact 23-path/five-action semantics and 3-target/13-guard semantics PASS. Measurements are bytes (UCC 39.5%, UCE args 92.6%), not tokenizer counts. Progress 60/66 source, 62/71 technical. | Exact provider benchmark remains A10; complete remaining source gates and OMP ACK blocker first |
| 2026-12-01 | UCP-00.1.2 / 10.2.1 wire ownership map | Traced shared serializers, Legacy and Unified executors, UCC binding/native queue/artifacts, UCE compile/approval, provider-only projection, manual fallback, AI Pack/doc sync, usage/debug UI and recovery. Ownership: H22 native engine; H23 OMP registry/ACK lifecycle; H24 compact DSL/projections/recall and synthetic benchmark, reusing existing runtime. Latest B68/B69 retained after rebase; no parallel ledger or mutation engine. Progress 62/66 source, 64/71 technical. | Remaining A10-source leaves and OMP saved-register ACK; no final campaign until SOURCE_COMPLETE |

| 2026-12-01 | UCP compact UCE evidence binding `c446d4a54` (rebased onto main `4e2fdb56f`) | Provider projection now emits `@archive/path` plus exact source/report body, letting UCE refs survive header removal. Registration requires exact visible bytes and native manifest/report digest proof; tests reject truncated/altered body, wrong path and embedded markers. Real native saved-register/approval/ACK round trip, focused agentchat/server selectors and `go build ./internal/agentchat/... ./internal/server` PASS. Local canonical receipts and ZIP/TXT artifacts are unchanged. | UCP-11.1.3 classify remaining broad server failures; A10 exact tokenizer/provider and quality gates remain open |
| 2026-12-01 | UCP-11.1.3 focused regression recovery `652f61caf` | Reproduced and fixed the CLP-04.02.04 lease test's mismatched per-fixture `XDG_CONFIG_HOME`: both private stores are now initialized under one deterministic root and leases use owner-workspace identity. Combined focused run PASS: CLP lease contention/worktree isolation, WSS authorization, real waiting-tool process-kill recovery, and native saved-register/approval/ACK. No broad server suite rerun. | Classify remaining full-server failures; A10 exact tokenizer/provider usage, semantic quality, retry/latency/cache gates

| 2026-12-01 | UCP-11.1 consolidated server campaign at `259eda5b4` | `go test ./internal/server -count=1` timed out at Go’s 10-minute test limit with 28 failing tests and a hang in `TestRemoteSequentialHostRevocationCancelsActiveStep`. Targeted follow-up reproduced task-receipt, database lifecycle, recovery-budget, Agent Run provider/snapshot, legacy prompt, and UI static-contract failures. No causal fixes applied yet; failures must be classified individually. Focused WSS authorization, corrected CLP lease fixture (5/5), process-kill recovery and native UCE saved-register round trip pass. | Classify/fix directly UCP-relevant failures; isolate remote revocation hang; A10 exact token/provider quality evidence remains open |

| 2026-12-01 | UCP database write lifecycle recovery `3f1774f88` (rebased onto main `86165094f`) | Exact runtime repro showed Agent SQLite INSERT succeeded under the action authorizer but COMMIT was rejected as `not authorized`, yielding durable `UNKNOWN/DB_WRITE_UNCONFIRMED` and stopping subsequent provider continuation. The guarded authorizer now permits only its internal COMMIT/ROLLBACK transaction actions; cleanup restores default SQLite allow semantics. Focused runtime confirms successful insert, failed-batch rollback atomicity, and connection reuse; Python SQLite guarded-mutation suite 4/4 and `TestAgentDatabaseLocalLifecycle` PASS. | Classify/fix remaining consolidated server failures; A10 exact tokenizer/provider usage, paired quality and latency/cache gates remain open |

| 2026-12-01 | UCP-11.1 focused receipt/recovery triage `92aa1d8fa` (rebased onto main `84774d2f2`) | Local Task receipt verification now accepts either historical unscoped local metadata or exact `OwnerUserID=local` + matching project scope; forged/cross-project metadata remains rejected. Receipt fixture now launches an actual Task-kind session. Recovery exhaustion fixture includes verified duplicate/advisory preconditions. Explicit legacy mode test keeps `patch_python` in the tool schema but not duplicated in prompt text. Task evidence/receipt, recovery, prompt, DB lifecycle, WSS, lease, process-kill, UCE approval/ACK tests and agentchat/server builds PASS. | Reproduce/classify remaining Agent Run policy/pinning, UI contracts, remote revocation hang; A10 token/provider/quality gates |

| 2026-12-01 | UCP Run Pack/provider snapshot binding `d4063fb62` (rebased onto main `a001e9d19`) | Snapshot identity now hashes the bounded `ProviderTextContent` actually used for provider context, not verbose local `TextContent`; a >400 KiB local pack with a small provider projection no longer blocks pinned context. Provider HTTPS integration passes inside the isolated namespace. Internal Run Manager integration fixtures now use the explicit test-only creation-enabled admission seam; public creation remains disabled. Prompt, snapshot, overlap/retry, provider transport, DB lifecycle, task evidence, recovery and build selectors PASS. | Remaining 17 UI/static-string contract failures and final consolidated campaign; A10 exact tokenizer/provider/quality evidence unavailable locally |

| 2026-12-01 | UCP-11.1 final current-main campaign at `fc918c75b` | `go test ./internal/server -count=1` timed out at 600s with 19 failures; the blocking case was `TestRemoteSequentialPostAuditPrelaunchRejectsDrift/tasks.json_changes_before_root`. Failures are predominantly 17 UI/static-contract assertions (plus auth wizard, query UI, and foreground/patch UI contracts); no UCP-critical focused failure remains. Remote host-revocation is green in isolation. Re-ran `TestOMPUCEPairedProjectionMeasurement`: Responses and Chat Completions request byte reductions 4.1%/3.5%/1.2% for pass/failure/denial; feedback bytes 49%/52%/28%; no exact tokens/provider usage or semantic-quality data. | Classify remaining UI contracts and intermittent remote audit hang; exact provider-token/quality gates A10 remain open |

| 2026-12-01 | UCP compact pre-execution repair policy `1f9554953` (rebased onto main `a001e9d19`) | B96 added essential repair/consent semantics and pushed canonical UCE policy to 3,174 bytes. Rewrote the addition compactly while preserving retry_allowed, same-case repair, command.execution=run placement, exact runtime diagnostics, approval, and no replay of executed/UNKNOWN commands. Canonical policy now meets a 3,000-byte guard; full `go test ./internal/agentchat/...` and server/agentchat build PASS. | Final UI/remote integration campaign and A10 exact token/provider-quality gates |
| 2026-12-01 | UCP native Patch compatibility assertion reconciliation `ba2f687b1` | Updated tests to reflect the intended current sync retarget guard and added `changesBox` in foreground ordering; no product behavior changed. Headless backing/headless acceptance and foreground-versus-background Patch UI contract tests PASS. | Remaining UI static-contract failures and final full-server campaign; A10 remains open |

| 2026-12-01 | UCP B97 consent + compact-policy recovery `cb0bb3f8e` on main `47f63f4b7` | B97 makes Auto execute COLLECT an independent per-conversation grant; AutoPatch cannot authorize commands. Compact pre-execution repair text preserves retry_allowed, same-case repair, consent, whitelist diagnostics and no-replay semantics under the 3,000-byte UCE policy guard. `go test ./internal/agentchat/...`, B97 consent, DB Run Manager, provider snapshot, Task receipt and Native Patch headless/foreground selectors PASS; `go build ./internal/server ./internal/agentchat/...` PASS. Full server campaign on prior B97 SHA `fb6f1a420` timed out at 600s with 17 UI contract failures and one parallel host-revocation hang; the latter passes all 3 subtests isolated. | Classify remaining UI contracts and full-suite-only hang; A10 exact tokenizer/provider/quality gates remain open |

| 2026-12-01 | UCP B98 database SELECT guidance / progress card integration (`26bf12fc5`, main `133efd228`) | Latest B98 makes the native database SELECT AST actionable in compact UCC guidance. Full agentchat package suite, local DB lifecycle and Run Manager DB gate selectors, B97 independent COLLECT consent and server/agentchat builds PASS on this base. | Current-main consolidated server verification; A10 exact provider tokenizer/usage and paired quality evidence remains open |
| 2026-12-01 | UCP B100 compact SSH help and source test-contract reconciliation (`0540068f5`, tests `6d6aa7adf`, main `64520218f`) | Full verbose SSH rules remain available through `taskdeck_ai_manifest name=UCC`; compact schema sends only the on-demand pointer. Matched serialized request is compact=4,393 vs legacy=5,291 bytes (17.0% smaller); UCC args 39.5%, UCE args 92.6%. B97 command consent and B100 SSH routing retain separate policy. Full agentchat, server, agentrun, patchtool, agentdb, and dbsqlite suites/builds pass on this tree. `go test ./internal/server -count=1 -timeout=15m` PASS in 704.840s, zero failures; current native UCP/UI contract selector set also PASS. | 11.1.3 and 11.2.1 verified; 11.1.2/A10 exact token-provider-quality comparison and owner real-world acceptance remain pending |

| 2026-12-01 | UCP B101 stranded-tool recovery integration (`71948557c`, current main `6d756756c`) | Permission changes reconcile stranded collection/tool state without treating a denied read as executed; UNKNOWN remains non-executable. Focused stranded status/UNKNOWN tests and independent AutoCollect consent PASS. Final B101 full server campaign at `6d756756c` PASS in 661.944s (zero failures); full agentchat, agentrun, patchtool, agentdb, dbsqlite tests and server/agentchat build PASS. | UCP-11.1.2 exact matched provider tokens/quality/cache/latency; owner acceptance remains separate |

Decisions: D01 remove fields before abbreviating; D02 readable compact DSL not opaque numbers by default; D03 native schema remains authoritative, explicit lossless advanced extension; D04 internal immutable binding, manual identity preserved; D05 reuse OMP registry and UCE compiler; D06 no model-generated Python default, native Python runtime preserved; D07 docs on demand + true full-sync delivery, not unconditional full prompt; D08 benchmark latest UCE/COLLECT not legacy-only, exact provider metrics separately; D09 owner acceptance excluded from technical progress; D10 code-first 2–3% construction testing. Provisional names/grammar/KPIs subject to measured reconciliation, document changes, do not weaken invariants. Test budget log: none yet. Dependencies: OMP shared runtime active; database SELECT AST and SSH command rules are exposed through authoritative UCC/AI Manifest help. No parallel mutation engine or ledger exists. Full-sync retrieval has focused coverage; actual token reduction remains measured only by bytes/heuristics until a compatible tokenizer or controlled provider run is available.

## 16. Independent audit supplement — UCP compact-only wire / token minimization (2026-12-01)

**Owner clarification:** prioritize the absolute minimum model-generated output token and remove redundant content from AI-facing response files/tool outputs. Human readability is not a requirement for the wire format. Human-facing UI, native artifacts, audit evidence and manual compatibility remain separate. This supplement supersedes any earlier assumption that a readable verbose protocol is preferable regardless of measured token cost. Choose short keys, positional fields, numeric opcodes and omitted defaults when measured useful and unambiguous. Do not encode source in base64/gzip, use opaque compression requiring the model to decode, or make the model repeat metadata. Keep a small stable grammar/legend, on-demand help, and deterministic compiler.

**Audit baseline:** `70716b59ab2f9f46f26bdf3b03e3509bf38d7ec6`. Owner-supplied coder transcript reports targeted PASS, full server timeout in WSS integration, CLP lease and saved-register failures attributed to OMP; actual baseline causality has not independently been reproduced. Source-only audit via GitHub; no build/test executed by reviewer. At baseline leaf count was 47/66 source, 2/5 technical verification, 49/71 technical total (69.01%); dashboard had inconsistent 58/66 and 52/71, 5/5 targeted and TECHNICALLY_COMPLETE. Reopen technical status; do not blame owner E2E for unfinished technical work. A checked leaf is not independent proof. Keep original 71 denominator and map supplement findings to existing leaves; track audit closure separately. No new denominator or automatic credit.

### A. Concrete source findings and required corrections

All path links below are pinned to audited baseline. Re-read latest HEAD and coordinate OMP ownership before editing. If already fixed, record exact new call site, proof and close finding; never revert concurrent work.

| Audit | Priority | Source evidence | Required outcome / existing leaves |
|---|---|---|---|
| UCP-A01 | P0 | Baseline finding in A01. A final audit found the compact `t` field still forwarded the complete manual TXT companion, including identity, manifest, hashes and AI-sync documents. | Legacy and Unified now run the provider-only projection in `agentchat.BuildResponsesRequest`; canonical `Session.History` remains unchanged. Compact first-turn AI Pack omits verbose docs/project identity. Native companion parsing removes wrapper metadata and known identity/manifest/sync entries before excerpt budgeting, retaining requested evidence bodies and avoiding false truncation when metadata alone exceeded the cap; local TXT/ZIP remain byte-identical. Verified with `TestCompactNativeCollectionCompanionDropsOnlyWrapperMetadata`, `TestCompactCollectionDiagnosticDoesNotDropHistoricalResultData`, `TestAgentNativeCollectionCompactsWrapperBeforeExcerptBudget`, `TestBuildResponsesRequestUsesCompactOnlyCollectionOutput`, `TestAgentChatUCEKeepsAskUserTool`, and both recall round trips. |
| UCP-A02 | P0 | Baseline finding in A02. | Provider UCE result/rejection projection now selects only compact status, mutation/queue/execution, repair, check, proposal and OMP catalog/delta/stale lineage fields. Full native result remains local and parser/lifecycle inputs unchanged; compact feedback never infers mutation from status. |
| UCP-A03 | P0 | Baseline finding in A03. | UCE path emits exactly one compact TaskPlan projection with active objective, current acceptance and progress; legacy prompt/parser remain unchanged. |
| UCP-A04 | P0 | Baseline finding in A04. | Scoped `recall Cn path start:end`, `recall Ln start:end`, `recall Fn/Hn start:end`, and exact document requests are dispatched through the read-only Legacy/Unified paths. C recall checks receipt/file membership and unique project-matching ZIP; L binds one native report/action; F/H requires historical OMP delivery and verified range coverage. C path/range has Legacy and Unified provider round-trip tests; L/F/H have scoped regression tests. |
| UCP-A05 | P0 | The manifest-to-source-ledger write was removed; the unused parallel UCM source ledger was deleted. OMP's UCE registry remains the exact-wire coverage authority. UCC binds both the canonical native receipt and deterministic compact projection to the same scoped refs; complete file/report entries may be registered from a globally truncated TXT only when their exact headers and bytes are wholly present in the excerpt. The observer accepts compact bytes only when derived from the unique canonical native call/output. | Closed for exact current-input coverage: the registry requires exact observation/catalog binding plus run/attempt/payload digest; `CoverageForWire` revalidates immutable source bytes and same-observation parent refs, and never infers remote context retention. Changed/compacted provider payloads cannot reuse prior active coverage. No parallel ledger or source delta is authorized. |
| UCP-A06 | P0 | Full-sync chunks now carry document name, 1-based document part, global sync part/total and exact chunk SHA; only part 1 carries the catalog. Doc-sync state is scoped by session/provider and distinguishes prepared, acknowledged and unknown egress. | Exact database document remains retrievable on demand, including full_sync continuation; status is not advanced to acknowledged before provider response. |
| UCP-A07 | P1 | Compact tool descriptions, UCC/UCE one-legend policy, and compact provider AI Pack remove repeated verbose legacy catalogs. `taskdeck_ai_manifest` now serves allowlisted UCC/UCE help with installed native-schema fingerprint; full authoritative documents remain exact/on-demand. | Closed for compact help/schema/prompt path; whole-request byte/quality gates remain A10. |
| UCP-A08 | P1 | UCM now issues monotonic scoped C/D/L IDs persisted across restart; OMP UCE registry already issues scoped monotonic F/H/Q/P/X IDs. Existing hashed C/D IDs remain resolvable and publishing does not rebind them. UCR receipt/hash lineage duplication was removed; collection header is the single C identity. | Closed for currently emitted namespaces; R is intentionally not separately emitted because C already identifies the immutable collection receipt. |
| UCP-A09 | P1 | UCE mode now sends one compact task record (objective, progress, next acceptance) and no longer requires fenced progress/evidence boilerplate; full scheduler, parser and evidence remain local. | Closed for compact-mode wire; legacy parser remains for explicit legacy mode. |
| UCP-A10 | P1 | Matched owner fixture asserts 23 pack paths/five exact native actions; 13-guard/3-edit fixture; final-wire UCE projection fixture covers pass/failure/denial in Responses and Chat Completions. Latest B100 byte measurements: UCC args 39.5% smaller, matched full request 17.0% smaller with SSH help on demand; synthetic UCE args 92.6% smaller. Paired UCE feedback 49%/52%/28%, full Responses requests 3.6%/3.1%/1.0% smaller; input estimates are heuristic. UI now surfaces provider-reported input/output usage and provenance, but no controlled real-provider baseline/UCP pair or semantic-quality/cache/latency/retry comparison was collected. | Partial: exact compatible tokenizer/provider pair and quality/lifecycle non-regression gates missing; UCC >=60% token goal unproven. Byte reductions are not token PASS evidence. |

### B. Compact-only protocol acceptance rules

1. **Two representations, one truth.** Native receipt/package/evidence stored unchanged with full SHA, project identity, call IDs, logs, manifests and permissions. Existing UI/history/recovery/task evidence readers consume canonical record. Provider request receives only a deterministic compact projection derived from that record; never mutate full receipt into compact-only and break lifecycle parsers. Maintain durable linkage between canonical evidence and exact provider call/output, not two execution lanes. Apply at all egress/replay/compaction call sites; never add compact fields to model-visible legacy JSON. Native archives may remain verbose; if an AI-facing downloadable result file is used, export a separate compact text/data companion with selected source/evidence only, not full duplicate metadata. Existing manual ZIP/TXT compatibility unchanged.
2. **Minimum wire**: remove rather than shorten everything derivable. In negotiated compact mode never request or emit redundant title/id/project/agent UUID, SHA, absolute local artifact paths, timestamps, native schema names, repeated status/type labels, JSON wrappers or pretty Markdown. Provider-required envelope/call_id remains. Compare compact positional record, short-key minified JSON and DSL/freeform with compatible tokenizer; prefer minimum reliable tokens. Use stable optional field/default semantics. Codes can be numeric or terse letters if exact grammar and one short legend; do not assume one character = one token. Full source/new code still delivered verbatim when required. Do not encode source in escaped Python bytes.
3. **Illustrative wire only, freeze after benchmarking:** COLLECT result `C7 +\n1 + 23\n2 ~ Q3 185\nF8 D2/a.nim 1:80\n<source>`; PATCH result `P8 + m=1 F8>F9`; failure `P8 - m=? R4 E17`; recall `get C7 2 1:80`; progress `p +` or `p ~ <next>`. Define + success / - failure / ~ incomplete / ? unknown (and explicit reject/preflight/partial distinctions as needed), mutation m separate, test separate. Missing field is not silently success or no mutation; required unknown/coverage/error/ack semantics explicit or safely inferred from bound context. Numbers/positional values defined per record kind, not arbitrary. Use short exact IDs, do not emit both alias and digest.
4. **Results optimized for AI, not people.** Single status and action index; action type implicit from bound request when available. Omit zero/default counts, success boilerplate, repeated instructions, duplicated source, decorative headings and line headers. Preserve negative/partial/uncertain status and concrete error details; local full logs accessible via compact authorized recall. For compiler/test logs group duplicate lines, retain unique diagnostic/location/exit code and relevant context; no hiding errors. For COLLECT pack, search, decompile, DB, retain requested source/rows/matches and truthfully indicate omitted/truncated ranges; avoid requiring extra COLLECT for already available bytes. Only send delta when verified active base. Dedup identical docs/paths/refs within same context only with ledger proof.
5. **Reduce output at model, not only JSON formatting.** Stable one-string c/e schema or gated freeform; avoid verbose progress and repeated tool args on normal success, no model-generated title, metadata, receipt, summary of tool result, duplicate source or Python. Use local deterministic bookkeeping/continuation; don't trigger extra model calls solely to produce summaries. Preserve operator control, Stop, unlimited retry semantics and verified native evidence. No untrusted text execution.
6. **Measure end-to-end**: capture sanitized final provider body and exact tool calls on both pipelines and all supported modes (including legacy explicit fallback), count schema/instructions, original user input, model output tool args/progress/text, model input tool results and replay, retries, docs, cached input, reasoning if provider reports it. Verify request payload is smaller after projection (never larger by appending); compare equal work and result coverage, full tree/DB semantic equivalence. Target 100% removal of redundant wire metadata and duplicate verbose+compact copies; >=60% redundant result and COLLECT argument tokens, >=70% redundant prompt/schema, >=90% repeated path tokens on known-reference workload, no regression on existing UCE output, no increased repair/extra calls to game metrics. For an ordinary successful PATCH with no additional data, aim for <=40 model-visible tokens (proposed stretch, exclude unavoidable refs/errors/data); ordinary status-only COLLECT action aim <=10 tokens/action excluding requested source/data. Measure exact tokenizer where compatible, otherwise clearly labeled estimates; report provider actual usage when available, no fabricated KPI. Keep thresholds workload-dependent and verify native safety.

### C. Audit closure checklist (separate from original 71 technical leaves)

- [x] UCP-A01 — compact-only COLLECT wire and standalone AI export, no duplicate verbose metadata.
- [x] UCP-A02 — compact-only PATCH/command/rejection result wire, verified canonical linkage.
- [x] UCP-A03 — replace duplicate TaskPlan prompt, retain current acceptance.
- [x] UCP-A04 — callable scoped artifact/source/log recall, actual provider round trip.
- [x] UCP-A05 — exact compact-source delivery binding and fail-closed current-input coverage under OMP authority.
- [x] UCP-A06 — document chunk delivery/ack lifecycle and database doc request.
- [x] UCP-A07 — compact stable schema/prompt/help, no repeated catalog/legacy guidance.
- [x] UCP-A08 — short monotonic scoped references, no unnecessary hash prefixes, compatibility.
- [x] UCP-A09 — minimal progress/evidence output and local deterministic scheduling.
- [ ] UCP-A10 — matched end-to-end token benchmark and required technical gates.

Audit closure 9/10 at this checkpoint; A10 exact provider/token gates remain open. Audit closure is not extra weighted work; map findings to original leaves, reopen incorrectly credited items if source/evidence contradicts checklist. Update counters from actual leaf checkboxes (do not manually guess), record commit/evidence for each finding. Resolve remaining P0/P1 gates; continue independent code without waiting for user E2E. Keep construction test budget 2–3% and consolidated verification after source correction; mandatory CI still enforced. Prior full-server WSS timeout and OMP baseline failures are recorded, not silently treated as PASS or UCP regressions. Owner acceptance remains separate.

**Next:** UCP-A10 (exact provider/token/quality gates), then remaining original UCP leaves. Technical completion and owner acceptance remain pending.

## 17. Independent re-audit — close remaining token and receipt gates (2026-12-02)

**Pinned review:** `5019853eea4bb1abf0ef204220d06f711aaf7b83`. Scope is the owner's actual goal: minimum model-generated output tokens and minimum AI-facing response overhead, not a new rewrite or speculative OMP port. Static source review only; no build or test run by reviewer. H24 reports 66/66 source checked, 70/71 technical checked (98.59%), 9/10 earlier audit items closed; 11.1.2/A10 and owner acceptance remain open. Full server PASS (661.944s) is recorded at `6d756756c`, not an independent rerun at audited HEAD. Preserve this evidence and distinguish the latest six commits. H22/H23 are dependencies, not new concurrent implementation mandates.

### 17.1 What actually improved (do not redo)

- `BuildResponsesRequest` applies `CompactProviderHistory` and UCE projection before serialization; the original local native observation remains available. The presence of `ucr_compact` in canonical JSON is no longer by itself a defect: inspect actual provider payload.
- UCC c/UCE e schemas, short C/D/L registry allocation, scoped C/L/F/H recall, compact task-plan prompt and exact-wire UCE coverage authority exist. Keep these implementations, native permissions and documented safe fallback; do not weaken proof to gain tokens.
- H24 B101 full regression and targeted checks are reported PASS. No real-provider comparative token/quality/cache/latency/retry evidence; exact-token claims remain unverified.

### 17.2 Required corrections (map to existing H24 leaves)

**UCP-R01 — P0: preserve exact COLLECT invocation/receipt identity; never conflate repeated reads.**

Static evidence:
- [ucc/compile.go](https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/5019853eea4bb1abf0ef204220d06f711aaf7b83/vscode_tasks_menu_go/internal/agentchat/ucc/compile.go): native request id is a deterministic prefix of program digest; same c generates same id (including when source changes between reads). Optional envelope limits/resolved paths need not be part of that original program digest.
- [agent_chat_native_collection.go:41–89](https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/5019853eea4bb1abf0ef204220d06f711aaf7b83/vscode_tasks_menu_go/internal/server/agent_chat_native_collection.go#L41-L89) retains generated id; [agent_ucp_binding.go](https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/5019853eea4bb1abf0ef204220d06f711aaf7b83/vscode_tasks_menu_go/internal/server/agent_ucp_binding.go) and [ucp/binding.go](https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/5019853eea4bb1abf0ef204220d06f711aaf7b83/vscode_tasks_menu_go/internal/agentchat/ucp/binding.go) inject binding in ai_context, not unique native invocation id. [python_patch_collect_compat.py:577–617](https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/5019853eea4bb1abf0ef204220d06f711aaf7b83/_patch_lib/python_patch_collect_compat.py#L577-L617) writes request id into receipt.
- [ucr/projection.go](https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/5019853eea4bb1abf0ef204220d06f711aaf7b83/vscode_tasks_menu_go/internal/agentchat/ucr/projection.go) sets both CollectionID and ReceiptID to manifest RequestID; [ucm/registry.go:31–108](https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/5019853eea4bb1abf0ef204220d06f711aaf7b83/vscode_tasks_menu_go/internal/agentchat/ucm/registry.go#L31-L108) reuses C and L by that ID and action index; [agent_ucr_recall.go:139–196](https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/5019853eea4bb1abf0ef204220d06f711aaf7b83/vscode_tasks_menu_go/internal/server/agent_ucr_recall.go#L139-L196) finds ZIP by request identity, requires uniqueness. Two distinct native receipts for same c can therefore alias or make recall ambiguous; verify queue/native full path, not just helper test. This is a source-supported collision risk, not a claimed observed owner incident.
- [agent_chat_collection_flow.go:300–330](https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/5019853eea4bb1abf0ef204220d06f711aaf7b83/vscode_tasks_menu_go/internal/server/agent_chat_collection_flow.go#L300-L330) uses block-local `nativeRequest, bindErr := ...`, then outside that block projects UCR with outer unbound nativeRequest. `agentUCRScopeFromRequest` falls back to workspace/project without owner/session. This can produce unusable or insufficiently scoped C/D/L handles. [agent_chat_native_collection.go:478–497](https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/5019853eea4bb1abf0ef204220d06f711aaf7b83/vscode_tasks_menu_go/internal/server/agent_chat_native_collection.go#L478-L497) injects a second reduced binding before stripping for native execution; confirm and preserve full original server-side invocation binding, not a replacement with missing call/owner/run fields.
Required: separate normalized operation digest (repeat/progress detection) from immutable unique invocation ID and exact receipt/artifact identity. Server assigns IDs, never asks AI. Same logical retry before execution can keep invocation identity; distinct authorized new COLLECT always yields distinct immutable C/L receipt bindings even with same args/source. No rebind of old C/L, no ambiguous archive scan by nonunique request ID; store exact verified artifact pointer and receipt digest locally. Preserve legacy/manual identity and old reference compatibility fail-closed. Fix shadowing, use exact trusted bound scope for projection and recall on both Legacy and Unified, reject missing binding for model-facing reference publication rather than publishing cross-session fallback. Add actual provider-loop test: same c twice with file revision A then B; recall each C/L gives its own old bytes, F refs exact, third session cannot recall either, restart retains bindings. Repeat same shape with changed alias/limits, same request retry and old manual ZIP. Native CLP repeat-shape behavior must still read fresh source, no execution dedupe by program digest. Map to 01.1.3, 03.2, 04.2.3, 07.2.3; reopen contradicted leaves until verified.

**UCP-R02 — P1: correct benchmark corpus and baseline before optimizing.**

[benchmark_harness_test.go:12–80](https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/5019853eea4bb1abf0ef204220d06f711aaf7b83/vscode_tasks_menu_go/internal/agentchat/ucc/benchmark_harness_test.go#L12-L80) calls fixture matched owner corpus but has factual differences vs original 23-path/5-action example (section 5):
- `dir F server/features` should resolve to `server/classes/features`; `dir D .` should be `docs`.
- command has three operands, not six: missing docs/battle_min.c, docs/battle_new.c, docs/battle.asm. Current test asserts argv length 5, correct owner sample length 8.
- checks only endpoints of 23 paths, selected options and counts. `actions := compact["actions"]`, then `reflect.DeepEqual(actions, compact["actions"])` is tautological. Legacy baseline uses the *compiled compact action list*, not an independently authored expected native request.
- Adds project UUID and ai_context to verbose comparison although pre-UCP typed COLLECT already auto-binds project; distinguish actual typed API baseline vs manual legacy upload. Do not count metadata never generated by the model.
Required: independent exact expected native JSON of the original five actions (all 23 paths, full regex strings, flags/limits, patterns and six command operands); compare semantically normalized output for every field, order, default and identity. Keep variants if useful but label synthetic. Pin actual pre-UCP typed request, current compact arguments and final wire; separate original legacy/manual example. Correct claims of 39.5% owner-corpus bytes and any dependent figures, recompute rather than reuse. Existing byte results remain historical only. Map 00.1.3, 10.2.2, A10/11.1.2. No benchmark that passes merely on positive byte difference.

**UCP-R03 — P1: strip remaining response overhead where exact evidence permits.**

[compact_projection.go:225–314](https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/5019853eea4bb1abf0ef204220d06f711aaf7b83/vscode_tasks_menu_go/internal/agentchat/compact_projection.go#L225-L314) uses short-key JSON but may send s/n/v/p/x plus c receipt summary, u UCE catalog, t source text, z full native ZIP locator, g/h/w/k, d; [ucr/projection.go:46–65,171–201](https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/5019853eea4bb1abf0ef204220d06f711aaf7b83/vscode_tasks_menu_go/internal/agentchat/ucr/projection.go#L46-L65) repeats action type/status/count already in bound request. [compact_projection.go:331–332,403–476](https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/5019853eea4bb1abf0ef204220d06f711aaf7b83/vscode_tasks_menu_go/internal/agentchat/compact_projection.go#L331-L332) deliberately keeps raw current-format companion when exact framing cannot verify; bounded truncated/mixed/binary results may therefore retain verbose headers. Acknowledged historical fallbacks must not be force-stripped or interpreted as verified source.
Required: for new verified normal paths, generate one compact result directly from native artifact/evidence before the model budget; one receipt ID, one status, action index implicit type and exact coverage; retain all requested data/errors. If verified scoped C/L recall suffices, omit full ZIP path z; if not, retain only a necessary fallback locator and record why. Avoid repeating same file path across source header, UCE catalog, D dictionary and report; use F/D handles and new mappings once when unambiguous. Omit default false/empty fields only under explicit grammar; never imply success/no mutation from absent state. For clipped results strip only provably complete entries/known wrapper metadata, retain partial evidence or explicit omission and bounded recall, do not leak local-only UCE snapshots or grant unseen coverage. Preserve full native ZIP/TXT, manual compatibility and local UI/history; compact AI export separately if user attaches response files manually. For docs: chunk hash `h` only on wire if truly needed for model-visible validation; backend retains full fingerprint and exact chunk proof. Eliminate repeated sync/catalog prose except explicit full-sync requirements. Rebind exact UCE post-state/coverage using existing OMP proof authority for any format changes. Do not globally shorten arbitrary JSON from source/DB or silently drop payload. Map 07.1, 07.2, 08.2, A01/A02/A07/A10.

**UCP-R04 — P1: minimize generated output and schema with measured dialect, not more features.**

Current UCC c/UCE e are already compact; short-key JSON is good. Remaining opportunity: use shortest unambiguous common verb/positional record, optional typed flags/defaults, native path alias grouping (many files same directory), and receipt/operation short handles. Compare existing c/e to numeric opcode or short positional tuples, compact arrays, one-string JSON versus negotiated freeform *where supported by real provider*. Keep one canonical typed IR/compiler; do not require new runtime or all-numeric grammar if total tokens or repair rate worsens. No generic gzip/base64; no generated Python. Reduce repeated core grammar between UCE policy, collection guidance, tool descriptions and repeated progress/report. Current consent/permission/recovery instructions are necessary, do not remove them without equivalent enforcement/guidance. Help on demand must not add extra calls for common actions. Server-side derivable metadata stays local, user-facing final explanation only when meaningful. Normal success tool result <=40 tokens PATCH, <=10 tokens per status-only action as prior stretch goals (not mandatory if necessary evidence exceeds). Distinguish **model OUTPUT** (generated args/code/progress/reasoning) from **next-request INPUT** (schema/tool result/history). File ZIP bytes and JSON HTTP escaping are neither. Map A07–A10/11.1.2.

**UCP-R05 — P1: finish A10 with reproducible token accounting, no artificial benchmark blockers.**

Reported B100 figures: synthetic UCE args 92.6% fewer bytes, feedback 49%/52%/28% fewer bytes, full Responses/Chat Completions request only 3.6%/3.1%/1.0% smaller. Those pairs intentionally change feedback only, not entire pre-UCP task; do not conflate component size with actual billed token savings. UCC 39.5% and whole request 17.0% are byte measurements and subject to R02 corpus correction. First run local deterministic paired tests with a compatible model tokenizer when available (dev-only optional pinned tokenizer, no runtime dependency; do not label unsupported custom model tokenizer exact). Even without provider credentials, complete independent corpus, fixture equivalence, final-wire field accounting and token estimator provenance, cold/warm/long-history cases, repair/recall/partial/DB/command failure cases. Then provide opt-in real-provider paired benchmark command/workflow for owner using current saved configuration, test-only isolated fixtures, no credential logging or production source mutation, same provider/model/effort/task and limits. Record provider-reported input, cached input, output, reasoning breakdown (only if actually returned), call count, repair count, total task tokens, wall latency and correctness/final tree; distinguish unknown vs zero and avoid double counting reasoning included in output. Separate bytes, local estimated/exact-compatible tokenizer counts, and provider usage. Compare actual generated compact vs legacy arguments, complete turn histories and results. Measure the 60% COLLECT args, 70% redundant schema, 60% redundant results, 90% known path and 90% legacy edit goals on appropriate matched workloads; report unmet target, improve where useful, do not game corpus or hide needed evidence. Owner acceptance separate; no real-provider credentials is a specific verification limitation, not a reason to stop implementable optimizations. No full-suite rerun per small edit; one final impacted regression campaign, mandatory CI unchanged.

### 17.3 Completion checklist and progress

- [x] UCP-R01 — exact scoped invocation/receipt identity and repeated-read recall; both pipelines.
- [x] UCP-R02 — independent owner fixture against the actual pre-UCP typed contract.
- [ ] UCP-R03 — compact-only minimal response/export; safe complete and partial coverage, no repeated metadata.
- [x] UCP-R04 — measured inline pack, numeric/freeform comparisons and stable stripped schema; retained existing positional progress.
- [ ] UCP-R05 — corrected token benchmark, actual provider/quality evidence or explicitly unresolved external verification with reproducible owner procedure.

**Review closure: 3/5.** This is a focused supplement to A10 and affected original leaves, not a second 71-leaf project. Do not report TECHNICALLY_COMPLETE while original technical gates remain open. Owner's real-world test is not counted in technical effort.

**Short continuation prompt:** Read section 17 of HANDOFF 24 at latest main. Fix R01–R05, especially repeat-COLLECT scoped receipt identity and exact matched benchmark, minimize actual model output and provider-visible result overhead without losing evidence. Reuse existing UCE/UCC/OMP, preserve native checks and full local artifacts. No redundant verbose metadata or generated Python. Implement, commit/push main, update checklist/evidence and run final targeted verification. Do not claim token KPI or technical completion without evidence.

**R01 batch evidence (2026-12-02):** New Agent UCP invocations carry a server-assigned native request nonce, separate from the existing progress fingerprint. Legacy no longer shadows the bound request; Unified uses the same principal for publication and lookup, distinct from the owner-workspace ID. The worker strips the existing full private binding only at native egress. C/L persist the exact native ZIP pointer and SHA-256, and new recall never scans archives by request ID. Missing scope fails closed; old scoped handles still use the bounded unique-artifact lookup. Initial focused suite PASS (4.892s); expanded F, variant and retry evidence below.

**R02 batch evidence:** `TestUCPBenchmarkOwnerFiveActionCorpus` compared all action fields and order against independently authored Section 5 JSON, with 23 pack paths, both regexes and six `wc` operands. It caught `search-r` losing `regex=true`; fixed in the existing compiler (explicit `regex=false` still overrides). Baseline is minimal pre-UCP typed `actions` from `a9a0b13dcb`, not the separate manual package with identity. PASS: 1,999 typed / 1,226 compact bytes; tokenizer results below when available.

**R03 batch evidence:** Bound `c` is `C# [D#="dir"] [i:L#[!]]`; outer `s` is the only collection status, `!` means partial, and absent `p`/`x` in a bound receipt mean false. A fully verified PASS companion needs no `z`; incomplete, clipped, historical and unrecognized companions retain fallback locators. Clipped framing compacts only complete verified prefix entries and preserves the remainder. Recall sends exact `t` and `x` only when partial. Manifest chunk digests stay local. Single verified TXT attachment is projected only on provider egress and remains untrusted; mixed/unknown attachments stay raw. Exact UCE binding uses the existing wire proof producer, no change in coverage policy. All agentchat packages PASS; focused server run PASS (8.283s). Repeated path/catalog deduplication and additional mixed/partial fixture verification remain open.

**R04 batch evidence:** Same owner actions verified for both old block and `pack path1 path2` inline form; both use the same parser, limits and native validation. `o200k_base` (tiktoken 0.12.0): typed 518, block UCC 402, inline 377 (27.2% below typed, 6.2% below block); raw freeform 370 tokens but not negotiated and not enabled. Keep existing c/e and permissions; compact schemas no longer duplicate grammar in property descriptions. Focused compact contract/benchmark tests PASS. The 60% COLLECT argument target is unmet for this workload.

### 17.4 Reproducible measurements and remaining gates

Code on `main`: R01 `6e27ce04a`, R02 `972719829`, R03 `fd8f05a2a`, R04 `791d56f70`; this follow-up extends native regression coverage and adds local and owner-opt-in benchmarks. `TestUCPRepeatedNativeReceipt` uses actual queue/native worker in both orchestration modes: same `c` at two revisions, C/L/F recalls, D alias with limits, independent invocation/ZIP digest, persisted reload, foreign scope denial, and Legacy idempotent same-request admission. Old scoped/manual ZIP fixtures remain readable through the bounded legacy lookup. New bound wire uses F for the pack body label when its exact path is already in the UCE catalog; canonical proof and catalog remain untouched. Native report bodies remain exact, including their own headers; known complete framing is compacted, unknown/mixed and truncated fragments conservatively remain. R03 stays open for further mixed/report-path overhead without weakening proof.

Final impacted Go campaign PASS: server 22.546s; all selected agentchat packages PASS. Covered native worker C/L/F/alias/idempotency and altered ZIP denial, 150 MiB targeted COLLECT, post-mutation coverage fence, manual/old recalls, wire proof, bounded projection and docs/repair selectors. Full 661.944s server run above is historical, not rerun here. Syntax check for the tokenizer script PASS; both encodings ran locally. External provider benchmark skipped by default.

Run from the repository root: `uv run scripts/benchmark_ucp_tokens.py`, optionally `--encoding cl100k_base`. The optional dev dependency is pinned to `tiktoken==0.12.0`; no runtime dependency. Counts are exact for the reported encoding and decoded fixture strings, not a claim about custom models, per-provider framing/cache, billing, or model-generated real-provider completions. The request counts concatenate decoded instructions, JSON tool descriptors, history/arguments/results (no HTTP string escaping); cold/warm/long are replay fixture sizes, not actual cache states. Local measured `o200k_base`:

| Component | Typed/previous | Compact | Reduction |
|---|---:|---:|---:|
| Owner COLLECT args (23 paths, 5 exact actions) | 518 | 377 | 27.2% (unmet 60%) |
| Tool schema | 1,568 | 199 | 87.3% |
| Result PASS / partial / repair | 112 / 116 / 49 | 38 / 48 / 41 | 66.1% / 58.6% / 16.3% |
| SELECT / command failure / recall fixture | 118 / 118 / 32 | 44 / 46 / 10 | 62.7% / 61.0% / 68.8% |
| Responses cold / warm replay / long replay | 3,492 / 3,630 / 6,643 | 632 / 689 / 1,839 | 81.9% / 81.0% / 72.3% |
| Chat Completions cold / warm replay / long replay | 3,514 / 3,652 / 6,665 | 629 / 686 / 1,836 | 82.1% / 81.2% / 72.5% |
| Known path operand | 16 | 3 | 81.2% (unmet 90%) |
| Synthetic edit metadata/control, not executable legacy baseline | 526 | 74 | 85.9% (does not establish legacy edit 90% gate) |

The numeric opcode candidate was 375 vs 377 tokens (0.5%) without dialect teaching or repairs; not adopted. The second encoding also measured owner args at 511 → 381 (25.4%) and schema at 1,435 → 194 (86.5%).

Owner opt-in (select an existing saved local Agent configuration and a tool-capable model; sends only synthetic instructions and a one-file synthetic fixture, never production file contents or a model-requested command):

```bash
cd vscode_tasks_menu_go
TASKDECK_UCP_SEND_SYNTHETIC=1 \
TASKDECK_UCP_CONFIG_WORKSPACE=/absolute/path/to/config-workspace \
TASKDECK_UCP_PROVIDER=provider-id TASKDECK_UCP_MODEL=model-id \
go test ./internal/server -run '^TestUCPProviderPairedBenchmark$' -count=1 -v -timeout=13m
```

Harness holds saved provider/model/effort/output cap fixed; typed and compact arms each repeat once. It logs usage/calls/repairs/latency, verifies the generated action and exact final answer, and checks that the isolated fixture is unchanged. `null` means unreported; cached input and reasoning are reported separately, not added to total again. No credentials or raw payloads in output; normal provider transport and endpoint policy apply. This opt-in read-only fixture is a starting comparison, not a substitute for matched owner COLLECT and executable edit workflows. The real-provider arms were not run in this session; A10/11.1.2 and R05 remain open.
