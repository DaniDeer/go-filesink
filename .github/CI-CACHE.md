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

The action directly restores and saves `/nix`, including the Nix store
database. It does not directly cache workspace paths such as `dist/coverage`
or `site`. The CI workflow separately uploads coverage and Pages artifacts;
those uploads are not Nix-cache entries.

Some local Nix commands use `path:$ROOT` as a flake input. Nix snapshots that
source tree into `/nix/store`; these snapshots can include ignored generated
files present when each command evaluates the path. This was verified on the
mounted checkout: an inspected snapshot included `dist/coverage` and the
generated `site` even though both are in `.gitignore`. Its NAR size was
11.4 MiB. The documentation gate evaluates `path:$ROOT#zensical` after the
test gate has generated coverage, and evaluates `path:$ROOT#mermaid-runtime`
around runtime staging and site generation. Thus generated coverage, site
files, and staged or rendered Mermaid assets may be present indirectly in
cached store snapshots.

This does not turn cached outputs into evidence: every CI run still executes
the race-enabled tests, regenerates coverage, performs the clean strict site
build, and validates the Mermaid runtime. These are qualification results and
must be regenerated on every run. The measured 11.4 MiB snapshot is small
compared with the approximately 1.84 GB NAR toolchain closure, but other
snapshots can reflect different workspace states and their aggregate and
compressed cache cost are not measured yet. Defer source filtering or other
cache-size optimization until the first trusted cache archive is measured.

The inspected CI checkout is a clean checkout of this public repository; the
observed generated files are derived from public source and contain no known
secrets. However, a local `path:` snapshot can include other untracked or
ignored workspace files admitted by Nix's source filter. Do not materialize
credentials or sensitive configuration in the repository workspace before
these path evaluations. Treat the trusted-main Nix cache as potentially
readable by pull request runs and keep its contents non-sensitive.

