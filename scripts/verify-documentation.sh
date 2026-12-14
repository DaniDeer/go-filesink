#!/usr/bin/env bash

set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"

if [[ "${GO_FILESINK_MERMAID_RUNTIME_STAGED:-}" != "1" ]]; then
    exec "$ROOT/scripts/with-mermaid-runtime.sh" \
        env GO_FILESINK_MERMAID_RUNTIME_STAGED=1 "$0" "$@"
fi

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

echo "=== Verify bundled Mermaid runtime ==="

runtime="$(nix build --no-update-lock-file --no-link --print-out-paths \
    "path:$ROOT#mermaid-runtime")"
site_runtime="$ROOT/site/assets/javascripts/mermaid-12.4.1.min.js"
test -s "$site_runtime"
cmp "$runtime/share/mermaid/mermaid-12.4.1.min.js" "$site_runtime"
cmp "$runtime/share/mermaid/LICENSE" \
    "$ROOT/site/third-party/mermaid-LICENSE.txt"
cmp "$runtime/share/mermaid/THIRD_PARTY_NOTICES" \
    "$ROOT/site/third-party/mermaid-THIRD_PARTY_NOTICES.txt"

bundle="$(find "$ROOT/site/assets/javascripts" -maxdepth 1 \
    -type f -name 'bundle.*.min.js' -print -quit)"
test -n "$bundle"
grep -Fq \
    'lt(new URL("assets/javascripts/mermaid-12.4.1.min.js",__md_scope))' \
    "$bundle"
if grep -Fq 'https://unpkg.com/mermaid@12/dist/mermaid.min.js' "$bundle"; then
    echo "ERROR: Generated UI bundle still points Mermaid at unpkg." >&2
    exit 1
fi

for check in \
    "$ROOT/site/architecture/index.html:2" \
    "$ROOT/site/architecture/concurrency/index.html:3" \
    "$ROOT/site/storage-recovery/index.html:1"; do
    page="${check%:*}"
    expected="${check##*:}"
    count="$(grep -c '<pre class="mermaid"><code>' "$page")"
    if [[ "$count" != "$expected" ]]; then
        echo "ERROR: Expected $expected Mermaid diagrams in $page, found $count." >&2
        exit 1
    fi
done

echo "=== Mermaid runtime staging ownership regression ==="
"$ROOT/scripts/test-mermaid-runtime-lock.sh"

echo "All documentation checks passed."
