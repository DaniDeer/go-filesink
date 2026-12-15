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

For a local documentation preview, run the packaged Zensical command from the
repository root:

```sh
nix run --no-update-lock-file path:.#zensical -- serve
```

The strict production build uses the same package through
`scripts/verify-documentation.sh` and is part of the canonical documentation
gate. The Nix package installs the pinned Mermaid browser bundle beside the
Zensical UI assets. Zensical 0.1.6 copies those theme assets into the generated
site, so preview and build do not stage files in the Markdown source tree or
need a lifecycle wrapper.

Run only one site-generating Zensical command at a time in a checkout. The
build CLI has no output-directory option, and the repository's build and
verification commands use the configured shared `site/` directory. Concurrent
build, preview, or verification commands in the same checkout are unsupported:
one clean build could replace output while another command is validating or
serving it. Use independent checkouts for parallel documentation work. Hosted
jobs already use separate workspaces. This project does not serialize local
commands with a lock or process wrapper.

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

Use concise Mermaid code fences beside the authoritative Markdown contracts.
When an architecture or synchronization contract changes, update the affected
diagram and its explanatory text in the same change. Keep diagrams readable at
phone width and verify them in the Zensical preview. Zensical UI 0.0.45 loads
Mermaid from unpkg when no global is present. The Nix packaging patches that
fallback to a site-local URL and installs the pinned runtime bundle beside the
UI assets. Zensical 0.1.6 copies packaged theme assets into the generated site;
the documentation gate verifies the bundle and notices against the pinned
runtime output. No Mermaid CDN or source-tree staging is needed. To update
Mermaid, change the exact package version and source hash, inspect the bundle
for dynamically loaded chunks or assets, and update the version-dependent
reference consistently in `nix/mermaid-runtime.nix`, the local URL patch and
runtime installation in `nix/zensical.nix`, `flake.nix`,
`scripts/verify-documentation.sh`, this guide, and `docs/qualification.md`.
Update applicable Mermaid license and third-party notices under
`docs/third-party/` as well. Then run the canonical documentation checks and
verify browser rendering with external network access blocked. Do not add a
mutable alias, Node.js toolchain, or alternate renderer.

See [architecture](docs/architecture.md),
[operations](docs/operations.md),
[qualification](docs/qualification.md), and
[security reporting](SECURITY.md).

CodeRabbit may provide advisory pull request comments. Review each finding
against the code and these contracts; it does not replace the canonical gates
or owner review, and automated approval and code changes are disabled.
