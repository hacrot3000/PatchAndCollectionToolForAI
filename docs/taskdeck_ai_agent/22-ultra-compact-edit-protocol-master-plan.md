# HANDOFF 22 — TaskDeck Ultra-Compact Edit Protocol (UCE)
## Master plan, architecture, execution checklist and definition of done

**Chỉ thị triển khai của chủ dự án — 2026-11-30.** Ưu tiên giảm output token tối đa, dần bỏ Python PATCH do AI sinh; Search & Replace chỉ là capability thay thế diện rộng khi phù hợp. Hoàn thiện toàn bộ source trước rồi kiểm thử kỹ thuật tập trung một đợt. Trong giai đoạn xây dựng, chỉ dành khoảng **2–3% thời gian cho việc viết/chạy unit test**, không chạy suite lớn liên tục, không biến mỗi commit thành một vòng audit/benchmark. Chủ dự án sẽ kiểm thử thực tế sau khi hoàn tất toàn bộ.

| Thuộc tính | Giá trị |
|---|---|
| Repo / branch | hacrot3000/PatchAndCollectionToolForAI / main |
| Baseline tại thời điểm soạn | bd49e995ad0dcd02dcc2a3cc231b457136c70b19 (main đã đọc qua GitHub) |
| Canonical plan + living HANDOFF | docs/taskdeck_ai_agent/22-ultra-compact-edit-protocol-master-plan.md |
| Status | SOURCE_READY / EXTERNAL_VERIFICATION_PENDING — shared FINAL-01–05 local 5/5 at source release 77c02db3; core/build/DB PASS; LIVE excluded |
| Phase / task / subtask | 12/12 / 24/24 / 72/72 construction tasks CODED/VERIFIED; UCE-AUDIT-02/03/04/05/07/09/10 VERIFIED; historical full-server PASS at 6d756756c; current Agent-focused suite PASS at 77c02db3 |
| Next | Stop coder work; only concrete regressions or explicit owner request. LIVE acceptance separate |
| Scope | Native COLLECT/PATCH, Legacy Agent Chat, Unified Run, providers, CLI/AI Pack, UI, recovery, token measurement, migration |
| Non-goal | Viết lại runtime Python, tạo editor trực tiếp thứ hai, mở thêm quyền shell/Git, thay đổi semantics của task ngoài UCE |

Tên file, ID và tên module dưới đây là quyết định thiết kế đề xuất; nếu trùng namespace đang được sử dụng trên HEAD mới, chọn tên không xung đột và ghi lại. Không reset về baseline. Không coi search index cũ là HEAD. Không làm lại các fix HANDOFF khác đã tồn tại; phối hợp với lifecycle hiện hành, không revert thay đổi đồng thời.

## 1. Operating contract cho Coder AI

1. Đọc file này và HEAD hiện tại, đọc các entrypoint cần thiết, rồi **code ngay**. Không dừng sau khi lập kế hoạch, phân tích, báo cáo hoặc đợi xác nhận không cần thiết. Các quyết định nhỏ có thể giải quyết dựa trên invariants; ghi lại tại mục 15.
2. Thứ tự: UCE-00 đến UCE-10 là **source construction**; UCE-11 là **consolidated verification**. Ưu tiên implementation end-to-end và loại bỏ đường đi Python từ AI default, không mất nhiều thời gian viết test lặp theo từng phase.
3. Trong source construction, budget test tổng thể khoảng 2–3% thời gian thực hiện (gồm authoring và execution); dùng vài kiểm tra/unit test nhỏ cho parser, scope, no-mutation và replay critical khi cần. Không áp quota để bỏ qua lỗi correctness đã biết. Static review, gofmt và kiểm tra compile tối thiểu khi cần để không tích tụ lỗi không phải full regression. Ghi thời gian thực tế ước tính, không giả tạo số liệu. Không đặt gate PASS suite theo từng subtask.
4. Chỉ sau khi toàn bộ source UCE-00..10 đạt SOURCE_COMPLETE mới viết các test còn thiếu và chạy một đợt regression/benchmark tích hợp tập trung UCE-11; rerun targeted failures sau khi sửa là một phần của chính đợt này. Không sửa/skip test hiện có để che lỗi, không bỏ CI bắt buộc của repo. Nếu có CI ngoài ý muốn trong lúc code, không yêu cầu operator tự chạy thêm suite; sửa lỗi compile/correctness đã rõ.
5. Commit các batch source có ý nghĩa lên main theo quyền thực tế; không tạo PR/branch thay thế nếu không được yêu cầu. Giữ working tree không liên quan. Nếu dùng TaskDeck, sử dụng native COLLECT/PATCH và command/profile hợp lệ; không lách bằng script tùy ý. Git delivery dùng Git workflow được cấp quyền, không yêu cầu Git mutation từ PATCH manifest.
6. Cuối mỗi lượt cập nhật **chính file này**: checklist, counter, next exact task, commit SHA đã xác minh, file thay đổi, evidence, budget test và blockers thật. Không viết nhiều HANDOFF song song, không yêu cầu audit lại toàn bộ chỉ vì chuyển chat. Chỉ đánh dấu trạng thái thực tế.
7. Không dừng vì thiếu test production, browser thật, credentials, CI receipt hoặc operator execution trong khi vẫn còn công việc source độc lập. Nếu môi trường không có quyền Git/build thì cung cấp patch/handoff chính xác và tiếp tục phần code khả dụng; không khai báo push/test thành công giả. Dừng khi toàn bộ code/technical gate đạt hoặc blocker thực sự làm mọi bước còn lại không thể tiếp tục.
8. Chủ dự án thực hiện nghiệm thu thực tế sau source + technical verification. Không chờ chủ dự án thử từng phase. Không tự động declare production acceptance khi chưa có evidence. User Stop, quyền và safety fences vẫn có hiệu lực.

### Status vocabulary

- TODO / IN_PROGRESS / CODED: chưa bắt đầu / đang triển khai / source đã có và self-review, test tổng hợp còn pending.
- SOURCE_COMPLETE: toàn bộ 66 subtask UCE-00..10 đạt CODED hoặc VERIFIED; không có stub/TODO functionality trong scope bắt buộc, cả hai pipeline đã tích hợp.
- VERIFY_PENDING / VERIFIED: chờ kiểm thử / có bằng chứng kiểm thử tương ứng.
- TECHNICALLY_COMPLETE: source + consolidated suite + benchmark + delivery đã xác minh; có thể chuyển sang nghiệm thu thực tế.
- USER_ACCEPTANCE_PENDING: đã giao bản hoàn chỉnh để chủ dự án test, không phải lỗi hay blocker cần coder ngồi chờ.
- DONE: TECHNICALLY_COMPLETE + nghiệm thu của chủ dự án + không còn blocker hoặc tiêu chí chưa đạt. Không dùng DONE cho source-only.
- BLOCKED: có lý do cụ thể, evidence và scope không thể tiếp tục; không áp cho toàn dự án nếu còn task code độc lập.

## 2. Current baseline và hướng tái sử dụng

Đã kiểm tra source/readme trong cuộc nghiên cứu ban đầu và đối chiếu các entrypoint. Các đường dẫn dưới đây là điểm bắt đầu, cần kiểm tra HEAD tại lúc code; không giả định line numbers bất biến.

| Vị trí | Hiện trạng / công việc |
|---|---|
| vscode_tasks_menu_go/internal/agentchat/responses.go | taskdeck_submit_patch strict schema name, patch_python, patch_manifest; manifest là command-only. Thêm transport UCE tối giản, giữ đọc legacy. |
| internal/server/agent_chat_tools.go | agentPatchArguments, parseAgentPatchArguments, approval/queue. Tách normalized proposal và bridge OPS; không duplicate gateway. |
| internal/server/agent_chat_text_patch.go | Text fallback và synthetic call; giữ binding/proof distinction. |
| internal/server/agent_chat_response_helpers.go | Tool discovery/validation, rejection feedback, command hints. Cập nhật contract cho UCE. |
| internal/server/agent_run_patch_sync.go, agent_run_routing.go, agent_run_feedback_ack.go | Unified Run routing, history/call linkage, proof/ack; không hardcode chỉ Python. |
| internal/server/agent_chat_patch_recovery.go, agent_chat_continuation.go, agent_chat_failure_evidence.go | Failure lineage, revision, continuation, command-only evidence. |
| internal/server/agent_chat_collection_flow.go, agent_run_collection.go | Native COLLECT projection; thêm reference từ output/evidence đã xác minh. |
| internal/agentchat/contextcompact/compact.go, provider journal/retry | Duy trì reference qua compact/rebase và hot-switch; không replay mutation unknown. |
| internal/server/patch_nim_gateway.go | Rút ngắn command profile, vẫn dùng native gateway. |
| web/featuremods/agentchat.js, agentchat_runs_ui.js | Preview/render hiện đọc patch_python/patch_manifest; thêm UCE, pending/recovery UI và metrics. |
| _patch_lib/python_patch_utils.py, python_patch_ops_worker.py | OPS engine có replace_exact, insert, append/prepend, write, regex, if, first_success; diagnose trên mirror. Tái sử dụng, không mặc định fuzzy. |
| _patch_lib/python_patch_runner.py, python_patch_package_schema.py, python_patch_batch.py | Package/targets/preflight/transaction/recovery. Mở rộng data-only operation nếu thiếu; không tạo payload Python tự sinh. |
| _patch_lib/docs/PATCH_PACKAGE_GUIDE.md, PATCH_PACKAGE_SCHEMA.json, AI_USAGE_CONTRACT.md, COMMAND_ONLY_PATCH_BRIDGE.md | Canonical native rules, version/capability, packaging/command lane, AI Pack. Cập nhật có tương thích, không sửa semantics các tính năng cũ. |

