# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

{
  description = "Ryofiles, a private-first file manager for the Ryoku desktop";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
    # Ryoku supplies the Lithic and Ryoku.Ui QML modules the UI is drawn
    # with. Its compiled QML plugins must match the Qt that quickshell uses,
    # so it shares this flake's nixpkgs. In a system flake that already has
    # Ryoku, set `ryofiles.inputs.ryoku.follows = "ryoku"` and
    # `ryofiles.inputs.nixpkgs.follows = "nixpkgs"` to reuse both.
    ryoku = {
      url = "github:Ryoku-dev/Ryoku-on-NixOS/feature/hyperion-v2-nixos";
      inputs.nixpkgs.follows = "nixpkgs";
    };
  };

  outputs =
    {
      self,
      nixpkgs,
      ryoku,
    }:
    let
      # aarch64-linux waits on the seccomp allowlist: its shared list names
      # x86_64-only syscalls such as access(2), so the backend does not
      # compile for arm64 yet.
      systems = [ "x86_64-linux" ];
      forAllSystems = f: nixpkgs.lib.genAttrs systems (system: f system nixpkgs.legacyPackages.${system});
      ryofilesFor =
        system: pkgs:
        pkgs.callPackage ./nix/package.nix {
          ryokuQmlRuntime = ryoku.packages.${system}.ryoku-hyperion-qml-runtime;
        };
    in
    {
      packages = forAllSystems (
        system: pkgs: rec {
          ryofiles = ryofilesFor system pkgs;
          default = ryofiles;
        }
      );

      apps = forAllSystems (
        system: pkgs: {
          default = {
            type = "app";
            program = "${self.packages.${system}.ryofiles}/bin/ryofiles";
          };
        }
      );

      # The package build already runs the Go and JS tests, including the
      # sandbox isolation tests; exposing it here makes `nix flake check` run
      # them too.
      checks = forAllSystems (system: pkgs: { ryofiles = self.packages.${system}.ryofiles; });

      overlays.default = final: prev: {
        ryofiles = ryofilesFor final.stdenv.hostPlatform.system final;
      };

      # For `nix develop`: go, node and the pinned tools. RYOFILES_LDFLAGS
      # and RYOFILES_TEST_LDFLAGS carry the same -X pins the package uses,
      # and run.sh passes the first one to `go build`.
      devShells = forAllSystems (
        system: pkgs:
        let
          ryofiles = self.packages.${system}.ryofiles;
        in
        {
          default = pkgs.mkShell {
            inputsFrom = [ ryofiles ];
            packages = [
              pkgs.go
              pkgs.gopls
              pkgs.nodejs
              pkgs.quickshell
            ];
            RYOFILES_LDFLAGS = toString ryofiles.ldflags;
            RYOFILES_TEST_LDFLAGS = toString ryofiles.passthru.testLdflags;
            RYOKU_QS = pkgs.lib.getExe ryofiles.passthru.qsWrapper;
          };
        }
      );

      formatter = forAllSystems (system: pkgs: pkgs.nixfmt);
    };
}
