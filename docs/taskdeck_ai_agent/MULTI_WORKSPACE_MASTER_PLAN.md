# TaskDeck Multi Workspace / Multi Source — Master Plan

**Ngày:** 2026-12-09  
**Baseline khảo sát:** `ac56edb4548c882314e737572835370f174db848` (main).  
**Trạng thái:** PLANNED — tài liệu thiết kế, chưa triển khai hoặc nghiệm thu các hạng mục mới.  
**Phạm vi:** Shared Server, Docker per-project, Git, Files/Editor/LSP, Terminal, Task/Workflow/Schedule, Remote Access, AI Agent Chat (Legacy + Unified Run), PATCH/COLLECT, lifecycle, migration, bảo mật và vận hành.

**Chỉ thị triển khai hiện hành:** [MULTI_WORKSPACE_CODE_FIRST.md](MULTI_WORKSPACE_CODE_FIRST.md) — code-first, audit theo module, không cần hoàn thành toàn bộ B00 trước khi B01. Chỉ thay thứ tự/cadence thực thi; toàn bộ yêu cầu và nghiệm thu bên dưới vẫn bắt buộc.

Tài liệu này là backlog và handoff chính thức cho chương trình Multi Workspace. Mỗi ID là một deliverable có tiêu chí nghiệm thu. Không đánh dấu DONE chỉ vì có code tương tự hoặc CI của commit khác đã PASS.

## 1. Bài toán và mục tiêu

Hiện một project Docker dùng chung một working directory. Khi hai người checkout các branch khác nhau, Git HEAD, index, file đang sửa, build output và script của người này có thể thay đổi dữ liệu của người kia. Tách API key và conversation không đủ để tách source. Một user cũng cần chạy nhiều AI/task đồng thời, rồi chuyển sang nhánh tổng để merge/build mà không ngừng các công việc khác.

### 1.1 Mục tiêu bắt buộc

- Giữ một TaskDeck Shared Server, một project identity, một hệ thống thành viên/RBAC, một địa chỉ HTTPS/port ổn định cho mỗi project; không tạo một tài khoản/project giả cho mỗi branch.
- Mỗi user có repository Git độc lập trong project; có nhiều workspace (working tree) lâu dài, có thể mở branch đang có, tạo branch, switch, fetch, merge, rebase, commit, push và giải quyết conflict theo quyền.
- Hai user có thể làm trên hai branch khác nhau hoặc cùng tên branch mà không chia sẻ HEAD, index, dirty/untracked files, stash hoặc refs ghi được.
- Một user có thể chạy song song nhiều conversation, terminal và task trên nhiều workspace; chuyển UI không di chuyển hay hủy tiến trình đang chạy.
- Giữ khả năng chạy `.vscode/tasks.json` và các workflow hiện tại. Không bắt buộc viết lại task cho từng user/branch; dùng đúng tasks.json, settings và script của workspace.
- AI Agent Chat: mọi tool, receipt, reference, provider request, auto continuation, recovery và approval gắn với đúng workspace. Không được đọc/sửa nhầm source kể cả khi UI đổi tab, đổi workspace hoặc Git thay đổi từ terminal.
- Tách executor và dữ liệu source theo trust boundary; không mount identity DB/TLS/API key/control socket quản trị vào workload. Không dùng Git worktree như sandbox.
- Bảo toàn single-user, Docker trusted legacy, dữ liệu source chưa commit, conversation, history, provider configuration và receipt đang chờ. Chuyển đổi phải có rollback không mất dữ liệu.
- Ưu tiên chất lượng quyết định AI và cache: không compact theo branch/HEAD, estimate hoặc cache miss; giữ full history/accepted window cho đến giới hạn thực sự (provider context-limit hoặc serializer hard limit hiện có). Không đổi UCE/UCC/UCR thành verbose JSON hoặc Python PATCH.
- Chỉ mở production khi tất cả P0 và gate nghiệm thu bắt buộc PASS trên đúng revision; không tuyên bố an toàn chỉ từ UI, unit tests hoặc smoke fixture.

### 1.2 Không thuộc phạm vi

Không viết lại Git, không tạo dịch vụ CI/CD tổng quát mới, không thay provider API/wire protocol, không port thêm Oh My Pi, không sửa đồng loạt script nghiệp vụ tùy ý, không tự deploy production. Không hứa tương thích mọi đường dẫn tuyệt đối hoặc mọi VS Code extension. Các capability chưa chuyển sang executor phải fail closed, được ghi rõ là chưa nghiệm thu; không ẩn nút rồi coi như đã triển khai.

## 2. Baseline và tái sử dụng source

Đường dẫn tương đối từ root repo; kiểm tra lại HEAD mỗi batch vì multi-user đang phát triển song song.

| Source | Hiện trạng đã khảo sát | Hướng sử dụng |
|---|---|---|
| [deploy/docker/taskdeck-projects.py](../../deploy/docker/taskdeck-projects.py) | `bindings()` mount ROOT/name vào /workspace; per-project config/state/port; image build từ revision | Mở rộng fleet manager với managed repository/workspace/executor, giữ port/config/state |
| [PROJECTS.md](../../deploy/docker/PROJECTS.md), [PROJECTS-ISOLATION.md](../../deploy/docker/PROJECTS-ISOLATION.md) | Trusted execution có cảnh báo; executor production chưa qua gate; liệt kê direct exec paths | Giữ khóa production; phối hợp executor thay vì tạo bypass |
| `internal/server/workspace_roots.go`, `workspace_tasks.go` | Local attached roots, root-specific task ID; shared mode chỉ primary root | Tái sử dụng task/root logic với resolver RBAC; không bật arbitrary attachment trong shared |
| `internal/tasks/variables.go`, `workflow_execution.go`, `internal/server/task_variables.go`, `server.go` | Resolve variables/workflow/cwd theo task root; inject secrets và approvals | Compile task từ đúng root; binding bền vững và executor-owned path |
| `internal/agentrun/workspace.go`, `report.go`, `internal/server/agent_run_api.go`, `agent_task_workflows.go` | Detached worktree theo run, cùng git-common-dir; BaseHEAD và integration report | Mở rộng registry/resolver; phân biệt user repo và run-specific detached child |
| `internal/agentchat/store.go`, `internal/server/agent_chat_continuation.go` | Session có owner/workspace/project; continuation so sánh s.Workspace | Bổ sung binding ID/generation, scheduler enumerate theo binding |
| `internal/server/agent_chat_native_collection.go` | Native validate, execute, artifact read còn dùng s.Workspace | Chuyển tất cả đường chạy và evidence về resolved execution workspace |
| `internal/server/agent_chat_context_request.go` | Accepted window, full-history first, hard-limit fallback | Giữ nguyên chính sách; tách source evidence khỏi lịch sử |
| `internal/server/schedule_runtime.go`, remote task/terminal/git, LSP | Có đường exec trực tiếp và root cố định | Inventory và chuyển executor; không fallback daemon |
| [MULTI_USER_ISOLATION_HANDOFF.md](MULTI_USER_ISOLATION_HANDOFF.md) | Owner/tenant protections, private native queue/history, live auth; còn các phần storage/recovery/remote và shell isolation | Dùng chung boundary; không làm lại phần đã có bằng chứng |
| [HANDOFF 21](21-autonomous-lifecycle-recovery-handoff.md) | Auto Continue/Feedback, AC/AF fixes, CMD standing approvals; shared approvals còn giới hạn local | Giữ canonical receipt, live grant, no-replay; mở rộng shared chỉ sau boundary và kiểm thử |
| [PROMPT_CACHE_AFFINITY.md](PROMPT_CACHE_AFFINITY.md) | Cache affinity và accepted window | Không làm tăng churn prefix hoặc preemptive compaction |

Các source Go trong bảng nằm dưới `vscode_tasks_menu_go/`. Baseline là bằng chứng khảo sát code, không phải xác nhận installed binary hay CI hiện hành. Cần kiểm kê call sites mới trước khi triển khai.

## 3. Kiến trúc mục tiêu

### 3.1 Logical model

- **Project**: UUID nội bộ bất biến, ánh xạ RBAC project ID/native project identity, canonical remote do admin quản lý, member/role, policies, schedules và tài nguyên dùng chung. Không dùng tên thư mục hay branch làm authority.
- **UserRepository**: ID bất biến, (project_id, owner_id), remote đã xác minh, Git refs/config/objects riêng, credential policy, state/quota. Một repository/user/project mặc định. Host mirror là tối ưu clone, không phải repository để user thao tác.
- **Workspace**: ID ngẫu nhiên bất biến, repo_id, project_id, owner_id, loại personal/integration/build/run-child, checkout path do host cấp, branch/ref hoặc detached SHA, base/head, generation, lifecycle, runtime namespace, executor profile. Branch name chỉ là metadata. Workspace có thể nhiều conversation, không tự attach path tùy ý.
- **Conversation**: owner/project + workspace binding lâu dài; provider/API key thuộc user/project; history và sharing độc lập quyền execution.
- **ExecutionBinding**: immutable per admitted operation/run: project_id, owner_id, repo_id, workspace_id, workspace_generation, operation/run/session ID, executor identity, captured branch/HEAD, source/task digest khi cần, permission/approval revision, lease và native receipt identity. Không chứa secret. Tách source version khỏi UI selection.
- **Resource**: tài nguyên ngoài source (deployment target, database, shared Docker service, port, build cache) do admin định danh và cấp quyền; lease riêng theo resource.

```text
                         TaskDeck Shared Server (HTTPS / RBAC / journals)
                                           |
                         Execution Workspace Resolver + Admission
                                           |
               +---------------------------+----------------------------+
               |                                                        |
     User A independent Git repository                       User B independent Git repository
     + feature-a workspace / executor                         + feature-b workspace / executor
     + fix-c workspace / executor                             + develop workspace / executor
     + integration workspace / executor                       + integration workspace / executor
               |                                                        |
               +---------------- Host-admin repository mirror ---------+
                       (clone source only, no user write authority)
```

Shared Server là control plane. Executor là data plane. Không đổi global `s.Workspace` theo request/UI. Mỗi operation nhận context đã resolve; có thể tái sử dụng child execution server theo workspace nếu không chia sẻ mutable state sai scope. Chỉ resolver do backend kiểm tra live principal mới trả binding thực thi. Browser/AI gửi opaque ID, không gửi trusted absolute host path, UID, mount, Docker image hoặc principal.

### 3.2 Storage layout (đề xuất, không phải đường dẫn đang tồn tại)

Giữ `/data/projects/<name>` cho legacy source hiện có cho đến khi migrate; không tự di chuyển/ghi đè nó. Managed roots đặt ngoài thư mục bị fleet scan, do admin quản lý:

```text
/data/taskdeck-workspaces/<project-id>/
  repos/<owner-id>/<repo-id>/        # Git metadata và worktrees thuộc một owner
    repo.git/                       # hoặc primary clone; layout được chốt ở WS-02
    trees/<workspace-id>/
  builds/<workspace-id>/            # checkout tạm khi cần
/var/lib/taskdeck-projects/project-<name>/
  config/                           # trusted config, TLS
  state/                            # identity, conversations, registry, audit
  workspace-runtime/<workspace-id>/ # scoped native receipts, queue/log/ledger
/var/cache/taskdeck-repos/<project-id>/mirror.git
```

Tên thực tế dùng IDs đã validate, không dùng username/branch thô làm path. Không cho source tự khai báo trusted identity. Tách runtime directories khỏi Git tracked data; giữ compatibility adapter cho `patchs/`, `artifacts/`, `uce/`, `ucm/`, History/LAST_RUN và recovery. Không sao chép credentials/runtime artifacts khi clone hoặc tạo worktree; dùng project identity được kiểm chứng và không biến native project UUID thành quyền truy cập.

### 3.3 Git và Docker contract

- Default: clone độc lập per user, linked worktree per task/branch. Mirror host-owned, remote URL và credential do policy xác định; có thể `--reference` + `--dissociate` (hoặc clone từ cache với origin đúng) để giảm network; không dùng writable shared refs/alternates phụ thuộc GC, không hardlink writable Git files giữa trust boundaries.
- Git worktree chia sẻ refs/config/objects trong **cùng user repo**, branch cùng tên chỉ checkout một worktree/repo. Khi branch đã checkout: Open existing / Create new branch / Detached build, không dùng --force hoặc --ignore-other-worktrees để lách.
- Hai user cùng branch từ remote: hai local refs độc lập, push có non-fast-forward/protected branch policy; không tự force push. Fetch/GC/refs operations dùng repository lock phù hợp; integration dùng explicit merge/rebase, conflict resolution.
- Mỗi executor hoặc mount namespace đồng thời có /workspace ổn định cho đúng source. Nếu một user có nhiều workspaces chạy song song, một container /workspace duy nhất không đủ; dùng executor per active workspace (hoặc namespace tương đương). Không remount khi có process.
- Linked worktree cần Git common-dir và admin metadata/backlinks nhất quán trong container: thiết kế stable canonical internal paths cho repo metadata và từng tree, /workspace alias hoặc bind phù hợp; chỉ mount đúng source và metadata cần thiết thuộc cùng owner. Xác minh git rev-parse, worktree list, commit, fetch, switch, merge, prune và recreate từ cả host và executor. Không sửa .git pointer thủ công một cách mù quáng; nếu chưa thể bảo đảm layout, dùng clone độc lập per workspace tạm thời thay vì chia sẻ metadata khác user.
- Git LFS/submodule/sparse checkout: hỗ trợ theo capabilities thực tế, credentials và object cache có quyền; không tự lấy private submodule ngoài policy. Fixture LFS và submodule phải kiểm thử; báo unsupported rõ nếu chưa có runtime.
- Executor không thấy identity/TLS/provider keys của daemon, không rootful Docker socket/privileged/host PID, không mount /data/projects hoặc tất cả users. Control socket không nằm trong mount mà workload ghi/đọc được. Host provisioner nhận yêu cầu typed + allowlist, không command tùy ý. Network default deny với control plane/metadata/foreign workspace; allowlist Git/dependency/approved targets, secret injection tối thiểu theo run.
- Script cần Docker build: dùng build service hoặc rootless/isolated builder được duyệt, không gắn host Docker socket. Compose/service/port/volume names namespace theo workspace hoặc resource được cấp. Production deploy đi qua trusted deployment policy. Hỗ trợ script không đồng nghĩa cấp unrestricted host access.
- Cùng user có thể được quyền trên nhiều workspace nhưng không mặc nhiên cho một process vượt sang workspace khác. Nếu dùng chung Git metadata của user, ghi rõ giới hạn cách ly refs trong cùng repo; repo lock và source generation bắt drift. Không coi Git metadata là ranh giới bảo mật giữa các task của cùng owner.

## 4. State, locks và admission

### 4.1 Lifecycle

Workspace: PROVISIONING → READY → DRAINING → SWITCHING/MERGING → READY; CONFLICT / UNAVAILABLE / QUARANTINED / ARCHIVED là trạng thái riêng. Operation: QUEUED → PREPARED → STARTING → RUNNING → TERMINAL; UNKNOWN khi mất bằng chứng. Persist intent trước side effect; idempotency key + CAS revision; reconcile sau crash trước khi phát hành operation mới. Không tự đánh dấu thành công khi process mất.

Tạo workspace lỗi giữa clone/add/register: lưu intent, dọn riêng phần mới được chứng minh thuộc intent và không có dữ liệu người dùng; không recursive delete directory không rõ owner. Remove/archive cần kiểm tra dirty, untracked, unpushed commits, active run, unresolved receipt, schedule, imported binding và artifact retention. Nếu không chắc, giữ lại và yêu cầu quyết định.

### 4.2 Lock model

| Lock/lease | Scope | Quy tắc |
|---|---|---|
| Repo metadata | repo_id | Serialize ref/worktree/config changes và GC có xung đột; Git lock vẫn authoritative |
| Workspace source | workspace_id + generation | Shared read khi phù hợp; exclusive mutation/switch/merge; giữ lease đến terminal hoặc reconciliation |
| Execution | run/session ID + executor generation | Chống duplicate dispatch, Stop/Resume đúng process |
| External resource | trusted resource ID | Serialize deploy/service/DB mutation; kiểm tra quyền và current lease |
| Migration | project_id | Chặn admission cũ/mới chồng lấn trong cutover |

Chốt lock ordering nhất quán (project gate → repo → workspace → resource theo ID đã sort); không giữ lock dài khi gọi AI/provider; release bằng token/fencing; stale token không được release lease mới. Native side effects UNKNOWN giữ hàng rào đúng scope đến khi reconciliation. Scheduler có fairness và bounded queue; khác workspace chạy độc lập, không dùng global mutation lock để serialize toàn project.

Unrestricted terminal/script có thể thay đổi source, Git, task definition ngoài API. Không thể chứng minh atomicity chỉ bằng kiểm tra HEAD trước/sau. Phải phân loại task/shell có khả năng ghi như writer mặc định; giữ lease tương ứng hoặc chạy build từ snapshot read-only. Không cho mutation không tương thích chạy đồng thời trong cùng source nếu cần guarantee. Terminal read-only chỉ khi được enforce thật. Kiểm tra live ref/index/file digest trước dispatch, sau execution, khi watcher báo drift; external writer ngoài TaskDeck là rủi ro cần quản trị; phát hiện/quarantine, không tự reset. Không tuyên bố kiểm soát tuyệt đối shell không tin cậy chỉ bằng application lock.

### 4.3 Switch/merge và source generation

UI workspace switch chỉ thay selection per tab. Git switch/checkout/merge/rebase/reset hoặc repository remap trong **cùng workspace** là operation khác. Yêu cầu drain: không active writer, native UNKNOWN, conflicting task/terminal, stale approval; dirty/untracked/conflict phải được hiển thị và người dùng tự chọn commit/stash/resolve/abort. Không tự stash/reset/clean. Khi đổi checkout lineage/ref hoặc mất continuity: increment generation bằng CAS, invalidate pending unexecuted mutation/refs phù hợp, append source transition event, reload task catalog. HEAD thay do commit thông thường hoặc patch file không được mặc định reset toàn context/cache; dùng exact affected-file evidence và digest; xử lý conservative nếu không xác định phần thay đổi. Merge conflict giữ workspace ở CONFLICT, chỉ cho thao tác giải quyết phù hợp. Branch change từ terminal phải phát hiện trước operation kế tiếp; nếu đang thực thi thì không replay.

Conversation rebind explicit: pause tại checkpoint, resolve đích mới và quyền, lưu transition old→new, không chuyển native pending/UNKNOWN, invalidate grants/evidence cũ, cần fresh review/collection có mục tiêu. Khuyến nghị fork conversation nếu đang có run chưa hoàn tất. Old receipts vẫn historical read-only. Không mất lịch sử hoặc mục tiêu.

## 5. Backlog core (WS-01–WS-13)

Mỗi dòng chưa hoàn tất; tiêu chí acceptance là bắt buộc. Các module liệt kê là điểm bắt đầu, không giới hạn inventory.

