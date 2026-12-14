# TaskDeck: một container Shared Server cho mỗi project

Chạy trên host Linux có Docker Engine rootful (BuildKit, `bind-recursive=disabled`), Python 3.9+, Git; cần OpenSSL trên host nếu dùng chứng chỉ riêng. Chép nguyên bộ file trong thư mục này lên host và chạy script bằng `sudo python3 taskdeck-projects.py`. Giữ bộ file triển khai ở thư mục do quản trị viên kiểm soát, **không** đặt bên trong một project được mount.

## Khởi tạo trong môi trường tin cậy

**Không triển khai chế độ này khi người dùng không tin cậy cần Terminal, Task hoặc Patch.** `sync` và `update` từ chối mặc định; cờ `--trusted-execution` chỉ dành cho môi trường tin cậy, không tạo ranh giới bảo mật. Xem [yêu cầu tách executor](PROJECTS-ISOLATION.md) trước khi mở cổng cho mô hình người dùng này.

Ví dụ cho project `demo`. Chỉ dùng các lệnh `install -d` dưới đây cho thư mục **mới**; với project đã có dữ liệu, kiểm tra quyền trước và cấp UID/GID `1000:1000` quyền ghi bằng ownership/ACL phù hợp. Script không `chown -R` dữ liệu của bạn. `/data` và `/data/projects` phải thuộc root và không cho group/other ghi.

```sh
sudo install -d -m 0755 -o root -g root /data /data/projects
sudo install -d -m 0750 -o 1000 -g 1000 /data/projects/demo
sudo python3 taskdeck-projects.py build --revision ee5ad8d143ec6bc52c1f8a45add39fe87c5e7c61
sudo python3 taskdeck-projects.py config demo --host taskdeck.example.com \
  --cert /path/to/fullchain.pem --key /path/to/privkey.pem
sudo python3 taskdeck-projects.py bootstrap demo --user admin
sudo python3 taskdeck-projects.py sync --trusted-execution
sudo python3 taskdeck-projects.py list
```

`bootstrap` yêu cầu terminal và hỏi mật khẩu ẩn. Sau khi đăng nhập, dùng **Users & Access** để tạo user và gán role trong project. Có thể dùng `config --all ...` để cấu hình hàng loạt với cùng host/chứng chỉ, nhưng vẫn bootstrap từng project một lần. `sync` quét các thư mục con trực tiếp (bỏ qua symlink; tên bắt đầu bằng chữ/số, tối đa 63 ký tự, chỉ dùng chữ/số/dấu `.`, `_`, `-`), tự cấp port và tạo/chạy container đã bootstrap. Project mới chưa có admin sẽ không được publish. Workspace chưa có `.vscode/tasks.json` sẽ được tạo file rỗng.

## HTTPS và Remote

- Dùng `https://<host>:<port>` theo kết quả `list`. Cả listener trong container lẫn port IPv4 trên host bind `0.0.0.0`. Port được lưu ở `/var/lib/taskdeck-projects/ports.json`; dải mặc định `42881–43880`. Dành riêng dải này trên host; nếu Docker báo port đang được dùng, giải phóng port ngoài fleet thay vì xóa registry. Tùy chọn `--first-port` và `--last-port` đứng trước tên lệnh và chỉ ảnh hưởng cấp phát mới.
- Dùng chứng chỉ có SAN khớp `--host`, được client tin cậy. `--allow-self-signed` là lựa chọn thay cho `--cert/--key`, chỉ dành cho thử nghiệm/mạng riêng; xác minh chứng chỉ trước khi đăng nhập. Hạn chế nguồn truy cập bằng VPN hoặc firewall tính đến các rule publish của Docker; đừng xem `0.0.0.0` là một quy tắc kiểm soát truy cập.
- Truy cập HTTPS trực tiếp không cần TaskDeck Portal. Nếu đã triển khai Portal/Relay và cần bật tính năng Remote Access của TaskDeck, thêm `--portal https://portal.example.com --portal-key <ED25519_PUBLIC_KEY_BASE64>` và nếu cần `--relay https://relay.example.com` vào `config`; sau đó chạy `sync`. Lấy **khóa công khai** từ quản trị viên Portal đáng tin cậy. Script không cài Portal/Relay và không mở cổng quản trị khác.

