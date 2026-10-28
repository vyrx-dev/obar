{
  description = "obar - a small native Wayland bar for niri and sway";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs =
    { self, nixpkgs }:
    let
      systems = [
        "x86_64-linux"
        "aarch64-linux"
      ];
      forAllSystems = f: nixpkgs.lib.genAttrs systems (system: f nixpkgs.legacyPackages.${system});
    in
    {
      devShells = forAllSystems (pkgs: {
        default = pkgs.mkShell {
          packages = with pkgs; [
            clang
            clang-tools
            cmake
            ninja
            pkg-config
            wayland
            wayland-protocols
            wayland-scanner
            wlr-protocols
            libGL
            freetype
            harfbuzz
            fontconfig
            systemd
            libpulseaudio
            tomlplusplus
            yyjson
            libpng
            catch2
          ];

          shellHook = ''
            export CC=clang
            export CXX=clang++
            export WLR_PROTOCOLS_DIR="${pkgs.wlr-protocols}/share/wlr-protocols"
            export WAYLAND_PROTOCOLS_DIR="${pkgs.wayland-protocols}/share/wayland-protocols"
            export CMAKE_EXPORT_COMPILE_COMMANDS=1
          '';
        };
      });
    };
}
