#!/usr/bin/env bash

set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

echo "=== Go environment ==="
go version
go env GOOS GOARCH GOTOOLCHAIN

echo "=== Dependency integrity ==="
go mod verify

echo "=== Build validation ==="
go build -mod=readonly ./...

echo "=== Native static analysis ==="
go vet -mod=readonly ./...

echo "=== Windows static analysis ==="
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go vet -mod=readonly ./...

echo "=== Linter configuration ==="
golangci-lint config verify

echo "=== Extended linting ==="
golangci-lint run

echo "All Go code checks passed."
