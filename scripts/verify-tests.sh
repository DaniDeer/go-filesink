#!/usr/bin/env bash

set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

COVERAGE_DIR="$ROOT/dist/coverage"

mkdir -p "$COVERAGE_DIR"
staging="$(mktemp -d "$COVERAGE_DIR/.current.XXXXXXXX")"
trap 'rm -rf -- "$staging"' EXIT

echo "=== Go environment ==="
go version
go env GOOS GOARCH CGO_ENABLED

echo "=== Race-enabled regression ==="

go test -mod=readonly \
    -race \
    -v \
    -count=3 \
    -timeout=90s \
    ./...

echo "=== Coverage collection ==="

go test -mod=readonly \
    -count=1 \
    -timeout=90s \
    -covermode=atomic \
    -coverpkg=./... \
    -coverprofile="$staging/coverage.out" \
    ./...

echo "=== Coverage summary ==="

go tool cover -func="$staging/coverage.out" \
    >"$staging/summary.txt"

tail -n 1 "$staging/summary.txt"

echo "=== HTML coverage report ==="

go tool cover \
    -html="$staging/coverage.out" \
    -o "$staging/index.html"

for report in coverage.out summary.txt index.html; do
    test -s "$staging/$report"
    mv -- "$staging/$report" "$COVERAGE_DIR/$report"
done

echo "Coverage reports: $COVERAGE_DIR"
echo "All Go test checks passed."
