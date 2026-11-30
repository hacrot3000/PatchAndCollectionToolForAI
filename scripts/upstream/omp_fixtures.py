#!/usr/bin/env python3
"""Verify committed reference data or export pinned allowlist to external cache."""
import argparse
import hashlib
import json
from pathlib import Path
import re
import sys
from omp_tool import ROOT, git, load_lock, require_sha, validate_cache, cache_lock

REFERENCE = ROOT / "dev/upstream/omp-reference"
PREFIX = "crates/edit/tests/fixtures/hashline/"
MAX_BYTES = 1024 * 1024

def checked(data, entry):
    if len(data) > MAX_BYTES:
        raise ValueError("fixture too large")
    blob = hashlib.sha1(b"blob " + str(len(data)).encode() + b"\0" + data).hexdigest()
    if blob != require_sha(entry["git_blob_sha"]):
        raise ValueError("fixture blob mismatch: " + entry["filename"])
    digest = hashlib.sha256(data).hexdigest()
    if entry.get("sha256") is not None and digest != entry["sha256"]:
        raise ValueError("fixture SHA-256 mismatch: " + entry["filename"])
    obj = json.loads(data)
    if len(obj["cases"]) != entry["case_count"]:
        raise ValueError("fixture case count mismatch")
    return {"filename": entry["filename"], "git_blob_sha": blob,
            "sha256": digest, "case_count": len(obj["cases"])}

def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("action", choices=("verify", "import"))
    p.add_argument("--cache", type=Path)
    a = p.parse_args()
    manifest = json.loads((REFERENCE / "fixture-manifest.json").read_text())
    pin = require_sha(manifest["source_commit"])
    if manifest["schema_version"] != 1 or pin != load_lock()["research_commit"]:
        raise ValueError("fixture manifest pin mismatch")
    entries = manifest["fixtures"]
    names = set()
    for entry in entries:
        name = entry["filename"]
        if not re.fullmatch(r"parity_[a-z0-9_]+\.json", name) or name in names or entry["source_path"] != PREFIX + name:
            raise ValueError("unsafe fixture allowlist")
        names.add(name)
    license_bytes = (REFERENCE / "LICENSE").read_bytes()
    if license_bytes != (ROOT / manifest["license_path"]).read_bytes():
        raise ValueError("fixture license mismatch")
    receipts = []
    if a.action == "verify":
        for entry in entries:
            receipts.append(checked((REFERENCE / "fixtures" / entry["filename"]).read_bytes(), entry))
    else:
        if a.cache is None:
            raise ValueError("import requires explicit --cache")
        cache = a.cache.expanduser().resolve()
        if cache == ROOT or ROOT in cache.parents or cache in ROOT.parents:
            raise ValueError("cache must be external")
        with cache_lock(cache):
            validate_cache(cache)
            dest = cache.with_name(cache.name + "-fixtures-" + pin)
            if dest.is_symlink():
                raise ValueError("symlink destination")
            dest.mkdir(exist_ok=True)
            payloads = {}
            for entry in entries:
                data = git(cache, "cat-file", "blob", pin + ":" + entry["source_path"], offline=True).stdout
                receipts.append(checked(data, entry))
                payloads[entry["filename"]] = data
            if git(cache, "cat-file", "blob", pin + ":LICENSE", offline=True).stdout != license_bytes:
                raise ValueError("upstream license mismatch")
            payloads["LICENSE"] = license_bytes
            payloads["manifest.json"] = (REFERENCE / "fixture-manifest.json").read_bytes()
            for name, data in payloads.items():
                target = dest / name
                if target.is_symlink() or (target.exists() and target.read_bytes() != data):
                    raise ValueError("refusing to overwrite " + name)
            for name, data in payloads.items():
                target = dest / name
                if not target.exists():
                    with target.open("xb") as f:
                        f.write(data)
    print(json.dumps({"source_commit": pin, "mode": "fixture-integrity-only", "fixtures": receipts}, indent=2, sort_keys=True))
    return 0

if __name__ == "__main__":
    try:
        sys.exit(main())
    except (OSError, ValueError, RuntimeError) as exc:
        print("omp fixtures: " + str(exc), file=sys.stderr)
        sys.exit(1)
