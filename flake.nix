# Every tool CI, the job image and local dev use. nixpkgs (flake.lock) is the pin:
# bump it and all three move together (Renovate's weekly lockFileMaintenance PR
# does, auto-merged once every job passes). Go is nixpkgs' patch, so go.mod keeps
# major.minor. `prometheus` brings promtool for `make lint/prometheus-rules`.
# PostgreSQL (production's major) is for the api tests of jobs without docker; CI uses a service container. Playwright's browsers are nixpkgs'
# `playwright-driver`, whose version must match web/package.json's @playwright/test.
# `nix develop`, or `make flake/build`.
{
  description = "The repo's toolchain: one pin source for CI, the job image and local dev";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";

  outputs =
    { nixpkgs, ... }:
    let
      systems = [
        "aarch64-darwin"
        "aarch64-linux"
        "x86_64-linux"
      ];
      eachSystem = nixpkgs.lib.genAttrs systems;

      # A tool nixpkgs does not carry, or carries at another major version.
      buildGoTool =
        pkgs:
        {
          pname,
          version,
          owner,
          repo,
          srcHash,
          vendorHash,
          subPackages ? [ "." ],
          description,
        }:
        pkgs.buildGoModule {
          inherit pname version vendorHash subPackages;
          src = pkgs.fetchFromGitHub {
            inherit owner repo;
            tag = "v${version}";
            hash = srcHash;
          };
          meta.description = description;
        };

      goToolsFor =
        pkgs:
        let
          build = buildGoTool pkgs;
        in
        {
          "protoc-gen-connect-go" = build {
            # renovate: datasource=github-releases depName=connectrpc/connect-go
            pname = "protoc-gen-connect-go";
            version = "2.2.0";
            owner = "connectrpc";
            repo = "connect-go";
            srcHash = "sha256-uJx23kho/GQFMyIVzN0wzKp855FEHM+/EbTxMPlZKCI=";
            vendorHash = "sha256-Sz+/2K5JQKnipD8E5bD5J9VqM22kn0hl/L4EeuNh8PI=";
            subPackages = [ "cmd/protoc-gen-connect-go" ];
            description = "Protobuf generator for Connect RPC";
          };
          "gremlins" = build {
            # renovate: datasource=github-releases depName=go-gremlins/gremlins
            pname = "gremlins";
            version = "0.8.0";
            owner = "go-gremlins";
            repo = "gremlins";
            srcHash = "sha256-coXT3OH57hYDlSca+PO+s1qjpdYJ1vsPNg4lK2cewlc=";
            vendorHash = "sha256-epLSE7ZNO7n7LAkC2tzq3lCbhyaDfqfykvPivk1YkxY=";
            subPackages = [ "cmd/gremlins" ];
            description = "Mutation testing for Go";
          };
          "godepgraph" = build {
            pname = "godepgraph";
            version = "1.0.0";
            owner = "kisielk";
            repo = "godepgraph";
            srcHash = "sha256-fOI/WGGSKKkhevbbEyaDV9pix/DNMO2Oe+5fEroDK5M=";
            vendorHash = null;
            description = "Go package dependency graph";
          };
        };

      tools = pkgs: builtins.attrValues (goToolsFor pkgs) ++ cachedTools pkgs;

      # Without goToolsFor: those are built from GitHub's sources each time, and
      # GitHub refuses the downloads when every CI job does that.
      cachedTools =
        pkgs:
        [
          # Go 1.27.5 fixes GO-2026-7052/7051/7049/7038/7037/6859; applies only
          # while nixpkgs' go is older.
          (
            if pkgs.lib.versionAtLeast pkgs.go.version "1.27.5" then
              pkgs.go
            else
              pkgs.go.overrideAttrs {
                version = "1.27.5";
                src = pkgs.fetchurl {
                  url = "https://go.dev/dl/go1.27.5.src.tar.gz";
                  hash = "sha256-cri6xmlmaxpycG8HA7q/iTbzFhg6/UzcR5rbKlmzR3k=";
                };
              }
          )
          pkgs.nodejs_26
          pkgs.python3
          pkgs.sqlfluff
          pkgs.sqlc
          pkgs.buf
          pkgs.protoc-gen-go
          pkgs.golangci-lint
          pkgs.gci
          pkgs.actionlint
          pkgs.gosec
          pkgs.golines
          pkgs.govulncheck
          pkgs.gitleaks
          pkgs.git
          pkgs.gnumake
          pkgs.jq
          pkgs.curl
          pkgs.bash
          pkgs.coreutils
          pkgs.findutils
          pkgs.gnused
          pkgs.gnugrep
          pkgs.procps
          pkgs.postgresql_17
          pkgs.prometheus
          pkgs.playwright-driver.browsers
          pkgs.ruby
          pkgs.bundler
        ];
    in
    {
      devShells = eachSystem (system: nixpkgs.lib.mapAttrs (_: packagesFor:
        nixpkgs.legacyPackages.${system}.mkShell {
          packages = packagesFor nixpkgs.legacyPackages.${system};
          # nixpkgs' Go is the repo's toolchain; never download another one.
          GOTOOLCHAIN = "local";
          PLAYWRIGHT_BROWSERS_PATH = "${nixpkgs.legacyPackages.${system}.playwright-driver.browsers}";
          PLAYWRIGHT_SKIP_VALIDATE_HOST_REQUIREMENTS = "true";
        }) {
        default = tools;
        # For CI jobs, except the one that generates code (proto-check.yml).
        ci = cachedTools;
      });
      # The same tools as a plain bin/, for the job image's read-only store.
      packages = eachSystem (system: {
        # Built singly by scripts/flake_tool_hashes.sh to learn a vendorHash.
        inherit (goToolsFor nixpkgs.legacyPackages.${system}) protoc-gen-connect-go gremlins godepgraph;
        default = nixpkgs.legacyPackages.${system}.buildEnv {
          name = "ci-tools";
          paths = tools nixpkgs.legacyPackages.${system};
          ignoreCollisions = true;
        };
      });
    };
}
