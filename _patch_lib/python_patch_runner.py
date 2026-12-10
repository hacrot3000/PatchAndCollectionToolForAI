#!/usr/bin/env python3
from __future__ import annotations

import argparse
import contextlib
import difflib
import hashlib
import json
import os
import re
from pathlib import Path, PurePosixPath
import shutil
import signal
import stat
import subprocess
import sys
import tarfile
import tempfile
import threading
import zipfile
import time
import unicodedata
from datetime import datetime, timezone
from dataclasses import dataclass

from python_patch_utils import PatchFailure, diagnose_ops, finish_failure, run_ops
from python_patch_package_schema import PatchSchemaError, path_is_link_or_reparse, resolve_project_path, run_preflight, sha256_file
from python_patch_script_guard import ScriptOriginGuard
from python_patch_batch import exact_agent_runtime_queue, native_queue_display_path
from python_patch_project_state import check_private_crash_fence

try:
    from python_patch_version import VERSION
except ImportError:
    # Standalone compatibility for historical/minimal COLLECT module sets.
    import json as _ptv_version_json
    from pathlib import Path as _PTVVersionPath
    try:
        VERSION = str(_ptv_version_json.loads((_PTVVersionPath(__file__).resolve().parent / "docs" / "COLLECT_ACTION_SCHEMA.json").read_text(encoding="utf-8")).get("tool_version") or "unknown")
    except Exception:
        VERSION = "unknown"
_ACTIVE_TERMINATION_SIGNAL: int | None = None
_ACTIVE_SCRIPT_ORIGIN_GUARD: ScriptOriginGuard | None = None
_ACTIVE_COMMAND_EVIDENCE: list[dict[str, object]] = []
_ACTIVE_COMMAND_LOG_DIR: Path | None = None
_PRIVATE_CHILD_SCOPE_UNCONFIRMED = False
MAX_ARCHIVE_ENTRIES = 10000
MAX_ARCHIVE_MEMBER_BYTES = 64 * 1024 * 1024
MAX_ARCHIVE_TOTAL_BYTES = 256 * 1024 * 1024
MAX_ARCHIVE_COMPRESSION_RATIO = 200


@dataclass(frozen=True)
class ManagedProcessResult:
    rc: int
    timed_out: bool = False
    lingering_descendants: bool = False

    @property
    def normalized_rc(self) -> int:
        value = int(self.rc)
        return 128 + abs(value) if value < 0 else value

    @property
    def effective_rc(self) -> int:
        rc = self.normalized_rc
        return 125 if self.lingering_descendants and rc == 0 else rc


def _sigterm_as_interrupt(signum, _frame):
    global _ACTIVE_TERMINATION_SIGNAL
    _ACTIVE_TERMINATION_SIGNAL = int(signum)
    raise KeyboardInterrupt