Các path internal/server, internal/agentchat, web trong bảng tương đối với vscode_tasks_menu_go/. Baseline docs cũ có thể không phản ánh dual-lane mới; source/contract runtime là chuẩn. Tên module UCE đề xuất internal/agentchat/uce và adapter server, native changes dưới _patch_lib.

## 3. Mục tiêu thiết kế

**Reference first; reuse first; deterministic operation first; revision first; bulk replace only for broad changes.** AI chỉ phát thông tin TaskDeck chưa có. Không bắt AI xuất file path dài, project UUID, hash, nội dung cũ, boilerplate, tên PATCH, timestamp, full manifest, predecessor disposition hoặc code đã tồn tại khi runtime có thể resolve một cách xác định.

Pipeline:
```text
native COLLECT → verified snapshot + coverage + F/H/Q reference
AI → edit(e) / run(profile,args) → complete call + binding
 → deterministic parser → resolved IR → native OPS compiler
 → native package + authoritative preflight + preview/approval
 → existing native queue / execution / rollback / history / receipt
 → compact truthful feedback + revision references → continuation
```

Không có execution editor thứ hai; compiler chỉ resolve, dựng kế hoạch/virtual result, tạo package, không ghi source thật. Chỉ native execution có quyền mutate. Python nội bộ runtime vẫn được giữ; **Python do model sinh không còn là default và bị loại khỏi schema mặc định sau cutover**. Giữ legacy package/history/manual workflows, có migration switch rõ ràng; không tự fallback sang Python khi UCE fail. Unified Diff/anchor format không là lane mặc định; nếu cần import legacy diff, normalize qua cùng compiler, không triển khai một editor thứ hai.

## 4. UCE v1 wire protocol — cụ thể hóa trước khi code

Một tool edit (tên wire có thể taskdeck_edit) với duy nhất string e. JSON transport: {"e":"@F7\ns 124 \"5\" \"10\""}; khi provider hỗ trợ freeform verified, dùng raw text cùng grammar. Không yêu cầu thêm name hoặc identity. Phiên bản contract do request metadata pin. Không chọn freeform nếu provider chưa được probe xác nhận. Không bật parallel mutating calls tự động. Text fallback chỉ cho envelope đứng riêng, complete, do response được bind; không quét code fence/log/source bất kỳ để thực thi.

### 4.1 Grammar cốt lõi (normative proposal)

- UTF-8, reject NUL/invalid, giới hạn payload/op count/expansion/file count cấu hình có chặn tài nguyên. LF phân tách lệnh; không trim code. Blank separator giữa lệnh có thể bỏ qua. Lệnh bắt đầu column 1; dòng nội dung bắt đầu dấu +; bỏ đúng một dấu +, giữ byte còn lại. Dòng code bắt đầu dấu + dùng ++. Dòng code rỗng là +. Mỗi block content liên tục kết thúc trước lệnh tiếp theo/EOF. Empty replacement dùng d. Không chấp nhận unknown opcode, extra token hoặc trailing garbage.
- @F7 chọn immutable source reference cho các r/i/a/d/s tiếp theo. Range 1-based inclusive: n hoặc n:m, n<=m. i chèn trước, a chèn sau, d xóa, r thay thế, s thay literal duy nhất trong range (hai JSON string có escaping chuẩn). s là edit cục bộ, không phải bulk search.
- F7:n:m là range rõ ràng; F7:n là single line. H7 là symbol/range handle đã xác minh. Destination phải explicit before/after/end, không dùng offset ngầm. Tất cả tọa độ thuộc snapshot gốc, không dịch theo lệnh trước; non-overlap merge deterministic; trùng/overlap hoặc move tự chồng lấp reject, nhiều insertion cùng boundary giữ thứ tự khai báo nếu đã quy định. Không tự đoán ý định.
- c "relative/path" tạo file mới với block +; w F7 thay toàn bộ file chỉ khi whole-file coverage và exact hash; rm F7 xóa file; cp/mv F1:100:299 F2:after:50 copy/move range; cp/mv F1 "relative/path" copy/move file. Không overwrite đích ngầm; move/rename preserve expected file metadata hoặc reject unsupported.
- compose "relative/path" tạo file từ nhiều block + và use F1:100:200 / use H1, đóng bằng end. use chỉ lấy byte từ immutable snapshot đã cấp quyền. TaskDeck tự bảo toàn encoding/EOL/mode phù hợp; file mới LF mặc định, existing file preserve CRLF/mixed-line-ending ở vùng không sửa, trailing newline rõ ràng (explicit flag/operation nếu cần thay đổi). Binary/unsupported encoding reject trừ capability native đã hỗ trợ cụ thể.
- sr Q12 "replacement" bulk literal replace trên immutable search-result handle; srx Q12 "replacement" regex theo search spec đã ghi; sr/srx chỉ scope nhiều match được phép, hoặc broad request explicit có preflight enumeration; không dùng để thay edit cục bộ. Regex dialect/version cố định, không eval code, limit runtime/expansion; capture replacement semantics rõ ràng. Q12 phải full coverage hoặc trả scoped diagnostic, không lén thay toàn bộ kết quả truncated.
- d H1 / body H1 +... / cp H1 F2:end / mv H1 F2:end; rename H1 "newName" chỉ dùng semantic rename engine verified, không global string replacement. Capability theo language/version. Không hỗ trợ thì trả unsupported + line reference thay thế.
- wrap F7:120:219 với +prefix, marker ~, +suffix; giữ nội dung gốc, indent explicit nếu cần. indent, comment, uncomment, import, format, swap, restore chỉ khi deterministic & capability advertised. extract/inline/advanced AST refactor chỉ advertise nếu engine xác định edit chính xác. Không coi chưa có engine cho mọi ngôn ngữ là lý do giữ arbitrary Python mặc định.
- rev P42; drop OP7 / set OP7 (single replacement op hoặc explicit subblock) / add (explicit subblock); chốt framing v1 end cho set/add để không ambiguous. IDs ổn định, revision mới immutable. Không mutate P42. Chỉ retry exact proposal qua existing recovery nếu eligible.
- Command riêng run(profile,args) hoặc compact x nếu cùng tool được negotiate; không để edit payload tự chạy shell. Profile IDs X1... scoped, typed argv. Mutation + command trong cùng run chỉ khi native policy cho phép, script đã tồn tại trước run. Không lách cấm create-then-run.

Ví dụ (mỗi ví dụ là một call):
```text
@F7
s 124 "5" "10"
d 140:319
a 350
+    saveConfig()
```
```text
cp F1:100:299 F2:after:50
```
```text
sr Q12 "NewConfig"
```
```text
rev P42
drop OP7
set OP8
@F19
r 125
+    return 10
end
```

Freeze grammar/examples, IR schema, limits và negative examples trong code/docs trước tích hợp. Nếu một token syntax nêu trên cần sửa do ambiguity thì sửa đồng bộ canonical spec/parser/prompt, ghi decision; không để nhiều dialect ngầm. Tối ưu token theo tokenizer thực đo, không code golf quá khó cho model.

## 5. Reference registry và source validity

F là handle cho một snapshot immutable, không phải alias của live file. H là range/symbol trong F; Q là search specification + exact observed result set; P là proposal/revision; X là approved profile. Short handles không phải hash bảo mật. Registry map full SHA-256, project UUID, owner, conversation/run lineage (shared context explicit), workspace/worktree real identity, canonical relative path, bytes or verified immutable artifact, line index, encoding, delivery coverage, origin receipt digest, format version, retention pins. IDs không tái cấp trong cùng namespace; không leak sang conversation khác. Artifact CAS/dedupe theo quyền, không trust dữ liệu source chứa ID giả.

