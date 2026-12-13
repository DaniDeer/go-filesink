#!/bin/sh
set -eu

repo=$(CDPATH='' cd -- "$(dirname -- "$0")/../.." && pwd)
bench="$repo/benchmarks/c6"
source_dir=${GFS_C6_SOURCE:-$repo}
tmp=$(mktemp -d "${TMPDIR:-/tmp}/go-filesink-c6.XXXXXX")
trap 'rm -rf "$tmp"' EXIT HUP INT TERM
cp "$bench/go.mod" "$tmp/go.mod"

# The script body is intentionally single-quoted for execution inside the Nix shell.
# shellcheck disable=SC2016
nix develop --no-update-lock-file "path:$repo#" --command sh -c '
  set -eu
  tmp=$1 source=$2 repo=$3
  shift 3
  GOTOOLCHAIN=local go mod edit -modfile="$tmp/go.mod" -replace="github.com/DaniDeer/go-filesink=$source"
  target=./cmd/workload
  if [ "${1:-}" = --memory ]; then target=./cmd/memory; shift; fi
  GOTOOLCHAIN=local go run -C "$repo/benchmarks/c6" -mod=readonly -modfile="$tmp/go.mod" "$target" "$@"
' sh "$tmp" "$source_dir" "$repo" "$@"
