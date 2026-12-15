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
preview and build commands. On `INT` or `TERM`, the helper forwards termination
to the active command's owned process group and waits for live group members,
including foreground descendants, before its exit cleanup removes the staged
asset and releases the lock. This covers the repository's foreground Nix build,
Zensical build, and preview commands; it is not a general process supervisor.
The wrapped command runs in its own process group and does not receive
foreground-terminal ownership. Use it only for noninteractive commands that do
not read from terminal input or depend on foreground job control.
Descendants that detach into another process group or session cannot be tracked,
and a child that does not stop on `TERM` keeps the lock until it exits or is
externally stopped. On Linux the helper inspects `/proc` and falls back to the
validated `ps` process listing if a present proc entry cannot be read or
parsed. On other supported hosts it uses the host `ps` command and verifies
that it can list the wrapper before acquiring the staging lock. It refuses to
start if neither inspector is usable. If both sources become unusable during
cleanup, it exits with an error while preserving the lock and staged state for
manual recovery; do not assume normal cleanup completed. `SIGKILL`, host
failure, or other abrupt termination can
still leave the staging lock, staged asset, or wrapper-owned `runtime-paths`
file behind. Interruption can happen before the PID file or asset is created,
so either may be absent. A missing file does not prove that the lock is stale.
Inspect the remaining entries without changing them, then establish that no
active process owns or uses the staging state:

1. Use the platform process listing to check for the wrapper and checkout path,
   and for any preview, build, or renderer process for this checkout that could
   still use the staged asset. If the lock's
   `docs/assets/javascripts/.mermaid-runtime.lock/pid` file exists, verify that
   its PID and command identify the wrapper for this checkout and confirm that
   invocation is no longer running. Do not rely on the PID alone because the
   operating system may have reused it. If the PID file is absent, use other
   available run records and lock-directory metadata to establish ownership.
   Check that the lock directory contains only the expected `pid` and
   `runtime-paths` files, or a subset if staging stopped before creating them.
   If `runtime-paths` exists, confirm that it is a regular file, not a symlink,
   and that its location and metadata are consistent with the identified
   abandoned wrapper. Its contents may be empty or contain the Nix output path;
   inspect them as evidence, but do not execute or source the file. Preserve any
   additional or unfamiliar entry.
2. If the staged asset
   `docs/assets/javascripts/mermaid-12.4.1.min.js` exists, verify it is a
   regular file, not a symlink, and compare its bytes with the pinned runtime
   output:

   ```sh
   runtime="$(nix build --no-update-lock-file --no-link --print-out-paths path:.#mermaid-runtime)"
   cmp docs/assets/javascripts/mermaid-12.4.1.min.js \
     "$runtime/share/mermaid/mermaid-12.4.1.min.js"
   ```

   Corroborate the lock ownership, file identity, and modification time with
   the abandoned wrapper invocation or available run evidence. A matching hash
   alone does not establish ownership. The helper refuses to overwrite a
   pre-existing asset, so preserve any file whose history or ownership is
   ambiguous. If the asset is absent, skip this check; only recover the lock if
   its ownership can still be established independently.
3. Only after confirming that no process remains and establishing that each
   existing artifact belongs to the abandoned run, remove the confirmed asset
   if present, remove the lock's `runtime-paths` and `pid` files if present,
   then remove the now empty lock directory with `rmdir`:

   ```sh
   rm -f docs/assets/javascripts/mermaid-12.4.1.min.js
   rm -f docs/assets/javascripts/.mermaid-runtime.lock/runtime-paths
   rm -f docs/assets/javascripts/.mermaid-runtime.lock/pid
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
version and source hash, inspect the bundle for dynamically loaded chunks or
assets, and update the version-dependent reference consistently in
`nix/mermaid-runtime.nix`, the local URL patch in `nix/zensical.nix`,
`scripts/with-mermaid-runtime.sh`, `scripts/verify-documentation.sh`,
`scripts/test-mermaid-runtime-lock.sh`, `.gitignore`, this guide, and
`docs/qualification.md`. Update the applicable Mermaid license and
third-party notices under `docs/third-party/` as well. Then run the canonical
documentation checks and verify browser rendering with external network access
blocked. Do not add a mutable alias, Node.js toolchain, or alternate renderer.

See [architecture](docs/architecture.md),
[operations](docs/operations.md),
[qualification](docs/qualification.md), and
[security reporting](SECURITY.md).

CodeRabbit may provide advisory pull request comments. Review each finding
against the code and these contracts; it does not replace the canonical gates
or owner review, and automated approval and code changes are disabled.