| ID | P | Công việc / deliverable | Tiêu chí hoàn thành |
|---|---|---|---|
| WS-01 | P0 | Registry schema/migration Project–UserRepository–Workspace–ExecutionBinding; IDs, CAS, durable intents, lifecycle, quotas; resolver chung có live RBAC; API create/list/get/archive/reconcile | Foreign owner/project/unknown ID, symlink escape, stale revision bị từ chối; restart đọc lại binding; không request-controlled host path; không thay global s.Workspace |
| WS-02 | P0 | Host mirror manager, canonical remote, independent clone per owner, credential/author identity, fetch/GC locks, disk checks, LFS/submodule; Git config/hooks/filter policy | Hai user checkout cùng branch, commit/stash/ref không lẫn; clone độc lập sau mirror GC; lỗi clone không mất dữ liệu; Git auth không lộ credential khác |
| WS-03 | P0 | Create/open branch, new branch, detached build/run child, register existing approved worktree, list/prune/archive; reuse WorkspaceRegistry, stable repo/workspace identity | Một user ≥3 workspace song song; branch đã checkout không bị force; worktree Git metadata hợp lệ host/container/recreate; không attach arbitrary dir |
| WS-04 | P0 | Files/Explorer/search/edit/upload/download/archive, Git status/diff/stage/commit/pull/push, Terminal/SSH/LSP và task routing dùng resolver; chia nhỏ WS-T | Mỗi read/write/shell/session gắn immutable binding; không đọc source foreign workspace; giữ protected runtime path policy; không nhầm same filename/same task ID |
| WS-05 | P0 | Conversation binding, runtime registry/scheduler và AI routing; nhóm WS-AI | Hai conversation chạy song song khác workspace, UI đổi không redirect; exact owner/provider/native receipts; no replay |
| WS-06 | P0 | Physical native state namespaces, manual vs Agent privacy, queue/ledger/history/artifact storage and migration, rollback aliases; phối hợp MU-21C | Không thấy queue/history private hoặc áp dụng nhầm; old alias, failed predecessor và unknown không bị silently retired; internal dependency safety không mất |
| WS-07 | P0 | Repo/workspace/resource locks, switch/merge/rebase/abort/conflict resolution, generation/drift, admission atomicity và external writer policy | Switch khi active writer bị từ chối/drain; stale PATCH/task bị chặn; khác workspace không block lẫn; không mất dirty/untracked; conflict tiếp tục được |
| WS-08 | P0 | Workspace selector, Workspace Manager UI, active binding badges, create/switch/merge/delete dialogs, per-tab selection, stale-card response | Browser refresh đúng selection; mọi action hiển thị branch/workspace; không UI-only auth; task/AI đang chạy giữ binding |
| WS-09 | P0 | Integration workspace, merge/cherry-pick/rebase preview & approval, reuse IntegrationReport, build dirty/current hoặc pinned commit riêng, artifact provenance | Merge hai feature rồi build không đổi feature workspace; detached release build đúng SHA; conflict không tự chọn ours/theirs; deploy approval revalidated |
| WS-10 | P0 | Docker host provisioner, executor/namespace lifecycle per active workspace, stable /workspace + Git metadata, external broker, no local fallback, resource/network/secret isolation; update manager/smoke/docs | Real Docker 2 users × 2 workspaces; cannot read identity/TLS/foreign source/control; stopped executor denies every lane; recreation preserves source/binding/port |
| WS-11 | P0 | Migration legacy source/identity/conversations/permissions/native history/schedules/roots; dry-run, backup, explicit mapping, cutover and rollback | Byte/commit/count/hash reconciliation; preserve dirty/untracked/unpushed; no unbound execution, no inherited foreign grants; rollback after fault proven |
| WS-12 | P1 (quota/backup gate P0) | CPU/RAM/PID/disk/concurrency quotas, fair queues, cache/LFS/GC, retention, snapshot backup/restore, health/audit and lifecycle operations | Quota stops safely; backup/restore real fixtures incl dirty and journal; no cleanup of active/unknown; admin docs and alerts |
| WS-13 | P0 | Integrated acceptance matrix §10, docs, release gate, staged rollout | All mandatory cases PASS exact revision/image, owner scripts live accepted, no unresolved critical/high isolation or data-loss defect |

## 6. Tasks / tasks.json compatibility (WS-T01–WS-T14)

### 6.1 Functional contract

Read current workspace's `.vscode/tasks.json` (JSONC and existing parser capabilities), not project bootstrap clone or a global task cache. Tasks listed/previewed include workspace ID/generation, branch/HEAD hint, catalog digest, stable scoped task identity; stale card → explicit refresh/review, never silently resolve same label in other checkout.

Retain task shell/process behavior and variable escaping, platform overrides, shell options, inputs, env, cwd, settings, editor variables, dependencies, workflow outputs, secrets, deploy approvals, log/control, schedule and remote capabilities that currently exist. Do not claim full VS Code compatibility beyond existing supported features. `${workspaceFolder}` resolves to actual executor root (normally /workspace); `${workspaceFolderBasename}` uses actual root basename per existing semantics, legacy basename-dependent scripts require assessment. `${workspaceFolder:name}` only explicitly attached roots within authorized binding, no other user's root. Host path translation is typed, not string replacement in arbitrary shell program. `${file}` belongs to same workspace; `${config:...}` reads scoped settings. All dependency nodes use same workspace binding and validated catalog snapshot; per-run outputs not shared. Task ID no longer sufficient alone in shared mode.

Existing task file should work unchanged if it uses relative paths or supported variables:

```json
{
  "version": "2.0.0",
  "tasks": [
    {"label":"Build Server","type":"shell","command":"bash tools/build.sh","options":{"cwd":"${workspaceFolder}"}},
    {"label":"Run Test","type":"process","command":"python3","args":["tools/test.py"],"options":{"cwd":"${workspaceFolder}"}},
    {"label":"Build and Test","dependsOn":["Build Server","Run Test"],"dependsOrder":"sequence"}
  ]
}
```

Legacy hard-coded /workspace is compatibility target; host absolute paths, fixed Compose names/ports/remote services, symlinks and external tools need inventory and explicit migration/allowlist. No blind rewrite. Build output/log/temp per workspace or run; download caches shared only when concurrent-safe and not leaking private dependencies. Task env built from approved executor env, not daemon os.Environ secrets. Secret authorization recheck at dispatch/dependency as applicable, no logs of plaintext.

### 6.2 Worklist

| ID | P | Công việc | Acceptance |
|---|---|---|---|
| WS-T01 | P0 | Catalog loader scoped to workspace, digest cache invalidation on tasks/settings change, JSONC compatibility, missing/invalid file UX | Two branches with same label and different script both show/run correct definition; invalid file scoped error |
| WS-T02 | P0 | Extend workspaceTaskByID/attachedWorkspaceTaskID to scoped stable identity; handle collision, stale generation and remote pagination commitment | Cross-workspace same ID/label rejected; old UI card cannot run changed definition; local legacy IDs retained |
| WS-T03 | P0 | Resolver cwd/argv/env/VS Code variables and shell/process quoting in executor; editor and named root authorization | Paths with spaces/Unicode, inputs/env/config/editor expand correctly; escapes and cross-root denied; no host path mismatch |
| WS-T04 | P0 | Immutable TaskExecution binding, task digest + resolved spec, CAS/lease before start; propagate through broker metadata and recovery | UI selection changes, concurrent tabs, task file edit/switch and restart never redirect; stale spec refused |
| WS-T05 | P0 | Compile dependsOn/order/workflow inputs/outputs against exact same catalog; DAG cancellation/failure semantics; step-level checks | Sequence and parallel dependencies, output refs and secret refs remain correct; no step resolves another branch |
| WS-T06 | P0 | Tasks panel filters/refresh, run preview, input/secret prompts, progress/history/log/stop/reconnect, workspace badge and audit | A/B tasks concurrently live; reload and stop exact own run; unauthorized output/control denied |
| WS-T07 | P0 | Schedule definition binds workspace owner + task identity + branch policy (follow declared branch or pinned commit), timezone, Git pull trigger, live auth and lease | Schedule never uses last UI selection; branch drift pauses or follows explicit policy; cron duplicate/restart idempotent; no unattended prohibited deploy |
| WS-T08 | P0 | Remote Access list/preview/prepare/run short/long/DAG, E2EE authorization and definition digest; feature negotiation for old clients | Old and new clients fail closed on missing binding; exact workspace, role and current consent; cancel/revoke correct session |
| WS-T09 | P0 | AI task execution through same task admission; if tool not advertised today, expose only via authorized existing lane or reviewed capability; not arbitrary new shell | AI can use supported tasks on bound source; no permission escalation or foreign task ID; same receipt/progress/recovery |
| WS-T10 | P0 | Executor path mapping /workspace, toolchain profiles, Git metadata compatibility, home/tmp and build isolation, Docker build service adapter | Unchanged relative and /workspace scripts run in two executors; no cross-write, host socket or path fallback; unsupported absolute path diagnosed |
| WS-T11 | P0 | Resource policy for shared build/deploy/DB/server/port; admin-defined exclusive resource IDs and locking; optional declarative taskdeck.execution.exclusiveResources only after spec validation | Two deploys to same target cannot race; independent targets parallel; editing tasks.json cannot remove enforced resource lock or approval |
| WS-T12 | P0 | Task secret resolution with owner/project/workspace/target scope, least privilege, revocation, redaction; restrict env overrides and control plane leakage | Unauthorized workspace/user cannot obtain secret; logs/preview/debug safe; revoke before next step stops appropriately |
| WS-T13 | P0 | Regression existing tasks.json/parser/variables/workflow/secret/schedule/remote/local; actual user script inventory | Existing supported cases pass unchanged; document deviations; user approves any required legacy path migration |
| WS-T14 | P0 | Integrated Docker multi-user/multi-branch tasks incl merge/build, restart, stale cards and resource conflict | Matrix T01–T10 PASS with output markers, run metadata and isolation proof |

## 7. AI Agent Chat compatibility (WS-AI01–WS-AI14)

### 7.1 Contract

Conversation durable binding independent of UI workspace. New conversation defaults to currently selected authorized workspace; backend verifies. Existing conversations migrate explicit mapping. Legacy and Unified Run share resolution, not duplicate security logic. Conversation sharing/public view transfers content only; import gets recipient ownership, provider credentials and explicit recipient workspace; no executable history, grants, raw artifacts or previous provider response authority inherited.

Native tool identity includes owner/project/workspace/generation/conversation/run/call/attempt/receipt scope. UCE refs/UCM path resolver/UCC/UCR evidence must match source scope; exact digest and file state before mutation. Old evidence remains in history with provenance; no arbitrary reacquisition of foreign/private source. Preserve native no-execution denial distinctions and existing AC/AF/CLP logic. Successful tool output does not by itself prove objective completion. No new grammar or mandatory extra wire fields unless backward-compatible and separately approved; backend carries binding internally. Do not repeatedly COLLECT whole files for unchanged evidence. Use targeted verification after real change.

Auto approvals scoped to authorized workspace and conversation; local CMD allow all and exact argv/cwd decisions do not automatically become shared-server grants. Extend only after verified shared principal and executor enforcement, with explicit approval and pinned AND live scope. Exact command grants bind invocation, not immutable script contents; explicitly explain that. Rebind/generation discontinuity must require review of affected grants. Database grants additionally bound to actual profile/DB/table/effect and existing lifetime (restart revocation where current policy requires); no inheritance on import or new conversation. Preserve independent collection, patch, database and deploy guards.

Provider/cache: same conversation/unchanged execution scope keeps stable affinity, canonical instructions, prefix, accepted window and history; ordinary file changes/commits or UI selection do not reset cache. Genuine execution workspace change may establish a new affinity epoch with documented reason, no cross-tenant cache identity, no history discard. Only compact at actual hard limit, not predicted budget or cache miss. Preserve pinned evidence/recall; no repeated instruction injection every HEAD. No new model egress just to announce a no-op UI switch.

### 7.2 Worklist

| ID | P | Công việc | Acceptance |
|---|---|---|---|
| WS-AI01 | P0 | Durable conversation workspace_id/repo_id/generation binding, store/index revision, create/list/import/explicit rebind migration | Two tabs/conversations independent, reload/restart same binding; stale rebind refused; history preserved |
| WS-AI02 | P0 | Common Execution Workspace Resolver for Legacy, RunSpec/Snapshot, TaskPlan and scheduler; remove runtime s.Workspace assumptions | Every tool/worker route resolves trusted ID and current tenant; missing/foreign/executor down denies, no default root fallback |
| WS-AI03 | P0 | Route native COLLECT preflight/execution, PATCH approval/queue/worker/receipt, UCE/UCC/UCR and Git/command/tool actions; retain protocol | Exact same path in two branches returns different correct bytes; mutation only intended tree; no cross-scope replay |
| WS-AI04 | P0 | AI Manifest, active evidence, UCE/UCM/path IDs/ref registry scoped by workspace/generation; stale evidence targeted recollect | Foreign/expired/drifted refs rejected; current valid ref reused; no unnecessary full collection; manifest paths executor-correct |
| WS-AI05 | P0 | Source transition barrier, Git drift detection incl terminal, checkpoint/rebind, pending receipts/approvals invalidation | Merge/switch cannot silently apply old edit; current ordinary commit does not stop unrelated work; unknown blocks unsafe transition |
| WS-AI06 | P0 | Preserve history/accepted window/cache affinity, source provenance notes only on genuine change; no premature compaction | Matched workload append-only prefix unchanged by UI/other user/ordinary commit; hard-limit fallback tests pass; no cross-owner affinity; provider cache hit measured not promised |
| WS-AI07 | P0 | Auto Continue/Feedback/Retry/Patch/Collection schedulers enumerate bound workspaces; admission backoff, exact receipts, AC/AF guards, restart reconciliation | Background independent of UI; distinct safe repairs in Unlimited continue; duplicate/unknown/cancel/off/revoked denied; no manual Send/Resume solely from workspace selection |
| WS-AI08 | P0 | Approval UI and owner/project/workspace/conversation/operation scoped grants; command all/exact, DB, native PATCH, live revocation, snapshot intersection | Old scope cannot authorize new workspace; provider text cannot grant; DB rights retain lifetime; imported conversation has no executable grants |
| WS-AI09 | P0 | TaskPlan, Unified Run DAG/Run Manager, Coordination, per-run child worktree/integration report from correct user repo; quotas/fairness | Parallel runs across users/workspaces, child base exact, integration preview no mutation; accepted criteria still verified; cancel run not global |
| WS-AI10 | P0 | Public/private/share/import access, redacted historical artifacts, recipient workspace selection and fresh authority | Public project transcript visible as permitted; recipient cannot operate sender source/receipt/keys; private user/project data fenced |
| WS-AI11 | P0 | AI Chat workspace/branch badge, new conversation picker, open workspace, explicit Change binding/fork, stale/blocked reason, runtime provenance in AI Debug | Correct workspace shown on running/archived/history; no accidental rebind; clear recovery guidance not generic paused error |
| WS-AI12 | P0 | Physical native queue/History/ledger/artifact isolation + exact archive download, rollback alias, owner evidence and durable reconciliation | No manual discovery of private package; exact receipt preserved through restart; old ambiguous data held; cross-user/source download denied |
| WS-AI13 | P0 | Legacy conversation migration with explicit approved owner/source mapping, old history/attachment/receipt read-only until proven, provider state validation | Conversation count/content digests and permissions preserved; unresolved calls not replayed; no automatic transfer to new repo on guess |
| WS-AI14 | P0 | Regression suite of Legacy/Unified/AC/AF/CMD/CLP/cache/sharing/native + multi-source live runs | Matrix A01–A12 PASS on correct revision; installed model acceptance measured; no protocol regression or unsafe scope widening |

## 8. UI, API và vận hành

### 8.1 UI acceptance

| Vùng | Chức năng cần có |
|---|---|
| Header | Project + active workspace selector, branch/short HEAD, dirty/conflict/busy state; selection riêng tab/browser, không global mutable server state |
| Workspace Manager | List authorized workspaces, create/open existing branch, new branch, integration/build checkout, rename display, inspect status/size/last use, archive/delete with review, repair unavailable, quotas |
| Git | Fetch, switch existing/open new, diff/status, stage/unstage/commit, pull/push, merge/rebase/cherry-pick/abort/conflict, preview target/base/head, non-fast-forward guidance |
| Files/Editor | Browse/edit/search/download within active binding; unsaved edit warning and conflict version check; old tabs retain workspace badge or prompt reopen |
| Terminal/Tasks | Start with selected binding, running session tabs show fixed workspace/branch, stop/reconnect/log/history; Tasks reload exact catalog, inputs and approvals |
| AI Chat | Create with workspace, switch conversation independently of global workspace, show bound source, explicit rebind/fork, Auto Continue/Feedback status, approvals and recovery linked to original binding |
| Admin/Deployment | Manage repo remote/policy, member workspace lifecycle, executor profiles, resource/secret policy, audit/quota/backup, migration dry-run/cutover/rollback, health and image revision |

### 8.2 API contract proposal (names illustrative)

```text
GET  /api/workspaces
POST /api/workspaces                         # authorized create/open, branch/ref not arbitrary host path
GET  /api/workspaces/{id}
POST /api/workspaces/{id}/git/preview
POST /api/workspaces/{id}/git/execute         # typed operation + expected generation + review token
POST /api/workspaces/{id}/archive
POST /api/workspaces/{id}/reconcile
GET  /api/workspaces/{id}/tasks               # catalog commitment
POST /api/agent/sessions/{id}/workspace       # explicit rebind/fork, CAS and review
```

Extend existing task/terminal/files/git/AI APIs with opaque workspace binding, not parallel implementations for every feature. Request revision, generation, idempotency and principal derived server-side; response 409 for stale/busy, 403 for denied, 503 for executor unavailable; status and reason machine-readable (e.g. WORKSPACE_BUSY, SOURCE_GENERATION_CHANGED, STALE_TASK_DEFINITION, EXECUTION_SCOPE_DENIED, NATIVE_OUTCOME_UNKNOWN). Do not leak foreign paths or resource existence beyond authorization. Legacy single-root callers retain compatibility; shared multi-source missing/ambiguous binding is refused, never inferred from most recent UI. API naming/schema finalize in WS-01; no claim these endpoints exist now.

### 8.3 Docker management

Extend existing `taskdeck-projects.py`, `manager.sh`, Dockerfile/project entrypoint and deployment docs; no second fleet manager. Proposed operations: workspace list/create/inspect/reconcile/stop/archive, executor start/stop/status, migration plan/apply/verify/rollback, mirror sync, quota/backup. IDs and paths host-managed; preserve project listener, port registry and state across update. Image build exact upstream revision including Go/Python runtime, do not assume local unpushed source ships. Keep legacy trusted mode explicit; add multi-source opt-in default OFF, per-project capability gates, no --trusted-execution override to call it isolated. Deployment test on disposable Docker project first, no real production commands.

