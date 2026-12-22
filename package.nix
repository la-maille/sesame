{ lib, buildGoModule, go }:
let
  # nixpkgs builds with GOTOOLCHAIN=local, so an older Go fails late, inside the build.
  goMin = lib.removePrefix "go " (lib.findFirst (lib.hasPrefix "go ")
    (throw "go.mod has no go directive")
    (lib.splitString "\n" (builtins.readFile ./go.mod)));
in
assert lib.assertMsg (lib.versionAtLeast go.version goMin)
  "sesame needs Go ${goMin} or newer (go.mod); this nixpkgs has ${go.version}";
buildGoModule (finalAttrs: {
  pname = "sesame";
  version = "0.1.1";
  # Only what the build reads: editing the README or the module doesn't rebuild it.
  src = lib.fileset.toSource {
    root = ./.;
    fileset = lib.fileset.unions [
      ./go.mod
      ./go.sum
      (lib.fileset.fileFilter (f: f.hasExt "go") ./.)
      ./templates
    ];
  };
  vendorHash = "sha256-3Ei1hS9iW134frWdbvHN1rNsN3i1NiX1aydomdxeQUo=";
  ldflags = [ "-s" "-w" "-X main.version=${finalAttrs.version}" ];
  env.CGO_ENABLED = 0;
  # The tests run in the build (doCheck, buildGoModule's default).
  meta = {
    description = "Invite links that open a visitor's IP to routes a reverse proxy guards";
    license = lib.licenses.agpl3Only;
    mainProgram = "sesame";
  };
})
