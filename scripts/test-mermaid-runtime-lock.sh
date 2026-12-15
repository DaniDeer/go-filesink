#!/usr/bin/env bash

set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
TASK_TMP="$(mktemp -d)"
PS_BIN="$(command -v ps 2>/dev/null || true)"
if [[ -z "$PS_BIN" ]]; then
    for candidate in /bin/ps /usr/bin/ps; do
        if [[ -x "$candidate" ]]; then
            PS_BIN="$candidate"
            break
        fi
    done
fi
FIRST_PID=""
TERM_WRAPPER_PID=""
TERM_CHILD_PID=""
TERM_DESCENDANT_PID=""
TERM_ALLOW_EXIT=""
FORK_WRAPPER_PID=""
FORK_WORKER_PID=""
FORK_WRITER_PID=""
FORK_ALLOW_EXIT=""

kill_owned_fixture() {
    local signal="$1"
    local pid="$2"
    [[ -n "$pid" ]] || return 0
    local command
    if [[ -n "$PS_BIN" ]]; then
        command="$("$PS_BIN" -p "$pid" -o args= 2>/dev/null || true)"
    elif [[ -r "/proc/$pid/cmdline" ]]; then
        command="$(tr '\0' ' ' <"/proc/$pid/cmdline" 2>/dev/null || true)"
    else
        command=""
    fi
    if [[ "$command" == *"$TASK_TMP"* ]]; then
        kill -"$signal" "$pid" 2>/dev/null || true
    fi
}

wait_for_process_exit() {
    local pid="$1"
    local attempts=0
    while ((attempts < 1000)); do
        local state
        state="$(ps -p "$pid" -o stat= 2>/dev/null | tr -d '[:space:]' || true)"
        if [[ -z "$state" || "$state" == Z* ]]; then
            wait "$pid" 2>/dev/null || true
            return 0
        fi
        ((attempts += 1))
        sleep 0.01
    done
    kill -KILL "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
    return 1
}

