# Cổng nghiệm thu: executor không tin cậy không được chạm vào identity

Mục tiêu triển khai: mỗi thư mục con của `/data/projects` tương ứng một project với HTTPS và port host cố định. Người dùng được chạy Terminal, Task và Patch nhưng không được truy cập hoặc sửa hash mật khẩu, role, session, TLS key hay thiết lập listener. Bản image hiện tại **chưa đáp ứng mục tiêu này**; không dùng `--trusted-execution` để triển khai theo mô hình trên.

## Cần thay đổi gì

- Container TaskDeck chịu trách nhiệm HTTPS, xác thực và phân quyền. Chỉ container này giữ identity DB, TLS private key, cấu hình listener và runtime điều khiển daemon. SQLite vẫn có thể ghi từ tiến trình TaskDeck để duy trì session/audit; các tiến trình chạy lệnh của user không được nhìn thấy mount đó.
- Tách session broker và mọi tiến trình chạy nội dung do user/project kiểm soát sang executor theo project. Executor chỉ nhận mount dữ liệu project tương ứng và vùng tạm/state riêng (không dùng chung HOME, runtime dir, PID namespace, Docker socket hoặc thông tin xác thực quản trị). Không publish port của executor. Giữ nguyên kiểm tra role, owner và project trên TaskDeck cho mọi thao tác tạo, đọc, điều khiển và dừng session.
- Không chỉ cấu hình một socket cho broker: broker hiện được daemon khởi động như tiến trình con (`internal/broker/lifecycle.go:StartDetached`), và có các đường chạy process trực tiếp khác trong server. Trước khi nối executor, kiểm kê các đường Terminal, Task, Patch/Collect, Git với cấu hình do project kiểm soát, Schedule và AI. Từng đường phải chuyển vào executor hoặc bị từ chối ở backend; không fallback chạy local khi executor lỗi. UI ẩn nút không thay thế chặn backend.
- Không cho shell của user quyền gửi lệnh tới kênh điều khiển tin cậy hay chọn mount/image của executor. Tách kênh điều khiển khỏi filesystem của tiến trình chạy lệnh, dùng danh tính xác thực theo project, và kiểm tra fail-closed nếu endpoint không đúng. Chặn truy cập mạng từ executor đến dịch vụ quản trị, metadata và project khác. Không coi khác cổng hoặc khác UID trong cùng cấu hình hiện tại là đã tách executor.

Các đường production đã xác minh cần xử lý trước khi bật chế độ cách ly:
- `internal/server/schedule_runtime.go`: Schedule phân giải task hoặc lệnh shell rồi gọi trực tiếp `exec.CommandContext` và `Start` trong daemon; dừng vòng lặp Schedule và từ chối cả các đường kích hoạt backend, hoặc chuyển thực thi sang executor.
- `internal/server/remote_access_task_run.go`: remote short task sau kiểm tra RBAC vẫn gọi trực tiếp `exec.CommandContext` và `Run` trong daemon; phải từ chối backend hoặc chuyển sang executor, kể cả khi broker ngừng hoạt động.
- `internal/server/remote_access_terminal_unix.go`: Remote Terminal khởi chạy `/bin/sh -i` trực tiếp trong daemon sau kiểm tra consent; cần chặn backend hoặc chuyển sang executor.
- `internal/server/remote_access_git_commit.go`: Remote Git commit gọi tiến trình Git trực tiếp trong daemon; đã tắt hooks và một số cơ chế Git, nhưng vẫn cần đánh giá đầy đủ các đường Git và cách ly hoặc chặn phù hợp.
- `internal/server/lsp.go`: LSP khởi chạy executable theo cấu hình với workspace làm thư mục làm việc; cần đánh giá rủi ro cấu hình project và cách ly hoặc chặn.
- `internal/server/agent_chat_native_collection.go`: preflight COLLECT khởi chạy native runtime trực tiếp; phân biệt bước xác thực này với các đường thực thi COLLECT/Patch và kiểm kê toàn bộ trước khi quyết định chặn hoặc chuyển.
Danh sách này chưa đầy đủ: Git, Patch/Collect, AI và các đường khác vẫn cần kiểm kê và kiểm thử trước khi mở cổng.

## Bằng chứng cần có trước khi publish

