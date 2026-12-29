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
          gstPlugins = with pkgs.gst_all_1; [
            gst-plugins-base
            gst-plugins-good
            gst-plugins-bad
            gst-libav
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
            packages = [ pkgs.go pkgs.just ];
            CGO_ENABLED = "0";
            LD_LIBRARY_PATH = "/run/opengl-driver/lib:" + pkgs.lib.makeLibraryPath (
              with pkgs; [
                glib
                cairo
                gdk-pixbuf
                gtk4
                libepoxy
                libglvnd
                vulkan-loader
                libsecret
                gst_all_1.gstreamer
              ]
              ++ gstPlugins
            );
            GST_PLUGIN_SYSTEM_PATH_1_0 = pkgs.lib.makeSearchPathOutput "lib" "lib/gstreamer-1.0" gstPlugins;
          };
        }
      );
    };
}
