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

For a local documentation preview, run `nix run --no-update-lock-file
.#zensical -- serve` from the repository root. The strict production build is
performed by `scripts/verify-documentation.sh` and is part of the canonical
documentation gate.

## Pinned toolchain and devcontainer updates

Dependabot updates GitHub Actions weekly. The digest-pinned devcontainer base
image and Nix Feature are intentionally updated by a maintainer in a reviewed
PR. Dependabot's devcontainer Feature parser skips `@sha256` references
([parser source at commit
`f74bba03ecae4fef1b74d23fdb0387ef7cd2d0dc`](https://github.com/dependabot/dependabot-core/blob/f74bba03ecae4fef1b74d23fdb0387ef7cd2d0dc/devcontainers/lib/dependabot/devcontainers/file_parser/feature_dependency_parser.rb#L77-L78));
the existing image and Feature pins are therefore not covered by its schedule.
Check upstream release metadata and digests before changing either pin, then
run the canonical verification and review the exact source changes. Do not
remove digest pins or automate their replacement.

## Changes and review

- Add deterministic regression tests for demonstrated behavior changes.
- Preserve native platform tests and distinguish them from cross-compilation.
- Explain data-integrity or filesystem ownership effects in the PR.
- Run the canonical gates and report exact commands, skips and findings.
- Do not publish a release or create a tag without separate owner approval.

### Architecture diagrams

Static SVGs in `docs/assets/diagrams/` are maintained alongside the contracts
they explain. When an architecture or synchronization contract changes, update
the affected SVG and its alt text/caption in the same change. Keep diagrams
self-contained, readable at phone width, and consistent with the authoritative
architecture pages. Run the canonical documentation gate and inspect the
rendered site at mobile and desktop widths; do not add a runtime renderer or
external SVG resource.

See [architecture](docs/architecture.md),
[operations](docs/operations.md),
[qualification](docs/qualification.md), and
[security reporting](SECURITY.md).

CodeRabbit may provide advisory pull request comments. Review each finding
against the code and these contracts; it does not replace the canonical gates
or owner review, and automated approval and code changes are disabled.
