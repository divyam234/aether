import { defineConfig, type Plugin } from "vite";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import react, { reactCompilerPreset } from "@vitejs/plugin-react";
import babel from "@rolldown/plugin-babel";
import tailwindcss from "@tailwindcss/vite";
import path from "node:path";

const apiTarget = process.env.AETHER_API_URL || "http://127.0.0.1:8096";
const isOxreactDesktop = process.env.VITE_OXREACT_DESKTOP === "1";

function oxreactDesktopStripPlugin(): Plugin {
  const STUB_PREFIX = "\0aether-desktop-stub:";
  return {
    name: "aether-oxreact-desktop-strip",
    enforce: "pre",
    resolveId(id) {
      if (
        id === "./embedded-tracks" ||
        id.endsWith("/embedded-tracks") ||
        id.endsWith("/embedded-tracks/index.ts") ||
        id === "jassub" ||
        id === "./BrowserVideoSurface" ||
        id.endsWith("/BrowserVideoSurface") ||
        id.endsWith("/BrowserVideoSurface.tsx") ||
        id === "@videojs/react" ||
        id.startsWith("@videojs/react/") ||
        id === "@videojs/hlsjs-video"
      ) {
        return `${STUB_PREFIX}${id}`;
      }
      return null;
    },
    load(id) {
      if (!id.startsWith(STUB_PREFIX)) return null;
      const target = id.slice(STUB_PREFIX.length);
      if (target === "jassub") {
        return "export default class NoopJassub { destroy() {} }";
      }
      if (target.includes("embedded-tracks")) {
        return "export function createEmbeddedTracks() { throw new Error('Disabled in Oxreact desktop build'); } export function subtitleId(n) { return String(n); } export function getActiveCue() { return null; }";
      }
      if (target.includes("BrowserVideoSurface")) {
        return "export default function BrowserVideoSurface() { return null; }";
      }
      return "export default {};";
    },
  };
}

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
    ...(isOxreactDesktop ? [oxreactDesktopStripPlugin()] : []),
    tanstackRouter({ target: "react", autoCodeSplitting: true }),
    react(),
    babel({ presets: [reactCompilerPreset()] }),
    tailwindcss(),
    preloadLatinFonts(),
  ],
  build: isOxreactDesktop ? { outDir: "dist-desktop" } : undefined,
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