def _sha256(path: Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as fh:
        for chunk in iter(lambda: fh.read(1024 * 1024), b""):
            h.update(chunk)
    return h.hexdigest()


def _safe_archive_name(name: str) -> PurePosixPath:
    if "\\" in name:
        raise ValueError(f"archive member must use POSIX '/' separators: {name}")
    text = name
    rel = PurePosixPath(text)
    if rel.is_absolute() or any(part in {"", ".", ".."} for part in rel.parts):
        raise ValueError(f"unsafe archive member: {name}")
    if any(":" in part for part in rel.parts):
        raise ValueError(f"Windows drive/ADS syntax is not allowed in archive member: {name}")
    return rel


def _archive_collision_key(rel: PurePosixPath) -> str:
    return unicodedata.normalize("NFC", rel.as_posix()).casefold()


def _safe_extract_zip(path: Path, dest: Path) -> None:
    with zipfile.ZipFile(path) as zf:
        infos = zf.infolist()
        if len(infos) > MAX_ARCHIVE_ENTRIES:
            raise ValueError(f"archive has too many entries ({len(infos)} > {MAX_ARCHIVE_ENTRIES})")
        total = 0
        seen: set[str] = set()
        for info in infos:
            if info.is_dir():
                continue
            rel = _safe_archive_name(info.filename)
            key = _archive_collision_key(rel)
            if key in seen:
                raise ValueError(f"duplicate/case-fold/Unicode-colliding archive member: {info.filename}")
            seen.add(key)
            if info.file_size > MAX_ARCHIVE_MEMBER_BYTES:
                raise ValueError(f"archive member too large: {info.filename} ({info.file_size})")
            total += info.file_size
            if total > MAX_ARCHIVE_TOTAL_BYTES:
                raise ValueError("archive expanded size exceeds tool limit")
            if info.file_size > 1024 * 1024 and info.compress_size == 0:
                raise ValueError(f"archive member has impossible compression size: {info.filename}")
            if info.compress_size > 0 and info.file_size / info.compress_size > MAX_ARCHIVE_COMPRESSION_RATIO:
                raise ValueError(f"archive member compression ratio is too high: {info.filename}")
            mode = (info.external_attr >> 16) & 0xFFFF
            if stat.S_ISLNK(mode):
                raise ValueError(f"archive symlink is not allowed: {info.filename}")
            target = dest.joinpath(*rel.parts)
            target.parent.mkdir(parents=True, exist_ok=True)
            copied = 0
            with zf.open(info) as src, target.open("wb") as out:
                for chunk in iter(lambda: src.read(1024 * 1024), b""):
                    copied += len(chunk)
                    if copied > info.file_size or copied > MAX_ARCHIVE_MEMBER_BYTES:
                        raise ValueError(f"archive member exceeded declared/safe size while extracting: {info.filename}")
                    out.write(chunk)
            if copied != info.file_size:
                raise ValueError(f"archive member size changed while extracting: {info.filename}")


def _safe_extract_tar(path: Path, dest: Path) -> None:
    with tarfile.open(path, "r:*") as tf:
        members = tf.getmembers()
        if len(members) > MAX_ARCHIVE_ENTRIES:
            raise ValueError(f"archive has too many entries ({len(members)} > {MAX_ARCHIVE_ENTRIES})")
        total = 0
        seen: set[str] = set()
        for member in members:
            if member.isdir():
                continue
            rel = _safe_archive_name(member.name)
            key = _archive_collision_key(rel)
            if key in seen:
                raise ValueError(f"duplicate/case-fold/Unicode-colliding archive member: {member.name}")
            seen.add(key)
            if not member.isfile():
                raise ValueError(f"archive non-regular member is not allowed: {member.name}")
            if member.size > MAX_ARCHIVE_MEMBER_BYTES:
                raise ValueError(f"archive member too large: {member.name} ({member.size})")
            total += member.size
            if total > MAX_ARCHIVE_TOTAL_BYTES:
                raise ValueError("archive expanded size exceeds tool limit")
            src = tf.extractfile(member)
            if src is None:
                raise ValueError(f"cannot read archive member: {member.name}")
            target = dest.joinpath(*rel.parts)
            target.parent.mkdir(parents=True, exist_ok=True)
            copied = 0
            with src, target.open("wb") as out:
                for chunk in iter(lambda: src.read(1024 * 1024), b""):
                    copied += len(chunk)
                    if copied > member.size or copied > MAX_ARCHIVE_MEMBER_BYTES:
                        raise ValueError(f"archive member exceeded declared/safe size while extracting: {member.name}")
                    out.write(chunk)
            if copied != member.size:
                raise ValueError(f"archive member size changed while extracting: {member.name}")


def _reject_duplicate_json_pairs(pairs):
    out = {}
    for key, value in pairs:
        if key in out:
            raise ValueError(f"duplicate JSON key: {key}")
        out[key] = value
    return out


def _read_json(path: Path, label: str) -> dict:
    try:
        data = json.loads(path.read_text(encoding="utf-8"), object_pairs_hook=_reject_duplicate_json_pairs)
    except Exception as exc:
        raise ValueError(f"invalid {label}: {type(exc).__name__}: {exc}") from exc
    if not isinstance(data, dict):
        raise ValueError(f"{label} root must be an object")
    return data


def _python_payload_files(extracted: Path) -> list[Path]:
    rows: list[Path] = []
    for path in extracted.rglob("*.py"):
        rel = path.relative_to(extracted)
        if not path.is_file() or "__MACOSX" in rel.parts or "resources" in rel.parts:
            continue
        if path.name == ".ptv_legacy_multi_entry.py":
            continue
        rows.append(path)
    return sorted(rows, key=lambda x: x.relative_to(extracted).as_posix().lower())


def _legacy_python_candidates(extracted: Path, archive_name: str) -> list[Path]:
    py_files = _python_payload_files(extracted)
    named = [p for p in py_files if p.name.lower().startswith("patch_")]
    if named:
        return named
    marked: list[Path] = []
    for path in py_files:
        try:
            text = path.read_text(encoding="utf-8", errors="replace")[:262144]
        except OSError:
            continue
        if any(marker in text for marker in ("python_patch_utils", "run_patch", "PATCH_NAME")):
            marked.append(path)
    if marked:
        return marked
    lower = archive_name.lower()
    if lower.startswith("patch_") and not any(token in lower for token in ("handoff", "report", "python_patch_tool")):
        return py_files
    return []


def _legacy_multi_wrapper(extracted: Path, scripts: list[Path]) -> Path:
    wrapper = extracted / ".ptv_legacy_multi_entry.py"
    rels = [p.relative_to(extracted).as_posix() for p in scripts]
    wrapper.write_text(
        "import runpy, sys\n"
        "from pathlib import Path\n"
        "_base = Path(__file__).resolve().parent\n"
        f"_scripts = {rels!r}\n"
        "for _rel in _scripts:\n"
        "    _path = _base / _rel\n"
        "    _old = list(sys.argv)\n"
        "    try:\n"
        "        sys.argv = [str(_path), *_old[1:]]\n"
        "        try:\n"
        "            runpy.run_path(str(_path), run_name='__main__')\n"
        "        except SystemExit as _exc:\n"
        "            _code = _exc.code if isinstance(_exc.code, int) else (0 if _exc.code is None else 1)\n"
        "            if _code:\n"
        "                raise\n"
        "    finally:\n"
        "        sys.argv = _old\n",
        encoding="utf-8",
    )
    return wrapper


def _find_payload(extracted: Path, *, archive_name: str = "") -> tuple[dict, str, Path, list[str]]:
    manifest_path = extracted / "PATCH_TOOL_MANIFEST.json"
    manifest = _read_json(manifest_path, "PATCH_TOOL_MANIFEST.json") if manifest_path.is_file() else {}
    ops = extracted / "PATCH_TOOL_OPS.json"
    py_files = _python_payload_files(extracted)
    if manifest.get("remote_ssh") is not None:
        # Remote SSH is a manifest-only package: no Python/OPS/scripts or
        # resources may accompany a remote command.
        extra_files = [p.relative_to(extracted).as_posix() for p in extracted.rglob("*")
                       if p.is_file() and p != manifest_path]
        if extra_files:
            raise ValueError("remote SSH package must contain only PATCH_TOOL_MANIFEST.json; forbidden: "
                             + ", ".join(sorted(extra_files)[:5]))
        return manifest, "remote_ssh_only", manifest_path, []
    if ops.is_file() and py_files:
        raise ValueError("package contains both PATCH_TOOL_OPS.json and Python patch entrypoint")
    if ops.is_file():
        return manifest, "ops", ops, []
    if manifest:
        if manifest.get("payload") == "manual_only":
            if py_files:
                raise ValueError("payload=manual_only package must not contain a Python patch entrypoint")
            return manifest, "manual_only", manifest_path, []
        pp = manifest.get("post_patch") if isinstance(manifest.get("post_patch"), dict) else {}
        commands = pp.get("commands") if isinstance(pp, dict) else None
        if not py_files and isinstance(commands, list) and commands and bool(pp.get("run_when_no_changes")):
            return manifest, "command_only", manifest_path, []
        if len(py_files) != 1:
            raise ValueError(f"package must contain exactly one Python patch entrypoint when OPS is absent (found {len(py_files)})")
        return manifest, "python", py_files[0], []
    candidates = _legacy_python_candidates(extracted, archive_name)
    if not candidates:
        raise ValueError(f"legacy archive has no positively recognized Python patch entrypoint (found {len(py_files)} Python file(s))")
    if len(candidates) == 1:
        return {}, "python", candidates[0], [candidates[0].relative_to(extracted).as_posix()]
    wrapper = _legacy_multi_wrapper(extracted, candidates)
    return {}, "python", wrapper, [p.relative_to(extracted).as_posix() for p in candidates]


def _git_bytes(root: Path, args: list[str], *, timeout: int = 30) -> bytes | None:
    try:
        proc = subprocess.run(["git", *args], cwd=root, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=timeout,
                              env=_external_command_env() if os.environ.get("TASKDECK_PATCH_AGENT_RUNTIME_QUEUE") else None)
    except (subprocess.TimeoutExpired, OSError):
        return None
    if proc.returncode != 0:
        return None
    return proc.stdout


def _git_worktree_fingerprint(root: Path) -> str | None:
    """Fingerprint the same Git status observation used by _dirty_paths.

    Previously this ran 'git diff --binary HEAD' over the *entire* repository,
    hashed every untracked file, and then _dirty_paths launched a second Git
    scan. Large unrelated changes could make a one-line PATCH take minutes.
    Status plus SHA of its dirty paths retains before/after detection without
    repeatedly generating a repository-wide binary diff.
    """
    return _fingerprint_dirty_paths(root, _dirty_paths(root))


def _fingerprint_dirty_paths(root: Path, dirty: dict[str, str]) -> str | None:
    if not (root / ".git").exists():
        return None
    digest = hashlib.sha256()
    for name, state in sorted(dirty.items()):
        digest.update(name.encode("utf-8", errors="surrogateescape"))
        digest.update(b"\x00")
        digest.update(state.encode("utf-8", errors="surrogateescape"))
        digest.update(b"\x00")
    return digest.hexdigest()


def _dirty_paths(root: Path) -> dict[str, str]:
    if not (root / ".git").exists():
        return {}
    try:
        proc = subprocess.run(
            ["git", "-c", "core.fsmonitor=false", "status", "--porcelain=v1", "-z", "--untracked-files=all"],
            cwd=root, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=30,
            env=_external_command_env() if os.environ.get("TASKDECK_PATCH_AGENT_RUNTIME_QUEUE") else None,
        )
    except subprocess.TimeoutExpired as exc:
        raise RuntimeError("git status timed out while determining dirty paths") from exc
    except OSError as exc:
        raise RuntimeError(f"git status could not start: {type(exc).__name__}: {exc}") from exc
    if proc.returncode != 0:
        detail = proc.stderr.decode("utf-8", errors="replace").strip().replace("\n", " ")[:500]
        raise RuntimeError(f"git status failed rc={proc.returncode}" + (f": {detail}" if detail else ""))
    out: dict[str, str] = {}
    parts = proc.stdout.split(b"\0")
    i = 0
    while i < len(parts):
        entry = parts[i]
        i += 1
        if not entry:
            continue
        text = entry.decode("utf-8", errors="surrogateescape")
        if len(text) < 4:
            continue
        status = text[:2]
        name = text[3:]
        if any(code in {"R", "C"} for code in status) and i < len(parts):
            # With porcelain=v1 -z, `name` is the destination and the next
            # NUL field is the source/original path. Consume it but keep the
            # destination as the dirty path used for patch/Git policy.
            i += 1
        path = root / name
        try:
            if path.is_symlink():
                digest = "symlink:" + hashlib.sha256(os.fsencode(os.readlink(path))).hexdigest()
            elif path.is_file():
                digest = _sha256(path)
            else:
                digest = "<nonfile>"
        except OSError:
            digest = "<unreadable>"
        out[name] = f"{status}:{digest}"
    return out


def _touched_paths(before: dict[str, str], after: dict[str, str]) -> list[str]:
    return sorted(name for name in set(before) | set(after) if before.get(name) != after.get(name))


def _windows_taskkill(proc: subprocess.Popen, *, force: bool) -> None:
    if os.name != "nt":
        return
    try:
        argv = ["taskkill", "/PID", str(proc.pid), "/T"]
        if force:
            argv.append("/F")
        cp = subprocess.run(argv, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=5, check=False)
        if cp.returncode != 0 and proc.poll() is None:
            proc.kill() if force else proc.terminate()
    except Exception:
        try:
            if proc.poll() is None:
                proc.kill() if force else proc.terminate()
        except Exception:
            pass


def _signal_subprocess_group(proc: subprocess.Popen, signum: int) -> None:
    try:
        if os.name != "nt":
            # Do not gate this on proc.poll(). The process-group leader may
            # already have exited while descendants in the same group remain.
            os.killpg(proc.pid, signum)
        elif proc.poll() is None:
            # CREATE_NEW_PROCESS_GROUP enables CTRL_BREAK delivery when the
            # child shares a console. Fall back to terminate on unsupported hosts.
            ctrl_break = getattr(signal, "CTRL_BREAK_EVENT", None)
            if signum in {getattr(signal, "SIGINT", 2), getattr(signal, "SIGTERM", 15)} and ctrl_break is not None:
                try:
                    proc.send_signal(ctrl_break)
                    return
                except Exception:
                    pass
            proc.terminate()
    except (ProcessLookupError, PermissionError, OSError):
        pass


def _managed_group_alive(proc: subprocess.Popen) -> bool:
    if os.name == "nt":
        return proc.poll() is None
    try:
        os.killpg(proc.pid, 0)
        return True
    except ProcessLookupError:
        return False
    except PermissionError:
        return True
    except OSError:
        return False


def _quiesce_managed_group(proc: subprocess.Popen, initial_signal: int, *, grace_seconds: float = 1.0) -> None:
    """Terminate the managed payload tree before rollback/result publication."""
    if os.name == "nt":
        # Enumerate/terminate the tree while the group leader is still known.
        # Signalling only the leader first can let it exit before `taskkill /T`
        # discovers descendants, leaving a child alive after timeout/rollback.
        _windows_taskkill(proc, force=False)
        if proc.poll() is None:
            _signal_subprocess_group(proc, initial_signal)
        deadline = time.monotonic() + max(0.1, grace_seconds)
        while time.monotonic() < deadline:
            if proc.poll() is not None:
                break
            time.sleep(0.05)
        # /F is the final containment barrier before rollback or result publish.
        _windows_taskkill(proc, force=True)
        try:
            proc.wait(timeout=1.0)
        except Exception:
            pass
        return

    _signal_subprocess_group(proc, initial_signal)
    deadline = time.monotonic() + max(0.1, grace_seconds)
    while time.monotonic() < deadline:
        if proc.poll() is None:
            try:
                proc.wait(timeout=0.05)
            except subprocess.TimeoutExpired:
                pass
        if not _managed_group_alive(proc):
            return
        time.sleep(0.03)

    term = signal.SIGTERM if hasattr(signal, "SIGTERM") else initial_signal
    _signal_subprocess_group(proc, term)
    deadline = time.monotonic() + 0.75
    while time.monotonic() < deadline:
        if not _managed_group_alive(proc):
            return
        time.sleep(0.03)

    kill_signal = signal.SIGKILL if hasattr(signal, "SIGKILL") else term
    _signal_subprocess_group(proc, kill_signal)
    deadline = time.monotonic() + 0.75
    while time.monotonic() < deadline:
        if not _managed_group_alive(proc):
            break
        time.sleep(0.03)
    if proc.poll() is None:
        try:
            proc.wait(timeout=0.5)
        except subprocess.TimeoutExpired:
            pass


_INTERNAL_CONTROL_ENV_VARS = frozenset({
    "PTV_PATCH_RESULT_FILE",
    "PTV_COLLECT_RESULT_FILE",
    "PTV_PATCH_COMMAND_LOG_DIR",
    "PTV_PARENT_MUTATION_LOCK_KEY",
    "PTV_PARENT_MUTATION_LOCK_TOKEN",
    "PTV_PRIVATE_MUTATION_LOCK_FD",
    "PTV_PRIVATE_RESULT_NONCE",
    "PTV_PRIVATE_PREFLIGHT_RESULT",
    "TASKDECK_PATCH_AGENT_RUNTIME_QUEUE",
    "TASKDECK_PATCH_AGENT_EXACT_NAME",
    "TASKDECK_PATCH_AGENT_EXACT_SHA256",
})


def _external_command_env(*, base: dict[str, str] | None = None) -> dict[str, str]:
    """Environment for untrusted/project commands, without Patch Tool control channels."""
    env = dict(os.environ if base is None else base)
    for name in _INTERNAL_CONTROL_ENV_VARS:
        env.pop(name, None)
    if os.environ.get("TASKDECK_PATCH_AGENT_RUNTIME_QUEUE"):
        # TASKDECK_PRIVATE_TERMINAL_PROOF_V1: control channels belong only
        # to the trusted dispatcher/runner, never to payload/OPS/Git children.
        for name in list(env):
            if name.startswith(("TASKDECK_PATCH_", "PTV_PRIVATE_", "PTV_PARENT_MUTATION_")):
                env.pop(name, None)
    return env


def _record_private_group_quiescence(proc: subprocess.Popen) -> None:
    global _PRIVATE_CHILD_SCOPE_UNCONFIRMED
    if not os.environ.get("TASKDECK_PATCH_AGENT_RUNTIME_QUEUE"):
        return
    if proc.poll() is None or _managed_group_alive(proc):
        _PRIVATE_CHILD_SCOPE_UNCONFIRMED = True


def _run_managed_process(argv: list[str], *, cwd: Path, env: dict[str, str] | None = None, timeout: int) -> ManagedProcessResult:
    """Run one executable in an isolated process group and distinguish timeout from rc=124.

    Timeout/interruption terminates descendants before control returns to the
    rollback path. Returning an explicit ``timed_out`` bit avoids conflating a
    program that deliberately exits 124 with a tool-enforced timeout.
    """
    # Managed PATCH commands are deliberately non-interactive.  Keeping stdin
    # attached to the selector terminal lets an accidental input()/prompt steal
    # keystrokes or hang until the command timeout.
    if os.environ.get("TASKDECK_PATCH_AGENT_RUNTIME_QUEUE"):
        env = _external_command_env(base=env)
    kwargs: dict[str, object] = {"cwd": cwd, "env": env, "stdin": subprocess.DEVNULL}
    if os.name != "nt":
        kwargs["start_new_session"] = True
    elif hasattr(subprocess, "CREATE_NEW_PROCESS_GROUP"):
        kwargs["creationflags"] = subprocess.CREATE_NEW_PROCESS_GROUP
    proc = subprocess.Popen(argv, **kwargs)
    try:
        rc = proc.wait(timeout=max(1, int(timeout)))
        lingering = False
        if os.name != "nt" and _managed_group_alive(proc):
            # Give very short-lived helpers a small bounded drain window.  A
            # process tree that remains alive beyond this point is asynchronous
            # work escaping the command contract and must be contained.
            drain_deadline = time.monotonic() + 0.25
            while time.monotonic() < drain_deadline and _managed_group_alive(proc):
                time.sleep(0.02)
            if _managed_group_alive(proc):
                lingering = True
                term = signal.SIGTERM if hasattr(signal, "SIGTERM") else signal.SIGINT
                _quiesce_managed_group(proc, term, grace_seconds=0.75)
        return ManagedProcessResult(rc, False, lingering)
    except subprocess.TimeoutExpired:
        term = signal.SIGTERM if hasattr(signal, "SIGTERM") else signal.SIGINT
        _quiesce_managed_group(proc, term, grace_seconds=1.0)
        return ManagedProcessResult(124, True)
    except KeyboardInterrupt:
        signum = _ACTIVE_TERMINATION_SIGNAL or signal.SIGINT
        _quiesce_managed_group(proc, signum, grace_seconds=1.0)
        raise
    finally:
        _record_private_group_quiescence(proc)


def _resolve_command_cwd(root: Path, cwd_raw: str, *, label: str) -> Path:
    if not isinstance(cwd_raw, str) or not cwd_raw:
        raise ValueError(f"{label} cwd must be a string")
    if cwd_raw == ".":
        return root
    try:
        cwd = resolve_project_path(root, cwd_raw)
    except PatchSchemaError as exc:
        raise ValueError(f"unsafe {label} cwd: {cwd_raw}: {exc}") from exc
    if not cwd.is_dir():
        raise ValueError(f"{label} cwd not found: {cwd_raw}")
    return cwd



MAX_COMMAND_LOG_BYTES = 512 * 1024


def _command_log_directory(root: Path) -> Path | None:
    """Only dispatcher-owned directories inside artifacts/patch_tool/runs/."""
    raw = os.environ.get("PTV_PATCH_COMMAND_LOG_DIR", "").strip()
    if not raw:
        return None
    candidate = Path(raw)
    try:
        relative = candidate.resolve().relative_to(exact_agent_runtime_queue(root) or root.resolve())
    except (OSError, ValueError):
        return None
    parts = relative.parts
    if len(parts) < 5 or parts[:3] != ("artifacts", "patch_tool", "runs") or parts[-1] != "command_logs":
        return None
    try:
        candidate.mkdir(parents=True, exist_ok=True)
    except OSError as exc:
        print(f"[PTV WARNING] per-command log directory unavailable: {type(exc).__name__}", file=sys.stderr)
        return None
    return candidate


def _command_log_path(root: Path, stage: str) -> tuple[Path | None, str]:
    if _ACTIVE_COMMAND_LOG_DIR is None:
        return None, ""
    index = len(_ACTIVE_COMMAND_EVIDENCE) + 1
    slug = re.sub(r"[^a-z0-9_-]+", "_", stage.lower())[:32]
    target = _ACTIVE_COMMAND_LOG_DIR / f"{index:03d}_{slug}.log"
    return target, target.relative_to(exact_agent_runtime_queue(root) or root).as_posix()


def _run_managed_command_logged(argv: list[str], *, cwd: Path, timeout: int,
                                 log_path: Path | None) -> ManagedProcessResult:
    if log_path is None:
        return _run_managed_process(argv, cwd=cwd, env=_external_command_env(), timeout=timeout)
    kwargs: dict[str, object] = {
        "cwd": cwd, "env": _external_command_env(), "stdin": subprocess.DEVNULL,
        "stdout": subprocess.PIPE, "stderr": subprocess.STDOUT,
    }
    if os.name != "nt":
        kwargs["start_new_session"] = True
    elif hasattr(subprocess, "CREATE_NEW_PROCESS_GROUP"):
        kwargs["creationflags"] = subprocess.CREATE_NEW_PROCESS_GROUP
    log_path.parent.mkdir(parents=True, exist_ok=True)
    with log_path.open("wb") as output:
        try:
            os.chmod(log_path, 0o600)
        except OSError:
            pass
        proc = subprocess.Popen(argv, **kwargs)
        def consume() -> None:
            assert proc.stdout is not None
            written = 0
            truncated = False
            while True:
                chunk = os.read(proc.stdout.fileno(), 4096)  # read immediately; short commands remain live
                if not chunk:
                    break
                try:
                    if hasattr(sys.stdout, "buffer"):
                        sys.stdout.buffer.write(chunk)
                        sys.stdout.buffer.flush()
                    else:
                        sys.stdout.write(chunk.decode("utf-8", errors="replace"))
                        sys.stdout.flush()
                except (BrokenPipeError, OSError):
                    pass
                remaining = max(0, MAX_COMMAND_LOG_BYTES - written)
                if remaining:
                    part = chunk[:remaining]
                    output.write(part)
                    output.flush()  # live Task Run may read while subprocess continues
                    written += len(part)
                if len(chunk) > remaining:
                    truncated = True
            if truncated:
                output.write(b"\n[Command log truncated at 512 KiB]\n")
            output.flush()
        worker = threading.Thread(target=consume, daemon=True)
        worker.start()
        try:
            rc = proc.wait(timeout=max(1, timeout))
            lingering = False
            if os.name != "nt" and _managed_group_alive(proc):
                deadline = time.monotonic() + 0.25
                while time.monotonic() < deadline and _managed_group_alive(proc):
                    time.sleep(0.02)
                if _managed_group_alive(proc):
                    lingering = True
                    _quiesce_managed_group(proc, signal.SIGTERM, grace_seconds=0.75)
            return ManagedProcessResult(rc, False, lingering)
        except subprocess.TimeoutExpired:
            _quiesce_managed_group(proc, signal.SIGTERM, grace_seconds=1.0)
            return ManagedProcessResult(124, True)
        except KeyboardInterrupt:
            _quiesce_managed_group(proc, _ACTIVE_TERMINATION_SIGNAL or signal.SIGINT, grace_seconds=1)
            raise
        finally:
            _record_private_group_quiescence(proc)
            worker.join(timeout=3)
            if proc.stdout is not None:
                proc.stdout.close()



def _write_command_failure_console(path: Path | None, message: str) -> None:
    """Keep a failed-to-start command visible in PATCH History.

    If a subprocess already emitted output, preserve it and append the error.
    Do not create new paths outside the validated run-owned command directory.
    """
    if path is None:
        return
    try:
        path.parent.mkdir(parents=True, exist_ok=True)
        with path.open("ab") as stream:
            try:
                os.chmod(path, 0o600)
            except OSError:
                pass
            stream.write(("\n[Command failed to start]\n" + message[:2048] + "\n").encode(
                "utf-8", errors="replace"
            ))
    except OSError as exc:
        print(f"[PTV WARNING] could not persist failed command log: {type(exc).__name__}",
              file=sys.stderr)

def _append_command_evidence(*, stage: str, name: str, argv: list[str],
                             cwd: str, status: str, rc: int, log_path: str,
                             timed_out: bool = False, error: str = "",
                             started_at: str = "", elapsed_seconds: float | None = None) -> None:
    row: dict[str, object] = {
        "index": len(_ACTIVE_COMMAND_EVIDENCE) + 1,
        "stage": stage, "name": name[:256],
        "argv": [
            ("[REDACTED]" if re.search(
                r"(?i)(password|passwd|token|secret|api[_-]?key|authorization|bearer|cookie|credential)\s*[:=]",
                arg,
            ) else arg[:512])
            for arg in argv[:24]
        ],
        "cwd": cwd[:256],
        "status": status, "rc": rc, "log_path": log_path,
        "timed_out": timed_out,
    }
    if started_at:
        row["started_at"] = started_at
    if elapsed_seconds is not None:
        row["elapsed_seconds"] = round(max(0.0, elapsed_seconds), 3)
    if error:
        row["error"] = error[:512]
    _ACTIVE_COMMAND_EVIDENCE.append(row)


def _live_command_event(*, index: int, stage: str, name: str, argv: list[str],
                        status: str, log_path: str = "", started_at: str = "",
                        elapsed_seconds: float | None = None, rc: int | None = None,
                        timed_out: bool = False) -> None:
    if not 1 <= index <= 64:
        return
    from python_patch_protocol import emit_command_state
    command: dict[str, object] = {
        "index": index, "name": name[:256], "stage": stage[:64],
        "argv": [] if os.environ.get("TASKDECK_PATCH_AGENT_RUNTIME_QUEUE") else [("[REDACTED]" if re.search(
            r"(?i)(password|passwd|token|secret|api[_-]?key|authorization|bearer|cookie|credential)\s*[:=]",
            part) else part[:512]) for part in argv[:24]],
        "status": status, "log_path": log_path,
    }
    if started_at:
        command["started_at"] = started_at
    if elapsed_seconds is not None:
        command["elapsed_seconds"] = round(max(0.0, elapsed_seconds), 3)
    if rc is not None:
        command["rc"] = int(rc)
    if timed_out:
        command["timed_out"] = True
    emit_command_state(command)


def _command_utc_now() -> str:
    return datetime.now(timezone.utc).isoformat(timespec="milliseconds")


def _run_argv(root: Path, cmd: dict, *, label: str = "POST PATCH", log_path: Path | None = None) -> ManagedProcessResult:
    argv = cmd.get("argv")
    label_lower = label.lower().replace(" ", "_")
    if not isinstance(argv, list) or not argv or not all(isinstance(x, str) and x for x in argv):
        raise ValueError(f"{label_lower} command argv must be a non-empty string array")
    cwd_raw = cmd.get("cwd", ".")
    cwd = _resolve_command_cwd(root, cwd_raw, label=label_lower)
    timeout = int(cmd.get("timeout_seconds", 300))
    name = cmd.get("name") or " ".join(argv)
    if _ACTIVE_SCRIPT_ORIGIN_GUARD is not None:
        _ACTIVE_SCRIPT_ORIGIN_GUARD.check(argv, cwd)
    print(f"{label}: {name}", flush=True)
    outcome = _run_managed_command_logged(argv, cwd=cwd, timeout=max(1, timeout), log_path=log_path)
    if outcome.timed_out:
        print(f"ERROR: {label_lower} command timeout after {timeout}s", file=sys.stderr)
    return outcome


def _run_command_sequence(root: Path, commands: object, *, label: str) -> dict[str, object]:
    result: dict[str, object] = {"status": "PASS", "rc": 0, "commands": []}
    if not isinstance(commands, list) or not commands:
        return result
    rows: list[dict[str, object]] = []
    result["commands"] = rows
    # Queue all known commands before executing the first one. Each command
    # keeps the same global index for QUEUE -> RUNNING -> PASS/FAIL/SKIPPED.
    base_index = len(_ACTIVE_COMMAND_EVIDENCE)
    def parts(cmd: object) -> tuple[str, list[str], str]:
        if not isinstance(cmd, dict):
            return "<invalid>", [], "."
        argv = cmd.get("argv")
        safe_argv = list(argv) if isinstance(argv, list) else []
        name = str(cmd.get("name") or " ".join(str(x) for x in safe_argv) or "<unnamed>")
        return name, safe_argv, str(cmd.get("cwd") or ".")
    for offset, command in enumerate(commands):
        name, argv, _ = parts(command)
        _live_command_event(index=base_index + offset + 1, stage=label,
                            name=name, argv=argv, status="QUEUE")
    stopped_at = len(commands)
    for offset, cmd in enumerate(commands):
        name, argv_evidence, cwd_evidence = parts(cmd)
        command_index = base_index + offset + 1
        started_at = _command_utc_now()
        began = time.monotonic()
        log_file, log_rel = _command_log_path(root, label)
        _live_command_event(index=command_index, stage=label, name=name,
                            argv=argv_evidence, status="RUNNING",
                            log_path=log_rel, started_at=started_at)
        rc = 2
        try:
            if not isinstance(cmd, dict):
                raise ValueError(f"invalid {label.lower()} command object")
            outcome = _run_argv(root, cmd, label=label, log_path=log_file)
            rc = outcome.effective_rc
            if outcome.lingering_descendants:
                print(f"ERROR: {label.lower()} command left descendant processes after its leader exited; descendants were terminated", file=sys.stderr)
            status = "PASS" if rc == 0 else "FAIL"
            rows.append({"name": name, "status": status, "rc": rc,
                         "timed_out": bool(outcome.timed_out),
                         "lingering_descendants": bool(outcome.lingering_descendants),
                         "log_path": log_rel})
            _append_command_evidence(stage=label, name=name, argv=argv_evidence,
                                     cwd=cwd_evidence, status=status, rc=rc,
                                     log_path=log_rel, timed_out=bool(outcome.timed_out),
                                     started_at=started_at, elapsed_seconds=time.monotonic() - began)
            _live_command_event(index=command_index, stage=label, name=name,
                                argv=argv_evidence, status=status, rc=rc,
                                log_path=log_rel, started_at=started_at,
                                elapsed_seconds=time.monotonic() - began,
                                timed_out=bool(outcome.timed_out))
        except KeyboardInterrupt:
            rc = 143 if _ACTIVE_TERMINATION_SIGNAL == getattr(signal, "SIGTERM", None) else 130
            rows.append({"name": name, "status": "INTERRUPTED", "rc": rc,
                         "timed_out": False, "log_path": log_rel})
            _append_command_evidence(stage=label, name=name, argv=argv_evidence,
                                     cwd=cwd_evidence, status="INTERRUPTED", rc=rc,
                                     log_path=log_rel, started_at=started_at,
                                     elapsed_seconds=time.monotonic() - began)
            _live_command_event(index=command_index, stage=label, name=name,
                                argv=argv_evidence, status="INTERRUPTED", rc=rc,
                                log_path=log_rel, started_at=started_at,
                                elapsed_seconds=time.monotonic() - began)
            print(f"{label}: interrupted by user/termination signal", file=sys.stderr, flush=True)
            raise
        except Exception as exc:
            print(f"ERROR: {label.lower()} command invalid: {exc}", file=sys.stderr)
            rows.append({"name": name, "status": "FAIL", "rc": 2, "timed_out": False,
                         "error": f"{type(exc).__name__}: {exc}",
                         "error_kind": getattr(exc, "kind", None), "log_path": log_rel})
            _write_command_failure_console(log_file, f"{type(exc).__name__}: {exc}")
            _append_command_evidence(stage=label, name=name, argv=argv_evidence,
                                     cwd=cwd_evidence, status="FAIL", rc=2,
                                     log_path=log_rel, error=f"{type(exc).__name__}: {exc}",
                                     started_at=started_at, elapsed_seconds=time.monotonic() - began)
            _live_command_event(index=command_index, stage=label, name=name,
                                argv=argv_evidence, status="FAIL", rc=2,
                                log_path=log_rel, started_at=started_at,
                                elapsed_seconds=time.monotonic() - began)
        if rc:
            result.update({"status": "FAIL", "rc": rc})
            stopped_at = offset + 1
            break
    # Remaining planned commands were not executed; finalize their statuses
    # before another stage (such as on_failure) can reuse their index.
    for offset in range(stopped_at, len(commands)):
        name, argv, cwd = parts(commands[offset])
        index = base_index + offset + 1
        rows.append({"name": name, "status": "SKIPPED", "rc": None, "log_path": ""})
        _append_command_evidence(stage=label, name=name, argv=argv, cwd=cwd,
                                 status="SKIPPED", rc=0, log_path="")
        _live_command_event(index=index, stage=label, name=name, argv=argv,
                            status="SKIPPED")
    return result


def _run_post_patch(root: Path, manifest: dict, *, changed: bool) -> dict[str, object] | None:
    pp = manifest.get("post_patch")
    if not isinstance(pp, dict):
        return None
    commands = pp.get("commands")
    if not isinstance(commands, list) or not commands:
        return None
    if not changed and not bool(pp.get("run_when_no_changes", False)):
        print("POST PATCH: skipped because payload produced no detected project delta")
        return {"status": "SKIPPED", "rc": 0, "commands": [], "reason": "no_detected_project_delta"}
    return _run_command_sequence(root, commands, label="POST PATCH")


def _run_on_failure(root: Path, manifest: dict) -> dict[str, object] | None:
    node = manifest.get("on_failure")
    commands = node.get("commands") if isinstance(node, dict) else None
    if not isinstance(commands, list) or not commands:
        return None
    print("ON FAILURE: running failure-only command sequence after rollback/failure containment", flush=True)
    report = _run_command_sequence(root, commands, label="ON FAILURE")
    print(f"ON FAILURE SUMMARY: {report.get('status')} | rc={report.get('rc')}", flush=True)
    return report


def _apply_on_failure_commands(
    root: Path, manifest: dict, result: dict[str, object], *,
    before_fp: str | None, before_dirty: dict[str, str],
    before_targets: dict[str, dict[str, object]], target_paths: list[str],
    current_partial: dict[str, object],
) -> dict[str, object]:
    report = _run_on_failure(root, manifest)
    if report is None:
        return current_partial
    result["on_failure"] = report
    try:
        final_partial = _partial_state(
            root, before_fp=before_fp, before_dirty=before_dirty,
            before_targets=before_targets, target_paths=target_paths,
        )
    except Exception as exc:
        final_partial = {
            "detected": None, "changed_paths": [],
            "evidence": f"on_failure_final_state_unknown:{type(exc).__name__}",
        }
    report["final_project_delta"] = final_partial
    return final_partial


def _diagnostic_rerun_is_safe(argv: list[str]) -> tuple[bool, str | None]:
    joined = " ".join(argv).lower()
    match = re.search(
        r"(?:^|[^a-z0-9_])(flash|ota|deploy|push|publish|release|provision(?:ing)?|erase|esptool|dfu)(?:[^a-z0-9_]|$)",
        joined,
    )
    if match:
        return False, f"dangerous_action_hint:{match.group(1)}"
    return True, None


def _run_validation_profiles(root: Path, preflight: dict[str, object]) -> dict[str, object] | None:
    profiles = preflight.get("_resolved_validation_profiles") if isinstance(preflight, dict) else None
    if not isinstance(profiles, list) or not profiles:
        return None
    global_rerun = preflight.get("_resolved_validation_rerun_policy") if isinstance(preflight, dict) else None
    if not isinstance(global_rerun, dict):
        global_rerun = {"max_commands": 1, "on_timeout": False}
    max_reruns = int(global_rerun.get("max_commands") or 0)
    global_on_timeout = bool(global_rerun.get("on_timeout", False))
    reruns_used = 0
    report: dict[str, object] = {"status": "PASS", "rc": 0, "profiles": [], "diagnostic_reruns_used": 0}
    rows: list[dict[str, object]] = report["profiles"]  # type: ignore[assignment]
    for profile in profiles:
        if not isinstance(profile, dict):
            print("ERROR: invalid resolved validation profile", file=sys.stderr)
            rows.append({"name": "<invalid>", "status": "FAIL", "rc": 2, "timed_out": False})
            report.update({"status": "FAIL", "rc": 2})
            return report
        name = str(profile.get("name") or "unnamed")
        argv = profile.get("argv")
        cwd_raw = str(profile.get("cwd") or ".")
        timeout = int(profile.get("timeout_seconds") or 900)
        if not isinstance(argv, list) or not argv or any(not isinstance(x, str) or not x for x in argv):
            print(f"ERROR: validation profile {name} has invalid argv", file=sys.stderr)
            rows.append({"name": name, "status": "FAIL", "rc": 2, "timed_out": False, "error": "invalid_argv"})
            report.update({"status": "FAIL", "rc": 2})
            return report
        try:
            cwd = _resolve_command_cwd(root, cwd_raw, label=f"validation_profile_{name}")
        except ValueError as exc:
            print(f"ERROR: validation profile {name} has unsafe cwd: {exc}", file=sys.stderr)
            rows.append({"name": name, "status": "FAIL", "rc": 2, "timed_out": False, "error": "unsafe_cwd"})
            report.update({"status": "FAIL", "rc": 2})
            return report
        print(f"VALIDATION PROFILE: {name} | timeout={timeout}s", flush=True)
        profile_log, profile_log_rel = _command_log_path(root, "validation")
        profile_index = len(_ACTIVE_COMMAND_EVIDENCE) + 1
        profile_utc = _command_utc_now()
        profile_started = time.monotonic()
        _live_command_event(index=profile_index, stage="VALIDATION", name=name,
                            argv=list(argv), status="QUEUE")
        _live_command_event(index=profile_index, stage="VALIDATION", name=name,
                            argv=list(argv), status="RUNNING", log_path=profile_log_rel,
                            started_at=profile_utc)
        try:
            if _ACTIVE_SCRIPT_ORIGIN_GUARD is not None:
                _ACTIVE_SCRIPT_ORIGIN_GUARD.check(argv, cwd)
            outcome = _run_managed_command_logged(argv, cwd=cwd, timeout=max(1, timeout), log_path=profile_log)
        except KeyboardInterrupt:
            raise
        except Exception as exc:
            print(f"ERROR: validation profile {name} could not start: {type(exc).__name__}: {exc}", file=sys.stderr)
            _write_command_failure_console(profile_log, f"{type(exc).__name__}: {exc}")
            rows.append({"name": name, "status": "FAIL", "rc": 2, "timed_out": False, "error": f"{type(exc).__name__}: {exc}", "error_kind": getattr(exc, "kind", None), "log_path": profile_log_rel})
            _append_command_evidence(stage="VALIDATION", name=name, argv=list(argv), cwd=cwd_raw,
                                     status="FAIL", rc=2, log_path=profile_log_rel, error=str(exc),
                                     started_at=profile_utc, elapsed_seconds=time.monotonic() - profile_started)
            _live_command_event(index=profile_index, stage="VALIDATION", name=name,
                                argv=list(argv), status="FAIL", rc=2,
                                started_at=profile_utc, log_path=profile_log_rel,
                                elapsed_seconds=time.monotonic() - profile_started)
            report.update({"status": "FAIL", "rc": 2})
            return report
        rc = outcome.effective_rc
        elapsed = round(time.monotonic() - profile_started, 3)
        print(f"PATCH TIMING: validation_profile[{name}]={elapsed:.3f}s | rc={rc}", flush=True)
        row: dict[str, object] = {
            "name": name,
            "status": "PASS" if rc == 0 else "FAIL",
            "rc": rc,
            "elapsed_seconds": elapsed,
            "timed_out": bool(outcome.timed_out),
            "lingering_descendants": bool(outcome.lingering_descendants),
            "log_path": profile_log_rel,
        }
        _append_command_evidence(stage="VALIDATION", name=name, argv=list(argv), cwd=cwd_raw,
                                 status="PASS" if rc == 0 else "FAIL", rc=rc,
                                 log_path=profile_log_rel, timed_out=bool(outcome.timed_out),
                                 started_at=profile_utc, elapsed_seconds=elapsed)
        _live_command_event(index=profile_index, stage="VALIDATION", name=name,
                            argv=list(argv), status="PASS" if rc == 0 else "FAIL", rc=rc,
                            log_path=profile_log_rel, started_at=profile_utc,
                            elapsed_seconds=elapsed, timed_out=bool(outcome.timed_out))
        rows.append(row)
        if rc != 0:
            rerun_cfg = profile.get("diagnostic_rerun")
            if isinstance(rerun_cfg, dict) and bool(rerun_cfg.get("enabled", True)):
                rerun_row: dict[str, object] = {"status": "SKIPPED"}
                row["diagnostic_rerun"] = rerun_row
                if not bool(rerun_cfg.get("safe", False)):
                    rerun_row["reason"] = "safe_true_required"
                elif reruns_used >= max_reruns:
                    rerun_row["reason"] = "global_max_commands_reached"
                elif outcome.timed_out and not (bool(rerun_cfg.get("on_timeout", False)) or global_on_timeout):
                    rerun_row["reason"] = "primary_timeout_rerun_disabled"
                else:
                    rerun_argv = [*argv, *list(rerun_cfg.get("append_args") or [])]
                    safe, reason = _diagnostic_rerun_is_safe(rerun_argv)
                    if not safe:
                        rerun_row["reason"] = reason or "dangerous_action"
                    else:
                        reruns_used += 1
                        report["diagnostic_reruns_used"] = reruns_used
                        rerun_name = str(rerun_cfg.get("name") or f"{name} diagnostic rerun")
                        rerun_timeout = int(rerun_cfg.get("timeout_seconds") or min(timeout, 600))
                        print(f"DIAGNOSTIC RERUN: {rerun_name}", flush=True)
                        rerun_log, rerun_log_rel = _command_log_path(root, "diagnostic_rerun")
                        rerun_index = len(_ACTIVE_COMMAND_EVIDENCE) + 1
                        rerun_utc = _command_utc_now()
                        rerun_started = time.monotonic()
                        _live_command_event(index=rerun_index, stage="DIAGNOSTIC RERUN",
                                            name=rerun_name, argv=rerun_argv, status="QUEUE")
                        _live_command_event(index=rerun_index, stage="DIAGNOSTIC RERUN",
                                            name=rerun_name, argv=rerun_argv, status="RUNNING",
                                            started_at=rerun_utc, log_path=rerun_log_rel)
                        try:
                            if _ACTIVE_SCRIPT_ORIGIN_GUARD is not None:
                                _ACTIVE_SCRIPT_ORIGIN_GUARD.check(rerun_argv, cwd)
                            rerun_outcome = _run_managed_command_logged(rerun_argv, cwd=cwd,
                                                                       timeout=max(1, rerun_timeout), log_path=rerun_log)
                            _append_command_evidence(stage="DIAGNOSTIC RERUN", name=rerun_name,
                                                     argv=rerun_argv, cwd=cwd_raw,
                                                     status="PASS" if rerun_outcome.effective_rc == 0 else "FAIL",
                                                     rc=rerun_outcome.effective_rc,
                                                     log_path=rerun_log_rel,
                                                     timed_out=bool(rerun_outcome.timed_out),
                                                     started_at=rerun_utc, elapsed_seconds=time.monotonic() - rerun_started)
                            _live_command_event(index=rerun_index, stage="DIAGNOSTIC RERUN",
                                                name=rerun_name, argv=rerun_argv,
                                                status="PASS" if rerun_outcome.effective_rc == 0 else "FAIL",
                                                rc=rerun_outcome.effective_rc,
                                                started_at=rerun_utc, log_path=rerun_log_rel,
                                                elapsed_seconds=time.monotonic() - rerun_started,
                                                timed_out=bool(rerun_outcome.timed_out))
                            rerun_row.update({
                                "status": "PASS" if rerun_outcome.effective_rc == 0 else "FAIL",
                                "rc": rerun_outcome.effective_rc,
                                "timed_out": bool(rerun_outcome.timed_out),
                                "lingering_descendants": bool(rerun_outcome.lingering_descendants),
                                "name": rerun_name,
                            })
                        except Exception as exc:
                            _write_command_failure_console(rerun_log, f"{type(exc).__name__}: {exc}")
                            _append_command_evidence(stage="DIAGNOSTIC RERUN", name=rerun_name,
                                                     argv=rerun_argv, cwd=cwd_raw, status="FAIL",
                                                     rc=2, log_path=rerun_log_rel, error=str(exc),
                                                     started_at=rerun_utc, elapsed_seconds=time.monotonic() - rerun_started)
                            _live_command_event(index=rerun_index, stage="DIAGNOSTIC RERUN",
                                                name=rerun_name, argv=rerun_argv, status="FAIL",
                                                rc=2, started_at=rerun_utc, log_path=rerun_log_rel,
                                                elapsed_seconds=time.monotonic() - rerun_started)
                            rerun_row.update({"status": "FAIL", "rc": 2, "error": type(exc).__name__,
                                              "name": rerun_name, "log_path": rerun_log_rel})
                        # Historical contract: diagnostic rerun is evidence only.
                        # It never changes the primary validation failure result.
                        print(f"DIAGNOSTIC RERUN COMPLETE: {rerun_name} | primary validation remains FAIL", flush=True)
        if outcome.lingering_descendants:
            print(f"ERROR: validation profile {name} left descendant processes; descendants were terminated", file=sys.stderr)
            report.update({"status": "FAIL", "rc": rc})
            return report
        if outcome.timed_out:
            print(f"ERROR: validation profile {name} timeout after {timeout}s", file=sys.stderr)
            report.update({"status": "FAIL", "rc": rc})
            return report
        if rc:
            print(f"ERROR: validation profile {name} failed rc={rc}", file=sys.stderr)
            report.update({"status": "FAIL", "rc": rc})
            return report
        print(f"VALIDATION PROFILE: {name} PASS")
    return report

def _mutation_lock_key(root: Path) -> str:
    return hashlib.sha256(str(root.resolve()).encode("utf-8", errors="surrogateescape")).hexdigest()[:32]


def _safe_lock_directory(path: Path) -> Path:
    if path.exists() or path.is_symlink():
        st = path.lstat()
        attrs = getattr(st, "st_file_attributes", 0)
        reparse = bool(attrs & getattr(stat, "FILE_ATTRIBUTE_REPARSE_POINT", 0x400))
        if stat.S_ISLNK(st.st_mode) or reparse or not stat.S_ISDIR(st.st_mode):
            raise RuntimeError(f"unsafe mutation lock directory: {path}")
    else:
        try:
            path.mkdir(mode=0o700, exist_ok=False)
        except FileExistsError:
            return _safe_lock_directory(path)
    return path


def _mutation_lock_path(root: Path) -> Path:
    top = _safe_lock_directory(Path(tempfile.gettempdir()) / "python_patch_tool_locks")
    base = _safe_lock_directory(top / _mutation_lock_key(root))
    return base / "mutation.lock"


def _open_mutation_lock_file(path: Path):
    if path.exists() or path.is_symlink():
        st = path.lstat()
        attrs = getattr(st, "st_file_attributes", 0)
        reparse = bool(attrs & getattr(stat, "FILE_ATTRIBUTE_REPARSE_POINT", 0x400))
        if stat.S_ISLNK(st.st_mode) or reparse or not stat.S_ISREG(st.st_mode):
            raise RuntimeError(f"unsafe mutation lock file: {path}")
    flags = os.O_RDWR | os.O_CREAT | getattr(os, "O_BINARY", 0) | getattr(os, "O_CLOEXEC", 0) | getattr(os, "O_NOFOLLOW", 0)
    fd = os.open(path, flags, 0o600)
    try:
        st = os.fstat(fd)
        attrs = getattr(st, "st_file_attributes", 0)
        reparse = bool(attrs & getattr(stat, "FILE_ATTRIBUTE_REPARSE_POINT", 0x400))
        if not stat.S_ISREG(st.st_mode) or reparse:
            raise RuntimeError(f"mutation lock descriptor is not a regular file: {path}")
        return os.fdopen(fd, "r+b")
    except Exception:
        os.close(fd)
        raise


def _inherited_mutation_lock_is_valid(root: Path, path: Path) -> bool:
    token = os.environ.get("PTV_PARENT_MUTATION_LOCK_TOKEN", "").strip()
    key = os.environ.get("PTV_PARENT_MUTATION_LOCK_KEY", "").strip()
    if not token or key != _mutation_lock_key(root):
        return False
    try:
        with _open_mutation_lock_file(path) as fh:
            fh.seek(0)
            current = fh.read(256).decode("ascii", errors="ignore").strip()
        return current == token
    except OSError:
        return False


class _InheritedPrivateMutationLease:
    """Close only; the dispatcher may still own the same flock."""
    def __init__(self, fd: int):
        self.fd = fd

    def close(self):
        os.close(self.fd)


# TASKDECK_PRIVATE_MUTATION_FD_V1
def _adopt_private_mutation_lease(root: Path, path: Path):
    if os.name == "nt":
        raise RuntimeError("private runtime requires POSIX inherited mutation lease")
    try:
        fd = int(os.environ.get("PTV_PRIVATE_MUTATION_LOCK_FD", ""), 10)
        if fd < 3:
            raise ValueError("invalid descriptor")
        st = os.fstat(fd)
        expected = path.lstat()
        if (not stat.S_ISREG(st.st_mode) or not stat.S_ISREG(expected.st_mode)
                or (st.st_dev, st.st_ino) != (expected.st_dev, expected.st_ino)
                or not _inherited_mutation_lock_is_valid(root, path)):
            raise ValueError("invalid private lease identity")
        import fcntl
        # Inherited flock is associated with the open file description.
        # Nonblocking acquisition also refuses an unrelated locked FD.
        fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
        os.set_inheritable(fd, False)
        return _InheritedPrivateMutationLease(fd)
    except (ValueError, OSError) as exc:
        raise RuntimeError("private mutation lease unavailable; no payload execution") from exc


def _acquire_project_mutation_lock(root: Path):
    path = _mutation_lock_path(root)
    if exact_agent_runtime_queue(root) is not None:
        return _adopt_private_mutation_lease(root, path)
    # In batch-transaction mode the dispatcher owns this exact lock across the
    # whole snapshot -> PATCH sequence -> rollback/commit window. Children may
    # inherit only a matching random token written by that lock owner.
    if _inherited_mutation_lock_is_valid(root, path):
        return None
    fh = _open_mutation_lock_file(path)
    try:
        fh.seek(0, os.SEEK_END)
        if fh.tell() == 0:
            fh.write(b"0")
            fh.flush()
        fh.seek(0)
        started = time.monotonic()
        if os.name == "nt":
            import msvcrt
            msvcrt.locking(fh.fileno(), msvcrt.LK_LOCK, 1)
        else:
            import fcntl
            fcntl.flock(fh.fileno(), fcntl.LOCK_EX)
        waited = time.monotonic() - started
        if waited >= 0.25:
            print(f"PATCH MUTATION LOCK: acquired after waiting {waited:.1f}s for another PATCH process")
        return fh
    except Exception:
        fh.close()
        raise


def _release_project_mutation_lock(fh) -> None:
    if fh is None:
        return
    if isinstance(fh, _InheritedPrivateMutationLease):
        fh.close()
        return
    try:
        fh.seek(0)
        if os.name == "nt":
            import msvcrt
            msvcrt.locking(fh.fileno(), msvcrt.LK_UNLCK, 1)
        else:
            import fcntl
            fcntl.flock(fh.fileno(), fcntl.LOCK_UN)
    finally:
        fh.close()


def _snapshot_patch_input(source: Path) -> tuple[tempfile.TemporaryDirectory[str], Path, str]:
    """Capture the exact PATCH bytes that will be preflighted/executed.

    The queue file is user-controlled and other terminals are intentionally
    allowed to run concurrently.  Execution therefore never trusts that the
    pathname still contains the same bytes later in the run.
    """
    temp_dir = tempfile.TemporaryDirectory(prefix="ptv-input-")
    snapshot = Path(temp_dir.name) / source.name
    flags = os.O_RDONLY | getattr(os, "O_BINARY", 0) | getattr(os, "O_NOFOLLOW", 0)
    fd = None
    try:
        fd = os.open(source, flags)
        before = os.fstat(fd)
        if not stat.S_ISREG(before.st_mode):
            raise ValueError("PATCH input must be a regular non-symlink file")
        digest = hashlib.sha256()
        copied = 0
        with os.fdopen(os.dup(fd), "rb") as src, snapshot.open("wb") as dst:
            for chunk in iter(lambda: src.read(1024 * 1024), b""):
                dst.write(chunk)
                digest.update(chunk)
                copied += len(chunk)
            dst.flush()
            try: os.fsync(dst.fileno())
            except OSError: pass
        after = os.fstat(fd)
        identity_before = (before.st_dev, before.st_ino, before.st_size, before.st_mtime_ns)
        identity_after = (after.st_dev, after.st_ino, after.st_size, after.st_mtime_ns)
        if identity_before != identity_after or copied != before.st_size:
            raise ValueError("PATCH input changed while creating execution snapshot")
        return temp_dir, snapshot, digest.hexdigest()
    except Exception:
        temp_dir.cleanup()
        raise
    finally:
        if fd is not None:
            try: os.close(fd)
            except OSError: pass


def _sync_private_archive_directory(path: Path) -> None:
    fd = os.open(path, os.O_RDONLY | getattr(os, "O_DIRECTORY", 0))
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


def _queue_dirs(root: Path) -> tuple[Path, Path]:
    resolved_root = root.resolve(strict=True)
    private = exact_agent_runtime_queue(root)
    queue = private if private is not None else root / "patchs"
    if queue.is_symlink():
        raise ValueError("unsafe queue: project patchs/ must not be a symlink")
    if not queue.is_dir():
        raise ValueError("unsafe queue: project patchs/ is missing or not a directory")
    try:
        if private is None and queue.resolve(strict=True).parent != resolved_root:
            raise ValueError("unsafe queue: patchs/ escapes project root")
    except OSError as exc:
        raise ValueError("unsafe queue: patchs/ cannot be resolved") from exc
    history = queue / "patched"
    if history.exists() or history.is_symlink():
        if history.is_symlink() or not history.is_dir():
            raise ValueError("unsafe archive destination: patchs/patched/ must be a real directory")
    else:
        history.mkdir(mode=0o700 if private is not None else 0o777, parents=False, exist_ok=False)
        if private is not None:
            _sync_private_archive_directory(queue)
    if private is not None and os.name != "nt":
        info = history.lstat()
        if info.st_mode & 0o077 or info.st_uid != os.geteuid():
            raise ValueError("unsafe private archive directory")
    if history.resolve(strict=True).parent != queue.resolve(strict=True):
        raise ValueError("unsafe archive destination: patchs/patched/ escapes project queue")
    return queue, history


def _publish_executed_patch(snapshot: Path, dst: Path, expected_sha: str) -> None:
    """Publish exact executed bytes without overwriting a concurrent archive."""
    if dst.exists() or dst.is_symlink():
        if dst.is_symlink() or not dst.is_file():
            raise ValueError(f"unsafe archive destination: {dst}")
        if _sha256(dst) != expected_sha:
            raise ValueError(f"archive destination already exists with different content: {dst.name}")
        return
    fd, tmp_name = tempfile.mkstemp(prefix=".ptv-archive-", suffix=".tmp", dir=dst.parent)
    tmp = Path(tmp_name)
    try:
        with os.fdopen(fd, "wb") as out, snapshot.open("rb") as src:
            shutil.copyfileobj(src, out, length=1024 * 1024)
            out.flush()
            try: os.fsync(out.fileno())
            except OSError: pass
        if _sha256(tmp) != expected_sha:
            raise ValueError("executed PATCH snapshot failed archive hash verification")
        try:
            os.link(tmp, dst, follow_symlinks=False)
        except FileExistsError:
            if dst.is_symlink() or not dst.is_file() or _sha256(dst) != expected_sha:
                raise ValueError(f"archive destination raced with different content: {dst.name}")
        except OSError:
            # Hard links are unavailable on some removable/network filesystems.
            # Fall back to an exclusive copy while preserving no-overwrite
            # semantics, then verify the published bytes before success.
            out_fd = None
            try:
                out_fd = os.open(dst, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
                with os.fdopen(out_fd, "wb") as out, tmp.open("rb") as src:
                    out_fd = None
                    for chunk in iter(lambda: src.read(1024 * 1024), b""):
                        out.write(chunk)
                    out.flush()
                    try: os.fsync(out.fileno())
                    except OSError: pass
            except FileExistsError:
                if dst.is_symlink() or not dst.is_file() or _sha256(dst) != expected_sha:
                    raise ValueError(f"archive destination raced with different content: {dst.name}")
            finally:
                if out_fd is not None:
                    try: os.close(out_fd)
                    except OSError: pass
            if dst.is_symlink() or not dst.is_file() or _sha256(dst) != expected_sha:
                try: dst.unlink()
                except OSError: pass
                raise ValueError("archive fallback copy failed hash verification")
        finally:
            try: tmp.unlink()
            except FileNotFoundError: pass
    finally:
        try: tmp.unlink()
        except FileNotFoundError: pass


def _remove_queue_input_if_executed(source: Path, expected_sha: str) -> str:
    """Remove the queue pathname only when it still names executed bytes.

    A concurrent/user replacement is restored and deliberately left queued.
    This avoids archiving or deleting a package that was never executed.
    """
    if not source.exists() and not source.is_symlink():
        return "already_absent"
    token = f".ptv-archive-guard-{os.getpid()}-{time.time_ns()}-{source.name}"
    guard = source.parent / token
    try:
        os.replace(source, guard)
    except FileNotFoundError:
        return "already_absent"
    try:
        if guard.is_symlink() or not guard.is_file():
            current_sha = None
        else:
            current_sha = _sha256(guard)
        if current_sha == expected_sha:
            guard.unlink()
            return "removed_executed_input"

        # The queue name was replaced while the PATCH was running. Restore the
        # replacement rather than deleting data that was never executed.
        if not source.exists() and not source.is_symlink():
            os.replace(guard, source)
            return "replacement_restored"

        # Another process recreated the queue name before restoration. Preserve
        # the displaced file under a visible non-runnable guard name.
        preserved = source.parent / f"PTV_UNEXPECTED_QUEUE_REPLACEMENT_{time.time_ns()}_{source.name}"
        os.replace(guard, preserved)
        return f"replacement_preserved:{preserved.name}"
    finally:
        if guard.exists() or guard.is_symlink():
            # Best effort: never silently delete an unexpected replacement.
            try:
                if not source.exists() and not source.is_symlink():
                    os.replace(guard, source)
            except OSError:
                pass


def _archive_success(root: Path, source: Path, executed_snapshot: Path, expected_sha: str) -> tuple[Path, str]:
    queue, out_dir = _queue_dirs(root)
    if source.parent.resolve(strict=True) != queue.resolve(strict=True):
        raise ValueError("PATCH input must be a direct file under project patchs/")
    if exact_agent_runtime_queue(root) is not None and source.name != os.environ.get("TASKDECK_PATCH_AGENT_EXACT_NAME"):
        raise ValueError("private runtime archive requires the exact approved package")
    dst = out_dir / source.name
    _publish_executed_patch(executed_snapshot, dst, expected_sha)
    private = exact_agent_runtime_queue(root)
    if private is not None:
        # The generic archive helper tolerates fsync failures for legacy
        # removable filesystems. A private PASS requires durable bytes.
        fd = os.open(dst, os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0))
        try:
            info = os.fstat(fd)
            if not stat.S_ISREG(info.st_mode) or (os.name != "nt" and
                    (info.st_mode & 0o077 or info.st_uid != os.geteuid())):
                raise ValueError("unsafe private archive file")
            os.fsync(fd)
        finally:
            os.close(fd)
        _sync_private_archive_directory(out_dir)
    lifecycle = _remove_queue_input_if_executed(source, expected_sha)
    if private is not None:
        _sync_private_archive_directory(queue)
        if lifecycle not in {"removed_executed_input", "already_absent"}:
            raise ValueError("private archive input replacement requires explicit review")
    return dst, lifecycle


def _execute_python(script: Path, root: Path, timeout: int) -> ManagedProcessResult:
    env = _external_command_env()
    lib = str(Path(__file__).resolve().parent)
    env["PYTHONPATH"] = lib + (os.pathsep + env["PYTHONPATH"] if env.get("PYTHONPATH") else "")
    return _run_managed_process([sys.executable, str(script)], cwd=root, env=env, timeout=max(1, timeout))


def _utc_now() -> str:
    return datetime.now(timezone.utc).isoformat()


def _snapshot_declared_paths(root: Path, paths: list[str]) -> dict[str, dict[str, object]]:
    snap: dict[str, dict[str, object]] = {}
    for rel in sorted(set(paths)):
        path = root.joinpath(*PurePosixPath(rel).parts)
        try:
            if path.is_symlink():
                snap[rel] = {"kind": "symlink"}
            elif path.is_file():
                st = path.stat()
                snap[rel] = {"kind": "file", "size": st.st_size, "sha256": _sha256(path)}
            elif path.exists():
                snap[rel] = {"kind": "other"}
            else:
                snap[rel] = {"kind": "missing"}
        except OSError as exc:
            snap[rel] = {"kind": "unreadable", "error": type(exc).__name__}
    return snap


def _uce_exact_target_state(root: Path, rel: str) -> dict[str, object]:
    """Bounded native target evidence; never follow a symlink parent."""
    path = resolve_project_path(root, rel, allow_missing=True)
    for part in (path, *path.parents):
        if part == root:
            break
        if path_is_link_or_reparse(part):
            raise ValueError("unsafe UCE evidence path")
    if not path.exists():
        return {"kind": "missing"}
    before = path.lstat()
    if not stat.S_ISREG(before.st_mode) or before.st_size > 8 * 1024 * 1024:
        raise ValueError("unsupported UCE evidence file")
    flags = os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0) | getattr(os, "O_BINARY", 0)
    fd = os.open(path, flags)
    with os.fdopen(fd, "rb") as stream:
        opened = os.fstat(stream.fileno())
        data = stream.read(8 * 1024 * 1024 + 1)
        after = os.fstat(stream.fileno())
    named = path.lstat()
    def stamp(st):
        return (st.st_dev, st.st_ino, st.st_mode, st.st_size, st.st_mtime_ns, st.st_ctime_ns)
    if len(data) != before.st_size or not (stamp(before) == stamp(opened) == stamp(after) == stamp(named)):
        raise ValueError("UCE evidence target changed while reading")
    return {"kind": "file", "size": len(data), "sha256": hashlib.sha256(data).hexdigest()}


