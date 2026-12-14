#!/usr/bin/env bash
# Quản lý project TaskDeck trên Docker host. Không lưu mật khẩu.
set -u

DIR=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P) || exit 1
BACKEND="$DIR/taskdeck-projects.py"
ROOT=/data/projects

if [[ ${1:-} == --help || ${1:-} == -h ]]; then
  printf '%s\n' 'Dùng: sudo bash manager.sh' 'Menu nhận phím lên/xuống + Enter hoặc nhập số + Enter.'
  exit 0
fi
if (($# != 0)); then printf '%s\n' 'Không hỗ trợ tham số; dùng --help.' >&2; exit 2; fi
if ((EUID != 0)); then printf '%s\n' 'Cần chạy trên Docker host bằng root: sudo bash manager.sh' >&2; exit 1; fi
if [[ ! -t 0 || ! -t 1 ]]; then printf '%s\n' 'Menu cần terminal tương tác.' >&2; exit 1; fi
if [[ ! -f $BACKEND || -L $BACKEND ]]; then printf '%s\n' 'Không tìm thấy taskdeck-projects.py an toàn cùng thư mục.' >&2; exit 1; fi
if ! command -v python3 >/dev/null || ! command -v docker >/dev/null; then
  printf '%s\n' 'Cần cài python3 và Docker trên host.' >&2; exit 1
fi

actions=(
  'Danh sách project và port'
  'Tạo project mới, cấu hình và bootstrap'
  'Ghi lại cấu hình một project'
  'Bootstrap admin cho project có sẵn'
  'Tạo / đồng bộ container một hoặc tất cả project'
  'Khởi động lại một project'
  'Dừng một project'
  'Xem log một project'
  'Build image TaskDeck'
  'Update image và container'
  'Danh sách Docker container do script quản lý'
  'Thoát'
)

ask() { local prompt=$1; REPLY=''; printf '%s' "$prompt"; IFS= read -r REPLY || return 1; }
confirm() {
  ask "$1 [y/N]: " || return 1
  [[ $REPLY == y || $REPLY == Y || $REPLY == yes || $REPLY == YES ]]
}
project() {
  ask 'Tên project (không có đường dẫn): ' || return 1
  PROJECT=$REPLY
  if [[ ! $PROJECT =~ ^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$ ]]; then
    printf '%s\n' 'Tên không hợp lệ; chỉ dùng chữ, số, dấu chấm, gạch dưới hoặc gạch ngang.' >&2
    return 1
  fi
}
revision() { ask 'Revision upstream (main hoặc SHA 40 ký tự) [main]: ' || return 1; REV=${REPLY:-main}; }
run_backend() { python3 "$BACKEND" "$@"; }
trusted_notice() {
  printf '%s\n' 'CẢNH BÁO: người có shell/Task/Patch được tin cậy với state và TLS của project.' \
    'Docker chưa được kiểm chứng cách ly mạng với host hoặc các project khác.'
}

configure() {
  local name=$1 host cert key choice
  ask 'Hostname hoặc IPv4 để client truy cập: ' || return 1; host=$REPLY
  [[ -n $host ]] || { printf '%s\n' 'Hostname không được để trống.' >&2; return 1; }
  ask 'TLS: nhập 1 cho self-signed (mạng riêng), 2 cho chứng chỉ có sẵn [1]: ' || return 1
  choice=${REPLY:-1}
  case $choice in
    1) run_backend config "$name" --host "$host" --allow-self-signed ;;
    2)
      ask 'Đường dẫn certificate (fullchain): ' || return 1; cert=$REPLY
      ask 'Đường dẫn private key trên host: ' || return 1; key=$REPLY
      [[ -n $cert && -n $key ]] || { printf '%s\n' 'Cần cả hai đường dẫn.' >&2; return 1; }
      run_backend config "$name" --host "$host" --cert "$cert" --key "$key" ;;
    *) printf '%s\n' 'Lựa chọn TLS không hợp lệ.' >&2; return 1 ;;
  esac
}
bootstrap() {
  local name=$1 user
  ask 'Tên admin [admin]: ' || return 1; user=${REPLY:-admin}
  printf '%s\n' 'Mật khẩu sẽ được hỏi ẩn bởi TaskDeck; không nhập mật khẩu vào menu hoặc dòng lệnh.'
  run_backend bootstrap "$name" --user "$user"
}
sync_one() { trusted_notice; run_backend sync "$1" --trusted-execution; }
trusted_directory() {
  local path=$1 uid mode
  [[ -d $path && ! -L $path ]] || return 1
  uid=$(stat -c '%u' -- "$path") || return 1
  mode=$(stat -c '%a' -- "$path") || return 1
  [[ $uid == 0 && $mode =~ ^[0-7]{3,4}$ ]] || return 1
  (( (8#$mode & 8#022) == 0 ))
}
create_project() {
  local path
  project || return 1
  path="$ROOT/$PROJECT"
  if ! trusted_directory /data || ! trusted_directory "$ROOT"; then
    printf '%s\n' '/data và /data/projects phải là thư mục thật, owner root, không cho group/other ghi.' >&2; return 1
  fi
  if [[ -e $path || -L $path ]]; then printf '%s\n' 'Project đã tồn tại; không thay đổi owner hoặc dữ liệu.' >&2; return 1; fi
  trusted_notice
  confirm "Tạo thư mục mới $path, cấu hình, bootstrap rồi chạy container?" || { printf '%s\n' 'Đã hủy.'; return 0; }
  if ! mkdir -m 0750 -- "$path"; then printf '%s\n' 'Không tạo được thư mục project.' >&2; return 1; fi
  if ! chown 1000:1000 -- "$path"; then printf '%s\n' 'Không cấp được owner; thư mục được giữ nguyên để kiểm tra.' >&2; return 1; fi
  if ! configure "$PROJECT"; then printf '%s\n' 'Cấu hình thất bại; thư mục được giữ lại, không tự xóa.' >&2; return 1; fi
  if ! bootstrap "$PROJECT"; then printf '%s\n' 'Bootstrap thất bại; kiểm tra trước khi thử lại, không xóa state.' >&2; return 1; fi
  sync_one "$PROJECT"
}
perform() {
  local selection=$1 name
  case $selection in
    1) run_backend list ;;
    2) create_project ;;
    3)
      project || return 1
      printf '%s\n' 'Ghi lại config sẽ thay thế thiết lập host, TLS và Remote hiện tại của project.'
      confirm "Ghi lại cấu hình $PROJECT?" || { printf '%s\n' 'Đã hủy.'; return 0; }
      configure "$PROJECT" ;;
    4) project && bootstrap "$PROJECT" ;;
    5)
      ask 'Tên project, hoặc để trống để đồng bộ tất cả: ' || return 1; name=$REPLY
      if [[ -n $name && ! $name =~ ^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$ ]]; then printf '%s\n' 'Tên không hợp lệ.' >&2; return 1; fi
      trusted_notice
      confirm 'Đồng bộ có thể thay container và ngắt session; tiếp tục?' || { printf '%s\n' 'Đã hủy.'; return 0; }
      if [[ -n $name ]]; then run_backend sync "$name" --trusted-execution; else run_backend sync --trusted-execution; fi ;;
    6)
      project || return 1
      trusted_notice
      confirm "Dừng rồi chạy lại $PROJECT? Session có thể mất; nếu chạy lại lỗi container sẽ dừng." || { printf '%s\n' 'Đã hủy.'; return 0; }
      run_backend stop "$PROJECT" || return 1
      sync_one "$PROJECT" ;;
    7) project || return 1; confirm "Dừng $PROJECT? Session có thể mất." || { printf '%s\n' 'Đã hủy.'; return 0; }; run_backend stop "$PROJECT" ;;
    8) project && run_backend logs "$PROJECT" ;;
    9) revision && run_backend build --revision "$REV" ;;
    10)
      revision || return 1
      trusted_notice
      printf '%s\n' 'Update build image và thay container đủ điều kiện; hãy sao lưu workspace/state và dự kiến downtime. Không có rollback SQLite tự động.'
      printf '%s\n' 'Nếu build lỗi, bước đồng bộ container không được gọi; hãy kiểm tra trạng thái thực tế trước khi chạy lại.'
      confirm "Update tất cả project với revision $REV?" || { printf '%s\n' 'Đã hủy.'; return 0; }
      run_backend update --revision "$REV" --trusted-execution ;;
    11) docker --host=unix:///var/run/docker.sock container ls -a --filter label=io.taskdeck.projects.managed ;;
    12) return 99 ;;
    *) printf '%s\n' 'Lựa chọn không hợp lệ.' >&2; return 1 ;;
  esac
}

