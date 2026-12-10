#!/usr/bin/env python3
from __future__ import annotations

import hashlib
import fnmatch
import json
import os
import shutil
import tempfile
import uuid
import time
import re
import stat
import sys
from datetime import datetime, timezone
from pathlib import Path, PurePosixPath
from typing import Any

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
CONFIG_NAME = ".python_patch_tool.json"
MAX_CONFIG_BYTES = 1024 * 1024
MAX_PROFILE_TIMEOUT = 1800

class ProjectStateError(ValueError):
    def __init__(self, message: str, *, kind: str = "project_config_invalid"):
        super().__init__(message)
        self.kind = kind


def _reject_duplicate_json_pairs(pairs):
    out = {}
    for key, value in pairs:
        if key in out:
            raise ValueError(f"duplicate JSON key: {key}")
        out[key] = value
    return out


def _safe_rel_dir(value: str) -> str:
    if not isinstance(value, str) or "\\" in value:
        raise ProjectStateError("validation profile cwd must be a POSIX project-relative directory")
    value = value.strip() or "."
    if value == ".":
        return "."
    rel = PurePosixPath(value)
    if rel.is_absolute() or any(part in {"", ".", ".."} for part in rel.parts):
        raise ProjectStateError(f"unsafe validation profile cwd: {value}")
    if any(":" in part for part in rel.parts):
        raise ProjectStateError(f"Windows drive/ADS syntax is not allowed in validation profile cwd: {value}")
    return rel.as_posix()


def load_project_config(root: Path, *, strict: bool = True) -> dict[str, Any]:
    path = root / CONFIG_NAME
    if not path.exists() and not path.is_symlink():
        return {}
    try:
        if path.is_symlink() or not path.is_file():
            raise ProjectStateError(f"{CONFIG_NAME} must be a regular non-symlink file")
        if path.stat().st_size > MAX_CONFIG_BYTES:
            raise ProjectStateError(f"{CONFIG_NAME} is too large")
        data = json.loads(path.read_text(encoding="utf-8"), object_pairs_hook=_reject_duplicate_json_pairs)
        if not isinstance(data, dict):
            raise ProjectStateError(f"{CONFIG_NAME} root must be an object")
        return data
    except ProjectStateError:
        if strict:
            raise
    except Exception as exc:
        if strict:
            raise ProjectStateError(f"invalid {CONFIG_NAME}: {type(exc).__name__}: {exc}") from exc
    return {}



