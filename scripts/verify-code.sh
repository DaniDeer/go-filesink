#!/usr/bin/env bash

set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

echo "=== Go environment ==="
go version
go env GOOS GOARCH GOTOOLCHAIN

echo "=== Dependency integrity ==="
go mod verify

echo "=== Standard-library-only production dependencies ==="
dependency_format='{{if not .Standard}}{{if .Module}}{{if not .Module.Main}}{{.ImportPath}}{{end}}{{else}}{{.ImportPath}}{{end}}{{end}}'
external_dependencies="$(go list -mod=readonly -deps -f "$dependency_format" ./... | sed '/^$/d')"
if [[ -n "$external_dependencies" ]]; then
    printf 'Unexpected production dependencies:\n%s\n' "$external_dependencies" >&2
    exit 1
fi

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
