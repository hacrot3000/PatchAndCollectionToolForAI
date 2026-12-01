# HANDOFF 23 — Oh My Pi Upstream Integration for TaskDeck UCE

> **Living master plan / progress dashboard / implementation handoff.** Owner-approved direction: selectively reuse Oh My Pi algorithms in UCE, maintain a pinned upstream checkout and a repeatable update/port workflow. Do not fork or replace TaskDeck's agent/native PATCH runtime. HANDOFF 22 is being implemented independently; do not edit its source modules concurrently. Code first, limited unit tests during construction (3–5% of time), consolidated testing at the end; owner performs real-world acceptance after technical delivery.

## 0. DASHBOARD — cập nhật ở đầu mỗi lượt bàn giao

**Cập nhật:** 2026-12-01 ICT · **Trạng thái:** PRIORITY_UCP_INTEGRATION (source feature-complete; stabilization reopened) · **Next:** P0/P1 integration stabilization below, then resume 07.1.1/09.1.3/10.2.3. No speculative features or repeated full CI.

**Tiến độ tổng thể: 63/72 subtask = 87,50%** (Lane A 21 + Lane B 42; further source work in progress). **UCE runtime implementation: source-ready pending evidence and regression disposition · Consolidated technical verification: 0/6 checklist credit · User acceptance: pending.**

**Priority stabilization checkpoint (2026-12-01):** B86 `6372228fd36a9af058e8df6275fd129e7210d2ce` verified native compact 150 MiB UNKNOWN recovery, native range Legacy/Compact and all six Legacy PATCH mutation cases PASS. One legacy incident assertion still FAIL; B87 source fix below. Section 15 remains open.

**Latest Lane B source checkpoint reviewed:** `c805b05ad4e3d984962f9693a7f6bb9c6d198dd9` (B74 source readiness audit). B57 `6316cb10ce3a139b31ca5faa0a59547899deea39` port-map reconciliation and shared reference closure. B56 automatic CI UCE/contextcompact PASS; core integration FAIL; B57 new fixture not executed. B58 harness committed at `131e6665a4ccb86470b75507e9ea7c7c32538612`; B59 package fallback committed at `a78ea23d72509a49bb841e21c7390da6db240a30`; B60 dependency reconciliation committed at `1a9ab81cb38c91843a60bf489c068ea494d1a52b`; B61 final queue binding committed at `7a03c92b3ebe18a126ccd68ba766b506c328afe2`; B62 `b8a40c783dca3c4abef21616163a6a6f3d613041` focused migration and native boundary PASS ([46578860865](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46578860865)); overall CLP20/provider gates FAIL. B63 `a024325a4d8f7fae97a477904b53af3ce473cdbf` closes 10.2.1; automatic CI [46579590260](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46579590260) UCE, focused native, synthetic projection and failed-queue/provider-selection PASS; CLP20 core FAIL. B64 `2ea34cc37014f855f0d8ed46fb05c506103cfc53` adds pinned cross-revision fixture runner. B65 `9dab08412cc035d62638861031788885637cf208` slip tests PASS; paired verification [46584126306](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46584126306) baseline FAIL/candidate PASS; B66 `d970822f5c286e83c5eab25ee71115d65c4bbb59` paired benchmark PASS [46591559588](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46591559588); whole-request byte regression remains. B68 `2168f91303a8c1ed907514affd4e5a4259ef50a1` compact canonical policy; paired CI at initial 0fcfffd PASS with 1051-byte reduction against B66 on both workloads. B69 `dbd6ead8c0bb2531089ae1e5a107bf80b9b24c5e` scoped CI PASS [46593376421](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46593376421); B70 `8c0c405b6a23c63b9a22ec3e34312954611ecb38` fixes historical policy and saved-register proof; B71 `d969ef23acf3355f3c62896c699a8e9ef21eeb92` UCE race PASS [46594586355](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46594586355); B72 `d2ac33f6924e1c7651d069f9feb053d806684af6` native lifecycle step PASS; B73 `c1d91cc9843b27557417958bf1b14337150d4c26` adds offline provider-reported interval comparison. B74 `c7c36a1589bd0547c837858074b9ffec66f8131b` paired CI PASS [46597102819](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46597102819); B75 preserves exact post-state receipt binding through shared projection.

**Lane A source commit verified on remote main:** `cec01ead180bec3cce1e91e757694dfdb51c6cec` · [CI checkout/fixture receipt](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46357246507) (tested tooling at `e05cce9060c58abaac9a3dc7a66783a8075a3684`; optional later Rust adapter uncompiled).

| Chỉ số | Hoàn tất | Tổng | % |
|---|---:|---:|---:|
| Phase hoàn tất | 8 | 12 | 66,67% |
| Task hoàn tất | 19 | 24 | 79,17% |
| Subtask đã hoàn tất theo scope | 63 | 72 | 87,50% |
| Preparation + construction (OMP-00..10) | 63 | 66 | 95,45% |
| Consolidated verification/delivery (OMP-11) | 0 | 6 | 0% |

### Tiến độ các nhóm công việc chính

| ID | Nhóm công việc | Dependency / lane | Task | Subtask | % | Status |
|---|---|---|---:|---:|---:|---|
| OMP-00 | Nghiên cứu baseline, quyết định kiến trúc, upstream lock và license | A — làm ngay | 2/2 | 6/6 | 100% | CODED |
| OMP-01 | Upstream checkout/mirror, fetch/status/diff/report | A — làm ngay | 2/2 | 6/6 | 100% | CODED |
| OMP-02 | PORT_MAP, provenance, fixture và Rust reference feasibility | A — làm ngay | 2/2 | 6/6 | 100% | CODED (fixture fallback; Rust unverified) |
| OMP-03 | Reconcile UCE, adapter/contract, snapshot coverage | B — UCE handed off | 2/2 | 6/6 | 100% | CODED |
| OMP-04 | Named register, copy/cut/paste/reuse | B | 2/2 | 6/6 | 100% | CODED |
| OMP-05 | Block anchor, AST/syntax, language capability | B | 2/2 | 6/6 | 100% | CODED |
| OMP-06 | Boundary guard, exact application, text integrity | B | 2/2 | 6/6 | 100% | CODED |
| OMP-07 | Parser normalization, compact diagnostics, no-op guard | B | 1/2 | 5/6 | 83,33% | IN_PROGRESS |
| OMP-08 | Stale snapshot recovery và revision | B | 2/2 | 6/6 | 100% | CODED |
| OMP-09 | Compact result, streaming preview, provider/UI integration | B | 1/2 | 5/6 | 83,33% | IN_PROGRESS |
| OMP-10 | Upstream maintenance workflow, final source integration | A/B — phần độc lập làm ngay | 1/2 | 5/6 | 83,33% | IN_PROGRESS |
| OMP-11 | Consolidated verification, benchmark, delivery, owner acceptance | C — sau source complete | 0/2 | 0/6 | 0% | TODO |

**Quy tắc tính tiến độ:** mỗi subtask có trọng số 1 (đây là tỷ lệ hoàn tất checklist, không phải ước lượng thời gian). Chỉ tính checkbox [x] có deliverable/evidence đúng loại. Task = hoàn tất cả 3 subtask; phase = hoàn tất 2 task. % nhóm = completed/6 × 100; % tổng = completed/72 × 100, làm tròn 2 chữ số. Construction có thể đánh dấu CODED khi source đã thực sự có và self-review; không đồng nghĩa verified. Không tính nghiên cứu như code hoặc test. Các mục tùy điều kiện phải có quyết định có bằng chứng và phương án thay thế đáp ứng chức năng; không tick chỉ để đạt 100%. Cập nhật đồng bộ bảng này, next task, checklist, log cuối file trong cùng commit. Nếu thay đổi denominator cần ghi quyết định của owner và giữ baseline lịch sử.

**Lane A:** 18/18 subtask (100%), cùng OMP-10.1 (3/3) — tổng độc lập 21/21 (100%). **Lane B:** 42/45 formal credits; code for the two evidence-dependent items is delivered, but actual evidence and the source gate remain open. **Lane C:** 0/6 credits; existing automatic checks are preliminary, not the consolidated gate. No owner testing per construction phase.

## 1. Identity, phạm vi và baseline

| Thuộc tính | Giá trị |
|---|---|
| TaskDeck repo | hacrot3000/PatchAndCollectionToolForAI |
| Branch | main (commit/push theo quyền thực tế, không reset) |
| TaskDeck baseline đọc lúc lập plan | ab9b32b1f888fbb6c2477f8dc8718471f27ed480 |
| UCE canonical | [HANDOFF 22](22-ultra-compact-edit-protocol-master-plan.md) |
| Upstream | https://github.com/can1357/oh-my-pi.git |
| Upstream branch | main |
| Pinned research SHA | fbac17db52765f7e09916c08f9020000ef37a824 |
| Upstream workspace version | 19.3.0 trong Cargo.toml (không khẳng định là release tag) |
| Crate | omp-edit, crates/edit/ |
| License | MIT tại root; audit dependency riêng nếu phân phối |
| Canonical handoff | docs/taskdeck_ai_agent/23-oh-my-pi-upstream-integration.md |
| Integration strategy | external Git checkout/mirror + selective Go port + optional dev-only Rust reference oracle |

