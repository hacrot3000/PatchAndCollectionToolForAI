# TaskDeck Multi Workspace — Coder AI Execution Handbook (small context)

**Đọc trước:** Đây là file vận hành cho coder AI context nhỏ chạy trong **TaskDeck local**, không phải Master Plan thứ hai. Canonical requirements: [MULTI_WORKSPACE_MASTER_PLAN.md](MULTI_WORKSPACE_MASTER_PLAN.md) (baseline `7f37ce6dbb9df57771cc7f40a0391e14baa167d0`, blob `4987a5da3d706c70319bac711cb56985bf605048`). Giữ nguyên 41 parent IDs / 276 subtasks / 37 acceptance cases. File này chia việc thành card nhỏ, lưu trạng thái có thể đọc bằng native COLLECT theo range/symbol/search. Không cần đưa toàn bộ file vào context.  
**Scope:** source development on main; local TaskDeck là công cụ thực hiện, **không phải instance để tự nâng cấp trong lúc coder đang chạy**.  
**Initial status:** PLANNED. Không có code/test mới được thực hiện bởi việc tạo tài liệu này.

## 0. CHECKPOINT — chỉ đọc vùng này khi bắt đầu chat mới

```text
HANDBOOK_VERSION=1
MASTER_BASE=7f37ce6dbb9df57771cc7f40a0391e14baa167d0
CURRENT_BATCH=B00
CURRENT_CARD=AUD-01
CURRENT_STAGE=NOT_STARTED
LAST_SOURCE_COMMIT=NONE
LAST_RECEIPT=NONE
LAST_VERIFICATION=NOT_RUN
NEXT_CARD=AUD-01
OPEN_BLOCKER=NONE
LOCAL_COMMIT_PENDING=NO
PARENT_DONE=0/41
SOURCE_READY=0/276
VERIFIED_SUBTASKS=0/276
AUDIT_DONE=0/27
VERIFICATION_PASS=0/37
OWNER_LIVE_ACCEPTANCE=PENDING
```

**Quy tắc checkpoint:** cập nhật đúng đoạn trên sau mỗi card hoặc trước khi phải dừng. Chỉ một coder được sửa checkpoint/ledger này tại một thời điểm. Nếu nhiều coder, owner cấp từng card độc lập và chỉ một coordinator cập nhật file; không tự chọn cùng card. Không ghi lại cả file 2.000+ dòng bằng PATCH. Dùng UCE Search & Replace phạm vi nhỏ có evidence hiện tại. Không có thông tin receipt? ghi NONE/UNKNOWN trung thực, không tự tạo ID.

## 1. Cách giao việc cho model nhỏ

### 1.1 Một vòng làm việc

1. COLLECT Git status/current branch/HEAD, đọc checkpoint §0 và phần hướng dẫn §1–3 (lần đầu). Nếu local main có thay đổi của người khác, không reset/checkout/stash/pull một cách mù quáng. Ghi nhận trạng thái. Không mặc định có GitHub connector.
2. Tìm **đúng heading** của CURRENT_CARD bằng native COLLECT search, đọc range card đó và header nhóm nếu cần. Chỉ đọc contract Master Plan liên quan bằng range hoặc heading. Không đọc toàn bộ Master Plan/handbook mỗi turn.
3. Kiểm tra prerequisites theo §4. Nếu chưa có interface hoặc bằng chứng, ghi BLOCKED_DEPENDENCY và làm prerequisite nhỏ nhất. Không tự phát minh adapter hoặc thay đổi kiến trúc để lách dependency.
4. COLLECT hiện trạng đúng function/struct/call sites. Bắt đầu 1–3 file, khoảng 80–180 dòng/file hoặc symbol; mở rộng khi cần đủ evidence. Đây là hướng dẫn kích thước **mỗi lượt thu thập**, không phải hard token cap hay lý do compact context. Không lặp COLLECT cùng đoạn đã có nếu ref/digest còn hợp lệ.
5. Chỉ thực hiện 1 card. Nếu card nhiều call sites, chia .a/.b/... trong checkpoint, ghi file/function đã xử lý và còn lại. Không mở rộng sang feature không thuộc card; không bỏ check bảo mật để làm nhanh.
6. Dùng UCE compact edit (Search & Replace theo ref/range đã collect). Dùng native COLLECT để đọc lại diff/file thay đổi. Không tạo Python PATCH thay thế, không verbose JSON hoặc bịa tool. Kiểm tra installed capability/AI Manifest một lần khi thật sự thiếu cú pháp.
7. Thêm focused regression nhỏ cho hành vi mới, đặc biệt negative scope/unknown/stale cases. Chạy đúng command đã được owner cho phép và runtime hỗ trợ; không tự cấp quyền. Nếu test cần dependency/network/Docker/secret hoặc chưa được phép: ghi NOT_RUN và lý do, không tuyên bố PASS.
8. Soát diff chỉ gồm card hiện tại; cập nhật trạng thái card, bằng chứng và checkpoint. Commit coherent source + test + handoff trên main qua **lane Git/command thực sự hỗ trợ và đã được cấp quyền**. Nếu local TaskDeck chỉ hỗ trợ Git read/switch, không gửi `git commit` bằng lane read-only; yêu cầu owner thực hiện hoặc cấp quyền đúng một lần. Không dùng Python/unsupported tool để né quyền. Không tự push force. Nếu chưa commit được, ghi LOCAL_COMMIT_PENDING và exact files/diff; không ghi commit giả.
9. Nếu còn card dependency-ready, Auto Continue tiếp tục card kế tiếp. Nếu thật sự chạm context limit: lưu checkpoint đã xác minh, tiếp tục qua chat mới bằng prompt §1.4. Không ép compact do estimate/cache miss hoặc chỉ để đổi task.
10. Khi tất cả source ready, chạy final verification theo B15 nếu owner cho phép. Nếu cần host/live provider/production review, ghi LIVE_PENDING rõ. Không báo DONE toàn bộ chỉ vì hết context hoặc test source được viết.

### 1.2 Tool policy cho chính TaskDeck local

| Nhu cầu | Cách thực hiện |
|---|---|
| Đọc file, symbol, range, search, Git status/diff | Native COLLECT chuyên dụng trước; dùng exact ref hiện có; không lặp cùng evidence |
| Chỉnh code hoặc MD | UCE Search & Replace, giới hạn file/hunk; sau rejection đọc reason và sửa cú pháp/targeted ref |
| Build/test command | Native COLLECT command execution theo installed schema và live consent; không dùng `git` direct executable trong read-only command lane |
| Git commit/push | Dùng Git capability được cài và phép owner; nếu không có, giữ diff và xin thao tác cụ thể; không bịa verb |
| AI Manifest | Chỉ đọc topic cần thiết khi chưa biết grammar; không gọi lại liên tục |
| UNKNOWN | Dừng side effect của operation đó, xác minh canonical native receipt; không retry/replay chỉ vì chưa thấy kết quả |
| Rejection | Nếu proven no-execution, sửa đúng lỗi trong repair policy; không đổi call ID rồi gửi y nguyên |
| Database, SSH, Docker, deploy | Không thuộc quyền tự động chỉ vì đang làm code; chỉ fixture disposable và quyền rõ ràng |
| Source TaskDeck đang chạy | Sửa checkout source được giao, không thay binary/config/identity/queue đang phục vụ chính conversation |

Không tự restart/update chính TaskDeck, broker hoặc container đang chạy coder; không tự chạy installer/self-update/migration thật. Build/test artifact trong thư mục test riêng, không overwrite installed executable. Nếu runtime cũ không hỗ trợ UCE/command cần thiết, báo exact missing capability và tiếp tục phần đọc/thiết kế được phép. Không thay đổi quyền của chính mình bằng code/test chạy trên daemon thật.

### 1.3 Trạng thái card (không suy diễn)

| State | Khi nào dùng |
|---|---|
| NOT_STARTED | Chưa đọc/triển khai |
| IN_PROGRESS | Đã có scope/anchors, còn code hoặc review |
| SOURCE_READY | Code + relevant regression source đã có, diff đọc lại; commit thật hoặc local commit pending ghi rõ |
| VERIFIED | Focused test/acceptance relevant đã chạy PASS trên đúng source, có evidence; không thay thế final release gate |
| BLOCKED_DEPENDENCY | Chưa có contract hoặc prerequisite; ghi ID và phần còn thiếu |
| BLOCKED_OWNER | Thiếu quyền/thông tin thực sự cần owner; ghi một câu hỏi cụ thể và phần vẫn có thể làm |
| UNKNOWN | Có side effect hoặc commit/receipt chưa xác định; giữ fence và đối chiếu exact identity |
| LIVE_PENDING | Source/test phù hợp nhưng cần Docker/actual script/provider/owner gate chưa chạy |
| DONE | Parent acceptance theo Master Plan đã chứng minh đủ; subtask code/verify status không tự biến thành parent DONE |

Một test không chạy không phải blocker của toàn chương trình nếu còn source task khả thi; ghi NOT_RUN và tiếp tục. Cấm sử dụng từ "bị chặn" trong báo cáo cục bộ để tự kết thúc toàn task. Không tự đánh dấu công việc chưa kiểm thử là VERIFIED. Nếu source hiện có đã đáp ứng card, ghi exact file/function/commit và test evidence, không viết lại.

### 1.4 Prompt khởi động / đổi chat

```text
Tiếp tục docs/taskdeck_ai_agent/MULTI_WORKSPACE_CODER_EXECUTION.md trong TaskDeck local.
COLLECT checkpoint §0 và Git status/HEAD. Chỉ đọc CURRENT_CARD + header nhóm, contract Master Plan liên quan và source symbols cần thiết. Làm đúng một card, dùng native COLLECT + UCE Search & Replace. Không Python PATCH, không tự cấp quyền, không restart TaskDeck đang chạy.
Đọc lại diff, thêm focused regression, cập nhật card/checkpoint, commit main bằng lane đã được phép nếu khả thi. Chỉ compact khi gặp hard limit thực sự. Tiếp tục card dependency-ready; ghi rõ NOT_RUN/UNKNOWN/BLOCKED nếu có, không giả PASS.
```

### 1.5 Mẫu kết quả ngắn sau mỗi card

```text
CARD=WS-xx.yy | STATE=SOURCE_READY
BASE=<actual HEAD> | COMMIT=<actual sha or LOCAL_PENDING>
CHANGED=<file:function, ...>
EVIDENCE=<native COLLECT/PATCH/receipt IDs actually observed>
CHECK=<exact command + PASS/FAIL/NOT_RUN>
OPEN=<one residual risk or NONE>
NEXT=<next card ID>
```

Chỉ cần 6–8 dòng, không paste full code hoặc full log vào báo cáo. Ghi checkpoint trong repo trước khi mở chat khác. Chỉ dùng marker dừng [CHATQUEUE:DONE] nếu chính owner/queue đã quy định marker và toàn bộ code scope thực sự hoàn tất; không dùng cho card lẻ, blocker cục bộ hay yêu cầu owner nghiệm thu chưa xong.

## 2. Invariants — cấm vi phạm dù context nhỏ

- 1 project server; independent repo per owner, persistent workspace/branch, executor per active workspace namespace. Không dùng shared writable checkout cho nhiều users.
- Actor từ authenticated principal; project/owner/workspace/operation immutable binding; UI không đổi source của process/conversation đang chạy.
- Tách control plane (identity/TLS/provider secrets/registry/receipts) khỏi workload. Không fallback daemon, host Docker socket, arbitrary host mount, uncontrolled UID/image/path.
- Không thay global s.Workspace theo request; mọi lane resolve backend; missing/foreign/stale/unavailable → fail closed.
- Source generation khi lineage/rebind đổi, ordinary file/commit giữ scope nếu evidence còn đúng; không xóa lịch sử/cache.
- Preserve dirty/untracked/unpushed, Git locks, explicit review, unknown fences. Không tự stash/reset/clean/force/merge/deploy.
- Native exact receipt/attempt, UCE/UCC/UCR/Manifest/History isolation; no replay UNKNOWN; manual/Agent authority riêng.
- Preserve current AF/AC/CMD/CLP and MU live auth, exact command & database rights, independent grants; no permissions inherited on share/rebind.
- Full history/accepted window first; compact chỉ actual hard limit; không compact vì context estimate, cache hit, HEAD hoặc UI switch.
- Giữ supported tasks.json, shell/process, variables, DAG, schedule, remote, secrets and resource policy; no unapproved script rewrite.
- Multi-source mode default OFF; untrusted production gate locked until all mandatory acceptance plus owner sign-off. Code ready ≠ CI PASS ≠ live accepted.
- Không sửa cùng lúc source/control plane đang chạy coder; không ghi plaintext key/secret vào file/checkpoint.

## 3. Đọc nguồn đúng phần, không nạp tất cả

| Khi cần | Chỉ đọc |
|---|---|
| Architecture/schema | Master Plan §3–4, §15 mục liên quan |
| Core task | Master Plan §5 + đúng WS-xx subtask/DoD ở §14 |
| Tasks | §6 + đúng WS-Txx card; §15.3–15.4 task contract |
| AI | §7 + đúng WS-AIxx card; §15 receipt/binding |
| UI | §8/17 chỉ row page liên quan |
| Runtime route | §16 đúng lane; source symbol/function |
| Test | §10/18 đúng case; existing test fixture |
| Migration | §9 + WS-11/AI13; không đọc secret |
| Existing security | MULTI_USER_ISOLATION_HANDOFF.md phần MU liên quan, đọc tail mới trước |
| Existing AF/AC/CMD | 21-autonomous-lifecycle-recovery-handoff.md phần tương ứng |
| Compact/cache | PROMPT_CACHE_AFFINITY.md, H22/H24 hoặc _patch_lib/docs/UCE_AI_CONTRACT.md đúng topic; installed manifest nếu cần |

Baseline master dùng đường dẫn Go tương đối dưới `vscode_tasks_menu_go/`. File anchors là nơi bắt đầu, không đảm bảo tên còn đúng ở HEAD local. Nếu không tồn tại, dùng search symbol hoặc find filename một lần, ghi anchor thực tế. Root AGENTS.md chưa có tại baseline đã khảo sát; nếu checkout local có hướng dẫn repository/project khác thì đọc và tuân thủ. Không yêu cầu model đọc toàn bộ 1.402 dòng trước mỗi card.

## 4. Dispatch sequence — đọc chỉ batch hiện tại

Đây là thứ tự phân phối work card, không phải quyền thực thi. B00/SET-01 chốt contracts và resolve actual call sites; subtask phụ thuộc phần chưa ready được ghi BLOCKED_DEPENDENCY và quay lại đúng prerequisite. Những test chỉ khả thi ở cuối được giữ LIVE_PENDING/NOT_RUN, không chặn các source cards khác. Các parent umbrella WS-05/WS-13 không tạo implementation trùng. Các test card VER độc lập, chạy đúng một lần trên revision phù hợp và reuse evidence giữa parent cards.

| Batch | Work | Card IDs in order | Gate / notes |
|---|---|---|---|
| B00 | Inventory only | AUD-01–AUD-27; then SET-01 | No runtime change. Audit one lane per card. |
| B01 | Identity + resolver | WS-01.01–08 | Schema, durable store and resolver contracts. Real read/exec use in B06/B07; WS-01 parent stays pending until that evidence. |
| B02 | Git repository/worktree | WS-02.01–08; WS-03.01–08 | Provisioner interfaces and disposable Git fixtures; production mount verification waits B04. |
| B03 | Leases and transitions | WS-07.01–08 | Shared lock and transition primitives. Wire all actual lanes in later batches; integrated races wait final. |
| B04 | Executor boundary | WS-10.01–05; WS-10.07–09 | Host-managed executor and broker only; no production enable. WS-10.06 route migration and WS-10.10 Docker acceptance deferred. |
| B05 | Native storage foundation | WS-06.01–06; WS-06.08 | Scope storage + ledger adapters; migration WS-06.07 deferred B14. Do not alter protocol. |
| B06 | Non-AI routing | WS-04.01–07 | Files, Git, terminal, SSH/LSP, remote. Task delegation WS-04.08 after B07/B08. No local fallback in shared mode. |
| B07 | Tasks compilation and launch | WS-T01.01–06; WS-T02.01–06; WS-T03.01–06; WS-T04.01–06; WS-T05.01–06 | Use validated resolver/lease and executor; release gate stays OFF. |
| B08 | UI, schedule, remote | WS-T06.01–06; WS-T07.01–06; WS-T08.01–06; WS-08.01–08; WS-04.08 | AI UI hook in WS-08.05 may use read-only disabled integration until B13. No claim complete until wired. |
| B09 | Integration/build/resource/secret | WS-09.01–08; WS-T10.01–06; WS-T11.01–06; WS-T12.01–06 | Freeze resource/secret contract before actual sensitive dispatch; real owner script checks deferred when unavailable. |
| B10 | AI binding foundation | WS-05.01–02; WS-AI01.01–06; WS-AI02.01–06 | WS-05 umbrella contracts; avoid duplicating code. Existing AI remains legacy or explicitly gated. |
| B11 | Native AI scope | WS-AI03.01–07; WS-AI04.01–06; WS-AI12.01–06; WS-05.04 | No mutation under ambiguous scope; historical receipt integrity. |
| B12 | AI transition/context/recovery | WS-AI05.01–07; WS-AI06.01–06; WS-AI07.01–07; WS-05.03 | Preserve context/cache; live comparison WS-AI06.07 deferred final. |
| B13 | AI permissions/coordination/UI/sharing | WS-AI08.01–07; WS-AI09.01–07; WS-AI10.01–06; WS-AI11.01–06; WS-T09.01–06; WS-05.05; WS-10.06 | Complete actual route inventory classification, wire AI UI hooks and shared grants only behind verified boundary. |
| B14 | Migration and operations | WS-11.01–09; WS-12.01–08; WS-06.07; WS-AI13.01–06 | Only dry-run/disposable cutover until release; physical mapping and actual owner decisions required. |
| B15 | Verification and release | WS-T13.01–05; WS-T14.01–05; WS-AI14.01–06; WS-AI06.07; WS-10.10; WS-05.06; WS-13.01–07; VER-G01–VER-M02 | Run VER cards once when prerequisites ready; reference evidence from corresponding parent verification cards; WS-13.07 last, do not self-approve production. |

**Dispatch rules:** trong mỗi range, xử lý tăng dần; nếu card cần interface chưa có, ưu tiên prerequisite theo Master Plan §14 và ghi OPEN. B04 tạo boundary, không đòi mọi adapter hoàn thành trước B06–B13. B09 WS-T11/T12 trusted resource/secret policy phải sẵn sàng trước khi thực sự bật sensitive deploy/secret dispatch (có thể làm trước WS-09.06). B10 WS-05.01–02 chỉ contract/integration ownership, không đánh DONE cho code WS-AI chưa có. B15 chạy VER cases và liên kết bằng chứng vào WS-T14/WS-AI14/WS-13; không bắt WS-13 hoàn tất trước final verification. WS-12 optional optimization có thể sau P0 nhưng capacity/backup bắt buộc. Nếu phát hiện dependency cycle thực tế, ghi exact two IDs, làm contract-only slice trước; không nới gate.

## 5. B00 — audit work cards (one lane at a time)

Mỗi AUD card chỉ đọc source, không sửa runtime. Output là một audit record nhỏ theo template dưới. Dùng search function/caller và bounded range. Nếu một lane có nhiều entrypoints, chia .a/.b/... và ghi remaining. Audit không coi deny là feature implemented; phải phân loại actual route, not merely UI.

```text
AUD-xx | STATUS=NOT_STARTED/IN_PROGRESS/INVENTORIED
FILE:FUNCTION=<actual anchors>
ENTRY=<HTTP/WS/remote/background/native/CLI>
CURRENT_SCOPE=<source of owner/project/root>
EXECUTION=<direct process/broker/read-only/...>
GATE=<auth/lock/receipt currently present>
GAP=<specific missing scope or NONE>
TARGET=<adapter + WS IDs>
TEST=<one positive + one negative>
EVIDENCE=<actual HEAD + COLLECT refs>
```

