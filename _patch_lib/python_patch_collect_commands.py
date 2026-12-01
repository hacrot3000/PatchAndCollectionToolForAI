#!/usr/bin/env python3
"""Bounded console evidence and explicitly authorized existing-script execution."""
from __future__ import annotations
import os
from collections import deque
import re
import json
import hashlib
import stat
import shutil
from pathlib import Path
import signal
import subprocess
import threading
import time

from python_patch_package_schema import (
    PatchSchemaError, _check_command, _check_legacy_strict_command,
    _STRICT_INTERPRETERS, _SECRET_ARG_RE,
)
from python_patch_remote_ssh import RemoteSSHError, run_remote_ssh

READONLY = frozenset({"pwd", "ls", "tree", "find", "grep", "rg",
                      "cat", "head", "tail", "wc", "nl", "sed"})
MAX_OUTPUT = 65536


class CollectCommandError(ValueError):
    pass


# Virtual command, not an executable supplied by the model. The only
# external receipt access is through the owner-pinned Nim gateway.
NIM_READ_RUN = frozenset({"nim-build-status", "nim-build-log", "nim-build-result", "nim-artifacts"})
NIM_READ_NOARG = frozenset({"nim-profiles", "nim-doctor", "nim-source-compare"})
NIM_PROFILES = frozenset({"debug", "release", "server", "server-probe", "server-verbose", "battle", "pvp", "arenaserver", "arenaserver-fake-data", "local", "release-copy"})


def _validate_nim_read_action(action: dict) -> None:
    argv = action["argv"]
    if action.get("transport", "local") != "local" or action.get("cwd", ".") != "." or action.get("profile_name") is not None:
        raise CollectCommandError("Nim gateway receipt access requires local project root")
    args = argv[1:]
    if len(args) == 2 and args[0] in NIM_READ_RUN and re.fullmatch(r"[0-9a-f]{32}", args[1]):
        return
    if len(args) == 1 and args[0] in NIM_READ_NOARG:
        return
    if len(args) == 2 and args[0] == "nim-profile-info" and args[1] in NIM_PROFILES:
        return
    raise CollectCommandError("Nim gateway COLLECT permits only read-only actions; receipts require exact 32-hex RUN_ID")


def _nim_read_argv(root: Path, action: dict) -> list[str]:
    _validate_nim_read_action(action)
    if os.environ.get("TASKDECK_NIM_GATEWAY_LOCAL") != "1":
        raise CollectCommandError("Nim gateway is not enabled for this local native worker")
    try:
        root = root.resolve(strict=True)
        cfg = Path.home() / ".config/taskdeck/nim-gateway.json"
        st = cfg.lstat()
        if not stat.S_ISREG(st.st_mode) or st.st_uid != os.getuid() or st.st_mode & 0o077 or st.st_size > 8192:
            raise ValueError("unsafe owner registration")
        g = json.loads(cfg.read_bytes())
        identity_path = root / ".python_patch_tool.json"
        st = identity_path.lstat()
        if not stat.S_ISREG(st.st_mode) or st.st_size > 1024 * 1024:
            raise ValueError("invalid project identity")
        project = json.loads(identity_path.read_bytes())["project"]
        rel = g["script"]
        sha = g["sha256"]
        if (g["project_root"] != str(root) or not isinstance(g["project_id"], str)
                or not g["project_id"] or g["project_id"] != project["id"]
                or not isinstance(rel, str) or not re.fullmatch(r"[A-Za-z0-9_./-]+", rel)
                or rel.startswith(("/", "-")) or ".." in Path(rel).parts
                or Path(rel).as_posix() != rel or Path(rel).name != "nim-agent.sh"
                or not isinstance(sha, str) or not re.fullmatch(r"[0-9a-f]{64}", sha)):
            raise ValueError("registration does not match project")
        script = root / rel
        st = script.lstat()
        if (not stat.S_ISREG(st.st_mode) or st.st_size > 1024 * 1024
                or script.resolve(strict=True) != script or hashlib.sha256(script.read_bytes()).hexdigest() != sha):
            raise ValueError("gateway digest or path changed")
        bash = shutil.which("bash")
        if not bash:
            raise ValueError("bash unavailable")
        return [bash, str(script), *action["argv"][1:]]
    except (OSError, ValueError, TypeError, KeyError, AttributeError) as exc:
        raise CollectCommandError("Nim gateway owner registration or script digest invalid") from exc


