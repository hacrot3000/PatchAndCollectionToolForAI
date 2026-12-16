#!/usr/bin/env python3
from __future__ import annotations

import argparse
import hashlib
import json
import os
import re
import select
import signal
import stat
import subprocess
import sys
import tarfile
import tempfile
import textwrap
import time
import shutil
from itertools import islice
from functools import wraps
from contextlib import ExitStack
from datetime import datetime, timezone, timedelta
import unicodedata
import zipfile
from dataclasses import dataclass
from pathlib import Path, PurePosixPath

from python_patch_collect_schema import CollectSchemaError, validate_request_data, load_schema
from python_patch_collect_handoff import inspect_database_select_items, summarize_database_select
from python_patch_health import print_health
from python_patch_project_state import (
    update_patch_ledger, ledger_id_reuse, disk_preflight, load_project_config,
    ensure_project_identity, identity_ai_instructions,
    check_private_crash_fence, begin_private_crash_fence, finish_private_crash_fence,
    private_crash_fence_review, release_reviewed_private_crash_fence, ProjectStateError,
)
from python_patch_batch import (
    BatchPlanError, PatchMeta, load_patch_meta, topo_order,
    validate_previous_failure_declaration, transaction_compatibility, snapshot_targets,
    restore_targets, snapshot_package_bytes, requeue_packages, capture_compare_snapshot,
    build_diff_artifact, stable_package_sha256, analyze_static_conflicts,
    exact_agent_runtime_queue, native_queue_package,
)

try:
    import termios
    import tty
except Exception:
    termios = tty = None

try:
    import msvcrt
except Exception:
    msvcrt = None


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
RUNTIME_LIB_DIR = Path(__file__).resolve().parent
RUNTIME_ROOT = RUNTIME_LIB_DIR.parent

MAX_COLLECT_REQUEST_JSON_BYTES = 1024 * 1024
MAX_PATCH_MARKER_BYTES = 1024 * 1024
MAX_PATCH_MARKER_FILES = 8
COLLECT_JSON_RE = re.compile(r"^CODE_COLLECTION_REQUEST(?:_[A-Za-z0-9._-]+)?\.json$", re.I)
PATCH_PY_RE = re.compile(r"^patch_.*\.py$", re.I)
PATCH_MARKERS = (b"python_patch_utils", b"run_patch", b"PATCH_NAME")
_ANSI_RE = re.compile(
    r"(?:\x1B\][^\x07]*(?:\x07|\x1B\\))"
    r"|(?:\x1B\[[0-?]*[ -/]*[@-~])"
    r"|(?:\x1B[@-_])"
)


@dataclass(frozen=True)
class QueueItem:
    name: str
    kind: str
    detail: str = ""


class QueueSafetyError(RuntimeError):
    pass


@dataclass(frozen=True)
class LocalDuplicate:
    item: QueueItem
    history_name: str
    sha256: str
    ignored_name: str = ""


@dataclass(frozen=True)
class SessionDuplicate:
    item: QueueItem
    canonical_name: str
    sha256: str
    removed: bool


_LAST_EXECUTION_DETAILS: list[dict[str, object]] = []
_ACTIVE_RUN_ID: str | None = None
_ACTIVE_LIVE_STATUS_PANEL = None


class _PatchChildSignal(BaseException):
    def __init__(self, signum: int):
        super().__init__(signum)
        self.signum = int(signum)


def _raise_patch_child_signal(signum, _frame):
    raise _PatchChildSignal(int(signum))


def _windows_taskkill_tree(proc: subprocess.Popen, *, force: bool) -> None:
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


def _forward_patch_signal(proc: subprocess.Popen, signum: int) -> None:
    if proc.poll() is not None:
        return
    try:
        if os.name != "nt":
            os.killpg(proc.pid, signum)
        else:
            if signum == getattr(signal, "SIGKILL", -999):
                _windows_taskkill_tree(proc, force=True)
                return
            ctrl_break = getattr(signal, "CTRL_BREAK_EVENT", None)
            if ctrl_break is not None and signum in {getattr(signal, "SIGINT", 2), getattr(signal, "SIGTERM", 15)}:
                try:
                    proc.send_signal(ctrl_break)
                    return
                except Exception:
                    pass
            _windows_taskkill_tree(proc, force=False)
    except (ProcessLookupError, OSError):
        pass

MAX_PATCH_CAPTURE_BYTES = 8 * 1024 * 1024
MAX_HANDOFF_SOURCE_FILE_BYTES = 32 * 1024 * 1024
MAX_HANDOFF_SOURCE_TOTAL_BYTES = 128 * 1024 * 1024
MAX_HANDOFF_SOURCE_FILES = 256
MAX_HANDOFF_SCAN_FILES = 25000
MAX_HANDOFF_REFERENCE_TEXT_BYTES = 1024 * 1024
MAX_HANDOFF_DETAIL_LOG_BYTES = 64 * 1024 * 1024
MAX_HANDOFF_LOG_EVIDENCE_BYTES = 32 * 1024 * 1024
_LOCAL_DB_PROFILE_REL_PATHS = {
    "tools/db_profiles.local.json",
    ".python_patch_tool/db_profiles.local.json",
}
_DB_PROFILE_ENV = "PTV_DB_PROFILES_FILE"
_HANDOFF_SCAN_SKIP_DIRS = {
    ".git", "node_modules", ".venv", "venv", "__pycache__", "build", "dist",
    "artifacts", "patchs", ".idea", ".vscode",
}
_HANDOFF_SOURCE_SUFFIXES = {
    ".py", ".pyi", ".c", ".h", ".cc", ".hh", ".cpp", ".hpp", ".cxx", ".hxx",
    ".m", ".mm", ".java", ".kt", ".kts", ".swift", ".go", ".rs", ".cs",
    ".js", ".jsx", ".ts", ".tsx", ".vue", ".svelte", ".php", ".rb", ".lua",
    ".sh", ".bash", ".zsh", ".fish", ".ps1", ".bat", ".cmd", ".sql", ".proto",
    ".html", ".htm", ".css", ".scss", ".sass", ".less", ".xml", ".json", ".json5",
    ".yaml", ".yml", ".toml", ".ini", ".cfg", ".conf", ".properties", ".gradle",
}
RUN_HISTORY_LIMIT = 30


def _utc_now() -> str:
    return datetime.now(timezone.utc).isoformat()


def _safe_slug(value: str, limit: int = 80) -> str:
    text = re.sub(r"[^A-Za-z0-9._-]+", "_", str(value)).strip("._-")
    return text[:limit] or "run"


def _sync_state_directory(path: Path) -> None:
    fd = os.open(path, os.O_RDONLY | getattr(os, "O_DIRECTORY", 0))
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


def _atomic_json(path: Path, data: dict[str, object]) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    fd, name = tempfile.mkstemp(prefix=".ptv-json-", suffix=".tmp", dir=path.parent)
    os.close(fd)
    temp = Path(name)
    try:
        with temp.open("w", encoding="utf-8") as stream:
            stream.write(json.dumps(data, ensure_ascii=False, indent=2) + "\n")
            if _agent_exact_queue_name().endswith("_vault3.zip"):
                stream.flush()
                os.fsync(stream.fileno())
        os.replace(temp, path)
        if _agent_exact_queue_name().endswith("_vault3.zip"):
            _sync_state_directory(path.parent)
    finally:
        try: temp.unlink()
        except FileNotFoundError: pass


def _reject_duplicate_json_pairs(pairs):
    out = {}
    for key, value in pairs:
        if key in out:
            raise ValueError(f"duplicate JSON key: {key}")
        out[key] = value
    return out


def _load_json(path: Path) -> dict[str, object] | None:
    try:
        data = json.loads(path.read_text(encoding="utf-8"), object_pairs_hook=_reject_duplicate_json_pairs)
        return data if isinstance(data, dict) else None
    except Exception:
        return None


def _project_mutation_lock_key(root: Path) -> str:
    return hashlib.sha256(str(root.resolve()).encode("utf-8", errors="surrogateescape")).hexdigest()[:32]


def _safe_lock_directory(path: Path) -> Path:
    """Create/validate a real private lock directory without accepting links."""
    if path.exists() or path.is_symlink():
        st = path.lstat()
        attrs = getattr(st, "st_file_attributes", 0)
        reparse = bool(attrs & getattr(stat, "FILE_ATTRIBUTE_REPARSE_POINT", 0x400))
        if stat.S_ISLNK(st.st_mode) or reparse or not stat.S_ISDIR(st.st_mode):
            raise QueueSafetyError(f"unsafe mutation lock directory: {path}")
    else:
        try:
            path.mkdir(mode=0o700, exist_ok=False)
        except FileExistsError:
            return _safe_lock_directory(path)
    return path


def _project_mutation_lock_path(root: Path, *, lock_name: str = "mutation.lock") -> Path:
    top = _safe_lock_directory(Path(tempfile.gettempdir()) / "python_patch_tool_locks")
    base = _safe_lock_directory(top / _project_mutation_lock_key(root))
    return base / lock_name


def _open_mutation_lock_file(path: Path):
    if path.exists() or path.is_symlink():
        st = path.lstat()
        attrs = getattr(st, "st_file_attributes", 0)
        reparse = bool(attrs & getattr(stat, "FILE_ATTRIBUTE_REPARSE_POINT", 0x400))
        if stat.S_ISLNK(st.st_mode) or reparse or not stat.S_ISREG(st.st_mode):
            raise QueueSafetyError(f"unsafe mutation lock file: {path}")
    flags = os.O_RDWR | os.O_CREAT | getattr(os, "O_BINARY", 0) | getattr(os, "O_CLOEXEC", 0) | getattr(os, "O_NOFOLLOW", 0)
    try:
        fd = os.open(path, flags, 0o600)
    except OSError as exc:
        raise QueueSafetyError(f"cannot safely open mutation lock file: {path}: {type(exc).__name__}") from exc
    try:
        st = os.fstat(fd)
        attrs = getattr(st, "st_file_attributes", 0)
        reparse = bool(attrs & getattr(stat, "FILE_ATTRIBUTE_REPARSE_POINT", 0x400))
        if not stat.S_ISREG(st.st_mode) or reparse:
            raise QueueSafetyError(f"mutation lock descriptor is not a regular file: {path}")
        return os.fdopen(fd, "r+b")
    except Exception:
        os.close(fd)
        raise


def _acquire_batch_mutation_lock(root: Path, *, lock_name: str = "mutation.lock", nonblocking: bool = False):
    """Own the runner mutation lock or the independent short state-write lock."""
    path = _project_mutation_lock_path(root, lock_name=lock_name)
    fh = _open_mutation_lock_file(path)
    try:
        fh.seek(0, os.SEEK_END)
        if fh.tell() == 0:
            fh.write(b"0")
            fh.flush()
        fh.seek(0)
        started = time.monotonic()
        if os.name == "nt":
            if msvcrt is None:
                raise RuntimeError("native Windows file locking is unavailable")
            msvcrt.locking(fh.fileno(), msvcrt.LK_LOCK, 1)
        else:
            import fcntl
            fcntl.flock(fh.fileno(), fcntl.LOCK_EX | (fcntl.LOCK_NB if nonblocking else 0))
        token = os.urandom(24).hex()
        fh.seek(0)
        fh.truncate(0)
        fh.write(token.encode("ascii"))
        fh.flush()
        try: os.fsync(fh.fileno())
        except OSError: pass
        waited = time.monotonic() - started
        if waited >= 0.25:
            print(f"BATCH MUTATION LOCK: acquired after waiting {waited:.1f}s for another PATCH process")
        return fh, _project_mutation_lock_key(root), token
    except Exception:
        fh.close()
        raise


def _release_batch_mutation_lock(fh) -> None:
    if fh is None:
        return
    try:
        try:
            fh.seek(0); fh.truncate(0); fh.write(b"0"); fh.flush()
        except OSError:
            pass
        fh.seek(0)
        if os.name == "nt":
            if msvcrt is not None:
                msvcrt.locking(fh.fileno(), msvcrt.LK_UNLCK, 1)
        else:
            import fcntl
            fcntl.flock(fh.fileno(), fcntl.LOCK_UN)
    finally:
        fh.close()


def _restore_batch_mutation_env(previous: tuple[str | None, str | None]) -> None:
    old_key, old_token = previous
    for name, value in (("PTV_PARENT_MUTATION_LOCK_KEY", old_key), ("PTV_PARENT_MUTATION_LOCK_TOKEN", old_token)):
        if value is None:
            os.environ.pop(name, None)
        else:
            os.environ[name] = value


def _artifact_run_root(root: Path) -> Path:
    cur = root.resolve(strict=True)
    for part in ("artifacts", "patch_tool"):
        nxt = cur / part
        if nxt.exists() or nxt.is_symlink():
            st = nxt.lstat()
            attrs = getattr(st, "st_file_attributes", 0)
            reparse = bool(attrs & getattr(stat, "FILE_ATTRIBUTE_REPARSE_POINT", 0x400))
            if stat.S_ISLNK(st.st_mode) or reparse or not stat.S_ISDIR(st.st_mode):
                raise QueueSafetyError(f"unsafe artifact directory component: {nxt}")
        else:
            try:
                nxt.mkdir(exist_ok=False)
            except FileExistsError:
                st = nxt.lstat()
                attrs = getattr(st, "st_file_attributes", 0)
                reparse = bool(attrs & getattr(stat, "FILE_ATTRIBUTE_REPARSE_POINT", 0x400))
                if stat.S_ISLNK(st.st_mode) or reparse or not stat.S_ISDIR(st.st_mode):
                    raise ValueError(f"unsafe directory component created concurrently: {nxt}")
        cur = nxt
    return cur


def _existing_artifact_subdir_readonly(root: Path, *parts: str) -> Path | None:
    """Return an existing artifact directory without creating any state.

    Read-only views such as HISTORY must not materialize artifacts/patch_tool on
    an otherwise untouched project.  The traversal keeps the same symlink /
    reparse / non-directory fail-closed policy as the mutating helpers.
    """
    cur = root.resolve(strict=True)
    for part in ("artifacts", "patch_tool", *parts):
        if not part or part in {".", ".."} or "/" in part or "\\" in part:
            raise QueueSafetyError(f"unsafe artifact subdirectory name: {part!r}")
        nxt = cur / part
        if not (nxt.exists() or nxt.is_symlink()):
            return None
        st = nxt.lstat()
        attrs = getattr(st, "st_file_attributes", 0)
        reparse = bool(attrs & getattr(stat, "FILE_ATTRIBUTE_REPARSE_POINT", 0x400))
        if stat.S_ISLNK(st.st_mode) or reparse or not stat.S_ISDIR(st.st_mode):
            raise QueueSafetyError(f"unsafe artifact subdirectory component: {nxt}")
        cur = nxt
    return cur


# TASKDECK_PRIVATE_HISTORY_V1
def _run_evidence_root(root: Path) -> Path:
    return exact_agent_runtime_queue(root) or root


def _artifact_reference(root: Path, path: Path) -> str:
    return path.relative_to(_run_evidence_root(root)).as_posix()


def _artifact_subdir(root: Path, *parts: str) -> Path:
    private = exact_agent_runtime_queue(root)
    if private is not None and parts and parts[0] in {"runs", "history", "fail_handoffs"}:
        cur = private
        parts = ("artifacts", "patch_tool", *parts)
    else:
        cur = _artifact_run_root(root)
    for part in parts:
        if not part or part in {".", ".."} or "/" in part or "\\" in part:
            raise QueueSafetyError(f"unsafe artifact subdirectory name: {part!r}")
        nxt = cur / part
        if nxt.exists() or nxt.is_symlink():
            st = nxt.lstat()
            attrs = getattr(st, "st_file_attributes", 0)
            reparse = bool(attrs & getattr(stat, "FILE_ATTRIBUTE_REPARSE_POINT", 0x400))
            if stat.S_ISLNK(st.st_mode) or reparse or not stat.S_ISDIR(st.st_mode):
                raise QueueSafetyError(f"unsafe artifact subdirectory component: {nxt}")
        else:
            try:
                nxt.mkdir(exist_ok=False)
            except FileExistsError:
                st = nxt.lstat()
                attrs = getattr(st, "st_file_attributes", 0)
                reparse = bool(attrs & getattr(stat, "FILE_ATTRIBUTE_REPARSE_POINT", 0x400))
                if stat.S_ISLNK(st.st_mode) or reparse or not stat.S_ISDIR(st.st_mode):
                    raise QueueSafetyError(f"unsafe artifact subdirectory created concurrently: {nxt}")
        cur = nxt
    return cur


def _batch_run_dir(root: Path, run_id: str) -> Path:
    return _artifact_subdir(root, "runs", _safe_slug(run_id, 96))


def _batch_item_log_path(root: Path, run_id: str | None, index: int, item: QueueItem) -> Path | None:
    if not run_id:
        return None
    return _batch_run_dir(root, run_id) / "items" / f"{index:03d}_{_safe_slug(item.name, 96)}.log"


def _load_previous_run(root: Path) -> dict[str, object] | None:
    return _load_json(_artifact_run_root(root) / "LAST_RUN.json")


def _serialized_state_write(fn):
    # Do not hold the source mutation lock for metadata-only writes, and
    # never hold this lock while starting a runner or waiting for selection.
    # All registry RMW paths must take this same cross-process lock.
    @wraps(fn)
    def locked(root: Path, *args, **kwargs):
        lock, _, _ = _acquire_batch_mutation_lock(root, lock_name="state.lock")
        try:
            return fn(root, *args, **kwargs)
        finally:
            _release_batch_mutation_lock(lock)
    return locked


def _unresolved_registry_path(root: Path) -> Path:
    return _artifact_run_root(root) / "UNRESOLVED_FAILURES.json"


def _failure_identity(row: dict[str, object]) -> tuple[str, str, str, str]:
    """Stable unresolved-work identity for PATCH and COLLECT rows.

    PATCH keeps patch.id + immutable package SHA. COLLECT uses the immutable
    request SHA captured before the collector may archive the request. Older
    COLLECT history without SHA is filename-compatible only during migration.
    """
    kind = str(row.get("kind") or "PATCH").upper()
    result = row.get("patch_result") if isinstance(row.get("patch_result"), dict) else {}
    mp = result.get("manifest_patch") if isinstance(result.get("manifest_patch"), dict) else {}
    patch_id = row.get("patch_id") or mp.get("id") or ""
    if kind == "COLLECT":
        sha = row.get("request_sha256") or ""
        patch_id = ""
    else:
        sha = result.get("patch_sha256") or ""
    name = row.get("name") or ""
    return kind, str(patch_id), str(sha).lower(), str(name)


def _load_unresolved_registry(root: Path) -> dict[str, object]:
    path = _unresolved_registry_path(root)
    if not path.exists() and not path.is_symlink():
        return {"format":"python-patch-tool-unresolved-failures","format_version":1,"tool_version":VERSION,"entries":[]}
    if path.is_symlink() or not path.is_file():
        raise QueueSafetyError("unsafe unresolved-failure registry")
    data = _load_json(path)
    if (not isinstance(data, dict) or data.get("format") != "python-patch-tool-unresolved-failures"
            or data.get("format_version") != 1 or not isinstance(data.get("entries"), list)
            or any(not isinstance(entry, dict) or not isinstance(entry.get("row"), dict) for entry in data["entries"])):
        raise QueueSafetyError("invalid unresolved-failure registry; preserve existing evidence")
    return data


def _unresolved_failure_rows(root: Path) -> list[dict[str, object]]:
    data = _load_unresolved_registry(root)
    out: list[dict[str, object]] = []
    for entry in data.get("entries") or []:
        if not isinstance(entry, dict) or entry.get("resolved") is True:
            continue
        row = entry.get("row")
        if isinstance(row, dict):
            out.append(dict(row))
    return out


def _planning_previous(root: Path, previous: dict[str, object] | None) -> dict[str, object] | None:
    """Return the failure state the dependency planner must enforce.

    LAST_RUN is only the most recent invocation.  An older unresolved failure must
    remain a predecessor constraint even after an unrelated PASS/IDLE run replaces
    LAST_RUN; otherwise a successor could bypass batch.previous_failure by simply
    opening the normal queue.  Keep ordinary LAST_RUN failure semantics intact and
    synthesize the smallest compatible failure report only when the registry is the
    sole source of unresolved state.
    """
    if isinstance(previous, dict) and previous.get("status") == "FAIL":
        return previous
    rows = [row for row in _unresolved_failure_rows(root) if str(row.get("kind") or "PATCH").upper() == "PATCH"]
    if not rows:
        return previous
    row = dict(rows[-1])
    name = str(row.get("name") or "")
    return {
        "format": "python-patch-tool-planning-previous",
        "format_version": 1,
        "tool_version": VERSION,
        "status": "FAIL",
        "failed_item": name or None,
        "results": [row],
        "source": "UNRESOLVED_FAILURES.json",
    }


@_serialized_state_write
def _resolve_registry_rows(root: Path, rows: list[dict[str, object]], reason: str) -> None:
    if not rows:
        return
    data = _load_unresolved_registry(root)
    ids = {_failure_identity(row) for row in rows}
    changed = False
    now = _utc_now()
    for entry in data.get("entries") or []:
        if not isinstance(entry, dict) or entry.get("resolved") is True:
            continue
        row = entry.get("row") if isinstance(entry.get("row"), dict) else {}
        # A v3 predecessor is resolved only by its exact private successor.
        if str(row.get("name") or "").endswith("_vault3.zip") and _agent_private_queue_name(row.get("name")):
            continue
        if _failure_identity(row) in ids:
            entry["resolved"] = True
            entry["resolved_at"] = now
            entry["resolution"] = reason
            changed = True
    if changed:
        data["tool_version"] = VERSION
        _atomic_json(_unresolved_registry_path(root), data)


def _resolve_registry_previous_action(root: Path, action: dict[str, object] | None) -> None:
    if not isinstance(action, dict) or action.get("action") != "delete" or action.get("result") not in {"moved_to_ignore", "already_absent"}:
        return
    patch_id = str(action.get("patch_id") or "")
    patch_file = str(action.get("patch_file") or "")
    expected_sha = str(action.get("patch_sha256") or "").lower()
    data = _load_unresolved_registry(root)
    rows: list[dict[str, object]] = []
    for entry in data.get("entries") or []:
        if not isinstance(entry, dict) or entry.get("resolved") is True:
            continue
        row = entry.get("row") if isinstance(entry.get("row"), dict) else {}
        kind, pid, sha, name = _failure_identity(row)
        if kind != "PATCH":
            continue
        if expected_sha:
            identity_match = sha == expected_sha and (
                (patch_id and pid == patch_id)
                or (not patch_id and patch_file and name == patch_file)
            )
        else:
            # Without package SHA, never resolve multiple entries by patch_id
            # alone.  Exact logical filename is the narrowest safe fallback.
            identity_match = bool(patch_file and name == patch_file and (not patch_id or pid == patch_id))
        if identity_match:
            rows.append(row)
    _resolve_registry_rows(root, rows, "superseded_by_previous_failure_delete")



# TASKDECK_PRIVATE_SUCCESSOR_V1
def _private_successor_binding(root: Path) -> dict[str, object] | None:
    directory = exact_agent_runtime_queue(root)
    if directory is None:
        return None
    binding = directory / "successor.json"
    if not binding.exists() and not binding.is_symlink():
        return None
    if binding.is_symlink() or not binding.is_file() or binding.stat().st_size > 4096 or binding.stat().st_mode & 0o077:
        raise BatchPlanError("unsafe private successor binding", kind="private_predecessor_review_required")
    data = _load_json(binding)
    name = _agent_exact_queue_name()
    digest = os.environ.get("TASKDECK_PATCH_AGENT_EXACT_SHA256")
    if not isinstance(data, dict) or data.get("version") != 1 or data.get("successor_name") != name or data.get("successor_sha256") != digest:
        raise BatchPlanError("private successor binding mismatch", kind="private_predecessor_review_required")
    prior = data.get("predecessor_name")
    if (not isinstance(prior, str) or not re.fullmatch(r"PATCH_CLEAR_TEXT_TASKDECK_PRIVATE_AGENT_[0-9a-f]{32}_[0-9a-f]{32}_vault3\.zip", prior)
            or not isinstance(name, str) or prior == name or prior.rsplit("_", 2)[0] != name.rsplit("_", 2)[0]
            or not re.fullmatch(r"[0-9a-f]{64}", str(data.get("predecessor_sha256") or ""))
            or not re.fullmatch(r"[A-Za-z0-9_.-]{1,64}", str(data.get("predecessor_run_id") or ""))):
        raise BatchPlanError("invalid private predecessor identity", kind="private_predecessor_review_required")
    return data


def _private_successor_entry(entries: list[dict[str, object]], binding: dict[str, object]) -> dict[str, object]:
    # A name match alone is insufficient. No cross-run, cross-package,
    # resolved, rolled-back or requeued predecessor is eligible.
    matches = [entry for entry in entries if isinstance(entry, dict)
               and isinstance(entry.get("row"), dict)
               and _failure_identity(entry["row"])[3] == binding["predecessor_name"]]
    if len(matches) != 1:
        raise BatchPlanError("private predecessor registry identity ambiguous", kind="private_predecessor_review_required")
    entry = matches[0]
    row = entry["row"]
    kind, _, sha, _ = _failure_identity(row)
    if (kind != "PATCH" or sha != binding["predecessor_sha256"] or entry.get("resolved") is True
            or entry.get("last_run_id") != binding["predecessor_run_id"]
            or row.get("status") not in {"FAIL", "PREFLIGHT_FAIL", "INCOMPLETE"}
            or row.get("batch_rolled_back") or row.get("requeued_as")):
        raise BatchPlanError("private predecessor registry changed", kind="private_predecessor_review_required")
    return entry


def _private_successor_pass(root: Path, report: dict[str, object], entries: list[dict[str, object]]) -> None:
    binding = _private_successor_binding(root)
    if binding is None or report.get("status") != "PASS":
        return
    name = binding["successor_name"]
    rows = report.get("results")
    if (report.get("selected") != [name] or report.get("execution_order") != [name]
            or not isinstance(rows, list) or len(rows) != 1 or not isinstance(rows[0], dict)):
        return
    row = rows[0]
    kind, _, sha, actual = _failure_identity(row)
    if (kind != "PATCH" or actual != name or sha != binding["successor_sha256"]
            or row.get("status") != "PASS" or row.get("rc") != 0
            or row.get("batch_rolled_back") or row.get("requeued_as")):
        return
    directory = exact_agent_runtime_queue(root)
    archive = directory / "patched" / name
    if archive.parent.is_symlink() or not archive.parent.is_dir() or stable_package_sha256(archive) != sha:
        raise BatchPlanError("private successor archive not verified", kind="private_predecessor_review_required")
    entry = _private_successor_entry(entries, binding)
    entry["resolved"] = True
    entry["resolved_at"] = _utc_now()
    entry["resolution"] = "private_successor_pass"
    entry["successor_run_id"] = report.get("run_id")
    entry["successor_sha256"] = sha

@_serialized_state_write
def _update_unresolved_registry(root: Path, report: dict[str, object]) -> None:
    data = _load_unresolved_registry(root)
    entries = [x for x in (data.get("entries") or []) if isinstance(x, dict)]
    now = _utc_now()
    current_rows = [
        x for x in (report.get("results") or [])
        if isinstance(x, dict) and str(x.get("kind") or "PATCH").upper() in {"PATCH", "COLLECT"}
    ]

    # A successful run resolves an older failure only for the exact same
    # logical package bytes (SHA-bound identity), not patch.id reuse alone.
    for row in current_rows:
        if str(row.get("status") or "") != "PASS":
            continue
        kind, pid, sha, name = _failure_identity(row)
        for entry in entries:
            if entry.get("resolved") is True:
                continue
            old = entry.get("row") if isinstance(entry.get("row"), dict) else {}
            okind, opid, osha, oname = _failure_identity(old)
            # A later PASS resolves an unresolved failure only when it is the
            # exact same logical package bytes.  patch.id reuse with different
            # SHA is warning-worthy provenance, not proof that the old failure
            # has been repaired/superseded.
            match = bool(
                kind == okind and sha and osha and sha == osha
                and ((pid and opid == pid) or (not pid and name == oname))
            )
            if _agent_private_queue_name(oname) and oname.endswith("_vault3.zip"):
                continue
            if match and (not _agent_private_queue_name(oname) or name == oname):
                entry["resolved"] = True
                entry["resolved_at"] = now
                entry["resolution"] = f"PASS in run {report.get('run_id','')}"

    for row in current_rows:
        if str(row.get("status") or "") not in {"FAIL", "PREFLIGHT_FAIL", "INCOMPLETE"}:
            continue
        ident = _failure_identity(row)
        existing = None
        for entry in entries:
            old = entry.get("row") if isinstance(entry.get("row"), dict) else {}
            if entry.get("resolved") is not True and _failure_identity(old) == ident:
                existing = entry
                break
        frozen = dict(row)
        if exact_agent_runtime_queue(root) is not None:
            # Shared planner needs only identity and target relations, never
            # private console, command argv, source snapshots or diagnostics.
            pr = row.get("patch_result") if isinstance(row.get("patch_result"), dict) else {}
            partial = pr.get("partial_modification") if isinstance(pr.get("partial_modification"), dict) else {}
            frozen = {key: row[key] for key in ("name", "kind", "status", "rc", "patch_id",
                      "depends_on", "batch_rolled_back", "requeued_as") if key in row}
            frozen["patch_result"] = {
                "patch_sha256": pr.get("patch_sha256"),
                "manifest_patch": {"id": ident[1]},
                "preflight": {"target_paths": sorted(_failure_relation_targets(row))},
                "partial_modification": {"detected": partial.get("detected")},
            }
        if existing is None:
            entries.append({
                "first_failed_at": now, "last_failed_at": now,
                "first_run_id": report.get("run_id"), "last_run_id": report.get("run_id"),
                "resolved": False, "row": frozen,
            })
        else:
            existing["last_failed_at"] = now
            existing["last_run_id"] = report.get("run_id")
            existing["row"] = frozen
    # Private predecessor remains unresolved until the exact successor
    # has completed successfully and the private archive is verified.
    _private_successor_pass(root, report, entries)
    # Keep resolved history bounded while never dropping unresolved entries.
    unresolved = [x for x in entries if x.get("resolved") is not True]
    resolved = [x for x in entries if x.get("resolved") is True][-100:]
    data = {
        "format":"python-patch-tool-unresolved-failures", "format_version":1,
        "tool_version":VERSION, "updated_at":now, "entries": unresolved + resolved,
    }
    _atomic_json(_unresolved_registry_path(root), data)


def _merged_failed_recovery_rows(root: Path, previous: dict[str, object] | None) -> list[dict[str, object]]:
    unresolved_patches = [row for row in _unresolved_failure_rows(root) if str(row.get("kind") or "PATCH").upper() == "PATCH"]
    rows = [*_failed_recovery_rows(previous), *unresolved_patches]
    out: list[dict[str, object]] = []
    seen: set[tuple[str,str,str]] = set()
    for row in rows:
        ident = _failure_identity(row)
        if ident in seen:
            continue
        seen.add(ident)
        out.append(row)
    return out


def _resume_items(root: Path, previous: dict[str, object] | None) -> list[str]:
    if not previous:
        return []
    if previous.get("status") == "FAIL":
        raw = previous.get("not_executed")
    elif previous.get("status") in {"CANCELLED", "IDLE"}:
        raw = previous.get("previous_resume_items")
    else:
        return []
    if not isinstance(raw, list):
        return []
    out: list[str] = []
    for value in raw:
        if isinstance(value, str) and (not _agent_private_queue_name(value) or value == _agent_exact_queue_name()) and (root / "patchs" / value).is_file():
            out.append(value)
    return out


def _print_resume_hint(root: Path, previous: dict[str, object] | None) -> list[str]:
    remain = _resume_items(root, previous)
    if not remain:
        return []
    failed = previous.get("failed_item") or previous.get("previous_failed_item") or "unknown"
    print(f"PREVIOUS RUN: FAIL at {_safe_display(str(failed))} | {len(remain)} selected item(s) remain unexecuted")
    for name in remain[:10]:
        print(f"  - {_safe_display(name)}")
    if len(remain) > 10:
        print(f"  ... {len(remain)-10} more")
    print("No automatic selection was changed; choose explicitly if you want to resume.")
    return remain


def _pins_path(root: Path) -> Path:
    return _artifact_run_root(root) / "PINNED_RUNS.json"


def _load_pinned_runs(root: Path) -> set[str]:
    # Pin reads are part of History/list/report projections and must never
    # materialize artifacts/patch_tool on an untouched project. Mutating
    # Pin/Unpin operations still use _save_pinned_runs() -> _pins_path().
    parent = _existing_artifact_subdir_readonly(root)
    if parent is None:
        return set()
    data = _load_json(parent / "PINNED_RUNS.json")
    values = data.get("run_ids") if isinstance(data, dict) else None
    return {str(x) for x in values if isinstance(x, str) and x} if isinstance(values, list) else set()


def _save_pinned_runs(root: Path, pins: set[str]) -> None:
    _atomic_json(_pins_path(root), {"format": "ptv-pinned-runs", "version": 1, "run_ids": sorted(pins)})


def _history_entries(root: Path) -> list[tuple[Path, dict[str, object]]]:
    history = _existing_artifact_subdir_readonly(root, "history")
    out: list[tuple[Path, dict[str, object]]] = []
    if history is not None and history.is_dir():
        for path in sorted(history.glob("*.json"), reverse=True):
            data = _load_json(path)
            if isinstance(data, dict): out.append((path, data))
    return out


def _is_meaningful_run(report: dict[str, object] | None) -> bool:
    """True only for invocations that actually selected/executed PATCH/COLLECT work.

    IDLE probes are intentionally excluded from the user-facing history and
    Smart Resume semantics.  LAST_RUN may still be IDLE so automation can see
    the most recent invocation, while history remains useful to an operator.
    """
    if not isinstance(report, dict):
        return False
    selected = report.get("selected")
    if isinstance(selected, list) and any(isinstance(x, str) and x for x in selected):
        return True
    rows = report.get("results")
    return isinstance(rows, list) and any(isinstance(x, dict) and x.get("name") for x in rows)


def _visible_history_entries(root: Path) -> list[tuple[Path, dict[str, object]]]:
    # Manual History is a projection, never the authoritative safety ledger.
    return [(path, report) for path, report in _history_entries(root)
            if _is_meaningful_run(report) and not _agent_private_report(report)]


def _latest_meaningful_run(root: Path, latest: dict[str, object] | None = None) -> dict[str, object] | None:
    if _is_meaningful_run(latest) and not _agent_private_report(latest):
        return latest
    entries = _visible_history_entries(root)
    return entries[0][1] if entries else None


def _automatic_resume_available(root: Path, items: list[QueueItem], previous: dict[str, object] | None) -> bool:
    """Return True only when the immediately recorded failed run has queue work to recover.

    Persistent unresolved failures remain planner constraints, but they must not
    force the interactive SMART RESUME menu in front of a new unrelated queue.
    Auto-resume is therefore intentionally narrower than the persistent registry:
    at least one replay/failed/remaining item from LAST_RUN must still exist in the
    current runnable queue.
    """
    if not isinstance(previous, dict) or previous.get("status") != "FAIL":
        return False
    by_name = {item.name for item in items}
    groups = _resume_groups(previous)
    names: list[str] = []
    for name in groups["replay"] + groups["failed"] + groups["remaining"]:
        if isinstance(name, str) and name and name not in names:
            names.append(name)
    return any(name in by_name for name in names)


def _queue_item_sha256(root: Path, item: QueueItem) -> str | None:
    path = native_queue_package(root, item.name)
    try:
        if path.is_symlink() or not path.is_file(): return None
        return _sha256_file(path).lower()
    except Exception:
        return None


def _failure_row_matches_queue_item(root: Path, row: dict[str, object], item: QueueItem) -> bool:
    row_kind = str(row.get("kind") or "PATCH").upper()
    if row_kind != str(item.kind or "PATCH").upper(): return False
    queue_name = _recovery_row_queue_name(row) or str(row.get("name") or "")
    if queue_name != item.name: return False
    _kind, _pid, expected_sha, _name = _failure_identity(row)
    if not expected_sha: return True
    actual_sha = _queue_item_sha256(root, item)
    return bool(actual_sha and actual_sha == expected_sha)


def _freeze_legacy_failure_row(root: Path, row: dict[str, object], item: QueueItem) -> dict[str, object]:
    frozen = dict(row); current_sha = _queue_item_sha256(root, item)
    if not current_sha: return frozen
    if str(item.kind or "PATCH").upper() == "COLLECT": frozen.setdefault("request_sha256", current_sha)
    else:
        result = dict(frozen.get("patch_result") or {}) if isinstance(frozen.get("patch_result"), dict) else {}
        result.setdefault("patch_sha256", current_sha); frozen["patch_result"] = result
    return frozen


@_serialized_state_write
def _reconcile_unresolved_registry_from_history(root: Path, items: list[QueueItem], previous: dict[str, object] | None) -> None:
    """Migrate queued failures created before persistent PATCH+COLLECT state."""
    if not items: return
    data = _load_unresolved_registry(root); entries=[x for x in (data.get("entries") or []) if isinstance(x,dict)]
    unresolved_ids={_failure_identity(x.get("row") if isinstance(x.get("row"),dict) else {}) for x in entries if x.get("resolved") is not True}
    reports=[]; seen_runs=set()
    if _is_meaningful_run(previous):
        reports.append(previous); rid=str(previous.get("run_id") or ""); seen_runs.add(rid) if rid else None
    for _path, report in _history_entries(root):
        if not _is_meaningful_run(report): continue
        rid=str(report.get("run_id") or "")
        if rid and rid in seen_runs: continue
        reports.append(report); seen_runs.add(rid) if rid else None
    changed=False; now=_utc_now()
    for item in items:
        if any(isinstance(e.get("row"),dict) and e.get("resolved") is not True and _failure_row_matches_queue_item(root,e["row"],item) for e in entries): continue
        latest=None; latest_run=None
        for report in reports:
            for row in _report_rows(report):
                if isinstance(row,dict) and _failure_row_matches_queue_item(root,row,item): latest=row; latest_run=report.get("run_id"); break
            if latest is not None: break
        if latest is None: continue
        status=str(latest.get("status") or "")
        recovery=status in {"FAIL","PREFLIGHT_FAIL","INCOMPLETE"} or (status=="PASS" and latest.get("batch_rolled_back") is True)
        if not recovery: continue
        frozen=_freeze_legacy_failure_row(root,latest,item); ident=_failure_identity(frozen)
        if ident in unresolved_ids: continue
        entries.append({"first_failed_at":now,"last_failed_at":now,"first_run_id":latest_run,"last_run_id":latest_run,"resolved":False,"migration":"history_reconcile_v6_20_0","row":frozen})
        unresolved_ids.add(ident); changed=True
    if changed:
        _atomic_json(_unresolved_registry_path(root),{"format":"python-patch-tool-unresolved-failures","format_version":1,"tool_version":VERSION,"updated_at":now,"entries":entries})


def _persistent_failed_queue_rows(root: Path, items: list[QueueItem], previous: dict[str, object] | None) -> list[dict[str, object]]:
    _reconcile_unresolved_registry_from_history(root,items,previous)
    rows=list(_unresolved_failure_rows(root))
    if isinstance(previous,dict):
        for row in _report_rows(previous):
            if not isinstance(row,dict): continue
            status=str(row.get("status") or "")
            if status not in {"FAIL","PREFLIGHT_FAIL","INCOMPLETE"} and not (status=="PASS" and row.get("batch_rolled_back") is True): continue
            rows.append(dict(row))
    out=[]; seen=set()
    for row in rows:
        ident=_failure_identity(row)
        if ident in seen: continue
        seen.add(ident); out.append(row)
    return out


def _failed_queue_rows_by_name(
    root: Path,
    items: list[QueueItem],
    previous: dict[str, object] | None,
) -> dict[str, dict[str, object]]:
    """Return the current queue package -> unresolved recovery row mapping."""
    by_name = {item.name: item for item in items}
    failed: dict[str, dict[str, object]] = {}
    for row in _persistent_failed_queue_rows(root, items, previous):
        queue_name = _recovery_row_queue_name(row) or str(row.get("name") or "")
        item = by_name.get(queue_name)
        if item is None or queue_name in failed:
            continue
        if _failure_row_matches_queue_item(root, row, item):
            failed[queue_name] = row
    return failed


def _last_failed_queue_names(root: Path, items: list[QueueItem], previous: dict[str, object] | None) -> set[str]:
    """Return queued PATCH/COLLECT names with persistent unresolved state."""
    return set(_failed_queue_rows_by_name(root, items, previous))


def _group_selector_items(items: list[QueueItem], failed_names: set[str] | None) -> list[QueueItem]:
    """Stable two-group presentation order: new first, previous-failed second."""
    names = set(failed_names or ())
    if not names:
        return list(items)
    return [item for item in items if item.name not in names] + [item for item in items if item.name in names]


def _find_history_entry(root: Path, run_id: str, *, internal_safety: bool = False) -> tuple[Path, dict[str, object]] | None:
    for path, data in _history_entries(root):
        if str(data.get("run_id")) == str(run_id) and (internal_safety or not _agent_private_report(data)):
            return path, data
    return None


def _history_cleanup_plan(root: Path) -> dict[str, object]:
    """Return the exact existing cleanup candidates without mutating history.

    The terminal --cleanup path and native History cleanup both consume this
    plan so retention/pin/IDLE semantics cannot diverge between interfaces.
    """
    pins = _load_pinned_runs(root)
    entries = [(p, d) for p, d in reversed(_history_entries(root)) if not _agent_private_report(d)]  # oldest -> newest; preserve private evidence
    candidates: list[tuple[Path, dict[str, object], str]] = []
    candidate_keys: set[str] = set()

    def add_candidate(path: Path, data: dict[str, object], reason: str) -> None:
        key = str(path)
        if key in candidate_keys:
            return
        candidate_keys.add(key)
        candidates.append((path, data, reason))

    # Historical IDLE probes are not operator history. Remove every unpinned
    # one first so they cannot consume the meaningful-history budget.
    idle_eligible = 0
    for path, data in entries:
        rid = str(data.get("run_id") or "")
        if rid not in pins and not _is_meaningful_run(data):
            add_candidate(path, data, "idle")
            idle_eligible += 1

    meaningful = [(p, d) for p, d in entries if _is_meaningful_run(d)]
    remove_count = max(0, len(meaningful) - RUN_HISTORY_LIMIT)
    overflow_eligible = 0
    for path, data in meaningful:
        if remove_count <= 0:
            break
        if str(data.get("run_id") or "") in pins:
            continue
        add_candidate(path, data, "over_limit")
        overflow_eligible += 1
        remove_count -= 1

    return {
        "candidates": candidates,
        "eligible": len(candidates),
        "idle_eligible": idle_eligible,
        "overflow_eligible": overflow_eligible,
        "pinned": len(pins),
        "meaningful": len(meaningful),
        "limit": RUN_HISTORY_LIMIT,
    }


def _cleanup_history(root: Path) -> dict[str, int]:
    plan = _history_cleanup_plan(root)
    removed = 0
    for path, data, _reason in plan["candidates"]:
        run_id = str(data.get("run_id") or "")
        try:
            path.unlink()
            removed += 1
        except OSError:
            continue
        run_dir = _batch_run_dir(root, run_id)
        if run_dir.is_dir() and not run_dir.is_symlink():
            try:
                shutil.rmtree(run_dir)
            except OSError:
                pass
    return {
        "removed": removed,
        "pinned": int(plan["pinned"]),
        "remaining": len(_visible_history_entries(root)),
    }



def _write_run_report(root: Path, report: dict[str, object]) -> None:
    report["project_identity"] = ensure_project_identity(root)
    if exact_agent_runtime_queue(root) is not None:
        report["private_agent_queue"] = True
        if _is_meaningful_run(report):
            history = _artifact_subdir(root, "history")
            path = history / (_safe_slug(str(report.get("run_id") or ""), 64) + ".json")
            if path.exists() or path.is_symlink():
                raise QueueSafetyError("private History already published")
            _atomic_json(path, report)
            for directory in (history.parent, history.parent.parent, _run_evidence_root(root)):
                _sync_state_directory(directory)
        # Global LAST_RUN is a manual queue projection, never a private log.
        return
    if _agent_private_queue_name(_agent_exact_queue_name()):
        report["private_agent_queue"] = True
    out = _artifact_run_root(root)
    try:
        _atomic_json(out / "LAST_RUN.json", report)
        # IDLE is an invocation state, not useful PATCH/COLLECT history.  Keep
        # LAST_RUN authoritative but do not create another user-history entry.
        if _is_meaningful_run(report):
            history = _artifact_subdir(root, "history")
            stamp = str(report.get("started_at", "run")).replace(":", "").replace("+", "_").replace("-", "").replace(".", "_")
            run_id = _safe_slug(str(report.get("run_id") or "run"), 64)
            _atomic_json(history / f"{stamp}_{run_id}.json", report)
            _cleanup_history(root)
    except Exception as exc:
        if _agent_exact_queue_name().endswith("_vault3.zip"):
            raise
        print(f"[PTV v{VERSION} WARNING] could not write LAST_RUN/history: {type(exc).__name__}: {exc}", file=sys.stderr)



class _LivePatchStatus:
    """Best-effort fixed PATCH status header for interactive ANSI terminals.

    The child output is already proxied through the dispatcher, so a terminal
    scroll region can keep a compact status list fixed while log lines scroll
    below it.  The panel is deliberately conservative: redirected output,
    dumb terminals, tiny terminals, COLLECT-only runs and explicit opt-out use
    the historical plain console path unchanged.
    """

    def __init__(self, items: list[QueueItem]):
        self.items = list(items)
        self.statuses = {item.name: "WAITING" for item in self.items}
        self.active = False
        self.cols = 0
        self.rows = 0
        self.header_height = 0
        self.max_status_rows = 0
        self._warned_resize = False

    @staticmethod
    def _supported(items: list[QueueItem]) -> bool:
        if not items or any(item.kind != "PATCH" for item in items):
            return False
        if os.environ.get("PTV_DISABLE_LIVE_STATUS", "").strip().lower() in {"1", "true", "yes", "on"}:
            return False
        if os.environ.get("TERM", "").strip().lower() == "dumb":
            return False
        if not (getattr(sys.stdout, "isatty", lambda: False)() and getattr(sys.stdin, "isatty", lambda: False)()):
            return False
        if os.name == "nt":
            try:
                if not _enable_windows_vt_stream(sys.stdout):
                    return False
            except Exception:
                return False
        return True

    @classmethod
    def start_for(cls, items: list[QueueItem]):
        panel = cls(items)
        if not panel._supported(items):
            return panel
        try:
            size = shutil.get_terminal_size(fallback=(120, 40))
            panel.cols, panel.rows = int(size.columns), int(size.lines)
            if panel.cols < 40 or panel.rows < 8:
                return panel
            # Leave at least five rows for live console output.  Very large
            # batches use a sliding status window rather than consuming the
            # whole terminal with the fixed panel.
            panel.max_status_rows = max(1, min(10, panel.rows - 6))
            visible_rows = min(len(panel.items), panel.max_status_rows)
            if len(panel.items) > visible_rows:
                # One fixed row is used for the "... N more" summary.
                visible_rows = max(1, visible_rows - 1) + 1
            panel.header_height = visible_rows + 1  # separator row
            if panel.header_height >= panel.rows - 3:
                return panel
            out = sys.stdout
            out.write("\x1b[r\x1b[2J\x1b[H")
            panel.active = True
            global _ACTIVE_LIVE_STATUS_PANEL
            _ACTIVE_LIVE_STATUS_PANEL = panel
            panel._render(initial=True)
            out.write(f"\x1b[{panel.header_height + 1};{panel.rows}r")
            out.write(f"\x1b[{panel.header_height + 1};1H")
            out.flush()
        except Exception:
            panel.active = False
        return panel

    def _current_index(self) -> int:
        for index, item in enumerate(self.items):
            if self.statuses.get(item.name) == "RUNNING":
                return index
        for index, item in enumerate(self.items):
            if self.statuses.get(item.name) == "WAITING":
                return index
        return max(0, len(self.items) - 1)

    def _visible_indexes(self) -> tuple[list[int], int]:
        count = len(self.items)
        capacity = max(1, self.max_status_rows)
        if count <= capacity:
            return list(range(count)), 0
        item_capacity = max(1, capacity - 1)
        current = self._current_index()
        start = current - item_capacity // 2
        start = max(0, min(start, count - item_capacity))
        indexes = list(range(start, start + item_capacity))
        return indexes, count - len(indexes)

    @staticmethod
    def _status_style(status: str) -> tuple[str, str]:
        status = status.upper()
        if status == "PASS":
            return "\x1b[1;32m", "\x1b[0m"
        if status in {"FAIL", "FAILED", "PREFLIGHT_FAIL", "INTERRUPTED"}:
            return "\x1b[1;31m", "\x1b[0m"
        if status == "RUNNING":
            return "\x1b[1;36m", "\x1b[0m"
        if status in {"BLOCKED", "NOT_EXECUTED"}:
            return "\x1b[1;33m", "\x1b[0m"
        if status.startswith("SKIPPED"):
            return "\x1b[35m", "\x1b[0m"
        return "\x1b[2m", "\x1b[0m"

    def _plain_status_line(self, item: QueueItem, status: str) -> str:
        label = {
            "FAIL": "FAILED",
            "PREFLIGHT_FAIL": "PREFLIGHT FAILED",
            "NOT_EXECUTED": "NOT EXECUTED",
            "SKIPPED_DUPLICATE_LOCAL": "SKIPPED",
        }.get(status.upper(), status.upper())
        # Put the name first as requested, but reserve enough width for the
        # state so long OTA/NFC filenames cannot push RUNNING/PASS/FAIL away.
        suffix = f"  {label}"
        max_name_cells = max(8, self.cols - _display_cell_width(suffix) - 2)
        name = _safe_display(item.name)
        if _display_cell_width(name) > max_name_cells:
            # Reuse the selector's cell-aware clipping by temporarily giving it
            # a synthetic terminal width that leaves room for the suffix.
            name = _clip_selector_line(name, max_name_cells + 2)
        return f"{name}{suffix}"

    def _render(self, *, initial: bool = False) -> None:
        if not self.active:
            return
        try:
            current_size = shutil.get_terminal_size(fallback=(self.cols, self.rows))
            if int(current_size.columns) != self.cols or int(current_size.lines) != self.rows:
                self._disable_after_resize()
                return
            out = sys.stdout
            if not initial:
                out.write("\x1b7")
                out.write("\x1b[1;1H")
            indexes, omitted = self._visible_indexes()
            lines: list[tuple[str, str]] = []
            for index in indexes:
                item = self.items[index]
                status = self.statuses.get(item.name, "WAITING")
                lines.append((self._plain_status_line(item, status), status))
            if omitted:
                lines.append((f"… {omitted} PATCH khác (status vẫn được theo dõi)", "WAITING"))
            # Keep the fixed height deterministic even while the sliding window
            # changes around the currently running PATCH.
            expected_status_rows = self.header_height - 1
            lines = lines[:expected_status_rows]
            while len(lines) < expected_status_rows:
                lines.append(("", "WAITING"))
            for row_no, (plain, status) in enumerate(lines, 1):
                clipped = _clip_selector_line(plain, self.cols)
                style, reset = self._status_style(status)
                out.write(f"\x1b[{row_no};1H\x1b[2K{style}{clipped}{reset}")
            separator = "─" * max(1, self.cols - 1)
            out.write(f"\x1b[{self.header_height};1H\x1b[2K{separator}")
            if not initial:
                out.write("\x1b8")
            out.flush()
        except Exception:
            self.close()

    def _disable_after_resize(self) -> None:
        if not self.active:
            return
        self.close()
        if not self._warned_resize:
            self._warned_resize = True
            print(f"[PTV v{VERSION} WARNING] live PATCH status header disabled after terminal resize; using normal console output.")

    def set_status(self, name: str, status: str) -> None:
        if name in self.statuses:
            self.statuses[name] = str(status).upper()
        self._render()

    def mark_not_executed(self, items: list[QueueItem]) -> None:
        for item in items:
            if item.name in self.statuses and self.statuses[item.name] == "WAITING":
                self.statuses[item.name] = "NOT_EXECUTED"
        self._render()

    @staticmethod
    def _sanitize_log_text(text: str) -> str:
        clean = _ANSI_RE.sub("", text)
        out: list[str] = []
        for ch in clean:
            if ch in "\n\r\t":
                out.append(ch)
            elif unicodedata.category(ch) != "Cc":
                out.append(ch)
        return "".join(out)

    def write_log(self, text: str) -> None:
        if not text:
            return
        if not self.active:
            sys.stdout.write(text); sys.stdout.flush()
            return
        try:
            sys.stdout.write(self._sanitize_log_text(text)); sys.stdout.flush()
        except Exception:
            self.close()
            sys.stdout.write(text); sys.stdout.flush()

    def close(self) -> None:
        global _ACTIVE_LIVE_STATUS_PANEL
        if _ACTIVE_LIVE_STATUS_PANEL is self:
            _ACTIVE_LIVE_STATUS_PANEL = None
        if not self.active:
            return
        self.active = False
        try:
            out = sys.stdout
            # Restore the normal scroll region without moving the cursor to the
            # physical bottom of the terminal.  The previous implementation
            # jumped to ``self.rows`` before printing the final summary; short
            # failures (especially PREFLIGHT_FAIL) therefore produced a large
            # meaningless blank area and pushed FAIL_HANDOFF paths off-screen.
            # Keeping the cursor at the current log position makes the final
            # summary continue immediately after the last visible child/status
            # output while still leaving the fixed status rows intact above.
            # DECSTBM (CSI r) is allowed to home the cursor on VT/xterm
            # terminals.  If we reset the scroll region without preserving the
            # current log cursor, the caller's final SUMMARY and outer task
            # wrapper prompt can overwrite the fixed status header / earlier
            # child output.  Preserve the cursor around the margin reset so the
            # next normal-console line continues exactly where live logging
            # stopped.  This also retains the v6.20.1 fix: we never jump to
            # the physical bottom of the terminal.
            out.write("\x1b7\x1b[r\x1b8\x1b[0m")
            out.flush()
        except Exception:
            pass


# TASKDECK_PRIVATE_RESULT_V1
def _read_private_runner_result(path: Path) -> dict[str, object]:
    try:
        info = path.lstat()
        if (not stat.S_ISREG(info.st_mode) or info.st_mode & 0o077
                or info.st_uid != os.geteuid() or not 0 < info.st_size <= 4 * 1024 * 1024):
            raise ValueError("unsafe private runner result")
        fd = os.open(path, os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0))
        with os.fdopen(fd, "rb") as stream:
            opened = os.fstat(stream.fileno())
            if not os.path.samestat(info, opened):
                raise ValueError("private runner result replaced")
            raw = stream.read(4 * 1024 * 1024 + 1)
            after = os.fstat(stream.fileno())
        if (len(raw) != info.st_size or after.st_size != info.st_size
                or after.st_mtime_ns != info.st_mtime_ns
                or not os.path.samestat(info, path.lstat())):
            raise ValueError("private runner result changed")
        result = json.loads(raw, object_pairs_hook=_reject_duplicate_json_pairs)
        if not isinstance(result, dict):
            raise ValueError("invalid private runner result")
        return result
    except (OSError, ValueError) as exc:
        raise QueueSafetyError("private runner result unavailable; workspace mutation fenced") from exc


def _run_patch_child(
    root: Path,
    cmd: list[str],
    item: QueueItem,
    *,
    full_log_path: Path | None = None,
    expected_patch_sha256: str | None = None,
    expected_targets: list[str] | None = None,
    live_status: _LivePatchStatus | None = None,
    item_index: int = 1,
    item_total: int = 1,
) -> tuple[int, str, dict[str, object] | None]:
    private = exact_agent_runtime_queue(root)
    env = dict(os.environ)
    nonce = None
    if private is not None:
        result_path = private / "runner-result.json"
        if result_path.exists() or result_path.is_symlink():
            raise QueueSafetyError("private runner result already exists; no replay permitted")
        nonce = os.urandom(24).hex()
        env["PTV_PRIVATE_RESULT_NONCE"] = nonce
    else:
        runtime = _artifact_subdir(root, "runtime")
        token = f"{int(time.time()*1000000)}_{os.getpid()}_{_safe_slug(item.name,48)}"
        result_path = runtime / f"{token}.json"
        env.pop("PTV_PRIVATE_RESULT_NONCE", None)
    env["PTV_PATCH_RESULT_FILE"] = str(result_path)
    env["TASKDECK_PATCH_PROGRESS_INDEX"] = str(item_index)
    env["TASKDECK_PATCH_PROGRESS_TOTAL"] = str(item_total)
    env["TASKDECK_PATCH_PROGRESS_ITEM_NAME"] = item.name
    env["TASKDECK_PATCH_PROGRESS_ITEM_KIND"] = item.kind
    if full_log_path is not None:
        # Scoped to this one item and run. History cleanup owns the same run
        # directory; per-command evidence survives later sessions until then.
        command_dir = full_log_path.parent.parent / "command_items" / full_log_path.stem / "command_logs"
        env["PTV_PATCH_COMMAND_LOG_DIR"] = str(command_dir)
    env["PYTHONUNBUFFERED"] = "1"
    spawn_patch_sha: str | None = None
    spawn_patch_path = native_queue_package(root, item.name)
    try:
        spawn_patch_sha = stable_package_sha256(spawn_patch_path)
    except Exception:
        spawn_patch_sha = None
    if private is not None and (not spawn_patch_sha or spawn_patch_sha != os.environ.get("TASKDECK_PATCH_AGENT_EXACT_SHA256")
                                or spawn_patch_sha != expected_patch_sha256):
        raise QueueSafetyError("private approved package changed before runner spawn")
    if expected_patch_sha256 and spawn_patch_sha != expected_patch_sha256:
        message = f"PATCH package bytes changed after planning/preflight: {item.name}"
        result = {
            "format": "python-patch-tool-patch-result", "format_version": 1, "tool_version": VERSION,
            "patch_file": item.name, "patch_sha256": expected_patch_sha256, "status": "FAIL", "rc": 2,
            "stage": "package_identity",
            "preflight": {"target_paths": list(expected_targets or [])},
            "diagnosis": {"kind": "package_input_changed", "message": message, "affected_paths": list(expected_targets or [])},
            "partial_modification": {"detected": False, "changed_paths": [], "evidence": "package_identity_checked_before_child_spawn"},
        }
        text = f"[PTV v{VERSION} SAFETY STOP] {message}\n"
        sys.stderr.write(text); sys.stderr.flush()
        if full_log_path is not None:
            try:
                full_log_path.parent.mkdir(parents=True, exist_ok=True)
                full_log_path.write_text(text, encoding="utf-8")
            except Exception:
                pass
        return 2, text, result
    child_kwargs: dict[str, object] = {
        "cwd": root, "env": env, "stdout": subprocess.PIPE, "stderr": subprocess.STDOUT,
        "text": True, "encoding": "utf-8", "errors": "replace", "bufsize": 1,
    }
    if os.name != "nt":
        child_kwargs["start_new_session"] = True
        # The Python runner publishes command QUEUE/RUNNING/DONE on the same
        # existing framed event pipe. Without pass_fds its events were lost.
        raw_fd = str(env.get("TASKDECK_PATCH_EVENT_FD", "")).strip()
        try:
            event_fd = int(raw_fd, 10)
            if event_fd >= 3:
                os.fstat(event_fd)
                child_kwargs["pass_fds"] = (event_fd,)
        except (ValueError, OSError):
            pass
    elif hasattr(subprocess, "CREATE_NEW_PROCESS_GROUP"):
        child_kwargs["creationflags"] = subprocess.CREATE_NEW_PROCESS_GROUP
    if exact_agent_runtime_queue(root) is not None:
        # Pass only to the trusted runner. Its inherited open-file description
        # keeps the flock alive if the dispatcher dies before the child exits.
        raw_lease = env.get("PTV_PRIVATE_MUTATION_LOCK_FD", "")
        try:
            lease_fd = int(raw_lease, 10)
            if os.name == "nt" or lease_fd < 3:
                raise ValueError("private lease unsupported")
            os.fstat(lease_fd)
        except (ValueError, OSError) as exc:
            raise QueueSafetyError("private mutation lease unavailable") from exc
        child_kwargs["pass_fds"] = tuple(sorted(set((*child_kwargs.get("pass_fds", ()), lease_fd))))
    else:
        env.pop("PTV_PRIVATE_MUTATION_LOCK_FD", None)
    if exact_agent_runtime_queue(root) is not None:
        # TASKDECK_PRIVATE_CRASH_FENCE_V1: durable before any mutable child.
        begin_private_crash_fence(root, env.get("PTV_PARENT_MUTATION_LOCK_TOKEN", ""))
    proc = subprocess.Popen(cmd, **child_kwargs)
    assert proc.stdout is not None
    chunks: list[str] = []
    used = 0
    truncated = False
    log_file = None
    log_error: str | None = None
    if full_log_path is not None:
        try:
            full_log_path.parent.mkdir(parents=True, exist_ok=True)
            log_file = full_log_path.open("w", encoding="utf-8", errors="replace", newline="")
        except Exception as exc:
            log_error = f"{type(exc).__name__}: {exc}"
    interrupted_sig: int | None = None
    old_sigterm = None
    if hasattr(signal, "SIGTERM"):
        try:
            old_sigterm = signal.getsignal(signal.SIGTERM)
            signal.signal(signal.SIGTERM, _raise_patch_child_signal)
        except Exception:
            old_sigterm = None

    def consume(text: str) -> None:
        nonlocal used, truncated
        if not text:
            return
        if live_status is not None:
            live_status.write_log(text)
        else:
            sys.stdout.write(text); sys.stdout.flush()
        if log_file is not None:
            try:
                log_file.write(text)
                log_file.flush()
            except Exception:
                pass
        raw = text.encode("utf-8", errors="replace")
        if used < MAX_PATCH_CAPTURE_BYTES:
            room = MAX_PATCH_CAPTURE_BYTES - used
            part = raw[:room]
            chunks.append(part.decode("utf-8", errors="replace"))
            used += len(part)
            if len(raw) > room:
                truncated = True
        else:
            truncated = True

    try:
        try:
            for line in iter(proc.stdout.readline, ""):
                if not line:
                    break
                consume(line)
            raw_rc = proc.wait()
        except KeyboardInterrupt:
            interrupted_sig = signal.SIGINT
            _forward_patch_signal(proc, signal.SIGINT)
            try:
                tail, _ = proc.communicate(timeout=30)
                consume(tail or "")
            except subprocess.TimeoutExpired:
                _forward_patch_signal(proc, signal.SIGKILL)
                tail, _ = proc.communicate(timeout=5)
                consume(tail or "")
            raw_rc = 130
        except _PatchChildSignal as exc:
            interrupted_sig = exc.signum
            _forward_patch_signal(proc, exc.signum)
            try:
                tail, _ = proc.communicate(timeout=30)
                consume(tail or "")
            except (subprocess.TimeoutExpired, KeyboardInterrupt, _PatchChildSignal):
                _forward_patch_signal(proc, signal.SIGKILL)
                try:
                    tail, _ = proc.communicate(timeout=5)
                    consume(tail or "")
                except Exception:
                    pass
            raw_rc = 128 + abs(interrupted_sig)
    finally:
        if old_sigterm is not None:
            try: signal.signal(signal.SIGTERM, old_sigterm)
            except Exception: pass
        try: proc.stdout.close()
        except Exception: pass
        if log_file is not None:
            try: log_file.close()
            except Exception: pass

    if truncated:
        chunks.append("\n[PTV: console capture truncated at 8 MiB]\n")
    result = _read_private_runner_result(result_path) if private is not None else _load_json(result_path)
    if private is not None:
        # Never manufacture a terminal FAIL/PASS for a crashed private child.
        # Leave the fence and any result bytes in place for explicit review.
        if (interrupted_sig is not None or raw_rc < 0 or not isinstance(result, dict)
                or result.get("format") != "python-patch-tool-patch-result"
                or result.get("format_version") != 1
                or result.get("private_result_nonce") != nonce
                or result.get("patch_file") != item.name
                or result.get("patch_sha256") != spawn_patch_sha
                or type(result.get("rc")) is not int or result.get("rc") != raw_rc
                or result.get("status") != ("PASS" if raw_rc == 0 else "FAIL")
                or result.get("private_child_scope_confirmed") is not True):
            raise QueueSafetyError("private child outcome or containment unconfirmed; workspace mutation fenced")
        if raw_rc == 0:
            archive = private / "patched" / item.name
            if (result.get("stage") != "complete"
                    or result.get("queue_lifecycle") not in {"removed_executed_input", "already_absent"}
                    or archive.parent.is_symlink() or not archive.parent.is_dir()
                    or archive.parent.stat().st_mode & 0o077
                    or archive.is_symlink() or not archive.is_file()
                    or archive.stat().st_mode & 0o077
                    or stable_package_sha256(archive) != spawn_patch_sha
                    or spawn_patch_path.exists() or spawn_patch_path.is_symlink()):
                raise QueueSafetyError("private archive result unconfirmed; workspace mutation fenced")
        # Retain immutable original; do not publish nonce into shared History.
        result.pop("private_result_nonce", None)
    else:
        try: result_path.unlink()
        except OSError: pass
    if result is None and raw_rc != 0:
        # A child can die before it writes the structured result (signal, Python
        # startup/import failure, abrupt process exit). Preserve enough identity
        # for the mandatory FAIL_HANDOFF source collector to inspect the exact
        # unchanged queue package when possible.
        result = {
            "format": "python-patch-tool-patch-result",
            "format_version": 1,
            "tool_version": VERSION,
            "patch_file": item.name,
            "patch_sha256": spawn_patch_sha,
            "status": "FAIL",
            "rc": _normalize_subprocess_rc(raw_rc),
            "stage": "child_process",
            "preflight": None,
            "diagnosis": {
                "kind": "child_result_missing",
                "message": "PATCH child exited without structured result",
                "affected_paths": [],
            },
            "partial_modification": {
                "detected": None,
                "changed_paths": [],
                "evidence": "child_result_missing_state_unknown",
            },
        }
    if interrupted_sig is not None:
        rc = 128 + abs(interrupted_sig)
    else:
        rc = _normalize_subprocess_rc(raw_rc)
    if log_error and result is not None:
        result.setdefault("report_warnings", []).append(f"full detail log unavailable: {log_error}")
    return rc, "".join(chunks), result


def _path_is_link_or_reparse(path: Path) -> bool:
    try:
        st = path.lstat()
    except OSError:
        return True
    attrs = getattr(st, "st_file_attributes", 0)
    reparse = bool(attrs & getattr(stat, "FILE_ATTRIBUTE_REPARSE_POINT", 0x400))
    return stat.S_ISLNK(st.st_mode) or reparse


def _is_local_db_profile_path(root: Path, rel: str) -> bool:
    try:
        root_real = root.resolve(strict=True)
        pure = Path(rel)
        if pure.is_absolute() or ".." in pure.parts or not pure.parts:
            return False
        candidate = (root_real / pure).resolve(strict=False)
        normalized = candidate.relative_to(root_real).as_posix()
    except Exception:
        return False
    if normalized in _LOCAL_DB_PROFILE_REL_PATHS:
        return True
    raw = os.environ.get(_DB_PROFILE_ENV)
    if raw:
        try:
            override = Path(raw).expanduser()
            if not override.is_absolute(): override = root_real / override
            return override.resolve(strict=False) == candidate
        except Exception:
            return False
    return False


def _safe_handoff_source(root: Path, rel: str) -> Path | None:
    """Return a bounded real project file with no symlink/reparse ancestor.

    FAIL_HANDOFF is a diagnostic integrity boundary: source bytes should come
    from the named project path, not from a redirecting ancestor that may be
    swapped independently while the bundle is being assembled.
    """
    try:
        if not isinstance(rel, str) or not rel or "\\" in rel:
            return None
        if _is_local_db_profile_path(root, rel):
            return None
        pure = Path(rel)
        if pure.is_absolute() or ".." in pure.parts or not pure.parts:
            return None
        root_real = root.resolve(strict=True)
        cur = root_real
        for part in pure.parts[:-1]:
            cur = cur / part
            if _path_is_link_or_reparse(cur) or not cur.is_dir():
                return None
        path = root_real / pure
        if _path_is_link_or_reparse(path) or not path.is_file():
            return None
        resolved = path.resolve(strict=True)
        resolved.relative_to(root_real)
        if path.stat().st_size > MAX_HANDOFF_SOURCE_FILE_BYTES:
            return None
        return path
    except Exception:
        return None


def _normalize_handoff_candidate(root: Path, raw: str) -> str | None:
    """Normalize a log/metadata path into a safe project-relative POSIX path."""
    if not isinstance(raw, str):
        return None
    text = raw.strip().strip('"\'`()[]{}<>,;')
    if not text:
        return None
    text = re.sub(r":\d+(?::\d+)?$", "", text)
    try:
        native = Path(text)
        if native.is_absolute():
            resolved = native.resolve(strict=False)
            rel = resolved.relative_to(root.resolve())
            candidate = rel.as_posix()
            return candidate if _safe_handoff_source(root, candidate) is not None else None
    except Exception:
        pass
    text = text.replace("\\", "/")
    root_posix = root.resolve().as_posix().rstrip("/")
    if text.startswith(root_posix + "/"):
        text = text[len(root_posix) + 1 :]
    if re.match(r"^[A-Za-z]:/", text):
        return None
    pure = Path(text)
    if pure.is_absolute() or ".." in pure.parts or not pure.parts:
        return None
    rel = pure.as_posix()
    while rel.startswith("./"):
        rel = rel[2:]
    if not rel:
        return None
    return rel if _safe_handoff_source(root, rel) is not None else None


def _handoff_structured_path_evidence(
    root: Path,
    item: QueueItem,
    patch_result: dict[str, object] | None,
) -> list[tuple[str, str]]:
    """Return target/source paths proven related by structured PATCH evidence."""
    evidence: list[tuple[str, str]] = []
    seen: set[str] = set()

    def add(raw: object, reason: str) -> None:
        if not isinstance(raw, str):
            return
        rel = _normalize_handoff_candidate(root, raw)
        if rel is not None and rel not in seen:
            seen.add(rel)
            evidence.append((rel, reason))

    def add_many(values: object, reason: str) -> None:
        if isinstance(values, list):
            for value in values:
                add(value, reason)

    if isinstance(patch_result, dict):
        diagnosis = patch_result.get("diagnosis")
        if isinstance(diagnosis, dict):
            add_many(diagnosis.get("affected_paths"), "diagnosis.affected_paths")
            issues = diagnosis.get("issues")
            if isinstance(issues, list):
                for issue in issues:
                    if isinstance(issue, dict):
                        add(issue.get("path"), "diagnosis.issue.path")
        partial = patch_result.get("partial_modification")
        if isinstance(partial, dict):
            add_many(partial.get("changed_paths"), "partial_modification.changed_paths")
        preflight = patch_result.get("preflight")
        if isinstance(preflight, dict):
            add_many(preflight.get("target_paths"), "preflight.target_paths")
            add_many(preflight.get("affected_paths"), "preflight.affected_paths")
            for key in ("checks", "issues"):
                rows = preflight.get(key)
                if isinstance(rows, list):
                    for row in rows:
                        if isinstance(row, dict):
                            add(row.get("path"), f"preflight.{key}.path")
        rollback = patch_result.get("rollback")
        if isinstance(rollback, dict):
            add_many(rollback.get("restored_paths"), "rollback.restored_paths")
            remaining = rollback.get("remaining_project_delta")
            if isinstance(remaining, dict):
                add_many(remaining.get("changed_paths"), "rollback.remaining_project_delta")
        delta = patch_result.get("project_delta")
        if isinstance(delta, dict):
            add_many(delta.get("changed_paths"), "project_delta.changed_paths")

    patch_path = native_queue_package(root, item.name)
    expected_sha = patch_result.get("patch_sha256") if isinstance(patch_result, dict) else None
    exact_queue_bytes = False
    try:
        exact_queue_bytes = (
            patch_path.is_file() and not patch_path.is_symlink()
            and isinstance(expected_sha, str) and bool(expected_sha)
            and _sha256_file(patch_path) == expected_sha
        )
    except OSError:
        exact_queue_bytes = False
    if exact_queue_bytes:
        try:
            meta = load_patch_meta(root, item.name)
            for rel in meta.effective_targets:
                add(rel, "executed_patch.effective_target")
        except Exception:
            pass
    return evidence


def _handoff_console_path_evidence(root: Path, console_log: str) -> tuple[list[tuple[str, str]], set[str]]:
    """Extract source paths and unresolved basenames from failure output."""
    evidence: list[tuple[str, str]] = []
    seen: set[str] = set()
    unresolved_basenames: set[str] = set()
    suffix_alt = "|".join(sorted(re.escape(x.lstrip(".")) for x in _HANDOFF_SOURCE_SUFFIXES))
    patterns = [
        re.compile(r'''File\s+["']([^"']+)["']'''),
        re.compile(rf'''(?<![A-Za-z0-9_])((?:[A-Za-z]:[\\/])?[^\s"'<>|]+?\.(?:{suffix_alt}))(?::\d+(?::\d+)?)?''', re.I),
    ]
    for pattern in patterns:
        for match in pattern.finditer(console_log[:MAX_HANDOFF_LOG_EVIDENCE_BYTES]):
            raw = match.group(1)
            rel = _normalize_handoff_candidate(root, raw)
            if rel is not None:
                if rel not in seen:
                    seen.add(rel)
                    evidence.append((rel, "console_path"))
                continue
            cleaned = re.sub(r":\d+(?::\d+)?$", "", raw.strip().strip('"\'`()[]{}<>,;')).replace("\\", "/")
            if "/" not in cleaned and Path(cleaned).suffix.lower() in _HANDOFF_SOURCE_SUFFIXES:
                unresolved_basenames.add(cleaned)
    return evidence, unresolved_basenames


def _scan_handoff_basenames(root: Path, basenames: set[str]) -> tuple[list[tuple[str, str]], int, bool]:
    """Bounded repository scan used only when logs mention a source basename."""
    if not basenames:
        return [], 0, False
    found: list[tuple[str, str]] = []
    scanned = 0
    truncated = False
    wanted = set(basenames)
    for dirpath, dirnames, filenames in os.walk(root, followlinks=False):
        dirnames[:] = [
            d for d in dirnames
            if d not in _HANDOFF_SCAN_SKIP_DIRS and not (Path(dirpath) / d).is_symlink()
        ]
        for name in filenames:
            scanned += 1
            if scanned > MAX_HANDOFF_SCAN_FILES:
                truncated = True
                return found, scanned - 1, truncated
            if name not in wanted:
                continue
            path = Path(dirpath) / name
            try:
                rel = path.relative_to(root).as_posix()
            except ValueError:
                continue
            if _safe_handoff_source(root, rel) is not None:
                found.append((rel, f"console_basename_scan:{name}"))
                if len(found) >= MAX_HANDOFF_SOURCE_FILES:
                    return found, scanned, True
    return found, scanned, truncated


def _related_source_references(root: Path, seeds: list[tuple[str, str]]) -> list[tuple[str, str]]:
    """Discover one-hop local code/config references and same-stem companions."""
    out: list[tuple[str, str]] = []
    seen: set[str] = {rel for rel, _ in seeds}
    suffix_alt = "|".join(sorted(re.escape(x.lstrip(".")) for x in _HANDOFF_SOURCE_SUFFIXES))
    quoted_ref = re.compile(rf'''["']([^"'\r\n]+?\.(?:{suffix_alt}))["']''', re.I)
    for rel, _reason in seeds[:MAX_HANDOFF_SOURCE_FILES]:
        src = _safe_handoff_source(root, rel)
        if src is None:
            continue
        for suffix in _HANDOFF_SOURCE_SUFFIXES:
            candidate = src.with_suffix(suffix)
            try:
                crel = candidate.relative_to(root).as_posix()
            except ValueError:
                continue
            if crel in seen or _safe_handoff_source(root, crel) is None:
                continue
            seen.add(crel)
            out.append((crel, f"same_stem_companion:{rel}"))
            if len(out) >= MAX_HANDOFF_SOURCE_FILES:
                return out
        try:
            with src.open("rb") as fh:
                sample = fh.read(MAX_HANDOFF_REFERENCE_TEXT_BYTES)
            text = sample.decode("utf-8", errors="ignore")
        except OSError:
            continue
        for match in quoted_ref.finditer(text):
            raw = match.group(1).replace("\\", "/")
            candidates = []
            if raw.startswith("/") or re.match(r"^[A-Za-z]:/", raw):
                candidates.append(raw)
            else:
                try:
                    candidates.append((src.parent / raw).relative_to(root).as_posix())
                except (ValueError, OSError):
                    pass
                root_rel = raw
                while root_rel.startswith("./"):
                    root_rel = root_rel[2:]
                candidates.append(root_rel)
            for candidate in candidates:
                crel = _normalize_handoff_candidate(root, candidate)
                if crel is None or crel in seen:
                    continue
                seen.add(crel)
                out.append((crel, f"one_hop_reference:{rel}"))
                if len(out) >= MAX_HANDOFF_SOURCE_FILES:
                    return out
                break
    return out



def _read_handoff_detail_log(path: Path | None, fallback: str) -> tuple[str, bytes | None, dict[str, object]]:
    """Read bounded first+last detail-log bytes for evidence and attachment.

    The regular console capture is intentionally capped at 8 MiB. A compiler
    or traceback path may appear later, so FAIL_HANDOFF independently samples
    the persisted per-item log. The bundle remains bounded even for runaway
    commands.
    """
    meta: dict[str, object] = {"available": False, "truncated": False, "bytes": 0}
    if path is None:
        return fallback, None, meta
    try:
        if _path_is_link_or_reparse(path) or not path.is_file():
            return fallback, None, meta
        size = path.stat().st_size
        meta["available"] = True
        meta["original_bytes"] = size
        with path.open("rb") as fh:
            if size <= MAX_HANDOFF_DETAIL_LOG_BYTES:
                raw = fh.read(MAX_HANDOFF_DETAIL_LOG_BYTES + 1)
                if len(raw) > MAX_HANDOFF_DETAIL_LOG_BYTES:
                    raw = raw[:MAX_HANDOFF_DETAIL_LOG_BYTES]
                    meta["truncated"] = True
            else:
                half = MAX_HANDOFF_DETAIL_LOG_BYTES // 2
                head = fh.read(half)
                fh.seek(max(0, size - half))
                tail = fh.read(half)
                marker = b"\n[PTV: middle of DETAIL.log omitted by 64 MiB FAIL_HANDOFF limit]\n"
                raw = head + marker + tail
                meta["truncated"] = True
        meta["bytes"] = len(raw)
        # Use at most the evidence budget, split across beginning/end so a late
        # compiler error is not hidden behind verbose build output.
        if len(raw) <= MAX_HANDOFF_LOG_EVIDENCE_BYTES:
            evidence_raw = raw
        else:
            half = MAX_HANDOFF_LOG_EVIDENCE_BYTES // 2
            evidence_raw = raw[:half] + b"\n[PTV: log evidence middle omitted]\n" + raw[-half:]
        evidence = evidence_raw.decode("utf-8", errors="replace")
        return evidence, raw, meta
    except OSError as exc:
        meta["error"] = f"{type(exc).__name__}: {exc}"
        return fallback, None, meta


def _snapshot_handoff_sources(
    root: Path,
    attachments: list[tuple[str, Path]],
    snapshot_root: Path,
) -> tuple[list[tuple[str, Path]], list[dict[str, object]]]:
    """Freeze discovered source bytes before creating the ZIP.

    Each source is copied independently from a no-follow descriptor with
    generation checks. A disappearing/replaced optional attachment is skipped
    without touching snapshots that were already frozen successfully.
    """
    frozen: list[tuple[str, Path]] = []
    skipped: list[dict[str, object]] = []
    frozen_total = 0
    for rel, _src_hint in attachments:
        dst: Path | None = None
        fd = -1
        if len(frozen) >= MAX_HANDOFF_SOURCE_FILES:
            skipped.append({"path": rel, "reason": "max_source_files_during_snapshot"})
            continue
        src = _safe_handoff_source(root, rel)
        if src is None:
            skipped.append({"path": rel, "reason": "source_unavailable_before_snapshot"})
            continue
        try:
            flags = os.O_RDONLY | getattr(os, "O_BINARY", 0) | getattr(os, "O_NOFOLLOW", 0)
            fd = os.open(src, flags)
            before = os.fstat(fd)
            attrs = getattr(before, "st_file_attributes", 0)
            reparse = bool(attrs & getattr(stat, "FILE_ATTRIBUTE_REPARSE_POINT", 0x400))
            if not stat.S_ISREG(before.st_mode) or reparse:
                raise ValueError("source is no longer a regular non-reparse file")
            if before.st_size > MAX_HANDOFF_SOURCE_FILE_BYTES:
                skipped.append({"path": rel, "reason": "source_over_per_file_limit"})
                continue
            if frozen_total + before.st_size > MAX_HANDOFF_SOURCE_TOTAL_BYTES:
                skipped.append({"path": rel, "reason": "max_total_source_bytes_during_snapshot"})
                continue
            dst = snapshot_root.joinpath(*Path(rel).parts)
            dst.parent.mkdir(parents=True, exist_ok=True)
            copied = 0
            with os.fdopen(os.dup(fd), "rb") as in_fh, dst.open("xb") as out_fh:
                while True:
                    chunk = in_fh.read(1024 * 1024)
                    if not chunk:
                        break
                    copied += len(chunk)
                    if copied > MAX_HANDOFF_SOURCE_FILE_BYTES:
                        raise ValueError("source exceeded per-file limit during snapshot")
                    if frozen_total + copied > MAX_HANDOFF_SOURCE_TOTAL_BYTES:
                        raise ValueError("source set exceeded total limit during snapshot")
                    out_fh.write(chunk)
                out_fh.flush()
                try: os.fsync(out_fh.fileno())
                except OSError: pass
            after = os.fstat(fd)
            same_generation = (
                before.st_dev == after.st_dev and before.st_ino == after.st_ino
                and before.st_size == after.st_size
                and getattr(before, "st_mtime_ns", int(before.st_mtime * 1e9))
                    == getattr(after, "st_mtime_ns", int(after.st_mtime * 1e9))
            )
            if not same_generation or copied != after.st_size:
                try: dst.unlink()
                except OSError: pass
                dst = None
                skipped.append({"path": rel, "reason": "source_changed_during_snapshot"})
                continue
            frozen.append((rel, dst))
            frozen_total += copied
        except Exception as exc:
            if dst is not None:
                try: dst.unlink()
                except OSError: pass
            skipped.append({"path": rel, "reason": "snapshot_failed", "error": type(exc).__name__})
        finally:
            if fd >= 0:
                try: os.close(fd)
                except OSError: pass
    return frozen, skipped


def _discover_fail_handoff_sources(
    root: Path,
    item: QueueItem,
    patch_result: dict[str, object] | None,
    console_log: str,
) -> tuple[list[tuple[str, Path]], dict[str, object]]:
    """Automatically discover and bound source attachments for every PATCH FAIL."""
    ordered: list[tuple[str, str]] = []
    reason_by_path: dict[str, list[str]] = {}

    def merge(rows: list[tuple[str, str]]) -> None:
        for rel, reason in rows:
            if rel not in reason_by_path:
                reason_by_path[rel] = []
                ordered.append((rel, reason))
            if reason not in reason_by_path[rel]:
                reason_by_path[rel].append(reason)

    structured = _handoff_structured_path_evidence(root, item, patch_result)
    merge(structured)
    console_rows, basenames = _handoff_console_path_evidence(root, console_log)
    merge(console_rows)
    scanned_rows, scanned_files, scan_truncated = _scan_handoff_basenames(root, basenames)
    merge(scanned_rows)
    merge(_related_source_references(root, ordered))

    attachments: list[tuple[str, Path]] = []
    included: list[dict[str, object]] = []
    skipped: list[dict[str, object]] = []
    total = 0
    for rel, _ in ordered:
        src = _safe_handoff_source(root, rel)
        if src is None:
            skipped.append({"path": rel, "reason": "unsafe_missing_or_over_per_file_limit"})
            continue
        try:
            size = src.stat().st_size
        except OSError:
            skipped.append({"path": rel, "reason": "stat_failed"})
            continue
        if len(attachments) >= MAX_HANDOFF_SOURCE_FILES:
            skipped.append({"path": rel, "reason": "max_source_files"})
            continue
        if total + size > MAX_HANDOFF_SOURCE_TOTAL_BYTES:
            skipped.append({"path": rel, "reason": "max_total_source_bytes", "size": size})
            continue
        attachments.append((rel, src))
        total += size
        included.append({"path": rel, "size": size, "reasons": reason_by_path.get(rel, [])})

    discovery = {
        "format": "python-patch-tool-fail-source-discovery",
        "format_version": 1,
        "mode": "automatic_on_every_patch_failure",
        "structured_seed_count": len(structured),
        "console_path_count": len(console_rows),
        "console_unresolved_basenames": sorted(basenames),
        "basename_scan_files_examined": scanned_files,
        "basename_scan_truncated": scan_truncated,
        "discovered_paths": len(ordered),
        "included_files": included,
        "skipped_files": skipped,
        "included_total_bytes": total,
        "limits": {
            "max_source_files": MAX_HANDOFF_SOURCE_FILES,
            "max_source_file_bytes": MAX_HANDOFF_SOURCE_FILE_BYTES,
            "max_source_total_bytes": MAX_HANDOFF_SOURCE_TOTAL_BYTES,
            "max_repository_scan_files": MAX_HANDOFF_SCAN_FILES,
            "max_reference_text_bytes_per_seed": MAX_HANDOFF_REFERENCE_TEXT_BYTES,
        },
    }
    return attachments, discovery


def _enrich_patch_diagnosis(patch_result: dict[str, object] | None, console_log: str) -> dict[str, object] | None:
    if patch_result is None:
        return None
    diagnosis = patch_result.get("diagnosis")
    if not isinstance(diagnosis, dict):
        diagnosis = {"kind": "unknown", "message": "no structured diagnosis", "affected_paths": []}
        patch_result["diagnosis"] = diagnosis
    kind = str(diagnosis.get("kind") or "unknown")
    text = console_log.lower()
    if kind in {"patch_payload_failed", "unknown", "internal_error"}:
        if any(x in text for x in ("sha-256 mismatch", "sha256 mismatch", "checksum mismatch", "source drift", "baseline mismatch")):
            diagnosis["kind"] = "source_drift"
        elif any(x in text for x in ("expected block not found", "anchor missing", "anchor not found", "fuzzy block not found", "match is ambiguous")):
            diagnosis["kind"] = "anchor_mismatch"
        elif "syntaxerror" in text or "syntax error" in text:
            diagnosis["kind"] = "syntax_error"
        elif "traceback (most recent call last)" in text:
            diagnosis["kind"] = "python_exception"
    affected = [x for x in (diagnosis.get("affected_paths") or []) if isinstance(x, str)]
    # Backward-compatible python_patch_utils diagnostics print "ERROR: rel/path: message".
    for match in re.finditer(r"(?m)^ERROR:\s+([^:\r\n]+):\s+", console_log):
        rel = match.group(1).strip()
        if rel and not rel.startswith(("http", "/")) and ".." not in Path(rel).parts and rel not in affected:
            affected.append(rel)
    diagnosis["affected_paths"] = affected
    # These are guidance categories, NOT invented evidence. The exact error
    # and affected sources remain in diagnosis.message / FAIL_HANDOFF logs.
    hints = {
        "source_drift": (
            "Đối chiếu baseline/hash với source hiện tại, COLLECT đúng file bị ảnh "
            "hưởng rồi tạo PATCH mới; không tự bỏ qua checksum."
        ),
        "anchor_mismatch": (
            "Kiểm tra đoạn mã/anchor được báo trong source hiện tại, cập nhật "
            "ngữ cảnh PATCH và chạy preview/validate lại."
        ),
        "syntax_error": (
            "Xem file/dòng trong traceback hoặc validation log, sửa cú pháp "
            "trong PATCH rồi chạy validate trước khi thực thi."
        ),
        "python_exception": (
            "Đọc traceback đầy đủ trong FAIL_HANDOFF/DETAIL.log, sửa đúng "
            "nguyên nhân ngoại lệ rồi chạy validate lại."
        ),
        "package_input_changed": (
            "ZIP PATCH đã thay đổi so với bản kiểm tra; dùng bản gốc đúng "
            "checksum hoặc tạo package mới và preflight lại."
        ),
        "child_result_missing": (
            "PATCH runner không tạo kết quả có cấu trúc; kiểm tra DETAIL.log "
            "và lỗi khởi chạy runner trước khi thử lại."
        ),
    }
    final_kind = str(diagnosis.get("kind") or "")
    if final_kind in hints and not diagnosis.get("repair_hint"):
        diagnosis["repair_hint"] = hints[final_kind]
    return patch_result


def _create_recovery_collect_request(root: Path, item: QueueItem, patch_result: dict[str, object]) -> Path | None:
    diagnosis = patch_result.get("diagnosis")
    recovery = patch_result.get("recovery")
    if isinstance(recovery, dict) and recovery.get("collect_on_source_drift") is False:
        return None
    if not isinstance(diagnosis, dict) or diagnosis.get("kind") not in {"source_drift", "anchor_mismatch"}:
        return None
    paths = []
    for rel in diagnosis.get("affected_paths") or []:
        if isinstance(rel, str) and _safe_handoff_source(root, rel) is not None and rel not in paths:
            paths.append(rel)
    if not paths:
        return None
    patch_sha = str(patch_result.get("patch_sha256") or "")
    suffix = patch_sha[:12] if patch_sha else hashlib.sha256(item.name.encode()).hexdigest()[:12]
    name = f"CODE_COLLECTION_REQUEST_patch_recovery_{suffix}.zip"
    target = root / "patchs" / name
    request = {
        "id": f"patch-recovery-{suffix}",
        "title": f"Exact current source for failed PATCH {item.name}",
        "project": ensure_project_identity(root),
        "actions": [{"type": "pack", "paths": paths}],
    }
    inner = name[:-4] + ".json"

    def existing_same() -> bool:
        try:
            if target.is_symlink() or not target.is_file():
                return False
            with zipfile.ZipFile(target) as zf:
                existing = json.loads(zf.read(inner).decode("utf-8"))
            return existing == request
        except Exception:
            return False

    if target.exists() or target.is_symlink():
        return target if existing_same() else None

    fd, temp_name = tempfile.mkstemp(prefix=".ptv-recovery-", suffix=".zip", dir=root / "patchs")
    os.close(fd)
    temp = Path(temp_name)
    try:
        with zipfile.ZipFile(temp, "w", compression=zipfile.ZIP_DEFLATED) as zf:
            zf.writestr(inner, json.dumps(request, ensure_ascii=False, indent=2) + "\n")
        with zipfile.ZipFile(temp) as zf:
            if zf.testzip() is not None:
                raise ValueError("generated recovery request failed CRC")
        try:
            # Atomic no-overwrite publish when hard links are supported.
            os.link(temp, target)
            return target
        except FileExistsError:
            return target if existing_same() else None
        except OSError:
            # exFAT/FAT/network filesystems may not support hard links. Preserve
            # no-overwrite semantics with O_EXCL and verify the generated ZIP.
            fd = None
            try:
                fd = os.open(target, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
                with os.fdopen(fd, "wb") as out_fh, temp.open("rb") as in_fh:
                    fd = None
                    shutil.copyfileobj(in_fh, out_fh, length=1024 * 1024)
                    out_fh.flush()
                    try: os.fsync(out_fh.fileno())
                    except OSError: pass
                return target if existing_same() else None
            except FileExistsError:
                return target if existing_same() else None
            finally:
                if fd is not None:
                    try: os.close(fd)
                    except OSError: pass
    except Exception as exc:
        print(f"[PTV v{VERSION} WARNING] could not create recovery COLLECT request: {type(exc).__name__}: {exc}", file=sys.stderr)
        return None
    finally:
        try: temp.unlink()
        except FileNotFoundError: pass
        except OSError: pass

_SENSITIVE_BASENAMES = {".env", ".env.local", "id_rsa", "id_dsa", "id_ed25519", "credentials.json"}
_SENSITIVE_SUFFIXES = (".pem", ".key", ".p12", ".pfx", ".keystore", ".jks")
_SENSITIVE_TEXT_PATTERNS = (
    ("private_key", re.compile(r"-----BEGIN (?:[A-Z ]+ )?PRIVATE KEY-----", re.I)),
    ("authorization_header", re.compile(r"\bAuthorization\s*:\s*(?:Bearer|Basic)\s+\S+", re.I)),
    ("credential_assignment", re.compile(r"\b(?:api[_-]?key|access[_-]?token|secret|password)\s*[:=]\s*[^\s,;]+", re.I)),
)


def _sensitive_handoff_warnings(console_log: str, sources: list[tuple[str, Path]]) -> list[str]:
    """Return warning labels only; never copy detected secret values into metadata."""
    warnings: list[str] = []
    for rel, src in sources:
        low_name = src.name.lower()
        if low_name in _SENSITIVE_BASENAMES or low_name.endswith(_SENSITIVE_SUFFIXES):
            warnings.append(f"sensitive filename included exactly: {rel}")
        try:
            if src.stat().st_size <= 4 * 1024 * 1024:
                text = src.read_bytes()[:1024 * 1024].decode("utf-8", errors="ignore")
                for label, pattern in _SENSITIVE_TEXT_PATTERNS:
                    if pattern.search(text):
                        warnings.append(f"possible {label} in exact source attachment: {rel}")
        except OSError:
            pass
    sample = console_log[:4 * 1024 * 1024]
    for label, pattern in _SENSITIVE_TEXT_PATTERNS:
        if pattern.search(sample):
            warnings.append(f"possible {label} in console.log")
    return list(dict.fromkeys(warnings))


def _print_upload_action_block(path: Path | str, *, patch_failure: bool = False, companion_path: Path | str | None = None, root: Path | None = None, stream=None) -> None:
    """Print one high-visibility upload-required block without changing plain-text semantics.

    TTY/VT terminals receive a bright-yellow background for the PRIMARY label,
    ACTION REQUIRED instruction and exact artifact path.  The path remains
    complete/copyable and is additionally underlined.  NO_COLOR/non-TTY output
    stays byte-for-byte plain apart from the terminal-width-bounded rule rows.
    """
    out = stream if stream is not None else sys.stdout
    if root is not None and exact_agent_runtime_queue(root) is not None:
        print("Private PATCH diagnostic saved in owner runtime; no shared upload alias created.", file=out)
        return
    display_zip = Path(path).absolute()
    display_text = Path(companion_path).absolute() if companion_path is not None else None
    alias_used = False
    if root is not None:
        try:
            from python_patch_upload_alias import create_upload_aliases
            display_zip, display_text, alias_used = create_upload_aliases(
                root, display_zip, display_text, kind=("FAIL_HANDOFF" if patch_failure else "AI_SYNC")
            )
        except Exception:
            display_zip = Path(path).absolute()
            display_text = Path(companion_path).absolute() if companion_path is not None else None
    banner = (
        "!!! [PRIMARY - UPLOAD THIS FILE] PATCH FAIL HANDOFF !!!"
        if patch_failure else "!!! [PRIMARY - UPLOAD THIS FILE] !!!"
    )
    action = ">>> ACTION REQUIRED: UPLOAD TO CHATGPT / AI SERVER <<<"
    try:
        cols = _selector_term_width()
    except Exception:
        cols = 120
    width = max(1, min(72, int(cols) - 2))
    rule = "=" * width
    print(rule, file=out)
    if _result_color_enabled(out):
        block_style, path_style, reset = "\x1b[1;30;103m", "\x1b[1;4;30;103m", "\x1b[0m"
        print(f"{block_style}{_clip_selector_line(banner, width + 2)}{reset}", file=out)
        print(f"{block_style}{_clip_selector_line(action, width + 2)}{reset}", file=out)
        # Keep the pathname on its own physical output row.  A short hard-link
        # alias is preferred when available so terminals/task renderers that
        # hard-wrap long rows do not split the copyable path into two lines.
        print(f"{block_style}ZIP (preferred) — copy path below:{reset}", file=out)
        print(f"{path_style}{_safe_display(display_zip)}{reset}", file=out)
        if display_text is not None:
            print(f"{block_style}Clear-text TXT — copy path below:{reset}", file=out)
            print(f"{path_style}{_safe_display(display_text)}{reset}", file=out)
    else:
        print(_clip_selector_line(banner, width + 2), file=out)
        print(_clip_selector_line(action, width + 2), file=out)
        print("ZIP (preferred) — copy path below:", file=out)
        print(_safe_display(display_zip), file=out)
        if display_text is not None:
            print("Clear-text TXT — copy path below:", file=out)
            print(_safe_display(display_text), file=out)
    print(rule, file=out)


def _create_fail_handoff(
    root: Path,
    item: QueueItem,
    rc: int,
    console_log: str,
    patch_result: dict[str, object] | None,
    recovery_request: Path | None,
    *,
    detail_log_path: Path | None = None,
) -> Path | None:
    if isinstance(patch_result, dict):
        recovery_cfg = patch_result.get("recovery")
        if isinstance(recovery_cfg, dict) and recovery_cfg.get("fail_handoff") is False:
            print(
                f"[PTV v{VERSION} WARNING] recovery.fail_handoff=false is deprecated/ignored; "
                "every PATCH failure now creates a FAIL_HANDOFF with automatic source collection.",
                file=sys.stderr,
            )
    out: Path | None = None
    final: Path | None = None
    temp: Path | None = None
    stamp = datetime.now().strftime("%Y%m%d_%H%M%S_%f")
    summary: dict[str, object] = {
        "format": "python-patch-tool-fail-handoff",
        "format_version": 2,
        "project_identity": ensure_project_identity(root),
        "tool_version": VERSION,
        "patch": item.name,
        "rc": rc,
        "patch_result": patch_result,
        "recovery_collect_request": recovery_request.name if recovery_request else None,
        "patch_attachment": "not_checked",
        "attachment_warnings": [],
    }
    patch_path = native_queue_package(root, item.name)
    expected_patch_sha = patch_result.get("patch_sha256") if isinstance(patch_result, dict) else None
    attach_patch = False
    if patch_path.is_file() and not patch_path.is_symlink() and isinstance(expected_patch_sha, str):
        try:
            attach_patch = _sha256_file(patch_path) == expected_patch_sha
        except OSError:
            attach_patch = False
    if attach_patch:
        summary["patch_attachment"] = "exact_executed_queue_bytes"
    elif patch_path.exists() or patch_path.is_symlink():
        summary["patch_attachment"] = "omitted_queue_input_changed_or_unsafe"
    else:
        summary["patch_attachment"] = "omitted_queue_input_missing"

    snapshot_dir: Path | None = None
    try:
        try:
            out = _artifact_subdir(root, "fail_handoffs")
        except Exception as dir_exc:
            # A broken/symlinked optional subdirectory must not crash the PATCH
            # failure path. Fall back to the already-hardened artifact root.
            if exact_agent_runtime_queue(root) is not None:
                raise QueueSafetyError("private handoff directory unavailable") from dir_exc
            out = _artifact_run_root(root)
            summary.setdefault("attachment_warnings", []).append(
                f"fail_handoffs directory unavailable; used artifact-root fallback: {type(dir_exc).__name__}"
            )
            print(f"[PTV v{VERSION} WARNING] fail_handoffs directory unsafe/unavailable; using artifact-root fallback", file=sys.stderr)
        final = out / f"FAIL_HANDOFF_{_safe_slug(item.name,70)}_{stamp}.zip"
        fd, temp_name = tempfile.mkstemp(prefix=f".{final.name}.", suffix=".tmp", dir=out)
        os.close(fd)
        temp = Path(temp_name)
        evidence_log, detail_log_bytes, detail_log_meta = _read_handoff_detail_log(detail_log_path, console_log)
        summary["detail_log"] = detail_log_meta
        source_attachments, source_discovery = _discover_fail_handoff_sources(
            root, item, patch_result, evidence_log
        )

        snapshot_dir = Path(tempfile.mkdtemp(prefix=".ptv-handoff-sources-", dir=out))
        frozen_sources, snapshot_skips = _snapshot_handoff_sources(root, source_attachments, snapshot_dir)
        if snapshot_skips:
            source_discovery.setdefault("skipped_files", []).extend(snapshot_skips)
        frozen_paths = {rel for rel, _ in frozen_sources}
        included_rows = []
        included_total = 0
        for row in source_discovery.get("included_files") or []:
            if not isinstance(row, dict) or row.get("path") not in frozen_paths:
                continue
            rel = str(row["path"])
            snap = next(src for name, src in frozen_sources if name == rel)
            size = snap.stat().st_size
            item_row = dict(row)
            item_row["size"] = size
            item_row["sha256"] = _sha256_file(snap)
            item_row["snapshot"] = "stable_generation_copy"
            included_rows.append(item_row)
            included_total += size
        source_discovery["included_files"] = included_rows
        source_discovery["included_total_bytes"] = included_total
        source_discovery["snapshot_integrity"] = "generation_checked_per_file; failed files skipped without aborting handoff"

        sensitive_warnings = _sensitive_handoff_warnings(evidence_log, frozen_sources)
        summary["sensitive_content_warnings"] = sensitive_warnings

        from python_patch_ai_sync import decide_sync, patch_context_from_package
        patch_ai_context, patch_max_tested = patch_context_from_package(native_queue_package(root, item.name))
        ai_sync_decision = decide_sync(
            root,
            ai_context=patch_ai_context,
            fallback_known_tool_version=patch_max_tested,
            channel="patch",
        )

        # v6.18.5 additive historical diagnostics compatibility.  Keep the
        # exact v6 evidence untouched and add a separately redacted/normalized
        # derivative layer for the v5 COMPLETE diagnostic capabilities.
        compat_diagnostics = None
        try:
            from python_patch_diagnostics_compat import build_compat_evidence
            diagnosis = patch_result.get("diagnosis") if isinstance(patch_result, dict) else None
            compat_diagnostics = build_compat_evidence(
                root,
                patch_name=item.name,
                exact_log=evidence_log,
                diagnosis=diagnosis if isinstance(diagnosis, dict) else None,
                detail_truncated=bool(detail_log_meta.get("truncated")),
                source_count=len(included_rows),
            )
            summary["compat_diagnostics"] = {
                "status": "AVAILABLE",
                "path": "compat_diagnostics/",
                "redacted_derivative": True,
                "exact_v6_evidence_preserved": True,
            }
        except Exception as diag_exc:
            summary["compat_diagnostics"] = {"status": "UNAVAILABLE", "error": type(diag_exc).__name__}
            summary.setdefault("attachment_warnings", []).append(
                f"compat diagnostics unavailable: {type(diag_exc).__name__}"
            )

        summary["source_discovery"] = {
            "mode": source_discovery.get("mode"),
            "discovered_paths": source_discovery.get("discovered_paths"),
            "included_files": len(included_rows),
            "included_total_bytes": included_total,
            "skipped_files": len(source_discovery.get("skipped_files") or []),
        }

        attachment_warnings: list[str] = [str(x) for x in (summary.get("attachment_warnings") or [])]
        with zipfile.ZipFile(temp, "w", compression=zipfile.ZIP_DEFLATED, compresslevel=6) as zf:
            # Required diagnostic core is written from immutable in-memory data.
            zf.writestr("PROJECT_IDENTITY.json", json.dumps(summary["project_identity"], ensure_ascii=False, indent=2) + "\n")
            zf.writestr("PROJECT_IDENTITY_INSTRUCTIONS.txt", identity_ai_instructions(summary["project_identity"]))
            zf.writestr("console.log", console_log)
            if detail_log_bytes is not None:
                zf.writestr("DETAIL.log", detail_log_bytes)
            if sensitive_warnings:
                warning_text = (
                    "WARNING: This diagnostic bundle intentionally preserves exact source/log bytes.\n"
                    "Review before uploading if the destination is not trusted.\n"
                    "A redacted compatibility derivative is available under compat_diagnostics/ when generated.\n\n- "
                    + "\n- ".join(sensitive_warnings) + "\n"
                )
                zf.writestr("SENSITIVE_CONTENT_WARNING.txt", warning_text)

            if compat_diagnostics is not None:
                try:
                    from python_patch_diagnostics_compat import write_zip_evidence
                    write_zip_evidence(zf, compat_diagnostics)
                except Exception as diag_write_exc:
                    attachment_warnings.append(f"compat diagnostics write failed: {type(diag_write_exc).__name__}")

            # Every source is written from the stable snapshot, never directly
            # from a concurrently changing working tree.
            for rel, src in frozen_sources:
                try:
                    zf.write(src, f"current_source/{rel}")
                except Exception as exc:
                    attachment_warnings.append(f"source attachment write failed: {rel}: {type(exc).__name__}")

            # Optional context must never be allowed to destroy the mandatory
            # failure bundle if a file disappears during cleanup/concurrency.
            if attach_patch:
                try:
                    if patch_path.is_file() and not patch_path.is_symlink() and _sha256_file(patch_path) == expected_patch_sha:
                        zf.write(patch_path, f"patch/{item.name}")
                    else:
                        summary["patch_attachment"] = "omitted_queue_input_changed_during_handoff"
                except Exception as exc:
                    summary["patch_attachment"] = "omitted_queue_input_attachment_failed"
                    attachment_warnings.append(f"patch attachment failed: {type(exc).__name__}")
            docs = [
                RUNTIME_ROOT/"implementing.md",
                RUNTIME_ROOT/"PYTHON_PATCH_TOOL_FEATURES_VI.md",
                RUNTIME_LIB_DIR/"VERSION",
                RUNTIME_LIB_DIR/"docs"/"PATCH_PACKAGE_SCHEMA.json",
            ]
            for doc in docs:
                try:
                    if doc.is_file() and not doc.is_symlink():
                        zf.write(doc, f"tool_context/{doc.name}")
                except Exception as exc:
                    attachment_warnings.append(f"tool context attachment failed: {doc.name}: {type(exc).__name__}")
            if recovery_request is not None:
                try:
                    if recovery_request.is_file() and not recovery_request.is_symlink():
                        zf.write(recovery_request, f"recovery/{recovery_request.name}")
                except Exception as exc:
                    attachment_warnings.append(f"recovery request attachment failed: {type(exc).__name__}")

            # Human-run command evidence is part of the exact PATCH failure
            # context.  Embed it additively under manual_execution/ so an AI can
            # inspect the step instructions and console logs without losing the
            # normal FAIL_HANDOFF/source evidence.
            manual = patch_result.get("manual_execution") if isinstance(patch_result, dict) and isinstance(patch_result.get("manual_execution"), dict) else None
            if isinstance(manual, dict):
                summary["manual_execution"] = {
                    "status": manual.get("status"),
                    "result_zip": manual.get("result_zip"),
                    "result_text": manual.get("result_text"),
                    "work_dir": manual.get("work_dir"),
                }
                for key in ("result_zip", "result_text"):
                    raw = manual.get(key)
                    if not isinstance(raw, str) or not raw:
                        continue
                    try:
                        mp = root / raw
                        if mp.is_file() and not mp.is_symlink():
                            zf.write(mp, f"manual_execution/{mp.name}")
                    except Exception as exc:
                        attachment_warnings.append(f"manual execution {key} attachment failed: {type(exc).__name__}")
                raw_work = manual.get("work_dir")
                if isinstance(raw_work, str) and raw_work:
                    try:
                        work = (root / raw_work).resolve(strict=True)
                        work.relative_to(root.resolve(strict=True))
                        for mp in sorted(work.rglob("*")):
                            if not mp.is_file() or mp.is_symlink():
                                continue
                            rel = mp.relative_to(work).as_posix()
                            zf.write(mp, f"manual_execution/work/{rel}")
                    except Exception as exc:
                        attachment_warnings.append(f"manual execution work evidence attachment failed: {type(exc).__name__}")

            try:
                from python_patch_ai_sync import write_sync_bundle_to_zip
                summary["ai_tool_sync"] = write_sync_bundle_to_zip(zf, root, ai_sync_decision)
            except Exception as sync_exc:
                # AI sync is additive context; never destroy the mandatory failure
                # handoff if this derivative documentation channel malfunctions.
                summary["ai_tool_sync"] = {
                    "status": "UNAVAILABLE",
                    "error": type(sync_exc).__name__,
                    "tool_version": VERSION,
                }
                attachment_warnings.append(f"AI tool sync unavailable: {type(sync_exc).__name__}")

            summary["attachment_warnings"] = attachment_warnings
            # Write metadata after optional attachment attempts so it describes
            # what actually made it into this exact ZIP.
            zf.writestr("SOURCE_DISCOVERY.json", json.dumps(source_discovery, ensure_ascii=False, indent=2) + "\n")
            zf.writestr("FAIL_SUMMARY.json", json.dumps(summary, ensure_ascii=False, indent=2) + "\n")

        os.replace(temp, final)
        with zipfile.ZipFile(final) as zf:
            if zf.testzip() is not None:
                raise ValueError("FAIL_HANDOFF ZIP CRC check failed")
        companion = None
        try:
            from python_patch_cleartext_companion import create_zip_cleartext_companion
            companion = create_zip_cleartext_companion(final, artifact_kind="PATCH FAIL_HANDOFF")
        except Exception as companion_exc:
            # Never sacrifice the mandatory ZIP handoff if the derived text view
            # cannot be produced; surface the missing companion loudly instead.
            print(
                f"[PTV v{VERSION} WARNING] FAIL_HANDOFF clear-text companion unavailable: "
                f"{type(companion_exc).__name__}: {companion_exc}",
                file=sys.stderr,
            )
        print("")
        print(
            "FAIL HANDOFF SOURCES: "
            f"included={len(included_rows)} | "
            f"bytes={included_total} | "
            f"skipped={len(source_discovery.get('skipped_files') or [])}"
        )
        if detail_log_meta.get("truncated"):
            print("FAIL HANDOFF LOG: bounded DETAIL.log includes beginning + end of oversized log")
        if ai_sync_decision.attach:
            print(f"[PTV v{VERSION}] AI TOOL UPDATE INCLUDED — upload this FAIL_HANDOFF to AI before the next PATCH/COLLECT request")
        if companion is not None and exact_agent_runtime_queue(root) is None:
            try:
                from python_patch_ai_sync import mark_sync_delivered
                mark_sync_delivered(root, ai_sync_decision, artifact=final.relative_to(root).as_posix())
            except Exception:
                pass
        _print_upload_action_block(final, patch_failure=True, companion_path=companion, root=root)
        return final
    except Exception as exc:
        print(f"[PTV v{VERSION} WARNING] could not create FAIL_HANDOFF: {type(exc).__name__}: {exc}", file=sys.stderr)
        for path in (temp, final):
            if path is None:
                continue
            try: path.unlink()
            except OSError: pass
        return None
    finally:
        if snapshot_dir is not None:
            shutil.rmtree(snapshot_dir, ignore_errors=True)


def _run_foreground_child(
    root: Path, cmd: list[str], *, env: dict[str, str] | None = None, timeout: int | None = None, label: str = "child"
) -> int:
    """Run a foreground tool child with signal/tree containment.

    Unlike ``subprocess.run()``, this keeps the dispatcher in control of the
    whole child process group when Ctrl+C/SIGTERM arrives.  ``timeout=None``
    is intentional for COLLECT: collection is resource-bounded by its request
    contract and may legitimately be long-running, but it must still terminate
    cleanly when the user stops it.
    """
    kwargs: dict[str, object] = {"cwd": root, "env": env}
    if os.name != "nt":
        kwargs["start_new_session"] = True
        if label == "COLLECT":
            source_env = env if env is not None else os.environ
            raw_event_fd = str(source_env.get("TASKDECK_PATCH_EVENT_FD", "")).strip()
            try:
                event_fd = int(raw_event_fd, 10)
                if event_fd >= 3:
                    os.fstat(event_fd)
                    kwargs["pass_fds"] = (event_fd,)
            except (OSError, ValueError):
                pass
    elif hasattr(subprocess, "CREATE_NEW_PROCESS_GROUP"):
        kwargs["creationflags"] = subprocess.CREATE_NEW_PROCESS_GROUP
    proc = subprocess.Popen(cmd, **kwargs)
    old_sigterm = None
    if hasattr(signal, "SIGTERM"):
        try:
            old_sigterm = signal.getsignal(signal.SIGTERM)
            signal.signal(signal.SIGTERM, _raise_patch_child_signal)
        except Exception:
            old_sigterm = None
    started = time.monotonic()
    try:
        while True:
            try:
                raw = proc.wait(timeout=0.2)
                return _normalize_subprocess_rc(raw)
            except subprocess.TimeoutExpired:
                if timeout is not None and time.monotonic() - started >= max(1, int(timeout)):
                    term = getattr(signal, "SIGTERM", signal.SIGINT)
                    _forward_patch_signal(proc, term)
                    try:
                        proc.wait(timeout=10)
                    except subprocess.TimeoutExpired:
                        _forward_patch_signal(proc, getattr(signal, "SIGKILL", term))
                        try: proc.wait(timeout=5)
                        except subprocess.TimeoutExpired: pass
                    print(f"[PTV v{VERSION} TIMEOUT] {label} exceeded {int(timeout)}s; process tree contained", file=sys.stderr)
                    return 124
    except KeyboardInterrupt:
        _forward_patch_signal(proc, signal.SIGINT)
        try:
            proc.wait(timeout=10)
        except subprocess.TimeoutExpired:
            _forward_patch_signal(proc, getattr(signal, "SIGKILL", signal.SIGTERM))
            try: proc.wait(timeout=5)
            except subprocess.TimeoutExpired: pass
        raise
    except _PatchChildSignal as exc:
        _forward_patch_signal(proc, exc.signum)
        try:
            proc.wait(timeout=10)
        except subprocess.TimeoutExpired:
            _forward_patch_signal(proc, getattr(signal, "SIGKILL", exc.signum))
            try: proc.wait(timeout=5)
            except subprocess.TimeoutExpired: pass
        return 128 + abs(int(exc.signum))
    finally:
        if old_sigterm is not None:
            try: signal.signal(signal.SIGTERM, old_sigterm)
            except Exception: pass


def _runner_command(root: Path, action: str, item: QueueItem, *, no_validation: bool = False) -> list[str]:
    # Private Patch Tool children must come from the same installed runtime as
    # this dispatcher. project_root is source/config/artifact scope only and
    # may intentionally have no tools/_patch_lib after TaskDeck migration.
    runner = RUNTIME_LIB_DIR / "python_patch_runner.py"
    cmd = [sys.executable, str(runner)]
    if action in {"inspect", "validate", "preview"}:
        cmd.append(action)
    private = exact_agent_runtime_queue(root)
    source = str(native_queue_package(root, item.name)) if private is not None else f"patchs/{item.name}"
    cmd += ["--patch", source, "--transaction", "off"]
    if no_validation and action == "execute":
        cmd.append("--no-validation")
    return cmd

def _collect_command(root: Path, item: QueueItem) -> list[str]:
    progress = RUNTIME_LIB_DIR / "python_patch_collect_progress_v6_7.py"
    compat = RUNTIME_LIB_DIR / "python_patch_collect_compat.py"
    return [
        sys.executable, str(progress),
        "--project-root", str(root),
        "--collector", str(compat),
        "--", "request", f"patchs/{item.name}",
    ]


def _run_runner_captured(
    root: Path, cmd: list[str], *, env: dict[str, str] | None = None, timeout: int = 120
) -> tuple[int, str, bool]:
    """Run a read-only runner child with timeout-aware tree containment.

    `subprocess.run(..., timeout=...)` force-kills only the direct child.  The
    runner can itself own a managed OPS/helper process group, so on timeout we
    first deliver a termination signal to the runner and let its cleanup path
    quiesce descendants before using a hard-kill fallback.
    """
    kwargs: dict[str, object] = {
        "cwd": root, "env": env, "stdout": subprocess.PIPE, "stderr": subprocess.STDOUT,
        "text": True, "encoding": "utf-8", "errors": "replace",
    }
    if os.name != "nt":
        kwargs["start_new_session"] = True
    elif hasattr(subprocess, "CREATE_NEW_PROCESS_GROUP"):
        kwargs["creationflags"] = subprocess.CREATE_NEW_PROCESS_GROUP
    proc = subprocess.Popen(cmd, **kwargs)
    try:
        text, _ = proc.communicate(timeout=max(1, int(timeout)))
        return _normalize_subprocess_rc(proc.returncode or 0), text or "", False
    except subprocess.TimeoutExpired as exc:
        partial = exc.output if isinstance(exc.output, str) else ""
        term = getattr(signal, "SIGTERM", signal.SIGINT)
        _forward_patch_signal(proc, term)
        try:
            tail, _ = proc.communicate(timeout=10)
        except subprocess.TimeoutExpired:
            _forward_patch_signal(proc, getattr(signal, "SIGKILL", term))
            try:
                tail, _ = proc.communicate(timeout=5)
            except Exception:
                tail = ""
        text = (partial or "") + (tail or "")
        text += f"\n[PTV v{VERSION} TIMEOUT] runner exceeded {int(timeout)}s; process tree contained\n"
        return 124, text, True
    except KeyboardInterrupt:
        _forward_patch_signal(proc, signal.SIGINT)
        try:
            proc.communicate(timeout=10)
        except Exception:
            _forward_patch_signal(proc, getattr(signal, "SIGKILL", signal.SIGTERM))
        raise


def _inspect_item(root: Path, item: QueueItem) -> int:
    if item.kind != "PATCH":
        print("INSPECT: chỉ áp dụng cho PATCH; COLLECT được preflight theo schema khi discovery.")
        return 2
    try:
        return _run_foreground_child(root, _runner_command(root, "inspect", item), timeout=1830, label="PATCH inspect")
    except KeyboardInterrupt:
        return 130


def _preview_item(root: Path, item: QueueItem) -> int:
    if item.kind != "PATCH":
        print("PREVIEW: chỉ áp dụng cho PATCH.")
        return 2
    try:
        return _run_foreground_child(root, _runner_command(root, "preview", item), timeout=1830, label="PATCH preview")
    except KeyboardInterrupt:
        return 130


def _validate_item(root: Path, item: QueueItem) -> int:
    if item.kind != "PATCH":
        print("VALIDATE: chỉ áp dụng cho PATCH.")
        return 2
    try:
        return _run_foreground_child(root, _runner_command(root, "validate", item), timeout=1830, label="PATCH validate")
    except KeyboardInterrupt:
        return 130


def _safe_display(value: str) -> str:
    value = _ANSI_RE.sub("", str(value))
    out: list[str] = []
    for ch in value:
        if ch in "\r\n\t":
            out.append(" ")
            continue
        if unicodedata.category(ch) == "Cc":
            continue
        out.append(ch)
    return "".join(out)


def _bounded_failure_output_tail(value: object, max_bytes: int = 16384) -> str:
    clean = _LivePatchStatus._sanitize_log_text(str(value or "")).strip()
    if not clean:
        return ""
    raw = clean.encode("utf-8", errors="replace")
    if len(raw) > max_bytes:
        clean = raw[-max_bytes:].decode("utf-8", errors="ignore")
    return clean.strip()


def natural_name_key(value: str):
    return tuple(int(x) if x.isdigit() else x for x in re.split(r"(\d+)", value.lower()))



def _zip_has_root_patch_manifest(path: Path) -> bool:
    if path.suffix.lower() != ".zip" or not path.is_file():
        return False
    try:
        with zipfile.ZipFile(path) as zf:
            return "PATCH_TOOL_MANIFEST.json" in {n for n in zf.namelist() if not n.endswith("/")}
    except Exception:
        return False


def _zip_has_root_collection_manifest(path: Path) -> bool:
    """Return True for the canonical readonly COLLECT result marker.

    A result archive is evidence, never executable queue input.  This marker is
    intentionally checked before PATCH routing so an ambiguous archive carrying
    both root manifests fails closed as a collection result instead of running
    collected evidence as a PATCH.
    """
    if path.suffix.lower() != ".zip" or not path.is_file():
        return False
    try:
        with zipfile.ZipFile(path) as zf:
            return "COLLECTION_MANIFEST.json" in {n for n in zf.namelist() if not n.endswith("/")}
    except Exception:
        return False



def _archive_nonrunnable_reason(names: list[str]) -> str | None:
    """Return a structural support/distribution reason for archive members.

    Supports both root archives and one-or-more-folder wrappers by matching
    marker paths relative to their common prefix.  Re-zipping a valid COLLECT
    result on macOS commonly injects ``__MACOSX``/``.DS_Store`` metadata outside
    that wrapper.  Those metadata entries must not make collected ``patch_*.py``
    evidence executable again.
    """
    normalized = [n.replace("\\", "/").strip("/") for n in names]

    def _archive_metadata(name: str) -> bool:
        parts = [part for part in name.split("/") if part]
        if not parts:
            return True
        if parts[0] == "__MACOSX":
            return True
        return parts[-1] in {".DS_Store", "Thumbs.db", "desktop.ini"}

    semantic = [n for n in normalized if not _archive_metadata(n)]

    # Tool distribution: launcher and _patch_lib under the same prefix.
    launcher_suffix = "tools/run_python_patches.sh"
    for name in normalized:
        if name == launcher_suffix:
            prefix = ""
        elif name.endswith("/" + launcher_suffix):
            prefix = name[: -len(launcher_suffix)]
        else:
            continue
        lib_prefix = prefix + "tools/_patch_lib/"
        if any(n.startswith(lib_prefix) for n in normalized):
            return "tool_distribution"

    # Readonly COLLECT result archive: the canonical COLLECTION_MANIFEST.json
    # lives at the archive root. Accept one wrapper directory as well, because
    # users may re-zip an extracted collection folder before placing it in
    # patchs/. Canonical collection-result identity is fail-closed and wins
    # over patch-looking evidence; a normal v5 PATCH without that result marker
    # still routes by its root PATCH_TOOL_MANIFEST.json.
    collection_manifest = "COLLECTION_MANIFEST.json"
    if collection_manifest in semantic:
        return "collection_result_archive"
    for name in semantic:
        if Path(name).name != collection_manifest:
            continue
        parent = str(Path(name).parent).replace("\\", "/")
        if parent in {"", "."}:
            return "collection_result_archive"
        prefix = parent.rstrip("/") + "/"
        if semantic and all(n == parent or n.startswith(prefix) for n in semantic):
            return "collection_result_archive"

    # Handoff: the canonical marker pair shares the same archive parent.
    handoff_parents = {
        str(Path(n).parent).replace("\\", "/")
        for n in normalized
        if Path(n).name == "HANDOFF_README.md"
    }
    state_parents = {
        str(Path(n).parent).replace("\\", "/")
        for n in normalized
        if Path(n).name == "CURRENT_STATE.md"
    }
    if handoff_parents & state_parents:
        return "handoff_archive"
    return None


def _zip_known_nonrunnable(path: Path) -> tuple[bool, str]:
    """Recognize support/distribution ZIPs before COLLECT routing.

    A HANDOFF may legitimately preserve the original CODE_COLLECTION_REQUEST
    JSON as evidence. That must never make the handoff itself runnable as a
    new readonly collection request. Root PATCH manifest precedence is handled
    by discover_queue() before this helper.
    """
    if path.suffix.lower() != ".zip" or not path.is_file():
        return False, ""
    try:
        with zipfile.ZipFile(path) as zf:
            names = [n for n in zf.namelist() if not n.endswith("/")]
        reason = _archive_nonrunnable_reason(names)
        return (reason is not None, reason or "")
    except Exception:
        # Invalid ZIP handling remains with the normal classifier below.
        return False, ""

def inspect_collect_zip(path: Path):
    if path.suffix.lower() != ".zip" or not path.is_file():
        return False, ""
    try:
        with zipfile.ZipFile(path) as zf:
            req = [
                n
                for n in zf.namelist()
                if not n.endswith("/") and COLLECT_JSON_RE.match(Path(n).name)
            ]
            if len(req) != 1:
                return False, f"request_json_count={len(req)}"
            info = zf.getinfo(req[0])
            if info.file_size > MAX_COLLECT_REQUEST_JSON_BYTES:
                return False, f"request_too_large={info.file_size}"
            try:
                raw = zf.read(req[0])
                data = json.loads(raw.decode("utf-8"), object_pairs_hook=_reject_duplicate_json_pairs)
            except json.JSONDecodeError as exc:
                # Do not echo malformed JSON source or OAuth-like tokens.
                # Line/column and parser reason are sufficient to repair it.
                return False, (
                    f"invalid_request_json:JSONDecodeError at line {exc.lineno}, "
                    f"column {exc.colno}: {_safe_display(exc.msg)[:200]}"
                )
            except UnicodeDecodeError as exc:
                return False, f"invalid_request_json:UTF-8 decode error at byte {exc.start}"
            except ValueError as exc:
                # Includes the strict duplicate-key parser. Report only the
                # bounded exception classification; never dump request bytes.
                return False, f"invalid_request_json:{type(exc).__name__}: {_safe_display(str(exc))[:200]}"
            except Exception as exc:
                return False, f"invalid_request_json:{type(exc).__name__}"
            try:
                validated = validate_request_data(data)
            except CollectSchemaError as exc:
                return False, f"schema_error:{exc}"
            return True, f"id={validated.get('id') or 'collect'} actions={len(validated['actions'])}"
    except zipfile.BadZipFile as exc:
        return False, f"invalid_zip:BadZipFile: {_safe_display(str(exc))[:200]}"
    except (OSError, RuntimeError) as exc:
        # Keep OS failure classification, but never echo arbitrary absolute
        # filesystem paths from exception messages in protocol events.
        return False, f"invalid_zip:{type(exc).__name__}"
    except Exception as exc:
        return False, f"invalid_zip:{type(exc).__name__}"


def _invalid_queue_diagnosis(item: QueueItem) -> dict[str, str]:
    """Explain an unexecutable queue item using the original discovery evidence.

    Never infer a different project identity, guess a replacement artifact, or
    include arbitrary request JSON / source bytes in the diagnostic.
    """
    raw = str(item.detail or "").strip()
    detail = _safe_display(raw)[:1600]
    code, _, value = detail.partition(":")
    if detail.startswith("schema_error:"):
        why = value or "COLLECT schema validation rejected the request"
        hint = (
            "Sửa JSON CODE_COLLECTION_REQUEST theo schema COLLECT; kiểm tra "
            "project.key và project.id phải khớp chính xác project đang mở, "
            "các trường bắt buộc, kiểu dữ liệu, actions và đường dẫn. "
            "Tạo lại ZIP rồi kiểm tra lại; không tự đoán project identity."
        )
    elif detail.startswith("invalid_request_json:"):
        why = "JSON yêu cầu COLLECT không đọc/parse được: " + (value or "invalid JSON")
        hint = (
            "Mở CODE_COLLECTION_REQUEST*.json trong ZIP; kiểm tra UTF-8, cú pháp JSON, "
            "dấu phẩy/dấu nháy và key bị trùng. Sửa và nén lại."
        )
    elif detail.startswith("request_json_count="):
        code = "request_json_count"
        count = detail.partition("=")[2]
        why = ("Không tìm thấy JSON CODE_COLLECTION_REQUEST hợp lệ trong ZIP"
               if count == "0" else
               f"ZIP chứa {count} file JSON yêu cầu COLLECT; chỉ được có chính xác 1")
        hint = ("Đưa chính xác một file CODE_COLLECTION_REQUEST*.json theo schema vào ZIP; "
                "loại bỏ bản trùng/đổi tên sai và không dùng COLLECTION_RESULT làm request.")
    elif detail.startswith("request_too_large="):
        code = "request_too_large"
        why = "JSON yêu cầu vượt giới hạn dung lượng: " + detail.partition("=")[2] + " bytes"
        hint = ("Rút gọn JSON yêu cầu; chia thành các COLLECT nhỏ hơn nếu cần. "
                "Không tăng giới hạn hoặc bỏ kiểm tra an toàn.")
    elif detail.startswith("invalid_zip:"):
        why = "Không thể đọc ZIP yêu cầu: " + (value or "corrupt/unsupported ZIP")
        hint = "Tạo lại ZIP hợp lệ; kiểm tra file không bị cắt cụt, hỏng CRC hoặc sai định dạng."
    else:
        code = code or "unknown_invalid_item"
        why = detail or f"Loại item {item.kind} không có đường chạy hợp lệ"
        hint = ("Kiểm tra ZIP/manifest và định dạng yêu cầu COLLECT hoặc PATCH theo tài liệu; "
                "giữ nguyên project identity đang hoạt động và chạy validate trước khi thử lại.")
    return {
        "kind": "invalid_queue_item",
        "reason_code": code[:96],
        "message": _safe_display(why)[:2048],
        "discovery_detail": detail,
        "repair_hint": _safe_display(hint)[:1200],
    }


def _invalid_collect_handoff(root: Path, item: QueueItem) -> dict[str, str]:
    """Read-only AI handoff: never change, repack or execute the source ZIP."""
    diag = _invalid_queue_diagnosis(item)
    label = _safe_display(item.name).replace(chr(96), "'")[:240]
    observed = [str(diag["discovery_detail"])]
    fixes: list[str] = []
    context_lines: list[str] = []
    path = native_queue_package(root, item.name)
    try:
        with zipfile.ZipFile(path) as archive:
            entries = [n for n in archive.namelist()
                       if not n.endswith("/") and COLLECT_JSON_RE.match(Path(n).name)]
            if len(entries) == 1:
                info = archive.getinfo(entries[0])
                if info.file_size <= MAX_COLLECT_REQUEST_JSON_BYTES:
                    request_bytes = archive.read(entries[0])
                    request = json.loads(
                        request_bytes.decode("utf-8"),
                        object_pairs_hook=_reject_duplicate_json_pairs,
                    )
                    if isinstance(request, dict):
                        schema = load_schema()
                        limit_fields = set(schema["limits"]["allowed_fields"])
                        context_lines.append(
                            "- SHA256 of the original request JSON member (identity of these exact bytes): "
                            + hashlib.sha256(request_bytes).hexdigest()
                        )
                        request_id = request.get("id")
                        if isinstance(request_id, str) and 0 < len(request_id) <= 128 and re.fullmatch(r"[A-Za-z0-9._-]+", request_id):
                            context_lines.append("- Original request.id: " + request_id)
                        context_lines.append(
                            f"- Schema: bundled COLLECT_ACTION_SCHEMA.json, tool_version="
                            f"{_safe_display(str(schema.get('tool_version', 'unknown')))[:30]}"
                        )
                        member = Path(entries[0]).name
                        context_lines.append(
                            "- Original ZIP JSON member: "
                            + _safe_display(member).replace(chr(96), "'")[:180]
                        )
                        declared = request.get("project")
                        def identity_value(value):
                            if isinstance(value, str) and 0 < len(value) <= 128 and re.fullmatch(r"[A-Za-z0-9._-]+", value):
                                return value
                            return "(missing/invalid; inspect original JSON)"
                        if isinstance(declared, dict):
                            declared_key = identity_value(declared.get("key"))
                            declared_id = identity_value(declared.get("id"))
                        else:
                            declared_key = declared_id = "(missing/invalid; inspect original JSON)"
                        context_lines.append(
                            f"- Project identity declared in request (NOT automatically trusted): "
                            f"key={declared_key}, id={declared_id}"
                        )
                        try:
                            local_project = load_project_config(root).get("project")
                            if isinstance(local_project, dict):
                                local_key = identity_value(local_project.get("key"))
                                local_id = identity_value(local_project.get("id"))
                                verified = (local_key == declared_key and local_id == declared_id and
                                            "(missing/invalid" not in local_key and "(missing/invalid" not in local_id)
                                context_lines.append(
                                    f"- Local .python_patch_tool.json identity (read-only): "
                                    f"key={local_key}, id={local_id}; "
                                    + ("MATCH on both fields" if verified else
                                       "NOT VERIFIED / MISMATCH: stop; do not substitute either identity")
                                )
                            else:
                                context_lines.append(
                                    "- Local project identity: NOT VERIFIED (project fields absent in "
                                    ".python_patch_tool.json); never infer key/id from workspace name"
                                )
                        except (OSError, ValueError, TypeError) as exc:
                            context_lines.append(
                                "- Local project identity: NOT VERIFIED (cannot safely read "
                                ".python_patch_tool.json); do not guess key/id"
                            )
                        actions = request.get("actions")
                        if isinstance(actions, list):
                            context_lines.append(f"- Source action count: {len(actions)}; preserve all valid actions, original order, limits and profile names")
                            context_lines.extend(summarize_database_select(actions)[:16])
                            nested_counts = {"select": 0, "order_by": 0}
                            for index, action in enumerate(actions, 1):
                                if not isinstance(action, dict):
                                    continue
                                kind = action.get("type")
                                spec = schema["actions"].get(kind) if isinstance(kind, str) else None
                                if not isinstance(spec, dict):
                                    continue
                                for field in sorted(set(action) - set(spec["allowed_fields"]))[:10]:
                                    loc = f"action[{index}] ({kind}).{field}"
                                    observed.append(f"{loc}: unsupported field")
                                    if field in limit_fields:
                                        fixes.append(
                                            f"Remove {loc}; if this limit is needed, declare it "
                                            f"once as request.limits.{field} subject to the schema ceiling."
                                        )
                                    else:
                                        fixes.append(
                                            f"Remove or rewrite {loc} using fields allowed for action "
                                            f"type {kind} in COLLECT_ACTION_SCHEMA.json."
                                        )
                                if kind == "database_select":
                                    nested_errors, nested_fixes, counts = inspect_database_select_items(action, index)
                                    observed.extend(nested_errors)
                                    fixes.extend(nested_fixes)
                                    for key, count in counts.items():
                                        nested_counts[key] += count
                            if nested_counts["select"] or nested_counts["order_by"]:
                                context_lines.append(
                                    f"- Deterministic nested-shape corrections detected: "
                                    f"select={nested_counts['select']}, order_by={nested_counts['order_by']}. "
                                    "These are observations, not proof that every other field is valid."
                                )
    except (OSError, ValueError, KeyError, TypeError, RuntimeError, zipfile.BadZipFile, UnicodeError):
        pass
    errors = list(dict.fromkeys(_safe_display(x)[:220] for x in observed if x))[:48]
    instructions = list(dict.fromkeys(_safe_display(x)[:300] for x in fixes))[:48]
    context_lines = list(dict.fromkeys(_safe_display(x)[:520] for x in context_lines))[:24]
    if not instructions:
        instructions = [_safe_display(str(diag["repair_hint"]))[:1000]]
    tick = chr(96)
    md = (
        "# COLLECT INVALID — Handoff for AI\n\n"
        "Status: INVALID / NOT EXECUTED. Original ZIP must remain unchanged.\n\n"
        f"Input: {tick}{label}{tick}\n"
        f"Category: {tick}{_safe_display(diag['reason_code'])[:100]}{tick}\n\n"
        "## Source facts and identity (not guessed)\n\n"
        + ("\n".join(context_lines) + "\n\n" if context_lines else
           "- Original JSON could not be safely inspected; do not invent request metadata.\n\n")
        + "## Validation errors (validator first failure + static scan; not exhaustive)\n\n"
        + "".join(f"- {line}\n" for line in errors)
        + "\n## Instructions for AI (no automatic repair)\n\n"
        + "".join(f"{i}. {line}\n" for i, line in enumerate(instructions, 1))
        + "\n"
        "STOP if the original request ZIP / its exact CODE_COLLECTION_REQUEST JSON is not supplied "
        "to the AI. This report intentionally does not contain the whole original request and "
        "cannot safely be used to reconstruct it; ask the owner for the original, compare the "
        "JSON member SHA256 when available, and do not generate a successor from summary alone.\n\n"
        "Every select item must be an object with expr (a validated expression AST) and optional alias; "
        "every order_by item must use expr and optional direction (ASC/DESC). "
        "Preserve the original existing column names, aliases, order priority, limits, profile, "
        "table names and action IDs exactly; fix only schema-invalid shape. "
        "For items that do not match the demonstrated simple rewrite, do not guess a replacement. "
        "Revalidate the ENTIRE newly created request; the first reported error is not the only possible error.\n\n"
        "Review the original CODE_COLLECTION_REQUEST JSON against "
        "tools/_patch_lib/docs/COLLECT_ACTION_SCHEMA.json and the active "
        "project identity. Keep every valid collection action intact. "
        "Do not guess project.key/project.id or fabricate paths. Only if "
        "the owner delegates a repair, create a NEW differently named ZIP "
        "containing exactly one valid CODE_COLLECTION_REQUEST JSON. "
        "Never overwrite, delete, rename or execute the original ZIP. "
        "Validate the new ZIP before proposing it for execution.\n\n"
        "## Safety\n\n"
        "TaskDeck generated this diagnostic file without executing any "
        "PATCH/COLLECT payload or modifying the original ZIP. "
        "This handoff is NOT a corrected request.\n"
    )
    safe_stem = re.sub(r"[^A-Za-z0-9._-]", "_", Path(item.name).stem)[:90]
    return {
        "handoff_name": f"COLLECT_INVALID_HANDOFF_{safe_stem}.md",
        "handoff": md[:16000],
        "diagnosis": str(diag["message"])[:1600],
        "reason_code": str(diag["reason_code"])[:100],
    }


def _collect_failure_diagnosis(
    rc: int, result: dict[str, object] | None, postcondition_error: str = ""
) -> dict[str, str]:
    """Preserve the actual COLLECT runner/postcondition error; do not guess."""
    report = result if isinstance(result, dict) else {}
    status = str(report.get("status") or "").upper()
    reported = _safe_display(str(report.get("failure_reason") or "")).strip()[:2048]
    postcondition = _safe_display(postcondition_error).strip()[:2048]
    if postcondition:
        kind = "collect_result_postcondition_failed"
        message = postcondition
        hint = (
            "Kiểm tra request đã được chuyển vào patchs/patched và không còn "
            "bản cùng nội dung trong patchs/. Không báo PASS trước khi "
            "archive/result xác minh thành công."
        )
    elif reported:
        kind = "collect_incomplete" if status == "INCOMPLETE" else "collect_runner_failed"
        message = reported
        hint = (
            "Đọc failure_reason và output_tail trong COLLECT result, sửa chính xác "
            "action, đường dẫn hoặc giới hạn được báo; kiểm tra project identity "
            "trước khi tạo lại request."
        )
    else:
        kind = "collect_result_missing" if not report else "collect_runner_failed"
        message = (
            f"COLLECT rc={rc} nhưng runner không tạo result JSON hợp lệ"
            if not report else
            f"COLLECT rc={rc}, status={status or 'unknown'}; runner không cung cấp failure_reason"
        )
        hint = (
            "Kiểm tra log runner/COLLECT và file request; yêu cầu runner trả "
            "failure_reason/output_tail có chi tiết. Không suy diễn root cause "
            "chỉ từ exit code."
        )
    return {"kind": kind, "message": message, "repair_hint": hint}


def _has_patch_markers(data: bytes) -> bool:
    return any(marker in data for marker in PATCH_MARKERS)


def _zip_is_patch(path: Path):
    try:
        with zipfile.ZipFile(path) as zf:
            names = [n for n in zf.namelist() if not n.endswith("/")]
            # A canonical readonly collection result is evidence, never a
            # runnable PATCH. Fail closed even if collected content also leaves
            # a PATCH_TOOL_MANIFEST.json at archive root.
            if "COLLECTION_MANIFEST.json" in names:
                return False, "collection_result_archive"
            # v5+ standard package: manifest must be at package root. Requiring
            # the root prevents a HANDOFF that merely embeds a patch tree from
            # being mistaken for the patch itself.
            if "PATCH_TOOL_MANIFEST.json" in names:
                return True, "manifest"
            # Known distribution/support bundles are not runnable patches.
            # Resolve these signatures before scanning Python text for legacy
            # helper markers because support evidence may mention PATCH_NAME.
            nonrunnable_reason = _archive_nonrunnable_reason(names)
            if nonrunnable_reason:
                return False, nonrunnable_reason

            py_names = [n for n in names if n.lower().endswith(".py")]
            if any(PATCH_PY_RE.match(Path(n).name) for n in py_names):
                return True, "legacy_patch_script"
            # Original v4 fallback: patch-named archive with Python payload.
            if path.name.lower().startswith("patch_") and py_names:
                return True, "legacy_patch_archive"
            # Legacy helper-marker scripts, bounded so queue discovery cannot
            # turn into an unbounded archive scan.
            total = 0
            scanned = 0
            for name in py_names:
                if scanned >= MAX_PATCH_MARKER_FILES or total >= MAX_PATCH_MARKER_BYTES:
                    break
                try:
                    info = zf.getinfo(name)
                    if info.file_size > MAX_PATCH_MARKER_BYTES:
                        continue
                    room = MAX_PATCH_MARKER_BYTES - total
                    data = zf.read(name)[:room]
                except Exception:
                    continue
                total += len(data)
                scanned += 1
                if _has_patch_markers(data):
                    return True, "legacy_helper_marker"
            return False, "no_patch_signature"
    except Exception as exc:
        return False, f"invalid_zip:{type(exc).__name__}"


def _tar_is_patch(path: Path):
    try:
        with tarfile.open(path, "r:*") as tf:
            members = [m for m in tf.getmembers() if m.isfile()]
            names = [m.name for m in members]
            if "PATCH_TOOL_MANIFEST.json" in names:
                return True, "manifest"
            nonrunnable_reason = _archive_nonrunnable_reason(names)
            if nonrunnable_reason:
                return False, nonrunnable_reason
            py_members = [m for m in members if m.name.lower().endswith(".py")]
            if any(PATCH_PY_RE.match(Path(m.name).name) for m in py_members):
                return True, "legacy_patch_script"
            if path.name.lower().startswith("patch_") and py_members:
                return True, "legacy_patch_archive"
            total = 0
            scanned = 0
            for member in py_members:
                if scanned >= MAX_PATCH_MARKER_FILES or total >= MAX_PATCH_MARKER_BYTES:
                    break
                if member.size > MAX_PATCH_MARKER_BYTES:
                    continue
                try:
                    fh = tf.extractfile(member)
                    if fh is None:
                        continue
                    room = MAX_PATCH_MARKER_BYTES - total
                    data = fh.read(room)
                except Exception:
                    continue
                total += len(data)
                scanned += 1
                if _has_patch_markers(data):
                    return True, "legacy_helper_marker"
            return False, "no_patch_signature"
    except Exception as exc:
        return False, f"invalid_tar:{type(exc).__name__}"


def inspect_patch_candidate(path: Path):
    low = path.name.lower()
    if low.endswith(".zip"):
        return _zip_is_patch(path)
    if low.endswith((".tar.gz", ".tgz")):
        return _tar_is_patch(path)
    if low.endswith(".py"):
        if PATCH_PY_RE.match(path.name):
            return True, "legacy_patch_script"
        try:
            if path.stat().st_size > MAX_PATCH_MARKER_BYTES:
                return False, "standalone_python_too_large"
            data = path.read_bytes()
        except Exception as exc:
            return False, f"unreadable_python:{type(exc).__name__}"
        return (_has_patch_markers(data), "legacy_helper_marker" if _has_patch_markers(data) else "no_patch_signature")
    return False, "unsupported_extension"


def _sha256_file(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as fh:
        for chunk in iter(lambda: fh.read(1024 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest()


def _remove_session_duplicate_safely(queue_dir: Path, duplicate_name: str, canonical_name: str, expected_sha: str) -> tuple[bool, str | None]:
    duplicate = queue_dir / duplicate_name
    canonical = queue_dir / canonical_name
    guard = queue_dir / f".ptv-duplicate-guard-{os.getpid()}-{time.time_ns()}-{duplicate_name}"
    try:
        os.replace(duplicate, guard)
    except FileNotFoundError:
        return False, "duplicate queue file disappeared before removal"
    except OSError as exc:
        return False, f"could not isolate duplicate queue file ({type(exc).__name__})"
    try:
        if guard.is_symlink() or not guard.is_file() or _sha256_file(guard) != expected_sha:
            raise RuntimeError("duplicate queue file changed after hashing")
        if canonical.is_symlink() or not canonical.is_file() or _sha256_file(canonical) != expected_sha:
            raise RuntimeError("canonical queue file changed before duplicate removal")
        guard.unlink()
        return True, None
    except Exception as exc:
        # Never delete a file whose identity/content changed while duplicate
        # filtering was in progress. Restore it to the queue when possible.
        try:
            if not duplicate.exists() and not duplicate.is_symlink():
                os.replace(guard, duplicate)
                return False, str(exc)
        except OSError:
            pass
        try:
            preserved = queue_dir / f"PTV_UNEXPECTED_DUPLICATE_REPLACEMENT_{time.time_ns()}_{duplicate_name}"
            os.replace(guard, preserved)
            return False, f"{exc}; preserved as patchs/{preserved.name}"
        except OSError as preserve_exc:
            return False, f"{exc}; additionally could not restore isolated file ({type(preserve_exc).__name__})"
    finally:
        if guard.exists() or guard.is_symlink():
            try:
                if not duplicate.exists() and not duplicate.is_symlink():
                    os.replace(guard, duplicate)
            except OSError:
                pass


def _split_session_duplicate_patches(root: Path, items: list[QueueItem], *, history_replay_sha: dict[str, str] | None = None):
    """Collapse byte-identical PATCH files already present in the same queue.

    Fast path: stat/group by file size first, then SHA-256 only groups that can
    possibly contain a duplicate. The first PATCH in natural queue order is the
    canonical file. Later byte-identical files are removed from ``patchs/``
    immediately, as explicitly requested. COLLECT requests are never deduped.
    """
    queue_dir = root / "patchs"
    runnable: list[QueueItem] = []
    duplicates: list[SessionDuplicate] = []
    warnings: list[str] = []

    size_by_name: dict[str, int | None] = {}
    size_counts: dict[int, int] = {}
    for item in items:
        if item.kind != "PATCH":
            continue
        path = queue_dir / item.name
        try:
            if path.is_symlink() or not path.is_file():
                size_by_name[item.name] = None
                continue
            size = path.stat().st_size
            size_by_name[item.name] = size
            size_counts[size] = size_counts.get(size, 0) + 1
        except OSError as exc:
            size_by_name[item.name] = None
            warnings.append(
                f"session duplicate stat skipped for patchs/{item.name} ({type(exc).__name__})"
            )

    canonical_by_hash: dict[tuple[int, str], QueueItem] = {}
    for item in items:
        if item.kind != "PATCH":
            runnable.append(item)
            continue
        size = size_by_name.get(item.name)
        if size is None or size_counts.get(size, 0) < 2:
            runnable.append(item)
            continue
        path = queue_dir / item.name
        try:
            digest = _sha256_file(path)
        except OSError as exc:
            warnings.append(
                f"session duplicate hash skipped for patchs/{item.name} ({type(exc).__name__})"
            )
            runnable.append(item)
            continue
        key = (size, digest)
        canonical = canonical_by_hash.get(key)
        if canonical is None:
            canonical_by_hash[key] = item
            runnable.append(item)
            continue

        item_is_replay = (history_replay_sha or {}).get(item.name, "").lower() == digest.lower()
        canonical_is_replay = (history_replay_sha or {}).get(canonical.name, "").lower() == digest.lower()
        if item_is_replay and not canonical_is_replay:
            # Preserve the exact rollback replay identity even when an ordinary
            # renamed duplicate sorts before it. Remove the ordinary duplicate
            # and promote the protected replay to canonical for this session.
            removed, remove_warning = _remove_session_duplicate_safely(
                queue_dir, canonical.name, item.name, digest
            )
            if remove_warning:
                warnings.append(
                    f"duplicate PATCH removal aborted safely for patchs/{canonical.name}: {remove_warning}"
                )
            canonical_by_hash[key] = item
            runnable = [x for x in runnable if x.name != canonical.name]
            runnable.append(item)
            if removed:
                duplicates.append(SessionDuplicate(canonical, item.name, digest, True))
            else:
                # Keep both runnable when safe removal of the ordinary duplicate
                # cannot be proven; never sacrifice the protected replay.
                runnable.append(canonical)
            continue

        removed, remove_warning = _remove_session_duplicate_safely(
            queue_dir, item.name, canonical.name, digest
        )
        if remove_warning:
            warnings.append(
                f"duplicate PATCH removal aborted safely for patchs/{item.name}: {remove_warning}"
            )
        if removed:
            duplicates.append(SessionDuplicate(item, canonical.name, digest, True))
        else:
            # If safe removal could not be proven, leave the item runnable; do
            # not silently suppress a possibly changed package.
            runnable.append(item)

    return runnable, duplicates, warnings


def _print_session_duplicate_removals(duplicates: list[SessionDuplicate], *, stream=None) -> None:
    if not duplicates:
        return
    out = stream or sys.stdout
    print("DUPLICATE PATCHES COLLAPSED IN THIS SESSION:", file=out)
    for index, duplicate in enumerate(duplicates, 1):
        status = "REMOVED:DUPLICATE_SESSION" if duplicate.removed else "SKIPPED:DUPLICATE_SESSION"
        print(f"{index}. [{status}] {_safe_display(duplicate.item.name)}", file=out)
        print(f"   Same content as: patchs/{_safe_display(duplicate.canonical_name)}", file=out)


def _split_local_duplicate_patches(root: Path, items: list[QueueItem], *, history_replay_sha: dict[str, str] | None = None):
    """Split runnable items from PATCHes already present in local PASS history.

    Duplicate history is deliberately local-only: direct regular files under
    ``<project>/patchs/patched``.  No project key, network state, shared cache,
    Git history, or machine-external database participates.  Exact content
    SHA-256 is the authority, so a renamed copy is still a duplicate while a
    same-named package with different bytes remains runnable.

    Exact local-history duplicates are excluded from execution.  The caller
    immediately moves each confirmed duplicate into ``patchs/ignore`` so the
    same skipped input is reported once and cannot be offered again on the
    next zero-argument run.
    """
    # The legacy duplicate skip moves inputs into ignore/ and can emit a
    # synthetic PASS-like result. Private exact workers must instead use
    # the runner's locked digest exclusion/claim and retain the input.
    if exact_agent_runtime_queue(root) is not None:
        return list(items), [], []
    queue_dir = root / "patchs"
    history_dir = queue_dir / "patched"

    # LOCAL means physically inside this resolved project tree.  Never follow
    # a symlinked patchs/ or patchs/patched/ into another project/shared cache:
    # doing so would make a patch executed elsewhere suppress this project.
    try:
        if queue_dir.is_symlink():
            return list(items), [], [
                "local duplicate check disabled: patchs/ is a symlink"
            ]
        if not queue_dir.is_dir():
            return list(items), [], []
        if history_dir.is_symlink():
            return list(items), [], [
                "local duplicate check disabled: patchs/patched/ is a symlink"
            ]
        if not history_dir.is_dir():
            return list(items), [], []
        resolved_root = root.resolve(strict=True)
        resolved_queue = queue_dir.resolve(strict=True)
        resolved_history = history_dir.resolve(strict=True)
        if resolved_queue.parent != resolved_root or resolved_history.parent != resolved_queue:
            return list(items), [], [
                "local duplicate check disabled: history escapes project-local patchs/"
            ]
    except OSError as exc:
        return list(items), [], [
            f"local duplicate history unavailable: patchs/patched ({type(exc).__name__})"
        ]

    by_size: dict[int, list[Path]] = {}
    warnings: list[str] = []
    try:
        history_entries = list(history_dir.iterdir())
    except OSError as exc:
        return list(items), [], [
            f"local duplicate history unavailable: patchs/patched ({type(exc).__name__})"
        ]

    for path in history_entries:
        try:
            if path.is_symlink() or not path.is_file():
                continue
            size = path.stat().st_size
        except OSError:
            continue
        by_size.setdefault(size, []).append(path)
    for paths in by_size.values():
        paths.sort(key=lambda x: natural_name_key(x.name))

    history_hash_cache: dict[Path, str | None] = {}
    runnable: list[QueueItem] = []
    duplicates: list[LocalDuplicate] = []

    for item in items:
        if item.kind != "PATCH":
            runnable.append(item)
            continue
        queued = native_queue_package(root, item.name)
        try:
            if queued.is_symlink() or not queued.is_file():
                runnable.append(item)
                continue
            size = queued.stat().st_size
        except OSError as exc:
            warnings.append(
                f"local duplicate check skipped for patchs/{item.name} ({type(exc).__name__})"
            )
            runnable.append(item)
            continue

        candidates = list(by_size.get(size, ()))
        if not candidates:
            runnable.append(item)
            continue
        # Prefer a same-name historical file in diagnostics, then natural name.
        candidates.sort(key=lambda x: (x.name != item.name, natural_name_key(x.name)))
        try:
            queued_hash = _sha256_file(queued)
        except OSError as exc:
            warnings.append(
                f"local duplicate check skipped for patchs/{item.name} ({type(exc).__name__})"
            )
            runnable.append(item)
            continue

        match: Path | None = None
        for historical in candidates:
            if historical not in history_hash_cache:
                try:
                    history_hash_cache[historical] = _sha256_file(historical)
                except OSError:
                    history_hash_cache[historical] = None
            if history_hash_cache[historical] == queued_hash:
                match = historical
                break
        if match is None:
            runnable.append(item)
            continue
        # A successful PATCH that was subsequently rolled back by an atomic
        # batch is intentionally requeued for replay. Its exact bytes also
        # exist in patchs/patched/, so ordinary duplicate suppression would
        # otherwise delete the recovery package before SMART RESUME can use it.
        # Bypass history only for the exact queue filename+SHA recorded by the
        # previous rollback report; all ordinary duplicates remain suppressed.
        replay_sha = (history_replay_sha or {}).get(item.name)
        if replay_sha is not None and queued_hash.lower() == replay_sha.lower():
            runnable.append(item)
            continue
        duplicates.append(LocalDuplicate(item, match.name, queued_hash))

    return runnable, duplicates, warnings



def _restore_ignore_guard(queue_dir: Path, source: Path, guard: Path) -> str | None:
    if not guard.exists() and not guard.is_symlink():
        return None
    try:
        if not source.exists() and not source.is_symlink():
            os.replace(guard, source)
            return None
        preserved = queue_dir / f"PTV_UNEXPECTED_IGNORE_REPLACEMENT_{time.time_ns()}_{source.name}"
        os.replace(guard, preserved)
        return f"original duplicate preserved as patchs/{preserved.name} because patchs/{source.name} changed concurrently"
    except OSError as exc:
        return f"could not restore isolated duplicate patchs/{source.name} ({type(exc).__name__})"


def _reserve_ignore_target(ignore_dir: Path, original_name: str, digest: str) -> tuple[Path, bool]:
    """Return a collision-safe ignore target and whether identical content already exists."""
    date_prefix = datetime.now().strftime("%Y-%m-%d")
    for index in range(1, 10000):
        prefix = date_prefix if index == 1 else f"{date_prefix}-{index}"
        target = ignore_dir / f"{prefix}-{original_name}"
        try:
            if target.is_symlink():
                continue
            if target.is_file():
                try:
                    if _sha256_file(target) == digest:
                        return target, True
                except OSError:
                    pass
                continue
            fd = os.open(target, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600)
            os.close(fd)
            return target, False
        except FileExistsError:
            continue
    raise RuntimeError("could not reserve a unique patchs/ignore filename")


def _move_local_duplicates_to_ignore(root: Path, duplicates: list[LocalDuplicate]):
    """Atomically retire confirmed local-history duplicates from the runnable queue."""
    if not duplicates:
        return [], []
    private = exact_agent_runtime_queue(root)
    if private is not None and any(d.item.name != _agent_exact_queue_name() for d in duplicates):
        raise QueueSafetyError("private runtime cannot retire a foreign queue item")
    queue_dir = private if private is not None else root / "patchs"
    ignore_dir = queue_dir / "ignore"
    warnings: list[str] = []
    moved: list[LocalDuplicate] = []
    try:
        if queue_dir.is_symlink() or not queue_dir.is_dir():
            raise RuntimeError("patchs/ is not a real directory")
        if ignore_dir.exists() or ignore_dir.is_symlink():
            if ignore_dir.is_symlink() or not ignore_dir.is_dir():
                raise RuntimeError("patchs/ignore is a symlink/non-directory")
        else:
            ignore_dir.mkdir(parents=False, exist_ok=False)
        resolved_root = root.resolve(strict=True)
        resolved_queue = queue_dir.resolve(strict=True)
        resolved_ignore = ignore_dir.resolve(strict=True)
        if (private is None and resolved_queue.parent != resolved_root) or resolved_ignore.parent != resolved_queue:
            raise RuntimeError("patchs/ignore escapes project-local patchs/")
    except (OSError, RuntimeError) as exc:
        return list(duplicates), [f"could not initialize patchs/ignore: {exc}"]

    for duplicate in duplicates:
        source = queue_dir / duplicate.item.name
        guard = queue_dir / f".ptv-ignore-guard-{os.getpid()}-{time.time_ns()}-{duplicate.item.name}"
        target: Path | None = None
        identical_existing = False
        try:
            if source.is_symlink() or not source.is_file():
                raise RuntimeError("queue duplicate disappeared or became unsafe before ignore move")
            os.replace(source, guard)
            if guard.is_symlink() or not guard.is_file():
                raise RuntimeError("isolated duplicate is not a regular file")
            if _sha256_file(guard) != duplicate.sha256:
                raise RuntimeError("queue duplicate changed after duplicate detection")
            target, identical_existing = _reserve_ignore_target(ignore_dir, duplicate.item.name, duplicate.sha256)
            if identical_existing:
                guard.unlink()
            else:
                # target is our exclusive zero-byte reservation; replacing it cannot overwrite user content.
                os.replace(guard, target)
            moved.append(LocalDuplicate(duplicate.item, duplicate.history_name, duplicate.sha256, target.name))
        except Exception as exc:
            if target is not None and not identical_existing:
                try:
                    if target.is_file() and target.stat().st_size == 0:
                        target.unlink()
                except OSError:
                    pass
            restore_warning = _restore_ignore_guard(queue_dir, source, guard)
            detail = f"could not move skipped duplicate patchs/{duplicate.item.name} into patchs/ignore ({type(exc).__name__}: {exc})"
            if restore_warning:
                detail += f"; {restore_warning}"
            warnings.append(detail)
            moved.append(duplicate)
    return moved, warnings


def _print_local_duplicate_skips(duplicates: list[LocalDuplicate], *, stream=None) -> None:
    if not duplicates:
        return
    out = stream or sys.stdout
    print("PATCHES SKIPPED / NOT EXECUTED:", file=out)
    for index, duplicate in enumerate(duplicates, 1):
        print(
            f"{index}. [SKIPPED:DUPLICATE_LOCAL] {_safe_display(duplicate.item.name)}",
            file=out,
        )
        print(
            f"   Local match: patchs/patched/{_safe_display(duplicate.history_name)}",
            file=out,
        )
        if duplicate.ignored_name:
            print(
                f"   Moved to ignore: patchs/ignore/{_safe_display(duplicate.ignored_name)}",
                file=out,
            )
        else:
            print("   Ignore move: FAILED — file remains in patchs/", file=out)


# TASKDECK_AGENT_PRIVATE_QUEUE_V1: reserved namespace, not a manual queue.
_AGENT_PRIVATE_QUEUE_PREFIX = "PATCH_CLEAR_TEXT_TASKDECK_PRIVATE_AGENT_"


def _agent_private_queue_name(name: object) -> bool:
    if not isinstance(name, str):
        return False
    # Batch rollback can prepend one or more RETRY-date[-index]- wrappers.
    # Those aliases retain the original private queue identity.
    name = re.sub(r"^(?:RETRY-[0-9]{4}-[0-9]{2}-[0-9]{2}-(?:[0-9]+-)?)+", "", name.upper())
    return name.startswith(_AGENT_PRIVATE_QUEUE_PREFIX)


def _private_recovery_row(row: dict[str, object]) -> bool:
    return any(_agent_private_queue_name(row.get(key)) for key in ("name", "requeued_as", "_recovery_queue_name"))


def _agent_private_report(report: dict[str, object]) -> bool:
    return report.get("private_agent_queue") is True or any(
        _agent_private_queue_name(name) for key in ("selected", "not_executed", "previous_resume_items")
        for name in (report.get(key) or [])
    ) or any(isinstance(row, dict) and _private_recovery_row(row)
             for row in (report.get("results") or []))


def _manual_previous(report: dict[str, object] | None) -> dict[str, object] | None:
    if isinstance(report, dict) and _agent_private_report(report):
        return None
    if isinstance(report, dict) and _agent_private_queue_name(report.get("previous_failed_item")):
        return {**report, "previous_failed_item": None}
    return report


def _manual_failed_recovery_rows(root: Path, previous: dict[str, object] | None) -> list[dict[str, object]]:
    # Same filtered row order for prompt rendering AND command execution.
    return [row for row in _merged_failed_recovery_rows(root, _manual_previous(previous))
            if not _private_recovery_row(row)]


# TASKDECK_AGENT_EXACT_QUEUE_V1: server-owned exact approved package only.
def _agent_exact_queue_name() -> str:
    name = os.environ.get("TASKDECK_PATCH_AGENT_EXACT_NAME", "")
    digest = os.environ.get("TASKDECK_PATCH_AGENT_EXACT_SHA256", "")
    if not name and not digest:
        return ""
    if (not name or Path(name).name != name or name in {".", ".."}
            or any(ch in name for ch in ("\\", "\x00", "\r", "\n"))
            or not name.lower().endswith(".zip")
            or re.fullmatch(r"[0-9a-f]{64}", digest) is None):
        raise QueueSafetyError("invalid exact Agent queue binding")
    return name


def discover_queue(root: Path):
    exact_name = _agent_exact_queue_name()
    private = exact_agent_runtime_queue(root)
    directory = private if private is not None else root / "patchs"
    if directory.exists() or directory.is_symlink():
        if directory.is_symlink() or not directory.is_dir():
            raise QueueSafetyError("project patchs/ must be a real directory, not a symlink/non-directory")
    else:
        directory.mkdir(parents=True, exist_ok=False)
    try:
        if private is None and directory.resolve(strict=True).parent != root.resolve(strict=True):
            raise QueueSafetyError("project patchs/ escapes project root")
    except OSError as exc:
        raise QueueSafetyError("project patchs/ cannot be resolved safely") from exc
    items: list[QueueItem] = []
    warnings: list[str] = []

    candidates = (directory / exact_name,) if exact_name else directory.iterdir()
    for path in candidates:
        if _agent_private_queue_name(path.name) and path.name != exact_name:
            continue  # do not even emit a skipped warning for a private item
        try:
            if path.is_symlink():
                warnings.append(f"SKIPPED symlink queue entry: patchs/{path.name}")
                continue
            if not path.is_file():
                continue
            if path.name.startswith("CODE_COLLECTION_REQUEST_patch_recovery_") and path.suffix.lower() == ".zip":
                if exact_name or os.environ.get("TASKDECK_PATCH_PRESERVE_QUEUE_INPUTS", "").strip() == "1":
                    continue
                try:
                    path.unlink()
                    warnings.append(f"REMOVED stale auto recovery COLLECT: patchs/{path.name}")
                except OSError as exc:
                    warnings.append(f"COULD NOT REMOVE stale auto recovery COLLECT: patchs/{path.name}: {type(exc).__name__}")
                continue
        except OSError as exc:
            warnings.append(f"SKIPPED unreadable entry: patchs/{path.name} ({type(exc).__name__})")
            continue

        low = path.name.lower()
        if path.suffix.lower() == ".json" and COLLECT_JSON_RE.match(path.name):
            # Preserve the original machine-readable warning pattern for the
            # native skipped-item delete action; emit a second human-readable
            # explanation without changing the structured candidate name.
            warnings.append(f"RAW JSON REJECTED: patchs/{path.name}")
            warnings.append(
                f"COLLECT REQUEST FIX: patchs/{path.name} must be inside a ZIP "
                "with exactly one CODE_COLLECTION_REQUEST*.json; ensure "
                "project.key/project.id match the active workspace"
            )
            continue

        # Canonical result archives produced by readonly COLLECT are evidence,
        # not executable queue input. This fail-closed marker wins even in an
        # ambiguous ZIP that also carries a root PATCH manifest.
        if path.suffix.lower() == ".zip" and _zip_has_root_collection_manifest(path):
            warnings.append(
                f"SKIPPED non-patch candidate: patchs/{path.name} (collection_result_archive)"
            )
            continue

        # A root PATCH manifest is the strongest PATCH request signature after
        # excluding canonical collection results. A PATCH may legitimately
        # carry a collection REQUEST JSON as a nested resource; do not route
        # that request resource into readonly COLLECT.
        if path.suffix.lower() == ".zip" and _zip_has_root_patch_manifest(path):
            items.append(QueueItem(path.name, "PATCH", "manifest"))
            continue

        if path.suffix.lower() == ".zip":
            nonrunnable, reason = _zip_known_nonrunnable(path)
            if nonrunnable:
                warnings.append(
                    f"SKIPPED non-patch candidate: patchs/{path.name} ({reason})"
                )
                continue

        ok, detail = inspect_collect_zip(path)
        if ok:
            items.append(QueueItem(path.name, "COLLECT", detail))
            continue

        collect_invalid = (
            path.suffix.lower() == ".zip"
            and (
                low.startswith("code_collection_request")
                or detail == "invalid_request"
                or detail.startswith("invalid_request_json:")
                or detail.startswith("request_too_large=")
                or detail.startswith("schema_error:")
                or (
                    detail.startswith("request_json_count=")
                    and detail != "request_json_count=0"
                )
            )
        )
        if collect_invalid:
            items.append(QueueItem(path.name, "COLLECT INVALID", detail))
            continue

        supported = low.endswith((".zip", ".py", ".tar.gz", ".tgz"))
        if not supported:
            continue
        is_patch, patch_detail = inspect_patch_candidate(path)
        if is_patch:
            items.append(QueueItem(path.name, "PATCH", patch_detail))
        else:
            warnings.append(
                f"SKIPPED non-patch candidate: patchs/{path.name} ({patch_detail})"
            )

    items.sort(key=lambda x: natural_name_key(x.name))
    return items, warnings


def _protocol_skipped_candidates(root: Path, warnings: list[str]) -> list[dict[str, str]]:
    """Project deletable skipped queue entries without turning warnings into arbitrary paths."""
    patterns = (
        (re.compile(r"^SKIPPED non-patch candidate: patchs/(.+) \((.+)\)$"), "non_patch"),
        (re.compile(r"^SKIPPED symlink queue entry: patchs/(.+)$"), "symlink"),
        (re.compile(r"^SKIPPED unreadable entry: patchs/(.+) \((.+)\)$"), "unreadable"),
        (re.compile(r"^RAW JSON REJECTED: patchs/(.+)$"), "raw_json_rejected"),
    )
    rows: list[dict[str, str]] = []
    seen: set[str] = set()
    patch_root = root / "patchs"
    try:
        patch_root_real = patch_root.resolve(strict=True)
    except OSError:
        return rows
    for raw in warnings:
        warning = str(raw or "")
        name = ""
        reason = ""
        for pattern, default_reason in patterns:
            match = pattern.match(warning)
            if match is None:
                continue
            name = str(match.group(1) or "").strip()
            reason = str(match.group(2) or default_reason).strip() if match.lastindex and match.lastindex >= 2 else default_reason
            break
        if not name or name in seen or Path(name).name != name or "\x00" in name:
            continue
        candidate = patch_root / name
        try:
            if candidate.parent.resolve(strict=True) != patch_root_real:
                continue
            if not (candidate.is_symlink() or candidate.is_file()):
                continue
        except OSError:
            continue
        seen.add(name)
        rows.append({
            "name": name,
            "kind": "SKIPPED",
            "reason": _safe_display(reason)[:256],
            "warning": _safe_display(warning)[:1024],
        })
    rows.sort(key=lambda row: natural_name_key(row["name"]))
    return rows


def _delete_protocol_skipped_candidate(root: Path, name: str) -> tuple[bool, str]:
    """Delete only an entry that current Python queue discovery still advertises as skipped."""
    name = str(name or "").strip()
    if not name or Path(name).name != name or "\x00" in name:
        return False, "Skipped queue filename is invalid"
    _items, warnings = discover_queue(root)
    advertised = {row["name"] for row in _protocol_skipped_candidates(root, warnings)}
    if name not in advertised:
        return False, f"Skipped queue entry is no longer available: {name}"
    patch_root = root / "patchs"
    candidate = patch_root / name
    try:
        patch_root_real = patch_root.resolve(strict=True)
        if candidate.parent.resolve(strict=True) != patch_root_real:
            return False, "Skipped queue entry escapes patchs/"
        if not (candidate.is_symlink() or candidate.is_file()):
            return False, f"Skipped queue entry is not a deletable file: {name}"
        candidate.unlink()
    except OSError as exc:
        return False, f"Could not delete skipped queue entry {name}: {type(exc).__name__}: {exc}"
    return True, f"Deleted skipped queue entry {name}"


def _protocol_failure_summary(row: dict[str, object]) -> dict[str, object]:
    result = row.get("patch_result") if isinstance(row.get("patch_result"), dict) else None
    diagnosis = result.get("diagnosis") if isinstance(result, dict) and isinstance(result.get("diagnosis"), dict) else None
    if diagnosis is None and isinstance(row.get("diagnosis"), dict):
        diagnosis = row.get("diagnosis")
    status = str(row.get("status") or "UNKNOWN").strip().upper()
    if status == "PASS" and row.get("batch_rolled_back") is True:
        status = "ROLLED_BACK"
    raw_rc = row.get("rc")
    rc = raw_rc if isinstance(raw_rc, int) and not isinstance(raw_rc, bool) else None
    kind = str(diagnosis.get("kind") or "unknown") if isinstance(diagnosis, dict) else "unknown"
    message = str(diagnosis.get("message") or "") if isinstance(diagnosis, dict) else ""
    return {
        "status": _safe_display(status)[:64],
        "rc": rc,
        "diagnosis_kind": _safe_display(kind)[:128],
        "message": _safe_display(message)[:512],
    }


def protocol_queue_view(root: Path) -> dict[str, object]:
    """Stable native Queue/Failed projection owned entirely by Python policy."""
    items, warnings = discover_queue(root)
    previous = _load_previous_run(root)
    meaningful_previous = previous if _is_meaningful_run(previous) else None
    failed_rows = _failed_queue_rows_by_name(root, items, meaningful_previous)
    rows: list[dict[str, object]] = []
    counts: dict[str, int] = {}
    group_counts = {"new": 0, "failed": 0}
    search_cache: dict[str, object] = {}
    for item in items:
        group = "failed" if item.name in failed_rows else "new"
        row: dict[str, object] = {
            "name": str(item.name),
            "kind": str(item.kind),
            "detail": str(item.detail or ""),
            "group": group,
            "selectable": item.kind in {"PATCH", "COLLECT"},
            "search": _selector_search_projection(root, item, search_cache),
        }
        if item.kind == "COLLECT INVALID":
            row.update(_invalid_collect_handoff(root, item))
        if group == "failed":
            row["failure"] = _protocol_failure_summary(failed_rows[item.name])
        rows.append(row)
        counts[item.kind] = counts.get(item.kind, 0) + 1
        group_counts[group] += 1
    return {
        "status": ("runnable" if any(row["selectable"] for row in rows)
                   else "invalid" if rows else "empty"),
        "items": rows,
        "skipped": _protocol_skipped_candidates(root, warnings),
        "warnings": [str(value) for value in warnings],
        "counts": counts,
        "group_counts": group_counts,
        "total": len(rows),
    }


def _read_key_posix(fd):
    raw = os.read(fd, 1)
    if raw in {b"\r", b"\n"}:
        return "ENTER"
    if raw == b" ":
        return "SPACE"
    if raw == b"\x1b":
        seq = b""
        for _ in range(2):
            ready, _, _ = select.select([fd], [], [], 0.035)
            if ready:
                seq += os.read(fd, 1)
        return {b"[A": "UP", b"[B": "DOWN"}.get(seq, "ESC")
    return raw.decode(errors="ignore").lower()


# Backward-compatible internal alias retained for existing selector tests/helpers.
_read_key = _read_key_posix


def _read_key_windows():
    if msvcrt is None:
        return ""
    ch = msvcrt.getwch()
    if ch in {"\x00", "\xe0"}:
        code = msvcrt.getwch()
        return {"H": "UP", "P": "DOWN"}.get(code, "")
    if ch in {"\r", "\n"}:
        return "ENTER"
    if ch == " ":
        return "SPACE"
    if ch == "\x1b":
        return "ESC"
    if ch == "\x03":
        return "\x03"
    return ch.lower()


def _enable_windows_vt() -> bool:
    if os.name != "nt":
        return False
    try:
        import ctypes
        kernel32 = ctypes.windll.kernel32
        handle = kernel32.GetStdHandle(-11)  # STD_OUTPUT_HANDLE
        mode = ctypes.c_uint()
        if handle in (0, -1) or not kernel32.GetConsoleMode(handle, ctypes.byref(mode)):
            return False
        ENABLE_VIRTUAL_TERMINAL_PROCESSING = 0x0004
        if not kernel32.SetConsoleMode(handle, mode.value | ENABLE_VIRTUAL_TERMINAL_PROCESSING):
            return False
        return True
    except Exception:
        return False



def _enable_windows_vt_stream(stream) -> bool:
    if os.name != "nt":
        return True
    try:
        import ctypes
        handle_id = -12 if stream is sys.stderr else -11
        kernel32 = ctypes.windll.kernel32
        handle = kernel32.GetStdHandle(handle_id)
        mode = ctypes.c_uint()
        if handle in (0, -1) or not kernel32.GetConsoleMode(handle, ctypes.byref(mode)):
            return False
        return bool(kernel32.SetConsoleMode(handle, mode.value | 0x0004))
    except Exception:
        return False


def _result_color_enabled(stream) -> bool:
    if os.environ.get("NO_COLOR") is not None:
        return False
    if not bool(getattr(stream, "isatty", lambda: False)()):
        return False
    return _enable_windows_vt_stream(stream)


def _print_patch_result_banner(status: str, patch_name: str | None, *, rc: int | None = None, stream=None) -> None:
    if not patch_name:
        return
    out = stream or (sys.stderr if status == "FAIL" else sys.stdout)
    # Handoff/recovery paths may have been written to stdout while FAIL summary
    # uses stderr. Flush both streams so redirected combined logs preserve the
    # intended order: paths first, high-visibility final banner last.
    try:
        sys.stdout.flush()
        sys.stderr.flush()
    except Exception:
        pass
    safe_name = _safe_display(patch_name)
    if status == "FAIL":
        title = "!!! PATCH FAILED !!!"
        detail = f"PATCH: {safe_name}" + (f" | rc={rc}" if rc is not None else "")
        if _result_color_enabled(out):
            style, reset = "\x1b[1;93;41m", "\x1b[0m"  # bold yellow on red background
            print(f"{style}{title}{reset}", file=out)
            print(f"{style}{detail}{reset}", file=out)
        else:
            print(title, file=out)
            print(detail, file=out)
        return
    title = "=== PATCH COMPLETED ==="
    detail = f"PATCH: {safe_name}"
    if _result_color_enabled(out):
        style, reset = "\x1b[1;96m", "\x1b[0m"  # bold bright cyan
        print(f"{style}{title}{reset}", file=out)
        print(f"{style}{detail}{reset}", file=out)
    else:
        print(title, file=out)
        print(detail, file=out)


def _last_patch_name(*, status: str | None = None) -> str | None:
    for detail in reversed(_LAST_EXECUTION_DETAILS):
        if detail.get("kind") != "PATCH":
            continue
        if status is not None and detail.get("status") != status:
            continue
        name = detail.get("name")
        if isinstance(name, str) and name:
            return name
    return None


def _last_problem_patch_name() -> str | None:
    for detail in reversed(_LAST_EXECUTION_DETAILS):
        if detail.get("kind") != "PATCH":
            continue
        if detail.get("status") not in {"FAIL", "PREFLIGHT_FAIL"}:
            continue
        name = detail.get("name")
        if isinstance(name, str) and name:
            return name
    return None


def _report_rows(report: dict[str, object]) -> list[dict[str, object]]:
    selected = [x for x in report.get("selected", []) if isinstance(x, str)] if isinstance(report.get("selected"), list) else []
    raw_results = report.get("results") if isinstance(report.get("results"), list) else []
    by_name: dict[str, dict[str, object]] = {}
    for raw in raw_results:
        if isinstance(raw, dict) and isinstance(raw.get("name"), str):
            by_name.setdefault(str(raw["name"]), raw)
    not_executed = set(x for x in report.get("not_executed", []) if isinstance(x, str)) if isinstance(report.get("not_executed"), list) else set()
    rows: list[dict[str, object]] = []
    for name in selected:
        detail = by_name.get(name)
        if detail is None:
            status = "NOT_EXECUTED" if name in not_executed else "UNKNOWN"
            rows.append({"name": name, "kind": "PATCH", "status": status, "rc": None})
        else:
            rows.append(dict(detail))
    # Preserve diagnostic visibility for any result recorded outside selected
    # (for example a late duplicate synthesized by a test or future policy).
    known = set(selected)
    for raw in raw_results:
        if isinstance(raw, dict) and isinstance(raw.get("name"), str) and raw["name"] not in known:
            rows.append(dict(raw)); known.add(str(raw["name"]))
    return rows


def _row_diagnosis(row: dict[str, object]) -> str:
    patch_result = row.get("patch_result")
    if isinstance(patch_result, dict):
        diagnosis = patch_result.get("diagnosis")
        if isinstance(diagnosis, dict):
            kind = diagnosis.get("kind")
            if isinstance(kind, str) and kind and kind != "none":
                return kind
    diagnosis = row.get("diagnosis")
    if isinstance(diagnosis, dict) and isinstance(diagnosis.get("kind"), str):
        return str(diagnosis["kind"])
    return ""


def _row_changed_count(row: dict[str, object]) -> int | None:
    patch_result = row.get("patch_result")
    if not isinstance(patch_result, dict):
        return None
    delta = patch_result.get("project_delta")
    if isinstance(delta, dict) and isinstance(delta.get("changed_paths"), list):
        return len(delta["changed_paths"])
    partial = patch_result.get("partial_modification")
    if isinstance(partial, dict) and isinstance(partial.get("changed_paths"), list):
        return len(partial["changed_paths"])
    return None


def _row_summary(row: dict[str, object]) -> str:
    status = str(row.get("status") or "UNKNOWN")
    if status == "PASS":
        changed = _row_changed_count(row)
        parts = ["completed"]
        if row.get("batch_rolled_back") is True:
            parts.append("BATCH-ROLLED-BACK")
        if changed is not None:
            parts.append(f"changed={changed}")
        elapsed = row.get("elapsed_seconds")
        if isinstance(elapsed, (int, float)):
            parts.append(f"{elapsed:.2f}s")
        return " | ".join(parts)
    if status == "FAIL":
        parts = []
        diagnosis = _row_diagnosis(row)
        if diagnosis:
            parts.append(diagnosis)
        detail = row.get("diagnosis") if isinstance(row.get("diagnosis"), dict) else {}
        if detail.get("message"):
            parts.append(_safe_display(str(detail["message"]))[:260])
        if detail.get("repair_hint"):
            parts.append("fix: " + _safe_display(str(detail["repair_hint"]))[:240])
        if row.get("rc") is not None:
            parts.append(f"rc={row['rc']}")
        if row.get("fail_handoff"):
            parts.append("handoff ready")
        elapsed = row.get("elapsed_seconds")
        if isinstance(elapsed, (int, float)):
            parts.append(f"{elapsed:.2f}s")
        return " | ".join(parts) or "failed"
    if status == "NOT_EXECUTED":
        diagnosis = row.get("diagnosis") if isinstance(row.get("diagnosis"), dict) else {}
        message = diagnosis.get("message") if isinstance(diagnosis, dict) else None
        return str(message or "not executed")
    if status == "BLOCKED":
        blocked = row.get("blocked_by") if isinstance(row.get("blocked_by"), list) else []
        diagnosis = row.get("diagnosis") if isinstance(row.get("diagnosis"), dict) else {}
        kind = str(diagnosis.get("kind") or "")
        label = "blocked by related target failure" if kind == "related_target_failed" else "blocked by dependency failure"
        return label + (f": {','.join(str(x) for x in blocked)}" if blocked else "")
    if status == "PREFLIGHT_FAIL":
        diagnosis = row.get("diagnosis") if isinstance(row.get("diagnosis"), dict) else {}
        return f"batch preflight failed: {diagnosis.get('kind','unknown')}"
    if status == "SKIPPED_DUPLICATE_LOCAL":
        return f"duplicate -> {row.get('ignore_path') or 'ignore'}"
    return status.lower()


def _batch_counts(rows: list[dict[str, object]]) -> dict[str, int]:
    counts = {"PASS": 0, "FAIL": 0, "BLOCKED": 0, "PREFLIGHT_FAIL": 0, "NOT_EXECUTED": 0, "SKIPPED": 0, "OTHER": 0}
    for row in rows:
        status = str(row.get("status") or "UNKNOWN")
        if status in {"PASS", "FAIL", "BLOCKED", "PREFLIGHT_FAIL", "NOT_EXECUTED"}:
            counts[status] += 1
        elif status.startswith("SKIPPED"):
            counts["SKIPPED"] += 1
        else:
            counts["OTHER"] += 1
    return counts


def _batch_summary_text(report: dict[str, object]) -> str:
    rows = _report_rows(report)
    counts = _batch_counts(rows)
    lines = [
        f"BATCH REPORT | run={report.get('run_id','unknown')} | status={report.get('status','UNKNOWN')}",
        (
            f"SELECTED={len(rows)} | PASS={counts['PASS']} | FAIL={counts['FAIL']} | "
            f"BLOCKED={counts['BLOCKED']} | PREFLIGHT_FAIL={counts['PREFLIGHT_FAIL']} | NOT_EXECUTED={counts['NOT_EXECUTED']} | SKIPPED={counts['SKIPPED']}"
        ),
        "",
    ]
    for i, row in enumerate(rows, 1):
        lines.append(f"{i:>3}. [{str(row.get('status') or 'UNKNOWN')}] {row.get('name','unknown')}")
        lines.append(f"     {_row_summary(row)}")
    return "\n".join(lines).rstrip() + "\n"


def _finalize_batch_artifacts(root: Path, report: dict[str, object]) -> None:
    run_id = str(report.get("run_id") or "run")
    run_dir = _batch_run_dir(root, run_id)
    try:
        run_dir.mkdir(parents=True, exist_ok=True)
        summary_path = run_dir / "SUMMARY.txt"
        aggregate_path = run_dir / "batch.log"
        summary_text = _batch_summary_text(report)
        summary_path.write_text(summary_text, encoding="utf-8")
        with aggregate_path.open("w", encoding="utf-8", errors="replace") as out:
            out.write(summary_text)
            for i, row in enumerate(_report_rows(report), 1):
                out.write("\n" + "=" * 78 + "\n")
                out.write(f"ITEM {i}: [{row.get('status','UNKNOWN')}] {row.get('name','unknown')}\n")
                out.write(f"SUMMARY: {_row_summary(row)}\n")
                out.write("=" * 78 + "\n")
                rel = row.get("log_path")
                log_path = _run_evidence_root(root) / str(rel) if isinstance(rel, str) else None
                if log_path is not None and log_path.is_file():
                    with log_path.open("r", encoding="utf-8", errors="replace") as src:
                        shutil.copyfileobj(src, out)
                else:
                    out.write("[no execution log: item was not executed or log capture was unavailable]\n")
        report["batch_report_dir"] = _artifact_reference(root, run_dir)
        report["batch_summary"] = _artifact_reference(root, summary_path)
        report["batch_log"] = _artifact_reference(root, aggregate_path)
    except Exception as exc:
        report.setdefault("report_warnings", []).append(f"batch report artifacts unavailable: {type(exc).__name__}: {exc}")


def _display_abs_path(root: Path, raw: object, *, base: str | None = None) -> tuple[str, bool] | None:
    """Return an absolute display path without requiring the artifact to exist."""
    if not isinstance(raw, str) or not raw.strip():
        return None
    try:
        value = Path(raw).expanduser()
        path = value if value.is_absolute() else (root / base / value if base else root / value)
        path = path.absolute()
        try:
            exists = path.is_file() and not path.is_symlink()
        except OSError:
            exists = False
        return str(path), exists
    except Exception:
        return None


_AI_UPLOAD_HISTORY_LABELS = frozenset({
    "COLLECT result",
    "COLLECT ZIP",
    "FAIL handoff",
    "FAIL handoff TXT",
    "COLLECT text",
    "Recovery COLLECT",
    "AI sync result",
    "AI sync TXT",
    "Manual result",
    "Manual result TXT",
})


def _print_history_artifact_line(
    label: str,
    path: str,
    exists: bool,
    *,
    stream=None,
    indent: str = "      ",
    label_width: int = 16,
) -> None:
    """Render report/history artifacts without changing plain-text semantics.

    Artifacts that normally need to be uploaded back to AI are highlighted with
    the same bright-yellow background used by the primary COLLECT/FAIL_HANDOFF
    upload block.  Missing required artifacts use the existing high-visibility
    yellow-on-red failure style.  NO_COLOR/non-TTY output remains plain and
    exact paths are never clipped.
    """
    out = stream or sys.stdout
    safe_path = _safe_display(path)
    suffix = "" if exists else " [missing]"
    prefix = f"{indent}{label:<{label_width}}: "
    if label in _AI_UPLOAD_HISTORY_LABELS and _result_color_enabled(out):
        reset = "\x1b[0m"
        if exists:
            label_style = "\x1b[1;30;103m"
            path_style = "\x1b[1;4;30;103m"
        else:
            label_style = "\x1b[1;93;41m"
            path_style = "\x1b[1;4;93;41m"
        print(f"{label_style}{prefix}{reset}{path_style}{safe_path}{suffix}{reset}", file=out)
        return
    print(f"{prefix}{safe_path}{suffix}", file=out)


def _report_status_style(status: str) -> tuple[str, str]:
    """Return a concise report/history status style; plain output is unchanged."""
    value = str(status or "UNKNOWN").upper()
    reset = "\x1b[0m"
    if value in {"FAIL", "FAILED", "PREFLIGHT_FAIL", "INTERRUPTED"}:
        return "\x1b[1;93;41m", reset
    if value in {"INCOMPLETE", "BLOCKED", "NOT_EXECUTED"}:
        return "\x1b[1;30;103m", reset
    if value == "PASS":
        return "\x1b[1;96m", reset
    if value.startswith("SKIPPED"):
        return "\x1b[35m", reset
    return "", reset


def _important_row_artifacts(root: Path, row: dict[str, object]) -> list[tuple[str, str, bool]]:
    found: list[tuple[str, str, bool]] = []
    seen: set[str] = set()
    def add(label: str, raw: object, *, base: str | None = None) -> None:
        item = _display_abs_path(root, raw, base=base)
        if item is None:
            return
        path, exists = item
        key = os.path.normcase(path)
        if key in seen:
            return
        seen.add(key)
        found.append((label, path, exists))

    collect = row.get("collect_result") if isinstance(row.get("collect_result"), dict) else None
    if collect is not None:
        add("COLLECT result", collect.get("result_zip"))
        add("COLLECT text", collect.get("result_text"))
        add("Request archive", collect.get("request_archive"))
    patch_result = row.get("patch_result") if isinstance(row.get("patch_result"), dict) else None
    manual = patch_result.get("manual_execution") if isinstance(patch_result, dict) and isinstance(patch_result.get("manual_execution"), dict) else None
    if manual is not None:
        add("Manual result", manual.get("result_zip"))
        add("Manual result TXT", manual.get("result_text"))
    add("FAIL handoff", row.get("fail_handoff"))
    add("FAIL handoff TXT", row.get("fail_handoff_text"))
    add("AI sync result", row.get("ai_sync_result"))
    add("AI sync TXT", row.get("ai_sync_result_text"))
    recovery = row.get("recovery_collect_request")
    if isinstance(recovery, str) and recovery:
        rp = Path(recovery)
        base = None if rp.is_absolute() or "/" in recovery.replace("\\", "/") else "patchs"
        add("Recovery COLLECT", recovery, base=base)
    requeued = row.get("requeued_as")
    if isinstance(requeued, str) and requeued:
        add("Replay PATCH", requeued, base="patchs")
    name = row.get("name")
    if row.get("status") == "PASS" and isinstance(name, str) and name:
        add("Archived package", name, base="patchs/patched")
    if str(row.get("status") or "") in {"FAIL", "PREFLIGHT_FAIL"}:
        add("Detail log", row.get("log_path"))
        add("Preflight log", row.get("preflight_log_path"))
    return found


def _print_important_artifacts(root: Path, rows: list[dict[str, object]], *, stream=None) -> None:
    out = stream or sys.stdout
    groups = []
    for index, row in enumerate(rows, 1):
        artifacts = _important_row_artifacts(root, row)
        if artifacts:
            groups.append((index, str(row.get("name") or "unknown"), artifacts))
    if not groups:
        return
    if _result_color_enabled(out):
        print("\x1b[1;93mImportant files:\x1b[0m", file=out)
    else:
        print("Important files:", file=out)
    for index, name, artifacts in groups:
        print(f"  {index:>2}. {_safe_display(name)}", file=out)
        for label, path, exists in artifacts:
            _print_history_artifact_line(label, path, exists, stream=out)


def _print_batch_overview(root: Path, report: dict[str, object], *, stream=None) -> None:
    out = stream or sys.stdout
    rows = _report_rows(report)
    counts = _batch_counts(rows)
    print("", file=out)
    batch_status = str(report.get("status") or "UNKNOWN")
    title = f"BATCH RESULT — {batch_status}"
    if _result_color_enabled(out):
        style, reset = _report_status_style(batch_status)
        print(f"{style}{title}{reset}" if style else title, file=out)
    else:
        print(title, file=out)
    print(
        f"Selected={len(rows)} | PASS={counts['PASS']} | FAIL={counts['FAIL']} | "
        f"BLOCKED={counts['BLOCKED']} | PREFLIGHT FAIL={counts['PREFLIGHT_FAIL']} | NOT EXECUTED={counts['NOT_EXECUTED']} | SKIPPED={counts['SKIPPED']}",
        file=out,
    )
    print(f"Policy: failure={report.get('failure_policy','continue_independent')} | transaction={report.get('transaction_policy','patch')}", file=out)
    tx = report.get("batch_transaction") if isinstance(report.get("batch_transaction"), dict) else None
    if tx:
        print(f"Batch transaction: {tx.get('status','UNKNOWN')}", file=out)
    for i, row in enumerate(rows, 1):
        status = str(row.get("status") or "UNKNOWN").upper()
        prefix = f"  {i:>2}. "
        status_text = f"[{status}]"
        name = _safe_display(str(row.get("name", "unknown")))
        if _result_color_enabled(out):
            style, reset = _report_status_style(status)
            rendered_status = f"{style}{status_text}{reset}" if style else status_text
            print(f"{prefix}{rendered_status} {name}", file=out)
        else:
            print(f"{prefix}{status_text} {name}", file=out)
        print(f"      {_safe_display(_row_summary(row))}", file=out)
    if report.get("batch_log"):
        absolute = _display_abs_path(root, report.get("batch_log"))
        print(f"Aggregate log: {_safe_display(absolute[0] if absolute else str(report['batch_log']))}", file=out)
    if report.get("batch_report_dir"):
        try:
            detail_dir = (root / str(report["batch_report_dir"]) / "items").absolute()
            print(f"Detail logs : {_safe_display(str(detail_dir))}{os.sep}", file=out)
        except Exception:
            print(f"Detail logs : {report['batch_report_dir']}/items/", file=out)
    _print_important_artifacts(root, rows, stream=out)
    launcher = r"tools\run_python_patches.bat report" if os.name == "nt" else "./tools/run_python_patches.sh report"
    print(f"Reopen report: {launcher}", file=out)


def _show_file_paged(path: Path, title: str) -> None:
    print("\n" + "=" * 78)
    print(_safe_display(title))
    print(_safe_display(str(path)))
    print("=" * 78)
    if not path.is_file():
        print("[log file is unavailable]")
        return
    interactive = bool(getattr(sys.stdin, "isatty", lambda: False)() and getattr(sys.stdout, "isatty", lambda: False)())
    if not interactive:
        with path.open("r", encoding="utf-8", errors="replace") as src:
            shutil.copyfileobj(src, sys.stdout)
        return
    try:
        page_lines = max(8, _selector_term_size()[1] - 6)
    except Exception:
        page_lines = 24
    with path.open("r", encoding="utf-8", errors="replace") as src:
        while True:
            chunk = list(islice(src, page_lines))
            if not chunk:
                break
            sys.stdout.writelines(chunk); sys.stdout.flush()
            probe = src.readline()
            if not probe:
                break
            # Put the probe back by rendering it as the first line of the next
            # page via a tiny in-memory prefix rather than requiring seek on a
            # text cookie with platform-dependent semantics.
            answer = input("-- Enter: tiếp | q: quay lại menu -- ").strip().lower()
            if answer in {"q", "quit"}:
                break
            sys.stdout.write(probe)


def _source_compare_path(root: Path, row: dict[str, object]) -> Path | None:
    info = row.get("source_compare") if isinstance(row.get("source_compare"), dict) else None
    rel = info.get("diff_path") if isinstance(info, dict) else None
    if isinstance(rel, str):
        path = root / rel
        if path.is_file(): return path
    return None


def _show_source_compare(root: Path, row: dict[str, object]) -> None:
    info = row.get("source_compare") if isinstance(row.get("source_compare"), dict) else None
    if not isinstance(info, dict):
        print("Source compare: unavailable (PATCH declared no targets or item did not execute).")
        return
    changed = info.get("changed_paths") if isinstance(info.get("changed_paths"), list) else []
    print(f"SOURCE BEFORE/AFTER — changed declared targets: {len(changed)}")
    for rel in changed:
        print(f"  ~ {_safe_display(str(rel))}")
    path = _source_compare_path(root, row)
    if path is not None:
        _show_file_paged(path, f"SOURCE DIFF — {row.get('name','unknown')}")


def _create_report_support_bundle(root: Path, report: dict[str, object], row_index: int) -> Path | None:
    if _agent_private_report(report):
        return None
    rows = _report_rows(report)
    if not (0 <= row_index < len(rows)):
        return None
    row = rows[row_index]
    run_id = _safe_slug(str(report.get("run_id") or "run"), 64)
    out_dir = _artifact_subdir(root, "support")
    final = out_dir / f"PTV_SUPPORT_{run_id}_{row_index+1:03d}_{_safe_slug(str(row.get('name') or 'item'),60)}.zip"
    temp = final.with_suffix(".zip.tmp")
    try:
        with zipfile.ZipFile(temp, "w", compression=zipfile.ZIP_DEFLATED) as zf:
            zf.writestr("REPORT_ITEM.json", json.dumps({"run": {k: report.get(k) for k in ("run_id","status","tool_version","failure_policy","transaction_policy","batch_transaction")}, "item": row}, ensure_ascii=False, indent=2) + "\n")
            summary = report.get("batch_summary")
            if isinstance(summary, str) and (root / summary).is_file(): zf.write(root / summary, "RUN_SUMMARY.txt")
            for key, arc in (("log_path","DETAIL.log"),("preflight_log_path","PREFLIGHT.log")):
                rel = row.get(key)
                if isinstance(rel, str) and (root / rel).is_file(): zf.write(root / rel, arc)
            diff = _source_compare_path(root, row)
            if diff is not None: zf.write(diff, "SOURCE.diff")
            handoff = row.get("fail_handoff")
            if isinstance(handoff, str) and (root / handoff).is_file(): zf.write(root / handoff, f"artifacts/{Path(handoff).name}")
            recovery = row.get("recovery_collect_request")
            if isinstance(recovery, str) and (root / "patchs" / recovery).is_file(): zf.write(root / "patchs" / recovery, f"artifacts/{Path(recovery).name}")
        os.replace(temp, final)
        with zipfile.ZipFile(final) as zf:
            if zf.testzip() is not None: raise RuntimeError("support bundle CRC failed")
        print(f"SUPPORT BUNDLE: {final}")
        return final
    except Exception as exc:
        print(f"[PTV v{VERSION} WARNING] support bundle failed: {type(exc).__name__}: {exc}", file=sys.stderr)
        try: temp.unlink()
        except OSError: pass
        return None


def _print_item_detail(root: Path, row: dict[str, object]) -> None:
    print("\nPATCH DETAIL")
    print(f"Name       : {_safe_display(str(row.get('name','unknown')))}")
    print(f"Status     : {row.get('status','UNKNOWN')}")
    if row.get("patch_id"): print(f"Patch ID   : {_safe_display(str(row.get('patch_id')))}")
    deps = row.get("depends_on") if isinstance(row.get("depends_on"), list) else []
    if deps: print(f"Depends on : {_safe_display(', '.join(str(x) for x in deps))}")
    if row.get("rc") is not None: print(f"Return code: {row.get('rc')}")
    if isinstance(row.get("elapsed_seconds"), (int, float)): print(f"Elapsed    : {float(row['elapsed_seconds']):.3f}s")
    diagnosis = _row_diagnosis(row)
    if diagnosis: print(f"Diagnosis  : {_safe_display(diagnosis)}")
    if row.get("batch_rolled_back") is True: print("Transaction: changes from this item were rolled back by batch policy")
    if row.get("requeued_as"): print(f"Replay pkg : patchs/{_safe_display(str(row['requeued_as']))}")
    archived_name = row.get("name")
    if row.get("status") == "PASS" and isinstance(archived_name, str):
        archived_path = root / "patchs" / "patched" / archived_name
        try:
            if archived_path.is_file() and not archived_path.is_symlink():
                print(f"Archived pkg: {_safe_display(str(archived_path.absolute()))}")
        except OSError:
            pass
    if row.get("fail_handoff"):
        shown = _display_abs_path(root, row.get("fail_handoff"))
        handoff_path = shown[0] if shown else str(row["fail_handoff"])
        _print_history_artifact_line("FAIL handoff", handoff_path, bool(shown and shown[1]), indent="", label_width=16)
    if row.get("fail_handoff_text"):
        shown = _display_abs_path(root, row.get("fail_handoff_text"))
        handoff_text_path = shown[0] if shown else str(row["fail_handoff_text"])
        _print_history_artifact_line("FAIL handoff TXT", handoff_text_path, bool(shown and shown[1]), indent="", label_width=16)
    if row.get("recovery_collect_request"):
        raw_recovery = str(row.get("recovery_collect_request"))
        base = None if Path(raw_recovery).is_absolute() or "/" in raw_recovery.replace("\\", "/") else "patchs"
        shown = _display_abs_path(root, raw_recovery, base=base)
        recovery_path = shown[0] if shown else raw_recovery
        _print_history_artifact_line("Recovery COLLECT", recovery_path, bool(shown and shown[1]), indent="", label_width=16)
    collect = row.get("collect_result") if isinstance(row.get("collect_result"), dict) else None
    if collect is not None:
        if collect.get("result_zip"):
            shown = _display_abs_path(root, collect.get("result_zip"))
            collect_path = shown[0] if shown else str(collect.get("result_zip"))
            _print_history_artifact_line("COLLECT ZIP", collect_path, bool(shown and shown[1]), indent="", label_width=12)
        if collect.get("result_text"):
            shown = _display_abs_path(root, collect.get("result_text"))
            collect_text_path = shown[0] if shown else str(collect.get("result_text"))
            _print_history_artifact_line("COLLECT text", collect_text_path, bool(shown and shown[1]), indent="", label_width=12)
        if collect.get("request_archive"):
            shown = _display_abs_path(root, collect.get("request_archive"))
            print(f"Request ZIP : {_safe_display(shown[0] if shown else str(collect.get('request_archive')))}")
        quality = collect.get("quality") if isinstance(collect.get("quality"), dict) else None
        if quality is not None:
            parts = []
            for key in ("files", "reports", "missing", "truncated_reports"):
                if key in quality:
                    parts.append(f"{key}={quality.get(key)}")
            if parts:
                print(f"COLLECT quality: {' | '.join(parts)}")
    info = row.get("source_compare") if isinstance(row.get("source_compare"), dict) else None
    if info is not None:
        changed = info.get("changed_paths") if isinstance(info.get("changed_paths"), list) else []
        print(f"Source diff : {len(changed)} declared target(s) changed")
        path = _source_compare_path(root, row)
        if path is not None: print(f"              {path.relative_to(root).as_posix()}")
    rel = row.get("log_path")
    if isinstance(rel, str): _show_file_paged(root / rel, f"DETAIL LOG — {row.get('name','unknown')}")
    else: print("Execution log: unavailable (item was not executed).")


def _print_row_subset(rows: list[dict[str, object]], title: str) -> None:
    print(f"\n{title}")
    if not rows:
        print("  [none]"); return
    for i, row in rows:
        print(f"  {i:>2}. [{row.get('status','UNKNOWN')}] {_safe_display(str(row.get('name','unknown')))}")
        print(f"      {_safe_display(_row_summary(row))}")


def _history_primary_name(report: dict[str, object]) -> str:
    names: list[str] = []
    selected = report.get("selected")
    if isinstance(selected, list):
        names.extend(str(x) for x in selected if isinstance(x, str) and x)
    if not names:
        for row in _report_rows(report):
            name = row.get("name")
            if isinstance(name, str) and name and name not in names:
                names.append(name)
    if not names:
        return "[không có PATCH/COLLECT]"
    if len(names) == 1:
        return names[0]
    return f"{names[0]} +{len(names)-1} mục"


def _list_history(root: Path) -> int:
    entries = _visible_history_entries(root); pins = _load_pinned_runs(root)
    if not entries:
        print("Chưa có lịch sử PATCH/COLLECT có công việc thực sự."); return 0
    print("PATCH TOOL RUN HISTORY — IDLE runs are hidden")
    for i, (_path, report) in enumerate(entries[:max(RUN_HISTORY_LIMIT, len(pins)+10)], 1):
        rid = str(report.get("run_id") or "unknown")
        mark = "PIN" if rid in pins else "   "
        print(f"{i:>2}. [{mark}] {_history_row_text(report, pinned=rid in pins)}")
        print(f"     run_id: {rid}")
    print("Manage: report --pin/--unpin/--delete/--export <run_id> | report --cleanup")
    return 0



def _history_default_index(entries: list[tuple[Path, dict[str, object]]]) -> int:
    """Prefer the newest meaningful PASS run, then any meaningful run.

    Zero-argument IDLE checks are intentionally not the default history row:
    the operator asked to review the last real PATCH/COLLECT result, not the
    empty probe that led them into history.
    """
    for index, (_path, report) in enumerate(entries):
        if str(report.get("status") or "").upper() == "PASS" and bool(report.get("selected")):
            return index
    for index, (_path, report) in enumerate(entries):
        if bool(report.get("selected")):
            return index
    return 0


def _history_display_time(raw: object) -> str:
    text = str(raw or "").strip()
    if not text:
        return "unknown-time"
    try:
        parsed = datetime.fromisoformat(text.replace("Z", "+00:00"))
        if parsed.tzinfo is None:
            parsed = parsed.replace(tzinfo=timezone.utc)
        return parsed.astimezone().strftime("%Y-%m-%d %H:%M:%S")
    except Exception:
        return text.replace("T", " ")[:19]


def _history_row_text(report: dict[str, object], *, pinned: bool = False) -> str:
    status = str(report.get("status") or "UNKNOWN").upper()
    when = _history_display_time(report.get("started_at"))
    name = _history_primary_name(report)
    pin = " | PIN" if pinned else ""
    # Operator-facing order: package name first, then LOCAL execution time, then state.
    return f"{_safe_display(name)} | {when} | {status}{pin}"



def _protocol_history_text(value: object, limit: int = 512) -> str:
    text = _safe_display(str(value or "")).strip()
    return text if len(text) <= limit else text[: max(0, limit - 1)] + "…"


def _verified_project_file_rel(root: Path, raw: object, *, base: str | None = None, artifacts_only: bool = False) -> str | None:
    """Validate a real regular file against canonical project root (macOS /var alias safe).

    Canonicalize the root and the candidate before computing containment, but
    reject links inside the project tree to prevent exposing redirected artifacts.
    """
    if not isinstance(raw, str) or not raw.strip():
        return None
    try:
        root_real = root.resolve(strict=True)
        value = Path(raw).expanduser()
        candidate = value if value.is_absolute() else (root_real / base / value if base else root_real / value)
        # resolve() is required: macOS maps /var to /private/var.
        candidate_real = candidate.resolve(strict=True)
        rel = candidate_real.relative_to(root_real)
        if not rel.parts or any(part in ("", ".", "..") for part in rel.parts):
            return None
        if artifacts_only and rel.parts[0] != "artifacts":
            return None
        cur = root_real
        for part in rel.parts:
            cur = cur / part
            if _path_is_link_or_reparse(cur):
                return None
        if not candidate_real.is_file():
            return None
        return rel.as_posix()
    except (OSError, ValueError, RuntimeError):
        return None


def _protocol_project_file_rel(root: Path, raw: object, *, base: str | None = None) -> str | None:
    """Return a verified project-relative regular file."""
    return _verified_project_file_rel(root, raw, base=base)


def _protocol_history_run_summary(report: dict[str, object], *, pinned: bool) -> dict[str, object]:
    rows = _report_rows(report)
    counts = _batch_counts(rows)
    tx = report.get("batch_transaction") if isinstance(report.get("batch_transaction"), dict) else {}
    elapsed = report.get("elapsed_seconds")
    safe_elapsed = (
        float(elapsed)
        if isinstance(elapsed, (int, float)) and not isinstance(elapsed, bool)
        and float(elapsed) >= 0 and float(elapsed) < 1e12
        else None
    )
    selected = report.get("selected") if isinstance(report.get("selected"), list) else []
    search_names: list[str] = []
    for value in selected:
        if isinstance(value, str) and value and value not in search_names:
            search_names.append(_protocol_history_text(value, 256))
        if len(search_names) >= 64:
            break
    if not search_names:
        for row in rows:
            value = row.get("name") if isinstance(row, dict) else None
            if isinstance(value, str) and value and value not in search_names:
                search_names.append(_protocol_history_text(value, 256))
            if len(search_names) >= 64:
                break
    return {
        "run_id": _protocol_history_text(report.get("run_id"), 128),
        "status": _protocol_history_text(str(report.get("status") or "UNKNOWN").upper(), 64),
        "started_at": _protocol_history_text(report.get("started_at"), 128),
        "ended_at": _protocol_history_text(report.get("ended_at"), 128),
        "display_time": _protocol_history_text(_history_display_time(report.get("started_at")), 32),
        "primary_name": _protocol_history_text(_history_primary_name(report), 256),
        "search_names": search_names,
        "pinned": bool(pinned),
        "selected_count": len([value for value in selected if isinstance(value, str) and value]),
        "item_count": len(rows),
        "counts": counts,
        "failure_policy": _protocol_history_text(report.get("failure_policy") or "continue_independent", 64),
        "transaction_policy": _protocol_history_text(report.get("transaction_policy") or "patch", 64),
        "batch_transaction_status": _protocol_history_text(tx.get("status"), 64),
        **({"elapsed_seconds": round(safe_elapsed, 3)} if safe_elapsed is not None else {}),
    }


def protocol_history_view(root: Path) -> dict[str, object]:
    """Stable bounded run-list projection; internal history JSON never leaves Python."""
    entries = _visible_history_entries(root)
    pins = _load_pinned_runs(root)
    limit = 100
    visible = entries[:limit]
    default_run_id = ""
    if entries:
        default_index = _history_default_index(entries)
        if 0 <= default_index < len(entries):
            default_run_id = str(entries[default_index][1].get("run_id") or "")
        if default_run_id and all(str(report.get("run_id") or "") != default_run_id for _path, report in visible):
            visible = list(visible)
            if len(visible) >= limit:
                visible[-1] = entries[default_index]
            else:
                visible.append(entries[default_index])
    runs = [
        _protocol_history_run_summary(report, pinned=str(report.get("run_id") or "") in pins)
        for _path, report in visible
    ]
    return {
        "status": "available" if runs else "empty",
        "runs": runs,
        "total": len(entries),
        "default_run_id": _protocol_history_text(default_run_id, 128),
        "truncated": len(entries) > len(runs),
    }


def _protocol_history_item_artifacts(root: Path, row: dict[str, object]) -> list[dict[str, object]]:
    out: list[dict[str, object]] = []
    seen: set[str] = set()
    for label, path, exists in _important_row_artifacts(root, row):
        if not exists:
            continue
        rel = _protocol_project_file_rel(root, path)
        if rel is None or rel in seen:
            continue
        seen.add(rel)
        out.append({
            "label": _protocol_history_text(label, 80),
            "path": rel,
            "upload_required": label in _AI_UPLOAD_HISTORY_LABELS,
        })
        if len(out) >= 32:
            break
    diff = _source_compare_path(root, row)
    if diff is not None:
        rel = _protocol_project_file_rel(root, str(diff))
        if rel is not None and rel not in seen and len(out) < 32:
            out.append({"label": "Source diff", "path": rel, "upload_required": False})
    return out



def _protocol_command_evidence(root: Path, patch_result: dict[str, object] | None) -> list[dict[str, object]]:
    """Expose only bounded, existing run-owned console logs for History."""
    entries = patch_result.get("commands") if isinstance(patch_result, dict) else None
    if not isinstance(entries, list):
        return []
    out: list[dict[str, object]] = []
    for item in entries[:64]:
        if not isinstance(item, dict):
            continue
        raw = item.get("log_path")
        rel = _protocol_project_file_rel(_run_evidence_root(root), raw)
        if not rel or not rel.startswith("artifacts/patch_tool/runs/"):
            continue
        if "/command_items/" not in rel or "/command_logs/" not in rel:
            continue
        status = str(item.get("status") or "")
        rc = item.get("rc")
        argv = item.get("argv") if isinstance(item.get("argv"), list) else []
        elapsed = item.get("elapsed_seconds")
        duration = (
            round(float(elapsed), 3)
            if isinstance(elapsed, (int, float)) and not isinstance(elapsed, bool)
            and 0 <= float(elapsed) < 2592000 else None
        )
        out.append({
            "index": len(out) + 1,
            "name": _protocol_history_text(item.get("name") or "Command", 256),
            "stage": _protocol_history_text(item.get("stage") or "", 64),
            "argv": [] if exact_agent_runtime_queue(root) is not None else [_protocol_history_text(x, 512) for x in argv[:24] if isinstance(x, str)],
            "status": _protocol_history_text(status, 64),
            "rc": rc if isinstance(rc, int) and not isinstance(rc, bool) else None,
            "log_path": rel,
            "timed_out": item.get("timed_out") is True,
            **({"started_at": _protocol_history_text(item.get("started_at"), 96)}
               if item.get("started_at") else {}),
            **({"elapsed_seconds": duration} if duration is not None else {}),
        })
    return out

def _protocol_history_item(root: Path, row: dict[str, object], index: int) -> dict[str, object]:
    raw_rc = row.get("rc")
    rc = raw_rc if isinstance(raw_rc, int) and not isinstance(raw_rc, bool) else None
    elapsed = row.get("elapsed_seconds")
    safe_elapsed = (
        float(elapsed)
        if isinstance(elapsed, (int, float)) and not isinstance(elapsed, bool)
        and float(elapsed) >= 0 and float(elapsed) < 1e12
        else None
    )
    blocked = row.get("blocked_by") if isinstance(row.get("blocked_by"), list) else []
    depends = row.get("depends_on") if isinstance(row.get("depends_on"), list) else []
    changed = _row_changed_count(row)
    return {
        "index": index,
        "name": _protocol_history_text(row.get("name") or "unknown", 512),
        "kind": _protocol_history_text(row.get("kind") or "PATCH", 64),
        "status": _protocol_history_text(str(row.get("status") or "UNKNOWN").upper(), 64),
        "actions": ["support"],
        "summary": _protocol_history_text(_row_summary(row), 512),
        "diagnosis": _protocol_history_text(_row_diagnosis(row), 128),
        "batch_rolled_back": row.get("batch_rolled_back") is True,
        "blocked_by": [_protocol_history_text(value, 256) for value in blocked[:64]],
        "depends_on": [_protocol_history_text(value, 256) for value in depends[:64]],
        "artifacts": _protocol_history_item_artifacts(root, row),
        "commands": _protocol_command_evidence(
            root,
            row.get("patch_result") if isinstance(row.get("patch_result"), dict)
            else {"commands": row.get("commands")} if isinstance(row.get("commands"), list)
            else None,
        ),
        **({"rc": rc} if rc is not None else {}),
        **({"elapsed_seconds": round(safe_elapsed, 3)} if safe_elapsed is not None else {}),
        **({"changed_count": changed} if isinstance(changed, int) and changed >= 0 else {}),
    }


def protocol_history_report_view(root: Path, run_id: str) -> dict[str, object]:
    """Stable bounded detail projection for one meaningful History run."""
    requested = str(run_id or "").strip()
    if not requested or len(requested) > 128:
        return {"status": "not_found", "run_id": _protocol_history_text(requested, 128)}
    found = _find_history_entry(root, requested)
    if found is None or not _is_meaningful_run(found[1]):
        return {"status": "not_found", "run_id": _protocol_history_text(requested, 128)}
    _path, report = found
    pins = _load_pinned_runs(root)
    rows = _report_rows(report)
    limit = 512
    visible_rows = rows[:limit]
    files: list[dict[str, object]] = []
    for label, key in (("Run summary", "batch_summary"), ("Aggregate log", "batch_log")):
        rel = _protocol_project_file_rel(root, report.get(key))
        if rel is not None:
            files.append({"label": label, "path": rel})
    warnings = report.get("report_warnings") if isinstance(report.get("report_warnings"), list) else []
    return {
        "status": "available",
        "run": _protocol_history_run_summary(report, pinned=requested in pins),
        "items": [_protocol_history_item(root, row, index) for index, row in enumerate(visible_rows, 1)],
        "total_items": len(rows),
        "items_truncated": len(rows) > len(visible_rows),
        "files": files,
        "warnings": [_protocol_history_text(value, 512) for value in warnings[:50]],
    }


def _protocol_history_cleanup_summary(root: Path) -> dict[str, object]:
    plan = _history_cleanup_plan(root)
    return {
        "eligible": int(plan["eligible"]),
        "idle_eligible": int(plan["idle_eligible"]),
        "overflow_eligible": int(plan["overflow_eligible"]),
        "pinned": int(plan["pinned"]),
        "meaningful": int(plan["meaningful"]),
        "limit": int(plan["limit"]),
        "policy": "remove_unpinned_idle_then_oldest_unpinned_over_limit",
    }


def _history_started_at_utc(report: dict[str, object]) -> datetime | None:
    text = str(report.get("started_at") or "").strip()
    if not text:
        return None
    try:
        parsed = datetime.fromisoformat(text.replace("Z", "+00:00"))
        if parsed.tzinfo is None:
            parsed = parsed.replace(tzinfo=timezone.utc)
        return parsed.astimezone(timezone.utc)
    except Exception:
        return None


def _history_age_cleanup_plan(
    root: Path,
    older_than_days: int,
    *,
    cutoff_at: str | None = None,
) -> dict[str, object]:
    if isinstance(older_than_days, bool) or not isinstance(older_than_days, int) or not 1 <= older_than_days <= 3650:
        raise ValueError("History cleanup older_than_days must be an integer in 1..3650")
    if cutoff_at is None:
        cutoff = datetime.now(timezone.utc) - timedelta(days=older_than_days)
    else:
        try:
            cutoff = datetime.fromisoformat(str(cutoff_at).replace("Z", "+00:00"))
            if cutoff.tzinfo is None:
                cutoff = cutoff.replace(tzinfo=timezone.utc)
            cutoff = cutoff.astimezone(timezone.utc)
        except Exception as exc:
            raise ValueError("History cleanup cutoff_at is invalid") from exc

    pins = _load_pinned_runs(root)
    candidates: list[tuple[Path, dict[str, object]]] = []
    for path, report in _visible_history_entries(root):
        if _agent_private_report(report):
            continue
        run_id = str(report.get("run_id") or "")
        if not run_id or run_id in pins:
            continue
        started = _history_started_at_utc(report)
        if started is None or started >= cutoff:
            continue
        candidates.append((path, report))

    digest_source = "\n".join(
        sorted(f"{path.name}\0{str(report.get('run_id') or '')}" for path, report in candidates)
    ).encode("utf-8", errors="strict")
    return {
        "candidates": candidates,
        "eligible": len(candidates),
        "pinned": len(pins),
        "remaining": len(_visible_history_entries(root)),
        "older_than_days": older_than_days,
        "cutoff_at": cutoff.isoformat(),
        "candidate_digest": hashlib.sha256(digest_source).hexdigest(),
        "policy": "remove_unpinned_older_than_days",
    }


def _cleanup_history_age(root: Path, plan: dict[str, object]) -> dict[str, int]:
    removed = 0
    removed_run_ids: set[str] = set()
    candidates = plan.get("candidates") if isinstance(plan.get("candidates"), list) else []
    for candidate in candidates:
        if not isinstance(candidate, tuple) or len(candidate) != 2:
            continue
        path, report = candidate
        if not isinstance(path, Path) or not isinstance(report, dict):
            continue
        run_id = str(report.get("run_id") or "")
        try:
            path.unlink()
            removed += 1
            if run_id:
                removed_run_ids.add(run_id)
        except OSError:
            continue
        if run_id:
            run_dir = _batch_run_dir(root, run_id)
            if run_dir.is_dir() and not run_dir.is_symlink():
                shutil.rmtree(run_dir, ignore_errors=True)

    if removed_run_ids:
        last = _load_previous_run(root)
        if isinstance(last, dict) and str(last.get("run_id") or "") in removed_run_ids:
            try:
                (_artifact_run_root(root) / "LAST_RUN.json").unlink()
            except OSError:
                pass
    return {
        "removed": removed,
        "pinned": int(plan.get("pinned") or 0),
        "remaining": len(_visible_history_entries(root)),
    }


def protocol_history_prompt_contract(root: Path) -> dict[str, object]:
    """Return the bounded native History prompt and per-run capabilities."""
    view = protocol_history_view(root)
    cleanup = _protocol_history_cleanup_summary(root)
    source_runs = list(view.get("runs") or []) if isinstance(view.get("runs"), list) else []
    runs: list[dict[str, object]] = []
    for raw in source_runs:
        if not isinstance(raw, dict):
            continue
        row = dict(raw)
        pinned = row.get("pinned") is True
        row["actions"] = ["detail", "unpin" if pinned else "pin", "delete", "export"]
        runs.append(row)
    actions = ["detail", "pin", "unpin", "delete", "export"] if runs else []
    if runs or int(cleanup.get("eligible") or 0) > 0:
        actions.append("cleanup")
    return {
        "prompt_kind": "history_action",
        "title": "Patch Tool History",
        "actions": actions,
        "runs": runs,
        "default_run_id": _protocol_history_text(view.get("default_run_id") or "", 128),
        "constraints": {
            "detail_read_only": True,
            "run_id_source": "runs",
            "max_runs": 100,
            "destructive_actions": ["delete", "cleanup"],
            "item_actions": ["support"],
            "support_item_index_source": "history_report.items",
            "cleanup": {
                **cleanup,
                "age_policy": "remove_unpinned_older_than_days",
                "min_days": 1,
                "max_days": 3650,
                "day_options": [1, 7, 14, 30, 60, 90, 180, 365],
            },
        },
    }


def _protocol_history_export_artifact(root: Path, run_id: str) -> dict[str, object] | None:
    if _find_history_entry(root, run_id) is None:
        return None
    try:
        final = _artifact_subdir(root, "exports") / f"PTV_RUN_{_safe_slug(run_id,64)}.zip"
        rel = _protocol_project_file_rel(root, str(final))
    except (OSError, ValueError, QueueSafetyError):
        return None
    if rel is None:
        return None
    return {"label": "History export", "path": rel, "upload_required": False}


def _protocol_history_management(
    root: Path,
    writer,
    prompt_id: str,
    allowed_actions_by_run: dict[str, set[str]],
    command: dict[str, object],
) -> tuple[bool, bool]:
    """Execute one existing History management helper.

    Returns (handled, history_changed). Export is handled but does not change
    the History list; Pin/Unpin/Delete refresh the projection and prompt.
    """
    payload = command.get("payload")
    if not isinstance(payload, dict):
        raise ValueError("history_manage payload must be an object")
    if payload.get("prompt_id") != prompt_id:
        raise ValueError("history_manage prompt_id does not match the active prompt")
    management_id = str(payload.get("management_id") or "").strip()
    if not management_id or len(management_id) > 128:
        raise ValueError("history_manage management_id is required and must be <=128 characters")
    action = str(payload.get("action") or "").strip().lower()
    run_id = str(payload.get("run_id") or "").strip()
    if action not in {"pin", "unpin", "delete", "export"}:
        raise ValueError("history_manage action is unsupported")
    if not run_id or len(run_id) > 128 or action not in allowed_actions_by_run.get(run_id, set()):
        raise ValueError("history_manage action/run_id is not available in the active History prompt")

    if action == "pin":
        rc = _pin_history(root, run_id, True)
    elif action == "unpin":
        rc = _pin_history(root, run_id, False)
    elif action == "delete":
        rc = _delete_history(root, run_id)
    else:
        rc = _export_history(root, run_id)

    passed = int(rc) == 0
    changed = passed and action in {"pin", "unpin", "delete"}
    artifact = _protocol_history_export_artifact(root, run_id) if passed and action == "export" else None
    verb = {"pin": "Pinned", "unpin": "Unpinned", "delete": "Deleted", "export": "Exported"}[action]
    writer.emit(
        "history_management_result",
        prompt_id=prompt_id,
        management_id=management_id,
        action=action,
        run_id=run_id,
        status="PASS" if passed else "FAIL",
        rc=int(rc),
        history_changed=changed,
        message=_protocol_history_text(f"{verb} {run_id}" if passed else f"History {action} failed for {run_id}", 512),
        **({"artifact": artifact} if artifact is not None else {}),
    )
    return True, changed


def _protocol_history_cleanup(
    root: Path,
    writer,
    prompt_id: str,
    cleanup_allowed: bool,
    command: dict[str, object],
) -> bool:
    """Preview or execute age-based History cleanup without accepting run lists."""
    payload = command.get("payload")
    if not isinstance(payload, dict):
        raise ValueError("history_cleanup payload must be an object")
    if payload.get("prompt_id") != prompt_id:
        raise ValueError("history_cleanup prompt_id does not match the active prompt")
    cleanup_id = str(payload.get("cleanup_id") or "").strip()
    if not cleanup_id or len(cleanup_id) > 128:
        raise ValueError("history_cleanup cleanup_id is required and must be <=128 characters")
    if not cleanup_allowed:
        raise ValueError("history_cleanup is not available in the active History prompt")
    older_than_days = payload.get("older_than_days")
    if isinstance(older_than_days, bool) or not isinstance(older_than_days, int) or not 1 <= older_than_days <= 3650:
        raise ValueError("history_cleanup older_than_days must be an integer in 1..3650")

    confirmed = payload.get("confirmed")
    if confirmed not in {True, False}:
        raise ValueError("history_cleanup confirmed must be boolean")

    if confirmed is False:
        if set(payload) - {"prompt_id", "cleanup_id", "confirmed", "older_than_days"}:
            raise ValueError("history_cleanup preview does not accept run ids, paths, or cleanup candidate lists")
        plan = _history_age_cleanup_plan(root, older_than_days)
        candidates = list(plan.get("candidates") or [])
        visible_candidates = candidates[:200]
        writer.emit(
            "history_cleanup_result",
            prompt_id=prompt_id,
            cleanup_id=cleanup_id,
            mode="preview",
            status="PASS",
            rc=0,
            history_changed=False,
            removed=0,
            pinned=max(0, int(plan.get("pinned") or 0)),
            remaining=max(0, int(plan.get("remaining") or 0)),
            policy=_protocol_history_text(plan.get("policy") or "", 128),
            eligible_before=max(0, int(plan.get("eligible") or 0)),
            older_than_days=older_than_days,
            cutoff_at=_protocol_history_text(plan.get("cutoff_at") or "", 128),
            candidate_digest=_protocol_history_text(plan.get("candidate_digest") or "", 64),
            candidates=[
                _protocol_history_run_summary(report, pinned=False)
                for _path, report in visible_candidates
            ],
            candidates_truncated=len(candidates) > len(visible_candidates),
            message=_protocol_history_text(
                f"{len(candidates)} unpinned History entr"
                + ("y is" if len(candidates) == 1 else "ies are")
                + f" older than {older_than_days} day"
                + ("" if older_than_days == 1 else "s"),
                512,
            ),
        )
        return False

    allowed = {
        "prompt_id", "cleanup_id", "confirmed", "older_than_days",
        "preview_cleanup_id", "cutoff_at", "candidate_digest",
    }
    if set(payload) - allowed:
        raise ValueError("history_cleanup delete does not accept run ids, paths, or cleanup candidate lists")
    preview_cleanup_id = str(payload.get("preview_cleanup_id") or "").strip()
    cutoff_at = str(payload.get("cutoff_at") or "").strip()
    expected_digest = str(payload.get("candidate_digest") or "").strip().lower()
    if not preview_cleanup_id or len(preview_cleanup_id) > 128:
        raise ValueError("history_cleanup delete requires a valid preview_cleanup_id")
    if not re.fullmatch(r"[0-9a-f]{64}", expected_digest):
        raise ValueError("history_cleanup candidate_digest is invalid")

    plan = _history_age_cleanup_plan(root, older_than_days, cutoff_at=cutoff_at)
    if str(plan.get("candidate_digest") or "").lower() != expected_digest:
        writer.emit(
            "history_cleanup_result",
            prompt_id=prompt_id,
            cleanup_id=cleanup_id,
            preview_cleanup_id=preview_cleanup_id,
            mode="delete",
            status="FAIL",
            rc=2,
            history_changed=False,
            removed=0,
            pinned=max(0, int(plan.get("pinned") or 0)),
            remaining=max(0, int(plan.get("remaining") or 0)),
            policy=_protocol_history_text(plan.get("policy") or "", 128),
            eligible_before=max(0, int(plan.get("eligible") or 0)),
            older_than_days=older_than_days,
            cutoff_at=_protocol_history_text(plan.get("cutoff_at") or "", 128),
            candidate_digest=_protocol_history_text(plan.get("candidate_digest") or "", 64),
            message="History changed after cleanup preview; preview again before deleting",
        )
        return False
    result = _cleanup_history_age(root, plan)
    changed = int(result.get("removed") or 0) > 0
    writer.emit(
        "history_cleanup_result",
        prompt_id=prompt_id,
        cleanup_id=cleanup_id,
        preview_cleanup_id=preview_cleanup_id,
        mode="delete",
        status="PASS",
        rc=0,
        history_changed=changed,
        removed=max(0, int(result.get("removed") or 0)),
        pinned=max(0, int(result.get("pinned") or 0)),
        remaining=max(0, int(result.get("remaining") or 0)),
        policy=_protocol_history_text(plan.get("policy") or "", 128),
        eligible_before=max(0, int(plan.get("eligible") or 0)),
        older_than_days=older_than_days,
        cutoff_at=_protocol_history_text(plan.get("cutoff_at") or "", 128),
        candidate_digest=expected_digest,
        message=_protocol_history_text(
            f"History cleanup removed {max(0, int(result.get('removed') or 0))} entr"
            + ("y" if max(0, int(result.get("removed") or 0)) == 1 else "ies")
            + f" older than {older_than_days} day"
            + ("" if older_than_days == 1 else "s"),
            512,
        ),
    )
    return changed


def _protocol_history_support(
    root: Path,
    writer,
    prompt_id: str,
    allowed_run_ids: set[str],
    command: dict[str, object],
) -> None:
    """Create one item support ZIP through the existing terminal helper."""
    payload = command.get("payload")
    if not isinstance(payload, dict):
        raise ValueError("history_support payload must be an object")
    if payload.get("prompt_id") != prompt_id:
        raise ValueError("history_support prompt_id does not match the active prompt")
    support_id = str(payload.get("support_id") or "").strip()
    if not support_id or len(support_id) > 128:
        raise ValueError("history_support support_id is required and must be <=128 characters")
    run_id = str(payload.get("run_id") or "").strip()
    if not run_id or len(run_id) > 128 or run_id not in allowed_run_ids:
        raise ValueError("history_support run_id is not available in the active History prompt")
    raw_index = payload.get("item_index")
    if not isinstance(raw_index, int) or isinstance(raw_index, bool) or raw_index < 1 or raw_index > 512:
        raise ValueError("history_support item_index must be an integer in 1..512")

    found = _find_history_entry(root, run_id)
    if found is None or not _is_meaningful_run(found[1]):
        raise ValueError("history_support run is no longer available")
    report = found[1]
    rows = _report_rows(report)
    if raw_index > min(len(rows), 512):
        raise ValueError("history_support item_index is not available in the projected report")
    row = rows[raw_index - 1]
    item_name = _protocol_history_text(row.get("name") or "unknown", 512)

    final = _create_report_support_bundle(root, report, raw_index - 1)
    artifact = None
    if final is not None:
        rel = _protocol_project_file_rel(root, str(final))
        if rel is not None and rel.startswith("artifacts/support/"):
            artifact = {"label": "Support ZIP", "path": rel, "upload_required": False}

    passed = artifact is not None
    writer.emit(
        "history_support_result",
        prompt_id=prompt_id,
        support_id=support_id,
        run_id=run_id,
        item_index=raw_index,
        item_name=item_name,
        status="PASS" if passed else "FAIL",
        message=_protocol_history_text(
            f"Created support ZIP for {item_name}" if passed else f"Support ZIP failed for {item_name}",
            512,
        ),
        **({"artifact": artifact} if artifact is not None else {}),
    )


def _protocol_history_detail_session(root: Path) -> bool:
    """Serve native History detail and management only when TaskDeck opts in."""
    if os.environ.get("TASKDECK_PATCH_NATIVE_HISTORY", "").strip() != "1":
        return False

    from python_patch_protocol import ProtocolCommandError, emit_prompt, prompt_channels_from_env

    try:
        writer, reader = prompt_channels_from_env()
    except ProtocolCommandError:
        return False
    if writer is None or reader is None:
        return False

    prompt_started = False
    try:
        while True:
            contract = protocol_history_prompt_contract(root)
            runs = contract["runs"]
            cleanup_allowed = "cleanup" in set(contract.get("actions") or [])
            if not runs and not cleanup_allowed:
                return True
            prompt_id = emit_prompt(
                writer,
                "history_action",
                title=contract["title"],
                actions=contract["actions"],
                runs=runs,
                default_run_id=contract["default_run_id"],
                constraints=contract["constraints"],
            )
            prompt_started = True
            allowed_actions_by_run = {
                str(row.get("run_id") or ""): {
                    str(value).strip().lower()
                    for value in (row.get("actions") or [])
                    if isinstance(value, str) and value.strip()
                }
                for row in runs
                if isinstance(row, dict) and str(row.get("run_id") or "")
            }
            allowed_run_ids = set(allowed_actions_by_run)

            refresh_prompt = False
            while not refresh_prompt:
                try:
                    command = reader.read()
                    if command is None:
                        return True
                    command_name = str(command.get("command") or "")
                    if command_name == "history_detail":
                        payload = command.get("payload")
                        if not isinstance(payload, dict):
                            raise ProtocolCommandError("history_detail payload must be an object")
                        if payload.get("prompt_id") != prompt_id:
                            raise ProtocolCommandError("history_detail prompt_id does not match the active prompt")
                        run_id = str(payload.get("run_id") or "").strip()
                        if (
                            not run_id
                            or len(run_id) > 128
                            or "detail" not in allowed_actions_by_run.get(run_id, set())
                        ):
                            raise ProtocolCommandError("history_detail run_id is not available in the active History prompt")
                        writer.emit("history_report", prompt_id=prompt_id, **protocol_history_report_view(root, run_id))
                        continue
                    if command_name == "history_manage":
                        _handled, changed = _protocol_history_management(
                            root, writer, prompt_id, allowed_actions_by_run, command
                        )
                        if changed:
                            snapshot = protocol_history_view(root)
                            writer.emit("history_snapshot", **snapshot)
                            if not (snapshot.get("runs") or []):
                                return True
                            refresh_prompt = True
                        continue
                    if command_name == "history_support":
                        _protocol_history_support(root, writer, prompt_id, allowed_run_ids, command)
                        continue
                    if command_name == "history_cleanup":
                        changed = _protocol_history_cleanup(root, writer, prompt_id, cleanup_allowed, command)
                        if changed:
                            snapshot = protocol_history_view(root)
                            writer.emit("history_snapshot", **snapshot)
                            refreshed = protocol_history_prompt_contract(root)
                            if not (refreshed.get("runs") or []) and "cleanup" not in set(refreshed.get("actions") or []):
                                return True
                            refresh_prompt = True
                        continue
                    raise ProtocolCommandError("native History requires a history_detail, history_manage, history_support or history_cleanup command")
                except (ProtocolCommandError, ValueError, TypeError, QueueSafetyError) as exc:
                    writer.emit("error", phase="history_action", message=str(exc))
                    continue
    except (ProtocolCommandError, ValueError, TypeError, QueueSafetyError) as exc:
        writer.emit("error", phase="history_action_prompt", message=str(exc))
        return True if prompt_started else False
    finally:
        reader.close()
        writer.close()


def _render_history_selector(
    entries: list[tuple[Path, dict[str, object]]], cursor: int, pins: set[str], prev: int, msg: str = ""
) -> int:
    terminal_width, terminal_height = _selector_term_size()
    frame_budget = max(1, terminal_height - 1)
    footer = [
        "↑/↓: di chuyển | Enter: mở kết quả | q/Esc: quay lại",
        _safe_display(msg) if msg else "",
    ] if frame_budget >= 5 else ([] if frame_budget <= 2 else ["↑/↓ | Enter mở | q quay lại"])
    header = ["LỊCH SỬ CHẠY PATCH TOOL — PATCH/COLLECT thực tế; mặc định: lần PASS gần nhất"] if frame_budget >= 2 else []
    item_capacity = max(1, frame_budget - len(header) - len(footer))
    start, end = _selector_viewport(len(entries), cursor, item_capacity)
    lines: list[tuple[str, bool]] = [(x, False) for x in header]
    for i in range(start, end):
        _path, report = entries[i]
        rid = str(report.get("run_id") or "")
        lines.append((
            f"{'›' if i == cursor else ' '} {i + 1:>3}. {_history_row_text(report, pinned=rid in pins)}",
            i == cursor,
        ))
    lines.extend((x, False) for x in footer)
    lines = [(_clip_selector_line(line, terminal_width), current) for line, current in lines[:frame_budget]]
    frame_height = max(prev, len(lines))
    cursor_up = min(prev, max(0, frame_budget))
    if cursor_up:
        sys.stdout.write(f"\x1b[{cursor_up}F")
    padded = lines + [("", False)] * (max(len(lines), min(frame_height, frame_budget)) - len(lines))
    use_emphasis = bool(getattr(sys.stdout, "isatty", lambda: False)())
    for line, current in padded:
        rendered_line = "\x1b[1;7m" + line + "\x1b[0m" if current and use_emphasis else line
        sys.stdout.write("\r\x1b[2K" + rendered_line + "\n")
    sys.stdout.flush()
    return len(padded)


def _zero_work_history_landing(root: Path) -> int:
    """Best-effort read-only HISTORY landing for an invocation with no work.

    Artifact safety remains fail-closed for actual report/recovery operations.
    Merely having no runnable package must not become a failed run because an
    optional historical artifact tree is unavailable/unsafe; emit a warning
    and leave project state untouched instead.
    """
    try:
        return _history_browser(root)
    except QueueSafetyError as exc:
        print(f"[PTV v{VERSION} WARNING] HISTORY unavailable: {_safe_display(str(exc))}", file=sys.stderr)
        return 0


def _history_browser(root: Path) -> int:
    """Interactive history browser backed by the same persisted run reports.

    Enter opens the normal report menu, so detail logs, source diffs,
    FAIL_HANDOFF/recovery paths and support ZIP creation behave exactly like
    the just-finished run report.
    """
    entries = _visible_history_entries(root)
    if not entries:
        print("Chưa có lịch sử PATCH/COLLECT có công việc thực sự.")
        return 0
    default_index = _history_default_index(entries)
    pins = _load_pinned_runs(root)
    use_posix_tty = (
        os.name != "nt" and termios is not None and tty is not None
        and sys.stdin.isatty() and sys.stdout.isatty()
    )
    use_windows_tty = (
        os.name == "nt" and msvcrt is not None
        and sys.stdin.isatty() and sys.stdout.isatty() and _enable_windows_vt()
    )
    if not (use_posix_tty or use_windows_tty):
        print("PATCH TOOL RUN HISTORY")
        for i, (_path, report) in enumerate(entries, 1):
            mark = "*" if i - 1 == default_index else " "
            print(f"{mark} {i:>2}. {_history_row_text(report, pinned=str(report.get('run_id') or '') in pins)}")
        # Captured IDE/task runners are non-interactive.  Showing HISTORY must
        # never block on input from a pipe that may stay open indefinitely.
        if not (sys.stdin.isatty() and sys.stdout.isatty()):
            return 0
        while True:
            try:
                raw = input(f"History [Enter={default_index + 1}, number=open, q=back]: ").strip().lower()
            except (EOFError, KeyboardInterrupt):
                print("")
                return 0
            if raw in {"q", "quit", "esc"}:
                return 0
            index = default_index if raw == "" else (int(raw) - 1 if raw.isdigit() else -1)
            if not 0 <= index < len(entries):
                print("Lựa chọn lịch sử không hợp lệ.")
                continue
            _batch_report_menu(root, entries[index][1])
            return 0

    fd = sys.stdin.fileno()
    old = termios.tcgetattr(fd) if use_posix_tty else None
    if use_posix_tty:
        tty.setcbreak(fd)
    cursor = default_index
    rendered = 0
    msg = ""
    try:
        while True:
            rendered = _render_history_selector(entries, cursor, pins, rendered, msg)
            msg = ""
            key = _read_key(fd) if use_posix_tty else _read_key_windows()
            if key == "\x03":
                raise KeyboardInterrupt
            if key in {"q", "ESC"}:
                return 0
            if key == "UP":
                cursor = (cursor - 1) % len(entries)
                continue
            if key == "DOWN":
                cursor = (cursor + 1) % len(entries)
                continue
            if key == "ENTER":
                if use_posix_tty:
                    termios.tcsetattr(fd, termios.TCSADRAIN, old)
                sys.stdout.write("\r\x1b[2K\n"); sys.stdout.flush()
                _batch_report_menu(root, entries[cursor][1])
                if use_posix_tty:
                    tty.setcbreak(fd)
                rendered = 0
                entries = _visible_history_entries(root)
                if not entries:
                    print("No Patch Tool run history is available.")
                    return 0
                cursor = min(cursor, len(entries) - 1)
                pins = _load_pinned_runs(root)
    finally:
        if use_posix_tty:
            try:
                termios.tcsetattr(fd, termios.TCSADRAIN, old)
            except Exception:
                pass
        sys.stdout.write("\r\x1b[2K")
        sys.stdout.flush()


def _pin_history(root: Path, run_id: str, pin: bool) -> int:
    if _find_history_entry(root, run_id) is None:
        print(f"Run not found: {run_id}", file=sys.stderr); return 2
    pins = _load_pinned_runs(root)
    if pin: pins.add(run_id)
    else: pins.discard(run_id)
    _save_pinned_runs(root, pins)
    print(f"RUN {'PINNED' if pin else 'UNPINNED'}: {run_id}")
    return 0


def _delete_history(root: Path, run_id: str) -> int:
    found = _find_history_entry(root, run_id)
    if found is None:
        print(f"Run not found: {run_id}", file=sys.stderr); return 2
    path, _report = found
    if _agent_private_report(_report):
        print("Private Agent evidence requires owner-bound recovery.", file=sys.stderr); return 2
    try: path.unlink()
    except OSError as exc:
        print(f"Cannot delete history record: {exc}", file=sys.stderr); return 2
    run_dir = _batch_run_dir(root, run_id)
    if run_dir.is_dir() and not run_dir.is_symlink(): shutil.rmtree(run_dir, ignore_errors=True)
    pins = _load_pinned_runs(root); pins.discard(run_id); _save_pinned_runs(root, pins)
    last = _load_previous_run(root)
    if isinstance(last, dict) and str(last.get("run_id")) == run_id:
        try: (_artifact_run_root(root) / "LAST_RUN.json").unlink()
        except OSError: pass
    print(f"RUN DELETED: {run_id}")
    return 0


def _export_history(root: Path, run_id: str) -> int:
    found = _find_history_entry(root, run_id)
    if found is None:
        print(f"Run not found: {run_id}", file=sys.stderr); return 2
    history_path, report = found
    out_dir = _artifact_subdir(root, "exports")
    final = out_dir / f"PTV_RUN_{_safe_slug(run_id,64)}.zip"; temp = final.with_suffix(".zip.tmp")
    run_dir = _batch_run_dir(root, run_id)
    with zipfile.ZipFile(temp, "w", compression=zipfile.ZIP_DEFLATED) as zf:
        zf.write(history_path, "RUN.json")
        if run_dir.is_dir():
            for path in sorted(run_dir.rglob("*")):
                if path.is_file() and not path.is_symlink(): zf.write(path, f"run/{path.relative_to(run_dir).as_posix()}")
    os.replace(temp, final)
    print(f"RUN EXPORT: {final}")
    return 0


def _batch_report_menu(root: Path, report: dict[str, object]) -> None:
    rows = _report_rows(report)
    while True:
        _print_batch_overview(root, report)
        if rows:
            print(f"Menu: 1..{len(rows)}=detail | a=aggregate | p=PASS | x=problems | c=changed | d N=diff | s N=support ZIP | h=history | q=exit")
        else:
            print("Menu: a=aggregate | h=history | q=exit")
        try: raw = input("report> ").strip()
        except (EOFError, KeyboardInterrupt): print(""); return
        low = raw.lower()
        if low in {"", "q", "quit", "esc"}: return
        if low in {"a", "all", "aggregate"}:
            rel = report.get("batch_log")
            if isinstance(rel, str): _show_file_paged(root / rel, "AGGREGATE BATCH LOG")
            else: print("Aggregate log is unavailable.")
            continue
        if low == "h": _list_history(root); continue
        if not rows:
            if low in {"n", "p", "x", "c"} or re.fullmatch(r"[ds]\s+\d+", low) or low.isdigit():
                print("Run này không có PATCH/COLLECT item để xem detail/diff/support.")
            else:
                print("Lựa chọn không hợp lệ.")
            continue
        if low == "n":
            print(f"Detail dùng số thứ tự 1..{len(rows)} (ví dụ: 1), không phải chữ N.")
            continue
        if low == "p":
            _print_row_subset([(i,r) for i,r in enumerate(rows,1) if r.get("status")=="PASS"], "PASS ITEMS"); continue
        if low == "x":
            _print_row_subset([(i,r) for i,r in enumerate(rows,1) if r.get("status") in {"FAIL","BLOCKED","PREFLIGHT_FAIL"}], "PROBLEM ITEMS"); continue
        if low == "c":
            _print_row_subset([(i,r) for i,r in enumerate(rows,1) if isinstance(r.get("source_compare"),dict) and (r["source_compare"].get("changed_paths") or [])], "ITEMS WITH SOURCE CHANGES"); continue
        m = re.fullmatch(r"([ds])\s+(\d+)", low)
        if m and 1 <= int(m.group(2)) <= len(rows):
            idx = int(m.group(2))-1
            if m.group(1) == "d": _show_source_compare(root, rows[idx])
            else: _create_report_support_bundle(root, report, idx)
            continue
        if low.isdigit() and 1 <= int(low) <= len(rows):
            _print_item_detail(root, rows[int(low)-1]); continue
        print("Lựa chọn không hợp lệ.")



def _load_report_by_run_id(root: Path, run_id: str | None) -> dict[str, object] | None:
    if not run_id:
        latest = _manual_previous(_load_previous_run(root))
        if isinstance(latest, dict) and latest.get("selected"): return latest
        for _path, data in _visible_history_entries(root):
            if data.get("selected"): return data
        return latest
    found = _find_history_entry(root, run_id)
    return found[1] if found else None


def _report_command(
    root: Path, run_id: str | None = None, *, list_runs: bool = False,
    pin_run: str | None = None, unpin_run: str | None = None,
    delete_run: str | None = None, export_run: str | None = None,
    cleanup: bool = False, support_item: int | None = None,
) -> int:
    if list_runs: return _list_history(root)
    if pin_run: return _pin_history(root, pin_run, True)
    if unpin_run: return _pin_history(root, unpin_run, False)
    if delete_run: return _delete_history(root, delete_run)
    if export_run: return _export_history(root, export_run)
    if cleanup:
        result = _cleanup_history(root); print(f"HISTORY CLEANUP: removed={result['removed']} pinned={result['pinned']} remaining={result['remaining']}"); return 0
    if run_id is None and support_item is None and _protocol_history_detail_session(root):
        return 0
    report = _load_report_by_run_id(root, run_id)
    if not report:
        print("No matching Patch Tool run report is available.", file=sys.stderr); return 2
    if support_item is not None:
        return 0 if _create_report_support_bundle(root, report, support_item-1) is not None else 2
    _print_batch_overview(root, report)
    if sys.stdin.isatty() and sys.stdout.isatty(): _batch_report_menu(root, report)
    return 0


def _selector_term_size() -> tuple[int, int]:
    """Return live terminal (columns, rows) for fullscreen selector redraw.

    A direct TTY query wins over COLUMNS/LINES because environment values can
    become stale after resize. Width protects against physical line wrapping;
    height protects against a frame scrolling beyond the visible screen, which
    would make cursor-up redraw accounting incorrect for long queues.
    """
    try:
        fd = sys.stdout.fileno()
        size = os.get_terminal_size(fd)
        if size.columns > 0 and size.lines > 0:
            return size.columns, size.lines
    except Exception:
        pass

    def _positive_env(name: str, fallback: int) -> int:
        raw = os.environ.get(name)
        if raw:
            try:
                value = int(raw)
                if value > 0:
                    return value
            except (TypeError, ValueError):
                pass
        return fallback

    return _positive_env("COLUMNS", 120), _positive_env("LINES", 24)


def _selector_term_width() -> int:
    return _selector_term_size()[0]


def _selector_term_height() -> int:
    return _selector_term_size()[1]


def _selector_viewport(count: int, cursor: int, capacity: int) -> tuple[int, int]:
    """Return a stable visible item slice that always contains cursor.

    Keeping the frame at most terminal-height minus one physical row prevents
    scrolling from invalidating the next ``CSI n F`` redraw.  The slice is
    centered when practical and remains stable at the beginning/end.
    """
    if count <= 0:
        return 0, 0
    capacity = max(1, min(int(capacity), count))
    cursor = min(max(int(cursor), 0), count - 1)
    start = cursor - capacity // 2
    start = max(0, min(start, count - capacity))
    return start, start + capacity


def _display_cell_width(text: str) -> int:
    width = 0
    for ch in _safe_display(text):
        if unicodedata.combining(ch):
            continue
        width += 2 if unicodedata.east_asian_width(ch) in {"W", "F"} else 1
    return width


def _clip_selector_line(text: str, terminal_width: int | None = None) -> str:
    """Clip one fullscreen row so cursor-up redraw accounting stays exact."""
    clean = _safe_display(text)
    cols = _selector_term_width() if terminal_width is None else int(terminal_width)
    limit = max(1, cols - 2)
    if _display_cell_width(clean) <= limit:
        return clean
    if limit == 1:
        return "…"
    out: list[str] = []
    used = 0
    target = limit - 1
    for ch in clean:
        w = 0 if unicodedata.combining(ch) else (2 if unicodedata.east_asian_width(ch) in {"W", "F"} else 1)
        if used + w > target:
            break
        out.append(ch)
        used += w
    return "".join(out) + "…"


def _selection_mark(index: int, selected: set[int], priorities: dict[int, int]) -> str:
    if index not in selected:
        return " "
    if index in priorities:
        return str(priorities[index])
    return "x"


def _ordered_selection(items: list[QueueItem], selected: set[int], priorities: dict[int, int]):
    """Return selected items in requested execution order.

    Explicit 0..9 priorities run first from low to high. Items selected with
    plain [x] have no explicit priority and run afterwards in the tool's
    existing natural queue order. Stable original indexes break ties so equal
    priorities never disturb the queue ordering already shown to the user.
    """
    indexes = sorted(
        selected,
        key=lambda i: (priorities.get(i, 10), i),
    )
    return [items[i] for i in indexes]


def _protocol_selection_priorities(
    items: list[QueueItem],
    selected: set[int],
    raw_priorities: object,
) -> dict[int, int]:
    """Validate optional 1-based web priorities and return terminal-style 0-based priorities."""
    if raw_priorities is None:
        return {}
    if not isinstance(raw_priorities, list) or len(raw_priorities) > len(items):
        raise ValueError("queue_selection priorities must be a bounded array")
    priorities: dict[int, int] = {}
    for row in raw_priorities:
        if not isinstance(row, dict) or set(row) != {"index", "priority"}:
            raise ValueError("queue_selection priority rows require exactly index and priority")
        raw_index = row.get("index")
        raw_priority = row.get("priority")
        if isinstance(raw_index, bool) or not isinstance(raw_index, int) or raw_index < 1 or raw_index > len(items):
            raise ValueError("queue_selection priority index is out of range")
        if isinstance(raw_priority, bool) or not isinstance(raw_priority, int) or raw_priority < 0 or raw_priority > 9:
            raise ValueError("queue_selection PATCH priority must be an integer from 0 to 9")
        index = raw_index - 1
        if index not in selected:
            raise ValueError("queue_selection priority index must also be selected")
        if items[index].kind != "PATCH":
            raise ValueError("queue_selection priorities apply only to PATCH items")
        if index in priorities:
            raise ValueError("queue_selection priority index is duplicated")
        priorities[index] = raw_priority
    return priorities


def _render(items, cursor, selected, priorities, msg, prev, *, show_history: bool = False, failed_group_names: set[str] | None = None):
    terminal_width, terminal_height = _selector_term_size()

    # Keep one physical row free below the frame.  Writing a frame as tall as
    # the terminal can itself trigger a scroll on the final newline, after
    # which cursor-up no longer returns to the frame's true first row.
    frame_budget = max(1, terminal_height - 1)
    full_footer = [
        "",
        "Space: chọn/bỏ [x] | 0-9: gán ưu tiên | ↑/↓: di chuyển",
        "a: tất cả PATCH [x] | n: bỏ tất cả | /: tìm/lọc | d: xóa | i: inspect | p: preview | v: validate | h: health",
        "Enter: xác nhận/mở HISTORY | q/Esc: hủy | Số nhỏ chạy trước; cùng số giữ thứ tự hiện tại",
        _safe_display(msg) if msg else "",
    ]
    compact_help = "Space/[0-9]/↑↓ | / lọc | i/p/v | Enter chạy/mở HISTORY | q hủy"

    # Scale the fixed UI down before sacrificing the cursor row. Even an
    # extremely short terminal must show the current item and must never write
    # more physical rows than terminal_height-1.
    if frame_budget >= 10:
        header_rows = 2
        footer = full_footer
    elif frame_budget >= 5:
        header_rows = 1
        footer = [compact_help, _safe_display(msg) if msg else ""]
    elif frame_budget == 4:
        header_rows = 1
        footer = [_safe_display(msg) if msg else compact_help]
    elif frame_budget >= 2:
        header_rows = 1
        footer = []
    else:
        header_rows = 0
        footer = []

    failed_group_names = set(failed_group_names or ())
    # Group headers are presentation-only physical rows.  They are deliberately
    # not selectable and therefore do not change cursor numbering or operations.
    # On pathological tiny terminals omit them rather than hiding the current item.
    group_header_budget = 2 if failed_group_names and frame_budget >= 6 else 0
    item_capacity = max(1, frame_budget - header_rows - len(footer) - group_header_budget)
    total_rows = len(items) + (1 if show_history else 0)
    start, end = _selector_viewport(total_rows, cursor, item_capacity)

    current_tag = f"CON TRỎ {cursor + 1}/{total_rows}" if total_rows else "CON TRỎ 0/0"
    # Put the cursor identity first. On narrow terminals horizontal clipping
    # preserves the left side, so the operator must never lose i/N merely
    # because the decorative Vietnamese title is longer than the viewport.
    if header_rows == 2:
        if total_rows > item_capacity:
            header = [f"{current_tag} | VIEW {start + 1}-{end}/{total_rows} | CHỌN CÔNG VIỆC SẼ CHẠY", ""]
        else:
            header = [f"{current_tag} | CHỌN CÔNG VIỆC SẼ CHẠY", ""]
    elif header_rows == 1:
        header = [f"{current_tag} | CHỌN CÔNG VIỆC SẼ CHẠY"]
    else:
        header = []

    lines: list[tuple[str, bool]] = [(line, False) for line in header]
    last_visible_group: str | None = None
    for i in range(start, end):
        if i < len(items):
            item = items[i]
            group = "failed" if item.name in failed_group_names else "new"
            if group_header_budget and group != last_visible_group:
                label = "   Failed patch/collect (unresolved):" if group == "failed" else "   New patch/collect:"
                lines.append((label, False))
                last_visible_group = group
            detail = f"  [{_safe_display(item.detail)}]" if item.detail else ""
            lines.append((
                f"{'›' if i == cursor else ' '} "
                f"[{_selection_mark(i, selected, priorities)}] {i + 1:>3}. "
                f"[{_safe_display(item.kind)}] {_safe_display(item.name)}{detail}",
                i == cursor,
            ))
        else:
            lines.append((
                f"{'›' if i == cursor else ' '}     H. [HISTORY] Xem lại lịch sử chạy gần đây",
                i == cursor,
            ))
    lines.extend((line, False) for line in footer)

    # Clip horizontally BEFORE adding ANSI emphasis. The current row is shown
    # in bold reverse video so a long filename can never make the user lose the
    # cursor position after Space/priority/navigation redraws. Every logical
    # row remains exactly one physical row.
    lines = [(_clip_selector_line(line, terminal_width), current) for line, current in lines[:frame_budget]]
    frame_height = max(prev, len(lines))
    # If the terminal shrank vertically, never attempt to cursor-up more rows
    # than are now physically addressable. Clearing the visible budget is safer
    # than letting an old oversized frame corrupt the new viewport.
    cursor_up = min(prev, max(0, frame_budget))
    if cursor_up:
        sys.stdout.write(f"\x1b[{cursor_up}F")
    padded = lines + [("", False)] * (max(len(lines), min(frame_height, frame_budget)) - len(lines))
    use_emphasis = bool(getattr(sys.stdout, "isatty", lambda: False)())
    for line, current in padded:
        if current and use_emphasis:
            rendered_line = "\x1b[1;7m" + line + "\x1b[0m"
        else:
            rendered_line = line
        sys.stdout.write("\r\x1b[2K" + rendered_line + "\n")
    sys.stdout.flush()
    return len(padded)


def _readline_or_interrupt():
    try:
        return sys.stdin.readline(), False
    except KeyboardInterrupt:
        return "", True


def _parse_index_spec(spec: str, count: int):
    """Parse the documented line-selector grammar into zero-based indexes."""
    text = spec.strip().lower()
    if not text:
        return set()
    result: set[int] = set()
    for token in re.split(r"[\s,]+", text):
        if not token:
            continue
        if re.fullmatch(r"\d+", token):
            value = int(token)
            if not 1 <= value <= count:
                raise ValueError(f"index out of range: {value}")
            result.add(value - 1)
            continue
        match = re.fullmatch(r"(\d+)-(\d+)", token)
        if match:
            first, last = (int(match.group(1)), int(match.group(2)))
            if first > last:
                first, last = last, first
            if first < 1 or last > count:
                raise ValueError(f"range out of bounds: {token}")
            result.update(range(first - 1, last))
            continue
        raise ValueError(f"invalid selector token: {token}")
    return result


def _load_zero_argument_config(root: Path):
    """Read only the previously documented zero-argument selection settings.

    Invalid or stale config must never turn into implicit execution; callers
    receive safe prompt defaults plus warnings.
    """
    cfg = {
        "selection": "prompt",
        "non_interactive_confirmed": False,
        "initial_selection": "none",
        "selector_ui": "auto",
        "failure_policy": "continue_independent",
        "transaction_policy": "patch",
    }
    warnings: list[str] = []
    path = root / ".python_patch_tool.json"
    if not path.exists() and not path.is_symlink():
        return cfg, warnings
    try:
        # Use the same bounded/non-symlink/duplicate-key parser as project
        # identity and trusted validation profiles.  One config file must have
        # one validity contract across selector, batch policy and runner paths.
        data = load_project_config(root)
        node = data.get("automation", {}).get("zero_argument", {})
    except Exception as exc:
        warnings.append(f"invalid .python_patch_tool.json; using prompt defaults ({type(exc).__name__}: {exc})")
        return cfg, warnings
    if not isinstance(node, dict):
        warnings.append("automation.zero_argument is not an object; using prompt defaults")
        return cfg, warnings

    selection = str(node.get("selection", cfg["selection"])).lower()
    if selection in {"prompt", "all", "first", "newest"}:
        cfg["selection"] = selection
    else:
        warnings.append(f"unsupported zero_argument.selection={selection!r}; using prompt")

    cfg["non_interactive_confirmed"] = node.get("non_interactive_confirmed") is True

    initial = str(node.get("initial_selection", cfg["initial_selection"])).lower()
    if initial in {"none", "all"}:
        cfg["initial_selection"] = initial
    else:
        warnings.append(f"unsupported initial_selection={initial!r}; using none")

    selector_ui = str(node.get("selector_ui", cfg["selector_ui"])).lower()
    if selector_ui in {"auto", "line"}:
        cfg["selector_ui"] = selector_ui
    else:
        warnings.append(f"unsupported selector_ui={selector_ui!r}; using auto")

    batch = data.get("batch", {}) if isinstance(data, dict) else {}
    if isinstance(batch, dict):
        failure_policy = str(batch.get("failure_policy", cfg["failure_policy"])).lower()
        if failure_policy in {"fail_fast", "continue_independent"}:
            cfg["failure_policy"] = failure_policy
        else:
            warnings.append(f"unsupported batch.failure_policy={failure_policy!r}; using continue_independent")
        transaction_policy = str(batch.get("transaction_policy", cfg["transaction_policy"])).lower()
        if transaction_policy in {"patch", "batch"}:
            cfg["transaction_policy"] = transaction_policy
        else:
            warnings.append(f"unsupported batch.transaction_policy={transaction_policy!r}; using patch")
    elif batch not in ({}, None):
        warnings.append("batch config is not an object; using safe defaults")
    return cfg, warnings


def _selection_contract_error(chosen: list[QueueItem]) -> str | None:
    """Enforce per-invocation COLLECT exclusivity without process locking.

    A CODE_COLLECTION_REQUEST is intentionally a standalone readonly job: at
    most one COLLECT-like item may be selected, and it may not be mixed with
    PATCH work. This protects request/result lifecycle while still allowing
    independent terminals/processes to run concurrently when the operator
    chooses to do so.
    """
    collect_like = [item for item in chosen if item.kind.startswith("COLLECT")]
    if len(collect_like) > 1:
        return "CODE_COLLECTION_REQUEST chỉ được chọn đúng 1 cái mỗi lần; không thể chạy nhiều COLLECT cùng lúc"
    if collect_like and len(chosen) > 1:
        return "CODE_COLLECTION_REQUEST phải chạy riêng; không thể chọn COLLECT cùng với PATCH"
    return None


def _selected_collect_index(items: list[QueueItem], selected: set[int]) -> int | None:
    for i in selected:
        if 0 <= i < len(items) and items[i].kind.startswith("COLLECT"):
            return i
    return None


def _initial_selected(items, initial_selection: str):
    if len(items) == 1:
        return {0} if items[0].kind in {"PATCH", "COLLECT"} else set()
    if initial_selection == "all":
        # "all" means all PATCHes. Multiple COLLECT requests are never
        # auto-selected together and COLLECT is never mixed with PATCH.
        return {i for i, item in enumerate(items) if item.kind == "PATCH"}
    return set()


def _delete_indexes(
    root: Path,
    items: list[QueueItem],
    selected: set[int],
    indexes: set[int],
    priorities: dict[int, int] | None = None,
):
    """Delete queue files while preserving selection/priority index mapping."""
    priorities = dict(priorities or {})
    deleted: list[str] = []
    failures: list[str] = []
    for i in sorted(indexes, reverse=True):
        victim = items[i]
        if _agent_private_queue_name(victim.name):
            failures.append("Private Agent queue item requires owner-bound recovery")
            continue
        target = root / "patchs" / victim.name
        registry_rows = [row for row in _unresolved_failure_rows(root) if _failure_row_matches_queue_item(root, row, victim)]
        try:
            # Queue discovery rejects symlinks, and unlink never follows one.
            target.unlink()
        except FileNotFoundError:
            # An external process already removed it: treat it as no longer queued.
            pass
        except OSError as exc:
            failures.append(f"{victim.name}: {type(exc).__name__}")
            continue
        deleted.append(victim.name)
        _resolve_registry_rows(root, registry_rows, "deleted_from_normal_queue")
        items.pop(i)
        selected = {j if j < i else j - 1 for j in selected if j != i}
        priorities = {
            (j if j < i else j - 1): value
            for j, value in priorities.items()
            if j != i
        }
    if len(items) == 1:
        selected = {0}
        # Auto-selected sole item follows normal tool order unless the surviving
        # item already had an explicit priority.
    priorities = {j: value for j, value in priorities.items() if j in selected}
    return selected, priorities, list(reversed(deleted)), list(reversed(failures))


_PROTOCOL_SEARCH_NAME_CHARS = 1024
_PROTOCOL_SEARCH_ID_CHARS = 512
_PROTOCOL_SEARCH_SUMMARY_CHARS = 2048
_PROTOCOL_SEARCH_TARGETS = 64
_PROTOCOL_SEARCH_TARGET_CHARS = 512
_PROTOCOL_SEARCH_TEXT_CHARS = 32768


def _bounded_search_text(value: object, limit: int) -> str:
    text = str(value or "").casefold()
    return text[: max(0, int(limit))]


def _selector_search_projection(
    root: Path,
    item: QueueItem,
    cache: dict[str, object],
) -> dict[str, object]:
    """Bounded searchable fields for native Queue filtering.

    This is deliberately a projection, not manifest exposure. PATCH metadata is
    read only here in Python, and the browser receives normalized text only.
    """
    key = "projection\x00" + item.name
    cached = cache.get(key)
    if isinstance(cached, dict):
        return cached

    search_id = ""
    summary = item.detail if item.kind != "PATCH" else ""
    targets: list[str] = []
    if item.kind == "PATCH":
        try:
            meta = load_patch_meta(root, item.name)
            search_id = str(meta.patch_id or "")
            summary = str((meta.manifest.get("patch") or {}).get("summary") or "")
            targets = [str(value) for value in list(meta.effective_targets)[:_PROTOCOL_SEARCH_TARGETS]]
        except Exception:
            pass

    projection: dict[str, object] = {
        "name": _bounded_search_text(item.name, _PROTOCOL_SEARCH_NAME_CHARS),
        "id": _bounded_search_text(search_id, _PROTOCOL_SEARCH_ID_CHARS),
        "summary": _bounded_search_text(summary, _PROTOCOL_SEARCH_SUMMARY_CHARS),
        "targets": [
            _bounded_search_text(value, _PROTOCOL_SEARCH_TARGET_CHARS)
            for value in targets
        ],
    }
    projection["text"] = "\n".join([
        str(projection["name"]),
        str(projection["id"]),
        str(projection["summary"]),
        *[str(value) for value in projection["targets"]],
    ])[:_PROTOCOL_SEARCH_TEXT_CHARS]
    cache[key] = projection
    return projection


def _selector_search_blob(root: Path, item: QueueItem, cache: dict[str, object]) -> str:
    key = "blob\x00" + item.name
    cached = cache.get(key)
    if isinstance(cached, str):
        return cached

    projection = _selector_search_projection(root, item, cache)
    # Preserve the historical terminal selector's kind/detail coverage. Native
    # cutover parity is intentionally defined for name/id/summary/targets only.
    parts = [
        projection["name"],
        str(item.kind).casefold(),
        str(item.detail).casefold(),
        projection["id"],
        projection["summary"],
        *projection["targets"],
    ]
    blob = "\n".join(str(value) for value in parts)
    cache[key] = blob
    return blob


def _filter_selector_items(root: Path, items: list[QueueItem], query: str, cache: dict[str, object]) -> list[QueueItem]:
    q = query.strip().casefold()
    if not q:
        return list(items)
    return [item for item in items if q in _selector_search_blob(root,item,cache)]


def _select_items_line(root: Path, items: list[QueueItem], initial_selection: str, *, show_history: bool = False, failed_group_names: set[str] | None = None):
    all_items = list(items)
    search_cache: dict[str, object] = {}
    selected = _initial_selected(items, initial_selection)
    failed_group_names = set(failed_group_names or ())
    while items:
        print("CHỌN CÔNG VIỆC SẼ CHẠY")
        last_group: str | None = None
        for i, item in enumerate(items, 1):
            group = "failed" if item.name in failed_group_names else "new"
            if failed_group_names and group != last_group:
                print("   last failed patch/collect:" if group == "failed" else "   New patch/collect:")
                last_group = group
            mark = "x" if i - 1 in selected else " "
            print(f"  [{mark}] {i}. [{_safe_display(item.kind)}] {_safe_display(item.name)}")
        if show_history:
            print("      H. [HISTORY] Xem lại lịch sử chạy gần đây")
        print("Nhập: 1,3-5 | /text=lọc | /=bỏ lọc | a=all PATCH | n=none | d <range>=xóa | i <số>=inspect | p <số>=preview | v <số>=validate | h=health | r=history | q=quit | Enter=xác nhận")
        raw_line, interrupted = _readline_or_interrupt()
        if interrupted:
            print("\nCancelled by Ctrl+C.")
            raise KeyboardInterrupt
        if raw_line == "":
            return None
        raw = raw_line.strip().lower()
        if raw in {"q", "quit"}:
            return None
        if raw.startswith("/"):
            query = raw_line.strip()[1:]
            filtered = _filter_selector_items(root, all_items, query, search_cache)
            if not filtered:
                print(f"Không có item khớp bộ lọc: {_safe_display(query)}")
                continue
            items[:] = filtered
            selected = _initial_selected(items, "none")
            print(f"FILTER: {_safe_display(query) if query else '[cleared]'} | {len(items)}/{len(all_items)} item")
            continue
        if raw in {"h", "health"}:
            rc = print_health(root, compact=False)
            print(f"TOOL HEALTH rc={rc}")
            continue
        if show_history and raw in {"r", "history"}:
            _history_browser(root)
            continue
        if raw in {"a", "all"}:
            patches = [item for item in items if item.kind == "PATCH"]
            if patches:
                return patches
            print("Không có PATCH để chọn tất cả; COLLECT phải chọn từng request một.")
            continue
        if raw in {"n", "none"}:
            selected.clear()
            continue
        if raw.startswith("i "):
            try:
                indexes = _parse_index_spec(raw[2:].strip(), len(items))
            except ValueError as exc:
                print(f"Inspect không hợp lệ: {_safe_display(str(exc))}")
                continue
            if len(indexes) != 1:
                print("Inspect yêu cầu đúng một PATCH index.")
                continue
            index = next(iter(indexes))
            try: sys.stdout.flush()
            except Exception: pass
            rc = _inspect_item(root, items[index])
            print(f"INSPECT rc={rc}")
            continue
        if raw.startswith("p "):
            try:
                indexes = _parse_index_spec(raw[2:].strip(), len(items))
            except ValueError as exc:
                print(f"Preview không hợp lệ: {_safe_display(str(exc))}")
                continue
            if len(indexes) != 1:
                print("Preview yêu cầu đúng một PATCH index.")
                continue
            index = next(iter(indexes))
            rc = _preview_item(root, items[index])
            print(f"PREVIEW rc={rc}")
            continue
        if raw.startswith("v "):
            try:
                indexes = _parse_index_spec(raw[2:].strip(), len(items))
            except ValueError as exc:
                print(f"Validate không hợp lệ: {_safe_display(str(exc))}")
                continue
            if len(indexes) != 1:
                print("Validate yêu cầu đúng một PATCH index.")
                continue
            index = next(iter(indexes))
            rc = _validate_item(root, items[index])
            print(f"VALIDATE rc={rc}")
            continue
        if raw.startswith("d "):
            try:
                indexes = _parse_index_spec(raw[2:].strip(), len(items))
            except ValueError as exc:
                print(f"Lựa chọn xóa không hợp lệ: {_safe_display(str(exc))}")
                continue
            if not indexes:
                print("Chưa chọn item để xóa.")
                continue
            names = ", ".join(_safe_display(items[i].name) for i in sorted(indexes))
            sys.stdout.write(f"Xóa vĩnh viễn {names}? [y/N]: ")
            sys.stdout.flush()
            confirm, interrupted = _readline_or_interrupt()
            if interrupted:
                print("\nCancelled by Ctrl+C.")
                raise KeyboardInterrupt
            if confirm == "" or confirm.strip().lower() != "y":
                print("Xóa đã hủy.")
                continue
            selected, _priorities, deleted, failures = _delete_indexes(root, items, selected, indexes)
            if deleted:
                all_items[:] = [x for x in all_items if x.name not in set(deleted)]
            for name in deleted:
                print(f"DELETED: patchs/{_safe_display(name)}")
            for detail in failures:
                print(f"DELETE FAILED: {_safe_display(detail)}", file=sys.stderr)
            continue
        if raw == "":
            if selected:
                chosen = [items[i] for i in sorted(selected)]
                error = _selection_contract_error(chosen)
                if error:
                    print(f"Lựa chọn không hợp lệ: {error}")
                    continue
                return chosen
            print("Chưa chọn item nào.")
            continue
        try:
            selected = _parse_index_spec(raw, len(items))
        except ValueError as exc:
            print(f"Lựa chọn không hợp lệ: {_safe_display(str(exc))}")
            continue
        if not selected:
            print("Chưa chọn item nào.")
            continue
        # A concrete number/range entry confirms the selection only when it
        # respects the COLLECT-exclusive contract.
        chosen = [items[i] for i in sorted(selected)]
        error = _selection_contract_error(chosen)
        if error:
            print(f"Lựa chọn không hợp lệ: {error}")
            continue
        return chosen
    return []


_PROTOCOL_ITEM_ACTIONS = {"inspect", "preview", "validate"}
_PROTOCOL_ACTION_OUTPUT_BYTES = 64 << 10


def _protocol_action_output(text: str) -> tuple[str, bool]:
    clean = _ANSI_RE.sub("", str(text)).replace("\r\n", "\n").replace("\r", "\n")
    filtered = "".join(
        ch for ch in clean
        if ch in {"\n", "\t"} or unicodedata.category(ch) != "Cc"
    )
    raw = filtered.encode("utf-8", errors="replace")
    if len(raw) <= _PROTOCOL_ACTION_OUTPUT_BYTES:
        return filtered, False
    marker = b"\n... [TaskDeck native action output truncated] ...\n"
    head_budget = max(0, _PROTOCOL_ACTION_OUTPUT_BYTES * 3 // 4 - len(marker))
    tail_budget = max(0, _PROTOCOL_ACTION_OUTPUT_BYTES - head_budget - len(marker))
    bounded = raw[:head_budget] + marker + raw[-tail_budget:]
    return bounded.decode("utf-8", errors="replace"), True


def _protocol_item_action(
    root: Path | None,
    writer,
    items: list[QueueItem],
    active_prompt_id: str,
    command: dict[str, object],
) -> None:
    payload = command.get("payload")
    if not isinstance(payload, dict):
        raise ValueError("item_action payload must be an object")
    prompt_id = str(payload.get("prompt_id") or "")
    action_id = str(payload.get("action_id") or "").strip()
    action = str(payload.get("action") or "").strip().lower()
    index = payload.get("index")
    if prompt_id != active_prompt_id:
        raise ValueError("item_action prompt_id does not match the active prompt")
    if not action_id or len(action_id) > 128:
        raise ValueError("item_action action_id is required and must be <=128 characters")
    if action not in _PROTOCOL_ITEM_ACTIONS:
        raise ValueError(f"unsupported item_action action: {action!r}")
    if isinstance(index, bool) or not isinstance(index, int) or index < 1 or index > len(items):
        raise ValueError("item_action index is out of range")
    item = items[index - 1]
    if root is None:
        raise ValueError("item_action project root is unavailable")
    if item.kind != "PATCH":
        writer.emit(
            "action_result",
            prompt_id=active_prompt_id,
            action_id=action_id,
            action=action,
            index=index,
            item_name=item.name,
            item_kind=item.kind,
            status="UNSUPPORTED",
            rc=2,
            timed_out=False,
            elapsed_seconds=0.0,
            output="Native inspect/preview/validate applies only to PATCH items.",
            output_truncated=False,
        )
        return

    started = time.monotonic()
    rc, output, timed_out = _run_runner_captured(
        root,
        _runner_command(root, action, item),
        timeout=1830,
    )
    bounded_output, truncated = _protocol_action_output(output)
    writer.emit(
        "action_result",
        prompt_id=active_prompt_id,
        action_id=action_id,
        action=action,
        index=index,
        item_name=item.name,
        item_kind=item.kind,
        status="PASS" if rc == 0 else ("TIMEOUT" if timed_out else "FAIL"),
        rc=int(rc),
        timed_out=bool(timed_out),
        elapsed_seconds=round(time.monotonic() - started, 3),
        output=bounded_output,
        output_truncated=truncated,
    )


def _protocol_queue_selection(
    items: list[QueueItem],
    initial_selection: str,
    failed_group_names: set[str] | None = None,
    *,
    root: Path | None = None,
) -> tuple[bool, list[QueueItem] | None]:
    """Handle the native queue selector while preserving Python-owned mutation policy.

    Queue delete is prompt-bound and reuses _delete_indexes(). After a successful
    delete, a fresh queue_snapshot and a new prompt are emitted so stale web
    indexes can never be submitted against the modified queue.
    """
    from python_patch_protocol import (
        ProtocolCommandError,
        emit_prompt,
        prompt_channels_from_env,
        prompt_response_from_command,
    )

    try:
        writer, reader = prompt_channels_from_env()
    except ProtocolCommandError:
        return False, None
    if writer is None or reader is None:
        return False, None

    failed_names = set(failed_group_names or ())
    selected = set(_initial_selected(items, initial_selection))
    priorities: dict[int, int] = {}

    def emit_queue_prompt() -> str:
        rows = [
            {
                "index": index,
                "name": item.name,
                "kind": item.kind,
                "detail": item.detail,
                "group": "failed" if item.name in failed_names else "new",
                "selectable": item.kind in {"PATCH", "COLLECT"},
            }
            for index, item in enumerate(items, 1)
        ]
        if root is not None:
            try:
                skipped_rows = protocol_queue_view(root).get("skipped")
            except Exception:
                skipped_rows = []
            if isinstance(skipped_rows, list):
                for offset, skipped in enumerate(skipped_rows, len(rows) + 1):
                    if not isinstance(skipped, dict):
                        continue
                    name = str(skipped.get("name") or "").strip()
                    if not name:
                        continue
                    rows.append({
                        "index": offset,
                        "name": name,
                        "kind": "SKIPPED",
                        "detail": str(skipped.get("reason") or "not runnable"),
                        "group": "skipped",
                        "selectable": False,
                    })
        return emit_prompt(
            writer,
            "queue_selection",
            title="Choose PATCH/COLLECT work",
            items=rows,
            initial_selected=sorted(index + 1 for index in selected),
            actions=["select", "cancel"],
            item_actions=sorted(_PROTOCOL_ITEM_ACTIONS),
            queue_actions=["delete"],
            constraints={
                "index_base": 1,
                "collect_exclusive": True,
                "collect_max": 1,
                "parallel_collect_processes": {
                    "strategy": "independent_processes",
                    "max": 16,
                },
                "patch_priority": {
                    "min": 0,
                    "max": 9,
                    "unprioritized_order": 10,
                    "response_field": "priorities",
                },
            },
        )

    try:
        prompt_id = emit_queue_prompt()
        while True:
            command = reader.read()
            if command is None:
                raise ProtocolCommandError("Patch protocol command channel closed while waiting for queue_selection")
            if command.get("command") == "item_action":
                try:
                    _protocol_item_action(root, writer, items, prompt_id, command)
                except (ValueError, TypeError) as exc:
                    writer.emit("error", phase="item_action", message=str(exc))
                continue
            if command.get("command") == "queue_delete":
                payload = command.get("payload")
                try:
                    if not isinstance(payload, dict):
                        raise ValueError("queue_delete payload must be an object")
                    if str(payload.get("prompt_id") or "") != prompt_id:
                        raise ValueError("queue_delete prompt_id does not match the active prompt")
                    mutation_id = str(payload.get("mutation_id") or "").strip()
                    if not mutation_id or len(mutation_id) > 128:
                        raise ValueError("queue_delete mutation_id is required and must be <=128 characters")
                    raw_index = payload.get("index")
                    if isinstance(raw_index, bool) or not isinstance(raw_index, int) or raw_index < 1:
                        raise ValueError("queue_delete index is out of range")
                    if root is None:
                        raise ValueError("queue_delete project root is unavailable")

                    if raw_index <= len(items):
                        victim = items[raw_index - 1]
                        selected, priorities, deleted, failures = _delete_indexes(
                            root, items, selected, {raw_index - 1}, priorities
                        )
                        deleted_ok = victim.name in deleted
                        item_name = victim.name
                        item_kind = victim.kind
                        message = f"Deleted {victim.name}" if deleted_ok else (failures[0] if failures else "Queue item was not deleted")
                        if deleted_ok:
                            failed_names.discard(victim.name)
                    else:
                        snapshot_before = protocol_queue_view(root)
                        skipped_rows = snapshot_before.get("skipped") if isinstance(snapshot_before, dict) else []
                        skipped_index = raw_index - len(items) - 1
                        if not isinstance(skipped_rows, list) or skipped_index < 0 or skipped_index >= len(skipped_rows):
                            raise ValueError("queue_delete skipped index is out of range")
                        skipped = skipped_rows[skipped_index]
                        if not isinstance(skipped, dict):
                            raise ValueError("queue_delete skipped item is invalid")
                        item_name = str(skipped.get("name") or "")
                        item_kind = "SKIPPED"
                        deleted_ok, message = _delete_protocol_skipped_candidate(root, item_name)

                    snapshot_after = protocol_queue_view(root)
                    skipped_after = snapshot_after.get("skipped") if isinstance(snapshot_after.get("skipped"), list) else []
                    remaining = len(items) + len(skipped_after)
                    writer.emit(
                        "queue_mutation_result",
                        prompt_id=prompt_id,
                        mutation_id=mutation_id,
                        action="delete",
                        index=raw_index,
                        item_name=item_name,
                        item_kind=item_kind,
                        status="PASS" if deleted_ok else "FAIL",
                        message=message,
                        remaining=remaining,
                    )
                    if not deleted_ok:
                        continue
                    try:
                        writer.emit("queue_snapshot", **snapshot_after)
                    except Exception as exc:
                        writer.emit("error", phase="queue_delete_refresh", message=f"{type(exc).__name__}: {exc}")
                    if not items and not skipped_after:
                        return True, []
                    prompt_id = emit_queue_prompt()
                except (ValueError, TypeError) as exc:
                    writer.emit("error", phase="queue_delete", message=str(exc))
                continue
            response = prompt_response_from_command(command, prompt_id)
            action = str(response.get("action") or "")
            if action == "cancel":
                return True, None
            if action != "select":
                raise ProtocolCommandError(f"unsupported queue_selection action: {action!r}")
            indexes = response.get("indexes")
            if not isinstance(indexes, list) or not indexes:
                raise ProtocolCommandError("queue_selection requires a non-empty indexes array")
            normalized: list[int] = []
            seen: set[int] = set()
            for raw in indexes:
                if isinstance(raw, bool) or not isinstance(raw, int):
                    raise ProtocolCommandError("queue_selection indexes must be integers")
                if raw < 1 or raw > len(items):
                    raise ProtocolCommandError(f"queue_selection index out of range: {raw}")
                if raw not in seen:
                    normalized.append(raw)
                    seen.add(raw)
            selected_indexes = {index - 1 for index in normalized}
            if any(items[i].kind not in {"PATCH", "COLLECT"} for i in selected_indexes):
                raise ProtocolCommandError(
                    "COLLECT INVALID is diagnostic-only. View/download its AI handoff; "
                    "do not execute or modify the source ZIP."
                )
            priorities = _protocol_selection_priorities(items, selected_indexes, response.get("priorities"))
            chosen = _ordered_selection(items, selected_indexes, priorities)
            contract_error = _selection_contract_error(chosen)
            if contract_error:
                raise ProtocolCommandError(contract_error)
            return True, chosen
    except (ProtocolCommandError, OSError, ValueError, TypeError):
        return False, None
    finally:
        writer.close()
        reader.close()


def select_items(root, items, *, initial_selection="none", selector_ui="auto", show_history: bool = False, failed_group_names: set[str] | None = None):
    if not items:
        if show_history and sys.stdin.isatty() and sys.stdout.isatty():
            _history_browser(root)
        return []
    # Full-screen controls support POSIX termios and native Windows msvcrt.
    use_posix_tty = (
        selector_ui != "line" and os.name != "nt" and termios is not None and tty is not None
        and sys.stdin.isatty() and sys.stdout.isatty()
    )
    use_windows_tty = (
        selector_ui != "line" and os.name == "nt" and msvcrt is not None
        and sys.stdin.isatty() and sys.stdout.isatty() and _enable_windows_vt()
    )
    if not (use_posix_tty or use_windows_tty):
        return _select_items_line(root, items, initial_selection, show_history=show_history, failed_group_names=failed_group_names)

    all_items = list(items)
    search_cache: dict[str,str] = {}
    fd = sys.stdin.fileno()
    old = termios.tcgetattr(fd) if use_posix_tty else None
    if use_posix_tty:
        tty.setcbreak(fd)
    cursor = 0
    selected = _initial_selected(items, initial_selection)
    priorities: dict[int, int] = {}
    rendered = 0
    if len(items) == 1:
        msg = "Một item duy nhất đã chọn sẵn; Enter để chạy."
    elif selected:
        msg = "Các item đã được chọn theo cấu hình; Enter để chạy."
    else:
        msg = ""
    delete = False
    try:
        while items or show_history:
            total_rows = len(items) + (1 if show_history else 0)
            cursor = min(cursor, max(0, total_rows - 1))
            rendered = _render(items, cursor, selected, priorities, msg, rendered, show_history=show_history, failed_group_names=failed_group_names)
            msg = ""
            key = _read_key(fd) if use_posix_tty else _read_key_windows()
            if key == "\x03":
                raise KeyboardInterrupt
            if key in {"q", "ESC"}:
                return None
            if delete:
                delete = False
                if key != "y":
                    msg = "Xóa đã hủy."
                    continue
                victim = items[cursor]
                selected, priorities, deleted, failures = _delete_indexes(
                    root, items, selected, {cursor}, priorities
                )
                if failures:
                    msg = f"Xóa thất bại: {failures[0]}"
                elif deleted and len(items) == 1:
                    msg = "Còn một item; đã chọn sẵn. Enter để chạy."
                elif deleted and not items:
                    msg = "Queue đã trống sau khi xóa."
                elif deleted:
                    msg = f"Đã xóa {deleted[0]}."
                if deleted:
                    all_items[:] = [x for x in all_items if x.name not in set(deleted)]
                cursor = min(cursor, max(0, len(items) - 1))
                continue
            if key == "UP":
                cursor = (cursor - 1) % total_rows
                continue
            elif key == "DOWN":
                cursor = (cursor + 1) % total_rows
                continue
            on_history = bool(show_history and cursor == len(items))
            if on_history and key == "ENTER":
                if use_posix_tty:
                    termios.tcsetattr(fd, termios.TCSADRAIN, old)
                sys.stdout.write("\r\x1b[2K\n"); sys.stdout.flush()
                _history_browser(root)
                if use_posix_tty:
                    tty.setcbreak(fd)
                rendered = 0
                cursor = 0 if items else len(items)
                msg = "Đã quay lại queue; HISTORY vẫn có thể mở lại bằng Enter."
                continue
            if on_history and (key == "SPACE" or key in {str(i) for i in range(10)} or key in {"d", "i", "p", "v"}):
                msg = "HISTORY: nhấn Enter để xem lịch sử; mục này không phải PATCH/COLLECT."
                continue
            if key == "SPACE":
                current = items[cursor]
                if current.kind.startswith("COLLECT"):
                    if selected == {cursor}:
                        selected.clear()
                    else:
                        selected = {cursor}
                    priorities.clear()
                    msg = "COLLECT chạy độc lập: chỉ request này được chọn." if selected else "Đã bỏ chọn COLLECT."
                else:
                    # Selecting PATCH while a COLLECT is selected switches the
                    # invocation back to PATCH mode instead of creating a mixed
                    # invalid selection.
                    collect_index = _selected_collect_index(items, selected)
                    if collect_index is not None:
                        selected.clear(); priorities.clear()
                    if cursor in priorities:
                        priorities.pop(cursor, None)
                        selected.add(cursor)
                    elif cursor in selected:
                        selected.remove(cursor)
                    else:
                        selected.add(cursor)
            elif key in {str(i) for i in range(10)}:
                current = items[cursor]
                if current.kind != "PATCH":
                    msg = "COLLECT không dùng priority 0-9; dùng Space để chọn riêng request này."
                else:
                    if _selected_collect_index(items, selected) is not None:
                        selected.clear(); priorities.clear()
                    selected.add(cursor)
                    priorities[cursor] = int(key)
                    msg = f"Ưu tiên {key}: {_safe_display(current.name)}"
            elif key == "a":
                selected = {i for i, item in enumerate(items) if item.kind == "PATCH"}
                priorities.clear()
                if not selected:
                    msg = "Không có PATCH để chọn tất cả; COLLECT phải chọn từng request một."
            elif key == "n":
                selected.clear()
                priorities.clear()
            elif key == "/":
                if use_posix_tty:
                    termios.tcsetattr(fd, termios.TCSADRAIN, old)
                sys.stdout.write("\nBộ lọc (tên/id/summary/target; Enter trống để bỏ lọc): "); sys.stdout.flush()
                try:
                    query = sys.stdin.readline().rstrip("\r\n")
                except KeyboardInterrupt:
                    query = ""
                filtered = _filter_selector_items(root, all_items, query, search_cache)
                if use_posix_tty:
                    tty.setcbreak(fd)
                rendered = 0
                if filtered:
                    items[:] = filtered
                    selected = _initial_selected(items, "none")
                    priorities.clear(); cursor = 0
                    msg = f"FILTER: {query if query else '[cleared]'} | {len(items)}/{len(all_items)} item"
                else:
                    msg = f"Không có item khớp: {query}"
            elif key == "d":
                delete = True
                msg = f"Xóa {_safe_display(items[cursor].name)}? y để xác nhận"
            elif key == "i":
                # Temporarily restore canonical terminal mode while the inspect
                # subprocess prints its preflight report. Inspect never changes
                # selection and never executes the PATCH payload.
                if use_posix_tty:
                    termios.tcsetattr(fd, termios.TCSADRAIN, old)
                sys.stdout.write("\n--- PATCH INSPECT / DRY-RUN ---\n"); sys.stdout.flush()
                rc = _inspect_item(root, items[cursor])
                print("--- END INSPECT ---")
                if use_posix_tty:
                    tty.setcbreak(fd)
                rendered = 0
                msg = f"Inspect {'PASS' if rc == 0 else 'FAIL'} rc={rc}; selection unchanged."
            elif key == "p":
                if use_posix_tty:
                    termios.tcsetattr(fd, termios.TCSADRAIN, old)
                sys.stdout.write("\n--- PATCH PREVIEW DIFF ---\n"); sys.stdout.flush()
                rc = _preview_item(root, items[cursor])
                print("--- END PREVIEW ---")
                if use_posix_tty:
                    tty.setcbreak(fd)
                rendered = 0
                msg = f"Preview {'PASS' if rc == 0 else 'FAIL'} rc={rc}; project unchanged."
            elif key == "v":
                if use_posix_tty:
                    termios.tcsetattr(fd, termios.TCSADRAIN, old)
                sys.stdout.write("\n--- PATCH VALIDATE ---\n"); sys.stdout.flush()
                rc = _validate_item(root, items[cursor])
                print("--- END VALIDATE ---")
                if use_posix_tty:
                    tty.setcbreak(fd)
                rendered = 0
                msg = f"Validate {'PASS' if rc == 0 else 'FAIL'} rc={rc}; selection unchanged."
            elif key == "h":
                # Health is a read-only self-audit of the installed tool. It
                # never changes queue selection or project source.
                if use_posix_tty:
                    termios.tcsetattr(fd, termios.TCSADRAIN, old)
                sys.stdout.write("\n--- TOOL HEALTH / SELF-AUDIT ---\n"); sys.stdout.flush()
                rc = print_health(root, compact=False)
                print("--- END TOOL HEALTH ---")
                if use_posix_tty:
                    tty.setcbreak(fd)
                rendered = 0
                msg = f"Tool health {'PASS' if rc == 0 else 'FAIL'} rc={rc}; selection unchanged."
            elif key == "ENTER":
                if selected:
                    chosen = _ordered_selection(items, selected, priorities)
                    error = _selection_contract_error(chosen)
                    if error:
                        msg = error
                        continue
                    return chosen
                msg = "Chưa chọn item nào."
    finally:
        if use_posix_tty:
            try:
                termios.tcsetattr(fd, termios.TCSADRAIN, old)
            except Exception:
                pass
        sys.stdout.write("\r\x1b[2K")
        sys.stdout.flush()
    return []


def _resolve_explicit_selection(
    root: Path, items: list[QueueItem], *, patch_specs: list[str] | None = None,
    select_all: bool = False, select_spec: str | None = None,
) -> list[QueueItem] | None:
    """Resolve historical/non-interactive selector flags against the current runnable queue.

    This is deliberately semantic rather than launcher-only compatibility: the
    dispatcher itself must understand the selection so future launcher refactors
    cannot silently preserve a flag while dropping its behavior.
    """
    patch_specs = list(patch_specs or [])
    modes = int(bool(patch_specs)) + int(bool(select_all)) + int(select_spec is not None)
    if modes == 0:
        return None
    if modes > 1:
        raise ValueError("use only one explicit selection mode: repeated --patch, --all/-a, or --select")
    if select_all:
        chosen = [item for item in items if item.kind == "PATCH"]
        if not chosen and items:
            raise ValueError("--all selects PATCH packages only; current queue has no runnable PATCH")
        return chosen
    if select_spec is not None:
        text = str(select_spec).strip().lower()
        if text in {"a", "all", "*"}:
            chosen = list(items)
        else:
            indexes = _parse_index_spec(text, len(items))
            chosen = [item for i, item in enumerate(items) if i in indexes]
        err = _selection_contract_error(chosen)
        if err:
            raise ValueError(err)
        return chosen

    by_name = {item.name: item for item in items}
    chosen: list[QueueItem] = []
    seen: set[str] = set()
    for raw in patch_specs:
        spec = str(raw).strip()
        item = None
        if spec.isdigit():
            idx = int(spec)
            if 1 <= idx <= len(items):
                item = items[idx - 1]
        if item is None:
            normalized = spec.replace("\\", "/")
            if normalized.startswith("patchs/"):
                normalized = normalized.split("/", 1)[1]
            item = by_name.get(Path(normalized).name if "/" in normalized else normalized)
        if item is None:
            raise ValueError(f"explicit --patch target is not runnable in current queue: {spec}")
        if item.kind != "PATCH":
            raise ValueError(f"--patch accepts PATCH packages only: {item.name}")
        if item.name not in seen:
            chosen.append(item); seen.add(item.name)
    return chosen


def _configured_auto_selection(root: Path, items: list[QueueItem], cfg: dict):
    mode = cfg.get("selection", "prompt")
    if mode == "prompt":
        return None
    if not cfg.get("non_interactive_confirmed", False):
        print(
            f"[PTV v{VERSION} WARNING] zero_argument.selection={mode!r} is not "
            "confirmed; falling back to prompt"
        )
        return None
    # The documented automation predates unified COLLECT routing. Do not make
    # a pre-existing PATCH automation setting start COLLECT jobs implicitly.
    if any(item.kind != "PATCH" for item in items):
        print(
            f"[PTV v{VERSION} WARNING] automatic selection is limited to a "
            "PATCH-only queue; mixed PATCH/COLLECT queue requires confirmation"
        )
        return None
    if mode == "all":
        return list(items)
    if mode == "first":
        return [items[0]]
    if mode == "newest":
        try:
            newest = max(items, key=lambda item: (native_queue_package(root, item.name)).stat().st_mtime_ns)
        except OSError as exc:
            print(
                f"[PTV v{VERSION} WARNING] newest selection failed ({type(exc).__name__}); "
                "falling back to prompt"
            )
            return None
        return [newest]
    return None


def _normalize_subprocess_rc(rc: int) -> int:
    """Map signal-style negative subprocess return codes to shell convention."""
    value = int(rc)
    return 128 + abs(value) if value < 0 else value


def _failure_relation_targets(row: dict[str, object] | None) -> set[str]:
    """Best-effort declared/observed target set for unresolved-failure relation checks."""
    if not isinstance(row, dict):
        return set()
    out: set[str] = set()
    pr = row.get("patch_result") if isinstance(row.get("patch_result"), dict) else {}
    pre = pr.get("preflight") if isinstance(pr.get("preflight"), dict) else {}
    for value in pre.get("target_paths") if isinstance(pre.get("target_paths"), list) else []:
        if isinstance(value, str) and value:
            out.add(value)
    diag = pr.get("diagnosis") if isinstance(pr.get("diagnosis"), dict) else {}
    for value in diag.get("affected_paths") if isinstance(diag.get("affected_paths"), list) else []:
        if isinstance(value, str) and value:
            out.add(value)
    partial = pr.get("partial_modification") if isinstance(pr.get("partial_modification"), dict) else {}
    for value in partial.get("changed_paths") if isinstance(partial.get("changed_paths"), list) else []:
        if isinstance(value, str) and value:
            out.add(value)
    return out


def _agent_retired_predecessor_for_plan(root: Path, row: dict[str, object], previous: dict[str, object] | None) -> bool:
    """Do not resurrect an exact, natively retired predecessor from LAST_RUN.

    This is queue lifecycle only, not rollback or source-integrity evidence.
    Require the native registry receipt, matching run (when LAST_RUN supplied
    the row), absent queue input, and the exact immutable archive. Unknown,
    requeued/rolled-back, mismatched and unresolved records remain constraints.
    """
    kind, _, digest, name = _failure_identity(row)
    if (kind != "PATCH" or not re.fullmatch(r"[0-9a-f]{64}", digest)
            or not name.startswith("PATCH_CLEAR_TEXT_")
            or not re.fullmatch(r"[A-Za-z0-9_.-]+\.zip", name)
            or row.get("batch_rolled_back") or row.get("requeued_as")):
        return False
    try:
        registry = _unresolved_registry_path(root)
        if registry.is_symlink() or not registry.is_file() or registry.stat().st_size > 8 * 1024 * 1024:
            return False
        data = _load_json(registry)
        if not isinstance(data, dict) or data.get("format") != "python-patch-tool-unresolved-failures" or data.get("format_version") != 1 or not isinstance(data.get("entries"), list):
            return False
        matches = [entry for entry in data["entries"] if isinstance(entry, dict)
                   and isinstance(entry.get("row"), dict)
                   and _failure_identity(entry["row"]) == _failure_identity(row)]
        # Several completed attempts can share immutable package bytes.
        # Only a unique exact run is evidence for this predecessor. Every
        # other attempt must already have a clean retirement; an unresolved
        # newer attempt or transaction recovery remains a constraint.
        previous_run = previous.get("run_id") if isinstance(previous, dict) and row in _failed_recovery_rows(previous) else None
        exact = [entry for entry in matches if previous_run and entry.get("last_run_id") == previous_run]
        if len(exact) != 1:
            return False
        entry = exact[0]
        if any(other is not entry and (
                other.get("resolved") is not True
                or other.get("resolution") != "agent_retired_failed_queue_item"
                or not other.get("last_run_id")
                or other["row"].get("batch_rolled_back") or other["row"].get("requeued_as"))
                for other in matches):
            return False
        if (entry.get("resolved") is not True or entry.get("resolution") != "agent_retired_failed_queue_item"
                or not entry.get("last_run_id") or entry["row"].get("status") not in {"FAIL", "PREFLIGHT_FAIL", "INCOMPLETE"}
                or entry["row"].get("batch_rolled_back") or entry["row"].get("requeued_as")):
            return False
        if isinstance(previous, dict) and row in _failed_recovery_rows(previous) and previous.get("run_id") != entry["last_run_id"]:
            return False
        queue = root / "patchs"
        ignore = queue / "ignore"
        source = queue / name
        archive = ignore / ("agent-failed-" + digest + ".zip")
        if (queue.is_symlink() or ignore.is_symlink() or not queue.is_dir() or not ignore.is_dir()
                or source.exists() or source.is_symlink()
                or archive.is_symlink() or not archive.is_file() or archive.stat().st_size > 2 * 1024 * 1024):
            return False
        return _sha256_file(archive) == digest
    except (OSError, ValueError, TypeError):
        return False


def _bind_single_planner_failure(root: Path, chosen: list[QueueItem], details: list[dict[str, object]], observed_meta: dict[str, PatchMeta]) -> None:
    """Bind a pre-execution refusal to bytes actually read by the planner.

    Never hash a fresh replacement to retroactively establish an execution.
    Multi-item refusal attribution is intentionally unchanged: the first row
    does not necessarily identify which member caused a batch-wide failure.
    """
    if len(chosen) != 1 or len(details) != 1:
        return
    item, row = chosen[0], details[0]
    meta = observed_meta.get(item.name)
    if (item.kind != "PATCH" or row.get("name") != item.name
            or row.get("status") != "PREFLIGHT_FAIL" or meta is None
            or not re.fullmatch(r"[0-9a-f]{64}", meta.package_sha256 or "")):
        return
    try:
        if stable_package_sha256(native_queue_package(root, item.name)) != meta.package_sha256:
            return
    except (OSError, BatchPlanError):
        return
    diagnosis = row.get("diagnosis")
    if not isinstance(diagnosis, dict):
        return
    row["patch_result"] = {
        "patch_sha256": meta.package_sha256,
        "manifest_patch": {"id": meta.patch_id},
        "stage": "batch_plan",
        "diagnosis": dict(diagnosis),
        "preflight": {"target_paths": list(meta.effective_targets)},
        "partial_modification": {"detected": False},
    }


def _build_batch_plan(root: Path, chosen: list[QueueItem], available: list[QueueItem], previous: dict[str, object] | None, *, observed_meta: dict[str, PatchMeta] | None = None):
    """Resolve explicit dependencies and unresolved-predecessor actions.

    Cross-run failure constraints are relation-based, not position-based: an
    unrelated first PATCH must not be forced to handle a failure that only a
    later successor depends on/overlaps, and a related later successor must not
    be able to bypass ``batch.previous_failure`` merely because it is not first.

    The manifest currently has a singular ``batch.previous_failure`` contract.
    Therefore if one selected batch is related to more than one unresolved
    predecessor, fail closed and require the operator to resolve/retry those
    failures through SMART RESUME before running the successor batch.
    """
    if any(item.kind != "PATCH" for item in chosen):
        return list(chosen), {}, None
    work = list(chosen)
    by_name = {item.name: item for item in available if item.kind == "PATCH"}
    selected_names = {x.name for x in work}
    previous_action = None

    # Load selected metadata once for relation checks before any predecessor is
    # inserted into the work list.
    initial_meta: dict[str, PatchMeta] = {}
    for item in work:
        meta = load_patch_meta(root, item.name)
        initial_meta[item.name] = meta
        if observed_meta is not None:
            observed_meta[item.name] = meta
    related_contexts: list[dict[str, object]] = []
    private_binding = _private_successor_binding(root)
    private_runtime = exact_agent_runtime_queue(root)
    private_matched = False
    if private_binding is not None:
        registry = _unresolved_registry_path(root)
        if registry.is_symlink() or not registry.is_file() or registry.stat().st_size > 8 * 1024 * 1024:
            raise BatchPlanError("private predecessor registry unavailable", kind="private_predecessor_review_required")
        _private_successor_entry(_load_unresolved_registry(root)["entries"], private_binding)
    for failed_row in _merged_failed_recovery_rows(root, previous):
        if _agent_retired_predecessor_for_plan(root, failed_row, previous):
            continue
        _failed_kind, failed_id, _failed_sha, failed_name = _failure_identity(failed_row)
        if not failed_name:
            continue
        bound_failed = _bind_recovery_queue_row(root, failed_row)
        failed_queue_name = str(bound_failed.get("_recovery_queue_name")) if isinstance(bound_failed, dict) and bound_failed.get("_recovery_queue_name") else None
        failed_selected_name = failed_queue_name or failed_name
        # Selecting the exact failed/requeued package is an explicit retry and
        # does not require a successor declaration for that same predecessor.
        if failed_selected_name in selected_names:
            continue

        failed_targets = _failure_relation_targets(failed_row)
        # Prefer package metadata when the exact replay bytes are still queued;
        # this preserves target relation even for early preflight failures whose
        # structured result did not yet populate preflight.target_paths.
        if failed_queue_name and (root / "patchs" / failed_queue_name).is_file():
            try:
                failed_targets.update(load_patch_meta(root, failed_queue_name).effective_targets)
            except Exception:
                pass

        related: list[tuple[int, PatchMeta]] = []
        for idx, item in enumerate(work):
            meta = initial_meta[item.name]
            dependency_related = bool(failed_id and failed_id in meta.depends_on)
            target_related = bool(failed_targets and failed_targets.intersection(meta.effective_targets))
            declared_prev = meta.previous_failure if isinstance(meta.previous_failure, dict) else {}
            declared_id = str(declared_prev.get("patch_id") or "")
            declared_file = str(declared_prev.get("patch_file") or "")
            declaration_related = bool(
                (failed_id and declared_id and declared_id == failed_id)
                or (declared_file and declared_file == failed_name)
            )
            if dependency_related or target_related or declaration_related:
                related.append((idx, meta))
        if related:
            if _agent_private_queue_name(failed_name) or _agent_private_queue_name(failed_queue_name):
                if (private_binding is not None and len(work) == 1 and len(related) == 1 and not private_matched
                        and failed_name == private_binding["predecessor_name"]
                        and _failed_sha == private_binding["predecessor_sha256"]
                        and work[0].name == private_binding["successor_name"]
                        and initial_meta[work[0].name].package_sha256 == private_binding["successor_sha256"]):
                    declaration = validate_previous_failure_declaration(initial_meta[work[0].name], failed_name, failed_id or None)
                    if declaration.get("action") == "delete" and initial_meta[work[0].name].previous_failure.get("patch_file") == failed_name:
                        private_matched = True
                        continue
                raise BatchPlanError("Related private Agent predecessor requires owner-bound recovery", kind="private_predecessor_review_required")
            if private_runtime is not None:
                raise BatchPlanError("private successor cannot mutate or replay another predecessor", kind="private_predecessor_review_required")
            related_contexts.append({
                "failed_row": failed_row,
                "bound_failed": bound_failed,
                "failed_name": failed_name,
                "failed_id": failed_id or None,
                "failed_queue_name": failed_queue_name,
                "failed_targets": failed_targets,
                "related": related,
            })

    if private_binding is not None and not private_matched:
        raise BatchPlanError("approved private predecessor no longer matches planner", kind="private_predecessor_review_required")

    if len(related_contexts) > 1:
        names = ", ".join(str(x.get("failed_name") or "?") for x in related_contexts)
        raise BatchPlanError(
            "selected PATCHes are related to multiple unresolved failed PATCHes; "
            f"resolve/retry them with SMART RESUME first: {names}",
            kind="multiple_previous_failures_action_required",
        )

    failed_queue_name = None
    if related_contexts:
        ctx = related_contexts[0]
        failed_name = str(ctx["failed_name"])
        failed_id = str(ctx.get("failed_id") or "") or None
        failed_queue_name = str(ctx.get("failed_queue_name") or "") or None
        bound_failed = ctx.get("bound_failed") if isinstance(ctx.get("bound_failed"), dict) else None
        # The earliest related successor owns the singular previous_failure
        # decision for this predecessor.  Unrelated PATCHes before it remain
        # completely independent.
        related = ctx["related"]
        successor_meta = sorted(related, key=lambda x: x[0])[0][1]
        previous_action = validate_previous_failure_declaration(successor_meta, failed_name, failed_id)
        previous_action["successor_file"] = successor_meta.name
        previous_action["queue_file"] = failed_queue_name or failed_name
        expected_sha = _recovery_row_expected_sha(bound_failed or ctx["failed_row"])
        if expected_sha:
            previous_action["patch_sha256"] = expected_sha
        action = str(previous_action.get("action"))
        if action == "block":
            raise BatchPlanError(
                f"{successor_meta.name} explicitly blocks while failed predecessor {failed_name} is unresolved",
                kind="previous_failure_blocked",
            )
        if action in {"retry_before", "run_after"}:
            if not failed_queue_name:
                raise BatchPlanError(
                    f"previous failed PATCH is unavailable for {action}: {failed_name}",
                    kind="previous_failure_missing",
                )
            failed_item = by_name.get(failed_queue_name) or QueueItem(failed_queue_name, "PATCH")
            if not (root / "patchs" / failed_queue_name).is_file():
                raise BatchPlanError(
                    f"previous failed PATCH is unavailable for {action}: {failed_queue_name}",
                    kind="previous_failure_missing",
                )
            successor_index = next(i for i,x in enumerate(work) if x.name == successor_meta.name)
            if action == "retry_before":
                work.insert(successor_index, failed_item)
            else:
                work.insert(successor_index + 1, failed_item)

    metas = [load_patch_meta(root, item.name) for item in work]
    ordered_metas = topo_order(metas)
    item_by_name = {item.name: item for item in work}
    ordered = [item_by_name[m.name] for m in ordered_metas]

    # Explicit run_after is stronger than ordinary stable order. It is only
    # allowed when dependency declarations do not force the opposite order.
    if previous_action and previous_action.get("action") == "run_after" and failed_queue_name:
        failed_meta = next((m for m in ordered_metas if m.name == failed_queue_name), None)
        successor_file = str(previous_action.get("successor_file") or "")
        successor_meta = next((m for m in ordered_metas if m.name == successor_file), None)
        if failed_meta and successor_meta:
            if failed_meta.patch_id in successor_meta.depends_on:
                raise BatchPlanError(
                    f"run_after conflicts with depends_on: {successor_meta.name} depends on {failed_meta.patch_id}",
                    kind="previous_failure_action_conflict",
                )
            # Move the failed replay immediately after its declaring successor
            # while keeping all other stable-topological order intact.
            ordered = [x for x in ordered if x.name != failed_queue_name]
            pos = next((i for i,x in enumerate(ordered) if x.name == successor_file), len(ordered)-1)
            ordered.insert(pos + 1, item_by_name[failed_queue_name])
            ordered_metas = [m for m in ordered_metas if m.name != failed_queue_name]
            mpos = next((i for i,m in enumerate(ordered_metas) if m.name == successor_file), len(ordered_metas)-1)
            ordered_metas.insert(mpos + 1, failed_meta)
    meta_map = {m.name: m for m in ordered_metas}
    return ordered, meta_map, previous_action

def _batch_preflight(root: Path, chosen: list[QueueItem], metas: dict[str, PatchMeta], *, run_id: str, transaction_policy: str):
    """Validate every selected package before the first source write.

    Dependent PATCHes may legitimately describe the post-dependency source.
    For those only, SOURCE_DRIFT is recorded as DEFERRED_AFTER_DEPENDENCY; the
    normal runner still performs the full source preflight immediately before
    execution. Schema/package/tool failures are never deferred.
    """
    run_dir = _batch_run_dir(root, run_id)
    out_dir = run_dir / "preflight"
    out_dir.mkdir(parents=True, exist_ok=True)
    rows: list[dict[str, object]] = []
    tx_issues = transaction_compatibility([metas[x.name] for x in chosen if x.name in metas], transaction_policy)
    if tx_issues:
        for issue in tx_issues:
            rows.append({"status": "FAIL", "classification": "BATCH_TRANSACTION_INVALID", "message": issue})
        return False, rows
    ok = True
    for index, item in enumerate(chosen, 1):
        if item.kind != "PATCH":
            continue
        meta = metas[item.name]
        log_path = out_dir / f"{index:03d}_{_safe_slug(item.name,96)}.log"
        result_path = out_dir / f"{index:03d}_{_safe_slug(item.name,96)}.result.json"
        env = os.environ.copy()
        env["PTV_PATCH_RESULT_FILE"] = str(result_path)
        if exact_agent_runtime_queue(root) is not None:
            env["PTV_PRIVATE_PREFLIGHT_RESULT"] = str(result_path)
            env["PTV_PRIVATE_RESULT_NONCE"] = os.urandom(24).hex()
        env["PYTHONDONTWRITEBYTECODE"] = "1"
        try:
            validate_rc, text, validate_timed_out = _run_runner_captured(
                root, _runner_command(root, "validate", item), env=env, timeout=120
            )
            cp = object()  # sentinel: the runner started and returned a classified result
        except Exception as exc:
            cp = None
            validate_rc = 2
            validate_timed_out = False
            text = f"TOOL_ERROR: {type(exc).__name__}: {exc}\n"
        log_path.write_text(text, encoding="utf-8", errors="replace")
        patch_result = None
        if result_path.is_file() and not result_path.is_symlink():
            try:
                value = json.loads(result_path.read_text(encoding="utf-8"))
                if isinstance(value, dict): patch_result = value
            except Exception:
                patch_result = None
        rc = 2 if cp is None else int(validate_rc)
        if exact_agent_runtime_queue(root) is not None:
            if (not isinstance(patch_result, dict)
                    or patch_result.pop("private_result_nonce", None) != env["PTV_PRIVATE_RESULT_NONCE"]
                    or patch_result.get("patch_file") != item.name
                    or patch_result.get("patch_sha256") != meta.package_sha256
                    or patch_result.get("rc") != rc
                    or patch_result.get("status") != ("PASS" if rc == 0 else "FAIL")):
                raise QueueSafetyError("private read-only preflight result unconfirmed")
        classification = "READY_TO_APPLY" if rc == 0 else ("TOOL_ERROR" if validate_timed_out else "UNKNOWN")
        for candidate in ("PATCH_INVALID", "SOURCE_DRIFT", "TOOL_ERROR", "READY_TO_APPLY"):
            if candidate in text:
                classification = candidate
                break
        deferred = bool(rc != 0 and classification == "SOURCE_DRIFT" and meta.depends_on)
        status = "DEFERRED_AFTER_DEPENDENCY" if deferred else ("PASS" if rc == 0 else "FAIL")
        if status == "FAIL": ok = False
        if isinstance(patch_result, dict):
            # The planner already parsed the manifest, so preserve its PATCH/recovery
            # metadata even when read-only preflight fails before runner returns it.
            if not isinstance(patch_result.get("manifest_patch"), dict):
                patch_result["manifest_patch"] = meta.manifest.get("patch") if isinstance(meta.manifest.get("patch"), dict) else None
            if patch_result.get("recovery") is None and isinstance(meta.manifest.get("recovery"), dict):
                patch_result["recovery"] = meta.manifest.get("recovery")
        rows.append({
            "name": item.name, "patch_id": meta.patch_id, "status": status,
            "classification": classification, "rc": rc,
            "log_path": _artifact_reference(root, log_path),
            "result_path": _artifact_reference(root, result_path) if result_path.is_file() else None,
            "patch_result": patch_result,
            "depends_on": list(meta.depends_on),
        })
    return ok, rows


def _materialize_batch_preflight_failure(
    root: Path,
    item: QueueItem,
    row: dict[str, object] | None,
) -> dict[str, object]:
    """Create the normal recovery artifacts for one read-only PATCH preflight failure.

    The failure is item-local: no payload has executed and the project is unchanged.
    Capturing the handoff here (before any independent PATCH writes source) preserves
    the exact diagnostic/source state that caused the preflight rejection.
    """
    row = row or {}
    patch_result = row.get("patch_result") if isinstance(row.get("patch_result"), dict) else None
    if patch_result is None:
        kind = str(row.get("classification") or "batch_preflight_failed").lower()
        patch_path = native_queue_package(root, item.name)
        patch_result = {
            "format": "python-patch-tool-patch-result", "format_version": 1, "tool_version": VERSION,
            "patch_file": item.name,
            "patch_sha256": _sha256_file(patch_path) if patch_path.is_file() and not patch_path.is_symlink() else None,
            "status": "FAIL", "rc": 2, "stage": "preflight",
            "diagnosis": {"kind": kind, "message": "batch preflight rejected PATCH", "affected_paths": []},
            "partial_modification": {"detected": False, "changed_paths": [], "evidence": "read_only_batch_preflight"},
        }
    diagnosis = patch_result.get("diagnosis") if isinstance(patch_result.get("diagnosis"), dict) else {
        "kind": str(row.get("classification") or "batch_preflight_failed"),
        "message": "batch preflight rejected PATCH",
        "affected_paths": [],
    }
    recovery_request = None  # FAIL_HANDOFF already snapshots current source; no auto COLLECT
    log_text = ""
    detail_log_path = None
    if isinstance(row.get("log_path"), str):
        detail_log_path = _run_evidence_root(root) / str(row["log_path"])
        try:
            log_text = detail_log_path.read_text(encoding="utf-8", errors="replace")
        except OSError:
            log_text = ""
    fail_handoff = _create_fail_handoff(
        root, item, 2, log_text, patch_result, recovery_request,
        detail_log_path=detail_log_path,
    )
    detail: dict[str, object] = {
        "name": item.name, "kind": item.kind, "status": "PREFLIGHT_FAIL", "rc": 2,
        "diagnosis": diagnosis, "patch_result": patch_result,
        "preflight_log_path": row.get("log_path"),
        "recovery_collect_request": recovery_request.relative_to(root).as_posix() if recovery_request is not None else None,
        "fail_handoff": _artifact_reference(root, fail_handoff) if fail_handoff is not None else None,
        "output_tail": _bounded_failure_output_tail(log_text),
        "continue_decision": {"allowed": True, "reason": "read_only_preflight_failure_project_unchanged"},
    }
    row["recovery_collect_request"] = detail["recovery_collect_request"]
    row["fail_handoff"] = detail["fail_handoff"]
    _emit_detail_artifacts(root, item, detail)
    return detail


def _safe_to_continue_after_failure(detail: dict[str, object]) -> tuple[bool, str]:
    """Return whether unrelated PATCHes may continue after this failure.

    v6.17.5 defaults to continuation for independent work. Only an operator
    interruption or an uncontained/unknown source mutation is a global stop.
    Dependency/target relationships are handled per successor in execute_items.
    """
    if int(detail.get("rc") or 0) == 130:
        return False, "interrupted"
    result = detail.get("patch_result") if isinstance(detail.get("patch_result"), dict) else {}
    diagnosis = result.get("diagnosis") if isinstance(result.get("diagnosis"), dict) else {}
    kind = str(diagnosis.get("kind") or "")
    rollback = result.get("rollback") if isinstance(result.get("rollback"), dict) else None
    partial = result.get("partial_modification") if isinstance(result.get("partial_modification"), dict) else {}
    on_failure = result.get("on_failure") if isinstance(result.get("on_failure"), dict) else None
    # Failure-only commands run after rollback and may themselves modify the
    # project.  Their final state therefore has precedence over an earlier
    # rollback PASS when deciding whether unrelated PATCHes may continue.
    if on_failure is not None:
        if str(on_failure.get("status") or "") != "PASS" or int(on_failure.get("rc") or 0) != 0:
            return False, "on_failure_commands_failed_or_incomplete"
        if partial.get("detected") is False:
            return True, "on_failure_commands_passed_project_unchanged"
        return False, "on_failure_commands_left_partial_or_unknown_state"
    if rollback is not None and rollback.get("status") == "PASS":
        return True, "per_patch_rollback_restored"
    if kind in {"rollback_failed", "rollback_incomplete", "rollback_snapshot_race"}:
        return False, kind
    if partial.get("detected") is False:
        return True, "failure_contained_project_unchanged"
    return False, "unsafe_partial_or_unknown_state"


def _apply_previous_failure_action(root: Path, action: dict[str, object] | None) -> dict[str, object] | None:
    if not action or action.get("action") != "delete":
        return action
    logical_name = str(action.get("patch_file") or "")
    queue_name = str(action.get("queue_file") or logical_name)
    if not queue_name or Path(queue_name).name != queue_name:
        action["result"] = "identity_invalid"
        return action
    if _agent_private_queue_name(queue_name):
        action["result"] = "private_predecessor_review_required"
        return action
    src = root / "patchs" / queue_name
    if not src.is_file() or src.is_symlink():
        action["result"] = "already_absent"
        return action
    expected_sha = str(action.get("patch_sha256") or "").lower()
    try:
        current_sha = stable_package_sha256(src)
    except Exception as exc:
        action["result"] = "identity_check_failed"
        action["error"] = f"{type(exc).__name__}: {exc}"
        return action
    if expected_sha and current_sha.lower() != expected_sha:
        action["result"] = "identity_mismatch"
        action["error"] = "queue package no longer matches the failed predecessor SHA"
        return action
    candidate = LocalDuplicate(QueueItem(queue_name, "PATCH"), "previous-failure", current_sha)
    moved, warnings = _move_local_duplicates_to_ignore(root, [candidate])
    action["warnings"] = warnings
    moved_item = moved[0] if moved else candidate
    if moved_item.ignored_name:
        action["result"] = "moved_to_ignore"
        action["ignore_path"] = f"patchs/ignore/{moved_item.ignored_name}"
        print(f"PREVIOUS FAILED PATCH ACTION: DELETE -> {action['ignore_path']}")
    else:
        action["result"] = "move_failed"
        if warnings:
            action["error"] = warnings[0]
    return action


def _declared_targets_for(meta: PatchMeta | None) -> list[str]:
    return list(meta.effective_targets) if meta is not None else []


def _capture_item_compare_before(root: Path, run_id: str, index: int, item: QueueItem, meta: PatchMeta | None):
    if item.kind != "PATCH" or meta is None or not meta.effective_targets:
        return None
    base = _batch_run_dir(root, run_id) / "source_compare" / f"{index:03d}_{_safe_slug(item.name,72)}"
    before_dir = base / "before"
    before = capture_compare_snapshot(root, meta.effective_targets, before_dir)
    return base, before_dir, before


def _capture_item_compare_after(root: Path, captured, meta: PatchMeta | None):
    if captured is None or meta is None:
        return None
    base, before_dir, before = captured
    after_dir = base / "after"
    after = capture_compare_snapshot(root, meta.effective_targets, after_dir)
    diff_path = base / "source.diff"
    info = build_diff_artifact(root, before, after, before_dir, after_dir, diff_path)
    try:
        info["diff_path"] = _artifact_reference(root, diff_path)
    except ValueError:
        pass
    return info


def _collect_archive_postcondition(root: Path, item: QueueItem) -> tuple[bool, str]:
    """Verify the established COLLECT PASS queue lifecycle.

    A successful readonly collection must move its request ZIP from patchs/ to
    patchs/patched/.  Reporting PASS while the request remains runnable causes
    accidental repeated collections on the next zero-argument run.
    """
    source = native_queue_package(root, item.name)
    archived = root / "patchs" / "patched" / item.name
    try:
        if archived.is_symlink() or not archived.is_file():
            return False, f"COLLECT rc=0 but archived request is missing: patchs/patched/{item.name}"
        archived_sha = _sha256_file(archived)
    except OSError as exc:
        return False, f"COLLECT archive verification failed: {type(exc).__name__}"
    if source.exists() or source.is_symlink():
        try:
            if source.is_symlink() or not source.is_file():
                return False, f"COLLECT rc=0 but unsafe request replacement remains queued: patchs/{item.name}"
            if _sha256_file(source) == archived_sha:
                return False, f"COLLECT rc=0 but executed request is still queued: patchs/{item.name}"
            return True, f"request filename was replaced during COLLECT and the replacement remains queued: patchs/{item.name}"
        except OSError as exc:
            return False, f"COLLECT replacement verification failed: {type(exc).__name__}"
    return True, ""


def _emit_protocol_event(event_type: str, **payload: object) -> bool:
    try:
        from python_patch_protocol import emit_runtime_event
        return bool(emit_runtime_event(event_type, **payload))
    except Exception:
        return False


# TASKDECK_PRIVATE_TERMINAL_PROOF_V1
def _publish_private_terminal_proof(private: Path, payload: dict[str, object], *, executed: bool) -> None:
    # Minimal sidecar: no command argv, output, nonce, paths or credentials.
    digest = os.environ.get("TASKDECK_PATCH_AGENT_EXACT_SHA256", "")
    if (payload.get("name") != _agent_exact_queue_name() or payload.get("kind") != "PATCH"
            or payload.get("run_id") != _ACTIVE_RUN_ID
            or payload.get("index") != 1 or payload.get("total") != 1
            or type(payload.get("rc")) is not int
            or not re.fullmatch(r"[0-9a-f]{64}", digest)
            or payload.get("status") not in {"PASS", "FAIL", "PREFLIGHT_FAIL"}
            or (payload.get("status") == "PASS") != (payload.get("rc") == 0)
            or (not executed and payload.get("status") != "PREFLIGHT_FAIL")):
        raise QueueSafetyError("private terminal proof identity mismatch")
    result_sha = ""
    if executed:
        result = private / "runner-result.json"
        _read_private_runner_result(result)
        result_sha = stable_package_sha256(result)
    data = {key: payload[key] for key in ("run_id", "index", "total", "name", "kind", "status", "rc")}
    data.update(version=1, sha256=digest, runner_result_sha256=result_sha)
    fd, temp = tempfile.mkstemp(prefix=".terminal-proof-", dir=private)
    try:
        with os.fdopen(fd, "wb") as stream:
            stream.write((json.dumps(data, sort_keys=True) + "\n").encode("utf-8"))
            stream.flush()
            os.fsync(stream.fileno())
        os.link(temp, private / "terminal-proof.json", follow_symlinks=False)
        _sync_state_directory(private)
    finally:
        Path(temp).unlink(missing_ok=True)


def _emit_preexecution_failure_details(details: list[dict[str, object]], *, private: Path | None = None) -> None:
    """Publish bounded evidence for failures that happen before payload execution."""
    total = len(details)
    if total < 1:
        return
    for index, detail in enumerate(details, 1):
        status = str(detail.get("status") or "").upper()
        if status not in {"FAIL", "FAILED", "PREFLIGHT_FAIL", "INCOMPLETE"}:
            continue
        # Runtime items already emit their own richer item_finished event.
        if detail.get("started_at"):
            continue
        diagnosis = detail.get("diagnosis") if isinstance(detail.get("diagnosis"), dict) else {}
        diagnosis_kind = _safe_display(str(diagnosis.get("kind") or "")).strip()[:128]
        failure_reason = _safe_display(str(diagnosis.get("message") or "")).strip()[:2048]
        if not failure_reason:
            failure_reason = f"{detail.get('kind') or 'PATCH'} failed before execution"
        output_tail = _bounded_failure_output_tail(detail.get("output_tail"))
        if not output_tail:
            output_tail = _bounded_failure_output_tail(
                " | ".join(x for x in (status, diagnosis_kind, failure_reason) if x)
            )
        payload: dict[str, object] = {
            "run_id": _ACTIVE_RUN_ID,
            "index": index,
            "total": total,
            "name": str(detail.get("name") or f"preflight-{index}"),
            "kind": str(detail.get("kind") or "PATCH"),
            "status": status,
            "rc": detail.get("rc"),
            "failure_reason": failure_reason,
        }
        if diagnosis_kind:
            payload["diagnosis_kind"] = diagnosis_kind
        if isinstance(diagnosis, dict):
            repair = _safe_display(str(diagnosis.get("repair_hint") or "")).strip()[:1200]
            discovery = _safe_display(str(diagnosis.get("discovery_detail") or "")).strip()[:1600]
            if repair:
                payload["repair_hint"] = repair
            if discovery:
                payload["discovery_detail"] = discovery
        if output_tail:
            payload["output_tail"] = output_tail
        if private is not None:
            _publish_private_terminal_proof(private, payload, executed=False)
        _emit_protocol_event("item_finished", **payload)


def _project_artifact_rel(root: Path, raw: object) -> str | None:
    """Only publish regular, non-link artifacts inside the canonical project root."""
    return _verified_project_file_rel(root, raw, artifacts_only=True)


def _write_success_patch_changes_report(root: Path, item: QueueItem, detail: dict[str, object], index: int) -> str | None:
    """Persist a bounded, per-item actual delta; never infer it from console text.

    source_compare carries before/after snapshots captured at the item boundary,
    while project_delta includes real changes outside declared targets when
    reliably observed by the patch runner. Incomplete snapshot coverage is
    explicit so the UI never labels a Git diff as this patch's exact delta.
    """
    if item.kind != "PATCH" or detail.get("status") != "PASS":
        return None
    compared = detail.get("source_compare") if isinstance(detail.get("source_compare"), dict) else {}
    result = detail.get("patch_result") if isinstance(detail.get("patch_result"), dict) else {}
    delta = result.get("project_delta") if isinstance(result.get("project_delta"), dict) else {}
    changed_by_compare = {
        str(row.get("path")): row for row in compared.get("changes", [])
        if isinstance(row, dict) and isinstance(row.get("path"), str)
    }
    discovered: set[str] = set(changed_by_compare)
    for value in delta.get("changed_paths", []):
        if isinstance(value, str):
            discovered.add(value)
    base = _batch_run_dir(root, _ACTIVE_RUN_ID or "run") / "source_compare" / f"{index:03d}_{_safe_slug(item.name,72)}"
    output = base / "changed_files.json"
    root_real = _run_evidence_root(root).resolve(strict=True)
    rows: list[dict[str, object]] = []
    skipped = 0
    for rel in sorted(discovered):
        if len(rows) >= 256:
            skipped += 1
            continue
        # Only normal project-relative file names are eligible. Historical
        # diff evidence may contain removed files; do not resolve missing paths.
        posix = PurePosixPath(rel)
        if (not rel or len(rel) > 2048 or posix.is_absolute()
                or (posix.parts and ":" in posix.parts[0])
                or any(p in ("", ".", "..") for p in posix.parts)
                or "\\" in rel or "\x00" in rel):
            skipped += 1
            continue
        compare = changed_by_compare.get(rel)
        before = compare.get("before") if isinstance(compare, dict) and isinstance(compare.get("before"), dict) else {}
        after = compare.get("after") if isinstance(compare, dict) and isinstance(compare.get("after"), dict) else {}
        if compare:
            state = "added" if before.get("kind") == "missing" else ("deleted" if after.get("kind") == "missing" else "modified")
        else:
            state = "changed (snapshot unavailable)"
        row: dict[str, object] = {"path": rel, "status": state, "snapshot_available": False}
        if compare:
            snapshots: dict[str, str] = {}
            for key in ("before", "after"):
                metadata = before if key == "before" else after
                if metadata.get("kind") == "missing":
                    snapshots[key] = ""
                    continue
                candidate = base / key / Path(*posix.parts)
                # Regular text copies only; hashed binary/large files remain
                # visible in the list but must not offer an inaccurate diff.
                if candidate.is_file() and not _path_is_link_or_reparse(candidate):
                    try:
                        candidate.resolve(strict=True).relative_to(root_real)
                        expected = str(metadata.get("sha256") or "")
                        if expected and _sha256_file(candidate).lower() == expected.lower():
                            snapshots[key] = candidate.relative_to(root_real).as_posix()
                    except (ValueError, OSError):
                        pass
            if "before" in snapshots and "after" in snapshots:
                row["snapshot_available"] = True
                row["before_snapshot"] = snapshots["before"]
                row["after_snapshot"] = snapshots["after"]
        rows.append(row)
    if not rows:
        return None
    # This report is a native artifact, not an arbitrary user-controlled path.
    report = {
        "format": "taskdeck.patch.changed-files.v1", "run_id": str(_ACTIVE_RUN_ID or ""),
        "item_name": item.name, "status": "PASS", "files": rows,
        "truncated": skipped > 0,
        "coverage": ("declared-target snapshots plus observed worktree changes"
                     if compared else "observed worktree changes; target snapshots unavailable"),
        "note": "Git diff compares HEAD with the current file and may contain unrelated changes. Patch diff uses saved before/after snapshots from this exact patch item.",
        "diff_path": str(compared.get("diff_path") or "") if compared else "",
    }
    try:
        # The browser consumes this bounded JSON through the existing
        # authenticated workspace-download API (max 512 KiB per report).
        while len(json.dumps(report, ensure_ascii=False).encode("utf-8")) > 400 * 1024 and report["files"]:
            report["files"].pop()
            report["truncated"] = True
        if not report["files"]:
            return None
        output.parent.mkdir(parents=True, exist_ok=True)
        _atomic_json(output, report)
        return output.resolve(strict=True).relative_to(root_real).as_posix()
    except (OSError, ValueError, QueueSafetyError) as exc:
        print(f"[PTV v{VERSION} WARNING] changed-file report unavailable: {type(exc).__name__}: {exc}", file=sys.stderr)
        return None


def _detail_artifact_rows(root: Path, detail: dict[str, object]) -> list[dict[str, object]]:
    candidates: list[tuple[str, object, bool]] = [
        ("patch_changes_json", detail.get("patch_changes_report"), False),
        ("fail_handoff_zip", detail.get("fail_handoff"), True),
        ("fail_handoff_text", detail.get("fail_handoff_text"), False),
        ("ai_sync_zip", detail.get("ai_sync_result"), True),
        ("ai_sync_text", detail.get("ai_sync_result_text"), False),
    ]
    collect = detail.get("collect_result")
    if isinstance(collect, dict):
        candidates.extend([
            ("collect_result_zip", collect.get("result_zip"), True),
            ("collect_result_text", collect.get("result_text"), False),
        ])
    rows: list[dict[str, object]] = []
    seen: set[tuple[str, str]] = set()
    for artifact_kind, raw, primary in candidates:
        rel = _project_artifact_rel(root, raw)
        key = (artifact_kind, rel or "")
        if rel is None or key in seen:
            continue
        seen.add(key)
        rows.append({
            "artifact_kind": artifact_kind,
            "path": rel,
            "primary": primary,
        })
    return rows


def _emit_detail_artifacts(
    root: Path,
    item: QueueItem,
    detail: dict[str, object],
    *,
    index: int | None = None,
    total: int | None = None,
) -> None:
    if exact_agent_runtime_queue(root) is not None:
        return  # generic workspace download paths never address private artifacts
    for row in _detail_artifact_rows(root, detail):
        payload: dict[str, object] = {
            "run_id": _ACTIVE_RUN_ID,
            "item_name": item.name,
            "item_kind": item.kind,
            **row,
        }
        if index is not None:
            payload["index"] = index
        if total is not None:
            payload["total"] = total
        _emit_protocol_event("artifact", **payload)


def execute_items(
    root: Path,
    chosen: list[QueueItem],
    *,
    failure_policy: str = "continue_independent",
    metas: dict[str, PatchMeta] | None = None,
    history_replay_sha: dict[str, str] | None = None,
    preflight_failure_details: dict[str, dict[str, object]] | None = None,
    no_validation: bool = False,
    deferred_terminal: list[dict[str, object]] | None = None,
):
    """Execute a validated batch with controlled continuation and dependency blocking."""
    global _LAST_EXECUTION_DETAILS
    _LAST_EXECUTION_DETAILS = []
    metas = metas or {}
    preflight_failure_details = preflight_failure_details or {}
    contract_error = _selection_contract_error(chosen)
    if contract_error:
        print(f"[PTV v{VERSION} ERROR] SELECTION: {_safe_display(contract_error)}", file=sys.stderr)
        return 2, [], list(chosen), [], []
    executed: list[tuple[str, int]] = []
    late_duplicates: list[LocalDuplicate] = []
    duplicate_warnings: list[str] = []
    patch_status_by_id: dict[str, str] = {}
    failed_target_records: list[tuple[str, set[str]]] = []
    first_failure_rc = 0
    # Batch preflight may already have printed a PRIMARY FAIL_HANDOFF/action
    # block before execution starts.  Starting the fullscreen live panel uses
    # CSI 2J and would erase that actionable output from the visible terminal.
    # Preflight-rejected batches are also short-lived, so use the historical
    # plain console path for them; runtime PATCH failures can still use the live
    # panel because their handoff is produced after the panel has started.
    live_status = (
        _LivePatchStatus.start_for(chosen)
        if not preflight_failure_details
        else _LivePatchStatus(chosen)
    )

    def _finish_execution(result):
        try:
            remaining_items = result[2] if isinstance(result, tuple) and len(result) >= 3 else []
            if live_status is not None and isinstance(remaining_items, list):
                live_status.mark_not_executed(remaining_items)
        finally:
            if live_status is not None:
                live_status.close()
        return result

    for index, item in enumerate(chosen):
        item_started_mono = time.monotonic()
        item_started_at = _utc_now()
        detail_log_path = _batch_item_log_path(root, _ACTIVE_RUN_ID, index + 1, item)
        meta = metas.get(item.name)

        preflight_detail = preflight_failure_details.get(item.name)
        if item.kind == "PATCH" and preflight_detail is not None:
            if live_status is not None:
                live_status.set_status(item.name, "PREFLIGHT_FAIL")
            detail = dict(preflight_detail)
            detail.setdefault("started_at", item_started_at)
            detail.setdefault("elapsed_seconds", round(time.monotonic() - item_started_mono, 3))
            _LAST_EXECUTION_DETAILS.append(detail)
            if meta is not None:
                patch_status_by_id[meta.patch_id] = "PREFLIGHT_FAIL"
                failed_target_records.append((meta.patch_id, set(meta.effective_targets)))
            if not first_failure_rc:
                first_failure_rc = int(detail.get("rc") or 2)
            diagnosis = detail.get("diagnosis") if isinstance(detail.get("diagnosis"), dict) else {}
            reason = str(diagnosis.get("kind") or "preflight_failed")
            print(f"[PREFLIGHT_FAIL] {_safe_display(item.name)} | {_safe_display(reason)}")
            if failure_policy != "continue_independent":
                return _finish_execution((first_failure_rc, executed, chosen[index + 1 :], late_duplicates, duplicate_warnings))
            print(f"[PTV v{VERSION}] CONTINUE AFTER PREFLIGHT FAILURE: {_safe_display(item.name)} | project unchanged")
            continue

        if item.kind == "PATCH" and meta is not None:
            failed_deps = [
                dep for dep in meta.depends_on
                if patch_status_by_id.get(dep) not in {"PASS", "SKIPPED_DUPLICATE_LOCAL"}
            ]
            targets = set(meta.effective_targets)
            related_target_failures = [
                predecessor for predecessor, failed_targets in failed_target_records
                if targets and failed_targets and targets.intersection(failed_targets)
            ]
            blockers = list(dict.fromkeys([*failed_deps, *related_target_failures]))
            if blockers:
                if meta.on_dependency_failure == "run_anyway":
                    print(
                        f"[PTV v{VERSION} WARNING] batch.on_dependency_failure=run_anyway is deprecated/ignored; "
                        "related PATCH failures are always BLOCKED by current safety policy",
                        file=sys.stderr,
                    )
                diagnosis_kind = "dependency_failed" if failed_deps else "related_target_failed"
                relation = "dependency failure" if failed_deps else "related target failure"
                detail = {
                    "name": item.name, "kind": item.kind, "status": "BLOCKED", "rc": None,
                    "started_at": item_started_at,
                    "elapsed_seconds": round(time.monotonic() - item_started_mono, 3),
                    "blocked_by": blockers,
                    "diagnosis": {"kind": diagnosis_kind, "message": f"blocked by {relation}: {', '.join(blockers)}"},
                }
                _LAST_EXECUTION_DETAILS.append(detail)
                if live_status is not None:
                    live_status.set_status(item.name, "BLOCKED")
                patch_status_by_id[meta.patch_id] = "BLOCKED"
                failed_target_records.append((meta.patch_id, targets))
                print(f"[BLOCKED] {_safe_display(item.name)} | {relation}: {_safe_display(', '.join(blockers))}")
                continue

        collect_request_sha256 = _queue_item_sha256(root, item) if item.kind == "COLLECT" else None

        if item.kind == "PATCH":
            still_runnable, now_duplicates, now_warnings = _split_local_duplicate_patches(root, [item], history_replay_sha=history_replay_sha)
            for warning in now_warnings:
                if warning not in duplicate_warnings:
                    duplicate_warnings.append(warning)
            if now_duplicates:
                now_duplicates, ignore_warnings = _move_local_duplicates_to_ignore(root, now_duplicates)
                late_duplicates.extend(now_duplicates)
                duplicate_warnings.extend(x for x in ignore_warnings if x not in duplicate_warnings)
                _print_local_duplicate_skips(now_duplicates)
                detail = {"name": item.name, "kind": item.kind, "status": "SKIPPED_DUPLICATE_LOCAL", "rc": 0}
                if now_duplicates and now_duplicates[0].ignored_name:
                    detail["ignore_path"] = f"patchs/ignore/{now_duplicates[0].ignored_name}"
                _LAST_EXECUTION_DETAILS.append(detail)
                if live_status is not None:
                    live_status.set_status(item.name, "SKIPPED_DUPLICATE_LOCAL")
                if meta is not None:
                    patch_status_by_id[meta.patch_id] = "SKIPPED_DUPLICATE_LOCAL"
                continue
            if not still_runnable:
                duplicate_warnings.append(f"late duplicate check returned no decision for patchs/{item.name}; executing normally")
            cmd = _runner_command(root, "execute", item, no_validation=no_validation)
        elif item.kind == "COLLECT":
            cmd = _collect_command(root, item)
        else:
            # Discovery already classified the exact malformed COLLECT request
            # in item.detail. Never discard that evidence and send only the
            # unhelpful "invalid_queue_item" label to AI / TaskDeck.
            rc = 2
            diagnosis = _invalid_queue_diagnosis(item)
            reason = str(diagnosis["message"])
            repair = str(diagnosis["repair_hint"])
            failure_log = (
                f"FAIL | {item.name} | {diagnosis['kind']} | {diagnosis['reason_code']}\n"
                f"Reason: {reason}\n"
                f"Discovery detail: {diagnosis['discovery_detail']}\n"
                f"How to fix: {repair}\n"
                "No PATCH/COLLECT payload was executed; project unchanged.\n"
            )
            print(f"[INVALID] {_safe_display(item.name)} | {_safe_display(reason)}", file=sys.stderr)
            print(f"  Discovery: {_safe_display(str(diagnosis['discovery_detail']))}", file=sys.stderr)
            print(f"  Fix: {_safe_display(repair)}", file=sys.stderr)
            executed.append((item.name, rc))
            failure_detail = {
                "name": item.name, "kind": item.kind, "status": "FAIL", "rc": rc,
                "diagnosis": diagnosis, "output_tail": failure_log,
                "started_at": item_started_at,
                "elapsed_seconds": round(time.monotonic() - item_started_mono, 3),
            }
            _LAST_EXECUTION_DETAILS.append(failure_detail)
            _emit_protocol_event(
                "item_finished",
                run_id=_ACTIVE_RUN_ID, index=index + 1, total=len(chosen),
                name=item.name, kind=item.kind, status="FAIL", rc=rc,
                started_at=item_started_at, elapsed_seconds=failure_detail["elapsed_seconds"],
                diagnosis_kind="invalid_queue_item",
                failure_reason=reason, repair_hint=repair,
                discovery_detail=str(diagnosis["discovery_detail"]),
                output_tail=_bounded_failure_output_tail(failure_log),
            )
            if live_status is not None:
                live_status.set_status(item.name, "FAIL")
            return _finish_execution((rc, executed, chosen[index + 1 :], late_duplicates, duplicate_warnings))

        if live_status is not None:
            live_status.set_status(item.name, "RUNNING")
        _emit_protocol_event(
            "item_started",
            run_id=_ACTIVE_RUN_ID,
            index=index + 1,
            total=len(chosen),
            name=item.name,
            kind=item.kind,
            started_at=item_started_at,
        )
        compare_before = _capture_item_compare_before(root, _ACTIVE_RUN_ID or "run", index + 1, item, meta)
        try:
            try:
                sys.stdout.flush(); sys.stderr.flush()
            except Exception:
                pass
            console_log = ""
            patch_result = None
            collect_result = None
            collect_command_evidence = None
            if item.kind == "PATCH":
                rc, console_log, patch_result = _run_patch_child(
                    root, cmd, item, full_log_path=detail_log_path,
                    expected_patch_sha256=(meta.package_sha256 if meta is not None else None),
                    expected_targets=(list(meta.effective_targets) if meta is not None else None),
                    live_status=live_status,
                    item_index=index + 1,
                    item_total=len(chosen),
                )
                patch_result = _enrich_patch_diagnosis(patch_result, console_log)
            else:
                runtime = _artifact_subdir(root, "runtime")
                collect_result_path = runtime / f"collect_{int(time.time()*1000000)}_{os.getpid()}.json"
                collect_commands_path = runtime / f"collect_commands_{int(time.time()*1000000)}_{os.getpid()}.json"
                env = dict(os.environ); env["PTV_COLLECT_RESULT_FILE"] = str(collect_result_path)
                env["PTV_COLLECT_COMMAND_RESULT_FILE"] = str(collect_commands_path)
                if detail_log_path is not None:
                    env["PTV_COLLECT_COMMAND_LOG_DIR"] = str(
                        detail_log_path.parent.parent / "command_items" /
                        detail_log_path.stem / "command_logs"
                    )
                env["TASKDECK_PATCH_PROGRESS_RUN_ID"] = str(_ACTIVE_RUN_ID or "")
                env["TASKDECK_PATCH_PROGRESS_INDEX"] = str(index + 1)
                env["TASKDECK_PATCH_PROGRESS_TOTAL"] = str(len(chosen))
                env["TASKDECK_PATCH_PROGRESS_ITEM_NAME"] = item.name
                env["TASKDECK_PATCH_PROGRESS_ITEM_KIND"] = item.kind
                rc = _run_foreground_child(root, cmd, env=env, timeout=None, label="COLLECT")
                collect_result = _load_json(collect_result_path)
                collect_command_evidence = _load_json(collect_commands_path)
                try: collect_commands_path.unlink()
                except OSError: pass
                try: collect_result_path.unlink()
                except OSError: pass
        except KeyboardInterrupt:
            rc = 130
            console_log = "INTERRUPTED by Ctrl+C\n" if item.kind == "PATCH" else ""
            patch_result = None
            if live_status is not None:
                live_status.set_status(item.name, "INTERRUPTED")
            print(f"[PTV v{VERSION}] INTERRUPTED by Ctrl+C", file=sys.stderr)

        collect_incomplete = bool(item.kind == "COLLECT" and rc == 3 and isinstance(collect_result, dict) and collect_result.get("status") == "INCOMPLETE")
        if live_status is not None and rc != 130:
            live_status.set_status(item.name, "INCOMPLETE" if collect_incomplete else ("PASS" if rc == 0 else "FAIL"))
        compare_info = _capture_item_compare_after(root, compare_before, meta)
        collect_postcondition_error = ""
        if (rc == 0 or collect_incomplete) and item.kind == "COLLECT":
            ok, post_detail = _collect_archive_postcondition(root, item)
            if not ok:
                collect_postcondition_error = str(post_detail)
                print(f"[PTV v{VERSION} ERROR] {_safe_display(post_detail)}", file=sys.stderr)
                rc = 3
            elif post_detail:
                print(f"[PTV v{VERSION} WARNING] {_safe_display(post_detail)}")

        detail: dict[str, object] = {
            "name": item.name, "kind": item.kind,
            "status": "INCOMPLETE" if collect_incomplete else ("PASS" if rc == 0 else "FAIL"), "rc": rc,
            "started_at": item_started_at,
            "elapsed_seconds": round(time.monotonic() - item_started_mono, 3),
        }
        if meta is not None:
            detail["patch_id"] = meta.patch_id
            detail["depends_on"] = list(meta.depends_on)
        if detail_log_path is not None and detail_log_path.is_file():
            try: detail["log_path"] = _artifact_reference(root, detail_log_path)
            except ValueError: detail["log_path"] = str(detail_log_path)
        if patch_result is not None:
            detail["patch_result"] = patch_result
        if item.kind == "COLLECT" and isinstance(collect_command_evidence, dict):
            raw_commands = collect_command_evidence.get("commands")
            if isinstance(raw_commands, list):
                detail["commands"] = raw_commands[:64]
        if compare_info is not None:
            detail["source_compare"] = compare_info
        if item.kind == "COLLECT":
            if collect_request_sha256: detail["request_sha256"] = collect_request_sha256
            if collect_result is not None: detail["collect_result"] = collect_result
            if rc != 0:
                collect_diagnosis = _collect_failure_diagnosis(
                    rc, collect_result, collect_postcondition_error
                )
                detail["diagnosis"] = collect_diagnosis
                detail["output_tail"] = _bounded_failure_output_tail(
                    collect_result.get("output_tail") if isinstance(collect_result, dict)
                    else collect_postcondition_error
                )
                print(
                    f"[COLLECT FAIL] {_safe_display(item.name)} | "
                    f"{_safe_display(collect_diagnosis['message'])}",
                    file=sys.stderr,
                )
                print(
                    f"  Fix: {_safe_display(collect_diagnosis['repair_hint'])}",
                    file=sys.stderr,
                )

        # A successful PATCH has no normal handoff ZIP. If the request was made
        # against an older/unknown AI tool context, publish a one-shot AI sync
        # result so the next AI turn learns the current schemas/contracts too.
        if rc == 0 and item.kind == "PATCH" and exact_agent_runtime_queue(root) is None:
            try:
                from python_patch_ai_sync import decide_sync, create_standalone_sync_result
                manifest = meta.manifest if meta is not None and isinstance(meta.manifest, dict) else {}
                ai_context = manifest.get("ai_context") if isinstance(manifest.get("ai_context"), dict) else None
                compat = manifest.get("compatibility") if isinstance(manifest.get("compatibility"), dict) else {}
                max_tested = compat.get("max_tested_version") if isinstance(compat.get("max_tested_version"), str) else None
                sync_decision = decide_sync(
                    root,
                    ai_context=ai_context,
                    fallback_known_tool_version=max_tested,
                    channel="patch",
                )
                sync_pair = create_standalone_sync_result(root, decision=sync_decision, source_name=item.name)
                if sync_pair is not None:
                    sync_zip, sync_text = sync_pair
                    try: detail["ai_sync_result"] = sync_zip.relative_to(root).as_posix()
                    except ValueError: detail["ai_sync_result"] = str(sync_zip)
                    try: detail["ai_sync_result_text"] = sync_text.relative_to(root).as_posix()
                    except ValueError: detail["ai_sync_result_text"] = str(sync_text)
                    print(f"[PTV v{VERSION}] AI TOOL UPDATE REQUIRED: current client knowledge differs from request context")
                    _print_upload_action_block(sync_zip, patch_failure=False, companion_path=sync_text, root=root)
            except Exception as sync_exc:
                # AI synchronization is additive and must never downgrade a
                # successfully applied PATCH into a failure.
                print(f"[PTV v{VERSION} WARNING] AI tool sync result unavailable: {type(sync_exc).__name__}: {sync_exc}", file=sys.stderr)

        executed.append((item.name, rc))

        if rc and item.kind == "PATCH":
            recovery_request = None  # explicit failed-item COLLECT remains user-triggered
            handoff = _create_fail_handoff(root, item, rc, console_log, patch_result, recovery_request, detail_log_path=detail_log_path)
            if handoff is not None:
                try: detail["fail_handoff"] = _artifact_reference(root, handoff)
                except ValueError: detail["fail_handoff"] = str(handoff)
                handoff_text = handoff.with_suffix(".txt")
                if handoff_text.is_file() and not handoff_text.is_symlink():
                    try: detail["fail_handoff_text"] = _artifact_reference(root, handoff_text)
                    except ValueError: detail["fail_handoff_text"] = str(handoff_text)
        if rc == 0 and item.kind == "PATCH":
            try:
                changes_report = _write_success_patch_changes_report(root, item, detail, index + 1)
                if changes_report:
                    detail["patch_changes_report"] = changes_report
            except Exception as exc:
                # File-list UI is additive evidence. Report failure must never
                # turn an already successful patch into an execution failure.
                print(f"[PTV v{VERSION} WARNING] PATCH change report failed: {type(exc).__name__}: {exc}", file=sys.stderr)
        # PASS means the Patch payload exited successfully; an independently
        # invoked test script may still exit nonzero while the payload catches
        # that failure. Preserve bounded console evidence on PASS as well as
        # FAIL, so the AI can distinguish applying a change from testing it.
        if item.kind == "PATCH" and console_log:
            detail["output_tail"] = _bounded_failure_output_tail(console_log, max_bytes=8192)
        _LAST_EXECUTION_DETAILS.append(detail)
        _emit_detail_artifacts(root, item, detail, index=index + 1, total=len(chosen))
        finished_payload: dict[str, object] = {
            "run_id": _ACTIVE_RUN_ID,
            "index": index + 1,
            "total": len(chosen),
            "name": item.name,
            "kind": item.kind,
            "status": str(detail.get("status") or ""),
            "rc": detail.get("rc"),
            "started_at": item_started_at,
            "elapsed_seconds": detail.get("elapsed_seconds"),
        }
        failure_status = str(detail.get("status") or "").upper()
        if failure_status in {"FAIL", "FAILED", "PREFLIGHT_FAIL", "INCOMPLETE"}:
            failure_reason = ""
            diagnosis_kind = ""
            output_tail = ""
            if item.kind == "PATCH":
                result = patch_result if isinstance(patch_result, dict) else {}
                diagnosis = result.get("diagnosis") if isinstance(result.get("diagnosis"), dict) else {}
                if not diagnosis and isinstance(detail.get("diagnosis"), dict):
                    diagnosis = detail.get("diagnosis")
                diagnosis_kind = _safe_display(str(diagnosis.get("kind") or ""))[:128]
                failure_reason = _safe_display(str(diagnosis.get("message") or "")).strip()[:2048]
                patch_repair = _safe_display(str(diagnosis.get("repair_hint") or "")).strip()[:1200]
                if patch_repair:
                    finished_payload["repair_hint"] = patch_repair
                output_tail = _bounded_failure_output_tail(console_log)
            elif item.kind == "COLLECT":
                diagnosis = detail.get("diagnosis") if isinstance(detail.get("diagnosis"), dict) else {}
                diagnosis_kind = _safe_display(str(diagnosis.get("kind") or "collect_failed"))[:128]
                failure_reason = _safe_display(str(diagnosis.get("message") or "")).strip()[:2048]
                output_tail = _bounded_failure_output_tail(detail.get("output_tail"))
                if diagnosis.get("repair_hint"):
                    finished_payload["repair_hint"] = _safe_display(
                        str(diagnosis["repair_hint"])
                    )[:1200]
            if not failure_reason:
                failure_reason = f"{item.kind} failed (rc={detail.get('rc')})"
            finished_payload["failure_reason"] = failure_reason
            if diagnosis_kind:
                finished_payload["diagnosis_kind"] = diagnosis_kind
            if output_tail:
                finished_payload["output_tail"] = output_tail
        if item.kind == "PATCH" and failure_status == "PASS":
            # Do not silently drop subprocess stderr or verification command
            # return codes simply because the wrapping Patch returned rc=0.
            # The full authoritative output stays in batch.log; protocol
            # carries a bounded tail that is sanitized again before AI egress.
            output_tail = _bounded_failure_output_tail(detail.get("output_tail"), max_bytes=3200)
            if output_tail:
                finished_payload["output_tail"] = output_tail
        if isinstance(patch_result, dict):
            command_list = _protocol_command_evidence(root, patch_result)
            if command_list:
                finished_payload["commands"] = command_list
        elif item.kind == "COLLECT" and isinstance(detail.get("commands"), list):
            command_list = _protocol_command_evidence(root, {"commands": detail["commands"]})
            if command_list:
                finished_payload["commands"] = command_list
        if deferred_terminal is None:
            _emit_protocol_event("item_finished", **finished_payload)
        else:
            deferred_terminal.append(finished_payload)
        if meta is not None:
            patch_status_by_id[meta.patch_id] = str(detail["status"])
            if rc and item.kind == "PATCH":
                failed_target_records.append((meta.patch_id, set(meta.effective_targets)))

        if rc:
            if not first_failure_rc:
                first_failure_rc = rc
            if failure_policy != "continue_independent" or item.kind != "PATCH":
                return _finish_execution((first_failure_rc, executed, chosen[index + 1 :], late_duplicates, duplicate_warnings))
            safe, reason = _safe_to_continue_after_failure(detail)
            detail["continue_decision"] = {"allowed": safe, "reason": reason}
            if not safe:
                print(f"[PTV v{VERSION} SAFETY STOP] continue-on-failure blocked: {_safe_display(reason)}", file=sys.stderr)
                return _finish_execution((first_failure_rc, executed, chosen[index + 1 :], late_duplicates, duplicate_warnings))
            print(f"[PTV v{VERSION}] CONTINUE AFTER FAILURE: {_safe_display(item.name)} | {_safe_display(reason)}")

    return _finish_execution((first_failure_rc, executed, [], late_duplicates, duplicate_warnings))


def _recovery_row_queue_name(row: dict[str, object]) -> str | None:
    """Return the queue filename that represents the exact failed/replay package.

    Batch rollback may have to requeue the immutable snapshot under RETRY-* when
    the original filename was concurrently occupied. Recovery must follow that
    published identity instead of blindly reusing the historical filename.
    """
    replay = row.get("requeued_as")
    if isinstance(replay, str) and replay.strip():
        return replay.strip()
    name = row.get("name")
    return name.strip() if isinstance(name, str) and name.strip() else None


def _recovery_row_expected_sha(row: dict[str, object]) -> str | None:
    result = row.get("patch_result") if isinstance(row.get("patch_result"), dict) else None
    value = result.get("patch_sha256") if isinstance(result, dict) else None
    if isinstance(value, str) and re.fullmatch(r"[0-9a-fA-F]{64}", value):
        return value.lower()
    return None


def _bind_recovery_queue_row(root: Path, row: dict[str, object]) -> dict[str, object] | None:
    """Bind one previous-run row to the exact current queue package, if present.

    A same-name replacement must never be retried/deleted as though it were the
    failed package from the previous run. Reports from older versions may not
    carry a SHA; those retain filename-only compatibility.
    """
    queue_name = _recovery_row_queue_name(row)
    if not queue_name or Path(queue_name).name != queue_name:
        return None
    if _private_recovery_row(row) and (
        not _agent_private_queue_name(queue_name) or queue_name != _agent_exact_queue_name()
    ):
        return None
    patch_root = root / "patchs"
    path = patch_root / queue_name
    try:
        patch_root_real = patch_root.resolve(strict=True)
        if path.is_symlink() or not path.is_file() or path.parent.resolve(strict=True) != patch_root_real:
            return None
        expected_sha = _recovery_row_expected_sha(row)
        if expected_sha is not None and stable_package_sha256(path) != expected_sha:
            return None
    except Exception:
        return None
    bound = dict(row)
    bound["_recovery_queue_name"] = queue_name
    return bound


def _previous_replay_identities(previous: dict[str, object] | None) -> dict[str, str]:
    """Exact queue filename -> SHA allowed to replay despite PASS history."""
    if not isinstance(previous, dict) or previous.get("status") != "FAIL":
        return {}
    out: dict[str, str] = {}
    rows = previous.get("results") if isinstance(previous.get("results"), list) else []
    for row in rows:
        if not isinstance(row, dict) or row.get("batch_rolled_back") is not True:
            continue
        if str(row.get("status") or "") != "PASS":
            continue
        queue_name = _recovery_row_queue_name(row)
        sha = _recovery_row_expected_sha(row)
        if queue_name and Path(queue_name).name == queue_name and sha:
            out[queue_name] = sha
    return out


def _unresolved_replay_identities(root: Path) -> dict[str, str]:
    """Protect exact replay packages belonging to any unresolved failed run.

    An unrelated PASS or an IDLE invocation may replace LAST_RUN, but must not
    make a rollback replay look like an ordinary local-history duplicate.
    """
    registry = _load_unresolved_registry(root)
    run_ids: list[str] = []
    for entry in registry.get("entries") or []:
        if not isinstance(entry, dict) or entry.get("resolved") is True:
            continue
        rid = entry.get("last_run_id") or entry.get("first_run_id")
        if isinstance(rid, str) and rid and rid not in run_ids:
            run_ids.append(rid)
    out: dict[str, str] = {}
    for rid in run_ids:
        found = _find_history_entry(root, rid, internal_safety=True)
        if found is not None:
            out.update(_previous_replay_identities(found[1]))
    return out


def _failed_recovery_rows(previous: dict[str, object] | None) -> list[dict[str, object]]:
    if not isinstance(previous, dict) or previous.get("status") != "FAIL":
        return []
    out: list[dict[str, object]] = []
    seen: set[str] = set()
    for row in _report_rows(previous):
        name = row.get("name")
        if not isinstance(name, str) or not name or name in seen:
            continue
        if str(row.get("kind") or "PATCH") != "PATCH":
            continue
        if str(row.get("status") or "") not in {"FAIL", "PREFLIGHT_FAIL"}:
            continue
        seen.add(name)
        out.append(row)
    return out


def _resume_groups(previous: dict[str, object] | None) -> dict[str, list[str]]:
    groups = {"replay": [], "failed": [], "remaining": []}
    if not isinstance(previous, dict) or previous.get("status") != "FAIL":
        return groups
    failed_names = {str(row.get("name")) for row in _failed_recovery_rows(previous)}
    for row in _report_rows(previous):
        name = row.get("name")
        if not isinstance(name, str):
            continue
        status = str(row.get("status") or "")
        queue_name = _recovery_row_queue_name(row) or name
        if row.get("batch_rolled_back") is True and status == "PASS":
            groups["replay"].append(queue_name)
        elif name in failed_names:
            groups["failed"].append(queue_name)
        elif status in {"BLOCKED", "NOT_EXECUTED"}:
            groups["remaining"].append(name)
    return groups


def _resume_action_options(counts: dict[str, int], history_count: int) -> list[dict[str, object]]:
    return [
        {
            "key": "all",
            "label": "Retry/replay toàn bộ phần chưa hoàn tất",
            "description": "Chạy lại các PATCH đã rollback, PATCH bị lỗi và các item còn BLOCKED/NOT_EXECUTED theo thứ tự hợp lệ.",
            "available": counts.get("all", 0) > 0,
            "count": counts.get("all", 0),
            "selection": "none",
        },
        {
            "key": "failed",
            "label": "Retry PATCH lỗi",
            "description": "Chỉ chạy lại PATCH đã FAIL/PREFLIGHT_FAIL. Nếu có nhiều PATCH lỗi, bạn có thể chọn nhiều bằng Space.",
            "available": counts.get("failed", 0) > 0,
            "count": counts.get("failed", 0),
            "selection": "failed_items",
        },
        {
            "key": "remaining",
            "label": "Chạy phần còn lại / đang bị BLOCKED",
            "description": "Không retry PATCH lỗi; chỉ xét các item chưa chạy. Dependency và predecessor rule vẫn được kiểm tra trước khi thực thi.",
            "available": counts.get("remaining", 0) > 0,
            "count": counts.get("remaining", 0),
            "selection": "none",
        },
        {
            "key": "collect_failed",
            "label": "COLLECT source của PATCH lỗi",
            "description": "Tự xác định source hiện tại liên quan đến PATCH lỗi và chạy CODE_COLLECTION_REQUEST. Có thể chọn nhiều PATCH; COLLECT được chạy tuần tự từng request.",
            "available": counts.get("collect_failed", 0) > 0,
            "count": counts.get("collect_failed", 0),
            "selection": "failed_items",
        },
        {
            "key": "delete_failed",
            "label": "Xóa PATCH lỗi khỏi hàng đợi",
            "description": "Loại PATCH lỗi khỏi patchs/ bằng cách chuyển an toàn vào patchs/ignore. Nếu có nhiều PATCH lỗi, bạn có thể chọn nhiều PATCH cùng lúc.",
            "available": counts.get("delete_failed", 0) > 0,
            "count": counts.get("delete_failed", 0),
            "selection": "failed_items",
        },
        {
            "key": "history",
            "label": "Xem lại lịch sử chạy gần đây",
            "description": "Mở lịch sử run đã lưu và xem lại kết quả, detail/aggregate log, source diff, FAIL_HANDOFF, recovery COLLECT và support ZIP.",
            "available": history_count > 0,
            "count": history_count,
            "selection": "none",
        },
        {
            "key": "normal",
            "label": "Bỏ qua phục hồi và mở queue bình thường",
            "description": "Không thay đổi PATCH lỗi ở bước này; quay về màn hình chọn PATCH/COLLECT thông thường.",
            "available": True,
            "count": 0,
            "selection": "none",
        },
    ]


def protocol_resume_view(root: Path, items: list[QueueItem], previous: dict[str, object] | None) -> dict[str, object]:
    """Stable native Smart Resume projection; no history/report schema escapes."""
    previous = _manual_previous(previous)
    groups = _resume_groups(previous)
    by_name = {item.name: item for item in items}

    def available(names: list[str]) -> list[QueueItem]:
        return [by_name[name] for name in names if name in by_name]

    failed_rows = _manual_failed_recovery_rows(root, previous)
    queued_failed_rows = _queued_failed_rows(root, failed_rows)
    failed_queue_names = [str(row.get("_recovery_queue_name") or "") for row in queued_failed_rows]
    ordered_names: list[str] = []
    for name in groups["replay"] + failed_queue_names + groups["remaining"]:
        if name and name not in ordered_names:
            ordered_names.append(name)

    all_unresolved = available(ordered_names)
    failed_only = available(failed_queue_names)
    remaining_only = available(groups["remaining"])
    replay_names = set(groups["replay"])
    failed_names = set(failed_queue_names)

    item_rows: list[dict[str, object]] = []
    for index, item in enumerate(all_unresolved, 1):
        group = "replay" if item.name in replay_names else ("failed" if item.name in failed_names else "remaining")
        item_rows.append({
            "index": index,
            "name": item.name,
            "kind": item.kind,
            "detail": item.detail,
            "group": group,
        })

    failed_items: list[dict[str, object]] = []
    for index, row in enumerate(failed_rows, 1):
        bound = _bind_recovery_queue_row(root, row)
        queue_name = str(bound.get("_recovery_queue_name") or "") if isinstance(bound, dict) else ""
        failed_items.append({
            "index": index,
            "name": _safe_display(str(row.get("name") or "unknown"))[:1024],
            "queue_name": queue_name,
            "queued": bool(queue_name and queue_name in by_name),
            "can_retry": bool(queue_name and queue_name in {item.name for item in failed_only}),
            "can_collect": True,
            "can_delete": bool(queue_name and any(str(item.get("_recovery_queue_name") or "") == queue_name for item in queued_failed_rows)),
            "failure": _protocol_failure_summary(row),
        })

    counts = {
        "all": len(all_unresolved),
        "replay": len(available(groups["replay"])),
        "failed": len(failed_only),
        "remaining": len(remaining_only),
        "collect_failed": len(failed_rows),
        "delete_failed": len(queued_failed_rows),
    }
    history_count = len(_visible_history_entries(root))
    options = _resume_action_options(counts, history_count)
    return {
        "status": "available" if (all_unresolved or failed_rows) else "empty",
        "summary": {
            "previous_status": str(previous.get("status") or "") if isinstance(previous, dict) else "",
            "failed_item": _safe_display(str(previous.get("failed_item") or previous.get("previous_failed_item") or ""))[:1024] if isinstance(previous, dict) else "",
            **counts,
        },
        "items": item_rows,
        "failed_items": failed_items,
        "actions": options,
        "constraints": {
            "failed_index_base": 1,
            "selection_actions": ["failed", "collect_failed", "delete_failed"],
            "run_actions": ["all", "failed", "remaining"],
            "navigation_actions": ["history", "normal"],
        },
    }


def protocol_resume_prompt_contract(root: Path, items: list[QueueItem], previous: dict[str, object] | None) -> dict[str, object]:
    view = protocol_resume_view(root, items, previous)
    return {
        "prompt_kind": "resume_action",
        "title": "Smart Resume",
        "actions": [str(row["key"]) for row in view["actions"] if row.get("available") is True],
        "options": view["actions"],
        "failed_items": view["failed_items"],
        "constraints": view["constraints"],
    }


def _protocol_resume_selection(
    root: Path,
    items: list[QueueItem],
    previous: dict[str, object] | None,
) -> tuple[bool, dict[str, object] | None]:
    """Handle Smart Resume through the native command channel only when opted in.

    The opt-in environment flag is deliberately required in addition to both
    protocol channels. Ordinary terminal resume therefore keeps the historical
    interactive menu even when protocol support exists elsewhere.
    """
    if os.environ.get("TASKDECK_PATCH_NATIVE_RESUME", "").strip() != "1":
        return False, None
    previous = _manual_previous(previous)

    from python_patch_protocol import (
        ProtocolCommandError,
        emit_prompt,
        prompt_channels_from_env,
    )

    try:
        writer, reader = prompt_channels_from_env()
    except ProtocolCommandError:
        return False, None
    if writer is None or reader is None:
        return False, None

    try:
        view = protocol_resume_view(root, items, previous)
        contract = protocol_resume_prompt_contract(root, items, previous)
        prompt_id = emit_prompt(
            writer,
            "resume_action",
            title=contract["title"],
            actions=contract["actions"],
            options=contract["options"],
            failed_items=contract["failed_items"],
            constraints=contract["constraints"],
        )
        command = reader.read()
        if command is None:
            raise ProtocolCommandError("Patch protocol command channel closed while waiting for resume_action")
        if command.get("command") != "resume_action":
            raise ProtocolCommandError("Smart Resume requires a resume_action command")
        payload = command.get("payload")
        if not isinstance(payload, dict):
            raise ProtocolCommandError("resume_action payload must be an object")
        if payload.get("prompt_id") != prompt_id:
            raise ProtocolCommandError("resume_action prompt_id does not match the active prompt")

        action = str(payload.get("action") or "").strip().lower()
        allowed = {str(value) for value in contract["actions"]}
        if action not in allowed:
            raise ProtocolCommandError(f"unsupported resume_action: {action!r}")

        raw_indexes = payload.get("failed_indexes")
        selection_actions = set(contract["constraints"]["selection_actions"])
        if action in selection_actions:
            if not isinstance(raw_indexes, list) or not raw_indexes:
                raise ProtocolCommandError(f"resume_action {action!r} requires failed_indexes")
            normalized: list[int] = []
            seen: set[int] = set()
            for raw in raw_indexes:
                if isinstance(raw, bool) or not isinstance(raw, int):
                    raise ProtocolCommandError("resume_action failed_indexes must be integers")
                if raw < 1 or raw > len(view["failed_items"]):
                    raise ProtocolCommandError(f"resume_action failed index out of range: {raw}")
                if raw not in seen:
                    normalized.append(raw)
                    seen.add(raw)
        else:
            if raw_indexes not in (None, []):
                raise ProtocolCommandError(f"resume_action {action!r} must not include failed_indexes")
            normalized = []

        groups = _resume_groups(previous)
        by_name = {item.name: item for item in items}

        def available(names: list[str]) -> list[QueueItem]:
            return [by_name[name] for name in names if name in by_name]

        failed_rows = _manual_failed_recovery_rows(root, previous)
        queued_failed_rows = _queued_failed_rows(root, failed_rows)
        failed_queue_names = [str(row.get("_recovery_queue_name") or "") for row in queued_failed_rows]
        ordered_names: list[str] = []
        for name in groups["replay"] + failed_queue_names + groups["remaining"]:
            if name and name not in ordered_names:
                ordered_names.append(name)
        all_unresolved = available(ordered_names)
        failed_only = available(failed_queue_names)
        remaining_only = available(groups["remaining"])

        if action == "normal":
            return True, None
        if action == "history":
            return True, {"action": "history"}
        if action == "all":
            return True, {"action": "run", "items": all_unresolved} if all_unresolved else None
        if action == "remaining":
            return True, {"action": "run", "items": remaining_only} if remaining_only else None

        selected_rows = [failed_rows[index - 1] for index in normalized]
        selected_view = [view["failed_items"][index - 1] for index in normalized]
        capability = {
            "failed": "can_retry",
            "collect_failed": "can_collect",
            "delete_failed": "can_delete",
        }[action]
        if any(row.get(capability) is not True for row in selected_view):
            raise ProtocolCommandError(f"resume_action {action!r} includes an unavailable failed item")

        if action == "failed":
            names = {str(row.get("queue_name") or "") for row in selected_view}
            selected = [item for item in failed_only if item.name in names]
            return True, {"action": "run", "items": selected} if selected else None
        if action == "collect_failed":
            return True, {"action": "collect_failed", "rows": selected_rows} if selected_rows else None
        if action == "delete_failed":
            return True, {"action": "delete_failed", "rows": selected_rows} if selected_rows else None
        raise ProtocolCommandError(f"unsupported resume_action: {action!r}")
    except (ProtocolCommandError, ValueError, TypeError) as exc:
        writer.emit("error", phase="resume_action_prompt", message=str(exc))
        return False, None
    finally:
        reader.close()
        writer.close()


def _emit_protocol_resume_snapshot(root: Path, items: list[QueueItem], previous: dict[str, object] | None) -> bool:
    try:
        return _emit_protocol_event("resume_snapshot", **protocol_resume_view(root, items, previous))
    except Exception:
        return False


def _failure_row_diagnosis(row: dict[str, object]) -> str:
    result = row.get("patch_result") if isinstance(row.get("patch_result"), dict) else None
    diagnosis = result.get("diagnosis") if isinstance(result, dict) and isinstance(result.get("diagnosis"), dict) else None
    if diagnosis is None and isinstance(row.get("diagnosis"), dict):
        diagnosis = row.get("diagnosis")
    kind = str(diagnosis.get("kind") or "unknown") if isinstance(diagnosis, dict) else "unknown"
    return f"{row.get('status','FAIL')} | {kind}"


def _render_choice_frame(
    title: str,
    subtitle: str,
    options: list[dict[str, str]],
    cursor: int,
    previous_rows: int,
) -> int:
    """Render an arrow-key single-choice menu with the selected description below it."""
    terminal_width, terminal_height = _selector_term_size()
    frame_budget = max(1, terminal_height - 1)
    cursor = max(0, min(cursor, len(options) - 1))
    description = options[cursor].get("description", "") if options else ""
    desc_width = max(18, terminal_width - 6)
    desc_lines = textwrap.wrap(_safe_display(description), width=desc_width) or [""]
    desc_lines = desc_lines[:3]
    fixed = 2 + 1 + len(desc_lines) + 1
    item_capacity = max(1, frame_budget - fixed)
    start, end = _selector_viewport(len(options), cursor, item_capacity)
    lines: list[tuple[str, bool]] = [(title, False), (subtitle, False)]
    for i in range(start, end):
        option = options[i]
        lines.append((f"{'›' if i == cursor else ' '} {option['label']}", i == cursor))
    lines.append(("MÔ TẢ MỤC ĐANG CHỌN:", False))
    lines.extend((f"  {line}", False) for line in desc_lines)
    lines.append(("↑/↓: di chuyển | Enter: chọn | q/Esc: mở queue bình thường", False))
    lines = [(_clip_selector_line(text, terminal_width), current) for text, current in lines[:frame_budget]]
    frame_height = max(previous_rows, len(lines))
    cursor_up = min(previous_rows, max(0, frame_budget))
    if cursor_up:
        sys.stdout.write(f"\x1b[{cursor_up}F")
    padded = lines + [("", False)] * (max(len(lines), min(frame_height, frame_budget)) - len(lines))
    use_emphasis = bool(getattr(sys.stdout, "isatty", lambda: False)())
    for line, current in padded:
        rendered = f"\x1b[1;7m{line}\x1b[0m" if current and use_emphasis else line
        sys.stdout.write("\r\x1b[2K" + rendered + "\n")
    sys.stdout.flush()
    return len(padded)


def _interactive_choice_menu(title: str, subtitle: str, options: list[dict[str, str]]) -> str | None:
    if not options:
        return None
    use_posix_tty = (
        os.name != "nt" and termios is not None and tty is not None
        and sys.stdin.isatty() and sys.stdout.isatty()
    )
    use_windows_tty = (
        os.name == "nt" and msvcrt is not None
        and sys.stdin.isatty() and sys.stdout.isatty() and _enable_windows_vt()
    )
    if not (use_posix_tty or use_windows_tty):
        return None
    fd = sys.stdin.fileno()
    old = termios.tcgetattr(fd) if use_posix_tty else None
    if use_posix_tty:
        tty.setcbreak(fd)
    cursor = 0
    rendered = 0
    try:
        while True:
            rendered = _render_choice_frame(title, subtitle, options, cursor, rendered)
            key = _read_key(fd) if use_posix_tty else _read_key_windows()
            if key == "\x03":
                raise KeyboardInterrupt
            if key == "UP":
                cursor = (cursor - 1) % len(options)
            elif key == "DOWN":
                cursor = (cursor + 1) % len(options)
            elif key == "ENTER":
                return options[cursor]["key"]
            elif key in {"q", "ESC"}:
                return "normal"
    finally:
        if use_posix_tty:
            try:
                termios.tcsetattr(fd, termios.TCSADRAIN, old)
            except Exception:
                pass
        sys.stdout.write("\r\x1b[2K")
        sys.stdout.flush()


def _render_failed_patch_selector(
    rows: list[dict[str, object]], cursor: int, selected: set[int], purpose: str, previous_rows: int
) -> int:
    terminal_width, terminal_height = _selector_term_size()
    frame_budget = max(1, terminal_height - 1)
    current = rows[cursor] if rows else {}
    desc = f"{_failure_row_diagnosis(current)} | {_safe_display(str(current.get('name') or 'unknown'))}"
    footer = [
        "",
        f"Đang chọn: {len(selected)}/{len(rows)} | {purpose}",
        f"MÔ TẢ: {desc}",
        "Space: chọn/bỏ | a: tất cả | n: bỏ tất cả | ↑/↓: di chuyển | Enter: xác nhận | q/Esc: hủy",
    ]
    header = [f"CHỌN PATCH LỖI — {purpose}"]
    item_capacity = max(1, frame_budget - len(header) - len(footer))
    start, end = _selector_viewport(len(rows), cursor, item_capacity)
    lines: list[tuple[str, bool]] = [(x, False) for x in header]
    for i in range(start, end):
        row = rows[i]
        mark = "x" if i in selected else " "
        lines.append((
            f"{'›' if i == cursor else ' '} [{mark}] {i+1:>3}. [FAILED PATCH] {_safe_display(str(row.get('name') or 'unknown'))}",
            i == cursor,
        ))
    lines.extend((x, False) for x in footer)
    lines = [(_clip_selector_line(text, terminal_width), cur) for text, cur in lines[:frame_budget]]
    frame_height = max(previous_rows, len(lines))
    if previous_rows:
        sys.stdout.write(f"\x1b[{min(previous_rows, frame_budget)}F")
    padded = lines + [("", False)] * (max(len(lines), min(frame_height, frame_budget)) - len(lines))
    use_emphasis = bool(getattr(sys.stdout, "isatty", lambda: False)())
    for text, cur in padded:
        rendered = f"\x1b[1;7m{text}\x1b[0m" if cur and use_emphasis else text
        sys.stdout.write("\r\x1b[2K" + rendered + "\n")
    sys.stdout.flush()
    return len(padded)


def _select_failed_rows(rows: list[dict[str, object]], *, purpose: str) -> list[dict[str, object]] | None:
    if not rows:
        return []
    if len(rows) == 1:
        return list(rows)
    use_posix_tty = (
        os.name != "nt" and termios is not None and tty is not None
        and sys.stdin.isatty() and sys.stdout.isatty()
    )
    use_windows_tty = (
        os.name == "nt" and msvcrt is not None
        and sys.stdin.isatty() and sys.stdout.isatty() and _enable_windows_vt()
    )
    if not (use_posix_tty or use_windows_tty):
        return None
    fd = sys.stdin.fileno()
    old = termios.tcgetattr(fd) if use_posix_tty else None
    if use_posix_tty:
        tty.setcbreak(fd)
    cursor = 0
    selected: set[int] = set()
    rendered = 0
    try:
        while True:
            rendered = _render_failed_patch_selector(rows, cursor, selected, purpose, rendered)
            key = _read_key(fd) if use_posix_tty else _read_key_windows()
            if key == "\x03":
                raise KeyboardInterrupt
            if key == "UP":
                cursor = (cursor - 1) % len(rows)
            elif key == "DOWN":
                cursor = (cursor + 1) % len(rows)
            elif key == "SPACE":
                if cursor in selected:
                    selected.remove(cursor)
                else:
                    selected.add(cursor)
            elif key == "a":
                selected = set(range(len(rows)))
            elif key == "n":
                selected.clear()
            elif key == "ENTER":
                if selected:
                    return [rows[i] for i in sorted(selected)]
            elif key in {"q", "ESC"}:
                return None
    finally:
        if use_posix_tty:
            try:
                termios.tcsetattr(fd, termios.TCSADRAIN, old)
            except Exception:
                pass
        sys.stdout.write("\r\x1b[2K")
        sys.stdout.flush()


def _queued_failed_rows(root: Path, rows: list[dict[str, object]]) -> list[dict[str, object]]:
    out: list[dict[str, object]] = []
    for row in rows:
        bound = _bind_recovery_queue_row(root, row)
        if bound is not None:
            out.append(bound)
    return out


def _existing_recovery_request(root: Path, row: dict[str, object]) -> Path | None:
    raw = row.get("recovery_collect_request")
    if not isinstance(raw, str) or not raw:
        return None
    rel = raw.replace("\\", "/")
    path = root / rel if rel.startswith("patchs/") else root / "patchs" / rel
    try:
        if path.is_file() and not path.is_symlink() and path.parent.resolve(strict=True) == (root / "patchs").resolve(strict=True):
            ok, _detail = inspect_collect_zip(path)
            return path if ok else None
    except OSError:
        return None
    return None


def _failed_row_handoff_paths(root: Path, row: dict[str, object]) -> list[str]:
    raw = row.get("fail_handoff")
    if not isinstance(raw, str) or not raw:
        return []
    path = root / raw
    out: list[str] = []
    try:
        if path.is_symlink() or not path.is_file():
            return []
        with zipfile.ZipFile(path) as zf:
            data = json.loads(zf.read("SOURCE_DISCOVERY.json").decode("utf-8"))
        for item in data.get("included_files") or []:
            rel = item.get("path") if isinstance(item, dict) else None
            if isinstance(rel, str) and rel not in out and _safe_handoff_source(root, rel) is not None:
                out.append(rel)
    except Exception:
        return []
    return out


def _publish_failed_patch_collect_request(root: Path, row: dict[str, object]) -> Path | None:
    existing = _existing_recovery_request(root, row)
    if existing is not None:
        return existing
    name = str(row.get("name") or "")
    if not name:
        return None
    queue_name = str(row.get("_recovery_queue_name") or _recovery_row_queue_name(row) or name)
    item = QueueItem(queue_name, "PATCH")
    patch_result = row.get("patch_result") if isinstance(row.get("patch_result"), dict) else None
    if patch_result is None:
        patch_path = root / "patchs" / queue_name
        patch_sha = None
        try:
            if patch_path.is_file() and not patch_path.is_symlink():
                patch_sha = _sha256_file(patch_path)
        except OSError:
            pass
        patch_result = {
            "patch_file": name,
            "patch_sha256": patch_sha,
            "diagnosis": row.get("diagnosis") if isinstance(row.get("diagnosis"), dict) else {"kind": "previous_run_failure", "affected_paths": []},
            "partial_modification": {"detected": None, "changed_paths": []},
        }
    detail_path = None
    for key in ("log_path", "preflight_log_path"):
        rel = row.get(key)
        if isinstance(rel, str):
            candidate = root / rel
            try:
                if candidate.is_file() and not candidate.is_symlink():
                    detail_path = candidate
                    break
            except OSError:
                pass
    evidence, _raw, _meta = _read_handoff_detail_log(detail_path, "")
    attachments, _discovery = _discover_fail_handoff_sources(root, item, patch_result, evidence)
    paths: list[str] = [rel for rel, _src in attachments]
    for rel in _failed_row_handoff_paths(root, row):
        if rel not in paths:
            paths.append(rel)
    if not paths:
        try:
            meta = load_patch_meta(root, queue_name)
            for rel in meta.effective_targets:
                if _safe_handoff_source(root, rel) is not None and rel not in paths:
                    paths.append(rel)
        except Exception:
            pass
    if not paths:
        return None
    seed = f"{name}\n" + "\n".join(paths)
    digest = hashlib.sha256(seed.encode("utf-8", errors="replace")).hexdigest()[:12]
    request_name = f"CODE_COLLECTION_REQUEST_failed_patch_{_safe_slug(name,40)}_{digest}.zip"
    target = root / "patchs" / request_name
    inner = request_name[:-4] + ".json"
    request = {
        "id": f"failed-patch-{digest}",
        "title": f"Current source related to failed PATCH {name}",
        "actions": [{"type": "pack", "paths": paths}],
    }

    def same_existing() -> bool:
        try:
            if target.is_symlink() or not target.is_file():
                return False
            with zipfile.ZipFile(target) as zf:
                return json.loads(zf.read(inner).decode("utf-8")) == request
        except Exception:
            return False

    if target.exists() or target.is_symlink():
        return target if same_existing() else None
    fd, temp_name = tempfile.mkstemp(prefix=".ptv-failed-collect-", suffix=".zip", dir=root / "patchs")
    os.close(fd)
    temp = Path(temp_name)
    try:
        with zipfile.ZipFile(temp, "w", compression=zipfile.ZIP_DEFLATED) as zf:
            zf.writestr(inner, json.dumps(request, ensure_ascii=False, indent=2) + "\n")
        with zipfile.ZipFile(temp) as zf:
            if zf.testzip() is not None:
                raise ValueError("generated failed-PATCH COLLECT request failed CRC")
        try:
            os.link(temp, target)
        except FileExistsError:
            return target if same_existing() else None
        except OSError:
            fd2 = None
            try:
                fd2 = os.open(target, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
                with os.fdopen(fd2, "wb") as out_fh, temp.open("rb") as in_fh:
                    fd2 = None
                    shutil.copyfileobj(in_fh, out_fh, length=1024 * 1024)
                    out_fh.flush()
                    try:
                        os.fsync(out_fh.fileno())
                    except OSError:
                        pass
            finally:
                if fd2 is not None:
                    try:
                        os.close(fd2)
                    except OSError:
                        pass
        return target if same_existing() else None
    except Exception as exc:
        print(f"[PTV v{VERSION} WARNING] could not create failed-PATCH COLLECT request for {_safe_display(name)}: {type(exc).__name__}: {exc}", file=sys.stderr)
        return None
    finally:
        try:
            temp.unlink()
        except OSError:
            pass


def _retire_failed_rows(root: Path, rows: list[dict[str, object]]) -> tuple[list[dict[str, str]], list[str]]:
    candidates: list[LocalDuplicate] = []
    for row in rows:
        if _private_recovery_row(row):
            continue
        name = row.get("_recovery_queue_name") or _recovery_row_queue_name(row)
        if not isinstance(name, str):
            continue
        bound = _bind_recovery_queue_row(root, row)
        if bound is None:
            continue
        name = str(bound["_recovery_queue_name"])
        src = root / "patchs" / name
        try:
            if src.is_file() and not src.is_symlink():
                candidates.append(LocalDuplicate(QueueItem(name, "PATCH"), "failed-recovery", _sha256_file(src)))
        except OSError:
            continue
        req = _existing_recovery_request(root, row)
        if req is not None:
            try:
                candidates.append(LocalDuplicate(QueueItem(req.name, "COLLECT"), "failed-recovery", _sha256_file(req)))
            except OSError:
                pass
    moved, warnings = _move_local_duplicates_to_ignore(root, candidates)
    retired = [{"source": x.item.name, "ignore_name": x.ignored_name} for x in moved if x.ignored_name]
    return retired, warnings


def _execute_failed_patch_collects(root: Path, rows: list[dict[str, object]]):
    global _LAST_EXECUTION_DETAILS
    requests: list[QueueItem] = []
    setup_failures: list[dict[str, object]] = []
    for row in rows:
        if _private_recovery_row(row):
            raise QueueSafetyError("Private Agent recovery requires owner-bound evidence")
        req = _publish_failed_patch_collect_request(root, row)
        if req is None:
            setup_failures.append({
                "name": str(row.get("name") or "unknown"), "kind": "COLLECT", "status": "FAIL", "rc": 2,
                "diagnosis": {"kind": "failed_patch_collect_unavailable", "message": "no safe current source path could be prepared for COLLECT"},
            })
        else:
            requests.append(QueueItem(req.name, "COLLECT", f"failed PATCH: {row.get('name','unknown')}"))
    combined_details = list(setup_failures)
    executed: list[tuple[str, int]] = []
    first_rc = 2 if setup_failures else 0
    for request in requests:
        rc, part_executed, _remaining, _dups, _warnings = execute_items(root, [request], failure_policy="fail_fast")
        combined_details.extend(_LAST_EXECUTION_DETAILS)
        executed.extend(part_executed)
        if rc and not first_rc:
            first_rc = rc
    _LAST_EXECUTION_DETAILS = combined_details
    return first_rc, requests, executed


def _resume_selection(root: Path, items: list[QueueItem], previous: dict[str, object] | None, *, mode: str | None = None, show_history: bool = False):
    previous = _manual_previous(previous)
    groups = _resume_groups(previous)
    by_name = {x.name: x for x in items}
    def available(names):
        return [by_name[n] for n in names if n in by_name]
    failed_rows = _manual_failed_recovery_rows(root, previous)
    queued_failed_rows = _queued_failed_rows(root, failed_rows)
    failed_queue_names = [str(row.get("_recovery_queue_name") or "") for row in queued_failed_rows]
    ordered_names: list[str] = []
    for name in groups["replay"] + failed_queue_names + groups["remaining"]:
        if name and name not in ordered_names:
            ordered_names.append(name)
    all_unresolved = available(ordered_names)
    failed_only = available(failed_queue_names)
    remaining_only = available(groups["remaining"])
    if mode in {"all", "failed", "remaining"}:
        chosen = {"all": all_unresolved, "failed": failed_only, "remaining": remaining_only}[mode]
        return {"action": "run", "items": chosen} if chosen else None
    if not (sys.stdin.isatty() and sys.stdout.isatty()):
        return None
    if not (all_unresolved or failed_rows):
        return None
    counts = {
        "all": len(all_unresolved),
        "failed": len(failed_only),
        "remaining": len(remaining_only),
        "collect_failed": len(failed_rows),
        "delete_failed": len(queued_failed_rows),
    }
    options = [
        {"key": str(row["key"]), "label": str(row["label"]), "description": str(row["description"])}
        for row in _resume_action_options(counts, len(_visible_history_entries(root)))
    ]
    action = _interactive_choice_menu(
        "SMART RESUME — LẦN CHẠY CÓ CÔNG VIỆC GẦN NHẤT CÓ PATCH LỖI",
        f"Rollback replay={len(groups['replay'])} | Failed={len(failed_rows)} | Remaining/blocked={len(groups['remaining'])}",
        options,
    )
    if action in {None, "normal"}:
        return None
    if action == "history":
        return {"action": "history"}
    if action == "all":
        return {"action": "run", "items": all_unresolved} if all_unresolved else None
    if action == "remaining":
        return {"action": "run", "items": remaining_only} if remaining_only else None
    if action == "failed":
        rows = _select_failed_rows(queued_failed_rows, purpose="RETRY") if len(queued_failed_rows) > 1 else queued_failed_rows
        if rows is None:
            return None
        names = {str(row.get("_recovery_queue_name") or _recovery_row_queue_name(row) or "") for row in rows}
        selected = [item for item in failed_only if item.name in names]
        return {"action": "run", "items": selected} if selected else None
    if action == "collect_failed":
        rows = _select_failed_rows(failed_rows, purpose="COLLECT SOURCE") if len(failed_rows) > 1 else failed_rows
        return {"action": "collect_failed", "rows": rows} if rows else None
    if action == "delete_failed":
        rows = _select_failed_rows(queued_failed_rows, purpose="XÓA KHỎI QUEUE") if len(queued_failed_rows) > 1 else queued_failed_rows
        return {"action": "delete_failed", "rows": rows} if rows else None
    return None

def _recipe_project_key(root: Path) -> str | None:
    # Recipe identity is a reproducibility boundary.  An invalid local config
    # must not silently degrade into an unbound recipe.
    cfg = load_project_config(root)
    project = cfg.get("project") if isinstance(cfg, dict) else None
    value = project.get("key") if isinstance(project, dict) else None
    return str(value) if isinstance(value, str) and value else None


def _write_batch_recipe(root: Path, path: Path, chosen: list[QueueItem], metas: dict[str, PatchMeta], *, failure_policy: str, transaction_policy: str) -> None:
    packages = []
    for item in chosen:
        meta = metas.get(item.name)
        if meta is None or not meta.package_sha256:
            continue
        packages.append({"name": item.name, "sha256": meta.package_sha256, "patch_id": meta.patch_id})
    data = {
        "format":"python-patch-tool-batch-recipe", "format_version":1, "tool_version":VERSION,
        "project_key": _recipe_project_key(root),
        "failure_policy": failure_policy, "transaction_policy": transaction_policy,
        "packages": packages,
    }
    if not path.is_absolute():
        path = root / path
    path.parent.mkdir(parents=True, exist_ok=True)
    _atomic_json(path, data)
    print(f"BATCH RECIPE: {path}")


def _recipe_identity_map(root: Path, raw_path: str | None) -> dict[str,str]:
    if raw_path is None:
        return {}
    path = Path(raw_path)
    if not path.is_absolute(): path = root / path
    try:
        if path.is_symlink() or not path.is_file(): return {}
        data = json.loads(path.read_text(encoding="utf-8"), object_pairs_hook=_reject_duplicate_json_pairs)
        rows = data.get("packages") if isinstance(data,dict) else None
        out: dict[str,str] = {}
        for row in rows or []:
            if not isinstance(row,dict): continue
            name=row.get("name"); sha=row.get("sha256")
            if isinstance(name,str) and Path(name).name==name and isinstance(sha,str) and re.fullmatch(r"[0-9a-fA-F]{64}",sha):
                out[name]=sha.lower()
        return out
    except Exception:
        return {}


def _load_batch_recipe(root: Path, path: Path, items: list[QueueItem]) -> tuple[list[QueueItem], str | None, str | None]:
    if not path.is_absolute():
        path = root / path
    if path.is_symlink() or not path.is_file():
        raise BatchPlanError(f"batch recipe is missing/unsafe: {path}", kind="recipe_invalid")
    try:
        data = json.loads(path.read_text(encoding="utf-8"), object_pairs_hook=_reject_duplicate_json_pairs)
    except Exception as exc:
        raise BatchPlanError(f"cannot parse batch recipe: {type(exc).__name__}: {exc}", kind="recipe_invalid") from exc
    if not isinstance(data, dict) or data.get("format") != "python-patch-tool-batch-recipe" or data.get("format_version") != 1:
        raise BatchPlanError("unsupported batch recipe format", kind="recipe_invalid")
    expected_key = data.get("project_key")
    actual_key = _recipe_project_key(root)
    if expected_key is not None and expected_key != actual_key:
        raise BatchPlanError(f"batch recipe project mismatch: recipe={expected_key!r} local={actual_key!r}", kind="project_mismatch")
    rows = data.get("packages")
    if not isinstance(rows, list) or not rows:
        raise BatchPlanError("batch recipe packages[] is empty", kind="recipe_invalid")
    by_name = {x.name:x for x in items if x.kind == "PATCH"}
    chosen: list[QueueItem] = []
    for row in rows:
        if not isinstance(row, dict):
            raise BatchPlanError("batch recipe package entry must be an object", kind="recipe_invalid")
        name = row.get("name"); sha = row.get("sha256"); recipe_patch_id = row.get("patch_id")
        if (
            not isinstance(name, str) or Path(name).name != name
            or not isinstance(sha, str) or not re.fullmatch(r"[0-9a-fA-F]{64}", sha)
            or not isinstance(recipe_patch_id, str) or not recipe_patch_id
        ):
            raise BatchPlanError("batch recipe contains invalid package identity", kind="recipe_invalid")
        item = by_name.get(name)
        if item is None:
            raise BatchPlanError(f"batch recipe package is not present in patchs/: {name}", kind="recipe_package_missing")
        actual = stable_package_sha256(root/"patchs"/name)
        if actual.lower() != sha.lower():
            raise BatchPlanError(f"batch recipe SHA mismatch for {name}: expected={sha.lower()} actual={actual}", kind="package_input_changed")
        try:
            actual_meta = load_patch_meta(root, item.name)
        except BatchPlanError:
            raise
        except Exception as exc:
            raise BatchPlanError(f"cannot read batch recipe package metadata for {name}: {type(exc).__name__}: {exc}", kind="recipe_invalid") from exc
        if actual_meta.patch_id != recipe_patch_id:
            raise BatchPlanError(
                f"batch recipe patch_id mismatch for {name}: expected={recipe_patch_id!r} actual={actual_meta.patch_id!r}",
                kind="recipe_invalid",
            )
        chosen.append(item)
    failure = data.get("failure_policy")
    transaction = data.get("transaction_policy")
    if failure not in {None,"fail_fast","continue_independent"} or transaction not in {None,"patch","batch"}:
        raise BatchPlanError("batch recipe contains invalid policy", kind="recipe_invalid")
    return chosen, failure, transaction


_PROTOCOL_PLAN_ITEMS = 4096
_PROTOCOL_PLAN_CONFLICTS = 1024
_PROTOCOL_PLAN_OVERLAP = 64
_PROTOCOL_PLAN_DEPENDS = 128
_PROTOCOL_PLAN_WARNINGS = 256


def _plan_resource_projection(resources: dict[str, object] | None) -> dict[str, object] | None:
    if not isinstance(resources, dict):
        return None
    out: dict[str, object] = {"status": _safe_display(str(resources.get("status") or "UNKNOWN"))[:64]}
    for key in (
        "actual_project_free_bytes",
        "required_project_free_bytes",
        "actual_temp_free_bytes",
        "required_temp_free_bytes",
    ):
        value = resources.get(key)
        if isinstance(value, int) and not isinstance(value, bool) and value >= 0:
            out[key] = value
    return out


def _plan_previous_action_projection(action: dict[str, object] | None) -> dict[str, object] | None:
    if not isinstance(action, dict):
        return None
    return {
        "action": _safe_display(str(action.get("action") or ""))[:64],
        "reason": _safe_display(str(action.get("reason") or ""))[:512],
    }


def _plan_conflict_projection(rows: list[dict[str, object]]) -> list[dict[str, object]]:
    out: list[dict[str, object]] = []
    for row in rows[:_PROTOCOL_PLAN_CONFLICTS]:
        if not isinstance(row, dict):
            continue
        overlap = [
            _safe_display(str(value))[:1024]
            for value in (row.get("overlap") or [])[:_PROTOCOL_PLAN_OVERLAP]
            if isinstance(value, str)
        ]
        out.append({
            "left": _safe_display(str(row.get("left") or ""))[:1024],
            "left_patch_id": _safe_display(str(row.get("left_patch_id") or ""))[:512],
            "right": _safe_display(str(row.get("right") or ""))[:1024],
            "right_patch_id": _safe_display(str(row.get("right_patch_id") or ""))[:512],
            "relation": _safe_display(str(row.get("relation") or ""))[:128],
            "dependency_ordered": bool(row.get("dependency_ordered")),
            "overlap": overlap,
        })
    return out


def _plan_item_projection(index: int, item: QueueItem, meta: PatchMeta, id_reuse_count: int) -> dict[str, object]:
    return {
        "index": index,
        "name": _safe_display(item.name)[:1024],
        "patch_id": _safe_display(str(meta.patch_id or ""))[:512],
        "package_sha256": str(meta.package_sha256 or "")[:64],
        "target_count": len(meta.effective_targets),
        "depends_on": [
            _safe_display(str(value))[:512]
            for value in list(meta.depends_on)[:_PROTOCOL_PLAN_DEPENDS]
        ],
        "id_reuse_count": max(0, int(id_reuse_count)),
    }


def _plan_preview_projection(item: QueueItem, rc: int, result: dict[str, object] | None) -> dict[str, object]:
    result = result if isinstance(result, dict) else {}
    diagnosis = result.get("diagnosis") if isinstance(result.get("diagnosis"), dict) else {}
    preflight = result.get("preflight") if isinstance(result.get("preflight"), dict) else {}
    targets = [value for value in (preflight.get("target_paths") or []) if isinstance(value, str)]
    status = _safe_display(str(result.get("status") or ("PASS" if rc == 0 else "FAIL")))[:64]
    result_rc = result.get("rc")
    safe_rc = int(result_rc) if isinstance(result_rc, int) and not isinstance(result_rc, bool) else int(rc)
    return {
        "name": _safe_display(item.name)[:1024],
        "status": status,
        "rc": safe_rc,
        "stage": _safe_display(str(result.get("stage") or "preview"))[:64],
        "diagnosis_kind": _safe_display(str(diagnosis.get("kind") or ""))[:128],
        "message": _safe_display(str(diagnosis.get("message") or ""))[:1024],
        "target_count": len(targets),
    }


def _plan_preview_item(root: Path, item: QueueItem) -> tuple[int, dict[str, object] | None]:
    """Run the historical read-only preview while capturing its existing structured result."""
    if item.kind != "PATCH":
        print("PREVIEW: chỉ áp dụng cho PATCH.")
        return 2, None
    with tempfile.TemporaryDirectory(prefix="ptv-plan-preview-") as temp_dir:
        result_path = Path(temp_dir) / "preview-result.json"
        env = dict(os.environ)
        env["PTV_PATCH_RESULT_FILE"] = str(result_path)
        try:
            rc = _run_foreground_child(
                root,
                _runner_command(root, "preview", item),
                env=env,
                timeout=1830,
                label="PATCH preview",
            )
        except KeyboardInterrupt:
            return 130, None
        result = _load_json(result_path) if result_path.is_file() else None
        return rc, result if isinstance(result, dict) else None


def _emit_plan_snapshot(
    *,
    status: str,
    failure_policy: str,
    transaction_policy: str,
    items: list[dict[str, object]] | None = None,
    previous_failure_action: dict[str, object] | None = None,
    static_conflicts: list[dict[str, object]] | None = None,
    resources: dict[str, object] | None = None,
    previews: list[dict[str, object]] | None = None,
    warnings: list[str] | None = None,
    error_kind: str = "",
    error_message: str = "",
) -> None:
    payload: dict[str, object] = {
        "status": _safe_display(status)[:64],
        "failure_policy": _safe_display(failure_policy)[:64],
        "transaction_policy": _safe_display(transaction_policy)[:64],
        "items": list(items or [])[:_PROTOCOL_PLAN_ITEMS],
        "previous_failure_action": previous_failure_action,
        "static_conflicts": list(static_conflicts or [])[:_PROTOCOL_PLAN_CONFLICTS],
        "resources": resources,
        "previews": list(previews or [])[:_PROTOCOL_PLAN_ITEMS],
        "warnings": [
            _safe_display(str(value))[:1024]
            for value in list(warnings or [])[:_PROTOCOL_PLAN_WARNINGS]
        ],
    }
    if error_kind or error_message:
        payload["error"] = {
            "kind": _safe_display(error_kind or "plan_failed")[:128],
            "message": _safe_display(error_message)[:1024],
        }
    _emit_protocol_event("plan_snapshot", **payload)


def _plan_queue(
    root: Path, *, export_recipe: str | None = None,
    failure_policy_override: str | None = None, transaction_policy_override: str | None = None,
) -> int:
    """Read-only batch plan over all queued PATCHes; COLLECT requests are listed but not planned."""
    previous = _load_previous_run(root)
    cfg, config_warnings = _load_zero_argument_config(root)
    failure_policy = failure_policy_override or str(cfg.get("failure_policy") or "continue_independent")
    transaction_policy = transaction_policy_override or str(cfg.get("transaction_policy") or "patch")
    all_warnings = list(config_warnings)
    for warning in config_warnings:
        print(f"[PTV v{VERSION} WARNING] {_safe_display(warning)}")
    try:
        items, warnings = discover_queue(root)
    except QueueSafetyError as exc:
        print(f"PLAN FAIL — queue safety: {_safe_display(str(exc))}", file=sys.stderr)
        _emit_plan_snapshot(
            status="blocked",
            failure_policy=failure_policy,
            transaction_policy=transaction_policy,
            warnings=all_warnings,
            error_kind="queue_safety",
            error_message=str(exc),
        )
        return 2
    all_warnings.extend(warnings)
    for warning in warnings:
        print(f"[PTV v{VERSION} WARNING] {_safe_display(warning)}")
    chosen = [x for x in items if x.kind == "PATCH"]
    if not chosen:
        print("PLAN: no PATCH package is waiting in patchs/.")
        _emit_plan_snapshot(
            status="empty",
            failure_policy=failure_policy,
            transaction_policy=transaction_policy,
            warnings=all_warnings,
        )
        return 0
    try:
        chosen, metas, previous_action = _build_batch_plan(root, chosen, items, _planning_previous(root, previous))
    except Exception as exc:
        kind = getattr(exc, "kind", "batch_plan_invalid")
        print(f"PLAN FAIL — {kind}: {_safe_display(str(exc))}", file=sys.stderr)
        _emit_plan_snapshot(
            status="blocked",
            failure_policy=failure_policy,
            transaction_policy=transaction_policy,
            warnings=all_warnings,
            error_kind=str(kind),
            error_message=str(exc),
        )
        return 2
    ordered_metas = [metas[x.name] for x in chosen if x.name in metas]
    tx_issues = transaction_compatibility(ordered_metas, transaction_policy)
    if tx_issues:
        print(f"BATCH PLAN FAIL — transaction_policy={transaction_policy} is incompatible:", file=sys.stderr)
        for issue in tx_issues:
            print(f"  - {_safe_display(issue)}", file=sys.stderr)
        _emit_plan_snapshot(
            status="blocked",
            failure_policy=failure_policy,
            transaction_policy=transaction_policy,
            previous_failure_action=_plan_previous_action_projection(previous_action),
            warnings=all_warnings,
            error_kind="transaction_incompatible",
            error_message=" | ".join(str(issue) for issue in tx_issues[:16]),
        )
        return 2

    conflicts = analyze_static_conflicts(ordered_metas)
    plan_items: list[dict[str, object]] = []
    print("BATCH PLAN — READ ONLY")
    print(f"BATCH POLICY: failure={failure_policy} | transaction={transaction_policy}")
    for i,item in enumerate(chosen,1):
        meta = metas[item.name]
        deps = ",".join(meta.depends_on) if meta.depends_on else "-"
        print(f"  {i}. {_safe_display(item.name)} | id={_safe_display(meta.patch_id)} | sha={str(meta.package_sha256)[:12]} | targets={len(meta.effective_targets)} | depends_on={deps}")
        old = ledger_id_reuse(root, meta.patch_id, str(meta.package_sha256 or "")) if meta.package_sha256 else []
        plan_items.append(_plan_item_projection(i, item, meta, len(old)))
        if old:
            print(f"     WARNING PATCH ID REUSE: {len(old)} prior SHA variant(s)")
    if previous_action:
        print(f"PREVIOUS FAILURE ACTION: {previous_action.get('action')} | {previous_action.get('reason','')}")
    if conflicts:
        print("STATIC CONFLICTS:")
        for row in conflicts:
            label = "ORDER-DEPENDENT" if row.get("relation") == "order_dependent_overlap" else "DEPENDENCY-ORDERED"
            print(f"  [{label}] {row.get('left')} <-> {row.get('right')} | {', '.join(row.get('overlap') or [])}")
    else:
        print("STATIC CONFLICTS: none from declared/effective targets")
    targets = sorted({rel for meta in ordered_metas for rel in meta.effective_targets})
    resources = disk_preflight(root,[native_queue_package(root, x.name) for x in chosen],targets)
    print(f"RESOURCE PREFLIGHT: {resources.get('status')} | project_free={resources.get('actual_project_free_bytes')} required={resources.get('required_project_free_bytes')} | temp_free={resources.get('actual_temp_free_bytes')} required={resources.get('required_temp_free_bytes')}")
    resource_projection = _plan_resource_projection(resources)
    conflict_projection = _plan_conflict_projection(conflicts)
    previous_projection = _plan_previous_action_projection(previous_action)
    if resources.get("status") != "PASS":
        _emit_plan_snapshot(
            status="blocked",
            failure_policy=failure_policy,
            transaction_policy=transaction_policy,
            items=plan_items,
            previous_failure_action=previous_projection,
            static_conflicts=conflict_projection,
            resources=resource_projection,
            warnings=all_warnings,
            error_kind="insufficient_disk_space",
            error_message="resource preflight did not pass",
        )
        return 2

    preview_rc = 0
    preview_rows: list[dict[str, object]] = []
    for item in chosen:
        print(f"\n--- PREVIEW {item.name} ---")
        rc, structured = _plan_preview_item(root,item)
        preview_rows.append(_plan_preview_projection(item, rc, structured))
        if rc and not preview_rc:
            preview_rc = rc

    if export_recipe is not None:
        try:
            _write_batch_recipe(root, Path(export_recipe), chosen, metas, failure_policy=failure_policy, transaction_policy=transaction_policy)
        except Exception as exc:
            print(f"PLAN FAIL — recipe export: {type(exc).__name__}: {exc}",file=sys.stderr)
            _emit_plan_snapshot(
                status="blocked",
                failure_policy=failure_policy,
                transaction_policy=transaction_policy,
                items=plan_items,
                previous_failure_action=previous_projection,
                static_conflicts=conflict_projection,
                resources=resource_projection,
                previews=preview_rows,
                warnings=all_warnings,
                error_kind="recipe_export_failed",
                error_message=f"{type(exc).__name__}: {exc}",
            )
            return 2

    _emit_plan_snapshot(
        status="ready" if preview_rc == 0 else "preview_failed",
        failure_policy=failure_policy,
        transaction_policy=transaction_policy,
        items=plan_items,
        previous_failure_action=previous_projection,
        static_conflicts=conflict_projection,
        resources=resource_projection,
        previews=preview_rows,
        warnings=all_warnings,
        error_kind="preview_failed" if preview_rc else "",
        error_message="one or more PATCH previews failed" if preview_rc else "",
    )
    return preview_rc


def _persist_queue_report_side_effects(root: Path, report: dict[str, object]) -> None:
    """Persist/report one completed queue run; execution policy stays in _run_queue."""
    _finalize_batch_artifacts(root, report)
    strict = exact_agent_runtime_queue(root) is not None
    if strict:
        report["private_runtime_v3"] = True
    _write_run_report(root, report)
    try:
        _update_unresolved_registry(root, report)
    except Exception as exc:
        if strict:
            raise
        print(f"[PTV v{VERSION} WARNING] could not update unresolved-failure registry: {type(exc).__name__}: {exc}", file=sys.stderr)
    try:
        _serialized_state_write(update_patch_ledger)(root, report)
    except Exception as exc:
        if strict:
            raise
        print(f"[PTV v{VERSION} WARNING] could not update PATCH ledger: {type(exc).__name__}: {exc}", file=sys.stderr)
    if strict:
        _sync_state_directory(root / "artifacts" / "patch_tool")
        _sync_state_directory(root / "artifacts")
        _sync_state_directory(root)
    if len(report.get("selected") or []) > 1:
        status = str(report.get("status") or "")
        # Native runs must terminate after publishing their final result.
        # A PTY history menu would otherwise leave batch PATCH alive forever.
        native = bool(os.environ.get("TASKDECK_PATCH_EVENT_FD", "").strip() or
                      os.environ.get("TASKDECK_PATCH_COMMAND_FD", "").strip())
        if not native and sys.stdin.isatty() and sys.stdout.isatty():
            _batch_report_menu(root, report)
        else:
            _print_batch_overview(root, report, stream=sys.stderr if status == "FAIL" else sys.stdout)


def _run_queue(root: Path, **kwargs):
    # Acquire the private lease only after native selection, then keep it
    # across planning, child execution, strict publication and terminal event.
    with ExitStack() as private_stack:
        return _run_queue_impl(root, private_stack=private_stack, **kwargs)


def _run_queue_impl(
    root: Path, *, private_stack: ExitStack, failure_policy_override: str | None = None, transaction_policy_override: str | None = None,
    force_resume: bool = False, resume_mode: str | None = None, recipe_path: str | None = None,
    zero_argument_invocation: bool = False, explicit_patch_specs: list[str] | None = None,
    select_all: bool = False, select_spec: str | None = None, no_validation: bool = False,
):
    global _ACTIVE_RUN_ID, _LAST_EXECUTION_DETAILS
    exact_name = _agent_exact_queue_name()
    private = exact_agent_runtime_queue(root)
    deferred_terminal: list[dict[str, object]] = []
    if private is not None and not exact_name:
        raise QueueSafetyError("private runtime requires exact native selection")
    if exact_name and (force_resume or recipe_path is not None or explicit_patch_specs or select_all or select_spec is not None):
        raise QueueSafetyError("exact Agent queue requires a native prompt selection")
    started_mono = time.monotonic()
    started_at = _utc_now()
    run_id = f"{int(time.time()*1000000)}_{os.getpid()}"
    _ACTIVE_RUN_ID = run_id
    queue_safety_error: str | None = None
    recipe_chosen: list[QueueItem] | None = None
    recipe_failure: str | None = None
    recipe_transaction: str | None = None
    recipe_error: Exception | None = None
    try:
        items, warnings = discover_queue(root)
    except QueueSafetyError as exc:
        items, warnings = [], []
        queue_safety_error = str(exc)
    if exact_name and (queue_safety_error is not None or len(items) != 1 or items[0].name != exact_name or items[0].kind != "PATCH"):
        raise QueueSafetyError("approved Agent package is unavailable")
    if exact_name and stable_package_sha256(native_queue_package(root, exact_name)).lower() != os.environ.get("TASKDECK_PATCH_AGENT_EXACT_SHA256"):
        raise QueueSafetyError("approved Agent package digest changed")

    # A zero-argument invocation with no runnable PATCH/COLLECT is not a run.
    # Exit before touching LAST_RUN/history/registry/run artifacts.  Discovery
    # warnings (for example a handoff ZIP with no patch signature) remain visible
    # so the operator still understands why the queue is empty.  Preserve the
    # v6.17.12 operator workflow: on an interactive terminal, an empty queue
    # opens the existing HISTORY browser after status/health.  Reviewing history
    # must not manufacture an IDLE run or overwrite LAST_RUN.
    if zero_argument_invocation and recipe_path is None and queue_safety_error is None and not items:
        # Native TaskDeck Queue must stay command-responsive even when there is
        # no runnable item.  This keeps Refresh Queue available and gives
        # structured SKIPPED rows a safe Python-owned Delete action.  Terminal
        # invocations retain the historical zero-work History landing.
        if os.environ.get("TASKDECK_PATCH_COMMAND_FD", "").strip():
            native_handled, _native_choice = _protocol_queue_selection(
                [],
                "none",
                set(),
                root=root,
            )
            if native_handled:
                _ACTIVE_RUN_ID = None
                _LAST_EXECUTION_DETAILS = []
                return 0
        for warning in warnings:
            print(f"[PTV v{VERSION} WARNING] {_safe_display(warning)}")
        print("AUTO STATUS: IDLE — no runnable patch/collect package is waiting in patchs/.")
        print_health(root, compact=True)
        # HISTORY is the zero-work landing page even when a task runner is
        # non-TTY.  In non-interactive mode the browser prints the history list
        # and exits cleanly on EOF; in a terminal it remains interactive.
        _zero_work_history_landing(root)
        _ACTIVE_RUN_ID = None
        _LAST_EXECUTION_DETAILS = []
        return 0

    previous = _load_previous_run(root)
    # Automatic resume is about the immediately recorded real run.  Do not
    # fall back to arbitrary older history here; persistent unresolved failures
    # are enforced separately by the dependency planner.
    meaningful_previous = previous if _is_meaningful_run(previous) else None
    history_replay_sha = _unresolved_replay_identities(root)
    history_replay_sha.update(_previous_replay_identities(meaningful_previous))
    resume_items = _resume_items(root, _manual_previous(meaningful_previous))
    if force_resume:
        _print_resume_hint(root, _manual_previous(meaningful_previous))

    # Recipe identity is a pre-mutation contract. Parse/project-bind/SHA-check it
    # before duplicate-history cleanup can move any queue package to ignore.
    # A malformed/tampered recipe must fail with the queue byte-for-byte intact.
    if recipe_path is not None and queue_safety_error is None:
        try:
            if failure_policy_override is not None or transaction_policy_override is not None:
                raise BatchPlanError(
                    "batch recipe owns failure_policy/transaction_policy; CLI policy overrides are not allowed with --recipe (create a new recipe with plan overrides instead)",
                    kind="recipe_invalid",
                )
            recipe_chosen, recipe_failure, recipe_transaction = _load_batch_recipe(root, Path(recipe_path), items)
            for item in recipe_chosen:
                try:
                    history_replay_sha[item.name] = stable_package_sha256(native_queue_package(root, item.name)).lower()
                except Exception:
                    pass
        except Exception as exc:
            recipe_error = exc

    session_duplicates: list[SessionDuplicate] = []
    local_duplicates: list[LocalDuplicate] = []
    session_duplicate_warnings: list[str] = []
    duplicate_warnings: list[str] = []
    ignore_warnings: list[str] = []
    if recipe_error is None and recipe_chosen is None:
        # When an operator opens an additional native Queue during an active
        # worker, merely discovering packages must never unlink, rename or
        # retire a file another PATCH/COLLECT process may still be using.
        # Keep all queue entries selectable; execution snapshots and SHA
        # checks still provide the authoritative safety controls.
        if exact_name or os.environ.get("TASKDECK_PATCH_PRESERVE_QUEUE_INPUTS", "").strip() == "1":
            session_duplicate_warnings.append(
                "Concurrent Patch Tool execution: automatic duplicate cleanup is paused; all queued files are preserved"
            )
        else:
            items, session_duplicates, session_duplicate_warnings = _split_session_duplicate_patches(root, items, history_replay_sha=history_replay_sha)
            items, local_duplicates, duplicate_warnings = _split_local_duplicate_patches(root, items, history_replay_sha=history_replay_sha)
            local_duplicates, ignore_warnings = _move_local_duplicates_to_ignore(root, local_duplicates)
            duplicate_warnings = [*duplicate_warnings, *ignore_warnings]
    elif recipe_chosen is not None:
        # A recipe is an exact named/SHA-bound execution set.  Do not mutate
        # unrelated queue entries via ordinary duplicate cleanup, and do not
        # suppress recipe packages merely because identical bytes appear in
        # local history.
        session_duplicate_warnings.append("batch recipe active: duplicate-history cleanup is scoped out; only recipe packages will execute")
    printed_warnings = set()
    for warning in [*warnings, *session_duplicate_warnings, *duplicate_warnings]:
        if warning in printed_warnings: continue
        printed_warnings.add(warning)
        print(f"[PTV v{VERSION} WARNING] {_safe_display(warning)}")
    if local_duplicates:
        _print_local_duplicate_skips(local_duplicates)

    cfg, config_warnings = _load_zero_argument_config(root)
    for warning in config_warnings:
        print(f"[PTV v{VERSION} WARNING] {_safe_display(warning)}")
    failure_policy = failure_policy_override or str(cfg.get("failure_policy") or "continue_independent")
    transaction_policy = transaction_policy_override or str(cfg.get("transaction_policy") or "patch")
    if failure_policy not in {"fail_fast", "continue_independent"}: failure_policy = "continue_independent"
    if transaction_policy not in {"patch", "batch"}: transaction_policy = "patch"
    # A private execution is exactly one approved item. Per-PATCH rollback
    # remains authoritative; batch requeue cannot recreate an approval.
    if private is not None and transaction_policy == "batch":
        raise QueueSafetyError("private runtime requires per-PATCH transaction policy")
    batch_preflight_rows: list[dict[str, object]] = []
    previous_action: dict[str, object] | None = None
    resume_action_report: dict[str, object] | None = None
    batch_transaction: dict[str, object] | None = None
    static_conflicts: list[dict[str, object]] = []
    resource_preflight_report: dict[str, object] | None = None
    # Historical v5.12 audit contract: runnable packages that the operator did
    # not select remain in patchs/ and are recorded explicitly.  Keep this as
    # report metadata only; it must never change execution or duplicate logic.
    user_not_selected_names: list[str] = []
    if recipe_path is not None and recipe_error is None:
        if failure_policy_override is None and recipe_failure:
            failure_policy = str(recipe_failure)
        if transaction_policy_override is None and recipe_transaction:
            transaction_policy = str(recipe_transaction)

    def finish_report(status: str, rc: int, *, chosen: list[QueueItem] | None = None, executed=None, remaining=None, failed_item=None):
        chosen = chosen or []; executed = executed or []; remaining = remaining or []
        public_previous = _manual_previous(meaningful_previous)
        report: dict[str, object] = {
            "format": "python-patch-tool-last-run", "format_version": 2, "tool_version": VERSION,
            "run_id": run_id, "started_at": started_at, "finished_at": _utc_now(),
            "elapsed_seconds": round(time.monotonic() - started_mono, 3), "status": status, "exit_code": int(rc),
            "selected": [item.name for item in chosen], "execution_order": [name for name, _ in executed],
            "user_not_selected": list(user_not_selected_names),
            "results": list(_LAST_EXECUTION_DETAILS), "not_executed": [item.name for item in remaining],
            "failed_item": failed_item, "failure_policy": failure_policy, "transaction_policy": transaction_policy,
            "batch_preflight": list(batch_preflight_rows), "previous_failure_action": previous_action,
            "resume_action": resume_action_report, "batch_transaction": batch_transaction,
            "static_conflicts": list(static_conflicts), "resource_preflight": resource_preflight_report,
            "session_duplicates_removed": [
                {"name": d.item.name, "canonical": d.canonical_name, "sha256": d.sha256, "removed": d.removed}
                for d in session_duplicates
            ],
            "local_history_skipped": [
                {"name": d.item.name, "history_name": d.history_name, "sha256": d.sha256,
                 "ignore_path": f"patchs/ignore/{d.ignored_name}" if d.ignored_name else None}
                for d in local_duplicates
            ],
            "previous_resume_items": resume_items if status != "IDLE" else [],
            "previous_failed_item": (public_previous.get("failed_item") or public_previous.get("previous_failed_item")) if isinstance(public_previous, dict) else None,
        }
        if private is None:
            _emit_preexecution_failure_details(list(_LAST_EXECUTION_DETAILS))
            _persist_queue_report_side_effects(root, report)
        else:
            # Never publish authoritative terminal proof on a partial state
            # write. The source may already have changed; leave it UNKNOWN,
            # not a fabricated failure or a replay instruction.
            try:
                _persist_queue_report_side_effects(root, report)
            except Exception as exc:
                raise QueueSafetyError("private terminal publication incomplete; preserve input and evidence for review") from exc
            if status == "PASS" and not deferred_terminal:
                raise QueueSafetyError("private PASS lacks terminal item evidence")
            if deferred_terminal:
                if (len(deferred_terminal) != 1 or len(chosen) != 1
                        or deferred_terminal[0].get("name") != exact_name
                        or deferred_terminal[0].get("run_id") != run_id
                        or deferred_terminal[0].get("rc") != rc
                        or (status == "PASS") != (deferred_terminal[0].get("status") == "PASS")):
                    raise QueueSafetyError("private terminal evidence mismatch; manual review required")
                # Actual private child must have returned exact structured
                # evidence and all observed managed groups must be quiescent.
                # If event delivery fails, retain the fence for review.
                _publish_private_terminal_proof(private, deferred_terminal[0], executed=True)
                if not _emit_protocol_event("item_finished", **deferred_terminal[0]):
                    raise QueueSafetyError("private terminal event unavailable; workspace mutation fenced")
                finish_private_crash_fence(root, os.environ.get("PTV_PARENT_MUTATION_LOCK_TOKEN", ""))
            elif status != "PASS" and len(chosen) == 1 and chosen[0].name == exact_name:
                rows = [dict(row) for row in _LAST_EXECUTION_DETAILS if row.get("name") == exact_name]
                if len(rows) == 1 and rows[0].get("status") == "PREFLIGHT_FAIL":
                    rows[0].pop("started_at", None)
                if len(rows) == 1 and rows[0].get("status") == "PREFLIGHT_FAIL":
                    _emit_preexecution_failure_details(rows, private=private)
        return rc

    if recipe_error is not None:
        kind = getattr(recipe_error, "kind", "recipe_invalid")
        failure_line = f"BATCH RECIPE FAIL — project unchanged | {kind}: {_safe_display(str(recipe_error))}"
        _LAST_EXECUTION_DETAILS = [{
            "name": Path(recipe_path).name if recipe_path else "BATCH_RECIPE.json",
            "kind": "RECIPE", "status": "PREFLIGHT_FAIL", "rc": 2,
            "diagnosis": {"kind": kind, "message": str(recipe_error)},
            "output_tail": failure_line,
        }]
        print(failure_line, file=sys.stderr)
        return finish_report("FAIL", 2, failed_item=Path(recipe_path).name if recipe_path else "BATCH_RECIPE.json")

    if queue_safety_error is not None:
        print(f"[PTV v{VERSION} ERROR] QUEUE SAFETY: {_safe_display(queue_safety_error)}", file=sys.stderr)
        return finish_report("FAIL", 2)
    if not items:
        if session_duplicates:
            print("AUTO STATUS: IDLE — no new runnable package remains after duplicate filtering."); _print_session_duplicate_removals(session_duplicates)
        elif local_duplicates:
            print("AUTO STATUS: IDLE — local duplicate PATCHes were moved to patchs/ignore; no runnable package remains.")
        else:
            print("AUTO STATUS: IDLE — no runnable patch/collect package is waiting in patchs/.")
        print_health(root, compact=True)
        if zero_argument_invocation:
            if session_duplicates or local_duplicates:
                print("\nQUEUE CLEANUP SUMMARY — queue ban đầu có package nhưng tất cả đã bị duplicate/auto-filter.")
                if session_duplicates:
                    print(f"  Session duplicates removed : {len(session_duplicates)}")
                if local_duplicates:
                    print(f"  Local-history duplicates   : {len(local_duplicates)} (đã chuyển vào patchs/ignore khi có thể)")
            _zero_work_history_landing(root)
        # Zero-work invocations are not runs: do not create a run directory,
        # LAST_RUN/history entry, ledger update or unresolved-failure update.
        # Old history/registry remain intact for explicit review and planner
        # safety, but nothing from this invocation is persisted as a run.
        _ACTIVE_RUN_ID = None
        _LAST_EXECUTION_DETAILS = []
        return 0

    chosen = list(recipe_chosen) if recipe_chosen is not None else None
    explicit_selection_requested = bool(explicit_patch_specs) or bool(select_all) or select_spec is not None
    if chosen is None and explicit_selection_requested:
        try:
            chosen = _resolve_explicit_selection(
                root, items, patch_specs=explicit_patch_specs, select_all=select_all, select_spec=select_spec,
            )
            print("EXPLICIT SELECTION: " + ", ".join(item.name for item in chosen))
        except Exception as exc:
            failure_line = f"SELECTION FAIL — project unchanged | {_safe_display(str(exc))}"
            _LAST_EXECUTION_DETAILS = [{
                "name": "CLI_SELECTION", "kind": "SELECTION", "status": "PREFLIGHT_FAIL", "rc": 2,
                "diagnosis": {"kind": "selection_invalid", "message": str(exc)},
                "output_tail": failure_line,
            }]
            print(failure_line, file=sys.stderr)
            return finish_report("FAIL", 2, failed_item="CLI_SELECTION")
    # v6.20.2: persistent failed grouping; recovery no longer hijacks the next ordinary zero-argument run.
    # Smart Resume remains available explicitly through the ``resume`` command;
    # ordinary queue selection shows previous failed/replay items as a second
    # visual group instead.  Planner safety for unresolved predecessors is
    # unchanged and still applies after selection.
    if chosen is None and not explicit_selection_requested and force_resume:
        _emit_protocol_resume_snapshot(root, items, meaningful_previous)
        native_resume_handled, native_resume_decision = _protocol_resume_selection(root, items, meaningful_previous)
        while True:
            if native_resume_handled:
                decision = native_resume_decision
            else:
                try:
                    decision = _resume_selection(
                        root, items, meaningful_previous, mode=resume_mode, show_history=zero_argument_invocation,
                    )
                except KeyboardInterrupt:
                    print("\nCancelled by Ctrl+C.")
                    return finish_report("CANCELLED", 130)
            if isinstance(decision, dict) and str(decision.get("action") or "") == "history":
                # Native Resume owns only the navigation decision. TaskDeck opens
                # a dedicated native History session, so never enter the terminal
                # history browser on the native command path.
                if native_resume_handled:
                    return finish_report("CANCELLED", 0)
                _history_browser(root)
                continue
            break
        if isinstance(decision, dict):
            action = str(decision.get("action") or "")
            if action == "run":
                chosen = list(decision.get("items") or [])
                if chosen:
                    print(f"SMART RESUME SELECTED: {len(chosen)} item(s)")
            elif action == "collect_failed":
                rows = list(decision.get("rows") or [])
                failed_names = [str(row.get("name") or "unknown") for row in rows]
                rc, requests, executed = _execute_failed_patch_collects(root, rows)
                resume_action_report = {"action": "collect_failed", "failed_patches": failed_names, "requests": [x.name for x in requests]}
                status = "PASS" if rc == 0 else "FAIL"
                failed_item = next((str(d.get("name")) for d in _LAST_EXECUTION_DETAILS if d.get("status") == "FAIL"), None)
                return finish_report(status, rc, chosen=requests, executed=executed, failed_item=failed_item)
            elif action == "delete_failed":
                rows = list(decision.get("rows") or [])
                retired, retire_warnings = _retire_failed_rows(root, rows)
                for warning in retire_warnings:
                    print(f"[PTV v{VERSION} WARNING] {_safe_display(warning)}")
                resume_action_report = {"action": "delete_failed", "failed_patches": [str(row.get("name") or "unknown") for row in rows], "retired": retired}
                retired_names = {str(x.get("source")) for x in retired}
                resolved_rows = []
                for selected_row in rows:
                    qn = str(selected_row.get("_recovery_queue_name") or _recovery_row_queue_name(selected_row) or "")
                    if qn in retired_names:
                        resolved_rows.append(selected_row)
                _resolve_registry_rows(root, resolved_rows, "deleted_from_queue")
                for row in retired:
                    print(f"FAILED ITEM REMOVED FROM QUEUE: patchs/{_safe_display(str(row.get('source')))} -> patchs/ignore/{_safe_display(str(row.get('ignore_name')))}")
                items = [item for item in items if item.name not in retired_names]
                if not items:
                    print("AUTO STATUS: IDLE — selected failed PATCHes were removed; no runnable item remains.")
                    print_health(root, compact=True)
                    if zero_argument_invocation and sys.stdin.isatty() and sys.stdout.isatty():
                        _history_browser(root)
                    return finish_report("IDLE", 0)
    if chosen is None and not exact_name:
        chosen = _configured_auto_selection(root, items, cfg)
    if chosen is None:
        failed_group_names = _last_failed_queue_names(root, items, meaningful_previous)
        selector_items = _group_selector_items(items, failed_group_names)
        protocol_handled, protocol_chosen = _protocol_queue_selection(
            selector_items,
            "none" if exact_name else str(cfg.get("initial_selection", "none")),
            failed_group_names,
            root=root,
        )
        if protocol_handled:
            chosen = protocol_chosen
        elif exact_name:
            raise QueueSafetyError("exact Agent selection protocol unavailable")
        else:
            try:
                chosen = select_items(
                    root, selector_items, initial_selection=cfg.get("initial_selection", "none"),
                    selector_ui=cfg.get("selector_ui", "auto"), show_history=zero_argument_invocation,
                    failed_group_names=failed_group_names,
                )
            except KeyboardInterrupt:
                print("\nCancelled by Ctrl+C."); return finish_report("CANCELLED", 130)
    if chosen is None:
        print("Cancelled."); _print_session_duplicate_removals(session_duplicates); return finish_report("CANCELLED", 0)
    if not chosen:
        print("AUTO STATUS: IDLE — queue is empty or no runnable item remains; nothing executed.")
        _print_session_duplicate_removals(session_duplicates); return finish_report("IDLE", 0)

    if recipe_chosen is None:
        chosen_names_for_audit = {item.name for item in chosen}
        user_not_selected_names[:] = [item.name for item in items if item.name not in chosen_names_for_audit]
        if user_not_selected_names:
            print(f"USER NOT SELECTED: {len(user_not_selected_names)} runnable package(s) preserved in patchs/")

    if any(_agent_private_queue_name(item.name) and item.name != exact_name for item in chosen):
        raise QueueSafetyError("private Agent package requires exact approved selection")

    if private is not None:
        # TASKDECK_PRIVATE_MUTATION_FD_V1
        if os.name == "nt":
            raise QueueSafetyError("private runtime requires POSIX inherited mutation lease")
        old_fd = os.environ.get("PTV_PRIVATE_MUTATION_LOCK_FD")
        def restore_private_fd():
            if old_fd is None:
                os.environ.pop("PTV_PRIVATE_MUTATION_LOCK_FD", None)
            else:
                os.environ["PTV_PRIVATE_MUTATION_LOCK_FD"] = old_fd
        old_env = (os.environ.get("PTV_PARENT_MUTATION_LOCK_KEY"),
                   os.environ.get("PTV_PARENT_MUTATION_LOCK_TOKEN"))
        lease, key, token = _acquire_batch_mutation_lock(root)
        # Do not LOCK_UN or clear the token: an orphaned runner may still
        # own a duplicate of the open file description. Last close releases.
        private_stack.callback(lease.close)
        private_stack.callback(_restore_batch_mutation_env, old_env)
        private_stack.callback(restore_private_fd)
        os.environ["PTV_PRIVATE_MUTATION_LOCK_FD"] = str(lease.fileno())
        os.environ["PTV_PARENT_MUTATION_LOCK_KEY"] = key
        os.environ["PTV_PARENT_MUTATION_LOCK_TOKEN"] = token
        # Selection can wait arbitrarily long; refresh failure state only
        # once the source mutation lease is held, before planning.
        check_private_crash_fence(root)
        previous = _load_previous_run(root)
        meaningful_previous = previous if _is_meaningful_run(previous) else None

    # Resolve dependency order and enforce unresolved-predecessor handling before source changes.
    planner_observed_meta: dict[str, PatchMeta] = {}
    try:
        chosen, metas, previous_action = _build_batch_plan(root, chosen, items, _planning_previous(root, previous), observed_meta=planner_observed_meta)
    except Exception as exc:
        kind = getattr(exc, "kind", "batch_plan_invalid")
        failure_line = f"BATCH PREFLIGHT FAIL — project unchanged | {kind}: {_safe_display(str(exc))}"
        _LAST_EXECUTION_DETAILS = [{
            "name": x.name, "kind": x.kind, "status": "PREFLIGHT_FAIL" if i == 0 else "NOT_EXECUTED", "rc": 2 if i == 0 else None,
            "diagnosis": {"kind": kind, "message": str(exc)},
            "output_tail": failure_line if i == 0 else "",
        } for i, x in enumerate(chosen)]
        _bind_single_planner_failure(root, chosen, _LAST_EXECUTION_DETAILS, planner_observed_meta)
        print(failure_line, file=sys.stderr)
        return finish_report("FAIL", 2, chosen=chosen, remaining=chosen, failed_item=chosen[0].name if chosen else None)

    if exact_name and (len(chosen) != 1 or chosen[0].name != exact_name or chosen[0].kind != "PATCH" or stable_package_sha256(native_queue_package(root, exact_name)).lower() != os.environ.get("TASKDECK_PATCH_AGENT_EXACT_SHA256")):
        raise QueueSafetyError("planned Agent work differs from approved package")

    if metas:
        ordered_metas = [metas[item.name] for item in chosen if item.name in metas]
        static_conflicts = analyze_static_conflicts(ordered_metas)
        if static_conflicts:
            print("STATIC CONFLICT ANALYSIS:")
            for row in static_conflicts:
                label = "ORDER-DEPENDENT" if row.get("relation") == "order_dependent_overlap" else "DEPENDENCY-ORDERED"
                overlap = ",".join((row.get("overlap") or [])[:4])
                more = len(row.get("overlap") or []) - 4
                if more > 0: overlap += f",...(+{more})"
                print(f"  [{label}] {_safe_display(str(row.get('left')))} <-> {_safe_display(str(row.get('right')))} | {overlap}")
        for meta in ordered_metas:
            if meta.package_sha256:
                old_rows = ledger_id_reuse(root, meta.patch_id, meta.package_sha256)
                if old_rows:
                    old_shas = ", ".join(str(x.get("sha256",""))[:12] for x in old_rows[:3])
                    print(f"[PTV v{VERSION} WARNING] PATCH ID REUSE: {meta.patch_id} has prior different SHA(s): {old_shas}")
        all_targets = sorted({rel for meta in ordered_metas for rel in meta.effective_targets})
        resource_preflight_report = disk_preflight(root, [native_queue_package(root, x.name) for x in chosen], all_targets)
        print(
            "RESOURCE PREFLIGHT: " + str(resource_preflight_report.get("status"))
            + f" | project_free={resource_preflight_report.get('actual_project_free_bytes')} required={resource_preflight_report.get('required_project_free_bytes')}"
            + f" | temp_free={resource_preflight_report.get('actual_temp_free_bytes')} required={resource_preflight_report.get('required_temp_free_bytes')}"
        )
        if resource_preflight_report.get("status") != "PASS":
            failure_line = "BATCH PREFLIGHT FAIL — project unchanged | insufficient_disk_space"
            _LAST_EXECUTION_DETAILS = [{
                "name": x.name, "kind": x.kind, "status": "PREFLIGHT_FAIL" if i == 0 else "NOT_EXECUTED",
                "rc": 2 if i == 0 else None,
                "diagnosis": {"kind":"insufficient_disk_space","message":"resource preflight found insufficient project/temp free space"},
                "output_tail": failure_line if i == 0 else "",
            } for i, x in enumerate(chosen)]
            print(failure_line, file=sys.stderr)
            return finish_report("FAIL", 2, chosen=chosen, remaining=chosen, failed_item=chosen[0].name if chosen else None)

    print(f"BATCH POLICY: failure={failure_policy} | transaction={transaction_policy}")
    if len(chosen) > 1:
        print("BATCH ORDER:")
        for i, item in enumerate(chosen, 1):
            meta = metas.get(item.name)
            dep = f" | depends_on={','.join(meta.depends_on)}" if meta and meta.depends_on else ""
            print(f"  {i}. {_safe_display(item.name)}{dep}")

    # Whole-batch preflight is a multi-PATCH/dependency/transaction gate. A
    # standalone ordinary PATCH keeps the established runner preflight/result
    # contract, while successor-action handling still preflights before moving
    # an unresolved predecessor out of the queue.
    needs_batch_preflight = (len(chosen) > 1 or transaction_policy == "batch" or previous_action is not None or any(m.depends_on for m in metas.values()))
    if needs_batch_preflight:
        preflight_ok, batch_preflight_rows = _batch_preflight(root, chosen, metas, run_id=run_id, transaction_policy=transaction_policy)
    else:
        preflight_ok, batch_preflight_rows = True, []
    preflight_failure_details: dict[str, dict[str, object]] = {}
    if not preflight_ok:
        failed_rows = [r for r in batch_preflight_rows if r.get("status") == "FAIL"]
        global_preflight_failure = any(not r.get("name") for r in failed_rows)
        # Batch-transaction mode is intentionally all-or-nothing. Likewise,
        # explicit fail_fast preserves the old whole-batch preflight barrier.
        # Under the default patch transaction + continue_independent policy,
        # a read-only failure belongs only to that PATCH; independent items
        # continue while dependency/target-related successors are BLOCKED by
        # execute_items using the normal relationship state machine.
        must_abort_whole_batch = (
            global_preflight_failure
            or private is not None
            or transaction_policy == "batch"
            or failure_policy != "continue_independent"
        )
        if must_abort_whole_batch:
            _LAST_EXECUTION_DETAILS = []
            fail_names = {str(r.get("name")) for r in failed_rows if r.get("name")}
            not_executed_items: list[QueueItem] = []
            for item in chosen:
                row = next((r for r in batch_preflight_rows if r.get("name") == item.name), None)
                if item.name in fail_names:
                    detail = _materialize_batch_preflight_failure(root, item, row)
                    _LAST_EXECUTION_DETAILS.append(detail)
                else:
                    not_executed_items.append(item)
                    _LAST_EXECUTION_DETAILS.append({
                        "name": item.name, "kind": item.kind, "status": "NOT_EXECUTED", "rc": None,
                        "diagnosis": {
                            "kind": "batch_preflight_failed_elsewhere",
                            "message": "no payload executed because whole-batch preflight failed",
                        },
                        "preflight_log_path": row.get("log_path") if row else None,
                    })
            print("BATCH PREFLIGHT: FAIL — no selected PATCH modified source", file=sys.stderr)
            for row in failed_rows:
                print(f"  - {_safe_display(str(row.get('name') or 'batch'))}: {_safe_display(str(row.get('classification')))}", file=sys.stderr)
            failed = next((x.name for x in chosen if x.name in fail_names), chosen[0].name if chosen else None)
            return finish_report("FAIL", 2, chosen=chosen, remaining=not_executed_items, failed_item=failed)

        # Capture every failing PATCH's recovery artifacts before any independent
        # PATCH writes source. This preserves the exact source/log evidence that
        # caused the read-only preflight rejection while still allowing the
        # default continuation policy to do its job.
        for item in chosen:
            row = next((r for r in failed_rows if r.get("name") == item.name), None)
            if row is not None:
                preflight_failure_details[item.name] = _materialize_batch_preflight_failure(root, item, row)
        print(
            f"BATCH PREFLIGHT: PARTIAL — rejected={len(preflight_failure_details)}; "
            "independent PATCHes will continue",
            file=sys.stderr,
        )
        for row in failed_rows:
            print(
                f"  - {_safe_display(str(row.get('name') or 'batch'))}: "
                f"{_safe_display(str(row.get('classification')))}",
                file=sys.stderr,
            )
    else:
        if needs_batch_preflight:
            print("BATCH PREFLIGHT: PASS — all packages validated before first source write")
    deferred = [r for r in batch_preflight_rows if r.get("status") == "DEFERRED_AFTER_DEPENDENCY"]
    if deferred:
        print(f"  Deferred source checks after declared dependencies: {len(deferred)} (runner revalidates immediately before execution)")

    previous_action = _apply_previous_failure_action(root, previous_action)
    _resolve_registry_previous_action(root, previous_action)
    if (
        isinstance(previous_action, dict)
        and previous_action.get("action") == "delete"
        and previous_action.get("result") not in {"moved_to_ignore", "already_absent"}
    ):
        reason = str(previous_action.get("error") or previous_action.get("result") or "previous failure delete failed")
        failure_line = f"PREVIOUS FAILED PATCH ACTION: DELETE FAILED — {_safe_display(reason)}"
        _LAST_EXECUTION_DETAILS = [{
            "name": str(previous_action.get("queue_file") or previous_action.get("patch_file") or "previous-failure"),
            "kind": "PATCH", "status": "PREFLIGHT_FAIL", "rc": 2,
            "diagnosis": {"kind": "previous_failure_identity_changed", "message": reason},
            "output_tail": failure_line,
        }]
        print(failure_line, file=sys.stderr)
        return finish_report("FAIL", 2, chosen=chosen, remaining=chosen, failed_item=str(previous_action.get("queue_file") or previous_action.get("patch_file") or "previous-failure"))

    transaction_snapshot_root = None
    package_snapshot_root = None
    transaction_manifest = None
    package_map = None
    batch_mutation_lock = None
    batch_mutation_env_previous = (
        os.environ.get("PTV_PARENT_MUTATION_LOCK_KEY"),
        os.environ.get("PTV_PARENT_MUTATION_LOCK_TOKEN"),
    )
    if transaction_policy == "batch":
        try:
            batch_mutation_lock, batch_lock_key, batch_lock_token = _acquire_batch_mutation_lock(root)
            check_private_crash_fence(root)
            os.environ["PTV_PARENT_MUTATION_LOCK_KEY"] = batch_lock_key
            os.environ["PTV_PARENT_MUTATION_LOCK_TOKEN"] = batch_lock_token
            tx_root = _batch_run_dir(root, run_id) / "transaction"
            transaction_snapshot_root = tx_root / "source"
            package_snapshot_root = tx_root / "packages"
            all_targets = [rel for item in chosen for rel in _declared_targets_for(metas.get(item.name))]
            transaction_manifest = snapshot_targets(root, all_targets, transaction_snapshot_root)
            expected_package_sha = {
                x.name: metas[x.name].package_sha256
                for x in chosen if x.kind == "PATCH" and x.name in metas and metas[x.name].package_sha256
            }
            package_map = snapshot_package_bytes(
                root, [x.name for x in chosen if x.kind == "PATCH"], package_snapshot_root,
                expected_sha256=expected_package_sha,
            )
            batch_transaction = {"policy": "batch", "status": "READY", "targets": len(set(all_targets)), "packages": len(package_map)}
            print(f"BATCH TRANSACTION SNAPSHOT: READY | targets={len(set(all_targets))} | packages={len(package_map)}")
        except Exception as exc:
            kind = getattr(exc, "kind", "batch_transaction_snapshot_failed")
            _LAST_EXECUTION_DETAILS = [{"name": x.name, "kind": x.kind, "status": "NOT_EXECUTED", "rc": None,
                "diagnosis": {"kind": kind, "message": str(exc)}} for x in chosen]
            batch_transaction = {"policy": "batch", "status": "FAIL", "error": str(exc)}
            print(f"BATCH TRANSACTION PREFLIGHT FAIL — project unchanged | {_safe_display(str(exc))}", file=sys.stderr)
            _restore_batch_mutation_env(batch_mutation_env_previous)
            _release_batch_mutation_lock(batch_mutation_lock)
            batch_mutation_lock = None
            return finish_report("FAIL", 2, chosen=chosen, remaining=chosen)

    try:
        rc, executed, remaining, late_duplicates, late_duplicate_warnings = execute_items(
            root, chosen, failure_policy=failure_policy, metas=metas, history_replay_sha=history_replay_sha,
            preflight_failure_details=preflight_failure_details,
            no_validation=no_validation,
            **({"deferred_terminal": deferred_terminal} if private is not None else {}),
        )
        local_duplicates = [*local_duplicates, *late_duplicates]
        for warning in late_duplicate_warnings:
            if warning in printed_warnings: continue
            printed_warnings.add(warning); print(f"[PTV v{VERSION} WARNING] {_safe_display(warning)}", file=sys.stderr if rc else sys.stdout)

        if transaction_policy == "batch" and transaction_snapshot_root is not None and transaction_manifest is not None:
            if rc:
                restored = restore_targets(root, transaction_snapshot_root, transaction_manifest)
                rollback_ok = restored.get("status") == "PASS"
                requeued: dict[str, str] = {}
                requeue_error: str | None = None
                if package_snapshot_root is not None:
                    try:
                        requeued = requeue_packages(root, package_snapshot_root, package_map or {})
                    except Exception as exc:
                        requeue_error = f"{type(exc).__name__}: {exc}"
                tx_status = "ROLLED_BACK" if rollback_ok and requeue_error is None else (
                    "ROLLBACK_FAILED" if not rollback_ok else "REQUEUE_FAILED"
                )
                batch_transaction = {
                    "policy": "batch", "status": tx_status,
                    "restored_paths": restored.get("restored_paths", []),
                    "errors": restored.get("errors", []),
                    "requeued_packages": requeued,
                }
                if requeue_error is not None:
                    batch_transaction["requeue_error"] = requeue_error
                    batch_transaction["package_snapshot_dir"] = package_snapshot_root.relative_to(root).as_posix() if package_snapshot_root.is_relative_to(root) else str(package_snapshot_root)
                for detail in _LAST_EXECUTION_DETAILS:
                    if detail.get("status") in {"PASS", "FAIL"}:
                        detail["batch_rollback_attempted"] = True
                        detail["batch_rollback_status"] = "PASS" if rollback_ok else "FAIL"
                        detail["batch_rolled_back"] = rollback_ok
                        detail["batch_requeue_status"] = "FAIL" if requeue_error is not None else "PASS"
                        if detail.get("name") in requeued: detail["requeued_as"] = requeued[detail.get("name")]
                if not rollback_ok:
                    batch_transaction["original_rc"] = rc
                    rc = 70
                    print("!!! BATCH ROLLBACK FAILED — manual recovery required !!!", file=sys.stderr)
                    if requeue_error is not None:
                        print(f"!!! BATCH REQUEUE ALSO FAILED — {_safe_display(requeue_error)} !!!", file=sys.stderr)
                elif requeue_error is not None:
                    batch_transaction["original_rc"] = rc
                    rc = 71
                    print("BATCH ROLLBACK: PASS — source restored", file=sys.stderr)
                    print(f"!!! BATCH REQUEUE FAILED — exact replay package remains in transaction snapshot | {_safe_display(requeue_error)} !!!", file=sys.stderr)
                else:
                    print(f"BATCH ROLLBACK: PASS | restored={len(restored.get('restored_paths') or [])} | replay packages requeued={len(requeued)}")
            else:
                batch_transaction = {"policy": "batch", "status": "COMMITTED", "targets": len(transaction_manifest.get("entries") or [])}
                print("BATCH TRANSACTION: COMMITTED")

    finally:
        if batch_mutation_lock is not None:
            _restore_batch_mutation_env(batch_mutation_env_previous)
            _release_batch_mutation_lock(batch_mutation_lock)
            batch_mutation_lock = None

    if rc:
        failed_rows = [x for x in _LAST_EXECUTION_DETAILS if x.get("status") in {"FAIL", "PREFLIGHT_FAIL"}]
        incomplete_rows = [x for x in _LAST_EXECUTION_DETAILS if x.get("status") == "INCOMPLETE"]
        failed_name = str(failed_rows[-1].get("name")) if failed_rows else (executed[-1][0] if executed else None)
        fail_count = len(failed_rows)
        # COLLECT INCOMPLETE is a bounded-evidence result, not an execution
        # failure.  Preserve rc=3 so automation cannot mistake it for PASS,
        # while keeping the run/report status semantically distinct from FAIL.
        if rc == 3 and incomplete_rows and not failed_rows:
            incomplete_name = str(incomplete_rows[-1].get("name") or failed_name or "unknown")
            print(
                f"SUMMARY: INCOMPLETE | incomplete={len(incomplete_rows)} | failed=0 | "
                f"last={_safe_display(incomplete_name)} rc={rc}",
                file=sys.stderr,
            )
            if remaining:
                print(f"NOT EXECUTED: {len(remaining)} selected item(s)", file=sys.stderr)
                for item in remaining: print(f"  - {_safe_display(item.name)}", file=sys.stderr)
            if session_duplicates: _print_session_duplicate_removals(session_duplicates, stream=sys.stderr)
            finish_report("INCOMPLETE", rc, chosen=chosen, executed=executed, remaining=remaining)
            return rc
        print(f"SUMMARY: FAIL | failed={fail_count} | policy={failure_policy} | last={_safe_display(str(failed_name or 'unknown'))} rc={rc}", file=sys.stderr)
        if remaining:
            print(f"NOT EXECUTED: {len(remaining)} selected item(s)", file=sys.stderr)
            for item in remaining: print(f"  - {_safe_display(item.name)}", file=sys.stderr)
        if session_duplicates: _print_session_duplicate_removals(session_duplicates, stream=sys.stderr)
        finish_report("FAIL", rc, chosen=chosen, executed=executed, remaining=remaining, failed_item=failed_name)
        _print_patch_result_banner("FAIL", _last_problem_patch_name(), rc=rc, stream=sys.stderr)
        return rc

    if session_duplicates: _print_session_duplicate_removals(session_duplicates)
    completed_count = len([x for x in _LAST_EXECUTION_DETAILS if x.get("status") == "PASS"])
    session_duplicate_count = len(session_duplicates); local_duplicate_count = len(local_duplicates)
    local_duplicate_moved = sum(1 for d in local_duplicates if d.ignored_name)
    local_duplicate_move_failed = local_duplicate_count - local_duplicate_moved
    duplicate_count = session_duplicate_count + local_duplicate_count
    if duplicate_count:
        suffix = f" | {local_duplicate_move_failed} ignore move failure(s)" if local_duplicate_move_failed else ""
        print(f"SUMMARY: PASS | {completed_count} item(s) completed | {session_duplicate_count} duplicate file(s) collapsed in-session | {local_duplicate_moved} local duplicate(s) moved to ignore{suffix}")
    else:
        print(f"SUMMARY: PASS | {completed_count} item(s) completed")
    finish_report("PASS", 0, chosen=chosen, executed=executed)
    _print_patch_result_banner("PASS", _last_patch_name(status="PASS"))
    return 0


def _is_zero_argument_dispatch(raw_argv: list[str]) -> bool:
    remaining: list[str] = []
    skip_next = False
    for arg in raw_argv:
        if skip_next:
            skip_next = False
            continue
        if arg == "--project-root":
            skip_next = True
            continue
        if arg.startswith("--project-root="):
            continue
        remaining.append(arg)
    return not remaining


# This is a narrow native lifecycle operation, never a general file delete.
# The server supplies immutable receipts, not model-chosen file paths.
def _retire_failed_agent_package(root: Path, project_key: str, project_id: str,
                                 name: str, kind: str, digest: str, run_id: str) -> dict:
    if kind not in {"PATCH", "COLLECT"} or not re.fullmatch(r"[0-9a-f]{64}", digest or ""):
        raise QueueSafetyError("invalid failed package identity")
    prefix = "PATCH_CLEAR_TEXT_" if kind == "PATCH" else "CODE_COLLECTION_REQUEST_CLEAR_TEXT_"
    if not name or len(name) > 240 or not name.startswith(prefix) or not re.fullmatch(r"[A-Za-z0-9_.-]+\.zip", name):
        raise QueueSafetyError("not an exact TaskDeck text package basename")
    if not run_id or len(run_id) > 128 or not re.fullmatch(r"[A-Za-z0-9_.-]+", run_id):
        raise QueueSafetyError("invalid native run id")
    # Require an already initialized project, rather than creating identity
    # on an unrelated directory.
    project = load_project_config(root).get("project")
    if not isinstance(project, dict) or not project.get("key") or not project.get("id"):
        raise QueueSafetyError("project identity unavailable")
    identity = {"key": project["key"], "id": project["id"]}
    if identity != {"key": project_key, "id": project_id}:
        raise QueueSafetyError("project identity mismatch")
    queue = root / "patchs"
    if queue.is_symlink() or not queue.is_dir() or queue.resolve().parent != root.resolve():
        raise QueueSafetyError("unsafe queue directory")
    source = queue / name
    source_absent = not source.exists() and not source.is_symlink()
    ignore = queue / "ignore"
    archive = ignore / ("agent-failed-" + digest + ".zip")
    if source_absent:
        # A crash can occur after queue unlink but before registry commit or
        # before TaskDeck saves the retirement receipt. Reconcile only when
        # the exact archived bytes exist; absence alone proves nothing.
        if not archive.exists() and not archive.is_symlink():
            return {"status": "not_queued", "name": name, "sha256": digest}
        if (ignore.is_symlink() or not ignore.is_dir() or archive.is_symlink()
                or not archive.is_file() or archive.stat().st_size > 2 * 1024 * 1024
                or _sha256_file(archive) != digest):
            raise QueueSafetyError("retirement archive changed or is unsafe")
    elif source.is_symlink() or not source.is_file() or source.stat().st_size > 2 * 1024 * 1024 or _sha256_file(source) != digest:
        raise QueueSafetyError("queued package changed or is unsafe")
    patched = queue / "patched"
    if patched.exists() or patched.is_symlink():
        if patched.is_symlink() or not patched.is_dir():
            raise QueueSafetyError("unsafe success archive")
        if (patched / name).exists() or (patched / name).is_symlink():
            raise QueueSafetyError("successful/archive package protected")

    # Require durable native completion, not a model claim, a filename or
    # a synthetic UNKNOWN. Never consider PASS (even rolled-back PASS) eligible.
    history = _existing_artifact_subdir_readonly(root, "history")
    if history is None:
        raise QueueSafetyError("native History not available")
    files = list(history.glob("*.json"))
    if len(files) > 1000:
        raise QueueSafetyError("native History exceeds safe inspection bound")
    matched = []
    matched_report_run = None
    for path in files:
        if path.is_symlink() or not path.is_file() or path.stat().st_size > 8 * 1024 * 1024:
            raise QueueSafetyError("unsafe native History record")
        report = _load_json(path)
        if not isinstance(report, dict):
            raise QueueSafetyError("unreadable native History record")
        if report.get("project_identity") != identity:
            continue
        if report.get("format") != "python-patch-tool-last-run" or report.get("format_version") != 2 or not report.get("finished_at"):
            continue
        for row in report.get("results") or []:
            if not isinstance(row, dict):
                continue
            row_kind, _, row_sha, row_name = _failure_identity(row)
            if row_kind != kind:
                continue
            # A successful logical package is never removed by Agent cleanup.
            if row.get("status") == "PASS" and (row_name == name or row_sha == digest):
                raise QueueSafetyError("PASS evidence protects this package")
            if (row_name == name and row_sha == digest and
                (report.get("run_id") == run_id or (kind == "COLLECT" and row.get("native_run_id") == run_id)) and
                row.get("status") in {"FAIL", "PREFLIGHT_FAIL", "INCOMPLETE"}):
                matched.append(row)
                matched_report_run = report.get("run_id")
    if len(matched) != 1:
        raise QueueSafetyError("no unique SHA-bound final failure in native History")
    # Native batch rollback/requeue must be handled by the transaction
    # recovery lane, not retired as an ordinary single failed package.
    if kind == "PATCH" and (matched[0].get("batch_rolled_back") or matched[0].get("requeued_as")):
        raise QueueSafetyError("batch rollback or requeued predecessor requires native transaction recovery")
    # Protect against previously successful bytes even when normal History has
    # aged out. The archive itself remains completely untouched.
    ledger_path = _artifact_run_root(root) / "PATCH_LEDGER.json"
    if ledger_path.exists() or ledger_path.is_symlink():
        if ledger_path.is_symlink() or not ledger_path.is_file() or ledger_path.stat().st_size > 8 * 1024 * 1024:
            raise QueueSafetyError("unsafe PATCH ledger")
        ledger = _load_json(ledger_path)
        if not isinstance(ledger, dict) or not isinstance(ledger.get("entries"), dict):
            raise QueueSafetyError("invalid PATCH ledger")
        if any(isinstance(v, dict) and v.get("sha256") == digest and v.get("last_status") == "PASS" for v in ledger["entries"].values()):
            raise QueueSafetyError("PASS ledger evidence protects this package")

    # Validate registry BEFORE removing any queue input. Its failure rows
    # must not be fabricated or resolved by a filename-only match.
    registry = _unresolved_registry_path(root)
    if registry.exists() or registry.is_symlink():
        if registry.is_symlink() or not registry.is_file() or registry.stat().st_size > 8 * 1024 * 1024:
            raise QueueSafetyError("unsafe failure registry")
        data = _load_json(registry)
        if (not isinstance(data, dict) or data.get("format") != "python-patch-tool-unresolved-failures"
                or data.get("format_version") != 1 or not isinstance(data.get("entries"), list)
                or any(not isinstance(entry, dict) or not isinstance(entry.get("row"), dict)
                       for entry in data["entries"])):
            raise QueueSafetyError("invalid failure registry")

    # An existing registry entry must refer to this exact native run. A
    # newer failed attempt with the same bytes is not ours to retire.
    # If a verified failure never made it into the registry (e.g. a crash),
    # reconstruct just that row from the unique matching native History.
    registry_data = _load_unresolved_registry(root)
    entries = [entry for entry in registry_data.get("entries", [])
               if isinstance(entry, dict) and isinstance(entry.get("row"), dict)
               and _failure_identity(entry["row"]) == _failure_identity(matched[0])]
    exact_entries = [entry for entry in entries if entry.get("last_run_id") == matched_report_run]
    if len(exact_entries) > 1 or (entries and not exact_entries):
        raise QueueSafetyError("ambiguous failure registry identity or another native run")
    if exact_entries:
        entry = exact_entries[0]
        if any(other is not entry and (
                other.get("resolved") is not True
                or other.get("resolution") != "agent_retired_failed_queue_item"
                or not other.get("last_run_id")
                or other["row"].get("batch_rolled_back") or other["row"].get("requeued_as"))
                for other in entries):
            raise QueueSafetyError("another unresolved or transaction-bound attempt protects this package")
        if kind == "PATCH" and (entry["row"].get("batch_rolled_back") or entry["row"].get("requeued_as")):
            raise QueueSafetyError("registry indicates rollback or requeued predecessor; preserve transaction recovery")
        if entry.get("last_run_id") != matched_report_run:
            raise QueueSafetyError("failure registry belongs to another native run")
        if entry.get("resolved") is True and (entry.get("resolution") != "agent_retired_failed_queue_item" or not source_absent):
            raise QueueSafetyError("failure registry already resolved; do not retire a requeued package")
    else:
        if source_absent:
            # An archive without an exact registry entry could be an older,
            # pruned or manually moved package: do not fabricate retirement.
            return {"status": "not_queued", "name": name, "sha256": digest}
        _update_unresolved_registry(root, {"run_id": matched_report_run, "results": matched})
    # Publish an immutable recovery copy first, then retire ONLY the same
    # input bytes using the existing native COLLECT archive lifecycle helper.
    # Never touch source files, result archives, FAIL_HANDOFF or History.
    ignore = queue / "ignore"
    if ignore.is_symlink() or (ignore.exists() and not ignore.is_dir()):
        raise QueueSafetyError("unsafe ignore directory")
    ignore.mkdir(exist_ok=True)
    if ignore.resolve().parent != queue.resolve():
        raise QueueSafetyError("ignore escapes queue")
    archive = ignore / ("agent-failed-" + digest + ".zip")
    from python_patch_collect_compat import _publish_request_snapshot, _remove_request_if_executed
    if not source_absent:
        _publish_request_snapshot(source, archive, digest)
    # A concurrent PASS can have archived the package since the first check.
    if (patched / name).exists() or (patched / name).is_symlink():
        raise QueueSafetyError("native archive appeared; preserve queue")
    if source_absent:
        if source.exists() or source.is_symlink() or _sha256_file(archive) != digest:
            raise QueueSafetyError("queue or retirement archive changed during reconciliation")
    else:
        lifecycle = _remove_request_if_executed(source, digest)
        if lifecycle != "removed_executed_input":
            raise QueueSafetyError("queue changed during retirement: " + lifecycle)
    # Resolve exactly the retired identity. Retained History is not rewritten.
    if registry.exists() or registry.is_symlink():
        if registry.is_symlink() or not registry.is_file():
            raise QueueSafetyError("unsafe failure registry")
        # Resolve only the identity verified above, never another logical
        # package that happens to have the same bytes/requeue filename.
        rows = [row for row in _unresolved_failure_rows(root)
                if _failure_identity(row) == _failure_identity(matched[0])
                and _recovery_row_queue_name(row) == name]
        _resolve_registry_rows(root, rows, "agent_retired_failed_queue_item")
    return {"status": "retired", "name": name, "sha256": digest,
            "run_id": run_id, "archive": "patchs/ignore/" + archive.name,
            "source_unchanged_by_cleanup": True, "history_preserved": True}


def main(argv=None):
    raw_argv = list(sys.argv[1:] if argv is None else argv)
    zero_argument_invocation = _is_zero_argument_dispatch(raw_argv)
    ap = argparse.ArgumentParser()
    ap.add_argument("--project-root", required=True)
    ap.add_argument("command", nargs="?", choices=["run", "resume", "history", "report", "plan", "health", "retire-failed", "private-fence-status", "private-fence-release"], default="run")
    ap.add_argument("--failure-policy", choices=["fail_fast", "continue_independent"])
    ap.add_argument("--transaction-policy", choices=["patch", "batch"])
    ap.add_argument("--resume-mode", choices=["all", "failed", "remaining"])
    ap.add_argument("--run-id")
    ap.add_argument("--list", action="store_true", dest="list_runs")
    ap.add_argument("--pin")
    ap.add_argument("--unpin")
    ap.add_argument("--delete")
    ap.add_argument("--export")
    ap.add_argument("--cleanup", action="store_true")
    ap.add_argument("--support-item", type=int)
    ap.add_argument("--recipe")
    ap.add_argument("--export-recipe", nargs="?", const="BATCH_RECIPE.json")
    # Historical automation compatibility. These are real dispatcher semantics,
    # not launcher-only aliases, so behavioral regression tests can exercise them.
    ap.add_argument("--patch", action="append", dest="patch_specs")
    ap.add_argument("--all", "-a", action="store_true", dest="select_all")
    ap.add_argument("--select")
    ap.add_argument("-y", action="store_true", dest="assume_yes")
    ap.add_argument("--zip-failed", action="store_true")
    ap.add_argument("--keep-failed-zip", action="store_true")
    ap.add_argument("--move", action="store_true")
    ap.add_argument("--no-validation", action="store_true", help="Disable trusted validation profiles and delta auto-selection for this run")
    ap.add_argument("--failed-name")
    ap.add_argument("--failed-kind", choices=["PATCH", "COLLECT"])
    ap.add_argument("--failed-sha256")
    ap.add_argument("--project-key")
    ap.add_argument("--project-id")
    ap.add_argument("--review-sha256")
    ns = ap.parse_args(raw_argv)
    root = Path(ns.project_root).resolve()
    try:
        if _agent_exact_queue_name() and ns.command != "run":
            raise QueueSafetyError("exact Agent queue does not permit History or Resume")
        if ns.command in {"private-fence-status", "private-fence-release"}:
            # Host maintenance CLI only: intentionally not routed via the
            # public entrypoint, browser, machine protocol or agent APIs.
            if any(os.environ.get(key) for key in ("TASKDECK_PATCH_EVENT_FD",
                   "TASKDECK_PATCH_COMMAND_FD", "TASKDECK_PATCH_AGENT_RUNTIME_QUEUE")):
                raise QueueSafetyError("private fence maintenance unavailable in native session")
            if ns.command == "private-fence-status":
                print(json.dumps(private_crash_fence_review(root), sort_keys=True))
                return 0
            if not sys.platform.startswith("linux") or not sys.stdin.isatty():
                raise QueueSafetyError("private fence release requires interactive Linux host maintenance")
            if not re.fullmatch(r"[0-9a-f]{64}", ns.review_sha256 or ""):
                raise QueueSafetyError("exact --review-sha256 from status required")
            if not private_crash_fence_review(root).get("release_eligible"):
                raise QueueSafetyError("private fence release not eligible; preserve evidence")
            print("Stop all TaskDeck/legacy writers. Review and reconcile source, native History, "
                  "ledger, registry and affected external systems. A reboot does not establish PASS.")
            if input("Type REVIEWED AND OFFLINE to release only the fence: ").strip() != "REVIEWED AND OFFLINE":
                raise QueueSafetyError("private fence review not confirmed")
            try:
                lock, _, _ = _acquire_batch_mutation_lock(root, nonblocking=True)
            except BlockingIOError as exc:
                raise QueueSafetyError("workspace mutation lease busy") from exc
            try:
                result = release_reviewed_private_crash_fence(root, ns.review_sha256)
                print(json.dumps(result, sort_keys=True))
                return 0
            finally:
                _release_batch_mutation_lock(lock)
        if ns.command in {"run", "resume", "plan"}:
            try:
                ensure_project_identity(root)
            except Exception as exc:
                print(
                    f"[PTV v{VERSION} ERROR] PROJECT CONFIG: {_safe_display(str(exc))}",
                    file=sys.stderr,
                )
                return 2
        if ns.command == "retire-failed":
            lock, _, _ = _acquire_batch_mutation_lock(root)
            try:
                result = _retire_failed_agent_package(root, ns.project_key, ns.project_id,
                    ns.failed_name, ns.failed_kind, ns.failed_sha256, ns.run_id)
                print(json.dumps(result, ensure_ascii=False))
                return 0
            finally:
                _release_batch_mutation_lock(lock)
        if ns.command == "health":
            from python_patch_health import audit_runtime, print_health_report, protocol_health_snapshot
            runtime_dir = Path(__file__).resolve().parent.parent
            report = audit_runtime(runtime_dir)
            _emit_protocol_event("health_snapshot", **protocol_health_snapshot(report))
            return print_health_report(report, compact=False)
        if ns.command == "plan":
            return _plan_queue(
                root, export_recipe=ns.export_recipe,
                failure_policy_override=ns.failure_policy, transaction_policy_override=ns.transaction_policy,
            )
        if ns.command == "history":
            return _history_browser(root)
        if ns.command == "report":
            return _report_command(
                root, ns.run_id, list_runs=ns.list_runs, pin_run=ns.pin, unpin_run=ns.unpin,
                delete_run=ns.delete, export_run=ns.export, cleanup=ns.cleanup, support_item=ns.support_item,
            )
        # Deliberately NO process-wide/project-wide queue lock. Selection isolation
        # is per invocation only; operators may run other Patch Tool processes in
        # separate terminals when they intentionally choose to do so.
        if ns.zip_failed:
            os.environ["PTV_LEGACY_ZIP_FAILED"] = "1"
        if ns.keep_failed_zip:
            os.environ["PTV_LEGACY_KEEP_FAILED_ZIP"] = "1"
        if ns.assume_yes:
            os.environ["PTV_LEGACY_ASSUME_YES"] = "1"
        # --move is retained as a compatibility no-op: current queue semantics
        # already archive every successful PATCH into patchs/patched.
        return _run_queue(
            root, failure_policy_override=ns.failure_policy, transaction_policy_override=ns.transaction_policy,
            force_resume=(ns.command == "resume"), resume_mode=ns.resume_mode, recipe_path=ns.recipe,
            zero_argument_invocation=zero_argument_invocation, explicit_patch_specs=ns.patch_specs,
            select_all=ns.select_all, select_spec=ns.select, no_validation=ns.no_validation,
        )
    except (QueueSafetyError, ProjectStateError) as exc:
        # Fail closed without a Python traceback when the queue/artifact/lock
        # filesystem boundary itself is unsafe.  We intentionally do not try to
        # write LAST_RUN here because its artifact root may be the unsafe object.
        print(f"[PTV v{VERSION} ERROR] FILESYSTEM SAFETY: {_safe_display(str(exc))}", file=sys.stderr)
        return 2
    finally:
        panel = globals().get("_ACTIVE_LIVE_STATUS_PANEL")
        if panel is not None:
            try:
                panel.close()
            except Exception:
                pass


if __name__ == "__main__":
    raise SystemExit(main())
