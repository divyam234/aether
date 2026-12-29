{
  description = "AETHER self-hosted media server development environment";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs =
    { nixpkgs, ... }:
    let
      systems = [
        "x86_64-linux"
        "aarch64-linux"
      ];
      forAllSystems = nixpkgs.lib.genAttrs systems;
    in
    {
      devShells = forAllSystems (
        system:
        let
          pkgs = import nixpkgs { inherit system; };
          oxreactRuntimeLibs = with pkgs; [
            mpv-unwrapped
            ffmpeg
            libass
            fontconfig
            freetype
            libGL
            libglvnd
            mesa
            libgbm
            libva
            vulkan-loader
            wayland
            libxkbcommon
            libx11
            libxcursor
            libxi
            libxrandr
            libxcb
            dbus
            glib
          ];
          oxreactPkgConfigLibs = with pkgs; [
            mpv-unwrapped
            fontconfig
            freetype
            libgbm
            libva
            wayland
            libxkbcommon
            dbus
            glib
          ];
        in
        {
          default = pkgs.mkShell {
            packages = with pkgs; [
              go
              sqlc
              goose
              (postgresql.withPackages (p: [ p.pgvector p.vectorchord ]))
              bun
              just
              chromium
            ];

            nativeBuildInputs = [ pkgs.pkg-config ];
            buildInputs = [ pkgs.ffmpeg ];

            CGO_ENABLED = "1";
            LD_LIBRARY_PATH = pkgs.lib.makeLibraryPath [ pkgs.ffmpeg ];
            PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD = "1";
            PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH = "${pkgs.chromium}/bin/chromium";
          };

          desktop = pkgs.mkShell {
            packages = with pkgs; [
              rustc
              cargo
              clang
              pkg-config
              nodejs_26
              bun
              just
              go
              ffmpeg
            ];
            nativeBuildInputs = with pkgs; [
              pkg-config
              clang
            ];
            buildInputs = oxreactRuntimeLibs;

            LIBCLANG_PATH = "${pkgs.llvmPackages.libclang.lib}/lib";
            PKG_CONFIG_PATH = pkgs.lib.makeSearchPathOutput "dev" "lib/pkgconfig" oxreactPkgConfigLibs
              + ":" + pkgs.lib.makeSearchPath "lib/pkgconfig" oxreactPkgConfigLibs;
            LD_LIBRARY_PATH = "/run/opengl-driver/lib:" + pkgs.lib.makeLibraryPath oxreactRuntimeLibs;
            RUST_BACKTRACE = "1";
          };
        }
      );
    };
}
