#!/usr/bin/env python3
"""Developer-only upstream inspection. No upstream code is executed."""
import argparse
import contextlib
import datetime
import json
import hashlib
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
from urllib.parse import quote

ROOT = Path(__file__).resolve().parents[2]
META = ROOT / "docs/taskdeck_ai_agent/upstream/oh-my-pi"
URL = "https://github.com/can1357/oh-my-pi.git"
SHA = re.compile(r"[0-9a-f]{40}\Z")

def require_sha(value):
    if not isinstance(value, str) or not SHA.fullmatch(value):
        raise ValueError("expected full lowercase Git SHA")
    return value

def load_lock():
    lock = json.loads((META / "upstream.lock.json").read_text())
    if lock["schema_version"] != 1 or lock["repository"] != URL or lock["branch"] != "main":
        raise ValueError("unsupported upstream lock")
    require_sha(lock["research_commit"])
    for key in ("last_fetched_commit", "last_reviewed_commit", "last_integrated_commit"):
        if lock[key] is not None:
            require_sha(lock[key])
    for p in lock["tracked_paths"]:
        if not p or p.startswith(("/", "-")) or ".." in p.split("/"):
            raise ValueError("unsafe tracked path")
    return lock

def git(cache, *args, offline=False, check=True):
    # Isolate user/system Git config; never invoke hooks or prompt for credentials.
    env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}
    env.update(GIT_CONFIG_NOSYSTEM="1", GIT_CONFIG_GLOBAL=os.devnull,
               GIT_TERMINAL_PROMPT="0", GIT_NO_LAZY_FETCH="1",
               GIT_ALLOW_PROTOCOL="" if offline else "https")
    command = ["git", "--literal-pathspecs", "-c", "core.hooksPath=" + os.devnull,
               "-c", "credential.helper=", "-c", "core.fsmonitor=false",
               "-c", "protocol.file.allow=never"]
    if cache is not None:
        command += ["-C", str(cache)]
    result = subprocess.run(command + list(args), env=env, capture_output=True,
                            timeout=300, check=False)
    if check and result.returncode:
        raise RuntimeError("git " + args[0] + ": " + result.stderr.decode("utf-8", "replace").strip())
    return result

def output(cache, *args):
    return git(cache, *args, offline=True).stdout.decode("utf-8", "strict").strip()

def ref(cache, name):
    return require_sha(output(cache, "rev-parse", "--verify", name + "^{commit}"))

@contextlib.contextmanager
def cache_lock(cache):
    cache.parent.mkdir(parents=True, exist_ok=True)
    # Atomic directory lock; after a killed process, inspect and remove it manually.
    guard = cache.with_name(cache.name + ".taskdeck-lock")
    try:
        guard.mkdir()
    except FileExistsError:
        raise RuntimeError("cache locked: " + str(guard)) from None
    try:
        yield
    finally:
        guard.rmdir()

def validate_cache(cache):
    if not cache.is_dir() or not (cache / ".git").is_dir():
        raise RuntimeError("missing checkout; run omp-fetch.sh online")
    if Path(output(cache, "rev-parse", "--show-toplevel")).resolve() != cache:
        raise RuntimeError("cache is not the checkout root")
    if output(cache, "remote", "get-url", "--all", "origin") != URL:
        raise RuntimeError("unexpected origin; refusing")
    if output(cache, "config", "--local", "--get", "remote.origin.url") != URL:
        raise RuntimeError("unexpected configured origin; refusing")

def status(cache, lock):
    validate_cache(cache)
    pin = ref(cache, lock["research_commit"])
    head = ref(cache, "HEAD")
    candidate = ref(cache, "refs/remotes/origin/main")
    base = ref(cache, lock["last_reviewed_commit"] or pin)
    ancestry = git(cache, "merge-base", "--is-ancestor", base, candidate, offline=True, check=False)
    if ancestry.returncode not in (0, 1):
        raise RuntimeError("cannot establish ancestry")
    branch = git(cache, "symbolic-ref", "-q", "HEAD", offline=True, check=False)
    if branch.returncode not in (0, 1):
        raise RuntimeError("cannot establish detached state")
    dirty = bool(output(cache, "status", "--porcelain=v1", "--untracked-files=all"))
    return {"repository": URL, "research_commit": pin, "checkout_head": head,
            "detached": branch.returncode == 1, "dirty": dirty,
            "pinned_checkout": head == pin and branch.returncode == 1 and not dirty,
            "candidate_commit": candidate, "comparison_base": base,
            "ancestor": ancestry.returncode == 0,
            "last_fetched_commit": lock["last_fetched_commit"],
            "last_reviewed_commit": lock["last_reviewed_commit"],
            "last_integrated_commit": lock["last_integrated_commit"]}

def fetch(cache, lock, offline):
    if not cache.exists():
        if offline:
            raise RuntimeError("offline cache missing")
        # Failed clone never leaves a half-initialized canonical cache.
        with tempfile.TemporaryDirectory(prefix=".omp-fetch-", dir=cache.parent) as temp:
            staging = Path(temp) / "checkout"
            git(None, "clone", "--no-checkout", "--origin", "origin", "--", URL, str(staging))
            validate_cache(staging)
            git(staging, "checkout", "--detach", lock["research_commit"], offline=True)
            if cache.exists():
                raise RuntimeError("cache appeared during clone")
            staging.rename(cache)
    else:
        validate_cache(cache)
        if not offline:
            git(cache, "fetch", "--no-tags", "--no-recurse-submodules", URL,
                "+refs/heads/main:refs/remotes/origin/main")
    result = status(cache, lock)
    result["fetch_performed"] = not offline
    result["observed_at_utc"] = datetime.datetime.now(datetime.timezone.utc).isoformat()
    return result

