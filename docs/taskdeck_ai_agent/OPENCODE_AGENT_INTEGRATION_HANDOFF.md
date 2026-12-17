# TASKDECK — OpenCode Agent Integration & Extensible Agent Runtime

**Implementation handoff v1.0 | 2026-12-17**  
**Repository:** `hacrot3000/PatchAndCollectionToolForAI` — target baseline `main`  
**Status:** APPROVED DIRECTION / IMPLEMENTATION NOT STARTED IN THIS DOCUMENT  
**Audience:** AI coder, maintainer, reviewer  
**Recommended repository location:** `docs/taskdeck_ai_agent/OPENCODE_AGENT_INTEGRATION_HANDOFF.md`

## 0. Chỉ thị thực hiện cho AI coder

Đọc hết tài liệu này trước khi sửa code. Đây là handoff để triển khai thực tế, không phải yêu cầu chỉ viết thêm thiết kế. Kiểm tra HEAD và working tree, khảo sát các entry point thật, sau đó thực hiện các work package theo dependency. Hoàn thành code, test và checkpoint; không tự mở rộng sang refactor Native Agent. Nếu tiếp tục ở conversation khác, đọc checkpoint và đối chiếu với source hiện tại, không mặc định task đã hoàn thành chỉ vì tài liệu ghi DONE.

**Năm yêu cầu bắt buộc của chủ dự án:**

1. OpenCode và Native TaskDeck Agent cùng tồn tại lâu dài. Người dùng chọn engine. Không đặt mục tiêu xóa Native Agent.
2. Khi chọn OpenCode, OpenCode sở hữu context và toàn bộ vòng lặp agent: model invocation, tool calling, đọc/sửa source, suy luận, compaction, retry cấp model và subagent. TaskDeck không tự dựng lại những cơ chế này.
3. Tích hợp bằng adapter module độc lập, có khả năng bổ sung engine khác; giảm tối đa vùng source giao nhau với các job đang sửa Native Agent.
4. Tận dụng tối đa năng lực native của OpenCode; không ép OpenCode dùng UCE/UCC/PATCH, manifest hay agent loop của TaskDeck.
5. Thiết kế sẵn đường mở rộng để agent điều phối và tự tạo swarm sub-worker xử lý từng giai đoạn công việc. Swarm tự động đa giai đoạn là roadmap sau core integration, không phải điều kiện hoàn thành core.

**Quyết định kiến trúc:** Phương án B — TaskDeck điều khiển OpenCode headless server trên host qua HTTP API + SSE, do TaskDeck quản lý runtime. OpenCode CLI do quản trị viên cài đặt; không fork OpenCode, không nhúng SDK TypeScript bắt buộc, không dùng TUI scraping, không dùng `opencode run` theo từng message làm đường chính.

**Phạm vi và giới hạn:** tài liệu này không tự cho phép commit/push, deploy, cài phần mềm, đổi provider thật, dùng API key thật hoặc merge branch khác. Thực hiện theo quyền và yêu cầu cụ thể của job triển khai. Ưu tiên code chức năng; chạy focused test theo từng seam và full regression ở cuối. Không trì hoãn security gate đến sau khi bật shared mode.

## 1. Các invariant không được phá vỡ

| ID | Invariant | Tiêu chí vi phạm |
|---|---|---|
| INV-01 | Native Agent vẫn mặc định cho cấu hình cũ và conversation cũ | OpenCode chưa cài nhưng Native Agent không hoạt động |
| INV-02 | Engine cố định theo conversation | Engine tự đổi khi lỗi, retry hoặc reload |
| INV-03 | OpenCode duy nhất sở hữu context và agent loop của session OpenCode | TaskDeck replay transcript, tự compact, tự xử lý native tool call hay gọi model thay |
| INV-04 | Không ép dùng UCE/UCC hoặc AI Pack legacy | Prompt/schema nội bộ Native Agent xuất hiện trong OpenCode mặc định |
| INV-05 | Tách module, dependency một chiều | OpenCode import package triển khai Native Agent hoặc ngược lại |
| INV-06 | Quyền TaskDeck không bị bypass | Native shell, plugin, subagent hoặc MCP truy cập ngoài phạm vi được cấp |
| INV-07 | Không duplicate side effect khi mất kết nối | Gửi lại prompt/SSH/DB mutation khi kết quả chưa được đối soát |
| INV-08 | Context riêng theo engine; lịch sử UI chỉ là projection | Projection được dùng làm context mới tự động |
| INV-09 | Không lẫn user/project/key/session/workspace | Dùng chung OpenCode data DB/credential không có tenant boundary |
| INV-10 | UI không quyết định quyền hoặc completion | Browser close làm dừng agent; idle bị coi là workflow done |
| INV-11 | Không fork hay patch upstream chỉ để hoàn thành MVP | Đòi sửa OpenCode source khi API chưa hỗ trợ, thay vì báo capability thiếu |
| INV-12 | Không làm giảm capability cũ | Xóa Native Agent, manual PATCH/COLLECT, Queue, SSH/DB, Run Manager |

## 2. Kiến trúc mục tiêu

```mermaid
flowchart TD
    UI[TaskDeck Web UI] --> TD[TaskDeck Auth / Conversation / Queue / Run Manager]
    TD --> R[Engine Registry and Router]
    R --> N[Native Agent - existing implementation]
    R --> O[OpenCode Adapter]
    R -. future .-> F[Other agent adapter]
    O --> S[Runtime Supervisor]
    O <-->|HTTP + SSE| OC[OpenCode Headless Server]
    S --> OC
    OC --> W[Authorized local workspace]
    OC --> P[Native model provider / optional transport gateway]
    OC <-->|MCP| M[TaskDeck capability bridge]
    M --> TD
    TD -. future .-> SW[Swarm orchestration]
    SW -. dispatch through engine contract .-> R
```

### 2.1 Quyền sở hữu dữ liệu và trách nhiệm

| Thành phần | Native mode | OpenCode mode |
|---|---|---|
| Canonical context / model history | Native Agent hiện tại | OpenCode session store |
| Tool schema, tool selection, tool execution loop | Native Agent hiện tại | OpenCode native |
| Context compaction / model retry | Native Agent hiện tại | OpenCode native |
| Read/edit/search/build/test | Native tools hiện tại | OpenCode native trong sandbox |
| Skills / agents / commands / instructions | Hiện trạng | OpenCode native configuration |
| Model/provider configuration | Hiện trạng | OpenCode config được provision theo scope |
| Conversation catalog, sharing, ownership | TaskDeck | TaskDeck |
| UI projection, attachment, run and queue | TaskDeck | TaskDeck |
| Local runtime admission / RBAC / audit | TaskDeck | TaskDeck + OS boundary |
| SSH, database, remote task | Hiện trạng | TaskDeck MCP bridge (authorized) |
| Workflow completion | TaskDeck | TaskDeck; không suy diễn từ OpenCode idle |