### AUD-01 — HTTP Files read/write

- Status: NOT_STARTED.
- Start COLLECT: workspace_roots.go, project_mutations.go, upload.go, file_transfer_host.go. Search entrypoint + callers; inspect current root, principal and actual side-effect route.
- Record: target resolver + canonical relative path; read/write lease. List each path that currently bypasses or lacks scope, or cite proof of existing safe adapter. Do not implement in audit card.
- Verify inventory coverage: same path A/B, symlink/traversal, stale version. Record file:function and expected positive/negative scenario, not test PASS.
- Output: audit record below (replace placeholder only): `PENDING:AUD-01`.

### AUD-02 — Files search/archive/download

- Status: NOT_STARTED.
- Start COLLECT: server file handlers, remote file handlers. Search entrypoint + callers; inspect current root, principal and actual side-effect route.
- Record: target owner-visible projection, bounded descriptor reads. List each path that currently bypasses or lacks scope, or cite proof of existing safe adapter. Do not implement in audit card.
- Verify inventory coverage: archive leakage, protected runtime paths. Record file:function and expected positive/negative scenario, not test PASS.
- Output: audit record below (replace placeholder only): `PENDING:AUD-02`.

### AUD-03 — Editor/LSP

- Status: NOT_STARTED.
- Start COLLECT: lsp.go, task_variables.go. Search entrypoint + callers; inspect current root, principal and actual side-effect route.
- Record: target workspace URI mapping + executor executable. List each path that currently bypasses or lacks scope, or cite proof of existing safe adapter. Do not implement in audit card.
- Verify inventory coverage: foreign URI, executor down. Record file:function and expected positive/negative scenario, not test PASS.
- Output: audit record below (replace placeholder only): `PENDING:AUD-03`.

### AUD-04 — Git status/diff/log

- Status: NOT_STARTED.
- Start COLLECT: remote_access_git_* and local Git handlers. Search entrypoint + callers; inspect current root, principal and actual side-effect route.
- Record: target repo/worktree scope, safe view vs full preflight. List each path that currently bypasses or lacks scope, or cite proof of existing safe adapter. Do not implement in audit card.
- Verify inventory coverage: hidden runtime files, two branch outputs. Record file:function and expected positive/negative scenario, not test PASS.
- Output: audit record below (replace placeholder only): `PENDING:AUD-04`.

### AUD-05 — Git stage/commit/pull/push

- Status: NOT_STARTED.
- Start COLLECT: remote_access_git_commit.go and related Git routes. Search entrypoint + callers; inspect current root, principal and actual side-effect route.
- Record: target repo/workspace locks, role, no unsafe hooks/fallback. List each path that currently bypasses or lacks scope, or cite proof of existing safe adapter. Do not implement in audit card.
- Verify inventory coverage: protected staged entries, remote conflict. Record file:function and expected positive/negative scenario, not test PASS.
- Output: audit record below (replace placeholder only): `PENDING:AUD-05`.

### AUD-06 — Git switch/merge/new worktree

- Status: NOT_STARTED.
- Start COLLECT: agentrun/workspace.go, new workspace adapter. Search entrypoint + callers; inspect current root, principal and actual side-effect route.
- Record: target transition intent, lease, exact ref. List each path that currently bypasses or lacks scope, or cite proof of existing safe adapter. Do not implement in audit card.
- Verify inventory coverage: branch occupancy, dirty/active/unknown. Record file:function and expected positive/negative scenario, not test PASS.
- Output: audit record below (replace placeholder only): `PENDING:AUD-06`.

### AUD-07 — Terminal UI/SSH

- Status: NOT_STARTED.
- Start COLLECT: server.go, shared_sessions.go, broker. Search entrypoint + callers; inspect current root, principal and actual side-effect route.
- Record: target process bound immutable workspace + live control. List each path that currently bypasses or lacks scope, or cite proof of existing safe adapter. Do not implement in audit card.
- Verify inventory coverage: switch tab, wrong session, revoke. Record file:function and expected positive/negative scenario, not test PASS.
- Output: audit record below (replace placeholder only): `PENDING:AUD-07`.

### AUD-08 — Remote Terminal

- Status: NOT_STARTED.
- Start COLLECT: remote_access_terminal_unix.go. Search entrypoint + callers; inspect current root, principal and actual side-effect route.
- Record: target same executor, E2EE auth. List each path that currently bypasses or lacks scope, or cite proof of existing safe adapter. Do not implement in audit card.
- Verify inventory coverage: no direct daemon shell. Record file:function and expected positive/negative scenario, not test PASS.
- Output: audit record below (replace placeholder only): `PENDING:AUD-08`.

### AUD-09 — Task start

- Status: NOT_STARTED.
- Start COLLECT: workspace_tasks.go, server.go. Search entrypoint + callers; inspect current root, principal and actual side-effect route.
- Record: target task catalog commitment and resolved spec. List each path that currently bypasses or lacks scope, or cite proof of existing safe adapter. Do not implement in audit card.
- Verify inventory coverage: identical label diff branch. Record file:function and expected positive/negative scenario, not test PASS.
- Output: audit record below (replace placeholder only): `PENDING:AUD-09`.

### AUD-10 — Task variables/workflow

- Status: NOT_STARTED.
- Start COLLECT: internal/tasks/variables.go, workflow_execution.go, task_variables.go. Search entrypoint + callers; inspect current root, principal and actual side-effect route.
- Record: target executor root, all DAG same binding. List each path that currently bypasses or lacks scope, or cite proof of existing safe adapter. Do not implement in audit card.
- Verify inventory coverage: inputs/outputs/secret/quote. Record file:function and expected positive/negative scenario, not test PASS.
- Output: audit record below (replace placeholder only): `PENDING:AUD-10`.

### AUD-11 — Task schedule

- Status: NOT_STARTED.
- Start COLLECT: schedule_model.go, schedule_runtime.go. Search entrypoint + callers; inspect current root, principal and actual side-effect route.
- Record: target persisted owner binding, trigger idempotency. List each path that currently bypasses or lacks scope, or cite proof of existing safe adapter. Do not implement in audit card.
- Verify inventory coverage: restart, no UI selection, pull correct branch. Record file:function and expected positive/negative scenario, not test PASS.
- Output: audit record below (replace placeholder only): `PENDING:AUD-11`.

### AUD-12 — Remote Task preview/run

- Status: NOT_STARTED.
- Start COLLECT: remote_access_task_pages.go, remote_access_task_prepare.go, remote_access_task_run.go, remote_access_long_task.go. Search entrypoint + callers; inspect current root, principal and actual side-effect route.
- Record: target exact catalog/role/key/target. List each path that currently bypasses or lacks scope, or cite proof of existing safe adapter. Do not implement in audit card.
- Verify inventory coverage: stale preview, short and long process no fallback. Record file:function and expected positive/negative scenario, not test PASS.
- Output: audit record below (replace placeholder only): `PENDING:AUD-12`.

### AUD-13 — Native manual Patch/Collect

- Status: NOT_STARTED.
- Start COLLECT: patch_upload.go, server.go, internal/patchtool, _patch_lib. Search entrypoint + callers; inspect current root, principal and actual side-effect route.
- Record: target physical workspace namespace + ledger. List each path that currently bypasses or lacks scope, or cite proof of existing safe adapter. Do not implement in audit card.
- Verify inventory coverage: manual/private queue, alias, wrong source. Record file:function and expected positive/negative scenario, not test PASS.
- Output: audit record below (replace placeholder only): `PENDING:AUD-13`.

### AUD-14 — AI provider admission

- Status: NOT_STARTED.
- Start COLLECT: agent_chat_messages.go, agent_chat_sessions.go, agent_run_api.go. Search entrypoint + callers; inspect current root, principal and actual side-effect route.
- Record: target conversation binding + user provider. List each path that currently bypasses or lacks scope, or cite proof of existing safe adapter. Do not implement in audit card.
- Verify inventory coverage: parallel scopes, hot-switch. Record file:function and expected positive/negative scenario, not test PASS.
- Output: audit record below (replace placeholder only): `PENDING:AUD-14`.

### AUD-15 — AI COLLECT validation/execution

- Status: NOT_STARTED.
- Start COLLECT: agent_chat_native_collection.go, agent_chat_collection_flow.go, agent_run_collection.go. Search entrypoint + callers; inspect current root, principal and actual side-effect route.
- Record: target executor validation and scoped native runtime. List each path that currently bypasses or lacks scope, or cite proof of existing safe adapter. Do not implement in audit card.
- Verify inventory coverage: no daemon preflight, exact observation. Record file:function and expected positive/negative scenario, not test PASS.
- Output: audit record below (replace placeholder only): `PENDING:AUD-15`.

### AUD-16 — AI PATCH/UCE

- Status: NOT_STARTED.
- Start COLLECT: agent_run_patch.go, agent_uce_proposal.go, agent_uce_command.go. Search entrypoint + callers; inspect current root, principal and actual side-effect route.
- Record: target scope/ref/lease/approval. List each path that currently bypasses or lacks scope, or cite proof of existing safe adapter. Do not implement in audit card.
- Verify inventory coverage: stale edit, wrong workspace, no-execution denial. Record file:function and expected positive/negative scenario, not test PASS.
- Output: audit record below (replace placeholder only): `PENDING:AUD-16`.

### AUD-17 — AI native result & archive

- Status: NOT_STARTED.
- Start COLLECT: agent_uce_receipt.go, agent_uce_delivery.go, agent_uce_predecessor.go. Search entrypoint + callers; inspect current root, principal and actual side-effect route.
- Record: target original receipt/artifact scope. List each path that currently bypasses or lacks scope, or cite proof of existing safe adapter. Do not implement in audit card.
- Verify inventory coverage: lost ACK, retry alias, archive isolation. Record file:function and expected positive/negative scenario, not test PASS.
- Output: audit record below (replace placeholder only): `PENDING:AUD-17`.

### AUD-18 — AI feedback/continuation

- Status: NOT_STARTED.
- Start COLLECT: agent_chat_auto_feedback.go, agent_chat_continuation.go, agent_run_continuation.go. Search entrypoint + callers; inspect current root, principal and actual side-effect route.
- Record: target journal binding independent of UI. List each path that currently bypasses or lacks scope, or cite proof of existing safe adapter. Do not implement in audit card.
- Verify inventory coverage: AF/AC with executor restart. Record file:function and expected positive/negative scenario, not test PASS.
- Output: audit record below (replace placeholder only): `PENDING:AUD-18`.

### AUD-19 — AI TaskPlan/Run Manager

- Status: NOT_STARTED.
- Start COLLECT: agent_chat_plan_coordinator.go, agent_task_workflows.go, agent_run_routing.go, agentrun/report.go. Search entrypoint + callers; inspect current root, principal and actual side-effect route.
- Record: target parent/child binding, DAG scope. List each path that currently bypasses or lacks scope, or cite proof of existing safe adapter. Do not implement in audit card.
- Verify inventory coverage: parallel runs and integration diff. Record file:function and expected positive/negative scenario, not test PASS.
- Output: audit record below (replace placeholder only): `PENDING:AUD-19`.

### AUD-20 — AI permissions/questions

- Status: NOT_STARTED.
- Start COLLECT: agent_automation_permission.go, agent_chat_ask_user.go, agent_run_database_permission.go. Search entrypoint + callers; inspect current root, principal and actual side-effect route.
- Record: target current owner and workspace grants. List each path that currently bypasses or lacks scope, or cite proof of existing safe adapter. Do not implement in audit card.
- Verify inventory coverage: revoke, stale, imported scope. Record file:function and expected positive/negative scenario, not test PASS.
- Output: audit record below (replace placeholder only): `PENDING:AUD-20`.

### AUD-21 — AI Context/Cache

- Status: NOT_STARTED.
- Start COLLECT: agent_chat_context_request.go, agent_chat_retry.go, agent_chat_cache_diagnostics.go. Search entrypoint + callers; inspect current root, principal and actual side-effect route.
- Record: target same-scope stable history, historical evidence. List each path that currently bypasses or lacks scope, or cite proof of existing safe adapter. Do not implement in audit card.
- Verify inventory coverage: no churn on unrelated source. Record file:function and expected positive/negative scenario, not test PASS.
- Output: audit record below (replace placeholder only): `PENDING:AUD-21`.

### AUD-22 — AI Sharing

- Status: NOT_STARTED.
- Start COLLECT: agentchat/conversation_sharing.go, share API. Search entrypoint + callers; inspect current root, principal and actual side-effect route.
- Record: target read/import vs execution authority. List each path that currently bypasses or lacks scope, or cite proof of existing safe adapter. Do not implement in audit card.
- Verify inventory coverage: recipient workspace, no inherited grants. Record file:function and expected positive/negative scenario, not test PASS.
- Output: audit record below (replace placeholder only): `PENDING:AUD-22`.

### AUD-23 — Broker/recovery

- Status: NOT_STARTED.
- Start COLLECT: internal/broker/state.go, client.go, server.go, recover.go, protocol.go, lifecycle.go, external_linux.go. Search entrypoint + callers; inspect current root, principal and actual side-effect route.
- Record: target process and executor generation. List each path that currently bypasses or lacks scope, or cite proof of existing safe adapter. Do not implement in audit card.
- Verify inventory coverage: restart/lost start/unknown. Record file:function and expected positive/negative scenario, not test PASS.
- Output: audit record below (replace placeholder only): `PENDING:AUD-23`.

### AUD-24 — Debug/audit/support/export

- Status: NOT_STARTED.
- Start COLLECT: agent_chat_debug_report.go, native History/support bundles. Search entrypoint + callers; inspect current root, principal and actual side-effect route.
- Record: target scoped safe metadata and live auth. List each path that currently bypasses or lacks scope, or cite proof of existing safe adapter. Do not implement in audit card.
- Verify inventory coverage: no secret/foreign runtime. Record file:function and expected positive/negative scenario, not test PASS.
- Output: audit record below (replace placeholder only): `PENDING:AUD-24`.

### AUD-25 — Host deployment

- Status: NOT_STARTED.
- Start COLLECT: deploy/docker/taskdeck-projects.py, Dockerfile.projects, related scripts. Search entrypoint + callers; inspect current root, principal and actual side-effect route.
- Record: target admin-only typed provisioning. List each path that currently bypasses or lacks scope, or cite proof of existing safe adapter. Do not implement in audit card.
- Verify inventory coverage: root path/label/image spoof denied. Record file:function and expected positive/negative scenario, not test PASS.
- Output: audit record below (replace placeholder only): `PENDING:AUD-25`.

### AUD-26 — Self-update/upgrade

- Status: NOT_STARTED.
- Start COLLECT: selfupdate.go and existing upgrade guidance. Search entrypoint + callers; inspect current root, principal and actual side-effect route.
- Record: target drain/generation/compatibility. List each path that currently bypasses or lacks scope, or cite proof of existing safe adapter. Do not implement in audit card.
- Verify inventory coverage: broker and state preserved. Record file:function and expected positive/negative scenario, not test PASS.
- Output: audit record below (replace placeholder only): `PENDING:AUD-26`.

### AUD-27 — Background housekeeping

- Status: NOT_STARTED.
- Start COLLECT: runtime cleanup, GC, TTL, scheduler scan. Search entrypoint + callers; inspect current root, principal and actual side-effect route.
- Record: target owner/workspace and active reference fences. List each path that currently bypasses or lacks scope, or cite proof of existing safe adapter. Do not implement in audit card.
- Verify inventory coverage: unknown/native evidence not deleted. Record file:function and expected positive/negative scenario, not test PASS.
- Output: audit record below (replace placeholder only): `PENDING:AUD-27`.

### SET-01 — freeze implementation contract

- Status: NOT_STARTED.
- Prerequisite: AUD-01–27 inventory complete or explicitly unresolved with exact missing evidence; read Master Plan §3–4/15/19 and current MU tail.
- Decide and document **actual** existing store/identity schema, package/type/interface names, root mapping, executor protocol and lease primitives to reuse. Write a concise contract appendix or reference in this card. Do not invent a second registry if current one can be extended safely.
- Record source paths/entrypoints needing change, feature flag default OFF, actual owner/project/workspace IDs mapping, local compatibility, exact errors and migration strategy. Identify unsupported actual scripts and owner decisions; these may be LIVE_PENDING, not excuses to omit code.
- Set B01 / WS-01.01 only after contracts are consistent. No runtime or production enable here.
- Evidence/contract reference: `PENDING:SET-01`.

## 6. Implementation work cards (276)

**How to use:** Search exact heading (e.g. `### WS-T04.03`) then read only card + its parent header. Each card has the exact requirement copied from master §14, a bounded procedure and required artifact/evidence. Status initially NOT_STARTED. The card's parent DoD remains the release requirement. If card implementation spans many call sites, split locally without changing master ID; do not mark SOURCE_READY until all stated scope completed. "Test added" and "Test run" are separate. Master checklist checkbox updated only according to its verified criteria; handbook records SOURCE_READY earlier.


## Group WS-01 — Registry, identity và resolver

- Batch: B01. Dependencies (master): Phase 0 → Phase 1; prerequisite cho tất cả lanes.
- Source lookup: `internal/agentrun/workspace.go; internal/server/workspace_roots.go; identity/store APIs; new shared resolver`. (verify actual HEAD). Master: §3–5, §15–19; exact WS-01 heading in §14.
- Non-negotiable: Identity comes from auth context and registry, not path, branch, browser/model or user-supplied owner. Keep feature off until end-to-end route exists.
- Parent DoD: Resolver được dùng bởi ít nhất một read lane và một execution lane thực; test foreign ID, stale generation, idempotent recovery và legacy mode.

### WS-01.01 — B01 / Registry, identity và resolver

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Kiểm kê schema project identity, native project key, user ID bất biến, session IDs, path-derived workspace ID; phân biệt logical ID và physical path; lập bảng migration mapping versioned.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Identity comes from auth context and registry, not path, branch, browser/model or user-supplied owner. Keep feature off until end-to-end route exists. No unrelated refactor, no production changes.
- **Deliverable / check:** A small committed contract/inventory or implementation slice with actual file:function, fields and invariants, consumers and unresolved decisions. A prose-only note is insufficient if requirement calls for runtime enforcement; link downstream adapter cards. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-01.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-01.02 — B01 / Registry, identity và resolver

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Chốt schema Project/Repository/Workspace/Operation/Lease/Intent; foreign keys, unique constraint, tombstone, revision CAS, generation monotonic, bounded records và schema upgrade có backup.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Identity comes from auth context and registry, not path, branch, browser/model or user-supplied owner. Keep feature off until end-to-end route exists. No unrelated refactor, no production changes.
- **Deliverable / check:** A small committed contract/inventory or implementation slice with actual file:function, fields and invariants, consumers and unresolved decisions. A prose-only note is insufficient if requirement calls for runtime enforcement; link downstream adapter cards. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-01.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-01.03 — B01 / Registry, identity và resolver

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Thiết kế interface Resolve(principal, project, workspaceID, capability, expectedGeneration) trả immutable resolved binding + executor descriptor; không trả secret hoặc path cho client không đủ quyền.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Identity comes from auth context and registry, not path, branch, browser/model or user-supplied owner. Keep feature off until end-to-end route exists. No unrelated refactor, no production changes.
- **Deliverable / check:** A small committed contract/inventory or implementation slice with actual file:function, fields and invariants, consumers and unresolved decisions. A prose-only note is insufficient if requirement calls for runtime enforcement; link downstream adapter cards. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-01.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-01.04 — B01 / Registry, identity và resolver

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Thực hiện resolve theo live principal từ auth context; validate membership, owner, project, capability, lifecycle, root identity, current repo/executor; không tin owner do body/header tự khai.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Identity comes from auth context and registry, not path, branch, browser/model or user-supplied owner. Keep feature off until end-to-end route exists. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-01.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-01.05 — B01 / Registry, identity và resolver

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Persist intents tạo/rebind/archive, idempotency scope và CAS; cross-process transaction/lock, atomic write/fsync, recovery nếu crash giữa filesystem và registry.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Identity comes from auth context and registry, not path, branch, browser/model or user-supplied owner. Keep feature off until end-to-end route exists. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-01.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-01.06 — B01 / Registry, identity và resolver

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** API list/get/create/inspect/reconcile pagination, bounded validation, safe errors; list chỉ scope được phép; audit request/decision trước và sau mutation.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Identity comes from auth context and registry, not path, branch, browser/model or user-supplied owner. Keep feature off until end-to-end route exists. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-01.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-01.07 — B01 / Registry, identity và resolver

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Adapter single-root local giữ semantics cũ; shared multi-source reject missing binding, không fallback primary; không dùng global mutable s.Workspace.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Identity comes from auth context and registry, not path, branch, browser/model or user-supplied owner. Keep feature off until end-to-end route exists. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-01.07` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-01.08 — B01 / Registry, identity và resolver

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Thêm fixtures schema corruption, stale CAS, missing path, symlink/root replacement, duplicate ID, membership revoked, restart/concurrent create; ghi route inventory §16.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Identity comes from auth context and registry, not path, branch, browser/model or user-supplied owner. Keep feature off until end-to-end route exists. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-01.08` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-02 — Repository theo owner và mirror

