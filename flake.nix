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

          # Documentation site
          (goPkgs.callPackage ./nix/zensical.nix { })
        ];
    in
    {
      packages = forAllSystems (
        system:
        let
          pkgs = mkPkgs system;
        in
        {
          toolchain = pkgs.buildEnv {
            name = "go-filesink-toolchain";
            paths = toolchainPackages pkgs;
            pathsToLink = [ "/bin" ];
          };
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
        }
      );

      formatter = forAllSystems (system: (mkPkgs system).nixfmt);
    };
}
