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

For a local documentation preview, run `nix develop --no-update-lock-file
--command ./scripts/with-mermaid-runtime.sh nix run --no-update-lock-file
path:.#zensical -- serve` from the repository root. The helper stages the
pinned Mermaid runtime for the lifetime of the preview and removes it when the
server exits. The strict production build uses the same helper through
`scripts/verify-documentation.sh` and is part of the canonical documentation
gate. The helper uses an exclusive directory lock to serialize concurrent
preview and build commands. Forced termination can leave both the staging lock
and the staged Mermaid asset behind. Do not remove either until you have
confirmed that they belong to the abandoned run:

1. Read the PID in `docs/assets/javascripts/.mermaid-runtime.lock/pid` and use
   the platform process listing to verify the command and checkout path, then
   confirm that wrapper invocation is no longer running; do not rely on the PID
   alone because the operating system may have reused it. Also confirm that no
   preview, build, or renderer process for this checkout still uses the staged
   asset. Check that the lock directory contains only the expected `pid` file;
   preserve any additional or unfamiliar entry.
2. Verify that `docs/assets/javascripts/mermaid-12.4.1.min.js` is a regular
   file, not a symlink, and compare its bytes with the pinned runtime output:

   ```sh
   runtime="$(nix build --no-update-lock-file --no-link --print-out-paths path:.#mermaid-runtime)"
   cmp docs/assets/javascripts/mermaid-12.4.1.min.js \
     "$runtime/share/mermaid/mermaid-12.4.1.min.js"
   ```

   Corroborate the lock PID, file identity, and modification time with the
   abandoned wrapper invocation or available run evidence. A matching hash
   alone does not establish ownership. The helper refuses to overwrite a
   pre-existing asset, so preserve any file whose history or ownership is
   ambiguous.
3. Only when both artifacts are confirmed to belong to the abandoned run,
   remove the exact asset, then the lock's `pid` file, then the lock directory:

   ```sh
   rm docs/assets/javascripts/mermaid-12.4.1.min.js
   rm docs/assets/javascripts/.mermaid-runtime.lock/pid
   rmdir docs/assets/javascripts/.mermaid-runtime.lock
   ```

   Do not use recursive removal. Restart the normal preview or documentation
   command. If the process, ownership, or pre-existing-file checks are
   inconclusive, stop and preserve the evidence.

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
Mermaid from unpkg when no global is present. The Nix packaging applies a
narrow patch to load Mermaid from the site root instead. `nix/mermaid-runtime.nix`
pins Mermaid 12.4.1 and its npm source archive hash; the preview and
documentation gate stage its standalone browser bundle locally, so the
generated site needs no Mermaid CDN. To update it, change the exact package
version and hash, inspect the bundle for dynamically loaded chunks or assets,
retain its license and third-party notices, and verify rendering with external
network access blocked. Do not add a mutable alias, Node.js toolchain, or
alternate renderer.

See [architecture](docs/architecture.md),
[operations](docs/operations.md),
[qualification](docs/qualification.md), and
[security reporting](SECURITY.md).

CodeRabbit may provide advisory pull request comments. Review each finding
against the code and these contracts; it does not replace the canonical gates
or owner review, and automated approval and code changes are disabled.