- Batch: B02. Dependencies (master): WS-01 schema + host provisioning contract.
- Source lookup: `deploy/docker/taskdeck-projects.py; internal/agentrun/workspace.go; Git execution adapter`. (verify actual HEAD). Master: §3–5, §15–19; exact WS-02 heading in §14.
- Non-negotiable: No clone --shared dependency, no writable cross-owner refs, no credentials in command output, no arbitrary remote helpers.
- Parent DoD: Hai owner cùng tên branch nhưng refs/index/stash khác nhau; remote push conflict được xử lý, mirror GC không làm hỏng clone.

### WS-02.01 — B02 / Repository theo owner và mirror

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Admin register canonical remote và allowlisted transport; reject local file path, arbitrary URL scheme, remote helper hoặc user-supplied executable; credentials không nằm trong URL/log.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No clone --shared dependency, no writable cross-owner refs, no credentials in command output, no arbitrary remote helpers. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-02.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-02.02 — B02 / Repository theo owner và mirror

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Mirror create/fetch/sync kiểm tra remote identity, repo lock, timeout, disk headroom, shallow/partial policy; không auto reset/delete remote refs người dùng.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No clone --shared dependency, no writable cross-owner refs, no credentials in command output, no arbitrary remote helpers. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-02.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-02.03 — B02 / Repository theo owner và mirror

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Provision independent repository bằng temp path + verify + atomic publish; origin trỏ đúng canonical remote; --reference/--dissociate khi phù hợp, kiểm tra alternates và object integrity.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No clone --shared dependency, no writable cross-owner refs, no credentials in command output, no arbitrary remote helpers. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-02.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-02.04 — B02 / Repository theo owner và mirror

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Tách Git config, index, refs, stash, author/email, credential helper theo owner; credential access qua broker scoped, không dùng Git global config quản trị.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No clone --shared dependency, no writable cross-owner refs, no credentials in command output, no arbitrary remote helpers. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-02.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-02.05 — B02 / Repository theo owner và mirror

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Fetch/push policy non-fast-forward, protected branch, upstream tracking; no force push mặc định; show ahead/behind và remote SHA trước tác vụ tích hợp.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No clone --shared dependency, no writable cross-owner refs, no credentials in command output, no arbitrary remote helpers. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-02.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-02.06 — B02 / Repository theo owner và mirror

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Kiểm tra hooks, fsmonitor, filters, aliases, external diff, pager/editor, submodule URL, LFS endpoint và executable config; chạy trong executor hoặc deny capability.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No clone --shared dependency, no writable cross-owner refs, no credentials in command output, no arbitrary remote helpers. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-02.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-02.07 — B02 / Repository theo owner và mirror

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Git LFS/submodule/sparse/large binary fixtures, disk/network cancellation, mirror GC; không chia sẻ writable objects/refs giữa owners.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No clone --shared dependency, no writable cross-owner refs, no credentials in command output, no arbitrary remote helpers. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-02.07` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-02.08 — B02 / Repository theo owner và mirror

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** CLI/admin list/refresh/repair repository; orphan quarantine, repository backup/restore, không auto xóa local-only commits hoặc stash.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No clone --shared dependency, no writable cross-owner refs, no credentials in command output, no arbitrary remote helpers. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-02.08` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-03 — Quản lý Worktree lâu dài

- Batch: B02. Dependencies (master): WS-01/02; executor path contract WS-10.
- Source lookup: `internal/agentrun/workspace.go; agent_run_api.go; Workspace Manager`. (verify actual HEAD). Master: §3–5, §15–19; exact WS-03 heading in §14.
- Non-negotiable: No force checkout, no arbitrary attach, no deletion of dirty/untracked/unpushed/unknown trees.
- Parent DoD: Một owner tạo 3 workspace, chuyển UI không đổi HEAD; worktree list/commit/fetch/merge/recreate hợp lệ; không mất dirty source.

### WS-03.01 — B02 / Quản lý Worktree lâu dài

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Tạo workspace từ local branch, tracking branch remote, new branch từ SHA/ref đã resolve hoặc detached SHA; validate ref qua Git và typed argv; branch raw không dùng làm path.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No force checkout, no arbitrary attach, no deletion of dirty/untracked/unpushed/unknown trees. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-03.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-03.02 — B02 / Quản lý Worktree lâu dài

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Resolve branch occupancy từ git worktree list --porcelain; nếu đã checkout, trả existing workspace, hoặc explicit new branch/detached; không force checkout.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No force checkout, no arbitrary attach, no deletion of dirty/untracked/unpushed/unknown trees. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-03.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-03.03 — B02 / Quản lý Worktree lâu dài

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Provision unique tree location, project identity adapter, runtime namespace, ownership/mode; kiểm tra git common-dir và backlink đúng repo của owner.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No force checkout, no arbitrary attach, no deletion of dirty/untracked/unpushed/unknown trees. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-03.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-03.04 — B02 / Quản lý Worktree lâu dài

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Đăng ký existing tree chỉ khi host-managed/approved, canonical path, owner repo và lifecycle khớp; không mở arbitrary attached root trong shared.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No force checkout, no arbitrary attach, no deletion of dirty/untracked/unpushed/unknown trees. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-03.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-03.05 — B02 / Quản lý Worktree lâu dài

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Phân biệt persistent workspace, integration, ephemeral build và detached run child; run-child lifecycle không xóa parent hoặc branch refs.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No force checkout, no arbitrary attach, no deletion of dirty/untracked/unpushed/unknown trees. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-03.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-03.06 — B02 / Quản lý Worktree lâu dài

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Rename display không rename ID/path hoặc rebind; archive/remove review dirty, ignored data cần giữ, untracked, unpushed/stash, active refs, schedule, UNKNOWN; không xóa bắt buộc.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No force checkout, no arbitrary attach, no deletion of dirty/untracked/unpushed/unknown trees. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-03.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-03.07 — B02 / Quản lý Worktree lâu dài

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Reconcile missing Git metadata/path, interrupted add/prune, locked worktree, admin restore; giữ dữ liệu và quarantine nếu chưa chứng minh ownership.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No force checkout, no arbitrary attach, no deletion of dirty/untracked/unpushed/unknown trees. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-03.07` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-03.08 — B02 / Quản lý Worktree lâu dài

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Kiểm thử same branch collision, branch slash/Unicode, worktree path with spaces, parent/child lifecycle, restart, concurrent create; metadata host/container.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No force checkout, no arbitrary attach, no deletion of dirty/untracked/unpushed/unknown trees. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-03.08` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-04 — Định tuyến mọi non-AI lane

- Batch: B06/B08. Dependencies (master): WS-01/03; WS-10 executor; WS-07 leases.
- Source lookup: `internal/server/workspace_roots.go; server.go; project_mutations.go; upload.go; file_transfer_host.go; shared_sessions.go; lsp.go; remote_access_*`. (verify actual HEAD). Master: §3–5, §15–19; exact WS-04 heading in §14.
- Non-negotiable: All actual file/process routes must resolve scope; no default daemon execution in multi-source. Full Git cleanliness checks must not use filtered views.
- Parent DoD: Mỗi lane có test same relative path trên hai checkout, owner deny và executor-down; không hidden daemon exec.

### WS-04.01 — B06 / Định tuyến mọi non-AI lane

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Kiểm kê Files list/read/search/download/archive/upload/paste/mkdir/rename/delete/save và editor/LSP; ánh xạ virtual path trong binding, no-follow và version check; bảo toàn protected runtime exclusions.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve All actual file/process routes must resolve scope; no default daemon execution in multi-source. Full Git cleanliness checks must not use filtered views. No unrelated refactor, no production changes.
- **Deliverable / check:** A small committed contract/inventory or implementation slice with actual file:function, fields and invariants, consumers and unresolved decisions. A prose-only note is insufficient if requirement calls for runtime enforcement; link downstream adapter cards. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-04.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-04.02 — B06 / Định tuyến mọi non-AI lane

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Refactor Git status/diff/log/branch/stage/unstage/commit/pull/push/switch/merge APIs: resolve workspace ở backend, use full internal status cho cleanliness, filtered view chỉ presentation.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve All actual file/process routes must resolve scope; no default daemon execution in multi-source. Full Git cleanliness checks must not use filtered views. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-04.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-04.03 — B06 / Định tuyến mọi non-AI lane

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Terminal create/input/resize/stop/reconnect/history: freeze binding, process identity, cwd, live owner/project controls; không tái sử dụng terminal khác workspace.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve All actual file/process routes must resolve scope; no default daemon execution in multi-source. Full Git cleanliness checks must not use filtered views. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-04.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-04.04 — B06 / Định tuyến mọi non-AI lane

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** SSH profile/remote terminal/remote file transfer chỉ dùng explicit permission scope; không mặc định cho executor truy cập host/remote khác; track target binding và audit.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve All actual file/process routes must resolve scope; no default daemon execution in multi-source. Full Git cleanliness checks must not use filtered views. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-04.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-04.05 — B06 / Định tuyến mọi non-AI lane

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** LSP/editor process launch per workspace/toolchain, workspace URI mapping, workspace edit atomic version validation, stop/restart đúng session; không chạy config-controlled executable trong daemon.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve All actual file/process routes must resolve scope; no default daemon execution in multi-source. Full Git cleanliness checks must not use filtered views. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-04.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-04.06 — B06 / Định tuyến mọi non-AI lane

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** File operations và Git mutation acquire scoped leases; user shell writer policy; cross-workspace copy/import chỉ qua explicit approved action có provenance.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve All actual file/process routes must resolve scope; no default daemon execution in multi-source. Full Git cleanliness checks must not use filtered views. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-04.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-04.07 — B06 / Định tuyến mọi non-AI lane

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Remote Access E2EE list/preview/paging/execute/stream/update: thêm scope negotiation và live revocation, old client deny nếu không xác định đúng binding.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve All actual file/process routes must resolve scope; no default daemon execution in multi-source. Full Git cleanliness checks must not use filtered views. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-04.07` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-04.08 — B08 / Định tuyến mọi non-AI lane

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Task/Workflow/Schedule delegation WS-T; route matrix §16 đầy đủ cả API phụ, WebSocket, background worker và CLI; disabled backend nếu chưa chuyển.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve All actual file/process routes must resolve scope; no default daemon execution in multi-source. Full Git cleanliness checks must not use filtered views. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-04.08` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-05 — Conversation và AI runtime integration

- Batch: B10/B12/B11/B13/B15. Dependencies (master): WS-01/03/06/07/10; chi tiết WS-AI.
- Source lookup: `internal/agentchat/store.go; internal/server/agent_chat_sessions.go; agent_run_routing.go`. (verify actual HEAD). Master: §3–5, §15–19; exact WS-05 heading in §14.
- Non-negotiable: Umbrella integration: reuse WS-AI implementations; don't create duplicate session, scheduler or native registry.
- Parent DoD: WS-AI01–14 applicable gates PASS; không còn tool hoặc scheduler fallback sang source đang mở.

### WS-05.01 — B10 / Conversation và AI runtime integration

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Tách owner/project journal scope khỏi execution source; durable binding cho conversation và immutable run child binding.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Umbrella integration: reuse WS-AI implementations; don't create duplicate session, scheduler or native registry. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-05.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-05.02 — B10 / Conversation và AI runtime integration

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Thiết kế shared resolver adapter Legacy/Unified/TaskPlan/Coordination; loại bỏ default s.Workspace trong tool execution và background admission.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Umbrella integration: reuse WS-AI implementations; don't create duplicate session, scheduler or native registry. No unrelated refactor, no production changes.
- **Deliverable / check:** A small committed contract/inventory or implementation slice with actual file:function, fields and invariants, consumers and unresolved decisions. A prose-only note is insufficient if requirement calls for runtime enforcement; link downstream adapter cards. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-05.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-05.03 — B12 / Conversation và AI runtime integration

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Đồng bộ scheduler discovery, provider selection, context snapshots, Auto Patch/Feedback/Continue, retry và cancel với binding cố định.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Umbrella integration: reuse WS-AI implementations; don't create duplicate session, scheduler or native registry. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-05.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-05.04 — B11 / Conversation và AI runtime integration

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Chuyển native tools, registry/evidence và physical storage qua WS-AI03/04/12; preserve receipt identity.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Umbrella integration: reuse WS-AI implementations; don't create duplicate session, scheduler or native registry. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-05.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-05.05 — B13 / Conversation và AI runtime integration

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Hoàn thiện create/list/rename/import/rebind UI, review pending work và migration; preserve old history, no grant inheritance.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Umbrella integration: reuse WS-AI implementations; don't create duplicate session, scheduler or native registry. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-05.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-05.06 — B15 / Conversation và AI runtime integration

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Kiểm tra AI tool calls/receipt routing, provider hot-switch, shared role revocation, model repair và long-context prefix stability theo WS-AI14.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Umbrella integration: reuse WS-AI implementations; don't create duplicate session, scheduler or native registry. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-05.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-06 — Physical runtime storage

- Batch: B05/B14. Dependencies (master): WS-01 namespace + MU-21C phối hợp; WS-10 mount.
- Source lookup: `internal/patchtool; internal/server/patch_upload.go; agent_uce_receipt.go; native Python runtime _patch_lib`. (verify actual HEAD). Master: §3–5, §15–19; exact WS-06 heading in §14.
- Non-negotiable: Physical state and trusted receipts outside user source; never infer ownership from filenames or trust workload-generated markers alone.
- Parent DoD: Không foreign queue/history/receipt hoặc replay; native ledger vẫn bảo vệ dependency; old ambiguous state không bị xóa/đổi owner.

### WS-06.01 — B05 / Physical runtime storage

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Inventory mọi runtime path: queue, archive, failed/retry aliases, report, LAST_RUN, ledger, UCE/UCM, log/cache, locks và state; phân biệt source vs internal state vs user-visible artifacts.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Physical state and trusted receipts outside user source; never infer ownership from filenames or trust workload-generated markers alone. No unrelated refactor, no production changes.
- **Deliverable / check:** A small committed contract/inventory or implementation slice with actual file:function, fields and invariants, consumers and unresolved decisions. A prose-only note is insufficient if requirement calls for runtime enforcement; link downstream adapter cards. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-06.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-06.02 — B05 / Physical runtime storage

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Design server-owned namespace theo project/owner/workspace và execution/receipt; native adapter compatibility cho relative runtime path, opaque IDs và trusted registry; không Git track state.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Physical state and trusted receipts outside user source; never infer ownership from filenames or trust workload-generated markers alone. No unrelated refactor, no production changes.
- **Deliverable / check:** A small committed contract/inventory or implementation slice with actual file:function, fields and invariants, consumers and unresolved decisions. A prose-only note is insufficient if requirement calls for runtime enforcement; link downstream adapter cards. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-06.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-06.03 — B05 / Physical runtime storage

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Mount/permission tách native control evidence khỏi arbitrary shell; workload chỉ nhận tối thiểu package/input/output, trusted wrapper xác minh receipt/digest; không coi marker file do workload ghi là authority.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Physical state and trusted receipts outside user source; never infer ownership from filenames or trust workload-generated markers alone. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-06.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-06.04 — B05 / Physical runtime storage

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Route manual queue/History và Agent private publication/discovery/preview/export/cleanup; giữ private retry/rollback aliases, no leakage names/bytes.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Physical state and trusted receipts outside user source; never infer ownership from filenames or trust workload-generated markers alone. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-06.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-06.05 — B05 / Physical runtime storage

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Preserve dependency ledger và failed predecessor safety trong cùng source lineage; isolate different workspace; không bỏ predecessor check để tránh blocking.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Physical state and trusted receipts outside user source; never infer ownership from filenames or trust workload-generated markers alone. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-06.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-06.06 — B05 / Physical runtime storage

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Durable receipt maps original call/attempt/package/native session/run/digest; persist before/after side effect; UNKNOWN quarantine, exact ACK delivery, duplicate retry refusal.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Physical state and trusted receipts outside user source; never infer ownership from filenames or trust workload-generated markers alone. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-06.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-06.07 — B14 / Physical runtime storage

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Migration old unmarked/shared state bằng admin inventory và proven provenance; ambiguous historical read-only, không suy diễn owner từ filename; backup/checksum and retention.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Physical state and trusted receipts outside user source; never infer ownership from filenames or trust workload-generated markers alone. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-06.07` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-06.08 — B05 / Physical runtime storage

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Kiểm tra all native Go/Python entrypoints, checksum/release manifest cập nhật theo cơ chế hiện có nếu code Python thay đổi; tests for archive aliases/failed predecessor/foreign download.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Physical state and trusted receipts outside user source; never infer ownership from filenames or trust workload-generated markers alone. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-06.08` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-07 — Locks, source generation và Git mutation

- Batch: B03. Dependencies (master): WS-01 + WS-02/03; dùng chung mọi execution lane.
- Source lookup: `internal/server/shared_mutation_lock.go; project_mutations.go; agentrun/workspace.go; broker lifecycle`. (verify actual HEAD). Master: §3–5, §15–19; exact WS-07 heading in §14.
- Non-negotiable: Lease expiry is not proof of process termination. Never force release, reset, stash or replay unknown native action.
- Parent DoD: Không mutation nhầm source, không lock giả làm kẹt khác workspace; unknown outcome không bị replay; dirty/untracked giữ nguyên.