Chỉ phát reference từ **native COLLECT authoritative result** đã verified, projection đã đưa phạm vi tương ứng vào model context; không cấp quyền edit vào lines truncated/unseen. Whole-file operation cần full coverage hoặc native authorization/explicit read thích hợp. Không đọc trực tiếp thay native COLLECT. Nếu chỉ có line slice, giữ hash chứng minh phiên bản file và bytes slice; không giả full snapshot. Có thể tái dùng snapshot trong shared context được phép và khi cùng binding. Persist mapping cùng journal; pin mọi ref đang dùng bởi request/proposal chưa terminal và context catalog. Compaction giữ reference + provenance/coverage; rebase/hot-switch không đổi mapping. Expiry/eviction minh bạch trả REF_EXPIRED, hướng dẫn targeted collect. Không silent map F7 sang F8.

Tại admission/approval/execution, kiểm tra scope, access, full-file expected hash, paths và existence; native preflight under workspace mutation fence xác minh lần cuối. Drift trả exact current scope/short fresh COLLECT suggestion, không auto-rebase/fuzzy guess. Không dùng hash đọc từ source live mới để hợp thức hóa stale intent. Preserve symlink/path traversal protection, file type/mode, no outside-root. Không claim atomic cho file multi-write nếu native chỉ journal/rollback; phải phát hiện partial/unknown và preserve evidence.

## 6. Compiler, native package, lifecycle

IR typed, immutable, canonical order, versioned; retain original model args bytes/digest riêng với canonical IR digest và native package digest. Compiler resolve all refs and paths, compute old/new virtual result, detect overlap, derive all targets, exact preflight hashes, data-only OPS, manifest compatibility/project/ai_context/validation/rollback/predecessor theo policy. Source-only command profile route dùng command-only manifest existing. Do not place both Python and OPS in ZIP. Không tự động generate apply.py làm fallback. Với cp/mv/rm hoặc exact range chưa được OPS hỗ trợ, thêm native data-only op có schema/diagnose/rollback support. Không dùng _already global substring heuristic để xác nhận exact range; explicit expected pre/post state + hashes. Preview deterministic, operation IDs ổn định, approval bind exact package hash. Bounded expansion/payload; không truncate quietly. Source unchanged preflight failure phải được native receipt chứng minh.

Single shared admission layer: existing permissions, owner, active workspace, auto patch/approval, Stop, queue, mutation locks, parallel conversations/run manager, taskplan and acceptance. Native package generated before submit, persisted durable with lineage; reserve/enqueue idempotently by scoped invocation, provider call ID and digest. Same call + same args → reuse record; same call different args → conflict. Receipt identity checks include original tool name/call ID/run, arguments SHA, package SHA, native run ID. Never fabricate evidence, never rewrite raw provider history to a different tool name; projection adapter can carry normalized kind separately.

Feedback compact default: P-ID, status, changed-file count, failed op ID + machine-readable error, mutation state NONE/PARTIAL/COMPLETE/UNKNOWN with evidence, native run receipt ID, relevant new refs if authoritative, next repair hint. Full logs and artifact still available on demand and history. Distinguish patch success vs test success vs provider acknowledgement. Always close valid received tool call with truthful result including rejection, not silently stop. No auto infinite malformed-call loop; repair focused, preserve user-controlled retry policy for transport.

Revision uses immutable stored IR and proven predecessor status. When no mutation proven, carry unchanged ops, replace/drop/add targeted ops and revalidate all. If partial/unknown, reconcile native evidence and source, then permit only confirmed remaining/successor ops; no replay blind. Do not conflate provider egress UNKNOWN with execution state; retain explicit acknowledgement/owner consent rules. Revisions cannot hide unapproved target expansion; reapprove changed package as policy requires.

## 7. Provider and migration architecture

- Capability negotiation for Responses / Chat Completions / custom endpoint; Stateless, Response Chain and Conversations when actually supported. Choose UCE raw freeform only after verified capability; strict JSON e otherwise; explicit text envelope last fallback. All go through same parser and native gateway. Mode-specific impossibilities (e.g. chain on endpoint without capability) shown truthfully; no forced conversion or fabricated support.
- Request pin transport version, model/provider/config, tool schema, snapshot namespace. In-flight receiving/thinking not changed. New calls/next eligible retry use latest selected settings per existing hot-switch policy, but never rewrite already-egressed UNKNOWN or prepared payload unsafely; create successor request with proper lineage when needed. Old tool pairs stay original in canonical history. Existing prepared calls and legacy queue drain with their versioned parser.
- Settings rollout: legacy manual → UCE opt-in → UCE default after UCE-11 technical gate → explicit legacy fallback (not automatically selected) → Python absent from normal model schema/prompt. Keep historical/manual legacy processing. User can temporarily restore legacy for exceptional unsupported capability; record gap, convert to declarative op. No requirement to remove runtime Python interpreter.
- AI Pack and Copy Prompt include short contract + examples and current capability catalog, not full manifest docs by default. Context compact/long chats must preserve relevant F/H/Q/P handles, original tool-output pairing, and authoritative receipt. Use on-demand docs instead of repeated long instructions. Standalone manual users lacking local reference registry can use versioned native OPS or a reference-aware bridge, without claiming F IDs resolvable across instances.
- UI: preview diff, operation list, target counts, original compact input, native package/receipt, retry/revise, legacy history, capability/gap/metrics, command profiles and Nim gateway. Do not duplicate dialogs or require extra approval beyond existing policy. Status reflects real native execution not text generation.

## 8. Security and correctness invariants (release blockers)

Project/worktree/owner binding and same-user access; native-only mutation; path traversal/symlink/hardlink escape rejected or safely contained; no arbitrary eval, script generation/execution, shell interpolation, privilege expansion, network/Git mutation via edit. Existing native command policies unchanged, pre-existing script provenance enforced. Regex/large payloads bounded; binary/secret files follow existing protections; no automatic telemetry of source. Native preflight no mutation before validation; preserve partial/unknown accurately, safe rollback with external-change detection. Journal immutable/atomic as appropriate; no double-execution on retry/restart; no fake ACK. Approval binds exact package, no post-approval target expansion. Auto Continue continues objective not merely emits PASS. TaskPlan evidence must reflect native verified outcome. Fail closed for unsupported operations, then provide compact corrective feedback, not silent STOP or Python fallback. Preserve old conversations/queue and runtime version compatibility.

## 9. Token KPI and benchmark method

Primary metric: **cumulative model-visible output tokens attributable to completing equivalent successful edits**, including repair/failed calls and any necessary explanation. Separately report tool payload tokens, provider total output, reasoning tokens (when available), input/cached input, model calls, wall time, success rate, expanded local package bytes. Local compiler bytes do not count as model output. Do not equate bytes with tokens or claim exact token count from heuristic. Use same model/tokenizer/fixture, same initial source and desired diff, equal policy, paired legacy baseline. If provider usage unavailable, label tokenizer estimate and model; not actual billed tokens. Record denominator, n, median/p90 and failures. Compare final byte/tree equality, intended rename scope, no unrelated edits. Include cheap old Python with short anchors as baseline too; don't artificially inflate.

| Fixture category | Target output reduction vs comparable Python baseline (design target) |
|---|---:|
| Single-line / small localized edit | median >=80% |
| Delete 100+ lines / copy / move reused source | median >=95% |
| Bulk literal/regex replace across multiple files | median >=90% |
| Symbol edit / deterministic transform | median >=80% when supported |
| Command profile vs full legacy manifest | median >=85% |
| Revise 1 op of 10+ op proposal | median >=80% |
| Mixed representative edit workload | median >=75%, p90 regression investigated |
| New code-heavy workload | minimize protocol overhead; do not demand impossible savings on novel code |

Use at least 3 deterministic fixtures per primary category (one small, one realistic, one edge; can combine in table-driven benchmark) and a few end-to-end paired model trials if environment supports. Targets are design gates for controlled comparable payload benchmarks; if missed, optimize or record explicit owner-approved exception, not redefine baseline after seeing result. Provider reasoning/real task savings observational unless measured. No worse correctness on paired fixtures; zero wrong-target writes, zero duplicate mutations, zero unauthorized executions. Record input overhead and total task cost to detect tradeoff. Real user workload acceptance after delivery, not a construction gate.

## 10. Three-level implementation checklist
**12 phases / 24 tasks / 72 subtasks.** Phase/task headings aggregate children. Mark [x] only when source work actually done for UCE-00..10 and annotate CODED; final test results added UCE-11. For UCE-11 mark only with evidence. Every subtask is mandatory unless explicitly out-of-scope/owner-approved change recorded. No requirement to run tests after every checkbox.

### UCE-00 — Baseline and shared architecture [CODED]
- [ ] UCE-00.1 — Reconcile current HEAD and contracts.
  - [x] 00.1.1 Inspect branch/head and active HANDOFF 20/21; map legacy and unified native entrypoints, avoid overwriting concurrent work.
  - [x] 00.1.2 Map package schema, OPS, native queue/preflight/rollback, command/profile, collector proof and lifecycle.
  - [x] 00.1.3 Freeze module boundaries and migration compatibility matrix; record build/test commands for later, no full suite.