Toàn quyền agent của OpenCode là quyền xử lý công việc bên trong sandbox được cấp, không đồng nghĩa toàn quyền hệ điều hành, mọi SSH profile, DB hoặc toàn bộ credential trên host. TaskDeck không can thiệp nội dung context; chỉ áp chính sách access, egress, quota và audit ở ranh giới thực thi.

## 3. Khảo sát baseline và giới hạn vùng conflict

### 3.1 Các nguồn đã xác định

- `README.md`: TaskDeck là Go backend/web workspace, có native và Docker deployment.
- `docs/taskdeck_ai_agent/MULTI_USER_ISOLATION_HANDOFF.md`: phân quyền owner/tenant, namespace credential, conversation sharing và recipient import; không được phá các invariant đã xây dựng.
- `vscode_tasks_menu_go/internal/server/agent_chat_sync.go`, `agent_chat_resume_projection.go`, `agent_chat_collection_auto_resume.go`: ví dụ vùng recovery Native Agent cần giữ nguyên.
- `vscode_tasks_menu_go/internal/server/agent_uce_migration.go`, `agent_chat_context_rebase.go`, `_patch_lib/docs/UCE_AI_CONTRACT.md`: ví dụ vùng UCE/UCC chỉ thuộc Native Agent.
- Các path này đã được thấy trong lần đọc repository trước, nhưng chưa phải inventory toàn bộ HEAD. Coder phải pin SHA hiện tại và xác nhận lại. Không coi các tên file đề xuất bên dưới là file đã tồn tại.

### 3.2 Chiến lược module-first, additive-only

```text
vscode_tasks_menu_go/internal/
  agentengine/                 # contracts / capabilities / registry; không có legacy imports
  agentengine/opencode/        # HTTP, SSE, version, config, runtime, projections
  agentengine/nativebridge/    # optional: thin bridge; không refactor native internals
  agentengine/taskdeckbridge/  # host ports / existing ACL, attachment, tool services
  agentengine/opencodemcp/     # authorized TaskDeck capabilities
  agentengine/orchestration/  # future, không triển khai swarm scheduler trong core
  server/                     # chỉ glue/registration và seam thật sự cần thiết
```

Frontend: ưu tiên feature module riêng (ví dụ `agent-engine-opencode`), engine-aware dispatcher và component dùng lại. Không copy toàn bộ Agent Chat UI và không thêm `if engine==opencode` vào mọi legacy handler.

### 3.3 Quy tắc merge với các job song song

- Dùng feature branch/worktree riêng nếu được phép: ví dụ `feature/opencode-agent-engine` từ `main` đã pin; không chỉnh trên worktree của job khác.
- WP00 lập danh sách `shared_seams` gồm path, symbol, lý do, owner/impact. Chỉ sửa common code tại seam đã thống nhất. Ưu tiên file registration mới, engine binding sidecar và endpoint additive.
- Native handlers, state machine, provider transport, UCE/UCC, recovery, schema lịch sử và test fixtures của Native Agent không nằm trong phạm vi refactor.
- Không rename/move file cũ, format toàn repository, đổi public API cũ hay rewrite JS agent module chỉ để phù hợp interface mới.
- Nếu việc wrap Native Agent bắt buộc đụng sâu code, giữ đường legacy như cũ và route OpenCode qua adapter mới. Bổ sung thin Native bridge sau, không chặn MVP.
- Trước mỗi integration batch, kiểm tra HEAD mới của `main`, rebase/merge theo quyền và policy repo, giải quyết conflict tại seam; không overwrite thay đổi người khác. Ghi rõ file/symbol chỉnh sửa và ý nghĩa tương thích.
- Không cam kết zero conflict tuyệt đối: router/UI registration vẫn là điểm giao; mục tiêu là giới hạn và phát hiện sớm.

## 4. Contract module Agent Engine

Dùng contract nhỏ, capability-oriented, không mô hình hóa provider request hoặc internal context. Đây là Go pseudocode; coder phải điều chỉnh type/import theo repo. Không bắt buộc mọi engine implement capability không hỗ trợ.

```go
type EngineID string
const (
    NativeEngine EngineID = "taskdeck-native"
    OpenCodeEngine EngineID = "opencode"
)

type Engine interface {
    ID() EngineID
    Probe(ctx context.Context, scope Scope) (EngineInfo, error)
    Capabilities(ctx context.Context, scope Scope) (Capabilities, error)
    CreateSession(ctx context.Context, spec SessionSpec) (SessionRef, error)
    Submit(ctx context.Context, ref SessionRef, req SubmitRequest) (SubmitReceipt, error)
    Snapshot(ctx context.Context, ref SessionRef) (Snapshot, error)
    Subscribe(ctx context.Context, ref SessionRef, cursor Cursor) (EventSubscription, error)
    Interrupt(ctx context.Context, ref SessionRef) error
}

type PermissionResponder interface {
    ReplyPermission(context.Context, SessionRef, PermissionDecision) error
}
type FormResponder interface {
    ReplyForm(context.Context, SessionRef, FormAnswer) error
}
type SessionResumer interface {
    Resume(context.Context, SessionRef, ResumeSpec) error
}
type SessionForker interface {
    Fork(context.Context, SessionRef, ForkSpec) (SessionRef, error)
}
type SessionDeleter interface {
    Delete(context.Context, SessionRef) error
}
type ModelSwitcher interface {
    SwitchModel(context.Context, SessionRef, ModelRef) error
}
```