### WS-07.01 — B03 / Locks, source generation và Git mutation

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Chốt matrix read/write/unknown/exclusive, repo/workspace/resource/operation leases; lock order, cross-process storage, TTL heartbeat/fencing và release owner token.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Lease expiry is not proof of process termination. Never force release, reset, stash or replay unknown native action. No unrelated refactor, no production changes.
- **Deliverable / check:** A small committed contract/inventory or implementation slice with actual file:function, fields and invariants, consumers and unresolved decisions. A prose-only note is insufficient if requirement calls for runtime enforcement; link downstream adapter cards. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-07.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-07.02 — B03 / Locks, source generation và Git mutation

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Admission transaction resolve live identity + generation + operation ID + lease; record intent trước dispatch; recheck trước native execution; không giữ lease auth transaction qua AI network.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Lease expiry is not proof of process termination. Never force release, reset, stash or replay unknown native action. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-07.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-07.03 — B03 / Locks, source generation và Git mutation

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Switch/merge/rebase/cherry-pick workflow preview exact source/ref/index/dirty digest; drain incompatible active processes, no automatic stash/reset/clean; explicit approval.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Lease expiry is not proof of process termination. Never force release, reset, stash or replay unknown native action. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-07.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-07.04 — B03 / Locks, source generation và Git mutation

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Conflict lifecycle: status, list paths, edit/resolve/stage, continue/abort; retain merge state và untracked, không tự chọn ours/theirs.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Lease expiry is not proof of process termination. Never force release, reset, stash or replay unknown native action. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-07.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-07.05 — B03 / Locks, source generation và Git mutation

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Generation bump khi checkout lineage/rebind hoặc source identity discontinuity; ordinary commit/file change dùng affected-file/version proof, không reset cache toàn bộ.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Lease expiry is not proof of process termination. Never force release, reset, stash or replay unknown native action. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-07.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-07.06 — B03 / Locks, source generation và Git mutation

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Detect terminal/external writer drift bằng Git HEAD/ref/index + file validation và lifecycle; unrestricted shell là writer hoặc isolated snapshot; không hứa kiểm soát host ngoài trust boundary.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Lease expiry is not proof of process termination. Never force release, reset, stash or replay unknown native action. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-07.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-07.07 — B03 / Locks, source generation và Git mutation

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Stale pending approval/patch/task revalidate, invalidate hoặc mark historical; UNKNOWN native holds relevant fence until evidence/operator reconcile; không auto retry mutation.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Lease expiry is not proof of process termination. Never force release, reset, stash or replay unknown native action. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-07.07` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-07.08 — B03 / Locks, source generation và Git mutation

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Race/fault tests: concurrent switch vs PATCH/build/terminal; expired lease holder cannot release new owner; independent workspace no global serialization; crash recovery lock.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Lease expiry is not proof of process termination. Never force release, reset, stash or replay unknown native action. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-07.08` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-08 — Workspace Manager UI

- Batch: B08. Dependencies (master): WS-01 API; WS-03/07; WS-04/AI11 integration.
- Source lookup: `web/featuremods; internal/server/ui.go; existing settings/session UI`. (verify actual HEAD). Master: §3–5, §15–19; exact WS-08 heading in §14.
- Non-negotiable: UI selection changes view only; no client-side RBAC, no relabeling existing session to new workspace.
- Parent DoD: UI selection changes only view; all mutation actions show target and backend handles stale/foreign IDs; existing UI smoke passes.

### WS-08.01 — B08 / Workspace Manager UI

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Header selection per tab, list authorized workspaces, branch/HEAD/status/dirty badges, loading/retry/empty state; persist opaque ID, revalidate on reload.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve UI selection changes view only; no client-side RBAC, no relabeling existing session to new workspace. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-08.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-08.02 — B08 / Workspace Manager UI

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Workspace Manager create/open/new branch/detached/integration modal, remote ref search, branch occupancy feedback, disk quota and provisioning progress.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve UI selection changes view only; no client-side RBAC, no relabeling existing session to new workspace. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-08.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-08.03 — B08 / Workspace Manager UI

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Switch/merge/rebase/cherry-pick preview dialog with old/new ref, dirty/active/unknown warnings, confirm/abort; stale 409 refresh, no destructive defaults.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve UI selection changes view only; no client-side RBAC, no relabeling existing session to new workspace. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-08.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-08.04 — B08 / Workspace Manager UI

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Archive/delete/rename display/reconcile UI shows referenced conversations/tasks and unpushed/dirty state; no delete if unresolved; admin owner mapping explicit.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve UI selection changes view only; no client-side RBAC, no relabeling existing session to new workspace. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-08.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-08.05 — B08 / Workspace Manager UI

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Workspace-aware Files/editor tabs and Terminal/Task/AI session tabs; old running tabs keep badge and controls bound to original execution, no implicit switch.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve UI selection changes view only; no client-side RBAC, no relabeling existing session to new workspace. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-08.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-08.06 — B08 / Workspace Manager UI

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Show permissions/capability disabled reasons, executor unavailable, queue busy, resource lock owner information only when authorized; accessible keyboard navigation and small screens.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve UI selection changes view only; no client-side RBAC, no relabeling existing session to new workspace. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-08.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-08.07 — B08 / Workspace Manager UI

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** WebSocket/SSE reconnect with binding, no stale response updates new view; concurrent tab test and in-flight request switch race.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve UI selection changes view only; no client-side RBAC, no relabeling existing session to new workspace. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-08.07` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-08.08 — B08 / Workspace Manager UI

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Legacy single-user UI remains existing default; shared multi-source feature gate; browser test exact payload and denied actions, no UI-only security.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve UI selection changes view only; no client-side RBAC, no relabeling existing session to new workspace. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-08.08` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-09 — Integration & reproducible builds

- Batch: B09. Dependencies (master): WS-02/03/07/10; task path WS-T.
- Source lookup: `internal/agentrun/report.go; agent_task_workflows.go; Git/task adapters`. (verify actual HEAD). Master: §3–5, §15–19; exact WS-09 heading in §14.
- Non-negotiable: Explicit merge/build source, no auto deploy, no cleanup of unknown build; preserve uncommitted features.
- Parent DoD: Two feature workspaces continue while integration build runs; release artifact tied to exact approved source and build run.

### WS-09.01 — B09 / Integration & reproducible builds

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Create owner integration workspace from declared base ref; preview selected commits/branches, exact merge base/head/status; no implicit remote update.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Explicit merge/build source, no auto deploy, no cleanup of unknown build; preserve uncommitted features. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-09.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-09.02 — B09 / Integration & reproducible builds

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Reuse IntegrationReport bounded diff/hash including untracked; verify owner repo and current base; explicit merge/cherry-pick/rebase selection.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Explicit merge/build source, no auto deploy, no cleanup of unknown build; preserve uncommitted features. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-09.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-09.03 — B09 / Integration & reproducible builds

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Integrate only chosen commits; uncommitted feature changes require commit or explicit reviewed transfer; conflict continuation and abort preserve source.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Explicit merge/build source, no auto deploy, no cleanup of unknown build; preserve uncommitted features. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-09.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-09.04 — B09 / Integration & reproducible builds

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Build mode Current Workspace (dirty marker/source digest) versus Pinned Commit (detached clean tree); frozen task catalog and toolchain image digest.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Explicit merge/build source, no auto deploy, no cleanup of unknown build; preserve uncommitted features. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-09.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-09.05 — B09 / Integration & reproducible builds

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Artifact manifest source SHA, dirty/diff digest if applicable, task/config digest, run owner/workspace, toolchain and output checksums; logs/artifacts scoped.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Explicit merge/build source, no auto deploy, no cleanup of unknown build; preserve uncommitted features. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-09.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-09.06 — B09 / Integration & reproducible builds

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Deploy consumes approved artifact digest/target and live resource lease, not current UI branch or mutable artifact label; no auto production deploy.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Explicit merge/build source, no auto deploy, no cleanup of unknown build; preserve uncommitted features. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-09.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-09.07 — B09 / Integration & reproducible builds

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Cleanup temporary build workspaces after terminal confirmed and retention; retain failed build diagnostic and prevent cleanup while unknown.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Explicit merge/build source, no auto deploy, no cleanup of unknown build; preserve uncommitted features. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-09.07` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-09.08 — B09 / Integration & reproducible builds

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Test integrate two features, independent branch states, build reproducibility, same artifact label collision, deployment approval and stale source.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Explicit merge/build source, no auto deploy, no cleanup of unknown build; preserve uncommitted features. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-09.08` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-10 — Docker control plane, provisioner & executor

- Batch: B04/B13/B15. Dependencies (master): WS-01 contract; current PROJECTS-ISOLATION gate.
- Source lookup: `deploy/docker/taskdeck-projects.py; Dockerfile.projects; internal/broker/{client,server,state,protocol,recover,lifecycle,external_linux}.go`. (verify actual HEAD). Master: §3–5, §15–19; exact WS-10 heading in §14.
- Non-negotiable: Never expose rootful Docker socket or identity/control secrets. No privileged container or daemon fallback. Real Docker proof required.
- Parent DoD: S02/S03 plus G06 and T08 real Docker PASS; untrusted production gate remains locked otherwise.

### WS-10.01 — B04 / Docker control plane, provisioner & executor

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Audit existing manager/image/entrypoint and external broker capability; separate listener/control state and workload; update deployment mode config, defaults and capability manifest.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Never expose rootful Docker socket or identity/control secrets. No privileged container or daemon fallback. Real Docker proof required. No unrelated refactor, no production changes.
- **Deliverable / check:** A small committed contract/inventory or implementation slice with actual file:function, fields and invariants, consumers and unresolved decisions. A prose-only note is insufficient if requirement calls for runtime enforcement; link downstream adapter cards. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-10.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-10.02 — B04 / Docker control plane, provisioner & executor

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Host trusted provisioner validates opaque project/repo/workspace ID, allowed image digest/profile, mount roots, UID/GID and resource limits; no arbitrary Docker args or shell.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Never expose rootful Docker socket or identity/control secrets. No privileged container or daemon fallback. Real Docker proof required. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-10.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-10.03 — B04 / Docker control plane, provisioner & executor

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Provision executor per active workspace or equivalent namespace; stable /workspace, correct Git common-dir/backlinks, scoped runtime/temp/home; never remount running executor.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Never expose rootful Docker socket or identity/control secrets. No privileged container or daemon fallback. Real Docker proof required. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-10.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-10.04 — B04 / Docker control plane, provisioner & executor

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Establish authenticated control channel and generation identity separate from workload filesystem/credentials; no public port, no control socket readable by user scripts.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Never expose rootful Docker socket or identity/control secrets. No privileged container or daemon fallback. Real Docker proof required. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-10.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-10.05 — B04 / Docker control plane, provisioner & executor

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Network policy deny cross-project/control/metadata; approved Git/dependency/target access; no rootful Docker socket, privileged, host PID; least caps and resource limits.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Never expose rootful Docker socket or identity/control secrets. No privileged container or daemon fallback. Real Docker proof required. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-10.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-10.06 — B13 / Docker control plane, provisioner & executor

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Move broker subprocess creation, task/shell/LSP/Git/native preflight and all remaining direct exec routes to executor or explicit backend deny; no local fallback.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Never expose rootful Docker socket or identity/control secrets. No privileged container or daemon fallback. Real Docker proof required. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-10.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-10.07 — B04 / Docker control plane, provisioner & executor

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Define toolchain profiles and Docker build service/rootless adapter, scoped network/volume/Compose identity; preserve needed binaries without granting host privilege.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Never expose rootful Docker socket or identity/control secrets. No privileged container or daemon fallback. Real Docker proof required. No unrelated refactor, no production changes.
- **Deliverable / check:** A small committed contract/inventory or implementation slice with actual file:function, fields and invariants, consumers and unresolved decisions. A prose-only note is insufficient if requirement calls for runtime enforcement; link downstream adapter cards. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-10.07` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-10.08 — B04 / Docker control plane, provisioner & executor

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Reconcile executor startup/loss/recreate, process reattach vs UNKNOWN, image upgrade drain, stable storage/port; no duplicate start, stop only exact generation.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Never expose rootful Docker socket or identity/control secrets. No privileged container or daemon fallback. Real Docker proof required. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-10.08` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-10.09 — B04 / Docker control plane, provisioner & executor

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Host scripts list/inspect/start/stop/reconcile/health/audit; dry-run, rollback, orphan scan, verify managed labels; maintain single per-project HTTPS and identity state.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Never expose rootful Docker socket or identity/control secrets. No privileged container or daemon fallback. Real Docker proof required. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-10.09` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-10.10 — B15 / Docker control plane, provisioner & executor

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Real Docker isolation tests with two users × two workspaces, negative read of control/foreign source, stopped executor tests every lane, failure injection and restart.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Never expose rootful Docker socket or identity/control secrets. No privileged container or daemon fallback. Real Docker proof required. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-10.10` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-11 — Migration cutover và rollback

- Batch: B14. Dependencies (master): WS-01/06/10; all routing ready before cutover.
- Source lookup: `deploy manager; store/schema migration; native storage; schedules`. (verify actual HEAD). Master: §3–5, §15–19; exact WS-11 heading in §14.
- Non-negotiable: No actual migration of local working project or production. Dry-run/disposable fixture only without separately approved owner mapping/backup.
- Parent DoD: M01/M02 including fault at every phase, dirty/untracked/unpushed and new post-cutover work preserved.

### WS-11.01 — B14 / Migration cutover và rollback

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Inventory source refs/index/status/untracked/ignored/LFS/submodule, accounts/roles, tasks/settings, schedules, conversation journals, approvals and receipts; checksum manifest redacted.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No actual migration of local working project or production. Dry-run/disposable fixture only without separately approved owner mapping/backup. No unrelated refactor, no production changes.
- **Deliverable / check:** A small committed contract/inventory or implementation slice with actual file:function, fields and invariants, consumers and unresolved decisions. A prose-only note is insufficient if requirement calls for runtime enforcement; link downstream adapter cards. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-11.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-11.02 — B14 / Migration cutover và rollback

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Admin choose legacy owner and workspace mapping explicitly, other users clone approved branches; identify unknown owner records; no last-login assumption.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No actual migration of local working project or production. Dry-run/disposable fixture only without separately approved owner mapping/backup. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-11.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-11.03 — B14 / Migration cutover và rollback

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Dry-run migration validates disk/quota, root paths, repo identity and task scripts; reports all changes/no mutation; require explicit confirmation and migration lock.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No actual migration of local working project or production. Dry-run/disposable fixture only without separately approved owner mapping/backup. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-11.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-11.04 — B14 / Migration cutover và rollback

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Consistent backup SQLite + journals/Git/index/worktree/native state, verify restore in disposable target; private data access restricted and retention.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No actual migration of local working project or production. Dry-run/disposable fixture only without separately approved owner mapping/backup. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-11.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-11.05 — B14 / Migration cutover và rollback

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Provision new roots beside old source, verify hashes/HEAD/project IDs, preserve dirty/untracked/stash/unpushed; never blanket chown/delete legacy directory.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No actual migration of local working project or production. Dry-run/disposable fixture only without separately approved owner mapping/backup. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-11.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-11.06 — B14 / Migration cutover và rollback

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Drain active tasks/runs, reconcile native UNKNOWN or hold unbound read-only; no concurrent legacy and new writer; save cutover intent CAS.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No actual migration of local working project or production. Dry-run/disposable fixture only without separately approved owner mapping/backup. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-11.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-11.07 — B14 / Migration cutover và rollback

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Migrate binding and grants only with provenance; keep historical data read-only if ambiguous; schedules and remote clients rebind explicit; provider state revalidated.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No actual migration of local working project or production. Dry-run/disposable fixture only without separately approved owner mapping/backup. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-11.07` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-11.08 — B14 / Migration cutover và rollback

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Verify before/after counts/hashes/role/port/catalog and owner-safe workflows, enable canary; journal each boundary for restart recovery.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No actual migration of local working project or production. Dry-run/disposable fixture only without separately approved owner mapping/backup. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-11.08` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-11.09 — B14 / Migration cutover và rollback

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Rollback preserve new changes and history, export/reconcile rather than restoring stale DB over new writes; restore old mode only after safe quiesce and explicit review.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No actual migration of local working project or production. Dry-run/disposable fixture only without separately approved owner mapping/backup. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-11.09` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-12 — Quota, backup, retention, vận hành

- Batch: B14. Dependencies (master): WS-01/06/10; P0 minimum capacity/backup.
- Source lookup: `deploy manager; broker/runtime health; audit`. (verify actual HEAD). Master: §3–5, §15–19; exact WS-12 heading in §14.
- Non-negotiable: Quota/GC/backup cannot delete active/unknown or private evidence; retention and restore must be provable.
- Parent DoD: Mandatory disk/quota and backup/restore gates PASS; no active/unknown cleanup; optional optimizations can remain P1.

### WS-12.01 — B14 / Quota, backup, retention, vận hành

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Define defaults and admin override CPU/RAM/PID/disk/inode, workspace/repo/executor count and concurrent task/AI/provider limits; enforce admission before allocation.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Quota/GC/backup cannot delete active/unknown or private evidence; retention and restore must be provable. No unrelated refactor, no production changes.
- **Deliverable / check:** A small committed contract/inventory or implementation slice with actual file:function, fields and invariants, consumers and unresolved decisions. A prose-only note is insufficient if requirement calls for runtime enforcement; link downstream adapter cards. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-12.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-12.02 — B14 / Quota, backup, retention, vận hành

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Fair queue per owner/workspace with global bounds, cancel and retry backoff; no starvation by one user; expose queued vs running vs resource blocked.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Quota/GC/backup cannot delete active/unknown or private evidence; retention and restore must be provable. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-12.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-12.03 — B14 / Quota, backup, retention, vận hành

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Disk reporting separate Git objects/LFS/worktrees/runtime/build/cache; warn before full, reserve capacity for receipt/journal and rollback.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Quota/GC/backup cannot delete active/unknown or private evidence; retention and restore must be provable. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-12.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-12.04 — B14 / Quota, backup, retention, vận hành

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Idle executor policy only stop known idle and safe; no active/unknown cleanup; persistent tree and state survive.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Quota/GC/backup cannot delete active/unknown or private evidence; retention and restore must be provable. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-12.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-12.05 — B14 / Quota, backup, retention, vận hành

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Retention per owner/workspace/artifact class, protected native evidence and audit; preview GC/prune and exclude unresolved operations.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Quota/GC/backup cannot delete active/unknown or private evidence; retention and restore must be provable. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-12.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-12.06 — B14 / Quota, backup, retention, vận hành

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Backup/restore encrypted or access-controlled, incremental where safe; consistency of Git refs + dirty tree + identity/journal + native receipts; restore drill.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Quota/GC/backup cannot delete active/unknown or private evidence; retention and restore must be provable. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-12.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-12.07 — B14 / Quota, backup, retention, vận hành

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Metrics scoped queue latency, failures, executor restarts, storage, cache hit, permission denials and reconciliation; safe redacted audit, no secret values.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Quota/GC/backup cannot delete active/unknown or private evidence; retention and restore must be provable. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-12.07` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-12.08 — B14 / Quota, backup, retention, vận hành

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Operator runbook for disk full, executor crash, Git lock, orphan, revoke user, restore, version upgrade; tests quota and backup failure.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Quota/GC/backup cannot delete active/unknown or private evidence; retention and restore must be provable. No unrelated refactor, no production changes.
- **Deliverable / check:** A bounded evidence/report or operator doc change tied to exact SHA and observations; explicitly list gaps. Do not mark related runtime work implemented by documentation alone. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-12.08` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-13 — Final release gate

- Batch: B15. Dependencies (master): WS-01–12, WS-T01–14, WS-AI01–14.
- Source lookup: `CI workflows; deploy/docker docs; Master Plan`. (verify actual HEAD). Master: §3–5, §15–19; exact WS-13 heading in §14.
- Non-negotiable: No release by coder self-approval; all mandatory evidence and owner acceptance or LIVE_PENDING.
- Parent DoD: 37 mandatory cases plus all detailed regression gates PASS; owner actual workflow accepted; no critical/high isolation/data-loss issue; no unverified production enable.

### WS-13.01 — B15 / Final release gate

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Build coverage mapping every P0 ID/subtask and acceptance case to source SHA/test/job; verify no missing route inventory or unsupported claimed feature.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No release by coder self-approval; all mandatory evidence and owner acceptance or LIVE_PENDING. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-13.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-13.02 — B15 / Final release gate

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Run integrated Go/Python/JS suite and race checks on exact final revision; fix failures rather than mark known issue PASS; release checksums/package versions.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No release by coder self-approval; all mandatory evidence and owner acceptance or LIVE_PENDING. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-13.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-13.03 — B15 / Final release gate

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Build actual Docker image pinned SHA; run disposable real multi-user/workspace scenario, executor negative isolation and no-fallback checks.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No release by coder self-approval; all mandatory evidence and owner acceptance or LIVE_PENDING. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-13.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-13.04 — B15 / Final release gate

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Run migration/rollback, schedule/remote/secret, long-running AI/cache and actual approved owner task fixtures; keep provider/host live status separate.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No release by coder self-approval; all mandatory evidence and owner acceptance or LIVE_PENDING. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-13.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-13.05 — B15 / Final release gate

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Measure source isolation and performance baseline (disk, task start latency, concurrent throughput, cache prefix, recollect count); report evidence not assumed thresholds.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No release by coder self-approval; all mandatory evidence and owner acceptance or LIVE_PENDING. No unrelated refactor, no production changes.
- **Deliverable / check:** A bounded evidence/report or operator doc change tied to exact SHA and observations; explicitly list gaps. Do not mark related runtime work implemented by documentation alone. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-13.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-13.06 — B15 / Final release gate

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Verify single-user and trusted legacy unchanged, upgrade compatibility and rollback docs; ensure no untrusted production override.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No release by coder self-approval; all mandatory evidence and owner acceptance or LIVE_PENDING. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-13.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-13.07 — B15 / Final release gate

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Review open defects and gate sign-off owner/admin; enable opt-in only if all mandatory acceptance PASS, record exact revision/image digest and limitations.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No release by coder self-approval; all mandatory evidence and owner acceptance or LIVE_PENDING. No unrelated refactor, no production changes.
- **Deliverable / check:** A bounded evidence/report or operator doc change tied to exact SHA and observations; explicitly list gaps. Do not mark related runtime work implemented by documentation alone. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-13.07` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-T01 — Task catalog per workspace

