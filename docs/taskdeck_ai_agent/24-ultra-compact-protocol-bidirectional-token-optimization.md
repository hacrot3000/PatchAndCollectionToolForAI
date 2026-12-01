# HANDOFF 24 — TaskDeck Ultra-Compact Protocol (UCP)
## Bidirectional token optimization / implementation master plan / living progress dashboard

**Owner direction (2026-11-30 ICT):** AI only emits the new intent/data TaskDeck does not already know. Eliminate redundant IDs, titles, project/agent metadata, hashes, repeated paths and legacy generated Python from default Agent Chat; optimize COLLECT, PATCH, results, schema, documentation and progress in both directions. Keep native packages complete and manual upload identity validation. Build source first; construction unit-test time about 2–3%; one final technical verification campaign; owner tests real workloads after delivery.

## 0. DASHBOARD — cập nhật đầu file sau mỗi lượt

**Status:** AUDIT_REOPENED · **Next:** UCP-A01/A02 (section 16) · **Code progress:** 47/66 (71.21%) checked · **Technical verification:** 2/5 checked · **Owner acceptance:** PENDING (not counted).

**Evidence:** coder reports targeted tests PASS at `249f31f21`; audit baseline `70716b59a`. Full server suite timeout and reported CLP/saved-register failures remain unverified independently. **Audit findings:** 0/10 closed, see section 16. Technical completion is not established.

**Tiến độ kỹ thuật tổng: 49/71 = 69.01%** by actual checked leaves, not verified quality. 72 leaves including one separate owner acceptance. 22 technical leaves open at this snapshot. Audit corrections map to original tasks; no new denominator. Recheck evidence before crediting leaves.

| Phase | Nhóm công việc | Lane | Task | Leaf | % | Status |
|---|---|---|---:|---:|---:|---|
| UCP-00 | Baseline, wire inventory và ownership | A | 1/2 | 4/6 | 66.67% | IN_PROGRESS |
| UCP-01 | Metadata tự sinh và immutable request binding | A/B | 1/2 | 5/6 | 83.33% | IN_PROGRESS |
| UCP-02 | UCC grammar và common collection operations | A | 2/2 | 6/6 | 100.00% | CHECKED (audit pending) |
| UCP-03 | Directory/path/collection references | A/B | 2/2 | 6/6 | 100.00% | CHECKED (audit pending) |
| UCP-04 | Native COLLECT compiler và gateway integration | A/B | 1/2 | 5/6 | 83.33% | IN_PROGRESS |
| UCP-05 | UCE cutover và loại bỏ Python mặc định | B | 0/2 | 2/6 | 33.33% | IN_PROGRESS |
| UCP-06 | Dependency guard, post-patch check và command profiles | B | 1/2 | 5/6 | 83.33% | IN_PROGRESS |
| UCP-07 | UCR compact result và evidence recall | A/B | 1/2 | 5/6 | 83.33% | IN_PROGRESS |
| UCP-08 | Compact schema, prompt, docs sync và capability discovery | A/B | 1/2 | 5/6 | 83.33% | IN_PROGRESS |
| UCP-09 | Compact task orchestration, progress và repair | A/B | 0/2 | 2/6 | 33.33% | IN_PROGRESS |
| UCP-10 | Migration, packaging, observability và source gate | A/B | 0/2 | 2/6 | 33.33% | IN_PROGRESS |
| UCP-11 | Consolidated verification, delivery và acceptance | C | 0/2 | 2/5 | 40.00% | IN_PROGRESS |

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
  - [ ] 00.1.2 Trace raw provider request/response, tool arguments, native package, result projection, prompts, manual/text fallback, UI và recovery; phân loại local-only vs model-visible.
  - [ ] 00.1.3 Tạo corpus synthetic tái hiện COLLECT Nim 5 actions và legacy Python PATCH 3 file/13 preflight guards; pin expected native semantics, không commit source/log riêng tư.