- `Scope`: authoritative identity project ID, native UUID, owner ID, workspace ID/root identity, policy version, credential scope/generation. Server constructs; không nhận từ payload tùy ý.
- `SessionRef`: opaque engine session ID, runtime ID/generation, scope binding. Không phải auth token.
- `SubmitRequest`: TaskDeck message ID, text, attachment refs đã xác thực, user-selected model/agent nếu hỗ trợ. **Không có** assembled context, provider request payload hay UCE grammar.
- `SubmitReceipt`: accepted / not_accepted / unknown, external message ID nếu có, durable correlation; HTTP 200 không đồng nghĩa turn complete.
- `Snapshot`: observed status, message projections, pending interactions, child sessions, usage nếu có, revision/cursor nếu upstream hỗ trợ; không có khả năng tái tạo context tự động.
- `EventSubscription`: event channel + Close/cancellation + lỗi/disconnect rõ ràng. Cursor optional; không giả lập upstream replay.
- `Capabilities`: session resume/fork/delete, streaming, forms, permissions, attachments types, model/agent switching, child sessions, usage, snapshots, native commands/skills. Giá trị theo binary thực tế.
- `EngineError`: category, retryability, side-effect certainty, redacted safe detail. Unknown outcome khác retryable failure.
- Registry chỉ chọn adapter theo immutable binding; không tự fallback Native khi OpenCode lỗi. Không bắt adapter khác implement OpenCode-specific semantics.

### 4.1 Host ports

Adapter nhận các interface nhỏ do TaskDeck cung cấp: Authz, WorkspaceResolver, RuntimePolicy, CredentialBroker, AttachmentResolver, AuditSink, RunLease, MCPExecutor. Không import trực tiếp `internal/server` hoặc gọi legacy HTTP loopback giả lập user. Composition root tạo dependencies. Cross-package cycle bị cấm.

## 5. OpenCode host runtime

### 5.1 WP00 bắt buộc kiểm chứng API theo phiên bản

Trên host được phép, thu bằng chứng không chứa secret:

```bash
command -v opencode
opencode --version
opencode --help
opencode serve --help
opencode debug paths
```

`serve` và flags chỉ dùng nếu help của binary xác nhận. OpenCode V2 có cơ chế background server dùng chung theo user OS; tuyệt đối không vô tình attach vào daemon OpenCode/Orca cá nhân. Xác nhận cách chạy private headless server, bind, auth, config/data path, process identity, API schema. Nếu host chưa có binary, ghi BLOCKED_HOST cho real smoke, tiếp tục code bằng fixture/fake server.

Baseline dự kiến 2.5.1 (phiên bản người dùng đã dùng ở môi trường khác), không khẳng định host TaskDeck đang dùng đúng bản này. Admin pin phiên bản và optional hash; không tự upgrade. Tách version dialect trong `opencode/api/v2` hoặc tương đương; không trộn API V1 với V2. Unsupported version phải báo rõ, Native Agent không bị ảnh hưởng.

### 5.2 API mapping tham chiếu V2

Tài liệu upstream đang mô tả surface experimental. Bảng này là candidate contract, không thay thế OpenAPI và smoke test của bản pin.

| Operation | Candidate route / source | Ghi chú |
|---|---|---|
| Probe | GET `/api/info` | Readiness, server identity; kiểm tra runtime binding |
| Create session | POST `/api/session` | Xác minh request/response và location |
| Get session/messages | GET `/api/session/{id}` và `/message` | Canonical read/projection |
| Submit | POST `/api/session/{id}/prompt` | V2 nhận vào queue; không đợi completion |
| Observe | GET `/api/event` | SSE; không giả định replay |
| Execution wait | POST `/api/experimental/session/{id}/wait` | Optional, theo version |
| Stop | session.interrupt | Xác nhận route/body trên schema pin |
| Permission | GET `/api/permission/request`, session permission operations | Pending and decision, scope check |
| Form | GET `/api/session/{id}/form`, POST `.../form/{formID}/reply` | V2 form/question |
| Fork | POST `/api/session/{id}/fork` | Kiểm tra message boundary và child history |
| Switch | POST `.../agent` hoặc `.../model` | Chỉ tại boundary an toàn do TaskDeck chọn |
| Compact | native auto; explicit `.../compact` nếu hỗ trợ | TaskDeck không tự compact |
| Delete | DELETE `/api/session/{id}` | Kiểm tra cascading child sessions |

WP00 tạo `api_contract.md` (version, binary hash nếu có, schema digest, route/capability matrix, sanitized fixtures). Không hardcode một route từ V1 tutorial. Không tuyên bố support chỉ vì route trả 200.

### 5.3 Supervisor và runtime identity

- Binary path do admin cấu hình hoặc detect PATH; chỉ executable đã xác minh. Không cho user thường chọn executable tùy ý. Không shell interpolation khi start process.
- Runtime key tối thiểu hash của authenticated project ID + native UUID + owner + workspace identity + credential/config/security generation. Tái sử dụng chỉ khi cùng trust boundary; session-specific policy khác biệt có thể buộc runtime riêng.
- Private listen endpoint (loopback hoặc socket nếu version hỗ trợ), authentication secret ngẫu nhiên/transport cô lập; không expose OpenCode API trực tiếp tới browser hoặc LAN. Loopback một mình không phải auth boundary. Nếu không xác minh auth/private transport thì fail closed, nhất là shared mode.
- Supervisor chạy dưới dedicated service/worker identity hoặc sandbox, có process-group tracking, readiness probe, startup deadline, bounded restart backoff, log rotation; không kill PID chưa xác thực qua start time/identity.
- Runtime data riêng ngoài project: HOME/config/data/cache/state/tmp; dùng path controls thực tế của OpenCode và kiểm tra resolved paths. Không dùng chung auth DB, shared daemon, session DB hoặc plugin directory người dùng.
- `runtime registry` durable, atomic writes/transaction; instance ID, endpoint ref (không secret), process identity, generation, state, version, timestamps. Một launcher lease chống duplicate spawn.
- Browser close không dừng runtime. TaskDeck restart/self-update: reconnect runtime còn sống nếu supervisor hỗ trợ; nếu chết, khởi động với đúng data và reconcile. Không hứa process survive nếu service manager giết cả cgroup.
- Idle eviction configurable (đề xuất 15 phút); không evict session đang chạy, pending approval/form hoặc unresolved execution. Cleanup theo reference count và lease.
- Linux native ưu tiên; macOS native và Docker/WSL cần capability check riêng. Nếu TaskDeck chạy trong container nhưng OpenCode cài ngoài container thì cần host-side supervisor/bridge có auth hoặc cài binary trong cùng execution boundary; không mount docker.sock để giải quyết nhanh.

## 6. OpenCode context delegation — contract chi tiết

### 6.1 Happy path