def _uce_post_state(root: Path, manifest: dict, ops_data: object,
                    before_targets: dict, target_paths: list[str], package_sha: str) -> dict | None:
    """Evidence only for complete pure UCE OPS, not a whole-worktree mutation claim.

    Called under the existing native mutation fence after all successful stages.
    The package content defines expected bytes; native final reads prove them.
    A missing/mismatched proof is not permission to mint a new reference.
    """
    try:
        if (not isinstance(ops_data, dict) or ops_data.get("protocol") != "uce-1"
                or (manifest.get("patch") or {}).get("version") != "uce-1"
                or not re.fullmatch(r"[0-9a-f]{64}", package_sha or "")):
            return None
        ops = ops_data.get("ops")
        if not isinstance(ops, list) or not 1 <= len(ops) <= 64:
            return None
        if len(target_paths) != len(ops) or len(set(target_paths)) != len(ops):
            return None
        rows = []
        seen = set()
        for op in ops:
            rel = op["file"]
            kind = op["kind"]
            if (not isinstance(rel, str) or not rel or len(rel.encode("utf-8")) > 512
                    or rel in seen or rel not in target_paths or kind not in ("uce_write", "uce_remove")):
                return None
            seen.add(rel)
            before = before_targets.get(rel)
            if not isinstance(before, dict):
                return None
            old = op.get("sha256")
            create = op.get("create", False)
            if not isinstance(create, bool):
                return None
            if kind == "uce_write" and create:
                if before != {"kind": "missing"} or old not in ("", hashlib.sha256(b"").hexdigest()):
                    return None
                action = "create"
            else:
                if (before.get("kind") != "file" or before.get("sha256") != old
                        or not isinstance(old, str) or not re.fullmatch(r"[0-9a-f]{64}", old)
                        or not isinstance(before.get("size"), int) or not 0 <= before["size"] <= 8 * 1024 * 1024):
                    return None
                action = "delete" if kind == "uce_remove" else "modify"
            after = _uce_exact_target_state(root, rel)
            if action == "delete":
                if create or after != {"kind": "missing"}:
                    return None
            else:
                content = op.get("content")
                if not isinstance(content, str):
                    return None
                data = content.encode("utf-8")
                expected = hashlib.sha256(data).hexdigest()
                if (op.get("new_sha256") != expected or
                        after != {"kind": "file", "size": len(data), "sha256": expected}):
                    return None
            rows.append({"path": rel, "action": action, "before": before, "after": after})
        return {"version": 1, "package_sha256": package_sha, "scope": "declared_uce_targets",
                "files": sorted(rows, key=lambda row: row["path"])}
    except (OSError, ValueError, TypeError, KeyError, PatchSchemaError):
        return None


