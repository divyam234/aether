export default {
  name: "aether-desktop",
  window: { title: "Aether", width: 1440, height: 900, resizable: true },
  build: {
    command: "VITE_OXREACT_DESKTOP=1 bun run --cwd ../web build",
    distDir: "../web/dist-desktop",
    out: "../bin/aether-desktop",
  },
  network: { allow: ["*"] },
  shell: { windowState: true, singleInstance: true },
  native: {
    crate: "native",
    modules: ["aether"],
    oxreactSource: "../../oxreact",
  },
};