- Batch: B07. Dependencies (master): WS-01/04/10.
- Source lookup: `workspace_tasks.go; internal/tasks loader`. (verify actual HEAD). Master: §6, §15, §18; exact WS-T01 heading in §14.
- Non-negotiable: Read tasks.json and settings of bound source only; preserve existing JSONC support.
- Parent DoD: Catalog returns only correct workspace definitions; unchanged legacy tasks still load.

### WS-T01.01 — B07 / Task catalog per workspace

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Resolve root and read .vscode/tasks.json in authorized workspace, reuse JSONC parser and current feature support.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Read tasks.json and settings of bound source only; preserve existing JSONC support. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T01.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T01.02 — B07 / Task catalog per workspace

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Catalog key workspace_id/generation + definition digest and root mapping, not global cache; bound size/parser errors.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Read tasks.json and settings of bound source only; preserve existing JSONC support. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T01.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T01.03 — B07 / Task catalog per workspace

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Include task list metadata label/group/detail/root/branch/head hint/catalog commitment; skip missing catalog gracefully.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Read tasks.json and settings of bound source only; preserve existing JSONC support. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T01.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T01.04 — B07 / Task catalog per workspace

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Invalidate cache after file edit, checkout/merge, settings change or drift; branch switch reload only affected catalog.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Read tasks.json and settings of bound source only; preserve existing JSONC support. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T01.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T01.05 — B07 / Task catalog per workspace

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Handle invalid/duplicate labels and unsupported types per current parser; isolate bad catalog to affected workspace.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Read tasks.json and settings of bound source only; preserve existing JSONC support. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T01.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T01.06 — B07 / Task catalog per workspace

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Test identical labels with different command/cwd across two branches, missing/invalid JSONC and stale list.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Read tasks.json and settings of bound source only; preserve existing JSONC support. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T01.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-T02 — Stable scoped task identity

- Batch: B07. Dependencies (master): WS-T01 + WS-01.
- Source lookup: `workspace_tasks.go; remote_access_task_pages.go; remote_access_task_prepare.go`. (verify actual HEAD). Master: §6, §15, §18; exact WS-T02 heading in §14.
- Non-negotiable: No lookup by global label or unscoped numeric ID. Stale digest refuses execution.
- Parent DoD: Old card cannot start new definition or other branch; existing local task IDs continue.

### WS-T02.01 — B07 / Stable scoped task identity

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Define opaque composite task reference including workspace/root/definition identity, retain legacy numeric IDs only within explicit local scope.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No lookup by global label or unscoped numeric ID. Stale digest refuses execution. No unrelated refactor, no production changes.
- **Deliverable / check:** A small committed contract/inventory or implementation slice with actual file:function, fields and invariants, consumers and unresolved decisions. A prose-only note is insufficient if requirement calls for runtime enforcement; link downstream adapter cards. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T02.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T02.02 — B07 / Stable scoped task identity

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Detect hash collisions; never use label/numeric ID alone as authority or resolve from all roots.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No lookup by global label or unscoped numeric ID. Stale digest refuses execution. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T02.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T02.03 — B07 / Stable scoped task identity

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Bind list page/preview/selection commitment to exact definition digest and generation.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No lookup by global label or unscoped numeric ID. Stale digest refuses execution. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T02.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T02.04 — B07 / Stable scoped task identity

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Extend start request and audit/session metadata with scoped task reference; validate current catalog before dispatch.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No lookup by global label or unscoped numeric ID. Stale digest refuses execution. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T02.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T02.05 — B07 / Stable scoped task identity

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Reject stale card or foreign root with structured reason; no silent remap to identical label.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No lookup by global label or unscoped numeric ID. Stale digest refuses execution. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T02.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T02.06 — B07 / Stable scoped task identity

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Test same task ID/label two workspaces, stale digest, concurrent edits and local compatibility.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No lookup by global label or unscoped numeric ID. Stale digest refuses execution. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T02.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-T03 — Variables, shell/process, cwd & env

- Batch: B07. Dependencies (master): WS-T01/02; WS-10 namespace.
- Source lookup: `internal/tasks/variables.go; task_variables.go; inputs and execution resolver`. (verify actual HEAD). Master: §6, §15, §18; exact WS-T03 heading in §14.
- Non-negotiable: Preserve shell/process semantics; no string rewrite of arbitrary shell or daemon env injection.
- Parent DoD: Same tasks.json works without rewrite for supported relative paths/variables; no foreign editor/root or daemon env leakage.

### WS-T03.01 — B07 / Variables, shell/process, cwd & env

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Inventory current supported variables and platform/shell options; compatibility matrix existing vs new executor.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Preserve shell/process semantics; no string rewrite of arbitrary shell or daemon env injection. No unrelated refactor, no production changes.
- **Deliverable / check:** A small committed contract/inventory or implementation slice with actual file:function, fields and invariants, consumers and unresolved decisions. A prose-only note is insufficient if requirement calls for runtime enforcement; link downstream adapter cards. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T03.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T03.02 — B07 / Variables, shell/process, cwd & env

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Resolve workspaceFolder/Basename/named root, relativeFile/file/dirname, editor selection/cursor and config from exact authorized root.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Preserve shell/process semantics; no string rewrite of arbitrary shell or daemon env injection. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T03.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T03.03 — B07 / Variables, shell/process, cwd & env

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Resolve input values and workflow dependencies with existing validation/escaping; preserve shell vs process argv semantics and Unicode/spaces.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Preserve shell/process semantics; no string rewrite of arbitrary shell or daemon env injection. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T03.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T03.04 — B07 / Variables, shell/process, cwd & env

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Translate host paths only through typed mappings; validate cwd/symlink and file scope; deny unsupported absolute host path with reason.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Preserve shell/process semantics; no string rewrite of arbitrary shell or daemon env injection. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T03.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T03.05 — B07 / Variables, shell/process, cwd & env

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Build env from executor profile + task env + allowed overrides, not daemon environment; protect reserved metadata/control vars.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Preserve shell/process semantics; no string rewrite of arbitrary shell or daemon env injection. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T03.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T03.06 — B07 / Variables, shell/process, cwd & env

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Run fixtures Linux shell/process, quoting/injection, relative path, env/config/input, unsupported paths; reuse existing parser tests.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Preserve shell/process semantics; no string rewrite of arbitrary shell or daemon env injection. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T03.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-T04 — Immutable task admission & process identity

- Batch: B07. Dependencies (master): WS-T02/03; WS-07/10.
- Source lookup: `server.go; shared_sessions.go; broker protocol`. (verify actual HEAD). Master: §6, §15, §18; exact WS-T04 heading in §14.
- Non-negotiable: Persist exact intent before side effect. Lost start response is UNKNOWN, not permission to start again.
- Parent DoD: One start per admitted operation; no redirect after UI switch, restart or changed task.

### WS-T04.01 — B07 / Immutable task admission & process identity

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Define TaskExecutionBinding fields per §15 and immutable resolved execution spec; capture catalog/settings/approval revision and expected generation.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Persist exact intent before side effect. Lost start response is UNKNOWN, not permission to start again. No unrelated refactor, no production changes.
- **Deliverable / check:** A small committed contract/inventory or implementation slice with actual file:function, fields and invariants, consumers and unresolved decisions. A prose-only note is insufficient if requirement calls for runtime enforcement; link downstream adapter cards. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T04.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T04.02 — B07 / Immutable task admission & process identity

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Start request resolves live owner/role and stale catalog, validates inputs/secret refs and lease before process launch.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Persist exact intent before side effect. Lost start response is UNKNOWN, not permission to start again. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T04.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T04.03 — B07 / Immutable task admission & process identity

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Persist operation intent and idempotency key; executor receives trusted descriptor and typed spec, returns process/run identity.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Persist exact intent before side effect. Lost start response is UNKNOWN, not permission to start again. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T04.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T04.04 — B07 / Immutable task admission & process identity

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Recheck binding and approval immediately before dispatch; if unknown start result do not dispatch second time.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Persist exact intent before side effect. Lost start response is UNKNOWN, not permission to start again. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T04.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T04.05 — B07 / Immutable task admission & process identity

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Store process metadata with workspace, branch/head at start, log/artifact IDs; Stop/Resume exact execution and live RBAC.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Persist exact intent before side effect. Lost start response is UNKNOWN, not permission to start again. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T04.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T04.06 — B07 / Immutable task admission & process identity

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Test double-click/retry, crash before/after process start, UI switch, stale generation and revoked owner.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Persist exact intent before side effect. Lost start response is UNKNOWN, not permission to start again. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T04.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-T05 — Workflow/DAG semantics

- Batch: B07. Dependencies (master): WS-T01–04.
- Source lookup: `internal/tasks/workflow.go; workflow_execution.go; task_secrets.go`. (verify actual HEAD). Master: §6, §15, §18; exact WS-T05 heading in §14.
- Non-negotiable: All DAG nodes use same captured scope. Resource/secret checks cannot be bypassed by dependency.
- Parent DoD: Whole DAG executes intended source and outputs; no mixed branch steps or unauthorized dependency.

### WS-T05.01 — B07 / Workflow/DAG semantics

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Compile root and dependencies from same validated catalog snapshot; preserve dependsOn/order, cycle detection and input aggregation.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve All DAG nodes use same captured scope. Resource/secret checks cannot be bypassed by dependency. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T05.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T05.02 — B07 / Workflow/DAG semantics

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Propagate immutable workspace binding and per-step IDs; output refs and env values scoped to workflow run.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve All DAG nodes use same captured scope. Resource/secret checks cannot be bypassed by dependency. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T05.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T05.03 — B07 / Workflow/DAG semantics

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Maintain sequence/parallel/failure/cancel semantics, bounded logs/output and step-level permissions; no fallback to current global task list.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve All DAG nodes use same captured scope. Resource/secret checks cannot be bypassed by dependency. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T05.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T05.04 — B07 / Workflow/DAG semantics

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Aggregate secret references and external resource requirements for all DAG nodes; validate independently before sensitive step.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve All DAG nodes use same captured scope. Resource/secret checks cannot be bypassed by dependency. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T05.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T05.05 — B07 / Workflow/DAG semantics

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Handle catalog or source drift after workflow start via captured spec and safe source lease/revalidation; pause if incompatible.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve All DAG nodes use same captured scope. Resource/secret checks cannot be bypassed by dependency. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T05.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T05.06 — B07 / Workflow/DAG semantics

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Test duplicate labels in other branch, dependency failure, parallel output collision, cancel/restart and secret revocation.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve All DAG nodes use same captured scope. Resource/secret checks cannot be bypassed by dependency. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T05.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-T06 — Task UI/history/log/control

- Batch: B08. Dependencies (master): WS-T02/04/05; WS-08.
- Source lookup: `web/featuremods task UI; session metadata and WebSocket`. (verify actual HEAD). Master: §6, §15, §18; exact WS-T06 heading in §14.
- Non-negotiable: Running tab retains binding and exact session; do not redirect on UI switch.
- Parent DoD: User can run and control simultaneous tasks independently, without UI-induced routing changes.

### WS-T06.01 — B08 / Task UI/history/log/control

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Display active workspace and task catalog, refresh, search/group, task inputs/preview and branch/head badge.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Running tab retains binding and exact session; do not redirect on UI switch. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T06.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T06.02 — B08 / Task UI/history/log/control

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Running task tabs freeze original workspace; workspace selector changes view only; display queue/busy/executor/stale reasons.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Running tab retains binding and exact session; do not redirect on UI switch. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T06.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T06.03 — B08 / Task UI/history/log/control

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** List histories paginated by owner/project/workspace, exact task run and definition digest; protect output and artifacts.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Running tab retains binding and exact session; do not redirect on UI switch. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T06.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T06.04 — B08 / Task UI/history/log/control

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Reconnect WebSocket using execution ID and live permission; resize/input/stop only exact session; revoke stops new access.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Running tab retains binding and exact session; do not redirect on UI switch. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T06.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T06.05 — B08 / Task UI/history/log/control

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Preserve old task UI local; draft input keyed by workspace/task/catalog, invalidate incompatible stale draft.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Running tab retains binding and exact session; do not redirect on UI switch. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T06.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T06.06 — B08 / Task UI/history/log/control

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** UI tests switch mid-run, two same-label tasks, refresh, lost connection/reconnect/stop and denied foreign access.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Running tab retains binding and exact session; do not redirect on UI switch. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T06.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-T07 — Schedules and Git triggers

- Batch: B08. Dependencies (master): WS-T04/05; WS-07/10.
- Source lookup: `schedule_model.go; schedule_runtime.go`. (verify actual HEAD). Master: §6, §15, §18; exact WS-T07 heading in §14.
- Non-negotiable: Schedule uses durable owner/workspace and explicit trigger policy, never last UI selection.
- Parent DoD: Schedule runs exact declared target or pauses with actionable reason, never fallback daemon.

### WS-T07.01 — B08 / Schedules and Git triggers

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Add durable schedule owner/project/workspace/task ref, timezone, trigger policy and branch follow vs pinned commit; migrate old schedules paused until mapping.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Schedule uses durable owner/workspace and explicit trigger policy, never last UI selection. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T07.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T07.02 — B08 / Schedules and Git triggers

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Resolve live user/role and current executor at trigger, never last UI selection; task command/cwd from scoped source.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Schedule uses durable owner/workspace and explicit trigger policy, never last UI selection. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T07.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T07.03 — B08 / Schedules and Git triggers

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Git pull trigger validates declared repo/branch and safe pull conditions, uses lease and explicit policy; no unrelated workspace changes.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Schedule uses durable owner/workspace and explicit trigger policy, never last UI selection. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T07.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T07.04 — B08 / Schedules and Git triggers

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Persist trigger occurrence ID, attempt and execution binding; handle duplicate trigger/restart/retry without duplicate start.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Schedule uses durable owner/workspace and explicit trigger policy, never last UI selection. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T07.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T07.05 — B08 / Schedules and Git triggers

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Respect source drift, disabled/missing workspace, revoked owner, resource and secret policy; prohibit unauthorized unattended deploy.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Schedule uses durable owner/workspace and explicit trigger policy, never last UI selection. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T07.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T07.06 — B08 / Schedules and Git triggers

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Test scheduled task and command across two workspaces, OR triggers, Git trigger, timezone/restart and manual start distinction.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Schedule uses durable owner/workspace and explicit trigger policy, never last UI selection. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T07.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-T08 — Remote task execution

- Batch: B08. Dependencies (master): WS-T01–05; remote permission contract.
- Source lookup: `remote_access_tasks_preview.go; remote_access_task_pages.go; remote_access_task_prepare.go; remote_access_task_run.go; remote_access_long_task.go; remote_access_task_workflow.go`. (verify actual HEAD). Master: §6, §15, §18; exact WS-T08 heading in §14.
- Non-negotiable: Do not alter E2EE or live auth protections. Old client missing binding fails closed.
- Parent DoD: Remote tasks run same validated scope as local UI; no E2EE/permission regression.

### WS-T08.01 — B08 / Remote task execution

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Inventory remote list/preview/short/long/DAG actions and capability versions; add workspace identity to authenticated selection.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Do not alter E2EE or live auth protections. Old client missing binding fails closed. No unrelated refactor, no production changes.
- **Deliverable / check:** A small committed contract/inventory or implementation slice with actual file:function, fields and invariants, consumers and unresolved decisions. A prose-only note is insufficient if requirement calls for runtime enforcement; link downstream adapter cards. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T08.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T08.02 — B08 / Remote task execution

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Bind pagination/task definition digest and preparation token to owner/project/workspace/generation and exact task spec.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Do not alter E2EE or live auth protections. Old client missing binding fails closed. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T08.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T08.03 — B08 / Remote task execution

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Route short and long runners through same executor/admission; no direct exec fallback; preserve E2EE and live Portal authorization.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Do not alter E2EE or live auth protections. Old client missing binding fails closed. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T08.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T08.04 — B08 / Remote task execution

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Check current workspace and role/approved native key at preparation/start/step/control, no implicit authorization by preview.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Do not alter E2EE or live auth protections. Old client missing binding fails closed. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T08.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T08.05 — B08 / Remote task execution

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Backward compatibility: negotiate scope, old clients only safe unambiguous legacy mode, reject multi-source requests missing binding.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Do not alter E2EE or live auth protections. Old client missing binding fails closed. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T08.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T08.06 — B08 / Remote task execution

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Test stale pagination/preview, revoke during stream, wrong workspace, old client, executor down and correct cancel.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Do not alter E2EE or live auth protections. Old client missing binding fails closed. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T08.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-T09 — AI sử dụng task

- Batch: B13. Dependencies (master): WS-T04/05 + WS-AI02/08.
- Source lookup: `agent tool registry; existing approved command/task lanes`. (verify actual HEAD). Master: §6, §15, §18; exact WS-T09 heading in §14.
- Non-negotiable: Do not invent task.run tool or use arbitrary shell as fallback. Reuse supported authorized lane.
- Parent DoD: AI can invoke only authorized supported task lane on its bound workspace; if capability unavailable it is explicit.

### WS-T09.01 — B13 / AI sử dụng task

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Inventory actual advertised AI capabilities and task execution entrypoints; do not assume an existing task.run provider tool.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Do not invent task.run tool or use arbitrary shell as fallback. Reuse supported authorized lane. No unrelated refactor, no production changes.
- **Deliverable / check:** A small committed contract/inventory or implementation slice with actual file:function, fields and invariants, consumers and unresolved decisions. A prose-only note is insufficient if requirement calls for runtime enforcement; link downstream adapter cards. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T09.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T09.02 — B13 / AI sử dụng task

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Expose supported task selection/preview under conversation workspace; typed stable task ref and digest, not label shell substitution.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Do not invent task.run tool or use arbitrary shell as fallback. Reuse supported authorized lane. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T09.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T09.03 — B13 / AI sử dụng task

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Route execution through same admission/resource/secret gates and explicit owner approval as UI; no automatic elevation from COLLECT.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Do not invent task.run tool or use arbitrary shell as fallback. Reuse supported authorized lane. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T09.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T09.04 — B13 / AI sử dụng task

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Canonical result records task_run_id/workspace binding/status/output digest and known/unknown distinction.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Do not invent task.run tool or use arbitrary shell as fallback. Reuse supported authorized lane. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T09.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T09.05 — B13 / AI sử dụng task

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Reuse existing receipt delivery, Auto Feedback/Continue, cancellation and recovery; no replay of task with unknown side effects.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Do not invent task.run tool or use arbitrary shell as fallback. Reuse supported authorized lane. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T09.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T09.06 — B13 / AI sử dụng task

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Test AI same-label selection, forbidden deploy, stale catalog, provider tool rejection and correct task receipt.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Do not invent task.run tool or use arbitrary shell as fallback. Reuse supported authorized lane. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T09.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-T10 — Script compatibility & toolchain