def _snapshot_changes(before: dict[str, dict[str, object]], after: dict[str, dict[str, object]]) -> list[str]:
    return sorted(path for path in set(before) | set(after) if before.get(path) != after.get(path))


def _write_patch_result(result: dict[str, object]) -> None:
    raw = os.environ.get("PTV_PATCH_RESULT_FILE", "").strip()
    if not raw:
        return
    path = Path(raw)
    if os.environ.get("TASKDECK_PATCH_AGENT_RUNTIME_QUEUE"):
        # TASKDECK_PRIVATE_RESULT_V1: immutable owner-private execution evidence.
        private = exact_agent_runtime_queue(Path.cwd().resolve())
        nonce = os.environ.get("PTV_PRIVATE_RESULT_NONCE", "")
        # TASKDECK_PRIVATE_HISTORY_V1: read-only validation has a separate
        # immutable result path, never the execution result slot.
        preflight = os.environ.get("PTV_PRIVATE_PREFLIGHT_RESULT", "")
        valid_preflight = False
        if private is not None and preflight == str(path):
            try:
                parts = path.resolve().relative_to(private).parts
                valid_preflight = (len(parts) == 6 and parts[:3] == ("artifacts", "patch_tool", "runs")
                                   and parts[4] == "preflight" and parts[-1].endswith(".result.json"))
            except (OSError, ValueError):
                pass
        if (private is None or (path != private / "runner-result.json" and not valid_preflight)
                or not re.fullmatch(r"[0-9a-f]{48}", nonce)):
            raise RuntimeError("private runner result binding unavailable")
        result = dict(result, private_result_nonce=nonce)
        data = (json.dumps(result, ensure_ascii=False, indent=2) + "\n").encode("utf-8")
        if len(data) > 4 * 1024 * 1024:
            raise RuntimeError("private runner result exceeds evidence limit")
        fd, temp_name = tempfile.mkstemp(prefix=".ptv-result-", suffix=".json", dir=private)
        try:
            with os.fdopen(fd, "wb") as stream:
                stream.write(data)
                stream.flush()
                os.fsync(stream.fileno())
            os.link(temp_name, path, follow_symlinks=False)
            _sync_private_archive_directory(path.parent)
        finally:
            Path(temp_name).unlink(missing_ok=True)
        return
    try:
        path.parent.mkdir(parents=True, exist_ok=True)
        fd, temp_name = tempfile.mkstemp(prefix=".ptv-result-", suffix=".json", dir=path.parent)
        os.close(fd)
        temp = Path(temp_name)
        temp.write_text(json.dumps(result, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
        os.replace(temp, path)
    except Exception as exc:
        print(f"[PTV v{VERSION} WARNING] could not write structured PATCH result: {type(exc).__name__}", file=sys.stderr)


def _failure_kind_from_patch_failure(exc: PatchFailure) -> str:
    text = str(exc).lower()
    if any(token in text for token in ("not found", "ambiguous", "expected block", "match failed", "anchor")):
        return "anchor_mismatch"
    if "does not exist" in text or "target" in text:
        return "source_drift"
    return "patch_operation_failed"


def _partial_state(
    root: Path,
    *,
    before_fp: str | None,
    before_dirty: dict[str, str],
    before_targets: dict[str, dict[str, object]],
    target_paths: list[str],
) -> dict[str, object]:
    after_dirty = _dirty_paths(root)
    after_fp = _fingerprint_dirty_paths(root, after_dirty)
    after_targets = _snapshot_declared_paths(root, target_paths)
    target_changes = _snapshot_changes(before_targets, after_targets)
    changed = sorted(set(_touched_paths(before_dirty, after_dirty)) | set(target_changes))
    git_changed = (before_fp != after_fp) if before_fp is not None and after_fp is not None else None
    # A clean Git worktree fingerprint is not proof that the project is
    # unchanged when the PATCH declared no targets: Git intentionally omits
    # ignored files, so an unbounded/legacy Python payload could have changed
    # ignored source while leaving the fingerprint identical.  Treat that case
    # as unknown and force fail-safe continuation logic.
    if target_paths:
        if git_changed is not None:
            detected: bool | None = bool(git_changed or target_changes)
        else:
            detected = bool(target_changes)
    elif git_changed is True:
        detected = True
    else:
        detected = None
    if before_fp is not None and target_paths:
        evidence = "git_worktree+declared_targets"
    elif target_paths:
        evidence = "declared_targets"
    elif git_changed is True:
        evidence = "git_worktree_without_declared_targets"
    elif before_fp is not None:
        evidence = "git_clean_but_ignored_paths_unbounded_without_declared_targets"
    else:
        evidence = "insufficient_non_git_target_declaration"
    return {
        "detected": detected,
        "changed_paths": changed,
        "evidence": evidence,
    }




def _open_rollback_parent_fd(root: Path, rel: str) -> tuple[int | None, Path, str]:
    """Open the declared target parent without following symlink components.

    On POSIX the returned directory fd pins the exact directory inode, so a
    concurrent rename/symlink swap cannot redirect snapshot/restore outside the
    project. Windows falls back to the preflight-validated path checks.
    """
    pure = PurePosixPath(rel)
    parent_path = root.joinpath(*pure.parts[:-1]) if len(pure.parts) > 1 else root
    leaf = pure.name
    if os.name == "nt" or not hasattr(os, "O_DIRECTORY"):
        return None, parent_path, leaf
    flags = os.O_RDONLY | os.O_DIRECTORY | getattr(os, "O_CLOEXEC", 0) | getattr(os, "O_NOFOLLOW", 0)
    fd = os.open(root, flags)
    try:
        for part in pure.parts[:-1]:
            next_fd = os.open(part, flags, dir_fd=fd)
            os.close(fd)
            fd = next_fd
        return fd, parent_path, leaf
    except Exception:
        try: os.close(fd)
        except OSError: pass
        raise


def _prepare_rollback_snapshot(root: Path, rollback: dict[str, object]) -> tuple[tempfile.TemporaryDirectory[str], dict[str, object]]:
    targets = rollback.get("targets")
    if not isinstance(targets, list) or not targets:
        raise PatchSchemaError("rollback snapshot requires targets", kind="rollback_contract_invalid")
    limit = int(rollback.get("max_total_bytes", 268435456))
    baselines = rollback.get("baselines")
    if not isinstance(baselines, dict):
        raise PatchSchemaError("rollback snapshot requires exact baselines", kind="rollback_contract_invalid")
    temp_dir = tempfile.TemporaryDirectory(prefix="ptv-rollback-")
    base = Path(temp_dir.name)
    entries: list[dict[str, object]] = []
    total = 0
    try:
        for index, rel in enumerate(targets):
            if not isinstance(rel, str):
                raise PatchSchemaError("rollback target must be a string", kind="rollback_contract_invalid")
            baseline = baselines.get(rel)
            if not isinstance(baseline, dict) or "exists" not in baseline:
                raise PatchSchemaError(f"rollback baseline missing at snapshot: {rel}", kind="rollback_contract_invalid", path=rel)
            parent_fd = None
            try:
                parent_fd, parent_path, leaf = _open_rollback_parent_fd(root, rel)
            except (OSError, ValueError) as exc:
                raise PatchSchemaError(
                    f"rollback target parent changed/unsafe before snapshot: {rel}",
                    kind="rollback_snapshot_race", path=rel,
                ) from exc
            try:
                if parent_fd is not None:
                    try:
                        lst = os.stat(leaf, dir_fd=parent_fd, follow_symlinks=False)
                    except FileNotFoundError:
                        if baseline.get("exists") is not False:
                            raise PatchSchemaError(f"rollback baseline changed after preflight: {rel} is now missing", kind="rollback_snapshot_race", path=rel)
                        entries.append({"path": rel, "kind": "missing"})
                        continue
                    if baseline.get("exists") is False:
                        raise PatchSchemaError(f"rollback baseline changed after preflight: {rel} now exists", kind="rollback_snapshot_race", path=rel)
                    if stat.S_ISLNK(lst.st_mode) or not stat.S_ISREG(lst.st_mode):
                        raise PatchSchemaError(f"rollback target baseline must be regular file or missing: {rel}", kind="rollback_snapshot_invalid", path=rel)
                    flags = os.O_RDONLY | getattr(os, "O_BINARY", 0) | getattr(os, "O_NOFOLLOW", 0)
                    fd = os.open(leaf, flags, dir_fd=parent_fd)
                else:
                    path = parent_path / leaf
                    try:
                        lst = path.lstat()
                    except FileNotFoundError:
                        if baseline.get("exists") is not False:
                            raise PatchSchemaError(f"rollback baseline changed after preflight: {rel} is now missing", kind="rollback_snapshot_race", path=rel)
                        entries.append({"path": rel, "kind": "missing"})
                        continue
                    if baseline.get("exists") is False:
                        raise PatchSchemaError(f"rollback baseline changed after preflight: {rel} now exists", kind="rollback_snapshot_race", path=rel)
                    if path_is_link_or_reparse(path) or not stat.S_ISREG(lst.st_mode):
                        raise PatchSchemaError(f"rollback target baseline must be regular non-reparse file or missing: {rel}", kind="rollback_snapshot_invalid", path=rel)
                    fd = os.open(path, os.O_RDONLY | getattr(os, "O_BINARY", 0) | getattr(os, "O_NOFOLLOW", 0))

                backup = base / f"{index:05d}.bin"
                digest = hashlib.sha256()
                copied = 0
                try:
                    before = os.fstat(fd)
                    if not stat.S_ISREG(before.st_mode):
                        raise PatchSchemaError(f"rollback target changed type before snapshot: {rel}", kind="rollback_snapshot_invalid", path=rel)
                    with os.fdopen(os.dup(fd), "rb") as src, backup.open("wb") as dst:
                        for chunk in iter(lambda: src.read(1024 * 1024), b""):
                            copied += len(chunk)
                            total += len(chunk)
                            if total > limit:
                                raise PatchSchemaError(
                                    f"rollback snapshot exceeds max_total_bytes={limit}",
                                    kind="rollback_snapshot_too_large",
                                )
                            dst.write(chunk)
                            digest.update(chunk)
                    after = os.fstat(fd)
                finally:
                    os.close(fd)
                identity_before = (before.st_dev, before.st_ino, before.st_size, before.st_mtime_ns)
                identity_after = (after.st_dev, after.st_ino, after.st_size, after.st_mtime_ns)
                if identity_before != identity_after or copied != before.st_size:
                    raise PatchSchemaError(f"rollback target changed while snapshotting: {rel}", kind="rollback_snapshot_race", path=rel)
                snapshot_sha = digest.hexdigest()
                expected_sha = str(baseline.get("sha256") or "").lower()
                if not expected_sha or snapshot_sha.lower() != expected_sha:
                    raise PatchSchemaError(
                        f"rollback baseline changed after preflight: {rel} expected={expected_sha or '<missing>'} actual={snapshot_sha}",
                        kind="rollback_snapshot_race", path=rel,
                    )
                entries.append({
                    "path": rel,
                    "kind": "file",
                    "backup": backup.name,
                    "size": copied,
                    "sha256": snapshot_sha,
                    "mode": stat.S_IMODE(before.st_mode),
                })
            finally:
                if parent_fd is not None:
                    try: os.close(parent_fd)
                    except OSError: pass
        return temp_dir, {"targets": list(targets), "entries": entries, "total_bytes": total, "on": list(rollback.get("on") or [])}
    except Exception:
        temp_dir.cleanup()
        raise


def _restore_rollback_snapshot(
    root: Path,
    snapshot_dir: tempfile.TemporaryDirectory[str],
    snapshot: dict[str, object],
    *,
    before_fp: str | None,
    before_dirty: dict[str, str],
    before_targets: dict[str, dict[str, object]],
    target_paths: list[str],
    trigger: str,
) -> dict[str, object]:
    entries = snapshot.get("entries")
    if not isinstance(entries, list):
        return {"status": "FAIL", "trigger": trigger, "message": "rollback snapshot is invalid", "restored_paths": [], "errors": ["missing entries"]}
    restored: list[str] = []
    errors: list[str] = []
    base = Path(snapshot_dir.name)
    for index, entry in enumerate(entries):
        if not isinstance(entry, dict) or not isinstance(entry.get("path"), str):
            errors.append("invalid rollback entry")
            continue
        rel = str(entry["path"])
        parent_fd = None
        try:
            parent_fd, parent_path, leaf = _open_rollback_parent_fd(root, rel)
            kind = entry.get("kind")
            if parent_fd is not None:
                if kind == "missing":
                    try:
                        st = os.stat(leaf, dir_fd=parent_fd, follow_symlinks=False)
                    except FileNotFoundError:
                        restored.append(rel)
                        continue
                    if stat.S_ISREG(st.st_mode) or stat.S_ISLNK(st.st_mode):
                        os.unlink(leaf, dir_fd=parent_fd)
                    else:
                        raise RuntimeError("rollback refuses to remove a directory/non-file created at target path")
                    restored.append(rel)
                    continue
                if kind != "file" or not isinstance(entry.get("backup"), str):
                    raise RuntimeError("invalid file rollback entry")
                backup = base / str(entry["backup"])
                if not backup.is_file() or path_is_link_or_reparse(backup):
                    raise RuntimeError("rollback backup missing")
                temp_name = f".ptv-restore-{os.getpid()}-{time.time_ns()}-{index}"
                flags = os.O_WRONLY | os.O_CREAT | os.O_EXCL | getattr(os, "O_NOFOLLOW", 0)
                out_fd = os.open(temp_name, flags, 0o600, dir_fd=parent_fd)
                try:
                    digest = hashlib.sha256()
                    with os.fdopen(os.dup(out_fd), "wb") as dst, backup.open("rb") as src:
                        for chunk in iter(lambda: src.read(1024 * 1024), b""):
                            dst.write(chunk); digest.update(chunk)
                        dst.flush()
                        try: os.fsync(dst.fileno())
                        except OSError: pass
                    if digest.hexdigest() != entry.get("sha256"):
                        raise RuntimeError("restored bytes failed snapshot hash verification")
                    if os.name != "nt":
                        os.fchmod(out_fd, int(entry.get("mode", 0o644)))
                finally:
                    os.close(out_fd)
                try:
                    os.replace(temp_name, leaf, src_dir_fd=parent_fd, dst_dir_fd=parent_fd)
                finally:
                    try: os.unlink(temp_name, dir_fd=parent_fd)
                    except FileNotFoundError: pass
                restored.append(rel)
                continue

            # Windows/fallback path: parent chain was validated during preflight
            # and is rechecked here before path-based replacement.
            path = parent_path / leaf
            if path_is_link_or_reparse(parent_path) or not parent_path.is_dir():
                raise RuntimeError("rollback target parent is missing/unsafe")
            if kind == "missing":
                if path_is_link_or_reparse(path) or path.is_file():
                    path.unlink()
                elif path.exists():
                    raise RuntimeError("rollback refuses to remove a directory/non-file created at target path")
                restored.append(rel)
                continue
            if kind != "file" or not isinstance(entry.get("backup"), str):
                raise RuntimeError("invalid file rollback entry")
            if path.exists() and not path_is_link_or_reparse(path) and not path.is_file():
                raise RuntimeError("rollback refuses to replace a directory/non-file target")
            backup = base / str(entry["backup"])
            if not backup.is_file() or path_is_link_or_reparse(backup):
                raise RuntimeError("rollback backup missing")
            fd, temp_name = tempfile.mkstemp(prefix=".ptv-restore-", dir=parent_path)
            temp_path = Path(temp_name)
            try:
                with os.fdopen(fd, "wb") as dst, backup.open("rb") as src:
                    shutil.copyfileobj(src, dst, length=1024 * 1024)
                    dst.flush()
                    try: os.fsync(dst.fileno())
                    except OSError: pass
                if os.name != "nt": os.chmod(temp_path, int(entry.get("mode", 0o644)))
                if _sha256(temp_path) != entry.get("sha256"):
                    raise RuntimeError("restored bytes failed snapshot hash verification")
                os.replace(temp_path, path)
            finally:
                try: temp_path.unlink()
                except FileNotFoundError: pass
            restored.append(rel)
        except Exception as exc:
            errors.append(f"{rel}: {type(exc).__name__}: {exc}")
        finally:
            if parent_fd is not None:
                try: os.close(parent_fd)
                except OSError: pass

    after_targets = _snapshot_declared_paths(root, target_paths)
    target_changes = _snapshot_changes(before_targets, after_targets)
    after_fp = _git_worktree_fingerprint(root)
    git_restored = None if before_fp is None or after_fp is None else before_fp == after_fp
    if errors:
        status = "FAIL"
    elif target_changes:
        status = "PARTIAL"
    elif git_restored is False:
        status = "PARTIAL"
    else:
        status = "PASS"
    remaining = _partial_state(
        root,
        before_fp=before_fp,
        before_dirty=before_dirty,
        before_targets=before_targets,
        target_paths=target_paths,
    )
    return {
        "status": status,
        "trigger": trigger,
        "restored_paths": sorted(restored),
        "errors": errors,
        "remaining_project_delta": remaining,
        "verification": "git_worktree+declared_targets" if git_restored is not None else "declared_targets_only",
    }


def _maybe_rollback(
    root: Path,
    *,
    preflight: dict[str, object],
    rollback_temp: tempfile.TemporaryDirectory[str] | None,
    rollback_snapshot: dict[str, object] | None,
    before_fp: str | None,
    before_dirty: dict[str, str],
    before_targets: dict[str, dict[str, object]],
    target_paths: list[str],
    trigger: str,
) -> dict[str, object] | None:
    config = preflight.get("rollback") if isinstance(preflight, dict) else None
    if not isinstance(config, dict) or rollback_temp is None or rollback_snapshot is None:
        return None
    allowed = config.get("on")
    if not isinstance(allowed, list) or trigger not in allowed:
        return {"status": "SKIPPED", "trigger": trigger, "reason": "trigger_not_enabled"}
    result = _restore_rollback_snapshot(
        root, rollback_temp, rollback_snapshot,
        before_fp=before_fp, before_dirty=before_dirty, before_targets=before_targets,
        target_paths=target_paths, trigger=trigger,
    )
    status = result.get("status")
    if status == "PASS":
        print(f"ROLLBACK: PASS | restored {len(result.get('restored_paths') or [])} declared target(s) to pre-patch state")
    else:
        print(f"ROLLBACK: {status} | automatic restore could not fully return the project to its pre-patch state", file=sys.stderr)
        for err in result.get("errors") or []:
            print(f"  rollback error: {err}", file=sys.stderr)
        remaining = result.get("remaining_project_delta")
        if isinstance(remaining, dict):
            for rel in remaining.get("changed_paths") or []:
                print(f"  remaining change: {rel}", file=sys.stderr)
    return result

def _base_result(source: Path, patch_sha256: str | None = None) -> dict[str, object]:
    return {
        "format": "python-patch-tool-patch-result",
        "format_version": 1,
        "tool_version": VERSION,
        "patch_file": source.name,
        "patch_sha256": patch_sha256,
        "started_at": _utc_now(),
        "finished_at": None,
        "status": "RUNNING",
        "rc": None,
        "stage": "start",
        "preflight": None,
        "diagnosis": None,
        "partial_modification": {"detected": False, "changed_paths": [], "evidence": "preflight_not_started"},
        "rollback": None,
    }


def _finish_result(result: dict[str, object], *, status: str, rc: int, stage: str, diagnosis: dict[str, object] | None = None, partial: dict[str, object] | None = None) -> int:
    pf = result.get("preflight")
    if isinstance(pf, dict) and "_resolved_validation_profiles" in pf:
        result["preflight"] = {k:v for k,v in pf.items() if not str(k).startswith("_")}
    result["status"] = status
    result["rc"] = int(rc)
    result["stage"] = stage
    result["finished_at"] = _utc_now()
    if os.environ.get("TASKDECK_PATCH_AGENT_RUNTIME_QUEUE"):
        result["private_child_scope_confirmed"] = not _PRIVATE_CHILD_SCOPE_UNCONFIRMED
    if diagnosis is not None:
        result["diagnosis"] = diagnosis
    if partial is not None:
        result["partial_modification"] = partial
    _write_patch_result(result)
    return int(rc)


def _prepare_package(root: Path, source: Path, *, skip_validation: bool = False):
    temp_dir: tempfile.TemporaryDirectory[str] | None = None
    manifest: dict = {}
    extracted: Path | None = None
    if source.suffix.lower() == ".py":
        try:
            from python_patch_provenance import ProvenanceError, enforce_legacy_unsigned_policy
            enforce_legacy_unsigned_policy(root, package_label=source.name)
        except ProvenanceError as exc:
            raise PatchSchemaError(str(exc), kind=exc.kind) from exc
        kind = "python"
        payload = source
        preflight = {
            "status": "PASS",
            "tool_version": VERSION,
            "warnings": ["standalone legacy Python patch has no PATCH_TOOL_MANIFEST.json compatibility/schema metadata"],
            "checks": [{"kind": "legacy_standalone_python", "status": "PASS"}],
            "target_paths": [],
            "legacy_standalone": True,
            "package_format": "legacy_v4_standalone",
            "project_scope_verified": False,
        }
        return temp_dir, extracted, manifest, kind, payload, None, preflight
    if not (source.suffix.lower() == ".zip" or source.name.lower().endswith((".tar.gz", ".tgz"))):
        raise PatchSchemaError(f"unsupported PATCH extension: {source.name}", kind="package_invalid")
    temp_dir = tempfile.TemporaryDirectory(prefix="ptv-patch-")
    extracted = Path(temp_dir.name)
    if source.suffix.lower() == ".zip":
        _safe_extract_zip(source, extracted)
    else:
        _safe_extract_tar(source, extracted)
    manifest_path = extracted / "PATCH_TOOL_MANIFEST.json"
    manifest, kind, payload, legacy_scripts = _find_payload(extracted, archive_name=source.name)
    if not manifest_path.is_file():
        try:
            from python_patch_provenance import ProvenanceError, enforce_legacy_unsigned_policy
            enforce_legacy_unsigned_policy(root, package_label=source.name)
        except ProvenanceError as exc:
            raise PatchSchemaError(str(exc), kind=exc.kind) from exc
        if kind != "python":
            raise PatchSchemaError(
                "legacy archive without PATCH_TOOL_MANIFEST.json must contain a positively recognized Python patch entrypoint",
                kind="manifest_missing",
            )
        preflight = {
            "status": "PASS",
            "tool_version": VERSION,
            "warnings": ["legacy v4 archive has no PATCH_TOOL_MANIFEST.json; project scope is unverified"],
            "checks": [{"kind": "legacy_archive_python", "status": "PASS", "script_count": len(legacy_scripts)}],
            "target_paths": [],
            "legacy_archive": True,
            "legacy_scripts": legacy_scripts,
            "package_format": "legacy_v4",
            "project_scope_verified": False,
        }
        return temp_dir, extracted, {}, kind, payload, None, preflight
    ops_data = _read_json(payload, "PATCH_TOOL_OPS.json") if kind == "ops" else None
    preflight = run_preflight(root, manifest, extracted=extracted, kind=kind, payload=payload, ops_data=ops_data, skip_validation=skip_validation)
    if kind == "ops" and isinstance(ops_data, dict):
        execution = manifest.get("execution") if isinstance(manifest.get("execution"), dict) else {}
        ops_timeout = int(execution.get("timeout_seconds", 900))
        ops_report = _diagnose_ops_managed(root, payload, ops_timeout)
        preflight["ops_dry_run"] = ops_report
        checks = preflight.get("checks")
        if isinstance(checks, list):
            checks.append({"kind": "ops_dry_run", **ops_report})
        if ops_report.get("status") != "PASS":
            issue = {
                "kind": str(ops_report.get("kind") or "patch_operation_failed"),
                "path": ops_report.get("path"),
                "field": f"PATCH_TOOL_OPS.json:{ops_report.get('operation') or '-'}",
                "message": str(ops_report.get("message") or "OPS dry-run failed"),
            }
            if ops_report.get("expected") is not None:
                issue["expected"] = ops_report.get("expected")
            preflight["status"] = "FAIL"
            preflight["issues"] = [issue]
            raise PatchSchemaError(
                f"OPS dry-run failed before payload: operation={ops_report.get('operation','-')} path={ops_report.get('path','-')}: {ops_report.get('message','')}",
                kind=str(ops_report.get("kind") or "patch_operation_failed"),
                path=str(ops_report.get("path")) if ops_report.get("path") else None,
                issues=[issue],
                report=preflight,
            )
    return temp_dir, extracted, manifest, kind, payload, ops_data, preflight


def _diagnose_ops_managed(root: Path, payload: Path, timeout: int) -> dict[str, object]:
    worker = Path(__file__).resolve().parent / "python_patch_ops_worker.py"
    fd, name = tempfile.mkstemp(prefix="ptv-ops-diagnose-", suffix=".json")
    os.close(fd)
    result_path = Path(name)
    try:
        try: result_path.unlink()
        except FileNotFoundError: pass
        outcome = _run_managed_process([
            sys.executable, str(worker), "--project-root", str(root),
            "--ops-json", str(payload), "--mode", "diagnose", "--result", str(result_path),
        ], cwd=root, timeout=max(1, timeout))
        rc = outcome.effective_rc
        if outcome.lingering_descendants:
            return {"status": "FAIL", "kind": "tool_error", "message": "OPS dry-run worker left descendant processes; descendants were terminated", "operations": 0}
        if outcome.timed_out:
            return {"status": "FAIL", "kind": "patch_operation_timeout", "message": f"OPS dry-run exceeded timeout_seconds={timeout}", "operations": 0}
        if result_path.is_file():
            try:
                data = json.loads(result_path.read_text(encoding="utf-8"))
                if isinstance(data, dict):
                    return data
            except Exception as exc:
                return {"status": "FAIL", "kind": "tool_error", "message": f"cannot parse OPS dry-run result: {type(exc).__name__}: {exc}"}
        return {"status": "FAIL", "kind": "tool_error", "message": f"OPS dry-run worker failed rc={rc} without result"}
    finally:
        try: result_path.unlink()
        except FileNotFoundError: pass


def _diagnostic_class(kind: str) -> str:
    kind = str(kind or "unknown")
    if kind in {"source_drift", "anchor_mismatch"}:
        return "SOURCE_DRIFT"
    if kind in {
        "schema_invalid", "manifest_missing", "package_invalid", "ops_invalid",
        "resource_missing", "tool_version_incompatible", "rollback_contract_invalid",
        "rollback_parent_missing", "rollback_path_unsafe", "command_missing",
        "worktree_requirement", "worktree_dirty", "patch_operation_failed",
        "project_identity_invalid", "project_identity_unconfigured", "project_identity_missing", "project_mismatch",
        "project_config_invalid", "validation_profile_invalid", "validation_profile_missing",
    }:
        return "PATCH_INVALID"
    return "TOOL_ERROR"


def _print_issues(issues: object, *, indent: str = "  ") -> None:
    if not isinstance(issues, list) or not issues:
        return
    print(f"{indent}Issues ({len(issues)}):")
    for issue in issues[:80]:
        if not isinstance(issue, dict):
            continue
        field = issue.get("field") or issue.get("path") or "-"
        kind = issue.get("kind") or "issue"
        print(f"{indent}  - [{kind}] {field}: {issue.get('message','')}")
        if "expected" in issue or "actual" in issue:
            print(f"{indent}      expected={issue.get('expected','-')} actual={issue.get('actual','-')}")
        suggestion = issue.get("suggestion")
        if suggestion:
            print(f"{indent}      suggestion: {suggestion}")
    if len(issues) > 80:
        print(f"{indent}  ... {len(issues)-80} more")


def _preflight_failure_payload(exc: PatchSchemaError) -> dict[str, object]:
    affected = sorted({
        str(x.get("path")) for x in getattr(exc, "issues", [])
        if isinstance(x, dict) and x.get("path")
    })
    if not affected and exc.path:
        affected = [exc.path]
    report = getattr(exc, "report", None)
    preflight: dict[str, object] = dict(report) if isinstance(report, dict) else {}
    preflight.update({"status": "FAIL", "kind": exc.kind, "message": str(exc), "affected_paths": affected})
    if getattr(exc, "issues", None):
        preflight["issues"] = exc.issues
    return preflight


def _print_preflight_report(source: Path, manifest: dict, kind: str, preflight: dict[str, object], *, inspect_only: bool = False) -> None:
    patch = manifest.get("patch") if isinstance(manifest, dict) else None
    patch_id = patch.get("id") if isinstance(patch, dict) else source.stem
    targets = preflight.get("target_paths") or []
    prefix = "INSPECT" if inspect_only else "PREFLIGHT"
    print(f"{prefix}: PASS | {source.name} | id={patch_id} | payload={kind} | targets={len(targets)} | tool={VERSION}")
    compat = manifest.get("compatibility") if isinstance(manifest, dict) else None
    if isinstance(compat, dict) and compat:
        print(
            f"  Compatibility: min={compat.get('min_tool_version','-')} "
            f"max={compat.get('max_tool_version','-')} tested={compat.get('max_tested_version','-')}"
        )
    file_checks = [x for x in (preflight.get("checks") or []) if isinstance(x, dict) and x.get("kind") == "file"]
    if file_checks:
        print("  Source assumptions:")
        for check in file_checks[:80]:
            status = check.get("status", "PASS")
            rel = check.get("path", "-")
            print(f"    - [{status}] {rel} | exists expected={check.get('expected_exists','-')} actual={check.get('actual_exists','-')}")
            if check.get("expected_sha256") is not None:
                print(f"      sha256 expected={check.get('expected_sha256')} actual={check.get('actual_sha256','-')}")
            anchors = check.get("anchors")
            if isinstance(anchors, list):
                passed = sum(1 for a in anchors if isinstance(a, dict) and a.get("status") == "PASS")
                missing = sum(1 for a in anchors if isinstance(a, dict) and a.get("status") != "PASS")
                print(f"      anchors pass={passed} missing={missing}")
    if targets:
        print("  Targets:")
        for rel in targets[:40]:
            print(f"    - {rel}")
        if len(targets) > 40:
            print(f"    ... {len(targets)-40} more")
    rollback = preflight.get("rollback")
    if isinstance(rollback, dict):
        print(
            f"  Rollback: opt-in | targets={len(rollback.get('targets') or [])} "
            f"on={','.join(rollback.get('on') or [])} max_bytes={rollback.get('max_total_bytes')}"
        )
    for warning in preflight.get("warnings") or []:
        print(f"  WARNING: {warning}")


def _inspect_patch(root: Path, source: Path, *, verb: str = "INSPECT") -> int:
    result = _base_result(source)
    if path_is_link_or_reparse(source) or not source.is_file():
        print(f"{verb} RESULT: PATCH_INVALID — project unchanged | input is not a regular non-symlink file: {source}", file=sys.stderr)
        return _finish_result(result, status="FAIL", rc=2, stage="input", diagnosis={"kind": "package_invalid", "message": "input is not a regular non-symlink file", "affected_paths": []})
    temp_dir = None
    input_temp = None
    try:
        input_temp, execution_source, input_sha = _snapshot_patch_input(source)
        result["patch_sha256"] = input_sha
        if exact_agent_runtime_queue(root) is not None and input_sha != os.environ.get("TASKDECK_PATCH_AGENT_EXACT_SHA256"):
            raise ValueError("private preflight input digest changed")
        temp_dir, _extracted, manifest, kind, _payload, ops_data, preflight = _prepare_package(root, execution_source)
        result["preflight"] = preflight
        result["manifest_patch"] = manifest.get("patch") if isinstance(manifest, dict) else None
        result["recovery"] = manifest.get("recovery") if isinstance(manifest, dict) else None
        _print_preflight_report(source, manifest, kind, preflight, inspect_only=True)
        if kind == "ops" and isinstance(preflight.get("ops_dry_run"), dict):
            ops_report = preflight["ops_dry_run"]
            print(
                f"  OPS dry-run: PASS | operations={ops_report.get('operations',0)} "
                f"patched={ops_report.get('patched',0)} created={ops_report.get('created',0)} unchanged={ops_report.get('unchanged',0)}"
            )
        pp = manifest.get("post_patch") if isinstance(manifest, dict) else None
        if isinstance(pp, dict) and pp.get("commands"):
            print("  Post-patch commands:")
            for cmd in pp.get("commands"):
                name = cmd.get("name") or " ".join(cmd.get("argv") or [])
                print(f"    - {name}")
        on_failure = manifest.get("on_failure") if isinstance(manifest, dict) else None
        if isinstance(on_failure, dict) and on_failure.get("commands"):
            print("  Failure-only commands (run only after execution failure):")
            for cmd in on_failure.get("commands"):
                name = cmd.get("name") or " ".join(cmd.get("argv") or [])
                print(f"    - {name}")
        profiles = preflight.get("validation_profiles") if isinstance(preflight, dict) else None
        if isinstance(profiles, list) and profiles:
            print("  Trusted validation profiles:")
            for profile in profiles:
                if isinstance(profile, dict):
                    print(f"    - {profile.get('name')} (local trusted command)")
        manual = manifest.get("manual_execution") if isinstance(manifest, dict) else None
        if isinstance(manual, dict):
            print(f"  Manual execution: human-only | steps={len(manual.get('steps') or [])} | package_result={manual.get('package_result', True)}")
        print(f"{verb} RESULT: READY_TO_APPLY — project unchanged")
        return _finish_result(result, status="PASS", rc=0, stage="validate", diagnosis={"kind": "ready_to_apply", "message": "project unchanged", "affected_paths": []}, partial={"detected": False, "changed_paths": [], "evidence": "read_only_validate"})
    except PatchSchemaError as exc:
        classification = _diagnostic_class(exc.kind)
        report = getattr(exc, "report", None)
        if isinstance(report, dict):
            print(f"{verb}: preflight diagnostics for {source.name}")
            for check in report.get("checks") or []:
                if not isinstance(check, dict) or check.get("kind") != "file":
                    continue
                print(f"  - [{check.get('status','-')}] {check.get('path','-')}")
                if check.get("expected_sha256") is not None:
                    print(f"      sha256 expected={check.get('expected_sha256')} actual={check.get('actual_sha256','-')}")
                anchors = check.get("anchors")
                if isinstance(anchors, list):
                    missing = [a for a in anchors if isinstance(a, dict) and a.get("status") != "PASS"]
                    print(f"      anchors pass={len(anchors)-len(missing)} missing={len(missing)}")
        failure = _preflight_failure_payload(exc)
        result["preflight"] = failure
        diagnosis = {"kind": exc.kind, "message": str(exc), "affected_paths": list(failure.get("affected_paths") or [])}
        _print_issues(getattr(exc, "issues", None))
        print(f"{verb} RESULT: {classification} — project unchanged | {exc.kind}: {exc}", file=sys.stderr)
        return _finish_result(result, status="FAIL", rc=2, stage="preflight", diagnosis=diagnosis, partial={"detected": False, "changed_paths": [], "evidence": "read_only_validate"})
    except Exception as exc:
        print(f"{verb} RESULT: TOOL_ERROR — project unchanged | {type(exc).__name__}: {exc}", file=sys.stderr)
        return _finish_result(result, status="FAIL", rc=2, stage="validate", diagnosis={"kind": "tool_error", "message": f"{type(exc).__name__}: {exc}", "affected_paths": []}, partial={"detected": False, "changed_paths": [], "evidence": "read_only_validate"})
    finally:
        if temp_dir is not None:
            temp_dir.cleanup()
        if input_temp is not None:
            input_temp.cleanup()


def _preview_patch(root: Path, source: Path) -> int:
    """Read-only preflight plus deterministic OPS diff preview on a private mirror."""
    result = _base_result(source)
    temp_dir = None
    input_temp = None
    mirror_temp = None
    try:
        input_temp, execution_source, input_sha = _snapshot_patch_input(source)
        result["patch_sha256"] = input_sha
        temp_dir, _extracted, manifest, kind, payload, ops_data, preflight = _prepare_package(root, execution_source)
        result["preflight"] = preflight
        result["manifest_patch"] = manifest.get("patch") if isinstance(manifest, dict) else None
        _print_preflight_report(source, manifest, kind, preflight, inspect_only=True)
        if kind != "ops" or not isinstance(ops_data, dict):
            print("PREVIEW DIFF: unavailable for arbitrary Python payload; preflight is read-only and project is unchanged")
            print("PREVIEW RESULT: READY_TO_APPLY — project unchanged")
            return _finish_result(result, status="PASS", rc=0, stage="preview", diagnosis={"kind":"ready_to_apply","message":"project unchanged; deterministic diff unavailable for Python payload","affected_paths":[]}, partial={"detected":False,"changed_paths":[],"evidence":"read_only_preview"})
        mirror_temp = tempfile.TemporaryDirectory(prefix="ptv-ops-preview-")
        mirror = Path(mirror_temp.name)
        targets = [x for x in preflight.get("target_paths") or [] if isinstance(x, str)]
        before: dict[str, bytes | None] = {}
        for rel in targets:
            src = root.joinpath(*PurePosixPath(rel).parts)
            dst = mirror.joinpath(*PurePosixPath(rel).parts)
            if src.exists():
                if path_is_link_or_reparse(src) or not src.is_file():
                    raise PatchSchemaError(f"preview target is not a regular non-symlink file: {rel}", kind="rollback_path_unsafe", path=rel)
                raw = src.read_bytes()
                before[rel] = raw
                dst.parent.mkdir(parents=True, exist_ok=True)
                dst.write_bytes(raw)
            else:
                before[rel] = None
        execution = manifest.get("execution") if isinstance(manifest.get("execution"), dict) else {}
        timeout = int(execution.get("timeout_seconds", 900))
        worker = Path(__file__).resolve().parent / "python_patch_ops_worker.py"
        result_path = mirror / ".ptv-preview-result.json"
        outcome = _run_managed_process([
            sys.executable, str(worker), "--project-root", str(mirror), "--ops-json", str(payload),
            "--patch-name", str((manifest.get("patch") or {}).get("id") or source.stem), "--result", str(result_path),
        ], cwd=mirror, timeout=timeout)
        rc = outcome.effective_rc
        if outcome.lingering_descendants:
            raise PatchSchemaError("OPS preview worker left descendant processes; descendants were terminated", kind="tool_error")
        if outcome.timed_out:
            raise PatchSchemaError(f"OPS preview worker exceeded timeout_seconds={timeout}", kind="patch_operation_timeout")
        if rc:
            raise PatchSchemaError(f"OPS preview worker failed rc={rc}", kind="patch_operation_failed")
        print("PREVIEW DIFF (private mirror):")
        changed = 0
        for rel in targets:
            dst = mirror.joinpath(*PurePosixPath(rel).parts)
            after = dst.read_bytes() if dst.is_file() and not dst.is_symlink() else None
            old = before.get(rel)
            if old == after:
                continue
            changed += 1
            print(f"--- {rel}")
            if old is None:
                print(f"+++ {rel} (new file)")
            elif after is None:
                print(f"+++ {rel} (deleted)")
            if (old is None or len(old) <= 512*1024) and (after is None or len(after) <= 512*1024):
                try:
                    old_lines = [] if old is None else old.decode("utf-8").splitlines(keepends=True)
                    new_lines = [] if after is None else after.decode("utf-8").splitlines(keepends=True)
                    for line in difflib.unified_diff(old_lines, new_lines, fromfile=f"a/{rel}", tofile=f"b/{rel}", n=3):
                        sys.stdout.write(line)
                    if new_lines and not new_lines[-1].endswith("\n"):
                        sys.stdout.write("\n")
                    continue
                except UnicodeDecodeError:
                    pass
            print("  [binary/large file changed; unified text diff omitted]")
        if changed == 0:
            print("  [no target byte changes predicted]")
        print(f"PREVIEW RESULT: READY_TO_APPLY — project unchanged | predicted_changed={changed}")
        return _finish_result(result, status="PASS", rc=0, stage="preview", diagnosis={"kind":"ready_to_apply","message":f"project unchanged; predicted_changed={changed}","affected_paths":[]}, partial={"detected":False,"changed_paths":[],"evidence":"private_mirror_preview"})
    except PatchSchemaError as exc:
        print(f"PREVIEW RESULT: {_diagnostic_class(exc.kind)} — project unchanged | {exc.kind}: {exc}", file=sys.stderr)
        return _finish_result(result, status="FAIL", rc=2, stage="preview", diagnosis={"kind":exc.kind,"message":str(exc),"affected_paths":[exc.path] if exc.path else []}, partial={"detected":False,"changed_paths":[],"evidence":"read_only_preview"})
    except Exception as exc:
        print(f"PREVIEW RESULT: TOOL_ERROR — project unchanged | {type(exc).__name__}: {exc}", file=sys.stderr)
        return _finish_result(result, status="FAIL", rc=2, stage="preview", diagnosis={"kind":"tool_error","message":f"{type(exc).__name__}: {exc}","affected_paths":[]}, partial={"detected":False,"changed_paths":[],"evidence":"read_only_preview"})
    finally:
        if mirror_temp is not None: mirror_temp.cleanup()
        if temp_dir is not None: temp_dir.cleanup()
        if input_temp is not None: input_temp.cleanup()



def _apply_rollback_result_to_failure(
    result: dict[str, object],
    diagnosis: dict[str, object],
    partial: dict[str, object],
    rollback_result: dict[str, object] | None,
) -> dict[str, object]:
    """Attach rollback bookkeeping to an existing failure without changing policy."""
    if rollback_result is None:
        return partial
    result["rollback"] = rollback_result
    diagnosis["rollback_status"] = rollback_result.get("status")
    remaining = rollback_result.get("remaining_project_delta")
    if rollback_result.get("status") == "PASS" and isinstance(remaining, dict):
        return remaining
    return partial


# TASKDECK_PRIVATE_RUNTIME_DUPLICATE_GUARD_V1
# Project-wide, digest-only exclusion under the existing source mutation
# lock. A claim is NOT a PASS receipt. An interrupted or failed private
# attempt remains fenced until a separate explicit recovery policy exists.
def _private_digest_guard_path(root: Path, digest: str, *, create: bool) -> Path | None:
    if re.fullmatch(r"[0-9a-f]{64}", digest) is None:
        raise ValueError("invalid package digest")
    folder = root
    for part in ("artifacts", "patch_tool", "private_execution_claims"):
        parent = folder
        folder = folder / part
        try:
            info = folder.lstat()
        except FileNotFoundError:
            if not create:
                return None
            folder.mkdir(mode=0o700, exist_ok=True)
            info = folder.lstat()
            fd = os.open(parent, os.O_RDONLY | getattr(os, "O_DIRECTORY", 0))
            try:
                os.fsync(fd)
            finally:
                os.close(fd)
        if not stat.S_ISDIR(info.st_mode) or path_is_link_or_reparse(folder):
            raise ValueError("unsafe private execution exclusion state")
    return folder / digest


def _private_digest_exclusion(root: Path, digest: str) -> None:
    claim = _private_digest_guard_path(root, digest, create=False)
    if claim is None:
        return
    try:
        claim.lstat()
    except FileNotFoundError:
        return
    raise ValueError("exact package has a private execution claim; explicit recovery review required")


def _claim_private_digest(root: Path, source: Path, digest: str) -> None:
    # Snapshot bytes must still match the server's exact approval. Never
    # accept another package solely because it is in a private directory.
    if digest != os.environ.get("TASKDECK_PATCH_AGENT_EXACT_SHA256"):
        raise ValueError("private execution input digest changed")
    # Existing project-local archived bytes are the historical duplicate
    # authority. For private work fail closed even for rollback aliases:
    # private execution must not inherit an unrelated replay permission.
    queue = root / "patchs"
    history = queue / "patched"
    if queue.exists() or queue.is_symlink():
        if path_is_link_or_reparse(queue) or not queue.is_dir():
            raise ValueError("unsafe project archive directory")
        if history.exists() or history.is_symlink():
            if path_is_link_or_reparse(history) or not history.is_dir():
                raise ValueError("unsafe project archive directory")
            size = source.stat().st_size
            with os.scandir(history) as entries:
                for index, entry in enumerate(entries):
                    if index >= 20000:
                        raise ValueError("project archive inspection limit exceeded")
                    if not entry.is_file(follow_symlinks=False):
                        continue
                    st = entry.stat(follow_symlinks=False)
                    if st.st_size != size:
                        continue
                    if _sha256(Path(entry.path)) == digest:
                        raise ValueError("exact package already present in project archive")
    claim = _private_digest_guard_path(root, digest, create=True)
    if claim is None:
        raise ValueError("private execution exclusion unavailable")
    # Exclusive empty-file claim itself is sufficient. Persist before any
    # payload or command begins; never unlink it on error or cancellation.
    fd = os.open(claim, os.O_WRONLY | os.O_CREAT | os.O_EXCL | getattr(os, "O_NOFOLLOW", 0), 0o600)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)
    fd = os.open(claim.parent, os.O_RDONLY | getattr(os, "O_DIRECTORY", 0))
    try:
        os.fsync(fd)
    finally:
        os.close(fd)

def _execute_patch(root: Path, source: Path, *, no_validation: bool = False) -> int:
    result = _base_result(source)
    timing_last = time.monotonic()
    timings: dict[str, float] = {}
    result["timings_seconds"] = timings

    def record_timing(stage: str) -> None:
        nonlocal timing_last
        now = time.monotonic()
        duration = round(now - timing_last, 3)
        timings[stage] = duration
        timing_last = now
        print(f"PATCH TIMING: {stage}={duration:.3f}s", flush=True)
    if path_is_link_or_reparse(source) or not source.is_file():
        print(f"ERROR: PATCH input is not a regular non-symlink file: {source}", file=sys.stderr)
        return _finish_result(result, status="FAIL", rc=2, stage="input", diagnosis={"kind": "package_invalid", "message": "input is not a regular non-symlink file", "affected_paths": []})

    global _ACTIVE_TERMINATION_SIGNAL, _ACTIVE_SCRIPT_ORIGIN_GUARD, _ACTIVE_COMMAND_EVIDENCE, _ACTIVE_COMMAND_LOG_DIR, _PRIVATE_CHILD_SCOPE_UNCONFIRMED
    _PRIVATE_CHILD_SCOPE_UNCONFIRMED = False
    _ACTIVE_TERMINATION_SIGNAL = None
    _ACTIVE_SCRIPT_ORIGIN_GUARD = None
    _ACTIVE_COMMAND_EVIDENCE = []
    result["commands"] = _ACTIVE_COMMAND_EVIDENCE
    _ACTIVE_COMMAND_LOG_DIR = _command_log_directory(root)
    input_temp: tempfile.TemporaryDirectory[str] | None = None
    execution_source: Path | None = None
    input_sha: str | None = None
    temp_dir: tempfile.TemporaryDirectory[str] | None = None
    rollback_temp: tempfile.TemporaryDirectory[str] | None = None
    rollback_snapshot: dict[str, object] | None = None
    mutation_lock = None
    manifest: dict = {}
    preflight: dict[str, object] = {}
    target_paths: list[str] = []
    before_fp: str | None = None
    before_dirty: dict[str, str] = {}
    before_targets: dict[str, dict[str, object]] = {}
    try:
        try:
            input_temp, execution_source, input_sha = _snapshot_patch_input(source)
            result["patch_sha256"] = input_sha
            # Selection/package snapshotting may run concurrently, but preflight +
            # source mutation is serialized per project to prevent lost updates.
            mutation_lock = _acquire_project_mutation_lock(root)
            check_private_crash_fence(root, token=os.environ.get("PTV_PARENT_MUTATION_LOCK_TOKEN", "")
                                      if exact_agent_runtime_queue(root) is not None else None)
            if exact_agent_runtime_queue(root) is not None and input_sha != os.environ.get("TASKDECK_PATCH_AGENT_EXACT_SHA256"):
                raise ValueError("private input digest changed before preflight")
            _private_digest_exclusion(root, input_sha)
            temp_dir, _extracted, manifest, kind, payload, ops_data, preflight = _prepare_package(root, execution_source, skip_validation=no_validation)
            result["preflight"] = preflight
            result["manifest_patch"] = manifest.get("patch") if isinstance(manifest, dict) else None
            result["recovery"] = manifest.get("recovery") if isinstance(manifest, dict) else None
            if preflight.get("legacy_archive") or preflight.get("legacy_standalone"):
                result["package_format"] = preflight.get("package_format")
                result["legacy_v4_compatibility"] = True
                result["project_scope_verified"] = False
                print(f"PACKAGE_FORMAT: {preflight.get('package_format')}")
                print("LEGACY_V4_COMPATIBILITY: TRUE")
                print("PROJECT_SCOPE_VERIFIED: FALSE")
                if preflight.get("legacy_scripts"):
                    print("LEGACY_V4_SCRIPTS: " + ", ".join(preflight.get("legacy_scripts") or []))
            _print_preflight_report(source, manifest, kind, preflight)
            record_timing("package_snapshot_lock_preflight")
        except PatchSchemaError as exc:
            preflight_failure = _preflight_failure_payload(exc)
            affected_paths = list(preflight_failure.get("affected_paths") or [])
            diagnosis = {"kind": exc.kind, "message": str(exc), "affected_paths": affected_paths}
            if getattr(exc, "issues", None):
                diagnosis["issues"] = exc.issues
            result["preflight"] = preflight_failure
            print(f"PREFLIGHT FAIL — project unchanged | {_diagnostic_class(exc.kind)} | {exc.kind}: {exc}", file=sys.stderr)
            _print_issues(getattr(exc, "issues", None))
            return _finish_result(result, status="FAIL", rc=2, stage="preflight", diagnosis=diagnosis, partial={"detected": False, "changed_paths": [], "evidence": "preflight_failed_before_payload"})
        except Exception as exc:
            diagnosis = {"kind": "package_invalid", "message": f"{type(exc).__name__}: {exc}", "affected_paths": []}
            result["preflight"] = {"status": "FAIL", "kind": "package_invalid", "message": diagnosis["message"]}
            print(f"PREFLIGHT FAIL — project unchanged | {diagnosis['message']}", file=sys.stderr)
            return _finish_result(result, status="FAIL", rc=2, stage="preflight", diagnosis=diagnosis, partial={"detected": False, "changed_paths": [], "evidence": "preflight_failed_before_payload"})

        target_paths = list(preflight.get("target_paths") or [])
        if isinstance(manifest.get("manual_execution"), dict) and (exact_agent_runtime_queue(root) is not None or not sys.stdin.isatty()):
            diagnosis = {"kind":"manual_execution_requires_tty","message":"manual_execution requires an interactive terminal; refusing before payload mutation","affected_paths":[]}
            print("PREFLIGHT FAIL — project unchanged | manual_execution requires interactive TTY", file=sys.stderr)
            return _finish_result(result, status="FAIL", rc=2, stage="preflight", diagnosis=diagnosis, partial={"detected":False,"changed_paths":[],"evidence":"manual_interaction_required_before_payload"})
        before_dirty = _dirty_paths(root)
        before_fp = _fingerprint_dirty_paths(root, before_dirty)
        before_targets = _snapshot_declared_paths(root, target_paths)
        # Snapshot script origins before any PATCH payload can create files.
        # Include failure handlers and all trusted validation profiles that
        # may be selected later from the local project policy.
        script_commands = []
        for field in ("post_patch", "on_failure"):
            node = manifest.get(field)
            if isinstance(node, dict):
                script_commands.extend(x for x in node.get("commands", []) if isinstance(x, dict))
        script_commands.extend(preflight.get("_resolved_validation_profiles") or [])
        selection = preflight.get("_resolved_validation_selection") or {}
        selection_names = selection.get("referenced_profiles") or []
        if selection_names:
            from python_patch_project_state import resolve_validation_profile_names
            script_commands.extend(resolve_validation_profile_names(root, selection_names))
        _ACTIVE_SCRIPT_ORIGIN_GUARD = ScriptOriginGuard(root, script_commands)
        record_timing("git_and_target_baseline")
        rollback_cfg = preflight.get("rollback") if isinstance(preflight, dict) else None
        if isinstance(rollback_cfg, dict):
            try:
                rollback_temp, rollback_snapshot = _prepare_rollback_snapshot(root, rollback_cfg)
                print(f"ROLLBACK SNAPSHOT: READY | targets={len(rollback_cfg.get('targets') or [])} | bytes={rollback_snapshot.get('total_bytes',0)}")
            except PatchSchemaError as exc:
                diagnosis = {"kind": exc.kind, "message": str(exc), "affected_paths": [exc.path] if exc.path else []}
                result["preflight"] = {
                    **(preflight if isinstance(preflight, dict) else {}),
                    "status": "FAIL", "kind": exc.kind, "message": str(exc),
                    "affected_paths": diagnosis["affected_paths"],
                }
                print(f"PREFLIGHT FAIL — project unchanged | {exc.kind}: {exc}", file=sys.stderr)
                return _finish_result(result, status="FAIL", rc=2, stage="preflight", diagnosis=diagnosis, partial={"detected": False, "changed_paths": [], "evidence": "rollback_snapshot_failed_before_payload"})

        timeout = 900
        if isinstance(manifest.get("execution"), dict):
            timeout = int(manifest["execution"].get("timeout_seconds", timeout))
        if exact_agent_runtime_queue(root) is not None:
            try:
                _claim_private_digest(root, execution_source, input_sha)
            except (OSError, ValueError):
                diagnosis = {"kind": "private_execution_claim_refused", "message": "Private execution refused by exact-byte exclusion or durable claim check; project unchanged; explicit review required", "affected_paths": []}
                return _finish_result(result, status="FAIL", rc=2, stage="preflight", diagnosis=diagnosis, partial={"detected": False, "changed_paths": [], "evidence": "private_claim_refused_before_payload"})
        print(f"PATCH: {source.name}")
        print("Execution: IN-PLACE (SANDBOX/worktree disabled)")
        result["stage"] = "payload"
        if kind == "manual_only":
            print("PATCH PAYLOAD: MANUAL_ONLY_PACKAGE (no source payload)")
            rc = 0
            payload_diag = None
        elif kind == "command_only":
            print("PATCH PAYLOAD: COMMAND_ONLY_PACKAGE (no source payload)")
            rc = 0
            payload_diag = None
        elif kind == "remote_ssh_only":
            from python_patch_remote_ssh import run_remote_ssh, RemoteSSHError
            print("PATCH PAYLOAD: REMOTE_SSH_ONLY (one read-only whitelisted SSH command)")
            remote_node = manifest["remote_ssh"]
            remote_argv = list(remote_node.get("argv") or [])
            remote_name = "SSH · " + str(remote_node.get("profile_name") or "")
            remote_log, remote_log_rel = _command_log_path(root, "remote_ssh")
            remote_index = len(_ACTIVE_COMMAND_EVIDENCE) + 1
            remote_started_at = _command_utc_now()
            remote_start = time.monotonic()
            _live_command_event(index=remote_index, stage="REMOTE SSH", name=remote_name,
                                argv=remote_argv, status="QUEUE")
            _live_command_event(index=remote_index, stage="REMOTE SSH", name=remote_name,
                                argv=remote_argv, status="RUNNING", started_at=remote_started_at,
                                log_path=remote_log_rel)
            remote_stream = remote_log.open("wb") if remote_log is not None else None
            remote_stream_lock = threading.Lock()
            remote_written = [0]
            def on_remote_chunk(channel: str, chunk: bytes) -> None:
                with remote_stream_lock:
                    target = sys.stderr if channel == "stderr" else sys.stdout
                    try:
                        if hasattr(target, "buffer"):
                            target.buffer.write(chunk)
                            target.buffer.flush()
                        else:
                            target.write(chunk.decode("utf-8", errors="replace"))
                            target.flush()
                    except (BrokenPipeError, OSError):
                        pass
                    if remote_stream is not None:
                        remaining = max(0, MAX_COMMAND_LOG_BYTES - remote_written[0])
                        if remaining:
                            piece = chunk[:remaining]
                            remote_stream.write(piece)
                            remote_stream.flush()
                            remote_written[0] += len(piece)
            try:
                try:
                    ssh_result = run_remote_ssh(root, remote_node, dry_run=False,
                                                output_callback=on_remote_chunk)
                finally:
                    if remote_stream is not None:
                        remote_stream.close()
                result["remote_ssh"] = ssh_result
                rc = int(ssh_result.get("rc") or 0)
                _append_command_evidence(stage="REMOTE SSH", name=remote_name, argv=remote_argv,
                                         cwd="remote login", status="PASS" if rc == 0 else "FAIL",
                                         rc=rc, log_path=remote_log_rel,
                                         started_at=remote_started_at,
                                         elapsed_seconds=time.monotonic() - remote_start)
                _live_command_event(index=remote_index, stage="REMOTE SSH", name=remote_name,
                                    argv=remote_argv, status="PASS" if rc == 0 else "FAIL",
                                    rc=rc, log_path=remote_log_rel, started_at=remote_started_at,
                                    elapsed_seconds=time.monotonic() - remote_start)
                payload_diag = None if rc == 0 else {
                    "kind": "remote_ssh_execution_failed",
                    "message": "Saved-profile SSH command failed; see remote_ssh output",
                    "affected_paths": [],
                }
            except RemoteSSHError as exc:
                rc = 2
                _write_command_failure_console(remote_log, str(exc))
                _append_command_evidence(stage="REMOTE SSH", name=remote_name, argv=remote_argv,
                                         cwd="remote login", status="FAIL", rc=rc, log_path=remote_log_rel,
                                         error=str(exc), started_at=remote_started_at,
                                         elapsed_seconds=time.monotonic() - remote_start)
                _live_command_event(index=remote_index, stage="REMOTE SSH", name=remote_name,
                                    argv=remote_argv, status="FAIL", rc=rc,
                                    log_path=remote_log_rel, started_at=remote_started_at,
                                    elapsed_seconds=time.monotonic() - remote_start)
                payload_diag = {"kind": exc.kind, "message": str(exc), "affected_paths": []}
                print(f"ERROR: {exc}", file=sys.stderr)
        elif kind == "python":
            outcome = _execute_python(payload, root, timeout)
            rc = outcome.effective_rc
            payload_diag = None
            if outcome.lingering_descendants:
                payload_diag = {"kind": "patch_payload_lingering_descendants", "message": "Python PATCH left descendant processes after leader exit; descendants were terminated", "affected_paths": []}
                print("ERROR: Python PATCH left descendant processes after leader exit; descendants were terminated", file=sys.stderr)
            elif outcome.timed_out:
                payload_diag = {"kind": "patch_payload_timeout", "message": f"Python PATCH execution exceeded timeout_seconds={timeout}", "affected_paths": []}
                print(f"ERROR: Python PATCH timeout after {timeout}s", file=sys.stderr)
        else:
            if ops_data is None:
                ops_data = _read_json(payload, "PATCH_TOOL_OPS.json")
            patch_name = str((manifest.get("patch") or {}).get("id") or ops_data.get("patch_name") or source.stem)
            worker = Path(__file__).resolve().parent / "python_patch_ops_worker.py"
            worker_result = Path(temp_dir.name if temp_dir is not None else tempfile.gettempdir()) / f"ptv-ops-result-{os.getpid()}-{time.time_ns()}.json"
            outcome = _run_managed_process([
                sys.executable, str(worker), "--project-root", str(root),
                "--ops-json", str(payload), "--patch-name", patch_name, "--result", str(worker_result),
            ], cwd=root, timeout=timeout)
            rc = outcome.effective_rc
            payload_diag = None
            if outcome.lingering_descendants:
                payload_diag = {"kind": "patch_operation_lingering_descendants", "message": "OPS worker left descendant processes after leader exit; descendants were terminated", "affected_paths": []}
                print("ERROR: PATCH OPS worker left descendant processes; descendants were terminated", file=sys.stderr)
            worker_data: dict[str, object] = {}
            if worker_result.is_file():
                try:
                    loaded = json.loads(worker_result.read_text(encoding="utf-8"))
                    if isinstance(loaded, dict):
                        worker_data = loaded
                except Exception:
                    worker_data = {}
                try: worker_result.unlink()
                except OSError: pass
            if outcome.lingering_descendants:
                pass  # payload_diag already records the containment failure above.
            elif rc == 0 and os.environ.get("TASKDECK_PATCH_AGENT_RUNTIME_QUEUE") and (
                    worker_data.get("status") != "PASS"
                    or not isinstance(worker_data.get("stats"), dict)
                    or any(type(worker_data["stats"].get(key)) is not int or worker_data["stats"][key] < 0
                           for key in ("patched", "created", "unchanged"))):
                rc = 2
                payload_diag = {"kind": "private_ops_result_unconfirmed", "message": "OPS exit zero without valid structured worker result", "affected_paths": []}
                _PRIVATE_CHILD_SCOPE_UNCONFIRMED = True
            elif rc == 0:
                stats = worker_data.get("stats") if isinstance(worker_data.get("stats"), dict) else {}
                print(f"PATCH OPS: patched={stats.get('patched',0)} created={stats.get('created',0)} unchanged={stats.get('unchanged',0)}")
            elif outcome.timed_out:
                payload_diag = {"kind": "patch_operation_timeout", "message": f"OPS execution exceeded timeout_seconds={timeout}", "affected_paths": []}
                print(f"ERROR: PATCH OPS timeout after {timeout}s", file=sys.stderr)
            elif worker_data.get("kind") == "patch_failure":
                rel = str(worker_data.get("path") or "")
                msg = str(worker_data.get("message") or "OPS patch failure")
                synthetic = PatchFailure(rel, msg, expected=worker_data.get("expected") if isinstance(worker_data.get("expected"),str) else None, strategy=worker_data.get("strategy") if isinstance(worker_data.get("strategy"),str) else None)
                payload_diag = {"kind": _failure_kind_from_patch_failure(synthetic), "message": msg, "affected_paths": [rel] if rel else []}
                print(f"ERROR: {rel + ': ' if rel else ''}{msg}", file=sys.stderr)
            else:
                payload_diag = {"kind": str(worker_data.get("kind") or "patch_operation_failed"), "message": str(worker_data.get("message") or f"OPS worker failed rc={rc}"), "affected_paths": []}
                print(f"ERROR: {payload_diag['message']}", file=sys.stderr)
        if rc:
            partial = _partial_state(root, before_fp=before_fp, before_dirty=before_dirty, before_targets=before_targets, target_paths=target_paths)
            diagnosis = payload_diag or {"kind": "patch_payload_failed", "message": f"payload returned rc={rc}", "affected_paths": list(partial.get("changed_paths") or [])}
            if partial.get("detected") is True:
                print("!!! PARTIAL MODIFICATION DETECTED: project changed before PATCH failed !!!", file=sys.stderr)
                for rel in partial.get("changed_paths") or []:
                    print(f"  changed: {rel}", file=sys.stderr)
            elif partial.get("detected") is None:
                print("[PTV WARNING] PATCH failed but partial-modification state is unknown outside Git because no targets were declared.", file=sys.stderr)
            rollback_result = _maybe_rollback(
                root, preflight=preflight, rollback_temp=rollback_temp, rollback_snapshot=rollback_snapshot,
                before_fp=before_fp, before_dirty=before_dirty, before_targets=before_targets,
                target_paths=target_paths, trigger="payload_failure",
            )
            partial = _apply_rollback_result_to_failure(result, diagnosis, partial, rollback_result)
            partial = _apply_on_failure_commands(
                root, manifest, result, before_fp=before_fp, before_dirty=before_dirty,
                before_targets=before_targets, target_paths=target_paths, current_partial=partial,
            )
            print(f"RUN SUMMARY: FAIL | {source.name} rc={rc}", file=sys.stderr)
            return _finish_result(result, status="FAIL", rc=rc, stage="payload", diagnosis=diagnosis, partial=partial)

        record_timing("payload_and_optional_rollback_snapshot")
        payload_delta = _partial_state(
            root, before_fp=before_fp, before_dirty=before_dirty,
            before_targets=before_targets, target_paths=target_paths,
        )
        record_timing("git_and_target_delta")
        changed = False if kind in {"command_only", "manual_only", "remote_ssh_only"} else payload_delta.get("detected") is not False
        result["stage"] = "post_patch"
        post_report = _run_post_patch(root, manifest, changed=changed)
        if post_report is not None:
            result["post_patch"] = post_report
        record_timing("post_patch_commands")
        rc = int((post_report or {}).get("rc") or 0)
        if rc:
            partial = _partial_state(root, before_fp=before_fp, before_dirty=before_dirty, before_targets=before_targets, target_paths=target_paths)
            post_rows = post_report.get("commands") if isinstance(post_report, dict) else None
            failed_row = None
            if isinstance(post_rows, list):
                failed_row = next((row for row in reversed(post_rows) if isinstance(row, dict) and row.get("status") != "PASS"), None)
            if isinstance(failed_row, dict) and failed_row.get("error_kind") == "new_script_execution_forbidden":
                post_kind = "new_script_execution_forbidden"
                post_message = str(failed_row.get("error") or "PATCH created and attempted to execute its own script")
            elif isinstance(failed_row, dict) and failed_row.get("timed_out") is True:
                post_kind = "post_patch_timeout"
                post_message = f"post_patch command timed out (rc={rc})"
            elif isinstance(failed_row, dict) and failed_row.get("lingering_descendants") is True:
                post_kind = "post_patch_lingering_descendants"
                post_message = f"post_patch command left descendant processes (rc={rc})"
            else:
                post_kind = "post_patch_failed"
                post_message = f"post_patch returned rc={rc}"
            diagnosis = {"kind": post_kind, "message": post_message, "affected_paths": list(partial.get("changed_paths") or [])}
            if partial.get("detected") is True:
                print("!!! PARTIAL MODIFICATION DETECTED: patch payload changed project before validation failed !!!", file=sys.stderr)
            rollback_result = _maybe_rollback(
                root, preflight=preflight, rollback_temp=rollback_temp, rollback_snapshot=rollback_snapshot,
                before_fp=before_fp, before_dirty=before_dirty, before_targets=before_targets,
                target_paths=target_paths, trigger="post_patch_failure",
            )
            partial = _apply_rollback_result_to_failure(result, diagnosis, partial, rollback_result)
            partial = _apply_on_failure_commands(
                root, manifest, result, before_fp=before_fp, before_dirty=before_dirty,
                before_targets=before_targets, target_paths=target_paths, current_partial=partial,
            )
            print(f"RUN SUMMARY: FAIL | post_patch rc={rc}", file=sys.stderr)
            return _finish_result(result, status="FAIL", rc=rc, stage="post_patch", diagnosis=diagnosis, partial=partial)

        if isinstance(manifest.get("manual_execution"), dict):
            result["stage"] = "manual_execution"
            from python_patch_manual_workflow import run_manual_workflow
            patch_name = str((manifest.get("patch") or {}).get("id") or source.stem)
            manual_report = run_manual_workflow(root, manifest, patch_name)
            if manual_report is not None:
                result["manual_execution"] = manual_report
                manual_rc = int(manual_report.get("rc") or 0)
                if manual_rc:
                    partial = _partial_state(root, before_fp=before_fp, before_dirty=before_dirty, before_targets=before_targets, target_paths=target_paths)
                    diagnosis = {"kind":"manual_execution_failed" if manual_rc != 130 else "manual_execution_aborted", "message":f"manual_execution finished with status={manual_report.get('status')} rc={manual_rc}", "affected_paths":list(partial.get("changed_paths") or [])}
                    rollback_result = _maybe_rollback(
                        root, preflight=preflight, rollback_temp=rollback_temp, rollback_snapshot=rollback_snapshot,
                        before_fp=before_fp, before_dirty=before_dirty, before_targets=before_targets,
                        target_paths=target_paths, trigger="post_patch_failure",
                    )
                    partial = _apply_rollback_result_to_failure(result, diagnosis, partial, rollback_result)
                    partial = _apply_on_failure_commands(
                        root, manifest, result, before_fp=before_fp, before_dirty=before_dirty,
                        before_targets=before_targets, target_paths=target_paths, current_partial=partial,
                    )
                    print(f"RUN SUMMARY: FAIL | manual_execution rc={manual_rc}", file=sys.stderr)
                    return _finish_result(result, status="FAIL", rc=manual_rc, stage="manual_execution", diagnosis=diagnosis, partial=partial)

        result["stage"] = "validation"
        if no_validation:
            preflight["_resolved_validation_profiles"] = []
            preflight["_resolved_validation_rerun_policy"] = {"max_commands": 0, "on_timeout": False}
            result["validation_selection"] = {
                "status": "DISABLED_BY_CLI", "mode": "off",
                "changed_paths": [], "requested_profiles": [],
                "auto_profiles": [], "final_profiles": [], "matched_rules": [],
            }
        else:
            try:
                from python_patch_project_state import resolve_effective_validation_profiles
                # No need to rescan the whole Git tree when nothing has
                # modified source since payload_delta. Manual workflows and
                # post_patch commands can change files, so retain a fresh scan.
                intervening_commands = bool((post_report or {}).get("commands"))
                manual_actions = isinstance(manifest.get("manual_execution"), dict)
                validation_delta = (
                    _partial_state(
                        root, before_fp=before_fp, before_dirty=before_dirty,
                        before_targets=before_targets, target_paths=target_paths,
                    ) if intervening_commands or manual_actions else payload_delta
                )
                validation_profiles, selection_report = resolve_effective_validation_profiles(
                    root, manifest, list(validation_delta.get("changed_paths") or []), disabled=False
                )
                preflight["_resolved_validation_profiles"] = validation_profiles
                rerun_policy = selection_report.get("diagnostic_rerun") if isinstance(selection_report, dict) else None
                preflight["_resolved_validation_rerun_policy"] = rerun_policy if isinstance(rerun_policy, dict) else {"max_commands": 1, "on_timeout": False}
                result["validation_selection"] = selection_report
            except Exception as exc:
                partial = _partial_state(root, before_fp=before_fp, before_dirty=before_dirty, before_targets=before_targets, target_paths=target_paths)
                diagnosis = {
                    "kind": getattr(exc, "kind", "validation_selection_invalid"),
                    "message": f"validation selection failed after payload: {type(exc).__name__}: {exc}",
                    "affected_paths": list(partial.get("changed_paths") or []),
                }
                rollback_result = _maybe_rollback(
                    root, preflight=preflight, rollback_temp=rollback_temp, rollback_snapshot=rollback_snapshot,
                    before_fp=before_fp, before_dirty=before_dirty, before_targets=before_targets,
                    target_paths=target_paths, trigger="post_patch_failure",
                )
                partial = _apply_rollback_result_to_failure(result, diagnosis, partial, rollback_result)
                partial = _apply_on_failure_commands(
                    root, manifest, result, before_fp=before_fp, before_dirty=before_dirty,
                    before_targets=before_targets, target_paths=target_paths, current_partial=partial,
                )
                print(f"RUN SUMMARY: FAIL | validation selection: {exc}", file=sys.stderr)
                return _finish_result(result, status="FAIL", rc=2, stage="validation", diagnosis=diagnosis, partial=partial)
        record_timing("validation_selection")
        validation_report = _run_validation_profiles(root, preflight)
        record_timing("validation_profiles")
        if validation_report is not None:
            result["validation"] = validation_report
        rc = int((validation_report or {}).get("rc") or 0)
        if rc:
            partial = _partial_state(root, before_fp=before_fp, before_dirty=before_dirty, before_targets=before_targets, target_paths=target_paths)
            validation_rows = validation_report.get("profiles") if isinstance(validation_report, dict) else None
            failed_profile = None
            if isinstance(validation_rows, list):
                failed_profile = next((row for row in reversed(validation_rows) if isinstance(row, dict) and row.get("status") != "PASS"), None)
            if isinstance(failed_profile, dict) and failed_profile.get("error_kind") == "new_script_execution_forbidden":
                validation_kind = "new_script_execution_forbidden"
                validation_message = str(failed_profile.get("error") or "PATCH created and attempted to execute its own validation script")
            elif isinstance(failed_profile, dict) and failed_profile.get("timed_out") is True:
                validation_kind = "validation_profile_timeout"
                validation_message = f"trusted validation profile timed out (rc={rc})"
            elif isinstance(failed_profile, dict) and failed_profile.get("lingering_descendants") is True:
                validation_kind = "validation_profile_lingering_descendants"
                validation_message = f"trusted validation profile left descendant processes (rc={rc})"
            else:
                validation_kind = "validation_profile_failed"
                validation_message = f"trusted validation profile returned rc={rc}"
            diagnosis = {"kind": validation_kind, "message": validation_message, "affected_paths": list(partial.get("changed_paths") or [])}
            rollback_result = _maybe_rollback(
                root, preflight=preflight, rollback_temp=rollback_temp, rollback_snapshot=rollback_snapshot,
                before_fp=before_fp, before_dirty=before_dirty, before_targets=before_targets,
                target_paths=target_paths, trigger="post_patch_failure",
            )
            partial = _apply_rollback_result_to_failure(result, diagnosis, partial, rollback_result)
            partial = _apply_on_failure_commands(
                root, manifest, result, before_fp=before_fp, before_dirty=before_dirty,
                before_targets=before_targets, target_paths=target_paths, current_partial=partial,
            )
            print(f"RUN SUMMARY: FAIL | validation profile rc={rc}", file=sys.stderr)
            return _finish_result(result, status="FAIL", rc=rc, stage="validation", diagnosis=diagnosis, partial=partial)

        result["stage"] = "archive"
        try:
            if execution_source is None or input_sha is None:
                raise RuntimeError("executed PATCH snapshot is unavailable")
            archived, queue_lifecycle = _archive_success(root, source, execution_source, input_sha)
            result["queue_lifecycle"] = queue_lifecycle
        except Exception as exc:
            partial = _partial_state(root, before_fp=before_fp, before_dirty=before_dirty, before_targets=before_targets, target_paths=target_paths)
            diagnosis = {"kind": "archive_failed", "message": str(exc), "affected_paths": list(partial.get("changed_paths") or [])}
            print(f"ERROR: PATCH succeeded but queue archive failed: {exc}", file=sys.stderr)
            partial = _apply_on_failure_commands(
                root, manifest, result, before_fp=before_fp, before_dirty=before_dirty,
                before_targets=before_targets, target_paths=target_paths, current_partial=partial,
            )
            return _finish_result(result, status="FAIL", rc=3, stage="archive", diagnosis=diagnosis, partial=partial)
        print(f"[INFO] PATCH ARCHIVED: {native_queue_display_path(root, archived)}")
        if queue_lifecycle in {"replacement_restored"} or str(queue_lifecycle).startswith("replacement_preserved:"):
            print(
                f"[PTV v{VERSION} WARNING] queue input changed while PATCH was running; "
                "the exact executed package was archived and the replacement was kept for a later run.",
                file=sys.stderr,
            )
        record_timing("archive")
        print(f"RUN SUMMARY: PASS | {source.name}")
        # With no source-mutating follow-up commands, validation profiles or
        # manual actions, the already verified payload delta remains current.
        # Archive only publishes/moves the package, not project source.
        profiles_executed = bool((validation_report or {}).get("profiles"))
        has_followups = bool((post_report or {}).get("commands")) or isinstance(manifest.get("manual_execution"), dict)
        project_delta = (
            _partial_state(root, before_fp=before_fp, before_dirty=before_dirty,
                           before_targets=before_targets, target_paths=target_paths)
            if profiles_executed or has_followups else payload_delta
        )
        result["project_delta"] = project_delta
        if kind == "ops" and not profiles_executed and not has_followups:
            proof = _uce_post_state(root, manifest, ops_data, before_targets, target_paths, input_sha)
            if proof is not None:
                result["uce_post_state"] = proof
        record_timing("final_source_state")
        return _finish_result(
            result, status="PASS", rc=0, stage="complete",
            diagnosis={"kind": "none", "message": "PATCH completed", "affected_paths": []},
            partial={"detected": False, "changed_paths": [], "evidence": "not_applicable_on_success"},
        )
    except KeyboardInterrupt:
        signum = _ACTIVE_TERMINATION_SIGNAL or signal.SIGINT
        rc = 143 if signum == signal.SIGTERM else 130
        stage = str(result.get("stage") or "unknown")
        label = "SIGTERM" if signum == signal.SIGTERM else "Ctrl+C"
        print(f"INTERRUPTED by {label}", file=sys.stderr)
        diagnosis: dict[str, object] = {"kind": "interrupted", "message": label, "affected_paths": []}
        partial: dict[str, object] = {"detected": False, "changed_paths": [], "evidence": "interrupted_before_payload"}
        if stage in {"payload", "post_patch", "manual_execution", "validation", "archive"} and (target_paths or before_fp is not None):
            partial = _partial_state(
                root, before_fp=before_fp, before_dirty=before_dirty,
                before_targets=before_targets, target_paths=target_paths,
            )
            diagnosis["affected_paths"] = list(partial.get("changed_paths") or [])
        trigger = "payload_failure" if stage == "payload" else ("post_patch_failure" if stage in {"post_patch", "manual_execution", "validation"} else None)
        if trigger is not None:
            rollback_result = _maybe_rollback(
                root, preflight=preflight, rollback_temp=rollback_temp, rollback_snapshot=rollback_snapshot,
                before_fp=before_fp, before_dirty=before_dirty, before_targets=before_targets,
                target_paths=target_paths, trigger=trigger,
            )
            partial = _apply_rollback_result_to_failure(result, diagnosis, partial, rollback_result)
        return _finish_result(result, status="FAIL", rc=rc, stage=stage, diagnosis=diagnosis, partial=partial)
    except Exception as exc:
        stage = str(result.get("stage") or "unknown")
        print(f"ERROR: PATCH execution failed: {type(exc).__name__}: {exc}", file=sys.stderr)
        partial: dict[str, object] = {"detected": None, "changed_paths": [], "evidence": "internal_error_state_unknown"}
        execution_started = stage in {"payload", "post_patch", "manual_execution", "validation", "archive"}
        if execution_started and (target_paths or before_fp is not None):
            try:
                partial = _partial_state(
                    root, before_fp=before_fp, before_dirty=before_dirty,
                    before_targets=before_targets, target_paths=target_paths,
                )
            except Exception:
                partial = {"detected": None, "changed_paths": [], "evidence": "internal_error_partial_recompute_failed"}
        diagnosis = {
            "kind": "internal_error",
            "message": f"{type(exc).__name__}: {exc}",
            "affected_paths": list(partial.get("changed_paths") or []),
        }
        # An unexpected exception after source execution began is still a PATCH
        # failure. Preserve the same recovery semantics as an ordinary payload /
        # post-validation failure, then run failure-only commands. Preflight and
        # package errors deliberately never reach this branch with execution_started.
        trigger = "payload_failure" if stage == "payload" else ("post_patch_failure" if stage in {"post_patch", "manual_execution", "validation"} else None)
        if trigger is not None:
            try:
                rollback_result = _maybe_rollback(
                    root, preflight=preflight, rollback_temp=rollback_temp, rollback_snapshot=rollback_snapshot,
                    before_fp=before_fp, before_dirty=before_dirty, before_targets=before_targets,
                    target_paths=target_paths, trigger=trigger,
                )
                partial = _apply_rollback_result_to_failure(result, diagnosis, partial, rollback_result)
            except Exception as rollback_exc:
                result["rollback"] = {"status": "FAIL", "error": f"{type(rollback_exc).__name__}: {rollback_exc}"}
                diagnosis["rollback_status"] = "FAIL"
                partial = {"detected": None, "changed_paths": list(partial.get("changed_paths") or []), "evidence": "internal_error_rollback_failed_state_unknown"}
        if execution_started:
            try:
                partial = _apply_on_failure_commands(
                    root, manifest, result, before_fp=before_fp, before_dirty=before_dirty,
                    before_targets=before_targets, target_paths=target_paths, current_partial=partial,
                )
            except KeyboardInterrupt:
                raise
            except Exception as failure_exc:
                result["on_failure"] = {"status": "FAIL", "rc": 2, "error": f"{type(failure_exc).__name__}: {failure_exc}"}
                partial = {"detected": None, "changed_paths": list(partial.get("changed_paths") or []), "evidence": "internal_error_on_failure_failed_state_unknown"}
        return _finish_result(result, status="FAIL", rc=2, stage=stage, diagnosis=diagnosis, partial=partial)
    finally:
        _ACTIVE_SCRIPT_ORIGIN_GUARD = None
        _ACTIVE_COMMAND_LOG_DIR = None
        _release_project_mutation_lock(mutation_lock)
        if rollback_temp is not None:
            rollback_temp.cleanup()
        if temp_dir is not None:
            temp_dir.cleanup()
        if input_temp is not None:
            input_temp.cleanup()

def _paths(root: Path) -> int:
    print(f"Project root : {root}")
    print(f"Patch folder : {root / 'patchs'}")
    print(f"Patched files: {root / 'patchs' / 'patched'}")
    print(f"Tools folder : {root / 'tools'}")
    print(f"Patch helper : {Path(__file__).resolve().parent / 'python_patch_utils.py'}")
    return 0


def main(argv: list[str] | None = None) -> int:
    for managed_signal in (getattr(signal, "SIGTERM", None), getattr(signal, "SIGBREAK", None)):
        if managed_signal is None:
            continue
        try:
            signal.signal(managed_signal, _sigterm_as_interrupt)
        except (ValueError, OSError):
            pass
    args = list(sys.argv[1:] if argv is None else argv)
    if not args:
        print("ERROR: normal interactive use is ./tools/run_python_patches.sh with no arguments", file=sys.stderr)
        return 2
    if args[0] in {"version", "--version"}:
        print(VERSION); return 0
    if args[0] == "paths":
        root = Path.cwd().resolve(); return _paths(root)
    if args[0] == "health-search":
        from python_patch_health import run_search_health
        return run_search_health(Path.cwd().resolve(), compact=False)
    if args[0] in {"help", "--help", "-h"}:
        print("Python Patch Tool self-contained core. Normal use: ./tools/run_python_patches.sh")
        print("Interactive selector supports inspect/dry-run with key i. Direct validator: validate --patch <package>. Read-only diff preview: preview --patch <package>.")
        print("Search discovery self-test: ./tools/run_python_patches.sh health-search")
        return 0

    inspect_mode = False
    validate_mode = False
    preview_mode = False
    if args and args[0] in {"inspect", "validate", "preview"}:
        inspect_mode = args[0] == "inspect"
        validate_mode = args[0] == "validate"
        preview_mode = args[0] == "preview"
        args = args[1:]

    ap = argparse.ArgumentParser(add_help=False)
    ap.add_argument("--patch")
    ap.add_argument("--transaction", default="off")
    ap.add_argument("--no-validation", action="store_true")
    ns, unknown = ap.parse_known_args(args)
    if unknown:
        print(f"ERROR: unsupported self-contained runner argument(s): {' '.join(unknown)}", file=sys.stderr)
        return 2
    if ns.transaction != "off":
        print("ERROR: SANDBOX/worktree transaction modes are permanently unsupported; use --transaction off", file=sys.stderr)
        return 2
    if not ns.patch:
        print("ERROR: --patch is required for PATCH execution/inspect/validate/preview", file=sys.stderr)
        return 2
    root = Path.cwd().resolve()
    raw = Path(ns.patch)
    source = raw if raw.is_absolute() else root / raw
    private = exact_agent_runtime_queue(root)
    if private is not None and source != private / os.environ.get("TASKDECK_PATCH_AGENT_EXACT_NAME"):
        print("ERROR: private runtime requires exact approved input", file=sys.stderr)
        return 2
    if private is None and source.name.upper().startswith("PATCH_CLEAR_TEXT_TASKDECK_PRIVATE_AGENT_") and source.name.lower().endswith("_vault3.zip"):
        print("ERROR: vault3 cannot execute through a legacy queue", file=sys.stderr)
        return 2
    if inspect_mode:
        return _inspect_patch(root, source, verb="INSPECT")
    if validate_mode:
        return _inspect_patch(root, source, verb="VALIDATE")
    if preview_mode:
        return _preview_patch(root, source)
    return _execute_patch(root, source, no_validation=bool(ns.no_validation))


if __name__ == "__main__":
    raise SystemExit(main())