def scoped(path, tracked):
    return any(path == p or path.startswith(p + "/") for p in tracked)

def inventory(cache, state, lock):
    base, head = state["comparison_base"], state["candidate_commit"]
    # Global inventory before filtering: includes moves across scope.
    raw = git(cache, "diff", "--no-ext-diff", "--no-textconv", "--find-renames",
              "--name-status", "-z", base, head, "--", offline=True).stdout
    tokens = raw.decode("utf-8", "surrogateescape").split("\0")
    changes = []
    i = 0
    mappings = json.loads((META / "port-map.json").read_text())["records"]
    while i < len(tokens) - 1:
        kind = tokens[i]
        count = 2 if kind.startswith(("R", "C")) else 1
        names = tokens[i+1:i+1+count]
        i += 1 + count
        if not any(scoped(p, lock["tracked_paths"]) for p in names):
            continue
        ids = sorted({m["mapping_id"] for m in mappings
                      if any(scoped(p, [m["source_path"]]) for p in names)})
        symbols = sorted({m["symbol"] for m in mappings
                          if any(scoped(p, [m["source_path"]]) for p in names)})
        commits = output(cache, "log", "--format=%H", base + ".." + head, "--", *names).splitlines()
        change_id = hashlib.sha256(json.dumps([base, head, kind, names], ensure_ascii=True, separators=(",", ":")).encode()).hexdigest()
        changes.append({"change_id": change_id, "status": kind, "paths": names, "mapping_ids": ids,
                        "candidate_symbols": symbols,
                        "commits": commits,
                        "commit_urls": ["https://github.com/can1357/oh-my-pi/commit/" + c for c in commits],
                        "base_path_urls": ["https://github.com/can1357/oh-my-pi/blob/" + base + "/" + quote(p, errors="surrogateescape") for p in names],
                        "head_path_urls": ["https://github.com/can1357/oh-my-pi/blob/" + head + "/" + quote(p, errors="surrogateescape") for p in names],
                        "license_or_dependency": any(
                            re.search(r"(^|/)(LICENSE[^/]*|COPYING[^/]*|Cargo\.(toml|lock)|[^/]*grammar[^/]*)(/|$)", p, re.I)
                            for p in names),
                        "triage": "unreviewed"})
    return {**state, "compare_url": "https://github.com/can1357/oh-my-pi/compare/" + base + "..." + head,
            "changes": changes,
            "pending": json.loads((META / "triage-ledger.json").read_text())["pending"],
            "module_pending": [{"mapping_id": m["mapping_id"], "changes": m["pending_changes"]}
                               for m in mappings if m["pending_changes"]]}

def markdown(report):
    lines = ["# Oh My Pi candidate report", "", "Base: " + report["comparison_base"],
             "Candidate: " + report["candidate_commit"], "Ancestor: " + str(report["ancestor"]),
             "Compare: " + report["compare_url"], "",
             "Non-ancestor history: review required." if not report["ancestor"] else "Ancestry confirmed."]
    if not report["changes"]:
        lines.append("No net tracked changes.")
    for entry in report["changes"]:
        # JSON string escaping prevents filenames becoming executable Markdown/HTML.
        names = json.dumps(entry["paths"], ensure_ascii=True).replace("<", "\\u003c").replace(">", "\\u003e")
        lines.append("- " + entry["status"] + " " + names + " | " +
                     (", ".join(entry["mapping_ids"]) or "unmapped") +
                     (" | license/dependency review" if entry["license_or_dependency"] else ""))
        lines.append("  - Candidate symbols: " + (", ".join(entry["candidate_symbols"]) or "unmapped"))
        lines.extend("  - " + url for url in entry["commit_urls"])
    lines.extend(["", "Pending: " + json.dumps(report["pending"], sort_keys=True), "Module pending: " + json.dumps(report["module_pending"], sort_keys=True), "",
                  "Advisory only; no lock frontier advanced."])
    return "\n".join(lines)

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=("fetch", "status", "diff", "report"))
    parser.add_argument("--cache", type=Path, default=Path(os.environ.get("TASKDECK_OMP_CACHE",
        str(Path(os.environ.get("XDG_CACHE_HOME") or Path.home() / ".cache") / "taskdeck/upstream/oh-my-pi"))))
    parser.add_argument("--offline", action="store_true")
    parser.add_argument("--format", choices=("json", "markdown"), default="json")
    args = parser.parse_args()
    cache = args.cache.expanduser().resolve()
    if cache == ROOT or ROOT in cache.parents or cache in ROOT.parents:
        raise ValueError("cache must be outside TaskDeck")
    lock = load_lock()
    with cache_lock(cache):
        result = fetch(cache, lock, args.offline) if args.action == "fetch" else status(cache, lock)
        if args.action in ("diff", "report"):
            result = inventory(cache, result, lock)
        if args.format == "markdown" and args.action in ("diff", "report"):
            print(markdown(result))
        else:
            print(json.dumps(result, indent=2, sort_keys=True, ensure_ascii=True))
        return 0 if result["ancestor"] and result["pinned_checkout"] else 2

if __name__ == "__main__":
    try:
        sys.exit(main())
    except (OSError, ValueError, RuntimeError, subprocess.TimeoutExpired) as exc:
        print("omp: " + str(exc), file=sys.stderr)
        sys.exit(1)
