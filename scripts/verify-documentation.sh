#!/usr/bin/env bash

set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

echo "=== Markdown linting ==="

markdownlint-cli2

echo "=== Local documentation links ==="

files=()

file_list="$(mktemp)"
trap 'rm -f -- "$file_list"' EXIT

git ls-files -z \
    --cached \
    --others \
    --exclude-standard \
    -- '*.md' >"$file_list"

while IFS= read -r -d '' file; do
    if [[ -f "$file" ]]; then
        files+=("$file")
    fi
done <"$file_list"

if ((${#files[@]} == 0)); then
    echo "ERROR: No Markdown files found."
    exit 1
fi

lychee \
    --offline \
    --include-fragments=anchor-only \
    --no-progress \
    --root-dir "$ROOT" \
    "${files[@]}"

echo "=== Strict Zensical site build ==="

nix run --no-update-lock-file "path:$ROOT#zensical" -- build --clean --strict

echo "All documentation checks passed."