## 9. Migration, rollout và rollback

1. Inventory existing project: canonical source, full Git refs/status/index/untracked/ignored needed files, remote, worktrees/LFS/submodules, task definitions/settings, user/role, credentials, conversation IDs, current execution/pending receipt/approvals, native history, schedule/remote bindings. Redact secrets. Produce manifest with counts/checksums and owner mapping; identify untracked state that must never be committed.
2. Dry-run admin plan: owner of legacy working directory explicit (do not infer from last login); other users independent clones from approved commits/branches. Existing dirty/unpushed data kept intact in legacy or imported to selected owner with verified inventory. Ambiguous conversations/receipts preserved read-only/unbound, not automatically moved or replayed.
3. Backup consistent identity SQLite via supported backup/quiesce, control state, Git refs/index and working files, private native evidence and permissions. Encrypt/restrict access; restore rehearsal before cutover. Avoid blanket chown/cleanup.
4. Provision new roots/executors beside old source. Verify remote/branch HEAD, task parser, paths, repo metadata, exact role and isolation. Copy only approved data, never copy old user secret/grant to other owner. Stable project/native IDs mapped by trusted control plane.
5. Quiesce admission, drain or explicitly stop known active work; UNKNOWN remains fenced. Persist cutover intent and registry mapping atomically; old mode remains unavailable for writes while new active. Revalidate provider/cache and grants without rewriting acknowledged history. Schedule owner review before enable.
6. Canary trusted test project, then one real project after P0 gates; verify two users, two branches, real tasks and AI in selected safe fixture; review disk/latency and audit. Enable more projects only after evidence.
7. Rollback: stop new admission/executors, inventory new dirty/untracked/commits/receipts, preserve/export all changes and history; do not restore stale DB over newer writes silently. Reconcile/merge or retain new workspaces as read-only, switch configuration back to compatible legacy only after explicit authority and no concurrent writers. Restore original source/port/account/identity if needed with verified backups. No forced deletion or loss of new progress.

## 10. Test & acceptance matrix

Use synthetic safe repos/credentials and disposable containers; never run production deploy/database changes for tests. Interim: code-first, focused regressions only (~5–7% effort where practical), reuse existing CI evidence, one integrated final verification after implementation; do not skip mandatory acceptance or label unrun PASS. Record exact SHA, image digest, test command/job ID, fixture IDs, expected/actual, redacted evidence, owner live status. Include negative tests, race/fault injection and cleanup proof.

| Case | Expected outcome |
|---|---|
| G01 | Two users different branches same filename, each commits independently; other HEAD/index/dirty bytes unchanged |
| G02 | Two users same branch name independent clone; remote rejects non-fast-forward; no force push |
| G03 | One user three workspaces; two edits and integration merge/build in parallel; feature branches untouched |
| G04 | Worktree same branch collision offers existing/new/detached; invalid path/symlink/foreign repo denied |
| G05 | Dirty/untracked/unpushed/conflict preserved through switch refusal, merge abort, migration/archive; no automatic stash/reset |
| G06 | Host/executor Git metadata stable across restart/recreate; LFS/submodule and cache GC fixtures; no dependence on deleted mirror objects |
| G07 | Active writer/unknown blocks incompatible switch/merge; external Git change detected; stale generation rejected |
| G08 | Concurrent create/rename/archive/ref operations and crash between intent/action/receipt reconcile without duplicates |
| T01 | Same task label different branch script, correct catalog, cwd/output markers |
| T02 | Existing shell/process tasks, variables, Unicode/spaces, editor/config/input/env quoting |
| T03 | dependsOn sequence/parallel, output and failure/cancel/secret behavior |
| T04 | Two users and same user different workspaces simultaneous task; UI switch/reload no redirect |
| T05 | Task file modified after preview, stale task ID or branch drift fails closed |
| T06 | Schedule + Git trigger bound to correct source; restart/duplicate trigger; no unattended forbidden deploy |
| T07 | Remote short/long/DAG task with old/new clients, role revocation and exact task digest |
| T08 | Relative and /workspace absolute scripts; build/cache/temp output isolated; unsupported host path clear |
| T09 | Shared target exclusive lock, deployment approval, secret scope/revoke and Docker build path |
| T10 | Stop/reconnect/history exact task owner/workspace; no foreign output; existing local suite |
| A01 | Two users and multiple conversations same project use own API/provider/source; UI switch no effect |
| A02 | COLLECT same path different contents, PATCH/UCE intended tree only; wrong source refs rejected |
| A03 | Old reference/approval after merge/switch/rebind denied; targeted fresh evidence; no history loss |
| A04 | Legacy/Unified Run/TaskPlan/coordination on distinct workspaces and run children; integration report correct |
| A05 | Auto Continue/Feedback/Unlimited after UI switch/reload/restart; AC-06/07, AF-01–09 regressions, bounded repetition |
| A06 | Native ACK loss/UNKNOWN, cancel/revoke, exact receipt recovery and no duplicate mutation |
| A07 | All/exact command grants with same/different argv/cwd/workspace; pinned AND live; DB grants lifetime, no imported authority |
| A08 | Public/share/import recipient uses own source/provider; cannot operate sender workspace or private artifact |
| A09 | History/archive/recall, stale UCE/UCM registry/rollback alias, manual queue vs private native receipts |
| A10 | Matched long-context workload: UI switch/unrelated commit preserves prefix/affinity, no premature compaction; actual limit fallback |
| A11 | Executor loss/recreate, scheduler discovery, pending queue and provider hot-switch; no fallback /workspace |
| A12 | Actual supported provider and long-running AI on safe fixture; no manual continue solely due source switch; cache telemetry and decision quality recorded |
| S01 | Anonymous/viewer/foreign owner/other project/expired login revoked at all file/task/git/terminal/AI API and WebSocket/remote paths |
| S02 | Executor reads/writes own source but cannot read identity DB/TLS/control socket/provider keys/foreign roots; no root/Docker socket |
| S03 | Executor stopped: Terminal, Task/Schedule, Git hooks/LSP, PATCH/COLLECT validation/execution, remote/AI all fail closed; no daemon child process |
| S04 | Path traversal, symlink/hardlink/archive extraction, Git config/hooks/submodule, env/credential exfiltration fixtures refused/isolated |
| S05 | Resource quota, fair concurrency, audit and revoked operation reconciliation; existing trusted legacy and single-user regressions |
| M01 | Dry-run migration + successful cutover preserves source/git/accounts/conversations/receipts/schedules; checksums and mapping verified |
| M02 | Fault at each migration boundary and rollback with new dirty/committed data; no loss or duplicate egress; old port/config preserved |

## 11. Thứ tự triển khai và dependency gates

| Phase | Deliverables | Gate trước phase tiếp theo |
|---|---|---|
| 0 — Audit/design freeze | WS-01 design, exhaustive route/process/state inventory; reconcile MU handoff; lock/identity/path contracts, user actual task inventory | Every execution lane has owner, binding and target adapter; unresolved decisions documented; no runtime enable |
| 1 — Core foundation | WS-01/02/03/07 core, WS-10 provisioner + fail-closed executor boundary, storage skeleton WS-06 | Registry/repo/worktree lifecycle and isolation fixture; same /workspace in independent namespaces; fail-closed routing |
| 2 — Non-AI execution | WS-04/08/09, WS-T01–12, Git/files/terminal/LSP/remote/schedule/build/secret routing | Correct task definitions and binding, locks, no direct daemon exec; P0 UI paths functional |
| 3 — AI integration | WS-05/06, WS-AI01–13, native storage and recovery; synchronize MU-21C/D/E | Both Legacy/Unified use resolver, no wrong-scope or replays, AC/AF/CMD/CLP/cache regressions source ready |
| 4 — Migration & operations | WS-11/12, task compatibility inventory, rollout/backup/rollback, docs | Disposable migration/restore and Docker smoke; no source loss; security gates not bypassed |
| 5 — Final verification | WS-13, WS-T13/14, WS-AI14; all §10 | Exact source CI + Docker integration + actual approved safe owner workflow; signed-off acceptance, only then production opt-in |

Phases can develop in parallel after contracts are fixed, but not publish a partially routed multi-source mode. P0 means release blocker, not necessarily sequential implementation. WS-12 capacity/backup mandatory portions must complete before rollout even though extra optimization is P1. Existing multi-user work remains independent until mapped: MU-21C durable receipts/physical storage → WS-06/AI12, MU-21D live auth → WS-04/T08/AI02, MU-21E broker restart → WS-10/AI07; reuse results only when scope/revision still valid. Do not alter existing MU handoff status without evidence.

## 12. Handoff & progress

Status vocabulary: PLANNED, IN_PROGRESS, SOURCE_IMPLEMENTED, TEST_VERIFIED, LIVE_PENDING, BLOCKED, DONE. SOURCE_IMPLEMENTED is not DONE. DONE requires applicable acceptance and no unresolved defect. Mark individual ID with source SHA, test/log/job and residual limitations; no invented results.

| Group | Total IDs | Initial state | Verified |
|---|---:|---|---:|
| WS core | 13 | PLANNED | 0 |
| WS-T Tasks | 14 | PLANNED | 0 |
| WS-AI Agent Chat | 14 | PLANNED | 0 |
| Total | 41 | PLANNED | 0 |

Subtasks may be added with suffix IDs when real findings require; preserve original acceptance. Existing local/worktree/RBAC implementations are foundations, not evidence new multi-source features are DONE.

### 12.1 Decisions to validate during implementation

- Default independent clone per user plus linked worktrees; per-workspace clone fallback if Git metadata namespace cannot be made safe. Final filesystem layout, executor idle policy/quota and old path adapter depend on real host. Trusted shared-repo worktree optimization is optional, not part of P0 guarantee.
- One active workspace executor/namespace rather than one /workspace mount per user when tasks run simultaneously. Executor may stop when idle only if no live/pending/UNKNOWN process or durable recovery requirement. Stable path and native state preserved.
- Exact command scope includes workspace; source discontinuity prompts reapproval where applicable. Existing local consent behavior is not silently widened to shared. Database lifetime unchanged. Permission and credential policy remains owned by authorized user/admin.
- Default build release pinned commit; current dirty build explicitly marked nonreproducible or snapshot. External resource locks enforced by server policy, not just optional task JSON.
- Actual user tasks.json, host path assumptions, Docker/toolchain and deploy targets have not been supplied/audited here. Inventory and acceptance required; no assertion every existing script works unchanged.

### 12.2 Batch protocol

Before each batch: fetch origin/main actual HEAD; read this plan and relevant HANDOFF; identify next uncompleted dependency-ready ID and existing changes; do not overwrite concurrent work. Implement code first, add focused regressions for changes, commit to main with atomic coherent batch (or integration branch then merge when appropriate), record progress here. Preserve untrusted production gate. Fix discovered regressions rather than adding new architecture; no manual CI loops during implementation unless needed to resolve blocker. At final phase run integrated matrix and update status truthfully. Record exact source, test result, CI/live state, blockers and next IDs. Stop when all code deliverables complete if owner live verification remains; do not invent completion.

### 12.3 Continuation prompt (copy into new conversation)

> Tiếp tục docs/taskdeck_ai_agent/MULTI_WORKSPACE_MASTER_PLAN.md trên main. Đọc HEAD thực tế, plan và MULTI_USER_ISOLATION_HANDOFF.md, chọn ID chưa hoàn tất theo dependency, tái sử dụng code/evidence hiện có. Ưu tiên hoàn thiện source, kiểm thử tập trung, commit main và cập nhật progress/handoff mỗi batch. Giữ tương thích tasks.json, Legacy/Unified AI, Auto Continue/Feedback, UCE/UCC/UCR, quyền owner/project/workspace, không compact trừ giới hạn thực sự. Không fallback chạy daemon, không mất dữ liệu hoặc replay UNKNOWN. Chỉ nghiệm thu DONE sau gate tương ứng; tích hợp cuối theo §10.

## 13. Progress log

### PLAN-00 — 2026-12-09

- Baseline khảo sát `ac56edb4548c882314e737572835370f174db848`.
- Hợp nhất WS core, WS-T, WS-AI; thêm kiến trúc executor, lifecycle/lock/receipt, migration, compatibility, test matrix và dependency gates.
- Status: PLANNED. Chỉ tài liệu. Chưa code/test, chưa thay đổi Docker deployment, chưa thực hiện migration hoặc cấp quyền.
- Next: Phase 0 / WS-01 inventory, chốt schema và execution contract; xác minh current MU/executor state trước khi thay đổi code.

## 14. Detailed implementation work packages — executable backlog

Các checkbox dưới đây là **subtask chưa thực hiện**, không phải yêu cầu tạo module mới cho mọi dòng. Tái sử dụng code tương đương có bằng chứng; cập nhật từng checkbox chỉ khi source và tiêu chí của nó đã được xác minh. Giữ nguyên 41 parent IDs ở §5–7; suffix `.01`, `.02`… là đơn vị thực hiện và theo dõi. `Dependencies` là prerequisite contract, không bắt buộc chờ toàn bộ nhóm khác hoàn tất nếu đã chốt interface. Mọi thay đổi có ảnh hưởng permission/receipt/context cần negative regression. Tên file là điểm bắt đầu khảo sát, không phải danh sách đầy đủ.

### WS-01 — Registry, identity và resolver

**Dependencies:** Phase 0 → Phase 1; prerequisite cho tất cả lanes.  
**Source anchors:** `internal/agentrun/workspace.go; internal/server/workspace_roots.go; identity/store APIs; new shared resolver`.  
**Status:** PLANNED.

- [ ] **WS-01.01** — Kiểm kê schema project identity, native project key, user ID bất biến, session IDs, path-derived workspace ID; phân biệt logical ID và physical path; lập bảng migration mapping versioned.
- [ ] **WS-01.02** — Chốt schema Project/Repository/Workspace/Operation/Lease/Intent; foreign keys, unique constraint, tombstone, revision CAS, generation monotonic, bounded records và schema upgrade có backup.
- [ ] **WS-01.03** — Thiết kế interface Resolve(principal, project, workspaceID, capability, expectedGeneration) trả immutable resolved binding + executor descriptor; không trả secret hoặc path cho client không đủ quyền.
- [ ] **WS-01.04** — Thực hiện resolve theo live principal từ auth context; validate membership, owner, project, capability, lifecycle, root identity, current repo/executor; không tin owner do body/header tự khai.
- [ ] **WS-01.05** — Persist intents tạo/rebind/archive, idempotency scope và CAS; cross-process transaction/lock, atomic write/fsync, recovery nếu crash giữa filesystem và registry.
- [ ] **WS-01.06** — API list/get/create/inspect/reconcile pagination, bounded validation, safe errors; list chỉ scope được phép; audit request/decision trước và sau mutation.
- [ ] **WS-01.07** — Adapter single-root local giữ semantics cũ; shared multi-source reject missing binding, không fallback primary; không dùng global mutable s.Workspace.
- [ ] **WS-01.08** — Thêm fixtures schema corruption, stale CAS, missing path, symlink/root replacement, duplicate ID, membership revoked, restart/concurrent create; ghi route inventory §16.

**Definition of Done:** Resolver được dùng bởi ít nhất một read lane và một execution lane thực; test foreign ID, stale generation, idempotent recovery và legacy mode.

### WS-02 — Repository theo owner và mirror

**Dependencies:** WS-01 schema + host provisioning contract.  
**Source anchors:** `deploy/docker/taskdeck-projects.py; internal/agentrun/workspace.go; Git execution adapter`.  
**Status:** PLANNED.

- [ ] **WS-02.01** — Admin register canonical remote và allowlisted transport; reject local file path, arbitrary URL scheme, remote helper hoặc user-supplied executable; credentials không nằm trong URL/log.
- [ ] **WS-02.02** — Mirror create/fetch/sync kiểm tra remote identity, repo lock, timeout, disk headroom, shallow/partial policy; không auto reset/delete remote refs người dùng.
- [ ] **WS-02.03** — Provision independent repository bằng temp path + verify + atomic publish; origin trỏ đúng canonical remote; --reference/--dissociate khi phù hợp, kiểm tra alternates và object integrity.
- [ ] **WS-02.04** — Tách Git config, index, refs, stash, author/email, credential helper theo owner; credential access qua broker scoped, không dùng Git global config quản trị.
- [ ] **WS-02.05** — Fetch/push policy non-fast-forward, protected branch, upstream tracking; no force push mặc định; show ahead/behind và remote SHA trước tác vụ tích hợp.
- [ ] **WS-02.06** — Kiểm tra hooks, fsmonitor, filters, aliases, external diff, pager/editor, submodule URL, LFS endpoint và executable config; chạy trong executor hoặc deny capability.
- [ ] **WS-02.07** — Git LFS/submodule/sparse/large binary fixtures, disk/network cancellation, mirror GC; không chia sẻ writable objects/refs giữa owners.
- [ ] **WS-02.08** — CLI/admin list/refresh/repair repository; orphan quarantine, repository backup/restore, không auto xóa local-only commits hoặc stash.

**Definition of Done:** Hai owner cùng tên branch nhưng refs/index/stash khác nhau; remote push conflict được xử lý, mirror GC không làm hỏng clone.

### WS-03 — Quản lý Worktree lâu dài

**Dependencies:** WS-01/02; executor path contract WS-10.  
**Source anchors:** `internal/agentrun/workspace.go; agent_run_api.go; Workspace Manager`.  
**Status:** PLANNED.

- [ ] **WS-03.01** — Tạo workspace từ local branch, tracking branch remote, new branch từ SHA/ref đã resolve hoặc detached SHA; validate ref qua Git và typed argv; branch raw không dùng làm path.
- [ ] **WS-03.02** — Resolve branch occupancy từ git worktree list --porcelain; nếu đã checkout, trả existing workspace, hoặc explicit new branch/detached; không force checkout.
- [ ] **WS-03.03** — Provision unique tree location, project identity adapter, runtime namespace, ownership/mode; kiểm tra git common-dir và backlink đúng repo của owner.
- [ ] **WS-03.04** — Đăng ký existing tree chỉ khi host-managed/approved, canonical path, owner repo và lifecycle khớp; không mở arbitrary attached root trong shared.
- [ ] **WS-03.05** — Phân biệt persistent workspace, integration, ephemeral build và detached run child; run-child lifecycle không xóa parent hoặc branch refs.
- [ ] **WS-03.06** — Rename display không rename ID/path hoặc rebind; archive/remove review dirty, ignored data cần giữ, untracked, unpushed/stash, active refs, schedule, UNKNOWN; không xóa bắt buộc.
- [ ] **WS-03.07** — Reconcile missing Git metadata/path, interrupted add/prune, locked worktree, admin restore; giữ dữ liệu và quarantine nếu chưa chứng minh ownership.
- [ ] **WS-03.08** — Kiểm thử same branch collision, branch slash/Unicode, worktree path with spaces, parent/child lifecycle, restart, concurrent create; metadata host/container.

