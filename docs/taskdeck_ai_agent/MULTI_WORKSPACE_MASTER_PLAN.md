# TaskDeck Multi Workspace / Multi Source — Master Plan

**Ngày:** 2026-12-09  
**Baseline khảo sát:** `ac56edb4548c882314e737572835370f174db848` (main).  
**Trạng thái:** PLANNED — tài liệu thiết kế, chưa triển khai hoặc nghiệm thu các hạng mục mới.  
**Phạm vi:** Shared Server, Docker per-project, Git, Files/Editor/LSP, Terminal, Task/Workflow/Schedule, Remote Access, AI Agent Chat (Legacy + Unified Run), PATCH/COLLECT, lifecycle, migration, bảo mật và vận hành.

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