## Lưu trữ và giới hạn phân quyền

| Đường dẫn trong container | Quyền | Nội dung |
| --- | --- | --- |
| `/workspace` | Ghi | Chỉ project tương ứng, gồm lịch sử/artifact nào TaskDeck lưu trong workspace |
| `/var/lib/taskdeck` | Ghi, riêng từng project | Home, state lâu dài, SQLite identity (hash mật khẩu, user, role, session, audit) |
| `/etc/taskdeck` | Chỉ đọc | INI của server, port, thiết lập Shared Server/Remote, TLS do host cung cấp |
| `/tmp` | Tmpfs | Runtime/sockets/temp, mất khi container dừng |
| Root filesystem | Chỉ đọc | Binary/image; không mount Docker socket hay thư mục project khác |

SQLite identity **không thể chỉ đọc** với Shared Server hiện tại: login, session và audit cần ghi cùng DB. DB tách khỏi workspace và không chia sẻ giữa các container. TaskDeck và các lệnh nó chạy có thể dùng chung UID; **không cấp terminal, chạy task, Patch hoặc quyền thực thi tương đương cho người không được tin cậy với identity DB/TLS của project**. Dùng role không có các quyền này, chẳng hạn Viewer nếu chỉ cần đọc; đừng dùng container như ranh giới bảo mật giữa nhiều người chạy shell trong *cùng* project. Để phân tách shell không tin cậy khỏi identity DB cần kiến trúc executor riêng, không phải chỉ đổi quyền mount. Các container cũng không được coi là đã cô lập lưu lượng mạng; chặn truy cập dịch vụ nội bộ/metadata ở firewall nếu cần.

Root filesystem chỉ đọc bảo vệ bản cài mặc định, không phải chính sách chặn mọi binary hoặc đường dẫn do người dùng tự chọn: upstream cho phép `TASKDECK_APP_DIR` trỏ sang vị trí khác. Không coi thử ghi `/opt/taskdeck/current` thất bại là bằng chứng mọi lệnh tự cập nhật hay chạy binary riêng trong workspace bị chặn. Cần kiểm thử CLI trong môi trường disposable và tách executor khỏi daemon trước khi mở quyền shell không tin cậy.

Đã kiểm thử cục bộ trên một container dùng một lần với các mount tương tự `taskdeck-projects.py`: `/workspace` ghi được; `/etc/taskdeck` và `/opt/taskdeck/current` từ chối ghi; root filesystem chỉ đọc; không mount Docker socket hoặc project thử thứ hai. Đây không chứng minh cô lập mạng hay ngăn người dùng chạy binary riêng; cũng không thay thế kiểm tra `docker inspect` trên server. `build --revision main` phân giải `main` tại thời điểm chạy; nên dùng SHA đã kiểm thử nếu cần kết quả lặp lại. Nếu build thất bại, luồng update không gọi bước thay container, nhưng vẫn cần kiểm tra trạng thái thực tế sau lỗi; không giả định rollback SQLite hoặc các tác dụng phụ Docker.

`external-ini.py` là shim build-time: TaskDeck upstream gọi `chmod` trên INI khi load, nên chỉ bind mount INI cũ dưới `.vscode` vào chế độ read-only sẽ làm startup lỗi. Image này đọc INI 0600 từ đường dẫn ngoài workspace do host quản lý; shim dừng build nếu các đoạn mã upstream cần sửa đã đổi.

## Vận hành và nâng cấp

Trên Docker host, chạy `sudo bash manager.sh` (hoặc `bash manager.sh` nếu đã là root). Dùng mũi tên lên/xuống rồi Enter hoặc nhập số rồi Enter. Menu gọi `taskdeck-projects.py` cùng thư mục để cấu hình, bootstrap, đồng bộ, dừng, khởi động lại, xem log, build và update. Tạo project mới chỉ áp dụng cho thư mục chưa tồn tại; menu không đổi ownership đệ quy. Các thao tác có thể ngắt session yêu cầu xác nhận. Mật khẩu admin do TaskDeck hỏi trực tiếp và không được menu lưu.