Upstream pin [fbac17db](https://github.com/can1357/oh-my-pi/commit/fbac17db52765f7e09916c08f9020000ef37a824) đã được đọc qua GitHub. Chưa clone/build tại local, chưa chạy oracle/benchmark, chưa xác nhận crate build độc lập. Tên path Go bên dưới chỉ là đề xuất; khi UCE hoàn thành phải map vào source thật. Không giả định tồn tại đường dẫn cũ crates/pi-edit hoặc packages/hashline: docs/code comment upstream có thể nhắc lịch sử TypeScript, nhưng baseline hiện dùng crates/edit.

**Non-goals:** không fork full Oh My Pi, không thay provider transport/agent loop/permission/queue/TaskPlan của TaskDeck; không đưa Bun/Node/Rust toolchain bắt buộc vào runtime user; không chuyển UCE sang một DSL dài hơn chỉ để giống upstream; không dùng Magic Edit/AI phụ mặc định; không xây duplicate registry hoặc editor; không tự động merge/execute upstream HEAD.

## 2. Chỉ thị cho Coder AI

1. Đọc file này, HEAD thực tế và HANDOFF 22; thực hiện lane A ngay, không sửa source đang thuộc coder UCE. Khi lane A hoàn tất và UCE chưa sẵn sàng, báo WAIT_UCE chỉ cho lane B, không tạo công việc giả; khi có checkpoint UCE SOURCE_COMPLETE hoặc owner xác nhận chuyển giao các module ổn định, reconcile rồi tiếp tục. Không coi checkpoint cũ là bằng chứng current HEAD. Nếu UCE đã có tính năng tương đương, ưu tiên nâng cấp hoặc xác nhận reuse, không rewrite.
2. Ưu tiên hoàn thành code/tooling/source OMP-00..10 trước, chỉ khoảng 3–5% thời gian construction dành cho viết/chạy vài unit test thiết yếu. Không chạy full regression/benchmark sau mỗi task. Owner update 2026-11-30: target 3–5% construction effort for CI/test; batch source changes, inspect CI at important feature/phase milestones, no waiting/polling per commit, no manual reruns except essential blockers. Mandatory push CI unchanged; this budget controls active agent effort, not unmeasured runner wall time. Final consolidated verification separate. gofmt/static review/minimal compile khi cần; giữ CI bắt buộc và sửa lỗi correctness rõ ràng. Không dùng quota để che lỗi. Import fixture/viết adapter source thuộc construction, việc chạy suite tập trung tại OMP-11.
3. Sau khi toàn bộ source đạt SOURCE_COMPLETE, chạy một đợt verification/benchmark tập trung, sửa lỗi và rerun impacted checks trong cùng campaign. Không làm yếu test, không bịa PASS. Owner test thực tế sau khi bàn giao; không yêu cầu owner kiểm thử liên tục.
4. Commit batch có ý nghĩa lên main, chỉ sửa file thuộc scope được phân công; không ghi đè thay đổi đồng thời. Nếu Git không có quyền thì báo đúng blocker, tiếp tục phần độc lập. Dùng native COLLECT/PATCH/command profiles theo contract; checkout upstream là developer maintenance, không cấp thêm quyền Git/shell cho AI runtime.
5. Mỗi lượt cập nhật chính file này, đặc biệt dashboard ở đầu, next exact task, SHA, evidence, decisions, test budget và blocker. Không tạo handoff trùng lặp. Dừng khi technical delivery hoàn tất hoặc mọi công việc độc lập còn lại thực sự bị chặn.
6. Các thuật toán upstream là nguồn tham khảo, TaskDeck/UCE là authority. UCE release invariants được ưu tiên hơn upstream parity. Mọi khác biệt có chủ ý được ghi PORT_MAP/COMPATIBILITY; không làm TaskDeck yếu đi để pass parity.

Status: TODO, IN_PROGRESS, RESEARCHED, CODED, VERIFIED, WAIT_UCE, BLOCKED, SOURCE_COMPLETE, TECHNICALLY_COMPLETE, USER_ACCEPTANCE_PENDING, DONE. Research checkbox chỉ xác nhận nghiên cứu, không phải code. SOURCE_COMPLETE = 66 construction/preparation subtasks có deliverable; TECHNICALLY_COMPLETE = final verification & delivery (OMP-11.1 và 11.2.1/.2); DONE = owner acceptance OMP-11.2.3. Không ghi production PASS khi chưa có evidence.

## 3. Source inventory đã xác minh (pinned commit)

Các link trong bảng đều trỏ tới SHA nghiên cứu, không trỏ main động. Tổng 12 file Rust đã đọc inventory là 8.794 dòng (bao gồm test/comment); không phải toàn bộ crate, không phải LOC bắt buộc port.

| File dưới crates/edit/src/ | Lines | Symbol/behavior cần nghiên cứu | Hướng |
|---|---:|---|---|
| [engine.rs](https://github.com/can1357/oh-my-pi/blob/fbac17db52765f7e09916c08f9020000ef37a824/crates/edit/src/engine.rs) | 282 | ModeEngine::stage/preview/inspect, StagedFile | interface/reference oracle |
| files.rs | 436 | FileSource, FileRead::persist | immutable snapshot adapter, không dùng live reader |
| store.rs | 1251 | Snapshot, Clipboard, record_seen_lines, carried_seen_lines, eviction, no-op guard | port chọn lọc vào registry UCE |
| session.rs | 714 | Session, streaming preview, EditWriter | chỉ tham khảo preview/lifecycle |
| text.rs | 518 | BOM, LF/CRLF, indentation | port có điều chỉnh exact bytes |
| modes/hashline/apply.rs | 1418 | bounds, boundary/echo/landing guards, materialize | P0 guards/virtual result |
| modes/hashline/patcher.rs | 1825 | staging, assert_seen_lines, stale/unseen diagnostics | P0 coverage; không auto rebase |
| modes/hashline/parser.rs | 912 | token parser, ParseFailure, normalization warnings | P0 diagnostic, safe subset |
| modes/hashline/block.rs | 344 | resolve_block_edits, native_block_resolver | P0 syntax block |
| modes/hashline/clipboard.rs | 268 | resolve_clipboard_edits, validate_clipboard_sequence | P0 reuse/register |
| modes/hashline/recovery.rs | 564 | build_line_map, remap_edits, validate_context, try_recover | P1 candidate rebase |
| modes/hashline/preview.rs | 262 | preview_patch, streaming_diff | P1 read-only preview |

Các file liên quan cần map tiếp: modes/hashline/{mod,input,format,messages,mismatch,prefixes,syntax,tokenizer,types}.rs; diff_string.rs, stream_json.rs, scan.rs, path_policy.rs; crates/edit/prompts/, grammars/hashline.lark; crates/ast/, crates/diff/, crates/xfs/, crates/natives/src/edit.rs; packages/coding-agent/src/edit/{index.ts,schemas.ts,hashline-compact.md,settings.ts}, utils/edit-mode.ts; docs/tools/{edit,read}.md. Theo dõi Cargo.toml/Cargo.lock/LICENSE, vendor grammar và các dependency thực sự được chọn. Tài liệu: [edit](https://github.com/can1357/oh-my-pi/blob/fbac17db52765f7e09916c08f9020000ef37a824/docs/tools/edit.md), [read](https://github.com/can1357/oh-my-pi/blob/fbac17db52765f7e09916c08f9020000ef37a824/docs/tools/read.md), [crate](https://github.com/can1357/oh-my-pi/blob/fbac17db52765f7e09916c08f9020000ef37a824/crates/edit/Cargo.toml), [license](https://github.com/can1357/oh-my-pi/blob/fbac17db52765f7e09916c08f9020000ef37a824/LICENSE).

Verified findings:
- ModeEngine stage accepts ArgSnapshot, &mut dyn FileSource and &EditStore, returns Vec<StagedFile>; stage computes in memory; Session::apply invokes host-owned EditWriter. Use stage only if oracle feasible, never writer/apply path.
- StagedFile includes location, op, move_to, existed, before_raw, before, after, persisted, diff, warnings and clipboard_after. Files may stage before writes but host writes sequentially; OS failure can leave partial batch. Do not call upstream behavior a true multi-file atomic transaction.
- Snapshot store uses a four-hex tag (low 16 bits of xxHash32 of normalized text with trailing spaces/tabs/CR removed), not cryptographic integrity. Defaults 256 paths, 4 versions/path, 64 MiB approximate retained allocation, 4 MiB per stored file, 64 MiB max tagged file, no-op guard limit 3. These are upstream defaults, not prescribed TaskDeck settings.
- Upstream read provenance can be absent/evicted; some fallback policies permit anchors when not recorded. TaskDeck must fail closed for unseen/unknown coverage.
- Rust workspace declares edition 2024, rust-version 1.101; omp-edit depends on async-trait, parking_lot, omp-ast, omp-diff, omp-xfs, serde_json, thiserror, xutf, xxhash-rust. Need validate build/toolchain/dependency closure, not assume standalone crate is published or stable.
- Hashline supports PUT range/block/gap, CUT capture, register paste, REM, MV. Some modes normalize bad syntax, coalesce replacements, recover stale tags/paths or allow overwrite. UCE keeps its stricter semantics.

## 4. Integration decision and architecture

External full Git history/cache (partial clone acceptable) for development, commit pin and per-module provenance in TaskDeck. Selectively adapt algorithms in Go to existing UCE parser/registry/IR/native compiler. Optionally build dev-only Rust reference engine against pinned checkout for differential verification. Runtime user does not need clone or Rust/Bun/Node. Alternatives: submodule pins but burdens installation/checkouts; subtree bloats and complicates selective ports; full fork duplicates agent runtime; Rust FFI/sidecar production adds packaging and failure modes. Re-evaluate production sidecar only if measured benefit and owner approval; default Go runtime. No two production engines modifying the same workspace.

```text
Oh My Pi upstream Git
   -> external mirror + immutable worktree at pinned SHA
   -> scoped diff / rename detection / license + dependency scan
   -> per-symbol PORT_MAP + triage report + compatible fixtures
   -> selective Go adaptation [optional dev-only Rust oracle]
   -> UCE typed IR / exact snapshot / virtual result / native OPS compiler
   -> native approval + queue + execution + backup/rollback + receipt
   -> compact result and revision -> AI
```

Same owner/project/worktree/conversation binding as UCE. Native COLLECT is the only authoritative source evidence. Port functions must consume snapshot bytes/coverage from UCE, not read project files directly. Compiler/oracle never mutate live source. Native preflight under existing mutation fence checks actual byte SHA-256, scope and target set; approval binds exact package hash. Preserve provider journal, Stop, retry, auto-continue, old conversations, native receipts and predecessor handling.

## 5. Upstream checkout and maintainable update design

### 5.1 Proposed tracked layout (no full upstream repo committed)

```text
docs/taskdeck_ai_agent/upstream/oh-my-pi/
  UPSTREAM.md
  upstream.lock.json
  PORT_MAP.md
  COMPATIBILITY.md
  LICENSE
  CHANGELOG.md
scripts/upstream/
  omp-fetch.sh
  omp-status.sh
  omp-diff.sh
  omp-report.sh
  omp-import-fixtures.sh
  omp-verify.sh
vscode_tasks_menu_go/internal/agentchat/uce/
  [existing parser, snapshot, compiler, diagnostics — reuse actual paths]
  upstreamcompat/
  testdata/omp/
dev/upstream/omp-reference/  # optional, only if feasible
```

Do not create placeholder directories that duplicate actual UCE packages. Choose actual code layout after reconcile. Third-party notices can be in existing repo convention. Full checkout outside project at `$HOME/.cache/taskdeck/upstream/oh-my-pi` (or XDG_CACHE_HOME, configurable). No installer download, no runtime dependency. Use bare mirror/worktrees if multiple pins needed; scripts support explicit cache location and offline mode. Do not reset dirty checkout or fetch arbitrary URL from AI input. Use canonical fixed upstream URL; validate paths, concurrency lock, timeout, safe quoting. Never execute hooks, upstream install scripts, build scripts or binaries on fetch/report. Build oracle only as deliberate developer action in isolated environment.

Initial checkout example (not executed in this turn):
```bash
BASE="${XDG_CACHE_HOME:-$HOME/.cache}/taskdeck/upstream"
mkdir -p "$BASE"
git clone --filter=blob:none \
  https://github.com/can1357/oh-my-pi.git "$BASE/oh-my-pi"
git -C "$BASE/oh-my-pi" checkout --detach \
  fbac17db52765f7e09916c08f9020000ef37a824
```

Update inspection example:
```bash
git -C "$BASE/oh-my-pi" fetch origin
git -C "$BASE/oh-my-pi" log --oneline \
  fbac17db52765f7e09916c08f9020000ef37a824..origin/main \
  -- crates/edit crates/ast crates/diff crates/xfs
git -C "$BASE/oh-my-pi" diff --find-renames \
  fbac17db52765f7e09916c08f9020000ef37a824 origin/main \
  -- crates/edit crates/ast crates/diff crates/xfs
```
Production scripts must use lock/review SHA, not hardcoded baseline forever. Detect non-ancestor/force-push/deleted pin, rename/move across tracked paths (global changed-file inventory then scope filtering), dependency/grammar/license changes; no silent new baseline. Fetch never advances integrated SHA. Report full SHAs, origin URL, ancestry, timestamps, affected paths/symbols, commit links and proposed mapping IDs. Output machine-readable JSON + concise Markdown for human/AI, deterministic, no workspace secrets.

### 5.2 Lock schema and per-module tracking

Proposed initial data (null means not performed; do not populate fictitious fetch/integration):
```json
{
  "schema_version": 1,
  "repository": "https://github.com/can1357/oh-my-pi.git",
  "branch": "main",
  "research_commit": "fbac17db52765f7e09916c08f9020000ef37a824",
  "workspace_version": "19.3.0",
  "license": "MIT",
  "integration_mode": "selective-go-port",
  "last_fetched_commit": null,
  "last_reviewed_commit": null,
  "last_integrated_commit": null,
  "tracked_paths": [
    "crates/edit", "crates/ast", "crates/diff", "crates/xfs",
    "crates/natives/src/edit.rs", "packages/coding-agent/src/edit",
    "docs/tools/edit.md", "docs/tools/read.md",
    "Cargo.toml", "Cargo.lock", "LICENSE"
  ]
}
```
research_commit documents inspected subset; reviewed_commit is full tracked-scope triage checkpoint; integrated_commit is review frontier for which every relevant change has explicit disposition (ported/reused/not applicable/deferred with tracking), not assertion every upstream change copied. Per-module pin is authoritative for actual code provenance. Pending deferred items remain visible across frontier advances. Update lock only with evidence, after relevant verification for integration. Pin exact commits, source blob hashes where useful, fixture checksum, license and dependency version. Preserve historical decisions.

### 5.3 PORT_MAP initial candidate mapping

| Mapping | Upstream source/symbol | TaskDeck target (provisional) | Disposition |
|---|---|---|---|
| MAP-01 | store.rs / record_seen_lines, carried_seen_lines, retention | UCE registry/coverage | compare/adapt |
| MAP-02 | clipboard.rs / resolve_clipboard_edits, validate_clipboard_sequence | UCE reuse/register | adapt |
| MAP-03 | block.rs / resolve_block_edits, native_block_resolver | UCE symbol/block resolver | adapt |
| MAP-04 | recovery.rs / build_line_map, validate_context, try_recover | UCE revision/rebase candidate | adapt stricter |
| MAP-05 | apply.rs / validate_bounds, replacement_group, boundary checks | UCE virtual compiler/guards | adapt |
| MAP-06 | parser.rs, tokenizer.rs, input.rs, messages.rs | UCE parser/diagnostics | selective normalization |
| MAP-07 | patcher.rs / assert_seen_lines, stage_patch | UCE coverage/staging | compare/adapt |
| MAP-08 | preview.rs, diff_string.rs, stream_json.rs | UCE preview/result projection | adapt |
| MAP-09 | text.rs, files.rs | UCE byte/EOL adapter | adapt stricter |
| MAP-10 | engine.rs, session.rs, crates/natives/src/edit.rs | dev-only oracle bridge | reference only |
| MAP-11 | prompts, grammar, edit settings | UCE short prompt/capability | reference only |

PORT_MAP record fields: mapping_id, source URL/path/symbol, source commit/blob SHA, local file/symbol/commit, dependency/license, strategy (direct port/adapt/reuse/reference/not applicable), semantic difference, fixture IDs, review/verification state, pending upstream changes, next action. If local functionality already exists, document exact source and equivalence rather than duplicate. Keep MIT copyright/permission text in substantial copies/ports and fixture distributions; preserve upstream attribution. Check licenses of third-party transitive source/grammar independently; do not infer from workspace root alone.

## 6. Detailed algorithm work

### 6.1 Snapshot and seen-line coverage (P0)

UCE F handle is immutable, short, never reused, tied to full raw-byte SHA-256 + owner/project/worktree/lineage/version, not upstream four-hex tag. Record historical coverage (delivered to model), active-context coverage (still present after compaction/provider switch), exact bytes vs truncation (line/column ranges), file identity, receipt and immutable artifact. No authority from a short tag or mtime. Whole-file/move/delete require UCE's full-coverage/authorization gate. Store supports bounded LRU/CAS, durable pin pending refs, no silent reuse. Port carry-forward only for provably unchanged lines using exact raw-byte/diff mapping and confirmed native receipt; ambiguity/duplicate lines, formatter rewrites, truncation or unknown mutation invalidate conservatively. Historical coverage never implies active. New snapshot handle only after verified native evidence. Large files bounded without silent source loss; expired refs get targeted native COLLECT suggestion.

### 6.2 Clipboard/register (P0)

Keep UCE cp/mv/compose; introduce cut/paste named register only if reduces output or enables reuse not already supported. Proposed syntax:
```text
cut F1:100:299 @h
paste @h F2:after:50
paste @h F3:end
```
Alias register can be batch-local by default; session persistence explicit and scoped. Resolve from immutable source/coverage, no source re-output. Register stores byte-range or content digest with provenance; repeat paste does not consume it. Check unknown/empty/ambiguous register, order, overlaps and bounds. Stage register changes with virtual package; commit persistent registers only after exact successful native receipt or explicit per-op landed proof if policy permits; never publish on rejected/failed/UNKNOWN write. Avoid accidental data loss on cut without paste; explicit deletion allowed by UCE d; define cut contract and diagnostics. Bound register count/size, pin refs, retention, restart/compaction/hot-switch behavior. No cross-scope clipboard leaks. Move no overwrite, exact targets and rollback.

### 6.3 Block anchor and syntax (P0)

Support a compact opener shorthand if compatible with UCE grammar:
```text
d F7:120*
cp F7:120* F8:end
```
Resolve AST node range from snapshot opener, not from live file; language capability advertised. Handle decorators, attributes, doc-comments, nested constructs, shared closers, single-line nodes, Markdown heading/subheading blocks. Reject unsupported grammar/ambiguous opener/closing delimiter/interior line/partial coverage; explicit numeric range fallback. Use native Go AST where present, Tree-sitter adapter if justified; Nim, C/C++, Kotlin, Swift etc only advertise verified language capability. Do not equate AST syntax matching with semantic rename or type resolution. No automatic indentation or formatter unless explicit registered transform; avoid changing unaffected bytes.

### 6.4 Boundary guard and exact bytes (P0)

Port bounds/overlap/replacement grouping and boundary echo/landing checks from apply.rs, not their mutation path. Detect repeated old-context rows, misplaced insert relative to structural closer, accidental duplicated decorators or statements, ambiguous indentation/block landing, syntax regression. Guards produce deterministic reject/warn + suggested range/op, never rewrite intended destination automatically. Syntax diagnostics are advisory or reject per UCE policy, not claim semantics validated. If source was already invalid, avoid treating every parse error as new. Preserve BOM, UTF-8 byte boundaries, CRLF/mixed endings and trailing newline; no normalize untouched source. Explicit formatter capability only through native rules. No silent fuzzy or heuristic target selection.

### 6.5 Parser recovery and no-op (P0)

Three levels SAFE_NORMALIZE / REPAIR_REQUIRED / REJECT. Allow only explicitly documented formatting fixes with identical semantics (e.g. optional complete wrapper in negotiated dialect). Never recover truncated streaming calls as complete, infer destructive op from missing body, strip real code prefix, coalesce conflicting replacements, accept extra target or invent identity. Preserve raw args digest, normalized IR digest and warning. Errors include P/OP ID, stable code, exact scope, minimal fix hint; integrate UCE rev/drop/set/add. No-op guard is advisory/repair with proven same pre/post bytes; does not claim progress or conflate independent tasks. Respect unlimited transport retry and avoid malformed-call loops; close tool output truthfully.

### 6.6 Stale snapshot recovery (P1, safe candidate first)

Port line mapping + unique context validation as pure advisory algorithm. If F7 lines shift because external edit, native COLLECT retrieves current F8; compare exact byte spans, neighboring anchors, unique mapping and relevant structure. Reject if changed target, duplicated ambiguous context, partial coverage, unknown mutation, overlap or syntax ambiguity. Return candidate mapping (F7:120 -> F8:130) and suggested revised op, not automatic execution. New proposal binds F8 full hash, predecessor and exact target scope; native preflight and approval again per policy. UCE HANDOFF 22 forbids silent auto-rebase: default remains reject + candidate. Automatic rebase is explicitly out of default scope; requires separate owner-approved policy and tests. Never convert provider UNKNOWN to ACK or replay partial writes. All rebase computation is bounded; no repeated full-source scan if unnecessary.

### 6.7 Compact result and streaming preview (P0/P1)

After native successful receipt, return P-ID/status, mutation state, changed targets/line count, verified new F refs, compact diff/context and actionable diagnostics. Full logs, manifest, before/after artifacts remain local. Distinguish source PASS vs tests and provider ACK. Do not claim new F handle until authoritative post-state. Emit only useful changed lines, and delta only when base active context known; otherwise targeted new excerpt. Streaming preview uses immutable snapshots and partial parse in read-only virtual state, marked provisional; no queue admission or registry commit before complete call; cancel discards preview. Reuse TaskDeck diff UI and existing UCE lifecycle, not upstream terminal renderer. Both Legacy/Unified and providers share normalized result and original tool identity.

## 7. Optional Rust reference engine (development only)

Feasibility task: minimal CLI with versioned JSON stdin/stdout or length-framed IPC, uses pinned omp-edit dependency and a custom FileSource backed solely by supplied snapshots. Call HashlineEngine/ModeEngine::stage, not Session::apply/EditWriter. Stage returns a candidate virtual result (old/new bytes, file ops, diagnostics). No live workspace mounts, no network, no arbitrary paths, no shell/URLs, resource/time bounds, isolated temporary synthetic fixtures; sandbox process as appropriate. Rust cargo build can execute build scripts: run only explicit dev command with pinned dependency lock and reviewed source; no execution by fetch bot. Do not make current Rust version a normal TaskDeck installer requirement.

Input: oracle contract version, upstream SHA, raw canonical upstream syntax translated from comparable UCE IR, snapshot ids/bytes/seen lines and permitted virtual paths. Output: virtual staged files/op, before/after digest, warnings/error kind, no side effects. Go validates output independent of oracle; oracle is reference not authority. For comparable features map canonical UCE to upstream syntax in harness; known intentional divergences expected and documented. Never let oracle produce native packages/approval/receipts. If build not feasible due workspace dependencies/toolchain or cost, record concrete build evidence, use pinned upstream fixture expectations and selected pure algorithm vectors as reference instead; no runtime blocker solely because oracle unavailable. No false claim Rust parity if only fixtures used.

## 8. Compatibility and deliberate divergences

| Upstream behavior | TaskDeck required behavior |
|---|---|
| 4-hex tag, normalized hash | immutable F handle + raw SHA-256, scope, exact source |
| missing/evicted coverage fallback | fail closed and re-collect targeted coverage |
| stale-tag recovery, suffix/path recovery | candidate only, explicit exact path/revision |
| MV may overwrite destination | no implicit overwrite |
| mode normalization/coalescing/partial staging | strict UCE semantics; benign normalization only |
| session in-memory snapshot/clipboard | durable scoped registry, pin across retry/restart |
| writer may format and write files sequentially | native package/preflight/approval/rollback and truthful partial state |
| syntax warning may allow write | UCE policy; no auto repair model |
| magic auxiliary model | excluded by default (total token objective) |
| full tool prompt/multiple edit modes | compact UCE canonical protocol, not duplicate schema |
| URL/notebook paths supported | only explicitly authorized native capabilities, no new path authority |

Upstream parity tests compare intended shared semantics, not error message byte equality or unsafe behavior. Document intentional mismatch, input, actual behavior and reason in COMPATIBILITY. Preserve UCE benchmark, migration and existing Python legacy compatibility, no new default Python tool.

## 9. Maintenance workflow (repeated after initial delivery)

1. Developer/optional scheduled CI fetches canonical upstream metadata and compare to reviewed frontier; no auto code checkout execution or merge.
2. Detect relevant commits + renamed/moved files + dependency/license changes; map to PORT_MAP, show precise old/new SHA and diff links.
3. Triage security/correctness (P0), token/feature (P1), refactor/docs (P2), unrelated. Record port/reuse/skip/defer with rationale and pending IDs. Review high-impact changes promptly; don't port all history.
4. Port/adapt independent batch against latest TaskDeck source; update per-module pin and attribution. Preserve original UCE behavior/compatibility.
5. Run targeted parity + required regression for update, record exact evidence; advance integrated frontier only after disposition and required checks. Keep previous pin reproducible; revert local port by normal Git revert if needed, not auto checkout.
6. Report dashboard, upstream versions, pending candidates and user-facing changes. No silent runtime update. Optional weekly GitHub Actions read-only report (manual trigger too) can open/update one deduped maintenance issue only with repo authorization; no automatic PR, merge, dependency execution, secret exposure. Prefer scoped path reports and low-noise dedupe. UI optional P2, CLI first; no need for new production UI in initial acceptance.

Script contract: omp-fetch (fetch only, explicit cache), omp-status (lock/current/dirtiness/ancestry), omp-diff (scoped rename-aware changes), omp-report (JSON/Markdown triage candidates), omp-import-fixtures (pinned allowlist, license/checksum, synthetic content only), omp-verify (dev oracle or pinned fixtures, no production writes). Offline status/report works from existing cache. Missing ref/rewrite/fetch failures return clear nonzero status, don't corrupt lock. Installer/self-update remains independent of checkout.

## 10. Three-level checklist — 12 phases / 24 tasks / 72 subtasks

### OMP-00 — Baseline, decisions, lock/license [CODED]
- [x] OMP-00.1 — Research upstream and architecture [RESEARCHED]
  - [x] 00.1.1 Pin upstream SHA, inspect Cargo.toml, crate and MIT LICENSE; record TaskDeck baseline. Evidence: section 1, pinned GitHub sources.
  - [x] 00.1.2 Inspect edit engine interfaces, 12 source modules, grammar and read/edit docs; inventory behaviors. Evidence: section 3.
  - [x] 00.1.3 Choose selective Go port, external checkout, optional dev oracle; identify deliberate divergences and UCE dependency. Evidence: sections 4, 7, 8.
- [x] OMP-00.2 — Create tracked upstream metadata.
  - [x] 00.2.1 Implement upstream.lock.json, UPSTREAM.md and source pin schema in agreed path; validate initial null statuses.
  - [x] 00.2.2 Preserve MIT notice, record dependency/license audit plan and attribution policy.
  - [x] 00.2.3 Establish compatibility/provenance records, cache location/config and local-only development boundary.

### OMP-01 — Upstream mirror and diff tooling [CODED]
- [x] OMP-01.1 — Fetch and status.
  - [x] 01.1.1 Implement safe canonical clone/fetch, configurable cache, lock and immutable checkout; no runtime install changes.
  - [x] 01.1.2 Implement status/ancestry/pin/dirtiness/offline diagnostics and no silent reset.
  - [x] 01.1.3 Record actual fetched SHA and developer usage; verify minimal script behavior without large suite.
- [x] OMP-01.2 — Diff and reports.
  - [x] 01.2.1 Implement rename-aware global change inventory + scope filtering, commit/path/symbol links and dependency/license detection.
  - [x] 01.2.2 Produce deterministic JSON/Markdown candidate report linked to mapping IDs, triage and pending items.
  - [x] 01.2.3 Handle missing pin, force-push, upstream layout rename, offline, no-change cases; separate fetched/reviewed/integrated frontiers.

### OMP-02 — PORT_MAP, fixtures, reference feasibility [CODED; fallback]
- [x] OMP-02.1 — Source mapping and fixture import.
  - [x] 02.1.1 Create PORT_MAP initial per-symbol records and exact upstream links, license/decision/fixture fields.
  - [x] 02.1.2 Implement fixture importer with pinned allowlist, hashes and notices; select relevant upstream tests/edge cases, no wholesale test rewrite.
  - [x] 02.1.3 Define common semantic parity vectors and deliberate divergence manifest; retain source provenance.
- [x] OMP-02.2 — Development oracle feasibility.
  - [x] 02.2.1 Inspect dependency closure, toolchain, FileSource/ModeEngine API; choose bounded isolated build approach.
  - [x] 02.2.2 Implement minimal stage-only adapter source if feasible; otherwise record specific blocker and pinned fixture fallback.
  - [x] 02.2.3 Document protocol/version, build/offline use, no writer/live workspace access; implement verification script interface; defer mass execution.

### OMP-03 — UCE reconciliation and snapshot coverage [IN_PROGRESS]
- [x] OMP-03.1 — Reconcile actual UCE.
  - [x] 03.1.1 Read latest HANDOFF 22/source checkpoint, confirm scope ownership and exact HEAD.
  - [x] 03.1.2 Map existing parser/IR/registry/preview/revision to PORT_MAP; mark reuse vs missing; no duplicate implementation.
  - [x] 03.1.3 Freeze adapter APIs, capability flags, shared Legacy/Unified path and version/migration compatibility.
- [x] OMP-03.2 — Snapshot enhancements.
  - [x] 03.2.1 Implement/augment exact seen coverage, historical vs active context, raw hashes and truncation semantics.
  - [x] 03.2.2 Adapt proven carry-forward, dedupe/pins/eviction, bounded storage and targeted REF_EXPIRED/UNSEEN response.
  - [x] 03.2.3 Bind post-state refs to native receipt, restart/hot-switch/compaction; preserve full scope and no independent reader.

### OMP-04 — Register and code reuse [WAIT_UCE]
- [x] OMP-04.1 — Register IR and virtual resolution.
  - [x] 04.1.1 Reuse UCE cp/mv/compose; specify minimal named cut/paste syntax only for missing useful capability.
  - [x] 04.1.2 Implement immutable register content, explicit scope, range validation, order/overlap/empty checks and repeated paste.
  - [x] 04.1.3 Compile reuse to native OPS targets/preflight; reject implicit overwrite and ambiguous cut; no extra AI old-code output.
- [x] OMP-04.2 — Register lifecycle.
  - [x] 04.2.1 Stage batch-local changes; publish persistent register state only on authoritative landed evidence.
  - [x] 04.2.2 Persist scoped state/pins and retention through restart/provider change; handle partial/UNKNOWN safely.
  - [x] 04.2.3 Add minimal prompt/diagnostic examples and revision compatibility; avoid duplicate registry.

### OMP-05 — Block anchor and AST [WAIT_UCE]
- [x] OMP-05.1 — Block resolution.
  - [x] 05.1.1 Reconcile existing UCE symbol handles and parser; adapt opener-based block resolver on immutable snapshots.
  - [x] 05.1.2 Handle decorator/attribute/doc comment, nested blocks, Markdown headings and shared/single-line boundaries.
  - [x] 05.1.3 Reject ambiguous/unsupported/unseen targets, provide explicit range suggestion; no semantic rename inference.
- [x] OMP-05.2 — Capability integration.
  - [x] 05.2.1 Wire block shorthand into current compact DSL/IR, docs and provider capability schema.
  - [x] 05.2.2 Reuse Go AST/appropriate Tree-sitter adapters; advertise only verified language capabilities, Nim fallback numeric range.
  - [x] 05.2.3 Integrate copy/move/delete/body operations and exact byte ranges without auto format.

### OMP-06 — Boundary guard and byte integrity [WAIT_UCE]
- [x] OMP-06.1 — Structural checks.
  - [x] 06.1.1 Adapt bounds/overlap/ordering, replacement group and duplicate boundary echo guards.
  - [x] 06.1.2 Adapt indentation/structural closer/landing checks; report suggestions, never rewrite target.
  - [x] 06.1.3 Compare syntax regression before/after where parser supported; policy-controlled warning/reject.
- [x] OMP-06.2 — Exact byte semantics.
  - [x] 06.2.1 Preserve BOM/UTF-8/mixed EOL/final newline and untouched regions; explicit normalization only.
  - [x] 06.2.2 Ensure native preflight raw hashes, exact target set, no-op correctness and no writes from compiler.
  - [x] 06.2.3 Document divergent upstream normalization/overwrite behavior, native rollback/partial semantics.

### OMP-07 — Parser and diagnostics [WAIT_UCE]
- [ ] OMP-07.1 — Safe normalization.
  - [ ] 07.1.1 Inventory actual model slips and upstream recovery rules; categorize safe vs ambiguous.
  - [x] 07.1.2 Implement allowlisted semantics-preserving normalization with original/raw digest and warning.
  - [x] 07.1.3 Reject truncated, missing destructive body, conflicting ranges or foreign syntax; no execution on incomplete stream.
- [x] OMP-07.2 — Compact repair/no-op.
  - [x] 07.2.1 Map stable error code and op ID to compact actionable feedback, UCE revision support.
  - [x] 07.2.2 Implement proven no-op dedupe/loop signal using existing progress guard, not transport retry cap.
  - [x] 07.2.3 Update prompt/repair hooks in both pipelines, preserve original objective and tool-output closure.

### OMP-08 — Stale snapshot candidate recovery [WAIT_UCE]
- [x] OMP-08.1 — Pure remapping.
  - [x] 08.1.1 Adapt bounded old/new diff mapping and unique unchanged-context proof.
  - [x] 08.1.2 Reject duplicate/ambiguous/changed target or insufficient coverage, syntax and overlap concerns.
  - [x] 08.1.3 Return candidate mapping + reason and concise corrective op, no source write or auto-rebase.
- [x] OMP-08.2 — Revision bridge.
  - [x] 08.2.1 Obtain verified new ref via native COLLECT; bind new raw hash and scope.
  - [x] 08.2.2 Integrate P predecessor disposition, partial/UNKNOWN reconciliation and reapproval per UCE.
  - [x] 08.2.3 Persist candidate/lineage and handle concurrent workspace changes; no hidden policy expansion.

### OMP-09 — Compact result and streaming preview [SOURCE_READY_EVIDENCE_PENDING]
- [ ] OMP-09.1 — Result projection.
  - [x] 09.1.1 Adapt compact diff/result shaping with changed-line count and verified post-state ref.
  - [x] 09.1.2 Retain full artifact/receipt locally, distinguish source/test/ACK, allow targeted recall.
  - [ ] 09.1.3 Delta only when base available, preserve context compaction and active coverage; measure input/output.
- [x] OMP-09.2 — Preview and UI/provider.
  - [x] 09.2.1 Read-only partial parsing/virtual preview with bounds, provisional status and cancellation.
  - [x] 09.2.2 Connect existing TaskDeck preview/UI, both pipelines and negotiated transports; no new execution lane.
  - [x] 09.2.3 Keep complete-call admission, exact package approval and restart recovery; no interim register/receipt mutation.

### OMP-10 — Maintenance workflow and source integration [TODO]
- [x] OMP-10.1 — Repeatable upstream update workflow (independent lane A).
  - [x] 10.1.1 Implement candidate triage/report lifecycle, per-module pin/disposition and lock frontier advance rules.
  - [x] 10.1.2 Add optional manual/weekly read-only CI report (no auto merge/execute; issue write only authorized); dedupe and document.
  - [x] 10.1.3 Document update, offline, rollback, dependency/license and maintainer workflow; CLI first, UI optional.
- [ ] OMP-10.2 — Final source integration (lane B).
  - [x] 10.2.1 Reconcile all port mappings, remove duplicate/stub paths, verify native boundary and UCE migration. B57–B62; B62 UCE race suite and both named server boundary tests PASS; full conversation migration and mandatory integration gate remain OMP-11.
  - [x] 10.2.2 Implement benchmark/verification harness hooks and fixture inventory; defer mass testing. B58 selected hook inventory and receipt runner coded; not executed.
  - [ ] 10.2.3 Review 66 source/preparation subtasks and evidence, update dashboard, commit SOURCE_COMPLETE checkpoint.

### OMP-11 — Consolidated technical verification and delivery [TODO]
- [ ] OMP-11.1 — One verification campaign after SOURCE_COMPLETE.
  - [ ] 11.1.1 Author remaining focused matrix tests; execute existing mandatory Go/Python/JS regression/build plus upstream tooling checks in coordinated batch; record exact SHA/commands/exit codes.
  - [ ] 11.1.2 Execute oracle/fixture parity and paired UCE-before vs UCE-after token/correctness benchmark; record divergences, provider usage and limits.
  - [ ] 11.1.3 Fix failures and rerun affected checks within campaign; required final gate PASS without weakening tests.
- [ ] OMP-11.2 — Delivery and owner acceptance.
  - [ ] 11.2.1 Confirm invariants, license, pinned update workflow, verified compatibility and performance criteria; update lock only to justified frontiers.
  - [ ] 11.2.2 Commit/push final source/docs/evidence main, verify remote SHA, mark TECHNICALLY_COMPLETE, provide self-update and owner checklist.
  - [ ] 11.2.3 Owner performs real-world acceptance and confirms, record actual feedback then mark DONE. Until then USER_ACCEPTANCE_PENDING.

## 11. Consolidated verification matrix (run OMP-11 only)

| Group | Cases | Expected |
|---|---|---|
| Upstream checkout | first clone, existing dirty tree, offline, missing ref, changed URL, concurrent fetch | no reset/execute, truthful status, lock intact |
| Change detector | irrelevant commits, rename across scope, dependency/license, force-push, deferred item | accurate affected mapping, no silent frontier advance |
| Provenance | fixture checksum, upstream source license, port pin, copied notices | reproducible origin and compliance |
| Oracle | stage-only virtual bytes, invalid path, timeout/oversize, unavailable build | no writes/network, bounded error or documented fixture fallback |
| Coverage | partially shown/truncated lines, old vs active context, duplicate line map, eviction, restart | no unseen edit, exact proven carry or re-collect |
| Register | unknown/empty, cut/paste repeat, move across files, ordering/overlap, fail/partial/UNKNOWN, restart | native-only exact edits, state published only with evidence |
| Block | opener/closer, decorators, nested/shared delimiters, Markdown, unsupported Nim grammar | precise span or typed fallback |
| Boundary | echo duplication, wrong insert landing, before/after parse regression, overlapping spans | deterministic reject/warn, no guessed relocation |
| Bytes | LF/CRLF/mixed, BOM, UTF-8 multibyte, no final newline, identical text | exact untouched bytes, truthful no-op |
| Parser | allowed benign normalization, missing body, bad range, extra target, truncated stream | semantic equivalence only, complete call gate |
| Recovery | unique line shift, duplicated context, target changed, external write after preview, partial predecessor | advisory mapping only, exact new proposal, no replay |
| Preview/result | streaming cancellation, receipt mismatch, stale base, compact delta | no interim writes, verified refs/receipt and full archive |
| Native lifecycle | scope, approval, Stop, rollback, 5 concurrent conversations, provider hot-switch, retry unlimited | same UCE fences, no duplicate mutation |
| Migration | old conversations, UCE default, legacy packages, self-update, no Rust installed | no lost capabilities, no mandatory external runtime |
| Performance | same final tree and tasks, small/large source, failure repair, input/output budget | measured improvement, bounded overhead, no correctness loss |

Use synthetic workspaces and upstream fixtures with license. Never production credentials/source. Existing repo CI remains intact. No claim oracle executed until actual receipts.

## 12. KPI and definition of done

Benchmark comparison must be **UCE baseline before OMP integration vs UCE after OMP integration**, not only Python baseline. HANDOFF 22 already defines UCE vs Python targets; do not claim them again as OMP savings. Pin both TaskDeck SHAs, upstream SHA, same fixture/source/desired diff/provider model/tokenizer and permissions. If UCE baseline isn't technically verified, use equivalent source checkpoint and disclose limits. Separate tool payload tokens, model total output/reasoning (when reported), input/cached input, provider calls, repair count, native outcome, latency, CPU/memory. Report exact provider usage vs local tokenizer estimate, sample size, median/p90 and failure count. Include paired deterministic fixtures and representative end-to-end trials if provider access available; no fabricated numbers.

Proposed controlled-fixture targets (owner may revise explicitly before acceptance):
- Reuse/block/register workloads where new operations eliminate repeated old code or redundant lookup: at least 20% median additional tool payload reduction vs comparable UCE baseline, or demonstrate equal compactness when existing UCE already optimal (document reuse/equivalence, no forced feature duplication).
- Stale/boundary/malformed-call fixtures: at least 30% median reduction in repair payload or unnecessary COLLECT round trips for recoverable cases, compared with baseline flow; no relaxation of rejection/approval policy.
- Compact result: at least 20% median reduction in model-visible result tokens on large successful edit fixtures where baseline sends redundant data; no worse factual completeness.
- Common unchanged UCE path: no material token/latency regression (investigate >10% median on matched fixtures), no increase in wrong-target or duplicate writes. Zero unauthorized writes/unknown replay. Preserve HANDOFF 22 targets.
- If baseline already performs a feature equivalently, record measured parity or owner-approved threshold exception, not artificially inflate denominator. Real provider trials observational if environment unavailable, clearly label.

**SOURCE_COMPLETE:** all 66 source/prep subtasks delivered or justified equivalent reuse, actual UCE mapped, no required stub/duplicate runtime, tools and provenance present, code checkpoint committed. Then consolidated testing begins.

**TECHNICALLY_COMPLETE:** mandatory regression/benchmark and invariants verified; upstream workflow usable at pinned commit; reviewed/integrated frontiers truthful; per-module mapping/compatibility/license complete; no open critical/high correctness/security bugs; source committed/pushed and remote main verified; no mandatory Rust/Bun/Node for normal user; Rust oracle optional with documented fixture fallback; owner self-update instructions provided. User acceptance not a reason to withhold technical delivery. Mark USER_ACCEPTANCE_PENDING.

**DONE:** owner confirms real-world TaskDeck use: large copy/move/block edit, malformed repair, stale candidate/revision, compact result, no loss of existing conversation or native PATCH controls, acceptable token savings, update tooling can identify upstream change without auto-merge. Record evidence, acceptance and any accepted limitations. Only then tick 11.2.3 and 100%. If a problem arises, reopen affected item, don't restart entire plan.

## 13. Continuation prompt

Read the latest main version of docs/taskdeck_ai_agent/23-oh-my-pi-upstream-integration.md. Follow the dashboard and exact next subtask. Complete independent lane A now; do not modify UCE parser/registry/compiler while the HANDOFF 22 coder owns those modules. After UCE source checkpoint and reconciliation, selectively port the missing Oh My Pi capabilities, keep the native execution boundary, pin upstream source and maintain PORT_MAP. Code directly and commit/push main as authorized. During construction spend only about 3–5% time on essential unit-test authoring/runs, no repeated full suites. After all source OMP-00..10 complete, execute one consolidated OMP-11 verification/benchmark campaign, fix failures and deliver TECHNICALLY_COMPLETE. Owner performs real-world acceptance afterwards. At each turn update this same file, especially progress dashboard, exact next task, commit SHA and evidence. Do not stop at analysis if actionable code remains; never fabricate build/test/commit results.

## 14. Living log, decisions and blockers

| Date ICT | SHA/scope | Work/evidence | Next |
|---|---|---|---|
| 2026-11-30 | TaskDeck ab9b32b1; OMP fbac17db | Pinned source research, MIT license, interface and module inventory complete; plan authored. No checkout/build/port/test performed. OMP-00.1 complete (3 subtasks). | OMP-00.2.1 |

Decision register: D01 external checkout not submodule/full fork; D02 Go selective port and optional dev oracle; D03 strict UCE authority/raw SHA-256/coverage; D04 stale recovery candidate only; D05 retain native queue/approval/rollback and receipt; D06 code-first 3–5% construction test budget; D07 CLI first, optional UI later; D08 progress equal subtask weighting, research credit separated from code; D09 benchmark against UCE not legacy-only; D10 separate plan without edits to HANDOFF 22.

Construction test budget log: none yet (research only). Record approximate code vs test effort by batch; final campaign excluded. Current blockers/dependencies (updated by A5): Lane A source complete via fixture fallback, actual checkout confirmed in CI; local DNS and missing Rust toolchain prevent local oracle build. Lane B waits for current UCE source stabilization/ownership transfer. Actual savings unmeasured. Next exact task: OMP-03.1.1 after HANDOFF 22 source checkpoint.


### Batch A1 — metadata and initial developer tooling (2026-11-30)

- Parent main: `6cc4675a7c9e3e18cf0790b5126ae143fad095b4`; upstream API verified pin and current main `fbac17db52765f7e09916c08f9020000ef37a824`. HANDOFF 22 still PLANNED; no UCE source modified.
- Evidence: upstream/oh-my-pi/{upstream.lock.json,UPSTREAM.md,LICENSE,COMPATIBILITY.md,CHANGELOG.md,PORT_MAP.md,port-map.json}; scripts/upstream/{omp_tool.py,omp-fetch.sh,omp-status.sh,omp-diff.sh,omp-report.sh}. Null frontiers intentional. Mapping is partial and not credited yet. Initial global rename-aware diff/report code needs commit/path/symbol enrichment and further review; not credited.
- Construction status: 00.2.1–.3, 01.1.1–.2 coded/self-reviewed, not technically verified. Local `git ls-remote` failed DNS (exit 128); no checkout or fetch receipt; 01.1.3 pending. No unit tests/full suite run this batch. No source integration or benchmark claims.
- Batch commit identity: this commit (Git cannot embed its own SHA); parent above; subsequent log should record actual returned commit SHA. Next independent code: complete report/mapping, fixture importer and maintenance lifecycle. No force push.

### Batch A2 — report enrichment and fixture source (2026-11-30)

- A1 commit pushed: 2b9410e965c431121e63e505732d99a2e7ff5661. A2 parent: 8592d5e1b2a2d5af6d10950e5d29a5744cb899c7. No UCE files touched.
- 01.2.1–.3 CODED: global rename-aware net inventory, candidate mapping/symbol and commit/path links, explicit non-ancestor status, pending items, no frontier advancement; failed first clone isolated. Source review only; consolidated Git scenarios pending.
- 02.1.1–.3 CODED: 29 source mapping records, seven pinned fixture files with exact Git blob identities and MIT notice, external importer and offline integrity verifier, ten authored semantic vectors. Upstream named-only cases are not claimed executable. No fixture or benchmark execution claimed. Source reviewed, integrity execution pending.
- 02.2.1–.3 remain open: direct manifest dependency inspection recorded in dev/upstream/omp-reference/README.md; full closure/build not verified, fallback interface prepared. 01.1.3 remains blocked by local DNS; no fabricated fetch receipt.
- Next independent work: OMP-10.1.1–.3 maintenance lifecycle and report; then obtain actual checkout and reference feasibility evidence. Construction tests not run; technical campaign deferred.

### Batch A3 — maintenance lifecycle (2026-11-30)

- A2 commit: 53cbbde678b5c59eb1501a23fd8a6a80fe63ba3b; A3 parent: 53cbbde678b5c59eb1501a23fd8a6a80fe63ba3b.
- 10.1.1/.3 CODED: stable change IDs, persisted pending ledger, explicit dispositions and evidence fields, offline triage proposal with stale/coverage checks, separate review/integration frontier rules, manual rollback and license workflow. No lock mutation or automatic port. Source reviewed; consolidated tests pending.
- 10.1.2 pending optional read-only CI. No actual checkout evidence; no Rust build. No UCE changes.

### Batch A4 — read-only upstream report CI (2026-11-30)

- A3 commit: 883fce9aeedafa07a357c710912f3eb03b56f890; A4 parent: 883fce9aeedafa07a357c710912f3eb03b56f890.
- 10.1.2 CODED: optional scheduled/manual CI with contents:read, pinned actions, checkout TaskDeck only, upstream checkout/fetch without executing upstream, report and fixture integrity evidence. One workflow-definition push trigger for initial evidence. No auto merge, issue write or lock update. CI receipt not yet observed. Hardened Git pathspec handling.
- Remaining independent tasks: 01.1.3 (actual successful checkout/fetch receipt) and 02.2.1–.3 (reference feasibility and stage-only adapter or justified fallback). UCE runtime still untouched. Next exact OMP-01.1.3; then OMP-02.2.1.

### Batch A5 — actual checkout evidence and bounded reference path (2026-11-30)

- A4 commit e05cce9060c58abaac9a3dc7a66783a8075a3684; A5 parent e05cce9060c58abaac9a3dc7a66783a8075a3684.
- 01.1.3 verified minimal behavior: [CI run 46357246507](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46357246507), job 141644105963 success; downloaded artifact 15348588998 and verified archive SHA-256 00ab7e6ae8ac586f06d6db7468a824c0d0c912007a28d541e0fa20670ca50853. Actual fetch candidate/checkout fbac17db52765f7e09916c08f9020000ef37a824, detached true, dirty false, ancestor true, fetch_performed true, observed 2026-11-30T05:06:06.025797Z. Zero net changes. GitHub runner checkout only, not persistent developer cache. All seven fixture blob hashes match upstream; CI fixture integrity success; SHA-256 retained in fixture manifest and evidence-20261130.json. Only last_fetched_commit advanced.
- 02.2.1–.3 completed preparation via explicit fallback: inspected actual source APIs and Cargo.lock (953 package entries, conservative dependency-name traversal 224 identifiers including dev/target alternatives; not target-specific cargo metadata); local DNS failure and no rustc/cargo, so build not verified. Added optional stage-only Rust source and sandbox runner, versioned protocol and explicit build procedure. No compiled/working Rust claim; use verified pinned fixture integrity and authored semantic vectors as reference fallback. No oracle execution or algorithm parity claimed. Full source/verification deferred to actual UCE + OMP-11. Source-only fallback is permitted by HANDOFF 23.
- Construction checks limited to actual fetch/status/report and fixture integrity (one CI run), no full regression or benchmark. No measured test-effort percentage. Existing mandatory CI remains unchanged. CI warning: pinned actions run Node 20 targets under Node 24; review updated pinned actions in later maintenance. No production UCE source touched.
- Lane A 21/21 incl OMP-10.1; overall 21/72; only Lane A source ready, not overall SOURCE_COMPLETE. Next exact OMP-03.1.1 once current HANDOFF 22 source checkpoint/ownership transfer is evidenced. Current HANDOFF 22 still PLANNED when inspected; do not overlap coder. No automatic review/integration advance.


**A5 delivery verification:** remote main read back at `cec01ead180bec3cce1e91e757694dfdb51c6cec`; counted 21 checked leaf subtasks. HANDOFF 22 on that HEAD still PLANNED; no source checkpoint or ownership transfer. A5 compare contains only developer reference, metadata and scripts. No further independent Lane A construction is required; consolidated verification remains deferred. This documentation-only update records the source commit without attempting a self-referential commit SHA.

### Batch B1 — source checkpoint reconciliation / original-coordinate foundation (2026-11-30)

- Latest HANDOFF 22 on 2d57353662bf395975779696a9edabbcf4f58e6e: TECHNICALLY_COMPLETE / USER_ACCEPTANCE_PENDING; no coder task remains; source delivery 891ab53f1, subsequent P/X/revision 6f9349dd9. Pin pre-OMP benchmark baseline 2d57353662bf395975779696a9edabbcf4f58e6e. User continuation authorizes Lane B after checkpoint; no HANDOFF 22 edits. Existing full server aggregate timeout, four legacy native self-test limitations and provider credentials absence inherited, not new PASS claims.
- 03.1.1–.3 completed: actual shared package internal/agentchat/uce/{contract,parser,resolve,compile,registry,revision,symbol_go,capabilities}. Existing Legacy/Unified adapters agent_uce.go, agent_uce_collect.go, agent_chat_uce_admission.go and native queue remain authority. Compatibility: retain uce-1, F/H/Q/P/X syntax and stored quoted-destination shape; old ambiguous insertion placement fails closed with explicit repair; newly allocated IDs use n+base36 counter, old numeric refs remain readable, no reuse. No new runtime/reader. See upstream/oh-my-pi/UCE_RECONCILIATION.md.
- Early source implementation (not crediting remaining subtasks): parser ownership/body/revision framing fixes; original byte-coordinate replacement grouping, H subrange bounds, cp/mv destination flags, byte-preserving range copy/move, exact native changed targets incl delete, create flag, no-op gating. Existing registry high-water mark, fail-closed unreadable metadata, shared process registry instance, H backing F lookup. No full suite run. Still need delivery/active coverage, durable multi-process behavior, CAS retention/pins/receipt, register persistence, block support, guard/recovery/preview, Q provenance and technical verification. Construction only; do not claim verified equivalence.
- Next exact: OMP-03.2.1 and 03.2.2; then 03.2.3. Local Git DNS fails (exit 128); direct connector commit authorized. Need CI compile/targeted verification at current batch; no fabricated PASS.

### Batch B2 — native snapshot and delivered coverage foundation (2026-11-30)

- B1 source commit: 3706b71ec1175b0b890bc533bba75f32b95d85a1. B2 parent: 3706b71ec1175b0b890bc533bba75f32b95d85a1.
- Code: native line reader stores bounded exact source bytes from the SAME read when existing SHA-256/redaction proof is valid; local-only ZIP member uce_snapshots/NNN.raw (max 1 MiB each, 4 MiB aggregate independent bound). Native TXT companion emits header/hash but omits reserved raw member bodies. Only exact displayed numbered report rows, proof hash and raw source digest authorize coverage. Raw pack entries require exact displayed companion entry; generated artifacts never become F. Reject truncated overall observations conservatively. No additional source reader. Both pipelines now attach uce_catalog inside native JSON to preserve receipt parsing. Q requires same-receipt F bindings. Registry validates coverage/digest, deduplicates identical receipt records, enforces capacity for snapshot/allocated records.
- This is partial 03.2 implementation, not checked yet: active context after compaction/delivery ACK, proof carry, CAS retirement/multi-process behavior and post-receipt mint still need completion. H projection from old symbol reports is not emitted by this new path until exact symbol/block coverage is wired; no invented H authority. Q exact matched-line content/revision comparison needs follow-up. Native companion reserved-prefix exclusion deliberately differs from generic all-member export; document and verify in OMP-11. Existing native manual ZIP still contains complete raw evidence.
- CI B1 run 46364953636: bounded Collection coverage job step PASS; live provider Go step PASS (server package compiled), existing Agent bootstrap JS step FAIL; aggregate core still running at observation. No full regression claim; inspect actual failure and impacted checks next. No new construction unit suite run.
- Next: complete OMP-03.2.1 active proof and 03.2.2 retention, then post-receipt binding. Do not claim checkpoint SOURCE_COMPLETE.

### Batch B3 — CI repair and evidence schema migration (2026-11-30)

- B2 source commit: `92b3a75124b4e667c0f8254515b55a6ce288798e`. CI B2 native COLLECT run [46365616236](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46365616236) failed with `name 'json' is not defined`; Go run [46365616289](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46365616289) failed to compile the corrupted regex source. Both defects corrected in this commit. B1 [46364953636](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46364953636) had native observation JSON parsing errors; B2 switched the catalog to a JSON field. Agent bootstrap JS failure also observed; cause not established. New CI result not yet observed.
- Delivered proof version 1 marks new F snapshots only. Older F/H/Q-backed snapshots cannot authorize a new edit on unverified coverage; targeted native COLLECT required, existing history/queued native packages untouched. Conflicting revisions in one collection cannot regain coverage through later reports. Bound coverage range count and compute line count once. No weakening of native approval/mutation boundary. Active provider delivery/compaction proof, Q matching and H projection remain pending; 03.2 not checked.
- Next exact OMP-03.2.1 / .2; inspect CI compile and impacted native receipt checks before further source credit. Overall remains 24/72. No consolidated verification or benchmark.

### Batch B4 — exact Q match projection and release integrity (2026-11-30)

- B3 commit: `44f025c71fa5ce9a261704eec1ab34809c817e77`. CI [46366080942](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46366080942): syntax/whitelist COLLECT PASS; durable command History PASS; release manifest FAIL (8 stale checksums). Repaired all 8 entries from actual runner CHECKSUM_REPAIR evidence at that exact SHA; compare shows no changed native source in intervening commits. [46366080992](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46366080992): bounded coverage PASS, native queue retirement PASS, live owner provider selection Go PASS, Agent bootstrap JS FAIL; core aggregate pending at observation.
- Q issuance checks both native execution and coverage statuses, declared count, match headings and fenced context rows, each hit line against same-receipt fully delivered F snapshot, duplicate hits, and matching-line completeness within each pinned file. Reject missing/ambiguous/mismatched or incompatible evidence instead of fabricating authority. Conservative projection, not proof of atomic workspace-wide search. No additional live source read or edit path. Remaining active delivery/compaction, H block projection, retention and post-state work unchanged; 03.2 still open. New CI not yet observed.
- Concurrent lifecycle commits through `ef60a3d107fc96c0c0cbc51ca785e8271f2d2071` preserved; no overlapping source overwritten.

### Batch B5 — final-row bound correction (2026-11-30)

- B4 pushed `8644a38d30f944e270398a501a7a1dd7bbd7eecb`; self-review caught one-based native row used as zero-based slice index. Corrected before further integration; added one essential focused regression for last-row hit, stale content and omitted hit. No claim of execution or PASS yet. Current next OMP-03.2.1 active delivery/compaction proof, 03.2.2 durable retention/carry-forward, then 03.2.3 post-state binding. No new leaf credit (24/72). Concurrent main commits preserved.

### Delivery checkpoint B1–B5 (2026-11-30)

- Source commit B5 `580620f859586071af33698942a28a48374e596f`; observed main `f359920f4f46f324bdc632428b151840f0a2a7ad` includes B5 (Git compare status ahead). Other concurrent lifecycle work retained. Source-only construction; not SOURCE_COMPLETE and not TECHNICALLY_COMPLETE.
- B3 [agentchat CI 46366080992](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46366080992), core job 141671990201: internal/agentchat/uce PASS (1.657s); server aggregate FAIL: TestAgentChatLegacyCollectionFeedsPatchProposal, TestAgentToolContinuationExactCallIDAndOnceOnly, TestAgentCLP050204RebaseAfterArchivedHistoryRetainsGoalAndReceipt, TestAgentAutoFeedbackResumeRevokedDuringTransportRetry, TestAgentPlanAdmissionRechecksCurrentMilestoneAndConsent, TestAgentRunCollectionRepeatedShapeReadsChangedSource. Cause attribution/reconciliation pending; do not mark these inherited or fixed without baseline evidence. Agent bootstrap JS also FAIL.
- B4 [native CI 46366603275](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46366603275): syntax/whitelist COLLECT PASS; durable console/History PASS; repository source integrity and release manifest hashes PASS; final UI/Go protocol step still in progress when inspected. B4 [agentchat 46366603318](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46366603318): live owner selection and native queue retirement PASS, bootstrap JS FAIL, core job in progress. B5 [agentchat 46366681345](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46366681345) queued at observation; focused regression execution not verified. No new leaf credit beyond 03.1 (24/72). One focused test authored; no locally executed full suite or measured test-effort ratio.
- Next exact: OMP-03.2.1 active delivery/compaction proof and impacted CI repair; 03.2.2 persistent retention/carry-forward, then 03.2.3 receipt-bound post-state. No owner test required until technical delivery.

### Batch B6 — durable registry transaction and retention foundation (2026-11-30)

- Parent main `5eea2d2f8529be0f48d0308782c1c9689dbfafb6`; concurrent lifecycle/CI repairs preserved. Registry now reloads committed metadata per transaction under a canonical-root process mutex plus stable private flock on Linux/macOS. Scope-keyed records prevent identical P IDs from overwriting different owner/session/workspace records. Immutable same-scope package conflicts fail closed. Native F/Q/H/P/X identity and native execution boundary preserved. CAS objects checked against SHA-256, bounded to 8 MiB/object and 256 MiB referenced storage, metadata bounded to 32 MiB; GC only verified orphan CAS objects after successful metadata commit. Pin closure retains dependencies transitively; expiry of protected refs no longer silently destroys pending proposal evidence. Range normalization merges only adjacent verified ranges of one snapshot. Two focused tests authored, not yet run. Cross-process lock remains unsupported on platforms other than Linux/macOS (same limitation as Agent Store); directory fsync best effort. Existing manual source/History untouched.
- Still open: active delivery vs historical proof, actual receipt-bound terminal unpin and carry-forward across versions, Q/H projection across compaction, Unified UCE path verification. No new leaf credit yet (24/72). Next 03.2.1/03.2.2. Local build unavailable; mandatory CI is evidence, not presumed PASS.

### Batch B7 — exact provider-attempt active-context projection (2026-11-30)

- B6 `02402980e04e1d3ef2d4f5fef5f788ef6d587a66`; CI [46368999881](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46368999881) core job 141681229509: UCE package PASS (1.423s), agentchat PASS (37.245s), server CLP20 PASS (27.505s), server Agent PASS (65.395s), selected server race suite PASS (11.430s). Overall workflow FAIL at existing `collection_guard_test.go:71:46` unkeyed external struct literal in go vet; Agent bootstrap JS FAIL at line 1646. Do not claim complete verification. B6 package suite includes new focused tests.
- B7 source: exact canonical provider payload projection for legacy attempts, matching unique committed native function call/output bytes and project ID; only verified, nontruncated native COLLECT with a UCE catalog; no authority from user narration, summaries, changed retry body or remote conversation ID. Checksum binds latest projection to run/attempt/payload; bounded to 32 receipts, optional and discarded if private audit budget exceeded. No raw prompt/source persisted by projection. Store exposes latest projection only for returned attempt and acknowledged/completed run; this is active-context evidence, not native mutation proof or a guarantee of remote history retention. Both canonical Responses and Chat Completions tool-output format supported. Stateful historical/delta-only context is conservatively unknown. New focused test authored, not yet executed.
- Remaining: actual historical delivery accumulation and resolver/feedback consumption, Unified equivalent projection, receipt-bound post-state and carry-forward/unpin. 03.2.1 and .2 remain partial; no new leaf credit (24/72). No changes to retry/ACK authority.

### Batch B8 — conservative carry candidate and project/worktree scope (2026-11-30)

- B7 `c31db83cc61bbdc10a5f0d59ba81a5500566f92c`. B8 parent `c31db83cc61bbdc10a5f0d59ba81a5500566f92c`. Added pure bounded carry candidate adapted from pinned OMP store.rs `carried_seen_lines` (same-coordinate equal rows, stricter raw-byte uniqueness and neighboring context); no automatic promotion, no receipt fabricated, no active proof inherited. Duplicate/shifted/changed rows are excluded; identical raw version retains only previous coverage as candidate. One focused test authored. This is a conservative subset, not complete Myers diff/recovery parity.
- Registry scope now includes canonical execution worktree path and project key+ID. Unified native collection catalog uses the actual execution server, not the owner root to read another worktree's artifact. Legacy project-unbound refs remain readable as metadata but cannot authorize a new scoped edit; use targeted native COLLECT. This is intentional fail-closed migration; no legacy queued package or native History deleted.
- 03.2 remains partial: post-state receipt currently lacks authoritative per-file before/after bytes and complete mutation manifest; cannot promote carry candidate or mint post-state refs until that producer exists. Active wire projection not yet accumulated or used for resolver/feedback and Unified path remains pending. No new checkbox credit (24/72).

### Delivery checkpoint B6–B8 (2026-11-30)

- B6 `02402980e04e1d3ef2d4f5fef5f788ef6d587a66`, B7 `c31db83cc61bbdc10a5f0d59ba81a5500566f92c`, B8 `0aaf8429828920023725772720be0eec77fdce04`; observed remote main `0aaf8429828920023725772720be0eec77fdce04`. No force push. [B6 core CI 46368999881](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46368999881): UCE/agentchat/CLP20/server Agent and selected race suite PASS; go vet and UI bootstrap FAIL (see B7 log). [B7 CI 46369839822](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46369839822) in progress at last observation; [B8 CI 46370153616](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46370153616) not yet complete. No claims of B7/B8 test pass. No consolidated verification or benchmark.
- Scope decisions: existing refs without project identity cannot authorize edits under the new project-bound scope; new targeted native COLLECT required. Cross-process locking supported only on Linux/macOS; CAS cap counts referenced bytes, not a guarantee against crash or cleanup failure leaving orphan bytes. Pinned dependencies survive expiry but terminal unpin not wired, so registry may report capacity exhausted; do not silently evict pending evidence. Carry function is candidate-only and not yet connected to native receipts. Active projection records only exact canonical legacy inputs, not remote server history and not a native ACK. Unified execution proof and historical accumulation remain open.
- Next code: inspect trusted native receipt producer and Unified prepared payload/response commit path, wire historical and active evidence without changing ACK authority; add exact per-file post-state receipt proof and terminal release; then enable carry candidate under that proof. Continue OMP-03.2 before OMP-04. Progress remains 24/72 (33.33%).

### Batch B9 — native byte-exact write and post-state evidence producer (2026-11-30)

- Parent `655b905745bfa94589ed3414dc1c21181822f078`; B7 CI 46369839822 core UCE and agentchat suites PASS, aggregate fails at existing collection_guard_test.go unkeyed literal; bootstrap JS FAIL. B8 results not yet verified.
- Native source audit found create old-digest mismatch (compiler emitted SHA256(empty), writer interpreted any old digest as existing-file requirement), and legacy _write_text uses newline-normalized comparison, risking a no-op for CRLF→LF-only UCE edit. Fixed create/modify discrimination and exact bytes comparison in the existing writer, plus post-write SHA-256 check, no parallel writer. Old create package with SHA256(empty) accepted only when explicit create and target missing. New create package uses empty old digest.
- Native runner now optionally emits `uce_post_state` version 1 at successful completion under its existing mutation lock, only pure uce-1 OPS, 1–64 unique exact declared targets, no executed follow-up or validation/manual action, package SHA binding, actual before metadata and final exact raw-byte hash/size/missing state per target matched to expected OPS. Reject changed/symlink/nonregular/oversized evidence. This is declared target proof, NOT whole workspace completeness; does not change generic PATCH outcome or create model authority. No raw source in receipt. Existing native History carries structured patch_result; next wire trusted History consumer and verify actual transport before using receipt. Source release checksums updated and old hash matches verified in code. No new subtask credit (24/72); no new tests executed in this batch.

### Batch B10 — trusted native History post-state consumer (2026-11-30)

- B9 `9e027efd80f573003a78cf4cfa1ede559a45eebd`; parent `e28be851ef5ae7863827a3912fa0c25b199779c5`. Native History projection checks exact approved successful archive bytes, project key/ID, UCE protocol and manifest/OPS target set, runner result status/stage/rc/package SHA and each declared path before/after raw hash/missing state against package content. Reject duplicate paths, wrong project, incomplete/oversized evidence, invalid create/modify/delete, or wrong new byte digest. Optional bounded metadata in existing native feedback; if proof absent or too large, ordinary result stays unchanged. Live native PASS may adopt a same-run verified History proof when available. Archive-only; no second source reader. No post-state F mint and no active authority from native PASS alone. Need consume durable proof after actual model delivery; pending receipt-gated carry and terminal unpin. Concurrent lifecycle commits preserved. First B10 write attempt failed in GitHub service; no ref moved by that attempt.
- No additional leaf credited (24/72). No new test executed in this batch. Next OMP-03.2.1–.3. CI evidence pending.

### Batch B11 — receipt-bound terminal proposal retention (2026-11-30)

- B10 `8bb5f02394a55f9f51f265d2efbf71b7a6f97570`; parent `c50d151c2434503ddff9764a108b32a32e6d010d`. New P records store immutable package binding index; terminal receipt/run metadata separate from CAS artifact. Exact native PASS + committed provider ACK + verified complete declared-target History proof can release the P pin in both legacy and Unified acknowledgement paths. Recheck package bytes, project/worktree and target proof before release. Idempotent same receipt; conflict fails closed. Terminal P cannot be revised or pinned again. New proposals rely only on dependency closure, not duplicate explicit F/H/Q pins. Independent old-version pins are retained rather than guessed/unpinned. Failed/unknown or missing/oversized proof stays pinned and needs later lifecycle/recovery work. Best-effort cleanup never changes provider ACK or retry semantics.
- No new checkbox credit (24/72). Pending: recovery/restart terminal cleanup, historical delivery accumulation/active consumer, carry promotion and post-state F mint; CI B9 native workflow success (46371006845), B9 core/B10/B11 verification pending. Concurrent lifecycle commits preserved; no force push.

### Delivery checkpoint B9–B11 (2026-11-30)

- B9 `9e027efd80f573003a78cf4cfa1ede559a45eebd`, B10 `8bb5f02394a55f9f51f265d2efbf71b7a6f97570`, B11 `79d2632d92ca3340bd06d16e1c144ebac7560124`; remote main `79d2632d92ca3340bd06d16e1c144ebac7560124`. Concurrent lifecycle commits retained, no force push. B10 transient GitHub GraphQL write failure recovered on current main; no duplicate ref update.
- B9 [AgentChat protocol core 46371006884](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46371006884) PASS both jobs, including UCE 1.439s, server Agent aggregate and selected race suite, and previous go vet/bootstrap gates. Prior concurrent lifecycle commits repaired vet/bootstrap. [Native COLLECT/PATCH History 46371006845](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46371006845) PASS all steps including release checksums. These are existing CI suites, not dedicated proof of native per-file receipt transport or all new features. [B10 46371454969](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46371454969) last observed: agent-failed-queue=success, agentchat-core=in_progress. B11 observed workflow runs: 46371733229 TaskDeck Agent Chat protocol core in_progress; 46371733198 TaskDeck Remote Agent (Go) in_progress; 46371733203 TaskDeck Remote Portal (PHP) success. No consolidated benchmark or owner verification.
- Native receipt proof deliberately covers only declared pure UCE target paths (max 64; files max 8 MiB), not the entire worktree, excludes executed follow-ups and profiles, and may be absent when History/approved archive not available or feedback budget exceeded. PASS remains native outcome, not proof of model-visible bytes. Existing native History and approved ZIP remain local. Terminal P release requires exact verified proof plus durable ACK; old explicit F/H/Q pins, failed/unknown outcomes, and restart recovery remain unresolved. No claim that all pin paths released. No post-state F authority or automatic rebase yet.
- Checklist remains 24/72 (33.33%); source work in 03.2 expanded but no extra leaf completed. Next implement exact historical delivery records and Unified prepared-input/response proof, wire validated candidate carry against before/after bytes and coverage, add recovery terminal release and post-state mint, then move to OMP-04. Source/technical gates remain open.

### Batch B12 — bind historical delivery to actual wire response (2026-11-30)

- Parent `4928fcd458039418077a3329c48cf4623ac4d430`; B11 CI 46371733229 both jobs PASS. New native catalog producer records exact final observation and catalog SHA256 against the actual scoped reference list in one registry transaction, before egress. Pending binding does not confer delivery. Legacy actual successful request and Unified successful provider adapter completion project only canonical tool outputs physically present in exact final retry payload; bounded evidence saved in registry on provider return, not a native mutation ACK or response journal commit. Both APIs and changed retry bodies use the same projection. Historical proof remains separate from active context; existing legacy active sidecar not widened. Scope/receipt matching required; resolver rejects F/H/Q without confirmed historical delivery, including pre-B12 refs, with targeted COLLECT guidance. Existing queued packages untouched. Untyped textual fallback and unverifiable remote-history references do not receive delivery authority. Failed storage never replays native/provider calls.
- Current gaps: Unified active projection durable journal association, post-state ref issuance/carry, restart cleanup; no historical proof inferred from compacted summaries or remote state. No new leaf credit (24/72); CI pending. No new full suite run.

### Batch B13 — receipt-bound post-state F references in feedback (2026-11-30)

- Parent `3292e3e064c5e93f347b5c6c180e35262a0e0a09`. Implemented actual carry-forward consumer: exact scoped parent snapshot bytes and confirmed historical coverage only, bounded union; derive conservative candidate from verified native before/after package state and preserve parent SHA in new immutable F. Only unchanged same-coordinate unique/context-supported rows; no authority for new/changed/shifted/duplicate/unseen rows or create/delete. New F has pending exact observation binding until successful provider delivery. Both Legacy and Unified feedback prepare path add bounded catalog BEFORE durable intent; re-read matching native History and approved archive, never live source. If proof missing, expired, oversized or catalog exceeds existing 4 KB feedback limit, preserve original feedback unchanged; require targeted COLLECT. Existing ACK/once-only/native admission not changed. Both provider payload APIs recognize exact typed native post-state outputs for historical confirmation.
- Remaining: durable Unified active wire projection keyed by immutable run/attempt; restart cleanup for terminal P; focused regression and CI; post-state references are historical only, no active inference. No new leaf credit yet (24/72). B12 CI not yet verified.

### Batch B14 — durable exact-input coverage and receipt recovery (2026-11-30)

- Parent `a3da661bb272a93dbd6a67456664566fccbbaa3d`. Registry persists bounded exact successful wire delivery evidence per ref (up to 8 inputs), separately from first historical delivery. Query requires explicit scope/run/attempt/payload digest; compacted/different payload gets no inferred active coverage; no claim of remote context retention or provider ACK. Both Legacy and Unified record same input index; active consumer must still bind current canonical response fence. Added one focused registry test for pending vs historical authority, cross-scope, reopen, exact input and carry (not yet executed).
- Terminal pin recovery now reuses committed acknowledged ledger and recent four archive segments, max 16 eligible successes, exact package index, actual execution server scope. Same-run verified History can supply missing proof for local release without replay or modifying already delivered output. Unified ACK cleanup uses the committed candidate even when Save archives the active row. Verified native feedback retained even if no carry candidate or catalog too large. Older unindexed explicit F pins, failed/unknown cases, oversized proof not emitted by History, and older archive segments still not auto-released. No native mutation or ACK authority changes.
- CI B10 46371454969, B11 46371733229, B12 46372664477 AgentChat core both jobs PASS; B13 46373139827 in progress at inspection. B14 CI pending. No consolidated verification or benchmark. 03.2 source substantially implemented; no additional checklist credit until active consumer/recovery gaps addressed. Total 24/72.

### Delivery checkpoint B12–B14 (2026-11-30)

- B12 `3292e3e064c5e93f347b5c6c180e35262a0e0a09`, B13 `a3da661bb272a93dbd6a67456664566fccbbaa3d`, B14 `69162c8bdc0f19fd1289b59390b44422d35386b9`; observed remote main `3f1d543b16d1204d51567a5b276882a158359d2c` includes all three. Concurrent native e2e test commits preserved. Checkpoint copies acknowledged rows before Save/compaction; post-CAS pin cleanup cannot select a shifted slice entry. No force push.
- B10 [46371454969](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46371454969), B11 [46371733229](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46371733229), B12 [46372664477](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46372664477): AgentChat core PASS both jobs. B13 [46373139827](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46373139827) failed-queue job PASS, core in progress at observation. B14 [46373607925](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46373607925) queued at observation. No PASS assertion for B13/B14 new source or focused test. No consolidated verification/benchmark.
- Historical coverage and post-state carry connected in both typed feedback pipelines; older refs without exact delivery evidence need targeted native COLLECT. Active input index bounded to 8 observed inputs/ref; not automatically remote active context, not yet consumed through canonical response fence. Carry only unchanged same-coordinate unique raw rows with adjacent context. Changed/shifted/duplicate/created/deleted/unseen scopes require fresh COLLECT. Full per-file proof omitted by 4 KB feedback budget still cannot mint/release through current path. Startup/sync recovery bounded to 16 matching receipts and four recent archives; older explicit pins, failed/unknown and worktree archive recovery limits remain. No scope widening or extra reader.
- Progress remains 24/72 (33.33%); no SOURCE_COMPLETE. Next inspect B13/B14 CI, finish active consumer, retain full proof separately from compact output, H/truncation and bounded recovery, then OMP-04. Owner acceptance not requested yet.

### Batch B15 — complete local post-state proof outside feedback budget (2026-11-30)

- Parent `7a95f04a745231b3eab3f5dfb005a1b7325d4bcc`; B13 AgentChat core workflow 46373139827 PASS, B14/checkpoint pending at observation. Existing trusted History selector now returns the complete verified per-file proof separately, only after the unique match is established. Same package/project/run/selection gates, no independent History or source reader. Compact feedback carries proof digest/count and local-only marker rather than dropping authority when full rows exceed 4 KB. Carry and acknowledged pin release independently re-read full verified local proof, not model-facing JSON. Large catalogs still fall back safely to ordinary bounded feedback. Added one focused 64-target feedback-budget regression, not yet executed. No new leaf credit (24/72). Native History retention and 64-target/8 MiB bounds unchanged. Next active-consumer binding and H projection.

### Batch B16 — bounded AST-backed H projection (2026-11-30)

- Parent `bcec78d48ec614c36628072b76ed34dda12a68d8`. Native COLLECT now emits up to 32 H references for uniquely named, syntactically valid Go function declarations including attached docs, only if exact full physical line range is covered by the same immutable F. Uses Go AST physical coordinates (ignores //line remapping), rejects adjacent same-line content/trailing comments, duplicate names, parse errors and partial coverage; explicit F range fallback remains. Registry H binds same receipt/path/raw SHA/F, participates in observation delivery binding and dependency retention. No additional source read or external parser. H resolver requires one exact path/span and same receipt. One focused regression authored, not yet executed. This is an initial Go-only safe subset for OMP-05, not complete block/language support. Catalog size still bounded by existing observation limit. No checklist credit yet (24/72).

### Batch B17 — exact-input active coverage consumer and carry exclusion (2026-11-30)

- Parent `b847fadb6fc87c67fb1935a2aaf9b6573bc6a3da`. Corrected active query: post-state catalog describes historical carried coordinates, not raw source in that payload; never counts it as active. H/Q require same-payload backing F, same receipt and valid coverage. Existing historical authority unchanged. Added focused regression proving post-state catalog can confirm historical delivery but cannot confer active source.
- Both pipelines consume exact wire index for bounded diagnostic counts only. Legacy after durable completed response save/recovery, revalidates canonical run/attempt sidecar; Unified after provider event publication and feedback ACK path returns successfully (not a claim of terminal manager commit). No source or credentials logged; no session-global active cache or permission from prior request. Future delta/preview path must bind its own exact current payload before using active coverage. No changes to native admission or retry behavior.
- Remaining: complete truncation handling, Unified terminal journal proof for any future delta consumer, older archive/pin cleanup and cross-language H support (OMP-05). No new leaf credited (24/72); CI B15–B17 pending. No full benchmark.

### Delivery checkpoint B15–B17 (2026-11-30)

- B15 `bcec78d48ec614c36628072b76ed34dda12a68d8`, B16 `b847fadb6fc87c67fb1935a2aaf9b6573bc6a3da`, B17 `c1bd40ada03230a4aa7a9d0a587c4ab59ae90678`; remote main observed `c1bd40ada03230a4aa7a9d0a587c4ab59ae90678` includes these source batches. No force push. B15 complete native History proof stays available to carry/release even if provider output exceeds 4 KB; digest and file count summarize omitted proof. B16 Go-only AST H source subset, physical range coverage and receipt-bound F backing. B17 direct wire diagnostics exclude historical-only post-state catalogs; Legacy diagnostic after committed response, Unified after published response and ACK path, not a terminal run-journal guarantee.
- CI [B13 46373139827](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46373139827), [B14 46373607925](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46373607925), [checkpoint 46373888095](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46373888095) AgentChat protocol core PASS. [B15 46374190837](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46374190837) and [B16 46374428054](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46374428054) failed-queue jobs PASS, core still running. [B17 46374655958](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46374655958) both jobs running at observation. Three focused regression additions not yet verified. Remote Agent Go jobs of earlier batches were cancelled, not PASS. No consolidated verification/benchmark.
- Current conservative truncation rule rejects a clipped native observation as a whole; no source authority from concatenated prefix/suffix, require narrower native COLLECT. Go H emission capped to 32, 1 MiB source per parse; only uniquely named whole-line function declarations (including doc comments), not general language/block/usage parity. Active diagnostic never authorizes mutations or automatically implies next-request/remote context retention. Older pin/archive and Unified terminal recovery limitations remain. No additional subtask credit (24/72, 33.33%); next 03.2 reconciliation before 04. SOURCE_COMPLETE and owner acceptance not reached.

### Batch B18 — named batch-local register IR (2026-11-30)

- Parent `36880eca62b8556216f2608f058c9ba76e5e7692`; B15–B17 AgentChat core both jobs PASS. Adapted pinned OMP clipboard.rs resolution/sequence logic to native UCE raw-byte original-coordinate plan; retains cp/mv/compose. `cut F1:100:299 @h` captures immutable exact bytes, stages deletion; `paste @h F2:after:50` or quoted new path, repeat at distinct gaps; no full old code in model output. Named aliases proposal-local, single assignment, 16 registers, 1 MiB each, 4 MiB total. Unknown/empty/unused cut, overwrite, overlap, whole-file cut and same-gap ambiguous paste rejected; whole-file move uses mv. No runtime/clipboard store, no source reads. Auth scope inherited from verified F/H resolver. Focused test authored; CI pending. OMP-04.1.1/.2 source checked; .3 native source-only preflight and persistent 04.2 pending. OMP-03.2 residual work remains open. Checklist dashboard reconciliation in checkpoint.

### Batch B19 — register contract, targeted recovery and checkpoint (2026-11-30)

- B18 `01fac785d290344b76c186d43becb236bba4aeb4`; parent `01fac785d290344b76c186d43becb236bba4aeb4`. Runtime tool description and UCE instructions advertise only implemented batch-local cut/paste; capabilities and AI contract aligned. No persistent alias advertised. Truncated native COLLECT now explicitly says no new reference authority and asks for narrower native COLLECT; existing native status/receipt and general partial evidence unchanged. Typed expired/scope rejection gets targeted COLLECT guidance. MAP-02 local commit recorded. Dashboard 26/72 (36.11%), Lane B 5/45, source 26/66 (39.39%), tasks 8/24, phases 3/12. 04.1.1/.2 coded, no other new leaves checked.
- B15 [46374190837](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46374190837), B16 [46374428054](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46374428054), B17 [46374655958](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46374655958) both AgentChat core jobs PASS. B18 [46375780603](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46375780603) in progress at last observation. B19 CI not yet observed. Focused new register test not yet confirmed. No consolidated benchmark.
- Native preflight audit: existing preflight.files adds every file to target_paths and rollback set; do not simply add read-only reuse source paths as mutation targets or weaken rollback contract. Next implement strictly scoped source-only preflight for data-only UCE, preserve exact mutation targets, then receipt-gated persistent registers. Batch-local registers are intentionally not published, so failure/UNKNOWN cannot leak clipboard state; persistent lifecycle not implemented. OMP-03.2 still open (Unified terminal proof for delta consumers and bounded older pin cleanup); safe clipped-observation denial preserved. No force push or runtime replacement. SOURCE_COMPLETE not reached.

### Batch B20 — source-only native preflight for reuse (2026-11-30)

- Parent `8c9713824499e648066edfc2b22776ad533c6cba`. Immutable source digests now retained for cp/mv/compose/use/cut; version aliases rejected even when source is not changed. Compiler includes read-only source precondition with exact path/existence/SHA256 and includes it in resolution digest, separate from mutation targets. Native schema/runner preflight reuse existing checks under mutation fence; read_only exception only pure uce-1 write/remove OPS, disjoint from declared and operation targets, exact digest/existence, no aliases or anchors, existing non-link path validation. Other native formats retain previous target promotion. Rollback and native post-state targets remain mutation-only. Older runtime rejects unknown read_only field rather than weakening proof. Updated release checksums verified against original bytes. No new test execution or leaf credit yet; source preflight regression and lifecycle follow. B18/B19 CI pending at last inspection.

### Batch B21 — native preflight physical identity guard and focused regression (2026-11-30)

- Parent `cedb75964cfb9d3b13a033fc4f4c50694574d79a`. B20 read-only native preflight hardened to reject physical aliases (hard links/case-insensitive equivalent path) to mutation/preflight files, and explicit post/failure/manual actions alongside source-only exception. Uses existing native path validator and mutation fence. No new writer or reader; existing validation profile policy unchanged. Native read-only metadata cannot broaden rollback exemption to another kind. Release checksum refreshed. Focused Go-to-native validation regression covers successful disjoint source, drift rejection without writing destination, hardlink alias denial when supported. Not yet executed at checkpoint.
- B18 [46375780603](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46375780603), B19 [46376124615](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46376124615) AgentChat core both jobs PASS; B19 native History [46376124690](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46376124690) PASS. B20 [46376625723](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46376625723) core and [46376625562](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46376625562) native running at observation. B21 not yet verified. 04.1.3 source coded; OMP-04.1 complete at construction gate, not verification gate. Dashboard 27/72 (37.50%), Lane B 6/45, source 27/66 (40.91%), tasks 9/24, phases 3/12. Persistent registers remain unimplemented, no alias outside a proposal advertised. OMP-03.2 terminal/older retention gaps remain. Existing out-of-band filesystem changes after preflight are not eliminated by advisory mutation lock; native operation SHA gates protect mutation targets, no claim of cross-process filesystem isolation. No force push. SOURCE_COMPLETE not reached.

### Batch B22 — reconcile concurrent UCE approval/lifecycle changes (2026-11-30)

- Parent `8bf6b67bbf56940c75e700d568665715ac534db7` includes parallel HANDOFF21/22 changes after B21. B20 and B21 AgentChat core and native History CI PASS. Audit found random ZIP comment + randomized archive member order made recompiled approval SHA impossible to match; compiler now deterministic per exact project/patch/proposal/call with stable archive order, different call IDs remain distinct. Regression authored. Registry lifecycle LoadProposal was called under Begin (non-reentrant lock): now load separately and use existing immutable CAS replacement under transaction. Preserve concurrent invocation/argument-bound P IDs and lifecycle projection.
- Restored full local History proof consumer (B15) in both carry and acknowledged release; restored strict H same-receipt/single-path span gate (B16). Preserve canonical JSON native result instead of replacing with compact string, attach short proposal/summary only if no pre-bound catalog and size fits; bound catalog unchanged. This prevents loss of native receipt and exact observation digest. No persistent register exposed yet. Checklist remains 27/72; B22 CI pending. No force push; concurrent coder changes retained except targeted correctness repairs.

### Batch B23 — receipt-gated persistent named registers (2026-11-30)

- Parent `085da712603e262b4c62bd7956c39b02db16c966`. Explicit `keep @h` marks a previously cut and used batch register for retention. A later `paste P... @h F2:end` (or quoted new path) addresses immutable detached historical bytes by exact P/name, not a mutable global alias. Existing cut still requires at least one paste in its own proposal; keep never authorizes deletion without paste. Staged source ref/path/span/raw digest + exact bytes stored inside existing bounded private P CAS artifact, max 16/1 MiB each/4 MiB total; no duplicate clipboard DB. Resolution digest and invocation ZIP comment bind staged exports. P registration retains exports from actual queued resolution, not model content. Registry publication requires exact terminal receipt/run metadata set only by native History verification + committed ACK; generic terminal projection/FAIL/PARTIAL/UNKNOWN cannot publish. Lookup is owner/session/project/worktree-scoped and TTL/eviction bound; dependent pending P protects parent P. Same persisted bytes survive reopen/hot switch; destination still requires fresh verified F. Explicit saved-paste is independent of original live file, because source cut already landed. Focused regression authored; CI pending. Legacy queue path wired; Unified native UCE admission/export staging and prompt/revision checks still need reconciliation before advertising persistent grammar. No extra leaf credit (27/72).

### Delivery checkpoint B22–B23 (2026-11-30)

- Source commits B22 `085da712603e262b4c62bd7956c39b02db16c966`, B23 `c2cdb0d1e8eef730127d7cbc27124bbe19c5968d`; remote main `c2cdb0d1e8eef730127d7cbc27124bbe19c5968d`. Parent `8bf6b67bbf56940c75e700d568665715ac534db7` incorporated other coder's UCE/21/22 changes. No force push. Reconciled exact approval bytes, registry nested lock, full local proof/H receipt and canonical JSON feedback. Staged persistent registers use existing immutable P artifacts, explicit keep and P-qualified paste; no publication without exact native proof + committed ACK. Batch-local cut must still be pasted. 24h default registry TTL, bounded LRU and dependency pins; no extra clipboard service.
- CI B20 [46376625723](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46376625723), B21 [46377000083](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46377000083) AgentChat core both jobs PASS; B21 [46377000062](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46377000062) native History PASS. B22 [46378890681](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46378890681) UCE package suite PASS (2.003s), failed-queue job PASS, core aggregate FAIL in five CLP20 tests: TextFallbackAdvisoryPreservesExactObservation (four subcases), VerifiedStallPreservesReceiptAndBoundsReplan, RenamedReadIdentityRetainsVerifiedDuplicateAndTargetsMissingScope, ArchivedLegacyPackUnknownResumeAcrossUpgrade, RealPackSchemaUpgradeAcrossRestart. Root cause not isolated; concurrent baseline has no observed workflow run for its exact SHA. Remote Go cancelled, PHP PASS. B23 [46379210798](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46379210798) both jobs still running when inspected, no PASS claim for saved-register regression. No consolidated benchmark.
- Remaining blockers before crediting 04.2: wire Unified native UCE admission/queue/persistent staging (legacy path implemented), ensure P/name result publication is accessible through the correct feedback/ACK path, revision compatibility and prompt capability advertisement; investigate CLP20 failures without weakening tests. Current durable register API is not advertised to models. Old pin cleanup and Unified active coverage terminal fence still pending. Checklist remains 27/72 (37.50%), source 27/66 (40.91%); no SOURCE_COMPLETE or user acceptance request.

### Batch B24 — Unified UCE schema and exact wire/approval bridge (2026-11-30)

- Parent `38af9c7e73217b0f3bbee7fe3476e0d7b50e3bcf`. B23 UCE package suite PASS (1.786s), aggregate same five CLP20 failures. Unified previously advertised legacy Python tool regardless of UCE mode and rewrote whole provider transcript to normalized arguments; now uses existing migration switch (legacy/off/UCE), advertises only selected mutation schema under existing verified capability + workspace permissions. Preserve exact original history; normalize only pending run-owned call for approval ledger digest, require exact run/provider/model/parent provenance. Shared approval handler parses original UCE wire arguments against normalized digest and stages actual queue resolution (B23) via existing native bridge. Unified feedback preserves bound JSON/catalog and exposes same P summary before durable intent. Existing legacy bridge fixture explicitly runs in legacy mode; new UCE fixture asserts tool schema, original history, ledger binding, idempotence and no execution during sync. CI pending. No leaf credit yet (27/72). No new mutation engine or approval bypass. Persistent register advertisement and stronger receipt publication checks follow. CLP20 root cause unresolved.

### Batch B25 — bound saved-register publication and model contract (2026-11-30)

- Parent `f758a2c5028362de08e77fedca438996d77ab4bd`. Persistent register publication now additionally requires immutable exact invocation ID and raw/normalized argument digest matching the P record, besides verified native package/History and committed ACK. Wrong invocation or absent binding cannot publish staged exports. Exact scoped package lookup scans registry index rather than truncating at model catalog cap; duplicate/corrupt owners fail closed. Lifecycle CAS also checks unchanged structural proposal, normalized digest and staged registers. Both feedback pipelines retain exact P field. Capabilities and AI contract describe explicit keep/P-qualified paste (historical byte reuse, not current source, expiry/ACK required); no global alias. Expanded focused receipt rejection regression. B24 [46380286306](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46380286306) CI running at observation. No additional checklist credit until source reconciliation/revision and real native Unified integration are confirmed. Existing CLP20 failures unresolved. No force push.

### Batch B26 — revision compatibility and checkpoint (2026-11-30)

- Parent `32ada0fdf69957c07574208d53f41a746fb53892`. Revisions rebuild structural IR with deterministic fresh IDs for added/replaced ops, retain original IDs for surviving ops, reject unknown or repeated targets and empty blocks. `add` without target appends; optional existing OP target inserts after that operation; nested revision control forbidden. Cut/paste/keep are re-resolved from scratch; staged register bytes never inherited from parent, removed keep yields no export and orphan cut fails. Explicit P-qualified saved paste remains subject to receipt gate. Added focused regression; not yet executed. No change to existing lifecycle admission gate or native execution. MAP-02 updated.
- B24 `f758a2c5028362de08e77fedca438996d77ab4bd`, B25 `d245019f8ad4b5a6e4f24bb2062cda8c44215766`; B23 [46379210798](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46379210798) UCE package PASS 1.786s; B24 [46380286306](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46380286306) UCE package PASS 2.034s, failed-queue PASS; both aggregate fail same five CLP20 tests as B22, no new failure observed in that executed stage. This workflow stops before later server aggregate gates: cannot claim new Unified bridge regression PASS. B25 [46380662618](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46380662618) core and [46380662711](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46380662711) native History running at observation. B26 CI pending. No full checkout or consolidated benchmark in this session.
- Source now bridges Unified raw UCE history to normalized ledger + existing native approval and actual queued resolution; persistent register grammar advertised with exact P/invocation receipt gate. Remaining verification and source audit: real native Unified keep/paste receipt through ACK, legacy/mixed-mode continuity and pending proposal publication, CLP20 root cause and 03.2 terminal/older pin cleanup. Existing legacy tests explicitly select legacy mode; no CLP20 test weakened. Progress stays 27/72 (37.50%), source 27/66 (40.91%), because 04.2 is not closed. SOURCE_COMPLETE not reached. No force push.

### Delivery checkpoint B24–B26 (2026-11-30)

- B24 `f758a2c5028362de08e77fedca438996d77ab4bd`, B25 `d245019f8ad4b5a6e4f24bb2062cda8c44215766`, B26 `c081b810f8b126b672204190e0995bfaa71f2b7c`; B26 parent `32ada0fdf69957c07574208d53f41a746fb53892` includes concurrent documentation-only HANDOFF24 commit (no overlapping source). Remote main verified `c081b810f8b126b672204190e0995bfaa71f2b7c`; no force push.
- B25 [46380662618](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46380662618) UCE package suite PASS (1.761s), failed-queue PASS, core aggregate FAIL same five CLP20 tests. [Native History 46380662711](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46380662711) PASS. B26 [46381057928](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46381057928) in progress at observation. CLP20 gate prevents running later aggregate tests; new Unified bridge test has been authored but not verified by that workflow. No claim of full Unified native end-to-end or source completion. No benchmark.
- OMP-04.2 source now includes explicit keep/P-qualified paste, bounded existing proposal CAS, invocation-bound publication, raw Unified wire history and normalized approval ledger, and revision rebuild. Remaining work: exercise exact native Unified receipt + ACK end-to-end; isolate/fix CLP20 regression, verify mode transitions and restart publication; audit 03.2 remaining terminal/retention. 27/72 (37.50%) remains the counted construction progress. No additional leaf credited merely for code written.

### Batch B27 — repair UCE prompt composition regression (2026-11-30)

- Parent `7679cdfe4ebae5dfb9c3d754c8f52253669e3537`; B26 UCE package PASS (1.638s), aggregate same five CLP20 failures, failed-queue PASS. Compared last green B21 to concurrent baseline 8bf6b67: BuildResponsesRequest overwrote all composed Instructions with UCEModeInstructions AFTER adding current native schema and CurrentInstructions. This directly discards CLP20 repeated/stall advisory and upgraded native schema, also scoped policy, durable task plan, ask-user guidance and Unified workspace pack. Moved UCE policy selection before schema/current guidance, retained server-composed canonical-prefix policy, clean fallback for historical legacy base. UCE task-plan guidance again separate from stable prefix; no-tool text fallback read-only guidance restored. Unified explicitly composes canonical UCE prefix plus pinned run context and execution pack, with current capability authoritative. No CLP20 test changed, no mutation approval/guard weakened. Added focused prompt composition test. CI pending; root-cause fix not yet certified. Progress 27/72 unchanged.

### Batch B28 — Unified waiting-tool routing and stable native catalog framing (2026-11-30)

- Parent `94a5597aeb1ffd91437f2f8ff5fa9037d0fe9ed4`. Found an actual remaining Unified bridge blocker: ResolveWaitingTool routed single taskdeck_edit into unsupported-tool feedback because resolveRunDeniedTools recognized only taskdeck_submit_patch. Recognize the selected live mutation mode with exact run/provider/model/parent provenance and existing workspace approval scope, then leave it waiting for existing manual native approval. Off/foreign/mixed calls remain denied; no auto mutation added. Added focused waiting/disabled regression.
- Native catalog producer previously wrote X command profiles before mandatory F/H/Q header when any X existed; wire projection requires header at byte zero, so valid collection could never obtain delivery authority. Emit stable header first, require at least one bound source reference, enforce same 64 KiB catalog budget as projection. No new source authority from command-only catalog. CI B27 [46382170485](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46382170485) running when observed; B28 CI pending. No checklist credit yet, 27/72. Continue actual native Unified receipt path verification and 04.2 reconciliation.

### Batch B29 — restore exact UCE journal and non-executable denial validation (2026-11-30)

- Parent `3c43630f6f6d88f40b1347348b5e228d01df8401`. B27 CI 46382170485 directly confirms all five former CLP20 failures PASS (all four text-fallback subcases too); later server aggregate exposes nine failures. Root cause of denial persistence: Store calculated reasonOK before unmarshalling feedback; also treated valid raw UCE pending records as unsupported and required normalized Unified ledger name to equal raw transcript name. Decode first; retain strict zero-side-effect rejection checks (including queue path); permit raw UCE executable records only with exact shared normalized arguments digest, and canonical Unified ledger only with same exact wire binding. Move UCE argument normalization into one shared helper used by approval and Store. Remove duplicate empty rejected UCE record; one bounded denial via common loop; require active UCE mode when registering a fresh UCE call. Focused journal regression added. Four explicit legacy Python/text contract tests select legacy mode without changing assertions; default UCE remains no Python schema. No broad validator relaxation. B29 CI pending. 27/72 unchanged; actual Unified native register round-trip still pending.

### Batch B30 — canonical UCE rejection and real native register integration fixture (2026-11-30)

- Parent `83a9e93af6ca55015b76ac721759852dbf0a3486`. New Legacy UCE pending ledger now uses same normalized taskdeck_submit_patch ledger name as Unified while preserving taskdeck_edit wire history. Exact digest validation includes a rejected normalized call, so user refusal can be persisted without rewriting history. Corrected JSON escaping in B24/B28 new test fixtures (no change to assertions). Added real native Unified test: actual COLLECT→F delivery→cut/paste/keep→explicit approval→native PASS/archive→verified post-state→ACK→second saved-P paste with explicit approval→native PASS/ACK; asserts no publication during provider call before ACK and exact final source/copy bytes. Only provider responses scripted; native runtime and journal genuine. Test authored, not yet executed. No full native integration PASS claim. B27 CLP20 all PASS, broader server aggregate FAIL; B28 core FAIL, B29 running when checked. 27/72 unchanged until source/verification issues reconciled.

### Delivery checkpoint B27–B30 (2026-11-30)

- Source commits B27 `94a5597aeb1ffd91437f2f8ff5fa9037d0fe9ed4`, B28 `3c43630f6f6d88f40b1347348b5e228d01df8401`, B29 `7618e73c8d015cb0a7b064a05c5fbf23df9387ba`, B30 `2a237c6744f9effb16a63b19912ded83f568ff88`. Verified remote main `2a237c6744f9effb16a63b19912ded83f568ff88`. B30 parent `83a9e93af6ca55015b76ac721759852dbf0a3486` incorporates parallel HANDOFF24 UCC/UCP source and database changes, preserved; no force push. New native fixture currently uses legacy JSON Collection call shape and must be reconciled with active UCC advertisement if needed; do not weaken native receipt checks.
- CI B27 [46382170485](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46382170485): UCE suite PASS 1.789s; all five former CLP20 tests including four subcases PASS, CLP20 stage PASS 25.322s. Later server aggregate FAIL in nine tests (legacy command/text guidance and rejected-tool journal). Root causes addressed by B29/B30: reasonOK evaluated before JSON decode, missing raw-UCE/normalized ledger binding, duplicate empty invalid-UCE rejection; explicit legacy-only test modes without changing assertions. B28 [46382538983](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46382538983) aggregate FAIL; B29 [46383120509](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46383120509) failed-queue PASS, core still running; B30 [46383475224](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46383475224) in progress when inspected. No B29/B30 PASS assertion. Remote Go earlier cancelled, not PASS.
- New real native integration fixture tests actual Unified COLLECT, first cut/paste/keep, approval, archive post-state, pre-ACK publication denial, ACK, subsequent P-qualified saved paste, second approval and actual file bytes. Only provider responses mocked; not yet executed. No user/device/production test or consolidated benchmark performed. Source progress remains 27/72 (37.50%), 27/66 construction (40.91%), 04.2 not closed. OMP-03.2 active terminal/retention unresolved. Next inspect CI and HANDOFF24 ownership map, avoid overlapping edits to new UCC/UCP modules; fix any real integration defect before crediting 04.2. No SOURCE_COMPLETE or owner acceptance request.

### Batch B31 — verified opener-based block lowering; owner CI budget update (2026-11-30)

- Parent `6e1a965cae245cbdde552ce21827728bc827caac` (rebased without overlapping paths after concurrent HANDOFF24 commits). Owner requests ~3–5% active construction effort for testing/CI, grouped checks at major feature gates, no manual reruns/polling except essential blockers. Existing mandatory push CI retained. B29 AgentChat core both jobs PASS; B30 core FAIL two CLP20 schema-upgrade tests after concurrent HANDOFF24 UCC changes; coordinate ownership rather than overlap shared modules. No new manual CI/test run this batch; ratio is a target, not measured elapsed time.
- Ported block resolver concept from pinned upstream block.rs: explicit F opener and after/before gap; Go AST physical declaration/docs and complete nested statements; strict Markdown ATX/fences. Bounded per-resolution index, whole-line source coverage; no shared/single-line/ambiguous fallback or new reader. Lower r/i/a/d, cp/mv/cut/use/paste and restricted Go body to immutable resolver and native approval. Capability catalog/contract updated, no HANDOFF24 shared prompt edit. MAP-03 source partial. Three source leaves credited 05.1.1/.3 and 05.2.3 pending further adapter/prompt work. 04.2/03.2 open. Dashboard 30/72 (41.67%), source 30/66 (45.45%), Lane B 9/45; no SOURCE_COMPLETE or verification claim.

### Batch B32 — block boundary self-review and shared schema (2026-11-30)

- Parent `0d3d1a7ce0223d3acba55c2a6125c2f01cb04a36`. Reviewed B31 immutable Go AST spans, declaration docs, nested whole statements and strict Markdown ATX/fences. Foreign decorators/attributes (including Nim) explicitly require numeric fallback; no new parser authority. Reject HTML comment and tab-indented Markdown ambiguity. Bind resolver errors to request operation ID/line. Shared block guidance in canonical UCE policy and edit schema; no UCC collection changes. Focused regression authored, not run. No manual CI rerun or full suite. 05.1.2 and 05.2.1 source credited after review; 05.2.2 stays open pending adapter compatibility/verification. 32/72 (44.44%), source 32/66 (48.48%). No SOURCE_COMPLETE claim.

- B32 source checkpoint `9c487e01951c3cdf1d0344f4308f4a48709ad353` confirmed on remote main; exact diff contains eight intended paths only. No manual CI polling/rerun; no test PASS claim.

### Batch B33 — bounded Go syntax and raw native package consistency (2026-11-30)

- Parent `4cb49260e533c51b6cb19c75f7d49d5bb560a6fb`. Adapted pinned apply.rs parse regression concept: only complete delivered proof, originally parseable Go, bounded 1 MiB inputs; reject newly invalid final virtual syntax, operation attribution only for one staged edit. No auto relocation or formatting. Unsupported/partially seen/pre-existing invalid sources retain explicit ranges. Compiler verifies unique exact resolved path set, raw old/new digests and create/delete/modify/no-op classification before generating any native package; native preflight remains authoritative. Updated compatibility and MAP-05. Authored focused regressions; not run. B32 existing mandatory CI native History 46385955516 PASS, core 46385955599 failed autonomous lifecycle/plan stage (failed-queue PASS); subsequent package suite skipped, no adapter verification credit. No manual CI reruns. 06.1.3, 06.2.2/.3 credited as source/documentation only; 35/72 (48.61%), source 35/66 (53.03%). 05.2.2 pending. No SOURCE_COMPLETE.

- Verified B33 remote main `c6086a44ee3798f1053584741a7747ff8276b889` and exact nine-path scoped diff. No manual rerun or full test suite.

### Batch B34 — conservative boundary echo, closer hints, exact text rows (2026-11-30)

- Parent `10f274148d9ad3045f7a0a6208713859786dabb3`. Existing original-coordinate overlap/bounds gate retained. Added narrow single-authored-edit exact adjacent echo detection (at least two distinct substantive rows, up to eight); explicit reuse and compound edits not classified, no auto-trimming. On already rejected single Go insert, bounded indentation/standalone-closer probes may offer one syntax-only parseable gap; never relocate. Equal-count replacement/whole write preserves mixed LF/CRLF per row, variable count preserves terminal delimiter and untouched bytes. Compose rejects ambiguous unterminated joins. Updated AI contract, compatibility, MAP-05/MAP-09. Focused tests authored, not run; no manual CI. OMP-06.1.1/.2 and 06.2.1 source credited with conservative scope; OMP-06 CODED not VERIFIED; 38/72 (52.78%), source 38/66 (57.58%). Next OMP-07 and open 03/04/05 verification gaps.

- B34 source `5dbb9fc00bd3e4794afcbc9f85f7c240c776ad84` verified on main; scoped diff 9 paths. No manual CI or full suite. No verification claim.

### Batch B35 — allowlisted framing and canonical repair denial (2026-11-30)

- Parent `3e8fa38a2597e1609febb292a49d3abb025c1f53`. Reviewed pinned parser.rs recovery classes; documented rejected ambiguous repairs and existing malformed regression examples. Production slip frequency/evidence not collected, 07.1.1 remains open. Allow one initial transport BOM, keep existing CRLF framing and raw e bytes/digest; derive bounded preview warnings without changing persisted IR schema. Reject quoted opcode, retain complete body/terminator/overlap gates. Bind parser errors to actual op ID. Compiler no-change becomes typed UCE_NO_CHANGE; no progress-loop policy yet. Existing UCE rejection helper now emits canonical JSON with allowlisted UCE_INVALID reason, compact static diagnostic and zero queued/executed fields; no arbitrary source/token echo. Both-pipeline denial wiring and progress guard still open (07.2). Focused tests authored, not run; no manual CI. 07.1.2/.3 source credited only, 40/72 (55.56%), source 40/66 (60.61%). No verified claim.

- B35 source `527391f720ce1c4a70e974f53081fbf1bf729d00` verified on main; scoped diff 12 paths. No manual CI or full suite. No verification claim.

### Batch B36 — shared UCE denial delivery and repair window (2026-11-30)

- Parent `497bca24d3a5ec564aa896f1a9e2ea1e3519a196`. UCE_INVALID now recognized by the existing consented denial repair window, including typed UCE_NO_CHANGE; no transport retry cap change. Legacy malformed UCE retains actual typed parse diagnostic rather than generic text. Unified single advertised UCE call is parsed before allowing waiting approval; malformed complete call receives original-call-ID structured denial under existing pinned run/permission checks, valid call still waits for approval. Shared decision bridge persists typed definite UCE refusal under turn lock before QUEUING, both manual/run and automatic, only pending and no native attempt; existing run continuation consumes rejected status. No new authority, no changes to post-marker uncertain execution or owner refusal. Canonical UCE prompt instructs fresh repair and revision only under existing lifecycle. Added focused denial/window regression, not executed. 07.2.1/.3 source credited; 07.2.2 exact semantic no-op dedupe remains open (generic consecutive-denial window wired), 07.1.1 production evidence open. 42/72 (58.33%), source 42/66 (63.64%). No manual CI; no verification claim.

- B36 source `ff24f632a6a54f9a21032e1569a37a8e5974366c` verified on main; scoped diff 8 paths. No manual CI or full suite. No verification claim.

### Batch B37 — semantic no-change signal and normalized journal recovery (2026-11-30)

- Parent `5f6e22ca5d8159ae116ea2abffa89d64d7dcfaa9`. Compiler-derived no-change fingerprint binds exact unchanged raw file hashes, read dependencies and project identity after IR validation; independent of opcode/reference alias, call IDs and framing. No mutation ZIP, no saved-register publication, no claim of live source or completion. Structured denial carries hash and repeated_no_change within existing canonical denial repair window. No new retry limit or dropped tool outputs. Existing generic denial guard remains; explicit run/user decisions still deliver their result. Fixed restart rejection recovery to match exact normalized UCE ledger digest against raw provider history, while retaining raw legacy hash and other no-native/provenance fences. Tests authored, not run. 07.2.2 source credited; 07.2 done, 07.1.1 actual production evidence pending. 43/72 (59.72%), source 43/66 (65.15%). Next OMP-08. No manual CI, no verified claim.

- B37 source `ad469532b410b09e3d7bc458084565e16af1326a` verified on main; scoped diff 11 paths. No manual CI or full suite. No verification claim.

### Batch B38 — bounded stale snapshot advisory mapping (2026-11-30)

- Parent `0215f4e4e3b8b82c835aa675629d133494bb788c`. Adapted pinned recovery.rs line-map/context concept as conservative exact raw row KMP unique-window matching rather than upstream fuzzy/recovered application. Full delivered proof both snapshots, same path/BOM, distinct F/raw hash. Require unique target and unchanged adjacent context in both; reject duplicate, changed, missing, unsupported or overlapping operations. Single-file numeric r/d/s only, max 32 ops, 1 MiB/100k rows per snapshot; Go baseline parse and ordinary virtual resolver both versions, no source write or proposal/package creation. Returns coordinates, short advisory header and old/new raw hashes; not executable or approval. Registry scope, current ref delivery, predecessor disposition and persistence still pending 08.2. Fixed B37 substitution regression fixture to use actual @F / s grammar (no parser expansion). Added focused mapping tests; not executed. 08.1.1/.2/.3 source credited, 46/72 (63.89%), source 46/66 (69.70%). No manual CI; no verified claim.

- B38 source `ef7233a3c161d4f42ee02f00f817b18f5ad085ae` verified on main; scoped diff 7 paths. No manual CI or full suite. No verification claim.

### Batch B39 — scoped mixed-version revision advisory bridge (2026-11-30)

- Parent `7747ec4b8f4bc37773634a2994fb44c571cfa85f`. Added registry transaction bridge for an explicit mixed-version revision of a bound, terminal FAIL/PREFLIGHT_FAIL, explicitly UNCHANGED P. Require retained immutable parent ops and explicitly supplied newer F of same path from native COLLECT, same owner/session/worktree/project scope, later creation/delivery and exact full raw proof. No discovery of foreign/undelivered refs. Validate retained candidate and complete mapped/explicit combined virtual batch for collisions; never return executable program, mutate proposal or queue. Existing shared revision expansion returns typed UCE_STALE_CANDIDATE and structured rejection with coordinate-only hints. Other cases retain ordinary resolver/approval. Exact independent native predecessor receipt reconciliation, full candidate lineage persistence/concurrency and broader stale recovery remain 08.2.2/.3; no additional mutation authority granted. Added focused registry scope/delivery fixture, not run. 08.2.1 source credited only, 47/72 (65.28%), source 47/66 (71.21%). No manual CI; no verified claim.

- B39 source `a913b0f03f619d040dbc6953e96c13677b0369c3` verified on main; scoped diff 8 paths. No manual CI or full suite. No verification claim.

### Batch B40 — independent preflight evidence and durable advisory lineage (2026-11-30)

- Parent `67a04c2c3d0894ab8556e28bb9f724842c312088`. Narrow optional candidate gate to exact current conversation ledger + native History PREFLIGHT_FAIL/UNCHANGED, same invocation/normalized arguments/package/run and verified archive; no latest-match fallback. Suppress candidate on missing/ambiguous evidence, retired package unavailable to existing History selector, archived call or uncertain mutation. Existing revision/approval path unchanged; general predecessor reconciliation (08.2.2) remains open, not credited. Exact parent artifact hash checked inside registry transaction before and after History read; recompute candidate against immutable F artifacts, never authorize live source; normal native preflight protects later source changes. Store bounded candidate lineage (parent/revision/snapshot/receipt hashes and coordinates) in existing durable structured rejected result, not an executable proposal or pin. Focused tests authored, not run. 08.2.3 source credited, 48/72 (66.67%), source 48/66 (72.73%). Next OMP-09 and open gaps. No manual CI; no verification claim.

- B40 source `d19eb584ffb5684ec750fba5ac708bdab5b495f9` verified on main; scoped diff 8 paths. No manual CI or full suite. No verification claim.

### Batch B41 — verified compact raw-row delta (2026-11-30)

- Parent `214df05704b4211adb11b245c59ddb16929eec1a`. Read pinned diff_string.rs and preview.rs. Select count-only raw-row LCS, common prefix/suffix, interned rows, bounded 1 MiB/100k rows/250k cells per pair and 8 MiB aggregate; no source excerpts or guessed count. Exact History + approved archive post-state gate reused; modify/delete use fully delivered exact scoped base, create uses verified package bytes; missing or over-budget targets explicit unknown. Add aggregate delta before final catalog binding, retain existing native/test/receipt fields, remove full post-state array from provider projection even without a new F catalog (full proof stays in native History), preserve raw fallback when projection exceeds budget. No new active coverage or approval. Added focused count/delivery tests, not run. 09.1.1 source credited only; artifact recall and measurement 09.1.2/.3 pending. 49/72 (68.06%), source 49/66 (74.24%). No manual CI; no verified claim.

- B41 source `3dcab46d87d6ca6006829951d619ec7ef6ce6a2f` verified on main; scoped diff 10 paths. No manual CI or full suite. No verification claim.

### Batch B42 — local exact receipt recall and projection byte diagnostics (2026-11-30)

- Parent `4b54adcbb59a4e98f2cc9e91a4d21e9dd144146c`. Owner-only GET uce-receipt with exact P/call and optional declared target path; private registry scope, normalized argument/package/native run binding, bounded complete active/archive ledger scan, reuse exact History and approved archive reader. Source/test/feedback ACK separate; no execution/ref registration/provider egress. Other execution workspace, expired P or missing/ambiguous proof unavailable; no arbitrary artifact path or new permission. Record actual native and projected serialized feedback byte lengths locally at final projection boundary; no token estimate, no extra prompt metadata, no duplicate summary when delta already present. 09.1.2 source credited; 09.1.3 measurement diagnostics coded but actual payload/token benchmark remains open. Focused projection tests authored, not run. 50/72 (69.44%), source 50/66 (75.76%). No manual CI; no verification claim.

- B42 source `5d46c2787c384b6bbf0bbc7230d44b6531918460` verified on main; scoped diff 8 paths. No manual CI or full suite. No verification claim.

### Batch B43 — bounded pure provisional UCE streaming preview (2026-11-30)

- Parent `4b843664da88f5980e34892cffec9c6b38950e6b`. Adapt pinned preview.rs concept to exact JSON e string prefix, decode only complete escape/UTF8 sequences, withhold last open operation until subsequent complete command or closing quote. No synthetic terminators, arbitrary parser repair, source reader or streaming clipboard. Strict Parse/Validate, numeric single-snapshot F operations only, 64 KiB/16 ops/256 KiB aggregate source cap; optional authorized immutable full-proof loader and virtual resolver, exact row counts only, cancellation checks before/after and between work. DTO contains counts/state and provisional=true, no Proposal/source/package/authority. UI/Legacy/Unified callback and complete-admission verification still pending. 09.2.1 source credited only; focused tests authored, not run. 51/72 (70.83%), source 51/66 (77.27%). No manual CI; no verification claim.

- B43 source `69c064ebe1c8a12648c8849e8c947fcb2c963b96` verified on main; scoped diff 6 paths. No manual CI or full suite. No verification claim.

### Batch B44 — ephemeral provisional preview UI and transport bridge (2026-12-01)

- Parent `70716b59ab2f9f46f26bdf3b03e3509bf38d7ec6`. Shared bounded display-only attempt accumulator for existing Legacy live preview and Unified per-run router; same negotiated Responses/Chat Completions events. Four call buffers x 64 KiB, 200 ms parse throttle, item.done prefix/suffix handling, attempt identity and owner/workspace/run isolation, cleanup on return/retry. Existing session polling and run list expose only provisional counts/state; UI uses textContent/agentEl. No new durable events, queue, approval or execution lane. Syntax-only callback deliberately avoids registry/source I/O; virtual engine optional loader remains unwired. Unified public creation remains suspended; no policy change. 09.2.2 source credited; complete-call fence verification pending 09.2.3. Focused tests authored, not run. 52/72 (72.22%), source 52/66 (78.79%). No manual CI; no verification claim.

- B44 source `fea765febd43eb23ba4f4436ee8765fca0c0a625` verified on main; scoped diff 9 paths. No manual CI or full suite. No verification claim.

### Batch B45 — UCE final-call fence and exact wire envelope (2026-12-01)

- Parent `e806bb7daa2a459910bb1005722e1e914b114081`. Existing automatic B44 CI 46554229285: Go agentchat/uce race PASS, agent-failed-queue PASS; core stops on CLP20 native COLLECT unsupported ucp_binding, historical AI Pack GIT_SAFE_OPERATIONS.md missing, stale schema lineage. Workflow 46554229390 fails three release hashes in AI sync files; leave other coder ownership intact. No manual rerun. Harden Unified UCE only: do not promote buffered complete JSON into missing final call; require exactly one identical final call per observed UCE call. Handle Responses item.done suffix; leave non-UCE behavior unchanged. Exact single lower-case e field, no duplicates/aliases/null/trailing object, via shared approval normalizer. Preview DTO remains non-executable and ephemeral; no change to approval/native queue/retry policy. Added focused tests, not run at B45. 09.2.3 source credited; full restart/approval verification deferred to milestone. 53/72 (73.61%), source 53/66 (80.30%).

- B45 source `0aa1fe9f3302ceefee9606b8ceb4e308698297d4` verified on main; scoped diff 6 paths. Existing B44 CI inspected once, no manual rerun; B45 tests not yet executed.

### Batch B46 — exact historical/active snapshot integrity (2026-12-01)

- Parent `a0959df371d3271c9a951306d698fa43d87c9ed0`. Reconciled existing native untruncated companion projection, raw artifact digest, per-line coverage, durable wire delivery and Legacy/Unified diagnostics. Shared DeliveredSnapshot validates immutable native F origin/receipt, exact byte size/SHA and coverage proof; reused for F/H/Q backing in admission. Active wire coverage verifies actual CAS bytes (bounded deterministic 16 MiB), exact derived H/Q parent observation binding and covered raw row bounds, excludes post-state carry; malformed duplicate Chat Completions tool outputs invalidate projection. Historical refs remain reusable in scope with native preflight; no remote-context claim, no independent live reader. Typed UCE_UNSEEN/targeted bounded ref diagnostics. 03.2.1 source credited; retention/restart/post-state integration still open. Added focused tests, not run; no manual CI. 54/72 (75.00%), source 54/66 (81.82%).

- B46 source `25f0d701d46dde81d70e6a5c4d36709612d1bac8` verified on main; scoped diff 10 paths. No manual CI; tests authored but not executed.

### Batch B47 — dependency-aware retention and bounded carry union (2026-12-01)

- Parent `f597ca30a6ddf532b2cd8e16e5dddd8f0872abd1`. Reconcile current retention/CAS and candidate carry with pinned upstream store semantics. Live H/Q protects backing F transitively while retained, but remains evictable; capacity loop recomputes protection after removal. Expired backing no longer available when last live dependency disappears. Exact same receipt/digest/coverage dedup respects dependency protection without extending TTL. Union historical coverage of identical scoped revision via bounded row difference array before applying existing conservative carry; duplicate spans do not exhaust final range budget, pending/foreign/different-version entries excluded. Proposal lifecycle replacement accounts for net CAS budget and prunes old verified artifacts after successful metadata commit, rollback in-memory metadata on failure. Targeted UNSEEN/REF_EXPIRED from B46 retained. 03.2.2 source credited; focused tests authored, not run. 55/72 (76.39%), source 55/66 (83.33%). No manual CI; post-state/restart integration remains open.

- B47 source `69453104d2255a9f48649d322dcd071f53f12c2f` verified on main; scoped diff 6 paths. No manual CI; tests authored but not executed.

### Batch B48 — compact post-state observation binding and Legacy recovery (2026-12-01)

- Parent `9028042459bdc00e82db0dc03645a4a1680474cc`. Concurrent compact UCE feedback uses short keys; exact old observation hash would otherwise be lost, preventing historical delivery of new F after PATCH. Rebind only unchanged post-state catalog to exact compact bytes under original native receipt and scoped registry transaction; no new coverage/ref or actual delivery. Fallback to original verbose bound receipt if rebind unavailable. Compact wire candidates require PASS/local-only/post-state catalog and exact canonical tool output; private binding still gates actual historical delivery, never active source. Reuse durable successful current Legacy projection on completed journal recovery/sync, no transport replay or native action; skip expired unprotected refs. Tests authored for reopen, scope, changed catalog, idempotent confirm and active exclusion. Unified durable post-response crash recovery remains open; no new checklist credit, 55/72 (76.39%), source 55/66 (83.33%). No manual CI or test execution.

- B48 source `6f472402b08bebcf3a680f0e6e63b390b38a7d38` verified on main; scoped diff 10 paths. No manual CI; tests authored but not executed. OMP-03.2.3 remains partial until Unified durable recovery is integrated.

### Batch B49 — Unified successful-wire checkpoint recovery (2026-12-01)

- Parent `2424511eb5ab239920ebd7f409f3ad80b9cc2f59`. After complete successful transport and final UCE call fence, Unified observer stages exact scoped hash-only delivery checkpoint with outer attempt identity before final run event publication; second atomic registry metadata replacement promotes matching prior bindings and retires checkpoint. Registry reload automatically completes interrupted checkpoint under existing process/OS lock, invalid checksum discarded, no provider/native replay, no ACK or active context inference. Existing post-router confirmation remains fallback and idempotent. No source/prompt data, no new execution lane or provider request; checkpoint failure diagnostic only, registry access fails closed on recovery persistence failure. B48 Legacy and compact post-state binding retained. Focused tests simulate first-write crash, reopen/hot-switch, invalid/unbound evidence, repeated confirmation and post-state active exclusion. Source credit 03.2.3, OMP-03 CODED; 56/72 (77.78%), source 56/66 (84.85%). Tests authored, not run; no manual CI. Full Unified and restart integration verification pending OMP-11. Missing checkpoint from earlier versions or storage failure cannot be reconstructed by guessing.

- B49 source `b9cbb8ed6af2f7681aa1af8a1bc12c3912186c97` verified on main; scoped diff 8 paths. No manual CI; tests authored but not executed.

### Batch B50 — staged register provenance and authoritative publication (2026-12-01)

- Parent `3375d319911bd26473e3438387d7f48ad1458fb9`. Reconcile existing batch-local cut/keep exports and P receipt/ACK gate. Validate exact staged name set, original program canonical/digest, delivered F/H source, raw span and byte equality under registry transaction before new P storage and first publication; no live reader. Require independent native post-state digest in publication binding in addition to exact invocation/args/package and ACK from existing server gate; retain stable feedback digest and separate native proof hash; deny conflicting terminal status/run. Already published legacy P remains readable, pending legacy exports must revalidate. Updated focused fixture with real scoped delivered F records and negative forged bytes/missing proof checks. 04.2.1 source credited; retention and revision still open. 57/72 (79.17%), source 57/66 (86.36%). No manual CI, tests not run; full native round trip pending.

- B50 source `09aa6a8e14daf7aa4e24825882959144de3e7ef3` verified on main; scoped diff 7 paths. No manual CI; tests authored but not executed.

### Batch B51 — detached register retention and immutable publication lifecycle (2026-12-01)

- Parent `2aaf9acd9af9542b85967aa886bbd5e400e924d9`. Keep published P itself when a successor pins it; stop transitive traversal into that P's obsolete source graph. Explicit saved paste rechecked in durable child registration transaction, with exact scope/TTL, artifact size/digest, successful receipt and register name. Expired unprotected P cannot be revived by a new child or re-pin. Published success lifecycle rejects conflicting status/run/mutation; previously published legacy P with consistent metadata remains readable. PARTIAL/UNKNOWN pending pins remain for investigation; no automatic retirement, replay, TTL extension or new authority. Extended existing fixture for detached dependency, reopen/provider change, conflict, foreign scope and expired P rejection. 04.2.2 source credited; 58/72 (80.56%), source 58/66 (87.88%). Tests authored not run. Existing automatic core CI was in progress at parent; no manual rerun. Full recovery integration remains for OMP-11 and predecessor disposition for 08.2.2.

- B51 source `469874d84dd4133a20aa8e4b2cb98b34b42cdc9b` verified on main; scoped diff 6 paths. No manual CI; tests authored but not executed.

### Batch B52 — register revision isolation and minimal guidance (2026-12-01)

- Parent `cfebf154dd537f001be7ea91461352edb1f92175`. Revision rebuild validates local cut/paste/keep sequence before resolving, distinguishes qualified historical paste, detaches child IR, preserves parent guards/check and rejects changed existing check (fresh proposal required). Fix verified block cut staging to lower the same full block span before byte comparison. P-specific bounded diagnostic, shorten existing provider reuse guidance in place, document minimal examples, no new store. Extend revision fixtures for orphan/qualified paste, duplicate register and pointer isolation, preserve checks. 04.2.3 source credited; OMP-04 CODED; 59/72 (81.94%), source 59/66 (89.39%). Tests authored, not run; no manual CI. Full native integration and token measurement pending. Shared responses.go edit limited to existing UCE register instruction string.

- B52 source `b5d7b93de7cba1f79388200b74ddc58ebb5032a7` verified on main; scoped diff 8 paths. No manual CI; tests authored but not executed.

### Batch B53 — shared verified block adapter and language capability (2026-12-01)

- Parent `fe2c5ee456e617e7736ac2644bb4bffa9b3dd0bb`. B52 automatic core CI 46567402582 confirms `agentchat/uce` race PASS; core CLP20 receipt/ucp_binding/AI Pack and separate live provider selection fail, outside this batch. Reconcile existing Go AST/Markdown subset; select no new Tree-sitter dependency because verified language support is intentionally bounded, Nim numeric fallback. Share lowering in virtual resolver and staged register; adapter dispatch drives capability catalog; physical Go positions and bounded line scan. Extend fixtures for BOM/CRLF/line directive, cached/uncached lowering, body/placement, fenced Markdown and partial coverage. Update MAP-03 and compatibility. 05.2.2 source credited; OMP-05 CODED; 60/72 (83.33%), source 60/66 (90.91%). B53 tests authored not run. No manual CI rerun; full native and adapter verification pending.

- B53 source `e878c354cad9c9180aa0e5493271ee483d5ecaef` verified on main; scoped diff 9 paths. No manual CI; B52 automatic CI inspected, B53 tests authored but not executed.

### Batch B54 — parser slip inventory and explicit ambiguity rejection (2026-12-01)

- Parent `7dd72a78c26f995fdda6a1d50034799a0f44fab3`. Pinned upstream parser.rs reviewed: bare range/snapshot auto-PUT, empty PUT auto-CUT, minus-row inference, bare prefix stripping, overlap normalization and tolerant streaming finish must not be imported as authoritative UCE repairs. Existing repository fixture cases are synthetic evidence, not production incidence. Reject bare CR (never strip an EOF CR), quoted edit coordinate/selection, empty revision blocks, nested check/guard; bound guard count. Preserve literal + rows and raw e identity. Fixed `slip=` hints in existing source-free denial feedback, no new raw logs or telemetry. Update MAP-06/compatibility and focused regressions. Actual production UCE denial samples unavailable in repo/context; 07.1.1 remains open; no checklist credit, 60/72 (83.33%), source 60/66 (90.91%). Tests authored not run; no manual CI. Continue 08.2.2 rather than block construction on production sample collection.

- B54 source `3ef27d16783e3e9f0b6390c3e6833c8c24937258` verified on main; scoped diff 8 paths. No manual CI; tests authored not executed; 07.1.1 production evidence pending.

### Batch B55 — native-bound predecessor reconciliation and admission recheck (2026-12-01)

- Parent `a2b8a1bf2e58df2b6fcb30604eaf6e2156e1d925`. Route revision through existing exact native History/failed queue observation and authenticated active/archived ledger lookup. Require acknowledged exact invocation/package/normalized arguments, unchanged failure and verified retirement archive + registry/durable disposition, no active native work. PARTIAL/UNKNOWN/PASS/weak no-partial reports never replay retained ops; typed pre-queue denial asks reconciliation, fresh targeted COLLECT/new proposal as appropriate. Reproject native evidence in memory, reject contradictory cached terminal metadata, recheck P artifact after History read, re-expand under workspace lease before QUEUING and compare exact expanded digest plus existing package approval check. No new cleanup/retirement, execution or consent lane; existing scoped native retirement mechanism remains authoritative. Stale candidate stays advisory; its receipt digest now binds the independently verified evidence projection. Focused unit fixtures added; existing stale fixture uses retired disposition. 08.2.2 source credited; 61/72 (84.72%), source 61/66 (92.42%). Tests not run; no manual CI. Full Legacy/Unified native integration and reapproval verification still pending OMP-11.

- B55 source `b521344589515d3a204638cd2470b54def225eb8` verified as remote main HEAD. No manual CI; new tests not executed.

### Batch B56 — paired projection measurement and compact history compatibility (2026-12-01)

- Parent `0cc61b5a5411b5c488093747d49bc9b1dd41393b`. Correct B42 baseline from full native History proof to actual incoming feedback; measure post-state and final compact binding as distinct local byte stages (not token usage). Reuse DeliveredSnapshot for exact full delta base. Compact history recognizes raw UCE/normalized UCE pairs and short status/mutation/failure/P fields, omits source catalog from assistant summaries; no change to canonical journal or active delivery grants. Add paired Responses/Chat Completions wire-template fixture benchmark using existing builder/measurement, same context/tools/instructions; existing provider usage accounting is separate. Tests authored, not run; actual paired provider input/output usage and benchmark execution remain pending, no 09.1.3 credit. 61/72 (84.72%), source 61/66 (92.42%). No manual CI, no invented token savings. Next final integration.

- B56 source `3979065b97b28d1827abc9885dafa7d959944502` verified on main; scoped diff 9 paths. No manual CI; paired benchmark not executed.

### Batch B57 — port-map reconciliation and shared reference closure (2026-12-01)

- Parent `f3d9cb333352023075615755de02cb98ae080259`. B56 automatic core CI 46571543074: UCE and contextcompact race suites PASS; overall server CLP20 receipts, historical schema, AI Pack, and live provider-selection FAIL. Remote Portal PASS; no manual CI. Reconciled 29 port rows (10 mapped implementation/compare, 19 reference-only) using existing paths at pinned local snapshot; retained upstream blob/lock and strategy. Removed obsolete stale evidence implementation and unused unbound wrapper after repo symbol search; preserve advisory lineage fixture and B55 native evidence test. Share explicit IR refs for registry and resolver, pin newly registered check X and F/H/Q guard dependencies, C remains UCM-owned. No bulk metadata migration or runtime execution changes. New regression fixture authored not run. 10.2.1 remains open until old metadata migration and native integration are verified; 61/72 (84.72%), source 61/66 (92.42%). Next verification harness and migration audit; no claim full source complete.

- B57 source `6316cb10ce3a139b31ca5faa0a59547899deea39` verified as main HEAD; 29 port rows classified; 10 changed paths including obsolete verifier deletion. No manual CI; legacy migration/native verification pending.

### Batch B58 — explicit verification campaign hooks (2026-12-01)

- Parent `8cf912d6e306b4578f8675cdb664c60218610a8c`. Added developer-only `scripts/upstream/omp_campaign.py` and `dev/upstream/omp-reference/verification-inventory.json`: V01–V10 map to existing selected Go test hooks, exact pin/name inventory; explicit clean-SHA run, external receipt/logs with SHA-256, test-event validation rejects missing/skipped tests and zero-match success. Existing fixture integrity and B56 projection measurement reused; no provider or upstream fetch, no production execution lane, no automatic run. Inventory is related coverage, not differential parity. Separate full CI, migration, matched UCE baseline and provider usage remain open; Rust oracle optional. 10.2.2 source credited; 62/72 (86.11%), source 62/66 (93.94%). Static source review only; no execution/manual CI. Next 10.2.1 migration and native boundary audit; 07.1.1/09.1.3 evidence still pending.

### Batch B59 — legacy package lookup reconciliation (2026-12-01)

- Parent `33983cda84ede194af24e59279e1acd1dec521da` (reconciled concurrent commits; no overlapping paths). Found asymmetry: PendingProposalPackages had a weak CAS fallback for v1 P entries without package index, but ProposalForPackage excluded them entirely, breaking exact local native receipt lookup after upgrade. Share verified CAS fallback (size, bound ID, exact package digest and scope); fail closed on corrupt unindexed candidate or duplicate live ownership; expired unprotected P and foreign scope excluded. No metadata rewrite, TTL extension, native action or proof upgrade. Indexed pending enumeration remains cheap; native ledger/History/ACK admission stays authoritative. Added reopen/hot-switch/ambiguity/expiry/corruption and read-only metadata fixture and registered it in B58 inventory. 10.2.1 remains open for legacy dependency closure and native verification; no additional checklist credit (62/72, 86.11%; source 62/66, 93.94%). Tests authored, not run; no manual CI. Next audit legacy pinned dependencies and native boundary.

### Batch B60 — additive legacy proposal dependency reconciliation (2026-12-01)

- Parent `36b8ec387daa5352e5babfffea5945037af8524f` (concurrent non-overlapping commits preserved). Old v1 P metadata can lack B57 check X and F/H/Q guard retention edges even with an intact pinned P. Add independent dependency index version, reconcile exact size/hash/bound-ID/package and canonical IR digest from CAS under existing registry transaction before eviction. Union existing edges with explicit current UCE-owned dependencies; no C guard ownership transfer, no new refs or delivery evidence, no TTL/pin/receipt/artifact modification. Valid reconciliation persists on next ordinary metadata write; current records avoid rereads. Skip already-published detached P and unverifiable legacy artifacts, retain their existing edges; cannot resurrect deleted CAS or infer missing proof. Bounded legacy reads. Added reopen/expiry/check/guard/scope/no-delivery regression and campaign hook. 10.2.1 remains open pending native boundary review and actual migration verification; no new credit (62/72, 86.11%; source 62/66, 93.94%). Tests authored, not run; no manual CI.

### Batch B61 — final native paste approval binding (2026-12-01)

- Parent `dbae1aa66275c754ce04eb0445679bfc1122f7d6` (concurrent non-overlapping commits preserved). Found final OPS recompilation checked only after queue publication; command-only manifest approval digest was incorrectly compared to random-nonce ZIP receipt SHA, creating UNKNOWN after valid command queue. Require nonempty exact approved hash on final OPS bytes and command manifest immediately before native paste; preserve random command archive nonce, actual ZIP SHA for native ledger/History and post-queue exact OPS receipt check. Definite final approval mismatch before native paste produces durable rejection when no native attempt exists, other ambiguous errors unchanged. No new execution lane, replay, approval or permission. Add synthetic native paste fixture for mismatched/missing approvals, exact OPS queue, command receipt domain; no actual command execution. 10.2.1 remains open pending verification; 62/72 (86.11%), source 62/66 (93.94%). Tests authored not executed; no manual CI. Next verify focused migration/native boundary at construction milestone and continue remaining evidence items.

### Batch B62 — automatic CI evidence and fixture correction (2026-12-01)

- Parent `566ab5749fc3e7d81931684c7cf8623f7e5b4121`. Reviewed existing automatic CI (no manual rerun): B60 core run [46577695549](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46577695549), B61 core run [46578283888](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46578283888), subsequent run [46578405480](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46578405480). In all three, `go test -race -count=1 ./internal/agentchat/...` failed on `TestOMPLegacyProposalDependencyReconciliation` at line 28: UCE_COMMAND_DENIED (fixture used bare go executable, outside existing allowlist). Other agentchat packages including contextcompact/UCP passed. Corrected fixture to an existing supported script profile shape (`bash scripts/regression.sh`); no runtime policy change and no weakened assertions. B59 package-index test did not report a failure in these nonverbose runs, but UCE package as a whole failed, so no individual PASS receipt claimed. B61 final-queue and predecessor tests were not selected by prior server CI regex; include both in the existing early autonomous lifecycle test step, not a separate workflow or manual dispatch. Existing independent live-provider-selection failure (`TestAgentLiveProviderSelectionChangesNextCollectionRequest`, line 99) remains open; compact COLLECT fixture/selection requires coordination with HANDOFF 24, no concurrent modification. Local checkout unavailable: git ls-remote fails DNS in this environment. Corrected test results not yet verified. 10.2.1 stays open, 62/72 (86.11%), source 62/66 (93.94%). Next inspect automatic CI receipt for corrected migration and final queue tests, resolve remaining failures without loosening native guards.

### Batch B63 — scoped migration/native verification and production inventory hook (2026-12-01)

- Parent `4a8cac62a5f5bed348d29d718798973cc0342293` (concurrent non-overlapping commits preserved). B62 automatic CI [46578860865](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46578860865), core job 142408065947: `TestOMPUCEFinalQueueApprovalBinding` PASS (0.04s), `TestOMPUCEPredecessorExactNativeEvidence` PASS, `go test -race -count=1 ./internal/agentchat/...` PASS including UCE (2.427s), contextcompact and all UCP/UCM packages; agentrun race suite PASS. This verifies B59/B60 migration fixtures as part of passing UCE suite and B61 final queue boundary; close 10.2.1 in conjunction with B57 port-map/source reconciliation. Overall CLP20 receipt/upgrade/schema/AI Pack tests FAIL; independent live provider selection FAIL at B62, concurrent coder changed provider test afterward, no claim current resolved. Full migration/integration and real native runtime campaign remain OMP-11. Added offline aggregate-only `omp_slip_inventory.py` for explicitly selected local Session JSON snapshots, accepts complete canonical/compact server denial shapes with no native attempt, counts bounded classes/ACK separately, excludes archives and refuses duplicate sessions/calls. Does not prove provenance or count actual production cases until real inputs provided. Add synthetic projection byte test to existing automatic CI step (no new workflow/manual run). New tool and measurement not executed here. 07.1.1 and 09.1.3 remain open for actual evidence. Progress 63/72 (87.50%), source 63/66 (95.45%), Lane B 42/45. No claim SOURCE_COMPLETE or consolidated PASS.

### Batch B64 — measured projection receipt and pinned cross-revision harness (2026-12-01)

- Parent `a024325a4d8f7fae97a477904b53af3ce473cdbf`. Automatic B63 CI [46579590260](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46579590260), core job 142410488426: `TestOMPUCEPairedProjectionMeasurement` PASS, feedback bytes PASS 274→140, FAIL 235→113, denial 160→115; Responses serialized template bytes 4803→4655, 4762→4636, 4675→4634; heuristic input estimates 2406→2332, 2385→2322, 2342→2321. Chat-completions measured templates 4841→4693, 4800→4674, 4713→4672. These are same-revision synthetic projection measures, NOT billed/provider token usage or pre/post OMP attribution. Native queue and predecessor tests PASS, UCE race suite PASS (2.259s); failed-queue job 142410488103 PASS including live provider selection; aggregate CLP20 core remains FAIL. Added `omp_cross_revision.py` and one common external Go fixture injected in disposable exact Git archive trees (baseline 2d57353662bf395975779696a9edabbcf4f58e6e, explicit clean candidate SHA), no dependency fetching, native execution or provider calls. Common substitution/control and move-one-row/reuse-twice workloads assert exact virtual bytes, hash equal source/goal/outcome and report scripted program/tool-argument and real Responses builder template bytes, allow negative savings; actual provider usage remains null. No isolated OMP attribution because candidate contains concurrent UCP improvements. Requires reviewed local checkout and cached Go deps; not executed here. 09.1.3 and 07.1.1 remain open; no additional checklist credit (63/72, 87.50%; source 63/66, 95.45%). No manual CI.

### Batch B65 — targeted cross-revision CI and denial-code correction (2026-12-01)

- Parent `2ea34cc37014f855f0d8ed46fb05c506103cfc53`. Reviewed B64 source and actual UCE error constants: `CodeBadReference` is `UCE_BAD_REF`, not `UCE_BAD_REFERENCE`; fix inventory so missing-ref cases are not silently unclassified. Add three synthetic unit tests covering actual parser codes, compact/canonical shape, ACK, native attempt exclusion, ambiguous duplicates and aggregate-only output. Baseline resolver at pinned 2d573536 cannot append cp to existing target safely (copy creates/replaces virtual destination rather than preserving existing target rows); baseline literal delete/append workload is intentional, same exact desired source outcome tested on both arms. Both Go modules pin local replacements for websocket/pty. Container Git checkout unavailable (GitHub DNS failure, Go 1.23.2 locally); use one narrowly path-triggered, read-only `taskdeck_omp_paired_verification.yml` job for construction measurement milestone, no recurring schedule and no full core rerun. Checkout full history for ancestry check, offline Go test in disposable archives, persist raw synthetic logs and receipt. CI job is not yet verified; no actual provider usage or production denial samples, so 07.1.1 and 09.1.3 remain open. 63/72 (87.50%), source 63/66 (95.45%). No manual dispatch, no HANDOFF 24 edits.

### Batch B66 — historical baseline grammar and partial evidence (2026-12-01)

- Parent `13d90a8593824e7282fd11a7ce365d713fc450f2` (concurrent self-update changes preserved). B65 automatic paired verification [46584126306](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46584126306), job 142425712173: all 3 synthetic slip inventory tests PASS. Baseline arm exit 1 (common substitution passed; reuse row absent), candidate arm exit 0 (both cases passed). Raw logs and receipt preserved in artifact 15457110281. Common substitution matches source/goal/outcome SHA; program 16→16 bytes, tool arguments 29→29 bytes, actual Responses template 2251→4638 bytes (+2387), explicitly a regression in total request size on this fixed control; cannot attribute to OMP alone because candidate includes unrelated UCP changes. Candidate move/reuse program 43 bytes, arguments 53, template 4818, not a matched savings claim. Source review of pinned baseline parser confirms explicit d/a requires active @ selection before checking qualified target; parser also appends operation by value before content-body finalization, which can lose authored + rows. Adjust scripted historical arm to explicit @ selections and quoted s substitutions with JSON-escaped newline for equivalent literal append, not modify baseline implementation or inject IR. Preserve exact source/goal/desired output and candidate register program. Report matched subtests even if other cases fail; unmatched measurements null; overall FAIL remains until all cases pass. Include bounded synthetic failure diagnostics in receipt for future triage. No manual CI, no native execution/provider calls. 07.1.1 actual production receipts and 09.1.3 actual usage remain open; 63/72 (87.50%), source 63/66 (95.45%).

### Batch B67/B68 — verified matched workloads and canonical prompt compaction (2026-12-01)

- Parent `02ce27d304e256023160fbbf8eb946f6fb3777c7` (concurrent HANDOFF 24 feedback-history projection preserved by exact-region merge). B66 paired CI [46591559588](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46591559588), job 142450396905: slip tests 3/3 PASS; baseline and candidate both 2/2 PASS, same source/goal/virtual outcome SHA for each. Common substitution program 16→16, args 29→29, Responses template 2251→4638 (+106.04%). Move/reuse program 205→43 (-79.02%), args 228→53 (-76.75%), template 2629→4818 (+83.26%). These are scripted bytes, not provider tokens; whole-request regression includes concurrent changes and must not be hidden. B67 review only. B68 compacts canonical UCE guidance (including block and register examples), moves register guidance into canonical policy once instead of builder suffix; preserves exact shared COLLECT FIRST instructions, source-reference constraints, parser repair, current native schema/owner guidance, native approval and failure lifecycle. Correct e field description (profile-only run also needs nonempty e); no schema fields or runtime authorization changes. Added focused invariant/budget test and exact serialized instructions/tools/input/other component accounting to existing paired fixture. The benchmark path trigger and existing core push CI will run automatically; no manual dispatch. Actual provider input/output and production parser receipts remain missing. 09.1.3 stays open until evidence and regression disposition; 07.1.1 and 10.2.3 open. 63/72 (87.50%), source 63/66 (95.45%). No claim new tests passed before CI.

- B68 follow-up: static reconstruction of the policy literals found 2669 bytes above the new 2600-byte guard; shorten wording while retaining invariant markers and full shared COLLECT FIRST text. Corrected canonical policy is 2540 ASCII bytes by static reconstruction (not CI or billed tokens). B68 source checkpoint `0fcfffd975fe84c96c1ce26069c9660bef69af4b` already pushed; follow-up uses latest parent `0fcfffd975fe84c96c1ce26069c9660bef69af4b`. No manual dispatch.

### Batch B69 — reconcile live history projection and measure overhead (2026-12-01)

- Parent `906afc5a86b6422d867ab6d5edb17b75eb66ff65` (concurrent HANDOFF 24 docs preserved). B68 paired CI [46592596369](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46592596369), job 142453844457 at `0fcfffd975fe84c96c1ce26069c9660bef69af4b`: both arms and slip tests PASS. Common substitution request 2251→3587 (B66 4638; -1051 bytes from prior checkpoint), move/reuse 2629→3767 (B66 4818; -1051). Exact components baseline→candidate: instructions JSON 817→2679 (+1862), tools 951→447 (-504), common input 353→331 (-22), reuse input 731→511 (-220), other 130→130. Policy text 805→2669; follow-up 2168f913 policy 2540 bytes static, no paired run at that SHA. Core [46592698878](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46592698878), job 142454188924: early native lifecycle step FAIL in all three projection benchmark cases because HANDOFF 24 now projects both raw and compact input inside builder (PASS/FAIL equal wire lengths, denial native compact adds mutation metadata). Failed-queue/provider-selection job PASS. Correct the measurement fixture: build actual live history projection, replace only exact synthetic function_call_output in a local counterfactual serialized template, compare both native-compact and actual live projected payload against unchanged tools/instructions and raw feedback. Assert required original receipt fields remain present, including false queue/execution and diagnostic. Denial m is native enrichment, not original required evidence; no runtime bypass, no relaxed payload reduction gate. New test not yet run. H24 projection retains overlapping aliases but may drop native-only derived fields (n, nested check detail) in historical raw receipts; needs coordinated H24 review, no simultaneous shared projection edit. Production denial inventory and actual provider usage remain unavailable. 63/72 (87.50%); source 63/66 (95.45%). No manual CI. Source completion gate stays open until evidence and regression disposition.

### Batch B70 — saved-register proof symmetry and policy compatibility (2026-12-01)

- Parent `9156df01223f715226f5e1f4f3d16044a9dedaf4` (concurrent COLLECT/HANDOFF 24 work preserved). B69 automatic CI [46593376421](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46593376421), job 142456426793: both native boundary tests PASS; all six projection measurements PASS. Responses raw→native compact→live history: PASS 3645→3497→3497, FAIL 3604→3478→3478, denial 3517→3476→3458; Chat Completions 3683→3535→3535, 3642→3516→3516, 3555→3514→3496. All agentchat race packages PASS including UCE 1.710s, contextcompact 1.540s, canonical policy budget test as part of agentchat. Failed-queue/provider job PASS; aggregate CLP20 FAIL. New CLP20 historical compatibility test failure attributable to B68 exact phrases; restore `currently advertised native schema`, `historical automation settings as permission`, `original user goal` without dropping safety or exceeding policy byte budget (2587 ASCII bytes static). Source audit finds `publishedRegisters` accepted an empty TerminalNativeProofSHA256 for nonempty stored.Registers although release requires it; enforce proof at read for nonempty register exports, fail closed with targeted COLLECT fallback, no changes to valid legacy no-register P. Add missing-proof durable reopen regression to existing receipt gate test. H24 currently editing history compact projection; latest 4e23e586 adds short-field preservation but also defaults missing x=false (including status PASS); potential false execution claim in historical projected output, coordinate shared fix rather than overwrite. Do not infer execution from absence or compact feedback. No actual production samples/provider usage; no checklist credit. 63/72 (87.50%), source 63/66 (95.45%). No manual CI; new source not yet verified.

- B70 follow-up: on rebased checkpoint `93ed6441851e446950cb6b90a6e61c7096cb8035`, concurrent H24 COLLECT FIRST expansion added 61 bytes; preserve that shared policy verbatim. Trim only UCE wording; actual static canonical policy 2595 bytes including the latest COLLECT FIRST. Parent `0077cddba25c082d98352d484383aef8766f18e4`; no new CI dispatch. New source remains pending automatic verification.

### Batch B71 — bounded CAS read and exact legacy release ownership (2026-12-01)

- Parent `efbac410073b2e166ea383cbb008e8af8194bda6` (concurrent changes preserved). B70 preliminary automatic CI [46594058226](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46594058226), job 142458687793: native queue/predecessor/projection PASS; UCE race package PASS (1.712s), including saved-register proof regression; agentchat FAIL on exact `prefer dedicated actions over command` marker in concurrently modified H24 shared policy. Latest shared policy at parent restores that marker; no changes to H24 policy or tests in B71. B70 final CI pending at inspection. Registry review finds legacy reconciliation subtracts declared Bytes but reads up to maxRegistryArtifact (8 MiB) on each malformed entry; enforce declared positive bounded size at shared proposal CAS reader before allocation, retaining existing regular-file/open identity/digest and exact-size validation. Per-read overflow sentinel remains one byte. ReleaseSuccessfulProposal now uses the same verified package candidate gate as exact lookup, skips expired unprotected records, refuses damaged matching/unindexed candidate instead of silently ignoring it, and retains exact scope/invocation/native proof and ambiguity gates. Tests add undersized metadata rejection on both lookup and release, and successful healthy legacy release in independent scope. No TTL or delivery upgrades from lookup; no manual CI; new tests pending. 07.1.1 and 09.1.3 actual evidence remain missing; 63/72 (87.50%), source 63/66 (95.45%).

### Batch B72 — exact lifecycle cache binding (2026-12-01)

- Parent `9d57df92655a68ccd989c54a3bc094c7ca583820` (concurrent changes preserved). B70 final automatic CI [46594205780](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46594205780), core job 142459170504: native boundaries/projection and UCE race package PASS, historical compatibility test no longer failing; remaining CLP20 gate FAIL. B71 [46594586355](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46594586355), core job 142460436151: native approval/predecessor/projection PASS, UCE race package PASS (2.056s) including legacy size/release regression; shared UCC TestCompactCommandExecutionFilters FAIL, failed-queue/provider selection PASS. Audit found lifecycle cache sync resolved P by exact package only then accepted native JSON outcome without comparing exact ledger invocation, args or run at replacement. Bind call ID, package/argument digests (raw or normalized), native run, terminal status and no text fallback before updating cached P; require native JSON run/status consistency, reject contradictions of already verified terminal status or known mutation. Existing CAS replacement, independently verified predecessor admission and receipt gate unchanged; no stronger authorization from cache. New focused regression under existing TestOMPUCEPredecessorExactNativeEvidence prefix covers matching and wrong call/package/args/run/status/text plus contradictory mutation. New source not yet tested; no manual CI. Remaining 07.1.1 actual production denial evidence, 09.1.3 matched provider usage and overhead disposition, 10.2.3 final source gate; 63/72 (87.50%) and source 63/66 (95.45%).

### Batch B73 — owner evidence collection without exporting private journals (2026-12-01)

- Parent `cf3f1ff2f3fe59bc3635f3b24c84438025075d5b` (concurrent changes preserved). B72 automatic CI [46595015830](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46595015830), job 142461835415: early native lifecycle/admission step PASS; full suite in progress at inspection. Reviewed durable Session.TokenUsage and recordAgentTokenUsage: counts successful responses only, missing input or output usage marked estimated; totals do not prove billed usage or encompass uncertain network attempts. Add `scripts/upstream/omp_usage_intervals.py` and three synthetic tests: four explicitly selected local snapshots, monotonic revision/counter deltas, distinct sessions/same owner/project/configuration, no changed selection/checkpoints, no unfinished run/turn, reject any estimated usage interval. Only aggregate input/output/request counts and signed savings leave process. Owner must attest matched context/workload/outcome/deployed revisions; endpoint routing/caching and intervening configuration cannot be independently verified from counters. No automatic provider calls or private data upload, no OMP-only attribution. README documents local snapshot selection, privacy, test and commands, and production parser inventory. Actual owner evidence still missing; no 07.1.1 or 09.1.3 completion claim; 63/72 (87.50%), source 63/66 (95.45%). No manual CI; synthetic tests authored, not executed here.

### Batch B74 — source readiness checkpoint, not SOURCE_COMPLETE (2026-12-01)

- Reviewed exact main `c805b05ad4e3d984962f9693a7f6bb9c6d198dd9`, complete recursive tree (not truncated). 29 PORT_MAP records, 10 local-path mappings (all paths present), 19 reference-only; 27 previously inventoried Go test hooks (all file paths present; function-level and execution checks deferred to campaign); upstream lock, notices, seven pinned fixture files, semantic vectors, optional Rust adapter and maintenance docs present. Lock reviewed/integrated frontiers remain null rather than claiming parity. Reconcile the 66 prep/source subtasks against the canonical checklist and prior batch evidence, preserving the denominator:

| Phase | Delivered/credited | Evidence / disposition |
|---|---:|---|
| 00 | 6/6 | Pin, architecture, lock and license records; A1 |
| 01 | 6/6 | Safe checkout and rename-aware report tooling; Lane A CI 46357246507 |
| 02 | 6/6 | PORT_MAP, fixture manifest, semantic vectors and documented optional Rust fallback |
| 03 | 6/6 | Scoped registry/coverage, delivery/carry/post-state; B59–60, B71 |
| 04 | 6/6 | Batch and persistent registers, revision, exact native proof, B70–71 |
| 05 | 6/6 | Verified Go/root ATX blocks, numeric fallback, V03 hooks |
| 06 | 6/6 | Original-byte lowering, boundary guards and native hash gate, V05/V09 |
| 07 | 5/6 | Parser/repair/no-change implemented; 07.1.1 actual production slip sample still absent |
| 08 | 6/6 | Advisory remap and exact native predecessor/reapproval; B61/B72 |
| 09 | 5/6 | Preview and compact delta/receipt implemented; 09.1.3 actual matched token evidence and overhead disposition pending |
| 10 | 5/6 | Maintenance workflow and benchmark source; 10.2.3 final gate still open |
| Total | 63/66 | Two additional source implementations ready for evidence; no false completion credit |

- B72 CI [46595015830](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46595015830) job 142461835415: lifecycle cache regression and all six negative binding cases PASS, approval/predecessor/projection PASS, all agentchat race packages PASS including UCE 1.993s, failed-queue/provider selection PASS. Later automatic CI [46595826257](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46595826257) job 142464562031 at `20fed638e4c1a88844826654db27927321dcc27a`: same focused tests and agentchat race suite PASS (UCE 2.107s). Full core blocked by ten CLP20 top-level failures: receipt exactness (VerifiedStall, RenamedReadIdentity, LegacyCollectionFailure, ExplicitUnknownResume), missing durable/native coverage evidence (NativeTargeted150MiB, NativeRangeExternalMutation, NativePatchMutationGuardMatrix), historical schema/lineage isolation (ArchivedLegacyPack, HistoricalPackSchemaProjection), missing GIT_SAFE_OPERATIONS.md in real pack upgrade fixture. Logs distinguish compact projection from durable ledger; root cause not established for all failures, no weakened tests or ownership override. Coordinate HANDOFF 20/24 fix; rerun required gates only after change.
- B74 extends existing campaign inventory from 27 to 30 Go hooks (saved-register proof/reopen, exact lifecycle cache and compact policy), adds the two existing Python synthetic inventory tests to the campaign and adds B73 usage test to the existing path-triggered paired workflow. Reject skipped selected subtests rather than counting a top-level PASS as full selected coverage. Correct OMP-09.2 parent checkbox (already counted in dashboard). No new execution lane or manual CI dispatch. Final state SOURCE_READY_EVIDENCE_PENDING: 63/72 formal (87.50%), 63/66 source/prep formal (95.45%), implementation artifacts for 65/66 including the two evidence-dependent tasks (98.48% code/evidence readiness only, not checklist credit). 10.2.3 remains a gate, not another speculative implementation task. Do not claim SOURCE_COMPLETE or start mandatory consolidated campaign solely because tools exist. Only actual owner-selected production aggregate, matched usage or explicit owner-approved evidence disposition plus regression review can close the remaining source gate. Existing narrow paired CI will provide B73 synthetic and current cross-revision receipt; actual provider usage is not generated by CI. No repeated speculative source changes without an identified defect.

### Batch B75 — prevent post-state receipt re-projection and false execution state (2026-12-01)

- Parent `70ae7b4bd8af99e81b06b7ed6982c12f45c26892`. B74 [46597102819](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46597102819), job 142468835680: both Python suites 3/3 PASS, paired baseline/candidate both workloads PASS exact virtual outcome. Common substitution template 2251→3454 (+1203 bytes); move/reuse 2629→3634 (+1005), program 205→43, arguments 228→53. Instructions JSON 817→2516, tools 951→447, input common 353→361/reuse 731→541, other 130→130. Compared B66 template -1184 bytes both; overhead still >10% on short workloads; no provider token claim. CLP20 tests explicitly require byte-exact raw provider receipts while H24 projects them; historical context mode and missing fixture doc are separate shared integration gates. Do not weaken or rewrite those tests in H23. Concrete OMP regression: shared CompactUCEFeedback can rewrite exact already-bound post-state catalogs (including verbose fallback) after server RebindPostStateProjection, making wire digest not match delivery binding. It also invents x=false for missing execution flag. Narrow shared seam fix: preserve native post-state catalog observations verbatim in either format; only trusted native producer may rebind a replacement; omit x when unavailable, preserve explicit true/false. Focused test exercises both history projection paths and exact ProjectUCEWire digest plus tri-state execution. No unrelated H24 changes. New test pending automatic core CI, no manual dispatch. SOURCE_READY_EVIDENCE_PENDING, 63/72 formal; actual production samples and provider usage absent.

## 15. Priority integration stabilization (owner directive 2026-12-01)

Separate from original 72-subtask denominator. Preserve COLLECT FIRST, execution=run/script, tail/grep/output limits, locks/consent/Console History, Retry Unlimited/hot-switch/Auto Continue, durable recovery, UCE and upstream tooling. Incident custom-r2d/composer-2.5/stateless: HTTP 200, UCC_UNKNOWN line=1 HANDOFF.md, Manifest UNSUPPORTED_TOOL, tool_rejected; earlier ai_manifest_rejected/provider_response_save_failed. Do not attribute all failures to OMP.

- [ ] P0.1 Single native read dispatcher Legacy + Run Manager; all continuation entry points including feedback/restart. B76 source first pass.
- [ ] P0.2 Manifest durable lifecycle: PREPARED/SENDING/ACK/complete, exact checkpoint/attempt, retry/hot-switch, stateful and restart/idempotency. B76 reuse common bound provider call, enum and journal; verify recovery/doc sync and remaining checkpoint paths.
- [ ] P0.3 Advertisement/handler parity for COLLECT, UCE, Manifest, legacy PATCH, Ask User, UCM/UCR/UCT; reconcile AI Pack/Sync.
- [ ] P1.1 UCC grammar examples, typed diagnostics, conservative shorthand decision, malformed/Unicode/space/multiline cases.
- [ ] P1.2 Bounded repair across tools, no reset of retry/consent, no ambiguous replay; distinguish authorization, native, provider, persistence.
- [ ] P1.3 Regression matrix: Manifest→COLLECT→UCE; COLLECT→Manifest→COLLECT; UCE→COLLECT→UCE; invalid COLLECT→repair or Manifest help→valid; invalid Manifest→valid; invalid UCE→valid; completed PATCH/UCE→COLLECT; execution=run filtered console; provider/model/effort switch; old session upgrade; crash/restart. Both pipelines where supported. Record exact SHA and tests; 3–5% construction CI, consolidated gate afterwards.

### B76 — unify automatic document/collection continuation, first source pass
- Parent `36b7b295f63987d928a021de694ccc2b8baabfa8` (concurrent changes preserved). Confirmed separate Manifest pre-loop misses Manifest following COLLECT; standalone Manifest path failed `validProviderRun` and called markSending without committed PREPARED, bypassed bound retry/selection and returned invalid call for a second denial. Remove separate loop; shared native read dispatch routes Manifest on every Legacy continuation (message, feedback, prepared resume). Shared read-only resolver produces repairable invalid args and uses existing authoritative docs. Manifest uses shared staged payload→Save→SENDING→agentChatBoundCall→ACK/token accounting; add ai_manifest kind, no UNKNOWN replay. Run Manager recognizes single exact Manifest call with same pinned/live read scope and snapshot continuation, retains native mutation approval. B76 is NOT full P0 closure: audit checkpoint/recovery, DocSync ack on restart/hot-switch, cross-tool repair bounds and test matrix next. No manual CI, source not yet verified. Original formal 63/72 unchanged.

### B77 — UCC parser panic, conservative file shorthand and mixed-dispatch regression
- Parent `2d012bad5818ab9c738be28cd648889e689e52b4`. B76 committed `2d012bad5818ab9c738be28cd648889e689e52b4`. Concrete parser bug: `read`/`file` accessed tokens[1] without required operand check; range form accepted trailing tokens. Add arity checks, enforce aggregate MaxActions, and allow single conservative relative file-like token (explicit extension, Unicode letters/digits, no hidden/traversal/command punctuation) to lower ONLY to existing native file action. Explicit `read` remains canonical; quoted paths with spaces supported, no inferred command or source mutation. Add compact grammar example and UCC-specific repair feedback; tests for missing operands, malformed range, unknown verb, unsafe paths, Unicode, multiline, action budget; mixed legacy Manifest→invalid COLLECT→invalid Manifest→Manifest help→valid COLLECT verifies exactly one output per call and one native read. No full test claim; automatic core CI only. Remaining: verify B76/B77, Run Manager transport admission/repair counter, DocSync exact ACK/restart, recovery checkpoints, remaining matrix and advertisement. Original 63/72 unchanged; priority checklist remains open.

### B78 — durable interrupted manifest checkpoints and shared repair window
- Parent `5984a3b3e0d75e41a93bac65f6174f1ce759568d`. B76 core [46598934213](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46598934213), job 142474951285: build, early OMP native/approval/projection PASS, failed-queue and live provider selection PASS; old CLP20 integration failures persist. B77 source committed; B78 adds explicit manifest response checkpoint and exact current-run interruption closure (one non-authoritative failure output, no native/provider replay); preserve existing Collection marker/consent behavior. Repair counters recognize manifest errors, UCC/schema errors and UCE denials; successful manifest help does not erase earlier repair attempts, fresh user input/source progress does. Add selected server tests to existing early CI selector before pre-existing CLP20 failure; tests for exact interruption and repair window. No manual dispatch. Full matrix still open: restart PREPARED/SENDING, doc-sync ACK, Run Manager/legacy end-to-end, live provider change, advertisement and invalid UCE scheduling. No changes to RetryMode/AutoContinue or native execution scope. P0/P1 checklist not closed.

### B79 — repair semantics survive compact wire projection
- Parent `9a9f2a2ee58ee17c37027d54f588e52eab03e9c2`. B78 early CI [46599569446](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46599569446), job 142477085667: selected lifecycle/native and PriorityManifest tests step PASS; failed-queue/live provider selection job PASS, full core pending. Confirmed shared compact projection discarded Manifest nested error/validation (only status survived), stripped COLLECT repair example/attempt/side-effect flags and could misclassify legacy success receipt as a diagnostic. Route Manifest errors through the common compact diagnostic, retain example h/attempt i/queued q/executed x, no invented flags; don't compact success as diagnosis. Regression asserts idempotence, canonical immutability, short fields and exact example. Manifest not_found/exhausted and grammar part>1 now repairable non-delivery; recognize delivered_part in repair window; do not record denials as DocSync delivery. Advertised Manifest optional part is incompatible with strict all-properties-required providers; make tool permissive, retain exact server validation. No consent/retry changes. New tests pending CI; DocSync exact final wire/hot-switch/restart binding, Run Manager matrix and additional advertisement gaps remain open. No manual CI dispatch.

### B80 — exact legacy Manifest DocSync attempt binding
- Parent `c8edc963b411400c4bead33adfa91f985efbeaa9`; B79 committed `c8edc963b411400c4bead33adfa91f985efbeaa9`. B78 final CI [46599569446](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46599569446) confirms PriorityManifestCollectionDispatch, InterruptedCheckpoint, HelpCannotResetRepairWindow all PASS; UCC race package PASS; failed-queue/live selection PASS; old CLP20 failures persist. Move legacy DocSync notes from preselected outer continuation to actual retry attempt (including PREPARED restart and hot-switch), match exact run ID/kind/SENDING, canonical current call+output, exact raw or deterministic compact output once in actual wire, active provider/model and project identity. Validate delivered_part content SHA and part range; no denied/unmatched/ambiguous receipt acknowledged. Failed/cancelled attempt remains unknown, actual completed response acknowledges only matching emitting provider. No provider replay from DocSync; no change to attempt ledger, RetryMode or consent. Regression covers raw/compact, missing/duplicate/altered wire, foreign run and UNKNOWN. Run Manager exact DocSync observation, UTF-8 doc chunking, broader matrix, CLP20 and advertisement remain open. No manual CI. B79/B80 new tests not yet verified.

### B81 — UTF-8 safe document paging and Run Manager exact delivery observation
- Parent `8ad57eef36866969ac1cde2ea25f70c8646c7824`. B79/B80 core [46600208651](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46600208651) and [46600518269](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46600518269), B80 job 142480291262: all five PriorityManifest tests PASS; agentchat race/UCC PASS; failed-queue/live selection PASS. ExplicitUnknownCollectionResumePreservesAuditAndAck no longer fails; eight prior CLP20 top-level failures remain in filtered logs, full core FAIL. B81: shared UTF-8-aligned <=24KiB document pages used by catalog/direct/full_sync; reject invalid UTF-8 rather than silently replace bytes in JSON. Catalog fingerprint domain v2 marks paging revision; no journal reset, only re-read catalog for changed pagination. Add bounded Unicode reconstruction/SHA test and existing early CI selector. Run Manager now observes actual successful adapter payload, matches last exact Manifest call/output and run/provider/model/parent provenance via Legacy shared matcher, acknowledges only after router success; no raw wire saved or new replay authority. Existing UCE observation and patch ACK unaffected. Regression checks matching and foreign provenance. New tests pending CI. Remaining: full Run Manager mixed dispatch, capability and AI Pack/Sync parity, restart tests, CLP20; priority checklist open. No manual dispatch.

### B82 — reconcile direct/full_sync page counts and pagination epoch
- Parent `b1c49bebdb2e45d4b1f53b1aeda3494838206951`. B81 follow-up source review caught direct document read still computing fixed byte-based count, while catalog/full_sync used UTF-8 boundaries. Use same page slices/count; retain current catalog fingerprint on every full_sync part (compact wire still drops repeated metadata); permit legitimately empty delivered_part with exact digest, not empty help. Extend real ReadAIDoc fixture to force a two-fixed-page / three-aligned-page boundary, assert every direct/full_sync page matches content/hash/count/fingerprint, bounded UTF-8 and full reconstruction. Include in existing early selector; no manual CI dispatch. B81/B82 tests pending. Priority checklist remains open; next verify CI and exercise actual Run Manager mixed flow and advertisement mismatch. No native permissions, RetryMode or AutoContinue changes.

- B82 CI repair: B81/B82 workflow runs 46603053531 and 46603207363 failed at workflow parsing (zero jobs), caused by duplicated YAML suffix during scripted insertion. Restore the exact B80 workflow and add only the UTF-8 unit test command and direct/full_sync fixture selector; verified each job appears once and literal regex anchors are intact. No skipped or weakened checks. New automatic CI is required; B81/B82 source execution remains unverified. Parent `b3877c9413b74c8900c8a2ff908072e10cd9b3a6`.

### B83 — Run Manager mixed continuation and scope-correct denials
- Parent `647a55f2551a8e4daa24ee37a55f047fd4d241e0`. B82 corrected workflow CI [46603330226](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46603330226), job 142489747450: UTF-8 paging and direct/full_sync reconstruction PASS; six PriorityManifest tests PASS including Unified wire provenance; early native admission PASS; failed-queue/live selection PASS. Full core still FAIL at CLP20. B83 strengthens exact provider/model/parent provenance for read and denied calls; authorized Manifest uses shared repair diagnostic preserving original error code/message, revoked scope returns AI_MANIFEST_NOT_AUTHORIZED without reading docs; include UCE/PATCH denials in parent-scoped collection repair count. Legacy no longer replaces manifest semantic diagnostic with generic text. Remove hardcoded unsupported-tool advice listing disabled legacy tools; scope-correct run UCE instructions when read tools unavailable. Add actual Run Manager mixed fixture Manifest→invalid COLLECT→invalid Manifest→help→valid COLLECT→invalid UCE→valid UCE awaiting existing approval, exact call/output count and no native mutation. Fixture uses existing provider/native test seams, not production provider; not yet run. No manual CI, no consent relaxation or retry settings changes. Priority P0/P1 checklist remains open: verify mixed fixture, finish advertisement/recovery matrix and CLP20. Original source readiness unchanged.

### B84 — isolate legacy/compact regression contracts and rebase every native tool
- Parent `1dede5da5be028ce94e14203ca4765067725070c`. B83 [46604450933](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46604450933), job 142493568620: seven PriorityManifest tests PASS including actual Run Manager mixed continuation (0.37s), UTF-8 fixture and native gates PASS, failed-queue/live selection PASS. Eight remaining top-level CLP20 failures inspected: three expect exact verbose wire, three decode verbose wire as native journal, two expect legacy schema/stateful lineage. Default changed to UCE/compact; fixtures were implicitly testing legacy with no mode pin. Pin only these eight legacy-specific fixtures to retained explicit legacy mode, preserving EVERY existing assertion and real native 150MiB/coverage/mutation/UNKNOWN archive tests. This does not prove compact-mode integration is complete: add separate default compact canonical-vs-wire invariant across both API formats, and audit compact native coverage on subsequent batch. Production rebase missed Manifest/UCE/AskUser while collecting and legacy PATCH triggered stateless rebase; include these tool exchanges without mutating selected session mode or replaying native work. Existing early selector includes new PriorityManifest test. No manual dispatch; B84 unverified, full CLP20 and compact real-native matrix still required. Priority checklist remains open.


### B85 — exact visible line evidence with clipped sync companion (2026-12-01)
- Parent `182f3403805c009a8a7b8bfe7da58c08db64076b` (concurrent H24 and database changes preserved). B84 CI [46605512829](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46605512829), core job 142497165935: eight PriorityManifest tests PASS, early lifecycle/admission and failed-queue/live selection PASS, real legacy 150 MiB UNKNOWN resume PASS. Remaining CLP20 failures: range external mutation and all six PATCH mutation cases. Log proves complete 127-byte range report plus manifest line proof precedes companion truncation from bundled AI Tool Sync; blanket TXT truncation discards valid line evidence. B85 retains global truncation, full-file and UCE gates; CLP20 line novelty may use only exact complete numbered native ZIP reports whose digest matches the delivered excerpt, checked again by the coverage reducer plus all existing request/project/status/range/revision gates. Missing, clipped, changed or ambiguous reports remain UNKNOWN. Add focused negative tests and actual native range A/A/B/B/A compact UCC fixture with canonical-vs-wire check and existing counter/artifact assertions; retain legacy and PATCH assertions. No manual CI; new source not yet executed. Priority checklist remains open, including compact large-source UNKNOWN, actual UCE mutation matrix, advertisement and durable Manifest recovery. Original 63/72 unchanged.


### B86 — compact native 150 MiB UNKNOWN restart/resume regression (2026-12-01)
- Parent `fa1ed6a1e5b9ff0575ec29cfd03340f2a48bc2a8`. Extend retained B84 legacy large-source fixture to a separate actual compact UCC search (explicit native max_search_file_bytes, coverage and must-find flags), same 150 MiB real Python COLLECT, same source SHA, artifact count and one-shot UNKNOWN recovery assertions. Verify compact provider receipt against exact canonical history before and after restart, both Responses and Chat Completions projection, explicit resume and duplicate resume protection; retain mandatory output overflow rejection and native digest audit. No production replay or permission changes; no manual CI. B85 automatic core [46606949427](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46606949427) was in progress when inspected; bounded coverage step PASS; B85/B86 final native results not yet established. Priority checklist and original 63/72 unchanged.


### B87 — preserve historical structured native receipts across compact upgrade (2026-12-01)
- Parent `9c006faf8e1f002d54a82fd892c8b2bfb77207e8` (concurrent database work preserved). B85 [46606949427](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46606949427) job 142502028406 and B86 [46607185780](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46607185780) job 142502837641: native range Legacy/Compact PASS, all six Legacy native PATCH mutation cases PASS, Legacy and Compact actual 150 MiB UNKNOWN restart/resume PASS, failed-queue/live selection PASS. Only top-level failure in B86 logs is LegacyCollectionFailurePreservesAcknowledgedPatches (four cases). Concurrent H24 changed its legacy assertion to unconditional compact helper; restore exact byte comparison in explicit Legacy fixture (no relaxation). Related actual compact upgrade defect: native source-tagged historical receipts containing structured results/files/text/etc were collapsed to status, losing source evidence even though canonical retained it. Preserve those receipts verbatim in compact projection, including request builder; add all seven evidence-field regressions in both modes. No change to current normal native companion compression, permissions or retry/replay. New tests pending automatic CI; no manual dispatch. Next real native UCE mutation/readback matrix and remaining capability/recovery/doc sync. Formal 63/72 unchanged.


### B88 — invalidate Run Manager coverage across actual UCE mutation (2026-12-01)
- Parent `978c34d8b063273ccb6d3088afb5912a2d4cfae5`. Found Unified history retains original `taskdeck_edit` even when the native ledger normalizes to `taskdeck_submit_patch`; runCollectionProgressUpdate recognized only the latter. Legacy CAS already sees normalized native ledger. Extend existing conservative broad invalidation to either wire mutation verb; no new authority, no selective invalidation without exact complete proof, no changes to execution/recovery. Extend immutable snapshot projection regression for both verbs, and existing real native UCE saved-register round-trip with native UCC sentinel read before and after two approved UCE mutations. Assert actual compact readbacks, three native reads, first two new, post-mutation UNKNOWN (not duplicate even for unchanged sentinel), evicted coverage containing only fresh sentinel, exact ACK and distinct native executions. No manual CI; tests not yet executed. B87/B88 verification pending; priority checklist remains open, original 63/72 unchanged.


### B89 — capability-scoped native schema and B87 fixture repair (2026-12-01)
- Parent `9c4c40e84b121d3b49bc9e643c6c59d174a7af4c`. B87 [46608040055](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46608040055) and concurrent follow-up [46608100241](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46608100241) stop in agentchat unit suite: new historical structured evidence fixture omitted required function-call Arguments. Supply valid historical file request, keep all evidence assertions. Actual advertisement mismatch: Responses builder appended native COLLECT schema guidance even when its tool was disabled, because installed contract was always passed. Gate guidance by actual EnableCollectionTool, append final explicit unavailable COLLECT/Manifest boundary after trusted current instructions, and avoid on-demand Manifest pack advertisement in UCE-only Run Manager without read capability. Test disabled read tools and guidance in both plain and UCE mode; no consent expansion. B88 native coverage test remains pending. No manual CI dispatch. Section 15 and formal 63/72 unchanged.


### B90 — preserve generic prompt contracts and bind exact Manifest request page (2026-12-01)
- Parent `562f7d44aa00d26d8164837386a0b31bc00cee0f`. B89 automatic [46608792603](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46608792603), job 142508349210: early native lifecycle PASS, failed-queue/live selection PASS; five agentchat transport/prompt tests fail because B89 appended native capability text even for generic transport-only requests with no installed contract. Limit override to actual installed native contract context; keep disabled schema exclusion and exact generic caller instructions. B87 structured fixture no longer reports invalid arguments. Further source audit found Manifest wire matcher validated output digest but not requested name/page; bind catalog/help/direct/full_sync to the exact request, grammar name normalized, page defaults 1. Add raw/compact positive and negative tests. No new provider replay or document permissions. Latest concurrent H24 native excerpt compression needs framed evidence/AI Tool Sync review; do not revert token optimization. No manual CI. Original 63/72 unchanged.
