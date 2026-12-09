{
  description = "ky-tavily — dev shell and package for the ky-tavily Go CLI";

  inputs = {
    # Same Go/linter-capable revision used by accepted Ky; SDK requires Go 1.26.
    nixpkgs.url = "github:NixOS/nixpkgs/b7c2ada94fe99c15b0dbcf4d11fd7850b957a436";
    flake-utils.url = "github:numtide/flake-utils";
  };

  outputs = { self, nixpkgs, flake-utils }:
    flake-utils.lib.eachDefaultSystem (system:
      let
        pkgs = import nixpkgs { inherit system; };

        # A flake sees rev/shortRev/dirtyRev and lastModified — never tags.
        # So the Nix path stamps the commit where the make path stamps the
        # release tag (C1.7): `nix build` reports `abc1234`, `make build`
        # at a tag reports `v0.1.0`. Both name the same commit, and for
        # `nix build github:OWNER/ky-tavily/v0.1.0` the rev is the tag
        # resolved — a stricter identifier, not a looser one. Do not "fix"
        # this with a VERSION file: the tag is the single source of truth,
        # and a second copy would go stale in silence. To install the
        # tag-stamped release binary instead of building, use the generated
        # `bin-vX.Y.Z` tag or `stable` branch (contrib/promote-stable).
        version = self.shortRev or self.dirtyShortRev or "dev";

        kytavily = pkgs.buildGoModule {
          pname = "ky-tavily";
          inherit version;
          src = ./.;
          # Dependencies are vendored (vendor/ is committed), so there is
          # no fixed-output fetch and no hash to re-pin when go.mod
          # changes — run `go mod vendor` after a dependency change and
          # commit the result instead.
          vendorHash = null;

          env.CGO_ENABLED = 0;

          ldflags = [
            "-X main.version=${version}"
            "-X main.commit=${self.rev or self.dirtyRev or "unknown"}"
            # A fixed epoch, not an oversight: a real build date would make
            # the derivation unreproducible. `commit` above carries the
            # provenance the date would otherwise supply.
            "-X main.date=1970-01-01T00:00:00Z"
          ];

          subPackages = [ "cmd/ky-tavily" ];

          postInstall = ''
            mkdir -p $out/share/ky-tavily
            cp -r assets $out/share/ky-tavily/assets
            # assets.go only exists so `assets/` can embed itself as the
            # binary's last-resort fallback; it is source, not a shipped
            # asset, and must not appear in the installed share tree (C1.6).
            rm -f $out/share/ky-tavily/assets/assets.go
          '';

          meta = {
            description = "Tavily search CLI, stdio MCP and Ky/Pi research projections";
            license = pkgs.lib.licenses.mit;
            mainProgram = "ky-tavily";
          };
        };
      in {
        packages.default = kytavily;

        devShells.default = pkgs.mkShell {
          name = "ky-tavily";
          packages = with pkgs; [
            go
            golangci-lint
            gofumpt
            git-cliff
            gnumake
            pre-commit
            shellcheck
            # curl, jq and gh: release and publishing scripts.
            curl
            jq
            gh
          ];

          # stderr, not stdout: `nix develop --command ky-tavily manifest
          # --json | jq` has to work, and anything this hook prints to
          # stdout lands in front of the document (C2.1 in spirit — the
          # tool owns its stdout, and so must its environment).
          shellHook = ''
            echo "ky-tavily dev shell — run 'make check' to lint+test, 'make hooks' to install pre-commit." >&2
          '';
        };
      }) // {
      # Downstream flakes consume `pkgs.ky-tavily` through this overlay;
      # keep it or their inputs break.
      overlays.default = final: prev: {
        "ky-tavily" = self.packages.${prev.system}.default;
      };
    };
}
