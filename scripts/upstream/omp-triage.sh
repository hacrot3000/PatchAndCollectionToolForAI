#!/bin/sh
set -eu
exec python3 "$(dirname "$0")/omp_triage.py" "$@"
