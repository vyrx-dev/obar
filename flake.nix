{
  description = "Obar development shell";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs = { self, nixpkgs }:
    let
      system = "x86_64-linux";
      pkgs = import nixpkgs { inherit system; };
      obar = (pkgs.buildGoModule.override { go = pkgs.go_1_27; }) (finalAttrs: {
        pname = "obar";
        version = "0.1.0";
        src = ./.;
        vendorHash = "sha256-keQczICBSB4olUSf7bPUcGWdDBfe9ZFeBEBc6Zin61M=";
        subPackages = [ "cmd/obar" ];
        nativeBuildInputs = with pkgs; [ pkg-config makeWrapper ];
        buildInputs = with pkgs; [
          freetype
          fontconfig
          libxkbcommon
          wayland
        ];
        env.CGO_ENABLED = 1;
        tags = [ "nethttpomithttp2" ];
        ldflags = [ "-s" "-w" "-X" "main.version=${finalAttrs.version}" ];
        postInstall = ''
          install -Dm644 LICENSE "$out/share/licenses/obar/LICENSE"
          install -Dm644 NOTICE "$out/share/licenses/obar/NOTICE"
          install -Dm644 LICENSES/* -t "$out/share/licenses/obar/"
          wrapProgram $out/bin/obar \
            --prefix PATH : ${pkgs.lib.makeBinPath [ pkgs.fontconfig ]}
        '';
        meta = {
          description = "Lightweight native Wayland status bar";
          homepage = "https://github.com/vyrx-dev/obar";
          license = pkgs.lib.licenses.mit;
          mainProgram = "obar";
          platforms = pkgs.lib.platforms.linux;
        };
      });
    in
    {
      packages.${system} = {
        default = obar;
        inherit obar;
        inter = pkgs.inter;
        caskaydia-cove = pkgs.nerd-fonts.caskaydia-cove;
      };

      devShells.${system}.default = pkgs.mkShell {
        packages = with pkgs; [
          go_1_27
          (python3.withPackages (ps: [ ps.fonttools ]))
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
          export OBAR_INTER_FONT_DIR="${pkgs.inter}/share/fonts"
          export OBAR_NERD_FONT_DIR="${pkgs.nerd-fonts.caskaydia-cove}/share/fonts"
        '';
      };
    };
}
