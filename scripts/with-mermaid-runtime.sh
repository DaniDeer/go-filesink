#!/usr/bin/env bash

set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
MERMAID_VERSION="12.4.1"
ASSET_DIR="$ROOT/docs/assets/javascripts"
ASSET="$ASSET_DIR/mermaid-$MERMAID_VERSION.min.js"
LOCK_DIR="$ASSET_DIR/.mermaid-runtime.lock"
PS_BIN="$(command -v ps 2>/dev/null || true)"
if [[ -z "$PS_BIN" ]]; then
    for candidate in /bin/ps /usr/bin/ps; do
        if [[ -x "$candidate" ]]; then
            PS_BIN="$candidate"
            break
        fi
    done
fi

if (($# == 0)); then
    echo "Usage: $0 command [arguments...]" >&2
    exit 2
fi

if [[ ! -d /proc && -z "$PS_BIN" ]]; then
    echo "Cannot inspect owned process groups: neither /proc nor ps is available." >&2
    exit 1
fi

mkdir -p "$ASSET_DIR"
if ! mkdir "$LOCK_DIR" 2>/dev/null; then
    echo "Another Mermaid runtime staging command owns $LOCK_DIR." >&2
    echo "If it was terminated abruptly, verify no owner is running before removing the stale lock." >&2
    exit 1
fi
printf '%s\n' "$$" >"$LOCK_DIR/pid"

asset_owned=0
runtime_output="$LOCK_DIR/runtime-paths"
child_pid=""
child_pgid=""
child_starting=0
pending_signal_status=""
cleanup() {
    if ((asset_owned)); then
        rm -f -- "$ASSET"
    fi
    rm -f -- "$runtime_output"
    rm -f -- "$LOCK_DIR/pid"
    rmdir "$LOCK_DIR"
    rmdir "$ASSET_DIR" 2>/dev/null || true
}
trap cleanup EXIT

forward_signal() {
    local status="$1"
    if [[ "$child_starting" == 1 ]]; then
        if [[ -z "$pending_signal_status" ]]; then
            pending_signal_status="$status"
        fi
        return
    fi

    trap '' INT TERM
    if [[ -n "$child_pgid" ]]; then
        kill -TERM -- "-$child_pgid" 2>/dev/null || true
        wait "$child_pid" 2>/dev/null || true
        wait_for_process_group "$child_pgid"
        child_pid=""
        child_pgid=""
    fi
    exit "$status"
}
trap 'forward_signal 130' INT
trap 'forward_signal 143' TERM

process_group_has_live_processes() {
    local pgid="$1"
    local stat_line fields state group
    if [[ -d /proc ]]; then
        for stat_line in /proc/[0-9]*/stat; do
            [[ -r "$stat_line" ]] || continue
            IFS= read -r fields <"$stat_line" || continue
            fields="${fields##*) }"
            state="${fields%% *}"
            fields="${fields#* }"
            fields="${fields#* }"
            group="${fields%% *}"
            if [[ "$group" == "$pgid" && "$state" != Z && "$state" != X ]]; then
                return 0
            fi
        done
        return 1
    fi

    local process_list
    process_list="$("$PS_BIN" -ax -o pgid= -o stat=)" || return 0
    while IFS=' ' read -r group state _; do
        if [[ "$group" == "$pgid" && "$state" != Z* && "$state" != X* ]]; then
            return 0
        fi
    done <<<"$process_list"
    return 1
}

wait_for_process_group() {
    local pgid="$1"
    while process_group_has_live_processes "$pgid"; do
        sleep 0.01
    done
}

run_child() {
    local status=0
    child_starting=1
    set -m
    "$@" &
    child_pid=$!
    child_pgid="$child_pid"
    set +m
    child_starting=0

    if [[ -n "$pending_signal_status" ]]; then
        forward_signal "$pending_signal_status"
    fi

    wait "$child_pid" || status=$?
    if process_group_has_live_processes "$child_pgid"; then
        kill -TERM -- "-$child_pgid" 2>/dev/null || true
        wait_for_process_group "$child_pgid"
    fi
    child_pid=""
    child_pgid=""
    return "$status"
}

if [[ -e "$ASSET" || -L "$ASSET" ]]; then
    echo "Refusing to overwrite existing documentation asset: $ASSET" >&2
    exit 1
fi

run_child nix build --no-update-lock-file --no-link --print-out-paths \
    "path:$ROOT#mermaid-runtime" >"$runtime_output"
runtime="$(<"$runtime_output")"

asset_owned=1
install -m 0644 "$runtime/share/mermaid/mermaid-$MERMAID_VERSION.min.js" "$ASSET"

run_child "$@"
