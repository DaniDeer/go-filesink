#!/usr/bin/env bash

set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

echo "=== Nix formatting ==="

nix_files=()
shell_files=()

file_list="$(mktemp)"
trap 'rm -f -- "$file_list"' EXIT

git ls-files -z \
    --cached \
    --others \
    --exclude-standard \
    -- '*.nix' '*.sh' >"$file_list"

while IFS= read -r -d '' file; do
    [[ -f "$file" ]] || continue

    case "$file" in
        *.nix)
            nix_files+=("$file")
            ;;
        *.sh)
            shell_files+=("$file")
            ;;
    esac
done <"$file_list"

if ((${#nix_files[@]} > 0)); then
    nixfmt --check "${nix_files[@]}"
fi

echo "=== Nix flake validation ==="

nix flake check \
    --no-build \
    --all-systems \
    --no-update-lock-file

echo "=== Bash syntax ==="

for file in "${shell_files[@]}"; do
    bash -n "$file"
done

echo "=== ShellCheck ==="

if ((${#shell_files[@]} > 0)); then
    shellcheck "${shell_files[@]}"
fi

echo "=== Shell formatting ==="

if ((${#shell_files[@]} > 0)); then
    shfmt -i 4 -ci -d "${shell_files[@]}"
fi

echo "=== GitHub Actions validation ==="

if [[ -d .github/workflows ]] &&
    [[ -n "$(find .github/workflows -maxdepth 1 -type f \
        \( -name '*.yml' -o -name '*.yaml' \) -print -quit)" ]]; then
    actionlint
else
    echo "SKIP: No GitHub Actions workflows found."
fi

echo "All infrastructure checks passed."