1. TaskDeck xác thực user/project, chọn engine lúc tạo conversation, cấp workspace và runtime.
2. OpenCode tạo session. TaskDeck lưu mapping một lần.
3. Người dùng gửi message/attachment. TaskDeck lưu admission/queue record rồi submit đúng input mới vào session hiện hữu.
4. OpenCode tự dựng context, gọi model, gọi tools, quản lý context window, tiếp tục native agent loop, tạo subagent nếu phù hợp.
5. TaskDeck nhận SSE, lấy snapshot, render text/tool/form/status, ghi operational metadata và audit cần thiết.
6. OpenCode trả tool result vào context của chính nó. TaskDeck không gửi thêm user message chỉ để chuyển native tool result.
7. Lượt tiếp theo tái sử dụng session ID. Không replay toàn bộ transcript.

### 6.2 Các việc cấm ở OpenCode mode

- Không gọi Native Agent provider transport/Responses/Chat Completions client để thực hiện turn.
- Không chạy Native context builder, context compactor, AI Pack assembly, auto-collect hoặc UCE parser.
- Không đưa model-facing legacy schemas, prompt recovery, tool result wrappers vào mỗi lượt.
- Không tự summarize hoặc cắt transcript để gửi model; nếu user yêu cầu compact, gọi native capability.
- Không parse assistant text để suy ra shell command hoặc PATCH cần tự execute. Chỉ native events/authorized MCP request mới được thực thi.
- Không biến một turn OpenCode thành chuỗi taskdeck-driven model calls; không gửi "tiếp" sau mỗi native tool call.
- Không gửi dữ liệu projection UI làm canonical context. Nếu import từ engine khác, chỉ qua thao tác explicit của người dùng, session mới và nội dung lịch sử đã ổn định, không replay tool side effect.

### 6.3 Tận dụng native capabilities

Expose theo capability: native read/glob/grep/edit/write/shell, diff/snapshot/revert (nếu có), commands, skills, AGENTS.md, Build/Plan/custom agents, model variants, compaction, native subagent, form interaction, native provider catalogs và usage. Không tái xây các tính năng này ở TaskDeck khi upstream đã hỗ trợ. Nếu thiếu capability, UI disable kèm lý do thay vì dùng heuristic.

Project-specific rules hiện tại được provision qua instructions/config native, không ghi đè AGENTS.md, không gửi toàn bộ AI Pack. Config hierarchy phải kiểm chứng; project config không được override security baseline. Plugin/skill/custom agent do project cung cấp phải qua allowlist/trust policy, không tự load executable từ repository chưa tin cậy.

## 7. Security, credentials và native execution

### 7.1 Hard boundary

Namespace dữ liệu và OpenCode permission chỉ là một lớp. Cần OS-level filesystem/process/network boundary cho shared mode. Linux sandbox có thể dùng dedicated worker/container hoặc namespace đã được kiểm chứng; không mặc định rằng `cwd`, HOME riêng hoặc glob permission đủ an toàn. Bảo vệ symlink, hardlink, mount, `/proc`, git metadata/config/hooks, inherited env, credential store, plugin execution và subprocess network.

- Chỉ workspace được cấp và toolchain cần thiết; source root ngoài phạm vi read/write theo policy; runtime internal paths không trở thành agent-readable files. Nếu không tách được secret khỏi shell chạy cùng UID, dùng provider gateway hoặc không bật shared mode.
- Không chạy root; không truyền toàn bộ env của TaskDeck; không cho truy cập SSH agent socket, host auth files, Docker socket, TaskDeck store hoặc runtime khác.
- Native read/edit/shell được sử dụng tối đa trong boundary. Native edit trực tiếp là lựa chọn cho workspace độc lập/worktree có quyền. Workspace dùng chung phải có write lease/review theo policy; không tuyên bố native edit có cùng transactional guarantees như UCE.
- Workspace Git worktree phải kiểm soát cả shared git dir và hooks; worktree không phải security sandbox.
- Mọi subagent dùng policy riêng không rộng hơn boundary chung; OpenCode V2 child agent có permission config riêng, không giả định kế thừa parent. Block plugin, tool, agent hoặc runtime chưa được cấp quyền.
- Live revocation: ngăn prompt/tool mới, revoke MCP token/leases, interrupt/kill worker phù hợp và chặn egress mới. Không tuyên bố thu hồi được bytes đã gửi hoặc side effect đã xảy ra.

### 7.2 Provider và redaction

OpenCode dùng provider native. TaskDeck chỉ provision cấu hình/credential được authorize theo scope. Không đưa API key vào prompt, attachment, browser, log hoặc CLI argv. Native provider settings không được ghi đè khi đổi OpenCode config. Model variants/effort, context/output limits, custom R2D endpoint, streaming/nonstreaming, tool calling cần probe và smoke riêng.

Nếu TaskDeck redaction hiện đang ON, không tự vô hiệu hóa trong OpenCode mode. Khi upstream hook/transport không đủ bảo đảm, dùng gateway mỏng ở transport layer để giữ policy và credential bên ngoài sandbox. Gateway không gọi thêm model, không compact, không dựng context và không thay đổi tool semantics. Bảo toàn payload shape, streaming, caching, usage; kiểm thử không leak secret trong text/tool output/attachment và các route fallback. Nếu không đạt policy, chặn egress và hiển thị lý do. Không hỗ trợ silent bypass.

### 7.3 Permission bridge

- OpenCode permission/form là nguồn pending interaction native. TaskDeck hiển thị và gửi quyết định đúng runtime/session/request ID, kiểm tra ACL/expiry và live policy lại.
- Default deny ngoài scope; allow read/search trong workspace, edit trong worktree đã cấp; shell/SSH/DB mutation theo policy. Git phá hủy/force push mặc định deny. Shell command string matching không phải security boundary.
- Dùng approve-once cho native requests khi muốn scope theo conversation. Không dùng saved project-wide permissions làm grant conversation tự động. Nếu cần auto execute, TaskDeck kiểm tra policy mỗi lần, quyết định once; revocation ngăn quyết định mới.
- `Execute & auto-send`: native tool tự resume; không tạo prompt giả. `Execute` không auto-send chỉ hiển thị nếu thực sự có execution/result gate; nếu upstream không có, đổi nhãn thành Approve và giải thích behavior. Additional notes chỉ chuyển theo capability/native mechanism đúng, không gửi cạnh tranh với turn đang chạy.
- Pending permission/form mất khi upstream restart phải reconcile: hiển thị interrupted nếu không còn, không fabricate/auto-approve. Một lần reply chỉ tiêu thụ một request, stale UI không quyết định được request khác.
- `Cancel auto-send`, Stop, logout/revocation phải thu hồi các grant liên quan theo policy hiện hành; không tự ghi nhớ rộng hơn user chọn.