def ensure_project_identity(root: Path) -> dict[str, str]:
    """Migrate both new and existing workspaces; never replace a valid identity."""
    root = Path(root).resolve(strict=True)
    if not root.is_dir():
        raise ProjectStateError("project root must be a directory")
    lock = root / (CONFIG_NAME + ".identity.lock")
    descriptor = None
    for _ in range(100):
        try:
            descriptor = os.open(lock, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
            break
        except FileExistsError:
            time.sleep(0.05)
    if descriptor is None:
        raise ProjectStateError("project identity lock is busy")
    try:
        cfg = load_project_config(root)
        project = cfg.get("project", {})
        if not isinstance(project, dict):
            raise ProjectStateError("project in local config must be an object")
        key = project.get("key", root.name)
        if not isinstance(key, str) or not key.strip():
            raise ProjectStateError("project.key must be a non-empty string")
        pid = project.get("id")
        if pid is not None:
            if not isinstance(pid, str) or not re.fullmatch(
                r"[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}", pid
            ):
                raise ProjectStateError("project.id is malformed; refusing silent replacement",
                                        kind="project_identity_invalid")
        if key == project.get("key") and pid:
            return {"key": key, "id": pid}
        identity = {"key": key, "id": pid or str(uuid.uuid4())}
        project = dict(project)
        project.update(identity)
        cfg["project"] = project
        path = root / CONFIG_NAME
        mode = (path.stat().st_mode & 0o777) if path.exists() else 0o600
        payload = (json.dumps(cfg, ensure_ascii=False, indent=2) + "\n").encode("utf-8")
        if len(payload) > MAX_CONFIG_BYTES:
            raise ProjectStateError("updated project config exceeds size limit")
        fd, temp_name = tempfile.mkstemp(prefix=".project-identity-", suffix=".tmp", dir=root)
        try:
            with os.fdopen(fd, "wb") as output:
                if hasattr(os, "fchmod"):
                    os.fchmod(output.fileno(), mode)
                else:
                    os.chmod(temp_name, mode)
                output.write(payload)
                output.flush()
                os.fsync(output.fileno())
            os.replace(temp_name, path)
        finally:
            try: os.unlink(temp_name)
            except FileNotFoundError: pass
        return identity
    finally:
        os.close(descriptor)
        try: lock.unlink()
        except FileNotFoundError: pass


def identity_ai_instructions(identity: dict[str, str]) -> str:
    return (
        "PROJECT IDENTITY (REQUIRED)\n"
        + json.dumps(identity, ensure_ascii=False, sort_keys=True)
        + "\nAI: Before using any handoff, FAIL_HANDOFF, COLLECT result, or PATCH, "
          "compare BOTH project.key and project.id against this target project. "
          "If either is absent, malformed or different, STOP and refuse to reuse "
          "the artifact until the user explicitly confirms the source and target "
          "identities. Never silently rewrite a foreign identity or use source "
          "evidence from another project. New PATCH and COLLECT requests must "
          "include project: {key,id} unchanged. A legacy artifact without an ID "
          "requires user confirmation before proceeding.\n"
    )


def local_project_key(root: Path) -> str | None:
    data = load_project_config(root)
    node = data.get("project")
    if node is None:
        return None
    if not isinstance(node, dict):
        raise ProjectStateError("project config must be an object")
    value = node.get("key")
    if value is None:
        return None
    if not isinstance(value, str) or not value.strip():
        raise ProjectStateError("project.key in local config must be a non-empty string")
    return value.strip()


def enforce_project_identity(root: Path, manifest: dict[str, Any]) -> dict[str, Any] | None:
    project = manifest.get("project")
    if not isinstance(project, dict):
        return None
    requested = project.get("key")
    if requested is None:
        return None
    if not isinstance(requested, str) or not requested.strip():
        raise ProjectStateError("manifest.project.key must be a non-empty string", kind="project_identity_invalid")
    requested = requested.strip()
    identity = ensure_project_identity(root)
    actual = identity["key"]
    requested_id = project.get("id")
    if requested_id is not None and (not isinstance(requested_id, str) or requested_id != identity["id"]):
        raise ProjectStateError(
            f"PATCH project UUID mismatch: manifest.project.id={requested_id!r}, local project.id={identity['id']!r}",
            kind="project_mismatch",
        )
    if actual is None:
        raise ProjectStateError(
            f"PATCH requires project.key={requested!r}, but {CONFIG_NAME} does not configure project.key",
            kind="project_identity_unconfigured",
        )
    if actual != requested:
        raise ProjectStateError(
            f"PATCH project mismatch: manifest.project.key={requested!r}, local project.key={actual!r}",
            kind="project_mismatch",
        )
    if requested_id is None:
        raise ProjectStateError(
            "PATCH manifest.project.id is missing. This legacy key-only package must be regenerated "
            "with the current project UUID after the user confirms the intended target.",
            kind="project_identity_missing",
        )
    return {"kind": "project_identity", "status": "PASS", "project_key": actual, "project_id": identity["id"]}


def _validation_profile_table(root: Path) -> dict[str, Any]:
    data = load_project_config(root)
    table = data.get("validation_profiles", {})
    if table is None:
        table = {}
    if not isinstance(table, dict):
        raise ProjectStateError("validation_profiles in local config must be an object")
    return table


def _normalize_diagnostic_rerun(raw: Any, *, profile_name: str) -> dict[str, Any] | None:
    if raw is None:
        return None
    if not isinstance(raw, dict):
        raise ProjectStateError(f"validation profile {profile_name}.diagnostic_rerun must be an object", kind="validation_profile_invalid")
    allowed = {"enabled", "safe", "name", "append_args", "timeout_seconds", "on_timeout"}
    extra = sorted(set(raw) - allowed)
    if extra:
        raise ProjectStateError(f"validation profile {profile_name}.diagnostic_rerun contains unsupported field(s): {', '.join(extra)}", kind="validation_profile_invalid")
    enabled = raw.get("enabled", True)
    safe = raw.get("safe", False)
    on_timeout = raw.get("on_timeout", False)
    if not isinstance(enabled, bool) or not isinstance(safe, bool) or not isinstance(on_timeout, bool):
        raise ProjectStateError(f"validation profile {profile_name}.diagnostic_rerun enabled/safe/on_timeout must be boolean", kind="validation_profile_invalid")
    name = raw.get("name", f"{profile_name} diagnostic rerun")
    if not isinstance(name, str) or not name.strip() or len(name) > 200:
        raise ProjectStateError(f"validation profile {profile_name}.diagnostic_rerun.name must be 1..200 characters", kind="validation_profile_invalid")
    append_args = raw.get("append_args", [])
    if not isinstance(append_args, list) or len(append_args) > 32 or any(not isinstance(x, str) or not x or len(x) > 1000 for x in append_args):
        raise ProjectStateError(f"validation profile {profile_name}.diagnostic_rerun.append_args must be a bounded string array", kind="validation_profile_invalid")
    timeout = raw.get("timeout_seconds", 600)
    if not isinstance(timeout, int) or isinstance(timeout, bool) or not 1 <= timeout <= MAX_PROFILE_TIMEOUT:
        raise ProjectStateError(f"validation profile {profile_name}.diagnostic_rerun.timeout_seconds must be 1..{MAX_PROFILE_TIMEOUT}", kind="validation_profile_invalid")
    return {"enabled": enabled, "safe": safe, "name": name.strip(), "append_args": list(append_args), "timeout_seconds": timeout, "on_timeout": on_timeout}


def _resolve_named_profiles(root: Path, names: list[str]) -> list[dict[str, Any]]:
    table = _validation_profile_table(root)
    resolved: list[dict[str, Any]] = []
    seen: set[str] = set()
    for name in names:
        if name in seen:
            continue
        seen.add(name)
        raw = table.get(name)
        if not isinstance(raw, dict):
            raise ProjectStateError(f"validation profile is not configured locally: {name}", kind="validation_profile_missing")
        allowed = {"argv", "cwd", "timeout_seconds", "description", "diagnostic_rerun"}
        extra = sorted(set(raw) - allowed)
        if extra:
            raise ProjectStateError(f"validation profile {name} contains unsupported field(s): {', '.join(extra)}", kind="validation_profile_invalid")
        argv = raw.get("argv")
        if not isinstance(argv, list) or not argv or any(not isinstance(x, str) or not x for x in argv):
            raise ProjectStateError(f"validation profile {name}.argv must be a non-empty string array", kind="validation_profile_invalid")
        timeout = raw.get("timeout_seconds", 900)
        if not isinstance(timeout, int) or isinstance(timeout, bool) or timeout < 1 or timeout > MAX_PROFILE_TIMEOUT:
            raise ProjectStateError(f"validation profile {name}.timeout_seconds must be 1..{MAX_PROFILE_TIMEOUT}", kind="validation_profile_invalid")
        cwd = _safe_rel_dir(str(raw.get("cwd", ".")))
        desc = raw.get("description")
        if desc is not None and not isinstance(desc, str):
            raise ProjectStateError(f"validation profile {name}.description must be a string", kind="validation_profile_invalid")
        rerun = _normalize_diagnostic_rerun(raw.get("diagnostic_rerun"), profile_name=name)
        row = {"name": name, "argv": list(argv), "cwd": cwd, "timeout_seconds": timeout, "description": desc or ""}
        if rerun is not None:
            row["diagnostic_rerun"] = rerun
        resolved.append(row)
    return resolved


def resolve_validation_profile_names(root: Path, names: list[str]) -> list[dict[str, Any]]:
    return _resolve_named_profiles(root, names)


def resolve_validation_profiles(root: Path, manifest: dict[str, Any]) -> list[dict[str, Any]]:
    validation = manifest.get("validation")
    requested = validation.get("profiles") if isinstance(validation, dict) else None
    if requested in (None, []):
        return []
    if not isinstance(requested, list):
        raise ProjectStateError("manifest.validation.profiles must be an array", kind="validation_profile_invalid")
    names: list[str] = []
    for raw in requested:
        if not isinstance(raw, str) or not raw.strip():
            raise ProjectStateError("manifest.validation.profiles entries must be non-empty strings", kind="validation_profile_invalid")
        name = raw.strip()
        if name in names:
            raise ProjectStateError(f"duplicate validation profile requested: {name}", kind="validation_profile_invalid")
        names.append(name)
    return _resolve_named_profiles(root, names)


def _safe_glob(value: Any, *, field: str) -> str:
    if not isinstance(value, str) or not value.strip() or "\\" in value:
        raise ProjectStateError(f"{field} must be a non-empty POSIX project-relative glob", kind="validation_selection_invalid")
    text = value.strip()
    rel = PurePosixPath(text)
    if rel.is_absolute() or any(part == ".." for part in rel.parts) or any(":" in part for part in rel.parts):
        raise ProjectStateError(f"unsafe {field}: {text}", kind="validation_selection_invalid")
    return text


def validation_selection_policy(root: Path) -> dict[str, Any]:
    data = load_project_config(root)
    validation = data.get("validation", {})
    if validation is None:
        validation = {}
    if not isinstance(validation, dict):
        raise ProjectStateError("validation in local config must be an object", kind="validation_selection_invalid")
    allowed_validation = {"selection", "diagnostic_rerun"}
    extra_validation = sorted(set(validation) - allowed_validation)
    if extra_validation:
        raise ProjectStateError(f"validation local config contains unsupported field(s): {', '.join(extra_validation)}", kind="validation_selection_invalid")

    global_rerun = validation.get("diagnostic_rerun", {})
    if global_rerun is None:
        global_rerun = {}
    if not isinstance(global_rerun, dict):
        raise ProjectStateError("validation.diagnostic_rerun must be an object", kind="validation_selection_invalid")
    extra_rerun = sorted(set(global_rerun) - {"max_commands", "on_timeout"})
    if extra_rerun:
        raise ProjectStateError(f"validation.diagnostic_rerun contains unsupported field(s): {', '.join(extra_rerun)}", kind="validation_selection_invalid")
    max_commands = global_rerun.get("max_commands", 1)
    on_timeout = global_rerun.get("on_timeout", False)
    if not isinstance(max_commands, int) or isinstance(max_commands, bool) or not 0 <= max_commands <= 10:
        raise ProjectStateError("validation.diagnostic_rerun.max_commands must be 0..10", kind="validation_selection_invalid")
    if not isinstance(on_timeout, bool):
        raise ProjectStateError("validation.diagnostic_rerun.on_timeout must be boolean", kind="validation_selection_invalid")

    selection = validation.get("selection", {})
    if selection is None:
        selection = {}
    if not isinstance(selection, dict):
        raise ProjectStateError("validation.selection must be an object", kind="validation_selection_invalid")
    extra = sorted(set(selection) - {"mode", "fallback_profiles", "rules"})
    if extra:
        raise ProjectStateError(f"validation.selection contains unsupported field(s): {', '.join(extra)}", kind="validation_selection_invalid")
    mode = selection.get("mode", "off")
    if mode not in {"off", "append", "replace"}:
        raise ProjectStateError("validation.selection.mode must be off/append/replace", kind="validation_selection_invalid")
    fallback = selection.get("fallback_profiles", [])
    if not isinstance(fallback, list) or any(not isinstance(x, str) or not x.strip() for x in fallback):
        raise ProjectStateError("validation.selection.fallback_profiles must be a string array", kind="validation_selection_invalid")
    fallback_names = list(dict.fromkeys(x.strip() for x in fallback))
    rules_raw = selection.get("rules", [])
    if not isinstance(rules_raw, list) or len(rules_raw) > 200:
        raise ProjectStateError("validation.selection.rules must be an array of at most 200 rules", kind="validation_selection_invalid")
    rules: list[dict[str, Any]] = []
    referenced = list(fallback_names)
    for i, raw in enumerate(rules_raw):
        if not isinstance(raw, dict):
            raise ProjectStateError(f"validation.selection.rules[{i}] must be an object", kind="validation_selection_invalid")
        extra_rule = sorted(set(raw) - {"name", "include", "exclude", "profiles"})
        if extra_rule:
            raise ProjectStateError(f"validation.selection.rules[{i}] unsupported field(s): {', '.join(extra_rule)}", kind="validation_selection_invalid")
        name = raw.get("name", f"rule-{i+1}")
        if not isinstance(name, str) or not name.strip() or len(name) > 200:
            raise ProjectStateError(f"validation.selection.rules[{i}].name must be 1..200 characters", kind="validation_selection_invalid")
        include = raw.get("include", [])
        exclude = raw.get("exclude", [])
        profiles = raw.get("profiles", [])
        if not isinstance(include, list) or not include:
            raise ProjectStateError(f"validation.selection.rules[{i}].include must be a non-empty array", kind="validation_selection_invalid")
        if not isinstance(exclude, list) or not isinstance(profiles, list) or not profiles:
            raise ProjectStateError(f"validation.selection.rules[{i}] exclude/profiles must be arrays and profiles non-empty", kind="validation_selection_invalid")
        includes = [_safe_glob(x, field=f"validation.selection.rules[{i}].include") for x in include]
        excludes = [_safe_glob(x, field=f"validation.selection.rules[{i}].exclude") for x in exclude]
        names: list[str] = []
        for raw_name in profiles:
            if not isinstance(raw_name, str) or not raw_name.strip():
                raise ProjectStateError(f"validation.selection.rules[{i}].profiles must contain non-empty strings", kind="validation_selection_invalid")
            n = raw_name.strip()
            if n not in names: names.append(n)
            if n not in referenced: referenced.append(n)
        rules.append({"name": name.strip(), "include": includes, "exclude": excludes, "profiles": names})
    if referenced:
        _resolve_named_profiles(root, referenced)  # validate references/config before mutation
    return {
        "mode": mode,
        "fallback_profiles": fallback_names,
        "rules": rules,
        "referenced_profiles": referenced,
        "diagnostic_rerun": {"max_commands": max_commands, "on_timeout": on_timeout},
    }


def _glob_match(path: str, pattern: str) -> bool:
    return fnmatch.fnmatchcase(path, pattern) or PurePosixPath(path).match(pattern)


def resolve_effective_validation_profiles(root: Path, manifest: dict[str, Any], changed_paths: list[str], *, disabled: bool = False) -> tuple[list[dict[str, Any]], dict[str, Any]]:
    requested_rows = resolve_validation_profiles(root, manifest)
    requested = [str(x["name"]) for x in requested_rows]
    policy = validation_selection_policy(root)
    if disabled:
        return [], {"status": "DISABLED_BY_CLI", "mode": policy["mode"], "changed_paths": sorted(set(changed_paths)), "requested_profiles": requested, "auto_profiles": [], "final_profiles": [], "matched_rules": []}
    auto: list[str] = []
    matched_rules: list[dict[str, Any]] = []
    paths = sorted(set(str(x) for x in changed_paths if isinstance(x, str) and x))
    if policy["mode"] != "off":
        for rule in policy["rules"]:
            matched_paths = [p for p in paths if any(_glob_match(p, pat) for pat in rule["include"]) and not any(_glob_match(p, pat) for pat in rule["exclude"])]
            if matched_paths:
                matched_rules.append({"name": rule["name"], "paths": matched_paths, "profiles": list(rule["profiles"])})
                for name in rule["profiles"]:
                    if name not in auto: auto.append(name)
        if not auto:
            auto.extend(policy["fallback_profiles"])
    if policy["mode"] == "replace":
        final_names = list(auto)
    else:
        final_names = list(requested)
        for name in auto:
            if name not in final_names: final_names.append(name)
    final_rows = _resolve_named_profiles(root, final_names) if final_names else []
    report = {
        "status": "PASS",
        "mode": policy["mode"],
        "changed_paths": paths,
        "requested_profiles": requested,
        "auto_profiles": auto,
        "final_profiles": final_names,
        "matched_rules": matched_rules,
        "fallback_used": bool(policy["mode"] != "off" and not matched_rules and auto),
        "diagnostic_rerun": policy["diagnostic_rerun"],
    }
    return final_rows, report

# TASKDECK_PRIVATE_CRASH_FENCE_V1
def _private_crash_fence_path(root: Path, *, create: bool = False) -> Path | None:
    folder = root.resolve(strict=True)
    for part in ("artifacts", "patch_tool"):
        parent = folder
        folder = folder / part
        try:
            info = folder.lstat()
        except FileNotFoundError:
            if not create:
                return None
            folder.mkdir(mode=0o700, exist_ok=True)
            info = folder.lstat()
            _sync_private_fence_directory(parent)
        if (not stat.S_ISDIR(info.st_mode) or
                getattr(info, "st_file_attributes", 0) & getattr(stat, "FILE_ATTRIBUTE_REPARSE_POINT", 0x400)):
            raise ProjectStateError("unsafe private crash fence directory")
    return folder / "PRIVATE_EXECUTION_PENDING"


def _sync_private_fence_directory(path: Path) -> None:
    fd = os.open(path, os.O_RDONLY | getattr(os, "O_DIRECTORY", 0))
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


def _private_fence_identity(token: str) -> bytes:
    if not re.fullmatch(r"[0-9a-f]{48}", token):
        raise ProjectStateError("invalid private execution fence binding")
    return hashlib.sha256(token.encode("ascii")).hexdigest().encode("ascii") + b"\n"


def _private_linux_host_identity() -> tuple[str, str] | None:
    # No inference from PID absence, timestamps or an empty process listing.
    # A changed kernel boot ID on the same installed host is stronger evidence.
    if not sys.platform.startswith("linux"):
        return None
    try:
        machine = Path("/etc/machine-id").read_text(encoding="ascii").strip()
        boot = Path("/proc/sys/kernel/random/boot_id").read_text(encoding="ascii").strip()
        if not re.fullmatch(r"[0-9a-f]{32}", machine) or not re.fullmatch(r"[0-9a-f-]{36}", boot):
            return None
        return hashlib.sha256(machine.encode("ascii")).hexdigest(), boot
    except (OSError, UnicodeError):
        return None


def _private_fence_v2(root: Path, token: str) -> bytes:
    identity = _private_linux_host_identity()
    if identity is None:
        return _private_fence_identity(token)
    project = load_project_config(root).get("project", {})
    pid = project.get("id") if isinstance(project, dict) else None
    if not isinstance(pid, str) or not re.fullmatch(r"[0-9a-f-]{36}", pid):
        raise ProjectStateError("private fence requires existing project identity")
    return (json.dumps({
        "version": 2, "token_sha256": _private_fence_identity(token).decode("ascii").strip(),
        "host_sha256": identity[0], "boot_id": identity[1],
        "uid": os.geteuid(), "project_id": pid,
        "workspace_sha256": hashlib.sha256(os.fsencode(root.resolve(strict=True))).hexdigest(),
    }, sort_keys=True, separators=(",", ":")) + "\n").encode("ascii")


def _read_private_crash_fence(root: Path):
    path = _private_crash_fence_path(root)
    if path is None:
        return None
    try:
        info = path.lstat()
    except FileNotFoundError:
        return None
    if (not stat.S_ISREG(info.st_mode) or not 0 < info.st_size <= 1024
            or info.st_mode & 0o077 or (hasattr(os, "geteuid") and info.st_uid != os.geteuid())):
        raise ProjectStateError("unsafe private execution fence")
    fd = os.open(path, os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0))
    try:
        opened = os.fstat(fd)
        data = os.read(fd, 1025)
        if ((opened.st_dev, opened.st_ino) != (info.st_dev, info.st_ino)
                or len(data) != info.st_size or opened.st_size != info.st_size):
            raise ProjectStateError("private execution fence identity changed")
        return path, info, data
    finally:
        os.close(fd)