**Definition of Done:** Một owner tạo 3 workspace, chuyển UI không đổi HEAD; worktree list/commit/fetch/merge/recreate hợp lệ; không mất dirty source.

### WS-04 — Định tuyến mọi non-AI lane

**Dependencies:** WS-01/03; WS-10 executor; WS-07 leases.  
**Source anchors:** `internal/server/workspace_roots.go; server.go; project_mutations.go; upload.go; file_transfer_host.go; shared_sessions.go; lsp.go; remote_access_*`.  
**Status:** PLANNED.

- [ ] **WS-04.01** — Kiểm kê Files list/read/search/download/archive/upload/paste/mkdir/rename/delete/save và editor/LSP; ánh xạ virtual path trong binding, no-follow và version check; bảo toàn protected runtime exclusions.
- [ ] **WS-04.02** — Refactor Git status/diff/log/branch/stage/unstage/commit/pull/push/switch/merge APIs: resolve workspace ở backend, use full internal status cho cleanliness, filtered view chỉ presentation.
- [ ] **WS-04.03** — Terminal create/input/resize/stop/reconnect/history: freeze binding, process identity, cwd, live owner/project controls; không tái sử dụng terminal khác workspace.
- [ ] **WS-04.04** — SSH profile/remote terminal/remote file transfer chỉ dùng explicit permission scope; không mặc định cho executor truy cập host/remote khác; track target binding và audit.
- [ ] **WS-04.05** — LSP/editor process launch per workspace/toolchain, workspace URI mapping, workspace edit atomic version validation, stop/restart đúng session; không chạy config-controlled executable trong daemon.
- [ ] **WS-04.06** — File operations và Git mutation acquire scoped leases; user shell writer policy; cross-workspace copy/import chỉ qua explicit approved action có provenance.
- [ ] **WS-04.07** — Remote Access E2EE list/preview/paging/execute/stream/update: thêm scope negotiation và live revocation, old client deny nếu không xác định đúng binding.
- [ ] **WS-04.08** — Task/Workflow/Schedule delegation WS-T; route matrix §16 đầy đủ cả API phụ, WebSocket, background worker và CLI; disabled backend nếu chưa chuyển.

**Definition of Done:** Mỗi lane có test same relative path trên hai checkout, owner deny và executor-down; không hidden daemon exec.

### WS-05 — Conversation và AI runtime integration

**Dependencies:** WS-01/03/06/07/10; chi tiết WS-AI.  
**Source anchors:** `internal/agentchat/store.go; internal/server/agent_chat_sessions.go; agent_run_routing.go`.  
**Status:** PLANNED.

- [ ] **WS-05.01** — Tách owner/project journal scope khỏi execution source; durable binding cho conversation và immutable run child binding.
- [ ] **WS-05.02** — Thiết kế shared resolver adapter Legacy/Unified/TaskPlan/Coordination; loại bỏ default s.Workspace trong tool execution và background admission.
- [ ] **WS-05.03** — Đồng bộ scheduler discovery, provider selection, context snapshots, Auto Patch/Feedback/Continue, retry và cancel với binding cố định.
- [ ] **WS-05.04** — Chuyển native tools, registry/evidence và physical storage qua WS-AI03/04/12; preserve receipt identity.
- [ ] **WS-05.05** — Hoàn thiện create/list/rename/import/rebind UI, review pending work và migration; preserve old history, no grant inheritance.
- [ ] **WS-05.06** — Kiểm tra AI tool calls/receipt routing, provider hot-switch, shared role revocation, model repair và long-context prefix stability theo WS-AI14.

**Definition of Done:** WS-AI01–14 applicable gates PASS; không còn tool hoặc scheduler fallback sang source đang mở.

### WS-06 — Physical runtime storage

**Dependencies:** WS-01 namespace + MU-21C phối hợp; WS-10 mount.  
**Source anchors:** `internal/patchtool; internal/server/patch_upload.go; agent_uce_receipt.go; native Python runtime _patch_lib`.  
**Status:** PLANNED.

- [ ] **WS-06.01** — Inventory mọi runtime path: queue, archive, failed/retry aliases, report, LAST_RUN, ledger, UCE/UCM, log/cache, locks và state; phân biệt source vs internal state vs user-visible artifacts.
- [ ] **WS-06.02** — Design server-owned namespace theo project/owner/workspace và execution/receipt; native adapter compatibility cho relative runtime path, opaque IDs và trusted registry; không Git track state.
- [ ] **WS-06.03** — Mount/permission tách native control evidence khỏi arbitrary shell; workload chỉ nhận tối thiểu package/input/output, trusted wrapper xác minh receipt/digest; không coi marker file do workload ghi là authority.
- [ ] **WS-06.04** — Route manual queue/History và Agent private publication/discovery/preview/export/cleanup; giữ private retry/rollback aliases, no leakage names/bytes.
- [ ] **WS-06.05** — Preserve dependency ledger và failed predecessor safety trong cùng source lineage; isolate different workspace; không bỏ predecessor check để tránh blocking.
- [ ] **WS-06.06** — Durable receipt maps original call/attempt/package/native session/run/digest; persist before/after side effect; UNKNOWN quarantine, exact ACK delivery, duplicate retry refusal.
- [ ] **WS-06.07** — Migration old unmarked/shared state bằng admin inventory và proven provenance; ambiguous historical read-only, không suy diễn owner từ filename; backup/checksum and retention.
- [ ] **WS-06.08** — Kiểm tra all native Go/Python entrypoints, checksum/release manifest cập nhật theo cơ chế hiện có nếu code Python thay đổi; tests for archive aliases/failed predecessor/foreign download.

**Definition of Done:** Không foreign queue/history/receipt hoặc replay; native ledger vẫn bảo vệ dependency; old ambiguous state không bị xóa/đổi owner.

### WS-07 — Locks, source generation và Git mutation

**Dependencies:** WS-01 + WS-02/03; dùng chung mọi execution lane.  
**Source anchors:** `internal/server/shared_mutation_lock.go; project_mutations.go; agentrun/workspace.go; broker lifecycle`.  
**Status:** PLANNED.

- [ ] **WS-07.01** — Chốt matrix read/write/unknown/exclusive, repo/workspace/resource/operation leases; lock order, cross-process storage, TTL heartbeat/fencing và release owner token.
- [ ] **WS-07.02** — Admission transaction resolve live identity + generation + operation ID + lease; record intent trước dispatch; recheck trước native execution; không giữ lease auth transaction qua AI network.
- [ ] **WS-07.03** — Switch/merge/rebase/cherry-pick workflow preview exact source/ref/index/dirty digest; drain incompatible active processes, no automatic stash/reset/clean; explicit approval.
- [ ] **WS-07.04** — Conflict lifecycle: status, list paths, edit/resolve/stage, continue/abort; retain merge state và untracked, không tự chọn ours/theirs.
- [ ] **WS-07.05** — Generation bump khi checkout lineage/rebind hoặc source identity discontinuity; ordinary commit/file change dùng affected-file/version proof, không reset cache toàn bộ.
- [ ] **WS-07.06** — Detect terminal/external writer drift bằng Git HEAD/ref/index + file validation và lifecycle; unrestricted shell là writer hoặc isolated snapshot; không hứa kiểm soát host ngoài trust boundary.
- [ ] **WS-07.07** — Stale pending approval/patch/task revalidate, invalidate hoặc mark historical; UNKNOWN native holds relevant fence until evidence/operator reconcile; không auto retry mutation.
- [ ] **WS-07.08** — Race/fault tests: concurrent switch vs PATCH/build/terminal; expired lease holder cannot release new owner; independent workspace no global serialization; crash recovery lock.

**Definition of Done:** Không mutation nhầm source, không lock giả làm kẹt khác workspace; unknown outcome không bị replay; dirty/untracked giữ nguyên.

### WS-08 — Workspace Manager UI

**Dependencies:** WS-01 API; WS-03/07; WS-04/AI11 integration.  
**Source anchors:** `web/featuremods; internal/server/ui.go; existing settings/session UI`.  
**Status:** PLANNED.

- [ ] **WS-08.01** — Header selection per tab, list authorized workspaces, branch/HEAD/status/dirty badges, loading/retry/empty state; persist opaque ID, revalidate on reload.
- [ ] **WS-08.02** — Workspace Manager create/open/new branch/detached/integration modal, remote ref search, branch occupancy feedback, disk quota and provisioning progress.
- [ ] **WS-08.03** — Switch/merge/rebase/cherry-pick preview dialog with old/new ref, dirty/active/unknown warnings, confirm/abort; stale 409 refresh, no destructive defaults.
- [ ] **WS-08.04** — Archive/delete/rename display/reconcile UI shows referenced conversations/tasks and unpushed/dirty state; no delete if unresolved; admin owner mapping explicit.
- [ ] **WS-08.05** — Workspace-aware Files/editor tabs and Terminal/Task/AI session tabs; old running tabs keep badge and controls bound to original execution, no implicit switch.
- [ ] **WS-08.06** — Show permissions/capability disabled reasons, executor unavailable, queue busy, resource lock owner information only when authorized; accessible keyboard navigation and small screens.
- [ ] **WS-08.07** — WebSocket/SSE reconnect with binding, no stale response updates new view; concurrent tab test and in-flight request switch race.
- [ ] **WS-08.08** — Legacy single-user UI remains existing default; shared multi-source feature gate; browser test exact payload and denied actions, no UI-only security.

**Definition of Done:** UI selection changes only view; all mutation actions show target and backend handles stale/foreign IDs; existing UI smoke passes.

### WS-09 — Integration & reproducible builds

**Dependencies:** WS-02/03/07/10; task path WS-T.  
**Source anchors:** `internal/agentrun/report.go; agent_task_workflows.go; Git/task adapters`.  
**Status:** PLANNED.

- [ ] **WS-09.01** — Create owner integration workspace from declared base ref; preview selected commits/branches, exact merge base/head/status; no implicit remote update.
- [ ] **WS-09.02** — Reuse IntegrationReport bounded diff/hash including untracked; verify owner repo and current base; explicit merge/cherry-pick/rebase selection.
- [ ] **WS-09.03** — Integrate only chosen commits; uncommitted feature changes require commit or explicit reviewed transfer; conflict continuation and abort preserve source.
- [ ] **WS-09.04** — Build mode Current Workspace (dirty marker/source digest) versus Pinned Commit (detached clean tree); frozen task catalog and toolchain image digest.
- [ ] **WS-09.05** — Artifact manifest source SHA, dirty/diff digest if applicable, task/config digest, run owner/workspace, toolchain and output checksums; logs/artifacts scoped.
- [ ] **WS-09.06** — Deploy consumes approved artifact digest/target and live resource lease, not current UI branch or mutable artifact label; no auto production deploy.
- [ ] **WS-09.07** — Cleanup temporary build workspaces after terminal confirmed and retention; retain failed build diagnostic and prevent cleanup while unknown.
- [ ] **WS-09.08** — Test integrate two features, independent branch states, build reproducibility, same artifact label collision, deployment approval and stale source.

**Definition of Done:** Two feature workspaces continue while integration build runs; release artifact tied to exact approved source and build run.

### WS-10 — Docker control plane, provisioner & executor

**Dependencies:** WS-01 contract; current PROJECTS-ISOLATION gate.  
**Source anchors:** `deploy/docker/taskdeck-projects.py; Dockerfile.projects; internal/broker/{client,server,state,protocol,recover,lifecycle,external_linux}.go`.  
**Status:** PLANNED.

- [ ] **WS-10.01** — Audit existing manager/image/entrypoint and external broker capability; separate listener/control state and workload; update deployment mode config, defaults and capability manifest.
- [ ] **WS-10.02** — Host trusted provisioner validates opaque project/repo/workspace ID, allowed image digest/profile, mount roots, UID/GID and resource limits; no arbitrary Docker args or shell.
- [ ] **WS-10.03** — Provision executor per active workspace or equivalent namespace; stable /workspace, correct Git common-dir/backlinks, scoped runtime/temp/home; never remount running executor.
- [ ] **WS-10.04** — Establish authenticated control channel and generation identity separate from workload filesystem/credentials; no public port, no control socket readable by user scripts.
- [ ] **WS-10.05** — Network policy deny cross-project/control/metadata; approved Git/dependency/target access; no rootful Docker socket, privileged, host PID; least caps and resource limits.
- [ ] **WS-10.06** — Move broker subprocess creation, task/shell/LSP/Git/native preflight and all remaining direct exec routes to executor or explicit backend deny; no local fallback.
- [ ] **WS-10.07** — Define toolchain profiles and Docker build service/rootless adapter, scoped network/volume/Compose identity; preserve needed binaries without granting host privilege.
- [ ] **WS-10.08** — Reconcile executor startup/loss/recreate, process reattach vs UNKNOWN, image upgrade drain, stable storage/port; no duplicate start, stop only exact generation.
- [ ] **WS-10.09** — Host scripts list/inspect/start/stop/reconcile/health/audit; dry-run, rollback, orphan scan, verify managed labels; maintain single per-project HTTPS and identity state.
- [ ] **WS-10.10** — Real Docker isolation tests with two users × two workspaces, negative read of control/foreign source, stopped executor tests every lane, failure injection and restart.

**Definition of Done:** S02/S03 plus G06 and T08 real Docker PASS; untrusted production gate remains locked otherwise.

### WS-11 — Migration cutover và rollback

**Dependencies:** WS-01/06/10; all routing ready before cutover.  
**Source anchors:** `deploy manager; store/schema migration; native storage; schedules`.  
**Status:** PLANNED.

- [ ] **WS-11.01** — Inventory source refs/index/status/untracked/ignored/LFS/submodule, accounts/roles, tasks/settings, schedules, conversation journals, approvals and receipts; checksum manifest redacted.
- [ ] **WS-11.02** — Admin choose legacy owner and workspace mapping explicitly, other users clone approved branches; identify unknown owner records; no last-login assumption.
- [ ] **WS-11.03** — Dry-run migration validates disk/quota, root paths, repo identity and task scripts; reports all changes/no mutation; require explicit confirmation and migration lock.
- [ ] **WS-11.04** — Consistent backup SQLite + journals/Git/index/worktree/native state, verify restore in disposable target; private data access restricted and retention.
- [ ] **WS-11.05** — Provision new roots beside old source, verify hashes/HEAD/project IDs, preserve dirty/untracked/stash/unpushed; never blanket chown/delete legacy directory.
- [ ] **WS-11.06** — Drain active tasks/runs, reconcile native UNKNOWN or hold unbound read-only; no concurrent legacy and new writer; save cutover intent CAS.
- [ ] **WS-11.07** — Migrate binding and grants only with provenance; keep historical data read-only if ambiguous; schedules and remote clients rebind explicit; provider state revalidated.
- [ ] **WS-11.08** — Verify before/after counts/hashes/role/port/catalog and owner-safe workflows, enable canary; journal each boundary for restart recovery.
- [ ] **WS-11.09** — Rollback preserve new changes and history, export/reconcile rather than restoring stale DB over new writes; restore old mode only after safe quiesce and explicit review.

**Definition of Done:** M01/M02 including fault at every phase, dirty/untracked/unpushed and new post-cutover work preserved.

### WS-12 — Quota, backup, retention, vận hành

**Dependencies:** WS-01/06/10; P0 minimum capacity/backup.  
**Source anchors:** `deploy manager; broker/runtime health; audit`.  
**Status:** PLANNED.

- [ ] **WS-12.01** — Define defaults and admin override CPU/RAM/PID/disk/inode, workspace/repo/executor count and concurrent task/AI/provider limits; enforce admission before allocation.
- [ ] **WS-12.02** — Fair queue per owner/workspace with global bounds, cancel and retry backoff; no starvation by one user; expose queued vs running vs resource blocked.
- [ ] **WS-12.03** — Disk reporting separate Git objects/LFS/worktrees/runtime/build/cache; warn before full, reserve capacity for receipt/journal and rollback.
- [ ] **WS-12.04** — Idle executor policy only stop known idle and safe; no active/unknown cleanup; persistent tree and state survive.
- [ ] **WS-12.05** — Retention per owner/workspace/artifact class, protected native evidence and audit; preview GC/prune and exclude unresolved operations.
- [ ] **WS-12.06** — Backup/restore encrypted or access-controlled, incremental where safe; consistency of Git refs + dirty tree + identity/journal + native receipts; restore drill.
- [ ] **WS-12.07** — Metrics scoped queue latency, failures, executor restarts, storage, cache hit, permission denials and reconciliation; safe redacted audit, no secret values.
- [ ] **WS-12.08** — Operator runbook for disk full, executor crash, Git lock, orphan, revoke user, restore, version upgrade; tests quota and backup failure.

**Definition of Done:** Mandatory disk/quota and backup/restore gates PASS; no active/unknown cleanup; optional optimizations can remain P1.

### WS-13 — Final release gate

**Dependencies:** WS-01–12, WS-T01–14, WS-AI01–14.  
**Source anchors:** `CI workflows; deploy/docker docs; Master Plan`.  
**Status:** PLANNED.

- [ ] **WS-13.01** — Build coverage mapping every P0 ID/subtask and acceptance case to source SHA/test/job; verify no missing route inventory or unsupported claimed feature.
- [ ] **WS-13.02** — Run integrated Go/Python/JS suite and race checks on exact final revision; fix failures rather than mark known issue PASS; release checksums/package versions.
- [ ] **WS-13.03** — Build actual Docker image pinned SHA; run disposable real multi-user/workspace scenario, executor negative isolation and no-fallback checks.
- [ ] **WS-13.04** — Run migration/rollback, schedule/remote/secret, long-running AI/cache and actual approved owner task fixtures; keep provider/host live status separate.
- [ ] **WS-13.05** — Measure source isolation and performance baseline (disk, task start latency, concurrent throughput, cache prefix, recollect count); report evidence not assumed thresholds.
- [ ] **WS-13.06** — Verify single-user and trusted legacy unchanged, upgrade compatibility and rollback docs; ensure no untrusted production override.
- [ ] **WS-13.07** — Review open defects and gate sign-off owner/admin; enable opt-in only if all mandatory acceptance PASS, record exact revision/image digest and limitations.

**Definition of Done:** 37 mandatory cases plus all detailed regression gates PASS; owner actual workflow accepted; no critical/high isolation/data-loss issue; no unverified production enable.

### WS-T01 — Task catalog per workspace

**Dependencies:** WS-01/04/10.  
**Source anchors:** `workspace_tasks.go; internal/tasks loader`.  
**Status:** PLANNED.

- [ ] **WS-T01.01** — Resolve root and read .vscode/tasks.json in authorized workspace, reuse JSONC parser and current feature support.
- [ ] **WS-T01.02** — Catalog key workspace_id/generation + definition digest and root mapping, not global cache; bound size/parser errors.
- [ ] **WS-T01.03** — Include task list metadata label/group/detail/root/branch/head hint/catalog commitment; skip missing catalog gracefully.
- [ ] **WS-T01.04** — Invalidate cache after file edit, checkout/merge, settings change or drift; branch switch reload only affected catalog.
- [ ] **WS-T01.05** — Handle invalid/duplicate labels and unsupported types per current parser; isolate bad catalog to affected workspace.
- [ ] **WS-T01.06** — Test identical labels with different command/cwd across two branches, missing/invalid JSONC and stale list.