## 8. TaskDeck MCP bridge — chỉ cung cấp capability đặc thù

Không dùng MCP để thay thế native source tool. Tái sử dụng existing backend service bằng host port, không copy toàn bộ SSH/DB/Task implementation. MCP local stdio hoặc transport nội bộ authenticated; token short-lived, bound scope/run/session, không cho model tự cung cấp owner/project/credential. Không expose raw secret hoặc arbitrary internal API.

| Nhóm | Tools đề xuất | Ràng buộc |
|---|---|---|
| Project | project_info, list_tasks | Scope server-derived |
| SSH | list_ssh_profiles, ssh_execute, ssh_read_file, ssh_transfer | Profile ACL, command approval, receipt |
| Database | list_database_profiles, database_query, database_execute | SELECT policy, mutation approval, profile ACL |
| Task | run_task, task_status, task_logs | Task authorization, lease, bounded output |
| Attachments | list_attachments, read_attachment | Chỉ refs authorized, không đọc ngoài scope |
| Evidence | collect_specialized | Optional, không UCC mặc định |

Chỉ advertise tool groups được phép, schema nhỏ; kết quả native MCP được OpenCode đưa vào context. MCP phải có durable operation ID/receipt, idempotency cho dispatch và lookup status; không replay side effect khi outcome unknown. Với job dài, cung cấp status/log handle; cancellation/revocation propagate và không khởi chạy trùng. Trả truncation marker, output limit và artifact ref an toàn.

MCP không được mở port public; kiểm tra caller binding lại cho mỗi call, đặc biệt khi một runtime có nhiều child sessions. Nếu không thể xác minh child scope, deny. Không đưa approval tool cho AI tự cấp quyền.

## 9. Conversation, UI, storage và recovery

### 9.1 Engine binding & UX

- Settings: admin enable OpenCode, executable/version/readiness, isolation mode. User/project preference chọn default engine cho conversation mới. Existing default Native không đổi nếu chưa opt-in.
- New conversation: selector `TaskDeck Native` / `OpenCode`, provider/model/agent theo capability. Engine badge nhỏ trên conversation/run list. Existing conversations không bị đổi ngầm.
- Engine immutable sau creation; muốn đổi engine thì `Start new conversation using ...` với optional explicit import settled transcript. Same-engine fork dùng native API khi có, đúng message boundary. Không sửa session history bằng DB trực tiếp.
- Giữ Queue, Stop, Retry, Resume, Attachment, Automation, notes, Share, Debug, Continue from here, Start new from here theo khả năng thực tế; capability thiếu hiển thị rõ. Không hiển thị Continue from here cho message cuối nếu không có suffix.
- Tool card hiển thị operation, target LOCAL/SSH, status, console 4 dòng cuối nếu upstream cung cấp; phần log mở khi bấm; không fake streaming hoặc output.
- User không truy cập trực tiếp OpenCode API. SSE từ TaskDeck được ACL-filtered; stale browser auth fencing áp dụng giống Native.

### 9.2 Metadata và durable storage

Tạo sidecar store/namespace riêng cho external engines, hạn chế sửa legacy journal. Common catalog aggregate qua projection. Nếu cần schema chung, additive migration với default legacy rows là Native, rollback-safe.

```json
{
  "schema_version": 1,
  "conversation_id": "td-id",
  "engine_id": "opencode",
  "engine_version": "verified-version",
  "scope_ref": "opaque-tenant-binding",
  "workspace_ref": "opaque-workspace-binding",
  "runtime_id": "runtime-id",
  "runtime_generation": 1,
  "engine_session_id": "external-id",
  "status": "running",
  "revision": 1
}
```

TaskDeck giữ engine binding, ACL/sharing, queue/run/lease, attachment ref, submission intent/receipt, permission decision audit, minimal UI projection và reconciliation state. OpenCode giữ canonical session/context/native tool history. Không ghi API key trong record. Không duplicate toàn bộ wire payload; debug raw opt-in, scoped, redacted, TTL.

### 9.3 Queue, SSE và restart

State model tối thiểu: `queued`, `submitting`, `running`, `waiting_permission`, `waiting_user`, `retrying_native`, `idle`, `interrupted`, `outcome_unknown`, `failed`, `cancelled`; workflow completion riêng `completed`/`idle_incomplete`.

- TaskDeck sở hữu user-message queue và run admission. Một submission in flight mỗi conversation; không enqueue trùng vào hai scheduler. OpenCode sở hữu native continuation và provider retry. TaskDeck không áp legacy retry Off/5/Unlimited trực tiếp vào native calls; expose supported controls đúng scope, không chồng retry.
- Persist intent trước HTTP submit. Khi API hỗ trợ client ID/correlation thì sử dụng đã kiểm chứng; nếu không, lưu snapshot pre-submit và correlate chỉ khi authoritative. Không dùng text equality để dedupe. Timeout/connection lost sau submit => outcome_unknown nếu không chứng minh accepted/not accepted; không resend tự động.
- SSE update theo message/part/tool/child IDs, dedupe, tolerate unknown event types. Snapshot reconciliation sau disconnect/restart và periodic khi running; không dựa vào browser focus hay stream còn mở để kết luận agent active. Nếu upstream event volatile, không giả định replay cursor.
- Native idle không chứng minh objective hoàn tất. Dựa vào run completion evidence; chờ approval/form không bị inactivity watchdog tự resend. Timeout (đề xuất 600s) configurable, phân biệt no progress, pending user, model retry; cancel/reconcile trước quyết định mới.
- Stop: chặn dispatch mới, native interrupt, kiểm tra child/tool terminal state, release lease khi an toàn; không đánh dấu stopped nếu external mutation chưa biết kết quả.
- Restart: load engine binding + runtime, probe authoritative identity, reconnect, snapshot messages/execution/pending forms/permissions/children, reconcile intents. Không replay native tool, không tự chọn engine khác. Runtime chết và không recover được thì giữ evidence/status actionable.
- Sharing: private default, named/public project ACL. Recipient import settled history vào new private session dùng credential của recipient. Không share runtime, tool grants, raw secrets, pending requests hay execution IDs.
- Attachments: dùng cùng pipeline TaskDeck hiện có cho host/client uploads. Validate MIME/size/path, authorized mount/copy vào attachment directory trong workspace, read-only khi phù hợp. Chỉ native-supported attachment types được gửi; unsupported báo rõ. Cleanup không xóa ref đang active/shared/export.

## 10. Run Manager và concurrency

