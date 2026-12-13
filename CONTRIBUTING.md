# Contributing

Changes should keep the public API small and preserve accepted byte, ownership,
rotation, retention, recovery and lifecycle contracts. Discuss public API or
architecture changes with the owner before implementation. Do not submit
private comparative datasets or security reproductions.

## Development environment

Use the repository's locked Nix flake. The canonical toolchain is Nix 2.34.0
and Go 1.26.12; `go.mod` declares Go 1.26.2 as the minimum. Run from the
repository root:

```sh
nix develop --no-update-lock-file --command ./scripts/verify-all.sh
```

The gates cover infrastructure and shell checks, Go formatting, static
analysis and lint, race-enabled tests and coverage, vulnerability checks, and
documentation lint, local links and strict site build. Keep Go module
operations read-only and `GOTOOLCHAIN=local`. Coverage is reported against
the 90% release target; CI does not apply an artificial threshold.

For a local documentation preview, enter the flake shell and run
`zensical serve`. The strict production build is `zensical build --clean
--strict` and is part of the canonical documentation gate.

## Changes and review

- Add deterministic regression tests for demonstrated behavior changes.
- Preserve native platform tests and distinguish them from cross-compilation.
- Explain data-integrity or filesystem ownership effects in the PR.
- Run the canonical gates and report exact commands, skips and findings.
- Do not publish a release or create a tag without separate owner approval.

See [architecture](docs/architecture.md),
[operations](docs/operations.md),
[qualification](docs/qualification.md), and
[security reporting](SECURITY.md).

CodeRabbit may provide advisory pull request comments. Review each finding
against the code and these contracts; it does not replace the canonical gates
or owner review, and automated approval and code changes are disabled.
