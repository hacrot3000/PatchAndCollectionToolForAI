#!/usr/bin/env python3
"""Offline, scripted UCE-before versus UCE-after comparison.

Run from a reviewed clean candidate checkout. Build only disposable Git archive
copies, never execute native PATCH or a provider request. Requires cached Go
dependencies and a local toolchain; does not fetch missing dependencies.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[2]
BASELINE = "2d57353662bf395975779696a9edabbcf4f58e6e"
UPSTREAM = "fbac17db52765f7e09916c08f9020000ef37a824"
TEMPLATE = ROOT / "dev/upstream/omp-reference/cross_revision_fixture.go.txt"
CASES = {"common_substitution", "move_and_reuse"}
SHA = re.compile(r"[0-9a-f]{40}")
FIELDS = ("program_bytes", "tool_argument_bytes", "responses_template_bytes",
          "instructions_text_bytes", "instructions_json_bytes", "tools_json_bytes",
          "input_json_bytes", "other_wire_bytes")


def git(*args):
    return subprocess.check_output(["git", "-C", str(ROOT), *args], text=True).strip()


def sha(data):
    return hashlib.sha256(data).hexdigest()


def archive_copy(commit, target):
    target.mkdir()
    # Explicit reviewed commits only. External tar sees only the local Git
    # archive, not user-supplied packages. No checkout hooks or network.
    with subprocess.Popen(["git", "-C", str(ROOT), "archive", "--format=tar", commit,
                           "vscode_tasks_menu_go"], stdout=subprocess.PIPE) as proc:
        unpack = subprocess.run(["tar", "-xf", "-", "-C", str(target)], stdin=proc.stdout)
        proc.stdout.close()
        if proc.wait() or unpack.returncode:
            raise ValueError("Git archive extraction failed")


def run_arm(arm, commit, target, output, fixture):
    archive_copy(commit, target)
    module = target / "vscode_tasks_menu_go"
    test = module / "internal/agentchat/omp_cross_revision_fixture_test.go"
    with test.open("xb") as stream:
        stream.write(fixture)
    env = dict(os.environ, OMP_COMPARE_ARM=arm, GOPROXY="off", GOSUMDB="off",
               GOTOOLCHAIN="local", GOWORK="off", GOFLAGS="")
    argv = ["go", "test", "-json", "-count=1", "-run", "^TestOMPCrossRevisionFixture$",
            "./internal/agentchat"]
    log = output / (arm + ".jsonl")
    code = None
    try:
        with log.open("xb") as stream:
            code = subprocess.run(argv, cwd=module, env=env, stdout=stream,
                                  stderr=subprocess.STDOUT, timeout=600).returncode
    except subprocess.TimeoutExpired:
        pass
    rows = {}
    passed = set()
    package_pass = False
    malformed = False
    failed_tests = set()
    failure_details = []
    for line in log.read_text(encoding="utf-8", errors="replace").splitlines():
        try:
            event = json.loads(line)
        except ValueError:
            continue
        if not isinstance(event, dict):
            continue
        if event.get("Action") == "pass":
            if event.get("Test"):
                passed.add(event["Test"])
            else:
                package_pass = True
        if event.get("Action") == "fail" and isinstance(event.get("Test"), str):
            failed_tests.add(event["Test"])
        value = event.get("Output", "")
        # Only synthetic fixture diagnostics; no live source or provider data.
        if (isinstance(value, str) and "omp_cross_revision_fixture_test.go:" in value
                and "OMP_PAIR " not in value and len(failure_details) < 8):
            failure_details.append(value.strip()[:500])
        if not isinstance(value, str) or "OMP_PAIR " not in value:
            continue
        try:
            row = json.loads(value.split("OMP_PAIR ", 1)[1])
            name = row["case"]
            if name not in CASES or name in rows or row["arm"] != arm:
                raise ValueError("duplicate or invalid row")
            if any(type(row[k]) is not int or row[k] <= 0 for k in FIELDS):
                raise ValueError("invalid measurement")
            if row["responses_template_bytes"] != sum(row[k] for k in (
                    "instructions_json_bytes", "tools_json_bytes", "input_json_bytes", "other_wire_bytes")):
                raise ValueError("wire component accounting mismatch")
            if any(not re.fullmatch("[0-9a-f]{64}", row[k])
                   for k in ("source_sha256", "goal_sha256", "outcome_sha256")):
                raise ValueError("invalid fixture binding")
            rows[name] = row
        except (ValueError, KeyError, TypeError):
            malformed = True
    expected = {"TestOMPCrossRevisionFixture"} | {
        "TestOMPCrossRevisionFixture/" + case for case in CASES}
    ok = code == 0 and package_pass and expected <= passed and set(rows) == CASES and not malformed
    return {"sha": commit, "argv": argv, "exit_code": code,
            "status": "PASS" if ok else "FAIL", "rows": rows,
            "failed_tests": sorted(failed_tests), "failure_details": failure_details,
            "passed_tests": sorted(passed), "log": log.name, "log_sha256": sha(log.read_bytes())}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--candidate", required=True, help="exact reviewed HEAD SHA")
    parser.add_argument("--output", required=True, type=Path, help="new external receipt directory")
    args = parser.parse_args()
    if not SHA.fullmatch(args.candidate) or args.candidate == BASELINE:
        raise ValueError("distinct exact candidate SHA required")
    if git("rev-parse", "HEAD") != args.candidate or git("status", "--porcelain"):
        raise ValueError("requires clean candidate checkout")
    if git("rev-parse", BASELINE + "^{commit}") != BASELINE:
        raise ValueError("pinned baseline must exist locally")
    subprocess.run(["git", "-C", str(ROOT), "merge-base", "--is-ancestor", BASELINE, args.candidate],
                   check=True)
    output = args.output.expanduser().resolve()
    if output == ROOT or ROOT in output.parents or output in ROOT.parents:
        raise ValueError("output must be external to checkout")
    output.mkdir(exist_ok=False)
    fixture = TEMPLATE.read_bytes()
    with tempfile.TemporaryDirectory(prefix="omp-paired-", dir=output) as tmp:
        before = run_arm("baseline", BASELINE, Path(tmp) / "before", output, fixture)
        after = run_arm("candidate", args.candidate, Path(tmp) / "after", output, fixture)
    pairs = []
    matched = before["status"] == after["status"] == "PASS"
    # A failed workload must not erase valid independent matched evidence.
    # Overall PASS still requires every workload and both package passes.
    for name in sorted(CASES):
        key = "TestOMPCrossRevisionFixture/" + name
        if (key not in before["passed_tests"] or key not in after["passed_tests"]
                or name not in before["rows"] or name not in after["rows"]):
            matched = False
            pairs.append({"case": name, "matched_virtual_outcome": False,
                          "status": "UNMATCHED", "measurements": None})
            continue
        b, a = before["rows"][name], after["rows"][name]
        equal = all(b[k] == a[k] for k in ("source_sha256", "goal_sha256", "outcome_sha256"))
        matched = matched and equal
        pairs.append({"case": name, "matched_virtual_outcome": equal,
                      "status": "MATCHED" if equal else "UNMATCHED",
                      "measurements": {k: {"before": b[k], "after": a[k],
                                           "saved_bytes": b[k] - a[k]} for k in FIELDS} if equal else None})
    unchanged = git("rev-parse", "HEAD") == args.candidate and not git("status", "--porcelain")
    receipt = {"schema_version": 1, "kind": "scripted virtual UCE cross-revision fixture",
               "upstream_sha": UPSTREAM, "fixture_sha256": sha(fixture),
               "baseline": before, "candidate": after, "pairs": pairs,
               "checkout_unchanged": unchanged, "provider_usage": None,
               "native_execution": "NOT_RUN", "omp_only_attribution": False,
               "overall_omp11": "NOT_VERIFIED",
               "status": "PASS" if matched and unchanged else "FAIL"}
    result = json.dumps(receipt, indent=2, sort_keys=True) + "\n"
    (output / "receipt.json").write_text(result, encoding="utf-8")
    print(result, end="")
    return 0 if receipt["status"] == "PASS" else 1


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (OSError, ValueError, subprocess.SubprocessError) as exc:
        print("OMP cross-revision comparison failed: " + str(exc), file=sys.stderr)
        sys.exit(1)
