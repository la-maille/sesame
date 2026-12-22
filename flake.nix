{
  description = "sesame: invite links that open a visitor's IP to routes a reverse proxy guards";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.11";

  outputs = { self, nixpkgs }:
    let
      systems = [ "x86_64-linux" "aarch64-linux" ];
      forAll = f: nixpkgs.lib.genAttrs systems (system: f nixpkgs.legacyPackages.${system});
    in
    {
      packages = forAll (pkgs: {
        sesame = pkgs.callPackage ./package.nix { };
        default = self.packages.${pkgs.stdenv.hostPlatform.system}.sesame;
      });
      # Builds the package from the host's own nixpkgs (services.sesame.package to override).
      nixosModules.default = ./module.nix;
      nixosModules.sesame = ./module.nix;
    };
}
