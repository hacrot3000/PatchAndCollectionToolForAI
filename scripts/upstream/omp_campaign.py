#!/usr/bin/env python3
"""OMP-11 selected fixture hooks; inventory is safe during construction.

Run only explicitly at the verification milestone, in a clean TaskDeck
checkout, with synthetic fixtures. No upstream fetch, provider call or
automatic checkout. A passing receipt is NOT the complete OMP-11 gate.
"""
import argparse
import hashlib
import json
from pathlib import Path
import re
import subprocess
import sys
import time

ROOT = Path(__file__).resolve().parents[2]
GO = ROOT / "vscode_tasks_menu_go"
REF = ROOT / "dev/upstream/omp-reference"
PREFIX = {"uce": "agentchat/uce", "agentchat": "agentchat", "server": "server"}


def git(*args):
    return subprocess.check_output(["git", "-C", str(ROOT), *args], text=True).strip()


def read_json(path):
    return json.loads(path.read_text(encoding="utf-8"))


def inventory():
    data = read_json(REF / "verification-inventory.json")
    vectors = read_json(REF / "semantic-vectors.json")
    fixtures = read_json(REF / "fixture-manifest.json")
    if (data["schema_version"] != 1 or
            data["upstream_sha"] != vectors["source_commit"] or
            data["upstream_sha"] != fixtures["source_commit"] or
            set(data["vectors"]) != {v["id"] for v in vectors["vectors"]}):
        raise ValueError("verification inventory pin/vector mismatch")
    if not set(data["vectors"].values()) <= set(data["groups"]):
        raise ValueError("unmapped vector")
    packages = {}
    for group, entries in data["groups"].items():
        if not entries:
            raise ValueError("empty group: " + group)
        for entry in entries:
            match = re.fullmatch(r"(uce|agentchat|server)/([a-z0-9_]+_test\.go):(Test[A-Za-z0-9_]+)", entry)
            if not match:
                raise ValueError("invalid hook: " + entry)
            kind, filename, name = match.groups()
            package = "./internal/" + PREFIX[kind]
            path = GO / "internal" / PREFIX[kind] / filename
            if not re.search(r"^func\s+" + name + r"\s*\(", path.read_text(encoding="utf-8"), re.M):
                raise ValueError("missing test hook: " + entry)
            packages.setdefault(package, set()).add(name)
    return data, {p: sorted(names) for p, names in sorted(packages.items())}


def step(output, name, argv, cwd, expected=()):
    start = time.monotonic()
    log = output / (name + ".log")
    code = None
    error = None
    with log.open("xb") as stream:
        try:
            result = subprocess.run(argv, cwd=cwd, stdout=stream,
                                    stderr=subprocess.STDOUT, timeout=900, check=False)
            code = result.returncode
        except (OSError, subprocess.TimeoutExpired) as exc:
            error = str(exc)
    # go test -run can succeed with zero matching tests. Require every
    # selected top-level test to actually pass, not just package exit zero.
    outcomes = {}
    skipped_children = set()
    package_pass = False
    if expected:
        with log.open(encoding="utf-8", errors="replace") as stream:
            for line in stream:
                try:
                    event = json.loads(line)
                except ValueError:
                    continue
                if not isinstance(event, dict):
                    continue
                action = event.get("Action")
                test = event.get("Test")
                if action in ("pass", "fail", "skip"):
                    if test in expected:
                        outcomes[test] = action
                    elif not test and action == "pass":
                        package_pass = True
                    elif action == "skip" and isinstance(test, str) and test.split("/", 1)[0] in expected:
                        skipped_children.add(test)
    missing = sorted(set(expected) - {k for k, v in outcomes.items() if v == "pass"})
    ok = code == 0 and error is None and not missing and not skipped_children and (not expected or package_pass)
    digest = hashlib.sha256()
    with log.open("rb") as stream:
        for chunk in iter(lambda: stream.read(65536), b""):
            digest.update(chunk)
    return {"name": name, "argv": argv, "cwd": str(cwd.relative_to(ROOT)),
            "exit_code": code, "error": error, "seconds": round(time.monotonic() - start, 3),
            "status": "PASS" if ok else "FAIL", "expected_tests": list(expected),
            "test_outcomes": outcomes, "missing_or_not_passed": missing,
            "skipped_selected_subtests": sorted(skipped_children),
            "log": log.name, "log_sha256": digest.hexdigest()}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=("inventory", "run"))
    parser.add_argument("--output", type=Path, help="new external directory for run receipts")
    parser.add_argument("--expected-head", help="required exact TaskDeck SHA for run")
    args = parser.parse_args()
    data, packages = inventory()
    head = git("rev-parse", "HEAD")
    receipt = {"schema_version": 1, "taskdeck_sha": head,
               "upstream_sha": data["upstream_sha"], "kind": "selected OMP hooks",
               "vectors": data["vectors"], "groups": data["groups"],
               "packages": packages, "external_gates": data["external_gates"],
               "provider_tokens": None, "cross_revision_comparison": None,
               "rust_oracle": "NOT_RUN", "overall_omp11": "NOT_VERIFIED",
               "steps": []}
    if args.action == "inventory":
        receipt["status"] = "NOT_RUN"
        print(json.dumps(receipt, indent=2, sort_keys=True))
        return 0
    if args.expected_head != head or git("status", "--porcelain"):
        raise ValueError("run requires exact --expected-head and clean checkout")
    if args.output is None:
        raise ValueError("run requires --output")
    output = args.output.expanduser().resolve()
    if output == ROOT or ROOT in output.parents or output in ROOT.parents:
        raise ValueError("output must be external to checkout")
    output.mkdir(parents=False, exist_ok=False)
    receipt["steps"].append(step(output, "fixture-integrity",
        [sys.executable, "scripts/upstream/omp_fixtures.py", "verify"], ROOT))
    for name in ("slip_inventory", "usage_intervals"):
        receipt["steps"].append(step(output, name,
            [sys.executable, "-B", "scripts/upstream/test_omp_" + name + ".py"], ROOT))
    for package, tests in packages.items():
        selector = "^(" + "|".join(tests) + ")$"
        name = package.split("/")[-1]
        receipt["steps"].append(step(output, name,
            ["go", "test", "-json", "-count=1", "-run", selector, package], GO, tests))
    receipt["checkout_unchanged"] = (git("rev-parse", "HEAD") == head and
                                     not git("status", "--porcelain"))
    receipt["status"] = "PASS" if receipt["checkout_unchanged"] and all(
        s["status"] == "PASS" for s in receipt["steps"]) else "FAIL"
    result = json.dumps(receipt, indent=2, sort_keys=True) + "\n"
    with (output / "receipt.json").open("x", encoding="utf-8") as stream:
        stream.write(result)
    print(result, end="")
    return 0 if receipt["status"] == "PASS" else 1


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (OSError, ValueError, KeyError, subprocess.SubprocessError) as exc:
        print("omp campaign: " + str(exc), file=sys.stderr)
        sys.exit(1)