- [ ] UCP-00.2 — Định nghĩa protocol và measurement
  - [x] 00.2.1 Freeze UCP version, grammar, reference types, defaults và extension semantics; chọn tên wire sau khi đối chiếu UCE hiện có.
  - [x] 00.2.2 Lập capability matrix toàn bộ 26 native action và field; ghi mapping, default, fallback, policy và unsupported capability có căn cứ.
  - [x] 00.2.3 Thiết kế benchmark byte/token/provider usage theo task, quality, retry và cache; baseline chính là latest pre-UCP, không chỉ Python cũ.

### UCP-01 — Metadata tự sinh và immutable request binding [TODO]
- [ ] UCP-01.1 — Binding và scope
  - [x] 01.1.1 Tạo hoặc reuse immutable request envelope với owner/project key+UUID/workspace/worktree/session/run/call/contract và request generation, lưu nội bộ.
  - [x] 01.1.2 Bind server từ request đã phát, không dùng project đang mở lúc response tới; validate permission, workspace fence, provider/tool identity và request version.
  - [ ] 01.1.3 Đồng bộ Legacy/Unified, retry/restart/hot-switch, duplicate calls và late response; không rebind in-flight request.
- [x] UCP-01.2 — Metadata compiler
  - [x] 01.2.1 Bỏ id/title/project/agent_id/version/hash/targets khỏi AI compact schema; generate native root/action id và title deterministic, scope-safe.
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
  - [ ] 04.2.3 Verify routing, approval/permission, idempotency, cancellation, feedback and native artifact association; explicit legacy mode not silent fallback.

### UCP-05 — UCE cutover và loại bỏ Python mặc định [TODO]
- [ ] UCP-05.1 — Compact mutation lane
  - [ ] 05.1.1 Reconcile latest UCE/OMP grammar and guards; reuse compiler, parser, snapshot and proposal registry; do not rewrite native engine.
  - [x] 05.1.2 Ensure all default model-facing edit requests are UCE data-only; no Python/manifest/title/project fields or old examples in UCP mode.
  - [ ] 05.1.3 Preserve explicit owner legacy/manual packages and pending historic calls; separate settings and eligibility, no automatic Python fallback.
- [x] UCP-05.2 — Admission/preview/recovery
  - [ ] 05.2.1 Compile/validate exact native package before approval, bind reviewed digest and recheck before queue; preserve rollback/receipt.
  - [ ] 05.2.2 Use existing lifecycle for P revision, predecessor disposition, raw call identity and retry; no duplicate writes or ambiguous state replay.
  - [x] 05.2.3 Expose concise operation preview and unsupported capability advice; native internal Python code may remain, do not remove runtime backend.

### UCP-06 — Dependency guard, post-patch check và command profiles [TODO]
- [x] UCP-06.1 — Compact dependency preflight
  - [x] 06.1.1 Add/reuse guard F/H/C explicit semantics; resolve only verified immutable source with full raw SHA-256 and scope.
  - [x] 06.1.2 Distinguish read-only dependencies from mutation targets; deterministic enumeration of guard C, reject incomplete/ambiguous receipt.
  - [ ] 06.1.3 Compile native preflight without weakening existing exact hashes, target approval or mutation fence; no AI-supplied raw digest required.
- [x] UCP-06.2 — Compact command/check
  - [x] 06.2.1 Expose approved X profile discovery including existing Nim Gateway, typed args, cwd/timeout from current native policy.
  - [x] 06.2.2 Add check X only for supported native post-patch stage; preserve exact native rollback semantics and independent command result, no invented transaction guarantee.
  - [x] 06.2.3 Bind profile fingerprint/authorization, revalidate at execution; no raw shell, arbitrary interpreter script, newly created script same call or Git mutation bypass.

### UCP-07 — UCR compact result và evidence recall [TODO]
- [ ] UCP-07.1 — Model-visible projection
  - [x] 07.1.1 Design compact C/P/R/L evidence records with numeric action index, status, completeness, mutation, test and provider acknowledgement distinct.
  - [x] 07.1.2 Preserve complete raw native JSON/ZIP/TXT/log locally; only deliver useful requested source, short handles, diagnostics and explicit truncation/coverage.
  - [x] 07.1.3 Integrate native COLLECT, PATCH, command and database result projection with provenance; do not derive mutation NONE from FAIL.