- Batch: B09. Dependencies (master): WS-10; WS-T03.
- Source lookup: `deploy profiles; task execution adapters`. (verify actual HEAD). Master: §6, §15, §18; exact WS-T10 heading in §14.
- Non-negotiable: No actual host Docker socket, production script execution or global path mount. Unsupported absolute path explicitly reported.
- Parent DoD: Relative and supported /workspace scripts pass; each incompatible real script has tracked mitigation/owner acceptance.

### WS-T10.01 — B09 / Script compatibility & toolchain

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Collect real tasks.json and script inventory per project; classify relative/VS Code variables, /workspace, host absolute, dependency/toolchain, Docker/SSH/deploy.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No actual host Docker socket, production script execution or global path mount. Unsupported absolute path explicitly reported. No unrelated refactor, no production changes.
- **Deliverable / check:** A small committed contract/inventory or implementation slice with actual file:function, fields and invariants, consumers and unresolved decisions. A prose-only note is insufficient if requirement calls for runtime enforcement; link downstream adapter cards. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T10.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T10.02 — B09 / Script compatibility & toolchain

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Provide stable executor /workspace, HOME/tmp and PATH profile; verify Git metadata and current tools (Python/Go/Java/Nim etc. only as project requires).
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No actual host Docker socket, production script execution or global path mount. Unsupported absolute path explicitly reported. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T10.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T10.03 — B09 / Script compatibility & toolchain

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Separate build/dist/target/artifacts/temp/venv per workspace/run; approved immutable or concurrent-safe dependency download caches.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No actual host Docker socket, production script execution or global path mount. Unsupported absolute path explicitly reported. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T10.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T10.04 — B09 / Script compatibility & toolchain

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Handle Docker build via allowed builder API/profile, namespace Compose/container/volume/port, no unrestricted host socket.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No actual host Docker socket, production script execution or global path mount. Unsupported absolute path explicitly reported. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T10.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T10.05 — B09 / Script compatibility & toolchain

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Document host absolute path incompatibilities and explicit adapter or script migration; no blind rewrite or mounting foreign roots.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No actual host Docker socket, production script execution or global path mount. Unsupported absolute path explicitly reported. No unrelated refactor, no production changes.
- **Deliverable / check:** A bounded evidence/report or operator doc change tied to exact SHA and observations; explicitly list gaps. Do not mark related runtime work implemented by documentation alone. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T10.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T10.06 — B09 / Script compatibility & toolchain

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Run unchanged real safe build/test scripts in two workspaces, verify correct branch output and no cross-write.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No actual host Docker socket, production script execution or global path mount. Unsupported absolute path explicitly reported. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T10.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-T11 — Resource locks and deployment

- Batch: B09. Dependencies (master): WS-07/10; WS-T04/05.
- Source lookup: `task policy; resource registry; deployment approvals`. (verify actual HEAD). Master: §6, §15, §18; exact WS-T11 heading in §14.
- Non-negotiable: Resource/approval enforcement from trusted server policy, not removable task JSON.
- Parent DoD: Shared target safety independent of source separation; no branch-edit bypass of required approval.

### WS-T11.01 — B09 / Resource locks and deployment

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Admin define resource IDs for shared targets (deployment, DB, service, port, mutable output); canonical identity and ACL.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Resource/approval enforcement from trusted server policy, not removable task JSON. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T11.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T11.02 — B09 / Resource locks and deployment

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Classify arbitrary scripts as potentially mutating; require trusted execution profile for resource-sensitive operations.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Resource/approval enforcement from trusted server policy, not removable task JSON. No unrelated refactor, no production changes.
- **Deliverable / check:** A small committed contract/inventory or implementation slice with actual file:function, fields and invariants, consumers and unresolved decisions. A prose-only note is insufficient if requirement calls for runtime enforcement; link downstream adapter cards. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T11.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T11.03 — B09 / Resource locks and deployment

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Bind task/step/resource lease to owner/workspace/run and exact target; ordered acquisition, timeout, fencing and UNKNOWN reconcile.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Resource/approval enforcement from trusted server policy, not removable task JSON. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T11.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T11.04 — B09 / Resource locks and deployment

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Keep existing taskdeckApproval deploy checks; task-controlled JSON cannot remove server-mandatory policy, optional resource declarations only narrow/add requirements.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Resource/approval enforcement from trusted server policy, not removable task JSON. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T11.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T11.05 — B09 / Resource locks and deployment

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Deploy references approved artifact digest and target; no auto production deploy; distinguish build vs deploy privileges.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Resource/approval enforcement from trusted server policy, not removable task JSON. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T11.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T11.06 — B09 / Resource locks and deployment

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Test conflicting deployment/resource queues, independent target parallelism, policy tampering, revoke/cancel/unknown.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Resource/approval enforcement from trusted server policy, not removable task JSON. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T11.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-T12 — Task secrets

- Batch: B09. Dependencies (master): WS-T04/05/11; WS-10.
- Source lookup: `task_secrets.go; shared auth; executor env`. (verify actual HEAD). Master: §6, §15, §18; exact WS-T12 heading in §14.
- Non-negotiable: Never output plaintext secret, provider key or inherited daemon env. Preserve revocation.
- Parent DoD: No unauthorized secret delivery; existing valid local secret workflow preserved.

### WS-T12.01 — B09 / Task secrets

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Map secret reference to owner/project/workspace/profile/target permissions; no plaintext in catalog, preview, journal or API.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Never output plaintext secret, provider key or inherited daemon env. Preserve revocation. No unrelated refactor, no production changes.
- **Deliverable / check:** A small committed contract/inventory or implementation slice with actual file:function, fields and invariants, consumers and unresolved decisions. A prose-only note is insufficient if requirement calls for runtime enforcement; link downstream adapter cards. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T12.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T12.02 — B09 / Task secrets

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Authorize at start and sensitive dependency dispatch; ensure independent secret use vs task execution roles.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Never output plaintext secret, provider key or inherited daemon env. Preserve revocation. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T12.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T12.03 — B09 / Task secrets

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Inject minimal secret into correct executor/run via protected channel and short lifetime; no daemon-wide env or other owner HOME.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Never output plaintext secret, provider key or inherited daemon env. Preserve revocation. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T12.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T12.04 — B09 / Task secrets

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Redact stdout/log/debug and errors where possible; document arbitrary script can read a secret it is explicitly allowed to use.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Never output plaintext secret, provider key or inherited daemon env. Preserve revocation. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T12.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T12.05 — B09 / Task secrets

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Revocation blocks new dispatch, reconcile running process, avoid promise to recall bytes already exposed; audit safe metadata.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Never output plaintext secret, provider key or inherited daemon env. Preserve revocation. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T12.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T12.06 — B09 / Task secrets

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Test denied/allowed reference, dependency secret, stale approval, other workspace/owner, env override and redaction.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Never output plaintext secret, provider key or inherited daemon env. Preserve revocation. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T12.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-T13 — Compatibility regression

- Batch: B15. Dependencies (master): WS-T01–12.
- Source lookup: `existing tasks tests; user safe fixture inventory`. (verify actual HEAD). Master: §6, §15, §18; exact WS-T13 heading in §14.
- Non-negotiable: Do not rewrite owner scripts or claim every task compatible without evidence.
- Parent DoD: Existing supported tasks pass or explicit approved migration; no untracked compatibility gap.

### WS-T13.01 — B15 / Compatibility regression

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Collect current parser/task/workflow/variables/secret/schedule/remote regression cases and map to new resolver tests.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Do not rewrite owner scripts or claim every task compatible without evidence. No unrelated refactor, no production changes.
- **Deliverable / check:** A small committed contract/inventory or implementation slice with actual file:function, fields and invariants, consumers and unresolved decisions. A prose-only note is insufficient if requirement calls for runtime enforcement; link downstream adapter cards. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T13.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T13.02 — B15 / Compatibility regression

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Create representative branch-specific catalogs plus real safe task scripts, dependency output, path and toolchain cases.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Do not rewrite owner scripts or claim every task compatible without evidence. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T13.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T13.03 — B15 / Compatibility regression

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Run unchanged local and trusted legacy flows, compare command/cwd/env/output; record deliberate differences.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Do not rewrite owner scripts or claim every task compatible without evidence. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T13.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T13.04 — B15 / Compatibility regression

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Test existing API/UI client compatibility and missing workspace scope behavior; no silent fallback.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Do not rewrite owner scripts or claim every task compatible without evidence. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T13.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T13.05 — B15 / Compatibility regression

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Document project-specific migration checklist and unsupported capabilities; get approval for script changes where required.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Do not rewrite owner scripts or claim every task compatible without evidence. No unrelated refactor, no production changes.
- **Deliverable / check:** A bounded evidence/report or operator doc change tied to exact SHA and observations; explicitly list gaps. Do not mark related runtime work implemented by documentation alone. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T13.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-T14 — Integrated task acceptance

- Batch: B15. Dependencies (master): WS-T01–13; WS-10 real Docker.
- Source lookup: `CI; disposable Docker fixtures`. (verify actual HEAD). Master: §6, §15, §18; exact WS-T14 heading in §14.
- Non-negotiable: Actual Docker and owner safe fixtures are separate gates; mock PASS alone insufficient.
- Parent DoD: All T cases PASS; live actual script compatibility recorded, remaining blockers prevent release.

### WS-T14.01 — B15 / Integrated task acceptance

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Execute T01–T10 in §10 on exact image, two users × two workspaces and concurrent same-owner tasks.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Actual Docker and owner safe fixtures are separate gates; mock PASS alone insufficient. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T14.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T14.02 — B15 / Integrated task acceptance

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Exercise integration branch build while feature tasks continue; same relative path and task label outputs prove scope.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Actual Docker and owner safe fixtures are separate gates; mock PASS alone insufficient. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T14.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T14.03 — B15 / Integrated task acceptance

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Restart browser/broker/executor and trigger schedule/remote; verify exact task/run history and no duplicate execution.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Actual Docker and owner safe fixtures are separate gates; mock PASS alone insufficient. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T14.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T14.04 — B15 / Integrated task acceptance

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Inject stale catalog, lease conflict, executor down, revoked access and resource conflict; inspect process and audit evidence.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Actual Docker and owner safe fixtures are separate gates; mock PASS alone insufficient. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T14.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-T14.05 — B15 / Integrated task acceptance

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Run selected actual user tasks in safe environment and record results/limitations, no production deploy.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Actual Docker and owner safe fixtures are separate gates; mock PASS alone insufficient. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-T14.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-AI01 — Durable conversation binding

- Batch: B10. Dependencies (master): WS-01/03; WS-05.
- Source lookup: `agentchat/store.go; agent_chat_sessions.go; agent_conversations_api.go`. (verify actual HEAD). Master: §7, §15, §18; exact WS-AI01 heading in §14.
- Non-negotiable: Conversation journal owner remains immutable. Rebind is explicit CAS, not UI selection.
- Parent DoD: Every executable conversation has authorized durable binding; historical source remains attributable.

### WS-AI01.01 — B10 / Durable conversation binding

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Add versioned immutable logical binding to session and journal index; separate legacy Workspace path from trusted workspace_id/repo_id/generation.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Conversation journal owner remains immutable. Rebind is explicit CAS, not UI selection. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI01.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI01.02 — B10 / Durable conversation binding

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** New session defaults to selected authorized workspace; backend validates role and project; provider config still owner/project scoped.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Conversation journal owner remains immutable. Rebind is explicit CAS, not UI selection. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI01.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI01.03 — B10 / Durable conversation binding

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** List/filter/rename/archive/restore preserve binding; same conversation open in multiple tabs with CAS; no UI-based global path mutation.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Conversation journal owner remains immutable. Rebind is explicit CAS, not UI selection. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI01.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI01.04 — B10 / Durable conversation binding

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Explicit rebind/fork endpoint checks pending run/tool/receipt/approval and target owner; transition event preserves historical binding.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Conversation journal owner remains immutable. Rebind is explicit CAS, not UI selection. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI01.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI01.05 — B10 / Durable conversation binding

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Migration old sessions explicit mapping, ambiguous unbound read-only; no automatic bind to most recently selected source.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Conversation journal owner remains immutable. Rebind is explicit CAS, not UI selection. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI01.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI01.06 — B10 / Durable conversation binding

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Test parallel conversations, stale revision, missing target, restart, imported session, pending/unknown rebind refusal.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Conversation journal owner remains immutable. Rebind is explicit CAS, not UI selection. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI01.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-AI02 — Shared execution resolver

- Batch: B10. Dependencies (master): WS-AI01; WS-01/10.
- Source lookup: `agent_run_routing.go; agent_run_api.go; agent_chat_messages.go; scheduler entrypoints`. (verify actual HEAD). Master: §7, §15, §18; exact WS-AI02 heading in §14.
- Non-negotiable: Use a common resolver, not global s.Workspace mutation or caller-controlled path.
- Parent DoD: All AI lanes in inventory resolved or fail closed; no global source routing.

### WS-AI02.01 — B10 / Shared execution resolver

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Inventory every Legacy/Unified request, tool admission, provider feedback, background scheduler, native preflight and debug path using s.Workspace/path-derived identity.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Use a common resolver, not global s.Workspace mutation or caller-controlled path. No unrelated refactor, no production changes.
- **Deliverable / check:** A small committed contract/inventory or implementation slice with actual file:function, fields and invariants, consumers and unresolved decisions. A prose-only note is insufficient if requirement calls for runtime enforcement; link downstream adapter cards. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI02.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI02.02 — B10 / Shared execution resolver

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Resolve execution from persisted binding and verified principal; freeze per operation; no request/model-controlled host path.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Use a common resolver, not global s.Workspace mutation or caller-controlled path. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI02.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI02.03 — B10 / Shared execution resolver

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Extend RunSpec/context snapshot/TaskPlan and executor routing to persistent parent workspace and isolated run child; validate correct user repo.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Use a common resolver, not global s.Workspace mutation or caller-controlled path. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI02.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI02.04 — B10 / Shared execution resolver

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Refactor stores/runtime managers/locks keyed by owner/project/workspace, avoid mutating shared Server; preserve provider config owner.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Use a common resolver, not global s.Workspace mutation or caller-controlled path. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI02.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI02.05 — B10 / Shared execution resolver

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Recheck live authority and executor generation before side effects, deny missing/unavailable/foreign, no local default fallback.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Use a common resolver, not global s.Workspace mutation or caller-controlled path. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI02.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI02.06 — B10 / Shared execution resolver

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Test Legacy + Unified identical path different branch, scheduler without UI, forged spec/snapshot, wrong repo, executor failure.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Use a common resolver, not global s.Workspace mutation or caller-controlled path. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI02.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-AI03 — COLLECT/PATCH/UCE/UCC/UCR native routing

- Batch: B11. Dependencies (master): WS-AI02; WS-06/07/10.
- Source lookup: `agent_chat_native_collection.go; agent_chat_collection_flow.go; agent_run_collection.go; agent_run_patch.go; agent_uce_proposal.go`. (verify actual HEAD). Master: §7, §15, §18; exact WS-AI03 heading in §14.
- Non-negotiable: Keep UCE/UCC/UCR, native no-execution/ACK/UNKNOWN and exact mutation identity; no Python PATCH fallback.
- Parent DoD: Native execution never touches other workspace; exact canonical receipt and protocol compatibility.

### WS-AI03.01 — B11 / COLLECT/PATCH/UCE/UCC/UCR native routing

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Route COLLECT parse/validate/queue/run/read observation to exact executor source and scoped runtime; no daemon preflight execution.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Keep UCE/UCC/UCR, native no-execution/ACK/UNKNOWN and exact mutation identity; no Python PATCH fallback. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI03.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI03.02 — B11 / COLLECT/PATCH/UCE/UCC/UCR native routing

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Bind UCC path resolution and package identity to execution scope, validate project/native identity and target relative paths.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Keep UCE/UCC/UCR, native no-execution/ACK/UNKNOWN and exact mutation identity; no Python PATCH fallback. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI03.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI03.03 — B11 / COLLECT/PATCH/UCE/UCC/UCR native routing

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Route PATCH proposal/approval/publication/queue/run/receipt using same binding and workspace lease; check expected generation and file state before write.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Keep UCE/UCC/UCR, native no-execution/ACK/UNKNOWN and exact mutation identity; no Python PATCH fallback. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI03.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI03.04 — B11 / COLLECT/PATCH/UCE/UCC/UCR native routing

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Retain UCE compact grammar, exact search/replace, no Python PATCH fallback; existing denial and no-execution evidence remain authoritative.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Keep UCE/UCC/UCR, native no-execution/ACK/UNKNOWN and exact mutation identity; no Python PATCH fallback. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI03.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI03.05 — B11 / COLLECT/PATCH/UCE/UCC/UCR native routing

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** UCR/COLLECT/PATCH feedback delivery matches original call/attempt/native run/receipt; no receipt synthesized from foreign workspace.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Keep UCE/UCC/UCR, native no-execution/ACK/UNKNOWN and exact mutation identity; no Python PATCH fallback. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI03.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI03.06 — B11 / COLLECT/PATCH/UCE/UCC/UCR native routing

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Support manual and Agent native lanes under same storage/lock boundary, independent permissions and private queue visibility.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Keep UCE/UCC/UCR, native no-execution/ACK/UNKNOWN and exact mutation identity; no Python PATCH fallback. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI03.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI03.07 — B11 / COLLECT/PATCH/UCE/UCC/UCR native routing

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Test identical filename content A/B, stale ref/patch, mixed action scope, lost ACK, executor down, rejected operation did not execute.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Keep UCE/UCC/UCR, native no-execution/ACK/UNKNOWN and exact mutation identity; no Python PATCH fallback. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI03.07` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-AI04 — Evidence, Manifest and reference registry

- Batch: B11. Dependencies (master): WS-AI02/03; WS-06.
- Source lookup: `agent_uce.go; agent_uce_command.go; agent_uce_receipt.go; UCM/UCC resolver and Manifest`. (verify actual HEAD). Master: §7, §15, §18; exact WS-AI04 heading in §14.
- Non-negotiable: Historical evidence remains readable only under policy, not current edit authority. Recollect only targeted stale data.
- Parent DoD: No stale/foreign ref grants edit; current valid evidence reused and Manifest scope correct.

### WS-AI04.01 — B11 / Evidence, Manifest and reference registry

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Inventory reference issuers/recall/archives (C/L/F/path IDs etc. as implemented); include owner/project/workspace/generation and issuing call provenance.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Historical evidence remains readable only under policy, not current edit authority. Recollect only targeted stale data. No unrelated refactor, no production changes.
- **Deliverable / check:** A small committed contract/inventory or implementation slice with actual file:function, fields and invariants, consumers and unresolved decisions. A prose-only note is insufficient if requirement calls for runtime enforcement; link downstream adapter cards. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI04.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI04.02 — B11 / Evidence, Manifest and reference registry

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Bind Manifest runtime/tool capabilities and path mapping to actual executor, not daemon or another branch; avoid repeated help injection.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Historical evidence remains readable only under policy, not current edit authority. Recollect only targeted stale data. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI04.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI04.03 — B11 / Evidence, Manifest and reference registry

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Resolve ref only if current scope and exact evidence/file identity match; detect expired/foreign/drifted ref with actionable typed reason.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Historical evidence remains readable only under policy, not current edit authority. Recollect only targeted stale data. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI04.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI04.04 — B11 / Evidence, Manifest and reference registry

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Preserve historical evidence in journal with source provenance; distinguish read-only historical recall from authority to mutate current source.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Historical evidence remains readable only under policy, not current edit authority. Recollect only targeted stale data. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI04.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI04.05 — B11 / Evidence, Manifest and reference registry

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Invalidate affected refs on source discontinuity, targeted recollect only required ranges/files; retain unchanged refs where existing proof valid.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Historical evidence remains readable only under policy, not current edit authority. Recollect only targeted stale data. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI04.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI04.06 — B11 / Evidence, Manifest and reference registry

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Test same file across workspace, old generation, cross-owner recall, duplicate reference, ordinary commit/no unnecessary COLLECT and bounded evidence.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Historical evidence remains readable only under policy, not current edit authority. Recollect only targeted stale data. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI04.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-AI05 — Source transition & AI checkpoint

- Batch: B12. Dependencies (master): WS-07; WS-AI01–04.
- Source lookup: `conversation binding; Git mutation adapter; continuation journal`. (verify actual HEAD). Master: §7, §15, §18; exact WS-AI05 heading in §14.
- Non-negotiable: Retain old history and receipts, stop conflicting writes, don't auto-replay after generation change.
- Parent DoD: No old-source mutation after switch; ordinary edits don't unnecessarily stop AI or reset cache.

### WS-AI05.01 — B12 / Source transition & AI checkpoint

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** On explicit workspace switch of UI, do nothing to conversation; verify selection event does not alter journal/cache.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Retain old history and receipts, stop conflicting writes, don't auto-replay after generation change. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI05.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI05.02 — B12 / Source transition & AI checkpoint

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** On actual checkout/merge/rebind, stop new conflicting operations at safe boundary; identify active calls, pending approvals/UNKNOWN.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Retain old history and receipts, stop conflicting writes, don't auto-replay after generation change. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI05.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI05.03 — B12 / Source transition & AI checkpoint

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Persist old/new binding and generation transition; current provider reply with old source binding can be retained historical but not execute stale tool.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Retain old history and receipts, stop conflicting writes, don't auto-replay after generation change. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI05.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI05.04 — B12 / Source transition & AI checkpoint

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Invalidate pending unexecuted approvals/packages as necessary, preserve original receipt and no-replay guard; review unknown before transition.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Retain old history and receipts, stop conflicting writes, don't auto-replay after generation change. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI05.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI05.05 — B12 / Source transition & AI checkpoint

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Provide one concise source-change event with refs/affected paths/provenance to AI, preserve goals/decisions/history; request targeted verification.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Retain old history and receipts, stop conflicting writes, don't auto-replay after generation change. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI05.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI05.06 — B12 / Source transition & AI checkpoint

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Resume only with live opt-in, same valid scope/approved target and no blocker; conflict lifecycle visible.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Retain old history and receipts, stop conflicting writes, don't auto-replay after generation change. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI05.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI05.07 — B12 / Source transition & AI checkpoint

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Test direct terminal branch change, in-flight provider response, commit vs lineage change, stale PATCH and rebind without context loss.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Retain old history and receipts, stop conflicting writes, don't auto-replay after generation change. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI05.07` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-AI06 — Context preservation & cache

