# /// script
# requires-python = ">=3.10"
# dependencies = ["tiktoken==0.12.0"]
# ///
"""Count decoded model-visible fixture text, not HTTP escaping or billed tokens."""

import argparse
import json
import os
from pathlib import Path
import subprocess
import sys
from importlib.metadata import version

import tiktoken


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--encoding", default="o200k_base")
    args = parser.parse_args()
    encoding = tiktoken.get_encoding(args.encoding)
    root = Path(__file__).resolve().parents[1] / "vscode_tasks_menu_go"
    result = subprocess.run(
        ["go", "test", "-v", "-count=1", "-run", "^TestUCPBenchmark", "./internal/agentchat", "./internal/agentchat/ucc", "./internal/agentchat/uce"],
        cwd=root,
        env={**os.environ, "TASKDECK_UCP_TOKEN_CORPUS": "1", "TASKDECK_UCP_BENCHMARK_PYTHON": sys.executable},
        check=True,
        capture_output=True,
        text=True,
    )
    print(f"tiktoken={version('tiktoken')} encoding={encoding.name}; no provider framing/billing")
    pairs = {}
    for line in result.stdout.splitlines():
        _, marker, payload = line.partition("UCP_PAIR ")
        if marker:
            name, before, after = json.loads(payload)
            if name in pairs:
                raise ValueError(f"duplicate fixture: {name}")
            pairs[name] = (before, after)
    if not pairs:
        raise ValueError("no matched token fixtures emitted")
    for name, (before, after) in sorted(pairs.items()):
        old, new = (len(encoding.encode_ordinary(text)) for text in (before, after))
        if old == 0:
            raise ValueError(f"empty baseline: {name}")
        print(f"{name:46} {old:6} -> {new:6}  {(old - new) / old:7.1%}")


if __name__ == "__main__":
    try:
        main()
    except subprocess.CalledProcessError as err:
        raise SystemExit(err.stdout + err.stderr) from err
