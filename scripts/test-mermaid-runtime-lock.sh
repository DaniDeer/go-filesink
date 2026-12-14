#!/usr/bin/env bash

set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
TASK_TMP="$(mktemp -d)"
FIRST_PID=""

cleanup() {
    touch "$TASK_TMP/release-build" "$TASK_TMP/release-command"
    if [[ -n "$FIRST_PID" ]]; then
        wait "$FIRST_PID" 2>/dev/null || true
    fi
    rm -rf -- "$TASK_TMP"
}
trap cleanup EXIT

mkdir -p "$TASK_TMP/repo/scripts" "$TASK_TMP/runtime/share/mermaid" "$TASK_TMP/bin"
cp "$ROOT/scripts/with-mermaid-runtime.sh" "$TASK_TMP/repo/scripts/"
printf '%s\n' 'synthetic runtime for the exclusive ownership regression' \
    >"$TASK_TMP/runtime/share/mermaid/mermaid-12.4.1.min.js"

cat >"$TASK_TMP/bin/nix" <<'FAKE_NIX'
#!/usr/bin/env bash
set -euo pipefail
if [[ -e "$MERMAID_TEST_BUILD_STARTED" ]]; then
    touch "$MERMAID_TEST_SECOND_NIX_CALL"
    exit 1
fi
touch "$MERMAID_TEST_BUILD_STARTED"
until [[ -e "$MERMAID_TEST_RELEASE_BUILD" ]]; do
    sleep 0.01
done
printf '%s\n' "$MERMAID_TEST_RUNTIME"
FAKE_NIX
chmod +x "$TASK_TMP/bin/nix"

export MERMAID_TEST_BUILD_STARTED="$TASK_TMP/build-started"
export MERMAID_TEST_RELEASE_BUILD="$TASK_TMP/release-build"
export MERMAID_TEST_RELEASE_COMMAND="$TASK_TMP/release-command"
export MERMAID_TEST_COMMAND_STARTED="$TASK_TMP/command-started"
export MERMAID_TEST_SECOND_NIX_CALL="$TASK_TMP/unexpected-second-nix-call"
export MERMAID_TEST_RUNTIME="$TASK_TMP/runtime"
export MERMAID_TEST_ASSET="$TASK_TMP/repo/docs/assets/javascripts/mermaid-12.4.1.min.js"

wait_for() {
    local path="$1"
    local attempts=0
    while [[ ! -e "$path" ]] && ((attempts < 1000)); do
        ((attempts += 1))
        sleep 0.01
    done
    [[ -e "$path" ]] && return 0
    echo "Timed out waiting for $path" >&2
    return 1
}

cat >"$TASK_TMP/hold-command.sh" <<'HOLD_COMMAND'
#!/usr/bin/env bash
set -euo pipefail
test -s "$MERMAID_TEST_ASSET"
touch "$MERMAID_TEST_COMMAND_STARTED"
until [[ -e "$MERMAID_TEST_RELEASE_COMMAND" ]]; do
    sleep 0.01
done
HOLD_COMMAND
chmod +x "$TASK_TMP/hold-command.sh"

PATH="$TASK_TMP/bin:$PATH" \
    "$TASK_TMP/repo/scripts/with-mermaid-runtime.sh" \
    "$TASK_TMP/hold-command.sh" &
FIRST_PID=$!
wait_for "$MERMAID_TEST_BUILD_STARTED"

if PATH="$TASK_TMP/bin:$PATH" \
    "$TASK_TMP/repo/scripts/with-mermaid-runtime.sh" true; then
    echo "A second staging owner unexpectedly succeeded." >&2
    exit 1
fi
test ! -e "$MERMAID_TEST_SECOND_NIX_CALL"
touch "$MERMAID_TEST_RELEASE_BUILD"
wait_for "$MERMAID_TEST_COMMAND_STARTED"
test -s "$MERMAID_TEST_ASSET"
test -d "$TASK_TMP/repo/docs/assets/javascripts/.mermaid-runtime.lock"
touch "$MERMAID_TEST_RELEASE_COMMAND"
wait "$FIRST_PID"
FIRST_PID=""
test ! -e "$MERMAID_TEST_ASSET"
test ! -e "$TASK_TMP/repo/docs/assets/javascripts/.mermaid-runtime.lock"

echo "Exclusive Mermaid runtime staging regression passed."