selected=0
digits=''
while :; do
  printf '\033[2J\033[H%s\n' '=== QUẢN LÝ TASKDECK PROJECTS ==='
  printf '%s\n\n' 'Dùng ↑/↓ và Enter, hoặc nhập số rồi Enter. 0 để thoát.'
  for ((i=0; i<${#actions[@]}; i++)); do
    if ((i == selected)); then marker='>'; else marker=' '; fi
    printf '%s %2d. %s\n' "$marker" "$((i+1))" "${actions[i]}"
  done
  printf '\nSố đang nhập: %s' "$digits"
  key=''
  if ! IFS= read -rsn1 key; then printf '\n'; exit 0; fi
  case $key in
    $'\e')
      seq=''; IFS= read -rsn2 -t 0.15 seq || true
      case $seq in '[A') selected=$(((selected + ${#actions[@]} - 1) % ${#actions[@]})); digits='' ;; '[B') selected=$(((selected + 1) % ${#actions[@]})); digits='' ;; esac ;;
    [0-9]) if ((${#digits} < 2)); then digits+=$key; fi ;;
    $'\177'|$'\b') digits=${digits%?} ;;
    '')
      choice=$((selected + 1))
      if [[ -n $digits ]]; then choice=$((10#$digits)); fi
      digits=''
      if ((choice == 0 || choice == ${#actions[@]})); then printf '\n'; exit 0; fi
      printf '\n\n'
      perform "$choice"; rc=$?
      if ((rc == 99)); then exit 0; fi
      if ((rc != 0)); then printf '\nLệnh thất bại (mã %d); xem thông báo phía trên.\n' "$rc"; fi
      printf '\nNhấn Enter để quay lại menu...'; IFS= read -r _ || exit 0 ;;
  esac
done