Only successful `push` and `workflow_dispatch` runs on `main` save a cache.
Pull request workflows may restore the exact default-branch cache, but cannot
populate it. GitHub's cache reference scoping remains in force; the workflow
does not use `pull_request_target`, expand token permissions, or override
cache boundaries.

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
archive size must be read from its first trusted save. GitHub's current
documentation states a default cache limit of 10 GB per repository. User-owned
repositories can configure up to 10 TB; organization-owned limits are set by
organization policy, and enterprise-owned limits by enterprise policy. Usage
above the 10 GB default is billable when used. Inactive caches are removed
after seven days; when configured capacity is reached, GitHub evicts
least-recently-used caches. If configured Actions or Actions Cache Storage
budgets are exceeded, cache storage can become read-only. The repository's
configured cache limit and billing budget were not independently verified.
The exact-key, single-platform design limits relevant variants; no
action-driven purging or Nix garbage collection is configured.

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
cannot populate the default-branch cache. Cache limits and eviction behavior
are documented at [GitHub Actions cache usage limits](https://docs.github.com/en/actions/using-workflows/caching-dependencies-to-speed-up-workflows#usage-limits-and-eviction-policy).

For a cache qualification run, inspect the `Restore/save canonical Nix store`
logs for an exact-key hit or miss, restore/save duration, and archive size.
Inspect the later `Run canonical quality gate` logs for Nix realization and
the Zensical invocation; the cache action runs before Zensical and cannot
establish that the restored store supplied it. A relevant Nix-input change
must produce a miss and a new exact key; a Go or Markdown-only change must hit
the existing key. In all cases confirm that `Run canonical quality gate`
executes all six gates.

The measured empty-cache hosted baseline was workflow 49495707880, job
152373052411, on commit `b0c450cc1c5cc7a40844a8722a9bbdf626d83a37`. The
canonical job took 10m57s end to end; the six-gate command took 10m14s, and
documentation validation took 9m12s. The logged Nix installation step took
about 4 seconds. The `nix develop` command began at 08:16:28 UTC and the
development-shell hook ran at 08:17:02 UTC, about 34 seconds later. The
Zensical derivation began building at 08:19:09 UTC and the executable started
at 08:27:16 UTC, approximately 8m07s later; the actual clean site build then
finished in 0.23 seconds. This run is the uncached baseline.

The local closure estimate used `nix path-info -r --json .#toolchain
.#zensical .#mermaid-runtime` on the mounted `x86_64-linux` checkout with
Nix 2.34.0 and the unchanged flake lock. It totals about 1.84 GB of NAR
content across 184 paths. The hosted baseline installer log selected Nix
2.36.0; the cache key reads the installed version at runtime so a Nix change
does not reuse a cache under the old compatibility identity.

## First trusted-main population

After PR #37 merged, main commit
`107f78811743a0940d4fb727cd4987f54844468f` (tree
`f6550647e06741ba9fdc0a314ef196f678907c05`) ran workflow
[49509792209](https://github.com/DaniDeer/go-filesink/actions/runs/49509792209).
The Canonical Quality Gate was successful and ran all six gates; native Linux
ARM64, Windows AMD64, macOS ARM64, and Go 1.26.2 compatibility jobs also
passed. The subsequent Pages deployment succeeded. The CodeQL workflow
[49509791583](https://github.com/DaniDeer/go-filesink/actions/runs/49509791583)
also succeeded.

The canonical job had an exact-key cold miss at 09:38:27 UTC. It built the
locked environment, ran all verification gates, then created the first
trusted-main archive for key
`nix-devshell-v1-Linux-X64-ubuntu-24.04-2.36.0-95b65daf4f2a4a5597754365f3d7a3badfbff979d7294ef9e0fe9cb2002763cf`.
The Nix store reported 5,299,799,408 bytes of reachable NAR content. The
uploaded cache archive was 1,591,729,578 bytes (about 1.48 GiB); the cache
action logged the save attempt at 09:47:13 UTC and completion at 09:47:33 UTC.
This size is the observed archive for this run, not a guaranteed size for
future keys. The successful run took about 9m15s for the canonical job, with
the six-gate command taking about 8m09s in this workflow log.

This was a cold build and save, not a warm restore. It establishes first
population and archive size only. The repository's configured cache budget
remains unverified. Current GitHub documentation describes 10 GB as the default
repository limit; user-owned repositories can configure up to 10 TB, while
organization and enterprise maxima depend on their respective policies.
Storage above the default is billable when used. See the [usage limits and eviction
policy](https://docs.github.com/en/actions/using-workflows/caching-dependencies-to-speed-up-workflows#usage-limits-and-eviction-policy).

## Warm exact-key restore evidence

PR #39 workflow [49519450279](https://github.com/DaniDeer/go-filesink/actions/runs/49519450279)
ran on 2026-12-15. Its Canonical Quality Gate job
[152454748231](https://github.com/DaniDeer/go-filesink/actions/runs/49519450279/job/152454748231)
started at 10:31:39 UTC and completed at 10:33:31 UTC (112 seconds). The cache
action log reported an exact primary-key hit for the key recorded above and
restored a 1,591,729,578-byte archive successfully. This was a `pull_request`
event; the workflow's `save` expression is false for that event, so the run
could not populate the cache. The
restore step ran from 10:31:50 to 10:32:22 UTC (32 seconds); the action's
payload restoration itself ran from 10:31:52.2 to 10:32:20.5, approximately
28.3 seconds. This is a read-only pull-request restore, not a cache
population.

The later canonical quality gate log, not the cache action log, evaluates
`zensical-0.1.6` and runs the strict clean Zensical documentation gate. No
Zensical derivation rebuild was observed in that log. The six canonical gates
completed in 46 seconds with 90.3% statement coverage. Native and Windows
vulnerability checks reported no findings. The overall 112-second job was
about 83% shorter than the 657-second cold canonical job above in these two
observed runs. This is a single-run comparison, not a statistical estimate.

The PR evidence qualifies exact-key restoration and successful verification
on a cache hit. It does not qualify a warm trusted-main save/run, cache
invalidation after Nix input changes, or behavior at configured cache-budget
limits. Do not change the cache design or create artificial Nix changes solely
to force invalidation before release. Defer optional size optimization until
additional trusted-run measurements justify it.

Manually dispatching the **CI** workflow on `main` also schedules the Pages
deployment job. If the checks pass and that revision remains current, the run
can publish the generated documentation site. Obtain owner approval before
starting such a manual main run when publication is not already authorized.
A pull request run can confirm read-only restoration, but cannot save or
replace the trusted-main archive.