**Definition of Done:** Catalog returns only correct workspace definitions; unchanged legacy tasks still load.

### WS-T02 — Stable scoped task identity

**Dependencies:** WS-T01 + WS-01.  
**Source anchors:** `workspace_tasks.go; remote_access_task_pages.go; remote_access_task_prepare.go`.  
**Status:** PLANNED.

- [ ] **WS-T02.01** — Define opaque composite task reference including workspace/root/definition identity, retain legacy numeric IDs only within explicit local scope.
- [ ] **WS-T02.02** — Detect hash collisions; never use label/numeric ID alone as authority or resolve from all roots.
- [ ] **WS-T02.03** — Bind list page/preview/selection commitment to exact definition digest and generation.
- [ ] **WS-T02.04** — Extend start request and audit/session metadata with scoped task reference; validate current catalog before dispatch.
- [ ] **WS-T02.05** — Reject stale card or foreign root with structured reason; no silent remap to identical label.
- [ ] **WS-T02.06** — Test same task ID/label two workspaces, stale digest, concurrent edits and local compatibility.

**Definition of Done:** Old card cannot start new definition or other branch; existing local task IDs continue.

### WS-T03 — Variables, shell/process, cwd & env

**Dependencies:** WS-T01/02; WS-10 namespace.  
**Source anchors:** `internal/tasks/variables.go; task_variables.go; inputs and execution resolver`.  
**Status:** PLANNED.

- [ ] **WS-T03.01** — Inventory current supported variables and platform/shell options; compatibility matrix existing vs new executor.
- [ ] **WS-T03.02** — Resolve workspaceFolder/Basename/named root, relativeFile/file/dirname, editor selection/cursor and config from exact authorized root.
- [ ] **WS-T03.03** — Resolve input values and workflow dependencies with existing validation/escaping; preserve shell vs process argv semantics and Unicode/spaces.
- [ ] **WS-T03.04** — Translate host paths only through typed mappings; validate cwd/symlink and file scope; deny unsupported absolute host path with reason.
- [ ] **WS-T03.05** — Build env from executor profile + task env + allowed overrides, not daemon environment; protect reserved metadata/control vars.
- [ ] **WS-T03.06** — Run fixtures Linux shell/process, quoting/injection, relative path, env/config/input, unsupported paths; reuse existing parser tests.

**Definition of Done:** Same tasks.json works without rewrite for supported relative paths/variables; no foreign editor/root or daemon env leakage.

### WS-T04 — Immutable task admission & process identity

**Dependencies:** WS-T02/03; WS-07/10.  
**Source anchors:** `server.go; shared_sessions.go; broker protocol`.  
**Status:** PLANNED.

- [ ] **WS-T04.01** — Define TaskExecutionBinding fields per §15 and immutable resolved execution spec; capture catalog/settings/approval revision and expected generation.
- [ ] **WS-T04.02** — Start request resolves live owner/role and stale catalog, validates inputs/secret refs and lease before process launch.
- [ ] **WS-T04.03** — Persist operation intent and idempotency key; executor receives trusted descriptor and typed spec, returns process/run identity.
- [ ] **WS-T04.04** — Recheck binding and approval immediately before dispatch; if unknown start result do not dispatch second time.
- [ ] **WS-T04.05** — Store process metadata with workspace, branch/head at start, log/artifact IDs; Stop/Resume exact execution and live RBAC.
- [ ] **WS-T04.06** — Test double-click/retry, crash before/after process start, UI switch, stale generation and revoked owner.

**Definition of Done:** One start per admitted operation; no redirect after UI switch, restart or changed task.

### WS-T05 — Workflow/DAG semantics

**Dependencies:** WS-T01–04.  
**Source anchors:** `internal/tasks/workflow.go; workflow_execution.go; task_secrets.go`.  
**Status:** PLANNED.

- [ ] **WS-T05.01** — Compile root and dependencies from same validated catalog snapshot; preserve dependsOn/order, cycle detection and input aggregation.
- [ ] **WS-T05.02** — Propagate immutable workspace binding and per-step IDs; output refs and env values scoped to workflow run.
- [ ] **WS-T05.03** — Maintain sequence/parallel/failure/cancel semantics, bounded logs/output and step-level permissions; no fallback to current global task list.
- [ ] **WS-T05.04** — Aggregate secret references and external resource requirements for all DAG nodes; validate independently before sensitive step.
- [ ] **WS-T05.05** — Handle catalog or source drift after workflow start via captured spec and safe source lease/revalidation; pause if incompatible.
- [ ] **WS-T05.06** — Test duplicate labels in other branch, dependency failure, parallel output collision, cancel/restart and secret revocation.

**Definition of Done:** Whole DAG executes intended source and outputs; no mixed branch steps or unauthorized dependency.

### WS-T06 — Task UI/history/log/control

**Dependencies:** WS-T02/04/05; WS-08.  
**Source anchors:** `web/featuremods task UI; session metadata and WebSocket`.  
**Status:** PLANNED.

- [ ] **WS-T06.01** — Display active workspace and task catalog, refresh, search/group, task inputs/preview and branch/head badge.
- [ ] **WS-T06.02** — Running task tabs freeze original workspace; workspace selector changes view only; display queue/busy/executor/stale reasons.
- [ ] **WS-T06.03** — List histories paginated by owner/project/workspace, exact task run and definition digest; protect output and artifacts.
- [ ] **WS-T06.04** — Reconnect WebSocket using execution ID and live permission; resize/input/stop only exact session; revoke stops new access.
- [ ] **WS-T06.05** — Preserve old task UI local; draft input keyed by workspace/task/catalog, invalidate incompatible stale draft.
- [ ] **WS-T06.06** — UI tests switch mid-run, two same-label tasks, refresh, lost connection/reconnect/stop and denied foreign access.

**Definition of Done:** User can run and control simultaneous tasks independently, without UI-induced routing changes.

### WS-T07 — Schedules and Git triggers

**Dependencies:** WS-T04/05; WS-07/10.  
**Source anchors:** `schedule_model.go; schedule_runtime.go`.  
**Status:** PLANNED.

- [ ] **WS-T07.01** — Add durable schedule owner/project/workspace/task ref, timezone, trigger policy and branch follow vs pinned commit; migrate old schedules paused until mapping.
- [ ] **WS-T07.02** — Resolve live user/role and current executor at trigger, never last UI selection; task command/cwd from scoped source.
- [ ] **WS-T07.03** — Git pull trigger validates declared repo/branch and safe pull conditions, uses lease and explicit policy; no unrelated workspace changes.
- [ ] **WS-T07.04** — Persist trigger occurrence ID, attempt and execution binding; handle duplicate trigger/restart/retry without duplicate start.
- [ ] **WS-T07.05** — Respect source drift, disabled/missing workspace, revoked owner, resource and secret policy; prohibit unauthorized unattended deploy.
- [ ] **WS-T07.06** — Test scheduled task and command across two workspaces, OR triggers, Git trigger, timezone/restart and manual start distinction.

**Definition of Done:** Schedule runs exact declared target or pauses with actionable reason, never fallback daemon.

### WS-T08 — Remote task execution

**Dependencies:** WS-T01–05; remote permission contract.  
**Source anchors:** `remote_access_tasks_preview.go; remote_access_task_pages.go; remote_access_task_prepare.go; remote_access_task_run.go; remote_access_long_task.go; remote_access_task_workflow.go`.  
**Status:** PLANNED.

- [ ] **WS-T08.01** — Inventory remote list/preview/short/long/DAG actions and capability versions; add workspace identity to authenticated selection.
- [ ] **WS-T08.02** — Bind pagination/task definition digest and preparation token to owner/project/workspace/generation and exact task spec.
- [ ] **WS-T08.03** — Route short and long runners through same executor/admission; no direct exec fallback; preserve E2EE and live Portal authorization.
- [ ] **WS-T08.04** — Check current workspace and role/approved native key at preparation/start/step/control, no implicit authorization by preview.
- [ ] **WS-T08.05** — Backward compatibility: negotiate scope, old clients only safe unambiguous legacy mode, reject multi-source requests missing binding.
- [ ] **WS-T08.06** — Test stale pagination/preview, revoke during stream, wrong workspace, old client, executor down and correct cancel.

**Definition of Done:** Remote tasks run same validated scope as local UI; no E2EE/permission regression.

### WS-T09 — AI sử dụng task

**Dependencies:** WS-T04/05 + WS-AI02/08.  
**Source anchors:** `agent tool registry; existing approved command/task lanes`.  
**Status:** PLANNED.

- [ ] **WS-T09.01** — Inventory actual advertised AI capabilities and task execution entrypoints; do not assume an existing task.run provider tool.
- [ ] **WS-T09.02** — Expose supported task selection/preview under conversation workspace; typed stable task ref and digest, not label shell substitution.
- [ ] **WS-T09.03** — Route execution through same admission/resource/secret gates and explicit owner approval as UI; no automatic elevation from COLLECT.
- [ ] **WS-T09.04** — Canonical result records task_run_id/workspace binding/status/output digest and known/unknown distinction.
- [ ] **WS-T09.05** — Reuse existing receipt delivery, Auto Feedback/Continue, cancellation and recovery; no replay of task with unknown side effects.
- [ ] **WS-T09.06** — Test AI same-label selection, forbidden deploy, stale catalog, provider tool rejection and correct task receipt.

**Definition of Done:** AI can invoke only authorized supported task lane on its bound workspace; if capability unavailable it is explicit.

### WS-T10 — Script compatibility & toolchain

**Dependencies:** WS-10; WS-T03.  
**Source anchors:** `deploy profiles; task execution adapters`.  
**Status:** PLANNED.

- [ ] **WS-T10.01** — Collect real tasks.json and script inventory per project; classify relative/VS Code variables, /workspace, host absolute, dependency/toolchain, Docker/SSH/deploy.
- [ ] **WS-T10.02** — Provide stable executor /workspace, HOME/tmp and PATH profile; verify Git metadata and current tools (Python/Go/Java/Nim etc. only as project requires).
- [ ] **WS-T10.03** — Separate build/dist/target/artifacts/temp/venv per workspace/run; approved immutable or concurrent-safe dependency download caches.
- [ ] **WS-T10.04** — Handle Docker build via allowed builder API/profile, namespace Compose/container/volume/port, no unrestricted host socket.
- [ ] **WS-T10.05** — Document host absolute path incompatibilities and explicit adapter or script migration; no blind rewrite or mounting foreign roots.
- [ ] **WS-T10.06** — Run unchanged real safe build/test scripts in two workspaces, verify correct branch output and no cross-write.

**Definition of Done:** Relative and supported /workspace scripts pass; each incompatible real script has tracked mitigation/owner acceptance.

### WS-T11 — Resource locks and deployment

**Dependencies:** WS-07/10; WS-T04/05.  
**Source anchors:** `task policy; resource registry; deployment approvals`.  
**Status:** PLANNED.

- [ ] **WS-T11.01** — Admin define resource IDs for shared targets (deployment, DB, service, port, mutable output); canonical identity and ACL.
- [ ] **WS-T11.02** — Classify arbitrary scripts as potentially mutating; require trusted execution profile for resource-sensitive operations.
- [ ] **WS-T11.03** — Bind task/step/resource lease to owner/workspace/run and exact target; ordered acquisition, timeout, fencing and UNKNOWN reconcile.
- [ ] **WS-T11.04** — Keep existing taskdeckApproval deploy checks; task-controlled JSON cannot remove server-mandatory policy, optional resource declarations only narrow/add requirements.
- [ ] **WS-T11.05** — Deploy references approved artifact digest and target; no auto production deploy; distinguish build vs deploy privileges.
- [ ] **WS-T11.06** — Test conflicting deployment/resource queues, independent target parallelism, policy tampering, revoke/cancel/unknown.

**Definition of Done:** Shared target safety independent of source separation; no branch-edit bypass of required approval.

### WS-T12 — Task secrets

**Dependencies:** WS-T04/05/11; WS-10.  
**Source anchors:** `task_secrets.go; shared auth; executor env`.  
**Status:** PLANNED.

- [ ] **WS-T12.01** — Map secret reference to owner/project/workspace/profile/target permissions; no plaintext in catalog, preview, journal or API.
- [ ] **WS-T12.02** — Authorize at start and sensitive dependency dispatch; ensure independent secret use vs task execution roles.
- [ ] **WS-T12.03** — Inject minimal secret into correct executor/run via protected channel and short lifetime; no daemon-wide env or other owner HOME.
- [ ] **WS-T12.04** — Redact stdout/log/debug and errors where possible; document arbitrary script can read a secret it is explicitly allowed to use.
- [ ] **WS-T12.05** — Revocation blocks new dispatch, reconcile running process, avoid promise to recall bytes already exposed; audit safe metadata.
- [ ] **WS-T12.06** — Test denied/allowed reference, dependency secret, stale approval, other workspace/owner, env override and redaction.

**Definition of Done:** No unauthorized secret delivery; existing valid local secret workflow preserved.

### WS-T13 — Compatibility regression

**Dependencies:** WS-T01–12.  
**Source anchors:** `existing tasks tests; user safe fixture inventory`.  
**Status:** PLANNED.

- [ ] **WS-T13.01** — Collect current parser/task/workflow/variables/secret/schedule/remote regression cases and map to new resolver tests.
- [ ] **WS-T13.02** — Create representative branch-specific catalogs plus real safe task scripts, dependency output, path and toolchain cases.
- [ ] **WS-T13.03** — Run unchanged local and trusted legacy flows, compare command/cwd/env/output; record deliberate differences.
- [ ] **WS-T13.04** — Test existing API/UI client compatibility and missing workspace scope behavior; no silent fallback.
- [ ] **WS-T13.05** — Document project-specific migration checklist and unsupported capabilities; get approval for script changes where required.

**Definition of Done:** Existing supported tasks pass or explicit approved migration; no untracked compatibility gap.

### WS-T14 — Integrated task acceptance

**Dependencies:** WS-T01–13; WS-10 real Docker.  
**Source anchors:** `CI; disposable Docker fixtures`.  
**Status:** PLANNED.

- [ ] **WS-T14.01** — Execute T01–T10 in §10 on exact image, two users × two workspaces and concurrent same-owner tasks.
- [ ] **WS-T14.02** — Exercise integration branch build while feature tasks continue; same relative path and task label outputs prove scope.
- [ ] **WS-T14.03** — Restart browser/broker/executor and trigger schedule/remote; verify exact task/run history and no duplicate execution.
- [ ] **WS-T14.04** — Inject stale catalog, lease conflict, executor down, revoked access and resource conflict; inspect process and audit evidence.
- [ ] **WS-T14.05** — Run selected actual user tasks in safe environment and record results/limitations, no production deploy.

**Definition of Done:** All T cases PASS; live actual script compatibility recorded, remaining blockers prevent release.

### WS-AI01 — Durable conversation binding

**Dependencies:** WS-01/03; WS-05.  
**Source anchors:** `agentchat/store.go; agent_chat_sessions.go; agent_conversations_api.go`.  
**Status:** PLANNED.

- [ ] **WS-AI01.01** — Add versioned immutable logical binding to session and journal index; separate legacy Workspace path from trusted workspace_id/repo_id/generation.
- [ ] **WS-AI01.02** — New session defaults to selected authorized workspace; backend validates role and project; provider config still owner/project scoped.
- [ ] **WS-AI01.03** — List/filter/rename/archive/restore preserve binding; same conversation open in multiple tabs with CAS; no UI-based global path mutation.
- [ ] **WS-AI01.04** — Explicit rebind/fork endpoint checks pending run/tool/receipt/approval and target owner; transition event preserves historical binding.
- [ ] **WS-AI01.05** — Migration old sessions explicit mapping, ambiguous unbound read-only; no automatic bind to most recently selected source.
- [ ] **WS-AI01.06** — Test parallel conversations, stale revision, missing target, restart, imported session, pending/unknown rebind refusal.

**Definition of Done:** Every executable conversation has authorized durable binding; historical source remains attributable.

### WS-AI02 — Shared execution resolver

**Dependencies:** WS-AI01; WS-01/10.  
**Source anchors:** `agent_run_routing.go; agent_run_api.go; agent_chat_messages.go; scheduler entrypoints`.  
**Status:** PLANNED.

- [ ] **WS-AI02.01** — Inventory every Legacy/Unified request, tool admission, provider feedback, background scheduler, native preflight and debug path using s.Workspace/path-derived identity.
- [ ] **WS-AI02.02** — Resolve execution from persisted binding and verified principal; freeze per operation; no request/model-controlled host path.
- [ ] **WS-AI02.03** — Extend RunSpec/context snapshot/TaskPlan and executor routing to persistent parent workspace and isolated run child; validate correct user repo.
- [ ] **WS-AI02.04** — Refactor stores/runtime managers/locks keyed by owner/project/workspace, avoid mutating shared Server; preserve provider config owner.
- [ ] **WS-AI02.05** — Recheck live authority and executor generation before side effects, deny missing/unavailable/foreign, no local default fallback.
- [ ] **WS-AI02.06** — Test Legacy + Unified identical path different branch, scheduler without UI, forged spec/snapshot, wrong repo, executor failure.

**Definition of Done:** All AI lanes in inventory resolved or fail closed; no global source routing.

### WS-AI03 — COLLECT/PATCH/UCE/UCC/UCR native routing

**Dependencies:** WS-AI02; WS-06/07/10.  
**Source anchors:** `agent_chat_native_collection.go; agent_chat_collection_flow.go; agent_run_collection.go; agent_run_patch.go; agent_uce_proposal.go`.  
**Status:** PLANNED.

- [ ] **WS-AI03.01** — Route COLLECT parse/validate/queue/run/read observation to exact executor source and scoped runtime; no daemon preflight execution.
- [ ] **WS-AI03.02** — Bind UCC path resolution and package identity to execution scope, validate project/native identity and target relative paths.
- [ ] **WS-AI03.03** — Route PATCH proposal/approval/publication/queue/run/receipt using same binding and workspace lease; check expected generation and file state before write.
- [ ] **WS-AI03.04** — Retain UCE compact grammar, exact search/replace, no Python PATCH fallback; existing denial and no-execution evidence remain authoritative.
- [ ] **WS-AI03.05** — UCR/COLLECT/PATCH feedback delivery matches original call/attempt/native run/receipt; no receipt synthesized from foreign workspace.
- [ ] **WS-AI03.06** — Support manual and Agent native lanes under same storage/lock boundary, independent permissions and private queue visibility.
- [ ] **WS-AI03.07** — Test identical filename content A/B, stale ref/patch, mixed action scope, lost ACK, executor down, rejected operation did not execute.

