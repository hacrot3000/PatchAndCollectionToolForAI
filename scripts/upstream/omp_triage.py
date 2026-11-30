#!/usr/bin/env python3
"""Validate maintainer decisions against a fresh offline report; emit proposal only."""
import argparse
import datetime
import json
from pathlib import Path
import sys
from omp_tool import ROOT, META, cache_lock, inventory, load_lock, require_sha, status

DISPOSITIONS = {"ported", "reused", "not_applicable", "deferred"}

def nonempty(value, label):
    if not isinstance(value, str) or not value.strip():
        raise ValueError("missing " + label)
    return value

def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--cache", required=True, type=Path)
    p.add_argument("--decisions", required=True, type=Path)
    p.add_argument("--advance-integrated", action="store_true")
    a = p.parse_args()
    cache = a.cache.expanduser().resolve()
    if cache == ROOT or ROOT in cache.parents or cache in ROOT.parents:
        raise ValueError("cache must be external")
    lock = load_lock()
    with cache_lock(cache):
        report = inventory(cache, status(cache, lock), lock)
    if not report["ancestor"] or not report["pinned_checkout"]:
        raise ValueError("non-ancestor or dirty/unpinned checkout; manual reconciliation required")
    decisions = json.loads(a.decisions.read_text())
    base, head = report["comparison_base"], report["candidate_commit"]
    if decisions["schema_version"] != 1 or decisions["base"] != base or decisions["candidate"] != head:
        raise ValueError("stale decisions: regenerate report")
    if lock["last_reviewed_commit"] is None:
        nonempty(decisions.get("baseline_scope_review_evidence"), "full tracked-scope baseline review evidence")
    ledger = json.loads((META / "triage-ledger.json").read_text())
    if ledger["schema_version"] != 1:
        raise ValueError("unsupported ledger")
    pending = {x["change_id"]: x for x in ledger["pending"]}
    expected = {x["change_id"]: x for x in report["changes"]}
    expected.update({k: v for k, v in pending.items() if k not in expected})
    chosen = {}
    for item in decisions["items"]:
        key = item["change_id"]
        if key not in expected or key in chosen:
            raise ValueError("unknown or duplicate change " + key)
        if item["disposition"] not in DISPOSITIONS:
            raise ValueError("invalid disposition")
        nonempty(item.get("rationale"), "rationale")
        nonempty(item.get("evidence"), "review evidence")
        if item["disposition"] in ("ported", "reused"):
            require_sha(item.get("local_commit"))
            nonempty(item.get("local_path"), "local path")
            nonempty(item.get("mapping_id"), "mapping id")
            require_sha(item.get("source_commit"))
            nonempty(item.get("license_evidence"), "license review evidence")
            if a.advance_integrated:
                nonempty(item.get("verification_evidence"), "verification evidence")
        if item["disposition"] == "deferred":
            nonempty(item.get("tracking_id"), "deferred tracking id")
        chosen[key] = {**expected[key], **item}
    if set(chosen) != set(expected):
        raise ValueError("untriaged changes or outstanding pending items")
    if a.advance_integrated:
        # Integrated frontier can lag reviewed. Preserve unverified historical items
        # rather than treating review-only decisions as verified integration.
        nonempty(decisions.get("integration_verification_evidence"), "integration verification evidence")
        if lock["last_integrated_commit"] is None:
            nonempty(decisions.get("baseline_integration_evidence"), "baseline integration evidence")
    new_lock = dict(lock)
    new_lock["last_reviewed_commit"] = head
    # Local cached refs are not proof a fetch happened in this invocation.
    # A separate actual fetch receipt must support any last_fetched_commit change.
    if a.advance_integrated:
        new_lock["last_integrated_commit"] = head
    next_pending = []
    for item in chosen.values():
        if item["disposition"] == "deferred" or (not a.advance_integrated and item["disposition"] in ("ported", "reused")):
            next_pending.append(item)
    ledger["pending"] = sorted(next_pending, key=lambda x: x["change_id"])
    ledger["history"].append({"base": base, "candidate": head,
                              "review_evidence": nonempty(decisions.get("review_evidence"), "review evidence"),
                              "baseline_scope_review_evidence": decisions.get("baseline_scope_review_evidence"),
                              "integration_verification_evidence": decisions.get("integration_verification_evidence"),
                              "baseline_integration_evidence": decisions.get("baseline_integration_evidence"),
                              "integrated": a.advance_integrated,
                              "items": sorted(chosen.values(), key=lambda x: x["change_id"])})
    print(json.dumps({"proposal_only": True, "lock": new_lock, "ledger": ledger,
                      "note": "Review and commit lock, ledger, module provenance and evidence together. No files changed."},
                     indent=2, sort_keys=True))
    return 0

if __name__ == "__main__":
    try:
        sys.exit(main())
    except (OSError, KeyError, ValueError, RuntimeError) as exc:
        print("omp triage: " + str(exc), file=sys.stderr)
        sys.exit(1)
