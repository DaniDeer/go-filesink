# Repository instructions

This repository contains the standalone Go module
`github.com/DaniDeer/go-filesink`; its package name is `filesink`.

Before changing behavior, read the current contracts in
[`docs/operations.md`](docs/operations.md),
[`docs/architecture.md`](docs/architecture.md),
[`docs/architecture/concurrency.md`](docs/architecture/concurrency.md), and
[`docs/storage-recovery.md`](docs/storage-recovery.md). Use
[`docs/qualification.md`](docs/qualification.md) for accepted evidence and
known limitations. The open consumer integration design is
[`docs/integration/go-logx.md`](docs/integration/go-logx.md); it does not
authorize changes to go-logx or go-filesink's public API.

## Declarative-first engineering

For engineering infrastructure, packaging, configuration, deployment, and
automation:

- **DEC-01:** Prefer declarative Nix packages, derivations, configuration, and
  native platform mechanisms over custom imperative infrastructure.
- **DEC-02:** Evaluate existing tool capabilities before implementing custom
  orchestration.
- **DEC-03:** Prefer immutable build inputs, pinned dependencies, reproducible
  environments, and deterministic outputs.
- **DEC-04:** Prefer isolated build environments and explicit resource
  ownership over custom locking and synchronization.
- **DEC-05:** Keep shell scripts thin, focused, and maintainable. Use them
  primarily for orchestration, verification, and integration where declarative
  mechanisms are insufficient.
- **DEC-06:** Before introducing substantial imperative infrastructure,
  document why simpler declarative or native alternatives are insufficient.
  Obtain owner approval for material architectural complexity.
- **DEC-07:** Prefer reusable infrastructure patterns across repositories
  without premature abstraction or unnecessary shared frameworks.

These principles do not prohibit necessary imperative production logic,
deterministic regression tests, or focused verification scripts.

- Keep production dependencies in the Go standard library. Do not add a
  production dependency on logging or telemetry frameworks.
- Keep `Write` format-neutral and preserve `io.Writer` compatibility. Zero
  values retain direct stream delivery; record integrity and bounded native
  buffering remain independently configurable. Preserve exact accepted-byte
  and pending-data accounting, never replay completed records, and retain the
  verified rollback/fail-stop contract. See the authoritative usage and
  operations documentation for the distinctions among memory acceptance,
  file delivery, `Sync`, and durability.
- Preserve storage identity, namespace, conservative recovery, synchronization
  domains, and lock ordering. Keep per-sink buffers, boundary metadata,
  workers, and diagnostic references bounded. Delivery and maintenance
  scheduling are separate; shutdown must stop and join owned workers before
  releasing resources. Preserve native causes and standard Go error
  inspection. Do not invoke arbitrary consumer callbacks inside unsafe
  synchronization or lifecycle boundaries, or add speculative public API.
  Establish a focused failing regression before correcting a demonstrated
  defect.
- Use Go 1.26.12 from the locked Nix flake and `GOTOOLCHAIN=local`. The module
  minimum is Go 1.26.2. Run `./scripts/verify-all.sh` in the canonical Nix
  environment; use read-only module mode and do not weaken gates. Qualify
  native platforms on native hosted runners. Use deterministic fault-injection
  and concurrency tests; run destructive storage tests only in an explicitly
  verified private bounded filesystem. Report skips and unavailable evidence.
- Benchmarks must identify exact production and harness revisions, preserve
  reproducibility, and distinguish buffered acknowledgment from completed
  file delivery. Do not weaken safety checks to improve performance. Keep
  private benchmark datasets and security reproductions outside the repository.
- An open research issue does not authorize implementation. Respect consumer
  activation conditions. Do not defer an accepted defect as research. Obtain
  owner approval before changing public APIs or architecture contracts,
  modifying consumer repositories, publishing documentation, merging, or
  creating a release tag or publication. Commits and pushes must follow the
  task's authorization. Release publication always requires separate explicit
  approval. Do not modify go-logx or hyperv-connect from standalone
  go-filesink work.
- For CI cache changes and data-handling constraints, follow
  [`.github/CI-CACHE.md`](.github/CI-CACHE.md). CI caches are dependencies, not
  qualification results; trusted-main population, unprivileged PR workflows,
  and complete verification on cache hits and misses are required.
- Preserve attribution and license notices for added third-party material.
- Report exact revisions, files, executed checks, skips, findings, and
  remaining limitations. Do not claim native acceptance from cross-compilation.
