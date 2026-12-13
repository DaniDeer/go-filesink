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

- Keep production dependencies in the Go standard library. Do not add a
  production dependency on logging or telemetry frameworks.
- Preserve byte acceptance, ownership, synchronization, recovery, native
  filesystem, and terminal lifecycle contracts. Establish a focused failing
  regression before correcting a demonstrated defect.
- Use Go 1.26.12 from the locked Nix flake and `GOTOOLCHAIN=local`. The module
  minimum is Go 1.26.2. Run `./scripts/verify-all.sh` in the canonical Nix
  environment; use readonly module mode and do not weaken gates.
- Keep tests isolated and deterministic. Never run destructive storage tests
  outside a specifically verified private bounded filesystem.
- Keep private comparative datasets and security reproductions outside the
  public repository. Preserve attribution and license notices for any added
  third-party material.
- Obtain owner approval before changing public API or architecture contracts,
  modifying consumer repositories, publishing documentation, or creating a
  tag or release. Release publication requires separate explicit approval.
- Report exact revisions, files, executed checks, skips, findings, and
  remaining limitations. Do not claim native acceptance from cross-compilation.
