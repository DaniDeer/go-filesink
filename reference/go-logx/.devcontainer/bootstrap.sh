#!/usr/bin/env bash

set +x
set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
TOOLCHAIN="$ROOT/.devcontainer/.toolchain"

cd "$ROOT"

echo "Initializing go-logx development environment"

if [[ -n "${GITHUB_TOKEN:-}" ]]; then
    echo "Using authenticated GitHub API access"
    export NIX_CONFIG="${NIX_CONFIG:-}"$'\n'"access-tokens = github.com=${GITHUB_TOKEN}"
else
    echo "Using unauthenticated GitHub API access"
fi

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

go version
gopls version
nixfmt --version
govulncheck -version

echo "Development environment initialized successfully"
