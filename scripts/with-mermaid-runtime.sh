#!/usr/bin/env bash

set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
MERMAID_VERSION="12.4.1"
ASSET_DIR="$ROOT/docs/assets/javascripts"
ASSET="$ASSET_DIR/mermaid-$MERMAID_VERSION.min.js"
LOCK_DIR="$ASSET_DIR/.mermaid-runtime.lock"
PROC_ROOT="/proc"
PROCESS_INSPECTOR=""
PS_USABLE=0
PS_BIN="$(command -v ps 2>/dev/null || true)"
if [[ -z "$PS_BIN" ]]; then
    for candidate in /bin/ps /usr/bin/ps; do
        if [[ -x "$candidate" ]]; then
            PS_BIN="$candidate"
            break
        fi
    done
fi

parse_proc_stat() {
    local content="$1" fields
    [[ "$content" == *") "* ]] || return 1
    fields="${content##*) }"
    read -r PROC_STATE _ PROC_PGID _ <<<"$fields"
    [[ -n "$PROC_STATE" && "$PROC_PGID" =~ ^[0-9]+$ ]]
}

read_proc_stat() {
    local stat_path="$1" content
    if ! content="$(<"$stat_path")"; then
        return 1
    fi
    parse_proc_stat "$content"
}

if (($# == 0)); then
    echo "Usage: $0 command [arguments...]" >&2
    exit 2
fi

if [[ -d "$PROC_ROOT" ]]; then
    for candidate in "$PROC_ROOT"/[0-9]*/stat; do
        if [[ -r "$candidate" ]] && read_proc_stat "$candidate"; then
            PROCESS_INSPECTOR="proc"
            break
        fi
    done
fi

if [[ -n "$PS_BIN" ]]; then
    if ps_probe="$("$PS_BIN" -ax -o pid= -o pgid= -o stat= 2>/dev/null)"; then
        probe_pid=""
        probe_pgid=""
        probe_state=""
        while read -r listed_pid listed_pgid listed_state _; do
            if [[ "$listed_pid" == "$$" ]]; then
                probe_pid="$listed_pid"
                probe_pgid="$listed_pgid"
                probe_state="$listed_state"
                break
            fi
        done <<<"$ps_probe"
        if [[ "$probe_pid" == "$$" && "$probe_pgid" =~ ^[0-9]+$ && -n "$probe_state" ]]; then
            PS_USABLE=1
        fi
    fi
fi

if [[ -z "$PROCESS_INSPECTOR" ]]; then
    if ((PS_USABLE)); then
        PROCESS_INSPECTOR="ps"
    else
        echo "Cannot inspect owned process groups: neither a readable /proc nor usable ps is available." >&2
        exit 1
    fi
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
child_phase="idle"
pending_signal_status=""
preserve_staging=0
cleanup() {
    if ((preserve_staging)); then
        return 0
    fi
    if ((asset_owned)); then
        rm -f -- "$ASSET"
    fi
    rm -f -- "$runtime_output"
    rm -f -- "$LOCK_DIR/pid"
    rmdir "$LOCK_DIR"
    rmdir "$ASSET_DIR" 2>/dev/null || true
}
trap cleanup EXIT

preserve_staging_after_inspection_error() {
    preserve_staging=1
    printf 'Cannot verify that the owned process group has stopped; preserving Mermaid staging state at %s for manual recovery.\n' \
        "$LOCK_DIR" >&2
}

forward_signal() {
    local status="$1"
    if [[ "$child_starting" == 1 ]]; then
        if [[ -z "$pending_signal_status" ]]; then
            pending_signal_status="$status"
        fi
        return
    fi
    if [[ "$child_phase" == "cleanup" ]]; then
        if [[ -z "$pending_signal_status" ]]; then
            pending_signal_status="$status"
        fi
        return
    fi

    trap '' INT TERM
    if [[ -n "$child_pgid" ]]; then
        kill -TERM -- "-$child_pgid" 2>/dev/null || true
        wait "$child_pid" 2>/dev/null || true
        if ! wait_for_process_group "$child_pgid"; then
            preserve_staging_after_inspection_error
            exit "$status"
        fi
        child_pid=""
        child_pgid=""
    fi
    exit "$status"
}
trap 'forward_signal 130' INT
trap 'forward_signal 143' TERM

process_group_snapshot_proc() {
    local pgid="$1"
    local live=0 members="" stat_path pid state group
    for stat_path in "$PROC_ROOT"/[0-9]*/stat; do
        if [[ ! -r "$stat_path" ]]; then
            [[ ! -e "$stat_path" ]] || return 1
            continue
        fi
        if ! read_proc_stat "$stat_path"; then
            [[ ! -e "$stat_path" ]] || return 1
            continue
        fi
        pid="${stat_path#"$PROC_ROOT"/}"
        pid="${pid%%/*}"
        state="$PROC_STATE"
        group="$PROC_PGID"
        [[ "$pid" =~ ^[0-9]+$ ]] || return 1
        if [[ "$group" == "$pgid" ]]; then
            members+="$pid:$state"$'\n'
            if [[ "$state" != Z && "$state" != X ]]; then
                live=1
            fi
        fi
    done
    if [[ -n "$members" ]]; then
        members="$(printf '%s' "$members" | sort)"
    fi
    printf '%s\n%s' "$live" "$members"
}

process_group_snapshot_ps() {
    local pgid="$1" live=0 members="" process_list pid group state
    process_list="$("$PS_BIN" -ax -o pid= -o pgid= -o stat=)" || return 1
    while read -r pid group state _; do
        [[ -n "$pid$group$state" ]] || continue
        [[ "$pid" =~ ^[0-9]+$ && "$group" =~ ^[0-9]+$ && -n "$state" ]] || return 1
        if [[ "$group" == "$pgid" ]]; then
            members+="$pid:$state"$'\n'
            if [[ "$state" != Z* && "$state" != X* ]]; then
                live=1
            fi
        fi
    done <<<"$process_list"
    if [[ -n "$members" ]]; then
        members="$(printf '%s' "$members" | sort)"
    fi
    printf '%s\n%s' "$live" "$members"
}

process_group_snapshot() {
    local pgid="$1" snapshot
    if [[ "$PROCESS_INSPECTOR" == "proc" ]]; then
        if snapshot="$(process_group_snapshot_proc "$pgid")"; then
            printf '%s' "$snapshot"
            return 0
        fi
        ((PS_USABLE)) || return 1
    fi
    process_group_snapshot_ps "$pgid"
}

wait_for_process_group() {
    local pgid="$1" snapshot previous="" live scan_errors=0
    while :; do
        if ! snapshot="$(process_group_snapshot "$pgid")"; then
            ((scan_errors += 1))
            ((scan_errors < 3)) || return 1
            previous=""
            sleep 0.01
            continue
        fi
        scan_errors=0
        live="${snapshot%%$'\n'*}"
        if [[ "$live" == 0 && "$snapshot" == "$previous" ]]; then
            return 0
        fi
        previous="$snapshot"
        sleep 0.01
    done
}

finish_process_group() {
    local pgid="$1" snapshot previous="" live scan_errors=0
    while :; do
        if ! snapshot="$(process_group_snapshot "$pgid")"; then
            ((scan_errors += 1))
            ((scan_errors < 3)) || return 1
            previous=""
            sleep 0.01
            continue
        fi
        scan_errors=0
        live="${snapshot%%$'\n'*}"
        if [[ "$live" != 0 ]]; then
            kill -TERM -- "-$pgid" 2>/dev/null || true
            wait_for_process_group "$pgid" || return 1
            return 0
        fi
        if [[ "$snapshot" == "$previous" ]]; then
            return 0
        fi
        previous="$snapshot"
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

    child_phase="running"
    wait "$child_pid" || status=$?
    child_phase="cleanup"
    if ! finish_process_group "$child_pgid"; then
        preserve_staging_after_inspection_error
        if [[ -n "$pending_signal_status" ]]; then
            exit "$pending_signal_status"
        fi
        exit 1
    fi
    child_pid=""
    child_pgid=""
    child_starting=0
    child_phase="idle"
    if [[ -n "$pending_signal_status" ]]; then
        exit "$pending_signal_status"
    fi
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