1. Trong môi trường thử riêng: đăng nhập qua HTTPS với ít nhất hai role, chứng minh user được phép chạy Terminal/Task/Patch, Viewer không chạy được và người dùng không điều khiển session của người khác.
2. Từ mỗi loại workload: ghi được workspace nhưng không nhìn thấy identity DB, TLS key, runtime điều khiển, Docker socket hay workspace khác. Xác nhận bằng inspect mount, kiểm tra UID/chính sách và phép thử đọc/ghi với dữ liệu giả. Xác nhận daemon vẫn đăng nhập được sau restart với DB không thay đổi ngoài các ghi hợp lệ.
3. Dừng executor: các thao tác thực thi phải trả lỗi, không spawn lệnh trong container TaskDeck. Kiểm tra cả các tuyến web/remote và đường fallback của broker/Patch.
4. Với một project thử trên host: xác nhận port host vẫn giữ khi recreate, `/etc/taskdeck` chỉ đọc, lịch sử và account vẫn tồn tại. Chỉ sau đó mới mở cổng cho các project còn lại.

Đã thêm `broker.NewExternalClient` trên Linux: kết nối socket Unix đã cấu hình, kiểm tra UID của peer và thông tin workspace/protocol, không đọc state broker của daemon. Compatibility wrapper không cấp local fallback cho client này. Đây là lớp client, chưa được nối vào startup.

**Nguồn image production:** `Dockerfile.projects` fetch chính xác `TASKDECK_REV` từ upstream và chạy `install.sh` của revision đó; script upload chỉ gửi các file triển khai, không gửi source Go trong worktree. Vì vậy các thay đổi broker/executor cục bộ và test fixture sẽ **không** có trong image nếu chưa được commit, push và chọn đúng revision upstream. Build thành công hoặc nhãn image không chứng minh executor đã được tích hợp hay an toàn; kiểm tra chính binary và cấu hình thực tế trước khi triển khai.

## Smoke test hai container (chỉ dùng fixture)

Chạy từ root repo trên Docker Linux. Dùng tên Compose project riêng để không đụng container hoặc volume đang dùng:

```sh
docker compose -p taskdeck-executor-smoke-local -f deploy/docker/compose.executor-smoke.yaml \
  up --build --abort-on-container-exit --exit-code-from probe
docker compose -p taskdeck-executor-smoke-local -f deploy/docker/compose.executor-smoke.yaml \
  down --volumes
```

Probe và executor không có mạng và dùng root filesystem chỉ đọc. Tệp identity/TLS giả ở tmpfs riêng của probe. Executor không được mount tmpfs đó hoặc Docker socket. Trong fixture, broker chạy UID 0 với `SETUID`, `SETGID`, `KILL` để hạ quyền và quản lý PTY; workload chạy UID/GID 2000, không có supplementary group từ broker. Thư mục `/broker-link` thuộc root và ở mode `0700`. Bài thử kiểm tra workload không thể vào thư mục này, không có capability hiệu lực hoặc được phép, `NoNewPrivs=1`, ghi được workspace và không làm đổi fixture. Quyền root nói trên chỉ dành cho fixture; Compose này không dùng cho dữ liệu thật.

Fixture này còn chạy luồng HTTPS thật trên loopback với SQLite riêng và middleware Shared Server. Bài thử đăng nhập admin và Viewer; kiểm tra yêu cầu task hoặc terminal ẩn danh trả `401`, Viewer trả `403`. Admin tạo terminal qua broker với đúng owner/project, và task ghi marker UID `2000`. Sau khi dừng broker, yêu cầu tạo task và terminal trả lỗi, không có fallback trong container HTTPS. Handler thử nghiệm từ chối mặc định các route ngoài danh sách cho phép, không khởi động Schedule, agent hay Portal. Bài thử không xác minh tương tác WebSocket hay nội dung chạy bên trong terminal.

Nghiệm thu riêng image cục bộ (không thay thế bài executor): build revision đã ghim và kiểm tra API self-update của admin trả `403`; cả `--self-update` và `--self-update-auto` bị từ chối ngay cả khi biến môi trường trỏ tới thư mục workspace ghi được. Kiểm tra CLI chạy trực tiếp trong container thử, chưa đi qua WebSocket Terminal. Các kiểm tra này không ngăn người dùng chạy binary riêng trong workspace và không chứng minh state identity được cách ly.

Mã HTTPS thử nghiệm chỉ được build với tag `executor_smoke`; chưa thay thế đường startup production. Chưa thử Patch qua HTTPS hoặc chuyển Remote Terminal, Remote Task và Schedule sang executor. Giữ nguyên khóa triển khai cho đến khi production có chế độ từ chối mặc định, tích hợp executor và vượt các bài nghiệm thu.