TaskDeck Run Manager giữ DAG, admission, priorities, worktree, lease, cancellation và workflow completion. Mỗi run chọn engine; cùng DAG có thể chọn engine khác nhau cho node về sau nhưng không auto-switch một conversation. OpenCode native subagent phục vụ một run, không bị TaskDeck biến thành các model request riêng.

Giữ global concurrency hiện tại (baseline đề xuất 5, xác nhận config thực tế) cho primary runs. Theo dõi child sessions, runtime RAM/CPU, disk, provider quotas. Native child concurrency nếu version hỗ trợ thì enforce qua upstream config/policy; nếu không, limit launch/admission bằng verified gate hoặc provider/rate controls và báo rõ hạn chế. Không tuyên bố giới hạn chính xác chỉ nhờ prompt. Không deadlock khi parent giữ hết slot và chờ child: tách primary/child budget hoặc reserve slot. Không mở unlimited workers mặc định.

## 11. Future roadmap: autonomous swarm orchestration

**Core requirement:** tận dụng native subagent OpenCode ngay khi được binary hỗ trợ, hiển thị lineage/status nếu API cho phép, không cần xây mới native agent loop. **Future requirement:** swarm tự điều phối nhiều stage, nhiều independent worker sessions, verify và integrate, do một coordinator quản lý. Không triển khai full scheduler trong core WP01–WP08.

```mermaid
flowchart TD
  G[Goal and acceptance criteria] --> C[Coordinator agent]
  C --> D[Durable plan DAG]
  D --> A[Stage 1: inspect / design]
  A --> W1[Worker: module A]
  A --> W2[Worker: module B]
  A --> W3[Worker: tests / evidence]
  W1 --> V[Stage 3: verify]
  W2 --> V
  W3 --> V
  V -->|fail| R[Bounded repair / replan]
  R --> D
  V -->|pass| I[Stage 4: integrate / review]
  I --> Z[Completed when acceptance evidence passes]
```

### 11.1 Hai cấp điều phối — không trùng nhau

| Cấp | Chủ sở hữu | Phạm vi |
|---|---|---|
| Native subagent | OpenCode | Parent/child sessions, agent tools, context, native parallel exploration |
| Workflow swarm | TaskDeck orchestration | Goal/DAG, durable task assignment, isolated worker worktrees, global budget, verify, integrate, cross-engine scheduling future |

Workflow coordinator có thể là OpenCode agent sử dụng skill hoặc MCP orchestration tools trong tương lai; TaskDeck chỉ authorize và dispatch, không quản lý context worker. Có thể tái sử dụng `plan-executor` skill nếu được kiểm duyệt; không copy Orca-specific CLI commands như là OpenCode native capability.

### 11.2 Future contracts để không chặn kiến trúc

Reserve metadata: `workflow_id`, `stage_id`, `task_id`, `attempt_id`, `parent_run_id`, `parent_session_ref`, `worker_role`, `workspace_lease`, `input_artifact_refs`, `result_artifact_refs`, `completion_evidence_ref`. Core chỉ persist khi có value; không phát minh child events. Engine-independent result chứa summary, status, diff/commit refs, test evidence, blockers. Không truyền full worker context cho coordinator mặc định.

Future `WorkerDispatcher` dùng engine registry + Run Manager, không gọi model trực tiếp. Future `OrchestrationPort` cung cấp plan proposal, spawn/await/status/cancel và result lookup có scope; agent không tự cấp quota hoặc quyền. TaskDeck enforce DAG cycle check, ownership, dependency, resource bounds và state transition.

### 11.3 Swarm lifecycle và acceptance tương lai

1. Coordinator phân tích goal, tạo DAG có tiêu chí nghiệm thu, file ownership và dependency.
2. Scheduler dispatch ready tasks theo budget; worker nhận objective và evidence refs, context native độc lập. Worker read-only có thể chia sẻ source snapshot; writer dùng worktree/branch riêng hoặc exclusive lease.
3. Khi một worker kết thúc, persist receipt, giải phóng slot, dispatch task ready kế tiếp. Không đợi cả batch khi có dependency đã sẵn sàng.
4. Reviewer/validator kiểm tra diff và tests độc lập; chỉ integration worker/owner có quyền merge. Conflict => replan hoặc merge review, không ghi đè silent.
5. Retry bounded với attempt lineage; không duplicate side effect, không spawn infinite recursion; depth, active slots, token/cost/time budget và kill switch. Budget bao gồm workers starting và native children khi quan sát được.
6. Resume sau restart từ durable DAG và engine session mappings. Khi agent idle nhưng stage chưa đạt acceptance => incomplete, coordinator có thể tiếp tục nếu còn budget và quyền.
7. Hoàn tất chỉ khi tất cả required nodes và integration gate pass; manual/hardware validation tách `needs_manual_validation`, không dùng marker giả DONE.

Future phase acceptance: parallel work in distinct worktrees, dependency ordering, one integration owner, bounded replan, pause/stop/revoke, restart resume, cost accounting và no cross-tenant access. Không yêu cầu core coder thực hiện phần này ngoài extension seams và native subagent support đã nêu.

## 12. Work packages (core implementation)

Các mã dưới đây là task triển khai thực tế. Khi làm song song, tuân thủ dependency và ownership; mỗi WP có một người/worker chịu trách nhiệm integration. Không bắt buộc bóc tách Native Agent để đạt interface đẹp. Ưu tiên hoàn thiện core trước future swarm.

