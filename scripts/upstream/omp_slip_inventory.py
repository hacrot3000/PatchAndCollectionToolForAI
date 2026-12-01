#!/usr/bin/env python3
"""Count source-free parser slip classes in explicitly selected local session snapshots.

Offline, read-only and aggregate-only. Input is a private TaskDeck Session JSON
snapshot (not provider payload, chat export or archive segment). No source,
arguments, IDs, paths or receipt contents are emitted. The caller must select
authentic production snapshots; this tool does not authenticate their origin.
"""
import argparse
from collections import Counter
import json
from pathlib import Path
import re
import sys

MAX_BYTES = 32 << 20
MAX_FILES = 128
SLIPS = frozenset(("line_ending", "indent_header", "body_frame", "quoted_control",
                   "literal_quote", "control_block", "missing_ref", "unknown_op"))
HEADER = re.compile(r"^code=(UCE_SYNTAX|UCE_UNKNOWN_OP|UCE_BAD_REFERENCE) slip=([a-z_]+)(?: |;|$)")
DIGEST = re.compile(r"^[0-9a-f]{64}$")
NATIVE_FIELDS = ("queue_path", "package_sha256", "package_size", "patch_session_id",
                 "native_started_at", "prompt_id", "selected_index", "run_id", "attempts")


def read_snapshot(path):
    if path.is_symlink() or not path.is_file():
        raise ValueError("input must be a regular session snapshot")
    with path.open("rb") as stream:
        data = stream.read(MAX_BYTES + 1)
    if len(data) > MAX_BYTES:
        raise ValueError("session snapshot exceeds bound")
    obj = json.loads(data)
    if not isinstance(obj, dict) or not isinstance(obj.get("id"), str) or not obj["id"]:
        raise ValueError("invalid session snapshot")
    if not isinstance(obj.get("tool_calls", []), list):
        raise ValueError("invalid tool calls")
    return obj


def receipt_class(call):
    if (not isinstance(call, dict) or call.get("name") not in
            ("taskdeck_edit", "taskdeck_submit_patch") or call.get("status") != "rejected"
            or call.get("text_fallback") or any(call.get(k) for k in NATIVE_FIELDS)):
        return None
    if not isinstance(call.get("arguments_sha256"), str) or not DIGEST.fullmatch(call["arguments_sha256"]):
        return None
    raw = call.get("result")
    if not isinstance(raw, str) or len(raw) > 65536:
        return None
    try:
        receipt = json.loads(raw)
    except ValueError:
        return None
    if not isinstance(receipt, dict):
        return None
    # Accept one complete canonical or compact denial shape, not mixed keys.
    long = ("status", "reason_code", "patch_queued", "patch_executed", "message")
    short = ("s", "r", "q", "x", "e")
    if all(k in receipt for k in long) and not any(k in receipt for k in short):
        fields = long
    elif all(k in receipt for k in short) and not any(k in receipt for k in long):
        fields = short
    else:
        return None
    status, reason, queued, executed, message = (receipt[k] for k in fields)
    if status != "REJECTED" or reason != "UCE_INVALID" or queued is not False or executed is not False:
        return None
    if not isinstance(message, str):
        return None
    match = HEADER.match(message)
    return match[2] if match and match[2] in SLIPS else "unclassified"


def aggregate(snapshots):
    # One snapshot per session, never add successive revisions together.
    # A duplicate active call makes that snapshot ambiguous; refuse it.
    sessions = set()
    counts = Counter()
    acknowledged = Counter()
    archived_sessions = 0
    for snapshot in snapshots:
        sid = snapshot["id"]
        if sid in sessions:
            raise ValueError("multiple snapshots of the same session")
        sessions.add(sid)
        archived_sessions += bool(snapshot.get("patch_archive_parts"))
        seen = set()
        for call in snapshot.get("tool_calls", []):
            if not isinstance(call, dict):
                raise ValueError("invalid tool call")
            cid = call.get("call_id")
            if not isinstance(cid, str) or not cid or cid in seen:
                raise ValueError("missing or duplicate call identity")
            seen.add(cid)
            kind = receipt_class(call)
            if kind is not None:
                counts[kind] += 1
                if call.get("feedback_sent") is True and call.get("feedback_status") == "acknowledged":
                    acknowledged[kind] += 1
    return {"schema_version": 1, "kind": "local active-ledger denial inventory",
            "session_snapshots": len(sessions), "sessions_with_excluded_archives": archived_sessions,
            "archive_records_included": False, "origin_verified": False,
            "denials": sum(counts.values()), "classes": dict(sorted(counts.items())),
            "acknowledged_classes": dict(sorted(acknowledged.items())),
            "production_frequency_claim": False}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("session", nargs="+", type=Path)
    args = parser.parse_args()
    if len(args.session) > MAX_FILES:
        raise ValueError("too many session snapshots")
    print(json.dumps(aggregate(read_snapshot(p) for p in args.session), indent=2, sort_keys=True))


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, TypeError, KeyError):
        print("omp slip inventory: invalid, inaccessible, oversized or ambiguous snapshot", file=sys.stderr)
        sys.exit(1)
