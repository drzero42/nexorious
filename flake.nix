{
  description = "Nexorious — self-hosted game collection manager";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.11";
  };

  outputs = { self, nixpkgs }:
    let
      systems = [ "x86_64-linux" "aarch64-linux" "x86_64-darwin" "aarch64-darwin" ];
      forEachSystem = f: nixpkgs.lib.genAttrs systems
        (system: f nixpkgs.legacyPackages.${system});

      # release-please keeps this in sync with Chart.yaml etc.
      # On the release branch a CI-created nix/release-version.txt overrides it.
      _releaseVersion = "0.118.0"; # x-release-please-version
      version =
        if builtins.pathExists ./nix/release-version.txt
        then builtins.readFile ./nix/release-version.txt
        else "main-${self.shortRev or "dirty"}";

      # Single source of truth for the Go vendor hash. The server (nexorious)
      # and client (nexctl) build from the same go.mod/go.sum, and buildGoModule's
      # vendorHash is independent of subPackages, so the two are always identical
      # — sharing one value here makes drift impossible. When go.mod/go.sum
      # changes, run ./nix/update-go-vendor-hash.sh (Renovate runs it on Go
      # dependency PRs); the Nix Build CI job only verifies.
      goVendorHash = "sha256-dY4SwDR5eg6UtEtiCjuAfIayIXjtgB8G13yeq0x0CCA=";
    in
    {
      packages = forEachSystem (pkgs: let
        # nixpkgs' default go trails go.mod's minimum; pin the matching minor.
        go = pkgs.go_1_27;
        buildGoModule = pkgs.buildGoModule.override { inherit go; };

        # One vendor derivation for both packages. buildGoModule derives it
        # from each package: named "<pname>-<version>-go-modules" and carrying
        # the package's nativeBuildInputs and preBuild (the server's copies the
        # frontend build in). So each package fetched every module itself,
        # under a store path that changed with every commit, the server's only
        # after the frontend was built. Resetting those gives both packages the
        # same derivation, fetched once.
        sharedGoModules = _final: _prev: {
          name = "nexorious-go-modules";
          nativeBuildInputs = [ go pkgs.gitMinimal pkgs.cacert ];
          preBuild = "";
        };
      in rec {
        nexorious-frontend = pkgs.callPackage ./nix/frontend.nix {
          # nixpkgs' default Node trails the Node 26 every other build uses
          # (devenv, CI, the Dockerfile); pin the same major here.
          buildNpmPackage = pkgs.buildNpmPackage.override { nodejs = pkgs.nodejs_26; };
          src = self;
          inherit version;
        };

        nexorious-guides = pkgs.callPackage ./nix/guides.nix {
          buildNpmPackage = pkgs.buildNpmPackage.override { nodejs = pkgs.nodejs_26; };
          src = self;
          inherit version;
        };

        nexorious = pkgs.callPackage ./nix/package.nix {
          inherit buildGoModule nexorious-frontend nexorious-guides;
          src = self;
          inherit version;
          commit = self.shortRev or "dirty";
          vendorHash = goVendorHash;
          overrideModAttrs = sharedGoModules;
        };

        # nexctl is the standalone REST client. It is exposed as its own package
        # but is intentionally NOT pulled in by the nexorious NixOS module — the
        # client stays opt-in (add packages.nexctl to environment.systemPackages).
        nexctl = pkgs.callPackage ./nix/nexctl.nix {
          inherit buildGoModule;
          src = self;
          inherit version;
          commit = self.shortRev or "dirty";
          vendorHash = goVendorHash;
          overrideModAttrs = sharedGoModules;
        };

        default = nexorious;
      });

      overlays.default = final: _prev: {
        nexorious = self.packages.${final.stdenv.hostPlatform.system}.nexorious;
        nexctl = self.packages.${final.stdenv.hostPlatform.system}.nexctl;
      };

      nixosModules = {
        nexorious = import ./nix/module.nix;
        default = self.nixosModules.nexorious;
      };
    };
}