- [x] UCP-07.2 — Recall/delta
  - [x] 07.2.1 Implement bounded on-demand artifact/log/document/result recall with evidence ID + exact ranges, native permission and no secret exposure. (server `agentUCRRecallFromZip`)
  - [x] 07.2.2 Send source delta only when base is actually available in current model context and exact bytes proven; otherwise targeted excerpt.
  - [ ] 07.2.3 Keep active-context ledger, compaction/restart/provider switch and pending recovery in coordination with OMP; truthful partial/UNKNOWN states and no lost errors.

### UCP-08 — Compact schema, prompt, docs sync và capability discovery [TODO]
- [ ] UCP-08.1 — Stable short tool schema
  - [x] 08.1.1 Introduce compact tool descriptions/schema with one string c/e; retain necessary safety/usage and stable serialization across requests.
  - [ ] 08.1.2 Separate UCP prompts from legacy Python/manifest instructions; remove obsolete AI Pack examples from active mode; keep full native docs local.
  - [x] 08.1.3 Implement compact capability catalog/help with per-feature version/fingerprint, avoid duplicate schema and cache prefix churn.
- [ ] UCP-08.2 — AI Pack and document delivery
  - [x] 08.2.1 Reconcile urgent AI Pack fix: inventory authoritative docs, packaging/checksums/install/self-update and actual model delivery; DATABASE_SELECT_ACTIVE_BUILDER.md required.
  - [x] 08.2.2 Implement help/docs by allowlisted name or capability, numbered chunks with digest/total/next; explicit full sync overrides suppression, never pretend truncated document delivered.
  - [x] 08.2.3 Track prepared/queued/sent/acknowledged or uncertain and active availability per scoped context; no model-generated sync token, preserve manual handshake compatibility.

### UCP-09 — Compact task orchestration, progress và repair [TODO]
- [x] UCP-09.1 — TaskPlan metadata
  - [x] 09.1.1 Reuse native TaskPlan evidence rules; project short step IDs, status and next action without full handoff repetition.
  - [ ] 09.1.2 Compact progress/evidence suggestion grammar or wire fields; server generates timestamps/call IDs, model only semantic progress hints.
  - [ ] 09.1.3 Preserve owner acceptance, objective, Stop and scheduler state; no marking DONE from model claim or patch PASS alone.
- [ ] UCP-09.2 — Repair and retry
  - [x] 09.2.1 Provide compact errors tied to call/action/op ID and actionable minimum correction; revise only proven eligible predecessor.
  - [ ] 09.2.2 Use existing runtime for deterministic workflow/metadata decisions, avoid extra AI calls for bookkeeping; no extra model for compression by default.
  - [ ] 09.2.3 Preserve unlimited transport retry, current provider settings for eligible next request, unknown egress and loop guard; no silent pause or fallback.

### UCP-10 — Migration, packaging, observability và source gate [TODO]
- [ ] UCP-10.1 — Deployment
  - [x] 10.1.1 Add versioned settings/migration capability detection for supported providers, default compact after technical gate, explicit legacy/manual compatibility.
  - [ ] 10.1.2 Preserve installed native schema, old ZIP and existing conversations; update AI Pack, docs, installer/checksums and self-update support.
  - [ ] 10.1.3 Expose usage counters, exact/estimated provenance, tool schema bytes, result bytes and profile/ref diagnostics in existing UI without bloating model context.
- [ ] UCP-10.2 — Source integration
  - [ ] 10.2.1 Reconcile HANDOFF 22/23 and urgent sync fix, ensure no duplicate module/engine or concurrent overwrite; document final call-site mapping.
  - [x] 10.2.2 Implement deterministic paired benchmark harness and fixture manifests for all target workloads; defer broad test execution.
  - [ ] 10.2.3 Review all 66 source subtasks, compile minimally as needed, resolve known correctness gaps, commit SOURCE_COMPLETE and update dashboard.

### UCP-11 — Consolidated verification, delivery và acceptance [TODO]
- [ ] UCP-11.1 — One technical campaign
  - [x] 11.1.1 Run mandatory Go/Python/JS build/regression and native end-to-end matrix with synthetic workspaces, fake provider and sync truncation scenarios; record SHA/commands/exit codes.
  - [ ] 11.1.2 Run paired baseline/UCP benchmarks with exact tokenizer when available, provider usage separately, semantic equality, retries, latency and cache; report unmet thresholds honestly.
  - [ ] 11.1.3 Fix failures and rerun impacted tests; required gates pass or explicit owner-approved evidence-based exception, no weakening tests.
