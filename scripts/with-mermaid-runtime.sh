#!/usr/bin/env bash

set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
MERMAID_VERSION="12.4.1"
ASSET_DIR="$ROOT/docs/assets/javascripts"
ASSET="$ASSET_DIR/mermaid-$MERMAID_VERSION.min.js"
LOCK_DIR="$ASSET_DIR/.mermaid-runtime.lock"
PROC_ROOT="/proc"
PROCESS_INSPECTOR=""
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

proc_stat_path=""
if [[ -d "$PROC_ROOT" ]]; then
    for candidate in "$PROC_ROOT"/[0-9]*/stat; do
        if [[ -r "$candidate" ]]; then
            proc_stat_path="$candidate"
            break
        fi
    done
fi
if [[ -n "$proc_stat_path" ]]; then
    IFS= read -r proc_probe <"$proc_stat_path" || proc_stat_path=""
    if [[ -n "$proc_stat_path" ]]; then
        proc_probe="${proc_probe##*) }"
        read -r proc_state _ proc_group _ <<<"$proc_probe"
        if [[ -n "$proc_state" && "$proc_group" =~ ^[0-9]+$ ]]; then
            PROCESS_INSPECTOR="proc"
        else
            proc_stat_path=""
        fi
    fi
fi
if [[ -z "$PROCESS_INSPECTOR" ]]; then
    if [[ -z "$PS_BIN" ]]; then
        echo "Cannot inspect owned process groups: neither a readable /proc nor ps is available." >&2
        exit 1
    fi
    ps_probe="$("$PS_BIN" -ax -o pid= -o pgid= -o stat= 2>/dev/null)" || {
        echo "Cannot inspect owned process groups: ps cannot list process groups." >&2
        exit 1
    }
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
    if [[ "$probe_pid" != "$$" || ! "$probe_pgid" =~ ^[0-9]+$ || -z "$probe_state" ]]; then
        echo "Cannot inspect owned process groups: ps did not return a valid wrapper process entry." >&2
        exit 1
    fi
    PROCESS_INSPECTOR="ps"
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
        wait_for_process_group "$child_pgid"
        child_pid=""
        child_pgid=""
    fi
    exit "$status"
}
trap 'forward_signal 130' INT
trap 'forward_signal 143' TERM

process_group_snapshot() {
    local pgid="$1"
    local live=0 members="" stat_path fields state group pid process_list
    if [[ "$PROCESS_INSPECTOR" == "proc" ]]; then
        for stat_path in "$PROC_ROOT"/[0-9]*/stat; do
            if [[ ! -r "$stat_path" ]]; then
                [[ ! -e "$stat_path" ]] || return 1
                continue
            fi
            if ! IFS= read -r fields <"$stat_path"; then
                [[ ! -e "$stat_path" ]] || return 1
                continue
            fi
            pid="${stat_path#"$PROC_ROOT"/}"
            pid="${pid%%/*}"
            fields="${fields##*) }"
            read -r state _ group _ <<<"$fields"
            [[ "$pid" =~ ^[0-9]+$ && -n "$state" && "$group" =~ ^[0-9]+$ ]] || return 1
            if [[ "$group" == "$pgid" ]]; then
                members+="$pid:$state"$'\n'
                if [[ "$state" != Z && "$state" != X ]]; then
                    live=1
                fi
            fi
        done
    else
        process_list="$("$PS_BIN" -ax -o pid= -o pgid= -o stat=)" || return 1
        while read -r pid group state _; do
            if [[ "$group" == "$pgid" ]]; then
                members+="$pid:$state"$'\n'
                if [[ "$state" != Z* && "$state" != X* ]]; then
                    live=1
                fi
            fi
        done <<<"$process_list"
    fi
    if [[ -n "$members" ]]; then
        members="$(printf '%s' "$members" | sort)"
    fi
    printf '%s\n%s' "$live" "$members"
}

wait_for_process_group() {
    local pgid="$1" snapshot previous="" live
    while :; do
        if ! snapshot="$(process_group_snapshot "$pgid")"; then
            previous=""
            sleep 0.01
            continue
        fi
        live="${snapshot%%$'\n'*}"
        if [[ "$live" == 0 && "$snapshot" == "$previous" ]]; then
            return 0
        fi
        previous="$snapshot"
        sleep 0.01
    done
}

finish_process_group() {
    local pgid="$1" snapshot previous="" live
    while :; do
        if ! snapshot="$(process_group_snapshot "$pgid")"; then
            previous=""
            sleep 0.01
            continue
        fi
        live="${snapshot%%$'\n'*}"
        if [[ "$live" != 0 ]]; then
            kill -TERM -- "-$pgid" 2>/dev/null || true
            wait_for_process_group "$pgid"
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
    finish_process_group "$child_pgid"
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