def validate_command_action(action: dict, label: str = "COLLECT command") -> None:
    argv = action.get("argv")
    if not isinstance(argv, list) or not argv or len(argv) > 24 or any(
        not isinstance(x, str) or not x or len(x) > 512 for x in argv
    ):
        raise CollectCommandError(f"{label}.argv must contain 1..24 bounded literal string tokens")
    execution = action.get("execution", "read")
    if execution not in ("read", "script", "run"):
        raise CollectCommandError(f"{label}.execution must be read, script or run")
    if argv[0] == "nim-gateway":
        if execution != "read":
            raise CollectCommandError(f"{label}: Nim receipt gateway requires read execution")
        _validate_nim_read_action(action)
    elif execution == "read" and argv[0] not in READONLY:
        raise CollectCommandError(f"{label}: executable outside read-only whitelist; use execution=run for authorized standalone commands or execution=script for legacy_strict scripts")
    elif execution != "read" and Path(argv[0]).name.lower() in READONLY:
        raise CollectCommandError(f"{label}: read-only commands must use read execution")
    transport = action.get("transport", "local")
    if transport not in {"local", "ssh"}:
        raise CollectCommandError(f"{label}.transport must be local or ssh")
    if execution != "read" and transport != "local":
        raise CollectCommandError(f"{label}: command execution requires local transport")
    timeout = action.get("timeout_seconds", 300 if execution != "read" else 30)
    timeout_max = 1800 if execution != "read" else 120
    if type(timeout) is not int or not 1 <= timeout <= timeout_max:
        raise CollectCommandError(f"{label}.timeout_seconds must be 1..{timeout_max}")
    if execution != "read":
        exe = Path(argv[0].replace("\\", "/")).name.lower()
        if exe in {"git", "sudo", "su", "doas", "runas", "ssh", "scp", "sftp", "cmd", "cmd.exe", "zsh", "fish", "dash", "ksh", "csh", "tcsh", "busybox", "env", "xargs"}:
            raise CollectCommandError(f"{label}: direct executable outside authorized COLLECT command lane: {exe}")
        if any(_SECRET_ARG_RE.search(arg) for arg in argv):
            raise CollectCommandError(f"{label}: credential-like argument is forbidden")
    if "tail_lines" in action and (type(action["tail_lines"]) is not int or not 1 <= action["tail_lines"] <= 10000):
        raise CollectCommandError(f"{label}.tail_lines must be 1..10000")
    if "grep" in action and (not isinstance(action["grep"], str) or not action["grep"] or len(action["grep"]) > 512 or any(ch in action["grep"] for ch in "\r\n\x00")):
        raise CollectCommandError(f"{label}.grep must be a nonempty single-line literal of at most 512 characters")
    bound = action.get("max_output_bytes", MAX_OUTPUT)
    if type(bound) is not int or not 1024 <= bound <= MAX_OUTPUT:
        raise CollectCommandError(f"{label}.max_output_bytes must be 1024..65536")
    if transport == "ssh":
        if action.get("cwd") not in (None, "."):
            raise CollectCommandError(f"{label}: SSH cwd cannot be specified")
        name = action.get("profile_name")
        if not isinstance(name, str) or not name or name.strip() != name or len(name.encode()) > 128:
            raise CollectCommandError(f"{label}.profile_name must name an exact saved SSH profile")
    else:
        if action.get("profile_name") is not None:
            raise CollectCommandError(f"{label}: local mode must not specify SSH profile_name")
        cwd = action.get("cwd", ".")
        if not isinstance(cwd, str) or not cwd or len(cwd) > 240:
            raise CollectCommandError(f"{label}.cwd must be a project-relative directory")