| WP | Dependency | Phạm vi / deliverables | Gate hoàn thành |
|---|---|---|---|
| WP00 — Inventory & contract | none | Pin repo HEAD; inventory server/JS/store/Run Manager/ACL/attachment/approval; lập shared seam list, version/API matrix và fixture | Có entry points thật, test baseline, known gaps; nếu binary không sẵn có đánh dấu host validation pending |
| WP01 — Engine boundary | WP00 | Contracts, registry, capabilities, immutable binding, routing seam, feature flag, external metadata store | Native default/regression pass; OpenCode disabled không ảnh hưởng startup |
| WP02 — Runtime & API adapter | WP01 | Probe/dialect, supervisor, process identity, private runtime, HTTP client, SSE parser, snapshot, config | Fake server lifecycle tests; no duplicate spawn; wrong identity fail closed |
| WP03 — Chat & context delegation | WP02 | New session, submit, streaming projection, native tools, attachment, form/permission basic, interrupt | Two turns one session; outbound prompt chỉ chứa new input; no legacy provider/UCE invocation |
| WP04 — Security & permission boundary | WP02 | OS isolation, runtime scope, safe credentials, config policy, redaction, authz/revocation, native permission reply | Tenant negative tests, secret/path/network checks, approve/deny/revoke; shared mode gated |
| WP05 — MCP capabilities | WP03 + WP04 contracts | SSH/DB/task/attachment tools; native service reuse, grants, durable operation receipt | Authorized happy paths + deny/replay/cancel/recovery tests |
| WP06 — Queue / Run Manager / Recovery | WP03 + WP04 | Queue admission, worktree lease, status mapping, reconciliation, retry/timeout, fork, native child visibility | Drop SSE, restart, ambiguous submit, no duplicate tool execution, concurrency tests |
| WP07 — UI/settings/sharing/retention | WP03 + WP04 + WP06 | Engine selector, capability UX, model/agent config, settings, share/import, debug, cleanup/export | Existing UI preserved, cross-engine import explicit, cleanup reference-safe |
| WP08 — Integration & release gates | WP01–WP07 | Full regression, controlled real OpenCode smoke, docs/install/diagnostics, compatibility and rollout | Core code and automated acceptance pass; real manual/host validation explicitly tracked |
| FUTURE-SWARM | WP08 | Stage coordinator, durable DAG worker dispatcher, verify/integrate/replan, orchestration MCP/skill | Separate approval/scope, not part of core DONE |

### 12.1 Parallel implementation tracks

- Track A: WP01 → WP02 → WP03; owns adapter boundary, runtime and OpenCode UI projection.
- Track B: WP04 security boundary after WP02 contract, then WP05 MCP. Define security gates early; do not enable shared mode until passing.
- Track C: WP06 Run Manager and recovery after stable WP03 contracts; own engine-specific queue/status seam.
- Track D: WP07 UI/settings/share/cleanup after API contract stabilized; additive frontend module.
- Integration owner merges tracks and maintains common seam manifest; no concurrent incompatible edits to the same shared handler.

### 12.2 Implementation order and checkpoint discipline

Complete WP00 and minimal WP01 first. Prefer isolated code changes over documentation churn. WP02/WP03 establish a usable single-user/trusted-host coding path; WP04 is a hard release gate, not an optional polish item. WP05–WP07 complete parity and recovery without altering Native Agent. WP08 verifies both modes. Do not implement FUTURE-SWARM beyond metadata/capability seams and native subagent support unless explicitly authorized.

## 13. Acceptance matrix — mandatory automated coverage

Each item needs test name/path and execution result, not merely a prose claim. Fixtures must contain synthetic user IDs, source and fake keys only. Tests should use fake OpenCode HTTP/SSE server and fault injection for deterministic cases; real OpenCode smoke is separate.

| ID | Scenario | Expected result |
|---|---|---|
| AC01 | Existing Native conversation with OpenCode absent | Full existing behavior; no new binary dependency |
| AC02 | Create Native and OpenCode conversations in same project | Independent engine bindings and histories |
| AC03 | Two user messages in OpenCode session | Same external session; second submit only fresh input, no replay |
| AC04 | Native edit/search/build/test in OpenCode | OpenCode performs loop; no Native provider, AI Pack, UCE/UCC or legacy patch admission |
| AC05 | Missing/unsupported OpenCode version | Clear diagnostics, no silent fallback, Native unaffected |
| AC06 | Duplicate runtime creation concurrently | Single authoritative runtime/lease per scope |
| AC07 | Wrong API server / reused PID / stale registry | Fail closed; do not attach/kill unrelated process |
| AC08 | User closes/reloads tab or SSE disconnect | Backend continues, snapshot restores accurate UI |
| AC09 | TaskDeck restart while agent runs | Reconnect or reconcile; no replay |
| AC10 | OpenCode crash while tool/approval pending | Restore actual state or explicit interruption; no fake approval |
| AC11 | Submit timeout before/after acceptance | Retry only proven not-accepted; otherwise outcome_unknown |
| AC12 | Permission approval, deny, stale/double reply | Correct request once; unauthorized/stale request rejected |
| AC13 | Form/question response | Native continuation; answer durable, no duplicate submit |
| AC14 | Stop / cancellation | No further dispatch; child/tool status reconciled |
| AC15 | Auto permission grant then revocation | No new operation allowed after grant revoked |
| AC16 | Two users same project, two projects same physical root | No session/config/key/runtime/attachment leakage |
| AC17 | Child agent requests broader access | Hard boundary enforced, independent child config validated |
| AC18 | Read outside workspace via symlink, shell, plugin or git metadata | Blocked by effective policy/sandbox |
| AC19 | Shell tries to access host/other runtime/API credential | Denied or no secret exposed; no direct bypass of gateway |
| AC20 | Redaction enabled and provider configuration custom | No disallowed egress; compatible streaming/tool call payload |
| AC21 | SSH/DB tools allowed and denied | Existing ACL/approval enforced; no credential exposed to model |
| AC22 | MCP mutation interrupted then retried | Receipt reconciliation, no duplicate side effect |
| AC23 | Attachment host and browser upload | One TaskDeck attachment pipeline, authorized native use |
| AC24 | Public/named share and recipient continuation | Read-only transcript ACL; new independent recipient session/key |
| AC25 | Same-engine fork / cross-engine continuation | Explicit behavior, no replayed side effects, original unchanged |
| AC26 | Multiple Run Manager jobs, native child sessions | Correct lease, observed lineage and concurrency budget |
| AC27 | Agent idle but workflow incomplete | `idle_incomplete`, not completed |
| AC28 | Retention/cleanup during active run/share | Active refs protected; only authorized stale records cleaned |
| AC29 | Native regression suite + manual PATCH/COLLECT | No regression from adapter integration |
| AC30 | Register synthetic third engine | Router and common UI can admit new capability without changing OpenCode/Native implementation |
| AC31 | User loses project membership mid-run | Prompt/tool dispatch and egress revoked; no cross-tenant continuation |
| AC32 | Engine config/credential change | New binding/generation where required; no stale credential reuse |
| AC33 | Mixed known/unknown SSE event types and reordered updates | No panic, no invalid status regression; reconcile snapshot |
| AC34 | Native project instructions and enabled skill/subagent | OpenCode consumes native mechanism; no legacy context builder |
| AC35 | Native engine default and setting persistence | Per-user/project preference, explicit engine choice remains stable after restart |
| AC36 | Multiple engine registrations and OpenCode disabled | No OpenCode network/process initialization for Native path |

### 13.1 Real host smoke (not fabricated)

