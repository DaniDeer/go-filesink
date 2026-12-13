#!/usr/bin/env bash

set +x
set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
TOOLCHAIN="$ROOT/.devcontainer/.toolchain"

cd "$ROOT"

echo "Initializing go-filesink development environment"

if [[ ! -f flake.lock ]]; then
    echo "ERROR: flake.lock is missing"
    exit 1
fi

echo "Building pinned development toolchain"

nix build \
    --no-update-lock-file \
    --out-link "$TOOLCHAIN" \
    "path:$ROOT#toolchain"

echo "Validating development toolchain"

export PATH="$TOOLCHAIN/bin:$PATH"
export GOTOOLCHAIN=local

test "$(go env GOVERSION)" = "go1.26.12"
go version
gopls version
nixfmt --version
govulncheck -version
zensical_version="$(nix run --no-update-lock-file "path:$ROOT#zensical" -- --version)"
test "$zensical_version" = "0.1.6"
printf '%s\n' "$zensical_version"

echo "Development environment initialized successfully"
