#!/usr/bin/env python3
"""Explicit development runner for an independently built stage-only Rust oracle."""
import argparse
import base64
import hashlib
import json
import os
from pathlib import Path
import resource
import shutil
import subprocess
import sys
from omp_tool import ROOT, load_lock

LIMIT = 1024 * 1024

def limits():
    resource.setrlimit(resource.RLIMIT_AS, (1024**3, 1024**3))
    resource.setrlimit(resource.RLIMIT_CPU, (15, 15))
    resource.setrlimit(resource.RLIMIT_CORE, (0, 0))

def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--binary", required=True, type=Path)
    a = p.parse_args()
    binary = a.binary.expanduser().resolve(strict=True)
    if ROOT == binary or ROOT in binary.parents or not binary.is_file():
        raise ValueError("oracle binary must be an external regular file")
    bwrap = shutil.which("bwrap")
    if not bwrap:
        raise ValueError("bubblewrap required; use pinned fixture fallback, no unsandboxed execution")
    libs = [Path(x) for x in ("/lib", "/lib64", "/usr/lib", "/usr/lib64")]
    if any(p.resolve() == ROOT or p.resolve() in ROOT.parents for p in libs):
        raise ValueError("TaskDeck root inside sandbox runtime library mount")
    raw = sys.stdin.buffer.read(LIMIT + 1)
    if len(raw) > LIMIT:
        raise ValueError("input too large")
    req = json.loads(raw)
    if req["version"] != 1 or req["upstream_sha"] != load_lock()["research_commit"]:
        raise ValueError("oracle version/pin mismatch")
    if not 1 <= len(req["snapshots"]) <= 32:
        raise ValueError("snapshot count limit")
    for item in req["snapshots"]:
        data = item.pop("bytes_base64")
        item["raw"] = None if data is None else base64.b64decode(data, validate=True).decode("utf-8", "strict")
    payload = json.dumps(req, ensure_ascii=True).encode()
    if len(payload) > LIMIT:
        raise ValueError("decoded request too large")
    command = [bwrap, "--unshare-all", "--die-with-parent", "--new-session",
               "--clearenv", "--setenv", "HOME", "/tmp", "--dev", "/dev",
               "--tmpfs", "/tmp", "--dir", "/fixture", "--chdir", "/fixture"]
    for lib in libs:
        if lib.exists():
            command += ["--ro-bind", str(lib), str(lib)]
    command += ["--ro-bind", str(binary), "/oracle", "--", "/oracle"]
    result = subprocess.run(command, input=payload, capture_output=True, timeout=20,
                            check=False, preexec_fn=limits, env={"PATH": os.defpath})
    if result.returncode:
        raise RuntimeError("sandbox/oracle failure: " + result.stderr[:2048].decode("utf-8", "replace"))
    if len(result.stdout) > 4 * LIMIT:
        raise ValueError("oracle output too large")
    out = json.loads(result.stdout)
    if out["version"] != 1 or out["upstream_sha"] != req["upstream_sha"]:
        raise ValueError("oracle response version/pin mismatch")
    for row in out["staged"]:
        for name in ("before", "after"):
            value = row.pop(name + "_raw")
            data = None if value is None else value.encode("utf-8")
            row[name + "_base64"] = None if data is None else base64.b64encode(data).decode("ascii")
            row[name + "_sha256"] = None if data is None else hashlib.sha256(data).hexdigest()
    print(json.dumps(out, ensure_ascii=True, sort_keys=True))
    return 0

if __name__ == "__main__":
    try:
        sys.exit(main())
    except (OSError, KeyError, ValueError, RuntimeError, subprocess.TimeoutExpired) as exc:
        print("omp oracle: " + str(exc), file=sys.stderr)
        sys.exit(1)
