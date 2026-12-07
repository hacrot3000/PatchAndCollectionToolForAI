#!/usr/bin/env python3
"""Compare final synthetic Legacy wire projections on isolated Git revisions.
No provider calls. Requires local Git objects, Go toolchain and dependencies.
Run from the repository root; never changes the live checkout or journal.
"""
import argparse
import json
import pathlib
import subprocess
import tempfile

FIXTURE = pathlib.Path("vscode_tasks_menu_go/internal/server/agent_chat_cache_cross_revision_fixture_test.go")
MARKER = "CACHE_WIRE_FIXTURE "
BASELINES = ("ab9b32b1f888fbb6c2477f8dc8718471f27ed480", "d6cc306cb155f175826353aa875c183e66b6dd3e")
PHASES = ("ordinary", "ordinary_append", "manifest_feedback", "recovery_guidance", "recovery_cleared", "archive_boundary")

def git(repo, *args):
    return subprocess.check_output(["git", "-C", str(repo), *args], text=True).strip()

def rows_from_log(log):
    rows = {}
    for line in log.splitlines():
        if MARKER not in line:
            continue
        row = json.loads(line.split(MARKER, 1)[1])
        key = (row["api"], row["phase"])
        if key in rows:
            raise ValueError("duplicate fixture row")
        rows[key] = row
    expected = {(api, phase) for api in ("responses", "chat_completions") for phase in PHASES}
    if set(rows) != expected:
        raise ValueError("incomplete fixture coverage")
    return [rows[key] for key in sorted(rows)]

def measure(repo, sha, fixture, dest):
    git(repo, "worktree", "add", "--detach", str(dest), sha)
    try:
        # Historical revisions predate the test-only mode resolver. The old
        # environment value selects the same legacy wire policy there.
        # Do not inject the new runtime code or change benchmark inputs.
        source = fixture.read_text(encoding="utf-8")
        helper = (dest / FIXTURE).with_name("agent_historical_mode_fixture_test.go")
        if not helper.is_file():
            source = source.replace('historicalAgentModeFixture(t,"legacy")',
                                    't.Setenv("TASKDECK_EDIT_MODE","legacy")')
        (dest / FIXTURE).write_text(source, encoding="utf-8")
        result = subprocess.run(["go", "test", "-count=1", "-run", "^TestAgentCacheCrossRevisionWireFixture$", "-v", "./internal/server"],
                                cwd=dest / "vscode_tasks_menu_go", text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
        if result.returncode:
            # Only synthetic fixture/test output; no live provider trace.
            raise RuntimeError("fixture failed at " + sha + "\n" + result.stdout[-4000:])
        return rows_from_log(result.stdout)
    finally:
        git(repo, "worktree", "remove", "--force", str(dest))

def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--repo", default=".")
    ap.add_argument("--baseline", action="append", help="Git ref; repeat for multiple baselines (defaults: pre-H23 and pre-UCP)")
    ap.add_argument("--candidate", default="HEAD")
    args = ap.parse_args()
    repo = pathlib.Path(args.repo).resolve()
    fixture = repo / FIXTURE
    if not fixture.is_file():
        ap.error("fixture missing from current checkout")
    refs = [*(args.baseline or BASELINES), args.candidate]
    # Resolve ALL refs before creating any worktree. Never fetch or change HEAD.
    shas = [git(repo, "rev-parse", "--verify", ref + "^{commit}") for ref in refs]
    with tempfile.TemporaryDirectory(prefix="taskdeck-cache-wire-") as tmp:
        runs = [{"sha": sha, "rows": measure(repo, sha, fixture, pathlib.Path(tmp) / str(i))} for i, sha in enumerate(shas)]
    candidate = runs[-1]
    comparisons = []
    for run in runs[:-1]:
        for a, b in zip(run["rows"], candidate["rows"]):
            if (a["api"], a["phase"]) != (b["api"], b["phase"]):
                raise ValueError("incompatible fixture rows")
            comparisons.append({"baseline": run["sha"], "candidate": candidate["sha"], "api": a["api"], "phase": a["phase"],
                                "wire_bytes_delta": b["wire_bytes"] - a["wire_bytes"],
                                "instruction_bytes_delta": b["instruction_bytes"] - a["instruction_bytes"],
                                "tool_bytes_delta": b["tool_bytes"] - a["tool_bytes"],
                                "common_segment_bytes_delta": b["common_segment_bytes"] - a["common_segment_bytes"],
                                "projection_before": a["projection"], "projection_after": b["projection"]})
    print(json.dumps({"note": "Synthetic common Legacy API only; no live cache or tokenizer claim. Pre-H23 parent is not a matched historical deployed binary.", "runs": runs, "comparisons": comparisons}, indent=2))

if __name__ == "__main__":
    main()
