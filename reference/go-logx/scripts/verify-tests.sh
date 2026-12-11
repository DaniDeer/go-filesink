#!/usr/bin/env bash

set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

COVERAGE_DIR="$ROOT/dist/coverage"

mkdir -p "$COVERAGE_DIR"

echo "=== Go environment ==="
go version
go env GOOS GOARCH CGO_ENABLED

echo "=== Race-enabled regression ==="

go test -mod=readonly \
    -race \
    -count=3 \
    -timeout=90s \
    ./...

echo "=== Coverage collection ==="

go test -mod=readonly \
    -count=1 \
    -timeout=90s \
    -covermode=atomic \
    -coverpkg=./attr/...,./errx/...,./internal/...,./logx/... \
    -coverprofile="$COVERAGE_DIR/coverage.out" \
    ./...

echo "=== Coverage summary ==="

go tool cover -func="$COVERAGE_DIR/coverage.out" \
    >"$COVERAGE_DIR/summary.txt"

tail -n 1 "$COVERAGE_DIR/summary.txt"

echo "=== HTML coverage report ==="

go tool cover \
    -html="$COVERAGE_DIR/coverage.out" \
    -o "$COVERAGE_DIR/index.html"

echo "Coverage reports: $COVERAGE_DIR"
echo "All Go test checks passed."