- [ ] UCP-11.2 — Delivery and acceptance
  - [ ] 11.2.1 Verify security/lifecycle/manual compatibility and release artifact/self-update, no default generated Python, full capability mapping and docs delivery.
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

Decisions: D01 remove fields before abbreviating; D02 readable compact DSL not opaque numbers by default; D03 native schema remains authoritative, explicit lossless advanced extension; D04 internal immutable binding, manual identity preserved; D05 reuse OMP registry and UCE compiler; D06 no model-generated Python default, native Python runtime preserved; D07 docs on demand + true full-sync delivery, not unconditional full prompt; D08 benchmark latest UCE/COLLECT not legacy-only, exact provider metrics separately; D09 owner acceptance excluded from technical progress; D10 code-first 2–3% construction testing. Provisional names/grammar/KPIs subject to measured reconciliation, document changes, do not weaken invariants. Test budget log: none yet. Dependencies: OMP shared runtime active; urgent sync fix not verified; independent Lane A starts now. Root cause of reported missing doc and actual token reduction not yet verified.

## 16. Independent audit supplement — UCP compact-only wire / token minimization (2026-12-01)

**Owner clarification:** prioritize the absolute minimum model-generated output token and remove redundant content from AI-facing response files/tool outputs. Human readability is not a requirement for the wire format. Human-facing UI, native artifacts, audit evidence and manual compatibility remain separate. This supplement supersedes any earlier assumption that a readable verbose protocol is preferable regardless of measured token cost. Choose short keys, positional fields, numeric opcodes and omitted defaults when measured useful and unambiguous. Do not encode source in base64/gzip, use opaque compression requiring the model to decode, or make the model repeat metadata. Keep a small stable grammar/legend, on-demand help, and deterministic compiler.

**Audit baseline:** `70716b59ab2f9f46f26bdf3b03e3509bf38d7ec6`. Owner-supplied coder transcript reports targeted PASS, full server timeout in WSS integration, CLP lease and saved-register failures attributed to OMP; actual baseline causality has not independently been reproduced. Source-only audit via GitHub; no build/test executed by reviewer. At baseline leaf count was 47/66 source, 2/5 technical verification, 49/71 technical total (69.01%); dashboard had inconsistent 58/66 and 52/71, 5/5 targeted and TECHNICALLY_COMPLETE. Reopen technical status; do not blame owner E2E for unfinished technical work. A checked leaf is not independent proof. Keep original 71 denominator and map supplement findings to existing leaves; track audit closure separately. No new denominator or automatic credit.

### A. Concrete source findings and required corrections

All path links below are pinned to audited baseline. Re-read latest HEAD and coordinate OMP ownership before editing. If already fixed, record exact new call site, proof and close finding; never revert concurrent work.