def check_private_crash_fence(root: Path, *, token: str | None = None) -> None:
    observed = _read_private_crash_fence(root)
    if observed is None:
        if token is not None:
            raise ProjectStateError("private execution fence missing")
        return
    if token is None:
        raise ProjectStateError("private execution interrupted; workspace mutation requires explicit recovery review",
                                kind="private_execution_review_required")
    if observed[2] not in (_private_fence_identity(token), _private_fence_v2(root, token)):
        raise ProjectStateError("private execution fence identity changed")


def begin_private_crash_fence(root: Path, token: str) -> None:
    path = _private_crash_fence_path(root, create=True)
    data = _private_fence_v2(root, token)
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL | getattr(os, "O_NOFOLLOW", 0), 0o600)
    try:
        if os.write(fd, data) != len(data):
            raise ProjectStateError("private execution fence write incomplete")
        os.fsync(fd)
    finally:
        os.close(fd)
    _sync_private_fence_directory(path.parent)


def finish_private_crash_fence(root: Path, token: str) -> None:
    # Only the still-locked dispatcher may clear its own completed fence.
    check_private_crash_fence(root, token=token)
    path = _private_crash_fence_path(root)
    path.unlink()
    _sync_private_fence_directory(path.parent)


def private_crash_fence_review(root: Path) -> dict[str, Any]:
    observed = _read_private_crash_fence(root)
    if observed is None:
        return {"status": "clear"}
    data = observed[2]
    result = {"status": "pending", "review_sha256": hashlib.sha256(data).hexdigest(),
              "reboot_verified": False, "release_eligible": False}
    try:
        record = json.loads(data.decode("ascii"), object_pairs_hook=_reject_duplicate_json_pairs)
    except (UnicodeError, ValueError):
        return result
    if not isinstance(record, dict) or record.get("version") != 2:
        return result
    identity = _private_linux_host_identity()
    project = load_project_config(root).get("project", {})
    if (identity is None or not isinstance(project, dict)
            or record.get("project_id") != project.get("id")
            or record.get("workspace_sha256") != hashlib.sha256(os.fsencode(root.resolve(strict=True))).hexdigest()
            or record.get("uid") != os.geteuid() or record.get("host_sha256") != identity[0]
            or not re.fullmatch(r"[0-9a-f-]{36}", str(record.get("boot_id") or ""))
            or not re.fullmatch(r"[0-9a-f]{64}", str(record.get("token_sha256") or ""))):
        return result
    reboot = record["boot_id"] != identity[1]
    result.update(reboot_verified=reboot, release_eligible=reboot)
    return result