- [ ] UCE-00.2 — Versioned contract and IR.
  - [x] 00.2.1 Freeze compact grammar, transport capability, IDs, operation types and limits.
  - [x] 00.2.2 Define typed IR, normalized proposal, errors, original args/package digests, registry records.
  - [x] 00.2.3 Add shared feature/capability config with safe default before cutover; use existing permissions.

### UCE-01 — Compact parser and basic operations [CODED]
- [ ] UCE-01.1 — Implement parser.
  - [x] 01.1.1 Lex/parse @F, r/i/a/d/s, c/w/rm, content framing and quoted args, strict malformed handling.
  - [x] 01.1.2 Parse cp/mv/compose/use, bulk, symbol, revision and capability-gated operations into IR.
  - [x] 01.1.3 Enforce limits, error code + line/op diagnostic, deterministic serializer; minimal parser sanity checks only.
- [ ] UCE-01.2 — Resolve immutable-coordinate edits.
  - [x] 01.2.1 Implement 1-based ranges, exact substring match, overlap/ordering and insertion rules.
  - [x] 01.2.2 Preserve bytes/encoding/EOL/final newline; exact create/write/delete semantics; no unintentional overwrite.
  - [x] 01.2.3 Derive virtual file results and change list/diff; never write actual source from compiler.

### UCE-02 — COLLECT references and persistence [CODED]
- [ ] UCE-02.1 — Build reference registry.
  - [x] 02.1.1 Scope F/H/Q/P/X records with identity, version, provenance, full digest and coverage; allocate immutable short IDs.
  - [x] 02.1.2 Persist verified snapshot artifacts/line indexes, CAS dedupe and atomic metadata; prevent unauthorized lookup.
  - [x] 02.1.3 Implement retention/pin/expiry, restart/rebase/hot-switch behavior, legacy history compatibility and bounded storage.
- [ ] UCE-02.2 — Integrate native COLLECT.
  - [x] 02.2.1 Project F refs from verified native receipt/file-range content and delivered coverage in both pipelines.
  - [x] 02.2.2 Project complete Q search refs with exact matches, scope/filter/regex dialect and truncation truth.
  - [x] 02.2.3 Compact catalog and targeted re-collect/refresh diagnostics; keep original receipts and native proof.

### UCE-03 — OPS compiler and native mutation support [CODED]
- [ ] UCE-03.1 — Package compiler.
  - [x] 03.1.1 Resolve refs/targets, expected hashes, exact source validity and virtual output; derive native OPS/manifest without Python script.
  - [x] 03.1.2 Build compatible versioned package with project, targets, preflight, context sync and deterministic digest, store artifact.
  - [x] 03.1.3 Implement preflight/preview interface, approval package binding, no write before native execution and bounded expansion.
- [ ] UCE-03.2 — Extend native data-only engine as required.
  - [x] 03.2.1 Add exact range/whole-result hash-guarded operations and correct no-op semantics; native schema/diagnose parity.
  - [x] 03.2.2 Add missing create/remove/copy/move/compose support through native execution, target discovery and transaction policy.
  - [x] 03.2.3 Reuse backup/rollback/partial-state/reporting, final hash recheck under mutation fence; keep legacy packages compatible.

### UCE-04 — Reuse, bulk replacement, deterministic transforms [CODED: fail-closed subset]
- [ ] UCE-04.1 — Reuse and transforms.
  - [x] 04.1.1 Implement source-range and file cp/mv, compose/use, swap, no repeated old bytes in AI output.
  - [x] 04.1.2 Advertise only native-checked reuse/transform operations; unsupported wrap/unwrap/indent/comment/restore fail closed with UCE_UNSUPPORTED and line/range fallback (D12).
  - [x] 04.1.3 Register safe command profiles only (no import/format script generation); import/format fail closed with UCE_UNSUPPORTED and an explicit range fallback (D12).
- [ ] UCE-04.2 — Bulk Search & Replace.
  - [x] 04.2.1 Resolve Q scope/match count from native search; support broad glob via bounded native search/preflight, not live uncontrolled sweep.
  - [x] 04.2.2 Implement literal/regex replacement with exact match set, expected hashes, reject truncation/drift; preview counts and targets.
  - [x] 04.2.3 Enforce exclusions, bounded regex, permission and no hidden target expansion; prompt use s/r for local edits, sr/srx for bulk.

### UCE-05 — Symbol-aware capabilities [CODED]
- [ ] UCE-05.1 — Symbol references.
  - [x] 05.1.1 Integrate existing language parser/index if available; native Go AST minimum verified adapter; optional Tree-sitter/LSP adapters as practical.
  - [x] 05.1.2 Emit H handles for verified declaration/body ranges tied to F; disambiguate overloads and nested symbols.
  - [x] 05.1.3 Advertise per-language capabilities, accurate unsupported diagnostics and range fallback; no dependency required for ordinary edits.
- [ ] UCE-05.2 — Semantic edits.
  - [x] 05.2.1 Implement delete/copy/move/replace body via verified symbol range.
  - [x] 05.2.2 Do not advertise semantic rename without a verified reference-resolution engine; rename fails closed with UCE_UNSUPPORTED and line/range fallback (D12).
  - [x] 05.2.3 Capability-gate advanced extract/inline/refactoring where engine available; provide deterministic range/use fallback if absent. Document unsupported language capabilities; no universal AST promise.

### UCE-06 — Native admission and feedback [CODED]
- [ ] UCE-06.1 — Shared gateway.
  - [x] 06.1.1 Integrate normalized proposal through existing approval/auto patch/queue in Legacy and Unified; no parallel execution lane.
  - [x] 06.1.2 Persist original args, IR/package digest, proposal/run/call lineage and idempotent reservation; preserve Stop and workspace fence.
  - [x] 06.1.3 Update receipt verification, routing/tool recognition, TaskPlan and history so UCE uses native evidence without falsifying tool identity.
- [ ] UCE-06.2 — Compact feedback.
  - [x] 06.2.1 Implement short truthful result plus full native artifact lookup; explicit mutation/test/ack states.
  - [x] 06.2.2 Auto-send malformed/rejected tool result with precise error and op ID; continue original objective through existing repair policy.
  - [x] 06.2.3 Integrate continuation/retry/no-progress/receipt compaction; do not auto replay unknown or acknowledge fake result.

### UCE-07 — Patch revision and recovery [CODED]
- [ ] UCE-07.1 — Revision model.
  - [x] 07.1.1 Persist immutable P proposal and stable operation IDs, parent digest and predecessor linkage.
  - [x] 07.1.2 Implement rev/drop/set/add framing and IR merge with full revalidation and new approval binding.
  - [x] 07.1.3 Generate compact revision feedback, targeted ref refresh and lineage diagnostics, no whole-patch regeneration requirement.
- [ ] UCE-07.2 — Correct failure recovery.
  - [x] 07.2.1 For proven no mutation, allow deterministic revised successor and disposition via native policy.
  - [x] 07.2.2 For partial/unknown, reconcile exact native evidence, restrict remaining operations; no blind retry.
  - [x] 07.2.3 Recover after crash/reload/self-update/provider failure across legacy + UCE history, with no duplicate write or stale approval.

### UCE-08 — Command profiles and provider integration [CODED]
- [ ] UCE-08.1 — Compact command lane.
  - [x] 08.1.1 Registry X scoped command profiles, typed args, current policy, working dir and timeouts; advertise short run contract.
  - [x] 08.1.2 Compile to existing command-only manifest; integrate Nim Gateway and existing Go/Python/project-local profiles.
  - [x] 08.1.3 Preserve allowlist, pre-existing script rules, no inline shell/sudo/Git mutation or newly created script same run; exact console receipt.
- [ ] UCE-08.2 — Provider transport and mode support.
  - [x] 08.2.1 Implement strict JSON e, capability-verified freeform and explicit text fallback; complete-stream-only admission.
  - [x] 08.2.2 Wire Responses/Chat/custom endpoints, supported stateless/chain/conversations, capability negotiation and history serialization.
  - [x] 08.2.3 Pin request version and apply latest selection to eligible next call/retry; preserve unknown egress and old pairs, no forced session reset.

### UCE-09 — UI, prompt and context integration [CODED]
- [ ] UCE-09.1 — UI/UX.
  - [x] 09.1.1 Render compact edit, target diff, operation list, native receipt and history in both Agent Chat and Unified Runs.
  - [x] 09.1.2 Integrate failure/revision/refresh controls, settings modes, migration notice, live status, approval/Stop parity.
  - [x] 09.1.3 Expose token usage, profile catalog/Nim gateway, expanded artifact on demand; no duplication of code in chat by default.
- [ ] UCE-09.2 — Agent instructions and continuity.
  - [x] 09.2.1 Update AI Pack/Copy Prompt and minimal system schema, reference/reuse/revision first, bulk only, no boilerplate.
  - [x] 09.2.2 Preserve active refs and receipts in compact context/rebase, model switches, old conversations and shared/separate context rules.
  - [x] 09.2.3 Update native docs/schema/version installer and health/capability reporting; standalone legacy use remains functional.

