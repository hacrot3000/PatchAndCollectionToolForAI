#!/bin/sh
set -eu
exec python3 "$(dirname "$0")/omp_tool.py" report "$@"
