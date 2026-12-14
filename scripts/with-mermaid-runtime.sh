#!/usr/bin/env bash

set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
MERMAID_VERSION="12.4.1"
ASSET_DIR="$ROOT/docs/assets/javascripts"
ASSET="$ASSET_DIR/mermaid-$MERMAID_VERSION.min.js"

if (($# == 0)); then
    echo "Usage: $0 command [arguments...]" >&2
    exit 2
fi

if [[ -e "$ASSET" || -L "$ASSET" ]]; then
    echo "Refusing to overwrite existing documentation asset: $ASSET" >&2
    exit 1
fi

runtime="$(nix build --no-update-lock-file --no-link --print-out-paths \
    "path:$ROOT#mermaid-runtime")"

mkdir -p "$ASSET_DIR"
cleanup() {
    rm -f -- "$ASSET"
    rmdir "$ASSET_DIR" 2>/dev/null || true
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

install -m 0644 "$runtime/share/mermaid/mermaid-$MERMAID_VERSION.min.js" "$ASSET"

"$@"