### UCE-10 — Migration and source-complete gate [CODED]
- [ ] UCE-10.1 — Python deprecation and operational readiness.
  - [x] 10.1.1 Implement explicit Legacy/Auto/UCE settings, safe persisted migration and rollback switch; default selection gated on technical acceptance.
  - [x] 10.1.2 Remove Python from default UCE prompt/schema and prevent auto Python fallback; retain old package/manual/history parsers and explicit compatibility mode.
  - [x] 10.1.3 Document gaps, supported ops/languages and owner workflow for switching; ensure no lost native capability or silently changed permissions.
- [ ] UCE-10.2 — Final source integration.
  - [x] 10.2.1 Trace both pipelines end-to-end, remove obsolete assumptions, compile blockers/stubs, update exact dependency and call-site mapping.
  - [x] 10.2.2 Add measurement hooks + benchmark harness source, fixtures definitions; defer mass test authoring/execution to UCE-11.
  - [x] 10.2.3 Review all 66 source subtasks, commit checkpoint, record SOURCE_COMPLETE and test budget. If incomplete continue source, not broad testing.

### UCE-11 — Consolidated technical verification, delivery and owner handoff [VERIFIED with documented limits]
- [x] UCE-11.1 — One focused verification campaign after SOURCE_COMPLETE.
  - [x] 11.1.1 Focused parser/resolver/compiler/native/benchmark tests PASS; Go/JS/Python syntax checks PASS. Historical 600s timeout documented below; full-server PASS subsequently recorded at 6d756756c (661.944s/15m); Agent-focused selectors PASS at 77c02db3.
  - [x] 11.1.2 Paired deterministic payload benchmark PASS with explicitly heuristic token estimates; no real-provider credentials, so live provider/restart/concurrency scenarios remain owner acceptance.
  - [x] 11.1.3 Parser, native package schema, H/Q/P scope and compact feedback failures fixed and impacted focused checks rerun PASS; no existing test weakened.
- [x] UCE-11.2 — Deliver and hand off.
  - [x] 11.2.1 Native-only mutation, exact hash guards, approval/queue reuse, migration switch, legacy/manual/off rollback and accurate unsupported-capability reporting verified in focused checks.
  - [x] 11.2.2 UCE source/evidence integrated and pushed on main; delivery commit `891ab53f126b75cfb8038464589cbf284bf47044` verified equal to `origin/main` after fetch.
  - [x] 11.2.3 Owner real-world acceptance checklist retained in section 12; status USER_ACCEPTANCE_PENDING until owner confirms.

## 11. Consolidated regression matrix (execute UCE-11, not per phase)

| Group | Required cases | Expected result |
|---|---|---|
| Parser | UTF-8, CRLF, tabs, plus-leading code, blank lines, quotes, multiline, malformed/truncated/oversize, invalid opcode | Exact bytes or structured rejection; zero mutation on invalid |
| Range | first/last/empty file, insert before/after, overlapping ranges, multi-file, stale reference, duplicate text | correct original coordinates and bytes; overlap/stale rejected |
| Snapshot | partial/truncated read, same path new version, ref collision, expired ref, restart, compact context | immutable F/H/Q, no unseen edit, targeted recovery |
| Isolation | other owner/project/worktree, symlink traversal, path escape, permission change, shared context | deny with no write |
| Reuse | large copy/move, compose, wrap, indent, swap, delete/rename file, metadata | exact expected file/tree, no extra output old code |
| Bulk | complete/partial Q, regex groups, exclusion rules, zero/multiple match, changed match set, timeouts | exact match preview, refuse drift/truncated or scope mismatch |
| Symbol | Go declaration/body, nested/overloaded names, invalid parse, supported semantic rename, unsupported language | exact scope; no fake semantic support |
| Native | package schema/targets, OPS dry-run, approval digest, backup, write failure/rollback, drift before execute | existing queue/history and truthful mutation state |
| Commands | profile/Nim test, invalid argv, new script same run, blocked commands, Stop | allowed native execution only, correct receipt/rejection |
| Provider | Responses + Chat, verified freeform, strict JSON, text fallback, streaming cancellation, unsupported mode | only complete valid call accepted; truthful paired result |
| Lifecycle | Legacy + Unified, 5 concurrent conversations, switch provider/effort, retry unlimited, cancellation, self-update, pending native queue | correct binding, no duplicate execution, continued eligible work |
| Revision | malformed before execution, no mutation fail, partial, UNKNOWN, stale/expanded targets, failed predecessor | targeted revise, approval preserved, no blind replay |
| Evidence | native PASS vs test FAIL, provider ACK unknown, TaskPlan step, compact result/full receipt | truthful state and acceptance evidence |
| Migration | old Python-only args, old dual-lane args, old ZIP, old conversations, manual CLI, settings downgrade | no lost history or old pending calls; UCE default no Python advertised |
| Metrics | paired fixtures all categories, no reasoning usage, retries, new-code heavy, cached input | correctly labeled measured/estimated metrics and KPI report |

Automated fake provider and synthetic workspace fixtures; no production credentials/source in tests. Use current repo commands verified UCE-00 (Go go test/build, Python self-tests, Node UI harness, etc.). Do not invent commands or pretend run. CI required by branch policy stays intact. User tests below are separate.

## 12. Definition of done — measurable and non-negotiable

**Source complete:** all 66 construction subtasks implemented and reviewed at committed SHA; no stub routing for either pipeline, no hidden use of generated Python, no outstanding correctness bug known. Full user-facing edit/collect/run/revision flow wired. Native capability and legacy compatibility maintained. No large testing required for this milestone.

**Technically complete (coder delivery target):** all required UCE-11.1 and UCE-11.2.1/.2 verified, mandatory regression/build and token benchmarks passed (or explicit owner-approved exception with evidence); no open critical/high correctness or security failures; same expected final diff on paired fixtures; native lifecycle evidence available. Default UCE enabled for supported providers, legacy explicitly opt-in/manual; no automatic Python fallback. Bulk search dedicated, local replacement by reference. Remote main SHA verified, updated HANDOFF and operational instructions. Supported languages/modes accurately advertised, unsupported semantics have range fallback. No real-user test required for coder delivery; user acceptance is next.

**User acceptance / overall DONE:** owner self-updates and confirms real use:
- Existing conversation resumes without reset; old pending Python patch can finish.
- New task performs reference edit, reuse, bulk replace, command/Nim profile and revision with visibly short output.
- Multi-file diff is correct; native queue/history/receipt, auto-continue and unlimited transport retry behave as expected; provider hot-switch applies next eligible request.
- Real usage token savings assessed from actual report (do not promise fixed percentage for every task); owner can restore legacy explicitly if needed.
- Owner reports no blocking regression or accepts documented limits. Only then mark overall DONE.

If production-like test access unavailable, report it as pending evidence (not fabricated PASS). If user finds failure after delivery, reopen exact affected item and fix; do not rerun every investigation from scratch.

## 13. Deliverables

1. One shared UCE parser/IR/compiler/reference/revision module and adapters, integrated in both pipelines.
2. Native data-only OPS support and updated native schema/diagnostic/rollback documentation.
3. Minimal tool schemas/AI Pack, provider capability negotiation, settings and legacy migration.
4. Native UI, command profiles, Nim gateway, structured feedback, metrics.
5. Focused regression fixtures and benchmark harness/results for final campaign; actual SHA and exit codes.
6. This single master plan maintained as living task plan + handoff + progress log. Additional concise user-facing usage docs only when useful, no redundant handoffs.

## 14. Operational continuation prompt (copy into new coding chat)

Read the latest main version of docs/taskdeck_ai_agent/22-ultra-compact-edit-protocol-master-plan.md. Continue from its exact next unchecked task. Implement code directly, commit/push main using authorized Git workflow and update the same HANDOFF each turn. Do not stop at analysis. Finish UCE-00..10 source before broad verification; during construction spend only about 2–3% of time on minimal essential unit-test authoring/runs, no repeated full suite or per-task verification gate. Then execute consolidated UCE-11 verification and benchmark, fix failures, deliver technically complete default UCE. Owner will run real-world acceptance after delivery. Preserve native COLLECT/PATCH, approval, scope, rollback, receipts, provider journal, retry, legacy and ongoing conversations. Never fabricate test/commit evidence. Continue until technical delivery or an actual blocker prevents all remaining independent work. At each turn record next exact task, code status, evidence and progress in this file.

## 15. Living progress, decisions and evidence

| Date | SHA / scope | Status / evidence | Next |
|---|---|---|---|
| 2026-11-30 | baseline bd49e995ad0dcd02dcc2a3cc231b457136c70b19 | Plan created after source inspection; no implementation or benchmark executed. | UCE-00.1.1 |

Construction test budget log: 0 time recorded; no implementation yet. Record approximate authoring/run effort vs construction effort each batch, cumulative ratio. Final campaign excluded from construction ratio.