def release_reviewed_private_crash_fence(root: Path, review_sha256: str) -> dict[str, Any]:
    """Caller holds native mutation lease, offline maintenance only.

    A reboot proves old local processes are gone, not that source changes
    were committed or rolled back. Preserve the exact fence as a review
    artifact and never manufacture terminal evidence or clear digest claims.
    """
    review = private_crash_fence_review(root)
    if not review.get("release_eligible") or review.get("review_sha256") != review_sha256:
        raise ProjectStateError("private fence release requires matching review and verified host reboot")
    observed = _read_private_crash_fence(root)
    if observed is None or hashlib.sha256(observed[2]).hexdigest() != review_sha256:
        raise ProjectStateError("private fence changed during review")
    path, info, _ = observed
    archive = path.with_name("PRIVATE_EXECUTION_REVIEWED_" + review_sha256)
    try:
        os.link(path, archive, follow_symlinks=False)
    except FileExistsError:
        pass
    archived = archive.lstat()
    current = path.lstat()
    if (not stat.S_ISREG(archived.st_mode) or not os.path.samestat(info, archived)
            or not os.path.samestat(info, current)):
        raise ProjectStateError("private fence review archive identity mismatch")
    fd = os.open(archive, os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0))
    try:
        if not os.path.samestat(info, os.fstat(fd)):
            raise ProjectStateError("private fence review archive changed")
        os.fsync(fd)
    finally:
        os.close(fd)
    _sync_private_fence_directory(path.parent)
    path.unlink()
    _sync_private_fence_directory(path.parent)
    return {"status": "released_for_reviewed_workspace", "review_sha256": review_sha256,
            "terminal_result_changed": False, "replay_authorized": False}


