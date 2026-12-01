{
  description = "Obar development shell";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs = { self, nixpkgs }:
    let
      system = "x86_64-linux";
      pkgs = import nixpkgs { inherit system; };
    in
    {
      devShells.${system}.default = pkgs.mkShell {
        packages = with pkgs; [
          go_1_27
          gcc
          pkg-config
          wayland
          wayland-protocols
          wayland-scanner
          wlr-protocols
          freetype
          fontconfig
          inter
          nerd-fonts.caskaydia-cove
          libxkbcommon
          # Optional runtime tools, also useful for local picker builds and tests.
          imagemagick
          swaybg
        ];

        shellHook = ''
          # The generated layer-shell and background-effect bindings are
          # committed; the XML files and scanners are in the shell only to
          # regenerate them.
          export OBAR_WLR_PROTOCOLS="${pkgs.wlr-protocols}/share/wlr-protocols"
          export OBAR_WAYLAND_PROTOCOLS="${pkgs.wayland-protocols}/share/wayland-protocols"
        '';
      };
    };
}