_COLLECT_GLOB = re.compile(r"[A-Za-z0-9_./*? -]{1,128}\Z")


def _validate_collect_basic_args(cwd: Path, argv: list[str]) -> None:
    """Conservative argv grammar for COLLECT's four traversal commands.

    PATCH's historical legacy_strict compatibility still accepts additional
    read-only navigation options. COLLECT has no such compatibility promise:
    enforce a bounded Go-SSH-like grammar locally as well.
    """
    from python_patch_package_schema import _strict_relative_file_arg

    name, args = argv[0], argv[1:]

    def deny(reason: str) -> None:
        raise CollectCommandError(f"COLLECT {name}: {reason}")

    def path(value: str) -> None:
        try:
            _strict_relative_file_arg(cwd, value, label=f"COLLECT {name}")
        except PatchSchemaError as exc:
            deny(str(exc))

    if name == "pwd":
        if args:
            deny("pwd takes no operands")
        return

    if name == "ls":
        file_seen = False
        for token in args:
            if token.startswith("-"):
                if file_seen or token.startswith("--") or not token[1:] or not set(token[1:]) <= set("alh1"):
                    deny("ls accepts only -a/-l/-h/-1 and one relative path")
            else:
                if file_seen:
                    deny("ls accepts at most one relative path")
                path(token)
                file_seen = True
        return

    if name == "tree":
        file_seen = False
        depth_seen = False
        i = 0
        while i < len(args):
            token = args[i]
            if token in ("-a", "-d") and not file_seen:
                i += 1
            elif token == "-L" and not file_seen and not depth_seen:
                if i + 1 >= len(args) or args[i + 1] not in {"1", "2", "3"}:
                    deny("tree -L requires depth 1..3")
                depth_seen = True
                i += 2
            elif not token.startswith("-") and not file_seen:
                path(token)
                file_seen = True
                i += 1
            else:
                deny("tree allows -a/-d/-L 1..3 and one relative path only")
        return

    if name == "find":
        i = 0
        if i < len(args) and not args[i].startswith("-"):
            path(args[i])
            i += 1
        if i + 1 >= len(args) or args[i] != "-maxdepth" or args[i + 1] not in {"1", "2", "3"}:
            deny("find requires -maxdepth 1..3 (before filters)")
        max_depth = int(args[i + 1])
        i += 2
        seen: set[str] = set()
        while i < len(args):
            token = args[i]
            if token == "-type":
                if token in seen or i + 1 >= len(args) or args[i + 1] not in {"f", "d"}:
                    deny("find -type accepts only f or d once")
                seen.add(token)
                i += 2
            elif token in {"-name", "-iname"}:
                if "name" in seen or i + 1 >= len(args) or not _COLLECT_GLOB.fullmatch(args[i + 1]) or ".." in args[i + 1] or args[i + 1].startswith("-"):
                    deny("find -name/-iname requires one safe file glob")
                seen.add("name")
                i += 2
            elif token == "-mindepth":
                if token in seen or i + 1 >= len(args) or not args[i + 1].isdigit() or not 0 <= int(args[i + 1]) <= max_depth:
                    deny("find -mindepth must be between 0 and maxdepth")
                seen.add(token)
                i += 2
            elif token in {"-print", "-print0"}:
                i += 1
            else:
                # No command execution, file-writing actions, broad expressions
                # or hidden options such as -exec, -delete, -fprint, -D, -L.
                deny(f"find option/action outside read-only whitelist: {token}")
        return

    deny("unsupported basic command")