cleanup() {
    touch "$TASK_TMP/release-build" "$TASK_TMP/release-command"
    if [[ -n "$TERM_ALLOW_EXIT" ]]; then
        touch "$TERM_ALLOW_EXIT"
    fi
    if [[ -n "$FORK_ALLOW_EXIT" ]]; then
        touch "$FORK_ALLOW_EXIT"
    fi
    if [[ -n "$TERM_WRAPPER_PID" ]]; then
        kill -TERM "$TERM_WRAPPER_PID" 2>/dev/null || true
    fi
    if [[ -n "$FORK_WRAPPER_PID" ]]; then
        kill -TERM "$FORK_WRAPPER_PID" 2>/dev/null || true
    fi
    if [[ -n "$TERM_CHILD_PID" ]]; then
        kill_owned_fixture TERM "$TERM_CHILD_PID"
    fi
    if [[ -n "$TERM_DESCENDANT_PID" ]]; then
        kill_owned_fixture TERM "$TERM_DESCENDANT_PID"
    fi
    if [[ -n "$FORK_WORKER_PID" ]]; then
        kill_owned_fixture TERM "$FORK_WORKER_PID"
    fi
    if [[ -n "$FORK_WRITER_PID" ]]; then
        kill_owned_fixture TERM "$FORK_WRITER_PID"
    fi
    if [[ -n "$FIRST_PID" ]]; then
        wait_for_process_exit "$FIRST_PID" || true
    fi
    if [[ -n "$TERM_WRAPPER_PID" ]]; then
        wait_for_process_exit "$TERM_WRAPPER_PID" || true
    fi
    if [[ -n "$FORK_WRAPPER_PID" ]]; then
        wait_for_process_exit "$FORK_WRAPPER_PID" || true
    fi
    if [[ -n "$TERM_CHILD_PID" ]]; then
        kill_owned_fixture KILL "$TERM_CHILD_PID"
    fi
    if [[ -n "$TERM_DESCENDANT_PID" ]]; then
        kill_owned_fixture KILL "$TERM_DESCENDANT_PID"
    fi
    if [[ -n "$FORK_WORKER_PID" ]]; then
        kill_owned_fixture KILL "$FORK_WORKER_PID"
    fi
    if [[ -n "$FORK_WRITER_PID" ]]; then
        kill_owned_fixture KILL "$FORK_WRITER_PID"
        wait "$FORK_WRITER_PID" 2>/dev/null || true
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

wait_for_exit() {
    local path="$1"
    local attempts=0
    while [[ -e "$path" ]] && ((attempts < 1000)); do
        ((attempts += 1))
        sleep 0.01
    done
    if [[ -e "$path" ]]; then
        kill -KILL "$TERM_WRAPPER_PID" 2>/dev/null || true
        kill_owned_fixture KILL "$TERM_CHILD_PID"
        wait "$TERM_WRAPPER_PID" 2>/dev/null || true
        TERM_WRAPPER_PID=""
        echo "Timed out waiting for cleanup of $path." >&2
        return 1
    fi
}

pid_has_live_process() {
    local pid="$1"
    local state fields
    if ! kill -0 "$pid" 2>/dev/null; then
        return 1
    fi
    if [[ -r "/proc/$pid/stat" ]]; then
        IFS= read -r fields <"/proc/$pid/stat" || return 1
        fields="${fields##*) }"
        read -r state _ <<<"$fields"
    elif [[ -n "$PS_BIN" ]]; then
        state="$("$PS_BIN" -p "$pid" -o stat= 2>/dev/null | tr -d '[:space:]' || true)"
    else
        echo "Cannot inspect process $pid: neither /proc nor ps is available." >&2
        return 2
    fi
    [[ -n "$state" && "$state" != Z* && "$state" != X* ]]
}

wait_for_pid_stop() {
    local pid="$1"
    local attempts=0
    while pid_has_live_process "$pid" && ((attempts < 1000)); do
        ((attempts += 1))
        sleep 0.01
    done
    if pid_has_live_process "$pid"; then
        echo "Timed out waiting for process $pid to stop." >&2
        return 1
    fi
}

test_termination_cleanup() {
    local phase="$1"
    local phase_tmp="$TASK_TMP/termination-$phase"
    mkdir -p "$phase_tmp/repo/scripts" "$phase_tmp/runtime/share/mermaid" \
        "$phase_tmp/bin"
    cp "$ROOT/scripts/with-mermaid-runtime.sh" "$phase_tmp/repo/scripts/"
    printf '%s\n' 'termination fixture runtime' \
        >"$phase_tmp/runtime/share/mermaid/mermaid-12.4.1.min.js"

    cat >"$phase_tmp/bin/nix" <<'FAKE_NIX'
#!/usr/bin/env bash
set -euo pipefail
if [[ "$MERMAID_TEST_PHASE" == "build" ]]; then
    stop_on_term() {
        touch "$MERMAID_TEST_TERM_RECEIVED"
        while [[ ! -e "$MERMAID_TEST_ALLOW_EXIT" ]]; do sleep 0.01; done
        touch "$MERMAID_TEST_CHILD_STOPPED"
        exit 0
    }
    trap stop_on_term TERM
    printf '%s\n' "$$" >"$MERMAID_TEST_CHILD_PID"
    touch "$MERMAID_TEST_CHILD_STARTED"
    while :; do sleep 0.01; done
fi
printf '%s\n' "$MERMAID_TEST_RUNTIME"
FAKE_NIX
    chmod +x "$phase_tmp/bin/nix"

    cat >"$phase_tmp/hold-command.sh" <<'HOLD_COMMAND'
#!/usr/bin/env bash
set -euo pipefail
stop_on_term() {
    touch "$MERMAID_TEST_PARENT_TERM_RECEIVED"
    touch "$MERMAID_TEST_PARENT_STOPPED"
    exit 0
}
trap stop_on_term TERM
"$MERMAID_TEST_DESCENDANT_SCRIPT" &
descendant_pid=$!
printf '%s\n' "$descendant_pid" >"$MERMAID_TEST_DESCENDANT_PID"
printf '%s\n' "$$" >"$MERMAID_TEST_CHILD_PID"
touch "$MERMAID_TEST_CHILD_STARTED"
wait "$descendant_pid"
HOLD_COMMAND

    cat >"$phase_tmp/descendant.sh" <<'DESCENDANT'
#!/usr/bin/env bash
set -euo pipefail
stop_on_term() {
    touch "$MERMAID_TEST_TERM_RECEIVED"
    while [[ ! -e "$MERMAID_TEST_ALLOW_EXIT" ]]; do sleep 0.01; done
    touch "$MERMAID_TEST_DESCENDANT_STOPPED"
    exit 0
}
trap stop_on_term TERM
touch "$MERMAID_TEST_DESCENDANT_STARTED"
while :; do sleep 0.01; done
DESCENDANT
    chmod +x "$phase_tmp/hold-command.sh"
    chmod +x "$phase_tmp/descendant.sh"

    export MERMAID_TEST_PHASE="$phase"
    export MERMAID_TEST_CHILD_PID="$phase_tmp/child.pid"
    export MERMAID_TEST_CHILD_STARTED="$phase_tmp/child-started"
    export MERMAID_TEST_CHILD_STOPPED="$phase_tmp/child-stopped"
    export MERMAID_TEST_TERM_RECEIVED="$phase_tmp/term-received"
    export MERMAID_TEST_PARENT_TERM_RECEIVED="$phase_tmp/parent-term-received"
    export MERMAID_TEST_PARENT_STOPPED="$phase_tmp/parent-stopped"
    export MERMAID_TEST_DESCENDANT_STARTED="$phase_tmp/descendant-started"
    export MERMAID_TEST_DESCENDANT_STOPPED="$phase_tmp/descendant-stopped"
    export MERMAID_TEST_DESCENDANT_PID="$phase_tmp/descendant.pid"
    export MERMAID_TEST_DESCENDANT_SCRIPT="$phase_tmp/descendant.sh"
    TERM_ALLOW_EXIT="$phase_tmp/allow-exit"
    export MERMAID_TEST_ALLOW_EXIT="$TERM_ALLOW_EXIT"
    export MERMAID_TEST_RUNTIME="$phase_tmp/runtime"
    if [[ "$phase" == "command" ]]; then
        PATH="$phase_tmp/bin:$PATH" \
            "$phase_tmp/repo/scripts/with-mermaid-runtime.sh" \
            "$phase_tmp/hold-command.sh" &
    else
        PATH="$phase_tmp/bin:$PATH" \
            "$phase_tmp/repo/scripts/with-mermaid-runtime.sh" true &
    fi
    TERM_WRAPPER_PID=$!
    wait_for "$MERMAID_TEST_CHILD_STARTED"
    TERM_CHILD_PID="$(<"$MERMAID_TEST_CHILD_PID")"
    if [[ "$phase" == "command" ]]; then
        wait_for "$MERMAID_TEST_DESCENDANT_STARTED"
        TERM_DESCENDANT_PID="$(<"$MERMAID_TEST_DESCENDANT_PID")"
    fi
    if [[ "$phase" == "command" ]]; then
        test -s "$phase_tmp/repo/docs/assets/javascripts/mermaid-12.4.1.min.js"
    else
        test ! -e "$phase_tmp/repo/docs/assets/javascripts/mermaid-12.4.1.min.js"
    fi

    kill -TERM "$TERM_WRAPPER_PID"
    if [[ "$phase" == "command" ]]; then
        wait_for "$MERMAID_TEST_PARENT_TERM_RECEIVED"
        wait_for "$MERMAID_TEST_TERM_RECEIVED"
        wait_for "$MERMAID_TEST_PARENT_STOPPED"
        wait_for_pid_stop "$TERM_CHILD_PID"
        if pid_has_live_process "$TERM_CHILD_PID"; then
            echo "The direct child $TERM_CHILD_PID did not stop as expected." >&2
            return 1
        fi
        if ! pid_has_live_process "$TERM_DESCENDANT_PID"; then
            echo "The descendant stopped before the ownership assertion." >&2
            return 1
        fi
        test ! -e "$MERMAID_TEST_DESCENDANT_STOPPED"
    else
        wait_for "$MERMAID_TEST_TERM_RECEIVED"
    fi
    test -d "$phase_tmp/repo/docs/assets/javascripts/.mermaid-runtime.lock"
    if [[ "$phase" == "command" ]]; then
        test -s "$phase_tmp/repo/docs/assets/javascripts/mermaid-12.4.1.min.js"
    fi
    touch "$TERM_ALLOW_EXIT"
    wait_for_exit "$phase_tmp/repo/docs/assets/javascripts/.mermaid-runtime.lock"
    local status=0
    wait "$TERM_WRAPPER_PID" || status=$?
    TERM_WRAPPER_PID=""
    test "$status" -eq 143
    if [[ "$phase" == "command" ]]; then
        test -e "$MERMAID_TEST_PARENT_STOPPED"
        test -e "$MERMAID_TEST_DESCENDANT_STOPPED"
        if pid_has_live_process "$TERM_DESCENDANT_PID"; then
            echo "The terminated wrapper left descendant $TERM_DESCENDANT_PID running." >&2
            return 1
        fi
        TERM_DESCENDANT_PID=""
    else
        test -e "$MERMAID_TEST_CHILD_STOPPED"
    fi
    if pid_has_live_process "$TERM_CHILD_PID"; then
        echo "The terminated wrapper left child $TERM_CHILD_PID running." >&2
        return 1
    fi
    test ! -e "$phase_tmp/repo/docs/assets/javascripts/.mermaid-runtime.lock"
    if [[ "$phase" == "command" ]]; then
        test ! -e "$phase_tmp/repo/docs/assets/javascripts/mermaid-12.4.1.min.js"
    fi
    TERM_CHILD_PID=""
}

test_termination_cleanup build
test_termination_cleanup command

test_fork_exit_during_process_scan() {
    local phase_tmp="$TASK_TMP/fork-exit-scan"
    local proc_root="$phase_tmp/proc"
    local parent_stat_fifo parent_pid status=0
    mkdir -p "$phase_tmp/repo/scripts" "$phase_tmp/runtime/share/mermaid" \
        "$phase_tmp/bin" "$proc_root/1"
    sed "s|^PROC_ROOT=\"/proc\"$|PROC_ROOT=\"$proc_root\"|" \
        "$ROOT/scripts/with-mermaid-runtime.sh" \
        >"$phase_tmp/repo/scripts/with-mermaid-runtime.sh"
    chmod +x "$phase_tmp/repo/scripts/with-mermaid-runtime.sh"
    printf '%s\n' 'fork-exit fixture runtime' \
        >"$phase_tmp/runtime/share/mermaid/mermaid-12.4.1.min.js"
    printf '%s\n' '1 (init) S 0 0 0 0' >"$proc_root/1/stat"

    cat >"$phase_tmp/bin/nix" <<'FAKE_NIX'
#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$MERMAID_TEST_RUNTIME"
FAKE_NIX
    chmod +x "$phase_tmp/bin/nix"

    cat >"$phase_tmp/worker.sh" <<'WORKER'
#!/usr/bin/env bash
set -euo pipefail
worker_pid="$BASHPID"
stop_on_term() {
    touch "$MERMAID_TEST_WORKER_TERM"
    until [[ -e "$MERMAID_TEST_ALLOW_WORKER_EXIT" ]]; do sleep 0.01; done
    mkdir -p "$MERMAID_TEST_PROC_ROOT/$worker_pid"
    printf '%s (worker) Z 1 %s 0 0\n' "$worker_pid" "$MERMAID_TEST_GROUP" \
        >"$MERMAID_TEST_PROC_ROOT/$worker_pid/stat"
    touch "$MERMAID_TEST_WORKER_STOPPED"
    exit 0
}
trap stop_on_term TERM
touch "$MERMAID_TEST_WORKER_STARTED"
until [[ -e "$MERMAID_TEST_PUBLISH_WORKER_STAT" ]]; do sleep 0.01; done
mkdir -p "$MERMAID_TEST_PROC_ROOT/$worker_pid"
printf '%s (worker) S 1 %s 0 0\n' "$worker_pid" "$MERMAID_TEST_GROUP" \
    >"$MERMAID_TEST_PROC_ROOT/$worker_pid/stat"
touch "$MERMAID_TEST_WORKER_STAT_PUBLISHED"
while :; do sleep 0.01; done
WORKER
    chmod +x "$phase_tmp/worker.sh"

    cat >"$phase_tmp/fork-exit.sh" <<'PARENT'
#!/usr/bin/env bash
set -euo pipefail
parent_pid="$BASHPID"
mkdir -p "$MERMAID_TEST_PROC_ROOT/$parent_pid"
mkfifo "$MERMAID_TEST_PROC_ROOT/$parent_pid/stat"
printf '%s\n' "$parent_pid" >"$MERMAID_TEST_PARENT_PID"
printf '%s\n' "$MERMAID_TEST_PROC_ROOT/$parent_pid/stat" \
    >"$MERMAID_TEST_PARENT_STAT_FIFO"
MERMAID_TEST_GROUP="$parent_pid" "$MERMAID_TEST_WORKER_SCRIPT" &
printf '%s\n' "$!" >"$MERMAID_TEST_WORKER_PID"
until [[ -e "$MERMAID_TEST_WORKER_STARTED" ]]; do sleep 0.01; done
touch "$MERMAID_TEST_PARENT_EXITING"
exit 0
PARENT
    chmod +x "$phase_tmp/fork-exit.sh"

    cat >"$phase_tmp/release-stat-reader.sh" <<'WRITER'
#!/usr/bin/env bash
set -euo pipefail
exec 3>"$MERMAID_TEST_PARENT_STAT_FIFO"
touch "$MERMAID_TEST_FIFO_READER_CONNECTED"
touch "$MERMAID_TEST_PUBLISH_WORKER_STAT"
until [[ -e "$MERMAID_TEST_WORKER_STAT_PUBLISHED" ]]; do sleep 0.01; done
printf '%s (parent) Z 1 %s 0 0\n' "$MERMAID_TEST_PARENT_PID" \
    "$MERMAID_TEST_GROUP" >&3
exec 3>&-
rm -f -- "$MERMAID_TEST_PARENT_STAT_FIFO"
printf '%s (parent) Z 1 %s 0 0\n' "$MERMAID_TEST_PARENT_PID" \
    "$MERMAID_TEST_GROUP" >"$MERMAID_TEST_PARENT_STAT_FIFO"
touch "$MERMAID_TEST_PARENT_STAT_RELEASED"
WRITER
    chmod +x "$phase_tmp/release-stat-reader.sh"

    export MERMAID_TEST_RUNTIME="$phase_tmp/runtime"
    export MERMAID_TEST_PROC_ROOT="$proc_root"
    export MERMAID_TEST_GROUP=""
    export MERMAID_TEST_WORKER_SCRIPT="$phase_tmp/worker.sh"
    export MERMAID_TEST_WORKER_PID="$phase_tmp/worker.pid"
    export MERMAID_TEST_WORKER_STARTED="$phase_tmp/worker-started"
    export MERMAID_TEST_WORKER_TERM="$phase_tmp/worker-term"
    export MERMAID_TEST_WORKER_STOPPED="$phase_tmp/worker-stopped"
    export MERMAID_TEST_WORKER_STAT_PUBLISHED="$phase_tmp/worker-stat-published"
    export MERMAID_TEST_PUBLISH_WORKER_STAT="$phase_tmp/publish-worker-stat"
    export MERMAID_TEST_ALLOW_WORKER_EXIT="$phase_tmp/allow-worker-exit"
    export MERMAID_TEST_PARENT_EXITING="$phase_tmp/parent-exiting"
    export MERMAID_TEST_PARENT_PID="$phase_tmp/parent.pid"
    export MERMAID_TEST_PARENT_STAT_FIFO="$phase_tmp/parent-stat-fifo.path"
    export MERMAID_TEST_PARENT_STAT_RELEASED="$phase_tmp/parent-stat-released"
    export MERMAID_TEST_FIFO_READER_CONNECTED="$phase_tmp/fifo-reader-connected"
    FORK_ALLOW_EXIT="$MERMAID_TEST_ALLOW_WORKER_EXIT"

    PATH="$phase_tmp/bin:$PATH" \
        "$phase_tmp/repo/scripts/with-mermaid-runtime.sh" \
        "$phase_tmp/fork-exit.sh" &
    FORK_WRAPPER_PID=$!
    wait_for "$MERMAID_TEST_PARENT_EXITING"
    FORK_WORKER_PID="$(<"$MERMAID_TEST_WORKER_PID")"
    parent_pid="$(<"$MERMAID_TEST_PARENT_PID")"
    parent_stat_fifo="$(<"$MERMAID_TEST_PARENT_STAT_FIFO")"
    MERMAID_TEST_PARENT_PID="$parent_pid"
    MERMAID_TEST_GROUP="$parent_pid"
    export MERMAID_TEST_PARENT_PID MERMAID_TEST_GROUP MERMAID_TEST_PARENT_STAT_FIFO="$parent_stat_fifo"

    "$phase_tmp/release-stat-reader.sh" &
    FORK_WRITER_PID=$!
    wait_for "$MERMAID_TEST_FIFO_READER_CONNECTED"
    wait_for "$MERMAID_TEST_PARENT_STAT_RELEASED"
    wait_for "$MERMAID_TEST_WORKER_TERM"
    test -d "$phase_tmp/repo/docs/assets/javascripts/.mermaid-runtime.lock"
    test -s "$phase_tmp/repo/docs/assets/javascripts/mermaid-12.4.1.min.js"
    test ! -e "$MERMAID_TEST_WORKER_STOPPED"

    touch "$FORK_ALLOW_EXIT"
    wait "$FORK_WRITER_PID"
    FORK_WRITER_PID=""
    wait_for_exit "$phase_tmp/repo/docs/assets/javascripts/.mermaid-runtime.lock"
    wait "$FORK_WRAPPER_PID" || status=$?
    FORK_WRAPPER_PID=""
    test "$status" -eq 0
    test -e "$MERMAID_TEST_WORKER_STOPPED"
    test ! -e "$phase_tmp/repo/docs/assets/javascripts/mermaid-12.4.1.min.js"
    test ! -e "$phase_tmp/repo/docs/assets/javascripts/.mermaid-runtime.lock"
    FORK_WORKER_PID=""
}

test_fork_exit_during_process_scan

test_ps_fallback_must_inspect_wrapper() {
    local phase_tmp="$TASK_TMP/ps-preflight" status=0
    mkdir -p "$phase_tmp/repo/scripts" "$phase_tmp/no-proc" "$phase_tmp/bin"
    sed "s|^PROC_ROOT=\"/proc\"$|PROC_ROOT=\"$phase_tmp/no-proc\"|" \
        "$ROOT/scripts/with-mermaid-runtime.sh" \
        >"$phase_tmp/repo/scripts/with-mermaid-runtime.sh"
    chmod +x "$phase_tmp/repo/scripts/with-mermaid-runtime.sh"
    cat >"$phase_tmp/bin/ps" <<'FAILED_PS'
#!/usr/bin/env bash
exit 1
FAILED_PS
    chmod +x "$phase_tmp/bin/ps"
    PATH="$phase_tmp/bin:$PATH" \
        "$phase_tmp/repo/scripts/with-mermaid-runtime.sh" true \
        >"$phase_tmp/stdout" 2>"$phase_tmp/stderr" || status=$?
    test "$status" -ne 0
    grep -q 'ps cannot list process groups' "$phase_tmp/stderr"
    test ! -e "$phase_tmp/repo/docs/assets/javascripts/.mermaid-runtime.lock"
}

test_ps_fallback_must_inspect_wrapper

test_command_exit_status() {
    local phase_tmp="$TASK_TMP/command-status"
    mkdir -p "$phase_tmp/repo/scripts" "$phase_tmp/runtime/share/mermaid" \
        "$phase_tmp/bin"
    cp "$ROOT/scripts/with-mermaid-runtime.sh" "$phase_tmp/repo/scripts/"
    printf '%s\n' 'status fixture runtime' \
        >"$phase_tmp/runtime/share/mermaid/mermaid-12.4.1.min.js"
    cat >"$phase_tmp/bin/nix" <<'FAKE_NIX'
#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$MERMAID_TEST_RUNTIME"
FAKE_NIX
    chmod +x "$phase_tmp/bin/nix"
    export MERMAID_TEST_RUNTIME="$phase_tmp/runtime"

    local status=0
    PATH="$phase_tmp/bin:$PATH" \
        "$phase_tmp/repo/scripts/with-mermaid-runtime.sh" \
        bash -c 'exit 37' || status=$?
    test "$status" -eq 37
    test ! -e "$phase_tmp/repo/docs/assets/javascripts/mermaid-12.4.1.min.js"
    test ! -e "$phase_tmp/repo/docs/assets/javascripts/.mermaid-runtime.lock"
}
test_command_exit_status

echo "Mermaid runtime ownership, signal, and exit-status regressions passed."