```sh
# Chỉ cho môi trường tin cậy hoặc thử nghiệm riêng, KHÔNG dùng với executor không tin cậy:
sudo python3 taskdeck-projects.py sync demo --trusted-execution
sudo python3 taskdeck-projects.py logs demo
sudo python3 taskdeck-projects.py stop demo
# Sau khi sao lưu và duyệt bản upstream, chỉ trong môi trường tin cậy:
sudo python3 taskdeck-projects.py update --revision main --trusted-execution
```

`sync` giữ nguyên container đang chạy nếu image và cấu hình không đổi, và khởi động lại container đã `stop` khi được chọn. Không tự xóa container, state hay thu hồi port của project biến mất khỏi thư mục; chạy `stop` trước khi di chuyển/xóa project. `update` build image trước rồi thay các container đủ điều kiện, giữ workspace, port và state. Có downtime ngắn và các terminal đang chạy có thể mất. Sao lưu `/var/lib/taskdeck-projects` và workspace trước khi nâng cấp; dừng các container để có bản sao SQLite nhất quán, hoặc dùng lệnh backup của TaskDeck. Không có rollback SQLite tự động. Không self-update trong container từ UI.

Lưu ý: `build` và `update` là hai lần build độc lập; `update --revision main` phân giải lại `main` và có thể dùng commit khác lần build trước. Để thử và update cùng source, nhập cùng SHA đầy đủ đã duyệt cho cả hai lệnh. Build thành công không tự chứng minh container đang chạy image đó; đối chiếu image ID của từng container sau update. Lỗi khi thay một container có thể khiến các project ở trạng thái khác nhau; kiểm tra từng project, không mặc định rollback.

Trước khi mở cổng ra ngoài, kiểm tra login bằng hai user có role khác nhau, xác nhận request ẩn danh không truy cập được workspace, thử ghi project và xác nhận `docker inspect` báo rootfs read-only và mount `/etc/taskdeck` có `RW=false`. Kiểm tra không có mount project khác và lịch sử còn sau khi recreate. Các project thuộc nhóm tin cậy khác nhau nên dùng hostname và chứng chỉ riêng: trình duyệt không cô lập cookie theo port. Chỉ dùng `config --all` với cùng hostname nếu các project cùng nhóm tin cậy. Healthcheck chỉ xác nhận daemon phản hồi qua loopback; không thay thế các bước trên.

## Smoke test cục bộ, không public port

Từ thư mục `deploy/docker`, build target thử nghiệm riêng rồi chạy với state dùng một lần. Target mặc định (`production`) không có INI hoặc script thử nghiệm.

```sh
docker build --target smoke \
  --build-arg TASKDECK_REV=ee5ad8d143ec6bc52c1f8a45add39fe87c5e7c61 \
  -f Dockerfile.projects -t taskdeck-projects:smoke .
docker run --rm --init --network=none --read-only --cap-drop=ALL \
  --security-opt=no-new-privileges:true --pids-limit=256 --memory=1g \
  --tmpfs=/tmp:rw,noexec,nosuid,nodev,mode=1777,size=128m \
  --tmpfs=/workspace:rw,nosuid,nodev,uid=1000,gid=1000,mode=0700,size=32m \
  --tmpfs=/var/lib/taskdeck:rw,nosuid,nodev,uid=1000,gid=1000,mode=0700,size=64m \
  taskdeck-projects:smoke
```

Bài thử tạo một admin tạm qua stdin, xác nhận rootfs/INI chỉ đọc, từ chối truy cập API ẩn danh, và kiểm tra đăng nhập HTTPS cùng file đánh dấu ghi được trên workspace trước/sau khi khởi động lại **daemon trong cùng container**. Bài thử không xác nhận bind mount, cấp port trên host, recreate container, chứng chỉ công khai hay firewall của máy chủ đích.