def collect_command_log_path(root: Path, index: int) -> tuple[Path | None, str]:
    """Project-scoped console evidence owned by the active TaskDeck run."""
    raw = os.environ.get("PTV_COLLECT_COMMAND_LOG_DIR", "").strip()
    if not raw or not 1 <= index <= 64:
        return None, ""
    try:
        candidate = Path(raw).resolve(strict=False)
        rel = candidate.relative_to(root.resolve(strict=True))
        parts = rel.parts
        if (len(parts) < 7 or parts[:3] != ("artifacts", "patch_tool", "runs")
                or parts[-3] != "command_items" or parts[-1] != "command_logs"):
            return None, ""
        candidate.mkdir(parents=True, exist_ok=True)
        dest = candidate / f"{index:03d}_collect_command.log"
        return dest, dest.relative_to(root).as_posix()
    except (OSError, ValueError):
        return None, ""


class _ConsoleSelection:
    """Filter the entire stream before the response byte limit, without a shell."""
    def __init__(self, action: dict):
        self.cap = int(action.get("max_output_bytes", MAX_OUTPUT))
        self.tail = action.get("tail_lines")
        self.grep = action.get("grep")
        self.filtered = self.tail is not None or self.grep is not None
        self.data = bytearray()
        self.lines = deque()
        self.size = 0
        self.pending = bytearray()
        self.total = 0
        self.clipped = False
        self.line_clipped = False

    def _line(self, line: bytes) -> None:
        if self.grep is not None and self.grep not in line.decode("utf-8", errors="replace"):
            return
        if self.tail is None:
            remaining = max(0, self.cap - len(self.data))
            self.data.extend(line[:remaining])
            self.clipped |= len(line) > remaining
            return
        if len(line) > self.cap:
            line = line[-self.cap:]
            self.clipped = True
        self.lines.append(line)
        self.size += len(line)
        while len(self.lines) > self.tail:
            self.size -= len(self.lines.popleft())
        while self.size > self.cap:
            self.size -= len(self.lines.popleft())
            self.clipped = True

    def feed(self, chunk: bytes) -> None:
        self.total += len(chunk)
        if not self.filtered:
            remaining = max(0, self.cap - len(self.data))
            self.data.extend(chunk[:remaining])
            self.clipped |= len(chunk) > remaining
            return
        pieces = chunk.split(b"\n")
        for index, piece in enumerate(pieces):
            # Long individual lines are bounded; report clipping explicitly.
            remaining = max(0, MAX_OUTPUT - len(self.pending))
            self.pending.extend(piece[:remaining])
            if len(piece) > remaining:
                self.line_clipped = True
            if index != len(pieces) - 1:
                self._line(bytes(self.pending) + b"\n")
                self.pending.clear()

    def finish(self) -> dict:
        if self.pending:
            self._line(bytes(self.pending))
            self.pending.clear()
        data = b"".join(self.lines) if self.tail is not None else bytes(self.data)
        return {"output": data.decode("utf-8", errors="replace"),
                "truncated": self.clipped or self.line_clipped,
                "console_bytes": self.total}


