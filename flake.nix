{
  description = "go-filesink development environment";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.05";

    # Temporary Go security pin shared with hyperv-connect.
    nixpkgs-go.url = "github:NixOS/nixpkgs/636b276fe867bd538c548cac5d203a61246a4fd9";
  };

  outputs =
    {
      nixpkgs,
      nixpkgs-go,
      ...
    }:
    let
      supportedSystems = [
        "x86_64-linux"
        "aarch64-linux"
        "aarch64-darwin"
      ];

      forAllSystems = nixpkgs.lib.genAttrs supportedSystems;

      mkPkgs =
        system:
        import nixpkgs {
          inherit system;
        };

      toolchainPackages =
        pkgs:
        let
          goPkgs = import nixpkgs-go {
            inherit (pkgs.stdenv.hostPlatform) system;
          };
        in
        with pkgs;
        [
          # Go development
          goPkgs.go_1_26
          gopls
          delve
          gotools
          golangci-lint
          govulncheck

          # Nix development
          nixfmt
          nil

          # Repository management
          git
          gh
          jq

          # Quality assurance
          markdownlint-cli2
          lychee
          actionlint
          shellcheck
          shfmt
        ];

      securityPackages =
        pkgs:
        let
          goPkgs = import nixpkgs-go {
            inherit (pkgs.stdenv.hostPlatform) system;
          };
        in
        [
          goPkgs.go_1_26
          pkgs.govulncheck
        ];

      zensicalPackage =
        system: mermaidRuntime:
        let
          goPkgs = import nixpkgs-go { inherit system; };
        in
        goPkgs.callPackage ./nix/zensical.nix { inherit mermaidRuntime; };
    in
    {
      packages = forAllSystems (
        system:
        let
          pkgs = mkPkgs system;
          mermaidRuntime = pkgs.callPackage ./nix/mermaid-runtime.nix { };
        in
        {
          toolchain = pkgs.buildEnv {
            name = "go-filesink-toolchain";
            paths = toolchainPackages pkgs;
            pathsToLink = [ "/bin" ];
          };

          zensical = zensicalPackage system mermaidRuntime;

          mermaid-runtime = mermaidRuntime;
        }
      );

      devShells = forAllSystems (
        system:
        let
          pkgs = mkPkgs system;
        in
        {
          default = pkgs.mkShell {
            packages = toolchainPackages pkgs;

            env = {
              GOTOOLCHAIN = "local";
            };

            shellHook = ''
              echo "go-filesink development environment"
              echo "Go: $(go version)"
              echo "Nix: $(nix --version)"
            '';
          };

          security = pkgs.mkShell {
            packages = securityPackages pkgs;

            env = {
              GOTOOLCHAIN = "local";
            };

            shellHook = ''
              test "$(go env GOVERSION)" = "go1.26.12"
            '';
          };
        }
      );

      formatter = forAllSystems (system: (mkPkgs system).nixfmt);
    };
}
