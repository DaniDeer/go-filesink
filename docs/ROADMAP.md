# Roadmap

Only GFS-01 is the suggested next task; all subsequent phases require approval.

| Phase | Deliverable |
| --- | --- |
| GFS-01 | Requirements and architecture review; resolve open decisions, define acceptance matrix and API contract |
| GFS-02 | Repository engineering foundation: Go module, Nix flake/devcontainer, reusable scripts, pinned CI, README, governance |
| GFS-03 | Explicit file acquisition, append, path/type validation, error contracts |
| GFS-04 | Concurrent writing, terminal lifecycle, sync, cleanup and failure tests |
| GFS-05 | Size-based and manual rotation, collision and failure recovery |
| GFS-06 | Retention, archive identity, age/count/byte limits |
| GFS-07 | Gzip, safe publication and recovery |
| GFS-08 | Integrated failure handling, maintenance reporting, recovery validation |
| GFS-09 | Security, resource leak tests, performance benchmarks, coverage |
| GFS-10 | Native CI and release readiness; owner approval before any publication |
| GFS-11 | Separately approved integration into go-logx; remove old dependency, run factory regressions and complete GLX-05.3/06 |

## Engineering baseline to reuse

Reference go-logx engineering foundation at commit 9e00d19 and later architecture checkpoint 457c104. Inspect actual files if available; do not assume access or copy project-specific configuration blindly. Nix-pinned Go 1.26.12; proposed minimum Go 1.26.2. Reuse concepts from verify-all, verify-infrastructure, verify-formatting, verify-code, verify-tests, verify-security, verify-documentation, verify-native. Canonical Ubuntu 24.04 AMD64 Nix gate, Linux ARM64 Nix native, Windows 2025 AMD64 and macOS 15 ARM64 native. Verify current runner/action availability before generating CI. Full SHA-pinned actions, read-only permissions, explicit timeouts, no credentials persisted, race detection enabled, coverage artifacts. No push until authorized. Native execution is mandatory for release acceptance, not simulated by cross-vet.

## Milestone report

State scope, decisions, changed files, test commands and actual results, coverage, security findings, unexecuted tests, blockers, remaining risks, and next milestone. Preserve prior baselines. Do not mark an unexecuted gate passed.