Run only on authorized host, disposable test workspace, approved provider and test credentials. Record binary version, sanitized config, process/sandbox identity, relevant request/event IDs, result and cleanup. Cover: create session, read/edit/test, two turns, interrupt, permission/form, attachment, native subagent, restart, custom R2D model/effort/tool calling, SSH/DB with nonproduction profiles, tenant isolation. Compare token usage only when engine/provider actually reports it.

If host access or credentials unavailable: `NEEDS_HOST_VALIDATION`, list exact steps and expected observations. Do not mark host test PASS based on mocks. Core code completion may be recorded separately when code + automated regression is complete; shared production rollout remains blocked until security/real acceptance is verified.

## 14. Observability, performance and storage

- Logs: runtime ID/generation, conversation/run correlation, engine/version, safe event category, timestamps, stage, outcome certainty. No key, raw provider auth, raw context by default.
- Diagnostics: binary missing, API unsupported, runtime startup failure, scope mismatch, sandbox unavailable, permission wait, stream disconnected, unknown submit, storage failure, provider native error. Distinguish native retry from TaskDeck queue state.
- Metrics: concurrent primary/child agents (if observable), runtime processes, queue latency, per-run duration, successful/failed tasks, native retry count (if reported), prompt/input/output/cache usage (if reported), unknown events, storage bytes. Unknown values displayed as unknown, not zero.
- Retention: separate runtime cache/log TTL, conversation retention, export/share references, attachment cleanup, worktree cleanup. Include existing short cleanup age choices where safe; do not delete OpenCode DB file directly while live. Prefer supported session delete API and controlled lifecycle cleanup.
- Benchmark after implementation: same tasks, source revision, provider/model/effort, acceptance criteria, cold/warm runs. Compare Native vs OpenCode completion, token, calls, user intervention, duration and disk. No guaranteed savings without measurements.

## 15. Rollout and compatibility

1. Ship adapter behind disabled-by-default feature flag; existing installs continue Native mode unchanged.
2. Enable on trusted single-user test host after runtime and minimum safety checks. OpenCode opt-in at creation.
3. Enable broader usage only after security gates, real version smoke and feature parity acceptance for applicable capabilities.
4. User/project can choose preferred default for **new** conversations. Both engines are supported permanent options; no Native deprecation/cutover/removal planned.
5. Disable OpenCode admission if a runtime version breaks compatibility. Existing metadata preserved, user can export/recover when supported; no implicit reroute or deletion. Running jobs stop/drain according to explicit admin decision.

Rollback: disable feature for new admission, safely stop/drain external runtimes, preserve session data and metadata. Revert only adapter/glue changes as needed. Legacy data requires no migration back; test backward read of additive metadata where applicable.

## 16. Checkpoint format and handoff continuation

Store execution state under `docs/taskdeck_ai_agent/` (exact path coordinated with existing docs policy), e.g. `OPENCODE_AGENT_INTEGRATION_CHECKPOINT.md`. Do not update this design document after every small task; update checkpoint after each completed batch, after unexpected blockers, before context transfer.

```yaml
handoff_version: 1
base_main_sha: UNPINNED
working_branch: UNASSIGNED
last_source_commit: NONE
current_wp: WP00
code_status: NOT_STARTED
host_validation_status: NOT_RUN
shared_production_ready: false
shared_seams: []
completed_wp: []
completed_acceptance: []
changed_paths_and_symbols: []
commands_and_test_results: []
open_findings: []
blocked_manual_validation: []
next_ready_tasks: []
```

Every checkpoint must include: actual source SHA, relevant paths/symbols, test commands and results, remaining concrete work, any conflict resolutions and what behavior was preserved, blockers and manual validation items. Never place credentials or raw sensitive logs in checkpoint.

### 16.1 Completion definition

- Core code COMPLETE only when WP01–WP08 implementation scope is delivered and automated acceptance passes or a clearly documented non-code/manual validation remains. Missing functionality, unimplemented tests, unresolved security regressions and broken builds are not manual-validation exceptions.
- Real host verification and shared production readiness are separately tracked. No unsupported claims about OpenCode binary/API/runtime behavior.
- Native Agent remains functional and selectable. OpenCode owns context and native agent loop, with only minimal TaskDeck glue. Third engine extension seam demonstrated by fake adapter test. Native subagent capability supported where available; FUTURE-SWARM is intentionally not required for core completion.
- Stop implementation when core scope is complete; do not autonomously expand to full swarm, change unrelated native engine, or perform unrequested release/deployment.

## 17. Reference material and known limitations at document creation

Repository sources:
- https://github.com/hacrot3000/PatchAndCollectionToolForAI
- https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/main/README.md
- https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/main/docs/taskdeck_ai_agent/MULTI_USER_ISOLATION_HANDOFF.md
- https://github.com/hacrot3000/PatchAndCollectionToolForAI/blob/main/_patch_lib/docs/UCE_AI_CONTRACT.md

OpenCode official documentation (reviewed 2026-12-17; pin actual version before implementation):
- https://opencode.ai/docs/cli/ — CLI/background service and resolved data paths.
- https://opencode.ai/docs/build/api — V2 experimental HTTP API; prompt queue semantics, session, event, form and permission operations.
- https://opencode.ai/docs/config/ — V2 configuration, native features and policy.
- https://opencode.ai/docs/agents/ — native primary/subagents, own permissions.
- https://opencode.ai/docs/tools/ — native tools and subagent capability.
- https://opencode.ai/docs/permissions/ — native permission decisions and saved grants.
- https://opencode.ai/docs/providers/ — custom providers, limits, model configuration.
- https://opencode.ai/docs/mcp-servers/ — native MCP integration.
- https://opencode.ai/docs/build/plugins/server — optional hooks; only use where verified, not mandatory upstream fork.

Document author assumptions/limitations: Markdown chosen for AI-coder handoff and repository versioning; no code modification, commit/push or host smoke performed during document preparation. Repository review is partial (README, isolation handoff and selected agent code locations from prior inspection), not an exhaustive inventory of current HEAD. API routes are candidates based on current official V2 reference, not confirmed against host binary 2.5.1. Runtime isolation implementation, exact shared seam names, provider gateway necessity and all host compatibility details remain for WP00/WP04 validation. Proposed defaults (concurrency 5, idle 15 min, inactivity 600s, Git worktree, feature flag off) are design defaults subject to verified existing settings and admin override, not user-imposed hard values. Dual engine permanence, full OpenCode context delegation, modular integration and future swarm extensibility are fixed requirements.