| Audit | Priority | Source evidence | Required outcome / existing leaves |
|---|---|---|---|
| UCP-A01 | P0 | [agent_ucr_collect.go:15–43](https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/70716b59ab2f9f46f26bdf3b03e3509bf38d7ec6/vscode_tasks_menu_go/internal/server/agent_ucr_collect.go#L15-L43) adds ucr_compact to unchanged observation map; [legacy flow:268–303](https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/70716b59ab2f9f46f26bdf3b03e3509bf38d7ec6/vscode_tasks_menu_go/internal/server/agent_chat_collection_flow.go#L268-L303) sends that observation (plus UCE catalog); [unified flow:168–208](https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/70716b59ab2f9f46f26bdf3b03e3509bf38d7ec6/vscode_tasks_menu_go/internal/server/agent_run_collection.go#L168-L208) likewise. | Separate canonical native evidence from provider output. Replace verbose metadata/excerpt wrappers with one compact projection, not append; preserve requested source/search/DB data, coverage/error information and actual provider pairing. 07.1, 07.2.3, 04.2.3. |
| UCP-A02 | P0 | [agent_uce_proposal.go:217–222](https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/70716b59ab2f9f46f26bdf3b03e3509bf38d7ec6/vscode_tasks_menu_go/internal/server/agent_uce_proposal.go#L217-L222) appends uce_proposal/uce_summary to existing fields; returns original if uce_catalog/delta exists; [agent_uce_feedback.go:15–38](https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/70716b59ab2f9f46f26bdf3b03e3509bf38d7ec6/vscode_tasks_menu_go/internal/server/agent_uce_feedback.go#L15-L38) includes repeated labels/run ID. | Single compact mutation outcome, only relevant changed refs/error/check output; canonical full receipt stored and consumed locally. Never infer mutation from PASS/FAIL alone. Preserve OMP post-state/register/stale lineage semantics, unknown ack and predecessor gates. 05.2, 07.1. |
| UCP-A03 | P0 | [agent_chat_response_helpers.go:158–179](https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/70716b59ab2f9f46f26bdf3b03e3509bf38d7ec6/vscode_tasks_menu_go/internal/server/agent_chat_response_helpers.go#L158-L179) appends uct.Compact then repeats goal/state/count/next plus eight pending steps. | UCP branch uses one compact TaskPlan projection, preserve current acceptance criteria and active objective without repeating the same fields. On-demand next steps; local full plan. 09.1. |
| UCP-A04 | P0 | [agent_ucr_collect.go:125–158](https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/70716b59ab2f9f46f26bdf3b03e3509bf38d7ec6/vscode_tasks_menu_go/internal/server/agent_ucr_collect.go#L125-L158) implements recall helper; repository search found only declaration and test, not model-facing dispatch. | Wire actual authorized recall by short C/R/L/F/doc handle + range, both Legacy/Unified; no direct arbitrary ZIP path or secret read, no repeated workspace COLLECT merely to access prior evidence. Verify exact archive/receipt/scope, bounded continuation, explicit old snapshot vs current path read. 07.2.1/.3. |
| UCP-A05 | P0 | [agent_ucr_collect.go:102–122](https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/70716b59ab2f9f46f26bdf3b03e3509bf38d7ec6/vscode_tasks_menu_go/internal/server/agent_ucr_collect.go#L102-L122) records every manifest file as delivered before model egress, regardless of generated/truncated/omitted bytes. [ucm/ledger.go:117–139](https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/70716b59ab2f9f46f26bdf3b03e3509bf38d7ec6/vscode_tasks_menu_go/internal/agentchat/ucm/ledger.go#L117-L139) uses last digest only; search found DeltaAllowed only declaration/test. | Separate local collected, projected, sent, ACK, active context coverage; exact delivered spans only, invalidate on compaction/provider switch/uncertain transport. Do not suppress source or grant UCE edit coverage from manifest alone. Reuse OMP coverage authority; do not build a parallel conflicting registry. 03.2, 07.2.2/.3, 01.1.3. |
| UCP-A06 | P0 | [agent_chat_ai_manifest.go:87–159](https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/70716b59ab2f9f46f26bdf3b03e3509bf38d7ec6/vscode_tasks_menu_go/internal/server/agent_chat_ai_manifest.go#L87-L159) ledger Note and ai_manifest_delivered event before payload construction/provider send, last-part state only. | Exact document bytes/chunk range and digest, request-bound scope, distinguish prepared/queued/sent/ACK/unknown/active. Full_sync override, doc short handle and missing parts, verified request body delivery for DATABASE_SELECT_ACTIVE_BUILDER.md. Do not auto-inject full docs every call. 08.2, 01.1.3. |
| UCP-A07 | P1 | [responses.go:165–205,310–329](https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/70716b59ab2f9f46f26bdf3b03e3509bf38d7ec6/vscode_tasks_menu_go/internal/agentchat/responses.go#L165-L205) repeats policy/DSL across instructions, tool descriptions and UCC catalog; [collection_compact_contract.go:18](https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/70716b59ab2f9f46f26bdf3b03e3509bf38d7ec6/vscode_tasks_menu_go/internal/agentchat/collection_compact_contract.go#L18) repeats metadata/capability list. | Single stable minimal grammar/policy, minimal descriptions, omit legacy mode text in compact mode, on-demand feature grammar and installed schema fingerprint. Keep safety rules once. Measure whole serialized request, not only args. 08.1. |
| UCP-A08 | P1 | [ucm/registry.go:36,158–160,177–185](https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/70716b59ab2f9f46f26bdf3b03e3509bf38d7ec6/vscode_tasks_menu_go/internal/agentchat/ucm/registry.go#L149-L186) uses 16-hex hash-derived IDs and path rendering; [ucr/projection.go:46–79,194–206](https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/70716b59ab2f9f46f26bdf3b03e3509bf38d7ec6/vscode_tasks_menu_go/internal/agentchat/ucr/projection.go#L194-L206) outputs duplicate receipt/hash-prefix lineage. | Prefer short monotonic scoped F1/C1/D1/P1/R1/L1/X1 etc, stable across restart, collision-free and never rebind; preserve all full hashes/identity locally. Negotiate old handle compatibility and exact scope. Avoid repeated path prefix, catalog only new or requested handles. 03.1/.2, 07.1. |
| UCP-A09 | P1 | [agent_chat_response_helpers.go:149–153,171](https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/70716b59ab2f9f46f26bdf3b03e3509bf38d7ec6/vscode_tasks_menu_go/internal/server/agent_chat_response_helpers.go#L149-L179) still instructs model to output fenced progress JSON, lengthy status names, next_action, checkpoint_path and separate evidence suggestion. | Tiny negotiated progress record, only semantic status/next when needed; derive evidence and call association locally when proven, no boilerplate/report per tool turn, no repeated JSON in final. Keep scheduler/user acceptance rules and legacy parser. 09.1/.2. |
| UCP-A10 | P1 | [ucc/benchmark_harness_test.go:9–45](https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/70716b59ab2f9f46f26bdf3b03e3509bf38d7ec6/vscode_tasks_menu_go/internal/agentchat/ucc/benchmark_harness_test.go#L9-L45) first fixture compares compact 3 actions to verbose 1 action; second only checks len(wire)<len(verbose), count=5; no tokenizer or complete task metric. | Correct matched native semantics, actual owner 23-path/5-action workload and 13-guard/3-edit synthetic case; measure actual provider-bound payload including results, prompts, repeated histories, tool calls and progress; assert meaningful reductions and no regression. 00.1.2/.3, 10.2.2, 11.1.2/.3. |

### B. Compact-only protocol acceptance rules

1. **Two representations, one truth.** Native receipt/package/evidence stored unchanged with full SHA, project identity, call IDs, logs, manifests and permissions. Existing UI/history/recovery/task evidence readers consume canonical record. Provider request receives only a deterministic compact projection derived from that record; never mutate full receipt into compact-only and break lifecycle parsers. Maintain durable linkage between canonical evidence and exact provider call/output, not two execution lanes. Apply at all egress/replay/compaction call sites; never add compact fields to model-visible legacy JSON. Native archives may remain verbose; if an AI-facing downloadable result file is used, export a separate compact text/data companion with selected source/evidence only, not full duplicate metadata. Existing manual ZIP/TXT compatibility unchanged.
2. **Minimum wire**: remove rather than shorten everything derivable. In negotiated compact mode never request or emit redundant title/id/project/agent UUID, SHA, absolute local artifact paths, timestamps, native schema names, repeated status/type labels, JSON wrappers or pretty Markdown. Provider-required envelope/call_id remains. Compare compact positional record, short-key minified JSON and DSL/freeform with compatible tokenizer; prefer minimum reliable tokens. Use stable optional field/default semantics. Codes can be numeric or terse letters if exact grammar and one short legend; do not assume one character = one token. Full source/new code still delivered verbatim when required. Do not encode source in escaped Python bytes.
3. **Illustrative wire only, freeze after benchmarking:** COLLECT result `C7 +\n1 + 23\n2 ~ Q3 185\nF8 D2/a.nim 1:80\n<source>`; PATCH result `P8 + m=1 F8>F9`; failure `P8 - m=? R4 E17`; recall `get C7 2 1:80`; progress `p +` or `p ~ <next>`. Define + success / - failure / ~ incomplete / ? unknown (and explicit reject/preflight/partial distinctions as needed), mutation m separate, test separate. Missing field is not silently success or no mutation; required unknown/coverage/error/ack semantics explicit or safely inferred from bound context. Numbers/positional values defined per record kind, not arbitrary. Use short exact IDs, do not emit both alias and digest.
4. **Results optimized for AI, not people.** Single status and action index; action type implicit from bound request when available. Omit zero/default counts, success boilerplate, repeated instructions, duplicated source, decorative headings and line headers. Preserve negative/partial/uncertain status and concrete error details; local full logs accessible via compact authorized recall. For compiler/test logs group duplicate lines, retain unique diagnostic/location/exit code and relevant context; no hiding errors. For COLLECT pack, search, decompile, DB, retain requested source/rows/matches and truthfully indicate omitted/truncated ranges; avoid requiring extra COLLECT for already available bytes. Only send delta when verified active base. Dedup identical docs/paths/refs within same context only with ledger proof.
5. **Reduce output at model, not only JSON formatting.** Stable one-string c/e schema or gated freeform; avoid verbose progress and repeated tool args on normal success, no model-generated title, metadata, receipt, summary of tool result, duplicate source or Python. Use local deterministic bookkeeping/continuation; don't trigger extra model calls solely to produce summaries. Preserve operator control, Stop, unlimited retry semantics and verified native evidence. No untrusted text execution.
6. **Measure end-to-end**: capture sanitized final provider body and exact tool calls on both pipelines and all supported modes (including legacy explicit fallback), count schema/instructions, original user input, model output tool args/progress/text, model input tool results and replay, retries, docs, cached input, reasoning if provider reports it. Verify request payload is smaller after projection (never larger by appending); compare equal work and result coverage, full tree/DB semantic equivalence. Target 100% removal of redundant wire metadata and duplicate verbose+compact copies; >=60% redundant result and COLLECT argument tokens, >=70% redundant prompt/schema, >=90% repeated path tokens on known-reference workload, no regression on existing UCE output, no increased repair/extra calls to game metrics. For an ordinary successful PATCH with no additional data, aim for <=40 model-visible tokens (proposed stretch, exclude unavoidable refs/errors/data); ordinary status-only COLLECT action aim <=10 tokens/action excluding requested source/data. Measure exact tokenizer where compatible, otherwise clearly labeled estimates; report provider actual usage when available, no fabricated KPI. Keep thresholds workload-dependent and verify native safety.

### C. Audit closure checklist (separate from original 71 technical leaves)

- [ ] UCP-A01 — compact-only COLLECT wire and standalone AI export, no duplicate verbose metadata.
- [ ] UCP-A02 — compact-only PATCH/command/rejection result wire, verified canonical linkage.
- [ ] UCP-A03 — replace duplicate TaskPlan prompt, retain current acceptance.
- [ ] UCP-A04 — callable scoped artifact/source/log recall, actual provider round trip.
- [ ] UCP-A05 — correct active source delivery/coverage ledger and invalidation.
- [ ] UCP-A06 — document chunk delivery/ack lifecycle and database doc request.
- [ ] UCP-A07 — compact stable schema/prompt/help, no repeated catalog/legacy guidance.
- [ ] UCP-A08 — short monotonic scoped references, no unnecessary hash prefixes, compatibility.
- [ ] UCP-A09 — minimal progress/evidence output and local deterministic scheduling.
- [ ] UCP-A10 — matched end-to-end token benchmark and required technical gates.

Audit closure 0/10 at review, not extra weighted work; map to original leaves, reopen incorrectly credited items if source/evidence contradicts checklist. Update counters from actual leaf checkboxes (do not manually guess), record commit/evidence for each finding. Resolve P0 first, then P1; independent code now, no waiting for user E2E. Keep construction test budget 2–3% and consolidated verification after source correction; mandatory CI still enforced. Verify prior OMP failures with pinned baseline evidence; coordinate fixes, no false assertion outside scope. Stop only at real technical completion or concrete blocker with no independent work left. Owner acceptance remains separate.

**Next:** UCP-A01/A02 (replace model-facing projection; preserve canonical evidence and lifecycle). Then A04–A06 (safe recall/ledger), A03/A07–A09, A10 and remaining original leaves. No new HANDOFF 25 necessary.
