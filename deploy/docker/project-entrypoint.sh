#!/bin/sh
set -eu
umask 077
case "${1:-}" in --version|--help) exec /usr/local/bin/taskdeck "$@" ;; esac
if [ ! -w /workspace ] || [ -L /workspace/.vscode ]; then
  echo 'Workspace must be writable by UID/GID 1000:1000; .vscode must not be a symlink.' >&2
  exit 73
fi
mkdir -p "$HOME" /workspace/.vscode
tasks=/workspace/.vscode/tasks.json
if [ -L "$tasks" ] || { [ -e "$tasks" ] && [ ! -f "$tasks" ]; }; then
  echo 'tasks.json must be a regular file (not a symlink).' >&2
  exit 73
fi
if [ ! -e "$tasks" ]; then
  (set -C; printf '%s\n' '{"version":"2.0.0","tasks":[]}' > "$tasks")
fi
exec /usr/local/bin/taskdeck --workspace /workspace "$@"