Decision register: D01 native-only OPS compiler; D02 reference-first immutable handles; D03 no auto Python fallback, retain legacy manual/old queue; D04 bulk replacement only for broad edits, s local exact micro-edit; D05 code-first 2–3% construction testing, concentrated final verification, owner real-world acceptance; D06 proposal grammar/token targets are design choices awaiting implementation and measurement; D07 AST capabilities conditional by language, verified Go baseline plus supported semantic rename adapter, no universal parser promise.

Current blockers: none known for planning. Repository runtime not built/tested in this planning turn; implementation feasibility and actual savings to be verified. All tasks unchecked. Next exact step: UCE-00.1.1.


## 15b. Construction log (update each turn)

| Date | SHA / scope | Status / evidence | Next |
|---|---|---|---|
| 2026-11-30 | `ab6219bd4` — UCE contract, parser, immutable resolver, registry | Go `go build ./internal/agentchat/uce` PASS; no tests run during construction | UCE-03 compiler |
| 2026-11-30 | `b3dba9e5b` — UCE compiler, native `uce_write`/`uce_remove`, both pipelines, migration default, COLLECT F projection, UI rendering | Go `go build ./internal/server ./internal/agentchat/...` PASS; Python `py_compile python_patch_utils.py` PASS; JS `node --check` PASS | UCE-04..10 remaining source |
| 2026-11-30 | working tree — capabilities, revision, Go symbol handles, command profiles, native docs/version 6.21.0, UCE AI contract, plan status | Source complete pending final commit; focused tests deferred per owner instruction | UCE-11.1.1 |
| 2026-11-30 | `0730d0f8b` — parser/native validation fixes | `go test ./internal/agentchat/uce -v` PASS including native runner; native `uce_write`/`uce_remove` diagnose PASS, stale digest FAIL with no mutation | UCE-11 remaining gaps |
| 2026-11-30 | working tree — Q/H projection, P scope, compact feedback, benchmark harness | `go build ./internal/...` PASS; `go test ./internal/agentchat/...` PASS; focused UCE+server tests PASS; paired UCE payload benchmark PASS; `node --check` PASS; native provenance self-test PASS | Integrate with current main |
| 2026-11-30 | `891ab53f1` — integrated UCE delivery on current `main` | Pushed and verified `HEAD == origin/main == 891ab53f126b75cfb8038464589cbf284bf47044`; rebuilt and reran agentchat/focused server tests after integration | Owner real-world acceptance |
| 2026-11-30 | `f59703ecb33fa2587dc079a451e2a35531516551` — HANDOFF evidence only | Verified `HEAD == origin/main == f59703ecb33fa2587dc079a451e2a35531516551` after `git fetch origin main`; reran `go test ./internal/agentchat/uce -run TestUCEPayloadBenchmark -v` (5/5 PASS: 17/702, 21/790, 22/753, 27/699, 17/140 UCE/legacy bytes), `go test ./internal/agentchat/...`, focused server UCE/patch tests, `node --check` for both modified JS files, and focused UCE parser/compiler/native cases (all PASS). Isolated remote-workflow tests named in the full-suite timeout also PASS individually (12.343s). Re-ran key native self-tests: provenance v6.21.0 and existing-capability hardening v6.20.2 PASS; four legacy self-tests still fail from pre-existing layout/version expectations unrelated to UCE. Full server suite re-run still timed out at 600s in the unrelated remote-workflow group. | Owner real-world acceptance; no coder task remains |
| 2026-11-30 | `6f9349dd9` — P registry persistence, `rev` expansion, X command profile registry + `run` command-only queue | Pushed to `origin/main`; `go test ./internal/agentchat/uce -run 'TestRegistryProposalRoundtrip|TestRevisionDropsOperation|TestUCEPayloadBenchmark' -v` PASS; `go build ./internal/server` PASS; `go test ./internal/server -run TestUCECompactFeedbackShape -v` PASS | Owner real-world acceptance |
| 2026-11-30 | `053655ab7` — AI Pack root-doc packaging fix | **VERIFIED** `PYTHON_PATCH_TOOL_FEATURES_VI.md` / `implementing.md` copied into bundled `patchtool/` on release; `collectAIPackDocs` resolves root docs from runtime dir and workspace fallbacks (`tools/` and project root). Evidence: `go test ./internal/patchtool -run TestBuildAIPack -count=1` PASS including bundled-without-root-docs workspace fallback. | — |
| 2026-11-30 | `a126fdff2` — AI Pack / AI_TOOL_SYNC parity (post-UCE) | **CODED+VERIFIED (this turn)** Expand Go `BuildAIPack` to full Python `SYNC_DOCS` set; first-turn `ProviderTextContent` ships catalog + `taskdeck_ai_manifest` instructions; on-demand `ReadAIDoc` delivers `DATABASE_SELECT_ACTIVE_BUILDER.md`; COLLECT merges `agent_id` and honors `ai_context.request_full_sync`; ZIP observation inlines priority docs via `agentNativeAttachAIToolSync` with honest delivery states. Evidence: `go test ./internal/patchtool -run TestBuildAIPack -count=1` PASS; `go test ./internal/server -run 'TestPatchAIPack|TestParseAIManifest|TestAgentCollectRequestFullSync' -count=1` PASS including endpoint `ReadAIDoc` for database_select; `_patch_lib/self_test_ai_sync_v6_20_0.py` PASS. **USER_ACCEPTANCE_PENDING**: live provider payload capture, manifest auto-loop under compaction, owner full-sync UX. | Owner verify DATABASE_SELECT doc reaches model after manifest or COLLECT full sync |
| 2026-11-30 | `0632689d9` — independent audit UCE-AUDIT-02..10 on rebased `origin/main` | RebMerged OMP Lane B through `ad7fc5c58`; **02** admission compiles/validates exact native OPS or command manifest and re-verifies after lease; **03** P lifecycle syncs native PASS/FAIL/PARTIAL/UNKNOWN with predecessor, never replays pending; **04** compact feedback derives mutation/test/provider evidence from native result, never FAIL⇒NONE; **05** immutable P identity with scope/invocation/package binding; **07** X command profiles discovered on COLLECT, registered and advertised, routed via native Nim/command-only gateway; **09** UCE-only prompt path (`UCEModeInstructions`) removes legacy Python/manifest fragments; OMP cut/paste register guidance merged into UCE-only prompt; **10** raw provider call kept in History and normalized execution has its own digest. OMP post-state proof, strict H span/receipt checks and `agentRecoverUCEPins` preserved. Evidence: `HEAD == origin/main == 0632689d97cc089e6cb5f7780bd29be2cd00884c`; `go build ./internal/agentchat/... ./internal/server` PASS; `go test ./internal/agentchat/uce -count=1` PASS; `go test ./internal/server -run 'TestUCECompactFeedbackShape|TestAgentChatUCEKeepsAskUserTool|TestAgentCLP20HistoricalPackDoesNotGrantAuthority|TestAgentRunPatchFeedbackAckExactInput|TestAgentChatMessagesPreviousResponseContextAndPersistence' -count=1` PASS; all UCE-named server tests PASS. Benchmark reports bytes/tokenizer estimate only; provider usage KPI remains USER_ACCEPTANCE_PENDING. | Owner real-world acceptance |

Construction test budget log: ~1.5% of construction effort (syntax/build checks only); no full suite or benchmark during construction. Final UCE-11 campaign excluded from this ratio.

Decisions added: D08 canonical journal name `taskdeck_submit_patch` is retained for lifecycle compatibility while raw provider name is recorded as `uce_native_call`; D09 data-only OPS `uce_write`/`uce_remove` with exact SHA guards replace generated Python; D10 migration default `uce` with explicit `TASKDECK_EDIT_MODE=legacy|off` override; D11 native data-only OPS run on the installed 6.20.2 runtime; the earlier 6.21.0 version bump was reverted to preserve the native self-test baseline; D12 unsupported capability-gated transforms are advertised only as fail-closed `UCE_UNSUPPORTED` with line/range fallback; D13 provider hot-switch/Run/legacy context reuses the same owner/session/workspace-bound snapshot instead of introducing run/provider scope splits.

Historical blockers (superseded in part by the source release evidence below): the full `internal/server` Go suite timed out after 600s in the unrelated remote-workflow group; the named parallel-join and GUI-preflight tests PASS in isolation, so this is an aggregate-suite timing/environment issue rather than a UCE regression, and it remains an external CI gate to investigate if required. The bundled 6.20.2 native self-tests include pre-existing layout/version expectations unrelated to UCE; the v6.21.0 provenance test, 6.20.2 hardening test and focused UCE OPS checks pass. No real-provider credentials were available, so provider-light scenarios are covered by deterministic payload/schema fixtures and documented as owner acceptance. Next exact step: none for coder; owner real-world acceptance is the remaining gate before DONE.