**Definition of Done:** Native execution never touches other workspace; exact canonical receipt and protocol compatibility.

### WS-AI04 — Evidence, Manifest and reference registry

**Dependencies:** WS-AI02/03; WS-06.  
**Source anchors:** `agent_uce.go; agent_uce_command.go; agent_uce_receipt.go; UCM/UCC resolver and Manifest`.  
**Status:** PLANNED.

- [ ] **WS-AI04.01** — Inventory reference issuers/recall/archives (C/L/F/path IDs etc. as implemented); include owner/project/workspace/generation and issuing call provenance.
- [ ] **WS-AI04.02** — Bind Manifest runtime/tool capabilities and path mapping to actual executor, not daemon or another branch; avoid repeated help injection.
- [ ] **WS-AI04.03** — Resolve ref only if current scope and exact evidence/file identity match; detect expired/foreign/drifted ref with actionable typed reason.
- [ ] **WS-AI04.04** — Preserve historical evidence in journal with source provenance; distinguish read-only historical recall from authority to mutate current source.
- [ ] **WS-AI04.05** — Invalidate affected refs on source discontinuity, targeted recollect only required ranges/files; retain unchanged refs where existing proof valid.
- [ ] **WS-AI04.06** — Test same file across workspace, old generation, cross-owner recall, duplicate reference, ordinary commit/no unnecessary COLLECT and bounded evidence.

**Definition of Done:** No stale/foreign ref grants edit; current valid evidence reused and Manifest scope correct.

### WS-AI05 — Source transition & AI checkpoint

**Dependencies:** WS-07; WS-AI01–04.  
**Source anchors:** `conversation binding; Git mutation adapter; continuation journal`.  
**Status:** PLANNED.

- [ ] **WS-AI05.01** — On explicit workspace switch of UI, do nothing to conversation; verify selection event does not alter journal/cache.
- [ ] **WS-AI05.02** — On actual checkout/merge/rebind, stop new conflicting operations at safe boundary; identify active calls, pending approvals/UNKNOWN.
- [ ] **WS-AI05.03** — Persist old/new binding and generation transition; current provider reply with old source binding can be retained historical but not execute stale tool.
- [ ] **WS-AI05.04** — Invalidate pending unexecuted approvals/packages as necessary, preserve original receipt and no-replay guard; review unknown before transition.
- [ ] **WS-AI05.05** — Provide one concise source-change event with refs/affected paths/provenance to AI, preserve goals/decisions/history; request targeted verification.
- [ ] **WS-AI05.06** — Resume only with live opt-in, same valid scope/approved target and no blocker; conflict lifecycle visible.
- [ ] **WS-AI05.07** — Test direct terminal branch change, in-flight provider response, commit vs lineage change, stale PATCH and rebind without context loss.

**Definition of Done:** No old-source mutation after switch; ordinary edits don't unnecessarily stop AI or reset cache.

### WS-AI06 — Context preservation & cache

**Dependencies:** WS-AI01/04/05.  
**Source anchors:** `agent_chat_context_request.go; agent_chat_retry.go; agent_chat_cache_diagnostics.go; contextcompact; PROMPT_CACHE_AFFINITY.md`.  
**Status:** PLANNED.

- [ ] **WS-AI06.01** — Inventory affinity key and accepted window scope; preserve existing provider endpoint/model/config/owner identity and add workspace only where real source binding requires.
- [ ] **WS-AI06.02** — Keep canonical full history and existing archive/recall/accepted window policy; no compact on UI selection, HEAD/commit, token estimate or cache miss.
- [ ] **WS-AI06.03** — Record source transition once only when actual binding changes; retain historical observations with provenance; no per-request dynamic HEAD in stable instruction prefix.
- [ ] **WS-AI06.04** — Keep existing hard-limit recovery and UCE/UCC/UCR projection; local serializer/provider limit only; do not lower quality by stripping evidence.
- [ ] **WS-AI06.05** — Define affinity epoch reason for genuine workspace rebind; no cross-owner/source cache identity; maintain stable same-scope request prefix.
- [ ] **WS-AI06.06** — Add matched synthetic wire-prefix tests, archive/recall and actual limit cases; measure bytes/token usage/recollect counts/cache usage separately, not guarantee provider cache hit.
- [ ] **WS-AI06.07** — Run approved long-context live comparison at final gate; report provider/model-specific weighted hit and decision quality without secrets.

**Definition of Done:** Unrelated user/branch/UI changes cause no prefix churn or compact; actual limit recovery still works; quality preserved.

### WS-AI07 — Schedulers, AF/AC, retries and recovery

**Dependencies:** WS-AI01–05; WS-06/07/10.  
**Source anchors:** `agent_chat_continuation.go; agent_chat_auto_feedback.go; agent_chat_plan_coordinator.go; agent_run_continuation.go; agent_chat_session_automation.go`.  
**Status:** PLANNED.

- [ ] **WS-AI07.01** — Discover active sessions by durable binding and owner, no dependency on current browser tab or primary root; fairness/concurrency and backoff scoped.
- [ ] **WS-AI07.02** — Revalidate Auto Continue/Feedback/Patch/Collection and current provider selection on each admission; pinned + live where required; preserve manual OFF/Cancel.
- [ ] **WS-AI07.03** — Keep AC-06/07 acknowledged success ambiguity check and no-work policy, AF-01–09 distinct repair/unlimited and exact-repeat brakes, no generic false blocker.
- [ ] **WS-AI07.04** — Route provider hot-switch/retry and canonical unsent feedback to original bound conversation, no duplicate native action or stale response replay.
- [ ] **WS-AI07.05** — Recovery after browser/daemon/broker/executor restart: reconcile prepared/sending/acknowledged/unknown states, exact native/process IDs and receipt delivery.
- [ ] **WS-AI07.06** — Executor unavailable queues/backoffs safe unsent operations; no fallback; show precise consent/scope/executor/repair reason and next retry.
- [ ] **WS-AI07.07** — Test multi-workspace concurrent scheduler, executor loss, denied/stale admission, distinct vs repeated repair, unknown receipt and owner cancel.

**Definition of Done:** AI continues automatically on own workspace; never needs Send/Resume merely because UI/source selection elsewhere changed.

### WS-AI08 — Automation approval isolation

**Dependencies:** WS-AI01/02/05; WS-07/10.  
**Source anchors:** `agent_automation_permission.go; agent_chat_ask_user.go; agent_chat_session_automation.go; agent_run_database_permission.go`.  
**Status:** PLANNED.

- [ ] **WS-AI08.01** — Inventory permission types and lifetime (Auto Patch/Collection/Feedback/Continue, exact/all command, DB write/table, task/deploy); preserve independent rights.
- [ ] **WS-AI08.02** — Extend approval identity with workspace and generation/source scope as applicable, current owner/project/conversation and exact operation; explicit owner confirmation, CAS.
- [ ] **WS-AI08.03** — Keep CMD all/exact argv/cwd and current local fences; shared enable only after actual executor and auth tests, not auto-enable from plan.
- [ ] **WS-AI08.04** — Enforce pinned AND live run scope, revocation revision and stale save protection; no provider text/choice label treated as authorization.
- [ ] **WS-AI08.05** — Database scope profile/DB/table/effect, restart lifetime unchanged, no new conversation/import inheritance; task/deploy secrets remain separate.
- [ ] **WS-AI08.06** — Rebind/scope discontinuity invalidates affected approvals and asks explicit review; ordinary unchanged invocation retains authorized scope.
- [ ] **WS-AI08.07** — UI shows active grant, scope/lifetime/revoke, exact command review and native policy; test stale/foreign/old generation, revoke, same script different cwd and import.

**Definition of Done:** All grants are owner/workspace scoped; no escalation or stale revival; supported current approvals work.

### WS-AI09 — TaskPlan, Unified Run & Coordination

**Dependencies:** WS-AI01/02/07; WS-03/09.  
**Source anchors:** `agentrun/workspace.go; report.go; agent_task_workflows.go; agent_run_api.go`.  
**Status:** PLANNED.

- [ ] **WS-AI09.01** — Extend RunSpec/Snapshot immutable binding with persistent workspace and optional run child; validate parent repo and exact base SHA.
- [ ] **WS-AI09.02** — Run Manager DAG/coordination chooses explicitly authorized child workspace, never source from current UI or another user's repo.
- [ ] **WS-AI09.03** — Per-run provider/config, tool scope, quotas and cancellation, same parent mutation leases where applicable.
- [ ] **WS-AI09.04** — TaskPlan acceptance criteria/evidence scoped to source; no treat successful provider text or native PASS as objective accepted without current checks.
- [ ] **WS-AI09.05** — IntegrationReport from child to correct parent/base, review digest and exact target; no automatic merge or branch mutation.
- [ ] **WS-AI09.06** — Persist/recover run graph, child worktree and output receipts; orphan/unknown handling; no deleting active child.
- [ ] **WS-AI09.07** — Test parallel DAG across workspaces, correct integration diff, cancel one run, stale snapshot, restart and native result identity.

**Definition of Done:** Legacy and Unified share scope rules; run child integration and task acceptance are correct.

### WS-AI10 — Conversation sharing & import

**Dependencies:** WS-AI01/08/12; MU sharing protections.  
**Source anchors:** `agentchat/conversation_sharing.go; agent_conversation_shares_test.go; server share APIs`.  
**Status:** PLANNED.

- [ ] **WS-AI10.01** — Keep private/public project view and recipient import separate from execution rights; live membership and sharing visibility enforced.
- [ ] **WS-AI10.02** — Share historical transcript/source branch metadata only as policy permits; redact secret/unsafe runtime paths and restrict artifact download.
- [ ] **WS-AI10.03** — Import creates recipient-owned conversation and requires explicit authorized workspace (or unbound read-only until selected).
- [ ] **WS-AI10.04** — Clear inherited provider previous-response, run/tool executable state, approval/command/DB grants, credentials and native refs; retain provenance.
- [ ] **WS-AI10.05** — If matching branch absent, offer create/open approved ref, no access to sender tree; old source evidence not mutation authority.
- [ ] **WS-AI10.06** — Test public/private visibility, revoked share, recipient own provider/source, forged sender workspace/receipt, artifact download and idempotent import.

**Definition of Done:** Sharing content never grants access to another user's execution/source or secrets.

### WS-AI11 — AI Chat UI and diagnostics

**Dependencies:** WS-AI01/07/08/10.  
**Source anchors:** `web/featuremods/agentchat.js; agent_chat_debug_report.go`.  
**Status:** PLANNED.

- [ ] **WS-AI11.01** — Show conversation-bound workspace, branch/head hint, lifecycle and runtime status independently of global selection.
- [ ] **WS-AI11.02** — New conversation workspace picker, open workspace button, explicit rebind/fork with preview and blocked/pending/unknown explanation.
- [ ] **WS-AI11.03** — Display bound source on tool cards, patch approval, COLLECT result, TaskPlan/Run Manager and historical receipt where known; no foreign path leak.
- [ ] **WS-AI11.04** — Auto Continue/Feedback/Retry and approval UI show precise scope and reason; keep questionnaire/Allow all interaction compatible.
- [ ] **WS-AI11.05** — Debug exports safe IDs/generation/run/receipt and routing decision, no absolute private path or secret; distinguish provider vs workspace failure.
- [ ] **WS-AI11.06** — Browser tests multiple tabs, source UI switch while streaming, stale rebind/approval, reload and historical/imported card.

**Definition of Done:** Users can verify where AI acts and why paused without changing binding accidentally.

### WS-AI12 — Native History/artifact and exact receipts

**Dependencies:** WS-06; WS-AI03/04.  
**Source anchors:** `agent_uce_receipt.go; agent_uce_delivery.go; agent_uce_predecessor.go; native History`.  
**Status:** PLANNED.

- [ ] **WS-AI12.01** — Map canonical native package/queue/receipt/artifact IDs to owner/project/workspace/generation/conversation/run; use server-owned metadata.
- [ ] **WS-AI12.02** — Keep manual vs private Agent visibility, rollback aliases, exact predecessor and dependency safety; no filename-only ownership.
- [ ] **WS-AI12.03** — Archive/recall/download authorize exact record and scope, including shared transcript redaction; prevent traversal/symlink/cross-workspace.
- [ ] **WS-AI12.04** — Reconcile durable feedback state and native result after process restart; ACK only exact matching receipt, unknown remains fenced.
- [ ] **WS-AI12.05** — Migrate old unmarked records only with evidence; ambiguous read-only, no delete or automatic replay/retirement.
- [ ] **WS-AI12.06** — Test two same-name archives, retry alias collision, lost ACK, private manual History access, stale/foreign evidence and cleanup.

**Definition of Done:** Physical storage isolation plus canonical receipt provenance; all existing safety guards retained.

### WS-AI13 — Migrate existing AI sessions

**Dependencies:** WS-11; WS-AI01–12.  
**Source anchors:** `agentchat/store.go; migration and journal adapters`.  
**Status:** PLANNED.

- [ ] **WS-AI13.01** — Inventory session owner/project/path, provider config reference, history/archive/attachment counts, tool/run states and current approvals.
- [ ] **WS-AI13.02** — Admin/user explicit source mapping; ambiguous/foreign mappings unbound read-only, no guessing from branch name or latest UI.
- [ ] **WS-AI13.03** — Preserve canonical transcript/receipt bytes/digests, source provenance and old evidence read-only where scope cannot be proven.
- [ ] **WS-AI13.04** — Reconcile provider state, previous-response compatibility, outstanding native operations; do not replay UNKNOWN or resend acknowledged feedback.
- [ ] **WS-AI13.05** — Preserve only approvals still valid under new scope and policy; require fresh consent on source change, no shared/import inheritance.
- [ ] **WS-AI13.06** — Run dry-run and restore, check counts/digests and current session usability; record rollback retaining new conversation progress.

**Definition of Done:** No history loss or incorrect scope transfer; old sessions remain readable and safely resumable where proven.

### WS-AI14 — Integrated AI acceptance

**Dependencies:** WS-AI01–13; WS-10/13.  
**Source anchors:** `Go/JS/Python regression, mock providers, real approved fixture`.  
**Status:** PLANNED.

- [ ] **WS-AI14.01** — Run A01–A12 exact revision, Legacy and Unified, two users and same user across multiple workspaces.
- [ ] **WS-AI14.02** — Reuse AF/AC/CMD/CLP regression suite, native no-execution/ACK/unknown and shared auth tests; extend scope fixtures instead of duplicating all suites.
- [ ] **WS-AI14.03** — Verify actual source bytes and hashes before/after COLLECT/PATCH/UCE, stale refs and source transitions; no cross-owner or branch mutation.
- [ ] **WS-AI14.04** — Exercise long-running Auto Continue/Feedback, hot-switch, browser/daemon/executor restart, sharing and rebind; record exact provider/native counts.
- [ ] **WS-AI14.05** — Compare full-history/cache-prefix and actual hard-limit recovery, safe live provider telemetry; no preemptive compact or protocol changes.
- [ ] **WS-AI14.06** — Document all results with SHA/image/commands/job IDs and remaining live owner blockers; no fake DONE.

**Definition of Done:** All A cases PASS and live provider safe fixture accepted; no outstanding isolation/data-loss/native replay defect.

**Initial subtask count:** 276; 0/276 verified. Parent total remains 41. Update counts from actual checkbox state, not estimates.

| Group | Parent IDs | Subtasks | Verified |
|---|---:|---:|---:|
| Core | 13 | 104 | 0 |
| Tasks | 14 | 82 | 0 |
| AI Agent | 14 | 90 | 0 |
| Total | 41 | 276 | 0 |

## 15. Detailed contracts — chuẩn chung trước khi viết adapters

Các schema, tên field và endpoint dưới đây là thiết kế target, không phải claim API đã tồn tại. WS-01 phải chốt version, kiểu dữ liệu, giới hạn và compatibility dựa trên store hiện hành. Không thêm database mới chỉ vì ví dụ dùng relational schema; dùng transaction/CAS và durable recovery có sẵn nếu đáp ứng invariant.

### 15.1 Registry và uniqueness

| Record | Required fields / state | Uniqueness và invariant |
|---|---|---|
| Project | project_id, native_identity_ref, remote_policy_id, config_revision, mode, migration_epoch, lifecycle | ID không đổi theo tên hoặc đường dẫn; canonical remote do admin xác nhận |
| UserRepository | repo_id, project_id, owner_id, managed_root_ref, remote_policy_ref, state, revision, created/updated | Mặc định unique (project, owner); không reuse repo ID sau delete; credentials là opaque ref |
| Workspace | workspace_id, project_id, owner_id, repo_id, root_ref, kind, expected_branch/ref, observed_head, generation, state, revision, executor_profile_id, runtime_namespace_ref | Unique root và workspace ID, owner/project khớp repository; branch name không phải PK |
| Executor | executor_id, workspace_id, image_digest, generation, instance_identity, capabilities, state, last_heartbeat, provision_intent_id | Một active generation cho mỗi workspace/namespace; không nhận instance chưa verify |
| ConversationBinding | conversation_id, owner_id, project_id, workspace_id, repo_id, source_generation, binding_revision, mode, previous_binding_ref | Canonical conversation owner vẫn là journal owner; chỉ một current execution binding |
| ExecutionOperation | operation_id, idempotency_key, kind, actor, workspace_binding_snapshot, resolved_spec_digest, state, attempts, lease_tokens_ref, native/process_id, receipt_ref | Unique trong scope owner/project; cùng key khác payload phải reject; no duplicate start |
| NativeReceipt | receipt_id, operation_id, call_id, run_id, attempt, package_digest, result_digest, native_session_id, workspace_id, generation, outcome, delivery_state | Receipt immutable sau commit; exact identity cho ACK/recall; khác source không dùng lại |
| TaskCatalog | workspace_id, root_id, generation, definition_digest, settings_digest, parser_version, task_ids | Cache không phải authority; trước execute verify current commitment |
| Grant | grant_id, owner_id, project_id, workspace_id, conversation_id nếu applicable, scope, permission_revision, lifetime, revoked_at, provenance | Current authority không suy diễn từ historical answer; pinned/live intersect |
| Lease | lease_id, lock_kind, resource_id, holder_operation, fencing_token, state, heartbeat/expiry | Stale holder không release/extend token mới; expiry không chứng minh side effect đã dừng |
| TransitionIntent | intent_id, type, old_binding, target, expected_revision, checkpoint, outcome, evidence_ref | CAS, persist trước side effect; retry/reconcile idempotent, không erase unknown |
| AuditEvent | event_id, actor_id, project_id, workspace_id, operation_id, action, decision, reason, revisions, timestamp | Append-only, redacted; không secret, full prompt hay native raw payload mặc định |