def _capture_local(root: Path, action: dict, *, log_path: Path | None = None) -> dict:
    from python_patch_package_schema import resolve_project_path
    argv = action["argv"]
    cwd_raw = action.get("cwd", ".")
    cwd = root if cwd_raw == "." else resolve_project_path(root, cwd_raw)
    if not cwd.is_dir():
        raise CollectCommandError("local command cwd is not a project directory")
    if argv[0] == "nim-gateway":
        argv = _nim_read_argv(root, action)
    else:
        execution = action.get("execution", "read")
        if argv[0] in {"pwd", "ls", "tree", "find"}:
            _validate_collect_basic_args(cwd, argv)
        try:
            command = {"argv": argv, "cwd": "."}
            if execution == "run":
                _check_command(cwd, command, 0, field="collect.commands")
                # Interpreters and explicit project script paths retain the
                # existing-script/no-inline rules, rather than opening a shell.
                name = Path(argv[0].replace("\\", "/")).name.lower()
                if name in _STRICT_INTERPRETERS or "/" in argv[0] or "\\" in argv[0]:
                    _check_legacy_strict_command(cwd, command, 0)
            else:
                _check_legacy_strict_command(cwd, command, 0)
                if execution == "script":
                    _check_command(cwd, command, 0, field="collect.commands")
        except PatchSchemaError as exc:
            raise CollectCommandError(f"local command denied: {exc}") from exc
    selection = _ConsoleSelection(action)
    # Keep live console separately from the compact result returned to AI.
    log_cap = 16 * 1024 * 1024 if selection.filtered or action.get("execution", "read") != "read" else selection.cap
    logged = 0
    started = time.monotonic()
    kwargs = {"cwd": cwd, "stdin": subprocess.DEVNULL,
              "stdout": subprocess.PIPE, "stderr": subprocess.STDOUT}
    if os.name == "nt":
        kwargs["creationflags"] = getattr(subprocess, "CREATE_NEW_PROCESS_GROUP", 0)
    else:
        kwargs["start_new_session"] = True
    # Limit the environment passed to COLLECT to public command inputs.
    # Internal handoff channels must not be passed to a file-search process.
    safe_env = dict(os.environ)
    for key in ("PTV_PATCH_RESULT_FILE", "PTV_COLLECT_RESULT_FILE",
                "PTV_PATCH_COMMAND_LOG_DIR", "PTV_COLLECT_COMMAND_LOG_DIR", "PTV_PARENT_MUTATION_LOCK_TOKEN",
                "PTV_PARENT_MUTATION_LOCK_KEY", "TASKDECK_NIM_GATEWAY_LOCAL"):
        safe_env.pop(key, None)
    kwargs["env"] = safe_env
    log_stream = None
    if log_path is not None:
        log_path.parent.mkdir(parents=True, exist_ok=True)
        log_stream = log_path.open("wb")
        try:
            os.chmod(log_path, 0o600)
        except OSError:
            pass
    try:
        proc = subprocess.Popen(argv, **kwargs)
    except BaseException:
        if log_stream is not None:
            log_stream.close()
        raise
    def pump() -> None:
        nonlocal logged
        assert proc.stdout is not None
        while True:
            chunk = os.read(proc.stdout.fileno(), 4096)
            if not chunk:
                break
            selection.feed(chunk)
            if log_stream is not None and logged < log_cap:
                part = chunk[:log_cap - logged]
                log_stream.write(part)
                log_stream.flush()
                logged += len(part)
    reader = threading.Thread(target=pump, daemon=True)
    reader.start()
    from python_patch_runner import _managed_group_alive, _quiesce_managed_group
    timed_out = False
    lingering = False
    try:
        proc.wait(timeout=int(action.get("timeout_seconds", 300 if action.get("execution", "read") != "read" else 30)))
        if os.name != "nt" and _managed_group_alive(proc):
            deadline = time.monotonic() + 0.25
            while time.monotonic() < deadline and _managed_group_alive(proc):
                time.sleep(0.02)
            if _managed_group_alive(proc):
                lingering = True
                _quiesce_managed_group(proc, signal.SIGTERM, grace_seconds=0.75)
    except subprocess.TimeoutExpired:
        timed_out = True
        _quiesce_managed_group(proc, signal.SIGTERM, grace_seconds=1.0)
    except BaseException:
        _quiesce_managed_group(proc, signal.SIGTERM, grace_seconds=1.0)
        raise
    finally:
        reader.join(timeout=3)
        if proc.stdout is not None:
            proc.stdout.close()
        if log_stream is not None:
            log_stream.close()
    return {"rc": 124 if timed_out else (125 if lingering else int(proc.returncode or 0)),
            "timed_out": timed_out, "lingering_processes": lingering,
            "elapsed_seconds": round(time.monotonic() - started, 3),
            "log_truncated": log_path is not None and selection.total > logged,
            **selection.finish()}