- Batch: B12/B15. Dependencies (master): WS-AI01/04/05.
- Source lookup: `agent_chat_context_request.go; agent_chat_retry.go; agent_chat_cache_diagnostics.go; contextcompact; PROMPT_CACHE_AFFINITY.md`. (verify actual HEAD). Master: §7, §15, §18; exact WS-AI06 heading in §14.
- Non-negotiable: No preemptive compaction, no per-HEAD cache reset, no new protocol or dynamic repeated instructions.
- Parent DoD: Unrelated user/branch/UI changes cause no prefix churn or compact; actual limit recovery still works; quality preserved.

### WS-AI06.01 — B12 / Context preservation & cache

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Inventory affinity key and accepted window scope; preserve existing provider endpoint/model/config/owner identity and add workspace only where real source binding requires.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No preemptive compaction, no per-HEAD cache reset, no new protocol or dynamic repeated instructions. No unrelated refactor, no production changes.
- **Deliverable / check:** A small committed contract/inventory or implementation slice with actual file:function, fields and invariants, consumers and unresolved decisions. A prose-only note is insufficient if requirement calls for runtime enforcement; link downstream adapter cards. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI06.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI06.02 — B12 / Context preservation & cache

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Keep canonical full history and existing archive/recall/accepted window policy; no compact on UI selection, HEAD/commit, token estimate or cache miss.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No preemptive compaction, no per-HEAD cache reset, no new protocol or dynamic repeated instructions. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI06.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI06.03 — B12 / Context preservation & cache

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Record source transition once only when actual binding changes; retain historical observations with provenance; no per-request dynamic HEAD in stable instruction prefix.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No preemptive compaction, no per-HEAD cache reset, no new protocol or dynamic repeated instructions. No unrelated refactor, no production changes.
- **Deliverable / check:** A bounded evidence/report or operator doc change tied to exact SHA and observations; explicitly list gaps. Do not mark related runtime work implemented by documentation alone. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI06.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI06.04 — B12 / Context preservation & cache

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Keep existing hard-limit recovery and UCE/UCC/UCR projection; local serializer/provider limit only; do not lower quality by stripping evidence.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No preemptive compaction, no per-HEAD cache reset, no new protocol or dynamic repeated instructions. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI06.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI06.05 — B12 / Context preservation & cache

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Define affinity epoch reason for genuine workspace rebind; no cross-owner/source cache identity; maintain stable same-scope request prefix.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No preemptive compaction, no per-HEAD cache reset, no new protocol or dynamic repeated instructions. No unrelated refactor, no production changes.
- **Deliverable / check:** A small committed contract/inventory or implementation slice with actual file:function, fields and invariants, consumers and unresolved decisions. A prose-only note is insufficient if requirement calls for runtime enforcement; link downstream adapter cards. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI06.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI06.06 — B12 / Context preservation & cache

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Add matched synthetic wire-prefix tests, archive/recall and actual limit cases; measure bytes/token usage/recollect counts/cache usage separately, not guarantee provider cache hit.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No preemptive compaction, no per-HEAD cache reset, no new protocol or dynamic repeated instructions. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI06.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI06.07 — B15 / Context preservation & cache

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Run approved long-context live comparison at final gate; report provider/model-specific weighted hit and decision quality without secrets.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No preemptive compaction, no per-HEAD cache reset, no new protocol or dynamic repeated instructions. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI06.07` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-AI07 — Schedulers, AF/AC, retries and recovery

- Batch: B12. Dependencies (master): WS-AI01–05; WS-06/07/10.
- Source lookup: `agent_chat_continuation.go; agent_chat_auto_feedback.go; agent_chat_plan_coordinator.go; agent_run_continuation.go; agent_chat_session_automation.go`. (verify actual HEAD). Master: §7, §15, §18; exact WS-AI07 heading in §14.
- Non-negotiable: Preserve AC/AF repair guards and live consent, never retry unknown, no scheduler fallback.
- Parent DoD: AI continues automatically on own workspace; never needs Send/Resume merely because UI/source selection elsewhere changed.

### WS-AI07.01 — B12 / Schedulers, AF/AC, retries and recovery

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Discover active sessions by durable binding and owner, no dependency on current browser tab or primary root; fairness/concurrency and backoff scoped.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Preserve AC/AF repair guards and live consent, never retry unknown, no scheduler fallback. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI07.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI07.02 — B12 / Schedulers, AF/AC, retries and recovery

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Revalidate Auto Continue/Feedback/Patch/Collection and current provider selection on each admission; pinned + live where required; preserve manual OFF/Cancel.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Preserve AC/AF repair guards and live consent, never retry unknown, no scheduler fallback. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI07.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI07.03 — B12 / Schedulers, AF/AC, retries and recovery

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Keep AC-06/07 acknowledged success ambiguity check and no-work policy, AF-01–09 distinct repair/unlimited and exact-repeat brakes, no generic false blocker.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Preserve AC/AF repair guards and live consent, never retry unknown, no scheduler fallback. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI07.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI07.04 — B12 / Schedulers, AF/AC, retries and recovery

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Route provider hot-switch/retry and canonical unsent feedback to original bound conversation, no duplicate native action or stale response replay.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Preserve AC/AF repair guards and live consent, never retry unknown, no scheduler fallback. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI07.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI07.05 — B12 / Schedulers, AF/AC, retries and recovery

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Recovery after browser/daemon/broker/executor restart: reconcile prepared/sending/acknowledged/unknown states, exact native/process IDs and receipt delivery.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Preserve AC/AF repair guards and live consent, never retry unknown, no scheduler fallback. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI07.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI07.06 — B12 / Schedulers, AF/AC, retries and recovery

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Executor unavailable queues/backoffs safe unsent operations; no fallback; show precise consent/scope/executor/repair reason and next retry.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Preserve AC/AF repair guards and live consent, never retry unknown, no scheduler fallback. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI07.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI07.07 — B12 / Schedulers, AF/AC, retries and recovery

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Test multi-workspace concurrent scheduler, executor loss, denied/stale admission, distinct vs repeated repair, unknown receipt and owner cancel.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Preserve AC/AF repair guards and live consent, never retry unknown, no scheduler fallback. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI07.07` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-AI08 — Automation approval isolation

- Batch: B13. Dependencies (master): WS-AI01/02/05; WS-07/10.
- Source lookup: `agent_automation_permission.go; agent_chat_ask_user.go; agent_chat_session_automation.go; agent_run_database_permission.go`. (verify actual HEAD). Master: §7, §15, §18; exact WS-AI08 heading in §14.
- Non-negotiable: Keep PATCH/COLLECT/DB/task/deploy independent; provider text is not authority. Existing shared denial stays until actual proof.
- Parent DoD: All grants are owner/workspace scoped; no escalation or stale revival; supported current approvals work.

### WS-AI08.01 — B13 / Automation approval isolation

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Inventory permission types and lifetime (Auto Patch/Collection/Feedback/Continue, exact/all command, DB write/table, task/deploy); preserve independent rights.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Keep PATCH/COLLECT/DB/task/deploy independent; provider text is not authority. Existing shared denial stays until actual proof. No unrelated refactor, no production changes.
- **Deliverable / check:** A small committed contract/inventory or implementation slice with actual file:function, fields and invariants, consumers and unresolved decisions. A prose-only note is insufficient if requirement calls for runtime enforcement; link downstream adapter cards. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI08.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI08.02 — B13 / Automation approval isolation

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Extend approval identity with workspace and generation/source scope as applicable, current owner/project/conversation and exact operation; explicit owner confirmation, CAS.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Keep PATCH/COLLECT/DB/task/deploy independent; provider text is not authority. Existing shared denial stays until actual proof. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI08.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI08.03 — B13 / Automation approval isolation

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Keep CMD all/exact argv/cwd and current local fences; shared enable only after actual executor and auth tests, not auto-enable from plan.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Keep PATCH/COLLECT/DB/task/deploy independent; provider text is not authority. Existing shared denial stays until actual proof. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI08.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI08.04 — B13 / Automation approval isolation

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Enforce pinned AND live run scope, revocation revision and stale save protection; no provider text/choice label treated as authorization.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Keep PATCH/COLLECT/DB/task/deploy independent; provider text is not authority. Existing shared denial stays until actual proof. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI08.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI08.05 — B13 / Automation approval isolation

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Database scope profile/DB/table/effect, restart lifetime unchanged, no new conversation/import inheritance; task/deploy secrets remain separate.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Keep PATCH/COLLECT/DB/task/deploy independent; provider text is not authority. Existing shared denial stays until actual proof. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI08.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI08.06 — B13 / Automation approval isolation

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Rebind/scope discontinuity invalidates affected approvals and asks explicit review; ordinary unchanged invocation retains authorized scope.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Keep PATCH/COLLECT/DB/task/deploy independent; provider text is not authority. Existing shared denial stays until actual proof. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI08.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI08.07 — B13 / Automation approval isolation

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** UI shows active grant, scope/lifetime/revoke, exact command review and native policy; test stale/foreign/old generation, revoke, same script different cwd and import.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Keep PATCH/COLLECT/DB/task/deploy independent; provider text is not authority. Existing shared denial stays until actual proof. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI08.07` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-AI09 — TaskPlan, Unified Run & Coordination

- Batch: B13. Dependencies (master): WS-AI01/02/07; WS-03/09.
- Source lookup: `agentrun/workspace.go; report.go; agent_task_workflows.go; agent_run_api.go`. (verify actual HEAD). Master: §7, §15, §18; exact WS-AI09 heading in §14.
- Non-negotiable: Child run bound to correct repo/base; don't auto merge, accept objective, or cancel unrelated run.
- Parent DoD: Legacy and Unified share scope rules; run child integration and task acceptance are correct.

### WS-AI09.01 — B13 / TaskPlan, Unified Run & Coordination

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Extend RunSpec/Snapshot immutable binding with persistent workspace and optional run child; validate parent repo and exact base SHA.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Child run bound to correct repo/base; don't auto merge, accept objective, or cancel unrelated run. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI09.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI09.02 — B13 / TaskPlan, Unified Run & Coordination

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Run Manager DAG/coordination chooses explicitly authorized child workspace, never source from current UI or another user's repo.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Child run bound to correct repo/base; don't auto merge, accept objective, or cancel unrelated run. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI09.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI09.03 — B13 / TaskPlan, Unified Run & Coordination

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Per-run provider/config, tool scope, quotas and cancellation, same parent mutation leases where applicable.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Child run bound to correct repo/base; don't auto merge, accept objective, or cancel unrelated run. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI09.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI09.04 — B13 / TaskPlan, Unified Run & Coordination

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** TaskPlan acceptance criteria/evidence scoped to source; no treat successful provider text or native PASS as objective accepted without current checks.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Child run bound to correct repo/base; don't auto merge, accept objective, or cancel unrelated run. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI09.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI09.05 — B13 / TaskPlan, Unified Run & Coordination

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** IntegrationReport from child to correct parent/base, review digest and exact target; no automatic merge or branch mutation.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Child run bound to correct repo/base; don't auto merge, accept objective, or cancel unrelated run. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI09.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI09.06 — B13 / TaskPlan, Unified Run & Coordination

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Persist/recover run graph, child worktree and output receipts; orphan/unknown handling; no deleting active child.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Child run bound to correct repo/base; don't auto merge, accept objective, or cancel unrelated run. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI09.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI09.07 — B13 / TaskPlan, Unified Run & Coordination

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Test parallel DAG across workspaces, correct integration diff, cancel one run, stale snapshot, restart and native result identity.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Child run bound to correct repo/base; don't auto merge, accept objective, or cancel unrelated run. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI09.07` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-AI10 — Conversation sharing & import

- Batch: B13. Dependencies (master): WS-AI01/08/12; MU sharing protections.
- Source lookup: `agentchat/conversation_sharing.go; agent_conversation_shares_test.go; server share APIs`. (verify actual HEAD). Master: §7, §15, §18; exact WS-AI10 heading in §14.
- Non-negotiable: Sharing transcript ≠ execution/source/receipt/credential access. No grants inherited.
- Parent DoD: Sharing content never grants access to another user's execution/source or secrets.

### WS-AI10.01 — B13 / Conversation sharing & import

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Keep private/public project view and recipient import separate from execution rights; live membership and sharing visibility enforced.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Sharing transcript ≠ execution/source/receipt/credential access. No grants inherited. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI10.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI10.02 — B13 / Conversation sharing & import

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Share historical transcript/source branch metadata only as policy permits; redact secret/unsafe runtime paths and restrict artifact download.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Sharing transcript ≠ execution/source/receipt/credential access. No grants inherited. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI10.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI10.03 — B13 / Conversation sharing & import

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Import creates recipient-owned conversation and requires explicit authorized workspace (or unbound read-only until selected).
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Sharing transcript ≠ execution/source/receipt/credential access. No grants inherited. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI10.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI10.04 — B13 / Conversation sharing & import

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Clear inherited provider previous-response, run/tool executable state, approval/command/DB grants, credentials and native refs; retain provenance.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Sharing transcript ≠ execution/source/receipt/credential access. No grants inherited. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI10.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI10.05 — B13 / Conversation sharing & import

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** If matching branch absent, offer create/open approved ref, no access to sender tree; old source evidence not mutation authority.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Sharing transcript ≠ execution/source/receipt/credential access. No grants inherited. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI10.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI10.06 — B13 / Conversation sharing & import

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Test public/private visibility, revoked share, recipient own provider/source, forged sender workspace/receipt, artifact download and idempotent import.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Sharing transcript ≠ execution/source/receipt/credential access. No grants inherited. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI10.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-AI11 — AI Chat UI and diagnostics

- Batch: B13. Dependencies (master): WS-AI01/07/08/10.
- Source lookup: `web/featuremods/agentchat.js; agent_chat_debug_report.go`. (verify actual HEAD). Master: §7, §15, §18; exact WS-AI11 heading in §14.
- Non-negotiable: Show exact bound source and real reason; no UI-side security or silent rebind.
- Parent DoD: Users can verify where AI acts and why paused without changing binding accidentally.

### WS-AI11.01 — B13 / AI Chat UI and diagnostics

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Show conversation-bound workspace, branch/head hint, lifecycle and runtime status independently of global selection.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Show exact bound source and real reason; no UI-side security or silent rebind. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI11.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI11.02 — B13 / AI Chat UI and diagnostics

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** New conversation workspace picker, open workspace button, explicit rebind/fork with preview and blocked/pending/unknown explanation.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Show exact bound source and real reason; no UI-side security or silent rebind. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI11.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI11.03 — B13 / AI Chat UI and diagnostics

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Display bound source on tool cards, patch approval, COLLECT result, TaskPlan/Run Manager and historical receipt where known; no foreign path leak.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Show exact bound source and real reason; no UI-side security or silent rebind. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI11.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI11.04 — B13 / AI Chat UI and diagnostics

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Auto Continue/Feedback/Retry and approval UI show precise scope and reason; keep questionnaire/Allow all interaction compatible.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Show exact bound source and real reason; no UI-side security or silent rebind. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI11.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI11.05 — B13 / AI Chat UI and diagnostics

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Debug exports safe IDs/generation/run/receipt and routing decision, no absolute private path or secret; distinguish provider vs workspace failure.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Show exact bound source and real reason; no UI-side security or silent rebind. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI11.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI11.06 — B13 / AI Chat UI and diagnostics

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Browser tests multiple tabs, source UI switch while streaming, stale rebind/approval, reload and historical/imported card.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Show exact bound source and real reason; no UI-side security or silent rebind. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI11.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-AI12 — Native History/artifact and exact receipts

- Batch: B11. Dependencies (master): WS-06; WS-AI03/04.
- Source lookup: `agent_uce_receipt.go; agent_uce_delivery.go; agent_uce_predecessor.go; native History`. (verify actual HEAD). Master: §7, §15, §18; exact WS-AI12 heading in §14.
- Non-negotiable: No fabricated ACK, filename ownership or retirement of failed predecessor; preserve private ledger and aliases.
- Parent DoD: Physical storage isolation plus canonical receipt provenance; all existing safety guards retained.

