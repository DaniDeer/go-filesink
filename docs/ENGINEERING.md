# Engineering foundation

## Canonical workflow

Run from the root of `github.com/DaniDeer/go-filesink` with Nix flakes enabled.

```sh
nix develop --no-update-lock-file --command ./scripts/verify-all.sh
```

[Provenance](PROVENANCE.md) identifies the go-logx export and original pins.
The two inputs in [flake.lock](../flake.lock) match the export exactly. The
Go pin resolves to 1.26.12. The canonical gate checks that version and
requires CGO for the race detector. The module declares Go 1.26.2. The separate
minimum-Go job verifies that exact toolchain on Linux AMD64. Recheck
compatibility as the implementation grows. Build, vet, list, scan and test use
readonly module mode. Production dependencies are limited to the standard
library.

## Bootstrap and checks

The [Codespaces configuration](../.devcontainer/devcontainer.json) uses the
Ubuntu 24.04 base image and Nix feature by digest. Its bootstrap builds the
flake's `toolchain` package using the committed lock, checks the Go version and
puts the generated toolchain first on the IDE and terminal path. From a shell
with Nix available, run `bash .devcontainer/bootstrap.sh` to validate the same
locked package build. Repeating bootstrap reuses the Nix store.

| Check | Evidence produced |
| --- | --- |
| `verify-infrastructure.sh` | Locked all-system flake evaluation, Nix and shell formatting, Bash syntax, ShellCheck and actionlint. |
| `verify-formatting.sh`, `verify-code.sh` | Go formatting and imports, module integrity, production dependency graph, build, vet, Windows cross-vet and extended lint. |
| `verify-tests.sh` | Three race-enabled test runs, plus an atomic coverage profile, function summary and HTML report in `dist/coverage`. |
| `verify-security.sh` | Pinned govulncheck against the current published database for the native and Windows build contexts. Database errors fail the check. |
| `verify-documentation.sh` | Markdown lint and offline local links, including anchors. |
| `verify-native.sh` | Module integrity, build, vet and three race-enabled test runs with CGO. |

The GFS-02 test imports the public package from an external test package and
checks the native hard-link/no-replace prerequisite in an isolated temporary
directory. There are no production statements to cover yet. Verify the three
coverage artifacts exist for this revision. The release coverage target is at
least 90%. CI has no numeric threshold at this checkpoint.

## Native CI

The [workflow](../.github/workflows/ci.yml) runs the full Nix gate on Linux AMD64
and the native Go gate on Linux ARM64 via the same flake. Windows AMD64 and
macOS ARM64 use the pinned Go 1.26.12 release and check the actual OS,
architecture and CGO readiness. A fifth job verifies Go 1.26.2 on Linux AMD64.
All actions use full SHAs. Checkout credentials are not persisted, and workflow
permissions are read-only. The runner labels and action tags were checked
against their upstream definitions. Hosted executions and native filesystem
fixtures outside cloud Linux AMD64 await an authorized run. Cross-vet and
cross-system Nix evaluation provide static evidence.

## Codex Cloud execution

The cloud machine has no host Nix executable or store. The managed Docker
path can run the exact locked flake with a digest-pinned official Nix 2.34.0
image. Mount the cloud CA bundle read-only and use it via `NIX_SSL_CERT_FILE`.
Keep TLS verification and Nix cache signature verification enabled. A
container-owned copy of the development checkout permits Nix's Git input to
pass its ownership check. Copy current working files and Git metadata so the
gate sees intent-to-add files during review. Keep Docker build-time CA material
in a BuildKit secret instead of the resulting image or checkout. Use the
workspace SDK only for an explicitly versioned Go-only check such as the
separate minimum-version validation.

See [status](STATUS.md) for what ran and for the remaining platform evidence.