def execute_collect_command(root: Path, action: dict, *, log_path: Path | None = None) -> dict:
    validate_command_action(action)
    argv = list(action["argv"])
    transport = action.get("transport", "local")
    cap = int(action.get("max_output_bytes", MAX_OUTPUT))
    if transport == "ssh":
        selection = _ConsoleSelection(action)
        log_stream = None
        captured = [0]
        streamed = [False]
        log_cap = 16 * 1024 * 1024 if selection.filtered else cap
        remote_output_lock = threading.Lock()
        if log_path is not None:
            log_path.parent.mkdir(parents=True, exist_ok=True)
            log_stream = log_path.open("wb")
            try:
                os.chmod(log_path, 0o600)
            except OSError:
                pass
        def on_remote_output(channel: str, chunk: bytes) -> None:
            with remote_output_lock:
                streamed[0] = True
                selection.feed(chunk)
                remaining = max(0, log_cap - captured[0])
                if remaining and log_stream is not None:
                    piece = chunk[:remaining]
                    log_stream.write(piece)
                    log_stream.flush()
                    captured[0] += len(piece)
        try:
            try:
                result = run_remote_ssh(root, {
                    "profile_name": action["profile_name"],
                    "argv": argv,
                    "timeout_seconds": action.get("timeout_seconds", 30)
                }, dry_run=False, output_callback=on_remote_output)
            except RemoteSSHError as exc:
                raise CollectCommandError(f"SSH command could not run: {exc}") from exc
        finally:
            if log_stream is not None:
                log_stream.close()
        content = (str(result.get("stdout") or "") + str(result.get("stderr") or "")).encode("utf-8", errors="replace")
        if not streamed[0]:
            selection.feed(content)
            if log_path is not None:
                log_path.write_bytes(content[:log_cap])
                captured[0] = min(len(content), log_cap)
        return {
            "transport": transport, "profile_name": action["profile_name"],
            "argv": argv, "rc": int(result.get("rc") or 0),
            "timed_out": False, "log_truncated": log_path is not None and selection.total > captured[0],
            **selection.finish(),
        }
    if action.get("execution", "read") != "read":
        # Existing PATCH authorization and mutation serialization.
        # This lane does not accept a source payload or bypass SSH restrictions.
        from python_patch_runner import _acquire_project_mutation_lock, _release_project_mutation_lock
        lock = _acquire_project_mutation_lock(root)
        try:
            result = _capture_local(root, action, log_path=log_path)
        finally:
            _release_project_mutation_lock(lock)
    else:
        result = _capture_local(root, action, log_path=log_path)
    return {"transport": transport, "argv": argv, **result}


def command_report(action: dict, result: dict) -> str:
    header = [
        "# COLLECT " + ("executed command" if action.get("execution", "read") != "read" else "read-only command"), "",
        "- Transport: " + str(result["transport"]),
        "- Command argv: " + repr(result["argv"]),
        "- Exit code: " + str(result["rc"]),
        "- Timeout: " + str(result["timed_out"]),
        "- Output truncated: " + str(result["truncated"]),
    ]
    if action.get("grep") is not None:
        header.append("- Console grep (literal): " + repr(action["grep"]))
    if action.get("tail_lines") is not None:
        header.append("- Console tail lines: " + str(action["tail_lines"]))
    if result.get("log_truncated"):
        header.append("- Saved console log truncated: True")
    if result.get("lingering_processes"):
        header.append("- Background descendants terminated: True")
    if result.get("profile_name"):
        header.append("- Saved SSH profile: " + str(result["profile_name"]))
    header.extend(["", "## Console output", "", "<pre>",
                   str(result.get("output") or "").replace("<", "&lt;").replace(">", "&gt;"),
                   "</pre>", ""])
    return "\n".join(header)