Registry giữ metadata control-plane ngoài source tree. Source có thể chứa file cấu hình native identity cần để runtime hoạt động, nhưng không có authority quyết định owner/project hoặc mount. Nếu dùng đường dẫn thật nội bộ, resolve canonical và verify filesystem identity với trusted root; tránh TOCTOU bằng handle/descriptor hoặc mount binding đã pin, không chỉ prefix string. Không expose root host cho browser/AI mặc định. Mỗi operation chụp dữ liệu bất biến; không copy pointer mutable preferences vào queue.

### 15.2 Admission pipeline (áp dụng cho tất cả write/exec)

1. Authenticate request hoặc worker lease; resolve actor thực, không lấy owner từ body/model.
2. Authorize project membership, role/capability và current workspace owner/access; reject archived/unbound/quarantined.
3. Load binding theo opaque ID, compare expected revision/generation và target source; resolve repo/executor/runtime descriptor.
4. Validate requested task/tool/action against exact catalog/evidence/digest, current grants and pinned scopes; preview không cấp quyền.
5. Derive lock requirements từ policy server, không cho caller hạ loại lock; acquire sorted leases; recheck steps 2–4 sau khi chờ.
6. Write operation intent/idempotency record và resolved spec commitment; chuẩn bị secret tối thiểu theo target, không log.
7. Dispatch vào executor xác thực đúng generation; persist process/native ID và known admission outcome; nếu response lost, reconcile theo operation ID, không gửi lại tùy tiện.
8. Stream output với authorization hiện hành, scope run; store terminal receipt, hashes và evidence; recheck source/resource state nếu cần.
9. Release lease chỉ khi terminal hoặc verified no-execution; UNKNOWN giữ fence liên quan và show reconciliation action.
10. Update audit/history/AI canonical feedback đúng original binding, ACK chính xác; no duplicate native side effect, no replay merely to obtain receipt.

Read paths cũng phải resolve owner/project/workspace và current access; pagination/preview/cache không bỏ qua live authorization. Long-lived stream revalidate theo existing live revocation policy; stop future control/output sau revoke, không hứa thu hồi bytes đã phát.

### 15.3 Request/response contract (ví dụ JSON)

Create workspace: caller chỉ cung cấp repo/ref đã được phép, display name và kiểu. Không nhận path/UID/image arbitrary.

```json
{
  "repository_id": "repo-a",
  "kind": "personal",
  "checkout": {"mode": "tracking_branch", "ref": "refs/remotes/origin/feature-a"},
  "display_name": "Feature A",
  "expected_repository_revision": 12,
  "idempotency_key": "create-opaque-request"
}
```

Response projection: chỉ trả những trường actor được phép xem.

```json
{
  "workspace_id": "ws-a",
  "repository_id": "repo-a",
  "generation": 1,
  "revision": 1,
  "branch": "feature-a",
  "head": "<commit-sha>",
  "state": "READY",
  "capabilities": ["files.read", "task.run"],
  "operation_id": "op-create-a"
}
```

Task start / preview commitment (mở rộng API hiện có thay vì duplicate runner):

```json
{
  "workspace_id": "ws-a",
  "expected_generation": 7,
  "task_ref": "opaque-workspace-task-ref",
  "catalog_digest": "<sha256>",
  "preview_token": "opaque-reviewed-token",
  "inputs": {"target": "debug"},
  "idempotency_key": "start-opaque-request"
}
```

Conversation rebind: chỉ owner đã được phép, explicit review, không automatic từ workspace selector.

```json
{
  "target_workspace_id": "ws-integration",
  "expected_conversation_revision": 42,
  "expected_binding_revision": 3,
  "expected_target_generation": 2,
  "mode": "rebind",
  "review_token": "opaque-reviewed-token"
}
```

Error response: machine-readable, không expose hidden path/name/foreign resource.

```json
{
  "code": "SOURCE_GENERATION_CHANGED",
  "message": "Source changed after preview. Reload the workspace and review the operation.",
  "retryable": false,
  "requires_review": true
}
```

Review token ràng buộc actor/project/workspace/generation/action/target/spec digest/permission revision/expiry và nonce; no authority after scope drift. Replay cùng idempotency key + exact payload trả operation đã tồn tại; khác payload conflict. Token thực thi one-shot hoặc dùng transaction consumed marker. Không lưu raw secret trong token. Field names finalize cùng existing API conventions.

### 15.4 Endpoint và action checklist

| Action | Input/guard chính | Output / side effect |
|---|---|---|
| List/inspect workspaces | live membership, owner scope, cursor | metadata, state, branch/head hint; no hidden source |
| Repository prepare/fetch | approved remote/repo, permission, expected revision | async operation, exact resolved refs, no arbitrary remote |
| Workspace create/open | repo/ref/kind, idempotency, quota | existing authorized workspace hoặc durable provisioning intent |
| Rename display | ID + revision | đổi label, không đổi path/binding |
| Git preview | operation enum, target ref/SHA, generation | exact source/target/index/dirty state, warnings, review token |
| Git execute/abort | preview token, current generation, lease, explicit action | result/conflict state, source transition if applicable |
| Archive/remove | active references + dirty/unpushed review, admin/owner policy | tombstone/retention; no destructive default |
| Reconcile | exact operation/executor/receipt, authority | observed evidence and safe next action; no arbitrary restart/replay |
| Files/Editor | workspace ID + relative virtual path + version | scoped bytes/list/save, conflict on stale file |
| Start Terminal/Task | workspace binding + permission/spec, lease | immutable process/session metadata |
| Stream/Stop/Resume | exact execution ID + live auth | scoped stream/control; resume may mean reconnect, not rerun |
| Schedule create/update | owner workspace, trigger/task/ref policy | durable schedule; review changes before enable |
| AI create/rebind/fork | conversation + authorized workspace, revision/receipt checks | durable binding transition or new journal |
| AI approval | exact call/receipt/proposal + binding + grant revision | durable scoped decision, no new permission by provider label |
| Artifact/History download | exact owner-visible artifact/receipt ID | bounded stream, checksum, live authorization |
| Admin migration/rollback | verified backup, mapping, gate, migration epoch | manifest/report with actual evidence |

### 15.5 State transition truth table

| Object / from | Event | To | Guard and recovery |
|---|---|---|---|
| Workspace PROVISIONING | clone/tree/executor verify | READY | root/repo identity valid, registry committed |
| PROVISIONING | partial failure | UNAVAILABLE or QUARANTINED | preserve intent and data; cleanup only proven empty managed temporary root |
| READY | switch/merge requested | DRAINING | block new conflicting admissions, old execution retains binding |
| DRAINING | active writer ended and verified | SWITCHING/MERGING | exact preview still current, permission and lease live |
| DRAINING | cancellation or timeout before effect | READY | release correct token, no source change |
| SWITCHING/MERGING | exact Git success | READY | update source lineage/generation, task catalog/evidence invalidation |
| MERGING | conflict | CONFLICT | keep merge state, authorized resolution only |
| CONFLICT | continue/abort verified | READY or CONFLICT | actual Git state authoritative; don't fabricate clean |
| any active | executor lost / foreign root / drift uncertain | UNAVAILABLE or QUARANTINED | block dispatch, reconcile exact identity; no primary fallback |
| READY | archive confirmed | ARCHIVED | no live/pending/unknown references; preserve retained history |
| Operation PREPARED | verified dispatch start | RUNNING | persist native/process ID and generation |
| PREPARED/STARTING | response lost | UNKNOWN | query exact operation; no second launch until proof |
| RUNNING | terminal proof | SUCCESS/FAILED/CANCELLED | canonical result, known outcome, lease release |
| UNKNOWN | terminal/no-execution proof | terminal or safe retry candidate | evidence reviewed and exact attempt identity; new attempt only after authority |
| Conversation BOUND | view selector changes | BOUND | no journal rewrite or egress |
| BOUND | approved rebind with safe checkpoint | BOUND(new) | generation/revision transition, grants and source evidence revalidate |
| Legacy/unmapped | unknown mapping | UNBOUND | read-only; user selects approved target and reviews state |

### 15.6 Error catalogue and user recovery

| Code đề xuất | Meaning | Next action |
|---|---|---|
| WORKSPACE_SCOPE_DENIED | actor not authorized for binding | no retry; choose allowed scope / administrator review |
| WORKSPACE_BINDING_REQUIRED | missing or legacy ambiguous source | choose explicit workspace, preserve read-only history |
| WORKSPACE_NOT_READY | provisioning, archived, conflict, quarantine | show current state and allowed recovery |
| WORKSPACE_BUSY | conflicting lease/process | wait/drain/stop specific authorized session; don't stop all users |
| BRANCH_ALREADY_CHECKED_OUT | same repo branch occupied | open existing, create new branch or detached build |
| DIRTY_WORKTREE_REVIEW_REQUIRED | dirty/untracked/merge state | user commits/stashes/resolves explicitly; no automatic reset |
| SOURCE_GENERATION_CHANGED | preview/tool references stale | reload and targeted fresh evidence |
| STALE_TASK_DEFINITION | task/catalog changed | review new definition, no automatic same-label remap |
| EXECUTOR_UNAVAILABLE | executor down/missing/wrong generation | reconcile/recreate safely; no daemon fallback |
| EXECUTION_SCOPE_DENIED | missing task/tool/secret/resource grant | explicit current scoped authorization |
| RESOURCE_BUSY | shared deployment/service locked | wait/inspect scoped lease, no force release |
| NATIVE_OUTCOME_UNKNOWN | side effect outcome ambiguous | reconcile exact receipt/attempt; no replay |
| APPROVAL_STALE | grant/policy/revision changed | new review, not retry stale approval |
| WORKSPACE_QUOTA_EXCEEDED | quota/capacity | free verified safe data or admin adjust; no deleting active state |
| LEGACY_MAPPING_UNRESOLVED | owner/branch/receipt not proven | read-only and explicit migration mapping |

Auto-retry is allowed only for transient pre-egress/pre-execution failures with exact unchanged authority. A denied or stale operation needs review/re-resolution. Preserve existing AF/AC classifications and don't conflate with new workspace error. Retry Unlimited is not permission to loop duplicate native mutations.

## 16. Exhaustive route inventory template and initial audit targets

Phase 0 must turn this into a concrete call-site inventory (file:function, caller, mode, workspace source, direct process, auth, lease, adapter, test, status). Names below are verified source families or audit targets, not a claim every path already supports multi-source. Search references to s.Workspace, os/exec, subprocess, broker Start, path joins, task IDs, runtime keys, os.Environ, Git root/identity, session stores and background goroutines. Also inspect native Python and shell entrypoints, not only Go HTTP handlers.

| Lane | Initial source anchors | Target binding and boundary | Mandatory test |
|---|---|---|---|
| HTTP Files read/write | workspace_roots.go, project_mutations.go, upload.go, file_transfer_host.go | resolver + canonical relative path; read/write lease | same path A/B, symlink/traversal, stale version |
| Files search/archive/download | server file handlers, remote file handlers | owner-visible projection, bounded descriptor reads | archive leakage, protected runtime paths |
| Editor/LSP | lsp.go, task_variables.go | workspace URI mapping + executor executable | foreign URI, executor down |
| Git status/diff/log | remote_access_git_* and local Git handlers | repo/worktree scope, safe view vs full preflight | hidden runtime files, two branch outputs |
| Git stage/commit/pull/push | remote_access_git_commit.go and related Git routes | repo/workspace locks, role, no unsafe hooks/fallback | protected staged entries, remote conflict |
| Git switch/merge/new worktree | agentrun/workspace.go, new workspace adapter | transition intent, lease, exact ref | branch occupancy, dirty/active/unknown |
| Terminal UI/SSH | server.go, shared_sessions.go, broker | process bound immutable workspace + live control | switch tab, wrong session, revoke |
| Remote Terminal | remote_access_terminal_unix.go | same executor, E2EE auth | no direct daemon shell |
| Task start | workspace_tasks.go, server.go | task catalog commitment and resolved spec | identical label diff branch |
| Task variables/workflow | internal/tasks/variables.go, workflow_execution.go, task_variables.go | executor root, all DAG same binding | inputs/outputs/secret/quote |
| Task schedule | schedule_model.go, schedule_runtime.go | persisted owner binding, trigger idempotency | restart, no UI selection, pull correct branch |
| Remote Task preview/run | remote_access_task_pages.go, remote_access_task_prepare.go, remote_access_task_run.go, remote_access_long_task.go | exact catalog/role/key/target | stale preview, short and long process no fallback |
| Native manual Patch/Collect | patch_upload.go, server.go, internal/patchtool, _patch_lib | physical workspace namespace + ledger | manual/private queue, alias, wrong source |
| AI provider admission | agent_chat_messages.go, agent_chat_sessions.go, agent_run_api.go | conversation binding + user provider | parallel scopes, hot-switch |
| AI COLLECT validation/execution | agent_chat_native_collection.go, agent_chat_collection_flow.go, agent_run_collection.go | executor validation and scoped native runtime | no daemon preflight, exact observation |
| AI PATCH/UCE | agent_run_patch.go, agent_uce_proposal.go, agent_uce_command.go | scope/ref/lease/approval | stale edit, wrong workspace, no-execution denial |
| AI native result & archive | agent_uce_receipt.go, agent_uce_delivery.go, agent_uce_predecessor.go | original receipt/artifact scope | lost ACK, retry alias, archive isolation |
| AI feedback/continuation | agent_chat_auto_feedback.go, agent_chat_continuation.go, agent_run_continuation.go | journal binding independent of UI | AF/AC with executor restart |
| AI TaskPlan/Run Manager | agent_chat_plan_coordinator.go, agent_task_workflows.go, agent_run_routing.go, agentrun/report.go | parent/child binding, DAG scope | parallel runs and integration diff |
| AI permissions/questions | agent_automation_permission.go, agent_chat_ask_user.go, agent_run_database_permission.go | current owner and workspace grants | revoke, stale, imported scope |
| AI Context/Cache | agent_chat_context_request.go, agent_chat_retry.go, agent_chat_cache_diagnostics.go | same-scope stable history, historical evidence | no churn on unrelated source |
| AI Sharing | agentchat/conversation_sharing.go, share API | read/import vs execution authority | recipient workspace, no inherited grants |
| Broker/recovery | internal/broker/state.go, client.go, server.go, recover.go, protocol.go, lifecycle.go, external_linux.go | process and executor generation | restart/lost start/unknown |
| Debug/audit/support/export | agent_chat_debug_report.go, native History/support bundles | scoped safe metadata and live auth | no secret/foreign runtime |
| Host deployment | deploy/docker/taskdeck-projects.py, Dockerfile.projects, related scripts | admin-only typed provisioning | root path/label/image spoof denied |
| Self-update/upgrade | selfupdate.go and existing upgrade guidance | drain/generation/compatibility | broker and state preserved |
| Background housekeeping | runtime cleanup, GC, TTL, scheduler scan | owner/workspace and active reference fences | unknown/native evidence not deleted |

**Inventory closure rule:** every executable route classified as ROUTED_AND_VERIFIED, LEGACY_ONLY (cannot reach shared multi-source), or BACKEND_DENIED (documented blocker). UNKNOWN/unclassified blocks release. Any supported feature promised in §1 cannot remain BACKEND_DENIED at final acceptance unless owner explicitly approves a reduced scope; do not count deny as implementation. Audit both privileged and nonprivileged lanes, direct and indirect child process launches. No route classified safe solely from UI or a successful permission check before an untrusted shell.


### §16 initial route inventory — B01 WS-01.06–01.08 (2026-12-11)

This is a scoped initial inventory, not full §16 closure. Status reflects only current source readback and targeted test receipts; no live-server, Docker or production claim is implied.

| file:function / route | caller and mode | workspace source / binding | direct process, auth, lease, adapter | test / status |
|---|---|---|---|---|
| `internal/server/server.go:HandleFunc(/api/agent/runs)` → `agentRunAPI` | HTTP GET/POST; shared route gate | request owner via `aiPlanOwner`; run spec pins owner/execution workspace IDs | shared permission gate; submission admission path | focused owner-bound run tests PASS; broader route inventory still incomplete |
| `internal/server/server.go:HandleFunc(/api/agent/runs/)` → `agentRunItemAPI` → `agentRunWorktreeAPI` (`/worktrees`) | POST worktree creation; local and shared paths | server-derived owner workspace; provider config version verified against owner provider store | registry creates detached Git worktree; shared principal checked before identity bind | `TestAgentRunWorktreeEndpointRegistersDetachedWorkspace` PASS |
| `/api/agent/runs/workspaces` → `agentWorkspaceListAPI` | GET bounded list; POST mutation | list scope from authenticated `aiPlanOwner`, not query/body | SettingsRead for list; SettingsWrite for mutation; attempted/decision audit in shared mode | `TestAgentWorkspaceAPIListIsPaginatedAndScoped`, archive/rebind and audit regressions PASS |
| `/api/agent/runs/workspaces/{id}` → `agentWorkspaceItemAPI` | GET inspect; POST reconcile | opaque workspace ID; scope checked through registry owner mapping | SettingsRead; out-of-scope/unknown maps to not-found | focused `TestAgentWorkspaceAPIListIsPaginatedAndScoped` PASS |
| `internal/server/agent_run_context.go:ResolveAgentRunInputs` | provider/context adapter; local and shared | currently reads `s.Workspace` as owner path; registry carries canonical root; shared registry strict fallback gate is selected by `agentWorkspaceRegistryForOwner` | registry resolve; downstream workspace pack uses binding path | focused run tests pass; residual: this function has no editable UCE ref, so mutable `s.Workspace` owner-path use remains uncorrected |
| `internal/agentrun/workspace.go:ResolveRun` | local legacy adapter and shared strict registry | local: owner-root fallback; shared: `strictBinding` rejects owner-root fallback and requires persisted child binding | canonical path/Git identity and registered entry checks | `TestStrictRegistryRefusesOwnerRootFallback`, `TestAgentWorkspaceRegistryIsStrictInSharedModeAndLegacyLocally` PASS |
| `internal/agentrun/workspace.go:Register`, `RebindWorkspace`, `ArchiveWorkspace` | registry create/rebind/archive mutations | binding/intent IDs, CAS revision, tombstone history | local registry lock + Unix registry lock where supported; server audit is separate | `TestRebindWorkspaceMovesBindingAndKeepsHistory`, `TestArchiveWorkspaceAtomicallyPersistsIntentAndTombstone`, `TestRegistryIntentIdempotencyScopeIsPerWorkspace` PASS |
| remaining HTTP files/Git/Terminal/Task/Workflow/Schedule/Remote Access/PATCH-COLLECT/Python/shell entrypoints | not exhaustively read in this card | UNKNOWN pending per-lane source and call-site review | direct/indirect execution and lease status not established | UNKNOWN; blocks full §16 inventory closure and final release |

**WS-01.08 fixture results:** `TestFixtureSchemaCorruptionIsRefused`, `TestFixtureStaleCASIsRefused`, `TestFixtureMissingPathIsRefused`, `TestFixtureSymlinkRootReplacementIsRefused`, `TestFixtureDuplicateIDIsRefused`, `TestFixtureMembershipRevokedIsRefused`, `TestFixtureRestartAndConcurrentCreateIsRefused` each ran with `go test ./internal/agentrun/ -run TestFixture -count=1 -v` and PASS (native receipt `C1805`). The route inventory above is initial and partial by design; all uninspected lanes remain UNKNOWN.

