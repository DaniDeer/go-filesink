# Agent instructions

Project: proposed `github.com/DaniDeer/go-filesink`, an independent Go file-output library. The owner has approved the make decision, not an unrestricted implementation or publication.

Read `docs/REQUIREMENTS.md`, `docs/ARCHITECTURE.md`, `docs/ROADMAP.md` and `docs/STATUS.md` before work. Follow the approved architecture and its qualifications. Record unresolved decisions explicitly. Obtain owner approval before changing public contracts.

- English source, comments, commits and repository documentation. German owner-facing summaries are welcome.
- Standard library only for production. No dependency on go-logx, slog, errx or telemetry frameworks. Prefer native io and error contracts.
- Canonical Nix development environment, Go 1.26.12 baseline and proposed minimum 1.26.2; no toolchain upgrade without approval. Use GOTOOLCHAIN=local and readonly module mode for verification. The release coverage target is at least 90%. Measure coverage before enforcing a numeric CI threshold. The owner selected MIT; see LICENSE. License selection does not authorize release publication.
- Work on one approved milestone at a time. Establish failing regression tests before fixing defects; then run focused and integrated gates. Never weaken tests or disable race detection to pass.
- Preserve data over convenience. No destructive tests outside isolated temporary directories. Do not use real service logs, credentials or enterprise resources.
- No implicit network services, unbounded queues, global mutable configuration or unmanaged goroutines. Keep API small; avoid speculative abstractions.
- Do not create remote repositories, push, tag, release, deploy, publish reports or change credentials without explicit owner approval. For this new repository, do not commit until the owner approves the checkpoint. Never alter go-logx from this project.
- Keep detailed third-party defect evidence and reproductions private until disclosure is authorized. Do not import them into a public repository or issue tracker.
- At each milestone report changed files, commands actually run, test results, skipped checks, risks, decisions and exact next step. Update STATUS.md. Do not claim native platform validation from cross-compilation.
