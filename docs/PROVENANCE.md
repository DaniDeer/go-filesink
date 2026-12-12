# Engineering foundation provenance

The engineering reference was exported from [DaniDeer/go-logx] at commit
`47b3a26712b6a982bb0cee4ec9805428042ec736`. Its complete 18-file export is preserved
in the [go-filesink baseline] at `434834d940a0e1a952f291219cc87cd042cbe31c`.
Earlier architecture checkpoints cited in the handover are project history.
The export at these exact revisions is the source for this adaptation.

The active flake, lock, devcontainer, editor settings, ignore rules, GitHub
workflow, lint configuration, and verification scripts derive from that export.
The flake lock is unchanged. The adaptation scopes coverage and lint to
go-filesink, adds a production dependency gate and a minimum-Go job, and pins the
devcontainer base image and Nix feature by digest. The devcontainer Nix installer
is pinned to 2.34.0. Upstream action tags were checked against the pinned full
commit SHAs. See the [engineering guide](ENGINEERING.md) for the active commands.

The owner selected the MIT License for go-filesink and go-logx. The complete
go-filesink terms are in the repository-root [LICENSE](../LICENSE), added by
[PR #9](https://github.com/DaniDeer/go-filesink/pull/9), merged at
`70237cff28a47c53b39fc86feac7ca153538c5ec`. License selection does not itself
approve a release or other publication. The production Go module imports only
the standard library, and this repository does not vendor the go-logx
engineering export. The pinned Nix inputs, development-container image and
features, and GitHub Actions are external tools used by build and CI, not
production Go module dependencies. Their respective owners' terms continue to
apply. Future third-party material added to the repository must retain its
applicable license notices.

[DaniDeer/go-logx]: https://github.com/DaniDeer/go-logx/tree/47b3a26712b6a982bb0cee4ec9805428042ec736
[go-filesink baseline]: https://github.com/DaniDeer/go-filesink/tree/434834d940a0e1a952f291219cc87cd042cbe31c/reference/go-logx