All interactive operations must show target scope before confirmation. UI mockups are requirements, not current implementation. Reuse current visual components and avoid a second global settings system.

| Page / tab | Required controls | Behaviour and error handling |
|---|---|---|
| Main header | Project, Workspace selector, branch, short HEAD, busy/conflict, Manage | selection local to tab; old responses keyed by request/binding; unavailable workspace prompts authorized choice |
| Workspace Manager / My workspaces | Search, filter type/state, Open, Rename, Inspect, Archive | rows show branch/head, dirty, active run counts, disk/last use; Open changes view only; archive review active references |
| Workspace Manager / New | Repository, From branch/ref, Open existing, New branch, Detached, Integration, Create | validate server refs and occupancy; show provisioning progress/cancel; retry same intent not create duplicate |
| Workspace Manager / Git | Fetch, Switch here, Open in new workspace, Merge, Rebase, Cherry-pick, Abort | preview exact refs and local state; active writers/unknown block; no force defaults; conflict resolution panel |
| Workspace Manager / Recovery | Inspect, Reconcile, Reconnect, Retry safe intent, Export diagnostic | show exact operation/lease state and allowed action; never generic force unlock/replay |
| Files and editor | Explorer, search, open/edit/save, diff | workspace badge per file; stale save conflict; selection change does not move unsaved document |
| Terminal | New, tabs, workspace badge, Stop, Reconnect | new from selected scope; old terminal input/resize/stop exact session; no remap |
| Tasks | Catalog refresh/filter, Run, Preview, Inputs, History | current task ref/digest, correct branch script; stale preview requires review; show task/workflow steps and resource wait |
| Schedules | Create/Edit, Workspace, Follow branch/Pinned commit, Trigger, Enable, Disable, Run now | persist owner scope independent of view; show stale/unmapped/denied state; disable until mapping if migrated |
| AI Conversation list | New, workspace filter, Open conversation, Share/Import | New defaults current authorized workspace; old conversation bound independently; public content no execution grant |
| AI Chat header | Bound workspace, Open workspace, Change binding, Fork | Change requires review and checkpoint; running/unknown blocks; Fork preserves historical context per current import policy without executable state |
| AI Tool cards | COLLECT/PATCH/UCE target badge, evidence/receipt detail, Approve/Reject | exact call scope and generation, current grant; stale card cannot start; historical card read-only |
| AI Automation | Auto Continue/Feedback/Patch/Collection, Retry, All/Exact command, revoke | show current scope/lifetime; shared options gated until safe; no automatic owner consent from model |
| AI Run Manager/TaskPlan | Run scope, parent/child, Queue, Cancel, Integration report | correct source and acceptance evidence; cancel specific run; merge preview separately approved |
| AI Debug | workspace/repo/generation, execution/native/provider IDs, reason codes | redacted diagnostics; distinguish scope, unknown, repair, provider/network; export only authorized data |
| Admin / Projects | Mode, remote/profile policy, owners, quota, resources, secret refs | project admin policy changes audited; no direct arbitrary host mount control through browser |
| Admin / Migration | Inventory, Dry-run, Review mapping, Backup verify, Apply, Rollback | explicit decision; irreversible action blocked without manifest/backup; progress persisted |
| Admin / Executors | Status, image digest, active process count, Reconcile, Drain, Upgrade | no user workload control socket access; stop safe known process only; unknown quarantined |

Interaction test IDs: UI01 selection isolation; UI02 multi-tab race; UI03 workspace create idempotency; UI04 dirty/active/conflict preview; UI05 stale task card; UI06 task and terminal reconnect; UI07 AI bound badge and rebind refusal; UI08 sharing/import authority; UI09 grant scope/revoke; UI10 admin migration confirmation. Map these to parent acceptance and record browser automation plus actual safe host smoke. UI01–10 are supplemental checks, not replacements for 37 mandatory matrix cases.

## 18. Test design — fixtures, assertions and evidence

### 18.1 Canonical disposable fixture

Create a temporary Git bare remote and a project managed by the test host, with User A and User B (different immutable owner IDs), one read-only member and a user from another project. Repositories A and B independently clone approved remote. Create A1 feature-a, A2 fix-a and A3 integration/develop; B1 feature-b and B2 develop. Use the same relative file `src/marker.txt` with different committed content per branch and different dirty/untracked files. Branch-specific `.vscode/tasks.json` contains same task label but different safe output marker and cwd, one sequence and one parallel DAG, input/config variables and a synthetic secret reference. No real production targets or credentials.

Executor fixture logs operation IDs, owner/workspace/generation and safe command fingerprints, writes only synthetic outputs. Use process gates/barriers rather than timing sleeps to prove overlap, and inspect actual cwd/bytes/digests. Mock provider returns deterministic COLLECT/UCE/PATCH/next action and controlled denial/unknown/ACK states; separate real provider safe fixture measures actual behaviour, not deterministic cache hit guarantee.

### 18.2 Detailed scenario procedures

| Case | Setup → action → required assertions |
|---|---|
| G01 | A1/B1 same filename; run concurrent edit/commit with barrier → compare HEAD/index/status/file SHA both trees; only intended tree changes |
| G02 | A/B checkout develop independently; commit A and B; push A then B → B non-fast-forward denied, both local histories intact; explicit fetch/merge permitted |
| G03 | Run A1 and A2 long tasks; integrate selected commits into A3 and build → all three workspace IDs/markers independent; no stash or branch switch on A1/A2 |
| G04 | Request branch already checked out and traversal/symlink/foreign repo → open existing or structured conflict; no forced duplicate/path escape |
| G05 | Dirty + untracked + stash + local unpushed commit; request switch/archive/migration then merge conflict/abort → inventory hashes/ref lists unchanged except explicit authorized changes |
| G06 | Recreate executor and restart host manager; run git common-dir/worktree list/status/commit/fetch; mirror GC and LFS/submodule fixtures → independent object integrity, correct pointers, no foreign metadata |
| G07 | Hold writer lease and request switch; simulate external branch drift and stale edit → blocked/drained, no mutation; unknown holds fence; other workspace succeeds |
| G08 | Crash at intent persisted, filesystem created, registry committed, process start and receipt lost → reconcile exact intent, no duplicate workspace/operation or deletion of user data |
| T01 | Same task label in A1/B1 with distinct marker → list correct catalog, start both, verify output/cwd/digest/owner |
| T02 | JSONC shell/process with spaces/Unicode/inputs/config/env/editor values → exact args and cwd, no quoting injection/foreign root/daemon secret |
| T03 | Sequence and parallel DAG, output reference, failure and cancellation → expected execution graph and step receipts; foreign catalog never used |
| T04 | Block A1 task at barrier; switch tab to A2 and start; reload; release → both continue original source, logs and Stop scoped |
| T05 | Preview task, edit tasks.json or switch source, submit old token → stale rejection, zero starts; new preview works |
| T06 | Two schedules bound to different workspace, Git trigger and duplicate event after restart → exact branch pull, occurrence dedupe, no last-UI selection |
| T07 | Remote old/new clients, short/long/DAG, stale catalog and revoke → correct binding or explicit refusal; no daemon exec |
| T08 | Relative and /workspace absolute script in two namespaces; unsupported host path → correct outputs; no foreign write; actionable unsupported error |
| T09 | Synthetic shared target lease conflict, approved vs unapproved deploy, secret revoked before step, isolated builder → serialize same target, independent target parallel, no unauthorized secret/socket |
| T10 | Reconnect history and stop exact own run, attempt foreign output/stop; legacy suite → scoped result, no interruption of other task |
| A01 | A/B sessions with different provider config and A1/A2 concurrent; change active UI → request/account/source markers correct, no cross-provider leakage |
| A02 | COLLECT src/marker.txt then UCE/PATCH in A1/B1; replay foreign ref → distinct observations, intended bytes changed only, foreign rejected before execution |
| A03 | Collect/approve then switch/merge/rebind; deliver old provider tool result → stale write denied; historical receipt retained, targeted new collect sufficient |
| A04 | Unified child runs and Legacy on same project, TaskPlan/coordination → exact parent/child identity; integration report against correct base; no automatic objective acceptance |
| A05 | Auto Continue/Feedback ON, varied repair denials, UI switch + reload/restart → AF/AC continues distinct safe correction, repeated brake retained; no extra manual Send |
| A06 | Inject lost native ACK, unknown start/outcome, Cancel, opt-out and revoke → exact reconciliation, no replay/no unauthorized new start; receipt count verified |
| A07 | All/exact command approved A1, same argv different cwd or A2, stale pinned snapshot and DB lifetime → deny out-of-scope; no grant inheritance |
| A08 | Public/private share, import as B, select B2 → own provider and workspace only; sender source/receipt forbidden; history read according to policy |
| A09 | Manual/native private History, retry alias, archive/recall with same basename → correct scope, historical read-only, ledger predecessor guard intact |
| A10 | Capture matched provider wire before/after UI switch, other workspace commit, ordinary same-workspace commit, actual rebind and hard-limit error → stable unchanged-scope prefix; only actual limit compact; rebind epoch explicit |
| A11 | Kill executor/daemon/broker in prepared/running/feedback states, hot-switch provider → no local fallback; reconcile current scope, preserve receipt and no duplicate egress |
| A12 | Approved actual provider completes multi-step safe fixture with concurrent other workspace → collect provider metrics, acceptance evidence, manual interventions and any unresolved limitation |
| S01 | Anonymous/viewer/other project/revoked member tries every API/stream/remote lane → no unauthorized bytes or control; verify midstream revoke |
| S02 | Workload tries read identity/TLS/API keys/control socket/foreign tree and host Docker socket → no access; actual mount/network evidence plus negative process tests |
| S03 | Stop executor; exercise all inventory lanes incl native preflight, LSP, schedule, remote short task → explicit denial/backoff, no child process in control plane |
| S04 | Symlink/hardlink/traversal/archive, Git hooks/config/filter/submodule and env leakage fixtures → containment/denial, no foreign metadata mutation |
| S05 | Saturate quota and queue, revoke, backup/restore and legacy regressions → fair admission, safe failure, correct audit, no active cleanup |
| M01 | Existing dirty shared project, sessions/receipts/schedules; dry-run and cutover → no dry-run mutation, manifests/counts/hashes and mapping verified |
| M02 | Fault each cutover boundary; create new changes after enable then rollback → preserve old and new changes, no duplicate egress/writers, account/port/config intact |

### 18.3 Required regression strata

- Unit: ID/schema, resolver, path authorization, scope comparison, task catalog digest, grant revision, lease/fencing, transition validation, parser/variables, native ref/receipt validation.
- Component: real Git repo/worktree operations, task compilation/execution, native queue/History, scheduler/store restart, mocked providers, browser interaction, remote protocol.
- Race/fault: concurrent admissions, stale revision, duplicate start, crash before/after side effect, lost ACK, disk full, executor loss/recreation, revoked access; use deterministic barriers/fault hooks where feasible.
- Actual Docker: inspect image/mounts/network and process placement; verify host metadata path and private storage, control-plane no fallback. Running unit fixture outside Docker cannot certify isolation.
- Existing suites: preserve Go core/DB/Remote, JavaScript UI/bootstrap, native Python History/COLLECT/PATCH/release checksums and upgrade tests. Select focused tests per batch; record full integrated verification at final.
- Owner acceptance: actual representative tasks.json/scripts and safe long AI workload; record toolchain/host assumptions, cache telemetry and residual incompatibility. No production deploy as a test.

Evidence entry template:

```text
ID/case:
Source commit / image digest:
Environment and fixture:
Command / CI run / job:
Expected:
Observed (redacted):
Source digest / output / receipt counts:
Result: PASS | FAIL | NOT_RUN | LIVE_PENDING
Limitations / regression issue:
Next owner and action:
```

No PASS inferred from green unrelated CI, no status completion from test source only. Retain test artifacts according to privacy/retention policy.

## 19. Dependency-ready batch roadmap và phạm vi commit

Roadmap này cụ thể hóa §11. Dependencies ở §14 là contract dependencies, không tạo circular final gate. WS-13 là **release aggregator**, không phải prerequisite để WS-AI14 hoặc WS-T14 chạy kiểm thử. WS-AI14/WS-T14 chỉ cần foundation và fixtures đã sẵn sàng. Các checklists không thay đổi policy code-first; mỗi batch ưu tiên feature code và focused regression; không chạy CI lặp vô ích.

| Batch | Deliverable | Must precede | Completion artifact |
|---|---|---|---|
| B00 | Full route inventory, baseline HEAD, existing MU/executor/AC/AF/CMD status, actual task inventory request | B01–B03 contracts | inventory rows + unresolved gap list, no enable |
| B01 | WS-01 identity/schema/store/resolver, local compatibility and API validation | all scope adapters | schema migration test, resolver negative fixtures |
| B02 | WS-02/03 Git repository + worktree lifecycle/provision intents | workspace feature integration | real temporary Git fixture |
| B03 | WS-07 leases, generation, drift and transition contract | writes/start/merge | race and unknown fence fixtures |
| B04 | WS-10 host provisioner, authenticated external broker, workspace namespace and capability gates | execute in shared mode | disposable Docker boundary + no fallback |
| B05 | WS-06 native state storage contract + MU migration foundation | native tools | scoped runtime/ledger/receipt fixtures |
| B06 | WS-04 files/editor/Git/Terminal/LSP adapters | complete workspace UI | per-lane owner/path/process tests |
| B07 | WS-T01–05 task catalog/variables/immutable task/DAG | task UI/schedule/remote | same label/branch task fixtures |
| B08 | WS-T06–08 UI/task control/schedule/remote, WS-08 selector/manager | normal user task flows | reload/schedule/revoke tests |
| B09 | WS-09 integration/build, WS-T10–12 script compatibility/secret/resource policy | deployment-related acceptance | pinned build and synthetic target fixtures |
| B10 | WS-AI01/02 conversation binding/resolver, RunSpec and store migration scaffold | all AI execution adapters | two sessions/legacy/unified scope tests |
| B11 | WS-AI03/04/12 native routes, reference/Manifest/receipt and History | auto lifecycle and tool write | exact read/edit/receipt isolation |
| B12 | WS-AI05/06/07 source transition, context/cache and automation recovery | long-running AI use | AC/AF, stale source and prefix tests |
| B13 | WS-AI08–11 grants, TaskPlan/Run coordination, share/import, AI UI; WS-T09 AI task lane | full AI acceptance | grant/rebind/share and run graph tests |
| B14 | WS-11/12 migration, backup/rollback, quotas/operations; WS-AI13 | canary cutover | manifest/restore/fault evidence |
| B15 | WS-T13/14, WS-AI14 and all integrated matrix, WS-13 release | production opt-in | exact revision/image results + owner acceptance |

Can parallelize after shared contracts stable: B02 and B03, B06/B07 where adapters independent, B10 scaffold with non-AI routing; coordinate edits to shared store/server/broker/native state and never overwrite MU work. Track parent/subtask status individually rather than marking whole batch done prematurely.

### 19.1 Batch acceptance checklist

- [ ] Fetch main actual HEAD, read current Master Plan and relevant MU/HANDOFF 21; detect concurrent changes and reuse existing tests.
- [ ] Select next dependency-ready subtask IDs, record files/contracts and expected outcomes.
- [ ] Implement coherent source slice and focused regression; preserve existing capabilities and fail-closed gates.
- [ ] Inspect diff for global s.Workspace mutation, fallback execution, owner/path leakage, permission widening, replay, source loss and cache/compaction changes.
- [ ] Commit coherent source + progress with exact SHA or linked commit; do not overwrite concurrent file edits; record verification actually executed and pending.
- [ ] Update progress, limitations, next dependency-ready IDs; stop only on real blocker or batch boundary, not a vague "continue later".

Checkboxes in this reusable batch checklist are a template, not work-package counts. Complete them per batch in progress entry.

### 19.2 Requirements traceability

| User requirement | Parent IDs | Mandatory verification |
|---|---|---|
| Multiple users use same project on separate Git branches | WS-01/02/03/04/07/10 | G01/G02/G04/G06/G07, S01–S04 |
| One user switches branches, merges and builds integrated source | WS-03/07/08/09, WS-T04/10/11 | G03/G05/G07, T04/T05/T08/T09 |
| All existing supported tasks.json/script features remain compatible | WS-T01–14 | T01–T10, actual script inventory and owner acceptance |
| AI Agent Chat compatible with multi-source | WS-05/06, WS-AI01–14 | A01–A12, S01–S04 |
| Auto Continue/Feedback runs without user manual intervention solely from source selection | WS-AI07 | A05/A06/A11, existing AC/AF |
| Keep high-quality context/cache and compact protocol | WS-AI04/06 | A03/A10/A12 |
| Existing shared conversations and permissions | WS-AI08/10/13, WS-11 | A07/A08, M01/M02 |
| Existing Docker fleet per project, safe deployment | WS-10/11/12/13 | S01–S05, M01/M02 |

## 20. Handoff expansion status

### PLAN-01 — detailed implementation backlog, 2026-12-09

- Retain original 41 parent IDs, 37 mandatory matrix cases and architectural goals.
- Section 14 adds 276 uniquely identified subtasks with dependency contract, source anchors and per-parent Definition of Done.
- Sections 15–19 add target data/API/operation contracts, lifecycle/error policy, 27 initial route inventory lanes, UI page/control behavior, scenario procedures, fixture/evidence design, 16 implementation batches and requirements traceability.
- No source or runtime configuration change. All new deliverables still PLANNED; no CI/manual test or real host acceptance claimed.
- Decisions pending Phase 0: exact schema/API naming, actual path layout and Git metadata mount compatibility, per-workspace executor/profile limits, real project tasks.json/script compatibility, current MU physical storage and executor integration status. Do not treat illustrative contracts as already implemented.
- Next implementation: B00 / WS-01.01, inspect actual HEAD and complete concrete call-site inventory; then chốt schema/resolver contract before routing new write/exec lanes.

### PLAN-02 — Small-context local coder execution handbook (2026-12-09)

Use [MULTI_WORKSPACE_CODER_EXECUTION.md](MULTI_WORKSPACE_CODER_EXECUTION.md) when assigning implementation to a small-context coder AI in TaskDeck local. It contains 341 bounded work cards (27 route audits, SET-01, 276 canonical subtasks and 37 acceptance cases), a persistent checkpoint, an explicit B00–B15 dispatch order and short resume instructions. Read only the current card and relevant source/contract ranges. This is an execution aid, not a second architecture or permission grant; this Master Plan remains canonical. No preemptive compaction, no self-update/restart of the running coder host, no production side effects, and no fake test PASS. All source/verification work remains PLANNED. Handbook source commit: `e1a865986a4e8f8270ae4db3e428781dfd52e49f`.
