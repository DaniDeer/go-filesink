#!/usr/bin/env bash

set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

echo "=== Go environment ==="
go version
go env GOTOOLCHAIN

echo "=== Native vulnerability analysis ==="
GOFLAGS=-mod=readonly govulncheck ./...

echo "=== Windows vulnerability analysis ==="
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    GOFLAGS=-mod=readonly govulncheck ./...

echo "All Go vulnerability checks passed."