### Consolidated FINAL-01–05 closure checkpoint (2026-12-02)
Baseline `832ab4092e6541f54536b85e75fe5ce1de5e5c27`; shared queue is HANDOFF 24 §18. Correct stale static attachment assertion (copy-on-switch/async-target/ACK checks), use recursive DOM text for badge/span-rendered live status in FakeElement, restore pending-send banner when starting from a prior failed/cancelled turn without new terminal evidence. Existing draft switching, admission and exact ACK tests retained. Raw unsent browser attachments remain memory-only by existing privacy boundary; admitted attachments are durable conversation evidence. No new browser storage of private source text. CI 46807478436 (job 143209026909) passed AgentChat packages and prior focused server gate; failed at old UI assertion, bootstrap job 143209027346 and DB focused job 143209026827 failed at stale textContent assertion. MariaDB job 143209027082 PASS. Existing OMP paired fixture run 46591559588 PASS reused. All 29 pinned source blob SHAs and MIT root match upstream; 10 primary local paths rechecked, 19 reference-only dispositions recorded. Add matched three-action exact-source report wire corpus in both APIs at 1/24 replay pairs, existing 23-path/5-action and executable 3-edit/13-guard corpus retained. Final integrated existing core workflow adds tokenizer corpus, build, AI Pack and SHA256SUMS gates; no provider contact. No pass claims for unexecuted new tests. FINAL-01/02/03/04/05 remain open until corresponding evidence is inspected; LIVE-01/02 excluded from technical workload. No architecture expansion, no upstream pin advancement, no aggressive token dialect. Final provider multi-action/constrained edit smoke and remaining provenance/packaging/CI disposition still pending.


### FINAL-01–05 integrated closure evidence — 2026-12-02
- Verified functional baseline `85d9c0bcafab560b2b00ee7c815b7459e4fecce2`, core [46808931838](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46808931838) job 143213922801: coverage metadata, focused native lifecycle/plan admission, AgentChat/Run race packages, all TestAgent server tests, focused race/vet, JS bootstrap and other UI tests, tokenizer corpus, native COLLECT preflight PASS. Job 143213923160 failed-queue, cache A/B, live selection and bootstrap PASS. DB run 46808931801 focused 143213922815 and disposable MariaDB 143213923098 PASS. FINAL-01 and FINAL-02 functional regression gates verified on this exact snapshot, including canonical denial manual/auto, archived ACK and restart, existing repeated receipt and saved-register coverage. Full repository go test ./... not claimed; no live provider contacted.
- Final build/AI Pack step failed only at incorrect SHA256SUMS working directory (portable manifest paths start tools/, source tree is flat); build, AI Pack and Bash syntax preceding it succeeded. Fix source-layout check without weakening native manifest: verify every present source hash and index, only existing release-only HUONG_DAN_PYTHON_PATCH_TOOL.html may be absent, no automatic refresh. Current candidate `cf682de991bd978b9e0c4be82fd3693a1c530374` has revision-stamped binary/checksum gate, preserved MIT notice shipped on installer/self-update/Docker, Docker root AI Pack docs, and isolated opt-in paired benchmark covering single/three-file collection and three edits/thirteen guards. Legacy model Python is never executed; exact constrained plan is compared then deterministic fixture writer runs, UCE resolver/compiler and all 16 exact native preflight rows verified. Local positive/negative fixture test added. Current core [46810337575](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46810337575) and self-update [46810337667](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46810337667) pending final conclusions. Reuse prior successful steps; do not dispatch additional manual CI.
- FINAL-03: `upstream/oh-my-pi/PORT_MAP.md` records all 286 tracked upstream blobs by mapped or explicit reference-only scope, 29 exact mapped source blobs, 10 local targets/companions and license/dependency exclusions. Existing paired run 46591559588 reused; no Rust runtime or new port. Reviewed frontier now at existing research pin; integrated frontier remains pending release gate.
- FINAL-04 local tokenizer evidence (o200k_base/tiktoken 0.12.0, job 143213922801): owner five-action/23-path arguments 518→377 (27.2%), multi-action args 38→25 (34.2%), executable edit 839→74 (91.2%), tool schema 1568→199 (87.3%), known path 16→3 (81.2%), partial 116→48 (58.6%), PASS 112→38 (66.1%), repair 49→41 (16.3%). Responses multi-action 1 pair 3688→761 (79.4%), 24 pairs 7966→3498 (56.1%); Chat 3710→758 (79.6%), 7988→3495 (56.2%). Counts model-visible fixture text, not billed tokens or provider framing. Reuse existing 23-path corpus and executable legacy edit fixture; new opt-in multi-action read uses actual isolated bytes, edit validates exact intent/guard/target bytes. No further dialect change: inline pack 402→377, numeric 377→375 (0.5%), unnegotiated freeform 377→370 (1.9%). Proposed KPI exceptions (owner approval pending, not falsely achieved): COLLECT 60% target vs 27.2%, known path 90% vs 81.2%, partial 60% vs 58.6%. Retain exact paths, regex, operands, evidence and repair meaning rather than force compact opcodes or drop data. Real model output, cache usage and billed tokens remain LIVE-01/02 only.
- Attachment boundary: existing unsent draft content is tab-process memory only; switch, refusal and exact durable ACK behavior verified by bootstrap; admitted attachment content is durable. Unsent browser refresh persistence not implemented (no new private content storage silently introduced). Do not claim unsent reload survives; decide whether a bounded owner-isolated draft persistence fix is required before closing full UI acceptance.
- FINAL-05: final release SHA is a candidate, not released/green until checksum, build and self-update gates finish. Prior H22 full-server timeout and historical native standalone layout tests not silently waived; source-layout checks do not claim missing portable HTML present. Update shared checklist only with evidence. LIVE-01/02 excluded from technical workload, no actual provider/owner tests performed.


### FINAL closure checkpoint — 2026-12-02 (reuse verified evidence)
- Exact release/build baseline `cf682de991bd978b9e0c4be82fd3693a1c530374`: AgentChat core [46810337575](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46810337575) jobs 143218663152 and 143218663606 both SUCCESS, including integrated Go race/lifecycle/server, UI bootstrap, native Python preflight, local tokenizer/executable edit corpus, new constrained edit guard fixture, build/AI Pack/source integrity, failed queue/cache report, provider selection and Darwin cross-compile. Self-update [46810337667](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46810337667), jobs 143218663373 (Go 1.23) and 143218663890 (Go 1.20) both SUCCESS including installer source, archive/Git runtime-root file transport, daemon and browser checks, macOS test cross-compile and native binary build. Linux CI revision-stamped binary SHA256 d8547091ffbab3e35ad92b3f6809206b19652b710517a514d014c5925022917c. 129 source hashes PASS; one documented portable release-only HTML absent from repository. No claim that full standalone portable release was built, or all repository tests/platforms executed. DB permissions 46808931801 previously PASS on baseline 85d9c0bc; subsequent concurrent DB/UI work is not attributed to this handoff.
- FINAL-03: exact pinned scope/mapping/notice disposition in PORT_MAP.md, paired fixture run 46591559588 and baseline integrated source gates sufficient for selected Go adaptation, not a claim of Rust parity. Advance last_integrated_commit to the unchanged research pin only, with ledger evidence; optional Rust oracle and non-selected algorithms remain excluded. No newer upstream pin. OMP-10.2.3 and 11.1.1–3/11.2.1 close for local scope; 11.2.2 awaits final shared checkpoint. 07.1.1/09.1.3/11.2.3 owner actual evidence excluded from technical denominator, not falsely checked. Historical total 68/72, local technical 68/69; this is not aggregate cross-handoff progress.
- FINAL-04: local benchmark construction/validation complete. Existing exact tokenizer counts from job 143213922801 plus expanded opt-in fixture and local positive/negative guard regression validated by 46810337575. Keep three measured target shortfalls as explicit proposed exceptions (COLLECT 27.2% vs 60%, known-path 81.2% vs 90%, partial 58.6% vs 60%); no claim owner accepted them. No material safe improvement established for numeric/freeform dialect. Provider-billed usage, latency, repairs and cache hit remain LIVE. No provider request made. Constrained benchmark does not execute model-generated Python or contact real workspace.
- FINAL-01 remaining concrete requirement (draft on reload): commits 79b22825 and `f6ccd567cc8cab9901d802177862b86c3288f3ba` add per-tab sessionStorage (not localStorage), exact server-returned owner/workspace/project/conversation scope, 512 KiB serialized per-record bound, existing 4-file/32 KiB each/64 KiB total attachment normalization, and explicit memory-only warning if storage fails. Save prompt, staged attachment bytes and pending Send identity before HTTP; restore on authorized GET, reconcile only exact request ID (not text), reuse ID on explicit identical retry; no automatic egress or permission restoration. Clear exact ACK/delete; preserve other drafts. Unselected attachments without a conversation scope and old snapshots without full identity remain memory-only. Storage is local plaintext within browser tab/origin, not encrypted or an authentication boundary; private drafts can survive refresh/tab restoration according to browser behavior. New fixture isolated from other async bootstrap fixtures; CI pending at this new source. Do not mark FINAL-01 fully verified until that targeted gate passes.
- FINAL-05 remains open pending latest draft/UI regression and shared release checkpoint. Reuse prior verified build/token/lifecycle/package evidence, only rerun affected checks when possible; automatic workflows may trigger from shared source changes. No further implementation beyond concrete failures. LIVE-01/02 excluded from technical progress. Next chat: inspect newest core/bootstrap + concurrent changed files, fix any concrete regression, reconcile H22–24/cache dashboards, choose exact verified release SHA and close FINAL-01–05; stop development. Do not start live provider or user testing.


