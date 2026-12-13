#!/usr/bin/env bash
# Runs every test with the race detector on, then fails if total coverage is below the minimum.
# Pre-commit and CI both call it.
set -euo pipefail

min_coverage=90

cd "$(dirname "${BASH_SOURCE[0]}")/.."

go test ./... -race -coverprofile=coverage.out

total=$(go tool cover -func=coverage.out | awk '$1 == "total:" { sub(/%/, "", $NF); print $NF }')
if [[ -z "$total" ]]; then
  echo "Could not read the total coverage from coverage.out" >&2
  exit 1
fi

if awk -v total="$total" -v min="$min_coverage" 'BEGIN { exit !(total < min) }'; then
  echo "Coverage ${total}% is below the ${min_coverage}% minimum: add tests, keep the minimum" >&2
  exit 1
fi
echo "Coverage OK: ${total}% (minimum ${min_coverage}%)"
