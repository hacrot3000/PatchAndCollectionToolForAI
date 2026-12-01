#!/usr/bin/env python3
"""Offline comparison of two owner-selected TaskDeck usage intervals.

Only numeric aggregates leave this process. Snapshot identity, provider/model,
workspace, credentials fingerprints and all content stay local. The owner
must attest equivalent starting context, workload, configuration, outcome and
actual deployed versions. Counters cannot independently establish those facts.
"""
import argparse
import json
from pathlib import Path
import sys

from omp_slip_inventory import read_snapshot

COUNTERS = ("input_tokens", "output_tokens", "requests", "estimated_requests")
LIMITS = (10**14, 10**14, 10**9, 10**9)
IDENTITY = ("id", "owner", "workspace", "project_id")
CONFIG = ("provider_id", "model_id", "mode", "reasoning_effort")
SELECTION = ("provider_id", "model_id", "reasoning_effort",
             "config_version", "credential_fingerprint")


def counters(snapshot):
    data = snapshot.get("token_usage")
    if not isinstance(data, dict):
        raise ValueError("usage counters missing")
    result = {}
    for key, limit in zip(COUNTERS, LIMITS):
        # Go omits zero estimated_requests, but the other counters are required.
        value = data.get(key, 0) if key == "estimated_requests" else data.get(key)
        if type(value) is not int or not 0 <= value <= limit:
            raise ValueError("invalid usage counter")
        result[key] = value
    if result["estimated_requests"] > result["requests"]:
        raise ValueError("inconsistent counters")
    return result


def config(snapshot):
    if any(not isinstance(snapshot.get(k), str) or not snapshot[k]
           for k in CONFIG[:3]):
        raise ValueError("configuration unavailable")
    effort = snapshot.get("reasoning_effort", "")
    if not isinstance(effort, str):
        raise ValueError("invalid effort")
    selection = snapshot.get("next_selection")
    if selection is None:
        selected = None
    elif isinstance(selection, dict) and all(isinstance(selection.get(k), str)
                                                for k in SELECTION):
        selected = tuple(selection[k] for k in SELECTION)
    else:
        raise ValueError("invalid provider selection")
    return tuple(snapshot[k] for k in CONFIG[:3]) + (effort, selected)


def interval(start, end):
    if any(not isinstance(start.get(k), str) or not start[k] or
           start[k] != end.get(k) for k in IDENTITY):
        raise ValueError("interval identity mismatch")
    r0, r1 = start.get("revision"), end.get("revision")
    if type(r0) is not int or type(r1) is not int or not 0 < r0 < r1:
        raise ValueError("interval revision mismatch")
    if config(start) != config(end) or start.get("next_selection") != end.get("next_selection"):
        raise ValueError("provider selection changed")
    if start.get("provider_selection_history", []) != end.get("provider_selection_history", []):
        raise ValueError("provider selection history changed")
    for snapshot in (start, end):
        if snapshot.get("turn_binding") or snapshot.get("pending_user_turn"):
            raise ValueError("snapshot has unfinished user turn")
        run = snapshot.get("provider_run")
        if run and (not isinstance(run, dict) or run.get("phase") not in
                    ("acknowledged", "completed")):
            raise ValueError("snapshot has unfinished provider run")
    a, b = counters(start), counters(end)
    delta = {key: b[key] - a[key] for key in COUNTERS}
    if min(delta.values()) < 0 or delta["requests"] <= 0:
        raise ValueError("empty interval or reset counters")
    if delta["estimated_requests"] != 0:
        raise ValueError("interval contains estimated token usage")
    return delta


def compare(b0, b1, a0, a1):
    before = interval(b0, b1)
    after = interval(a0, a1)
    if b0["id"] == a0["id"]:
        raise ValueError("independent sessions required")
    if any(b0[k] != a0[k] for k in IDENTITY[1:]) or config(b0) != config(a0):
        raise ValueError("arms use different owner/project/configuration")
    keys = COUNTERS[:3]
    return {"schema_version": 1, "kind": "owner-selected local usage intervals",
            "before": before, "after": after,
            "saved": {k: before[k] - after[k] for k in keys},
            "provider_reported_only": True,
            "counts_successful_responses_only": True,
            "workload_equivalence_owner_attested": True,
            "origin_verified": False, "omp_only_attribution": False,
            "billing_verified": False, "overall_omp11": "NOT_VERIFIED"}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for flag in ("baseline-start", "baseline-end", "candidate-start", "candidate-end"):
        parser.add_argument("--" + flag, required=True, type=Path)
    parser.add_argument("--attest-equivalent", action="store_true", required=True,
                        help="owner confirms matched workload/context/config/outcome and deployed revisions")
    args = parser.parse_args()
    result = compare(*(read_snapshot(p) for p in (
        args.baseline_start, args.baseline_end, args.candidate_start, args.candidate_end)))
    print(json.dumps(result, indent=2, sort_keys=True))


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, TypeError, KeyError):
        print("omp usage comparison: invalid, unmatched or estimated interval", file=sys.stderr)
        sys.exit(1)
