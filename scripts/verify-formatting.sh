#!/usr/bin/env bash

set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

files=()

file_list="$(mktemp)"
trap 'rm -f -- "$file_list"' EXIT

git ls-files -z \
    --cached \
    --others \
    --exclude-standard \
    -- '*.go' >"$file_list"

while IFS= read -r -d '' file; do
    if [[ -f "$file" ]]; then
        files+=("$file")
    fi
done <"$file_list"

if ((${#files[@]} == 0)); then
    echo "ERROR: No Go source files found."
    exit 1
fi

echo "=== Go formatting ==="

unformatted="$(gofmt -l "${files[@]}")"

if [[ -n "$unformatted" ]]; then
    printf '%s\n' "$unformatted"
    echo "ERROR: Go formatting check failed."
    exit 1
fi

echo "=== Go imports ==="

unformatted="$(goimports -l "${files[@]}")"

if [[ -n "$unformatted" ]]; then
    printf '%s\n' "$unformatted"
    echo "ERROR: Go imports check failed."
    exit 1
fi

echo "All Go formatting checks passed."
