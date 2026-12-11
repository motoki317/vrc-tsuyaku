{
  description = "vrc-tsuyaku: a VRChat speech translator";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";

  outputs = { self, nixpkgs }:
    let
      systems = [ "x86_64-linux" ];
      forAllSystems = f: nixpkgs.lib.genAttrs systems (system: f nixpkgs.legacyPackages.${system});
    in
    {
      devShells = forAllSystems (pkgs: {
        default = pkgs.mkShell {
          packages = [ pkgs.go pkgs.golangci-lint pkgs.just pkgs.nodejs pkgs.curl pkgs.unzip pkgs.zip ];
          CHROMIUM_EXECUTABLE_PATH = "${pkgs.chromium}/bin/chromium";
          CGO_ENABLED = "0";
          GOFLAGS = "-ldflags=-I=/lib64/ld-linux-x86-64.so.2";
        };
      });
    };
}