def artifact_state_file(root: Path, name: str) -> Path:
    return root / "artifacts" / "patch_tool" / name


def _atomic_json(path: Path, data: dict[str, Any], *, strict: bool = False) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    fd, tmp_name = tempfile.mkstemp(prefix=f".{path.name}.", suffix=".tmp", dir=path.parent)
    tmp = Path(tmp_name)
    try:
        with os.fdopen(fd, "w", encoding="utf-8", newline="\n") as fh:
            json.dump(data, fh, ensure_ascii=False, indent=2, sort_keys=True)
            fh.write("\n")
            fh.flush()
            try: os.fsync(fh.fileno())
            except OSError:
                if strict:
                    raise
        os.replace(tmp, path)
        if strict:
            dirfd = os.open(path.parent, os.O_RDONLY | getattr(os, "O_DIRECTORY", 0))
            try:
                os.fsync(dirfd)
            finally:
                os.close(dirfd)
    finally:
        try: tmp.unlink()
        except FileNotFoundError: pass


def load_json_state(path: Path, default: dict[str, Any]) -> dict[str, Any]:
    try:
        if path.is_symlink() or not path.is_file():
            return dict(default)
        data = json.loads(path.read_text(encoding="utf-8"), object_pairs_hook=_reject_duplicate_json_pairs)
        return data if isinstance(data, dict) else dict(default)
    except Exception:
        return dict(default)


