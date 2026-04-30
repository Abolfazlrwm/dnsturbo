#!/usr/bin/env bash
# run_stress.sh — run the dnsturbo stress + benchmark suite.
#
# Stress tests live one level up (v6/*.go) with //go:build stress because
# Go requires _test.go files to share the same directory as the package
# they test (package main cannot be imported by a subdirectory).
#
# Usage:
#   ./run_stress.sh              # run all stress tests with -race
#   ./run_stress.sh bench        # run benchmarks instead
#   ./run_stress.sh -run Pattern # run only matching stress tests

set -euo pipefail
cd "$(dirname "$0")/.."

TIMEOUT="${STRESS_TIMEOUT:-120s}"
RACE="${STRESS_RACE:--race}"

if [[ "${1:-}" == "bench" ]]; then
    shift
    echo "==> Running benchmarks"
    go test -tags=stress -bench=. -benchmem -benchtime=3s -timeout="${TIMEOUT}" "$@" ./...
else
    echo "==> Running stress tests (race=${RACE}, timeout=${TIMEOUT})"
    go test -tags=stress ${RACE} -count=1 -timeout="${TIMEOUT}" -v "$@" ./...
fi
