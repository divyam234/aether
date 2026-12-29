import { defineConfig, type Plugin } from "vite";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import react, { reactCompilerPreset } from "@vitejs/plugin-react";
import babel from "@rolldown/plugin-babel";
import tailwindcss from "@tailwindcss/vite";
import path from "node:path";

const apiTarget = process.env.AETHER_API_URL || "http://127.0.0.1:8096";

function preloadLatinFonts(): Plugin {
  return {
    name: "aether-preload-latin-fonts",
    transformIndexHtml: {
      order: "post",
      handler(_html, ctx) {
        const bundleKeys = Object.keys(ctx.bundle ?? {});
        const targets = bundleKeys.filter(
          (key) =>
            key.endsWith(".woff2") &&
            (key.includes("inter-latin-wght-normal-") ||
              key.includes("jetbrains-mono-latin-wght-normal-")),
        );
        return targets.map((asset) => ({
          tag: "link",
          attrs: {
            rel: "preload",
            as: "font",
            type: "font/woff2",
            crossorigin: "",
            href: `/${asset}`,
          },
          injectTo: "head" as const,
        }));
      },
    },
  };
}

export default defineConfig({
  plugins: [
    tanstackRouter({ target: "react", autoCodeSplitting: true }),
    react(),
    babel({ presets: [reactCompilerPreset()] }),
    tailwindcss(),
    preloadLatinFonts(),
  ],
  worker: {
    format: "es",
  },
  resolve: {
    alias: {
      "@": path.resolve(import.meta.dirname, "./src"),
    },
  },
  server: {
    host: "0.0.0.0",
    port: 5173,
    allowedHosts: true,
    proxy: {
      "/api": {
        target: apiTarget,
        changeOrigin: true,
      },
      "/stream": {
        target: apiTarget,
        changeOrigin: true,
      },
    },
  },
});