### FINAL-01/05 — repeated-reload regression correction (2026-12-02)
- At `f6ccd567cc8cab9901d802177862b86c3288f3ba`, core 46812058802 jobs 143224479368/143224479711 and DB focused 46812058821 job 143224479671 failed on the same new bootstrap fixture (second reload, request ID undefined at line 2624). Root cause is production JavaScript, not an obsolete assertion: block-local `p` used outside the `if(d.pending)` block, swallowed by restore catch after partial state restoration. First reload of empty composer short-circuited the bad operand; subsequent reload with recovered text exposed it. Fix at `77c02db36028afcddddce1514e3c7a8222777516`: compare `d.pending.restoredDraft` inside the validated pending branch, preserve exact request fingerprint/id; add explicit serialized-field assertion and verify an independently edited draft does not inherit the previous key or get deleted by its late ACK. Existing fixture continues to require exact ACK, no egress, owner/project isolation and storage removal. No new storage architecture/permissions.
- Earlier run 46811843387: failed-queue job 143223751085 SUCCESS; core 143223751511 failed TestAgentAskUserWaitsForOwnerAndContinuesExactCall (409 feedback missing/too large). Concurrent Database Permissions lane changed Ask User feedback limit in main after that snapshot; retain it, do not claim its regression verified on the new snapshot until CI. MariaDB job 143224479299 SUCCESS. Concurrent notification/tab-status updates also retained. New automatic gates: core [46812895386](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46812895386) and DB [46812895456](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46812895456) were running when inspected. No manual rerun dispatched.
- FINAL-02/03/04 stay local verified with existing cf682de9 core/self-update/benchmark and OMP evidence; do not repeat old suite just for documentation. FINAL-01/05 remain OPEN pending current draft/UI gate and release reconciliation. Technical checklist 3/5 gates closed (not a weighted source estimate); OMP 68/69 local items. LIVE-01/02 excluded; no provider calls. After affected CI passes, record exact tested source SHA, checksum/package evidence and concurrent-diff scope, sync H22–24/cache, close FINAL-01/05 and stop. KPI exceptions remain proposed, not owner-approved. No claim of final green CI or completed delivery yet.

### FINAL-01–05 — source release closure (2026-12-02)

**SOURCE_READY / EXTERNAL_VERIFICATION_PENDING. Shared local technical closure: 5/5 on the named release. Stop construction.** Canonical tested source release `77c02db36028afcddddce1514e3c7a8222777516`. Checkpoint 9df6836c differs only in the four handoff documents. Concurrent CLP incident fix `4f95b7bcfbd4e686f763292d14427a92402f4913` subsequently changed archive/recovery/UI source on main; preserve it, do not attribute the earlier CI to it. Its separate core run [46813781389](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46813781389) was in progress when inspected; DB run 46813781370 SUCCESS. This closure changes documentation only. Use existing TaskDeck self-update or checkout/install workflow, verify installed revision; the latest main may contain later independent changes. This is a source release checkpoint, not a new GitHub tag, published portable archive or installed-host acceptance.

- FINAL-01: core [46812895386](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46812895386) completed SUCCESS; jobs 143227294339 and 143227294690 SUCCESS, including repeated-reload bootstrap, exact pending request ID/fingerprint, edit isolation, late ACK, no auto egress, lifecycle/plan/AgentChat/Agent server/race/vet, notification/tab fixtures and failed-queue/cache report. Database [46812895456](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46812895456) completed SUCCESS; focused 143227295094 and disposable MariaDB 143227294593 SUCCESS. Prior draft regression closed; concurrent DB/notification changes retained.
- FINAL-02/03/04: reuse 85d9c0bc, cf682de9, paired OMP 46591559588 and local tokenizer/guard evidence; current core also passes lifecycle, tokenizer corpus and canonical native COLLECT preflight. Unchanged pinned OMP frontier; no new upstream port, numeric dialect or unsafe delta. Opt-in provider benchmark covers single/three-file collection and constrained three-edit/thirteen-guard fixtures, not production files.
- FINAL-05: exact revision-stamped Linux build SHA256 `608343098547b1532772b2f47266f4739035ab713f2b903daf76ce5906159ef8` (job 143227294339 log); AI Pack priority UTF-8/docs including DATABASE_SELECT_ACTIVE_BUILDER.md, native source manifest/index, 129 source hashes, MIT notice and shell syntax PASS; macOS arm64/amd64 agent-state cross-compilation PASS. Reuse self-update [46810337667](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46810337667) Go 1.20/1.23 jobs 143218663890/143218663373 SUCCESS at cf682de9: no paths in its workflow trigger scope changed between cf682de9 and 77c02db3. Existing manual native/legacy identity, installed schema/help and read-only DB SELECT vs scoped write approval remain separate. No manual CI dispatch or repeated suite.
- Evidence boundary: H22 historical 600s full-server timeout is superseded for historical full-server coverage by H24 recorded PASS at 6d756756c (661.944s, 15m limit); current CI verifies Agent-focused selectors, not full-server/all-repository rerun. Four historical standalone native layout/version self-test failures have not been independently rerun or proven resolved; not represented as PASS. Source integrity explicitly excludes absent release-only tools/HUONG_DAN_PYTHON_PATCH_TOOL.html; no complete portable ZIP/HTML artifact verification claimed. These are retained release-format/full-suite evidence limits, not newly demonstrated regressions in the supported main/self-update source path.
- LIVE-01/02 remain owner/external evidence only, excluded from local closure. Actual provider cache hit, billed tokens, latency, repair rate and real-workflow acceptance NOT_RUN. Proposed KPI exceptions unapproved: COLLECT args 27.2% vs 60%, known path 81.2% vs 90%, partial 58.6% vs 60%. Local edit 91.2%, schema 87.3%, multi-action result 79.4% cold / 56.1% long replay (Responses) are fixture tokenizer counts, not billed usage. No overall DONE or owner-approved thresholds. See H24 §17.5 and PROMPT_CACHE_AFFINITY.md for opt-in procedures. No live provider request or owner test made.

**Next / transfer prompt:** Read H24 §18 source release closure at latest main. FINAL-01–05 local closed at 77c02db3; do not repeat tests or expand scope. Only reopen for a concrete regression or explicit owner request; LIVE-01/02 are separate owner evidence.

### Post-closure concurrent recovery CI evidence (2026-12-02)
- Concurrent source checkpoint `4f95b7bcfbd4e686f763292d14427a92402f4913` now has core [46813781389](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46813781389) SUCCESS (143230239204, 143230239617), DB [46813781370](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46813781370) SUCCESS (143230238784, 143230239043), and Remote Portal 46813781351 SUCCESS. Latest source also passes integrated AgentChat lifecycle/recovery, UI, UCP fixture tokenizer, native preflight, AI Pack, source manifest and macOS cross-compilation. Exact revision-stamped Linux binary SHA256 `24e61e5a5501ae9986022124d7175117a1b3202688c690961d644570dab72487`; 129 source hashes PASS with the same documented portable HTML exclusion. Remote Agent Go [46813781493](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46813781493): IN_PROGRESS at inspection, separate from shared FINAL gates. The actual HP64 incident recovery remains owner-host evidence, not demonstrated by CI.
- Shared FINAL-01–05 remain closed 5/5 at original source release 77c02db3; 4f95b7bc is the newer AgentChat/DB-verified source checkpoint, not a claim that every workflow/platform passed. No additional test dispatch, runtime modifications, new release tag, provider request or expanded scope. Preserve existing KPI/portable/full-suite evidence limits and LIVE exclusions. Stop; only reopen for a concrete regression or explicit new owner request.

- Final concurrent CI receipt: Remote Agent Go run [46813781493](https://github.com/hacrot3000/PatchAndCollectionToolForAI/actions/runs/46813781493), job 143230323128, completed SUCCESS at source `4f95b7bc`. All four triggered workflows at that SHA (Core, DB, Remote Portal, Remote Agent Go) now SUCCESS. No new code/test dispatch. Shared FINAL-01–05 remain closed; owner-host recovery, LIVE metrics, KPI approval and documented portable/full-suite evidence limits remain separate. No remaining local closure task; stop.