def update_patch_ledger(root: Path, report: dict[str, Any]) -> dict[str, Any]:
    path = artifact_state_file(root, "PATCH_LEDGER.json")
    strict = report.get("private_runtime_v3") is True
    default = {"format": "python-patch-tool-ledger", "format_version": 1, "entries": {}}
    if strict and (path.exists() or path.is_symlink()):
        if path.is_symlink() or not path.is_file():
            raise ProjectStateError("unsafe PATCH ledger")
        ledger = json.loads(path.read_text(encoding="utf-8"), object_pairs_hook=_reject_duplicate_json_pairs)
        if (not isinstance(ledger, dict) or ledger.get("format") != default["format"]
                or ledger.get("format_version") != 1 or not isinstance(ledger.get("entries"), dict)):
            raise ProjectStateError("invalid PATCH ledger; preserve existing evidence")
    else:
        ledger = load_json_state(path, default)
    entries = ledger.get("entries")
    if not isinstance(entries, dict): entries = {}; ledger["entries"] = entries
    run_id = str(report.get("run_id") or "")
    now = datetime.now(timezone.utc).isoformat()
    for row in report.get("results") or []:
        if not isinstance(row, dict) or str(row.get("kind") or "PATCH") != "PATCH":
            continue
        result = row.get("patch_result") if isinstance(row.get("patch_result"), dict) else {}
        mp = result.get("manifest_patch") if isinstance(result.get("manifest_patch"), dict) else {}
        patch_id = row.get("patch_id") or mp.get("id")
        sha = result.get("patch_sha256")
        if not isinstance(patch_id, str) or not patch_id or not isinstance(sha, str) or len(sha) != 64:
            continue
        key = f"{patch_id}::{sha.lower()}"
        old = entries.get(key) if isinstance(entries.get(key), dict) else {}
        entries[key] = {
            "patch_id": patch_id,
            "sha256": sha.lower(),
            "name": str(row.get("name") or old.get("name") or ""),
            "first_seen": old.get("first_seen") or now,
            "last_seen": now,
            "last_run_id": run_id,
            "last_status": str(row.get("status") or "UNKNOWN"),
            "run_count": int(old.get("run_count") or 0) + 1,
        }
    ledger["updated_at"] = now
    _atomic_json(path, ledger, strict=strict)
    return ledger