### WS-AI12.01 — B11 / Native History/artifact and exact receipts

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Map canonical native package/queue/receipt/artifact IDs to owner/project/workspace/generation/conversation/run; use server-owned metadata.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No fabricated ACK, filename ownership or retirement of failed predecessor; preserve private ledger and aliases. No unrelated refactor, no production changes.
- **Deliverable / check:** A small committed contract/inventory or implementation slice with actual file:function, fields and invariants, consumers and unresolved decisions. A prose-only note is insufficient if requirement calls for runtime enforcement; link downstream adapter cards. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI12.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI12.02 — B11 / Native History/artifact and exact receipts

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Keep manual vs private Agent visibility, rollback aliases, exact predecessor and dependency safety; no filename-only ownership.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No fabricated ACK, filename ownership or retirement of failed predecessor; preserve private ledger and aliases. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI12.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI12.03 — B11 / Native History/artifact and exact receipts

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Archive/recall/download authorize exact record and scope, including shared transcript redaction; prevent traversal/symlink/cross-workspace.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No fabricated ACK, filename ownership or retirement of failed predecessor; preserve private ledger and aliases. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI12.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI12.04 — B11 / Native History/artifact and exact receipts

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Reconcile durable feedback state and native result after process restart; ACK only exact matching receipt, unknown remains fenced.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No fabricated ACK, filename ownership or retirement of failed predecessor; preserve private ledger and aliases. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI12.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI12.05 — B11 / Native History/artifact and exact receipts

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Migrate old unmarked records only with evidence; ambiguous read-only, no delete or automatic replay/retirement.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No fabricated ACK, filename ownership or retirement of failed predecessor; preserve private ledger and aliases. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI12.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI12.06 — B11 / Native History/artifact and exact receipts

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Test two same-name archives, retry alias collision, lost ACK, private manual History access, stale/foreign evidence and cleanup.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No fabricated ACK, filename ownership or retirement of failed predecessor; preserve private ledger and aliases. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI12.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-AI13 — Migrate existing AI sessions

- Batch: B14. Dependencies (master): WS-11; WS-AI01–12.
- Source lookup: `agentchat/store.go; migration and journal adapters`. (verify actual HEAD). Master: §7, §15, §18; exact WS-AI13 heading in §14.
- Non-negotiable: No automatic mapping by last UI or branch; ambiguous read-only; no replay/receipt rewrite.
- Parent DoD: No history loss or incorrect scope transfer; old sessions remain readable and safely resumable where proven.

### WS-AI13.01 — B14 / Migrate existing AI sessions

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Inventory session owner/project/path, provider config reference, history/archive/attachment counts, tool/run states and current approvals.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No automatic mapping by last UI or branch; ambiguous read-only; no replay/receipt rewrite. No unrelated refactor, no production changes.
- **Deliverable / check:** A small committed contract/inventory or implementation slice with actual file:function, fields and invariants, consumers and unresolved decisions. A prose-only note is insufficient if requirement calls for runtime enforcement; link downstream adapter cards. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI13.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI13.02 — B14 / Migrate existing AI sessions

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Admin/user explicit source mapping; ambiguous/foreign mappings unbound read-only, no guessing from branch name or latest UI.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No automatic mapping by last UI or branch; ambiguous read-only; no replay/receipt rewrite. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI13.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI13.03 — B14 / Migrate existing AI sessions

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Preserve canonical transcript/receipt bytes/digests, source provenance and old evidence read-only where scope cannot be proven.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No automatic mapping by last UI or branch; ambiguous read-only; no replay/receipt rewrite. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI13.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI13.04 — B14 / Migrate existing AI sessions

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Reconcile provider state, previous-response compatibility, outstanding native operations; do not replay UNKNOWN or resend acknowledged feedback.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No automatic mapping by last UI or branch; ambiguous read-only; no replay/receipt rewrite. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI13.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI13.05 — B14 / Migrate existing AI sessions

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Preserve only approvals still valid under new scope and policy; require fresh consent on source change, no shared/import inheritance.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No automatic mapping by last UI or branch; ambiguous read-only; no replay/receipt rewrite. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI13.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI13.06 — B14 / Migrate existing AI sessions

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Run dry-run and restore, check counts/digests and current session usability; record rollback retaining new conversation progress.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve No automatic mapping by last UI or branch; ambiguous read-only; no replay/receipt rewrite. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI13.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## Group WS-AI14 — Integrated AI acceptance

- Batch: B15. Dependencies (master): WS-AI01–13; WS-10/13.
- Source lookup: `Go/JS/Python regression, mock providers, real approved fixture`. (verify actual HEAD). Master: §7, §15, §18; exact WS-AI14 heading in §14.
- Non-negotiable: Use same-scope safe fixture; count exact receipts/requests; never claim actual provider/cache acceptance from mock.
- Parent DoD: All A cases PASS and live provider safe fixture accepted; no outstanding isolation/data-loss/native replay defect.

### WS-AI14.01 — B15 / Integrated AI acceptance

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Run A01–A12 exact revision, Legacy and Unified, two users and same user across multiple workspaces.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Use same-scope safe fixture; count exact receipts/requests; never claim actual provider/cache acceptance from mock. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI14.01` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI14.02 — B15 / Integrated AI acceptance

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Reuse AF/AC/CMD/CLP regression suite, native no-execution/ACK/unknown and shared auth tests; extend scope fixtures instead of duplicating all suites.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Use same-scope safe fixture; count exact receipts/requests; never claim actual provider/cache acceptance from mock. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI14.02` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI14.03 — B15 / Integrated AI acceptance

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Verify actual source bytes and hashes before/after COLLECT/PATCH/UCE, stale refs and source transitions; no cross-owner or branch mutation.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Use same-scope safe fixture; count exact receipts/requests; never claim actual provider/cache acceptance from mock. No unrelated refactor, no production changes.
- **Deliverable / check:** A named targeted fixture/regression or exact existing test mapping. Record actual run result separately (PASS/FAIL/NOT_RUN/LIVE_PENDING), expected/observed and source/receipt identity. No claim Docker/live PASS without corresponding evidence. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI14.03` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI14.04 — B15 / Integrated AI acceptance

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Exercise long-running Auto Continue/Feedback, hot-switch, browser/daemon/executor restart, sharing and rebind; record exact provider/native counts.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Use same-scope safe fixture; count exact receipts/requests; never claim actual provider/cache acceptance from mock. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI14.04` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI14.05 — B15 / Integrated AI acceptance

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Compare full-history/cache-prefix and actual hard-limit recovery, safe live provider telemetry; no preemptive compact or protocol changes.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Use same-scope safe fixture; count exact receipts/requests; never claim actual provider/cache acceptance from mock. No unrelated refactor, no production changes.
- **Deliverable / check:** A minimal source diff implementing the stated behavior at all identified call sites, with positive and negative focused regression (or exact reusable test), post-PATCH readback and no unrelated changes. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI14.05` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

### WS-AI14.06 — B15 / Integrated AI acceptance

**Status:** NOT_STARTED. **Previous master status at generation:** unchecked.
- **Requirement:** Document all results with SHA/image/commands/job IDs and remaining live owner blockers; no fake DONE.
- **Read:** parent source anchors above, then search exact affected symbols/route in requirement; inspect existing implementation + nearest tests. Read only relevant master contract and prior checkpoint/evidence. Do not re-collect whole file unless necessary.
- **Execute:** implement only this requirement, reusing existing adapter; split by actual function if scope too wide. Preserve Use same-scope safe fixture; count exact receipts/requests; never claim actual provider/cache acceptance from mock. No unrelated refactor, no production changes.
- **Deliverable / check:** A bounded evidence/report or operator doc change tied to exact SHA and observations; explicitly list gaps. Do not mark related runtime work implemented by documentation alone. Verify normal behavior and relevant denied/stale/unknown path; use parent DoD for closure, not this card alone.
- **Checkpoint:** `PENDING:WS-AI14.06` (replace with state, actual base/commit or local pending, changed file:function, evidence, test result, residual and next ID; update §0).

## 7. Final acceptance cards (37) — run only in safe fixture

These are separate execution cards corresponding exactly to Master Plan §10/18.2. Use actual disposable fixture §18.1. Do not run production deployment, real DB write, arbitrary Docker host access or migrate live TaskDeck. Before each test record exact SHA/image/fixture and owner permission. Existing evidence may be reused only if same scope/revision and checks actually executed. Mock provider/Go fixture cannot prove real Docker, actual provider cache or actual owner scripts. If no host capability or approval, mark LIVE_PENDING, continue other safe tests.

### VER-G01 — acceptance G01

- Status: NOT_STARTED.
- Procedure from master §18.2: A1/B1 same filename; run concurrent edit/commit with barrier → compare HEAD/index/status/file SHA both trees; only intended tree changes
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-G01` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-G02 — acceptance G02

- Status: NOT_STARTED.
- Procedure from master §18.2: A/B checkout develop independently; commit A and B; push A then B → B non-fast-forward denied, both local histories intact; explicit fetch/merge permitted
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-G02` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-G03 — acceptance G03

- Status: NOT_STARTED.
- Procedure from master §18.2: Run A1 and A2 long tasks; integrate selected commits into A3 and build → all three workspace IDs/markers independent; no stash or branch switch on A1/A2
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-G03` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-G04 — acceptance G04

- Status: NOT_STARTED.
- Procedure from master §18.2: Request branch already checked out and traversal/symlink/foreign repo → open existing or structured conflict; no forced duplicate/path escape
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-G04` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-G05 — acceptance G05

- Status: NOT_STARTED.
- Procedure from master §18.2: Dirty + untracked + stash + local unpushed commit; request switch/archive/migration then merge conflict/abort → inventory hashes/ref lists unchanged except explicit authorized changes
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-G05` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-G06 — acceptance G06

- Status: NOT_STARTED.
- Procedure from master §18.2: Recreate executor and restart host manager; run git common-dir/worktree list/status/commit/fetch; mirror GC and LFS/submodule fixtures → independent object integrity, correct pointers, no foreign metadata
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-G06` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-G07 — acceptance G07

- Status: NOT_STARTED.
- Procedure from master §18.2: Hold writer lease and request switch; simulate external branch drift and stale edit → blocked/drained, no mutation; unknown holds fence; other workspace succeeds
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-G07` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-G08 — acceptance G08

- Status: NOT_STARTED.
- Procedure from master §18.2: Crash at intent persisted, filesystem created, registry committed, process start and receipt lost → reconcile exact intent, no duplicate workspace/operation or deletion of user data
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-G08` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-T01 — acceptance T01

- Status: NOT_STARTED.
- Procedure from master §18.2: Same task label in A1/B1 with distinct marker → list correct catalog, start both, verify output/cwd/digest/owner
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-T01` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-T02 — acceptance T02

- Status: NOT_STARTED.
- Procedure from master §18.2: JSONC shell/process with spaces/Unicode/inputs/config/env/editor values → exact args and cwd, no quoting injection/foreign root/daemon secret
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-T02` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-T03 — acceptance T03

- Status: NOT_STARTED.
- Procedure from master §18.2: Sequence and parallel DAG, output reference, failure and cancellation → expected execution graph and step receipts; foreign catalog never used
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-T03` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-T04 — acceptance T04

- Status: NOT_STARTED.
- Procedure from master §18.2: Block A1 task at barrier; switch tab to A2 and start; reload; release → both continue original source, logs and Stop scoped
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-T04` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-T05 — acceptance T05

- Status: NOT_STARTED.
- Procedure from master §18.2: Preview task, edit tasks.json or switch source, submit old token → stale rejection, zero starts; new preview works
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-T05` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-T06 — acceptance T06

- Status: NOT_STARTED.
- Procedure from master §18.2: Two schedules bound to different workspace, Git trigger and duplicate event after restart → exact branch pull, occurrence dedupe, no last-UI selection
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-T06` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-T07 — acceptance T07

- Status: NOT_STARTED.
- Procedure from master §18.2: Remote old/new clients, short/long/DAG, stale catalog and revoke → correct binding or explicit refusal; no daemon exec
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-T07` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-T08 — acceptance T08

- Status: NOT_STARTED.
- Procedure from master §18.2: Relative and /workspace absolute script in two namespaces; unsupported host path → correct outputs; no foreign write; actionable unsupported error
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-T08` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-T09 — acceptance T09

- Status: NOT_STARTED.
- Procedure from master §18.2: Synthetic shared target lease conflict, approved vs unapproved deploy, secret revoked before step, isolated builder → serialize same target, independent target parallel, no unauthorized secret/socket
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-T09` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-T10 — acceptance T10

- Status: NOT_STARTED.
- Procedure from master §18.2: Reconnect history and stop exact own run, attempt foreign output/stop; legacy suite → scoped result, no interruption of other task
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-T10` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-A01 — acceptance A01

- Status: NOT_STARTED.
- Procedure from master §18.2: A/B sessions with different provider config and A1/A2 concurrent; change active UI → request/account/source markers correct, no cross-provider leakage
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-A01` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-A02 — acceptance A02

- Status: NOT_STARTED.
- Procedure from master §18.2: COLLECT src/marker.txt then UCE/PATCH in A1/B1; replay foreign ref → distinct observations, intended bytes changed only, foreign rejected before execution
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-A02` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-A03 — acceptance A03

- Status: NOT_STARTED.
- Procedure from master §18.2: Collect/approve then switch/merge/rebind; deliver old provider tool result → stale write denied; historical receipt retained, targeted new collect sufficient
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-A03` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-A04 — acceptance A04

- Status: NOT_STARTED.
- Procedure from master §18.2: Unified child runs and Legacy on same project, TaskPlan/coordination → exact parent/child identity; integration report against correct base; no automatic objective acceptance
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-A04` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-A05 — acceptance A05

- Status: NOT_STARTED.
- Procedure from master §18.2: Auto Continue/Feedback ON, varied repair denials, UI switch + reload/restart → AF/AC continues distinct safe correction, repeated brake retained; no extra manual Send
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-A05` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-A06 — acceptance A06

- Status: NOT_STARTED.
- Procedure from master §18.2: Inject lost native ACK, unknown start/outcome, Cancel, opt-out and revoke → exact reconciliation, no replay/no unauthorized new start; receipt count verified
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-A06` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-A07 — acceptance A07

- Status: NOT_STARTED.
- Procedure from master §18.2: All/exact command approved A1, same argv different cwd or A2, stale pinned snapshot and DB lifetime → deny out-of-scope; no grant inheritance
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-A07` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-A08 — acceptance A08

- Status: NOT_STARTED.
- Procedure from master §18.2: Public/private share, import as B, select B2 → own provider and workspace only; sender source/receipt forbidden; history read according to policy
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-A08` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-A09 — acceptance A09

- Status: NOT_STARTED.
- Procedure from master §18.2: Manual/native private History, retry alias, archive/recall with same basename → correct scope, historical read-only, ledger predecessor guard intact
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-A09` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-A10 — acceptance A10

- Status: NOT_STARTED.
- Procedure from master §18.2: Capture matched provider wire before/after UI switch, other workspace commit, ordinary same-workspace commit, actual rebind and hard-limit error → stable unchanged-scope prefix; only actual limit compact; rebind epoch explicit
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-A10` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-A11 — acceptance A11

- Status: NOT_STARTED.
- Procedure from master §18.2: Kill executor/daemon/broker in prepared/running/feedback states, hot-switch provider → no local fallback; reconcile current scope, preserve receipt and no duplicate egress
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-A11` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-A12 — acceptance A12

- Status: NOT_STARTED.
- Procedure from master §18.2: Approved actual provider completes multi-step safe fixture with concurrent other workspace → collect provider metrics, acceptance evidence, manual interventions and any unresolved limitation
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-A12` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-S01 — acceptance S01

- Status: NOT_STARTED.
- Procedure from master §18.2: Anonymous/viewer/other project/revoked member tries every API/stream/remote lane → no unauthorized bytes or control; verify midstream revoke
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-S01` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-S02 — acceptance S02

- Status: NOT_STARTED.
- Procedure from master §18.2: Workload tries read identity/TLS/API keys/control socket/foreign tree and host Docker socket → no access; actual mount/network evidence plus negative process tests
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-S02` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-S03 — acceptance S03

- Status: NOT_STARTED.
- Procedure from master §18.2: Stop executor; exercise all inventory lanes incl native preflight, LSP, schedule, remote short task → explicit denial/backoff, no child process in control plane
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-S03` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-S04 — acceptance S04

- Status: NOT_STARTED.
- Procedure from master §18.2: Symlink/hardlink/traversal/archive, Git hooks/config/filter/submodule and env leakage fixtures → containment/denial, no foreign metadata mutation
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-S04` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-S05 — acceptance S05

- Status: NOT_STARTED.
- Procedure from master §18.2: Saturate quota and queue, revoke, backup/restore and legacy regressions → fair admission, safe failure, correct audit, no active cleanup
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-S05` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-M01 — acceptance M01

- Status: NOT_STARTED.
- Procedure from master §18.2: Existing dirty shared project, sessions/receipts/schedules; dry-run and cutover → no dry-run mutation, manifests/counts/hashes and mapping verified
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-M01` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

### VER-M02 — acceptance M02

- Status: NOT_STARTED.
- Procedure from master §18.2: Fault each cutover boundary; create new changes after enable then rollback → preserve old and new changes, no duplicate egress/writers, account/port/config intact
- Setup: synthetic test project/owner/workspaces, exact source/image and approved tool execution; collect before state, relevant digests/IDs, and current grants. Use deterministic barriers for concurrent cases.
- Execute only this scenario; capture after state, exact process/native/provider count and actual denied side effects where relevant. Reuse valid test evidence instead of rerun; no production target.
- PASS only when all assertions above hold. On FAIL, file exact defect, fix smallest source slice, rerun relevant case; on unavailable real environment record LIVE_PENDING. No fake PASS.
- Evidence: `PENDING:VER-M02` (SHA/image, fixture, exact command/job/receipt, expected vs actual, result/limitation).

## 8. Closure and owner handoff

1. All 276 source cards accounted: SOURCE_READY/VERIFIED, or existing source equivalence proven; list any actual source blockers separately. Do not count LIVE_PENDING as source ready unless code portion and evidence exist.
2. All 27 audit records have actual file:function inventory and each reachable multi-source path routed + verified, legacy-only inaccessible or backend denied with explicit gap. All promised capabilities need real implementation before release unless owner explicitly accepts scope change.
3. All 37 VER cards report actual outcomes; run integrated exact revision suites once. Mandatory host/actual owner script/provider checks cannot be inferred from unit CI. Keep production gate OFF if any mandatory fail/live pending.
4. Update parent statuses/checkboxes in Master Plan with exact evidence; do not mark parent DONE solely because card count is complete. Report source progress and verification separately.
5. Record final main SHA, local pending files, CI/job/image and rollback notes. Owner decides deployment and live acceptance, not coder.
6. If no safe executable step remains because owner approval required, give one exact blocker and what owner must do; do not loop "tiếp". If code is complete but live acceptance pending, say SOURCE_COMPLETE / LIVE_PENDING, not full DONE.

### Final report template

```text
SOURCE_READY=.../276 | VERIFIED=.../276 | PARENT_DONE=.../41
AUDIT=.../27 | ACCEPTANCE_PASS=.../37
MAIN=<actual sha> | LOCAL_COMMIT_PENDING=<yes/no>
SOURCE_BLOCKERS=<IDs and reason>
LIVE_PENDING=<IDs, required environment/consent>
TEST=<exact run/job/image>
PRODUCTION_GATE=OFF unless owner-authorized all mandatory evidence
NEXT=<next executable card or owner action>
```

### Initial generation evidence

- Canonical master: docs/taskdeck_ai_agent/MULTI_WORKSPACE_MASTER_PLAN.md at 7f37ce6dbb9df57771cc7f40a0391e14baa167d0; 41 groups, 276 unique subtask IDs, 37 unique acceptance case IDs and 27 initial route rows. This handbook copies requirements and adds dispatch/procedure/checkpoint guidance; does not claim implementation.
- 16 dispatch batches; 27 AUD + SET-01 + 276 source cards + 37 VER cards = 341 work cards. Audit/SET/VER supplement master count, not new feature requirements.
- Scope recommendations (one card per cycle, bounded native COLLECT, serialized checkpoint, local running instance safety) are workflow defaults for small-context model, not changes to TaskDeck context policy.
- Actual code anchors and installed TaskDeck capability must be verified during execution; no guarantee all suggested filenames exist or every current task script works unchanged. No tests, live migration or runtime changes executed in creating handbook.
