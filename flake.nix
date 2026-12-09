{
  # Generated from contrib/binary-flake.nix.in on main by
  # contrib/promote-stable (stable, bin-vX.Y.Z; once per release) and
  # contrib/publish-unstable (unstable; once per build). Do not edit.
  description = "ky-tavily unstable dev, prebuilt binaries";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/b7c2ada94fe99c15b0dbcf4d11fd7850b957a436";

  outputs = { self, nixpkgs }:
    let
      version = "dev";

      # Each release publishes these binaries and no others, so other
      # systems get no package here. To build from source, use the flake
      # on main or at a release tag instead of this branch.
      assets = {
        x86_64-linux = { name = "ky-tavily-linux-amd64"; hash = "sha256-oyBvWuWszYGsXGYusJ6+AYJZ3/jPA/V7GXPQJNQmGTc="; };
        aarch64-darwin = { name = "ky-tavily-darwin-arm64"; hash = "sha256-JDO+jfZg9OfbaVCTFI61znU7Em5WpZC9mv15shM/NqM="; };
      };

      forEachSystem = nixpkgs.lib.genAttrs (builtins.attrNames assets);
    in
    {
      packages = forEachSystem (system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
          asset = assets.${system};
        in
        {
          default = pkgs.stdenvNoCC.mkDerivation {
            pname = "ky-tavily";
            inherit version;
            src = pkgs.fetchurl {
              url = "https://github.com/kybernata/ky-tavily/releases/download/unstable-202612092014-623a15e/${asset.name}";
              inherit (asset) hash;
            };
            dontUnpack = true;
            # The binary embeds its assets, so the share/ tree that the
            # source flake installs is not needed here.
            installPhase = ''
              runHook preInstall
              install -Dm755 "$src" "$out/bin/ky-tavily"
              runHook postInstall
            '';
            meta = {
              description = "Tavily search CLI, stdio MCP and Ky/Pi research projections (prebuilt)";
              license = nixpkgs.lib.licenses.mit;
              mainProgram = "ky-tavily";
              platforms = [ system ];
              sourceProvenance = [ nixpkgs.lib.sourceTypes.binaryNativeCode ];
            };
          };
        });

      overlays.default = final: prev: {
        "ky-tavily" = self.packages.${prev.stdenv.hostPlatform.system}.default;
      };
    };
}