def ledger_id_reuse(root: Path, patch_id: str, sha256: str) -> list[dict[str, Any]]:
    ledger = load_json_state(artifact_state_file(root, "PATCH_LEDGER.json"), {"entries": {}})
    entries = ledger.get("entries") if isinstance(ledger.get("entries"), dict) else {}
    return [dict(v) for v in entries.values() if isinstance(v, dict) and v.get("patch_id") == patch_id and str(v.get("sha256") or "").lower() != sha256.lower()]


def disk_preflight(root: Path, package_paths: list[Path], target_paths: list[str]) -> dict[str, Any]:
    package_bytes = 0
    target_bytes = 0
    for path in package_paths:
        try:
            if path.is_file() and not path.is_symlink(): package_bytes += path.stat().st_size
        except OSError: pass
    seen: set[str] = set()
    for rel in target_paths:
        if rel in seen: continue
        seen.add(rel)
        try:
            path = root.joinpath(*PurePosixPath(rel).parts)
            if path.is_file() and not path.is_symlink(): target_bytes += path.stat().st_size
        except OSError: pass
    # Enough for one exact package snapshot + before/rollback copy + ordinary
    # reports. FAIL_HANDOFF/COLLECT have independent quotas and are not reserved
    # here because doing so would reject small but otherwise valid projects.
    required_project = max(32 * 1024 * 1024, package_bytes + target_bytes * 2 + 8 * 1024 * 1024)
    project_usage = shutil.disk_usage(root)
    temp_usage = shutil.disk_usage(tempfile.gettempdir())
    required_temp = max(16 * 1024 * 1024, package_bytes * 2 + min(target_bytes, 256 * 1024 * 1024))
    status = "PASS" if project_usage.free >= required_project and temp_usage.free >= required_temp else "FAIL"
    return {
        "status": status,
        "package_bytes": package_bytes,
        "target_bytes": target_bytes,
        "required_project_free_bytes": required_project,
        "actual_project_free_bytes": project_usage.free,
        "required_temp_free_bytes": required_temp,
        "actual_temp_free_bytes": temp_usage.free,
    }
