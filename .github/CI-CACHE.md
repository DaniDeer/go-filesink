# Canonical Nix store cache

The Canonical Quality Gate uses `nix-community/cache-nix-action` v7.0.2 to
reuse the Linux AMD64 Nix store. This caches build inputs only; every run still
executes the complete six-gate `./scripts/verify-all.sh` command. A cache miss
uses the normal locked Nix build path.

## Key and invalidation

The key in `workflows/ci.yml` includes a schema version, runner OS and
architecture, the Ubuntu 24.04 runner family, the installed Nix version, and
the hash of `flake.lock`, `flake.nix`, and `nix/**/*.nix`. Changes to Go source
or Markdown therefore reuse the same environment. Changes to a pinned flake
input, shell definition, local Nix derivation, or runner/Nix compatibility
create a cold key. Restoration uses only the exact key; there is no fallback
to an older or partially compatible store.

## Trust and lifecycle

The action restores and saves `/nix`, including the Nix store database. It
does not cache coverage, generated sites, test results, credentials, or other
job output. Only successful `push` and `workflow_dispatch` runs on `main` save
a cache. Pull request workflows may restore the exact default-branch cache,
but cannot populate it. GitHub's cache reference scoping remains in force; the
workflow does not use `pull_request_target`, expand token permissions, or
override cache boundaries.

The cache action step is optional: cache-service errors are visible in its
logs, but do not prevent the regular Nix command from running. The canonical
command and all six verification gates remain strict; Nix evaluation, build,
store, dependency, test, or security failures still fail the job. No cache
result is treated as qualification evidence.

No garbage collection or cache purging is configured. The Linux AMD64
toolchain closure measured from the locked flake was about 1.84 GB of NAR
content; the Zensical closure was about 277 MiB, with shared dependencies
between outputs. NAR size is not the uploaded archive size. The action may
include other reachable or unrooted paths under `/nix`, so the actual saved
archive size must be read from its first trusted save. GitHub documents a
10-GB repository cache budget with least-recently-used eviction. The exact-key,
single-platform design keeps cache variants limited to relevant environment
changes; the service enforces the repository-wide storage ceiling. There is
no action-driven cache purging or garbage collection of required Nix paths.

## Scope decisions

Caching is limited to the Canonical Quality Gate on Ubuntu 24.04 AMD64. The
Linux ARM64 native job realizes the same broad development toolchain for a
short native check, while a second architecture cache would duplicate a large
store. The weekly security job uses only the Go and vulnerability-checking
shell and runs infrequently; a separate cache would duplicate storage for a
smaller, short-lived job. Neither currently has measured evidence that its
own cache would save more time than it costs. Native Windows and macOS jobs
use `actions/setup-go` and do not receive Nix caching.

For go-logx or hyperv-connect, reuse the policy rather than copying this key
verbatim: first measure cold setup and store size, include every locked Nix
input plus OS/architecture and Nix compatibility in an exact key, allow only
trusted default-branch cache population, keep PR restoration read-only, and
retain the full verification command on hits and misses. Add a platform or
workflow cache only when measured savings justify its storage and transfer
cost.

## Qualification procedure

The PR workflow validates the cache-miss path while preserving all canonical
checks. A cache-service outage is not synthetically induced; the action step
is configured as optional so the normal Nix verification can proceed. The PR
cannot populate the default-branch cache.
After this change is merged, a successful `main` push or manually dispatched
`main` run saves the cache after quality verification. Run the same workflow
again on `main`, then on a PR with unchanged Nix inputs, and inspect the
`Restore/save canonical Nix store` logs for an exact-key hit, restore/save
duration, archive size, and whether Zensical is realized from the restored
store. A relevant Nix-input change must produce a miss and a new exact key; a
Go or Markdown-only change must hit the existing key. In all cases confirm
that `Run canonical quality gate` executes all six gates.

The measured empty-cache hosted baseline was workflow 49495707880, job
152373052411, on commit `b0c450cc1c5cc7a40844a8722a9bbdf626d83a37`. The
canonical job took 10m57s end to end; the six-gate command took 10m14s, and
documentation validation took 9m12s. The logged Nix installation step took
about 4 seconds. The `nix develop` command began at 08:16:28 UTC and the
development-shell hook ran at 08:17:02 UTC, about 34 seconds later. The
Zensical derivation began building at 08:19:09 UTC and the executable started
at 08:27:16 UTC, approximately 8m07s later; the actual clean site build then
finished in 0.23 seconds. This run is the uncached baseline; warm-cache
savings and compressed cache size remain unmeasured until trusted `main`
population is available.

The local closure estimate used `nix path-info -r --json .#toolchain
.#zensical .#mermaid-runtime` on the mounted `x86_64-linux` checkout with
Nix 2.34.0 and the unchanged flake lock. It totals about 1.84 GB of NAR
content across 184 paths. The hosted baseline installer log selected Nix
2.36.0; the cache key reads the installed version at runtime so a Nix change
does not reuse a cache under the old compatibility identity.
